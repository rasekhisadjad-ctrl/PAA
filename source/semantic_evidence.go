package main

import (
	"fmt"
	"sort"
	"strings"
)

type semanticEvidenceLine struct {
	text, normalized string
	line             int
}

type semanticEvidenceIndex []semanticEvidenceLine

func normalizeSemanticEvidence(s string) string {
	s = strings.NewReplacer("ي", "ی", "ى", "ی", "ك", "ک", "\u200c", " ").Replace(strings.ToLower(s))
	return strings.Join(strings.Fields(s), " ")
}

func indexSemanticEvidence(doc string) semanticEvidenceIndex {
	var index semanticEvidenceIndex
	for i, line := range strings.Split(doc, "\n") {
		// Bound individual windows even for documents extracted as one long line.
		runes := []rune(line)
		if len(runes) == 0 {
			index = append(index, semanticEvidenceLine{line: i + 1})
		}
		for start := 0; start < len(runes); start += 700 {
			text := string(runes[start:minInt(start+700, len(runes))])
			index = append(index, semanticEvidenceLine{text, normalizeSemanticEvidence(text), i + 1})
		}
	}
	return index
}

// Retrieval supplements the exhaustive document pass; it never replaces it.
func (index semanticEvidenceIndex) excerpt(services []any, budget int) string {
	if budget <= 0 || len(index) == 0 {
		return ""
	}
	queues := make([][]int, len(services))
	for s, raw := range services {
		service := anyMap(raw)
		contract := anyMap(service["effectiveContract"])
		hints := []string{pstr(contract, "operationId"), pstr(contract, "endpoint"), pstr(service, "technicalName"), pstr(service, "businessName")}
		scores := map[int]int{}
		for h, hint := range hints {
			hint = normalizeSemanticEvidence(hint)
			if len([]rune(hint)) < 4 {
				continue
			}
			for i, line := range index {
				if strings.Contains(line.normalized, hint) {
					scores[i] += len(hints) - h
				}
			}
		}
		for i := range scores {
			queues[s] = append(queues[s], i)
		}
		sort.Slice(queues[s], func(i, j int) bool {
			a, b := queues[s][i], queues[s][j]
			if scores[a] == scores[b] {
				return a < b
			}
			return scores[a] > scores[b]
		})
	}
	used := map[int]bool{}
	selected := map[int]string{}
	remaining := budget
	share := maxInt(1, budget/maxInt(1, len(services)))
	for round := 0; ; round++ {
		found := false
		for _, queue := range queues {
			if round >= len(queue) {
				continue
			}
			found = true
			i := queue[round]
			if used[i] || remaining <= 0 {
				continue
			}
			// Put the matching text first so long context cannot crowd it out.
			order := []int{i, i - 1, i + 1, i + 2}
			allowance := minInt(share, remaining)
			for _, pos := range order {
				if pos < 0 || pos >= len(index) || used[pos] || allowance <= 0 {
					continue
				}
				prefix := fmt.Sprintf("[line %d; partial evidence] ", index[pos].line)
				prefixSize := len([]rune(prefix)) + 1
				if allowance <= prefixSize {
					continue
				}
				rs := []rune(index[pos].text)
				n := minInt(len(rs), allowance-prefixSize)
				if n == 0 {
					continue
				}
				text := prefix + string(rs[:n]) + "\n"
				selected[pos] = text
				used[pos] = true
				size := len([]rune(text))
				remaining -= size
				allowance -= size
			}
		}
		if !found || remaining <= 0 {
			break
		}
	}
	if len(selected) == 0 {
		text := "[No matching service identity; partial document opening]\n"
		for _, line := range index {
			text += line.text + "\n"
			if len([]rune(text)) >= budget {
				break
			}
		}
		return string([]rune(text)[:minInt(budget, len([]rune(text)))])
	}
	positions := make([]int, 0, len(selected))
	for i := range selected {
		positions = append(positions, i)
	}
	sort.Ints(positions)
	var out strings.Builder
	for _, i := range positions {
		out.WriteString(selected[i])
	}
	return out.String()
}
