# PAA — دستیار تحلیل محصول

PAA (Product Analysis Agent) is a Windows application built with Go, native
SQLite and an embedded HTML/CSS/JavaScript interface. It helps analysts turn API
documents, OpenAPI contracts and supplied UI evidence into traceable analysis,
verification documents and development scaffolds that require human review.

این پروژه برای تحلیل‌گرانی است که تحلیل محصول و توسعه با کمک AI انجام می‌دهند.
سورس در Git نگهداری می‌شود؛ برنامهٔ قابل اجرا از بخش
[Releases](https://github.com/rasekhisadjad-ctrl/PAA/releases) دریافت می‌شود.
ممکن است هنگام مهاجرت هنوز انتشار جدید قابل نصب در آن بخش وجود نداشته باشد.

## شروع استفاده

بستهٔ Windows x64 را در پوشه‌ای مستقل استخراج و
`START_PRODUCT_ANALYSIS_AGENT.cmd` را اجرا کنید. Chrome یا Edge برای برخی
خروجی‌های PDF و تصویر لازم است. اتصال AI از تنظیمات خود برنامه انجام می‌شود.
اسرار و اطلاعات واقعی کاربران را داخل پوشهٔ سورس قرار ندهید.

داده‌های نصب عادی در `%LOCALAPPDATA%\ProductAnalysisAgent` قرار دارند.
نسخه‌های موجود SQLite و آرتیفکت‌های قبلی باید حفظ شوند. Git جای پشتیبان
دادهٔ برنامه نیست؛ پیش از ارتقا از قابلیت پشتیبان خود برنامه استفاده کنید.

## توسعه و نگهداری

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
