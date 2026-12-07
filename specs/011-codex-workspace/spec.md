# Feature Specification — Conversational workspace (011 audit baseline)

**Status**: IMPLEMENTED_WITH_EXTERNAL_ACCEPTANCE_PENDING  
**Audit date**: 2026-11-19  
**Historical note**: original summary is preserved in baseline-original-spec.md. This expansion documents an existing implementation; it does not claim its original construction was fully spec-first. Corrective SDD work follows fresh feature 012.

## Clarifications
Additive alongside analysis/development, no VS Code. Scope names are general resources, not a hardcoded team's ownership. Existing provider settings remain independent. Local ChatGPT login, API key and hosted identity are distinct configurations. Native runtime features depend on account and runtime capabilities; complete Codex product parity is not claimed without evidence. No write SQL tool; authorized writes use existing application routes with review. Apply is explicit after a proposal, not silent destructive editing.

## User Scenarios & Testing
### US1 — Conversations and resources (P1)
Given selected workspace, when opening panel and typing سوئگر + space, then authorized matching resources can be searched/selected by keyboard. The same conversation persists across login. Other users/spaces cannot read it. Test independently with isolation fixture plus browser keyboard flow.
### US2 — Controlled change (P1)
Given a completed analysis, when a user approves a field change, then guarded application revision and derived documents update. A running/stale analysis rejects apply without overwrite. Test independently with edit-conflict/persisted-proposal fixtures. SpecKit bundle freshness is governed by 012.
### US3 — Runtime and plugins (P1)
Given an installed runtime, when model/settings/connectors are requested, then metadata/status comes from runtime. Missing login, invalid model or OAuth failure produces actual error. Simulated protocol tests do not prove live authentication.
### US4 — SQL and parallel work (P1)
Given concurrent analysis, when reporting SELECT is requested, then it is workspace-scoped/bounded and ordinary requests remain available. Write/unsafe SQL is rejected. AI waits do not hold main Store lock.

## Functional Requirements
- **FR-001**: حفظ UI کنونی و افزودن پنل RTL با Vazirmatn، نمای کنار صفحه/تمام‌صفحه و انتخاب منابع کیبوردی.
- **FR-002**: ذخیرهٔ گفتگو، تغییر نام/آرشیو و تنظیمات مدل در دامنهٔ کاربر و فضای انتخاب‌شده.
- **FR-003**: اجرای lazy Codex با خانهٔ مستقل کاربر و اعلان خطای runtime/auth بدون موفقیت نمایشی.
- **FR-004**: مدل، effort و tier فقط بر اساس کاتالوگ runtime اعمال شوند؛ شناسهٔ درخواست تکراری دوباره اجرا نشود.
- **FR-005**: خواندن منابع، عملیات مجاز سامانه و تغییرات فقط با مجوز سرور؛ نسخهٔ stale یا تحلیل فعال قابل بازنویسی نباشد.
- **FR-006**: SQL فقط خواندنی و در دامنهٔ مجاز باشد و کوئری/خروجی سنگین محدود شود.
- **FR-007**: گفتگو از state اصلی مستقل باشد؛ AI/streaming قفل اصلی را حین انتظار نگه ندارد؛ پنل بسته polling نکند.
- **FR-008**: اتصال MCP از پنل با دامنهٔ کاربر و token حفاظت‌شده/OAuth واقعی runtime تنظیم شود؛ اتصال موفق جعل نشود.
- **FR-009**: لغو، تأیید عملیات و رویدادهای محدود قابل پیگیری باشند؛ sandbox مطابق runtime باشد.
- **FR-010**: پشتیبان‌گیری تاریخچهٔ گفتگو را به شکل سازگار با SQLite حفظ کند و پیشنهاد ذخیره‌شده قابل بازیابی باشد.

## Edge Cases
401 authentication; 404 conversation/resource outside selected workspace; 400 malformed/oversized request; 409 active turn, active development or capacity; 422 operation/runtime error or stale proposal under assistantResult; 503 missing runtime; SQL execution budget exceeded; disconnect/restart/history; duplicate clientId; HTML/markdown escaping. Exact routes and schemas in contracts/openapi.json.

## Success Criteria
SC-001: fixture isolation, persistence, conflicts and SQL budget tests pass. SC-002: no active-turn duplication, event buffers <=600/4MiB and <=2 global conversation slots with one active per user. SC-003: no Codex process/API startup required for login or a closed panel. SC-004: real provider/native Windows/OAuth tests remain listed PENDING until actually executed.

## Key Entities
Conversation scoped Owner/Mode/Team; Resource typed Kind/ID; Proposal Base/Candidate/Applied; Runtime per-user home; Pending approval; MCP config/secret; User preferences. Contracts separate public PAA HTTP from dynamic Codex RPC responses.
