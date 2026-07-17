package copier

import (
	"copy-everything/internal/hasher"
	"copy-everything/internal/logger"
	"copy-everything/internal/manifest"
	"copy-everything/internal/models"
	"copy-everything/internal/robocopy"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"
)

type Copier struct {
	src         string
	dst         string
	verify      bool
	state       *models.CopyState
	logger      *logger.Logger
	mu          sync.Mutex
	paused      bool
	onProgress  func(copied int, size int64, phase string)
	fileEntries []models.FileEntry
}

func New(src, dst string, verify bool, log *logger.Logger) *Copier {
	return &Copier{
		src:    src,
		dst:    dst,
		verify: verify,
		logger: log,
		state: &models.CopyState{
			Source:      src,
			Destination: dst,
			VerifyHash:  verify,
			StartedAt:   time.Now(),
		},
	}
}

func (c *Copier) OnProgress(fn func(copied int, size int64, phase string)) {
	c.onProgress = fn
}

func (c *Copier) State() *models.CopyState {
	return c.state
}

func (c *Copier) Execute() *manifest.ComplianceReport {
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigChan)

	go func() {
		<-sigChan
		c.Pause()
		fmt.Println()
		os.Exit(1)
	}()

	fmt.Println()
	c.log("Phase 1/2: Scanning source files...")

	manifestData, err := c.scanPhase()
	if err != nil {
		c.log("SCAN FAILED: %s", err.Error())
		c.state.CompletedAt = time.Now()
		return nil
	}

	fmt.Println()
	c.log("Phase 2/2: Copying files with robocopy (32 threads)...")

	copyResult, err := c.copyPhase()
	if err != nil {
		c.log("COPY FAILED: %s", err.Error())
		c.state.CompletedAt = time.Now()
		return nil
	}

	fmt.Println()

	var report *manifest.ComplianceReport
	if c.verify {
		c.log("Verifying checksums (source + destination in parallel)...")
		report = c.verifyPhase(manifestData, copyResult)
	} else {
		report = &manifest.ComplianceReport{
			Source:      c.src,
			Destination: c.dst,
			CreatedAt:   time.Now().Format(time.RFC3339),
			TotalFiles:  manifestData.TotalFiles,
			TotalBytes:  manifestData.TotalBytes,
			Status:      "COPIED_NO_VERIFY",
			Copied:      copyResult.FilesCopied,
			Results:     make([]manifest.VerificationResult, 0),
		}
		_ = manifest.SaveReport(report, c.dst)
	}

	c.state.CompletedAt = time.Now()
	totalDuration := c.state.CompletedAt.Sub(c.state.StartedAt)
	if report != nil {
		report.Duration = formatDuration(totalDuration)
	}
	return report
}

func (c *Copier) Scan() (*models.SpaceInfo, error) {
	if len(c.fileEntries) > 0 {
		info := &models.SpaceInfo{}
		dirs := make(map[string]bool)
		for _, e := range c.fileEntries {
			info.SourceFiles++
			info.SourceSize += e.Size
			dir := filepath.Dir(e.RelPath)
			if dir != "." {
				dirs[dir] = true
			}
		}
		info.SourceDirs = len(dirs)
		return info, nil
	}

	info := &models.SpaceInfo{}

	err := filepath.Walk(c.src, func(path string, fi os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if fi.IsDir() {
			info.SourceDirs++
			return nil
		}
		info.SourceFiles++
		info.SourceSize += fi.Size()

		relPath, _ := filepath.Rel(c.src, path)
		destPath := filepath.Join(c.dst, relPath)

		c.fileEntries = append(c.fileEntries, models.FileEntry{
			SourcePath: path,
			DestPath:   destPath,
			Size:       fi.Size(),
			ModTime:    fi.ModTime(),
			RelPath:    relPath,
		})
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("walk source: %w", err)
	}

	c.state.TotalFiles = info.SourceFiles
	c.state.TotalSize = info.SourceSize
	return info, nil
}

func (c *Copier) scanPhase() (*manifest.Manifest, error) {
	if len(c.fileEntries) == 0 {
		if _, err := c.Scan(); err != nil {
			return nil, err
		}
	}

	manifestData := &manifest.Manifest{
		Source:      c.src,
		Destination: c.dst,
		CreatedAt:   time.Now().Format(time.RFC3339),
		TotalFiles:  c.state.TotalFiles,
		TotalBytes:  c.state.TotalSize,
		Files:       make([]manifest.ManifestFile, 0, c.state.TotalFiles),
	}

	c.log("Scan complete: %d files, %s total", c.state.TotalFiles, formatBytes(c.state.TotalSize))
	return manifestData, nil
}

func (c *Copier) copyPhase() (*robocopy.Result, error) {
	result, err := robocopy.Execute(c.src, c.dst, 32)
	if err != nil {
		return nil, fmt.Errorf("robocopy execution: %w", err)
	}

	if !robocopy.IsSuccess(result.ExitCode) {
		return nil, fmt.Errorf("robocopy failed: %s", robocopy.Description(result.ExitCode))
	}

	c.state.CopiedFiles = result.FilesCopied
	c.log("Robocopy completed (exit code %d): %s", result.ExitCode, robocopy.Description(result.ExitCode))
	return result, nil
}

func (c *Copier) verifyPhase(m *manifest.Manifest, copyResult *robocopy.Result) *manifest.ComplianceReport {
	report := &manifest.ComplianceReport{
		Source:      c.src,
		Destination: c.dst,
		CreatedAt:   time.Now().Format(time.RFC3339),
		TotalFiles:  m.TotalFiles,
		TotalBytes:  m.TotalBytes,
		Copied:      copyResult.FilesCopied,
		Results:     make([]manifest.VerificationResult, 0),
	}

	type fileResult struct {
		relPath string
		result  manifest.VerificationResult
	}

	resultsCh := make(chan fileResult, 128)
	doneCh := make(chan struct{})

	var mu sync.Mutex
	verifiedCount := 0
	totalToVerify := len(c.fileEntries)

	go func() {
		for fr := range resultsCh {
			mu.Lock()
			report.Results = append(report.Results, fr.result)
			if fr.result.Passed {
				report.Verified++
			} else {
				report.Failed++
			}
			verifiedCount++
			mu.Unlock()
			if c.onProgress != nil {
				c.onProgress(verifiedCount, int64(totalToVerify), "verify")
			}
		}
		close(doneCh)
	}()

	var wg sync.WaitGroup
	sem := make(chan struct{}, 16)

	for i := range c.fileEntries {
		entry := &c.fileEntries[i]

		wg.Add(1)
		sem <- struct{}{}

		go func(entry *models.FileEntry) {
			defer wg.Done()
			defer func() { <-sem }()

			srcHash, srcErr := hasher.HashFile(entry.SourcePath)
			if srcErr != nil {
				resultsCh <- fileResult{
					relPath: entry.RelPath,
					result: manifest.VerificationResult{
						RelPath: entry.RelPath,
						Passed:  false,
						Action:  fmt.Sprintf("source_hash_error: %s", srcErr.Error()),
					},
				}
				return
			}

			dstHash, dstErr := hasher.HashFile(entry.DestPath)
			if dstErr != nil {
				resultsCh <- fileResult{
					relPath: entry.RelPath,
					result: manifest.VerificationResult{
						RelPath:      entry.RelPath,
						ExpectedHash: srcHash,
						ActualHash:   0,
						Passed:       false,
						Action:       fmt.Sprintf("dest_hash_error: %s", dstErr.Error()),
					},
				}
				return
			}

			passed := srcHash == dstHash
			action := ""
			if !passed {
				action = "REQUIRES_RECOPY"
			}

			entry.Hash = &srcHash

			resultsCh <- fileResult{
				relPath: entry.RelPath,
				result: manifest.VerificationResult{
					RelPath:      entry.RelPath,
					ExpectedHash: srcHash,
					ActualHash:   dstHash,
					Passed:       passed,
					Action:       action,
				},
			}

			if c.logger != nil {
				if passed {
					c.logger.LogVerify(entry.RelPath, true)
				} else {
					c.logger.LogVerify(entry.RelPath, false)
				}
			}
		}(entry)
	}

	wg.Wait()
	close(resultsCh)
	<-doneCh

	if report.Failed == 0 {
		report.Status = "PASSED"
	} else {
		report.Status = "FAILED"
	}

	_ = manifest.SaveReport(report, c.dst)

	return report
}

func (c *Copier) Pause() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.paused = true
}

func (c *Copier) Resume() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.paused = false
}

func (c *Copier) IsPaused() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.paused
}

func (c *Copier) log(format string, args ...interface{}) {
	msg := fmt.Sprintf(format, args...)
	if c.logger != nil {
		c.logger.LogInfo(msg)
	}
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

func formatDuration(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm %ds", int(d.Minutes()), int(d.Seconds())%60)
	}
	return fmt.Sprintf("%dh %dm", int(d.Hours()), int(d.Minutes())%60)
}
