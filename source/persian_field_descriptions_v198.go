package main

import "strings"

// Evidence-derived Persian descriptions for the shared response envelope and
// Ozone contracts. Unknown business semantics are never guessed or copied from
// untranslated technical comments; the technical field name stays unchanged.
func persianFieldExplanation(field, english string) string {
	f := strings.ToLower(strings.TrimSpace(field))
	if n := strings.LastIndex(f, "]."); n >= 0 {
		f = f[n+2:]
	} else if n := strings.LastIndex(f, "."); n >= 0 {
		f = f[n+1:]
	}
	dict := map[string]string{
		"date":             "تاریخ و زمان تولید پاسخ سرویس",
		"timestamp":        "مهر زمانی تولید پاسخ سرویس برای ثبت و ردیابی رخداد",
		"issuccess":        "مشخص می‌کند عملیات با موفقیت انجام شده است یا خیر",
		"rscode":           "کد نتیجه بازگردانده‌شده توسط سرویس",
		"referencenumber":  "شماره مرجع برای پیگیری درخواست",
		"message":          "پیام قابل‌فهم مربوط به نتیجه عملیات",
		"errorlist":        "فهرست خطاهای رخ‌داده هنگام اجرای درخواست؛ در پاسخ موفق معمولاً خالی است",
		"code":             "کد اختصاصی خطا برای شناسایی علت شکست عملیات",
		"issuer":           "نام سامانه‌ای که خطا را صادر کرده است",
		"details":          "جزئیات فنی خطا برای عیب‌یابی",
		"path":             "مسیر سرویس یا محل فیلدی که موجب خطا شده است",
		"technicalmessage": "پیام فنی خطا برای بررسی و ثبت در گزارش خطا",
		"resultdata":       "داده اصلی نتیجه عملیات؛ ساختار آن متناسب با نوع سرویس است",
		"chunks":           "فهرست نتایج اجرای بخش‌های پردازشی درخواست دسته‌ای",
		"chunknumber":      "شماره ترتیبی بخش پردازش‌شده",
		"startindex":       "موقعیت شروع رکوردهای این بخش در مجموعه اصلی",
		"endindex":         "موقعیت پایان رکوردهای این بخش در مجموعه اصلی، شامل آخرین رکورد",
		"recordcount":      "تعداد رکوردهای قرارگرفته در این بخش پردازشی",
		"successcount":     "تعداد رکوردهایی که پردازش آن‌ها با موفقیت انجام شده است",
		"failurecount":     "تعداد رکوردهایی که پردازش آن‌ها ناموفق بوده است",
		"totalrecords":     "تعداد کل رکوردهای درخواست دسته‌ای",
		"errors":           "فهرست پیام‌های خطای ثبت‌شده هنگام پردازش رکوردها",
		"results":          "نتیجه اجرای درخواست‌های دسته‌ای به‌همراه اطلاعات پاسخ هر رکورد",
		"status":           "وضعیت پردازش یا نتیجه اجرای عملیات",
		"pagenumber":       "شماره صفحه نتایج جست‌وجو",
		"pagesize":         "تعداد رکوردهای درخواستی در هر صفحه",
		"totalcount":       "تعداد کل رکوردهای قابل بازیابی",
		"items":            "فهرست رکوردهای بازیابی‌شده در صفحه جاری",
		"uuid":             "شناسه یکتای آیتم دسته‌ای برای شناسایی و رهگیری",
		"identifier":       "شناسه یا برچسب ثبت‌شده برای آیتم دسته‌ای",
		"datetime":         "زمان ثبت یا تعیین‌شده برای آیتم دسته‌ای",
		"servicename":      "نام سرویس مقصد برای ارسال رکوردهای دسته‌ای",
		"endpoint":         "نشانی مقصد درخواست یا سرویس فراخوانی‌شده",
		"response":         "پاسخ دریافت‌شده از سرویس مقصد",
		"strategytype":     "شیوه پردازش و ارسال درخواست دسته‌ای به مقصد",
		"filetype":         "نوع داده یا فایل ورودی برای پردازش رکوردها",
		"parameters":       "تنظیمات و پارامترهای تکمیلی مربوط به روش پردازش",
		"data":             "محتوای داده ارسال‌شده برای پردازش",
		"name":             "نام تعریف‌شده برای سرویس مقصد",
		"template":         "قالب تعیین‌شده برای تبدیل رکوردها پیش از ارسال به مقصد",
	}
	if fa := dict[f]; fa != "" {
		return fa
	}
	// Unknown descriptions remain reviewable; do not print English prose verbatim.
	if english != "" {
		return "توضیح فارسی دقیق این فیلد در منبع ثبت نشده است؛ برای تعیین معنای کسب‌وکاری بررسی شود"
	}
	return ""
}
