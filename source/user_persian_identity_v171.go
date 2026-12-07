package main

import (
	"strings"
	"unicode"
)

// validatePersianPersonName ensures each profile component is a real Persian
// name, not an e-mail address, username, number or mixed Latin placeholder.
// The display name remains in FullName for backwards compatible documents.
func validatePersianPersonName(value string) (string, bool) {
	value = strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(value, "ي", "ی"), "ك", "ک"))
	value = strings.Join(strings.Fields(value), " ")
	if value == "" || len([]rune(value)) > 70 {
		return "", false
	}
	letters := 0
	for _, r := range value {
		switch {
		case unicode.IsLetter(r) && unicode.Is(unicode.Arabic, r):
			letters++
		case unicode.IsMark(r) && unicode.Is(unicode.Arabic, r):
		case r == ' ' || r == '\u200c' || r == '-':
		default:
			return "", false
		}
	}
	return value, letters >= 2
}

func validatePersianIdentity(first, last string) (string, string, bool) {
	f, fok := validatePersianPersonName(first)
	l, lok := validatePersianPersonName(last)
	return f, l, fok && lok
}

// Existing stored accounts only had FullName; it is never silently rewritten.
// Their Persian identity is editable by an administrator at any time.
func userPersianIdentity(u User) (first, last string) {
	if u.FirstNameFa != "" || u.LastNameFa != "" {
		return u.FirstNameFa, u.LastNameFa
	}
	name := persianFullName(u.FullName)
	if name == "" {
		return "", ""
	}
	parts := strings.Fields(name)
	if len(parts) < 2 {
		return "", ""
	}
	return parts[0], strings.Join(parts[1:], " ")
}

func publicPersianIdentity(u User) map[string]any {
	first, last := userPersianIdentity(u)
	return map[string]any{
		"id": u.ID, "email": u.Email, "fullName": u.FullName,
		"firstNameFa": first, "lastNameFa": last,
		"hasPersianName": persianFullName(u.FullName) != "",
		"role":           u.Role, "active": u.Active,
	}
}
