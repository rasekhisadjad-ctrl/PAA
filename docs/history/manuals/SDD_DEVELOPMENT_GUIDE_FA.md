# راهنمای فنی توسعه مبتنی بر Spec Kit — PAA 1.10.0

## ساختار

- `.specify/memory/constitution.md`: قانون اساسی یگانه پروژه.
- `.specify/templates/`: الگوهای سازگار با Spec Kit و متناسب با PAA.
- `.specify/scripts/powershell/`: ابزار آماده‌سازی در ویندوز.
- `.specify/scripts/bash/`: ابزار آماده‌سازی در Linux/macOS.
- `.github/skills/`: دستورهای راهنمای عامل کدنویسی؛ پس از نصب ابزار رسمی، می‌توان نسخه‌های upstream را با کنترل Diff جایگزین کرد.
- `specs/`: مشخصات شماره‌دار با طرح، تسک‌ها، قرارداد، پژوهش، مدل داده و گزارش همگرایی.
- `source/sdd_runtime_v110.go`: تولید آرتیفکت SDD در هنگام تحلیل و توسعه.

## اجرای Workflow

۱. `specify version` بعد از نصب رسمی `specify-cli` روی ماشین توسعه. اجرای خود PAA هیچ وابستگی به این ابزار ندارد.

۲. مشخصات جدید تحت `specs/<شماره>-<موضوع>/spec.md` ساخته و بازبینی می‌شود.

۳. مراحل `constitution → specify → clarify → plan → checklist → tasks → analyze → implement → converge` در عامل کدنویسی اجرا و نتایج تأیید می‌شوند. فایل‌های تطبیقی داخل مخزن صرفاً جایگزین اجرای Agent رسمی نیستند.

۴. `python scripts/sync_constitution.py` و `python scripts/validate_sdd.py` اجرا شوند؛ سپس `cd source && go test ./... && go vet ./...`.

۵. `GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o ProductAnalysisAgent.exe .` برای تولید EXE؛ از خطای ساخت نباید با جایگزینی نسخه قدیمی چشم‌پوشی شود.

## مسیر تولید خودکار

در تحلیل: `Source Normalization → Draft Spec → Semantic AI → Source Review → Final Spec/Plan/Tasks/Trace → Document Export`. بسته در مستند همان تحلیل ذخیره می‌شود و از صفحه تحلیل قابل دریافت است.

در توسعه: `Read Source Spec → Verify service refs → Generate React/Docs → AI bounded refinement using Spec/Contract → Reconcile outputs → Convergence Report → Human Review`. بسته Dev Studio زیر `sdd/` قرار می‌گیرد و قابل دانلود است.

در خروجی، `REVIEW_REQUIRED` به معنی تأیید اجرایی نیست. آزمایش TypeScript، امنیت و Build باید در مخزن نهایی BRDP واقعی اجرا شوند.

## سازگاری داده

نصب جدید همچنان دیتابیس SQLite واقع در `%LOCALAPPDATA%\ProductAnalysisAgent\paa.db` را باز می‌کند. Schema موجود حذف یا جایگزین نمی‌شود. ساختار مستندات قدیمی و Rulebook توسعه دست‌نخورده باقی می‌ماند.

## بازگشت به نسخه قبل

نسخه v1.9.1 داخل بخش rollback بسته نگهداری می‌شود. قبل از ارتقا از کل مسیر AppData یک Backup سازگار تهیه شود. اگر Migration دیتابیس در توسعه آینده ایجاد شد، بازگشت تنها با دیتابیس سازگار یا Restore پیش از ارتقا انجام می‌شود. نسخه v1.10.0 تغییر Schema ندارد.
