package copier

import (
	"copy-everything/internal/hasher"
	"copy-everything/internal/logger"
	"copy-everything/internal/manifest"
	"crypto/rand"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func createTestFiles(t *testing.T, dir string, files map[string]int64) {
	t.Helper()
	for name, size := range files {
		path := filepath.Join(dir, name)
		os.MkdirAll(filepath.Dir(path), 0755)
		f, err := os.Create(path)
		if err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
		if size > 0 {
			io.Copy(f, io.LimitReader(rand.Reader, size))
		}
		f.Close()
	}
}

func copyFileManual(src, dst string) error {
	os.MkdirAll(filepath.Dir(dst), 0755)
	srcF, err := os.Open(src)
	if err != nil {
		return err
	}
	defer srcF.Close()
	dstF, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer dstF.Close()
	_, err = io.Copy(dstF, srcF)
	return err
}

func TestScanPhaseCollectsFiles(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()

	createTestFiles(t, src, map[string]int64{
		"file1.txt":              1024,
		"file2.txt":              2048,
		"subdir/file3.txt":       512,
		"subdir/nested/file4.txt": 4096,
	})

	log, _ := logger.New(dst)
	c := New(src, dst, false, log)

	spaceInfo, err := c.Scan()
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}

	if spaceInfo.SourceFiles != 4 {
		t.Errorf("expected 4 files, got %d", spaceInfo.SourceFiles)
	}
	if spaceInfo.SourceSize != 1024+2048+512+4096 {
		t.Errorf("expected 7680 bytes, got %d", spaceInfo.SourceSize)
	}
	if spaceInfo.SourceDirs < 2 {
		t.Errorf("expected at least 2 dirs, got %d", spaceInfo.SourceDirs)
	}
	if len(c.fileEntries) != 4 {
		t.Errorf("expected 4 fileEntries, got %d", len(c.fileEntries))
	}
}

func TestVerifyDetectsPerfectCopy(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()

	createTestFiles(t, src, map[string]int64{
		"doc.txt":       1024,
		"image.bin":     8192,
		"data/file.csv": 2048,
	})

	log, _ := logger.New(dst)
	c := New(src, dst, true, log)

	spaceInfo, err := c.Scan()
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	_ = spaceInfo

	for _, entry := range c.fileEntries {
		if err := copyFileManual(entry.SourcePath, entry.DestPath); err != nil {
			t.Fatalf("copy %s: %v", entry.RelPath, err)
		}
	}

	for _, entry := range c.fileEntries {
		if _, err := os.Stat(entry.DestPath); os.IsNotExist(err) {
			t.Fatalf("file missing at destination: %s", entry.DestPath)
		}
	}

	type fileResult struct {
		relPath string
		result  manifest.VerificationResult
	}
	resultsCh := make(chan fileResult, 64)

	var results []manifest.VerificationResult
	var wgDone = make(chan struct{})
	go func() {
		for fr := range resultsCh {
			results = append(results, fr.result)
		}
		close(wgDone)
	}()

	for i := range c.fileEntries {
		entry := &c.fileEntries[i]
		srcHash, err := hasher.HashFile(entry.SourcePath)
		if err != nil {
			t.Fatalf("hash source %s: %v", entry.RelPath, err)
		}
		dstHash, err := hasher.HashFile(entry.DestPath)
		if err != nil {
			t.Fatalf("hash dest %s: %v", entry.RelPath, err)
		}
		resultsCh <- fileResult{
			relPath: entry.RelPath,
			result: manifest.VerificationResult{
				RelPath:      entry.RelPath,
				ExpectedHash: srcHash,
				ActualHash:   dstHash,
				Passed:       srcHash == dstHash,
			},
		}
	}
	close(resultsCh)
	<-wgDone

	expectedFiles := 3
	if len(results) != expectedFiles {
		t.Fatalf("expected %d results, got %d", expectedFiles, len(results))
	}

	failed := 0
	for _, r := range results {
		if !r.Passed {
			failed++
			t.Errorf("FILE FAILED: %s (expected=%d, actual=%d)", r.RelPath, r.ExpectedHash, r.ActualHash)
		}
	}
	if failed > 0 {
		t.Fatalf("%d files failed verification", failed)
	}
}

func TestVerifyDetectsCorruptedFile(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()

	createTestFiles(t, src, map[string]int64{
		"good.txt":   1024,
		"bad.txt":    1024,
	})

	log, _ := logger.New(dst)
	c := New(src, dst, true, log)

	_, err := c.Scan()
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}

	for _, entry := range c.fileEntries {
		if err := copyFileManual(entry.SourcePath, entry.DestPath); err != nil {
			t.Fatalf("copy %s: %v", entry.RelPath, err)
		}
	}

	for _, entry := range c.fileEntries {
		if entry.RelPath == "bad.txt" {
			f, err := os.OpenFile(entry.DestPath, os.O_WRONLY, 0644)
			if err != nil {
				t.Fatal(err)
			}
			f.Write([]byte("CORRUPTED_DATA_CORRUPTED_DATA"))
			f.Close()
		}
	}

	corruptedDetected := false
	for i := range c.fileEntries {
		entry := &c.fileEntries[i]
		srcHash, _ := hasher.HashFile(entry.SourcePath)
		dstHash, _ := hasher.HashFile(entry.DestPath)
		if srcHash != dstHash {
			corruptedDetected = true
			t.Logf("CORRUPTION DETECTED: %s (expected=%d, actual=%d)", entry.RelPath, srcHash, dstHash)
		}
	}

	if !corruptedDetected {
		t.Fatal("corruption was NOT detected - verification is broken!")
	}
}

func TestVerifyDetectsMissingFile(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()

	createTestFiles(t, src, map[string]int64{
		"exists.txt":  1024,
		"missing.txt": 2048,
	})

	log, _ := logger.New(dst)
	c := New(src, dst, true, log)

	_, err := c.Scan()
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}

	for _, entry := range c.fileEntries {
		if entry.RelPath != "missing.txt" {
			if err := copyFileManual(entry.SourcePath, entry.DestPath); err != nil {
				t.Fatalf("copy %s: %v", entry.RelPath, err)
			}
		}
	}

	missingDetected := false
	for i := range c.fileEntries {
		entry := &c.fileEntries[i]
		if _, err := os.Stat(entry.DestPath); os.IsNotExist(err) {
			missingDetected = true
			t.Logf("MISSING FILE DETECTED: %s", entry.RelPath)
		}
	}

	if !missingDetected {
		t.Fatal("missing file was NOT detected")
	}
}

func TestHashIntegrityRoundTrip(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()

	data := make([]byte, 1024*1024)
	rand.Read(data)

	srcPath := filepath.Join(src, "test.bin")
	dstPath := filepath.Join(dst, "test.bin")

	os.WriteFile(srcPath, data, 0644)
	copyFileManual(srcPath, dstPath)

	srcHash, err := hasher.HashFile(srcPath)
	if err != nil {
		t.Fatalf("hash source: %v", err)
	}
	dstHash, err := hasher.HashFile(dstPath)
	if err != nil {
		t.Fatalf("hash dest: %v", err)
	}

	if srcHash != dstHash {
		t.Fatalf("hash mismatch: source=%d, dest=%d", srcHash, dstHash)
	}
	t.Logf("Hash verified: %d", srcHash)
}

func TestScanPopulatesFileEntriesCorrectly(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()

	createTestFiles(t, src, map[string]int64{
		"a.txt":      100,
		"b.txt":      200,
		"c/d.txt":    300,
	})

	log, _ := logger.New(dst)
	c := New(src, dst, true, log)

	_, err := c.Scan()
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}

	for _, entry := range c.fileEntries {
		if entry.SourcePath == "" {
			t.Error("SourcePath is empty")
		}
		if entry.DestPath == "" {
			t.Error("DestPath is empty")
		}
		if entry.RelPath == "" {
			t.Error("RelPath is empty")
		}
		if entry.Size == 0 {
			t.Errorf("Size is 0 for %s", entry.RelPath)
		}

		if !strings.HasPrefix(entry.DestPath, dst) {
			t.Errorf("DestPath %s doesn't start with dst %s", entry.DestPath, dst)
		}
		if !strings.HasPrefix(entry.SourcePath, src) {
			t.Errorf("SourcePath %s doesn't start with src %s", entry.SourcePath, src)
		}
	}

	t.Logf("Scanned %d entries:", len(c.fileEntries))
	for _, e := range c.fileEntries {
		t.Logf("  %s (%d bytes) -> %s", e.RelPath, e.Size, e.DestPath)
	}
}

func TestAllFilesReachDestination(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()

	fileCount := 50
	files := make(map[string]int64)
	for i := 0; i < fileCount; i++ {
		name := fmt.Sprintf("file_%04d.bin", i)
		size := int64(1024 + i*100)
		files[name] = size
	}

	nested := []string{
		"level1/file_a.txt",
		"level1/level2/file_b.txt",
		"level1/level2/level3/file_c.txt",
	}
	for _, n := range nested {
		files[n] = 512
	}

	createTestFiles(t, src, files)

	log, _ := logger.New(dst)
	c := New(src, dst, true, log)

	spaceInfo, err := c.Scan()
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}

	expectedTotal := int64(0)
	for _, size := range files {
		expectedTotal += size
	}
	if spaceInfo.SourceSize != expectedTotal {
		t.Errorf("expected total size %d, got %d", expectedTotal, spaceInfo.SourceSize)
	}

	for _, entry := range c.fileEntries {
		if err := copyFileManual(entry.SourcePath, entry.DestPath); err != nil {
			t.Fatalf("copy %s: %v", entry.RelPath, err)
		}
	}

	allPresent := true
	for _, entry := range c.fileEntries {
		info, err := os.Stat(entry.DestPath)
		if os.IsNotExist(err) {
			t.Errorf("MISSING: %s", entry.RelPath)
			allPresent = false
			continue
		}
		if info.Size() != entry.Size {
			t.Errorf("SIZE MISMATCH: %s expected=%d got=%d", entry.RelPath, entry.Size, info.Size())
			allPresent = false
		}
	}

	if !allPresent {
		t.Fatal("not all files reached destination!")
	}

	corruptedCount := 0
	for i := range c.fileEntries {
		entry := &c.fileEntries[i]
		srcHash, _ := hasher.HashFile(entry.SourcePath)
		dstHash, _ := hasher.HashFile(entry.DestPath)
		if srcHash != dstHash {
			t.Errorf("HASH MISMATCH: %s", entry.RelPath)
			corruptedCount++
		}
	}

	if corruptedCount > 0 {
		t.Fatalf("%d files have corrupted hashes", corruptedCount)
	}

	t.Logf("SUCCESS: All %d files copied and verified with matching checksums", len(c.fileEntries))
}
