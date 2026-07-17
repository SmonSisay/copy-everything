//go:build windows

package space

import "fmt"

func GetFreeSpace(path string) (int64, error) {
	var stat syscallStatfs
	err := statfs(path, &stat)
	if err != nil {
		return 0, fmt.Errorf("failed to check destination space: %w", err)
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
