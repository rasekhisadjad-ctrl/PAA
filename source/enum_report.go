package main

import (
	"strconv"
	"strings"
)

var enumReportHeaders = []string{"Enum مرتبط", "فیلد مرتبط", "شرح فارسی مقدار", "مقدار Enum"}

// Group labels in first-appearance order, keeping values in source order.
func enumReportGroups(rows [][]string) ([][]string, [][2]int) {
	var enumOrder []string
	fieldOrder := map[string][]string{}
	groups := map[string]map[string][][]string{}
	for _, row := range rows {
		name, field := row[0], row[1]
		if groups[name] == nil {
			enumOrder = append(enumOrder, name)
			groups[name] = map[string][][]string{}
		}
		if len(groups[name][field]) == 0 {
			fieldOrder[name] = append(fieldOrder[name], field)
		}
		groups[name][field] = append(groups[name][field], row)
	}
	grouped := make([][]string, 0, len(rows))
	spans := make([][2]int, len(rows))
	for _, name := range enumOrder {
		start := len(grouped)
		for _, field := range fieldOrder[name] {
			fieldRows := groups[name][field]
			spans[len(grouped)][1] = len(fieldRows)
			grouped = append(grouped, fieldRows...)
		}
		spans[start][0] = len(grouped) - start
	}
	return grouped, spans
}

func enumReportHTML(rows [][]string) string {
	if len(rows) == 0 {
		return ""
	}
	rows, spans := enumReportGroups(rows)
	var b strings.Builder
	b.WriteString(`<table class="enum-report"><thead><tr>`)
	for _, label := range enumReportHeaders {
		b.WriteString(`<th>` + confCell(label) + `</th>`)
	}
	b.WriteString(`</tr></thead><tbody>`)
	for i, row := range rows {
		b.WriteString(`<tr>`)
		for col, value := range row {
			if col < 2 && spans[i][col] == 0 {
				continue
			}
			b.WriteString(`<td`)
			if col < 2 && spans[i][col] > 1 {
				b.WriteString(` rowspan="` + strconv.Itoa(spans[i][col]) + `"`)
			}
			b.WriteString(`>`)
			if col == 3 {
				b.WriteString(`<bdi dir="ltr">` + confCell(value) + `</bdi>`)
			} else if col < 2 {
				b.WriteString(`<bdi>` + confCell(value) + `</bdi>`)
			} else {
				b.WriteString(confCell(value))
			}
			b.WriteString(`</td>`)
		}
		b.WriteString(`</tr>`)
	}
	b.WriteString(`</tbody></table>`)
	return b.String()
}

func enumReportDOCX(rows [][]string) string {
	rows, spans := enumReportGroups(rows)
	return docxGroupedTable(enumReportHeaders, rows, spans)
}
