package windows

import (
	"fmt"

	win "golang.org/x/sys/windows"
)

type Drive struct {
	Path       string
	Label      string
	FileSystem string
	TotalBytes uint64
	FreeBytes  uint64
	UsedBytes  uint64
	Type       uint32
	Error      string
}

func GetDrives() ([]Drive, error) {
	mask, err := win.GetLogicalDrives()
	if err != nil {
		return nil, fmt.Errorf("enumerate drives: %w", err)
	}

	drives := make([]Drive, 0)

	for i := 0; i < 26; i++ {
		if mask&(1<<i) == 0 {
			continue
		}

		path := fmt.Sprintf("%c:\\", 'A'+i)
		drives = append(drives, getDriveInfo(path))
	}

	return drives, nil
}

func getDriveInfo(path string) Drive {
	drive := Drive{Path: path}

	root, err := win.UTF16PtrFromString(path)
	if err != nil {
		drive.Error = err.Error()
		return drive
	}

	drive.Type = win.GetDriveType(root)

	var available, total, free uint64

	err = win.GetDiskFreeSpaceEx(
		root,
		&available,
		&total,
		&free,
	)

	if err != nil {
		drive.Error = err.Error()
		return drive
	}

	drive.TotalBytes = total
	drive.FreeBytes = free
	drive.UsedBytes = total - free

	var label [261]uint16
	var filesystem [261]uint16

	err = win.GetVolumeInformation(
		root,
		&label[0],
		uint32(len(label)),
		nil,
		nil,
		nil,
		&filesystem[0],
		uint32(len(filesystem)),
	)

	if err == nil {
		drive.Label = win.UTF16ToString(label[:])
		drive.FileSystem = win.UTF16ToString(filesystem[:])
	}

	return drive
}
