package windows

import (
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf8"
	"unsafe"

	win "golang.org/x/sys/windows"
)

// OpenCleanupRoot opens only a fixed, local NTFS
// drive root.
//
// This is the only absolute-path open required by
// the handle-relative execution traversal.
func OpenCleanupRoot(root string) (*ObjectHandle, error) {
	if len(root) != 3 ||
		root[1] != ':' ||
		root[2] != '\\' {

		return nil, fmt.Errorf(
			"invalid cleanup drive root: %q",
			root,
		)
	}

	letter := root[0]

	if !((letter >= 'A' && letter <= 'Z') ||
		(letter >= 'a' && letter <= 'z')) {

		return nil, fmt.Errorf(
			"invalid drive letter: %q",
			root,
		)
	}

	name, err := win.UTF16PtrFromString(root)
	if err != nil {
		return nil, err
	}

	if win.GetDriveType(name) != win.DRIVE_FIXED {
		return nil, fmt.Errorf(
			"cleanup requires a fixed local drive",
		)
	}

	access := uint32(
		win.FILE_READ_ATTRIBUTES |
			win.FILE_LIST_DIRECTORY |
			win.FILE_TRAVERSE |
			win.SYNCHRONIZE,
	)

	handle, err := win.CreateFile(
		name,
		access,
		win.FILE_SHARE_READ,
		nil,
		win.OPEN_EXISTING,
		win.FILE_FLAG_BACKUP_SEMANTICS|
			win.FILE_FLAG_OPEN_REPARSE_POINT,
		0,
	)

	if err != nil {
		return nil, fmt.Errorf(
			"open cleanup drive root %q: %w",
			root,
			err,
		)
	}

	object := &ObjectHandle{
		handle: handle,
	}

	fail := func(err error) (*ObjectHandle, error) {
		_ = object.Close()
		return nil, err
	}

	metadata, err := object.Metadata()
	if err != nil {
		return fail(err)
	}

	if !metadata.IsDirectory() ||
		metadata.IsReparsePoint() ||
		metadata.Identity.FileIndex == 0 {

		return fail(fmt.Errorf(
			"unsafe cleanup drive root",
		))
	}

	if !strings.EqualFold(
		root,
		metadata.CanonicalPath,
	) {
		return fail(fmt.Errorf(
			"drive root canonical path mismatch",
		))
	}

	// Query the filesystem through the opened handle,
	// not by resolving the drive path a second time.
	var filesystem [32]uint16

	err = win.GetVolumeInformationByHandle(
		handle,
		nil,
		0,
		nil,
		nil,
		nil,
		&filesystem[0],
		uint32(len(filesystem)),
	)

	if err != nil {
		return fail(fmt.Errorf(
			"query cleanup filesystem: %w",
			err,
		))
	}

	if !strings.EqualFold(
		win.UTF16ToString(filesystem[:]),
		"NTFS",
	) {
		return fail(fmt.Errorf(
			"cleanup requires an NTFS filesystem",
		))
	}

	return object, nil
}

// validateRelativeComponent rejects names that could
// escape the currently opened parent directory.
func validateRelativeComponent(name string) error {
	if name == "" ||
		name == "." ||
		name == ".." ||
		!utf8.ValidString(name) ||
		!filepath.IsLocal(name) {

		return fmt.Errorf(
			"invalid relative component: %q",
			name,
		)
	}

	if strings.ContainsAny(
		name,
		"\\/:*?\"<>|",
	) {
		return fmt.Errorf(
			"unsafe relative component: %q",
			name,
		)
	}

	if strings.TrimRight(name, " .") != name {
		return fmt.Errorf(
			"ambiguous relative component: %q",
			name,
		)
	}

	for _, r := range name {
		if r < 32 {
			return fmt.Errorf(
				"control character in relative component",
			)
		}
	}

	return nil
}

// OpenChild opens exactly one filesystem component
// relative to an already-open directory handle.
//
// It never falls back to an absolute path.
//
// The caller must keep the parent handle open.
func (h *ObjectHandle) OpenChild(
	name string,
	directory bool,
	deletable bool,
) (*ObjectHandle, error) {

	if err := validateRelativeComponent(name); err != nil {
		return nil, err
	}

	if h == nil || h.closed {
		return nil, fmt.Errorf(
			"parent filesystem handle is closed",
		)
	}

	parent, err := h.Metadata()
	if err != nil {
		return nil, err
	}

	if !parent.IsDirectory() ||
		parent.IsReparsePoint() ||
		parent.Identity.FileIndex == 0 {

		return nil, fmt.Errorf(
			"unsafe relative parent directory",
		)
	}

	objectName, err := win.NewNTUnicodeString(name)
	if err != nil {
		return nil, err
	}

	// NTFS supports up to 255 UTF-16 code units in
	// an individual filename component.
	if objectName.Length > 510 {
		return nil, fmt.Errorf(
			"relative component exceeds supported length",
		)
	}

	attributes := win.OBJECT_ATTRIBUTES{
		RootDirectory: h.handle,
		ObjectName:    objectName,

		Attributes: win.OBJ_CASE_INSENSITIVE |
			win.OBJ_DONT_REPARSE,
	}

	attributes.Length = uint32(
		unsafe.Sizeof(attributes),
	)

	access := uint32(
		win.FILE_READ_ATTRIBUTES |
			win.FILE_READ_DATA |
			win.SYNCHRONIZE,
	)

	options := uint32(
		win.FILE_OPEN_REPARSE_POINT |
			win.FILE_SYNCHRONOUS_IO_NONALERT,
	)

	if directory {
		access |= win.FILE_TRAVERSE
		options |= win.FILE_DIRECTORY_FILE
	} else {
		options |= win.FILE_NON_DIRECTORY_FILE
	}

	if deletable {
		access |= win.DELETE
	}

	var handle win.Handle
	var status win.IO_STATUS_BLOCK

	err = win.NtCreateFile(
		&handle,
		access,
		&attributes,
		&status,
		nil,
		0,
		win.FILE_SHARE_READ,
		win.FILE_OPEN,
		options,
		0,
		0,
	)

	if err != nil {
		return nil, fmt.Errorf(
			"open relative object %q: %w",
			name,
			err,
		)
	}

	child := &ObjectHandle{
		handle: handle,
	}

	fail := func(err error) (*ObjectHandle, error) {
		_ = child.Close()
		return nil, err
	}

	metadata, err := child.Metadata()
	if err != nil {
		return fail(err)
	}

	if metadata.IsReparsePoint() {
		return fail(fmt.Errorf(
			"reparse point detected: %q",
			name,
		))
	}

	if metadata.IsDirectory() != directory {
		return fail(fmt.Errorf(
			"relative object type changed: %q",
			name,
		))
	}

	if metadata.Identity.FileIndex == 0 ||
		metadata.Identity.VolumeSerial !=
			parent.Identity.VolumeSerial {

		return fail(fmt.Errorf(
			"relative object identity or volume invalid",
		))
	}

	return child, nil
}
