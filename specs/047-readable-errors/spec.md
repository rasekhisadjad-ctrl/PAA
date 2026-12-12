# Readable, actionable application errors

- **FR-001** Distinguish network refusal during AI sign-in renewal from expiry, missing model permissions, throttling, unavailable services and unreadable evidence. Handle existing saved failures as well as new runs.
- **FR-002** Show a localized summary and next step for analysis and shared API error surfaces. Keep approved technical metadata in isolated left-to-right details. Exclude raw network and provider response bodies from the diagnostic UI and downloadable log.
- **FR-003** Classify Windows and Unix disk-full errors before generic output or provider errors. Present STORAGE_FULL for saved failures and new API failures, with localized guidance to free space on the application host without deleting application data. Never expose the failing file path in diagnostics.
