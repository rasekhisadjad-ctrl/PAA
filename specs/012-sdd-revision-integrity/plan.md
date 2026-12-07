# Implementation Plan — 012-sdd-revision-integrity

## Summary
همگرایی نسخهٔ گفتگو، مستند و SDD؛ کنترل سلامت بسته؛ تکمیل ردیابی و گردش کار، بدون افزودن پردازش به مسیرهای عمومی.

## Technical Context
Go 1.23 compatible؛ HTML/JS بدون تغییر UI؛ SQLite موجود؛ Windows x64؛ آزمون Go/httptest و Python validator. وابستگی Runtime جدید ندارد. spec تولیدی، زبان سامانهٔ مقصد را از زبان خود PAA نتیجه نمی‌گیرد.

## Constitution Check (before design / after implementation)
I–II: قرارداد از مدل موجود با شناسهٔ منبع؛ دادهٔ مفقود unresolved. III: REVIEW_REQUIRED و آزمون‌های مقصد باز. IV: احراز هویت، تیم/فضا و path/symlink gate. V: بدون schema migration؛ rollback پوشه و مدل. VI: UI تغییری ندارد؛ خروجی فارسی موجود حفظ می‌شود. VII: code scaffold با استقرار برابر نیست. VIII: spec/plan/tasks/checklist/contracts/trace/convergence و manifest در مسیر واقعی اجرا. هیچ استثنای قانون اساسی تصویب نشده است.

## Architecture and publication
1. Snapshot عمیق مدل، وضعیت و شمار review زیر RLock کوتاه؛ fingerprint همهٔ این ورودی‌ها.
2. فایل‌ها در staging خارج از Store lock. ویرایش گفتگو پیش از publish، SDD همان candidate را می‌سازد.
3. قفل انتشار موجود presentationMu؛ recheck optimistic revision/authorization/review/context سپس save و pointer به پوشهٔ جدید؛ شکست پاک‌سازی staging و rollback حافظه.
4. دانلود: مسیر DocumentationDir یا fallback قدیمی؛ اعتبارسنج manifest و fingerprint؛ بازسازی stale analysis بدون AI. دادهٔ جاری برای response در حافظهٔ validate شده تا تغییر فایل در حین zip دادهٔ نامعتبر صادر نکند.
5. Studio: قفل dsMu در مرز edit/export؛ بازحساب hashes کد جاری، invalidate گیت‌های اجرا نشده؛ SDD داخلی از ویرایش عمومی محفوظ. source specification به نسخهٔ اصلی job متصل می‌ماند.

## Files
source/sdd_revision_v110.go؛ source/sdd_revision_v110_test.go؛ source/sdd_runtime_v110.go؛ source/assistant_tools.go؛ source/studio_next.go؛ scripts/validate_sdd.py؛ .specify/scripts/{bash,powershell}/check-prerequisites.*؛ specs/011-codex-workspace و 012.

## Performance / locking
هیچ startup/login route یا timer جدیدی وجود ندارد. دیسک/zip/hash تنها هنگام تولید/ویرایش/دانلود صریح. Store lock در حین render، دیسک و AI نگه داشته نمی‌شود؛ محاسبهٔ fingerprint برای کنترل نهایی نسخه زیر قفل کوتاه باقی می‌ماند. presentationMu موجود انتشار اسناد را serialize می‌کند؛ dsMu موجود توسعه را serialize می‌کند. دانلود SDD بزرگ می‌تواند همان مسیر مستندات را منتظر کند؛ ادعای تأخیر صفر نمی‌شود. بودجه فایل: حداکثر 1000 فایل و 8MiB هر فایل و 64MiB مجموع bundle؛ symlink ممنوع.

## Validation / rollback
آزمون functional و failure injection با fixture؛ full suite؛ targeted race؛ vet؛ GOOS=windows/amd64 CGO=0. نصب واقعی ویندوز و AI/OAuth live جداگانه. بدون migration؛ بازگشت با EXE قبلی و backup عادی. normal hash باید ثابت بماند. نتایج دقیق در evidence/ نوشته می‌شود.
