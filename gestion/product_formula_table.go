package main

import (
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// Percent is expressed in ten-thousandths of one percent; nil means unknown.
type FormulaComponent struct {
	Code    string `json:"code"`
	Name    string `json:"name"`
	Percent *int64 `json:"percent_10000,omitempty"`
}
type FormulaComponentInput struct {
	Code, Name, Percent string
	Remove              bool
}

var percentPattern = regexp.MustCompile(`^[0-9]+(?:[,.][0-9]{1,4})?$`)
var referencePercentPattern = regexp.MustCompile(`^([0-9]+(?:[,.][0-9]{1,4})?)\s*%`)

func parseFormulaPercent(value string) (*int64, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	if !percentPattern.MatchString(value) {
		return nil, fmt.Errorf("Usá porcentajes entre 0 y 100, con hasta cuatro decimales")
	}
	parts := strings.Split(strings.ReplaceAll(value, ",", "."), ".")
	whole, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || whole > 100 {
		return nil, fmt.Errorf("El porcentaje debe estar entre 0 y 100")
	}
	fraction := int64(0)
	if len(parts) == 2 {
		fraction, _ = strconv.ParseInt(parts[1]+strings.Repeat("0", 4-len(parts[1])), 10, 64)
	}
	n := whole*10000 + fraction
	if n > 1000000 {
		return nil, fmt.Errorf("El porcentaje debe estar entre 0 y 100")
	}
	return &n, nil
}
func formulaPercentText(value *int64) string {
	if value == nil {
		return ""
	}
	n := *value
	text := strconv.FormatInt(n/10000, 10)
	if fraction := strings.TrimRight(fmt.Sprintf("%04d", n%10000), "0"); fraction != "" {
		text += "," + fraction
	}
	return text
}

// Derive an initial view from an explicitly labelled reference, without modifying it.
func productFormulaComponents(p Product) []FormulaComponent {
	if p.FormulaComponentsSet || len(p.FormulaComponents) > 0 {
		return p.FormulaComponents
	}
	var rows []FormulaComponent
	for _, line := range strings.Split(p.FormulaBase, "\n") {
		left, right, ok := strings.Cut(strings.TrimSpace(line), ":")
		if !ok {
			continue
		}
		code, name, ok := strings.Cut(left, " · ")
		if !ok || strings.TrimSpace(name) == "" {
			continue
		}
		row := FormulaComponent{Code: strings.TrimSpace(code), Name: strings.TrimSpace(name)}
		if strings.EqualFold(row.Code, "Sin código visible") {
			row.Code = ""
		}
		if match := referencePercentPattern.FindStringSubmatch(strings.TrimSpace(right)); match != nil {
			row.Percent, _ = parseFormulaPercent(match[1])
		}
		rows = append(rows, row)
	}
	return rows
}
func formulaInputRows(p Product) []FormulaComponentInput {
	var rows []FormulaComponentInput
	for _, r := range productFormulaComponents(p) {
		rows = append(rows, FormulaComponentInput{Code: r.Code, Name: r.Name, Percent: formulaPercentText(r.Percent)})
	}
	return rows
}
func formulaRowsFromForm(f url.Values) []FormulaComponentInput {
	var rows []FormulaComponentInput
	for i, name := range f["formula_name"] {
		r := FormulaComponentInput{Name: name}
		for _, remove := range f["formula_remove"] {
			if remove == strconv.Itoa(i) {
				r.Remove = true
			}
		}
		if i < len(f["formula_code"]) {
			r.Code = f["formula_code"][i]
		}
		if i < len(f["formula_percent"]) {
			r.Percent = f["formula_percent"][i]
		}
		rows = append(rows, r)
	}
	return rows
}
func parseFormulaComponents(f url.Values) ([]FormulaComponent, error) {
	codes, names, percents := f["formula_code"], f["formula_name"], f["formula_percent"]
	if len(names) > 102 || len(codes) != len(names) || len(percents) != len(names) {
		return nil, fmt.Errorf("Revisá la tabla: hasta 100 filas con código, materia prima y porcentaje")
	}
	remove := map[int]bool{}
	for _, raw := range f["formula_remove"] {
		i, e := strconv.Atoi(raw)
		if e != nil || i < 0 || i >= len(names) {
			return nil, fmt.Errorf("Fila a quitar inválida")
		}
		remove[i] = true
	}
	var rows []FormulaComponent
	total := int64(0)
	for i, name := range names {
		if remove[i] {
			continue
		}
		code, name, value := strings.TrimSpace(codes[i]), strings.TrimSpace(name), strings.TrimSpace(percents[i])
		if code == "" && name == "" && value == "" {
			continue
		}
		if name == "" || len(name) > 250 || len(code) > 64 {
			return nil, fmt.Errorf("Fila %d: completá la materia prima (hasta 250 caracteres) y usá un código de hasta 64", i+1)
		}
		percent, e := parseFormulaPercent(value)
		if e != nil {
			return nil, fmt.Errorf("Fila %d: %w", i+1, e)
		}
		if percent != nil {
			total += *percent
		}
		rows = append(rows, FormulaComponent{code, name, percent})
	}
	if len(rows) > 100 {
		return nil, fmt.Errorf("La fórmula admite hasta 100 componentes")
	}
	if total > 1000000 {
		return nil, fmt.Errorf("La suma de los porcentajes supera el 100 %%")
	}
	return rows, nil
}
func prepareFormulaTable(p *Page, editing bool) {
	if p.FormulaRows == nil {
		p.FormulaRows = formulaInputRows(p.Product)
	}
	total := int64(0)
	count := 0
	for _, row := range p.FormulaRows {
		if row.Remove {
			continue
		}
		if row.Code == "" && row.Name == "" && row.Percent == "" {
			continue
		}
		count++
		n, e := parseFormulaPercent(row.Percent)
		if e != nil || n == nil {
			p.FormulaUnknown++
		} else {
			total += *n
		}
	}
	p.FormulaTotal = formulaPercentText(&total)
	p.FormulaComplete = count > 0 && p.FormulaUnknown == 0 && total == 1000000
	if editing {
		blanks := 0
		for _, row := range p.FormulaRows {
			if row.Code == "" && row.Name == "" && row.Percent == "" {
				blanks++
			}
		}
		for blanks < 2 && len(p.FormulaRows) < 102 {
			p.FormulaRows = append(p.FormulaRows, FormulaComponentInput{})
			blanks++
		}
	}
}
