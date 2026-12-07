# Feature Specification — Connection, plugin gallery and email password recovery

**Status**: specified before production edits | **Input**: screenshots and user feedback 2026-11-19.

## Clarifications
User requests both variants. Code must be sent to registered recipient email, but sending needs a configured sender service; user has not provided SMTP service credentials. One administrator configures SMTP; ordinary users enter no mail credentials. Plugin passwords are entered only on official provider/runtime-supplied authorization pages. Runtime catalog and account policy determine availability; inventing a fixed universal plugin list or successful login is prohibited. Browser focus/closing provider tabs is best effort; actual connection state is refreshed automatically. Root cause observed: asAPI('connect') defaults GET, server registers POST, fallback returns Page not found.

## User Scenarios & Testing
### US1 — install and connect (P1)
Given runtime absent, when download finishes and verifies, then graphical progress reaches ready and POST connect shows real account state. Reopen existing runtime skips download. HTTP/browser tests must detect wrong GET, installer error/retry and completion.
### US2 — plugins (P1)
Given an authorized runtime account, when gallery opens, then returned plugins show icons and installed state. Click selects a server-catalog item, installs and opens returned official login URL. Poll verified app/MCP access and OAuth completion; pending/failed/cancelled is never connected. Unknown id, unavailable plugin, expired authorization and unsupported runtime have clear errors.
### US3 — password recovery (P1)
Given registered email and configured sender, when request code then submit correct unexpired code with new password, then password changes once and previous sessions are revoked. Wrong/expired/replayed code cannot change it. Unknown emails get indistinguishable acceptance; mail misconfiguration produces clear service unavailable without account disclosure. No automatic login is required after reset.

## Functional Requirements
- **FR-001**: اتصال Codex باید از POST صحیح استفاده کند؛ پس از دانلود موجود دوباره دانلود نشود و خطا قابل تلاش مجدد باشد.
- **FR-002**: دانلود باید در همان پنل با نماد گرافیکی Codex، درصد/حجم و مراحل صحت‌سنجی و نصب نمایش یابد و پس از تکمیل به اتصال برسد.
- **FR-003**: گالری افزونه‌ها باید از فهرست واقعی runtime با آیکون، جست‌وجو، نصب‌شده‌ها و محدودیت حساب ساخته شود؛ ورود نام/رمز دستی سرویس حذف شود.
- **FR-004**: افزودن فقط از شناسهٔ تأییدشدهٔ فهرست، ورود در نشانی رسمی سرویس و وضعیت تأییدشده پس از بازگشت/پولینگ باشد؛ نصب با اتصال برابر فرض نشود.
- **FR-005**: درون‌ریزی از صفحهٔ ورود/ثبت‌نام و مثال نام و جملهٔ مدیر شدن اولین حساب حذف شوند.
- **FR-006**: بازیابی رمز فقط با کد یک‌بارمصرف ارسالی به ایمیل ثبت‌شده و رمز جدید انجام شود؛ TTL، تلاش محدود، منع replay و ابطال نشست‌ها اجرا شود.
- **FR-007**: ارسال از سرویس SMTP یک‌بار تنظیم‌شدهٔ مدیر انجام شود؛ رمز رمزگذاری شود، عدم پیکربندی یا خطای ارسال موفقیت کاذب ایجاد نکند؛ کد در API/log نباشد.
- **FR-008**: همهٔ اصلاحات مشترک در نرمال و SpecKit اعمال، با تست HTTP/مرورگر مسیر نصب تا اتصال و افزونه/بازیابی بررسی و جدا از پذیرش Windows/OAuth واقعی گزارش شوند.

## Edge Cases
Download HTTP failure/checksum mismatch/partial runtime; catalogue not supported/offline/admin-blocked; disabled popup; OAuth pending/failed; stale user/session; SMTP missing or TLS/auth failure; expired code, 5 failed attempts, resend cooldown, request rate limits, inactive/unknown email and application restart. Reset challenges expire on restart (resend required). Legacy recovery without code is disabled by default, with explicit local-operator opt-in for migration only.

## Success Criteria
SC-001: full regression both variants, targeted race, vet and Windows build pass. SC-002: browser uses real PAA HTTP handlers and verifies request method and visible progress/catalog/recovery, with controlled Codex/SMTP fixtures explicitly labelled. SC-003: no startup/login polling, no new main state schema, no secrets in distribution or API, authentication completion proven by runtime state. SC-004: configured real mail and Windows/native OAuth acceptance remain separately recorded if unavailable here.

Tool activation acceptance: installing/removing a plugin refreshes MCP configuration and invalidates prior thread tool configuration; conversation history is retained with bounded context, and unchanged tools do not restart every turn.
