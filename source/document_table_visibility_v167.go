package main

import "strings"

// hasMeaningfulTableRows makes empty sections heading-only in HTML/PDF/Word.
// A populated row can contain legitimately blank optional columns.
func hasMeaningfulTableRows(rows [][]string) bool {
	for _, row := range rows {
		for _, value := range row {
			if strings.TrimSpace(value) != "" {
				return true
			}
		}
	}
	return false
}
