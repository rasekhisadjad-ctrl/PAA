# PAA — دستیار تحلیل محصول

**برای استفاده، فقط [آخرین ZIP برنامه را از Releases دانلود کنید](https://github.com/rasekhisadjad-ctrl/PAA/releases/latest)،
آن را از حالت فشرده خارج کنید و `ProductAnalysisAgent.exe` را اجرا کنید.**
نصب Go، Node، Python یا دریافت سورس لازم نیست. فایل «Source code (zip)» بستهٔ
اجرایی نیست؛ فایل `PAA-…-windows-x64.zip` را از قسمت Assets بگیرید.

اگر اجرای دوبارهٔ EXE به‌خاطر اشغال پورت **8765** ممکن نبود، اول فایل
`STOP_PRODUCT_ANALYSIS_AGENT.cmd` داخل همان بسته را اجرا کنید؛ سپس EXE را باز کنید.
برای اجرای دستور از PowerShell در پوشهٔ استخراج‌شده:

```powershell
.\STOP_PRODUCT_ANALYSIS_AGENT.cmd
```

این دستور اجرای قبلی PAA را به‌اجبار می‌بندد؛ کار در حال اجرا متوقف می‌شود.
اگر برنامهٔ دیگری پورت را گرفته باشد، این اسکریپت آن را نمی‌بندد؛ آن برنامه را
شناسایی و به روش خودش متوقف کنید. خطای دسترسی ممکن است به اجرای اسکریپت با
دسترسی Administrator نیاز داشته باشد.

ZIP رسمی **2.0.54** از سورس `60b49b0` ساخته شده و
[کنترل‌های انتشار و راه‌اندازی بومی Windows](https://github.com/rasekhisadjad-ctrl/PAA/actions/runs/47933166399) را گذرانده است.

## دربارهٔ برنامه

PAA (Product Analysis Agent) is a Windows application built with Go, native
SQLite and an embedded HTML/CSS/JavaScript interface. It helps analysts turn API
documents, OpenAPI contracts and supplied UI evidence into traceable analysis,
verification documents and development scaffolds that require human review.

این پروژه برای تحلیل‌گرانی است که تحلیل محصول و توسعه با کمک AI انجام می‌دهند.
سورس در Git نگهداری می‌شود؛ برنامهٔ قابل اجرا از بخش
[Releases](https://github.com/rasekhisadjad-ctrl/PAA/releases) دریافت می‌شود.
در هر انتشار شماره‌دار، ZIP همان نسخه همراه هش و توضیح محدودیت‌ها قرار می‌گیرد.

## شروع استفاده

بستهٔ Windows x64 را در پوشه‌ای مستقل استخراج و
`ProductAnalysisAgent.exe` را اجرا کنید؛ فایل `START_PRODUCT_ANALYSIS_AGENT.cmd`
هم میان‌بر همین کار است. Chrome یا Edge برای برخی
خروجی‌های PDF و تصویر لازم است. اتصال AI از تنظیمات خود برنامه انجام می‌شود.
اسرار و اطلاعات واقعی کاربران را داخل پوشهٔ سورس قرار ندهید.

داده‌های نصب عادی در `%LOCALAPPDATA%\ProductAnalysisAgent` قرار دارند.
نسخه‌های موجود SQLite و آرتیفکت‌های قبلی باید حفظ شوند. Git جای پشتیبان
دادهٔ برنامه نیست؛ پیش از ارتقا از قابلیت پشتیبان خود برنامه استفاده کنید.

## توسعه و نگهداری

- [فهرست زندهٔ کارها، اولویت‌ها و کارهای عقب‌افتاده](WORKBOARD.md)
- [راهنمای کار با پروژه برای تحلیل‌گر](docs/ANALYST_GUIDE_FA.md)
- [پیش‌نیازها، بررسی و ساخت برنامه](docs/DEVELOPMENT.md)
- [متن پیشنهادی Personalization](docs/CODEX_PERSONALIZATION_FA.md)
- [مستندات و انتشارهای تاریخی](docs/history/README.md)
- [مجوز MIT](LICENSE)

محصول جاری یک مسیر توسعه دارد. Legacy فقط سابقهٔ تاریخی است. تولید کد در
Dev Studio به معنی تأیید برای محیط عملیاتی مقصد نیست. کنترل‌های خودکار، اجرای
بومی Windows و اتصال واقعی سرویس‌ها هرکدام شواهد مستقل دارند.

محدودیت بازسازی دارایی‌های بصری در
[یادداشت فونت‌ها](docs/SOURCE_ASSET_NOTICE_FA.md) توضیح داده شده است.
