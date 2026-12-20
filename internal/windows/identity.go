package windows

import (
	"fmt"
	"path/filepath"
	"strings"

	win "golang.org/x/sys/windows"
)

type FileIdentity struct {
	VolumeSerial uint32
	FileIndex    uint64
}

type FileMetadata struct {
	Identity      FileIdentity
	CanonicalPath string
	Attributes    uint32
	LinkCount     uint32
	Size          uint64

	CreationTime  int64
	LastWriteTime int64
}

func (m FileMetadata) IsDirectory() bool {
	return m.Attributes&
		win.FILE_ATTRIBUTE_DIRECTORY != 0
}

func (m FileMetadata) IsReparsePoint() bool {
	return m.Attributes&
		win.FILE_ATTRIBUTE_REPARSE_POINT != 0
}

func (m FileMetadata) IsSystem() bool {
	return m.Attributes&
		win.FILE_ATTRIBUTE_SYSTEM != 0
}

func InspectPath(path string) (FileMetadata, error) {
	var result FileMetadata

	ptr, err := win.UTF16PtrFromString(path)
	if err != nil {
		return result, err
	}

	handle, err := win.CreateFile(
		ptr,
		win.FILE_READ_ATTRIBUTES,
		win.FILE_SHARE_READ|
			win.FILE_SHARE_WRITE|
			win.FILE_SHARE_DELETE,
		nil,
		win.OPEN_EXISTING,
		win.FILE_FLAG_BACKUP_SEMANTICS|
			win.FILE_FLAG_OPEN_REPARSE_POINT,
		0,
	)

	if err != nil {
		return result, fmt.Errorf(
			"open filesystem object: %w", err,
		)
	}

	defer win.CloseHandle(handle)

	var info win.ByHandleFileInformation

	if err := win.GetFileInformationByHandle(
		handle,
		&info,
	); err != nil {
		return result, fmt.Errorf(
			"read filesystem identity: %w", err,
		)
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

	result.CreationTime = info.CreationTime.Nanoseconds()
	result.LastWriteTime = info.LastWriteTime.Nanoseconds()

	// Do not attempt to resolve a reparse-point target.
	if result.IsReparsePoint() {
		return result, nil
	}

	canonical, err := finalPath(handle)
	if err != nil {
		return result, err
	}

	result.CanonicalPath = canonical

	return result, nil
}

func finalPath(handle win.Handle) (string, error) {
	buffer := make([]uint16, 512)

	for {
		n, err := win.GetFinalPathNameByHandle(
			handle,
			&buffer[0],
			uint32(len(buffer)),
			0,
		)

		if err != nil {
			return "", fmt.Errorf(
				"resolve canonical path: %w", err,
			)
		}

		if n == 0 {
			return "", fmt.Errorf(
				"empty canonical path",
			)
		}

		if n >= uint32(len(buffer)) {
			if n > 32768 {
				return "", fmt.Errorf(
					"canonical path exceeds supported length",
				)
			}

			buffer = make([]uint16, n+1)
			continue
		}

		path := win.UTF16ToString(buffer[:n])

		if strings.HasPrefix(path, `\\?\UNC\`) {
			return "", fmt.Errorf(
				"network paths are unsupported",
			)
		}

		path = strings.TrimPrefix(path, `\\?\`)

		volume := filepath.VolumeName(path)

		if len(volume) != 2 ||
			volume[1] != ':' ||
			!filepath.IsAbs(path) {

			return "", fmt.Errorf(
				"unsupported canonical path: %q",
				path,
			)
		}

		return filepath.Clean(path), nil
	}
}
