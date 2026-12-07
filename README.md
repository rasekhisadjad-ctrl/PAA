# Product Analysis Agent (PAA)

## Version 2.0.53 · Spec Kit / SDD

[Download the SDD source](PAA-2.0.53-SDD-source.zip). Extract the archive before building.

PAA compares API contracts, requirements and backend implementation evidence. Import a project ZIP, a browser-selected folder, a registered Git branch, or a GitHub repository. Add typed hints or upload a readable hint document. Select the document goal and preferred source from Analysis settings. Disable, enable or choose an AI connection without removing its credentials. The new controls support Persian and English, in the System and Dotin themes.

For Git import, install Git on the application host and register allowed repositories per user through PAA_CODE_REPOSITORIES. See SDD/RELEASE_2.0.46_FA.md inside the archive for the configuration format. The folder picker can be used from a physical or virtual desktop.

Swagger reports display compact differences with expandable long values. Download contract-based test scenarios, test plans and acceptance criteria for one or all analyzed services in HTML or Markdown.

The Swagger bell keeps availability and contract-change history across sessions. Signing in triggers fresh checks. Only newly confirmed events trigger live notifications.

The GitHub tab also accepts a link to a ZIP file page in a repository. Use the branch field to disambiguate branch names that contain slashes. Public archives on simple branch names are downloaded from the official GitHub raw-file host when the token is empty.

Open Test and traceability in the result of a saved analysis with services. It includes a test plan, scenarios, acceptance criteria, traceability matrix, impact assessment and decision table. Download DOCX, HTML, PDF or Markdown, plus PNG for the matrix.

### Build and verify

Install Go 1.23 or later. From SDD/source, run `go test ./...` and `go build -o ../ProductAnalysisAgent.exe .` on Windows x64. Start the executable and open http://127.0.0.1:8765. Linux builds require a C compiler and SQLite development headers. Run `python3 scripts/validate_sdd.py` from SDD with Bash for requirement traceability.

### فارسی

در نسخهٔ SDD می‌توانید کد بک‌اند را در کنار Swagger و API Doc تحلیل کنید. هدف مستند و مرجع ترجیحی از تنظیمات تحلیل انتخاب می‌شوند. در تنظیمات هوش مصنوعی نیز امکان مدیریت اولویت و فعال‌سازی مجدد هر حساب وجود دارد.

### License

[MIT](LICENSE). Third-party fonts and upstream Spec Kit references retain their accompanying notices.
