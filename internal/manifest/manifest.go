package manifest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

type ManifestFile struct {
	RelPath string `json:"rel_path"`
	Size    int64  `json:"size"`
	ModTime string `json:"mod_time"`
	XXHash  uint64 `json:"xxhash"`
}

type Manifest struct {
	Source      string         `json:"source"`
	Destination string         `json:"destination"`
	CreatedAt   string         `json:"created_at"`
	TotalFiles  int            `json:"total_files"`
	TotalBytes  int64          `json:"total_bytes"`
	Files       []ManifestFile `json:"files"`
}

type VerificationResult struct {
	RelPath      string `json:"rel_path"`
	ExpectedHash uint64 `json:"expected_hash"`
	ActualHash   uint64 `json:"actual_hash"`
	Passed       bool   `json:"passed"`
	Action       string `json:"action,omitempty"`
}

type ComplianceReport struct {
	Status      string               `json:"status"`
	Source      string               `json:"source"`
	Destination string               `json:"destination"`
	CreatedAt   string               `json:"created_at"`
	TotalFiles  int                  `json:"total_files"`
	TotalBytes  int64                `json:"total_bytes"`
	Copied      int                  `json:"copied"`
	Verified    int                  `json:"verified"`
	Failed      int                  `json:"failed"`
	Missing     int                  `json:"missing"`
	Duration    string               `json:"duration"`
	Results     []VerificationResult `json:"results"`
}

func SaveManifest(m *Manifest, destDir string) error {
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(destDir, ".copy-manifest.json")
	return os.WriteFile(path, data, 0644)
}

func LoadManifest(destDir string) (*Manifest, error) {
	path := filepath.Join(destDir, ".copy-manifest.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

func SaveReport(r *ComplianceReport, destDir string) error {
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	name := "copy-report-" + time.Now().Format("2006-01-02-150405") + ".json"
	path := filepath.Join(destDir, name)
	return os.WriteFile(path, data, 0644)
}

func (m *Manifest) FindByPath(relPath string) *ManifestFile {
	for i := range m.Files {
		if m.Files[i].RelPath == relPath {
			return &m.Files[i]
		}
	}
	return nil
}
