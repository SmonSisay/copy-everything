package progress

import (
	"fmt"
	"sync"
	"time"

	"github.com/fatih/color"
)

var (
	green  = color.New(color.FgGreen).SprintFunc()
	yellow = color.New(color.FgYellow).SprintFunc()
	red    = color.New(color.FgRed).SprintFunc()
	cyan   = color.New(color.FgCyan).SprintFunc()
	bold   = color.New(color.Bold).SprintFunc()
)

type Progress struct {
	mu             sync.Mutex
	totalFiles     int
	totalSize      int64
	copiedFiles    int
	copiedSize     int64
	startTime      time.Time
	lastSampleTime time.Time
	lastSampleSize int64
	emaSpeed       float64
	phase          string
	barWidth       int
	sampleCount    int
}

func New(totalFiles int, totalSize int64) *Progress {
	now := time.Now()
	return &Progress{
		totalFiles:     totalFiles,
		totalSize:      totalSize,
		startTime:      now,
		lastSampleTime: now,
		barWidth:       35,
	}
}

func (p *Progress) Update(copiedFiles int, copiedSize int64, phase string) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.copiedFiles = copiedFiles
	p.copiedSize = copiedSize
	p.phase = phase

	now := time.Now()
	elapsed := now.Sub(p.lastSampleTime).Seconds()

	if elapsed >= 0.25 {
		bytesDelta := copiedSize - p.lastSampleSize
		instantSpeed := float64(bytesDelta) / elapsed

		p.sampleCount++
		if p.emaSpeed == 0 {
			p.emaSpeed = instantSpeed
		} else {
			alpha := 0.6
			if p.sampleCount < 5 {
				alpha = 0.8
			}
			p.emaSpeed = alpha*instantSpeed + (1-alpha)*p.emaSpeed
		}

		p.lastSampleTime = now
		p.lastSampleSize = copiedSize
	}
}

func (p *Progress) etaSeconds() float64 {
	if p.emaSpeed <= 0 || p.copiedSize >= p.totalSize {
		return 0
	}
	remaining := float64(p.totalSize - p.copiedSize)
	return remaining / p.emaSpeed
}

func (p *Progress) Render() {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.totalFiles == 0 {
		return
	}

	percent := float64(p.copiedFiles) / float64(p.totalFiles) * 100
	filled := int(percent / 100 * float64(p.barWidth))
	if filled > p.barWidth {
		filled = p.barWidth
	}

	bar := ""
	for i := 0; i < p.barWidth; i++ {
		if i < filled {
			bar += "█"
		} else {
			bar += "░"
		}
	}

	eta := "?"
	remaining := p.etaSeconds()
	if p.copiedSize >= p.totalSize && p.copiedFiles >= p.totalFiles {
		eta = "0s"
	} else if remaining > 0 {
		eta = formatDuration(time.Duration(remaining) * time.Second)
	}

	phaseLabel := "COPY"
	if p.phase == "scan" {
		phaseLabel = "SCAN"
	} else if p.phase == "verify" {
		phaseLabel = "VERIFY"
	}

	speed := formatSpeed(p.emaSpeed)

	line := fmt.Sprintf("\r  [%s] %s%% (%d/%d) | %s/%s | %s | %s | ETA: %s  ",
		bar,
		fmt.Sprintf("%.0f", percent),
		p.copiedFiles, p.totalFiles,
		FormatSize(p.copiedSize), FormatSize(p.totalSize),
		phaseLabel, speed, eta)

	fmt.Print(line)
}

func (p *Progress) Finish() {
	p.mu.Lock()
	defer p.mu.Unlock()

	bar := ""
	for i := 0; i < p.barWidth; i++ {
		bar += "█"
	}

	fmt.Printf("\r  [%s] 100%% (%d/%d) | %s/%s | Done!                    \n",
		bar,
		p.totalFiles, p.totalFiles,
		FormatSize(p.totalSize), FormatSize(p.totalSize))
}

func formatDuration(d time.Duration) string {
	if d < time.Second {
		return "<1s"
	}
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm %ds", int(d.Minutes()), int(d.Seconds())%60)
	}
	return fmt.Sprintf("%dh %dm", int(d.Hours()), int(d.Minutes())%60)
}

func formatSpeed(bytesPerSec float64) string {
	if bytesPerSec <= 0 {
		return "? MB/s"
	}
	mbPerSec := bytesPerSec / (1024 * 1024)
	if mbPerSec >= 1 {
		return fmt.Sprintf("%.1f MB/s", mbPerSec)
	}
	kbPerSec := bytesPerSec / 1024
	return fmt.Sprintf("%.0f KB/s", kbPerSec)
}

func FormatSize(bytes int64) string {
	const (
		KB = 1024
		MB = KB * 1024
		GB = MB * 1024
	)
	switch {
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

func EstimateTime(size int64, fileCount int, freeSpace int64) string {
	if size == 0 || fileCount == 0 {
		return "<1s"
	}

	avgFileSize := float64(size) / float64(fileCount)

	var copySpeedMBs float64
	var hashSpeedMBs float64
	var perFileOverheadMs float64

	switch {
	case avgFileSize < 1024:
		perFileOverheadMs = 30.0
		copySpeedMBs = 25.0
		hashSpeedMBs = 20.0
	case avgFileSize < 64*1024:
		perFileOverheadMs = 25.0
		copySpeedMBs = 40.0
		hashSpeedMBs = 35.0
	case avgFileSize < 1024*1024:
		perFileOverheadMs = 15.0
		copySpeedMBs = 80.0
		hashSpeedMBs = 70.0
	case avgFileSize < 10*1024*1024:
		perFileOverheadMs = 10.0
		copySpeedMBs = 130.0
		hashSpeedMBs = 100.0
	case avgFileSize < 100*1024*1024:
		perFileOverheadMs = 5.0
		copySpeedMBs = 200.0
		hashSpeedMBs = 120.0
	default:
		perFileOverheadMs = 2.0
		copySpeedMBs = 250.0
		hashSpeedMBs = 150.0
	}

	diskMult := float64(diskSpeedScore(freeSpace)) / 100.0
	copySpeedMBs *= diskMult
	hashSpeedMBs *= diskMult

	perFileOverheadSec := perFileOverheadMs / 1000.0
	copyBps := copySpeedMBs * 1024 * 1024
	hashBps := hashSpeedMBs * 1024 * 1024

	copyTime := float64(size)/copyBps + float64(fileCount)*perFileOverheadSec/32.0
	verifyTime := float64(size)/hashBps + float64(fileCount)*perFileOverheadSec/16.0

	totalSeconds := copyTime + verifyTime
	if totalSeconds < 1 {
		totalSeconds = 1
	}

	d := time.Duration(totalSeconds * float64(time.Second))
	if d < time.Minute {
		return fmt.Sprintf("~%ds", int(d.Seconds()))
	}
	if d < time.Hour {
		return fmt.Sprintf("~%dm %ds", int(d.Minutes()), int(d.Seconds())%60)
	}
	return fmt.Sprintf("~%dh %dm", int(d.Hours()), int(d.Minutes())%60)
}

func diskSpeedScore(freeBytes int64) int {
	const (
		GB = 1024 * 1024 * 1024
		TB = GB * 1024
	)
	switch {
	case freeBytes > 500*GB:
		return 115
	case freeBytes > 100*GB:
		return 100
	case freeBytes > 50*GB:
		return 85
	case freeBytes > 10*GB:
		return 65
	default:
		return 45
	}
}

func PrintWelcome() {
	banner := `
╔══════════════════════════════════════════════╗
║                                              ║
║         Welcome to Copy Everything           ║
║                                              ║
║   A smart file copy tool with progress       ║
║                                              ║
╚══════════════════════════════════════════════╝`
	fmt.Println(green(banner))
	fmt.Println()
}

func PrintSuccess(msg string) {
	fmt.Println(green("✓ ") + msg)
}

func PrintInfo(msg string) {
	fmt.Println(cyan("→ ") + msg)
}

func PrintWarning(msg string) {
	fmt.Println(yellow("⚠ ") + msg)
}

func PrintError(msg string) {
	fmt.Println(red("✗ ") + msg)
}

func PrintBold(msg string) {
	fmt.Println(bold(msg))
}

func Cyan(s string) string {
	return color.New(color.FgCyan).Sprint(s)
}

func Green(s string) string {
	return color.New(color.FgGreen).Sprint(s)
}

func Yellow(s string) string {
	return color.New(color.FgYellow).Sprint(s)
}

func Red(s string) string {
	return color.New(color.FgRed).Sprint(s)
}
