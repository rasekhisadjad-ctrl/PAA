# گزارش کنترل کیفیت — BRDP Development Studio v1.5.16

## دامنه آزمون واقعی

| کنترل | نتیجه | حدود ادعا |
|---|---|---|
| Go Unit / Integration / Regression | ۵۹ موفق، ۰ شکست، ۵ اختیاری اجرا‌نشده | شامل منطق پیشین PAA و قواعد Studio |
| Windows x64 Cross Build | موفق | تولید PE32+ Windows؛ تست تعاملی در VDI انجام نشده |
| JavaScript Syntax | موفق | ۴ فایل اصلی رابط کاربری؛ اجرای UI روی ویندوز نیازمند تست پذیرش است |
| TypeScript Strict Check | موفق | با شبیه‌ساز امضاهای BRDP، نه Type Definitions واقعی مستقر در شرکت |
| TypeScript Isolated Build | موفق | کامپایل با tsc؛ نه Rsbuild در Workspace اصلی |
| Behavior Unit Tests | ۷ موفق، ۰ شکست | سریال‌سازی Query، Refetch تکراری، Reset، صفحه‌بندی و اتصال URL |
| Static Code Pattern Gate | ۲۴ کنترل موفق | بررسی ممنوعیت any، ts-ignore، Import داخلی، mutate هم‌زمان و ... |
| API Smoke | موفق | ثبت کاربر QA، بازیابی نسخه‌ها، گزارش Studio و تولید Draft |
| Visual Mock | بدون خطای JS | روی HTML نمونه با داده ساختگی؛ نه End-to-End با Windows/VDI |
| اصل «عدم تغییر موتور تحلیل» | ۸ فایل حساس با SHA256 برابر با ۱.۵.۱۵ | Parser، Analysis، Swagger Fields، Store، Auth، Export و Service Pages |
| Monorepo Build / ESLint / Rsbuild واقعی | **انجام نشده** | Workspace کامل Cockpit، Lockfile و نصب وابستگی‌ها در ورودی حاضر نیست |

## معیار لازم برای اعلام «آماده ادغام»

۱. دریافت Workspace و Lockfile جاری به همراه packageهای نصب‌پذیر.
۲. الحاق Draft در مسیر واقعی پروژه CCMS، هماهنگ‌سازی Routing و i18n، و تایید Gateway.
۳. اجرای `pnpm --filter ccms check-types`، `pnpm --filter ccms lint`، `pnpm --filter ccms build` و تست‌های مربوطه با همان نسخه‌های وابستگی تیم.
۴. اجرای تست E2E علیه Mock API شامل جست‌وجو، ورود پارامتر خالی، ارسال مجدد جست‌وجوی یکسان، تغییر صفحه و Reset.
۵. تایید توسعه‌دهنده/UX برای پیش از Merge؛ تا آن زمان تمام تولیدها Draft باقی می‌مانند.

## ریسک‌های باز

- امضا و رفتار حقیقی کتابخانه‌های مشترک ممکن است نسبت به snapshot ارسالی تغییر کرده باشد.
- مولد فعلاً read-only / GET + پاسخ Page(items,totalCount) را پشتیبانی می‌کند. CRUD، Aggregate، مجوز دسترسی و Route تولید نشده‌اند.
- Rulebook با دریافت نسخه جدید فعال نمی‌شود؛ مدیر باید مقایسه و فعال‌سازی کند.
- انتخاب سرویس در توسعه از تحلیل مستلزم تکمیل تحلیل، پایان Review و قرارداد تأییدشده Swagger است.
