package tui

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/DiegoRiveraEstefano/ttyreq/internal/application"
	"github.com/DiegoRiveraEstefano/ttyreq/internal/domain"
)

const (
	focusSidebar = iota
	focusRequest
	focusResponse
)

// App is the root Bubble Tea v2 model for ttyreq.
type App struct {
	ws       *domain.Workspace
	wsSvc    *application.WorkspaceService
	reqSvc   *application.RequestService
	execSvc  *application.ExecutionService
	onLogCfg func(dir string, maxBytes int)

	keys     keyMap
	width    int
	height   int
	focus    int
	sidebar  sidebar
	reqPane  requestPane
	resPane  responsePane
	modal    modalState
	allReqs  []*domain.Request
	execID   int64
	cancelFn context.CancelFunc
	toast    string
	toastErr bool
}

// NewApp constructs a ready-to-run Bubble Tea v2 application model.
func NewApp(
	ws *domain.Workspace,
	wsSvc *application.WorkspaceService,
	reqSvc *application.RequestService,
	execSvc *application.ExecutionService,
) *App {
	app := &App{
		ws:      ws,
		wsSvc:   wsSvc,
		reqSvc:  reqSvc,
		execSvc: execSvc,
		keys:    defaultKeyMap(),
		width:   120,
		height:  36,
		focus:   focusSidebar,
		sidebar: newSidebar(),
		reqPane: newRequestPane(),
		resPane: newResponsePane(),
		modal:   newModalState(),
	}
	app.reloadRequests("")
	return app
}

// Init implements tea.Model.
func (a *App) Init() tea.Cmd {
	return a.loadSavedLogsCmd()
}

func (a *App) showToast(text string, isErr bool) tea.Cmd {
	a.toast = text
	a.toastErr = isErr
	return nil
}

func (a *App) syncAfterOrgChange() {
	projs, _ := a.wsSvc.ListProjects(a.ws.ActiveOrg)
	if len(projs) > 0 {
		a.ws.ActiveProject = projs[0].Slug
	} else {
		a.ws.ActiveProject = ""
	}
	a.syncAfterProjectChange()
}

func (a *App) syncAfterProjectChange() {
	if a.ws.ActiveProject != "" {
		envs, _ := a.wsSvc.ListEnvironments(a.ws.ActiveOrg, a.ws.ActiveProject)
		if len(envs) > 0 {
			a.ws.ActiveEnv = envs[0].Slug
		} else {
			a.ws.ActiveEnv = ""
		}
	} else {
		a.ws.ActiveEnv = ""
	}
	_ = a.wsSvc.SaveWorkspace(a.ws)
	a.reloadRequests("")
}

func (a *App) reloadRequests(selectRelID string) {
	if a.ws.ActiveOrg == "" || a.ws.ActiveProject == "" {
		a.allReqs = nil
		a.sidebar.SetRequests(nil, "")
		a.reqPane.SetRequest(nil)
		return
	}
	reqs, err := a.reqSvc.ListRequests(a.ws.ActiveOrg, a.ws.ActiveProject)
	if err != nil {
		a.toast = err.Error()
		a.toastErr = true
		return
	}
	a.allReqs = reqs
	a.applyFilter(selectRelID)
}

func (a *App) applyFilter(selectRelID string) {
	if selectRelID == "" {
		if sel := a.sidebar.SelectedRequest(); sel != nil {
			selectRelID = sel.RelID()
		}
	}
	filtered := application.FilterRequests(a.allReqs, a.sidebar.CurrentFilter())
	a.sidebar.SetRequests(filtered, selectRelID)
	sel := a.sidebar.SelectedRequest()
	if sel == nil {
		a.reqPane.SetRequest(nil)
		return
	}
	if a.reqPane.req == nil || a.reqPane.req.RelID() != sel.RelID() || a.reqPane.req.ProjectSlug != sel.ProjectSlug {
		a.reqPane.SetRequest(sel)
	}
}

func (a *App) loadSavedLogsCmd() tea.Cmd {
	org, proj := a.ws.ActiveOrg, a.ws.ActiveProject
	return func() tea.Msg {
		entries, err := a.execSvc.ListResponseLogs(org, proj, "", 50)
		return logsLoadedMsg{entries: entries, err: err}
	}
}

func (a *App) sendActiveRequest() tea.Cmd {
	if a.reqPane.req == nil {
		return a.showToast("No request selected", true)
	}
	if a.cancelFn != nil {
		a.cancelFn()
	}
	req := a.reqPane.SyncBeforeSave()
	envSlug := a.ws.ActiveEnv
	saveLog := a.ws.Logging.Enabled
	ctx, cancel := context.WithCancel(context.Background())
	a.cancelFn = cancel
	a.execID++
	id := a.execID
	a.resPane.loading = true
	a.toast = ""

	execCmd := func() tea.Msg {
		res := a.execSvc.ExecuteRequest(ctx, req, envSlug, saveLog)
		return requestExecutedMsg{execID: id, result: res}
	}
	return tea.Batch(a.resPane.spinner.Tick, execCmd)
}

func (a *App) saveActiveRequest() tea.Cmd {
	if a.reqPane.req == nil {
		return nil
	}
	req := a.reqPane.SyncBeforeSave()
	if err := a.reqSvc.SaveRequest(req); err != nil {
		return a.showToast("Save failed: "+err.Error(), true)
	}
	a.reqPane.dirty = false
	a.reloadRequests(req.RelID())
	return a.showToast("Saved "+req.RelID()+".ttyreq", false)
}

func (a *App) saveCurrentResponseLog() tea.Cmd {
	if a.resPane.result == nil || a.resPane.result.Response == nil {
		return a.showToast("No response to save", true)
	}
	res := a.resPane.result
	org, proj, env := a.ws.ActiveOrg, a.ws.ActiveProject, a.ws.ActiveEnv
	return func() tea.Msg {
		path, err := a.execSvc.SaveResponseLog(res, org, proj, env)
		return responseSavedMsg{path: path, err: err}
	}
}

// Update implements tea.Model.
func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch m := msg.(type) {
	case tea.WindowSizeMsg:
		a.width = m.Width
		a.height = m.Height
		return a, nil

	case requestExecutedMsg:
		if m.execID != a.execID {
			return a, nil
		}
		a.cancelFn = nil
		a.resPane.SetResult(m.result)
		if m.result.Error != nil {
			a.toast = m.result.Error.Error()
			a.toastErr = true
			return a, nil
		}
		// Apply any env.set mutations back to active env in memory (and persist? Notify user).
		if len(m.result.UpdatedEnvVars) > 0 && a.ws.ActiveEnv != "" {
			if env, err := a.wsSvc.GetEnvironment(a.ws.ActiveOrg, a.ws.ActiveProject, a.ws.ActiveEnv); err == nil {
				for k, v := range m.result.UpdatedEnvVars {
					updated := false
					for i := range env.Variables {
						if env.Variables[i].Key == k {
							env.Variables[i].Value = v
							updated = true
							break
						}
					}
					if !updated {
						env.Variables = append(env.Variables, domain.KeyValue{Key: k, Value: v, Enabled: true})
					}
				}
				_ = a.wsSvc.SaveEnvironment(env)
			}
		}
		passed, failed := m.result.TestCounts()
		if passed+failed > 0 {
			a.toast = fmt.Sprintf("HTTP %d — %d/%d tests passed", m.result.Response.StatusCode, passed, passed+failed)
			a.toastErr = failed > 0
		} else {
			a.toast = fmt.Sprintf("HTTP %d (%dms)", m.result.Response.StatusCode, m.result.Response.Duration.Milliseconds())
			a.toastErr = false
		}
		if m.result.SavedLogPath != "" {
			return a, a.loadSavedLogsCmd()
		}
		return a, nil

	case responseSavedMsg:
		if m.err != nil {
			return a, a.showToast("Log save failed: "+m.err.Error(), true)
		}
		a.toast = "Response saved: " + m.path
		a.toastErr = false
		return a, a.loadSavedLogsCmd()

	case logsLoadedMsg:
		if m.err == nil {
			a.resPane.SetSavedLogs(m.entries)
		}
		return a, nil

	case logEntryReadMsg:
		if m.err != nil {
			return a, a.showToast("Failed to read snapshot: "+m.err.Error(), true)
		}
		a.resPane.SetPreviewLog(m.entry)
		return a, nil

	case toastMsg:
		a.toast = m.text
		a.toastErr = m.isErr
		return a, nil
	}

	// Route spinner ticks to response pane whenever loading.
	if a.resPane.loading {
		if _, ok := msg.(tea.KeyPressMsg); !ok {
			return a, a.resPane.Update(msg)
		}
	}

	if km, ok := msg.(tea.KeyPressMsg); ok {
		switch km.String() {
		case "ctrl+c", "ctrl+q":
			if a.cancelFn != nil {
				a.cancelFn()
			}
			return a, tea.Quit
		case "ctrl+x":
			if a.cancelFn != nil {
				a.cancelFn()
				a.cancelFn = nil
				a.resPane.loading = false
				return a, a.showToast("Request cancelled", true)
			}
		case "ctrl+r":
			return a, a.sendActiveRequest()
		case "ctrl+s":
			if a.modal.kind == modalNone {
				return a, a.saveActiveRequest()
			}
		case "ctrl+1":
			if a.modal.kind == modalNone {
				a.reqPane.ExitEdit()
				a.sidebar.StopSearch()
				a.focus = focusSidebar
				return a, nil
			}
		case "ctrl+2":
			if a.modal.kind == modalNone {
				a.sidebar.StopSearch()
				a.focus = focusRequest
				return a, nil
			}
		case "ctrl+3":
			if a.modal.kind == modalNone {
				a.reqPane.ExitEdit()
				a.sidebar.StopSearch()
				a.focus = focusResponse
				return a, nil
			}
		}
	}

	// Modal intercepts all input while open.
	if a.modal.kind != modalNone {
		return a, a.updateModal(msg)
	}

	// If actively typing inside a pane editor, route directly there first.
	if a.focus == focusSidebar && a.sidebar.searching {
		if km, ok := msg.(tea.KeyPressMsg); ok && (km.String() == "esc" || km.String() == "enter") {
			if km.String() == "esc" {
				a.sidebar.search.SetValue("")
				a.applyFilter("")
			}
			a.sidebar.StopSearch()
			return a, nil
		}
		cmd, changed := a.sidebar.UpdateSearch(msg)
		if changed {
			a.applyFilter("")
		}
		return a, cmd
	}
	if a.focus == focusRequest && a.reqPane.IsEditing() {
		return a, a.reqPane.Update(msg)
	}

	// Global navigation shortcuts (when not typing inside an editor).
	if km, ok := msg.(tea.KeyPressMsg); ok {
		switch km.String() {
		case "tab":
			a.focus = (a.focus + 1) % 3
			return a, nil
		case "shift+tab":
			a.focus = (a.focus + 2) % 3
			return a, nil
		case "?":
			a.openHelpModal()
			return a, nil
		case "O":
			a.openOrgsModal()
			return a, nil
		case "P":
			a.openProjectsModal()
			return a, nil
		case "E":
			a.openEnvsModal()
			return a, nil
		case "M":
			a.openMiddlewaresModal()
			return a, nil
		case "L":
			a.ws.Logging.Enabled = !a.ws.Logging.Enabled
			_ = a.wsSvc.SaveWorkspace(a.ws)
			if a.ws.Logging.Enabled {
				return a, a.showToast("Auto-logging enabled ("+a.ws.Logging.Dir+")", false)
			}
			return a, a.showToast("Auto-logging disabled", false)
		case "w":
			return a, a.saveCurrentResponseLog()
		}
	}

	switch a.focus {
	case focusSidebar:
		if km, ok := msg.(tea.KeyPressMsg); ok {
			switch km.String() {
			case "j", "down":
				a.sidebar.MoveDown()
				if sel := a.sidebar.SelectedRequest(); sel != nil {
					a.reqPane.SetRequest(sel)
				}
			case "k", "up":
				a.sidebar.MoveUp()
				if sel := a.sidebar.SelectedRequest(); sel != nil {
					a.reqPane.SetRequest(sel)
				}
			case "enter":
				a.focus = focusRequest
			case "/":
				return a, a.sidebar.StartSearch()
			case "f":
				a.sidebar.CycleMethod()
				a.applyFilter("")
			case "n":
				return a, a.openNewRequestModal()
			case "c":
				return a, a.openCloneRequestModal()
			case "m":
				return a, a.openMoveRequestModal()
			case "r":
				return a, a.openRenameRequestModal()
			case "d":
				a.openConfirmDeleteModal()
			}
		}
		return a, nil

	case focusRequest:
		return a, a.reqPane.Update(msg)

	case focusResponse:
		if km, ok := msg.(tea.KeyPressMsg); ok && a.resPane.tab == resTabSaved {
			switch km.String() {
			case "enter":
				if entry := a.resPane.SelectedSavedLog(); entry != nil {
					path := entry.LogFilePath
					return a, func() tea.Msg {
						full, err := a.execSvc.ReadResponseLog(path)
						return logEntryReadMsg{entry: full, err: err}
					}
				}
			case "R":
				return a, a.loadSavedLogsCmd()
			}
		}
		return a, a.resPane.Update(msg)
	}

	return a, nil
}

// View implements tea.Model returning a declarative Bubble Tea v2 tea.View.
func (a *App) View() tea.View {
	w := max(60, a.width)
	h := max(18, a.height)

	topBar := a.renderTopBar(w)
	statusBar := a.renderStatusBar(w)

	mainH := max(10, h-2)
	sideW := max(22, min(32, w/4))
	rightW := max(30, w-sideW-2)

	var right string
	if w >= 110 {
		reqW := rightW / 2
		resW := rightW - reqW - 1
		reqView := a.reqPane.View(reqW, mainH, a.focus == focusRequest)
		resView := a.resPane.View(resW, mainH, a.focus == focusResponse)
		right = lipgloss.JoinHorizontal(lipgloss.Top, reqView, resView)
	} else {
		reqH := mainH / 2
		resH := mainH - reqH
		reqView := a.reqPane.View(rightW, reqH, a.focus == focusRequest)
		resView := a.resPane.View(rightW, resH, a.focus == focusResponse)
		right = lipgloss.JoinVertical(lipgloss.Left, reqView, resView)
	}

	sideView := a.sidebar.View(sideW, mainH, a.focus == focusSidebar, a.dirtyRelID())
	body := lipgloss.JoinHorizontal(lipgloss.Top, sideView, right)

	screen := lipgloss.JoinVertical(lipgloss.Left, topBar, body, statusBar)
	if a.modal.kind != modalNone {
		screen = a.viewModal(w, h)
	}

	v := tea.NewView(screen)
	v.AltScreen = true
	return v
}

func (a *App) dirtyRelID() string {
	if a.reqPane.dirty && a.reqPane.req != nil {
		return a.reqPane.req.RelID()
	}
	return ""
}

func (a *App) renderTopBar(w int) string {
	logBadge := styleChip.Render("L:log off")
	if a.ws.Logging.Enabled {
		logBadge = styleChipOK.Render("L:log ON")
	}
	left := strings.Join([]string{
		styleTitle.Render("ttyreq"),
		styleChip.Render("O:" + emptyDash(a.ws.ActiveOrg)),
		styleChip.Render("P:" + emptyDash(a.ws.ActiveProject)),
		styleChipWarn.Render("E:" + emptyDash(a.ws.ActiveEnv)),
		styleChip.Render("M:mw"),
		logBadge,
	}, " ")
	right := styleMuted.Render("? help  ctrl+q quit")
	gap := max(1, w-lipgloss.Width(left)-lipgloss.Width(right)-2)
	return styleTopBar.Width(w).Render(left + strings.Repeat(" ", gap) + right)
}

func (a *App) renderStatusBar(w int) string {
	if a.toast != "" {
		if a.toastErr {
			return styleToastErr.Width(w).Render(truncateStr(a.toast, w-2))
		}
		return styleToastOK.Width(w).Render(truncateStr(a.toast, w-2))
	}
	hints := "tab pane  ctrl+r send  ctrl+s save  O orgs  P projects  E envs  M middlewares  w save resp  ? help"
	return styleStatusBar.Width(w).Render(truncateStr(hints, w-2))
}

func emptyDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
