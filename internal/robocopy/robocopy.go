package robocopy

import (
	"fmt"
	"os/exec"
	"strings"
)

type Result struct {
	ExitCode    int
	FilesCopied int
	Output      string
}

func Execute(src, dst string, threads int) (*Result, error) {
	args := buildArgs(src, dst, threads)

	cmd := exec.Command("robocopy", args...)
	output, err := cmd.CombinedOutput()

	exitCode := 0
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
		} else {
			return nil, fmt.Errorf("failed to run robocopy: %w", err)
		}
	}

	result := &Result{
		ExitCode:    exitCode,
		FilesCopied: countCopiedFiles(string(output)),
		Output:      string(output),
	}

	return result, nil
}

func buildArgs(src, dst string, threads int) []string {
	args := []string{
		src,
		dst,
		"/E",
		"/MT:" + fmt.Sprintf("%d", threads),
		"/J",
		"/R:1",
		"/W:1",
		"/COPY:DAT",
		"/DCOPY:T",
		"/NP",
		"/XO",
		"/LOG:nul",
	}

	return args
}

func countCopiedFiles(output string) int {
	count := 0
	for _, line := range strings.Split(output, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "New File") || strings.HasPrefix(trimmed, "Newer File") {
			count++
		}
	}
	return count
}

func IsSuccess(exitCode int) bool {
	return exitCode >= 0 && exitCode <= 7
}

func IsNoFilesCopied(exitCode int) bool {
	return exitCode == 8
}

func Description(exitCode int) string {
	switch {
	case exitCode == 0:
		return "No files were copied (source and destination are identical)"
	case exitCode >= 1 && exitCode <= 7:
		return fmt.Sprintf("Copy completed successfully (exit code %d)", exitCode)
	case exitCode == 8:
		return "No files were copied — check source/destination paths"
	case exitCode >= 9 && exitCode <= 15:
		return "Copy failed — access denied or invalid paths"
	case exitCode == 16:
		return "Copy failed — fatal error, no files were copied"
	default:
		return fmt.Sprintf("Unexpected exit code: %d", exitCode)
	}
}
