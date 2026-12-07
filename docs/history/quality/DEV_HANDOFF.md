# Development Studio — Test & Integration Handoff

Baseline: PAA 1.5.15 unchanged analysis engine; new isolated downstream Studio added.

## Delivered
- Portable Windows x64 executable and Go source.
- Immutable baseline `RULES.md` and a source-evidenced manifest of `@brdp/ui`, `@brdp/engine`, `@brdp/utils`.
- Version upload/activation/diff UI + API, protected by admin role.
- Deterministic CCMS Support Deposit Profile **search only** pilot (React+TS / JSX components).
- Version-pinned draft outputs; no repo writes and no automatic merge.
- Optional guarded generation for explicitly selected Swagger-verified paginated GET operations from completed analyses.

## Required inside real BRDP Monorepo
1. Place generated files under the CCMS feature path and adjust the route/menu within the app's established public interfaces.
2. Review service gateway path, i18n keys, role permissions and query contract.
3. Use existing install: `pnpm install --frozen-lockfile` in the approved environment.
4. Run your project's actual commands, e.g. `pnpm --filter ccms check-types` / `pnpm --filter ccms lint` / `pnpm --filter ccms build` (verify package scripts).
5. Run behavioral tests under the actual test runner; evaluate TanStack Query refetch, reset and pagination.
6. Sign off before accepting the code or scaling the generator to CRUD.

## Pilot bundle
`CCMS_SUPPORT_DEPOSIT_PROFILE_PILOT.zip` contains page, models, serializer and evidence manifest. It is generated from the CCMS source fixture, **not** from a new approved PAA analysis. Do not treat it as a final production commit.
