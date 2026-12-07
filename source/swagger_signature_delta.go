package main

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
)

func swaggerEnumLines(label string, values []json.RawMessage) []string {
	lines := []string{fmt.Sprintf("%s (%d)", label, len(values))}
	for _, value := range values {
		var item string
		if json.Unmarshal(value, &item) != nil {
			item = string(value)
		}
		lines = append(lines, "• "+item)
	}
	return lines
}

func swaggerSignatureDelta(before, after string) (string, string) {
	var left, right map[string]json.RawMessage
	if json.Unmarshal([]byte(before), &left) != nil || json.Unmarshal([]byte(after), &right) != nil || left == nil || right == nil {
		return swaggerSignatureText(before), swaggerSignatureText(after)
	}
	var removed, added []json.RawMessage
	var oldEnum, newEnum []json.RawMessage
	if json.Unmarshal(left["enum"], &oldEnum) == nil && json.Unmarshal(right["enum"], &newEnum) == nil && len(oldEnum) > 0 && len(newEnum) > 0 {
		difference := func(a, b []json.RawMessage) []json.RawMessage {
			set := map[string]bool{}
			for _, v := range b {
				set[string(v)] = true
			}
			var out []json.RawMessage
			for _, v := range a {
				if !set[string(v)] {
					out = append(out, v)
				}
			}
			return out
		}
		removed, added = difference(oldEnum, newEnum), difference(newEnum, oldEnum)
		if len(removed)+len(added) > 0 || slices.EqualFunc(oldEnum, newEnum, func(a, b json.RawMessage) bool { return string(a) == string(b) }) {
			delete(left, "enum")
			delete(right, "enum")
		}
	}
	// Keep the type next to a changed format so values such as int32/int64
	// retain their contract context without repeating unrelated settings.
	keepType := !reflect.DeepEqual(left["format"], right["format"])
	for k, v := range left {
		if k == "type" && keepType {
			continue
		}
		var a, b any
		if json.Unmarshal(v, &a) == nil && json.Unmarshal(right[k], &b) == nil && reflect.DeepEqual(a, b) {
			delete(left, k)
			delete(right, k)
		}
	}
	render := func(v map[string]json.RawMessage, delta []json.RawMessage, title string) string {
		data, _ := json.Marshal(v)
		lines := []string{}
		if text := swaggerSignatureText(string(data)); text != "مشخصات قابل نمایش ثبت نشده" {
			lines = append(lines, text)
		}
		if len(delta) > 0 {
			lines = append(lines, swaggerEnumLines(title, delta)...)
		}
		if len(lines) == 0 {
			return "—"
		}
		return strings.Join(lines, "\n")
	}
	return render(left, removed, "مقادیر حذف‌شده"), render(right, added, "مقادیر افزوده‌شده")
}
