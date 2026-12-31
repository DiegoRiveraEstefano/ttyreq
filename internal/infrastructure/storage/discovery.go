package storage

import (
	"os"
	"path/filepath"
)

const WorkspaceFileName = "ttyreq.ttyreq"

// DiscoverWorkspaceDir resolves the workspace directory using precedence:
//  1. Explicit flagDir
//  2. TTYREQ_DIR environment variable
//  3. Current directory (or ancestors up to git root / filesystem root) containing ttyreq.ttyreq
//  4. Default ~/.ttyreq
func DiscoverWorkspaceDir(flagDir string) (string, error) {
	if flagDir != "" {
		return filepath.Abs(flagDir)
	}
	if envDir := os.Getenv("TTYREQ_DIR"); envDir != "" {
		return filepath.Abs(envDir)
	}
	if cwd, err := os.Getwd(); err == nil {
		if found := findUpwardWorkspace(cwd); found != "" {
			return found, nil
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".ttyreq"), nil
}

func findUpwardWorkspace(start string) string {
	dir, err := filepath.Abs(start)
	if err != nil {
		return ""
	}
	for {
		if info, err := os.Stat(filepath.Join(dir, WorkspaceFileName)); err == nil && !info.IsDir() {
			return dir
		}
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return ""
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}
