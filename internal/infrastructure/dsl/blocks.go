package dsl

import (
	"fmt"
	"strings"

	"github.com/DiegoRiveraEstefano/ttyreq/internal/domain"
)

type rawBlock struct {
	name  string
	lines []string
}

// parseBlocks parses top-level Bruno-style blocks:
//   - Opening line at column 0: `<name> {`
//   - Closing line at column 0: `}` (optional trailing whitespace)
//   - Inside blocks, one leading "  " or "\t" is stripped per line.
func parseBlocks(input string) ([]rawBlock, error) {
	input = strings.ReplaceAll(input, "\r\n", "\n")
	lines := strings.Split(input, "\n")

	var blocks []rawBlock
	var current *rawBlock

	for i, line := range lines {
		lineNo := i + 1
		if current == nil {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" || strings.HasPrefix(trimmed, "#") {
				continue
			}
			// Must start at column 0 and end with "{"
			if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") || !strings.HasSuffix(strings.TrimRight(line, " \t"), "{") {
				return nil, fmt.Errorf("%w: line %d: expected block header '<name> {', got %q", domain.ErrInvalidFormat, lineNo, line)
			}
			name := strings.TrimSpace(strings.TrimSuffix(strings.TrimRight(line, " \t"), "{"))
			if name == "" || strings.ContainsAny(name, " \t") {
				return nil, fmt.Errorf("%w: line %d: invalid block name %q", domain.ErrInvalidFormat, lineNo, name)
			}
			current = &rawBlock{name: name}
			continue
		}

		// Block closes ONLY on a line starting at column 0 with "}".
		if strings.HasPrefix(line, "}") && strings.TrimSpace(line) == "}" {
			blocks = append(blocks, *current)
			current = nil
			continue
		}

		// Strip exactly one indent unit ("  " or "\t").
		switch {
		case strings.HasPrefix(line, "  "):
			current.lines = append(current.lines, line[2:])
		case strings.HasPrefix(line, "\t"):
			current.lines = append(current.lines, line[1:])
		default:
			current.lines = append(current.lines, line)
		}
	}

	if current != nil {
		return nil, fmt.Errorf("%w: unclosed block %q", domain.ErrInvalidFormat, current.name)
	}

	return blocks, nil
}

func parseKeyValues(lines []string) []domain.KeyValue {
	var out []domain.KeyValue
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		enabled := true
		if strings.HasPrefix(trimmed, "~") {
			enabled = false
			trimmed = strings.TrimSpace(trimmed[1:])
		}
		idx := strings.IndexByte(trimmed, ':')
		if idx < 0 {
			out = append(out, domain.KeyValue{
				Key:     trimmed,
				Value:   "",
				Enabled: enabled,
			})
			continue
		}
		key := strings.TrimSpace(trimmed[:idx])
		val := strings.TrimSpace(trimmed[idx+1:])
		if key == "" {
			continue
		}
		out = append(out, domain.KeyValue{
			Key:     key,
			Value:   val,
			Enabled: enabled,
		})
	}
	return out
}

func parseList(lines []string) []string {
	var out []string
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		out = append(out, trimmed)
	}
	return out
}

func parseAssertions(lines []string) []domain.Assertion {
	var out []domain.Assertion
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		enabled := true
		if strings.HasPrefix(trimmed, "~") {
			enabled = false
			trimmed = strings.TrimSpace(trimmed[1:])
		}
		if trimmed == "" {
			continue
		}
		out = append(out, domain.Assertion{
			Expression: trimmed,
			Enabled:    enabled,
		})
	}
	return out
}

func joinRawLines(lines []string) string {
	// Trim trailing empty lines added purely by formatting around closing brace,
	// while preserving internal blank lines.
	end := len(lines)
	for end > 0 && lines[end-1] == "" {
		end--
	}
	return strings.Join(lines[:end], "\n")
}

func writeKVBlock(b *strings.Builder, name string, kvs []domain.KeyValue) {
	if len(kvs) == 0 {
		return
	}
	b.WriteString(name)
	b.WriteString(" {\n")
	for _, kv := range kvs {
		if kv.Key == "" {
			continue
		}
		b.WriteString("  ")
		if !kv.Enabled {
			b.WriteByte('~')
		}
		b.WriteString(kv.Key)
		b.WriteString(": ")
		b.WriteString(kv.Value)
		b.WriteByte('\n')
	}
	b.WriteString("}\n\n")
}

func writePlainKVBlock(b *strings.Builder, name string, kvs []domain.KeyValue) {
	if len(kvs) == 0 {
		return
	}
	b.WriteString(name)
	b.WriteString(" {\n")
	for _, kv := range kvs {
		if kv.Key == "" {
			continue
		}
		b.WriteString("  ")
		b.WriteString(kv.Key)
		b.WriteString(": ")
		b.WriteString(kv.Value)
		b.WriteByte('\n')
	}
	b.WriteString("}\n\n")
}

func writeRawBlock(b *strings.Builder, name, content string) {
	if content == "" {
		return
	}
	content = strings.ReplaceAll(content, "\r\n", "\n")
	content = strings.TrimRight(content, "\n")
	if content == "" {
		return
	}
	b.WriteString(name)
	b.WriteString(" {\n")
	for _, line := range strings.Split(content, "\n") {
		if line == "" {
			b.WriteByte('\n')
		} else {
			b.WriteString("  ")
			b.WriteString(line)
			b.WriteByte('\n')
		}
	}
	b.WriteString("}\n\n")
}

func writeListBlock(b *strings.Builder, name string, items []string) {
	if len(items) == 0 {
		return
	}
	b.WriteString(name)
	b.WriteString(" {\n")
	for _, item := range items {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		b.WriteString("  ")
		b.WriteString(item)
		b.WriteByte('\n')
	}
	b.WriteString("}\n\n")
}

func kvToMap(kvs []domain.KeyValue) map[string]string {
	m := make(map[string]string, len(kvs))
	for _, kv := range kvs {
		if kv.Enabled {
			m[kv.Key] = kv.Value
		}
	}
	return m
}
