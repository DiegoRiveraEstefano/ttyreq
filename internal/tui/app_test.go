package tui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/DiegoRiveraEstefano/ttyreq/internal/application"
	"github.com/DiegoRiveraEstefano/ttyreq/internal/domain"
	"github.com/DiegoRiveraEstefano/ttyreq/internal/infrastructure/assertions"
	"github.com/DiegoRiveraEstefano/ttyreq/internal/infrastructure/httpclient"
	"github.com/DiegoRiveraEstefano/ttyreq/internal/infrastructure/logger"
	"github.com/DiegoRiveraEstefano/ttyreq/internal/infrastructure/scripting"
	"github.com/DiegoRiveraEstefano/ttyreq/internal/infrastructure/storage"
	"github.com/DiegoRiveraEstefano/ttyreq/internal/infrastructure/template"
)

func newTestApp(t *testing.T, serverURL string) *App {
	t.Helper()
	root := t.TempDir()
	repo := storage.NewFileRepository(root)
	wsSvc := application.NewWorkspaceService(repo)
	ws, err := wsSvc.EnsureInitialized()
	if err != nil {
		t.Fatal(err)
	}
	// Point dev environment at httptest server.
	env, err := wsSvc.GetEnvironment("default", "starter", "dev")
	if err != nil {
		t.Fatal(err)
	}
	for i := range env.Variables {
		if env.Variables[i].Key == "base_url" {
			env.Variables[i].Value = serverURL
		}
	}
	if err := wsSvc.SaveEnvironment(env); err != nil {
		t.Fatal(err)
	}

	reqSvc := application.NewRequestService(repo)
	resolver := template.NewResolver()
	httpExec := httpclient.NewClient(5 * time.Second)
	eng := scripting.NewLuaEngine(2 * time.Second)
	eval := assertions.NewEvaluator(resolver)
	fileLog := logger.NewFileLogger(root, ws.Logging.Dir, ws.Logging.MaxBodyBytes)
	execSvc := application.NewExecutionService(repo, wsSvc, resolver, httpExec, eng, eval, fileLog)
	return NewApp(ws, wsSvc, reqSvc, execSvc)
}

func TestAppRenderSizesModalsAndExecution(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"args":{"client":"ttyreq"},"ok":true}`))
	}))
	defer srv.Close()

	app := newTestApp(t, srv.URL)

	// Render at small (80x24) and standard (140x40) sizes without panic.
	m, _ := app.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	app = m.(*App)
	v := app.View()
	if !v.AltScreen || !strings.Contains(v.Content, "ttyreq") {
		t.Fatalf("unexpected 80x24 view: altScreen=%v len=%d", v.AltScreen, len(v.Content))
	}

	m, _ = app.Update(tea.WindowSizeMsg{Width: 140, Height: 40})
	app = m.(*App)
	v = app.View()
	if !strings.Contains(v.Content, "Health GET") {
		t.Fatalf("expected starter request Health GET in sidebar")
	}

	// Open & close Help modal.
	m, _ = app.Update(tea.KeyPressMsg{Code: '?', Text: "?"})
	app = m.(*App)
	if app.modal.kind != modalHelp || !strings.Contains(app.View().Content, "Keybindings") {
		t.Fatalf("expected help modal open")
	}
	m, _ = app.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	app = m.(*App)
	if app.modal.kind != modalNone {
		t.Fatalf("expected help modal closed")
	}

	// Search filtering.
	app.sidebar.search.SetValue("echo")
	app.applyFilter("")
	if sel := app.sidebar.SelectedRequest(); sel == nil || sel.Slug != "echo-post" {
		t.Fatalf("expected echo-post after filter, got %+v", sel)
	}
	app.sidebar.search.SetValue("")
	app.applyFilter("examples/health-get")

	// Execute active request via Bubble Tea Cmd.
	cmd := app.sendActiveRequest()
	if cmd == nil {
		t.Fatalf("expected non-nil execution command")
	}
	// Run directly via ExecutionService test path (batch wraps spinner + exec).
	msg := requestExecutedMsg{
		execID: app.execID,
		result: app.execSvc.ExecuteRequest(t.Context(), app.reqPane.SyncBeforeSave(), app.ws.ActiveEnv, false),
	}
	m, _ = app.Update(msg)
	app = m.(*App)
	if app.resPane.result == nil || app.resPane.result.Response == nil || app.resPane.result.Response.StatusCode != 200 {
		t.Fatalf("expected HTTP 200 result, got %+v", app.resPane.result)
	}
	passed, failed := app.resPane.result.TestCounts()
	if passed != 4 || failed != 0 {
		t.Fatalf("expected 4 passed tests (3 asserts + 1 lua), got %d/%d tests=%+v", passed, failed, app.resPane.result.Tests)
	}

	// Ensure response view renders status badge cleanly.
	if !strings.Contains(app.View().Content, "200") {
		t.Fatalf("expected status 200 in rendered view")
	}

	// Verify open Orgs/Projects/Envs/Middlewares modals don't panic.
	for _, key := range []rune{'O', 'P', 'E', 'M'} {
		m, _ = app.Update(tea.KeyPressMsg{Code: key, Text: string(key)})
		app = m.(*App)
		_ = app.View()
		m, _ = app.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
		app = m.(*App)
	}

	// Verify domain reference compiles cleanly (no unused warnings).
	_ = domain.MethodGET
}
