package windows

import (
	"fmt"
	"unsafe"

	win "golang.org/x/sys/windows"
)

const (
	deleteAccess         = 0x00010000
	fileDispositionClass = 4
)

var procSetFileInformationByHandle = kernel32.NewProc("SetFileInformationByHandle")

type ObjectHandle struct {
	handle win.Handle
	closed bool
}

func OpenObjectHandle(
	path string,
	deletable bool,
) (*ObjectHandle, error) {

	name, err := win.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}

	access := uint32(
		win.FILE_READ_ATTRIBUTES |
			win.FILE_READ_DATA,
	)

	// Deny conflicting write and delete access
	// while the object is being inspected.
	share := uint32(win.FILE_SHARE_READ)

	if deletable {
		access |= deleteAccess
	}

	handle, err := win.CreateFile(
		name,
		access,
		share,
		nil,
		win.OPEN_EXISTING,
		win.FILE_FLAG_BACKUP_SEMANTICS|
			win.FILE_FLAG_OPEN_REPARSE_POINT,
		0,
	)

	if err != nil {
		return nil, fmt.Errorf(
			"open object handle %q: %w",
			path,
			err,
		)
	}

	return &ObjectHandle{
		handle: handle,
	}, nil
}

func (h *ObjectHandle) Metadata() (
	FileMetadata,
	error,
) {

	var result FileMetadata

	if h == nil || h.closed {
		return result, fmt.Errorf(
			"filesystem handle is closed",
		)
	}

	var info win.ByHandleFileInformation

	if err := win.GetFileInformationByHandle(
		h.handle,
		&info,
	); err != nil {
		return result, err
	}

	result.Identity = FileIdentity{
		VolumeSerial: info.VolumeSerialNumber,
		FileIndex: uint64(info.FileIndexHigh)<<32 |
			uint64(info.FileIndexLow),
	}

	result.Attributes = info.FileAttributes
	result.LinkCount = info.NumberOfLinks

	result.Size = uint64(info.FileSizeHigh)<<32 |
		uint64(info.FileSizeLow)

	result.CreationTime =
		info.CreationTime.Nanoseconds()

	result.LastWriteTime =
		info.LastWriteTime.Nanoseconds()

	if result.IsReparsePoint() {
		return result, nil
	}

	path, err := finalPath(h.handle)
	if err != nil {
		return result, err
	}

	result.CanonicalPath = path

	return result, nil
}

func (h *ObjectHandle) MarkForDeletion() error {
	if h == nil || h.closed {
		return fmt.Errorf(
			"filesystem handle is closed",
		)
	}

	// FILE_DISPOSITION_INFO contains one BOOLEAN.
	disposition := uint8(1)

	result, _, callErr :=
		procSetFileInformationByHandle.Call(
			uintptr(h.handle),
			uintptr(fileDispositionClass),
			uintptr(unsafe.Pointer(&disposition)),
			unsafe.Sizeof(disposition),
		)

	if result == 0 {
		return fmt.Errorf(
			"set file disposition: %w",
			callErr,
		)
	}

	return nil
}

func (h *ObjectHandle) Close() error {
	if h == nil || h.closed {
		return nil
	}

	err := win.CloseHandle(h.handle)

	if err == nil {
		h.closed = true
	}

	return err
}
