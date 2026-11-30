# MCP-standards compliance review — working tree (post W4–W7 re-check)

> Re-check of the complete working tree vs `research/mcp-standards-2026/REPORT.md` (§1.2 contract, §1.3 vendor patterns, §2 gap table). Scope: prior FIX NOW items verification + everything landed since (W4 audit fixes, W5 core 32→49, W6/W7 discovery/compat, docs). Verification run at snapshot: `gofmt -l` clean, `go vet ./...` clean, `go test ./...` all green, `make lint` → golangci-lint 0 issues (govulncheck binary absent in this env — not a code issue).

## 1. Checklist (20 rows)

| # | Standard (report ref) | Status | Evidence file:line | Note |
|---|---|---|---|---|
| 1 | tools/list: name charset/length + valid inputSchema object (§1.2 [4][8]) | OK | internal/mcp/tools.go (278 tools) | No new tool names; new params (`field_values`, blog fields, aliases) are valid JSON Schema properties |
| 2 | Dynamic per-session schema: shape stable, copies race-safe (§2 nil-RO row, [45]) | OK | internal/mcp/field_schemas.go:49-82 | Re-verified after latest edits: only `description` varies per shop; output slice copied (58-59) and both maps copied before write (69-79); field_schemas_test.go asserts shared maps unmutated |
| 3 | Annotations explicit on changed tools: readOnly/destructive/idempotent/openWorld (§1.2 [6], Sentry [13]) | Partial → FIX NOW #2 | internal/mcp/tools.go:199-201, 333-335, 475-477, 523-525, 576-578, 1281-1283 | readOnly/destructive/openWorld explicit and correct on **all** changed tools (dangerous destructive default is overridden everywhere touched); `create_blog_post` idempotent now explicit (prior FIX #3 verified, tools.go:1216). Gap: 6 changed `create_*` lack explicit `idempotentHint(false)` — default is correct, completeness only |
| 4 | Descriptions 3–4 sentences what/when-not/params/caveats (Anthropic [21][25]) | DEFER | internal/mcp/tools.go (tool-level 1 sentence) | Param descriptions carry caveats well («удаление API не поддерживает» tools.go:1210). Full pass remains planned E/D2. Return-shape wording tracked as FIX NOW #3 |
| 5 | EN in schema + RU in UI/title (§2 i18n [34], D5) | OK | internal/mcp/tools.go, server.go:112-116 | House pattern kept on new text (tool desc EN, `WithToolTitle` RU, params RU). Minor: search hint mixes RU+EN («Найдено %d из %d. Call the tool…», discovery.go:377-383) — cosmetic |
| 6 | structuredContent + text back-compat (§1.2 [5][27]) | OK | internal/mcp/handlers.go:55-59, 642-652 | `toolResult` dual form unchanged by diff; `wrapArgsAudit` regenerates text from the same payload + ⚠-warning, so text/structured stay consistent; MutationResult envelope unchanged |
| 7 | outputSchema on mutations, server MUST conform (§1.2 [5]) | OK | internal/mcp/output_schemas.go (untouched) | Auto-assignment in `addTool` unchanged; `mutation_result_test.go` green — outputSchema is **unchanged** by this diff |
| 8 | Tool-level errors → `isError` results, recoverable (§1.2 [7][10]) | OK | internal/mcp/handlers.go:93-108; discovery.go:153-172 | `toolError` everywhere; new `hiddenToolError` returns `isError` tool results with actionable text («вызовите через call_insales_tool») — friendlier than JSON-RPC not-found and contract-conformant; nested dispatch enforces RO/delete-deny/policy/caps (discovery.go:395-470) |
| 9 | `InitializeResult.instructions` guidance (§1.2 [16]) | OK + caveat | internal/mcp/server.go:102-155 | W6/W7 banner matches guidance: catalog version/date, «Показано X из N», orientation protocol («Невозможно» — только после ошибки API…), «сверьте с датой своих скриптов»; total 2434 bytes — reasonable. Caveat: identity-block test (storeinfo_test.go:67) green but tight — `Connection:` starts at byte ~499–502 of the 512 limit (banner is 502 bytes in prod numbers) |
| 10 | Tool budget 20–50 visible (Anthropic 30–50 cliff [20], Sentry ~25 [12]) | OK (tradeoff) | internal/mcp/discovery.go:20-70; server_test.go:151-156 | W5 core 32→49 — at the **top edge** of the 30–50 cliff; test enforces 20–50. Acceptable with meta-tools escape + `MCP_TOOLS_MODE=all`; if selection quality degrades trim toward ~35–40 (products/blog are the right families to keep) |
| 11 | Catalog meta-tools for long tail (Sentry [13]) | OK | internal/mcp/discovery.go:210-236, 392-500 | `search_insales_tools`/`call_insales_tool` + `retiredTools` intercept; search now returns «M of N» + catalog_total; call-time admission (passesToolFilters len==1, discovery.go:120-124) hands off to `visibilityGuard` (tools.go:91-107) for friendly visibility errors |
| 12 | PDN: personal data in args not stored (§2 audit row) | OK | internal/mcp/audit.go (untouched) | `hashArgs` only; unchanged by diff |
| 13 | Multi-tenant per-shop schema: legal, flag client caching (§1.2 [4]) | OK + caveat | field_schemas.go:49-82; middleware.go:232-261 | Snapshot now flows via `SettingsSnapshotJSONKey` (middleware.go) — shape-stable + race-safe confirmed. Same caveat as before: caching clients show stale handles until reconnect; write path resolves handles live (service/field_values.go:36-81, unknown handle → error listing available handles) |
| 14 | No silent arg loss on write paths (house audit class ii) | **FIXED** (prior #1 verified) | internal/integration/insales/client_impl.go:631-647 | `CreateClient` now sends `fields_values_attributes` + `subscribe`/`client_group_id`/`type`/`ip_addr`/`skip_send_mail`; service sets attrs (service.go:220-232). Collection create passes `field_values_attributes` (client_impl.go:779-789); `create_order` applies them via follow-up PUT (InSales POST /orders.json ignores them — service.go CreateOrder). Category `field_values` removed from schemas instead of silent loss (InSales categories store no custom fields) |
| 15 | Project rule: `make lint` / gofmt green (.project_rules.md) | **FIXED** (prior #2 verified) | tree-wide | `gofmt -l` clean (middleware.go + blog_payload_test.go formatted); `go vet` + `go test ./...` green; golangci-lint 0 issues |
| 16 | Descriptions must not promise unimplemented surfaces (Anthropic caveats [25]) | Partial → FIX NOW #1, #3 | internal/mcp/tools.go:671-672 | Prior #4 verified: `withFieldValues` now points to the param description + «Проверить соединение» (tools.go:74-78) — no store_info promise. **New**: `update_webhook` claims «алиас event»/«алиас format» but those params are absent from its schema — the whitelist (tools.go:20-22,124) strips them before `renameArgs` (client_impl.go:971), so old names do **not** work; contradicts catalog_changes (server.go:49) and CHANGELOG «оба имени работают». Prior #5 (`update_blog_post` return shape) still open |
| 17 | No 1:1 API-wrapping sprawl (Anthropic [29], §3 resolution) | OK | discovery.go:20-70; tools.go:74-78 | W5 adds coverage behind core filter + meta-tools («coverage behind discovery» resolution); `field_values` consolidation kept (9 tools, one param; categories dropped — unsupported by InSales) |
| 18 | Blog payload mapping correctness (audit W3) | **FIXED**/verified | client_impl.go:1514-1533 | `BuildBlogArticle`: body_html→content, image_url→image_attributes{src}, image_data+image_filename→image_attributes{attachment,filename} (v0.14), routing ids stripped; **без дефолтов**: `published_at`/`author` обязательны (v0.14, InSales 422 без них); `withBlogID` fixes BlogID. Covered: TestChainUpdateBlogPost_PayloadMapping, blog_payload_test.go, live e2e 2026-11-12 |
| 19 | Deprecation/compat: retiredTools, ignored_keys warning, aliases (GitHub [31][36], SEP-2596 [39]) | LANDED, gap | discovery.go:86-94, 398-400; handlers.go:642-647; client_impl.go:396-413 | Matches vendor patterns: `retiredTools` explains replacements instead of «unknown tool» (Notion-style guidance); ⚠-warning on `ignored_keys` = schema-stale signal; `renameArgs` = GitHub-style old-name aliases. Gap: dead `event`/`format` aliases (row 16). Removing genuinely dead endpoints (meta_fields, currencies) without 12-month grace is justified — they never worked (HTML responses) |
| 20 | Routing-id leaks into bodies (audit class iii) | **FIXED** (tracked sites) | handlers.go:2459-2465 (`argsWithout`), 2244 (`genericUpdateGetHandler`), client_impl.go:1514-1533 | ~17 update handlers strip their ids via `argsWithout`; generic path deletes `param`; blog via `BuildBlogArticle`; menu_item deletes `menu_id` (handlers.go:2672-2674). Residual create paths either strip explicitly or use fixed client whitelists — spot-checked clean |

## 2. FIX NOW (real remaining)

**Статус: все три пункта закрыты до мержа (2026-11-10)** — `event`/`format` добавлены в схему `update_webhook` как legacy-алиасы; явные `WithIdempotentHintAnnotation(false)` проставлены на всех `create_*`; описание `update_blog_post` приведено к `MutationResult`. Тексты пунктов ниже сохранены как запись ревью.

1. **`update_webhook` alias params missing → old names silently dropped despite promises** — `internal/mcp/tools.go:666-678`. Descriptions say «алиас event»/«алиас format» and catalog_changes/CHANGELOG claim «старые имена работают», but `event`/`format` are not in the schema, so `wrapArgsAudit` strips them (handlers.go:607-623) before `renameArgs` (client_impl.go:971) ever runs. Exact fix (mirror the `keywords` precedent of `update_seo`, tools.go:248-249): add to `update_webhook`:
   ```go
   mcp.WithString("event", mcp.Description("Устаревший алиас topic (legacy)")),
   mcp.WithString("format", mcp.Description("Устаревший алиас format_type (legacy)")),
   ```
   Alternatively drop the «алиас» claims from tools.go:671-672 and fix the catalog_changes line (server.go:49) + CHANGELOG wording — but then old scripts hit the ⚠-warning by design, which should be stated.
2. **Explicit `idempotentHint(false)` on 6 changed `create_*`** — `internal/mcp/tools.go:199-201` (create_product), `333-335` (create_order), `475-477` (create_client), `523-525` (create_category), `576-578` (create_collection), `1281-1283` (create_discount_code). Add `mcp.WithIdempotentHintAnnotation(false)` to each block (same as create_blog_post:1216, create_webhook:661, create_property_value:972). Default is already correct — this is Sentry-style completeness (all four hints explicit), the same class as prior FIX #3. Mechanical.
3. **`update_blog_post` description return-shape mismatch** (prior minor #5, still open) — `internal/mcp/tools.go:1222`: says «Returns the updated object as JSON» but returns the MutationResult envelope `{ok, action, changed_fields:{old,new}, data}` (handlers.go:247-283). Exact fix: align with `update_product` (tools.go:206): `… Returns {ok, action, changed_fields:{old,new}, data}.` Note: the same stale wording sits on ~25 other `update_*` tools (pre-existing) — fix blog now (it changed in this diff), sweep the rest in the descriptions pass.

## 2a. 0.16.0 — token-cost pass (post-audit)

Applied from the external audit (`audit-mcp-is`, findings F1–F13):

| Area | Change | Evidence |
|---|---|---|
| Token/result | `formatResult` → `json.Marshal` (compact JSON text instead of pretty duplicate of `structuredContent`) | internal/mcp/handlers.go |
| Token/list | `list_products` / `list_pages` / `list_blog_posts` default to summary (`summary: true`); full object via `include_full` / `include_content` / `include_body`; `list_products` keeps `variants` (still required by `outputSchema`) | internal/mcp/handlers.go, output_schemas.go, tools.go |
| Correctness | `list_blog_posts` description no longer promises `page`/`per_page` it never had; envelope `{items,total,summary}` | internal/mcp/tools.go |
| Token/discovery | `search_insales_tools.limit` (default 20, max 100), `total` = matches before truncation | internal/mcp/discovery.go |
| Token/identity | `store_info` compact by default; `capabilities`/`domain_index`/`catalog_changes`/`direct_rest` behind `include_details=true` (drift-guard text updated in instructions and `wrapArgsAudit`) | internal/mcp/discovery.go, server.go, handlers.go |
| Standards/auth | 401 carries `WWW-Authenticate: Bearer` + `Content-Type: application/json`; 403 JSON without challenge | internal/auth/middleware.go |

Measured on the live shop: `list_blog_posts` 116 744 → 5 025 B, `list_pages` 71 386 → 2 081 B, `store_info` 6 972 → 817 B.

Still open (separate roadmap): protocol 2026-07-28, OAuth 2.1, `list_blog_posts` pagination (needs confirmation that `articles.json` honours `page`/`per_page`).

## 2b. 0.16.2 — recheck follow-up (F2/F1/F4/F5/F8)

Applied from the DSH recheck (`09-recheck-0.16.1.md`):

| Area | Change | Evidence |
|---|---|---|
| F2 duplication | `toolResult` no longer copies large list payloads into `TextContent`: payloads > 1500 B with an `items` array get a short preview (`N items (total=M): first ids/titles`); objects/mutations/`get_*` stay full JSON. `wrapArgsAudit` uses the same helper. | internal/mcp/handlers.go (`textFallbackThreshold`, `listPreview`) |
| F1 pagination | `list_blog_posts` gains `page`/`per_page`, sliced server-side (InSales does not document pagination on `articles.json`); `total` = posts in the blog; envelope `{items,total,page,per_page,summary}` | internal/mcp/handlers.go, tools.go, output_schemas.go |
| F4 per_page | `list_products` default `per_page` 25 → 10 (schema + `pageArgsDefault`); bulk exports go through `export_products` | internal/mcp/tools.go, handlers.go |
| F5 core cost | Shared `MutationResult`/created-object output schemas stripped of redundant descriptions and `CollectionProductsOut` lost its unused `items/total/page/per_page`; descriptions of the changed tools trimmed. Core `tools/list` 69 691 B (0.16.1) → **61 089 B**; 0.15.2 baseline was 68 187 B. Guarded by `TestCoreSurfaceTokenBudget` (64 000 B / instructions 1 600 B). | internal/mcp/output_schemas.go, tools.go, budget_test.go |
| F8 outputSchema | `list_blog_posts` and `list_pages` now declare output schemas (typed `BlogPostsPage` / `PagesPage`): core coverage 25/49 → **26/49**. Not extended further on purpose: every added schema costs tokens in every prompt (see F5) | internal/mcp/tools.go |

Still open by design: F10 (protocol 2026-07-28 / OAuth), F13 (cursor pagination — irrelevant at 49 tools), F14 (admin SmartCaptcha, outside the MCP server).

## 2c. 0.17.0 — protocol 2026-07-28, RFC 9728, cursor pagination, descriptions

| Area | Change | Evidence |
|---|---|---|
| F10 protocol | mcp-go v0.56 → **v1.7.0**: modern protocol **2026-07-28** is served via stateless `server/discover` (`MCP-Protocol-Version` + `Mcp-Method` + `_meta`), legacy `initialize` caps at 2025-11-25 for old clients; supported versions advertised through `server.WithSupportedProtocolVersions` | go.mod, internal/mcp/server.go (`ServeHTTP`), `TestE2E_ServerDiscoverStateless` |
| F10 OAuth | RFC 9728 **protected resource metadata** served at `/.well-known/oauth-protected-resource` (+ `/mcp` variant); 401 challenge carries `resource_metadata="…"`. No Authorization Server by design (private hosting, API-key auth) | internal/mcp/resource_metadata.go, internal/auth/middleware.go, cmd/server/main.go |
| F13 pagination | `server.WithPaginationLimit(100)` — cursor pagination for `tools/list`; no effect on core (49), applies to `MCP_TOOLS_MODE=all` (282) | internal/mcp/server.go |
| F8 outputSchema | Added for `list_variants`, `list_blogs` (typed) and `list_categories`, `list_collections`, `list_images`, `list_product_fields` (shared object-items envelope): core **32/49** | internal/mcp/output_schemas.go, tools.go |
| F11 descriptions | The 12 core tools that shared the template «List … from the InSales shop … Use page/per_page» were rewritten honestly — 7 of them promised pagination they do not have (`list_variants`, `list_images`, `list_blogs`, `list_product_fields`, `list_delivery_variants`, `list_payment_gateways`, `get_orders_count`); `get_orders_count`/`get_products_count` now say they return `{count}`. Core `tools/list` 61 093 B (0.16.2 — 61 089 B) despite six new schemas | internal/mcp/tools.go, `TestCoreSurfaceTokenBudget` |

Remaining by design: OAuth Authorization Server (consent UI, client registration), and output schemas for tools whose payload is an untyped map (`get_seo`, `get_orders_count`, exports).

## 3. DEFER

- **`hiddenToolError` "not_core" counts use `context.Background()`** (discovery.go:164-166) — «показано X из N» ignores session RO/caps, so numbers can overstate what tools/list shows; thread `ctx` through when convenient. Error stays actionable either way.
- **512-byte identity margin** — banner (≈477 bytes with prod counters после 0.16.0) pushes `Connection:` close to the 512 limit (storeinfo_test.go:67). Test green, but any banner growth breaks it; consider banner after the identity header or a slightly relaxed budget.
- **Read tools omit explicit `destructiveHint`** (default true — contradicts their readOnly nature) — pre-existing, untouched by this diff; harmless for clients that key off `readOnlyHint`, misleading for clients that filter on destructive. Sweep with the descriptions pass (Sentry compile-time style).
- **`call_insales_tool` hidden in read-only sessions** (it is `readOnlyHint=false`) — long-tail *reads* are unreachable via the meta-tool in RO mode; pre-existing design, consider a read-only dispatch path later.
- ~~**Protocol 2026-07-28 migration**~~ — сделано в 0.17.0 (mcp-go v1.7.0, `server/discover`, stateless); legacy `initialize` сохранён для старых клиентов. ~~**RFC 9728**~~ — сделано в 0.17.0 (protected-resource metadata + `resource_metadata` в 401). **OAuth 2.1 Authorization Server** (consent-экран, регистрация клиентов) — по-прежнему отдельный продукт; API-key + per-shop DB creds остаются допустимыми для private hosting.
- ~~**Пагинация `list_blog_posts`**~~ — сделана в 0.16.2 (нарезка локальная); ~~**курсорная пагинация `tools/list`**~~ — включена в 0.17.0 (`WithPaginationLimit(100)`).
- **Opaque cursors for data lists** — page/per_page house envelope остаётся для пагинации данных [48]; курсоры используются только на уровне протокола (`tools/list`).
- **Full descriptions pass & EN/RU decision** — planned E/D2 + D5; param-level caveats in this diff are good.
- **Verb-family rename of tool names** — breaking without aliases; arg-level `renameArgs` + `retiredTools` are the right first steps.

## 4. Verdict

The working tree is standards-compliant where the MCP contract matters. All four prior FIX NOW items are genuinely fixed: `CreateClient` sends `fields_values_attributes` (plus previously dropped fields), gofmt is clean (lint/tests green), `create_blog_post` carries all four explicit annotations, and `withFieldValues` no longer overpromises. W4–W7 land in line with REPORT vendor patterns: routing ids stripped (class iii fixed at tracked sites), rename aliases mirror GitHub deprecation practice, core 49 sits at the top edge of the 30–50 cliff with meta-tools escape, the instructions banner matches InitializeResult guidance, per-shop `field_values` schemas stay shape-stable and race-safe, and `retiredTools`/`ignored_keys` warnings follow GitHub/Notion deprecation patterns. All three FIX NOW items of this review are closed: `event`/`format` legacy aliases added to the `update_webhook` schema, explicit `idempotentHint(false)` set on every `create_*`, and `update_blog_post` return-shape description aligned to `MutationResult`. Safe to merge.

**Skipped/not checked:** live InSales validation of the new webhook/blog payloads and `fields_values_attributes` on create_client (docs-based); RFC3339 `published_at` format acceptance on InSales side; govulncheck (binary absent); web/ and packaging/ trees (not touched by this diff).
