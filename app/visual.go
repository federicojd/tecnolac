package main

import (
	"fmt"
	"html/template"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

type VisualBlock struct {
	Kind, Key, Label, Value string
	HTML                    template.HTML
	Checked                 bool
	Headers                 []string
	Rows                    []VisualRow
	Start, End              int
}
type VisualRow struct {
	Cells    []VisualCell
	Existing bool
}
type VisualCell struct{ Key, Value string }

var fieldLine = regexp.MustCompile(`^([^#>|\[\]\n:]{1,100}):[ \t]*(.*)$`)
var tableDivider = regexp.MustCompile(`^\|[ :|\-]+\|\s*$`)

func cells(line string) []string {
	parts := strings.Split(strings.Trim(strings.TrimSpace(line), "|"), "|")
	for i := range parts {
		parts[i] = strings.ReplaceAll(strings.TrimSpace(parts[i]), "&#124;", "|")
	}
	return parts
}
func isBoundary(line string) bool {
	return strings.HasPrefix(line, "#") || strings.HasPrefix(line, "|") || strings.HasPrefix(line, "- [") || fieldLine.MatchString(line)
}
func (a *App) visual(content string, notes []Note) []VisualBlock {
	lines := strings.SplitAfter(content, "\n")
	offsets := make([]int, len(lines)+1)
	for i, l := range lines {
		offsets[i+1] = offsets[i] + len(l)
	}
	var blocks []VisualBlock
	add := func(b VisualBlock, start, end int) {
		b.Start = offsets[start]
		b.End = offsets[end]
		b.Key = fmt.Sprintf("v%d", len(blocks))
		blocks = append(blocks, b)
	}
	for i := 0; i < len(lines); {
		line := strings.TrimSuffix(lines[i], "\n")
		if strings.HasPrefix(line, "|") && i+1 < len(lines) && tableDivider.MatchString(strings.TrimSpace(lines[i+1])) {
			j := i + 2
			for j < len(lines) && strings.HasPrefix(lines[j], "|") {
				j++
			}
			b := VisualBlock{Kind: "table", Headers: cells(line)}
			key := fmt.Sprintf("v%d", len(blocks))
			for row := i + 2; row < j+2; row++ {
				values := make([]string, len(b.Headers))
				existing := row < j
				if existing {
					cs := cells(lines[row])
					if len(cs) != len(b.Headers) {
						break
					}
					copy(values, cs)
				}
				r := VisualRow{Existing: existing}
				for col, value := range values {
					r.Cells = append(r.Cells, VisualCell{fmt.Sprintf("%s_%d_%d", key, row-i-2, col), value})
				}
				b.Rows = append(b.Rows, r)
			}
			add(b, i, j)
			i = j
			continue
		}
		if m := fieldLine.FindStringSubmatch(line); m != nil {
			j := i + 1
			for j < len(lines) && !isBoundary(strings.TrimSuffix(lines[j], "\n")) {
				j++
			}
			value := m[2]
			if j > i+1 {
				value += "\n" + strings.Join(lines[i+1:j], "")
			}
			add(VisualBlock{Kind: "field", Label: m[1], Value: strings.TrimSpace(value)}, i, j)
			i = j
			continue
		}
		if strings.HasPrefix(line, "- [ ] ") || strings.HasPrefix(line, "- [x] ") || strings.HasPrefix(line, "- [X] ") {
			add(VisualBlock{Kind: "check", Label: line[6:], Checked: line[3] != ' '}, i, i+1)
			i++
			continue
		}
		j := i + 1
		for j < len(lines) {
			l := strings.TrimSuffix(lines[j], "\n")
			if fieldLine.MatchString(l) || strings.HasPrefix(l, "- [") || (strings.HasPrefix(l, "|") && j+1 < len(lines) && tableDivider.MatchString(strings.TrimSpace(lines[j+1]))) {
				break
			}
			j++
		}
		add(VisualBlock{Kind: "display", HTML: a.render(strings.Join(lines[i:j], ""), notes)}, i, j)
		i = j
	}
	return blocks
}
func (a *App) applyVisual(old string, form url.Values) (string, error) {
	blocks := a.visual(old, nil)
	if form.Get("visual_count") != strconv.Itoa(len(blocks)) {
		return "", fmt.Errorf("El formulario no corresponde a la versión actual")
	}
	var out strings.Builder
	last := 0
	for _, b := range blocks {
		replacement := old[b.Start:b.End]
		switch b.Kind {
		case "field":
			vs, ok := form[b.Key]
			if !ok || len(vs) != 1 {
				return "", fmt.Errorf("Falta un campo del formulario")
			}
			value := strings.ReplaceAll(vs[0], "\r\n", "\n")
			if strings.TrimSpace(value) != b.Value {
				replacement = b.Label + ": " + strings.TrimSpace(value) + "\n\n"
			}
		case "check":
			checked := form.Get(b.Key) == "on"
			if checked != b.Checked {
				mark := " "
				if checked {
					mark = "x"
				}
				replacement = "- [" + mark + "] " + b.Label + "\n"
			}
		case "table":
			changed := false
			var rows [][]string
			for _, r := range b.Rows {
				var row []string
				nonempty := false
				for _, c := range r.Cells {
					vs, ok := form[c.Key]
					if !ok || len(vs) != 1 {
						return "", fmt.Errorf("Falta una celda del formulario")
					}
					value := strings.TrimSpace(vs[0])
					if value != c.Value {
						changed = true
					}
					if value != "" {
						nonempty = true
					}
					value = strings.ReplaceAll(value, "|", "&#124;")
					value = strings.ReplaceAll(strings.ReplaceAll(value, "\r\n", "\n"), "\n", "<br>")
					row = append(row, value)
				}
				if r.Existing || nonempty {
					rows = append(rows, row)
				}
			}
			if changed {
				replacement = "| " + strings.Join(b.Headers, " | ") + " |\n|" + strings.Repeat("---|", len(b.Headers)) + "\n"
				for _, row := range rows {
					replacement += "| " + strings.Join(row, " | ") + " |\n"
				}
			}
		}
		out.WriteString(old[last:b.Start])
		out.WriteString(replacement)
		last = b.End
	}
	out.WriteString(old[last:])
	return out.String(), nil
}
