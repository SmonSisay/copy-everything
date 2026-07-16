//go:build windows

package space

import "golang.org/x/sys/windows"

func statfs(path string, stat *syscallStatfs) error {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	var freeBytesAvailable uint64
	err = windows.GetDiskFreeSpaceEx(p, &freeBytesAvailable, nil, nil)
	if err != nil {
		return err
	}
	stat.Bsize = 4096
	stat.Bavail = freeBytesAvailable / 4096
	return nil
}
