package drives

import (
	"copy-everything/internal/models"
	"fmt"
	"os"
	"runtime"
	"strings"
)

func DetectDrives() []models.DriveInfo {
	if runtime.GOOS == "windows" {
		return detectWindows()
	}
	return detectUnix()
}

func detectWindows() []models.DriveInfo {
	var drives []models.DriveInfo
	for _, letter := range "CDEFGHIJKLMNOPQRSTUVWXYZ" {
		path := fmt.Sprintf("%c:\\", letter)
		if info, err := os.Stat(path); err == nil && info.IsDir() {
			drives = append(drives, models.DriveInfo{
				Path:  path,
				Label: path,
			})
		}
	}
	return drives
}

func detectUnix() []models.DriveInfo {
	var drives []models.DriveInfo
	entries, err := os.ReadDir("/media")
	if err == nil {
		for _, e := range entries {
			if e.IsDir() {
				drives = append(drives, models.DriveInfo{
					Path:  "/media/" + e.Name(),
					Label: e.Name(),
				})
			}
		}
	}
	entries, err = os.ReadDir("/mnt")
	if err == nil {
		for _, e := range entries {
			if e.IsDir() {
				drives = append(drives, models.DriveInfo{
					Path:  "/mnt/" + e.Name(),
					Label: e.Name(),
				})
			}
		}
	}
	return drives
}

func FormatTips() string {
	drives := DetectDrives()
	if len(drives) == 0 {
		return ""
	}
	var tips []string
	for _, d := range drives {
		tips = append(tips, d.Path)
	}
	return strings.Join(tips, ", ")
}
