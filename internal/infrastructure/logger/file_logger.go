package logger

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"github.com/DiegoRiveraEstefano/ttyreq/internal/domain"
)

var unsafeNameRe = regexp.MustCompile(`[^a-zA-Z0-9_-]+`)

// FileLogger persists response snapshots as JSON files plus a compact history.jsonl index.
type FileLogger struct {
	mu           sync.Mutex
	rootDir      string
	logDir       string
	maxBodyBytes int
}

// NewFileLogger creates a FileLogger writing under rootDir/logDir.
func NewFileLogger(rootDir, logDir string, maxBodyBytes int) *FileLogger {
	if logDir == "" {
		logDir = domain.DefaultLoggingConfig().Dir
	}
	if maxBodyBytes <= 0 {
		maxBodyBytes = domain.DefaultLoggingConfig().MaxBodyBytes
	}
	return &FileLogger{
		rootDir:      rootDir,
		logDir:       logDir,
		maxBodyBytes: maxBodyBytes,
	}
}

// Configure updates log directory and body truncation limit dynamically.
func (l *FileLogger) Configure(logDir string, maxBodyBytes int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if logDir != "" {
		l.logDir = logDir
	}
	if maxBodyBytes > 0 {
		l.maxBodyBytes = maxBodyBytes
	}
}

func (l *FileLogger) baseDir() string {
	if filepath.IsAbs(l.logDir) {
		return l.logDir
	}
	return filepath.Join(l.rootDir, l.logDir)
}

func (l *FileLogger) Save(entry domain.ResponseLogEntry) (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	base := l.baseDir()
	dateDir := filepath.Join(base, entry.Timestamp.Format("2006-01-02"))
	if err := os.MkdirAll(dateDir, 0o755); err != nil {
		return "", err
	}

	if l.maxBodyBytes > 0 && len(entry.ResponseBody) > l.maxBodyBytes {
		entry.ResponseBody = entry.ResponseBody[:l.maxBodyBytes]
		entry.Truncated = true
	}

	safeSlug := unsafeNameRe.ReplaceAllString(strings.ReplaceAll(entry.RequestID, "/", "_"), "-")
	safeSlug = strings.Trim(safeSlug, "-_")
	if safeSlug == "" {
		safeSlug = "request"
	}
	fileName := fmt.Sprintf("%s_%s_%s_%d.json",
		entry.Timestamp.Format("150405.000"),
		strings.ToUpper(entry.Method),
		safeSlug,
		entry.StatusCode,
	)
	fullPath := filepath.Join(dateDir, fileName)
	entry.LogFilePath = fullPath

	pretty, err := json.MarshalIndent(entry, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(fullPath, append(pretty, '\n'), 0o644); err != nil {
		return "", err
	}

	// Write compact index record without full response body to keep listing fast.
	indexEntry := entry
	indexEntry.ResponseBody = ""
	indexEntry.RequestBody = ""
	indexEntry.ResponseHeaders = nil
	indexEntry.RequestHeaders = nil
	line, err := json.Marshal(indexEntry)
	if err != nil {
		return fullPath, err
	}

	histPath := filepath.Join(base, "history.jsonl")
	f, err := os.OpenFile(histPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return fullPath, err
	}
	defer f.Close()
	_, err = f.Write(append(line, '\n'))
	return fullPath, err
}

func (l *FileLogger) List(orgSlug, projectSlug, requestID string, limit int) ([]domain.ResponseLogEntry, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	histPath := filepath.Join(l.baseDir(), "history.jsonl")
	f, err := os.Open(histPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()

	var all []domain.ResponseLogEntry
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var e domain.ResponseLogEntry
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			continue
		}
		if orgSlug != "" && e.OrgSlug != orgSlug {
			continue
		}
		if projectSlug != "" && e.ProjectSlug != projectSlug {
			continue
		}
		if requestID != "" && e.RequestID != requestID {
			continue
		}
		all = append(all, e)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}

	// Reverse chronological order.
	for i, j := 0, len(all)-1; i < j; i, j = i+1, j-1 {
		all[i], all[j] = all[j], all[i]
	}
	if limit > 0 && len(all) > limit {
		all = all[:limit]
	}
	return all, nil
}

func (l *FileLogger) Read(filePath string) (*domain.ResponseLogEntry, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}
	var e domain.ResponseLogEntry
	if err := json.Unmarshal(data, &e); err != nil {
		return nil, err
	}
	e.LogFilePath = filePath
	return &e, nil
}
