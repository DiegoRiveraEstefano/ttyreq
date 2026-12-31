package tui

import "github.com/DiegoRiveraEstefano/ttyreq/internal/domain"

type requestExecutedMsg struct {
	execID int64
	result *domain.ExecutionResult
}

type responseSavedMsg struct {
	path string
	err  error
}

type logsLoadedMsg struct {
	entries []domain.ResponseLogEntry
	err     error
}

type logEntryReadMsg struct {
	entry *domain.ResponseLogEntry
	err   error
}

type toastMsg struct {
	text  string
	isErr bool
}
