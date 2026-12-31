package domain

import "time"

// ResolvedRequest is a fully interpolated request ready for HTTP transport and Lua scripts.
type ResolvedRequest struct {
	Method         HTTPMethod
	URL            string
	Headers        map[string]string
	Query          map[string]string
	Body           string
	BodyType       BodyType
	GraphQLVars    string
	Form           []KeyValue
	Multipart      []KeyValue
	Auth           AuthConfig
	UnresolvedVars []string
}

// Clone returns a deep copy of ResolvedRequest.
func (r *ResolvedRequest) Clone() *ResolvedRequest {
	if r == nil {
		return nil
	}
	cp := *r
	cp.Headers = make(map[string]string, len(r.Headers))
	for k, v := range r.Headers {
		cp.Headers[k] = v
	}
	cp.Query = make(map[string]string, len(r.Query))
	for k, v := range r.Query {
		cp.Query[k] = v
	}
	cp.Form = append([]KeyValue(nil), r.Form...)
	cp.Multipart = append([]KeyValue(nil), r.Multipart...)
	cp.UnresolvedVars = append([]string(nil), r.UnresolvedVars...)
	return &cp
}

// Response captures the HTTP response returned by transport or a short-circuit middleware.
type Response struct {
	StatusCode  int
	Status      string
	Proto       string
	Headers     map[string][]string
	Body        []byte
	ContentType string
	Duration    time.Duration
	SizeBytes   int64
	Timestamp   time.Time
}

// TestResult holds the result of a declarative assertion or Lua test().
type TestResult struct {
	Name       string `json:"name"`
	Expression string `json:"expression,omitempty"`
	Passed     bool   `json:"passed"`
	Expected   string `json:"expected,omitempty"`
	Actual     string `json:"actual,omitempty"`
	Message    string `json:"message,omitempty"`
	Source     string `json:"source"` // "assert" | "script"
}

// LogMessage represents a log line emitted during middleware or script execution.
type LogMessage struct {
	Source    string    `json:"source"`
	Level     string    `json:"level"`
	Message   string    `json:"message"`
	Timestamp time.Time `json:"timestamp"`
}

// ScriptState carries mutable execution context through scripts and middlewares.
type ScriptState struct {
	Request        *ResolvedRequest
	Response       *Response
	Env            map[string]string
	Vars           map[string]string
	UpdatedEnvVars map[string]string
	Logs           []LogMessage
	Aborted        bool
	AbortReason    string
}

// AddLog appends a structured log message to the script state.
func (s *ScriptState) AddLog(source, level, message string) {
	s.Logs = append(s.Logs, LogMessage{
		Source:    source,
		Level:     level,
		Message:   message,
		Timestamp: time.Now(),
	})
}

// ExecutionResult is the complete outcome of running a request pipeline.
type ExecutionResult struct {
	Request        *Request
	Resolved       *ResolvedRequest
	Response       *Response
	Tests          []TestResult
	Logs           []LogMessage
	UpdatedEnvVars map[string]string
	SavedLogPath   string
	Error          error
	Duration       time.Duration
}

// TestCounts returns (passed, failed) counts for the execution result.
func (r *ExecutionResult) TestCounts() (passed, failed int) {
	if r == nil {
		return 0, 0
	}
	for _, t := range r.Tests {
		if t.Passed {
			passed++
		} else {
			failed++
		}
	}
	return passed, failed
}

// ResponseLogEntry is persisted to JSON snapshot files and history.jsonl.
type ResponseLogEntry struct {
	Timestamp       time.Time           `json:"timestamp"`
	OrgSlug         string              `json:"org_slug"`
	ProjectSlug     string              `json:"project_slug"`
	EnvSlug         string              `json:"env_slug"`
	RequestID       string              `json:"request_id"`
	RequestName     string              `json:"request_name"`
	Method          string              `json:"method"`
	URL             string              `json:"url"`
	StatusCode      int                 `json:"status_code"`
	Status          string              `json:"status"`
	DurationMs      int64               `json:"duration_ms"`
	SizeBytes       int64               `json:"size_bytes"`
	RequestHeaders  map[string]string   `json:"request_headers,omitempty"`
	RequestBody     string              `json:"request_body,omitempty"`
	ResponseHeaders map[string][]string `json:"response_headers,omitempty"`
	ResponseBody    string              `json:"response_body,omitempty"`
	Truncated       bool                `json:"truncated,omitempty"`
	Tests           []TestResult        `json:"tests,omitempty"`
	PassedCount     int                 `json:"passed_count"`
	FailedCount     int                 `json:"failed_count"`
	LogFilePath     string              `json:"log_file_path"`
}
