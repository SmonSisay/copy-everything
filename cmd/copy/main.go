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

func printKasperskyWarning() {
	warning := `
  ╔══════════════════════════════════════════════════════════════╗
  ║  ⚠  IMPORTANT: Disable / Stop Kaspersky Antivirus  ⚠       ║
  ║                                                              ║
  ║  Kaspersky may interfere with file copying operations,       ║
  ║  causing slow performance, locked files, or failed copies.   ║
  ║                                                              ║
  ║  Please temporarily disable Kaspersky protection before      ║
  ║  proceeding, and re-enable it after the copy is complete.    ║
  ╚══════════════════════════════════════════════════════════════╝`
	fmt.Println(progress.Yellow(warning))
	fmt.Println()
}

func main() {
	progress.PrintWelcome()
	printKasperskyWarning()

	fmt.Println(progress.Cyan("  This tool copies everything from your source"))
	fmt.Println(progress.Cyan("  to your destination with checksum verification."))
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

	if err := os.MkdirAll(dst, 0755); err != nil {
		progress.PrintError(fmt.Sprintf("Failed to create destination: %s", err.Error()))
		waitForExit()
		return
	}

	log, err := logger.New(dst)
	if err != nil {
		progress.PrintError(fmt.Sprintf("Failed to create log: %s", err.Error()))
		waitForExit()
		return
	}
	defer log.Close()

	fmt.Println()
	progress.PrintBold("  Got everything I need!")
	fmt.Println()
	fmt.Println(progress.Cyan("  Source:      ") + src)
	fmt.Println(progress.Cyan("  Destination: ") + dst)
	fmt.Println()

	progress.PrintInfo("Checking disk space...")

	freeSpace, err := space.GetFreeSpace(dst)
	if err != nil {
		progress.PrintError(fmt.Sprintf("Failed to check destination space: %s", err.Error()))
		waitForExit()
		return
	}

	tempCopier := copier.New(src, dst, true, log)
	spaceInfo, err := tempCopier.Scan()
	if err != nil {
		progress.PrintError(fmt.Sprintf("Failed to scan source: %s", err.Error()))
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
			space.FormatSize(spaceInfo.SourceSize), space.FormatSize(freeSpace)))
		waitForExit()
		return
	}
	progress.PrintSuccess("Space check passed!")
	fmt.Println()

	estTime := progress.EstimateTime(spaceInfo.SourceSize, spaceInfo.SourceFiles, freeSpace)
	progress.PrintInfo(fmt.Sprintf("Estimated time: %s", estTime))
	fmt.Println()

	confirmEnter()

	c := copier.New(src, dst, true, log)

	prog := progress.New(spaceInfo.SourceFiles, spaceInfo.SourceSize)
	c.OnProgress(func(copied int, size int64, phase string) {
		prog.Update(copied, size, phase)
		prog.Render()
	})

	report := c.Execute()

	fmt.Println()
	prog.Finish()

	log.LogSpaceCheck(spaceInfo.SourceSize, freeSpace, spaceInfo.Sufficient)

	fmt.Println()
	fmt.Println()

	if report == nil {
		progress.PrintError("Copy operation failed. Check the log for details.")
		waitForExit()
		return
	}

	switch report.Status {
	case "PASSED":
		progress.PrintSuccess(fmt.Sprintf("VERIFIED! All %d files copied and checksums match.", report.Verified))
	case "FAILED":
		progress.PrintWarning(fmt.Sprintf("VERIFICATION FAILED! %d files did not match checksums.", report.Failed))
		for _, r := range report.Results {
			if !r.Passed {
				fmt.Println(progress.Red(fmt.Sprintf("    ✗ %s", r.RelPath)))
			}
		}
	case "COMPLETED_WITH_MISSING":
		progress.PrintWarning(fmt.Sprintf("Completed with %d missing files.", report.Missing))
	}

	fmt.Println()
	progress.PrintInfo(fmt.Sprintf("Report:  %s", reportPath(dst)))
	progress.PrintInfo(fmt.Sprintf("Log:     %s", log.Path()))
	progress.PrintInfo(fmt.Sprintf("Duration: %s", report.Duration))

	waitForExit()
}

func reportPath(destDir string) string {
	return filepath.Join(destDir, "copy-report-"+time.Now().Format("2006-01-02-150405")+".json")
}
