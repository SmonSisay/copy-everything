package copier

import (
	"copy-everything/internal/hasher"
	"copy-everything/internal/logger"
	"copy-everything/internal/models"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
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
	onProgress  func(copied int, size int64)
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

func (c *Copier) OnProgress(fn func(copied int, size int64)) {
	c.onProgress = fn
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

func (c *Copier) Scan() (*models.SpaceInfo, error) {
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
		return nil, err
	}

	c.state.TotalFiles = info.SourceFiles
	c.state.TotalSize = info.SourceSize
	return info, nil
}

func (c *Copier) GetEntries() []models.FileEntry {
	return c.fileEntries
}

func (c *Copier) State() *models.CopyState {
	return c.state
}

func (c *Copier) Execute(resumeCopied int, resumeSize int64) *models.CopyState {
	c.state.CopiedFiles = resumeCopied
	c.state.CopiedSize = resumeSize

	for i, entry := range c.fileEntries {
		if i < resumeCopied {
			continue
		}

		for {
			if !c.IsPaused() {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}

		if entry.Size == 0 {
			c.ensureDir(entry.DestPath)
			if err := copyFileZero(entry); err != nil {
				c.state.FailedFiles++
				entry.Failed = true
				entry.FailReason = err.Error()
				c.logger.LogFailed(entry.RelPath, err.Error())
			} else {
				entry.Copied = true
				c.state.CopiedFiles++
				c.state.CopiedSize += entry.Size
				c.logger.LogCopy(entry.RelPath, entry.Size)
			}
		} else {
			c.ensureDir(entry.DestPath)

			retries := 3
			var copyErr error
			for r := 0; r < retries; r++ {
				copyErr = copyFile(entry)
				if copyErr == nil {
					break
				}
				time.Sleep(time.Duration(r+1) * 500 * time.Millisecond)
			}

			if copyErr != nil {
				c.state.FailedFiles++
				entry.Failed = true
				entry.FailReason = copyErr.Error()
				c.logger.LogFailed(entry.RelPath, copyErr.Error())
			} else {
				entry.Copied = true
				c.state.CopiedFiles++
				c.state.CopiedSize += entry.Size
				c.logger.LogCopy(entry.RelPath, entry.Size)

				if c.verify {
					srcHash, err1 := hasher.HashFile(entry.SourcePath)
					dstHash, err2 := hasher.HashFile(entry.DestPath)
					ok := err1 == nil && err2 == nil && srcHash == dstHash
					c.logger.LogVerify(entry.RelPath, ok)
					if !ok {
						entry.FailReason = "checksum mismatch"
					}
				}
			}
		}

		if c.onProgress != nil {
			c.onProgress(c.state.CopiedFiles, c.state.CopiedSize)
		}
	}

	c.state.CompletedAt = time.Now()
	c.state.Files = c.fileEntries
	return c.state
}

func copyFile(entry models.FileEntry) error {
	src, err := os.Open(entry.SourcePath)
	if err != nil {
		return err
	}
	defer src.Close()

	dst, err := os.Create(entry.DestPath)
	if err != nil {
		return err
	}
	defer dst.Close()

	_, err = io.Copy(dst, src)
	if err != nil {
		return err
	}

	return dst.Sync()
}

func copyFileZero(entry models.FileEntry) error {
	f, err := os.Create(entry.DestPath)
	if err != nil {
		return err
	}
	return f.Close()
}

func (c *Copier) ensureDir(path string) {
	dir := filepath.Dir(path)
	os.MkdirAll(dir, 0755)
}

type Checkpoint struct {
	Source       string          `json:"source"`
	Destination  string          `json:"destination"`
	CopiedFiles  int             `json:"copied_files"`
	CopiedSize   int64           `json:"copied_size"`
	TotalFiles   int             `json:"total_files"`
	TotalSize    int64           `json:"total_size"`
	VerifyHash   bool            `json:"verify_hash"`
	SavedAt      time.Time       `json:"saved_at"`
	Entries      []models.FileEntry `json:"entries"`
}

const checkpointFile = ".copy_checkpoint.json"

func SaveCheckpoint(state *models.CopyState, entries []models.FileEntry) error {
	cp := Checkpoint{
		Source:      state.Source,
		Destination: state.Destination,
		CopiedFiles: state.CopiedFiles,
		CopiedSize:  state.CopiedSize,
		TotalFiles:  state.TotalFiles,
		TotalSize:   state.TotalSize,
		VerifyHash:  state.VerifyHash,
		SavedAt:     time.Now(),
		Entries:      entries,
	}

	data, err := json.MarshalIndent(cp, "", "  ")
	if err != nil {
		return err
	}

	path := filepath.Join(state.Destination, checkpointFile)
	return os.WriteFile(path, data, 0644)
}

func LoadCheckpoint(dst string) (*Checkpoint, error) {
	path := filepath.Join(dst, checkpointFile)
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var cp Checkpoint
	if err := json.Unmarshal(data, &cp); err != nil {
		return nil, err
	}
	return &cp, nil
}

func RemoveCheckpoint(dst string) error {
	path := filepath.Join(dst, checkpointFile)
	return os.Remove(path)
}

func CheckpointExists(dst string) bool {
	path := filepath.Join(dst, checkpointFile)
	_, err := os.Stat(path)
	return err == nil
}

func FormatBytes(bytes int64) string {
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
