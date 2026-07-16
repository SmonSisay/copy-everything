//go:build !windows

package space

type syscallStatfs struct {
	Bsize  int64
	Bavail uint64
}
