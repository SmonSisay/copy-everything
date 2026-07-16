package main

import (
	"bufio"
	"copy-everything/internal/copier"
	"copy-everything/internal/drives"
	"copy-everything/internal/logger"
	"copy-everything/internal/progress"
	"copy-everything/internal/space"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var scanner = bufio.NewScanner(os.Stdin)

func readInput() string {
	scanner.Scan()
	return strings.TrimSpace(scanner.Text())
}

func confirmEnter() {
	fmt.Println()
	fmt.Print(progress.Cyan("  Press Enter to continue... "))
	scanner.Scan()
}

func waitForExit() {
	fmt.Println()
	fmt.Print(progress.Cyan("  Press any key to exit... "))
	scanner.Scan()
}

func main() {
	progress.PrintWelcome()

	fmt.Println(progress.Cyan("  This tool will copy everything from your source"))
	fmt.Println(progress.Cyan("  to your destination with smart progress tracking."))
	fmt.Println()

	tips := drives.FormatTips()
	if tips != "" {
		progress.PrintInfo(fmt.Sprintf("Detected drives: %s", tips))
		fmt.Println()
	}

	fmt.Print(progress.Cyan("  ? ") + "Enter source path: ")
	src := readInput()
	if src == "" {
		progress.PrintError("Source path cannot be empty.")
		waitForExit()
		return
	}
	src = filepath.Clean(src)

	if _, err := os.Stat(src); os.IsNotExist(err) {
		progress.PrintError(fmt.Sprintf("Source path does not exist: %s", src))
		waitForExit()
		return
	}

	fmt.Println()
	progress.PrintSuccess(fmt.Sprintf("Thank you! Source: %s", src))
	fmt.Println()

	tips = drives.FormatTips()
	if tips != "" {
		progress.PrintInfo(fmt.Sprintf("Suggested destinations: %s", tips))
		fmt.Println()
	}

	fmt.Print(progress.Cyan("  ? ") + "Enter destination path: ")
	dst := readInput()
	if dst == "" {
		progress.PrintError("Destination path cannot be empty.")
		waitForExit()
		return
	}
	dst = filepath.Clean(dst)

	fmt.Println()

	resumeMode := false
	var cpData *copier.Checkpoint
	if copier.CheckpointExists(dst) {
		progress.PrintWarning("Previous incomplete copy found!")
		cp, err := copier.LoadCheckpoint(dst)
		if err == nil && cp.Source == src {
			progress.PrintInfo(fmt.Sprintf("Resume from: %d/%d files copied", cp.CopiedFiles, cp.TotalFiles))
			fmt.Print(progress.Cyan("  ? ") + "Resume previous copy? (Y/n): ")
			answer := readInput()
			if answer == "" || strings.ToLower(answer) == "y" || strings.ToLower(answer) == "yes" {
				resumeMode = true
				cpData = cp
			}
		}
	}

	fmt.Println()
	progress.PrintBold("  Got everything I need!")
	fmt.Println()
	fmt.Println(progress.Cyan("  Source:      ") + src)
	fmt.Println(progress.Cyan("  Destination: ") + dst)
	fmt.Println()

	progress.PrintInfo("Scanning source files and checking disk space...")

	if err := os.MkdirAll(dst, 0755); err != nil {
		progress.PrintError(fmt.Sprintf("Failed to create destination: %s", err.Error()))
		waitForExit()
		return
	}

	c := copier.New(src, dst, true, nil)

	spaceInfo, err := c.Scan()
	if err != nil {
		progress.PrintError(fmt.Sprintf("Failed to scan source: %s", err.Error()))
		waitForExit()
		return
	}

	freeSpace, err := space.GetFreeSpace(dst)
	if err != nil {
		progress.PrintError(fmt.Sprintf("Failed to check destination space: %s", err.Error()))
		waitForExit()
		return
	}
	spaceInfo.FreeSpace = freeSpace
	spaceInfo.Sufficient = freeSpace >= spaceInfo.SourceSize

	fmt.Println(progress.Cyan("  Files:       ") + fmt.Sprintf("%d files, %d directories", spaceInfo.SourceFiles, spaceInfo.SourceDirs))
	fmt.Println(progress.Cyan("  Total size:  ") + space.FormatSize(spaceInfo.SourceSize))
	fmt.Println(progress.Cyan("  Free space:  ") + space.FormatSize(spaceInfo.FreeSpace))
	fmt.Println()

	if !spaceInfo.Sufficient {
		progress.PrintError(fmt.Sprintf("Insufficient space! Need %s but only %s available.",
			space.FormatSize(spaceInfo.SourceSize), space.FormatSize(spaceInfo.FreeSpace)))
		waitForExit()
		return
	}
	progress.PrintSuccess("Space check passed!")
	fmt.Println()

	estTime := estimateTime(spaceInfo.SourceSize)
	progress.PrintInfo(fmt.Sprintf("Estimated time: ~%s", estTime))
	fmt.Println()

	confirmEnter()

	log, err := logger.New(dst)
	if err != nil {
		progress.PrintError(fmt.Sprintf("Failed to create log: %s", err.Error()))
		waitForExit()
		return
	}
	defer log.Close()

	log.LogSpaceCheck(spaceInfo.SourceSize, spaceInfo.FreeSpace, spaceInfo.Sufficient)

	c = copier.New(src, dst, true, log)
	c.Scan()

	var resumeCopied int
	var resumeSize int64
	if resumeMode && cpData != nil {
		resumeCopied = cpData.CopiedFiles
		resumeSize = cpData.CopiedSize
		log.LogResume(resumeCopied)
		progress.PrintInfo(fmt.Sprintf("Resuming from file %d/%d...", resumeCopied+1, spaceInfo.SourceFiles))
		fmt.Println()
	}

	prog := progress.New(spaceInfo.SourceFiles, spaceInfo.SourceSize)
	c.OnProgress(func(copied int, size int64) {
		prog.Update(copied, size)
		prog.Render()
	})

	state := c.Execute(resumeCopied, resumeSize)

	fmt.Println()
	prog.Finish()

	copier.RemoveCheckpoint(dst)

	log.LogSummary(state.CopiedFiles, state.SkippedFiles, state.FailedFiles, state.CopiedSize)

	fmt.Println()
	fmt.Println()
	if state.FailedFiles > 0 {
		progress.PrintWarning(fmt.Sprintf("Complete with warnings! %d files failed.", state.FailedFiles))
	} else {
		progress.PrintSuccess(fmt.Sprintf("Complete! %d files copied successfully.", state.CopiedFiles))
	}
	progress.PrintInfo(fmt.Sprintf("Log saved to: %s", log.Path()))

	waitForExit()
}

func estimateTime(size int64) string {
	speed := int64(50 * 1024 * 1024)
	seconds := size / speed
	if seconds < 1 {
		seconds = 1
	}
	d := time.Duration(seconds) * time.Second
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm %ds", int(d.Minutes()), int(d.Seconds())%60)
	}
	return fmt.Sprintf("%dh %dm", int(d.Hours()), int(d.Minutes())%60)
}
