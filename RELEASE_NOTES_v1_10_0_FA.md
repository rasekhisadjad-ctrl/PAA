# تغییرات نسخه PAA 1.10.0 — SDD / Spec Kit

## Analysis Agent

- تولید Draft Specification پیش از مرحله معنایی AI و تولید بسته کامل Specification/Plan/Tasks/Contracts/Trace پس از تحلیل.
- گیت دریافت اطلاعات بدون شواهد و ثبت Reviewهای باز به‌عنوان `NEEDS_REVIEW`.
- گزارش `convergence-report.json` همراه وضعیت قابل راستی‌آزمایی؛ ساخت فایل به معنی اجرای CLI یا آزمون نهایی نیست.
- پشتیبانی دریافت بسته برای تحلیل‌های قدیمی به‌صورت افزایشی، با کنترل دسترسی فضای کاری.

## Dev Studio

- استفاده از Spec و قراردادهای مرجع برای محدودکردن خروجی مدل توسعه.
- اتصال سرویس‌های انتخاب‌شده به شناسه اصلی تحلیل و رد شناسه نامعتبر.
- ثبت Hash فایل‌های کد، گزارش مغایرت‌ها، Quality Gate و Tasks اجرانشده در بسته SDD توسعه.
- دانلود بسته SDD مستقل همراه با خروجی Job؛ ادعای Build واقعی/انتشار خودکار وجود ندارد.

## ابزار توسعه و ساختار مخزن

- `.specify/memory`, `.specify/templates`, `.specify/templates/commands`, `.specify/scripts/bash`, `.specify/scripts/powershell`.
- `.github/skills/speckit.*`, `.github/workflows/sdd-quality.yml`.
- چهار Feature مستند و بررسی‌شده در `specs/`.
- ابزار اعتبارسنجی `python3 scripts/validate_sdd.py`، همگام‌سازی `python3 scripts/sync_constitution.py` و تست‌های `source/sdd_runtime_v110_test.go`.

## پایداری

- بدون حذف یا تغییر جدول‌های SQLite. فایل `source/sqlite_persistence.go` با نسخه قبلی یکسان است.
- نسخه کامل قدیمی داخل `rollback` محفوظ است.
- عدم تغییر قواعد برنامه Dev Studio، ارتباط BFF و مستندات مرجع.
- مراحل SSO تیم BCP و Jira وارد این نسخه نشده‌اند.

## محدودیت تایید نهایی

- `specify-cli` رسمی در محیط ساخت نصب/اجرا نشده؛ CLI مستقل در ماشین توسعه قابل نصب است.
- تست‌های Go و JS و cross-compile اجرا شده، اما تست واقعی Windows سازمانی، AI سازمانی، BRDP monorepo build و پذیرش انسانی هنوز باید انجام شوند.
