package models

import "time"

type FileEntry struct {
	SourcePath      string
	DestPath        string
	Size            int64
	ModTime         time.Time
	RelPath         string
	Checksum        uint64
	Copied          bool
	Skipped         bool
	Failed          bool
	FailReason      string
}

type CopyState struct {
	Source       string
	Destination  string
	TotalFiles   int
	TotalSize    int64
	CopiedFiles  int
	CopiedSize   int64
	SkippedFiles int
	FailedFiles  int
	StartedAt    time.Time
	CompletedAt  time.Time
	VerifyHash   bool
	Files        []FileEntry
}

type CopyResult struct {
	Total      int
	Copied     int
	Skipped    int
	Failed     int
	TotalSize  int64
	Duration   time.Duration
	LogPath    string
}

type SpaceInfo struct {
	SourceSize     int64
	FreeSpace      int64
	Sufficient     bool
	SourceFiles    int
	SourceDirs     int
}

type DriveInfo struct {
	Path       string
	Label      string
	FreeBytes  uint64
	TotalBytes uint64
}
