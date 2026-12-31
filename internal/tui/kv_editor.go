package tui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/DiegoRiveraEstefano/ttyreq/internal/domain"
)

type kvEditor struct {
	items       []domain.KeyValue
	cursor      int
	editing     bool
	editField   int // 0 = key, 1 = value
	editNew     bool
	keyInput    textinput.Model
	valInput    textinput.Model
	allowSecret bool
	maskSecrets bool
	changed     bool
	emptyHint   string
}

func newKVEditor(allowSecret bool, emptyHint string) kvEditor {
	ki := textinput.New()
	ki.Placeholder = "key"
	ki.SetStyles(textinput.DefaultDarkStyles())
	ki.SetWidth(22)

	vi := textinput.New()
	vi.Placeholder = "value"
	vi.SetStyles(textinput.DefaultDarkStyles())
	vi.SetWidth(36)

	return kvEditor{
		keyInput:    ki,
		valInput:    vi,
		allowSecret: allowSecret,
		maskSecrets: allowSecret,
		emptyHint:   emptyHint,
	}
}

func (e *kvEditor) SetItems(items []domain.KeyValue) {
	cp := make([]domain.KeyValue, len(items))
	copy(cp, items)
	e.items = cp
	if e.cursor >= len(e.items) {
		e.cursor = len(e.items) - 1
	}
	if e.cursor < 0 {
		e.cursor = 0
	}
	e.editing = false
	e.changed = false
}

func (e *kvEditor) Items() []domain.KeyValue {
	cp := make([]domain.KeyValue, len(e.items))
	copy(cp, e.items)
	return cp
}

func (e *kvEditor) IsEditing() bool {
	return e.editing
}

func (e *kvEditor) TakeChanged() bool {
	c := e.changed
	e.changed = false
	return c
}

func (e *kvEditor) StartAdd() tea.Cmd {
	e.editing = true
	e.editNew = true
	e.editField = 0
	e.keyInput.SetValue("")
	e.valInput.SetValue("")
	e.valInput.Blur()
	return e.keyInput.Focus()
}

func (e *kvEditor) StartEdit() tea.Cmd {
	if len(e.items) == 0 || e.cursor < 0 || e.cursor >= len(e.items) {
		return e.StartAdd()
	}
	it := e.items[e.cursor]
	e.editing = true
	e.editNew = false
	e.editField = 0
	e.keyInput.SetValue(it.Key)
	e.valInput.SetValue(it.Value)
	e.valInput.Blur()
	return e.keyInput.Focus()
}

func (e *kvEditor) Update(msg tea.Msg) tea.Cmd {
	if e.editing {
		if km, ok := msg.(tea.KeyPressMsg); ok {
			switch km.String() {
			case "esc":
				e.editing = false
				e.keyInput.Blur()
				e.valInput.Blur()
				return nil
			case "tab", "shift+tab":
				if e.editField == 0 {
					e.editField = 1
					e.keyInput.Blur()
					return e.valInput.Focus()
				}
				e.editField = 0
				e.valInput.Blur()
				return e.keyInput.Focus()
			case "enter":
				if e.editField == 0 && e.valInput.Value() == "" && e.editNew {
					e.editField = 1
					e.keyInput.Blur()
					return e.valInput.Focus()
				}
				k := strings.TrimSpace(e.keyInput.Value())
				v := e.valInput.Value()
				if k != "" {
					if e.editNew {
						e.items = append(e.items, domain.KeyValue{
							Key:     k,
							Value:   v,
							Enabled: true,
						})
						e.cursor = len(e.items) - 1
					} else if e.cursor >= 0 && e.cursor < len(e.items) {
						e.items[e.cursor].Key = k
						e.items[e.cursor].Value = v
					}
					e.changed = true
				}
				e.editing = false
				e.keyInput.Blur()
				e.valInput.Blur()
				return nil
			}
		}
		var cmd tea.Cmd
		if e.editField == 0 {
			e.keyInput, cmd = e.keyInput.Update(msg)
		} else {
			e.valInput, cmd = e.valInput.Update(msg)
		}
		return cmd
	}

	km, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return nil
	}
	switch km.String() {
	case "j", "down":
		if e.cursor < len(e.items)-1 {
			e.cursor++
		}
	case "k", "up":
		if e.cursor > 0 {
			e.cursor--
		}
	case "a":
		return e.StartAdd()
	case "e", "enter":
		return e.StartEdit()
	case " ":
		if len(e.items) > 0 {
			e.items[e.cursor].Enabled = !e.items[e.cursor].Enabled
			e.changed = true
		}
	case "x", "backspace", "delete":
		if len(e.items) > 0 {
			e.items = append(e.items[:e.cursor], e.items[e.cursor+1:]...)
			if e.cursor >= len(e.items) && e.cursor > 0 {
				e.cursor--
			}
			e.changed = true
		}
	case "s":
		if e.allowSecret && len(e.items) > 0 {
			e.items[e.cursor].Secret = !e.items[e.cursor].Secret
			e.changed = true
		}
	case "t":
		if e.allowSecret {
			e.maskSecrets = !e.maskSecrets
		}
	}
	return nil
}

func (e *kvEditor) View(width, height int) string {
	if width < 20 {
		width = 20
	}
	var lines []string
	hint := "a add  e edit  space toggle  x del"
	if e.allowSecret {
		hint += "  s secret  t reveal"
	}
	lines = append(lines, styleMuted.Render(truncateStr(hint, width)))
	lines = append(lines, styleMuted.Render(strings.Repeat("─", width)))

	keyW := width / 3
	if keyW < 12 {
		keyW = 12
	}
	if keyW > 28 {
		keyW = 28
	}
	valW := width - keyW - 9
	if valW < 8 {
		valW = 8
	}

	if len(e.items) == 0 && !e.editing {
		empty := e.emptyHint
		if empty == "" {
			empty = "No entries yet. Press 'a' to add one."
		}
		lines = append(lines, "", styleMuted.Render("  "+empty))
	} else {
		maxRows := height - 5
		if maxRows < 3 {
			maxRows = 3
		}
		start := 0
		if e.cursor >= maxRows {
			start = e.cursor - maxRows + 1
		}
		end := start + maxRows
		if end > len(e.items) {
			end = len(e.items)
		}
		for i := start; i < end; i++ {
			it := e.items[i]
			check := "[x]"
			if !it.Enabled {
				check = "[ ]"
			}
			sec := " "
			val := it.Value
			if it.Secret {
				sec = "*"
				if e.maskSecrets && val != "" {
					val = strings.Repeat("•", min(len(val), 10))
				}
			}
			row := fmt.Sprintf("%s%s %-*s %s",
				check,
				sec,
				keyW, truncateStr(it.Key, keyW),
				truncateStr(val, valW),
			)
			if !it.Enabled {
				row = styleMuted.Render(row)
			}
			if i == e.cursor && !e.editing {
				row = styleSelectedRow.Width(width).Render(row)
			}
			lines = append(lines, row)
		}
	}

	if e.editing {
		e.keyInput.SetWidth(max(10, keyW))
		e.valInput.SetWidth(max(10, valW))
		lines = append(lines, "")
		lines = append(lines, lipgloss.JoinHorizontal(lipgloss.Left,
			styleTitle.Render("Key: "), e.keyInput.View(),
			"  ",
			styleTitle.Render("Val: "), e.valInput.View(),
		))
		lines = append(lines, styleMuted.Render("tab switch field  enter save  esc cancel"))
	}

	return strings.Join(lines, "\n")
}
