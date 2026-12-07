package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

type assistantMenuAction struct {
	Method string         `json:"method"`
	Path   string         `json:"path"`
	Body   map[string]any `json:"body"`
}

type assistantActionRule struct {
	method, title, target string
	path                  *regexp.Regexp
	fields                []string
}

func assistantRule(method, title, target, path, fields string) assistantActionRule {
	return assistantActionRule{method, title, target, regexp.MustCompile("^/api/" + path + "$"), strings.Fields(fields)}
}

var assistantActionRules = []assistantActionRule{
	assistantRule("POST", "ایجاد تیم", "", `teams`, "name title_fa description"),
	assistantRule("PATCH", "ویرایش تیم", "team", `teams/([1-9][0-9]*)`, "name title_fa description"),
	assistantRule("DELETE", "بایگانی تیم و زیرمجموعه‌ها", "team", `teams/([1-9][0-9]*)`, ""),
	assistantRule("POST", "ایجاد منو، زیرمنو، یوزکیس یا سرویس تیم", "team", `teams/([1-9][0-9]*)/businesses`, "name node_type parent_id description"),
	assistantRule("PATCH", "ویرایش گره تیم", "team", `teams/([1-9][0-9]*)/businesses/([1-9][0-9]*)`, "name node_type parent_id description"),
	assistantRule("DELETE", "بایگانی گره و زیرمجموعه‌های آن", "team", `teams/([1-9][0-9]*)/businesses/([1-9][0-9]*)`, ""),
	assistantRule("POST", "فعال‌سازی نسخهٔ سوئگر", "team", `teams/([1-9][0-9]*)/swagger/[1-9][0-9]*/activate`, ""),
	assistantRule("DELETE", "حذف نسخهٔ سوئگر", "team", `teams/([1-9][0-9]*)/swagger/[1-9][0-9]*`, ""),
	assistantRule("POST", "افزودن یا ویرایش عضو تیم", "teamOwner", `teams/([1-9][0-9]*)/members`, "email role"),
	assistantRule("DELETE", "حذف عضو تیم", "teamOwner", `teams/([1-9][0-9]*)/members/[1-9][0-9]*`, ""),
	assistantRule("DELETE", "حذف منبع بیزنس", "business", `businesses/([1-9][0-9]*)/sources/[1-9][0-9]*`, ""),
	assistantRule("POST", "شروع تحلیل بیزنس", "business", `analysis/business/([1-9][0-9]*)/run`, "selectedServiceKey fullDocument"),
	assistantRule("DELETE", "بایگانی تحلیل", "analysis", `analysis/([1-9][0-9]*)`, ""),
	assistantRule("POST", "توقف موقت تحلیل", "analysis", `analysis/([1-9][0-9]*)/pause`, ""),
	assistantRule("POST", "لغو تحلیل", "analysis", `analysis/([1-9][0-9]*)/cancel`, ""),
	assistantRule("POST", "ازسرگیری تحلیل", "analysis", `analysis/([1-9][0-9]*)/resume`, ""),
	assistantRule("POST", "تلاش مجدد تحلیل", "analysis", `analysis/([1-9][0-9]*)/retry-ai`, "connection_id"),
	assistantRule("POST", "ثبت تصمیم بازبینی", "analysis", `analysis/([1-9][0-9]*)/review/[1-9][0-9]*`, "selected_option comment"),
	assistantRule("POST", "بررسی مجدد منبع سوئگر", "team", `teams/([1-9][0-9]*)/swagger-monitor/[1-9][0-9]*/check`, ""),
	assistantRule("DELETE", "حذف اتصال سوئگر", "team", `teams/([1-9][0-9]*)/swagger-monitor/[1-9][0-9]*`, ""),
	assistantRule("POST", "علامت‌گذاری اعلان به‌عنوان خوانده‌شده", "event", `swagger-monitor/events/([1-9][0-9]*)/read`, ""),
	assistantRule("POST", "ایجاد توسعه", "studioCreate", `studio/v2/jobs`, "analysisId serviceIds generationMode reviewMode"),
	assistantRule("POST", "ادامهٔ توسعه", "studio", `studio/v2/jobs/(dev-[a-f0-9]{20})/proceed`, ""),
	assistantRule("POST", "تلاش مجدد توسعه", "studio", `studio/v2/jobs/(dev-[a-f0-9]{20})/retry`, ""),
	assistantRule("POST", "لغو توسعه", "studio", `studio/v2/jobs/(dev-[a-f0-9]{20})/cancel`, ""),
	assistantRule("POST", "بازگشت توسعه به تحلیل", "studio", `studio/v2/jobs/(dev-[a-f0-9]{20})/handback`, "reason comment"),
	assistantRule("PATCH", "ویرایش فایل خروجی توسعه", "studio", `studio/v2/jobs/(dev-[a-f0-9]{20})/files`, "path content expectedHash"),
	assistantRule("POST", "ثبت دیدگاه روی فایل توسعه", "studio", `studio/v2/jobs/(dev-[a-f0-9]{20})/comments`, "file line text"),
	assistantRule("POST", "انتخاب اتصال پیش‌فرض", "ai", `ai/([1-9][0-9]*)/default`, ""),
	assistantRule("POST", "تغییر مدل اتصال", "ai", `ai/([1-9][0-9]*)/model`, "model"),
	assistantRule("POST", "آزمون اتصال هوش مصنوعی", "ai", `ai/([1-9][0-9]*)/test`, ""),
	assistantRule("DELETE", "حذف اتصال هوش مصنوعی", "ai", `ai/([1-9][0-9]*)`, ""),
}

const assistantActionHelp = `MENU ACTIONS (method, path, supported body):
POST /api/teams name,title_fa,description; PATCH or DELETE /api/teams/{teamId}
POST /api/teams/{teamId}/businesses name,node_type,parent_id,description; PATCH or DELETE /api/teams/{teamId}/businesses/{businessId}; node_type MENU,SUBMENU,USE_CASE,SERVICE
POST /api/teams/{teamId}/members email,role; DELETE /api/teams/{teamId}/members/{membershipId}
POST /api/teams/{teamId}/swagger/{versionId}/activate; DELETE /api/teams/{teamId}/swagger/{versionId}
POST /api/teams/{teamId}/swagger-monitor/{sourceId}/check; DELETE /api/teams/{teamId}/swagger-monitor/{sourceId}
POST /api/swagger-monitor/events/{eventId}/read; DELETE /api/businesses/{businessId}/sources/{sourceId}
POST /api/analysis/business/{businessId}/run selectedServiceKey,fullDocument (use exact preview selection when required)
DELETE /api/analysis/{runId}; POST /api/analysis/{runId}/pause|cancel|resume|retry-ai (optional connection_id for retry)
POST /api/analysis/{runId}/review/{reviewId} selected_option APPROVE or REJECT,comment
POST /api/studio/v2/jobs analysisId,serviceIds,generationMode,reviewMode; POST /api/studio/v2/jobs/{jobId}/proceed|retry|cancel|handback
PATCH /api/studio/v2/jobs/{jobId}/files path,content,expectedHash (generated artifact only); POST /api/studio/v2/jobs/{jobId}/comments file,line,text
POST /api/ai/{id}/default|test|model (model for model); DELETE /api/ai/{id}
Use real IDs read in this turn. Only one operation per confirmation. For upload, credential, export, permission, notifications/report dialogs, workspace selection and unsupported menu operations, use a guided application page, with exact next steps. Never collect secrets in chat.`

func (a *App) assistantCheckAction(u *User, action assistantMenuAction) (string, error) {
	var rule *assistantActionRule
	var ids []string
	for i := range assistantActionRules {
		r := &assistantActionRules[i]
		if action.Method == r.method {
			if match := r.path.FindStringSubmatch(action.Path); match != nil {
				rule, ids = r, match[1:]
				break
			}
		}
	}
	if rule == nil {
		return "", errors.New("این عملیات از مسیر گفتگو تعریف نشده است. جریان معتبر یا صفحهٔ مربوط را پیشنهاد دهید")
	}
	if u.Role == "VIEWER" && rule.target != "ai" && rule.target != "event" {
		return "", errors.New("حساب مشاهده‌گر مجوز این تغییر را ندارد")
	}
	fields := map[string]bool{}
	for _, key := range rule.fields {
		fields[key] = true
	}
	for key := range action.Body {
		if !fields[key] {
			return "", fmt.Errorf("ورودی «%s» برای این عملیات ثبت نشده است", key)
		}
	}
	raw, _ := json.Marshal(action.Body)
	if len(raw) > 16<<10 {
		return "", errors.New("محتوای این عملیات بزرگ است؛ ویرایشگر بخش توسعه را باز کنید")
	}
	if role := pstr(action.Body, "role"); role != "" && role != "OWNER" && role != "ADMIN" && role != "MEMBER" && role != "VIEWER" {
		return "", errors.New("نقش انتخاب‌شده برای عضو تیم معتبر نیست")
	}
	if strings.Contains(action.Path, "/businesses") && action.Method != "DELETE" {
		switch node := pstr(action.Body, "node_type"); node {
		case "", "MENU", "SUBMENU", "FEATURE", "USE_CASE", "DOMAIN", "SERVICE":
		default:
			return "", errors.New("نوع گره معتبر نیست")
		}
	}
	if strings.HasSuffix(action.Path, "/files") && pstr(action.Body, "expectedHash") == "" {
		return "", errors.New("هش نسخهٔ فعلی فایل خروجی لازم است")
	}
	if strings.Contains(action.Path, "/review/") && pstr(action.Body, "selected_option") != "APPROVE" && pstr(action.Body, "selected_option") != "REJECT" {
		return "", errors.New("تصمیم مورد بازبینی را به صورت تأیید یا رد مشخص کنید")
	}
	if rule.target == "studio" {
		job, err := dsLoadJob(a, ids[0])
		if err != nil || !a.dsJobVisible(u, job) {
			return "", errors.New("درخواست توسعه در فضای فعلی در دسترس نیست")
		}
		return rule.title, nil
	}
	a.store.mu.RLock()
	defer a.store.mu.RUnlock()
	teamName := func(id int) (string, bool) {
		if !a.store.workspaceTeamAllowedLocked(u, id) || (u.WorkspaceMode == "team" && u.WorkspaceTeamID != id) {
			return "", false
		}
		return assistantTeamTitle(*a.store.teamByIDLocked(id)), true
	}
	var id, team int
	if len(ids) > 0 {
		id, _ = strconv.Atoi(ids[0])
	}
	var name string
	switch rule.target {
	case "team", "teamOwner":
		team = id
		if rule.target == "teamOwner" && !a.store.canManageSwaggerSourceLocked(u, team) {
			return "", errors.New("مدیریت اعضا به مجوز مدیریت تیم نیاز دارد")
		}
		if rule.target == "teamOwner" && action.Method == "DELETE" {
			memberID, _ := strconv.Atoi(action.Path[strings.LastIndex(action.Path, "/")+1:])
			for _, member := range a.store.state.Members {
				if member.ID == memberID && member.TeamID == team {
					if person := a.store.userByIDLocked(member.UserID); person != nil {
						name = person.FullName + " (" + person.Email + ")"
					}
					break
				}
			}
			if name == "" {
				return "", errors.New("عضو تیم پیدا نشد")
			}
		}
		if len(ids) > 1 {
			bid, _ := strconv.Atoi(ids[1])
			b := a.store.businessByIDLocked(bid)
			if b == nil || b.TeamID != team || b.Status == "ARCHIVED" {
				return "", errors.New("گره در این تیم پیدا نشد")
			}
			name = b.Name
			if action.Method == "PATCH" {
				if _, provided := action.Body["description"]; !provided {
					action.Body["description"] = b.Description
				}
			}
		}
		if action.Method == "PATCH" && len(ids) == 1 && rule.target == "team" {
			if _, provided := action.Body["description"]; !provided {
				if t := a.store.teamByIDLocked(team); t != nil {
					action.Body["description"] = t.Description
				}
			}
		}
		if v, exists := action.Body["parent_id"]; exists && v != nil {
			parent := a.store.businessByIDLocked(asInt(v))
			if parent == nil || parent.TeamID != team || parent.Status == "ARCHIVED" {
				return "", errors.New("گره والد در این تیم پیدا نشد")
			}
			if len(ids) > 1 {
				bid, _ := strconv.Atoi(ids[1])
				seen := map[int]bool{bid: true}
				for parent != nil {
					if seen[parent.ID] {
						return "", errors.New("انتخاب این والد باعث ایجاد چرخه در منوهای تیم می‌شود")
					}
					seen[parent.ID] = true
					if parent.ParentID == nil {
						break
					}
					parent = a.store.businessByIDLocked(*parent.ParentID)
				}
			}
		}
	case "business":
		b := a.store.businessByIDLocked(id)
		if b == nil || b.Status == "ARCHIVED" {
			return "", errors.New("بیزنس در دسترس نیست")
		}
		team, name = b.TeamID, b.Name
	case "analysis", "studioCreate":
		if rule.target == "studioCreate" {
			id = asInt(action.Body["analysisId"])
		}
		run := a.store.runByIDLocked(id)
		if run == nil || run.Archived || !a.workspaceRunAllowed(u, *run) {
			return "", errors.New("تحلیل در فضای کاری فعلی در دسترس نیست")
		}
		team, name = run.TeamID, assistantAnalysisTitle(*run, nil)
	case "event":
		for _, evt := range a.store.state.SwaggerMonitorEvents {
			if evt.ID == id {
				team, name = evt.TeamID, evt.SourceName
				break
			}
		}
		if team == 0 {
			return "", errors.New("اعلان در دسترس نیست")
		}
	case "ai":
		c := a.store.aiByIDLocked(id)
		if c == nil || c.UserID != u.ID {
			return "", errors.New("اتصال متعلق به این حساب نیست")
		}
		name = c.Label
	case "":
		if u.WorkspaceMode == "team" {
			return "", errors.New("برای ساخت تیم جدید ابتدا فضای شخصی را انتخاب کنید")
		}
		name = pstr(action.Body, "title_fa", "name")
	}
	if team > 0 {
		label, ok := teamName(team)
		if !ok {
			return "", errors.New("تیم در فضای کاری فعلی در دسترس نیست")
		}
		if name != "" {
			name = label + " · " + name
		} else {
			name = label
		}
	}
	if name != "" {
		return rule.title + " · " + name, nil
	}
	return rule.title, nil
}

func (a *App) assistantStageMenuAction(j *assistantJob, action assistantMenuAction) (string, error) {
	u, ok := a.store.authenticateWorkspaceToken(j.token, false)
	if !ok || !a.assistantScopeCurrent(j.token, j.user) {
		return "", errors.New("نشست یا فضای کاری تغییر کرده است")
	}
	if action.Body == nil {
		action.Body = map[string]any{}
	}
	title, err := a.assistantCheckAction(u, action)
	if err != nil {
		return "", err
	}
	preview, _ := json.MarshalIndent(action.Body, "", "  ")
	j.addProposal(assistantProposal{ID: assistantID(), Summary: title, Method: action.Method, Path: action.Path, Body: action.Body, Preview: string(preview)})
	return j.replyText("پیشنهاد عملیات آماده است. مقصد و جزئیات را در کارت زیر بررسی و سپس تأیید یا لغو کنید.", "Review the target and details in the proposal below. You can then confirm or cancel."), nil
}

func (a *App) handleAssistantMenuDecision(w http.ResponseWriter, r *http.Request, u *User, h *assistantHub, c *assistantConversation, p *assistantProposal) {
	fail := func(status int, detail string) {
		jsonWrite(w, status, proposalIssue(status, "OPERATION_FAILED", detail))
	}
	if p.Outcome == "executing" {
		fail(409, "اجرای قبلی نتیجهٔ ثبت‌شده ندارد. ابتدا وضعیت مورد را در بخش مربوط بررسی کنید؛ سپس در صورت نیاز درخواست جدید بدهید.")
		return
	}
	var full assistantProposal
	if h.load(fmt.Sprintf("user/%d/proposal/%s", u.ID, p.ID), &full) != nil || full.ID != p.ID || full.Path != p.Path || full.Method != p.Method {
		fail(404, "پیش‌نویس عملیات در دسترس نیست. درخواست را دوباره بفرستید.")
		return
	}
	action := assistantMenuAction{Method: full.Method, Path: full.Path, Body: anyMap(full.Body)}
	if _, err := a.assistantCheckAction(u, action); err != nil {
		fail(403, err.Error())
		return
	}
	p.Outcome = "executing"
	if err := h.saveConversation(c); err != nil {
		fail(500, "ثبت شروع عملیات انجام نشد. عملیات اجرا نشد.")
		return
	}
	result, err := a.assistantDispatch(bearerToken(r), action.Method, action.Path, action.Body)
	if err != nil {
		var issue *assistantProposalIssue
		if errors.As(err, &issue) && issue.Status < 500 {
			p.Outcome = ""
			_ = h.saveConversation(c)
			jsonWrite(w, issue.Status, issue)
			return
		}
		fail(409, "نتیجهٔ اجرای عملیات قطعی نیست. ابتدا وضعیت را در صفحهٔ مربوط بررسی کنید.")
		return
	}
	p.Applied, p.Outcome, p.ResolvedAt = true, "applied", nowISO()
	p.ResultPath = assistantMenuResultPath(action, anyMap(result))
	out := map[string]any{"outcome": "applied", "updatedAt": p.ResolvedAt, "resultPath": p.ResultPath}
	if h.saveConversation(c) != nil {
		out["warning"] = "عملیات انجام شد. ثبت نتیجه در تاریخچهٔ گفتگو ناموفق بود."
	}
	jsonWrite(w, 200, out)
}

var assistantJobResultID = regexp.MustCompile(`^dev-[a-f0-9]{20}$`)

func assistantMenuResultPath(action assistantMenuAction, result map[string]any) string {
	if action.Method == "DELETE" {
		return ""
	}
	if strings.HasPrefix(action.Path, "/api/analysis/business/") {
		if id := asInt(result["id"]); id > 0 {
			return fmt.Sprintf("/analysis/%d", id)
		}
	}
	if action.Path == "/api/teams" {
		if id := asInt(result["id"]); id > 0 {
			return fmt.Sprintf("/teams/%d", id)
		}
	}
	if strings.HasSuffix(action.Path, "/businesses") {
		if id := asInt(result["id"]); id > 0 {
			return fmt.Sprintf("/business/%d", id)
		}
	}
	if strings.HasPrefix(action.Path, "/api/studio/v2/jobs") {
		if id := pstr(anyMap(result["job"]), "id"); assistantJobResultID.MatchString(id) {
			return "/studio/job/" + id
		}
	}
	return ""
}
