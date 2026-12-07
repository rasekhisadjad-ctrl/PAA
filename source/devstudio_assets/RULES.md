# 📜 BRDP Frontend Team Rules & Standards

> This document is the structured, referenceable version of the **BRDP** frontend team's technical rules. All architectural decisions, coding standards, and implementation patterns must comply with it.

## 🛠 Tech Stack Context

These rules are specifically defined for the following ecosystem:
- **Core:** React 19 + TypeScript + React Router v7
- **Data Fetching:** React Query v5
- **UI Library:** Ant Design v6
- **Monorepo Tooling:** pnpm workspaces + Turborepo + Rsbuild

## 🎯 Strategic Goals

These standards must be followed to achieve the following goals:

1. **Consistency:** Eliminate stylistic differences between team members.
2. **Searchability:** Maintain a predictable structure that makes the project easy to search.
3. **Maintainability:** Reduce the future cost of revisiting code.
4. **Error Reduction:** Prevent common mistakes through proven patterns.
5. **Team Velocity:** Improve collaboration and reduce time spent debating coding details.

## 🤖 Instructions for AI Agents

If you are an LLM/AI analyzing or generating code in this project:

- **Strict Compliance:** Every rule in this file is **mandatory**. You must not make changes or propose code that conflicts with these rules.
- **Context Awareness:** Before proposing any new structure or file-system change, treat this document as the top priority.
- **Rule Extension:** If a new rule is required, it must follow the structure defined in the "Rule Schema" section exactly.

## 📐 Rule Schema

Every rule must use the following structure exactly:

```md
<a name="rule-<number>"></a>

# Rule [Number]: [Rule Title]

## Rule

A clear and unambiguous statement of the rule principle (Absolute Statement).

## Why?

The technical or business rationale behind this rule.

## Patterns

**✅ Correct:**

**❌ InCorrect:**

## Practical Notes

A quick guide for implementing and using the rule.

---
```

- Each rule title must be concise, precise, and written in clear, natural English.
- The `## Rule` section is mandatory.
- The `## Why?`, `## Patterns`, and `## Practical Notes` sections are optional.
- When a `## Patterns` section exists, both `**✅ Correct:**` and `**❌ InCorrect:**` must be included.
- Every rule must end with the `---` separator.
- Rule numbers must be unique, sequential, and match their order in the file.

---

# Table of Contents

1. [Rule 1: File & Directory Naming Convention](#rule-1)
2. [Rule 2: Specific Naming Instead of Generic Naming](#rule-2)
3. [Rule 3: Business Domain and Route Synchronization](#rule-3)
4. [Rule 4: Barrel File Restriction Policy (index.ts / index.tsx)](#rule-4)
5. [Rule 5: Infrastructure Change Communication](#rule-5)
6. [Rule 6: Branch & Commit Naming Convention](#rule-6)
7. [Rule 7: No Global Types](#rule-7)
8. [Rule 8: Use type over interface](#rule-8)
9. [Rule 9: Lockfile Discipline](#rule-9)
10. [Rule 10: Use pnpm Only](#rule-10)
11. [Rule 11: Responsibility of Infrastructure Refactor](#rule-11)
12. [Rule 12: Explicit CSS Class Naming](#rule-12)
13. [Rule 13: Prohibition of Global Styles and `!important`](#rule-13)
14. [Rule 14: i18n Key Naming Convention](#rule-14)
15. [Rule 15: Prohibition of Concat in Translation Messages](#rule-15)
16. [Rule 16: Descriptive Parameter Naming in Translation Keys](#rule-16)
17. [Rule 17: Local Call Constraint for Translation Functions](#rule-17)
18. [Rule 18: Persian Writing and Grammar Standards](#rule-18)
19. [Rule 19: Pre-Authentication and Post-Authentication Translation Isolation](#rule-19)
20. [Rule 20: Shared Translation Keys Prefix Standard](#rule-20)
21. [Rule 21: Missing Translation Key Resolution in Development](#rule-21)
22. [Rule 22: Logging Policy](#rule-22)
23. [Rule 23: TODO Policy for Incomplete Business Flow](#rule-23)
24. [Rule 24: Defensive Server Data Handling (Never Trust Server Data)](#rule-24)
25. [Rule 25: Standardized Hook Return Shape](#rule-25)
26. [Rule 26: Explicit Error Handling (Mandatory `raw: true`)](#rule-26)
27. [Rule 27: Standardized Confirmation Messages](#rule-27)
28. [Rule 28: Search Form + Table Reset Behavior](#rule-28)
29. [Rule 29: Avoid Blind Rest/Spread (`...`) Usage](#rule-29)
30. [Rule 30: Do Not Use `any` Type](#rule-30)
31. [Rule 31: No Inline Component / Function Definitions in Render](#rule-31)
32. [Rule 32: Do Not Submit Raw Form Values to API](#rule-32)
33. [Rule 33: Prevention of Unnecessary Global or Module-Scope Variables](#rule-33)
34. [Rule 34: Use `dependencies` Instead of `fieldWatch`](#rule-34)
35. [Rule 35: Use Constants for Repeated Domain Values](#rule-35)
36. [Rule 36: Manage Loading States Separately for Initial Search and Subsequent Fetches](#rule-36)
37. [Rule 37: Dynamic Query Keys in `useGet`](#rule-37)
38. [Rule 38: Mandatory `hasPagination` Parameter for Paged Endpoints](#rule-38)
39. [Rule 39: Avoid Out-of-Scope Code Changes](#rule-39)
40. [Rule 40: Strict Lint and TypeScript Enforcement](#rule-40)
41. [Rule 41: Immutability: Never Mutate Objects or Arrays](#rule-41)
42. [Rule 42: Use CSS Modules Only](#rule-42)
43. [Rule 43: Use AntD Design Tokens and CSS Variables](#rule-43)
44. [Rule 44: Dynamic Table Column Width and Responsive Integrity](#rule-44)
45. [Rule 45: Prohibit Direct node_modules Imports](#rule-45)
46. [Rule 46: Apply Early Return Pattern for UI States](#rule-46)
47. [Rule 47: Avoid Splitting Simple Actions into Separate Methods](#rule-47)
48. [Rule 48: Use `hideAppLatestModal` as the Default Modal Close Strategy](#rule-48)
49. [Rule 49: Do Not Use Nested `modals` Directory](#rule-49)
50. [Rule 50: Use `getErrorMessage` for API Errors](#rule-50)
51. [Rule 51: Standardize File Downloads with `DownloadModalElement`](#rule-51)
52. [Rule 52: Respect Package Public API and Import Boundaries](#rule-52)
53. [Rule 53: Default Fallback Icon for Missing Designs](#rule-53)
54. [Rule 54: No Unused Imports](#rule-54)
55. [Rule 55: Contextual Modal Title Specifications](#rule-55)
56. [Rule 56: Layered Type Ownership and Export Boundaries](#rule-56)
57. [Rule 57: Keep Pace with Shared Package APIs](#rule-57)
58. [Rule 58: Declare Expressions Only When They Clarify](#rule-58)
59. [Rule 59: Local Type Ownership and Controlled Exports](#rule-59)
60. [Rule 60: Hook Generic Contract Alignment](#rule-60)
61. [Rule 61: Safe Query Parameter Construction](#rule-61)
62. [Rule 62: Conditional Refetch for Repeated Searches](#rule-62)

---

<a name="rule-1"></a>

# Rule 1: File & Directory Naming Convention

## Rule

All files and directories throughout the project must be named in **kebab-case**, without exception.

## Why?

- This rule keeps the project structure consistent and names readable.
- It makes files and directories easier and more reliable to search, navigate, and identify.
- Consistent naming is essential for structural order in large projects, especially a `monorepo`.
- It reduces ambiguity in `import` paths and developers' mental navigation.
- Because Windows file systems are case-insensitive while Linux file systems are case-sensitive, `kebab-case` prevents inconsistencies such as `Ashianeh` versus `ashianeh`.

## Patterns

**✅ Correct:**

```txt
typescript-config
details-card
form-builder.tsx
use-current-user-data.ts
action-confirm-message.tsx
```

**❌ Incorrect:**

```txt
TypeScriptConfig
DetailsCard
FormBuilder.tsx
useCurrentUserData.ts
ActionConfirmMessage.tsx
```

## Practical Notes

- **Directory**: always kebab-case
- **File**: always kebab-case

---

<a name="rule-2"></a>

# Rule 2: Specific Naming Instead of Generic Naming

## Rule

Files, directories, types, interfaces, variables, functions, methods, components, and all other software identifiers must have explicit, meaningful, searchable names that match their usage context.

Generic, ambiguous, domain-neutral names or names unrelated to an element's actual role are not allowed. Each name must clearly indicate:
- the domain or process it belongs to;
- its responsibility;
- its usage scope, such as `local`, `module-level`, or `shared`.

## Why?

- `BRDP` is a large, evolving system; at this scale, naming quality directly affects comprehensibility and maintainability.
- Generic names make code search, dependency analysis, and usage discovery harder.
- Ambiguous names increase conceptual overlap and lead to duplicate or incorrect abstractions.
- Precise names enable correct reuse because developers can quickly identify a component's intended purpose.
- In multi-team, multi-domain environments, good naming is essential for knowledge transfer and reducing cognitive errors during development and review.

## Patterns

**✅ Correct:**

```tsx
type CustomerSearchApiResponse = { ... }
type FeeProfileTableRow = { ... }

const selectedBranchId = ...
const paymentProfileRows = ...
const downloadBatchResultFile = ...
```

**❌ Incorrect:**

```tsx
type Result = { ... }
type Data = { ... }

const value = ...
const temp = ...
const list = ...
const DownloadResult = ...
```

## Practical Notes

If something is **local**, its name must be **specific** to that context.
If something is **shared/general**, before creating it again:

1. Search the project.
2. Ask teammates.
3. Reuse an existing equivalent.
4. If it must be shared:
   - If it applies across the business, design it as a `shared abstraction` or `utility` from the start.
   - If it applies only within one business domain, place it where that domain can access and discover it.

Local example:

```tsx
const debtorProfileSearchFormValues = form.getFieldsValue();
```

Shared example:

```tsx
export const downloadBlobFile = (...) => { ... }
export const getErrorMessage = (...) => { ... }
```

---

<a name="rule-3"></a>

# Rule 3: Business Domain and Route Synchronization

## Rule

Feature names, business pages, routes, and directories must preserve the same domain vocabulary and hierarchy. Every URL segment must map to a corresponding directory level.

The final page directory and entry-point file must use the route segment plus the `-page` suffix. This suffix is the only intentional difference between the leaf URL segment and its page directory.

## Why?

Aligning the file structure with URLs provides:
- **Traceability:** Direct, fast access from the active browser URL to source files.
- **Route Predictability:** The ability to infer the application's routing structure from its physical file structure.
- **Faster Development:** Faster source search and navigation in the IDE through consistent naming.
- **Mental Model Alignment:** Consistent, unambiguous file and directory naming at scale.

## Patterns

**✅ Correct:**

Assume the browser route is:

```txt
/pol/pol-cycle/pol-bnp-record
```

The directory structure and file name must be:

```txt
apps/pol/src/pages/pol-cycle/pol-bnp-record-page/pol-bnp-record-page.tsx
```

**❌ Incorrect:**

```txt
# Missing the -page suffix at the end of the file name
apps/pol/src/pages/pol-cycle/pol-bnp-record/pol-bnp-record.tsx

# Using an ambiguous index.tsx file as the page entry point
apps/pol/src/pages/pol-cycle/pol-bnp-record/index.tsx           

# File name does not match the parent directory name
apps/pol/src/pages/pol-cycle/pol-bnp-record/page.tsx            

# Directory and file names diverge from the URL segment
apps/pol/src/pages/pol-cycle/bnp/page.tsx                       

# Route hierarchy order is not preserved
apps/pol/src/pages/bnp/pol-bnp-record.tsx                       

# Combining an incomplete name with an ambiguous index file
apps/pol/src/pages/bnp/index.tsx                                

# Omitting key route segments from names
apps/pol/src/pages/bnp/bnp-page.tsx                             
```

## Practical Notes

- Route Segment Sync: Every non-leaf URL segment must exactly match its directory name.
- Page Directory Naming: The leaf route segment `transaction-history` maps to the `transaction-history-page` directory.
- Page File Naming: The page entry-point file must exactly match its page directory name, for example `transaction-history-page/transaction-history-page.tsx`.

---

<a name="rule-4"></a>

# Rule 4: Barrel File Restriction Policy (index.ts / index.tsx)

## Rule

Using `index.ts` or `index.tsx` as a `barrel file` in business features and domain modules, especially under `apps`, is prohibited.

In these layers, every `import` path must point explicitly and directly to the target file so that each component's true source and dependency tree remain clear and traceable. Barrel files are allowed only in infrastructure layers, shared packages, and controlled public API gateways for consumers outside the module.

## Why?

- In large projects, `barrel file`s obscure the true source of `import`s.
- They make search and navigation harder because developers must follow chains of `re-export`s instead of opening the target file directly.
- Widespread `index.ts` usage in business layers obscures module structure and component `context`.
- It weakens `traceability` during review, dependency analysis, and impact assessment.
- Numerous `index.ts` and `index.tsx` files in IDE tabs and search results slow identification and increase human error.
- Business domains must prioritize structural clarity over artificially short `import` paths.

## Patterns

**✅ Correct:**

```tsx
import { Something } from "@/components/something/something";
import { AccountManagementPage } from "@/pages/account-management/account-management-page";
import { useGet } from "@brdp/engine";
```

**❌ Incorrect:**

```tsx
import { Something } from "@/components";
import { Something2 } from "@/components/index";
import { AccountManagementPage } from "@/pages/account-management";
import { useSomething } from "@/hooks";
```

## Practical Notes
- In business layers, every `import` must point to the actual target file.
- Creating `index.ts` only to shorten an `import` path is not allowed in business layers.
- If a directory contains several independent elements, each must use an explicit `import`; do not re-export them through `index.ts`.
- A barrel file is allowed only when the directory provides a stable, controlled, high-level API to external consumers.
- In packages and infrastructure layers, `index.ts` must be intentional, limited, and API-driven, not habitual or merely path-shortening.
- When in doubt, do not use `index.ts`.

---

<a name="rule-5"></a>

# Rule 5: Infrastructure Change Communication

## Rule

Every addition, correction, or change to the project's **Infrastructure** layer must be communicated and coordinated in the frontend team's channel after the final merge.

Infrastructure changes include:
- changes to shared packages such as `@brdp/engine`, `@brdp/ui`, and `@brdp/utils`
- changes to the HTTP layer
- changes to the i18n flow
- changes to the auth flow
- changes to AppConfigProvider
- changes to shared hooks
- changes to shared forms
- changes to lint / tsconfig / build config / rsbuild / turbo
- any change that affects multiple apps or packages

## Why?
Because the project is distributed across a monorepo and multiple packages, infrastructure changes can easily introduce breaking changes and disrupt other team members. Failure to coordinate after a merge wastes development time debugging version incompatibilities and can disrupt CI/CD. Team alignment around these changes protects system stability.

---

<a name="rule-6"></a>

# Rule 6: Branch & Commit Naming Convention

## Rule

All branch names and commit messages in Git must follow the standard formats below without exception. Any deviation will cause the code review to be rejected.

## Why?

A consistent Git format is an operational requirement, not a stylistic preference:
- Traceability: It creates a direct, bidirectional link between code changes and Jira tasks.
- Automated history analysis: It enables automated release notes and changelog generation.
- Debugging: It makes tools such as git bisect and git log effective for locating defects by scope and change type.

## Patterns

### Branch Naming Pattern

```txt
[type]/[project]/branch-name-TASK-ID
```

**✅ Correct:**

```txt
feature/sima/add-securities-management-BRDP-12
fix/pol/fix-export-flow-BRDP-98
refactor/engine/improve-http-error-handling-BRDP-144
```

**❌ Incorrect:**

```txt
add-securities-management
pol: fix-export-flow
refactor: http-error
```

### Commit Message Pattern

```txt
TASK-ID(project): [description]
```

**✅ Correct:**

```txt
BRDP-12(pol): add securities management
BRDP-98(utils): fix export flow
BRDP-144(engine): refactor http error handling
```

**❌ Incorrect:**

```txt
add securities management
BRDP-98: fix export flow
engine: refactor http error
```

## Practical Notes

**Naming components:**

- **`type`** identifies the change category, such as `feature`, `fix`, or `refactor`.
- **`project`** identifies the change scope, such as `pol`, `sima`, or `engine`.
- **`branch-name`** is a precise, readable `kebab-case` summary of the change.
- **`TASK-ID`** is the official task identifier and must always be present.

**Additional guidance:**

- Avoid meaningless micro-commits with messages such as `fix`, `update`, or `wip`. Commit messages must be outcome-oriented.
- Use `git stash` for temporary unfinished work instead of pushing temporary commits.
- Before pushing, use `git rebase -i` to squash intermediate commits into one or more logical, readable commits.
- Every branch-name segment except `TASK-ID` must use English lowercase words separated in `kebab-case`.
- The commit description must use concise, lowercase English words separated by spaces; it is not written in kebab-case.

---

<a name="rule-7"></a>

# Rule 7: No Global Types

## Rule

Defining a global `type` or `interface` is prohibited and is allowed only for narrowly scoped system requirements with prior coordination.

Allowed exceptions are limited to:

- `*.svg`
- `*.css`
- system declaration files such as:
  - `env.d.ts`
  - `global.d.ts`
  - `module-federation.d.ts`

## Why?

Global types create hidden dependencies and make the true source of a `type` difficult to trace. They also increase naming conflicts, unexpected development behavior, and maintenance cost. In large multi-part projects, limiting type scope improves clarity, control, and stability.

## Patterns

**✅ Correct:**

```tsx
export type ApiResponse<T> = {
  resultData: T;
  isSuccess: boolean;
  message: string | null;
};
```

**❌ Incorrect:**

```tsx
declare global {
  type ApiResponse = { ... };
}
```

## Practical Notes

- If a type is used only in one module or domain, define and export it there.
- Do not add a type to global scope for short-term convenience.
- Every exception must be coordinated and documented before implementation.
- In system declaration files, globalize only definitions that the entire project truly requires.

---

<a name="rule-8"></a>

# Rule 8: Use type over interface

## Rule

All type definitions must use `type`. Using `interface` is prohibited unless a specific, documented requirement depends directly on `interface` semantics or behavior.

## Why?

Using `type` makes project definitions clearer and more predictable. Types do not merge implicitly, which prevents accidental declaration merging and reduces conflicts, ambiguity, and unexpected typing behavior in large projects and shared code.

## Patterns

**✅ Correct:**

```tsx
export type UserInfo = {
  id: string;
  fullName: string;
};
```

**❌ Incorrect:**

```tsx
export interface UserInfo {
  id: string;
  fullName: string;
}
```

---

<a name="rule-9"></a>

# Rule 9: Lockfile Discipline

## Rule

Whenever project dependencies or `package.json` change, `pnpm-lock.yaml` must be updated and included in the same commit. Changing `package.json` without the corresponding lockfile update, or omitting lockfile changes when pushing, is prohibited.

## Why?

The lockfile is a critical part of the project's source of truth and dependency tree. An unsynchronized lockfile breaks reproducible installs for other developers and CI/CD servers. A mismatch with `package.json` can cause build errors, unexpected runtime behavior, and pipeline failures.

---

<a name="rule-10"></a>

# Rule 10: Use pnpm Only

## Rule

`pnpm` must be used for every install, add, remove, and script operation in this project. `npm`, `yarn`, and all other package managers are prohibited.

## Why?

This project is designed and implemented around:

- pnpm v10 
- pnpm workspaces
- Turborepo

Other package managers may be incompatible with the monorepo architecture and workspace structure, causing:

- unrelated and incompatible lockfiles such as package-lock.json or yarn.lock
- incorrect dependency resolution
- broken workspace linking and failure by Turborepo to resolve local packages

## Patterns

**✅ Correct:**

```bash
pnpm install
pnpm add axios --filter=@brdp/engine
pnpm dev:pol
pnpm lint
pnpm check-types
```

**❌ Incorrect:**

```bash
npm install
npm add
npm run dev
yarn install
```

---

<a name="rule-11"></a>

# Rule 11: Responsibility of Infrastructure Refactor

## Rule

When changing infrastructure layers, shared packages, or shared code, **the person making the change owns full responsibility for project-wide compatibility.** You must ensure the change does not disrupt or break any other part of the project.

## Why?

In a monorepo, lower-layer changes directly affect higher layers such as apps and features. Failing to own that impact causes:

- Breaking Changes: sudden failures in business functionality across applications.
- Build Failures: CI/CD failures in areas that appear unrelated to the change.
- Regression: reintroduced defects or unexpected behavior in existing workflows.
- Technical Debt: scattered, unplanned repair work imposed on other teams.

## Patterns

**✅ Correct:**

- Change the HTTP Client Layer and migrate every consuming service.
- Refactor shared UI components and verify them in every existing application.
- Change package naming conventions and update every import across the monorepo.

**❌ Incorrect:**

- Change form infrastructure and leave consuming applications broken.
- Restructure a shared utility without assessing its effect on the dependency graph.

## Practical Notes

**Change ownership includes impact ownership.**

Owning a change means owning its consequences. If your change disrupts any part of the project, you must fix it or coordinate the migration through completion. Work is not complete when only your area is updated; it is complete when the entire system is stable end-to-end.

---

<a name="rule-12"></a>

# Rule 12: Explicit CSS Class Naming

## Rule

CSS class names must be explicit, meaningful, and appropriate to their usage context. Generic, ambiguous, or domain-neutral names are prohibited, even with `CSS Modules`.

Class names must reveal their purpose, usage location, and responsibility without requiring inspection of the HTML structure or other files.

## Why?

Ambiguous styling names reduce readability, make maintenance harder, and increase the cost of future changes. A developer should understand a class's role and scope from its name alone.

Although `CSS Modules` reduce name collisions, they do not resolve semantic ambiguity. Precise naming:
- makes styling code easier to read and understand;
- makes classes easier to search and trace;
- reduces refactoring and feature-development costs;
- reduces dependence on the DOM structure or adjacent files.

## Patterns

**✅ Correct:**

```css
.branchSelectorWrapper {}
.authLayoutHeader {}
.securitiesManagementTitle {}
.paymentProfileCard {}
```

**❌ Incorrect:**

```css
.wrapper {}
.header {}
.title {}
.card {}
.branch-selector-wrapper {}
.auth-layout-header {}
```

## Practical Notes

- CSS Modules and other scoping mechanisms do not replace precise, meaningful naming.
- A class name must describe its real role in the feature or component, not only its appearance or DOM position.
- CSS Module class names must use camelCase so they can be accessed consistently through `styles.className` in TSX.
- When using generic words such as header, title, wrapper, or container, prefix them with the component or feature name.

---

<a name="rule-13"></a>

# Rule 13: Prohibition of Global Styles and `!important`

## Rule

Global styles are allowed only for limited, pre-approved infrastructure needs. Any global style that affects independent project areas without an explicit scope is prohibited.

Using `!important` is prohibited in every styling layer.

Exceptions may be considered only in highly specific cases with clear technical justification and prior coordination.

## Why?

`!important` usually indicates weak CSS architecture, incorrect scoping, or incorrect style ordering. It creates technical debt, complicates the override chain, and makes UI debugging harder.

This rule preserves:
- predictable style behavior;
- fewer side effects between components and features;
- simpler maintenance and refactoring;
- easier debugging and override analysis.

## Patterns

**✅ Correct:**

```tsx
<Button className={styles.primaryActionButton} />
```

```css
/* button.module.css */
.primaryActionButton {
  border-radius: 8px;
}
```

**❌ Incorrect:**

```css
.title {
  color: red;
}

.ant-btn {
  border-radius: 8px !important;
}
```

---

<a name="rule-14"></a>

# Rule 14: i18n Key Naming Convention

## Rule

Every translation key must follow the standard `namespace.messageKey` structure. A key without a `namespace`, or one using a separator other than `.`, is prohibited.

Shared keys must use `brdpManagement` as their `namespace`. Business and app-specific keys must use the app's dedicated namespace, derived by converting the app directory name from kebab-case to camelCase. For example, `card-fee-management` maps to `cardFeeManagement`.

## Why?
A consistent translation-key pattern keeps resource files predictable, searchable, and maintainable. It separates shared concepts from app-specific concepts and simplifies i18n development, refactoring, and debugging at scale.

A defined `namespace`:
- prevents duplicate or conflicting keys across apps;
- improves readability and source traceability;
- simplifies locale-file maintenance in the monorepo;
- reduces errors from scattered, context-free naming.

## Patterns

**✅ Correct:**

```txt
/* Shared keys */
brdpManagement.abort
brdpManagement.accountInfo

/* App-specific keys */
pol.accountHolderName
sima.accountManagementBusinessTitle
```

**❌ Incorrect:**

```txt
/* Missing namespace */
abort
account-info

/* Using an incorrect separator */
pol-accountHolderName
sima_accountManagementTitle
```

## Practical Notes

- All public and shared keys must use `brdpManagement`.
- A business key's `namespace` must be the camelCase equivalent of the app directory name.
- The `namespace` must use camelCase.
- Context-free namespaces and kebab-case, snake_case, or PascalCase namespaces are prohibited.
- The `messageKey` must be meaningful, precise, and appropriate to the business or UI concept; avoid ambiguous or overly generic names.
- When moving a feature between apps or promoting app-specific text to shared text, redesign and update its translation key for the new `namespace`.

---

<a name="rule-15"></a>

# Rule 15: Prohibition of Concat in Translation Messages

## Rule

You must not concatenate translated strings with `+`, template literals (`${}`), or similar methods. Always use the interpolation capability provided by `i18n` for dynamic messages.

## Why?

Word order and sentence structure differ across languages, especially between right-to-left languages such as Persian and left-to-right languages such as English. Hardcoded concatenation prevents translators from reordering sentence parts and produces broken or ungrammatical target-language text.

Interpolation:
- preserves natural sentence structure in each language;
- allows variables to be repositioned in resource files without changing component code;
- improves UI code readability and maintainability.

## Patterns

**✅ Correct:**

```tsx
messages("pol.from", {
  dateAndTime: messages("brdpManagement.dateAndTime"),
})
```

**❌ Incorrect:**

```tsx
`${messages("pol.from")} ${messages("brdpManagement.dateAndTime")}`

messages("pol.from").concat(messages("brdpManagement.dateAndTime"))
```

---

<a name="rule-16"></a>

# Rule 16: Descriptive Parameter Naming in Translation Keys

## Rule

All interpolation parameters in translation files and `i18n` functions must have descriptive, meaningful names that clearly identify the supplied data. Generic, ambiguous, or overly short names such as `val`, `p1`, `d`, or `v` are prohibited.

## Why?

Unclear parameter names such as `{d}` obscure a variable's role and increase writing errors. Descriptive names also improve UI code readability and prevent developers from passing the wrong arguments.

This rule enables:

- quick understanding of variable context without consulting frontend code;
- easier localization by nontechnical teams or external tools;
- fewer defects caused by passing incorrect data to ambiguous parameters.

## Patterns

**✅ Correct:**

```tsx
messages("pol.from", {
  dateAndTime: messages("brdpManagement.dateAndTime"),
})
```

**❌ Incorrect:**

```tsx
messages("pol.from", {
  d: messages("brdpManagement.dateAndTime"),
})
```

## Practical Notes

- Parameters must use camelCase, such as `accountNumber` or `transactionDate`.
- Avoid unclear abbreviations. Use `index` and `count` instead of `idx` and `cnt`.

---

<a name="rule-17"></a>

# Rule 17: Local Call Constraint for Translation Functions

## Rule

Translation functions, hooks, or factories such as `getFormatMessage` must be called only inside the component/function body. Defining, calling, or storing their output at module level or outside the component render scope or function body is prohibited.

## Why?

Translation systems depend on render context, the current language state, and component lifecycle. When the user switches language at runtime, text created outside a component does not update without a refresh.

## Patterns

**✅ Correct:**

```tsx
export const MyComponent = () => {
  const messages = getFormatMessage();

  return <div>{messages("brdpManagement.loading")}</div>;
};
```

**❌ Incorrect:**

```tsx
const messages = getFormatMessage();

export const MyComponent = () => {
  return <div>{messages("brdpManagement.loading")}</div>;
};
```

---

<a name="rule-18"></a>

# Rule 18: Persian Writing and Grammar Standards

## Rule

All Persian text throughout the project must use standard, consistent, professional grammar, style, and orthography. The following requirements are mandatory:

- Use the half-space (ZWNJ) correctly and consistently in compound words and common Persian constructions.
- Follow Persian grammar and use formal, clear verbs and phrasing appropriate to the business context.
- Use commas, periods, colons, and other punctuation according to Persian standards.
- Keep tone and writing style consistent throughout the product.

## Why?

Persian text is a core part of the user experience. Inconsistent grammar, orthography, or tone reduces trust, makes messages ambiguous, and lowers perceived product quality. At scale, inconsistent writing produces fragmented tone, inconsistent UI messages, and harder content maintenance.

---

<a name="rule-19"></a>

# Rule 19: Pre-Authentication and Post-Authentication Translation Isolation

## Rule

Translation messages must be strictly separated by the user's authentication state. Messages required before login must be defined both on the server and in the static pre-auth-messages.ts file. After successful authentication and token retrieval, internal and business messages must be fetched dynamically from the server and merged with the local static messages.

Defining post-login business messages in the static pre-auth-messages.ts file is prohibited.

## Practical Notes

- Translation messages are divided by authentication state:
  - Pre-auth: All messages required before receiving the token are loaded statically from `pre-auth-messages.ts`.
  - Post-auth: After authentication, business messages must be fetched dynamically from the backend and then merged with the static messages in `pre-auth-messages.ts`.
- Add only messages that are genuinely required before login to `pre-auth-messages.ts`.

---

<a name="rule-20"></a>

# Rule 20: Shared Translation Keys Prefix Standard

## Rule

Every public, shared, or cross-app translation key used by more than one module or independent system area must use the following prefix:

```txt
brdpManagement.
```

## Why?

In large software projects and monorepos, shared resources without a single defined `namespace` lead to disorder, duplicate translations, and key collisions. Assigning `brdpManagement` to public keys ensures:

- Reusability: Developers can find existing shared keys for common actions, errors, and system messages instead of redefining them.
- Domain Separation: The boundary between system-wide concepts and app-specific business concepts remains clear.
- Easier Refactoring and Localization: A shared term can be changed once in the common namespace instead of across many files.

## Practical Notes

- Before defining a new translation key, search the shared translations under `brdpManagement` for an existing equivalent.
- If an app-specific key, for example one prefixed with .pol, later becomes shared, it must be refactored into the `brdpManagement` namespace and the previous key must be deprecated or removed.

---

<a name="rule-21"></a>

# Rule 21: Missing Translation Key Resolution in Development

## Rule

During development, missing translation-key (`missingKey`) errors or warnings in the browser console or terminal must not be ignored. The developer must resolve them immediately. If the source is outside the current change or belongs to another project area, the issue must be recorded and reported to the responsible team.

## Why?
`missingKey` warnings indicate a mismatch between UI code and i18n resources. Ignoring them during development causes:

- Poor UX: Raw keys such as `pol.invalidAccountNumber` may appear in production instead of translated text.
- Warning Fatigue: Repeated warnings hide more important security or performance warnings.
- Technical Debt: Fixing missing keys late or after release is slower and more expensive because code context has been lost.

---

<a name="rule-22"></a>

# Rule 22: Logging Policy

## Rule

Direct use of `console.log` and related methods (`warn`, `error`, `info`) is prohibited. All logging must use the standard `systemLog` module:

```tsx
systemLog(...)
systemLog.log(...)
systemLog.warn(...)
systemLog.error(...)
```

## Why?

Logging control is critical for security, performance, and debugging in large projects. `systemLog` provides:

- Environment Control: Logs are enabled in development and disabled or filtered in production to prevent data leakage and preserve performance.
- Extensibility: A single interface can later integrate with monitoring, tracing tools such as Sentry or OpenTelemetry, and reporting without changing call sites.
- Console Hygiene: Production consoles remain clear for analyzing critical logs.

## Patterns

**✅ Correct:**

```tsx
systemLog.warn("branch data is empty");
systemLog.error("download file failed", error);
```

**❌ Incorrect:**

```tsx
console.log(response);
console.log(formValues);
console.error(error);
```

## Practical Notes

- Cleanup Before Push: Temporary debugging logs must be removed before commit and push.
- Sensitive Data: Logging complete form responses, large payloads, or sensitive user data such as card numbers, passwords, or tokens is prohibited even with `systemLog`, except in justified security cases.
- Meaningful Messages: Calls to `systemLog.error` or `warn` must include a short descriptive message that identifies the error context.

---

<a name="rule-23"></a>

# Rule 23: TODO Policy for Incomplete Business Flow

## Rule

Whenever incomplete API contracts, business flows, or other technical constraints require a temporary solution, a precise, documented `TODO` comment in the standard format is mandatory.

**Standard comment format:**

```txt
// TODO(TASK-ID): precise description with a specific next action
```

## Why?

Large systems evolve across multiple areas simultaneously. Unrecorded temporary solutions cause:

- Hidden Technical Debt: Temporary changes are forgotten and become permanent nonstandard behavior.
- Lost Business Context: Future developers cannot understand why the code behaves unusually.
- Difficult Tracking and Cleanup: Without a standard structure, code tied to a task or API cannot be reliably found and finalized.
- Structured `TODO` comments clarify the development path, manage technical debt, and speed completion of pending scenarios.

## Patterns

**✅ Correct:**

```tsx
// TODO(BRDP-123): replace temporary warning with proper alert handling after backend contract is finalized
// TODO(BRDP-482): remove fallback to ['USER'] once backend implements the 'roles' field in the /user/profile response schema
// TODO(BRDP-913): remove this setTimeout workaround after upgrading antd table components to resolve the dynamic height calculation bug
```

**❌ Incorrect:**

```txt
// FIXME: fix this later when api is ready
// TODO: Remove this
// NOTE: remove mock data
// TODO: fix rendering issue in table

systemLog.warn('transaction payload debug', payload);
```

## Practical Notes

- Do not create ambiguous, context-free TODOs.
- A `TODO` must state what must change, after which dependency or event, and how it should be replaced.
- Using `systemLog` or any logging as a marker or reminder for future work is prohibited. Logs must record only current state and real runtime errors. Deferred work must use standard `TODO` comments.

---

<a name="rule-24"></a>

# Rule 24: Defensive Server Data Handling (Never Trust Server Data)

## Rule

The client must treat all server response payloads as untrusted, unstable, and potentially incomplete or changed. Developers must validate data defensively before accessing its structure.

Minimum server-data validation requirements are:

- use Optional Chaining (`?.`) whenever an intermediate server field may be absent.
- use Nullish Coalescing (`??`) whenever the consumer requires a concrete fallback.
- perform explicit runtime type checks with infrastructure utilities such as `isArray`, `arrayIsEmpty`, and `isObject` at the trust boundary.
- check required keys before processing them.
- provide fail-safe fallbacks that prevent the entire application from crashing.

## Why?

Unexpected API changes, such as a removed field, an `Array` becoming `null`, or schema drift during backend deployment, must not cause destructive runtime errors such as `TypeError: Cannot read properties of undefined` in the user's browser.

## Patterns

**✅ Correct:**

```tsx
import { isArray } from "@brdp/utils";

const responseItems = response?.data?.resultData?.items;
const items = isArray(responseItems) ? responseItems : [];
```

**❌ Incorrect:**

```tsx
const items = response.data.resultData.items.map(...)
```

## Practical Notes

- Optional Chaining Is Insufficient: `?.` alone does not validate the runtime type.
- Validation Boundary: Validate and normalize server data once in the nearest service, hook, or adapter boundary that owns the response. Components consuming that normalized contract do not need to repeat identical checks.
- Explicit Array Checks: Because backend types may change unexpectedly, arrays must be checked with `isArray()`; a truthiness check such as `if (items)` is insufficient.
- Fail-safe UI Design: Services, hooks, and components must isolate malformed data so one small failure does not break the page; only the affected widget should show an error or failed-loading state.

---

<a name="rule-25"></a>

# Rule 25: Standardized Hook Return Shape

## Rule

Every custom hook that fetches data or interacts with an API and exposes React Query state, or equivalent state-management output, must preserve standard output key names.

Renaming or mapping standard keys such as `data`, `error`, `isLoading`, `isFetching`, and `mutate` inside the hook is prohibited. These values must be returned under their original standard names.

## Why?

A common vocabulary and consistent patterns greatly improve readability. Developers must be able to use a new hook without inspecting its internals and expect standard behavior. Aliasing inside the hook clutters its API surface and prevents consumers from choosing names appropriate to their component context.

## Patterns

**✅ Correct:**

```tsx
export const useGetCurrentDateTime = () => {
  const { data, isLoading, error } = useGet<string>(
    ["get-current-date-time"],
    Services.Common.GET_CURRENT_DATE_TIME(),
    { raw: true },
  );

  return {
    data,
    isLoading,
    error,
  };
};
```

**❌ Incorrect:**

```tsx
export const useGetCurrentDateTime = () => {
  const { data, isLoading, error } = useGet<string>(
    ["get-current-date-time"],
    Services.Common.GET_CURRENT_DATE_TIME(),
    { raw: true },
  );

  return {
    currentDateTime: data,
    isLoadingCurrentDateTime: isLoading,
    errorDateTime: error,
  };
};
```

## Practical Notes

- Alias at the consumer: When a component uses multiple hooks, rename variables only while destructuring the hook output at the consumer level.

```tsx
const {
  data: currentDateTime,
  isLoading: isLoadingCurrentDateTime,
  error: errorCurrentDateTime
} = useGetCurrentDateTime();
```

---

<a name="rule-26"></a>

# Rule 26: Explicit Error Handling (Mandatory `raw: true`)

## Rule

All services and API communication methods such as `get`, `post`, `put`, and `delete` must set `raw: true`. This makes the HTTP client return the raw server response, including errors, without automatic intervention or processing.

## Why?

The project architecture requires explicit, intentional control over data and error flows.

- Error Handling: The feature developer must control error handling according to the business scenario.
- Implicit behavior such as infrastructure-generated default toasts removes UI flexibility.
- UI Control: Success and error states remain fully controlled by the feature or page, preventing magic behavior in lower layers.

## Patterns

**✅ Correct:**

```tsx
const { mutate, isLoading, error } = usePost<FeeItemType, EditFeeItemPayload>(
  Services.FeeItem.ADD,
  {
    raw: true,
  },
);
```

**❌ Incorrect:**

```tsx
const { mutate, isLoading, error } = usePost<FeeItemType, EditFeeItemPayload>(
  Services.FeeItem.ADD,
  {
    // ...
  }
);
```

## Practical Notes
- Error display responsibility: With `raw: true`, the developer must implement all error-message display in the business layer.

---

<a name="rule-27"></a>

# Rule 27: Standardized Confirmation Messages

## Rule

All operations requiring user confirmation must use the `<ActionConfirmMessage />` component.

Handwritten confirmation messages, hardcoded interaction text, and patterns outside this component are prohibited in modals and confirmation messages.

## Why?

Visual and linguistic consistency prevents user confusion during sensitive operations. This component automatically applies Persian sentence structure, identifier order, and prepositional prefixes, eliminating manual writing errors.

## Patterns

**✅ Correct:**

```tsx
<ActionConfirmMessage
  actionType="ACTIVATE"
  entity={messages("ebill.proofType")}
  identifiers={[
    {
      title: messages("brdpManagement.code"),
      value: code,
      prefix: messages("brdpManagement.with"),
    },
  ]}
/>
```

```tsx
<ActionConfirmMessage
  actionName={messages("ebill.installmentBack")}
  entity={messages("ebill.discount")}
  identifiers={[
    {
      title: messages("brdpManagement.case"),
      value: billNumber,
      prefix: messages("brdpManagement.for"),
    },
    {
      title: messages("ebill.serial"),
      value: serial,
      prefix: messages("brdpManagement.with"),
    },
  ]}
/>
```

**❌ Incorrect:**

```tsx
<Modal title="آیا مطمئن هستید؟" />
```

```tsx
// Passing actionType and actionName together
<ActionConfirmMessage
  actionType="DELETE"
  actionName={messages("ebill.customDeleteAction")}
  entity={messages("ebill.discount")}
/>
```

```tsx
// Passing neither actionType nor actionName
<ActionConfirmMessage
  entity={messages("ebill.discount")}
/>
```

## Practical Notes

- Exactly one of `actionType` or `actionName` must be provided.
- Use `actionType` for standard actions.
- Use `actionName` with the corresponding translation key for a business-specific action.
- Use `actionName` only when the action is absent from the standard `actionType` set and is genuinely business-specific.
- String concatenation, template literals, and hardcoded text are prohibited for confirmation messages, even if the rendered output appears acceptable.

---

<a name="rule-28"></a>

# Rule 28: Search Form + Table Reset Behavior

## Rule

On pages using the Search Form + Table pattern, the form's Reset button must restore every search-related state layer simultaneously. At minimum, it must:

1. reset form fields
2. clear or reset table data or the query result
3. return pagination to the first page
4. restore the default page size with resetPageSize()

## Why?

In this pattern, page state is not stored only in the form. It is usually distributed across:

- internal form state
- search-parameter state
- table data or query-cache state
- pagination state

If Reset restores only one layer, the UI becomes inconsistent. For example:

- the form clears while the table still shows previous data;
- the form resets while the table remains on page 4;
- the user's page size remains unchanged, making page behavior unpredictable.

## Patterns

**✅ Correct:**

Pattern 1: The form has separate state

```tsx
const [formState, setFormState] = useState();
const { resetPage, resetPageSize } = useTablePagination();
const { reset } = useGet(...);

<FormGenerator
  onReset={() => {
    setFormState(undefined);
    reset();
    resetPage();
    resetPageSize();
  }}
/>
```

Pattern 2: The form has no separate state

```tsx
const { resetPage, resetPageSize } = useTablePagination();
const { reset } = useGet(...);

<FormGenerator
  onReset={() => {
    reset();
    resetPage();
    resetPageSize();
  }}
/>
```

**❌ Incorrect:**

```tsx
const [formState, setFormState] = useState();
const { resetPage } = useTablePagination();

<FormGenerator
  onReset={() => {
    resetPage();
  }}
/>
```

```tsx
const [formState, setFormState] = useState();
const { resetPage } = useTablePagination();

<FormGenerator
  onReset={() => {
    setFormState(undefined);
    reset();
  }}
/>
```

```tsx
const { resetPage } = useTablePagination();

<FormGenerator
  onReset={() => {
    reset();
  }}
/>
```

---

<a name="rule-29"></a>

# Rule 29: Avoid Blind Rest/Spread (`...`) Usage

## Rule

Using rest parameters or object spread to pass `props` or data **blindly, opaquely, or without control** is prohibited, especially when:

- data comes from an external source: server, form, store, or route state;
- the destination has a limited, explicit API: `ControlledForm`, `Modal`, `Table`, or `Widget`;
- a raw object would be passed directly to `initialValues`, `payload`, or `props`.

In these scenarios, you must explicitly and selectively `map` fields according to the destination contract.

## Why?

1. The contract becomes opaque.
  When `...currentFeeItem` or `...props` is used without control, the fields reaching the destination are unclear.

2. Hidden defects appear because extra or stale fields may:
  - populate the form unintentionally;
  - override default values;
  - send unintended data to the API.

3. Actual type safety is weakened.
  TypeScript may report no error even when the runtime data shape differs.

4. Refactoring becomes harder.
  A new field on the source object may leak into the destination unnoticed.

## Patterns

**✅ Correct:**

Explicitly map only fields that are **actually** used.

```tsx
<ControlledForm
  initialValues={{
    feeItemName: currentFeeItem?.feeItemName,
    systemEventTypeCode: currentFeeItem?.systemEventTypeCode,
    currencyCode: currentFeeItem?.currencyCode,
    refundable: currentFeeItem?.refundable ?? false,
    topicsCards: currentFeeItem?.topicsCards ?? [],
  }}
/>
```

```tsx
const payload = {
  feeItemName: values.feeItemName,
  systemEventTypeCode: values.systemEventTypeCode,
  currencyCode: values.currencyCode,
  refundable: values.refundable,
  topicsCards: values.topicsCards,
};

mutate(payload);
```

**❌ Incorrect:**

```tsx
<ControlledForm initialValues={{ ...currentFeeItem }} />

<ControlledForm initialValues={currentFeeItem} />

<ControlledForm
  onSubmit={(values) => {
    mutate(values);
  }}
/>
```

## Practical Notes

- Always use explicit mapping for external input data.
- `initialValues` must contain only fields recognized by the form.
- The payload must exactly match the API contract and contain no extra fields.
- ...props is allowed in wrappers only when the destination API intentionally supports `passthrough` and the component documents that behavior.
- When in doubt, use explicit mapping.

---

<a name="rule-30"></a>

# Rule 30: Do Not Use `any` Type

## Rule

Using the `any` type in TypeScript is prohibited unless it is truly unavoidable, narrowly scoped, and documented.

When a data type is unknown, use `unknown`, not `any`.

Using `any` because the type is not yet defined or is harder to write is not acceptable.

## Why?

- It effectively disables type safety.
  `any` prevents TypeScript from checking or validating program behavior at that point.

- It makes autocomplete and validation misleading.
  The IDE may allow access that is invalid at runtime.

- It increases runtime errors.
  Missing properties and incorrect data-shape assumptions are detected later.

- It makes refactoring unsafe.
  The presence of any breaks the type system's chain of assurance and makes later changes riskier.

- It creates hidden technical debt.
  `any` is usually a temporary workaround that spreads through the codebase if left uncontrolled.

By contrast, `unknown` requires type narrowing and intentional contract validation before use.

## Patterns

**✅ Correct:**

```tsx
const { data } = useGet<unknown>(...);

if (
  typeof data === "object" &&
  data !== null &&
  "resultData" in data
) {
  // safe usage
}
```

**❌ Incorrect:**

```tsx
const { data } = useGet<any>(...);
```

```tsx
function handleData(data: any) {
  return data.value;
}
```

## Practical Notes

- If the data type is unknown, start with `unknown`.
- Before using `unknown،`, narrow it with `typeof`, `Array.isArray`, a `null` check, or an appropriate type guard.

---

<a name="rule-31"></a>

# Rule 31: No Inline Component / Function Definitions in Render

## Rule

Defining components inline in the render body or JSX is prohibited except in narrowly limited cases with explicit technical and architectural justification.

Ordinary event callbacks such as `onClick`, `onSubmit`, and `onReset` are not prohibited by this rule.
Simple event actions follow Rule 47.

## Why?

- They are recreated on every render.
- They weaken memoization.
- They reduce traceability and testability.
- They make JSX less readable.
- They obscure component behavior and make refactoring more expensive.

## Patterns

**✅ Correct:**

```tsx
const renderItem = () => <CustomItem />;

const Page = () => {
  return <SomeComponent renderItem={renderItem} />;
};
```

Or:
```tsx
const InlineComponent = () => <div>test</div>;

const Page = () => {
  return <InlineComponent />;
};
```

**❌ Incorrect:**

```tsx
<SomeComponent renderItem={() => <CustomItem />} />
```

```tsx
const Page = () => {
  const InlineComponent = () => <div>test</div>;

  return <InlineComponent />;
};
```

---

<a name="rule-32"></a>

# Rule 32: Do Not Submit Raw Form Values to API

## Rule

Submitting raw form values directly to an API is prohibited. Form data must first be mapped or normalized into an explicit, controlled payload that matches the service contract.

## Why?

- Schema Mismatch: UI data does not necessarily match the server domain model. Forms serve UX needs, while APIs serve data stability and business logic.
- UI-Only Fields: Forms often contain helper fields, display state, or temporary data that must not reach the service layer.
- Contract Transparency: Explicit mapping keeps client-server dependencies visible and simplifies debugging.
- Encapsulation of Changes: Separating the layers prevents form-field or API-schema changes from breaking the entire flow.

## Patterns

**✅ Correct:**

```tsx
<ControlledForm
  onSubmit={(values) => {
    mutate({
      feeItemName: values.feeItemName,
      systemEventTypeCode: values.systemEventTypeCode,
      currencyCode: values.currencyCode,
      refundable: values.refundable,
      topics: values.topicsCards,
    });
  }}
/>
```

**❌ Incorrect:**

```tsx
<ControlledForm
  onSubmit={(values) => {
    mutate(values)}
  }}
/>
```

---

<a name="rule-33"></a>

# Rule 33: Prevention of Unnecessary Global or Module-Scope Variables

## Rule

Defining `Variable`s or `Constant`s at module scope is prohibited when they are used only locally.

## Why?

- Hidden Context: Moving variables away from their point of use hides their logical relationship and usage context.
- Module-Scope Pollution: File-level definitions without technical justification add unnecessary clutter.
- Accidental Reuse Risk: Module-level variables increase accidental reuse and naming conflicts.
- Readability Degradation: Developers must repeatedly navigate through the file to understand data flow.

## Patterns

**✅ Correct:**

```tsx
export const MyComponent = () => {
  return (
    <Button
      label="..."
      onClick={() => {
        // Define the variable exactly where it is used
        const modalId = "delete-fee-item-modal";

        showAppModal({
          id: modalId,
          // ...
        });
      }}
    />
  );
};
```

**❌ Incorrect:**

```tsx
// Defining a module-level variable without valid technical justification
const modalId = "delete-fee-item-modal";

export const MyComponent = () => {
  return (
    <Button
      label="..."
      onClick={() => {
        showAppModal({
          id: modalId,
          // ...
        });
      }}
    />
  );
};
```

## Practical Notes

- Variables, constants, and helper functions should be placed as close as possible to their point of use under the Principle of Least Privilege.
- Module-scope variables or constants are allowed only when shared by multiple components or methods in the same file, or exported for use elsewhere.

---

<a name="rule-34"></a>

# Rule 34: Use `dependencies` Instead of `fieldWatch`

## Rule

In form components, using `fieldWatch` to control Disabled / Hidden field state is prohibited. Use only `dependencies` in the field configuration.

## Why?

- Performance Optimization: `fieldWatch` in the render body re-renders the entire form whenever the field changes, causing substantial performance and UX degradation in large forms.
- Encapsulation: Field-level dependencies keep dependency handling inside the Form Engine and prevent form-wide side effects.

## Patterns

**✅ Correct:**

```tsx
<ControlledForm
  fields={[
    {
      name: "systemEventTypeCode",
      type: "input",
    },
    {
      name: "someField",
      type: "input",
      dependencies: ["systemEventTypeCode"],
      disabled: ({ values }) => !values?.systemEventTypeCode,
    }
    /* ... */
  ]}
/>
```

**❌ Incorrect:**

```tsx
const watchSystemEventTypeCode = fieldWatch("systemEventTypeCode");

<ControlledForm
  fields={[
    {
      name: "systemEventTypeCode",
      type: "input",
    },
    {
      name: "someField",
      type: "input",
      disabled: !watchSystemEventTypeCode,
    }
    /* ... */
  ]}
/>
```

## Practical Notes

- fieldWatch is allowed only when a field value is required outside form configuration, such as in a useEffect for auxiliary API calls or complex calculations that dependencies cannot express.
- Operational forms must prefer schema-based dependency handling to preserve UI stability and responsiveness.

---

<a name="rule-35"></a>

# Rule 35: Use Constants for Repeated Domain Values

## Rule

Repeated or domain-level fixed values such as statuses, types, roles, permission codes, and values
shared across multiple call sites must be defined and used through `const` or `enum`.

A one-time literal is allowed when it is validated by a narrow TypeScript contract, such as a union
typed component prop (`actionType="ACTIVATE"`), or when extracting it would not create a reusable
business concept. Unvalidated domain literals remain prohibited.

## Why?

- Type Safety: Constants let the compiler detect typographical errors during development.
- Maintainability: A value can be changed in one place for all project references.
- Readability: Meaningful names communicate intent more clearly than raw strings.

## Patterns

**✅ Correct:**

```tsx
const PersonType = {
  REAL: "REAL",
  LEGAL: "LEGAL", 
} as const;

type PersonTypeValue = typeof PersonType[keyof typeof PersonType];

// Used for validation
if (personType === PersonType.REAL && value.length !== 10) {
  // ...
}
```

**❌ Incorrect:**

```tsx
if (personType === "REAL" && value.length !== 10) {
  // ... 
}

const isLegal = someValue === "LEGAL";
```

---

<a name="rule-36"></a>

# Rule 36: Manage Loading States Separately for Initial Search and Subsequent Fetches

## Rule

On pages using the Search Form + Table pattern, loading state must explicitly distinguish the initial search from subsequent fetches.

- The form button must show loading only for the initial search when no data exists, or for critical scenarios requiring a blocking UI. Use `isLoading`.
- The table must show loading for every fetch, including the initial search, pagination, filter changes, refreshes, and all other refetches. Use `isFetching`.

## Patterns

**✅ Correct:**

```tsx
const { isLoading, isFetching } = useGet(...);

const BusinessName = () => {
  return (
    <>
      <FormGenerator isSubmitting={isLoading} ... />

      <GenerativeTable loading={isFetching} data={...} ... />
    </>
  )
}
```

**❌ Incorrect:**

```tsx
const { isLoading } = useGet(...);

const BusinessName = () => {
  return (
    <>
      <FormGenerator isSubmitting={isLoading} ... />

      <GenerativeTable loading={isLoading} data={...} ... />
    </>
  )
}
```

---

<a name="rule-37"></a>

# Rule 37: Dynamic Query Keys in `useGet`

## Rule

Every parameter that affects fetch output, such as `pageIndex`, `pageSize`, and `formState`, must be included in the `useGet` query-key array.

## Why?

- Automatic Refetching: React Query uses the key as a dependency. If changing parameters are omitted, state changes do not trigger a new request.
- Cache Management: Each unique key combination is a separate cache entry. Omitting parameters causes data collisions and stale data.

## Patterns

**✅ Correct:**

```tsx
const [formState, setFormState] = useState();
const { PAGE_SIZE, currentPage } = useTablePagination();

const { data } = useGet(
  ["fee-item-search", { currentPage, PAGE_SIZE, formState }],
  Services.FeeItem.SEARCH({ ... })
);
```

**❌ Incorrect:**

```tsx
const [formState, setFormState] = useState();
const { PAGE_SIZE, currentPage } = useTablePagination();

const { data } = useGet(["fee-item-search"], Services.FeeItem.SEARCH({ ... }));
```

---

<a name="rule-38"></a>

# Rule 38: Mandatory `hasPagination` Parameter for Paged Endpoints

## Rule

If an endpoint has pagination parameters, the `useGet` configuration must include `{ hasPagination: true }`.

## Why?

- Infrastructure Synchronization: Infrastructure such as `GenerativeTable` requires this flag to recognize paginated data and manage loading and pagination correctly.
- State Management: Table state and previous/next navigation depend on it to keep displayed state synchronized with data.

## Patterns

**✅ Correct:**

```tsx
useGet(
  [key, { params }],
  Services.SEARCH({ ... }),
  { hasPagination: true }, 
);
```

**❌ Incorrect:**

```tsx
useGet(
  [key, { params }],
  Services.SEARCH({ ... })
);
```

---

<a name="rule-39"></a>

# Rule 39: Avoid Out-of-Scope Code Changes

## Rule

Change only code directly related to the current task. Out-of-scope changes, including whole-file reformatting, structural changes to adjacent components, unnecessary code movement, unrelated renames, or anything not required to complete the task, are prohibited.

## Why?

- Git Hygiene: Commit history must be precise, traceable, and aligned with task scope. Unrelated changes make review and historical analysis harder.
- Merge Conflicts: Unrelated reformatting or structural changes substantially increase conflicts and merge cost.
- Side Effects: Changing legacy or unrelated areas may introduce unpredictable defects.

## Patterns

**✅ Correct:**
- Change only files, functions, and components directly required by the task.
- If a related secondary change is necessary, make it separately in an independent commit or PR with an explicit explanation.

**❌ Incorrect:**

- Run the formatter across the project or entire file without a task-related need.
- Refactor adjacent code only to make it cleaner when the task outcome does not require it.
- Broadly rename variables, files, or directories without a direct need.

---

<a name="rule-40"></a>

# Rule 40: Strict Lint and TypeScript Enforcement

## Rule

Pushed code must have no errors or warnings in the browser console, ESLint, or the TypeScript compiler (`tsc`). The linter must be enabled and its rules followed in the IDE.

## Why?

- Preventing Technical Debt: At this scale, accumulated small errors and warnings create substantial maintenance debt.
- Build Stability: Compiler or linter errors can disrupt CI/CD and compromise release stability.
- Code Uniformity: Strict enforcement keeps coding standards consistent across development teams.

## Practical Notes
- Do not use `// eslint-disable-next-line` or `@ts-ignore` to bypass errors except in extremely rare cases.
- Before opening a pull request, build the project or relevant module once to detect hidden errors.

---

<a name="rule-41"></a>

# Rule 41: Immutability: Never Mutate Objects or Arrays

## Rule

Direct mutation of existing objects or arrays is prohibited. Always use immutable methods to create new data.

## Why?
- Predictable State Tracking: React and state-management tools detect changes through reference comparison. Direct mutation preserves the reference and may prevent re-rendering or state updates.
- Debugging & Time Travel: Immutable structures preserve traceable history and prevent side effects from unintended changes elsewhere.
- Concurrency Safety: Keeping input data unchanged reduces inconsistencies in concurrent processing.

## Patterns

**✅ Correct:**

```tsx
const userInfo = { name: "Amir", age: 36 };
const changedUserInfo = { ...userInfo, age: 35 };

const list = [1, 2, 3];
const newList = [...list, 4]; 
```

**❌ Incorrect:**

```tsx
const userInfo = { name: "Amir", age: 36 };
userInfo.age = 35;

const list = [1, 2, 3];
list.push(4); 
```

## Practical Notes
- With deeply nested objects, remember that the Spread Operator creates only a shallow copy. Spread each modified layer or use a trusted helper library.
- This principle is mandatory in all reducers and state setters to preserve UI stability.

---

<a name="rule-42"></a>

# Rule 42: Use CSS Modules Only

## Rule

Inline styles through the `style` property are prohibited. All page, component, and feature styles must be defined in `.module.css` files and applied through `className`.

## Why?
- Separation of Concerns: Separating application logic from presentation improves structure and maintainability.
- Local Scoping & Collision Prevention: CSS Modules generate unique hashes, prevent global naming collisions, and encapsulate styles within the component.
- Performance & Optimization: Browsers can cache CSS files, while inline styles enlarge the DOM and increase render cost.
- Design System Integrity: Classes support design tokens and CSS variables; inline styles scatter hardcoded values across the project.

## Patterns

**✅ Correct:**

```tsx
 <Title level={2} className={styles.title}>
  {text}
</Title>
```

**❌ Incorrect:**

```tsx
 <Title level={2} style={{ fontSize: "16px", fontWeight: 700 }}>
  {text}
</Title>
```

## Practical Notes

- Inline styles are allowed only when a value is fully dynamic and computed at runtime, such as a Progress Bar `width` or Drag and Drop coordinates.
- Class names in `.module.css` files must follow the project standard, for example `camelCase`, so their TSX `import` usage aligns with JavaScript object notation.
- Prefer CSS variables in module files so organization-wide visual changes remain easy to apply.

---

<a name="rule-43"></a>

# Rule 43: Use AntD Design Tokens and CSS Variables

## Rule

All style files must use standard Ant Design design tokens and CSS variables for colors, border radius, spacing, margins, padding, and other recurring visual values. Hardcoded values are allowed only when a value is unique to the layout and no equivalent design-system token exists.

## Why?
- Theming & White-labeling: Variables allow one global token change, for example `--ant-color-primary`, to update the entire system consistently.
- Consistency: All pages follow one visual language, eliminating small human inconsistencies such as using `#ffffff` instead of `#f0f2f5`.

## Patterns

**✅ Correct:**

```css
.tabsWrapper {
  background: var(--ant-color-bg-base);
  border-radius: var(--ant-border-radius-lg);
  overflow: hidden;
}
```

**❌ Incorrect:**

```css
.tabsWrapper {
  background: #fff;
  border-radius: 8px;
  overflow: hidden;
}
```

---

<a name="rule-44"></a>

# Rule 44: Dynamic Table Column Width and Responsive Integrity

## Rule

Defining fixed widths for every table column is prohibited. At least one or two columns, preferably those with variable text content, must have no fixed width so they can fill the remaining space. This is required to keep tables stable across resolutions and prevent layout breakage.

## Why?
- Responsive Layout Stability: Fixed widths on all columns cause horizontal overflow on small screens and uneven empty space on large screens.
- Content Adaptation: Flexible columns better handle unpredictable text such as customer names or transaction descriptions and reduce unwanted wrapping.
- Visual Balance: Balancing fixed-content columns such as row numbers or dates with content columns provides a more professional UX.

## Patterns

**✅ Correct:**

```tsx
<GenerativeTable
  columns={[
    {
      key: "1",
      width: "10ch",
    },
    {
      key: "2",
      width: "8ch",
    },
    {
      key: "3",
      width: "9ch",
    },
    {
      key: "4",
    }
  ]}
/>
```

**❌ Incorrect:**

```tsx
<GenerativeTable
  columns={[
    { 
      key: "1",
      width: "100px"
    },
    { 
      key: "2",
      width: "100px"
    },
    { 
      key: "3",
      width: "100px"
    },
    { 
      key: "4",
      width: "200px"
    } 
  ]}
/>
```

## Practical Notes

- Use `ch` for columns with fixed or predictable text content to keep table sizing stable across resolutions.

---

<a name="rule-45"></a>

# Rule 45: Prohibit Direct node_modules Imports

## Rule

Importing files or modules directly from internal `node_modules` paths is prohibited. Every dependency must be imported through the package name defined in package.json.

## Why?
- Encapsulation & Path Stability: Package internals in `node_modules` may change between versions. Deep imports can break the project after an upgrade.
- Tree Shaking & Bundle Size: Standard package entry points allow bundlers to tree-shake correctly and remove unused code.
- Internal Encapsulation (Access Control): Organization packages such as `@brdp/ui` expose defined public APIs. Internal paths such as `/src/...` bypass that boundary and may expose unstable or private methods.

## Patterns

**✅ Correct:**

```tsx
import { FormField } from "@brdp/ui";
```

**❌ Incorrect:**

```tsx
import { FormField } from "node_modules/@brdp/ui/src/form/form-field";
```

---

<a name="rule-46"></a>

# Rule 46: Apply Early Return Pattern for UI States

## Rule

Components and pages must manage UI states with the Early Return pattern. States must be checked in this order:

1. Loading State
2. Error State
3. Success State or main content

Nested conditions are prohibited for these scenarios.

## Why?

- Improved Readability: Early returns separate exceptional paths at the start of the function and keep the main component logic clear and focused.
- Reduced Nesting: Removing nested conditions reduces cognitive complexity.
- Runtime Safety: Checking Loading and Error states before data access prevents errors such as `Cannot read properties of undefined` or `Cannot read properties of null`.
- Consistent UI Flow: A uniform state-management pattern makes page behavior predictable.

## Patterns

**✅ Correct:**

```tsx
const UserDetails = () => {
  const { data, isLoading, error } = useGetUser();

  if (isLoading) {
    return <Loading />;
  }

  if (error) {
    return <ErrorState />;
  }

  return (
    <UserProfile
      name={data.name}
      email={data.email}
    />
  );
}
```

**❌ Incorrect:**

```tsx
const UserDetails = () => {
  const { data, isLoading, error } = useGetUser();

  return (
    <>
      {isLoading ? (
        <Loading />
      ) : error ? (
        <ErrorState />
      ) : (
        <UserProfile
          name={data.name}
          email={data.email}
        />
      )}
    </>
  );
}
```

## Practical Notes
- The order must always be `Loading → Error → Success/Content` unless a business requirement mandates different behavior.
- For pages with multiple queries, aggregate critical states before applying Early Return.

---

<a name="rule-47"></a>

# Rule 47: Avoid Splitting Simple Actions into Separate Methods

## Rule

Components should not define separate functions such as `handleSubmit` or `handleReset` for simple actions. Define the action directly in the relevant property, such as `onSubmit` or `onReset`, as an inline arrow function. If a separate method is technically necessary, it must be optimized and memoized.

## Why?
- Reduced Jumping: Extracting small actions forces developers to switch repeatedly between JSX and function definitions. Defining them at the point of use makes the operation sequence easier to read.
- Boilerplate Reduction: Removing unnecessary variables keeps component scope smaller and reduces repetitive code.

## Patterns

**✅ Correct:**

```tsx
<FormGenerator
  onSubmit={(fields) => {
    setFormState(fields);
    mutate();
    resetPage();
  }}
  onReset={() => {
    reset();
    resetPage();
  }}
/>
```

**❌ Incorrect:**

```tsx
const handleSubmit = (fields) => {
  setFormState(fields);
  mutate();
  resetPage();
}

const handleReset = () => {
  reset();
  resetPage();
}

<FormGenerator onSubmit={handleSubmit} onReset={handleReset} />
```

## Practical Notes
- Complex Logic Exception: Extract an action only when its logic is highly complex or reused elsewhere in the component. In that case, memoize it with `useCallback`.
- Closure Clarity: Because these functions access component state, defining them inline avoids stale-closure errors caused by manually managed methods.

---

<a name="rule-48"></a>

# Rule 48: Use `hideAppLatestModal` as the Default Modal Close Strategy

## Rule

Use `hideAppLatestModal()` by default to close the latest active modal. In normal scenarios, creating a `modalId` and passing it between parent and child only to close the modal is prohibited.

Use `modalId` only when a specific modal must be controlled directly and it is not the latest open modal.

## Why?

- Reduced Coupling: `hideAppLatestModal` removes the modal's dependency on parent implementation details such as `id` management.
- Prop Simplification: Removing unnecessary props such as `modalId` simplifies component signatures.
- Consistency & Readability: Modal-closing code becomes uniform and immediately understandable. Developers can see `hideAppLatestModal()` and understand the behavior immediately.
- Mismatch Prevention: The modal relies on centralized management instead of a passed `prop`, reducing `id` mismatches.

## Patterns

**✅ Correct:**

```tsx
import { hideAppLatestModal } from "@/hooks/useAppModal";

const DeleteFeeItemModal = () => {
  return (
    <FormGenerator
      fields={[]}
      onReset={hideAppLatestModal}
      onSubmit={() => {
        mutate({});
        hideAppLatestModal();
      }}
    />
  );
};

```

```tsx
// Display the modal with `showAppModal` without injecting `modalId` into the child:
{
  action: (record) => {
    showAppModal({
      id: "delete-fee-item-modal",
      element: <DeleteFeeItemModal />,
    });
  },
}
```

**❌ Incorrect:**

```tsx
type DeleteFeeItemModalProps = {
  modalId: string;
};

const DeleteFeeItemModal = ({ modalId }: DeleteFeeItemModalProps) => {
  return (
    <FormGenerator
      fields={[]}
      onReset={() => hideAppModal(modalId)}
      onSubmit={() => {
        mutate({});
        hideAppModal(modalId);
      }}
    />
  );
};
```

```tsx
{
  action: (record) => {
    const modalId = "delete-fee-item-modal";

    showAppModal({
      id: modalId,
      element: <DeleteFeeItemModal modalId={modalId} />,
    });
  },
}
```

## Practical Notes

- Default Strategy: All simple use cases, including delete-confirmation modals, simple forms, and informational dialogs, must use `hideAppLatestModal`.
- Advanced Scenarios: modalId is allowed when closing a specific modal that is not the latest, or when managing multiple modals simultaneously, such as nested modals or a side-sheet plus modal. In that case:
  1. Store the `id` in a local variable in the layer that calls `showAppModal`.
  2. Pass the exact unchanged `id` to every layer that requires it.
  3. Do not recreate the `id` in lower child layers.

---

<a name="rule-49"></a>

# Rule 49: Do Not Use Nested `modals` Directory

## Rule

Nested `modals` directories are prohibited. Modal files must be placed directly in the directory for their business context or feature, and the file name must end with the explicit `-modal.tsx` suffix.

## Why?
- Feature-oriented Structure: Keeping modal files beside their page or feature organizes the project by business purpose rather than file type.
- Faster Navigation: Developers can find all feature elements at one level without opening extra directories.
- Naming Consistency: The `-modal.tsx` suffix immediately identifies the file's type and responsibility.
- Reduced Directory Noise: Removing unnecessary folders keeps the structure simpler and more predictable.

## Patterns

**✅ Correct:**

- `pages/[pageName]/add-event-modal.tsx`
- `pages/[pageName]/complete-endorsement-request-modal.tsx`
- `pages/[pageName]/add-discount-modal.tsx`

**❌ Incorrect:**

- `pages/[pageName]/modals/add-event.tsx`
- `pages/[pageName]/modals/complete-endorsement-request.tsx`
- `pages/[pageName]/modals/add-discount-modal.tsx`

---

<a name="rule-50"></a>

# Rule 50: Use `getErrorMessage` for API Errors

## Rule

API error messages must use `getErrorMessage`. This method must be available to `import` from:

```txt
apps/[appName]/src/utils/getErrorMessage.ts
```

If the file does not exist in the target app, it must be added in the same standard structure from an existing project that implements this pattern. Manual `error.message` fallbacks in components are prohibited.

## Why?
- Consistency of Error Handling: One extraction method makes error display uniform and predictable.
- Centralized Logic: Conversion of API error structures into displayable messages belongs in one central location, not repeated across pages and components.
- Maintainability: If backend error structures change, only `getErrorMessage` must be updated.
- Reduced Duplication: This pattern eliminates repeated expressions such as `error?.message || messages(...)`.
- Safer UI Behavior: The standard method reduces incomplete, raw, or UX-inconsistent messages.

## Patterns

**✅ Correct:**

```tsx
<ErrorAlert
  errorMessage={getErrorMessage(error)}
  errorList={error?.errorList}
/>
```

**❌ Incorrect:**

```tsx
<ErrorAlert
  errorMessage={error?.message || messages("brdpManagement.errorBadHappened")}
  errorList={error?.errorList}
/>
```

---

<a name="rule-51"></a>

# Rule 51: Standardize File Downloads with `DownloadModalElement`

## Rule

Every file-download operation must use the standard `DownloadModalElement` component from:

```tsx
apps/[appName]/src/components/download-modal-element.tsx
```

If this file does not exist in the project, add it from an existing project that follows the same standard. Independent, scattered download-modal implementations in pages or features are prohibited.

## Patterns

**✅ Correct:**

```tsx
{
  onClick: () => {
    showAppModal({
      id: "download-file",
      // ...
      element: (
        <DownloadModalElement
          action={async () => {
            try {
              const result = await downloadResultFile({
                // ... params
              });

              downloadBlobFile(result, "fileName.xls");
            } catch (error) {
              // 2. Standardized error parsing for Blob responses
              let parsedError = error;

              if (error instanceof Blob) {
                try {
                  const text = await error.text();
                  parsedError = JSON.parse(text);
                } catch {
                  parsedError = error;
                }
              }

              return Promise.reject(parsedError);
            }
          }}
        />
      ),
    });
  },
}
```

**❌ Incorrect:**

```tsx
{
  onClick: async () => {
    const result = await downloadResultFile({
      // ... params
    });

    downloadBlobFile(result, "fileName.xls");
  },
}
```

---

<a name="rule-52"></a>

# Rule 52: Respect Package Public API and Import Boundaries

## Rule

Imports from internal `package`s must use the official public API of that `package`. Imports from internal paths such as `src`, `build`, or `private` files are prohibited.

If a module, hook, utility, or component will be used by multiple `app`s or features, it must first be officially added to the public API as a `package export`, then loaded through the standard `import` path.

## Why?
- Stable Contract: A public API is the official stable contract of a `package`. Internal paths may change during refactoring, restructuring, or build changes and break consumers.
- Reduced Coupling: Direct imports from `private` files tightly couple consumers to the implementation details of a `package`.
- Safer Refactoring: Public-API-only consumption allows the team to restructure a `package` internally without breaking dependent apps.
- Build Compatibility: Internal paths such as `src` or `build` may behave inconsistently across development, CI, and production.
- Cleaner Architecture: This pattern preserves package responsibility boundaries and prevents implementation details from leaking.

## Patterns

**✅ Correct:**

```tsx
import { Button } from "@brdp/ui";
import { GenerativeTable } from "@brdp/ui/generative-table";
import { getFormatMessage } from "@brdp/engine";
```

**❌ Incorrect:**

```tsx
import { Button } from "@brdp/ui/src/button";
import { getFormatMessage } from "@brdp/engine/src/i18n/i18n-hook";
import { something } from "@brdp/utils/build/index";
```

## Practical Notes
- If the required `export` does not exist, add the capability to the official public API of the `package` first.
- Before adding an `export`, verify that the API is genuinely reusable, public, and stable.
- Public exports must not leak details from a specific business context into a `shared` `package`.
- Imports from `src`, `build`, temporary files, or internal implementation paths are prohibited in all `app`s and features.
- When choosing between two `import` paths, use the one defined as the official reliable entry point of the `package`.

---

<a name="rule-53"></a>

# Rule 53: Default Fallback Icon for Missing Designs

## Rule

If no dedicated icon has been defined in the UI/UX design for an action, page, menu item, or business flow, the following icon must be used as the standard temporary fallback:

```tsx
<IconsList.DocumentTopFoldIcon />
```

Using arbitrary, random, or subjective temporary icons is prohibited.

## Why?
- A shared icon prevents visual inconsistency in areas without final designs.
- It prevents subjective selection of unrelated icons.
- Centralizing temporary icons on `DocumentTopFoldIcon` makes future search and replacement fast and reliable.

## Patterns

**✅ Correct:**

```tsx
showAppModal({
  id: "view-document",
  icon: <IconsList.DocumentTopFoldIcon />,
  title: messages("ebill.viewDocument"),
  element: <ViewDocumentModal />,
});
```

**❌ Incorrect:**

```tsx
showAppModal({
  id: "view-document",
  icon: <IconsList.RandomIcon />,
  title: messages("ebill.viewDocument"),
  element: <ViewDocumentModal />,
});
```

## Practical Notes
- This icon is only a temporary development solution. Replace it as soon as the final dedicated icon is available.
- Do not use alternate names or paths for this behavior; the component specified in this rule is the single project-wide reference.

---

<a name="rule-54"></a>

# Rule 54: No Unused Imports

## Rule

Package, module, default, namespace, and named imports may remain in a file only when directly used by that file.

Unused imports, including imports left after refactoring or removing component code, are prohibited.

## Why?

- Dependency Clarity: Unused code obscures a file's actual dependencies during maintenance and refactoring.
- Reducing Side Effects: Some imports execute global side effects when loaded and may cause unexpected behavior when unnecessary.
- Optimizing Bundle Size: Even with tree shaking, unused imports can interfere with bundle optimization.
- Developer Experience (DX): Removing them improves review and navigation speed.

## Patterns

**✅ Correct:**

```tsx
import { Button } from "@brdp/ui";

export function SubmitButton() {
  return <Button label="..." />;
}
```

**❌ Incorrect:**

```tsx
// In this example, `React` and `Input` are not used.

import React from "react";
import { Button, Input } from "@brdp/ui";

export function SubmitButton() {
  return <Button label="..." />;
}
```

## Practical Notes
- Remove related imports immediately when code is deleted or moved.
- Before commit, use lint and TypeScript to find and resolve `unused import` warnings.
- A side-effect-only import is allowed only when module execution is genuinely required and its purpose is clear from the path or file context.

---

<a name="rule-55"></a>

# Rule 55: Contextual Modal Title Specifications

## Rule

Every modal title must include a specific, identifiable, relevant attribute of the entity so the user can determine the exact subject without ambiguity. Generic or vague titles are prohibited.

## Why?

Including an identifier, title, case number, bank name, or other distinguishing attribute reduces ambiguity, improves UX, prevents operational errors, and increases accuracy in banking and organizational processes. Generic titles without identifiers increase user-error risk when viewing, editing, or reviewing information.

## Patterns

**✅ Correct:**

```txt
ویرایش پروفایل محدودیت خدمات پل با شرح ...
مشاهده اطلاعات تسویه دو جانبه بانک ...
مشاهده اطلاعات بانک ...
ویرایش جزییات برات با شماره پرونده ...
```

**❌ Incorrect:**

```txt
ویرایش اطلاعات
مشاهده جزئیات
ویرایش آیتم
```

## Practical Notes

- Avoid generic, repetitive, context-free titles.
- In addition to the action type, such as «مشاهده» (view) or «ویرایش» (edit), the modal title must identify the action's exact subject.
- Prefer a unique identifying field, such as national ID, transaction number, case number, or unique entity name, at the end of the modal title.
- Modal titles must follow this fixed pattern: \[action/operation\] + \[entity type\] + \[connector/marker\] + \[unique attribute or entity name\].

---

<a name="rule-56"></a>

# Rule 56: Layered Type Ownership and Export Boundaries

## Rule

Shared types, interfaces, and models must be defined and exported from the nearest upstream layer that owns the domain.
Downstream components such as `add`, `edit`, and `delete` modals must be consumers only and must not export new types or contracts to upstream layers. Consumers must not export core business types upward.

## Why?

This structure prevents duplicate definitions, keeps ownership explicit, and makes the dependency graph predictable and maintainable.
Centralizing type definitions in the upstream layer also prevents `circular dependency` relationships between pages, modals, and consumer layers.

Exporting a type from a downstream layer creates unnecessary coupling and makes domain changes scattered, expensive, and error-prone.

## Patterns

**✅ Correct:**

- If the main `A` page receives a list of `AItem` values, `AItem` must be defined and exported from the `A page` or a higher domain-owning layer, and the `add` and `edit` modals must import that type.
- If several modals use one shared data contract, define it once in the upstream layer.

**❌ Incorrect:**

- Define separate `AItemType`, `AItemAddType`, and `AItemEditType` values in each modal when they represent one contract.
- Export a type from an `add` or `edit` modal as the primary source for upstream pages.

## Practical Notes

- Governing principle: **shared in parent, consumed in child**.
- If two modals share a type, move it to the common upstream layer; neither modal should import it from the other.
- A type repeated across several leaf components is probably defined at the wrong layer.
- If domain ownership is unclear, define the type in the nearest page or feature root, not in a modal.
- This rule also applies to feature-specific hooks, constants, and utility functions.

---

<a name="rule-57"></a>

# Rule 57: Keep Pace with Shared Package APIs

## Rule

For every new feature or refactor, developers must review the current APIs of `@brdp/engine`, `@brdp/ui`, and `@brdp/utils` and align their code with them. Deprecated or redundant props, options, and patterns must not be used merely because they exist in legacy code.

## Why?

Shared packages are continuously developed by the infrastructure team. Using outdated APIs duplicates configuration, increases the maintenance burden, and creates inconsistencies across features.

## Patterns

**✅ Correct:**

```tsx
<FormGenerator fields={[]} onReset={hideAppLatestModal} />
```

**❌ Incorrect:**

```tsx
<FormGenerator reset fields={[]} onReset={hideAppLatestModal} />
```

## Practical Notes

- Before copying legacy patterns, review the package's current public API.
- Do not specify a prop with a default value, such as `size: "default"`, unless it is required for readability or an explicit override.

---

<a name="rule-58"></a>

# Rule 58: Declare Expressions Only When They Clarify

## Rule

Expressions must be written at the point of use unless naming a variable meaningfully clarifies the intent, business concept, or reuse. Creating a variable solely to shorten a simple expression is not permitted.

## Why?

Unnecessary variables create mental distance between a value and where it is used, and clutter the component scope. Meaningful names for business conditions or repeated expressions, however, improve readability.

## Patterns

**✅ Correct:**

```tsx
disabled={!data?.resultData?.items?.length}

const isPendingOrganizationDebit = requestState === pendingRequestState;
```

**❌ Incorrect:**

```tsx
const hasItems = !data?.resultData?.items?.length;

disabled={hasItems}
```

## Practical Notes

- Prefer an inline expression when it is short and used only once.
- Define a precise name for a business condition, a complex expression, or a value used multiple times.
- This rule does not replace Rule 47; Rule 47 concerns extracting simple methods, while this rule concerns variables and expressions.

---

<a name="rule-59"></a>

# Rule 59: Local Type Ownership and Controlled Exports

## Rule

Each type must be defined in the primary file that uses and owns it. If another file needs that type, it must be exported from the same file. Creating a `*-types.ts` file solely to separate types that have no independent, reusable ownership is not permitted.

A response model must contain only the fields its consumers use, unless the complete API contract is owned by a dedicated, genuinely reusable layer.

## Why?

This approach keeps type usage and ownership together, simplifies discovery, and prevents the creation of files that serve only as intermediaries. Minimal models also make server-side changes easier to review and safer to consume.

## Patterns

**✅ Correct:**

```tsx
export type OrganizationDebitSearchParams = {
  pageNumber: number;
  pageSize: number;
};

Services.OrganizationDebits.GET(searchParams);
```

**❌ Incorrect:**

```tsx
// organization-debits.types.ts
export type OrganizationDebitSearchParams = { /* used only by the page */ };
```

## Practical Notes

- Local form types consumed by only one modal must remain in that modal.
- Page types required by a modal or service must be exported from the page.

---

<a name="rule-60"></a>

# Rule 60: Hook Generic Contract Alignment

## Rule

The generic types of HTTP hooks must match the contract of the corresponding hook exactly. In `useGet<Response>`,
`Response` is the type of the endpoint's `resultData`, not the API response envelope. In `usePost` and `usePut`, the
generic order is `<Response, RequestBody>`, and the submitted payload must be constructed explicitly from form values.

## Why?

Using envelope or pagination types instead of the actual payload causes `resultData` to be wrapped twice or typed
incorrectly. Reversing mutation generics also causes TypeScript to interpret the response as the request body, resulting
in misleading errors in the modal or `mutate`.

## Patterns

**✅ Correct:**

```tsx
const { data } = useGet<FeeProfileType>([GET_FEE_PROFILE_BY_ID_KEY, profileId], url, { raw: true });
const { mutate } = usePut<unknown, FeeProfileUpdatePayload>(url, { raw: true });

mutate({ id: profileId, name: formValues.name, enabled: formValues.enabled });
```

**❌ Incorrect:**

```tsx
const { data } = useGet<IApiResultData<FeeProfileType>>(["profile"], url);
const { mutate } = usePut<FeeProfileUpdatePayload, FeeProfileFormValues>(url);
```

## Practical Notes

- Before selecting generics, review the hook signature in `packages/engine`.
- Keep form and request payload types separate; do not send raw form values directly to the API.
- For single-record endpoints, the query key must include the record identifier.

---

<a name="rule-61"></a>

# Rule 61: Safe Query Parameter Construction

## Rule

Input values for endpoints with a query string must be constructed exclusively through `objectToQueryString`.
Inserting runtime values directly into a URL with a template literal is not permitted.

## Why?

This pattern correctly encodes values such as card PANs, identifiers, and search text, and keeps service contracts
consistent and reviewable.

## Patterns

**✅ Correct:**

```tsx
DETAILS: (cardPAN) => `/${General.BASE}/details?${objectToQueryString({ cardPAN })}`
```

**❌ Incorrect:**

```tsx
DETAILS: (cardPAN) => `/${General.BASE}/details?cardPAN=${cardPAN}`
```

## Practical Notes

- URLs with parameters must be constructed in `services/url.ts` using the standard helper.
- Remove optional parameters with `removeEmptyValues` before constructing the URL if the endpoint
  assigns a different meaning to an empty value.

---

<a name="rule-62"></a>

# Rule 62: Conditional Refetch for Repeated Searches

## Rule

On a paginated Search Form + Table page using `useGet`, submission must rely on query-key changes
for normal fetching. The query's `mutate` operation must be called only when the submitted filters
are deeply equal to the active filters and the table is already on its first page.

## Why?

React Query hashes query keys structurally. Replacing search state with a new object containing the
same values does not change the query key, and resetting pagination while already on the first page
does not change pagination state. Without an explicit refetch, repeating that Search makes no
request.

Calling `mutate` on every submission is not the solution. The call uses the query from the current
render, before submitted-filter and pagination state updates take effect. It can request the old
filters or old page, followed by the automatic request for the new query key.

## Patterns

**✅ Correct:**

```tsx
const [submittedSearch, setSubmittedSearch] = useState<SearchParams>();
const { pageIndex, resetPage } = useTablePagination();
const { mutate: refetchSearch } = useGet(
  ["business-search", submittedSearch, pageIndex],
  Services.Business.SEARCH(...),
  { enable: submittedSearch !== undefined },
);

<FormGenerator
  onSubmit={(values) => {
    const nextSubmittedSearch = buildSearchParams(values);
    const isRepeatedFirstPageSearch =
      submittedSearch !== undefined &&
      pageIndex === 0 &&
      deepEqualObjects(submittedSearch, nextSubmittedSearch);

    setSubmittedSearch(nextSubmittedSearch);
    resetPage();

    if (isRepeatedFirstPageSearch) refetchSearch();
  }}
/>
```

**❌ Incorrect:**

```tsx
<FormGenerator
  onSubmit={(values) => {
    setSubmittedSearch(buildSearchParams(values));
    resetPage();
    mutate();
  }}
/>
```

## Practical Notes

- Construct the next submitted-search snapshot before updating state.
- Determine whether the search is repeated using deep equality, not object identity.
- A changed filter or page value changes the query key and fetches automatically; do not also
  refetch it manually.
- Rename the returned `mutate` function to `refetchSearch` at the use site because `useGet` exposes
  it as an alias for refetching.

---
