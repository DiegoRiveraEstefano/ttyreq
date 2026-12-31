package tui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"unicode"

	"charm.land/lipgloss/v2"

	"github.com/DiegoRiveraEstefano/ttyreq/internal/domain"
)

var (
	colorBg        = lipgloss.Color("#11131a")
	colorSurface   = lipgloss.Color("#191d29")
	colorBorder    = lipgloss.Color("#2f374d")
	colorFocus     = lipgloss.Color("#7aa2f7")
	colorAccent    = lipgloss.Color("#bb9af7")
	colorText      = lipgloss.Color("#d5dcf2")
	colorMuted     = lipgloss.Color("#6e7a9a")
	colorGreen     = lipgloss.Color("#73daca")
	colorAmber     = lipgloss.Color("#e0af68")
	colorBlue      = lipgloss.Color("#7aa2f7")
	colorCyan      = lipgloss.Color("#7dcfff")
	colorRed       = lipgloss.Color("#f7768e")
	colorSelection = lipgloss.Color("#273049")

	styleTopBar = lipgloss.NewStyle().
			Background(colorSurface).
			Foreground(colorText).
			Padding(0, 1).
			Bold(true)

	styleStatusBar = lipgloss.NewStyle().
			Background(colorSurface).
			Foreground(colorMuted).
			Padding(0, 1)

	styleChip = lipgloss.NewStyle().
			Background(colorSelection).
			Foreground(colorCyan).
			Padding(0, 1)

	styleChipWarn = lipgloss.NewStyle().
			Background(colorSelection).
			Foreground(colorAmber).
			Padding(0, 1)

	styleChipOK = lipgloss.NewStyle().
			Background(colorSelection).
			Foreground(colorGreen).
			Padding(0, 1)

	stylePaneBorder = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorBorder)

	stylePaneBorderFocus = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(colorFocus)

	styleTabActive = lipgloss.NewStyle().
			Foreground(colorBg).
			Background(colorFocus).
			Bold(true).
			Padding(0, 1)

	styleTabInactive = lipgloss.NewStyle().
				Foreground(colorMuted).
				Padding(0, 1)

	styleSelectedRow = lipgloss.NewStyle().
				Background(colorSelection).
				Foreground(colorText).
				Bold(true)

	styleMuted = lipgloss.NewStyle().Foreground(colorMuted)
	styleBold  = lipgloss.NewStyle().Bold(true).Foreground(colorText)
	stylePass  = lipgloss.NewStyle().Foreground(colorGreen).Bold(true)
	styleFail  = lipgloss.NewStyle().Foreground(colorRed).Bold(true)
	styleWarn  = lipgloss.NewStyle().Foreground(colorAmber)
	styleTitle = lipgloss.NewStyle().Foreground(colorAccent).Bold(true)

	styleModalBox = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorAccent).
			Background(colorSurface).
			Padding(1, 2)

	styleToastOK = lipgloss.NewStyle().
			Foreground(colorBg).
			Background(colorGreen).
			Bold(true).
			Padding(0, 1)

	styleToastErr = lipgloss.NewStyle().
			Foreground(colorBg).
			Background(colorRed).
			Bold(true).
			Padding(0, 1)
)

func methodColor(m domain.HTTPMethod) lipgloss.Style {
	switch m {
	case domain.MethodGET:
		return lipgloss.NewStyle().Foreground(colorGreen).Bold(true)
	case domain.MethodPOST:
		return lipgloss.NewStyle().Foreground(colorAmber).Bold(true)
	case domain.MethodPUT:
		return lipgloss.NewStyle().Foreground(colorBlue).Bold(true)
	case domain.MethodPATCH:
		return lipgloss.NewStyle().Foreground(colorCyan).Bold(true)
	case domain.MethodDELETE:
		return lipgloss.NewStyle().Foreground(colorRed).Bold(true)
	default:
		return lipgloss.NewStyle().Foreground(colorAccent).Bold(true)
	}
}

func methodBadge(m domain.HTTPMethod) string {
	label := string(m)
	if len(label) > 6 {
		label = label[:6]
	}
	return methodColor(m).Render(fmt.Sprintf("%-6s", label))
}

func statusBadge(code int, text string) string {
	var fg = colorMuted
	switch {
	case code >= 200 && code < 300:
		fg = colorGreen
	case code >= 300 && code < 400:
		fg = colorCyan
	case code >= 400 && code < 500:
		fg = colorAmber
	case code >= 500:
		fg = colorRed
	}
	label := text
	if label == "" {
		label = fmt.Sprintf("%d", code)
	}
	return lipgloss.NewStyle().Foreground(colorBg).Background(fg).Bold(true).Padding(0, 1).Render(label)
}

func truncateStr(s string, max int) string {
	if max <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	if max == 1 {
		return "…"
	}
	return string(r[:max-1]) + "…"
}

func formatBytes(n int64) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%dB", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.1fKB", float64(n)/1024)
	default:
		return fmt.Sprintf("%.2fMB", float64(n)/(1024*1024))
	}
}

func prettyJSON(raw []byte) (string, bool) {
	var buf bytes.Buffer
	if err := json.Indent(&buf, raw, "", "  "); err != nil {
		return string(raw), false
	}
	return buf.String(), true
}

// highlightJSON applies subtle ANSI syntax colors to pretty-printed JSON.
func highlightJSON(input string) string {
	keyStyle := lipgloss.NewStyle().Foreground(colorBlue)
	strStyle := lipgloss.NewStyle().Foreground(colorGreen)
	numStyle := lipgloss.NewStyle().Foreground(colorAmber)
	boolStyle := lipgloss.NewStyle().Foreground(colorAccent)
	punctStyle := lipgloss.NewStyle().Foreground(colorMuted)

	var out strings.Builder
	i := 0
	n := len(input)
	for i < n {
		ch := input[i]
		switch {
		case ch == '"':
			j := i + 1
			escaped := false
			for j < n {
				if escaped {
					escaped = false
					j++
					continue
				}
				if input[j] == '\\' {
					escaped = true
					j++
					continue
				}
				if input[j] == '"' {
					j++
					break
				}
				j++
			}
			token := input[i:j]
			// Peek ahead past spaces to see if this quoted string is an object key.
			k := j
			for k < n && (input[k] == ' ' || input[k] == '\t') {
				k++
			}
			if k < n && input[k] == ':' {
				out.WriteString(keyStyle.Render(token))
			} else {
				out.WriteString(strStyle.Render(token))
			}
			i = j
		case ch == '-' || (ch >= '0' && ch <= '9'):
			j := i + 1
			for j < n && (strings.ContainsRune("0123456789.eE+-", rune(input[j]))) {
				j++
			}
			out.WriteString(numStyle.Render(input[i:j]))
			i = j
		case unicode.IsLetter(rune(ch)):
			j := i + 1
			for j < n && unicode.IsLetter(rune(input[j])) {
				j++
			}
			word := input[i:j]
			if word == "true" || word == "false" || word == "null" {
				out.WriteString(boolStyle.Render(word))
			} else {
				out.WriteString(word)
			}
			i = j
		case strings.ContainsRune("{}[]:,", rune(ch)):
			out.WriteString(punctStyle.Render(string(ch)))
			i++
		default:
			out.WriteByte(ch)
			i++
		}
	}
	return out.String()
}
