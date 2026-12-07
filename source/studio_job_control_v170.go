package main

import (
	"errors"
	"net/http"
)

// Cooperative cancellation takes effect at durable stage boundaries. A network
// request already in progress may continue until its bounded provider timeout.
func dsJobShouldStop(a *App, id string) bool {
	dsMu.Lock()
	defer dsMu.Unlock()
	j, err := dsLoadJob(a, id)
	if err != nil {
		return true
	}
	if j.Status == "CANCEL_REQUESTED" || j.Status == "CANCELLED" {
		j.Status = "CANCELLED"
		_ = dsUpdateJob(a, &j, "CANCELLED", "عملیات لغو شد؛ خروجی ناقص برای استفاده یا ارسال به Git مجاز نیست", j.Progress)
		return true
	}
	return false
}
func (a *App) dsCancelJob(w http.ResponseWriter, r *http.Request) {
	u, ok := studioAccess(a, w, r, false)
	if !ok {
		return
	}
	id := r.PathValue("id")
	dsMu.Lock()
	defer dsMu.Unlock()
	j, err := dsLoadJob(a, id)
	if err != nil || j.Owner != u.ID {
		jsonError(w, 404, "درخواست توسعه متعلق به کاربر یافت نشد")
		return
	}
	if j.Status != "QUEUED" && j.Status != "RUNNING" {
		jsonError(w, 409, "فقط توسعه در صف یا در حال اجرا قابل لغو است")
		return
	}
	j.Status = "CANCEL_REQUESTED"
	if err := dsUpdateJob(a, &j, "CANCEL_REQUESTED", "درخواست لغو ثبت شد؛ پس از مرحله امن جاری اعمال می‌شود", j.Progress); err != nil {
		jsonError(w, 500, "ثبت لغو ناموفق بود")
		return
	}
	jsonWrite(w, 200, map[string]any{"job": j})
}
func (a *App) dsRetryJob(w http.ResponseWriter, r *http.Request) {
	u, ok := studioAccess(a, w, r, false)
	if !ok {
		return
	}
	id := r.PathValue("id")
	dsMu.Lock()
	old, err := dsLoadJob(a, id)
	dsMu.Unlock()
	if err != nil || old.Owner != u.ID {
		jsonError(w, 404, "درخواست توسعه متعلق به کاربر یافت نشد")
		return
	}
	if old.Status != "FAILED" && old.Status != "CANCELLED" {
		jsonError(w, 409, "فقط اجرای متوقف یا ناموفق قابل تکرار است")
		return
	}
	if dsIsJobStale(a, old) {
		jsonError(w, 409, "منابع تحلیل نسبت به توسعه قبلی تغییر کرده‌اند؛ از تحلیل جدید توسعه را آغاز کنید")
		return
	}
	run, err := dsGetRun(a, old.AnalysisID, u)
	if err != nil || run.Analysis == nil {
		jsonError(w, 404, "تحلیل مبدأ در دسترس نیست")
		return
	}
	if old.GenerationMode != dsModeDeterministic || old.ReviewMode != dsReviewNone {
		if _, _, err = dsUserEnterprise(a, u.ID, old.GenerationMode != dsModeDeterministic || old.ReviewMode == dsReviewDual); err != nil {
			jsonError(w, 422, err.Error())
			return
		}
	}
	if err = dsValidateSources(a, u.ID, dsReadSettings(a, u.ID)); err != nil {
		jsonError(w, 422, err.Error())
		return
	}
	dsMu.Lock()
	next, err := dsNewJob(a, run, u.ID, old.ServiceIDs, "QUEUED", "RETRY_FROM_"+old.ID)
	if err == nil {
		next.GenerationMode = old.GenerationMode
		next.ReviewMode = old.ReviewMode
		err = dsUpdateJob(a, &next, "QUEUED", "تلاش جدید با شناسه مستقل؛ خروجی اجرای قبلی تغییر نمی‌کند", 0)
	}
	dsMu.Unlock()
	if err != nil {
		jsonError(w, 500, errors.New("ایجاد اجرای مجدد ناموفق بود").Error())
		return
	}
	go dsDoJob(a, next.ID)
	jsonWrite(w, 202, map[string]any{"job": next, "url": "/studio/job/" + next.ID})
}
