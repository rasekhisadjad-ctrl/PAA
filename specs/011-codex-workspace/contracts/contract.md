# HTTP and tool contracts — audited 2026-11-19

`openapi.json` enumerates every registered /api/assistant route and PAA-owned input. There is no /actions endpoint. Application operations are `paa_action` dynamic tool dispatch, limited by source/assistant_contracts.go and existing handlers.

## Concrete PAA responses
status={platform,runtimeAvailable,install,runtimeStarted,hosted}; preferences GET={model?,effort?,tier?}, PUT={saved}; resources=[{kind,id,title,teamId,status?}]; conversation create/PATCH=Conversation; get={conversation,active}; list=Conversation metadata array; events={events,active,text?,seq?,turn?}; send={accepted,...} or duplicate={accepted,duplicate}; stop forwards interrupt result or {stopped:true}; apply analysis={runId,revision,updated:true}; action proposals return authorized existing route response; approval={answered:true}; connections POST={configured,name}; DELETE={disabled}; models={data:[runtime model objects]}.

Conversation includes id,owner,mode,team,title,thread,messages,proposals,resources,updated,archived,status. Proposal detail materializes owner-scoped snapshot; list does not include full model. The runtime's account/login, sandbox/readiness and MCP OAuth/status JSON remain versioned by the actual deployed runtime, not guessed fixed application schemas.

## Preconditions and bounds
All routes authenticate and bind current workspace. Conversation reads/edits also match owner/mode/team. Resource and internal action authorization is server-side. A conversation is limited to 500 messages; send text <=40000 bytes; 12 resources; clientId <=80 bytes. One active per user, two conversation turns globally, bounded 600 events /4MiB. Model/effort/tier validated from runtime metadata. Requests use decoded JSON and ordinary 400/409/422/503 errors; stale apply is currently 422 via assistantResult, not a fabricated 409 contract. Secrets use encrypted per-user storage and are writeOnly inputs.

## Dynamic tools
See tool-inventory.json exported from assistantCapabilities and tool definitions in assistant_tools.go. No arbitrary RPC passthrough. paa_sql uses read-only scoped report mirror and SQLite progress/output budgets; paa_propose_edit produces versioned proposal; paa_action delegates allowlisted authenticated existing API. All writes require proposal application/approval. Application handler permission checks remain authoritative.

## Acceptance boundaries
OpenAPI validates route and request inventory. Protocol subprocess tests cover turn/tool wiring, not live OAuth/inference/native sandbox. No paging claim is made for resource discovery when implementation returns a bounded list. UI escaping/keyboard checks require browser evidence in addition to Go checks.


## Release 1.10.16 / feature 013
Gallery routes are defined in assistant_plugins.go and use typed native runtime catalogs, install/read/uninstall and actual app/MCP access state. The old manual form is removed; existing custom MCP configuration is preserved in runtime. Connect remains POST. Login status includes loginPending/loginError derived from native completion notifications even without active conversation. Installer includes total and phase; account/provider credential entry remains on provider pages. Plugin revision changes refresh the next runtime thread while preserving conversation history. Native configuration mutations reserve the user slot to prevent a turn starting concurrently.
