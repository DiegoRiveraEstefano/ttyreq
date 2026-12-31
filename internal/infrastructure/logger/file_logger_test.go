package logger

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/DiegoRiveraEstefano/ttyreq/internal/domain"
)

func TestFileLoggerSaveListReadAndTruncate(t *testing.T) {
	root := t.TempDir()
	l := NewFileLogger(root, "logs/responses", 10)

	entry := domain.ResponseLogEntry{
		Timestamp:    time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC),
		OrgSlug:      "acme",
		ProjectSlug:  "api",
		EnvSlug:      "dev",
		RequestID:    "users/list",
		RequestName:  "List Users",
		Method:       "GET",
		URL:          "http://localhost/users",
		StatusCode:   200,
		Status:       "200 OK",
		DurationMs:   42,
		SizeBytes:    20,
		ResponseBody: "0123456789abcdefghij",
		PassedCount:  2,
	}

	path, err := l.Save(entry)
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("log file missing: %v", err)
	}

	list, err := l.List("acme", "api", "", 10)
	if err != nil || len(list) != 1 {
		t.Fatalf("List unexpected: %+v, err=%v", list, err)
	}
	if list[0].ResponseBody != "" {
		t.Fatalf("index entry should omit body, got %q", list[0].ResponseBody)
	}

	readBack, err := l.Read(list[0].LogFilePath)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if !readBack.Truncated || readBack.ResponseBody != "0123456789" {
		t.Fatalf("expected truncated body, got truncated=%v body=%q", readBack.Truncated, readBack.ResponseBody)
	}
	if !strings.Contains(readBack.LogFilePath, "users_list_200.json") {
		t.Fatalf("unexpected filename: %s", readBack.LogFilePath)
	}
}
