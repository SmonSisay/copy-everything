package logger

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

type Logger struct {
	file    *os.File
	logPath string
}

func New(destDir string) (*Logger, error) {
	logName := fmt.Sprintf("copy-log-%s.log", time.Now().Format("2006-01-02"))
	logPath := filepath.Join(destDir, logName)

	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return nil, err
	}

	l := &Logger{file: f, logPath: logPath}
	l.log("=== Copy Everything Log ===")
	l.log("Started at: %s", time.Now().Format("2006-01-02 15:04:05"))
	return l, nil
}

func (l *Logger) log(format string, args ...interface{}) {
	msg := fmt.Sprintf(format, args...)
	line := fmt.Sprintf("[%s] %s\n", time.Now().Format("15:04:05"), msg)
	l.file.WriteString(line)
}

func (l *Logger) LogCopy(relPath string, size int64) {
	l.log("COPIED: %s (%d bytes)", relPath, size)
}

func (l *Logger) LogInfo(msg string) {
	l.log("INFO: %s", msg)
}

func (l *Logger) LogSkip(relPath string, reason string) {
	l.log("SKIPPED: %s (%s)", relPath, reason)
}

func (l *Logger) LogFailed(relPath string, reason string) {
	l.log("FAILED: %s (%s)", relPath, reason)
}

func (l *Logger) LogVerify(relPath string, ok bool) {
	if ok {
		l.log("VERIFIED: %s", relPath)
	} else {
		l.log("VERIFY FAILED: %s", relPath)
	}
}

func (l *Logger) LogResume(fileCount int) {
	l.log("Resumed from checkpoint: %d files already copied", fileCount)
}

func (l *Logger) LogSummary(copied, skipped, failed int, totalSize int64) {
	l.log("=== Summary ===")
	l.log("Copied: %d files (%d bytes)", copied, totalSize)
	l.log("Skipped: %d files", skipped)
	l.log("Failed: %d files", failed)
	l.log("Completed at: %s", time.Now().Format("2006-01-02 15:04:05"))
}

func (l *Logger) LogSpaceCheck(srcSize, freeSpace int64, sufficient bool) {
	l.log("Space check - Source: %d bytes, Free: %d bytes, Sufficient: %v", srcSize, freeSpace, sufficient)
}

func (l *Logger) Close() {
	l.file.Close()
}

func (l *Logger) Path() string {
	return l.logPath
}
