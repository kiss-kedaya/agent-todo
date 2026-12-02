package installer

import (
	"bytes"
	"fmt"
	"os"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

type tomlSection struct {
	headerLine int
	segments   []string
}

func readAndValidateTOML(path string) (raw []byte, existed bool, mode os.FileMode, err error) {
	info, statErr := os.Stat(path)
	if os.IsNotExist(statErr) {
		return nil, false, 0, nil
	}
	if statErr != nil {
		return nil, false, 0, fmt.Errorf("stat %s: %w", path, statErr)
	}
	if info.IsDir() {
		return nil, false, 0, fmt.Errorf("%s is a directory", path)
	}

	raw, err = os.ReadFile(path)
	if err != nil {
		return nil, true, info.Mode(), fmt.Errorf("read %s: %w", path, err)
	}

	clean := bytes.TrimPrefix(raw, utf8BOM)
	if len(bytes.TrimSpace(clean)) > 0 {
		var doc map[string]any
		if err := toml.Unmarshal(clean, &doc); err != nil {
			return nil, true, info.Mode(), fmt.Errorf("malformed TOML in %s: %w", path, err)
		}
	}
	return raw, true, info.Mode(), nil
}

func upsertCodexTOML(raw []byte, mcpBin, path string) ([]byte, error) {
	newline := "\n"
	if bytes.Contains(raw, []byte("\r\n")) {
		newline = "\r\n"
	}

	clean := string(bytes.TrimPrefix(raw, utf8BOM))
	block := []string{
		fmt.Sprintf("[mcp_servers.%s]", ServerKey),
		fmt.Sprintf("command = %s", formatTOMLString(mcpBin)),
		"args = []",
		"enabled = true",
	}

	var outStr string
	if strings.TrimSpace(clean) == "" {
		outStr = strings.Join(block, newline) + newline
	} else {
		hadTrailingNL := strings.HasSuffix(clean, "\n")
		norm := strings.ReplaceAll(clean, "\r\n", "\n")
		norm = strings.TrimSuffix(norm, "\n")
		lines := strings.Split(norm, "\n")

		sections := scanTOMLSections(lines)
		targetIdx := -1
		for i, sec := range sections {
			if isServerSection(sec.segments) {
				targetIdx = i
				break
			}
		}

		if targetIdx >= 0 {
			startLine := sections[targetIdx].headerLine
			nextHeaderLine := len(lines)
			if targetIdx+1 < len(sections) {
				nextHeaderLine = sections[targetIdx+1].headerLine
			}
			replaceEnd := findSectionContentEnd(lines, startLine, nextHeaderLine)

			updated := make([]string, 0, len(lines)+len(block))
			updated = append(updated, lines[:startLine]...)
			updated = append(updated, block...)
			updated = append(updated, lines[replaceEnd:]...)
			lines = updated
		} else {
			if len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) != "" {
				lines = append(lines, "")
			}
			lines = append(lines, block...)
		}

		outStr = strings.Join(lines, newline)
		if hadTrailingNL || !strings.HasSuffix(outStr, newline) {
			outStr += newline
		}
	}

	outBytes := []byte(outStr)
	if err := validateCodexTOMLResult(outBytes, path, true, mcpBin); err != nil {
		return nil, err
	}
	return outBytes, nil
}

func removeCodexTOML(raw []byte, path string) ([]byte, bool, error) {
	newline := "\n"
	if bytes.Contains(raw, []byte("\r\n")) {
		newline = "\r\n"
	}

	clean := string(bytes.TrimPrefix(raw, utf8BOM))
	if strings.TrimSpace(clean) == "" {
		return raw, false, nil
	}

	hadTrailingNL := strings.HasSuffix(clean, "\n")
	norm := strings.ReplaceAll(clean, "\r\n", "\n")
	norm = strings.TrimSuffix(norm, "\n")
	lines := strings.Split(norm, "\n")

	sections := scanTOMLSections(lines)
	type span struct{ start, end int }
	var removals []span
	for i, sec := range sections {
		if isServerOrSubSection(sec.segments) {
			nextHeaderLine := len(lines)
			if i+1 < len(sections) {
				nextHeaderLine = sections[i+1].headerLine
			}
			endLine := findSectionContentEnd(lines, sec.headerLine, nextHeaderLine)
			// Also consume up to one trailing blank line belonging to the removed section.
			if endLine < nextHeaderLine && strings.TrimSpace(lines[endLine]) == "" {
				endLine++
			}
			removals = append(removals, span{start: sec.headerLine, end: endLine})
		}
	}
	if len(removals) == 0 {
		return raw, false, nil
	}

	// Apply removals from bottom to top so earlier indices remain valid.
	for i := len(removals) - 1; i >= 0; i-- {
		sp := removals[i]
		start := sp.start
		if start > 0 && strings.TrimSpace(lines[start-1]) == "" && (sp.end >= len(lines) || strings.TrimSpace(lines[sp.end]) == "") {
			start--
		}
		lines = append(lines[:start], lines[sp.end:]...)
	}

	// Trim leading/trailing redundant blank lines if file became empty.
	allBlank := true
	for _, l := range lines {
		if strings.TrimSpace(l) != "" {
			allBlank = false
			break
		}
	}
	var outStr string
	if allBlank {
		outStr = ""
	} else {
		outStr = strings.Join(lines, newline)
		if hadTrailingNL && !strings.HasSuffix(outStr, newline) {
			outStr += newline
		}
	}

	outBytes := []byte(outStr)
	if err := validateCodexTOMLResult(outBytes, path, false, ""); err != nil {
		return nil, false, err
	}
	return outBytes, true, nil
}

func validateCodexTOMLResult(data []byte, path string, expectPresent bool, expectedCmd string) error {
	var doc map[string]any
	if len(bytes.TrimSpace(data)) > 0 {
		if err := toml.Unmarshal(data, &doc); err != nil {
			return fmt.Errorf("post-merge TOML validation failed for %s: %w", path, err)
		}
	} else {
		doc = map[string]any{}
	}

	mcpRaw, hasMCP := doc["mcp_servers"]
	if !expectPresent {
		if hasMCP {
			if mcpMap, ok := mcpRaw.(map[string]any); ok {
				if _, stillThere := mcpMap[ServerKey]; stillThere {
					return fmt.Errorf("post-uninstall TOML check failed for %s: [mcp_servers.%s] still present", path, ServerKey)
				}
			}
		}
		return nil
	}

	mcpMap, ok := mcpRaw.(map[string]any)
	if !ok {
		return fmt.Errorf("post-merge TOML check failed for %s: missing [mcp_servers]", path)
	}
	srvMap, ok := mcpMap[ServerKey].(map[string]any)
	if !ok {
		return fmt.Errorf("post-merge TOML check failed for %s: missing [mcp_servers.%s]", path, ServerKey)
	}
	if cmd, _ := srvMap["command"].(string); cmd != expectedCmd {
		return fmt.Errorf("post-merge TOML check failed for %s: command mismatch (%q != %q)", path, cmd, expectedCmd)
	}
	if enabled, _ := srvMap["enabled"].(bool); !enabled {
		return fmt.Errorf("post-merge TOML check failed for %s: enabled != true", path)
	}
	return nil
}

func isServerSection(segments []string) bool {
	return len(segments) == 2 && segments[0] == "mcp_servers" && segments[1] == ServerKey
}

func isServerOrSubSection(segments []string) bool {
	return len(segments) >= 2 && segments[0] == "mcp_servers" && segments[1] == ServerKey
}

// findSectionContentEnd finds the exclusive end line of a section's own content,
// stopping after its last non-blank, non-comment line so any comments directly
// preceding the next section header are preserved intact.
func findSectionContentEnd(lines []string, startLine, nextHeaderLine int) int {
	lastContent := startLine + 1
	for i := startLine + 1; i < nextHeaderLine; i++ {
		trimmed := strings.TrimSpace(lines[i])
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		lastContent = i + 1
	}
	return lastContent
}

func scanTOMLSections(lines []string) []tomlSection {
	var sections []tomlSection
	inTripleDouble := false
	inTripleSingle := false

	for idx, line := range lines {
		if inTripleDouble || inTripleSingle {
			inTripleDouble, inTripleSingle = advanceMultilineState(line, inTripleDouble, inTripleSingle)
			continue
		}

		if segs, ok := parseTOMLHeaderLine(line); ok {
			sections = append(sections, tomlSection{
				headerLine: idx,
				segments:   segs,
			})
		}

		inTripleDouble, inTripleSingle = advanceMultilineState(line, inTripleDouble, inTripleSingle)
	}
	return sections
}

func advanceMultilineState(line string, inDouble, inSingle bool) (bool, bool) {
	for i := 0; i < len(line); {
		if inDouble {
			if strings.HasPrefix(line[i:], `"""`) {
				inDouble = false
				i += 3
				continue
			}
			if line[i] == '\\' && i+1 < len(line) {
				i += 2
				continue
			}
			i++
			continue
		}
		if inSingle {
			if strings.HasPrefix(line[i:], `'''`) {
				inSingle = false
				i += 3
				continue
			}
			i++
			continue
		}

		switch {
		case line[i] == '#':
			return false, false
		case strings.HasPrefix(line[i:], `"""`):
			inDouble = true
			i += 3
		case strings.HasPrefix(line[i:], `'''`):
			inSingle = true
			i += 3
		case line[i] == '"':
			i++
			for i < len(line) {
				if line[i] == '\\' && i+1 < len(line) {
					i += 2
					continue
				}
				if line[i] == '"' {
					i++
					break
				}
				i++
			}
		case line[i] == '\'':
			i++
			for i < len(line) {
				if line[i] == '\'' {
					i++
					break
				}
				i++
			}
		default:
			i++
		}
	}
	return inDouble, inSingle
}

func parseTOMLHeaderLine(line string) ([]string, bool) {
	trimmed := strings.TrimSpace(line)
	if !strings.HasPrefix(trimmed, "[") {
		return nil, false
	}

	isArray := strings.HasPrefix(trimmed, "[[")
	pos := 1
	endDelim := "]"
	if isArray {
		pos = 2
		endDelim = "]]"
	}

	var inner strings.Builder
	inQuote := byte(0)
	foundClose := false
	for pos < len(trimmed) {
		ch := trimmed[pos]
		if inQuote != 0 {
			inner.WriteByte(ch)
			if inQuote == '"' && ch == '\\' && pos+1 < len(trimmed) {
				pos++
				inner.WriteByte(trimmed[pos])
			} else if ch == inQuote {
				inQuote = 0
			}
			pos++
			continue
		}
		if ch == '"' || ch == '\'' {
			inQuote = ch
			inner.WriteByte(ch)
			pos++
			continue
		}
		if isArray && strings.HasPrefix(trimmed[pos:], endDelim) {
			pos += 2
			foundClose = true
			break
		}
		if !isArray && ch == ']' {
			pos++
			foundClose = true
			break
		}
		inner.WriteByte(ch)
		pos++
	}
	if !foundClose {
		return nil, false
	}

	rest := strings.TrimSpace(trimmed[pos:])
	if rest != "" && !strings.HasPrefix(rest, "#") {
		return nil, false
	}

	segs, ok := splitTOMLDottedKey(inner.String())
	if !ok || len(segs) == 0 {
		return nil, false
	}
	return segs, true
}

func splitTOMLDottedKey(raw string) ([]string, bool) {
	var segs []string
	i := 0
	n := len(raw)
	for i < n {
		for i < n && (raw[i] == ' ' || raw[i] == '\t') {
			i++
		}
		if i >= n {
			break
		}

		var seg string
		switch raw[i] {
		case '"':
			i++
			var b strings.Builder
			closed := false
			for i < n {
				if raw[i] == '\\' && i+1 < n {
					i++
					b.WriteByte(raw[i])
					i++
					continue
				}
				if raw[i] == '"' {
					closed = true
					i++
					break
				}
				b.WriteByte(raw[i])
				i++
			}
			if !closed {
				return nil, false
			}
			seg = b.String()
		case '\'':
			i++
			start := i
			for i < n && raw[i] != '\'' {
				i++
			}
			if i >= n {
				return nil, false
			}
			seg = raw[start:i]
			i++
		default:
			start := i
			for i < n && raw[i] != '.' && raw[i] != ' ' && raw[i] != '\t' {
				i++
			}
			seg = raw[start:i]
		}
		if seg == "" {
			return nil, false
		}
		segs = append(segs, seg)

		for i < n && (raw[i] == ' ' || raw[i] == '\t') {
			i++
		}
		if i < n {
			if raw[i] != '.' {
				return nil, false
			}
			i++
		}
	}
	return segs, len(segs) > 0
}

func formatTOMLString(s string) string {
	var b strings.Builder
	b.Grow(len(s) + 4)
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '\b':
			b.WriteString(`\b`)
		case '\t':
			b.WriteString(`\t`)
		case '\n':
			b.WriteString(`\n`)
		case '\f':
			b.WriteString(`\f`)
		case '\r':
			b.WriteString(`\r`)
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		default:
			if r < 0x20 || r == 0x7f {
				fmt.Fprintf(&b, `\u%04X`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}
