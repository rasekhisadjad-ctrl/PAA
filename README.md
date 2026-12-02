# Product Analysis Agent (PAA)

Product Analysis Agent brings API specifications, source documents, and UI evidence into a single analysis workspace. Analysts can review discrepancies between sources, compare API versions, and export the results for engineering teams.

- Structure service contracts from Swagger/OpenAPI, source documentation, and UI evidence.
- Compare registered or uploaded schemas, review field-level changes, and download reports.
- Capture scenarios, mappings, dependencies, and decisions made during review.
- Export service documentation and pass approved analysis to the development workspace or to a configured MCP client.
- Work in Persian or English, with personal and team workspaces.

## Download the source

[Download PAA 2.0.44 source (Normal and SDD)](PAA-2.0.44-source.zip). Extract the archive before following the build steps.

## Editions

| Edition | Source | Use it for |
|---|---|---|
| Normal | `Normal/source` | The application and standard analysis workflow |
| SDD | `SDD/source` | The application with Spec Kit specifications, traceability, and validation |

This publication is based on **2.0.44**. The organizational AI endpoint is configured by the operator through `PAA_ENTERPRISE_ENDPOINT`. Each user supplies their own credentials in the application.

## Build and run

Install **Go 1.23 or later**. Linux builds also need a C compiler and the SQLite development headers and library. Windows builds target x64 and use the Windows SQLite implementation.

From the repository root, build the Normal edition on Windows:

```powershell
cd Normal\source
go build -o ..\ProductAnalysisAgent.exe .
cd ..
.\ProductAnalysisAgent.exe
```

For SDD, start in `SDD\source` instead. On Linux, run `go build -o ../paa .` from the chosen `source` directory, then run `../paa`. The app serves its interface at `http://127.0.0.1:8765` by default.

Run `go test ./...` from either `source` directory. To validate specifications and traceability, run `python3 scripts/validate_sdd.py` from `SDD` on a system with Bash.

## فارسی

**دستیار تحلیل محصول** برای مقایسهٔ Swagger، بررسی مغایرت منابع، ثبت تصمیم تحلیل‌گر و تولید مستند قابل تحویل به تیم توسعه ساخته شده است. نسخهٔ Normal گردش کار استاندارد را ارائه می‌کند و نسخهٔ SDD مشخصات و ردیابی مبتنی بر Spec Kit را هم دارد.

## License

The application is distributed under the [MIT License](LICENSE). Third-party fonts and upstream Spec Kit references retain their accompanying license notices.
