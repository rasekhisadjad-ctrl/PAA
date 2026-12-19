package main

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
)

var meetingNames = map[string][2]string{
	"chair": {"سارا", "Sara"}, "ba": {"آرش", "Arash"}, "arch": {"کاوه", "Kaveh"}, "qa": {"مهسا", "Mahsa"}, "api": {"نیکا", "Nika"}, "scenario": {"رها", "Raha"}, "data": {"امیر", "Amir"}, "security": {"پارسا", "Parsa"}, "ux": {"درسا", "Dorsa"}, "dev": {"سینا", "Sina"}, "review": {"فرهاد", "Farhad"}, "docs": {"یلدا", "Yalda"},
}

func (m *meetingRoom) displayName(k, locale string) string {
	if v := m.Profiles[k].Name; v != "" {
		return v
	}
	if locale == "en" {
		return meetingNames[k][1]
	}
	return meetingNames[k][0]
}
func meetingWords(s string) string {
	s = strings.NewReplacer("ي", "ی", "ك", "ک", "‌", " ").Replace(strings.ToLower(s))
	return " " + strings.Join(strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) }), " ") + " "
}
func (m *meetingRoom) mentioned(s string, roles []string) []string {
	words := meetingWords(s)
	var found []string
	pos := map[string]int{}
	for _, role := range roles {
		for _, l := range []string{"fa", "en"} {
			name := meetingWords(m.displayName(role, l))
			if name == "  " {
				continue
			}
			if i := strings.Index(words, name); i >= 0 {
				pos[role] = i
				found = append(found, role)
				break
			}
		}
	}
	slices.SortStableFunc(found, func(a, b string) int { return pos[a] - pos[b] })
	return found
}
func (m *meetingRoom) rosterData() map[string]any {
	names := map[string]any{}
	for _, k := range m.Roles {
		names[k] = map[string]string{"fa": m.displayName(k, "fa"), "en": m.displayName(k, "en"), "specialty": m.Profiles[k].Skill}
	}
	return names
}

func (m *meetingRoom) stageDecision(text string) {
	if m.Draft != nil || len(m.Decisions) >= 50 || text == "" {
		return
	}
	author := m.Roles[0]
	if slices.Contains(m.Roles, "docs") {
		author = "docs"
	}
	for i := len(m.Messages) - 1; i >= 0; i-- {
		if k := m.Messages[i].Role; slices.Contains(m.Roles, k) {
			author = k
			break
		}
	}
	if names := m.mentioned(text, m.Roles); len(names) > 0 {
		author = names[0]
	}
	title := m.Title
	if m.Locale == "en" {
		title = "Decision • " + title
	} else {
		title = "تصمیم جلسه • " + title
	}
	m.Draft = &meetingDocument{ID: assistantID(), Advisor: author, Title: assistantLimitText(title, 175), Kind: "new", Text: text, At: nowISO(), State: "pending", Base: m.Fingerprint}
}

type meetingReceipt struct {
	Room       string `json:"room"`
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	Title      string `json:"title"`
	Advisor    string `json:"advisor"`
	Name       string `json:"name"`
	At         string `json:"at"`
	AnalysisID int    `json:"analysisId,omitempty"`
}

func (a *App) meetingReceipts(w http.ResponseWriter, r *http.Request, u *User) {
	w.Header().Set("Cache-Control", "private, no-store")
	if !a.assistantScopeCurrent(bearerToken(r), *u) {
		jsonError(w, 403, "فضای کاری تغییر کرد")
		return
	}
	h, err := a.assistantHub()
	if err != nil {
		jsonError(w, 500, "خطای دریافت پیام")
		return
	}
	prefix := fmt.Sprintf("user/%d/meeting/%s/%d/", u.ID, u.WorkspaceMode, u.WorkspaceTeamID)
	rooms, err := h.meetingList(prefix)
	if err != nil {
		jsonError(w, 500, "خطای دریافت پیام")
		return
	}
	out := []meetingReceipt{}
	for _, v := range rooms {
		if v.Archived || len(v.Receipts) == 0 {
			continue
		}
		if _, ok := a.meetingEvidence(u, &v, false); ok {
			out = append(out, v.Receipts...)
		}
	}
	slices.SortStableFunc(out, func(a, b meetingReceipt) int { return strings.Compare(b.At, a.At) })
	if !a.assistantScopeCurrent(bearerToken(r), *u) {
		jsonError(w, 403, "فضای کاری تغییر کرد")
		return
	}
	jsonWrite(w, 200, out[:min(100, len(out))])
}

// A locally installed Piper executable and voice are selected by the operator.
// No caller-controlled command, model path or external speech service.
var meetingVoiceSlot = make(chan struct{}, 1)

func (a *App) meetingVoice(w http.ResponseWriter, r *http.Request, u *User) {
	w.Header().Set("Cache-Control", "no-store")
	var in struct {
		Text, Locale, Role string
		Animated           bool
	}
	r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
	if decodeJSON(r, &in) != nil || strings.TrimSpace(in.Text) == "" || len([]rune(in.Text)) > 4000 || !a.assistantScopeCurrent(bearerToken(r), *u) {
		jsonError(w, 400, "ورودی صدا نامعتبر است")
		return
	}
	bin := os.Getenv("PAA_PIPER_BIN")
	key := "PAA_PIPER_FA"
	if in.Locale == "en" {
		key = "PAA_PIPER_EN"
	}
	model := os.Getenv(key)
	if _, ok := meetingNames[in.Role]; ok {
		if v := os.Getenv(key + "_" + strings.ToUpper(in.Role)); v != "" {
			model = v
		}
	}
	python, weights := vitsPaths(in.Locale, in.Role)
	if python == "" && (!filepath.IsAbs(bin) || !filepath.IsAbs(model) || !strings.HasSuffix(model, ".onnx")) {
		jsonError(w, 503, "صدای محلی نصب نشده است")
		return
	}
	select {
	case meetingVoiceSlot <- struct{}{}:
		defer func() { <-meetingVoiceSlot }()
	default:
		jsonError(w, 429, "صدا در حال پخش است")
		return
	}
	dir, err := os.MkdirTemp("", "paa-voice-*")
	if err != nil {
		jsonError(w, 500, "خطای صدا")
		return
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "speech.wav")
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	var speechErr error
	var timing voiceTiming
	text := strings.Join(strings.Fields(in.Text), " ")
	if python != "" {
		timing, speechErr = renderVits(ctx, python, weights, text, path)
	} else {
		cmd := exec.CommandContext(ctx, bin, "--model", model, "--output_file", path)
		cmd.Stdin = strings.NewReader(text + "\n")
		speechErr = cmd.Run()
	}
	if speechErr != nil || !a.assistantScopeCurrent(bearerToken(r), *u) {
		jsonError(w, 503, "خطای تولید صدا")
		return
	}
	file, e := os.Open(path)
	if e != nil {
		jsonError(w, 503, "خطای دریافت صدا")
		return
	}
	defer file.Close()
	var header [12]byte
	if _, e = file.Read(header[:]); e != nil || !bytes.Equal(header[:4], []byte("RIFF")) || string(header[8:]) != "WAVE" {
		jsonError(w, 503, "صدای نامعتبر")
		return
	}
	if timing.Words != "" {
		w.Header().Set("X-PAA-Word-Ms", timing.Words)
	}
	if timing.Mouth != "" {
		w.Header().Set("X-PAA-Mouth", timing.Mouth)
	}
	if in.Animated {
		if clip := renderMeetingClip(r.Context(), in.Role, dir, path); clip != "" && a.assistantScopeCurrent(bearerToken(r), *u) {
			video, err := os.Open(clip)
			if err == nil {
				defer video.Close()
				w.Header().Set("Content-Type", "video/webm")
				http.ServeContent(w, r, "reply.webm", time.Time{}, video)
				return
			}
		}
		if !a.assistantScopeCurrent(bearerToken(r), *u) {
			jsonError(w, 403, "دسترسی تغییر کرده است")
			return
		}
	}
	w.Header().Set("Content-Type", "audio/wav")
	http.ServeContent(w, r, "speech.wav", time.Time{}, file)
}

// Restrict any extra report to one team for the lifetime of the transcript.
func (a *App) attachReport(u *User, m *meetingRoom, scope string, id int) bool {
	if id <= 0 || (scope != "daily" && scope != "models" && scope != "swagger") || (m.TeamID != 0 && m.TeamID != id) || (m.ReportTeam != 0 && m.ReportTeam != id) {
		return false
	}
	if m.AnalysisID != 0 {
		a.store.mu.RLock()
		run := a.store.runByIDLocked(m.AnalysisID)
		match := run != nil && run.TeamID == id
		a.store.mu.RUnlock()
		if !match {
			return false
		}
	}
	candidate := *m
	candidate.ReportTeam, candidate.ReportScope, candidate.ReportDay = id, scope, meetingYesterday(time.Now())
	if _, ok := a.meetingEvidence(u, &candidate, true); !ok {
		return false
	}
	*m = candidate
	return true
}
