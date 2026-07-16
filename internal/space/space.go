package space

import (
	"copy-everything/internal/models"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

func Check(src, dst string) (*models.SpaceInfo, error) {
	info := &models.SpaceInfo{}

	err := filepath.Walk(src, func(path string, fi os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if fi.IsDir() {
			info.SourceDirs++
			return nil
		}
		info.SourceFiles++
		info.SourceSize += fi.Size()
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to scan source: %w", err)
	}

	free, err := getFreeSpace(dst)
	if err != nil {
		return nil, fmt.Errorf("failed to check destination space: %w", err)
	}
	info.FreeSpace = free
	info.Sufficient = free >= info.SourceSize

	return info, nil
}

func GetFreeSpace(path string) (int64, error) {
	return getFreeSpace(path)
}

func getFreeSpace(path string) (int64, error) {
	if runtime.GOOS == "windows" {
		return getFreeSpaceWindows(path)
	}
	return getFreeSpaceUnix(path)
}

func getFreeSpaceWindows(path string) (int64, error) {
	return getFreeSpaceUnix(path)
}

func getFreeSpaceUnix(path string) (int64, error) {
	var stat syscallStatfs
	err := statfs(path, &stat)
	if err != nil {
		return 0, err
	}
	return int64(stat.Bavail) * int64(stat.Bsize), nil
}

func FormatSize(bytes int64) string {
	const (
		KB = 1024
		MB = KB * 1024
		GB = MB * 1024
		TB = GB * 1024
	)

	switch {
	case bytes >= TB:
		return fmt.Sprintf("%.1f TB", float64(bytes)/float64(TB))
	case bytes >= GB:
		return fmt.Sprintf("%.1f GB", float64(bytes)/float64(GB))
	case bytes >= MB:
		return fmt.Sprintf("%.1f MB", float64(bytes)/float64(MB))
	case bytes >= KB:
		return fmt.Sprintf("%.1f KB", float64(bytes)/float64(KB))
	default:
		return fmt.Sprintf("%d B", bytes)
	}
}
