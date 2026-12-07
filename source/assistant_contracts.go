package main

// These are application operations, not arbitrary SQL or host commands. The
// normal route handlers still authenticate the session and authorize each call.
func assistantCapabilities() []map[string]any {
	return []map[string]any{
		{"method": "GET", "path": "/api/teams", "purpose": "تیم‌های مجاز"},
		{"method": "GET", "path": "/api/teams/{teamId}", "purpose": "منابع، بیزنس‌ها و نسخه‌های Swagger تیم"},
		{"method": "GET", "path": "/api/businesses/{businessId}", "purpose": "منابع و وضعیت بیزنس"},
		{"method": "GET", "path": "/api/analysis/{runId}", "purpose": "نتیجهٔ تحلیل"},
		{"method": "GET", "path": "/api/dashboard/runs", "purpose": "فهرست تحلیل‌ها"},
		{"method": "POST", "path": "/api/analysis/business/{businessId}/run", "body": map[string]any{}, "purpose": "شروع تحلیل با منطق جلوگیری از اجرای تکراری سامانه"},
		{"method": "POST", "path": "/api/analysis/{runId}/review/{reviewId}", "body": map[string]any{"status": "APPROVED", "note": "توضیح تصمیم"}, "purpose": "ثبت تصمیم بازبینی"},
		{"method": "POST", "path": "/api/analysis/{runId}/retry-ai", "body": map[string]any{}, "purpose": "ادامهٔ تحلیل ناتمام"},
		{"method": "GET", "path": "/api/swagger-monitor", "purpose": "منابع Swagger"},
		{"method": "GET", "path": "/api/swagger-monitor/events", "purpose": "تاریخچهٔ تغییرات Swagger"},
		{"method": "GET", "path": "/api/swagger-monitor/events/{eventId}/changes?limit=100", "purpose": "جزئیات تغییرات سرویس و فیلد"},
		{"method": "POST", "path": "/api/teams/{teamId}/swagger-monitor/{sourceId}/check", "body": map[string]any{}, "purpose": "بررسی مجدد Swagger"},
		{"method": "GET", "path": "/api/studio/v2/jobs", "purpose": "درخواست‌های توسعه"},
		{"method": "GET", "path": "/api/studio/v2/jobs/{jobId}", "purpose": "وضعیت توسعه"},
		{"method": "GET", "path": "/api/studio/v2/jobs/{jobId}/files?path={relativePath}", "purpose": "خواندن فایل توسعه و هش فعلی"},
		{"method": "PATCH", "path": "/api/studio/v2/jobs/{jobId}/files", "body": map[string]any{"path": "مسیر نسبی فایل", "content": "محتوای جدید", "expectedHash": "هش نسخهٔ فعلی"}, "purpose": "اصلاح فایل توسعه همراه با کنترل نسخه و تاریخچه"},
		{"method": "POST", "path": "/api/studio/v2/jobs", "body": map[string]any{"analysisId": 0, "serviceIds": []string{}}, "purpose": "ایجاد درخواست توسعه. شناسه‌های واقعی تحلیل و سرویس را جایگزین کنید"},
		{"method": "POST", "path": "/api/studio/v2/jobs/{jobId}/proceed", "body": map[string]any{}, "purpose": "ادامهٔ توسعهٔ نیازمند تأیید"},
		{"method": "POST", "path": "/api/studio/v2/jobs/{jobId}/retry", "body": map[string]any{}, "purpose": "تلاش مجدد توسعه"},
		{"method": "POST", "path": "/api/studio/v2/jobs/{jobId}/cancel", "body": map[string]any{}, "purpose": "توقف توسعه"},
		{"tool": "paa_sql", "tables": []string{"analysis_runs", "teams", "businesses", "swagger_versions", "review_decisions"}, "purpose": "SELECT خواندنی در فضای مجاز کاربر"},
		{"tool": "paa_propose_edit", "purpose": "اصلاح فیلدهای مدل تحلیل با revision و JSON pointer. قالب‌های خروجی از مدل اصلاح‌شده تولید می‌شوند"},
	}
}
