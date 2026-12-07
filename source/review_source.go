package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
)

const sourceSwagger = "USE_SWAGGER"
const sourceAPIDoc = "USE_API_DOC"

func isSourceReviewChoice(choice string) bool {
	return choice == sourceSwagger || choice == sourceAPIDoc
}

func sourceFieldSide(conflict map[string]any) string {
	if side := pstr(conflict, "fieldSide"); side == "requestFields" || side == "responseFields" {
		return side
	}
	text := pstr(conflict, "comment")
	if strings.Contains(text, "در ورودی") || pstr(conflict, "category") == "REQUIRED" {
		return "requestFields"
	}
	if strings.Contains(text, "در خروجی") {
		return "responseFields"
	}
	return ""
}

func sourceReviewMissing(v any) bool {
	if v == nil {
		return true
	}
	s, ok := v.(string)
	if !ok {
		return false
	}
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "", "NOT_FOUND", "NOT_SPECIFIED", "—":
		return true
	}
	return false
}

func applySourceReview(model map[string]any, key, choice, comment string) error {
	if !isSourceReviewChoice(choice) {
		return errors.New("مبنای نظر نهایی را از Swagger یا API Doc انتخاب کنید.")
	}
	for _, row := range asSlice(model["conflicts"]) {
		conflict := anyMap(row)
		if pstr(conflict, "conflictId") != key {
			continue
		}
		if err := applySourceEvidence(model, conflict, choice); err != nil {
			return err
		}
		conflict["reviewStatus"] = "APPROVE"
		conflict["reviewSource"] = choice
		conflict["reviewComment"] = comment
		conflict["resolution"] = choice
		conflict["humanReviewRequired"] = false
		return nil
	}
	return errors.New("شواهد این مغایرت برای ثبت نظر نهایی در دسترس نیست.")
}

func applySourceEvidence(model, conflict map[string]any, choice string) error {
	category := pstr(conflict, "category")
	value := conflict["swaggerValue"]
	if choice == sourceAPIDoc {
		value = conflict["apiDocValue"]
	}
	if (category != "FIELDS_NOT_VERIFIED_IN_SWAGGER" || choice != sourceSwagger) && sourceReviewMissing(value) {
		return errors.New("برای منبع انتخاب‌شده شاهد کافی ثبت نشده است.")
	}
	ref, name, _ := strings.Cut(pstr(conflict, "targetRef"), ".")
	for _, raw := range asSlice(model["services"]) {
		svc := anyMap(raw)
		if pstr(svc, "serviceId") != ref {
			continue
		}
		switch category {
		case "ENDPOINT", "HTTP_METHOD":
			contract := anyMap(svc["effectiveContract"])
			v, ok := value.(string)
			if !ok {
				return errors.New("مقدار مسیر یا متد در منبع انتخاب‌شده معتبر نیست.")
			}
			if category == "ENDPOINT" {
				if !strings.HasPrefix(canonicalDocumentRoute(v), "/") && !strings.HasPrefix(v, "https://") && !strings.HasPrefix(v, "http://") {
					return errors.New("مسیر منبع انتخاب‌شده معتبر نیست.")
				}
				contract["endpoint"] = canonicalDocumentRoute(v)
			} else {
				v = strings.ToUpper(strings.TrimSpace(v))
				switch v {
				case "GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS", "TRACE":
				default:
					return errors.New("متد منبع انتخاب‌شده معتبر نیست.")
				}
				contract["method"] = v
				svc["usageType"] = usageType(v)
			}
			svc["effectiveContract"] = contract
		case "REQUIRED", "FIELD_TYPE":
			field := uniqueReviewedField(svc, name, sourceFieldSide(conflict))
			if field == nil {
				return errors.New("فیلد مقصد در این سرویس به‌صورت یکتا شناسایی نشد.")
			}
			applyReviewedField(field, category, value)
		case "FIELDS_NOT_VERIFIED_IN_SWAGGER":
			if err := applySourceFieldSet(svc, conflict, choice); err != nil {
				return err
			}
		case "SOURCE_DUPLICATE_OPERATION":
			if choice != sourceAPIDoc {
				return errors.New("این مغایرت فقط در API Doc ثبت شده است.")
			}
		default:
			return errors.New("این نوع مغایرت شاهد قابل اعمال برای منبع انتخاب‌شده ندارد.")
		}
		conflict["effectiveValue"] = value
		return nil
	}
	return errors.New("سرویس مرتبط با این مغایرت در تحلیل موجود نیست.")
}

func uniqueReviewedField(svc map[string]any, name, side string) map[string]any {
	var exact, leaf []map[string]any
	for _, key := range []string{"requestFields", "responseFields"} {
		if side != "" && side != key {
			continue
		}
		for _, raw := range asSlice(svc[key]) {
			f := anyMap(raw)
			n := pstr(f, "technicalName")
			if strings.EqualFold(n, name) {
				exact = append(exact, f)
			} else if strings.HasSuffix(strings.ToLower(n), "."+strings.ToLower(name)) {
				leaf = append(leaf, f)
			}
		}
	}
	if len(exact) == 1 {
		return exact[0]
	}
	if len(exact) == 0 && len(leaf) == 1 {
		return leaf[0]
	}
	return nil
}

func applyReviewedField(field map[string]any, category string, value any) {
	contract := anyMap(field["effectiveContract"])
	switch category {
	case "REQUIRED":
		contract["required"] = asBool(value)
		field["reviewedRequired"] = true
	case "FIELD_TYPE":
		contract["dataType"] = value
		field["reviewedType"] = true
	}
	field["effectiveContract"] = contract
}

func applySourceFieldSet(svc, conflict map[string]any, choice string) error {
	names := map[string]bool{}
	for _, name := range strings.Split(pstr(conflict, "apiDocValue"), ",") {
		if name = strings.TrimSpace(name); name != "" {
			names[strings.ToLower(name)] = true
		}
	}
	if len(names) == 0 {
		return errors.New("فهرست فیلدهای این مغایرت در شواهد ثبت نشده است.")
	}
	side := sourceFieldSide(conflict)
	if side == "" {
		for _, key := range []string{"requestFields", "responseFields"} {
			for _, row := range asSlice(svc[key]) {
				f := anyMap(row)
				if pstr(f, "evidenceSource") != "API_DOC_ONLY" || !names[strings.ToLower(pstr(f, "technicalName"))] {
					continue
				}
				if side != "" && side != key {
					return errors.New("جهت ورودی یا خروجی فیلدهای این مغایرت مشخص نیست.")
				}
				side = key
			}
		}
	}
	if side == "" {
		return errors.New("فیلدهای مستندشدهٔ این مغایرت پیدا نشدند.")
	}
	fields := asSlice(svc[side])
	out := make([]any, 0, len(fields))
	for _, row := range fields {
		f := anyMap(row)
		if pstr(f, "evidenceSource") != "API_DOC_ONLY" || !names[strings.ToLower(pstr(f, "technicalName"))] {
			out = append(out, row)
			continue
		}
		if choice == sourceAPIDoc {
			doc := anyMap(f["documentContract"])
			if v := pstr(doc, "dataType"); v != "" {
				applyReviewedField(f, "FIELD_TYPE", v)
			}
			if asBool(doc["requiredKnown"]) {
				applyReviewedField(f, "REQUIRED", doc["required"])
			}
			f["sourceValidationStatus"] = "USER_CONFIRMED_API_DOC"
			out = append(out, row)
		}
	}
	svc[side] = out
	return nil
}

func (a *App) resolveSourceReviews(w http.ResponseWriter, u *User, runID int, ids []int, choice string, comments map[string]string) {
	if !isSourceReviewChoice(choice) || len(ids) == 0 || len(ids) > 1000 {
		jsonError(w, 400, "مبنای نظر نهایی را از Swagger یا API Doc انتخاب کنید.")
		return
	}
	if u.Role == "VIEWER" {
		jsonError(w, 403, "برای ثبت نظر نهایی دسترسی ویرایش لازم است.")
		return
	}
	a.presentationMu.Lock()
	defer a.presentationMu.Unlock()
	a.store.mu.Lock()
	run := a.store.runByIDLocked(runID)
	if run == nil || !a.store.hasTeamAccessLocked(u.ID, u.Role, run.TeamID) {
		a.store.mu.Unlock()
		jsonError(w, 404, "تحلیل پیدا نشد")
		return
	}
	if run.Status == "QUEUED" || run.Status == "RUNNING" {
		a.store.mu.Unlock()
		jsonError(w, 409, "بعد از پایان تحلیل نظر نهایی را ثبت کنید.")
		return
	}
	raw, err := json.Marshal(run.Analysis)
	var model map[string]any
	if err != nil || json.Unmarshal(raw, &model) != nil || model == nil {
		a.store.mu.Unlock()
		jsonError(w, 409, "شواهد تحلیل آماده نیستند.")
		return
	}
	byID := make(map[int]int)
	hidden := hiddenExampleConflictIDs(model)
	for i, d := range a.store.state.Reviews {
		if d.RunID == runID && !hiddenExampleReview(d, hidden) {
			byID[d.ID] = i
		}
	}
	seen := make(map[int]bool)
	var indices []int
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		i, ok := byID[id]
		if !ok || a.store.state.Reviews[i].Category != "CONTRACT" || a.store.state.Reviews[i].Status != "OPEN" {
			a.store.mu.Unlock()
			jsonError(w, 409, "یکی از موارد انتخاب‌شده دیگر آمادهٔ ثبت نظر نهایی نیست.")
			return
		}
		if err = applySourceReview(model, a.store.state.Reviews[i].DecisionKey, choice, comments[strconv.Itoa(id)]); err != nil {
			a.store.mu.Unlock()
			jsonError(w, 409, err.Error())
			return
		}
		indices = append(indices, i)
	}
	previousRun := *run
	previous := make([]ReviewDecision, 0, len(indices))
	for _, i := range indices {
		d := &a.store.state.Reviews[i]
		previous = append(previous, *d)
		d.SelectedOption = choice
		d.ResolutionComment = comments[strconv.Itoa(d.ID)]
		d.Status = "RESOLVED"
		d.ResolvedBy = u.ID
		d.ResolvedAt = nowISO()
	}
	bindDocumentConfigs(model)
	summary := anyMap(model["analysisSummary"])
	summary["fieldsAnalyzed"] = countFields(model)
	model["analysisSummary"] = summary
	run.Analysis = model
	open := updateAnalysisReviewStatus(run, a.store.state.Reviews)
	recordAnalysisRevision(run, "ثبت نظر نهایی بر اساس شواهد")
	if err = a.store.saveLocked(); err != nil {
		*run = previousRun
		for j, i := range indices {
			a.store.state.Reviews[i] = previous[j]
		}
		a.store.mu.Unlock()
		jsonError(w, 500, "ذخیرهٔ نظر نهایی ناموفق بود. دوباره تلاش کنید.")
		return
	}
	dir, status := run.DocumentationDir, run.Status
	updatedRun := *run
	a.store.mu.Unlock()
	updated := false
	warning := ""
	if dir == "" {
		warning = "نظر نهایی ثبت شد اما فایل‌های خروجی این تحلیل در دسترس نیستند"
	} else if jsonCopy, e := json.Marshal(model); e == nil {
		var output map[string]any
		if json.Unmarshal(jsonCopy, &output) == nil {
			updated = refreshOutputDocs(output, dir, runID) == nil
			updatedRun.Analysis = output
			if updated {
				files, sddStatus, e := sddScopedFiles(updatedRun, open)
				if e == nil {
					e = sddWriteAnalysis(dir, files)
				}
				if e != nil {
					warning = "نظر نهایی ثبت شد اما نوسازی مشخصات Spec Kit انجام نشد."
				} else {
					a.store.mu.Lock()
					if latest := a.store.runByIDLocked(runID); latest != nil {
						latest.SDDStatus = sddStatus
						_ = a.store.saveLocked()
					}
					a.store.mu.Unlock()
				}
			}
		}
	}
	if !updated && warning == "" {
		warning = "نظر نهایی ثبت شد اما نوسازی مستند انجام نشد. مستندات را دوباره باز کنید."
	}
	jsonWrite(w, 200, map[string]any{"ok": true, "runStatus": status, "documentsUpdated": updated, "warning": warning, "count": len(indices)})
}

func (a *App) handleSourceReviewBulk(w http.ResponseWriter, r *http.Request, u *User) {
	var in struct {
		Selected string            `json:"selected_option"`
		IDs      []int             `json:"review_ids"`
		Comments map[string]string `json:"comments"`
	}
	if decodeJSON(r, &in) != nil {
		jsonError(w, 400, "درخواست نظر نهایی معتبر نیست.")
		return
	}
	id, _ := strconv.Atoi(r.PathValue("id"))
	a.resolveSourceReviews(w, u, id, in.IDs, in.Selected, in.Comments)
}
