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
	mu          sync.Mutex
	totalFiles  int
	totalSize   int64
	copiedFiles int
	copiedSize  int64
	startTime   time.Time
	lastUpdate  time.Time
	speed       float64
}

func New(totalFiles int, totalSize int64) *Progress {
	return &Progress{
		totalFiles: totalFiles,
		totalSize:  totalSize,
		startTime:  time.Now(),
	}
}

func (p *Progress) Update(copiedFiles int, copiedSize int64) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.copiedFiles = copiedFiles
	p.copiedSize = copiedSize

	now := time.Now()
	elapsed := now.Sub(p.startTime).Seconds()
	if elapsed > 0 {
		p.speed = float64(copiedSize) / elapsed
	}
	p.lastUpdate = now
}

func (p *Progress) Render() {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.totalFiles == 0 {
		return
	}

	percent := float64(p.copiedFiles) / float64(p.totalFiles) * 100
	barWidth := 30
	filled := int(percent / 100 * float64(barWidth))
	if filled > barWidth {
		filled = barWidth
	}

	bar := ""
	for i := 0; i < barWidth; i++ {
		if i < filled {
			bar += "█"
		} else {
			bar += "░"
		}
	}

	eta := "?"
	if p.speed > 0 {
		remaining := float64(p.totalSize-p.copiedSize) / p.speed
		eta = formatDuration(time.Duration(remaining) * time.Second)
	}

	srcFmt := formatBytes(p.copiedSize)
	dstFmt := formatBytes(p.totalSize)

	line := fmt.Sprintf("\r  %s %s%% (%d/%d) | %s/%s | ETA: %s  ",
		green(bar), fmt.Sprintf("%.0f", percent),
		p.copiedFiles, p.totalFiles,
		srcFmt, dstFmt, eta)

	fmt.Print(line)
}

func (p *Progress) Finish() {
	p.mu.Lock()
	defer p.mu.Unlock()

	barWidth := 30
	bar := ""
	for i := 0; i < barWidth; i++ {
		bar += "█"
	}

	srcFmt := formatBytes(p.totalSize)
	dstFmt := formatBytes(p.totalSize)

	fmt.Printf("\r  %s 100%% (%d/%d) | %s/%s | Done!          \n",
		green(bar),
		p.totalFiles, p.totalFiles,
		srcFmt, dstFmt)
}

func formatDuration(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm %ds", int(d.Minutes()), int(d.Seconds())%60)
	}
	return fmt.Sprintf("%dh %dm", int(d.Hours()), int(d.Minutes())%60)
}

func formatBytes(bytes int64) string {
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

func PrintPrompt(msg string) string {
	fmt.Print(cyan("? ") + msg + " ")
	return ""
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

func PrintNewline() {
	fmt.Println()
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
