package tui

import (
	"fmt"
	"sort"
	"strings"

	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/DiegoRiveraEstefano/ttyreq/internal/domain"
)

const (
	resTabBody = iota
	resTabHeaders
	resTabTests
	resTabLogs
	resTabSaved
)

var resTabNames = []string{"Body", "Headers", "Tests", "Logs", "Saved"}

type responsePane struct {
	tab        int
	pretty     bool
	loading    bool
	spinner    spinner.Model
	result     *domain.ExecutionResult
	vp         viewport.Model
	savedLogs  []domain.ResponseLogEntry
	logCursor  int
	previewLog *domain.ResponseLogEntry
}

func newResponsePane() responsePane {
	sp := spinner.New(
		spinner.WithSpinner(spinner.Dot),
		spinner.WithStyle(lipgloss.NewStyle().Foreground(colorCyan)),
	)
	vp := viewport.New(viewport.WithWidth(40), viewport.WithHeight(10))
	vp.SoftWrap = true
	return responsePane{
		pretty:  true,
		spinner: sp,
		vp:      vp,
	}
}

func (p *responsePane) SetResult(res *domain.ExecutionResult) {
	p.result = res
	p.previewLog = nil
	p.loading = false
	p.refreshViewport()
}

func (p *responsePane) SetSavedLogs(entries []domain.ResponseLogEntry) {
	p.savedLogs = entries
	if p.logCursor >= len(entries) {
		p.logCursor = max(0, len(entries)-1)
	}
}

func (p *responsePane) SelectedSavedLog() *domain.ResponseLogEntry {
	if p.logCursor < 0 || p.logCursor >= len(p.savedLogs) {
		return nil
	}
	return &p.savedLogs[p.logCursor]
}

func (p *responsePane) SetPreviewLog(entry *domain.ResponseLogEntry) {
	p.previewLog = entry
	p.tab = resTabBody
	p.refreshViewport()
}

func (p *responsePane) refreshViewport() {
	switch p.tab {
	case resTabBody:
		p.vp.SetContent(p.renderBodyText())
	case resTabHeaders:
		p.vp.SetContent(p.renderHeadersText())
	case resTabTests:
		p.vp.SetContent(p.renderTestsText())
	case resTabLogs:
		p.vp.SetContent(p.renderLogsText())
	}
	p.vp.GotoTop()
}

func (p *responsePane) renderBodyText() string {
	var raw []byte
	var ct string
	if p.previewLog != nil {
		raw = []byte(p.previewLog.ResponseBody)
		if vals := p.previewLog.ResponseHeaders["Content-Type"]; len(vals) > 0 {
			ct = vals[0]
		}
	} else if p.result != nil {
		if p.result.Error != nil && p.result.Response == nil {
			return styleFail.Render("Error: ") + p.result.Error.Error()
		}
		if p.result.Response == nil {
			return styleMuted.Render("No response body.")
		}
		raw = p.result.Response.Body
		ct = p.result.Response.ContentType
	} else {
		return styleMuted.Render("Press ctrl+r to send the active request.")
	}

	if len(raw) == 0 {
		return styleMuted.Render("(empty response body)")
	}
	if p.pretty && (strings.Contains(strings.ToLower(ct), "json") || looksLikeJSON(raw)) {
		if formatted, ok := prettyJSON(raw); ok {
			return highlightJSON(formatted)
		}
	}
	return string(raw)
}

func looksLikeJSON(b []byte) bool {
	s := strings.TrimSpace(string(b))
	return (strings.HasPrefix(s, "{") && strings.HasSuffix(s, "}")) ||
		(strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]"))
}

func (p *responsePane) renderHeadersText() string {
	var headers map[string][]string
	if p.previewLog != nil {
		headers = p.previewLog.ResponseHeaders
	} else if p.result != nil && p.result.Response != nil {
		headers = p.result.Response.Headers
	}
	if len(headers) == 0 {
		return styleMuted.Render("No response headers.")
	}
	keys := make([]string, 0, len(headers))
	for k := range headers {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var lines []string
	for _, k := range keys {
		lines = append(lines, styleTitle.Render(k)+": "+strings.Join(headers[k], ", "))
	}
	return strings.Join(lines, "\n")
}

func (p *responsePane) renderTestsText() string {
	var tests []domain.TestResult
	if p.previewLog != nil {
		tests = p.previewLog.Tests
	} else if p.result != nil {
		tests = p.result.Tests
	}
	if len(tests) == 0 {
		return styleMuted.Render("No assertions or Lua tests were executed.")
	}
	var lines []string
	for _, t := range tests {
		badge := stylePass.Render("PASS")
		if !t.Passed {
			badge = styleFail.Render("FAIL")
		}
		src := styleMuted.Render("[" + t.Source + "]")
		lines = append(lines, fmt.Sprintf("%s %s %s", badge, src, t.Name))
		if !t.Passed {
			if t.Message != "" {
				lines = append(lines, "     "+styleFail.Render(t.Message))
			}
			if t.Expected != "" || t.Actual != "" {
				lines = append(lines, styleMuted.Render(fmt.Sprintf("     expected=%s  actual=%s", t.Expected, t.Actual)))
			}
		}
	}
	return strings.Join(lines, "\n")
}

func (p *responsePane) renderLogsText() string {
	if p.result == nil {
		return styleMuted.Render("No execution logs yet.")
	}
	var lines []string
	if p.result.Resolved != nil {
		lines = append(lines, styleTitle.Render("Resolved Request:"))
		lines = append(lines, fmt.Sprintf("  %s %s", p.result.Resolved.Method, p.result.Resolved.URL))
		if len(p.result.Resolved.UnresolvedVars) > 0 {
			lines = append(lines, styleWarn.Render("  Unresolved vars: "+strings.Join(p.result.Resolved.UnresolvedVars, ", ")))
		}
		lines = append(lines, "")
	}
	if p.result.SavedLogPath != "" {
		lines = append(lines, stylePass.Render("Saved log: ")+p.result.SavedLogPath, "")
	}
	if len(p.result.UpdatedEnvVars) > 0 {
		lines = append(lines, styleTitle.Render("Updated Env Vars (env.set):"))
		keys := make([]string, 0, len(p.result.UpdatedEnvVars))
		for k := range p.result.UpdatedEnvVars {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			lines = append(lines, fmt.Sprintf("  %s = %s", k, p.result.UpdatedEnvVars[k]))
		}
		lines = append(lines, "")
	}
	if len(p.result.Logs) == 0 {
		lines = append(lines, styleMuted.Render("No script or middleware logs emitted."))
	} else {
		lines = append(lines, styleTitle.Render("Script & Middleware Logs:"))
		for _, entry := range p.result.Logs {
			lvl := styleMuted.Render(entry.Level)
			if entry.Level == "error" {
				lvl = styleFail.Render("error")
			} else if entry.Level == "warn" {
				lvl = styleWarn.Render("warn")
			}
			lines = append(lines, fmt.Sprintf("  [%s] %s %s", entry.Source, lvl, entry.Message))
		}
	}
	return strings.Join(lines, "\n")
}

func (p *responsePane) Update(msg tea.Msg) tea.Cmd {
	if p.loading {
		var cmd tea.Cmd
		p.spinner, cmd = p.spinner.Update(msg)
		return cmd
	}
	if km, ok := msg.(tea.KeyPressMsg); ok {
		switch km.String() {
		case "[":
			p.tab = (p.tab - 1 + len(resTabNames)) % len(resTabNames)
			p.refreshViewport()
			return nil
		case "]":
			p.tab = (p.tab + 1) % len(resTabNames)
			p.refreshViewport()
			return nil
		case "p":
			p.pretty = !p.pretty
			p.refreshViewport()
			return nil
		}
		if p.tab == resTabSaved {
			switch km.String() {
			case "j", "down":
				if p.logCursor < len(p.savedLogs)-1 {
					p.logCursor++
				}
				return nil
			case "k", "up":
				if p.logCursor > 0 {
					p.logCursor--
				}
				return nil
			}
			return nil
		}
	}
	var cmd tea.Cmd
	p.vp, cmd = p.vp.Update(msg)
	return cmd
}

func (p *responsePane) View(width, height int, focused bool) string {
	innerW := max(20, width-2)
	border := stylePaneBorder
	if focused {
		border = stylePaneBorderFocus
	}

	var statusLine string
	switch {
	case p.loading:
		statusLine = p.spinner.View() + " " + styleBold.Render("Sending request...") + " " + styleMuted.Render("(ctrl+x cancel)")
	case p.previewLog != nil:
		statusLine = statusBadge(p.previewLog.StatusCode, p.previewLog.Status) + " " +
			styleChipWarn.Render("SAVED SNAPSHOT") + " " +
			styleMuted.Render(fmt.Sprintf("%dms  %s", p.previewLog.DurationMs, formatBytes(p.previewLog.SizeBytes)))
	case p.result != nil && p.result.Response != nil:
		r := p.result.Response
		passed, failed := p.result.TestCounts()
		testChip := ""
		if passed+failed > 0 {
			if failed > 0 {
				testChip = styleFail.Render(fmt.Sprintf("✗ %d/%d tests", passed, passed+failed))
			} else {
				testChip = stylePass.Render(fmt.Sprintf("✓ %d/%d tests", passed, passed+failed))
			}
		}
		statusLine = strings.Join([]string{
			statusBadge(r.StatusCode, r.Status),
			styleMuted.Render(fmt.Sprintf("%dms", r.Duration.Milliseconds())),
			styleMuted.Render(formatBytes(r.SizeBytes)),
			testChip,
		}, "  ")
	case p.result != nil && p.result.Error != nil:
		statusLine = styleFail.Render("FAILED") + "  " + styleMuted.Render(truncateStr(p.result.Error.Error(), max(10, innerW-12)))
	default:
		statusLine = styleMuted.Render("No response yet")
	}

	var tabs []string
	for i, name := range resTabNames {
		if i == resTabTests && p.result != nil && len(p.result.Tests) > 0 {
			passed, failed := p.result.TestCounts()
			name = fmt.Sprintf("Tests %d/%d", passed, passed+failed)
		}
		if i == p.tab {
			tabs = append(tabs, styleTabActive.Render(name))
		} else {
			tabs = append(tabs, styleTabInactive.Render(name))
		}
	}
	tabBar := strings.Join(tabs, "")
	sep := styleMuted.Render(strings.Repeat("─", innerW))

	contentH := max(3, height-6)
	var body string
	if p.tab == resTabSaved {
		body = p.viewSavedLogs(innerW, contentH)
	} else {
		p.vp.SetWidth(innerW)
		p.vp.SetHeight(contentH)
		body = p.vp.View()
	}

	footerHint := "[/] tab  j/k scroll  p pretty/raw  w save response"
	if p.tab == resTabSaved {
		footerHint = "enter preview snapshot  R refresh  w save current"
	}

	lines := []string{statusLine, tabBar, sep, body}
	contentLines := strings.Split(strings.Join(lines, "\n"), "\n")
	maxBodyLines := max(1, height-3)
	if len(contentLines) > maxBodyLines {
		contentLines = contentLines[:maxBodyLines]
	}
	for len(contentLines) < maxBodyLines {
		contentLines = append(contentLines, "")
	}
	contentLines = append(contentLines, styleMuted.Render(truncateStr(footerHint, innerW)))
	return border.Width(width).Height(height).Render(strings.Join(contentLines, "\n"))
}

func (p *responsePane) viewSavedLogs(width, height int) string {
	if len(p.savedLogs) == 0 {
		return styleMuted.Render("No saved response logs yet.\nPress 'w' to save the current response, or 'L' to enable auto-logging.")
	}
	var lines []string
	start := 0
	if p.logCursor >= height {
		start = p.logCursor - height + 1
	}
	end := min(len(p.savedLogs), start+height)
	for i := start; i < end; i++ {
		e := p.savedLogs[i]
		row := fmt.Sprintf("%s %-6s %-3d %5dms %s",
			e.Timestamp.Format("01-02 15:04:05"),
			truncateStr(e.Method, 6),
			e.StatusCode,
			e.DurationMs,
			truncateStr(e.RequestID, max(8, width-36)),
		)
		if i == p.logCursor {
			row = styleSelectedRow.Width(width).Render(row)
		}
		lines = append(lines, row)
	}
	return strings.Join(lines, "\n")
}
