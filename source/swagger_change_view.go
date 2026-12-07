package main

import "strings"

type swaggerChangeKey struct {
	operation, kind, field string
}

type swaggerChangeViews struct {
	compact, expanded []int
}

func (evt *SwaggerMonitorEvent) indexChangeViewsIfNeeded() {
	if evt.changeViews == nil && !evt.changeViewsIndexed {
		evt.indexChangeViews()
	}
}

func (evt *SwaggerMonitorEvent) indexChangeViews() {
	evt.changeViewsIndexed = true
	evt.changeViews = nil
	if len(evt.Changes) < 2 {
		return
	}
	first := make(map[swaggerChangeKey]int, len(evt.Changes))
	for i, ch := range evt.Changes {
		key := swaggerChangeKey{ch.Operation, ch.Kind, ch.Field}
		if _, exists := first[key]; !exists {
			first[key] = i
		}
	}
	views := &swaggerChangeViews{}
	for i, ch := range evt.Changes {
		key := swaggerChangeKey{ch.Operation, ch.Kind, ch.Field}
		if first[key] != i {
			continue
		}
		views.expanded = append(views.expanded, i)
		if !swaggerCoveredBranchChange(key, first) {
			views.compact = append(views.compact, i)
		}
	}
	if len(views.compact) != len(evt.Changes) {
		evt.changeViews = views
	}
}

func swaggerCoveredBranchChange(key swaggerChangeKey, changes map[swaggerChangeKey]int) bool {
	if key.kind != "FIELD_ADDED" && key.kind != "FIELD_REMOVED" {
		return false
	}
	parts := strings.SplitN(key.field, "/", 4)
	if len(parts) != 4 || (parts[0] != "response" && (parts[0] != "request" || parts[1] != "body")) {
		return false
	}
	prefix := len(key.field) - len(parts[3])
	for i := prefix; i < len(key.field); i++ {
		switch key.field[i] {
		case '.', '[':
		case '/':
			suffix := key.field[i+1:]
			if !strings.HasPrefix(suffix, "allOf/") && !strings.HasPrefix(suffix, "oneOf/") && !strings.HasPrefix(suffix, "anyOf/") {
				continue
			}
		default:
			continue
		}
		parent := swaggerChangeKey{key.operation, key.kind, key.field[:i]}
		if _, found := changes[parent]; found {
			return true
		}
	}
	return false
}

func (evt SwaggerMonitorEvent) changeCount() int {
	if evt.changeViews != nil {
		return len(evt.changeViews.compact)
	}
	return len(evt.Changes)
}

func (evt SwaggerMonitorEvent) changeView(expanded bool) SwaggerMonitorEvent {
	if evt.changeViews == nil {
		return evt
	}
	indices := evt.changeViews.compact
	if expanded {
		indices = evt.changeViews.expanded
	}
	evt.OriginalChangeCount = len(evt.Changes)
	if len(indices) != len(evt.Changes) {
		rows := make([]SwaggerMonitorFieldChange, len(indices))
		for i, index := range indices {
			rows[i] = evt.Changes[index]
		}
		evt.Changes = rows
	}
	evt.changeViews = nil
	return evt
}
