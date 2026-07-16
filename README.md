# copy-everything

A smart file copy tool with progress tracking, verification, and resume support.

## Features

- **Interactive CLI** — Friendly prompts with drive detection and path suggestions
- **Progress Bar** — Real-time progress with percentage, bytes copied, and ETA
- **Disk Space Check** — Pre-checks destination space before copying starts
- **Hash Verification** — xxHash checksum verification after each file copy
- **Pause & Resume** — Ctrl+C saves checkpoint, re-run auto-resumes from where it left off
- **Retry Logic** — Automatic 3x retry on transient failures
- **Timestamped Logs** — Detailed log file saved to destination directory
- **Long Path Support** — Handles Windows paths longer than 260 characters

## Installation

### Download

Grab the latest `copy-everything.exe` from [Releases](https://github.com/SmonSisay/copy-everything/releases).

### Build from Source

Requires Go 1.24+

```bash
git clone https://github.com/SmonSisay/copy-everything.git
cd copy-everything
go build -o copy-everything.exe ./cmd/copy/
```

## Usage

```
$ copy-everything.exe

╔══════════════════════════════════════════════╗
║         Welcome to Copy Everything           ║
║   A smart file copy tool with progress       ║
╚══════════════════════════════════════════════╝

  This tool will copy everything from your source
  to your destination with smart progress tracking.

→ Detected drives: C:\, D:\, E:\

  ? Enter source path: E:\Photos
✓ Thank you! Source: E:\Photos

→ Suggested destinations: C:\, D:\, E:\

  ? Enter destination path: D:\Backup

  Got everything I need!

  Source:      E:\Photos
  Destination: D:\Backup

→ Scanning source files and checking disk space...
  Files:       1,247 files, 23 directories
  Total size:  3.2 GB
  Free space:  15.8 GB

✓ Space check passed!

→ Estimated time: ~65s

  Press Enter to continue...
  [████████████████████░░░░░░░░░░] 67% (836/1247) | 2.1 GB/3.2 GB | ETA: 22s

✓ Complete! 1,247 files copied successfully.
→ Log saved to: D:\Backup\copy-log-2026-07-16.log

  Press any key to exit...
```

## Project Structure

```
copy-everything/
├── cmd/copy/main.go              Entry point, interactive prompts
├── internal/
│   ├── copier/core.go            Core copy logic + checkpoint resume
│   ├── hasher/hash.go            xxHash verification
│   ├── logger/logger.go          Timestamped log file
│   ├── progress/progress.go      Progress bar + ETA + welcome banner
│   ├── drives/drives.go          Drive detection + path tips
│   ├── space/space.go            Disk space check (cross-platform)
│   └── models/models.go          Shared types
├── go.mod
└── go.sum
```

## Dependencies

| Package | Purpose |
|---------|---------|
| [fatih/color](https://github.com/fatih/color) | Colored terminal output |
| [schollz/progressbar](https://github.com/schollz/progressbar) | Terminal progress bar |
| [cespare/xxhash](https://github.com/cespare/xxhash) | Fast hash verification |

## How It Works

1. **Welcome** — Green banner with tool description
2. **Source Input** — Enter source path with drive suggestions
3. **Destination Input** — Enter destination path with drive suggestions
4. **Space Check** — Compares source size vs destination free space
5. **Estimate** — Shows estimated time based on file size
6. **Copy** — Recursively copies all files with progress bar
7. **Verify** — xxHash checksum verification for each file
8. **Complete** — Summary with log file path, waits for user to close

## Error Handling

| Scenario | Behavior |
|----------|----------|
| Insufficient space | Aborts with clear message |
| Permission denied | Skips file + logs error |
| File in use | Retries 3x, then skips |
| Invalid path | Re-prompts with friendly message |
| Disk disconnected | Checkpoint saved + error shown |
| Checksum mismatch | Logged as warning |

## License

MIT
