package main

import (
	"strings"
)

// The business title printed in source Word is distinct from the file name.
// If no heading is substantiated, do not invent an in-document title.
func sourceDocumentUseCaseTitle(path string) string {
	if !isDOCX(path) {
		return ""
	}
	blocks, err := readDOCXBlocks(path)
	if err != nil {
		return ""
	}
	for i, b := range blocks {
		if i > 55 {
			break
		}
		if b.Cells != nil {
			for cellIndex, cell := range b.Cells {
				label := strings.TrimSpace(cell)
				if found := discoveryTitleMarker.FindStringSubmatch(label); len(found) == 2 {
					return sourceClean(found[1])
				}
				switch label {
				case "عنوان مستند", "عنوان بیزنس", "عنوان مورد کاربرد", "Document title", "Use case title":
					if cellIndex+1 < len(b.Cells) && sourceClean(b.Cells[cellIndex+1]) != "" {
						return sourceClean(b.Cells[cellIndex+1])
					}
				}
			}
			continue
		}
		title := sourceClean(b.Text)
		if len([]rune(title)) < 7 || len([]rune(title)) > 125 {
			continue
		}
		if strings.Contains(strings.ToLower(title), "http") || strings.Contains(title, "فهرست") || strings.Contains(title, "تهیه‌کننده") {
			continue
		}
		style := strings.ToLower(b.ParagraphStyle)
		if strings.Contains(style, "title") || strings.Contains(style, "عنوان") || strings.Contains(title, "مدیریت پرونده تسهیلاتی") {
			return title
		}
	}
	return ""
}
