package windows

import (
	"errors"
	"path/filepath"
	"runtime"
	"unsafe"

	win "golang.org/x/sys/windows"
)

const (
	findExInfoBasic       = 1
	findExSearchNameMatch = 0
	findFirstExLargeFetch = 2
)

var (
	kernel32 = win.NewLazySystemDLL("kernel32.dll")

	procFindFirstFileExW = kernel32.NewProc(
		"FindFirstFileExW",
	)
)

type FileEntry struct {
	Name         string
	Size         uint64
	IsDir        bool
	ReparsePoint bool
}

func findFirst(
	pattern *uint16,
	data *win.Win32finddata,
	flags uintptr,
) (win.Handle, error) {
	handle, _, err := procFindFirstFileExW.Call(
		uintptr(unsafe.Pointer(pattern)),
		findExInfoBasic,
		uintptr(unsafe.Pointer(data)),
		findExSearchNameMatch,
		0,
		flags,
	)

	runtime.KeepAlive(pattern)
	runtime.KeepAlive(data)

	if win.Handle(handle) == win.InvalidHandle {
		return win.InvalidHandle, err
	}

	return win.Handle(handle), nil
}

func ReadDirectory(path string) ([]FileEntry, error) {
	pattern, err := win.UTF16PtrFromString(
		filepath.Join(path, "*"),
	)
	if err != nil {
		return nil, err
	}

	var data win.Win32finddata

	handle, err := findFirst(
		pattern,
		&data,
		findFirstExLargeFetch,
	)

	if errors.Is(err, win.ERROR_INVALID_PARAMETER) ||
		errors.Is(err, win.ERROR_NOT_SUPPORTED) {
		handle, err = win.FindFirstFile(pattern, &data)
	}

	if err != nil {
		if errors.Is(err, win.ERROR_FILE_NOT_FOUND) {
			return nil, nil
		}
		return nil, err
	}

	defer win.FindClose(handle)

	entries := make([]FileEntry, 0, 64)

	for {
		name := win.UTF16ToString(data.FileName[:])

		if name != "." && name != ".." {
			entries = append(entries, FileEntry{
				Name: name,

				Size: uint64(data.FileSizeHigh)<<32 |
					uint64(data.FileSizeLow),

				IsDir: data.FileAttributes&
					win.FILE_ATTRIBUTE_DIRECTORY != 0,

				ReparsePoint: data.FileAttributes&
					win.FILE_ATTRIBUTE_REPARSE_POINT != 0,
			})
		}

		err = win.FindNextFile(handle, &data)

		if errors.Is(err, win.ERROR_NO_MORE_FILES) {
			return entries, nil
		}

		if err != nil {
			return entries, err
		}
	}
}

func IsReparsePoint(path string) (bool, error) {
	ptr, err := win.UTF16PtrFromString(path)
	if err != nil {
		return false, err
	}

	attributes, err := win.GetFileAttributes(ptr)
	if err != nil {
		return false, err
	}

	return attributes&
		win.FILE_ATTRIBUTE_REPARSE_POINT != 0, nil
}
