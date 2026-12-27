package main

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"html"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

func editableMeetingReview(v ReviewDecision, runID int) bool {
	return runID > 0 && v.RunID == runID && v.Category == "MEETING" && v.Status == "OPEN" && strings.HasPrefix(v.DecisionKey, "meeting-")
}

type meetingDocument struct {
	Advisor   string `json:"advisor,omitempty"`
	ReviewRef string `json:"reviewRef,omitempty"`
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Title     string `json:"title"`
	Text      string `json:"text"`
	Before    string `json:"before,omitempty"`
	Base      string `json:"base"`
	At        string `json:"at"`
	State     string `json:"state"`
}

var errMeetingDocument = errors.New("پیشنهاد، مجوز یا نسخهٔ منبع تغییر کرد. پیش‌نمایش را دوباره بررسی کنید")

func (a *App) documentStep(u *User, token string, m *meetingRoom, in meetingInput) error {
	if (u.Role != "ANALYST" && u.Role != "ADMIN") || !a.assistantScopeCurrent(token, *u) {
		return errMeetingDocument
	}
	if len(m.Decisions) >= 50 {
		return errMeetingDocument
	}
	if in.Action == "propose" {
		if in.Text == "" || in.Title == "" || m.Draft != nil {
			return errMeetingDocument
		}
		d := meetingDocument{ID: assistantID(), Title: in.Title, Kind: in.Target, Text: in.Text, At: nowISO(), State: "pending", Base: m.Fingerprint}
		switch d.Kind {
		case "new":
		case "update":
			if len(m.Documents) == 0 {
				return errMeetingDocument
			}
			last := m.Documents[len(m.Documents)-1]
			d.Before = last.Title + "\n" + last.Text
			d.Base = last.ID
		case "rule", "review", "reviewEdit":
			if m.AnalysisID == 0 {
				return errMeetingDocument
			}
			if _, ok := a.meetingEvidence(u, m, true); !ok {
				return errMeetingDocument
			}
			d.Base = m.Fingerprint
			if d.Kind == "reviewEdit" {
				a.store.mu.RLock()
				defer a.store.mu.RUnlock()
				for _, v := range a.store.state.Reviews {
					if editableMeetingReview(v, m.AnalysisID) && assistantFingerprint(v) == in.ReviewRef {
						d.ReviewRef = in.ReviewRef
						d.Before = v.Title + "\n" + v.Question
						break
					}
				}
				if d.ReviewRef == "" {
					return errMeetingDocument
				}
			}
		default:
			return errMeetingDocument
		}
		if slices.Contains(m.Roles, in.Owner) {
			d.Advisor = in.Owner
		} else if slices.Contains(m.Roles, "docs") {
			d.Advisor = "docs"
		} else if len(m.Roles) > 0 {
			d.Advisor = m.Roles[0]
		}
		m.Draft = &d
		return nil
	}
	if m.Draft == nil || in.Target != m.Draft.ID {
		return errMeetingDocument
	}
	d := *m.Draft
	d.At = nowISO()
	if in.Action == "reject" {
		d.State = "rejected"
	} else if in.Action == "approve" {
		d.State = "approved"
		switch d.Kind {
		case "new", "update":
			if d.Kind == "update" && (len(m.Documents) == 0 || m.Documents[len(m.Documents)-1].ID != d.Base) {
				return errMeetingDocument
			}
			if _, ok := a.meetingEvidence(u, m, true); !ok {
				return errMeetingDocument
			}
			d.Before = ""
			m.Documents = append(m.Documents, d)
		case "rule", "review", "reviewEdit":
			if e := a.applyMeetingChange(u, token, m, d); e != nil {
				return e
			}
		default:
			return errMeetingDocument
		}
	} else {
		return errMeetingDocument
	}
	d.Before = ""
	if d.State == "approved" {
		author := d.Advisor
		if author == "" {
			author = "docs"
		}
		m.Receipts = append(m.Receipts, meetingReceipt{m.ID, d.ID, d.Kind, d.Title, author, m.displayName(author, m.Locale), d.At, m.AnalysisID})
	}
	m.Decisions = append(m.Decisions, d)
	m.Draft = nil
	return nil
}
func (a *App) applyMeetingChange(u *User, token string, m *meetingRoom, d meetingDocument) error {
	a.assistantApplyMu.Lock()
	defer a.assistantApplyMu.Unlock()
	if !a.assistantScopeCurrent(token, *u) {
		return errMeetingDocument
	}
	a.store.mu.Lock()
	r := a.store.runByIDLocked(m.AnalysisID)
	p := assistantProposal{ID: "meeting-" + d.ID, RunID: m.AnalysisID, Base: d.Base, Summary: d.Title}
	if a.assistantProposalRunIssue(u, r, &p) != nil || r.SupersededByRunID != 0 || r.Analysis == nil || !a.meetingEditorLocked(u, token) {
		a.store.mu.Unlock()
		return errMeetingDocument
	}
	if d.Kind == "reviewEdit" {
		defer a.store.mu.Unlock()
		for i, old := range a.store.state.Reviews {
			if !editableMeetingReview(old, r.ID) || assistantFingerprint(old) != d.ReviewRef {
				continue
			}
			previous := *r
			v := &a.store.state.Reviews[i]
			v.Title, v.Question = d.Title, d.Text
			recordAnalysisRevision(r, "جلسه • ویرایش پرسش بازبینی")
			if e := a.store.saveLocked(); e != nil {
				*r = previous
				*v = old
				return errMeetingDocument
			}
			return nil
		}
		return errMeetingDocument
	}
	if d.Kind == "review" {
		defer a.store.mu.Unlock()
		for _, v := range a.store.state.Reviews {
			if v.RunID == r.ID && v.DecisionKey == "meeting-"+d.ID {
				return errMeetingDocument
			}
		}
		previous := *r
		n := a.store.state.NextID
		v := ReviewDecision{ID: a.store.nextIDLocked(), RunID: r.ID, DecisionKey: "meeting-" + d.ID, Category: "MEETING", Title: d.Title, Question: d.Text, Options: []string{"APPROVE", "REJECT"}, Status: "OPEN"}
		a.store.state.Reviews = append(a.store.state.Reviews, v)
		r.Analysis = assistantClone(r.Analysis)
		r.Status = "NEEDS_REVIEW"
		r.Stage = "Review"
		if r.Analysis["analysisSummary"] == nil {
			r.Analysis["analysisSummary"] = map[string]any{}
		}
		updateAnalysisReviewStatus(r, a.store.state.Reviews)
		anyMap(r.Analysis["analysisSummary"])["status"] = "NEEDS_REVIEW"
		recordAnalysisRevision(r, "جلسه • افزودن مورد بازبینی")
		if e := a.store.saveLocked(); e != nil {
			*r = previous
			a.store.state.NextID = n
			a.store.state.Reviews = a.store.state.Reviews[:len(a.store.state.Reviews)-1]
			return errMeetingDocument
		}
		m.Fingerprint = assistantFingerprint(r.Analysis)
		return nil
	}
	p.Candidate = assistantClone(r.Analysis)
	a.store.mu.Unlock()
	p.Candidate["businessRules"] = append(asSlice(p.Candidate["businessRules"]), map[string]any{"statement": d.Text, "ruleType": d.Title, "source": "Meeting • " + m.Title, "confidence": 1})
	c := assistantConversation{Proposals: []assistantProposal{p}}
	if _, e := a.assistantApply(u, &c, p.ID, token); e != nil {
		return errMeetingDocument
	}
	m.Fingerprint = assistantFingerprint(p.Candidate)
	return nil
}

// The caller holds the state lock through the final authorization check.
func (a *App) meetingEditorLocked(u *User, token string) bool {
	live := a.store.userByIDLocked(u.ID)
	if live == nil || !live.Active || live.Role != u.Role || live.Role == "VIEWER" {
		return false
	}
	for _, s := range a.store.state.Sessions {
		if s.Token == token && s.UserID == u.ID && s.WorkspaceMode == u.WorkspaceMode && s.WorkspaceTeamID == u.WorkspaceTeamID {
			return true
		}
	}
	return false
}

func meetingWord(title, text string, en, dotin bool) ([]byte, error) {
	var buf bytes.Buffer
	zipw := zip.NewWriter(&buf)
	color := "2754A3"
	if dotin {
		color = "006839"
	}
	var body strings.Builder
	body.WriteString(`<?xml version="1.0" encoding="UTF-8"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>`)
	for i, line := range strings.Split(title+"\n"+text, "\n") {
		para, props := "", `<w:sz w:val="28"/><w:szCs w:val="28"/>`
		if !en {
			para = `<w:bidi/><w:jc w:val="right"/>`
			props += `<w:rtl/>`
		}
		if i == 0 {
			props = `<w:b/><w:bCs/><w:color w:val="` + color + `"/><w:sz w:val="38"/><w:szCs w:val="38"/>`
		}
		fmt.Fprintf(&body, `<w:p><w:pPr>%s</w:pPr><w:r><w:rPr><w:rFonts w:ascii="Vazirmatn" w:hAnsi="Vazirmatn" w:cs="Vazirmatn"/>%s</w:rPr><w:t xml:space="preserve">%s</w:t></w:r></w:p>`, para, props, xmlEsc(strings.Map(func(r rune) rune {
			if r < 32 && r != '\t' {
				return -1
			}
			return r
		}, line)))
	}
	body.WriteString(`<w:sectPr><w:pgSz w:w="11906" w:h="16838"/></w:sectPr></w:body></w:document>`)
	for file, content := range map[string]string{
		"[Content_Types].xml": `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`,
		"_rels/.rels":         `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>`,
		"word/document.xml":   body.String(),
	} {
		writer, e := zipw.Create(file)
		if e != nil {
			return nil, e
		}
		if _, e = writer.Write([]byte(content)); e != nil {
			return nil, e
		}
	}
	if e := zipw.Close(); e != nil {
		return nil, e
	}
	return buf.Bytes(), nil
}
// Meeting transcript keeps accountability status explicit for exported daily reports.
// Exported rows include labels and evidence so owners can act on the next daily.
func meetingTranscript(m *meetingRoom, en bool) meetingDocument {
	lang := "fa"
	labels := map[string]string{"host": "میزبان", "minutes": "پیش‌نویس صورت‌جلسه", "decision": "تصمیم میزبان", "task": "اقدام", "owner": "مسئول", "due": "موعد", "done": "انجام شد", "open": "باز", "carried": "پیگیری اقدام قبلی", "status": "وضعیت", "approved": "مستند تأییدشده", "other": "جلسه"}
	roleLabels := map[string]string{"chair": "هماهنگ‌کننده", "ba": "تحلیل کسب‌وکار", "arch": "معمار", "qa": "بازرس کیفیت", "api": "کارشناس قرارداد API", "scenario": "تحلیل‌گر سناریو", "data": "کارشناس داده", "security": "کارشناس امنیت", "ux": "طراح تجربه", "dev": "توسعه‌دهنده", "review": "بازبین", "docs": "مستندساز"}
	if en {
		lang = "en"
		labels = map[string]string{"host": "Host", "minutes": "Draft minutes", "decision": "Host decision", "task": "Action", "owner": "Owner", "due": "Due", "done": "Done", "open": "Open", "carried": "Carried action", "status": "Status", "approved": "Approved document", "other": "Meeting"}
		roleLabels = map[string]string{"chair": "Facilitator", "ba": "Business analyst", "arch": "Architect", "qa": "Quality reviewer", "api": "API contract specialist", "scenario": "Scenario analyst", "data": "Data specialist", "security": "Security specialist", "ux": "UX designer", "dev": "Developer", "review": "Reviewer", "docs": "Documenter"}
	}
	title := m.Title
	var rows []string
	if m.Scope == "daily" {
		if started, err := time.Parse(time.RFC3339, m.Started); err == nil {
			if title == "دیلی • گزارش دیروز" || title == "Daily • yesterday" {
				title = meetingDailyTitle(started, en)
			}
			label := "تاریخ برگزاری"
			if en {
				label = "Meeting date"
			}
			rows = append(rows, label+" · "+meetingDailyDate(started, en))
		}
		if reviewed, err := time.ParseInLocation(time.DateOnly, m.Day, meetingClock); err == nil {
			label := "تاریخ مورد بررسی"
			if en {
				label = "Reviewed date"
			}
			rows = append(rows, label+" · "+meetingDailyDate(reviewed, en))
		}
	}
	for i, turn := range m.Messages {
		name := labels[turn.Role]
		if name == "" {
			name = m.displayName(turn.Role, lang)
			role := strings.TrimSpace(m.Profiles[turn.Role].Skill)
			if role == "" {
				role = roleLabels[turn.Role]
			}
			if role != "" {
				name += " · " + role
			}
		}
		if name == "" {
			name = labels["other"]
		}
		if stamp, err := time.Parse(time.RFC3339, turn.At); err == nil {
			name += " · " + stamp.In(meetingClock).Format("15:04")
		}
		body := turn.Text
		if meetingRoles[turn.Role] != "" {
			body = cleanMeetingReply(body)
		}
		rows = append(rows, fmt.Sprintf("%d. %s\n%s", i+1, name, body))
	}
	// Use current action rows, not their stale arrival snapshot. Historic
	// PreviousActionRows are retained for compatibility, not rendered twice.
	for _, task := range m.Tasks {
		state := labels["open"]
		if task.Done {
			state = labels["done"]
		} else if task.Status == "in_progress" {
			state = "در حال پیگیری"
			if en {
				state = "In progress"
			}
		}
		kind := labels["task"]
		if task.SourceRoom != "" {
			kind = labels["carried"]
		}
		owner := strings.TrimSpace(task.Owner)
		if role := m.taskRole(task); role != "" {
			owner = m.displayName(role, lang) + " / " + roleLabels[role]
		}
		parts := []string{kind, labels["owner"] + ": " + owner, labels["due"] + ": " + strings.TrimSpace(task.Due), labels["status"] + ": " + state, strings.TrimSpace(task.Text)}
		row := strings.Join(parts, " · ")
		if task.ReviewDraft != "" {
			label := "پیش‌نویس بررسی هوش مصنوعی (نه تأیید انجام)"
			if en {
				label = "AI review draft (not confirmed completion)"
			}
			row += "\n" + label + " · " + task.ReviewedAt + "\n" + task.ReviewDraft
		}
		if task.Evidence != "" {
			label := "گزارش میزبان"
			if en {
				label = "Host report"
			}
			row += "\n" + label + "\n" + task.Evidence
		}
		rows = append(rows, row)
	}
	for _, result := range m.PriorResults {
		label := "نتیجهٔ تأییدشدهٔ قبلی"
		if en {
			label = "Prior confirmed result"
		}
		rows = append(rows, label+" · "+result.Owner+" · "+result.Text+"\n"+result.Evidence)
	}
	for _, doc := range m.Documents {
		rows = append(rows, labels["approved"]+" · "+doc.Title+"\n"+doc.Text)
	}
	return meetingDocument{Title: title, Text: strings.Join(rows, "\n\n")}
}

// Self-contained on a workstation without an installed Persian font or network.
func meetingPrintHTML(d meetingDocument, en, dotin bool) (string, error) {
	font, err := webFS.ReadFile("web/Vazirmatn.ttf")
	if err != nil {
		return "", err
	}
	license, err := webFS.ReadFile("web/Vazirmatn-OFL.txt")
	if err != nil {
		return "", err
	}
	lang, dir := "fa", "rtl"
	if en {
		lang, dir = "en", "ltr"
	}
	bg, paper, ink, accent := "#091526", "#10243b", "#ecf5ff", "#57dfc8"
	if dotin {
		bg, paper, ink, accent = "#f0f5f2", "#fff", "#0d2f22", "#006839"
	}
	var out strings.Builder
	fmt.Fprintf(&out, `<!doctype html><html lang="%s" dir="%s"><head><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; font-src data:"><title>%s</title><style>
@font-face{font-family:Vazirmatn;src:url(data:font/ttf;base64,%s) format('truetype')}
body{margin:0;padding:4vw;background:%s;color:%s;font:14pt/1.95 Vazirmatn,sans-serif}
main{max-width:48em;margin:auto;background:%s;border-radius:20px;padding:3vw}
h1{font-size:1.55em;color:%s;margin:0 0 1em;border-bottom:3px solid currentColor}
section,h1{overflow-wrap:anywhere;white-space:pre-wrap}section{margin-bottom:1em;orphans:3;widows:3}
strong{display:block;color:%s;break-after:avoid}
@media print{body,main{background:white;color:#142332;padding:0}strong,h1{color:%s}@page{margin:18mm}}
</style></head><body><main><h1>%s</h1>`, lang, dir, html.EscapeString(d.Title), base64.StdEncoding.EncodeToString(font), bg, ink, paper, accent, accent, map[bool]string{true: "#006839", false: "#2754a3"}[dotin], html.EscapeString(d.Title))
	for _, row := range strings.Split(d.Text, "\n\n") {
		first, rest, split := strings.Cut(row, "\n")
		out.WriteString("<section>")
		if split {
			out.WriteString("<strong>" + html.EscapeString(first) + "</strong>" + html.EscapeString(rest))
		} else {
			out.WriteString(html.EscapeString(first))
		}
		out.WriteString("</section>")
	}
	out.WriteString("</main><div hidden>" + html.EscapeString(string(license)) + "</div></body></html>")
	return out.String(), nil
}
func (a *App) meetingExport(w http.ResponseWriter, r *http.Request, u *User, m *meetingRoom) {
	transcript := r.URL.Query().Get("scope") == "transcript"
	if !transcript && len(m.Documents) == 0 {
		jsonError(w, 409, "ابتدا مستند را تأیید کنید")
		return
	}
	var d meetingDocument
	q := r.URL.Query()
	format, style := q.Get("format"), q.Get("style")
	if style != "dotin" {
		style = "system"
	}
	en := q.Get("lang") == "en"
	if transcript {
		d = meetingTranscript(m, en)
	} else {
		d = m.Documents[len(m.Documents)-1]
	}
	var b []byte
	var e error
	typ := "text/markdown; charset=utf-8"
	switch format {
	case "html":
		typ = "text/html; charset=utf-8"
		var content string
		content, e = meetingPrintHTML(d, en, style == "dotin")
		b = []byte(content)
	case "md":
		b = []byte("# " + html.EscapeString(d.Title) + "\n\n" + html.EscapeString(d.Text) + "\n")
	case "docx":
		typ = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
		b, e = meetingWord(d.Title, d.Text, en, style == "dotin")
	case "pdf":
		typ = "application/pdf"
		dir, err := os.MkdirTemp("", "paa-meeting-*")
		if err != nil {
			jsonError(w, 500, "خطای ایجاد خروجی")
			return
		}
		defer os.RemoveAll(dir)
		src, dst := filepath.Join(dir, "meeting.html"), filepath.Join(dir, "meeting.pdf")
		htmlBody, renderErr := meetingPrintHTML(d, en, style == "dotin")
		e = renderErr
		if e == nil {
			e = os.WriteFile(src, []byte(htmlBody), 0600)
		}
		if e == nil {
			e = renderPDFWithBrowserContext(r.Context(), src, dst)
		}
		if e == nil {
			b, e = os.ReadFile(dst)
		}
	default:
		jsonError(w, 422, "قالب نامعتبر است")
		return
	}
	if e != nil {
		jsonError(w, 500, "ساخت خروجی ممکن نشد. برای PDF مرورگر محلی لازم است")
		return
	}
	if !a.assistantScopeCurrent(bearerToken(r), *u) {
		jsonError(w, 403, "مجوز تغییر کرد")
		return
	}
	if _, ok := a.meetingEvidence(u, m, false); !ok {
		jsonError(w, 403, "مجوز تغییر کرد")
		return
	}
	w.Header().Set("Content-Type", typ)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", "attachment; filename=meeting-"+time.Now().Format("20060102")+"."+format)
	w.Write(b)
}
