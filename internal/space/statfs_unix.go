//go:build !windows

package space

import "syscall"

func statfs(path string, stat *syscallStatfs) error {
	var s syscall.Statfs_t
	err := syscall.Statfs(path, &s)
	if err != nil {
		return err
	}
	stat.Bsize = s.Bsize
	stat.Bavail = s.Bavail
	return nil
}
