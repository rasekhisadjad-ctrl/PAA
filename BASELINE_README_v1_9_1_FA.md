# Product Analysis Agent 1.9.1 — Swagger Stability & Diff Intelligence

نسخه اصلاحی Windows x64 بر پایه 1.9.0، شامل EXE، سورس کامل Go/Frontend، آزمون‌ها، یادداشت انتشار و دو راهنمای PDF پایه از 1.9.0.

## شروع

`START_PRODUCT_ANALYSIS_AGENT.cmd` اجرا شود. داده SQLite مستقل در `%LOCALAPPDATA%\ProductAnalysisAgent` باقی می‌ماند. پیش از نخستین ارتقا از اطلاعات موجود پشتیبان کامل تهیه شود.

## رفع مشکل گزارش‌های بزرگ

رویدادهای حجیم Swagger اکنون با خلاصه سرویس‌محور و صفحات ۶۰ ردیفی خوانده می‌شوند. نام مستند تحلیل، جزییات فیلدهای اضافه/حذف/تغییر کرده، خروجی‌های CSV/JSON/HTML/Markdown و فیلتر/مرتب‌سازی جدول‌ها اضافه شده‌اند.

## مستندات

- `docs/PAA_v1_9_0_Full_User_Guide_FA.pdf`: راهنمای پایه سامانه
- `docs/PAA_v1_9_0_Database_SQL_Guide_FA.pdf`: ساختار پایگاه داده و کنسول SQL
- `RELEASE_NOTES_v1_9_1_FA.md`: تغییرات جدید Swagger و UI
- `INSTALL_UPGRADE_v1_9_1_FA.md`: نحوه ارتقا بدون حذف داده
- `QA_REPORT_v1_9_1_FA.md`: آزمون‌های واقعی و محدودیت‌ها

برای استفاده تیمی در محیط سازمانی، ممیزی امنیت و آزمون روی شبکه واقعی همچنان ضروری است.
