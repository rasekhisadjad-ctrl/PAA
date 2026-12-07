# Product Analysis Agent 1.10.1 — SpecKit_SDD

این بسته شامل فایل اجرایی واقعی ویندوز، سورس Go/JavaScript، آزمون‌ها و راهنمای ارتقا است

## راه‌اندازی

- برنامه قبلی باید پیش از اجرای این نسخه بسته شود
- فایل `START_PRODUCT_ANALYSIS_AGENT.cmd` در ریشه بسته قرار دارد
- مسیر داده‌ها ثابت است: `%LOCALAPPDATA%\ProductAnalysisAgent`
- حذف تایمر نشست به معنی حذف امکان خروج دستی نیست
- اتصال توکن AI تابع زمان انقضای سرویس مربوطه باقی می‌ماند

## فایل‌های اصلاح‌شده

- `source/auth.go` و `source/workspace_security_v190.go`: کنترل نشست بدون انقضای ۱۰ دقیقه‌ای
- `source/web/app.js`: حذف خروج ناخواسته هنگام 401 و محافظت از رندرهای هم‌زمان
- `source/web/swagger_monitor.js`: دریافت فایل احراز هویت‌شده و جلوگیری از Polling هم‌پوشان
- `source/swagger_monitor_report_v191.go`: فایل HTML آفلاین با جدول صفحه‌بندی‌شده
- `source/web/font_ui_v192.css`: فونت یکنواخت واسط
- `source/web/headings_v192.js`: عنوان‌های بدون نقطه پایانی
- `source/session_swagger_v192_test.go`: آزمون نشست و خروجی‌های Swagger

## حفاظت داده

تغییرات صرفاً در برنامه اعمال شده‌اند؛ Schema دیتابیس و داده‌های ذخیره‌شده تغییر نمی‌کنند

## محدودیت آزمون

Go، go vet، ساخت EXE و آزمون‌های JavaScript در این محیط انجام شده‌اند؛ اجرای واقعی در Windows سازمانی و مرورگر Chrome آن محیط هنوز تأیید نشده است
