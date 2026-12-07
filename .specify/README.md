# PAA Spec Kit workspace

This repository has a **Spec Kit compatible, PAA-adapted** project scaffold (not a claim that upstream `specify init` ran in the build environment). The official CLI is a developer-only tool. Do not install it on analyst desktops merely to run PAA.

Canonical rules: `.specify/memory/constitution.md`. The same content is embedded into `source/sdd_assets/constitution.md` for offline runtime use. Run `python scripts/sync_constitution.py` and then unit tests after changing rules.

Current features are rooted in `specs/`. Runtime **Analysis Agent** and **Dev Studio** create per-run feature bundles with `spec.md`, `plan.md`, `research.md`, `data-model.md`, `quickstart.md`, `contracts/`, `tasks.md`, `checklists/`, traceability and convergence artifacts.

## Official upstream Spec Kit
- Repository: https://github.com/github/spec-kit
- Installation (development machines only): `uv tool install specify-cli`
- Initialize an already existing project after backing up custom files: `specify init --here --force --script ps --integration copilot --non-interactive --ignore-agent-tools`
- **Caution:** The official initializer can replace local templates/scripts. Preserve and compare `.specify` and `.github/skills` before re-initializing.
- Workflow: constitution → specify → clarify → plan → checklist → tasks → analyze → implement → converge.

The runtime SDD exporter does **not** invoke the external Copilot or Spec Kit CLI. It creates evidence-derived standard artifacts, enforces model gates, and explicitly marks target build/acceptance incomplete. Official CLI steps can then be run by a development agent against those artifacts.

- `templates/commands/` contains 9 **project-adapted** lifecycle prompts; these are not copied upstream commands. `constitution-template.md` and `vscode-settings.json` complete the canonical template slots.
