# Implementation plan

Implement settings and persistence, then serial role dispatch, profile and room layout. Use explicit consent for selected evidence. Render plain text. Media support is progressive and optional.

Add a global shortcut and a separate tab. Resolve role suggestions locally. Build small read-only snapshots, revalidate access and fingerprint on each inference, gather usage and test with synthetic providers.

## ادامهٔ پیاده‌سازی اتاق جلسات

۱. از نوار بالای فضای کاری یا با Ctrl+Alt+M جلسه را در تب تازه باز کنید. منبع جلسه با توجه به صفحه پیشنهاد می‌شود. در صفحهٔ تیم می‌توانید از وضعیت تیم به تغییرات سوئگر، عملکرد مدل، دیلی یا موضوع آزاد بروید. پیش از شروع، تیم، اعضا، مدل و مجوز ارسال را بررسی کنید. موضوع آزاد بدون پیوست هم کار می‌کند.

۲. در دیلی با «شروع دور دیلی» به هر کارشناس یک نوبت بدهید. اعضا نقش‌های هوش مصنوعی هستند. کار دیروز از فعالیت‌های ثبت‌شدهٔ همان فضای کاری خوانده می‌شود. موارد باز، راه‌حل ثبت‌شده و پیشنهاد فردا از هم تفکیک می‌شوند. در فاصلهٔ دورها کارشناس تازه دعوت کنید. برای پیگیری یک نکته یک مخاطب انتخاب کنید تا همه دوباره فراخوانی نشوند.

۳. برای پذیرش مرحلهٔ بعد، گزارش‌های جلسه را با منبع واقعی تطبیق دهید. ارجاع دقیق به تغییر سوئگر و تصمیم بازبینی، ثبت اقدام با مسئول و موعد تأییدشده، پیگیری در دیلی بعد و خروجی مستند در اولویت‌اند. مقایسهٔ مدل‌ها باید با کار یکسان و دادهٔ مجاز انجام شود. تعداد تکمیل و زمان پردازش فعلی برای قضاوت دربارهٔ دقت کافی نیستند.

۴. مصرف و کیفیت پاسخ را با ورودی یکسان و مدل واقعی اندازه‌گیری کنید. حفظ تصمیم‌های میزبان، پوشش شواهد، عدم ساختن فعالیت و توکن هر پاسخ قابل استفاده معیارهای مقایسه هستند. عدد برآوردی تضمین صورتحساب نیست. ادامه در پس‌زمینه، صدای فارسی و تجهیزات محیط مجازی باید جداگانه بررسی شوند.

۵. پس از تأیید کنترل‌های ویندوز، لینوکس، مرورگر، پشتیبان‌گیری و دسترسی‌ها، تغییرات آمادهٔ ادغام و انتشار می‌شوند. حضور تصویری پیشرفته پس از آزمون کارایی روی محیط هدف تکمیل می‌شود.

Implement typed control metadata and bounded routing first, then optimistic writes and exports, then a cancellable worker, then the localized stage. Test malformed output, member isolation, duplicate approval, device failure and both themes.

Bind model dispatch to the active session in memory. Invalidate the binding during logout and workspace changes. Exercise delayed replies, HTTP 429, network interruption, notification recovery and encrypted backup restoration using disposable storage.
