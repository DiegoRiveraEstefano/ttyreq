package tui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/DiegoRiveraEstefano/ttyreq/internal/domain"
)

type sidebarRow struct {
	isFolder bool
	folder   string
	req      *domain.Request
}

type sidebar struct {
	search     textinput.Model
	searching  bool
	methodIdx  int // 0 = ALL, 1..n = AllHTTPMethods()
	rows       []sidebarRow
	cursor     int
	filterText string
}

func newSidebar() sidebar {
	ti := textinput.New()
	ti.Placeholder = "Search or #tag..."
	ti.Prompt = "/ "
	ti.SetStyles(textinput.DefaultDarkStyles())
	ti.SetWidth(24)
	return sidebar{search: ti}
}

func (s *sidebar) CurrentFilter() domain.RequestFilter {
	f := domain.RequestFilter{Query: s.search.Value()}
	methods := domain.AllHTTPMethods()
	if s.methodIdx > 0 && s.methodIdx <= len(methods) {
		f.Method = methods[s.methodIdx-1]
	}
	return f
}

func (s *sidebar) MethodLabel() string {
	methods := domain.AllHTTPMethods()
	if s.methodIdx == 0 || s.methodIdx > len(methods) {
		return "ALL"
	}
	return string(methods[s.methodIdx-1])
}

func (s *sidebar) CycleMethod() {
	s.methodIdx = (s.methodIdx + 1) % (len(domain.AllHTTPMethods()) + 1)
}

func (s *sidebar) SetRequests(reqs []*domain.Request, selectedRelID string) {
	s.rows = nil
	lastFolder := "\x00"
	targetCursor := -1
	for _, r := range reqs {
		folder := r.Folder
		if folder == "" {
			folder = "(root)"
		}
		if folder != lastFolder {
			s.rows = append(s.rows, sidebarRow{isFolder: true, folder: folder})
			lastFolder = folder
		}
		if r.RelID() == selectedRelID {
			targetCursor = len(s.rows)
		}
		s.rows = append(s.rows, sidebarRow{req: r})
	}
	if targetCursor >= 0 {
		s.cursor = targetCursor
	} else {
		s.cursor = s.firstRequestIndex()
	}
}

func (s *sidebar) firstRequestIndex() int {
	for i, r := range s.rows {
		if !r.isFolder {
			return i
		}
	}
	return 0
}

func (s *sidebar) SelectedRequest() *domain.Request {
	if s.cursor < 0 || s.cursor >= len(s.rows) {
		return nil
	}
	if s.rows[s.cursor].isFolder {
		return nil
	}
	return s.rows[s.cursor].req
}

func (s *sidebar) MoveDown() {
	for i := s.cursor + 1; i < len(s.rows); i++ {
		if !s.rows[i].isFolder {
			s.cursor = i
			return
		}
	}
}

func (s *sidebar) MoveUp() {
	for i := s.cursor - 1; i >= 0; i-- {
		if !s.rows[i].isFolder {
			s.cursor = i
			return
		}
	}
}

func (s *sidebar) StartSearch() tea.Cmd {
	s.searching = true
	return s.search.Focus()
}

func (s *sidebar) StopSearch() {
	s.searching = false
	s.search.Blur()
}

func (s *sidebar) UpdateSearch(msg tea.Msg) (tea.Cmd, bool) {
	var cmd tea.Cmd
	prev := s.search.Value()
	s.search, cmd = s.search.Update(msg)
	return cmd, s.search.Value() != prev
}

func (s *sidebar) View(width, height int, focused bool, dirtyRelID string) string {
	innerW := max(12, width-2)
	s.search.SetWidth(max(8, innerW-4))

	reqCount := 0
	for _, r := range s.rows {
		if !r.isFolder {
			reqCount++
		}
	}

	header := styleTitle.Render("REQUESTS") + " " + styleMuted.Render(fmt.Sprintf("(%d)", reqCount))
	filterLine := styleChip.Render("f:" + s.MethodLabel())
	if s.search.Value() != "" {
		filterLine += " " + styleMuted.Render("esc clears")
	}

	lines := []string{
		header + " " + filterLine,
		s.search.View(),
		styleMuted.Render(strings.Repeat("─", innerW)),
	}

	listHeight := max(2, height-5)
	if reqCount == 0 {
		lines = append(lines, "", styleMuted.Render("  No matching requests"))
		lines = append(lines, styleMuted.Render("  Press 'n' to create one"))
	} else {
		start := 0
		if s.cursor >= listHeight {
			start = s.cursor - listHeight + 1
		}
		end := min(len(s.rows), start+listHeight)
		for i := start; i < end; i++ {
			row := s.rows[i]
			if row.isFolder {
				lines = append(lines, styleMuted.Render("▾ "+truncateStr(row.folder, innerW-2)))
				continue
			}
			r := row.req
			dirtyMark := ""
			if r.RelID() == dirtyRelID {
				dirtyMark = "*"
			}
			nameMax := max(4, innerW-9-len(dirtyMark))
			line := fmt.Sprintf(" %s %s%s", methodBadge(r.Method), truncateStr(r.Name, nameMax), dirtyMark)
			if i == s.cursor {
				lines = append(lines, styleSelectedRow.Width(innerW).Render(line))
			} else {
				lines = append(lines, line)
			}
		}
	}

	// Pad footer hint inside sidebar bottom.
	for len(lines) < height-3 {
		lines = append(lines, "")
	}
	lines = append(lines, styleMuted.Render(truncateStr("n new  c clone  m move  d del", innerW)))

	content := strings.Join(lines, "\n")
	border := stylePaneBorder
	if focused {
		border = stylePaneBorderFocus
	}
	return border.Width(width).Height(height).Render(content)
}
