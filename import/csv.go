// Package csvimport parses bank exports without opening files or changing budgets.
package csvimport

import (
	"bufio"
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

type Row struct {
	Date        time.Time
	Description string
	Amount      int64
}

type Options struct {
	Mapping            string
	DecimalSeparator   string
	ThousandsSeparator string
}

// Parse validates the entire CSV, returning no rows if any record is invalid.
func Parse(input io.Reader, options Options) ([]Row, error) {
	if options.DecimalSeparator == "" {
		options.DecimalSeparator = "."
	}
	if options.DecimalSeparator == options.ThousandsSeparator {
		return nil, fmt.Errorf("decimal and thousands separators must differ")
	}
	buffer := bufio.NewReader(input)
	const bom = "\ufeff"
	if prefix, _ := buffer.Peek(len(bom)); string(prefix) == bom {
		_, _ = buffer.Discard(len(bom))
	}
	reader := csv.NewReader(buffer)
	// Count fields ourselves so fully blank records of any width can be ignored.
	reader.FieldsPerRecord = -1
	header, err := reader.Read()
	if err != nil {
		return nil, fmt.Errorf("read header: %w", err)
	}
	positions, err := resolveColumns(header, options.Mapping)
	if err != nil {
		return nil, err
	}

	var rows []Row
	for {
		record, err := reader.Read()
		if err == io.EOF {
			return rows, nil
		}
		if err != nil {
			return nil, err
		}
		if blankRecord(record) {
			continue
		}
		line, _ := reader.FieldPos(0)
		if len(record) != len(header) {
			return nil, fmt.Errorf("line %d: got %d fields, expected %d", line, len(record), len(header))
		}
		date, ok := parseDate(record[positions["date"]])
		if !ok {
			return nil, fmt.Errorf("line %d: invalid date", line)
		}
		description := record[positions["description"]]
		if strings.TrimSpace(description) == "" {
			return nil, fmt.Errorf("line %d: missing description", line)
		}
		// The encrypted store restores descriptions from SQL text.
		if strings.Contains(description, "\x00") {
			return nil, fmt.Errorf("line %d: invalid description: NUL byte", line)
		}
		amount, err := parseAmount(record[positions["amount"]], options.DecimalSeparator, options.ThousandsSeparator)
		if err != nil {
			return nil, fmt.Errorf("line %d: invalid amount: %w", line, err)
		}
		rows = append(rows, Row{Date: date, Description: description, Amount: amount})
	}
}

func blankRecord(record []string) bool {
	for _, value := range record {
		if strings.TrimSpace(value) != "" {
			return false
		}
	}
	return true
}

func parseDate(value string) (time.Time, bool) {
	value = strings.TrimSpace(value)
	for _, layout := range []string{time.DateOnly, "2006/01/02", "1/2/2006", "2-1-2006", time.RFC3339} {
		if date, err := time.Parse(layout, value); err == nil {
			year, month, day := date.Date()
			return time.Date(year, month, day, 0, 0, 0, 0, time.UTC), true
		}
	}
	return time.Time{}, false
}

func resolveColumns(header []string, mapping string) (map[string]int, error) {
	defaults := []struct {
		field   string
		aliases []string
	}{
		{"date", []string{"date", "transaction date", "posting date", "posted date"}},
		{"description", []string{"description", "memo", "payee", "details", "name"}},
		{"amount", []string{"amount", "transaction amount"}},
	}
	overrides := make(map[string]string)
	if mapping != "" {
		for _, entry := range strings.Split(mapping, ",") {
			field, name, ok := strings.Cut(entry, "=")
			field, name = normalizeHeader(field), normalizeHeader(name)
			if !ok || name == "" {
				return nil, fmt.Errorf("invalid column mapping %q: expected field=header", entry)
			}
			switch field {
			case "date", "description", "amount":
			default:
				return nil, fmt.Errorf("unknown mapping field %q", field)
			}
			if _, exists := overrides[field]; exists {
				return nil, fmt.Errorf("duplicate mapping for %s", field)
			}
			overrides[field] = name
		}
	}

	headers := make(map[string][]int)
	for i, name := range header {
		name = normalizeHeader(name)
		headers[name] = append(headers[name], i)
	}
	positions := make(map[string]int)
	used := make(map[int]string)
	for _, column := range defaults {
		candidates := column.aliases
		if override, ok := overrides[column.field]; ok {
			candidates = []string{override}
		}
		for _, name := range candidates {
			matches := headers[name]
			if len(matches) == 0 {
				continue
			}
			if len(matches) > 1 {
				return nil, fmt.Errorf("ambiguous CSV header %q for %s", name, column.field)
			}
			if other, ok := used[matches[0]]; ok {
				return nil, fmt.Errorf("CSV header %q is mapped to both %s and %s", name, other, column.field)
			}
			positions[column.field] = matches[0]
			used[matches[0]] = column.field
			break
		}
		if _, ok := positions[column.field]; !ok {
			if override, mapped := overrides[column.field]; mapped {
				return nil, fmt.Errorf("missing mapped CSV header %q for %s", override, column.field)
			}
			return nil, fmt.Errorf("missing %s column (use --map to specify a header)", column.field)
		}
	}
	return positions, nil
}

func normalizeHeader(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

func parseAmount(value, decimal, thousands string) (int64, error) {
	value = strings.TrimSpace(value)
	sign := ""
	if len(value) > 0 && (value[0] == '+' || value[0] == '-') {
		sign, value = value[:1], value[1:]
	}
	whole, fraction, hasFraction := strings.Cut(value, decimal)
	if hasFraction && (!digitsOnly(fraction) || len(fraction) > 2) {
		return 0, fmt.Errorf("expected one or two decimal digits")
	}
	if thousands != "" && strings.Contains(whole, thousands) {
		for i, group := range strings.Split(whole, thousands) {
			if !digitsOnly(group) || len(group) > 3 || (i > 0 && len(group) != 3) {
				return 0, fmt.Errorf("incorrect thousands grouping")
			}
		}
		whole = strings.ReplaceAll(whole, thousands, "")
	}
	if !digitsOnly(whole) {
		return 0, fmt.Errorf("expected a signed decimal amount")
	}

	// Append the two cent digits before parsing to avoid multiplication
	// overflow and preserve the full signed int64 range.
	amount, err := strconv.ParseInt(sign+whole+fraction+strings.Repeat("0", 2-len(fraction)), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("outside signed 64-bit cents range")
	}
	return amount, nil
}

func digitsOnly(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return s != ""
}
