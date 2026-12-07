# Product Analysis Agent v1.10.0 — Spec Kit / SDD Edition

نسخه ۱.۱۰.۰ با حفظ ساختار اجرایی Go/JavaScript، SQLite و مسیرهای فعلی تحلیل و توسعه، فرآیند SDD را به هر دو Agent متصل می‌کند.

## اجرای ویندوز

۱. برنامه قبلی PAA را متوقف کرده و از اطلاعات پایدار در `%LOCALAPPDATA%\ProductAnalysisAgent` پشتیبان سازگار تهیه کنید.
۲. این نسخه را در پوشه جدید Extract کنید. **فایل ZIP داخل `rollback` نسخه قبلی است** و نباید در پوشه اجرای نسخه جدید باز شود.
۳. `START_PRODUCT_ANALYSIS_AGENT.cmd` را اجرا کنید؛ نیاز به نصب SQLite یا Spec Kit CLI برای کاربران نهایی وجود ندارد.
۴. پس از ورود و انتخاب فضای کاری، Analysis Agent و Dev Studio مانند قبل قابل استفاده‌اند.

## امکانات SDD در سامانه

- تحلیل جدید: Specification اولیه از شواهد، Specification نهایی، Plan، Tasks، Contracts، Research، Data Model، Traceability، Review Gate و Convergence Report.
- تحلیل قدیمی: با دریافت بسته SDD، نمای مستندات SDD بدون حذف یا اصلاح اطلاعات اصلی ایجاد می‌شود.
- Dev Studio: کد تولیدی با مشخصات شواهد و قراردادهای مستند تطبیق داده شده و وضعیت `REVIEW_REQUIRED` برای تایید نهایی باقی می‌ماند.
- دریافت: در صفحه تحلیل و در کارت خروجی Dev Studio، بسته فشرده SDD قابل دریافت است.
- ساختار پروژه: `.specify/`, `specs/`, `.github/skills/`, `.github/workflows/`, `source/sdd_assets/`, `docs/`, `rollback/`.

## محدوده و صحت ادعا

قالب‌ها و فرمان‌های این انتشار **سازگار و اختصاصی‌سازی‌شده برای PAA** هستند، نه کپی کامل ابزار upstream. نصب و اجرای CLI رسمی `specify-cli` در محیط تولید این بسته انجام نشده است. برای استفاده از workflow رسمی IDE، CLI در سیستم توسعه متصل به اینترنت نصب و روند رسمی طبق `docs/SDD_DEVELOPMENT_GUIDE_FA.md` اجرا شود. کاربران عادی به CLI نیاز ندارند.

خروجی Dev Studio یک Scaffold قابل بررسی است و بدون Build و آزمون واقعی پروژه هدف، محصول آماده استقرار محسوب نمی‌شود.

## سندهای مهم

- `docs/SDD_DEVELOPMENT_GUIDE_FA.md`
- `.specify/README.md`
- `.specify/memory/constitution.md`
- `specs/001-analysis-agent-sdd/`
- `specs/002-devstudio-sdd/`
- `specs/003-database-rollback/`
- `specs/004-sdd-visual-workflow/`
- `QA_REPORT_v1_10_0_FA.md`
