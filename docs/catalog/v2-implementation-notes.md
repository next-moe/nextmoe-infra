# v2 implementation notes

This page records **binds that differ from `refs/api-v2`**. It is not a substitute for the design spec. Code + `docs/catalog/v2-openapi.yaml` are the machine-readable contract.

Date: 2026-08-24, GA declared 2026-08-25 (stage 9); news write face added 2026-08-25. v1 is unchanged; the v1 sunset is still not scheduled here.

## Done on this branch

- Protocol, problems, vocabularies, collection contract, repr types, CI gates G1–G16.
- Catalog read: works (list/detail/12 subs), companies+graph, tags, series, engines, releases, characters, credit-names, persons, traits, search, calendar, changes, redirects, stats, schemas/{object}, news.
- `GET /v2/catalog/works` binds 05 §6.1 filters (`q=`, `company_id=`, `tag_id=`, `series_id=`, `engine_id=`, `olang=`, dates, claim/content axes). `q=` / search sorts / `facets=` use the search engine (`WorksSearch`; OpenSearch is the search engine since 2026-09-01, Meilisearch retired 2026-09-02); other filter combinations use the live registry (`WorksList`). `sort=relevance` requires `q=`.
- `GET /v2/catalog/characters/{id}/appearances` is the character reverse-lookup collection (roster_role, spoiler, voices). Company reverse lookup is `works?company_id=`. Staff reverse lookup stays `credit-names/{id}/credits`.
- Character `view=full` carries D30 attributes (`gender`, `birthday` as `MM-DD`, measurements, `blood_type` as `a|b|ab|o`, `instance_of_id`). `description` / `extra` / `field_provenance` stay out, as D30.
- `/v2/me/playtimes` and `/v2/me/work-states` GET/PUT/DELETE and POST 207 batch; `/v2/me/playtimes/{work_id}/sources` GET/DELETE plus `sources/{client_id}` DELETE (first-party only, 2.90.0); `/v2/me/cover-votes` GET/PUT/DELETE.
- `/v2/me/claims` list (keyset on last claim-event id)/create/get/withdraw; `/v2/me/proposals` list/create/get/patch/amend.
- `/v2/moderation/claims` queue + GET by id + decisions; `/v2/moderation/proposals` queue + decisions; reverts; snapshots. Queue and GET are site-fenced (`SITE_NOT_BOUND` when the token client has no catalog site).
- User token on `/v2/me` and `/v2/moderation`, not an application key; `private, no-store`. JWT `roles` are copied into the handler context so `HasPerm` matches v1.
- **D35** (2026-08-25): claim state machine completed (`PATCH {state: live|pending}`, decisions `ban`/`unban`, `catalog.claim.review` enforced); public edit history at `/v2/catalog/revisions` + `/v2/catalog/proposals`; `POST /v2/me/edit-images`; `GET /v2/moderation/proposals/{id}`. The v1 `claim-events/feed` and S2S `works/claim` stay on v1 by decision (D35d) and must be named individually in any `/api/v1/catalog/**` retirement.
- `/v2/me/news` list/create/get/patch (D34, 2026-08-25). Source-row-as-grant: `news_source.publisher_uid` is the authorisation. No schema change — `news/service/submission.go` writes the existing `kun_news` tables. Public read DTO (`repr.NewsItem`) is untouched.
- **Read-parity wave (2026-08-26, from the forum's v1 fallback report)**: rate limiting is now keyed to the application key's tier (deviation 29); the entity faces grow the data the v1 faces already carried (deviation 30); `works?refs=` that resolves nothing now answers an empty batch page + `missing[]` instead of silently dropping the IDs filter and returning page 1 of the whole catalogue (the same guard every other entity list already had).
- **Read-parity wave 3 (2026-08-27, four verified gaps from the forum)**: the spoiler ceiling is reachable at last — `spoiler=none|minor|major` on `works/{id}`, `works/{id}/tags` and `characters/{id}`, where v2 had hardcoded 0 (deviation 34); the company graph's `include=logo` stops being validated-then-discarded and puts the brand mark on the nodes that have one (deviation 35); `characters/{id}` stops throwing away the aliases, intros and refs `GetCharacter` already fetched, via `include=aliases,intros,refs`; and `lang` — the language of `display_name`, unreconstructable from `localized{}` — joins the company, credit-name and character shapes on every lane (deviation 36). Additive on the v2 wire; the only v1 change is one new optional key on the labels list projection.
- **Read-parity wave 2 (2026-08-26, the four gaps the forum still had after the first wave)**: the ratings block carries its vote histogram and spread on the detail faces (deviation 31); the work `companies` block carries the brand logo, tag detail takes `include=intros`, series grows `has_nsfw` plus `include=intros,refs` (deviation 32); `credit-names/{id}` becomes the staff read surface with person-level scalars and six include blocks, and its credits sub-face names the voiced character (deviation 33). Additive only — no v1 DTO, service or schema change.

## Spec deviations (with reason)

1. **`series` and `traits` `refs=`** — `catalog_external_ref` has no entity_type for series or trait (`constants.go` entity types stop at engine=8). Unknown refs go to `missing[]`. Not a new table.

2. **Character full fields use `omitempty`** — D30 says unrecorded is JSON `null`. `view=basic` must not emit those keys (default-thin). Unrecorded values on `view=full` are therefore omitted rather than `null`. Same projection trick as work `include=` blocks.

3. **Trait JSON uses `is_sexual`, not `sexual`** — G8: `Screenshot.sexual` is `*string` (`safe|suggestive|explicit`). A bool cannot share the property name. Work tags already use `is_sexual`.

4. **Cover vote is `up` only** — v1 stores one ballot per (user, work). There is no down column. `vote=down` is 422.

5. **Playtime GET empty is 404** — v1 returned 200 + null. v2 has no envelope; a missing row is `NOT_FOUND`.

6. **Playtime delete** — v1 had no DELETE. v2 DELETE removes `catalog_user_playtime` rows for that (user, work). Additive service method, existing table.

7. **`blood_type` public tokens are lowercase** (`a|b|ab|o`) per 04-representation. D30's table wrote `A|B|AB|O` as domain letters; the editing engine stores int16. Public JSON follows 04.

8. **Claim POST mint needs `display_name`** — D33. `SubmitWork` cannot mint without `catalog.work.display_name`. `refs` that miss `catalog_external_ref` become `catalog.work.links` URLs via the existing source URL templates. `work_id` and `refs` both absent is 422 even if `display_name` is present.

9. **Moderation queues and `/v2/me/proposals` are keyset-paginated** on event/proposal id (`cur_` + over-fetch).

10. **Works list `include=` hydrates the list-capable subset** (`titles`, `intros`, `companies`, `ratings`, `covers` slots, `refs`). Other FULL_SET tokens stay on detail / sub-resources. Facets on the SQL browse path return empty buckets; named facet counts come from the search engine. **Amended 2026-08-27:** this entry used to read "SQL `include_total` is omitted (search path returns Meili `total`)". The SQL lane now honors `include_total` with an exact `count(*)` over the same predicate set the page query uses, so `/v2/catalog/works` publishes `total` on both lanes. The old behavior was never defensible as a deviation: `include_total` was parsed and validated on the SQL lane (a bogus value 400s) and the published envelope doc on `List.total` says "Present only when `include_total=true`. Same visibility gate as items." — which contradicted a lane that silently never published it, while every other registry list did. It also hard-blocked the forum's flip, whose pagination is `Math.ceil(total/limit)` and read `null` as zero pages. The COUNT is **flag-gated**, unlike the taxonomy lanes' unconditional count, because the works predicate set is `EXISTS`-subquery heavy (label rollup, tag maps, series, engine, platform, release windows); it follows the `ReleaseFeedMeta` / `CalendarMeta` precedent instead. It is computed from the filter predicates **before** the cursor predicate is appended, so paging does not shrink it. The all-miss `ids=`/`refs=` batch now publishes `total: 0` like every other entity lane rather than dropping the key. **Amended again 2026-08-28 (deviation 100):** the parenthesised subset in this entry's first sentence was never what the code did — `workFromListItem` emitted four blocks, not six, and the list declared all eighteen detail tokens rather than the six named here. The list vocabulary is now `collect.WorkListInclude` and is eight tokens; what `titles` and `covers` mean on a collection lane is stated in 100 rather than implied here.

11. **`release_status=` is not bound** on `GET /v2/catalog/works`. It is in 05 §6.1; v1 list did not have it either. Calendar remains the status filter.

12. **Character reverse lookup is `/characters/{id}/appearances`**, not `works?character_id=`. Appearance rows carry edge metadata the works collection cannot. This fills the 03 hole left when S2S `characters/{id}/works` was 410'd.

13. **`PATCH /v2/me/claims/{id}` pre-reads the claim site-fenced, not owner-fenced** (D35a). The owner check belongs to `ClaimLifecycleService.Act` via `RequireOwner`, which adopts an unowned row for its first claimant. Reading the current state through the owner-scoped `ClaimsByActor` query instead made adopt-and-publish — the most frequent claim write in production — answer 404 for every machine-imported draft.

14. **`status` is added to the G8 named exception list** (`gates_repr.go`, D34a). 06 §7.2 / 03 §2.4 spell the news lifecycle member `status`, while `Problem.status` and `playtime_batch_item.status` are HTTP status codes and stay integers. This is the same concept 07 §2.1 already admits for `state`; the list grows by one, with the reason recorded beside it.

15. **Claim and proposal ETags are domain validators emitted as real `ETag` headers** (D35a). `"c<work_id>.<state>"` and `"p<id>.<updated_unix>"`. Before this, claim decisions validated `If-Match` against `"c<work_id>"` while the GET returned a body digest, so no client could obtain a value that passed; the test hardcoded the unobtainable string, which is why it stayed green. **Amended 2026-08-28 (deviation 57):** both shapes moved — neither advanced with the record they validate.

16. **The public edit-history collections carry no `nsfw=`, `facets=` or `refs=`** (D35b), and `entity_id=` without `object=` is 422 `INCONSISTENT_WITH` — entity ids are only unique within a family. The nsfw omission is deliberate: the two mirror crons read the collection ascending by id, and a visibility filter would silently skip rows the watermark has already passed. **Amended 2026-08-28 (deviation 56):** still true of the rows, and `include=diff` prints values with no axis at all — a measured, recorded leak, not an oversight.

17. **`edit_image` is not the `Image` type** (D35c) — it omits `source`, because freshly uploaded bytes have no upstream provenance. `sexual` / `violence` are always `null` on the receipt. The multipart file part declares `contentType: application/octet-stream` rather than an `image/*` list: `mime/multipart.CreateFormFile` stamps every part with octet-stream, so a narrower list rejects the only client this face exists for.

18. **The revision list query does not select the `snapshot` column**, and `field_diff` does not repeat `field_type` / `diff_hint`. Both are size decisions with a contract consequence: rendering metadata for a key lives in `GET /v2/catalog/schemas/{object}`, one definition rather than one per diff entry.

19. **Collection query parameters are repeated per input struct, never embedded.** huma v2.38 does not walk anonymous embedded structs when collecting query parameters, so an embedded `collectionInput` is dropped from the spec *and* never bound — the endpoint still answers 200 with `cursor` / `limit` / `sort` silently ignored. Four pre-existing routes are affected and are **not** fixed here (D35e): `GET /v2/catalog/redirects`, `GET /v2/me/playtimes`, `GET /v2/me/proposals`, `GET /v2/catalog/calendar`.

20. **`summary` on the news write bodies declares `maxLength: 2000`, not 200.** huma validates the generated schema before the handler runs and `problem.fieldFromHuma` maps *every* schema failure to reason `INVALID_FORMAT`; 06 §7.1 requires an over-long summary to come back as `TOO_LONG`. The 200-rune ceiling is therefore enforced in the handler (and again by the `news_item_preview_len` CHECK), and the schema bound is only a guard against an unbounded body. The **response** `summary` keeps `maxLength: 200`, which is the real contract.

21. **`{"status":"published"}` is `422`, not `409`.** The PATCH body declares `enum: [withdrawn]`, so the schema refuses it before the handler. 06 §7.2 says publishing "does not exist as a transition on the write face" — a value outside the field's vocabulary is the more accurate refusal than a state-machine 409. Every transition that *is* expressible but illegal (edit after publish, withdraw while pending, anything on a rejected item) is `409 me/INVALID_STATE_TRANSITION`.

22. **`GET/PATCH /v2/me/news/{id}` on another publisher's item is `404 NOT_FOUND`, not `403 news/SOURCE_NOT_YOURS`.** `SOURCE_NOT_YOURS` names the `source` member of a create body, where the caller chose the name. Returning it for an id lookup would make `/v2/me/news/{id}` an existence oracle over every other publisher's item ids — the same reason 10 §3.5 refuses to distinguish "not yours" from "does not exist".

23. **`SOURCE_INACTIVE` gates create and pending text edits, not withdrawal.** Obligation 3 (03 §2.4) requires a published item to stay withdrawable; deactivating a source must not strand its live items on the public face.

24. **Native `external_id` is `api_` + 32 hex characters.** `(source_key, external_id)` is UNIQUE and `lane` is not part of it. 月幕 writes bare snowflake digits and galgame 批评 writes `cv<id>#<ordinal>`, so the prefix is disjoint from both; a publisher who is also the `publisher_uid` on a partner source therefore cannot mint a row that the next importer pass adopts and overwrites.

25. **An application key on `/v2/me/news` is `401 INVALID_CREDENTIAL`,** not `403 me/USER_IDENTITY_REQUIRED`. This is the pre-existing `userAuth` bind shared by every `/v2/me` route: a `nmk_`/`nm_` key is rejected at the middleware. `USER_IDENTITY_REQUIRED` is what a token that resolves to no uid gets.

26. **`lane` defaults to `news`** when the create body omits it. The column is NOT NULL with no default and the public read type does not expose lane at all, so a default is invisible downstream; an unknown value is `422` with reason `UNKNOWN_VALUE`.

27. **The news item ETag is `"n<id>.<updated_at in microseconds>"`,** not a body digest. The value must survive a round trip through `If-Match`, and every write path bumps `updated_at`. The record is always re-read from Postgres after a write so the token comes from stored microseconds, never from a Go-side timestamp.

28. **Withdrawn items were `404` on `GET /v2/news/{id}`, not `410 GONE`.** Obligation 3 (03 §2.4) asks for a tombstone on the detail face. `news/service/public.go` filtered `status = published AND dead_at IS NULL` for both list and detail, so list disappearance was correct and pending items never leaked — only the detail status code was wrong. Closed by 2.17.0; the declaration it forgot is deviation 119.

29. **Rate limits follow the key tier, not the client IP** (2026-08-26). GA shipped a per-IP `100/min + 10,000/day` limiter that ignored the credential entirely, so a server-side integrator forwarding its whole site's reads from one egress IP burned the daily quota in minutes — the forum measured one page view of its companies index spending the backend's whole minute. Now: a request carrying a resolved `nmk_` key is limited per key at the devapi tier policy (`free` 60/min + 50k/day, `trusted` 600/min + 1M/day, `internal` unlimited; per-key overrides win), identical to the v1 face's `mw.RateLimit`/`mw.Quota`. Keyless `/v2` paths (problems, vocabularies, stats, schemas, openapi.json, and any request that never authenticates) keep the old per-IP defaults. `RateLimit-Policy` and the `X-RateLimit-*` headers now report the effective per-key numbers; unlimited keys get no rate headers. Mechanically the limiter moved from `protocol.Middleware` (pre-auth) to a `protocol.RateLimit` middleware behind the auth stack — so unauthenticated 401s are no longer counted, and a 429 is never remembered by the `Idempotency-Key` replay store (it would replay the refusal for 24h past the window reset).

30. **Entity faces carry the v1 read data, include-gated** (2026-08-26). The GA entity repr was id + names only, which is why the forum's entity pages fell back to v1. Additions — `companies`: `include=aliases,logo,intros,links` (aliases/logo fill on every lane from the list row; intros/links need the label detail read and fill on the detail face and the ids=/refs= batch lane, which upgrades to per-id detail reads when those tokens are present — the cursor list lane accepts but does not carry them), plus `has_works=` restored from v1 to skip the ~35k zero-work registry rows; `characters`: `include=image,figure,traits` on the detail face (`character_trait` rows with per-character spoiler/lie); `tags`: `is_sexual` joins the basic shape (the SFW gate the forum lost); `series`: `work_count` joins the basic shape (detail computes it from the same nsfw-gated count the list already had — this also adds `work_count` to the **v1** series detail projection); `engines`: `description` + `aliases` join the basic shape. The works face's engines block now refs a `WorkEngineRef` schema (same four properties as before) so the engine entity could grow without the work block lying `description: ""` on every row.

31. **The rating histogram and spread ride the detail faces only** (2026-08-26). `dto.PublicRating` has carried `distribution` and `stats` since the source importers filled them, but `ratingsFrom` dropped both, so the v2 face showed one aggregate number where v1 drew a chart. `Rating` now carries `distribution` (a `RatingBucket[]` on the source-native scale, ascending and sparse) and `stats` (`RatingStats`, all four members nullable). The presence rule is v1's, not a new one: the work detail face and `works/{id}/ratings` share `publicDetailRatings`, the works-list block goes through `publicRatings`, which never selected them — so a list response carries neither key and a client must not page ratings out of the list. `RatingBucket.score` is a `number`, not an `integer`, because G8 requires one JSON type per property name and `Rating.score` is already a `number`; every published scale is integral, so the wire bytes are the same. The denominator caveat is copied onto the field doc rather than left in the v1 DTO: bangumi, dlsite and howlongtobeat bars sum to `vote_count`, erogamescape bars come from a separately synced reviews mirror and are their own denominator, vndb bars omit private-list votes and sum to at most `vote_count`.

32. **Work companies carry the logo; tag and series detail grow their v1 blocks** (2026-08-26). `PublicWorkLabel.logo_hash` was already on the wire and thrown away, so a work page could not draw the brand mark v1 drew — `WorkCompany.logo` now fills from it through the same `ImageURL` builder deviation 30 added for the company face, which is why the work mappers take a `logoURL func(string) string` instead of reaching for the service. `tags/{id}` takes `include=intros`; `is_machine` is always `false` there and the doc says why (`catalog_tag_intro` has no provenance column, so `false` records *unknown*). `series/{id}` takes `include=intros,refs` and `has_nsfw` joins the basic shape on **every** lane — detail, cursor list and `ids=` batch — because `workCountsWithNSFW` already returned it beside `work_count` and the list DTO already carried it. `has_nsfw` is not `work_count > 0` under `nsfw=true`: it counts the same live-claimed members through the r18 *display* gate and is never narrowed by `nsfw=`, so a series legitimately reports `has_nsfw: true` with `work_count: 1` while the r18 member itself stays hidden. Both include blocks are detail-face only; the list route shares `SeriesSpec`, so it accepts the tokens and answers without them.

33. **`credit-names/{id}` is the staff read surface, and `repr.Person` stays thin** (2026-08-26). v1's staff page reads the NAME face, and `GetCreditName` was already calling `Public.Name` — the whole record — while mapping five fields out of it. The detail face now carries `gender`, `birth_year`, `birth_month` and `birth_day` as person-level facts reached through the name's public person link (absent when unrecorded or the link is hidden; the three birth parts are independently fuzzy), plus `include=aliases,photo,siblings,intros,links,refs`. `siblings` are the same person's other publicly linked names as basic `CreditName` entries, each stamped with that person id — a sibling shares the person by definition, and the sub-entries would otherwise arrive with `person_id: null` off a face reached through the person. The credits sub-face adds `character_name` beside `character_id` from `PublicNameRole.Character`, which `CreditNameCredits` was dropping. `repr.Person` is deliberately **not** enriched: the person face is an identity row, the name face is what a staff page reads, and the staff reverse lookup stays `credit-names/{id}/credits` (the decision recorded under Stage 5 read).

34. **The spoiler ceiling is a v2 closed enum on exactly three faces** (2026-08-27). The catalog service has always taken a spoiler ceiling; v2 passed a hardcoded `0` at three call sites and declared no parameter, so `spoiler>0` rows were permanently unreachable. `GET /v2/catalog/works/{id}`, `GET /v2/catalog/works/{id}/tags` and `GET /v2/catalog/characters/{id}` now take `spoiler=none|minor|major` (default `none`), mapped to v1's 0/1/2 at the boundary. It is **not** v1's integer: v2 publishes the closed `spoiler` vocabulary already used by `WorkTag.spoiler`, `CharacterTrait.spoiler` and `Appearance.spoiler`, and an unknown value is `400 UNKNOWN_ENUM_VALUE` like every other closed enum. The parameter is declared on three **dedicated** input structs, not on the shared `ResourceIDInput` / `WorkSubInput` — those are shared by every entity detail route and all twelve work sub-faces, and putting it there would publish an accepted-but-ignored `spoiler` on `engines/{id}`, `works/{id}/covers` and the rest, which is the exact defect deviation 35 refuses to widen. The doc keeps v1's nuance: only the VNDB-derived vocabulary records a spoiler level, Bangumi/DLsite folksonomy publishes no spoiler concept and those rows read `none`, so the default is the safe ceiling rather than an empty answer. Implementation trap, recorded in code: huma reflects over input structs and skips any field whose `IsExported()` is false — an **embedded** field takes its name from its type, so embedding the (then-unexported) `resourceIDInput` silently dropped `id`, `nsfw`, `view`, `include` and `fields` from both the generated spec and request binding while the route still answered 200. Both shared input types are exported for that reason alone.

35. **The company graph keeps company-set `include` validation; only `logo` applies** (2026-08-27). `getCatalogCompanyGraph` validated `include=` against `collect.CompanySpec()` and then discarded the parsed tokens, so `include=logo` passed the gate and changed nothing — `CompanyGraphNode` had no logo field at all, while v1's graph node carried `logo_hash` + `logo_meta`. The node now carries `logo`, present only when `include=logo` and that node has a logo, built through the same `imageURL` + `imageFromPublicMeta` path as the company face (the graph DTO carries `logo_meta`, so a node with dimensions and thumbhash gets them; a node whose image service did not answer still gets url + hash). The include set is deliberately **not** narrowed to a logo-only vocabulary: `aliases`, `intros` and `links` are 2xx on this route today, and rejecting them would be a breaking change. They are accepted and answered without, which the route Description now says out loud.

36. **`lang` joins the three entity shapes v1 carries it on** (2026-08-27). v1 publishes `lang` — "BCP-47 language of display_name" — on company (`PublicLabel` / `PublicLabelDetail`), credit name (`PublicName`) and character (`PublicCharacter`). v2 carried only `latin` + `localized{}`, and `localized{}` is a translations map: the language of `display_name` itself cannot be reconstructed from it. `repr.Company`, `repr.CreditName` and `repr.Character` now carry `lang` as an always-present nullable string beside `latin`, `null` when unrecorded. Scope is exactly those three — tags, series and engines do not carry the axis in v1 and do not gain it here. It is filled on **every** lane that emits these shapes: detail, cursor list, `ids=` batch, `credit-names/{id}?include=siblings`, `persons/{id}/credit-names` and the voice entries of `characters/{id}/appearances`. Two lanes had no source for it and got a purely additive **v1 read-projection extension** rather than a null that lies (deviation 30's precedent): `dto.PublicLabelListItem` gains `lang` and `LabelsList` selects it — the only change visible on a v1 wire, and only on `docs/catalog/public-openapi.yaml` — and the v2-private `catsvc.EntityListRow` gains `Lang`, with `CharactersList`, `NamesList` and `PersonNames` selecting `lang`. `PersonsList` and `TraitsList` share that row type but keep their own `SELECT`: `catalog_person` and `catalog_character_trait` have no such column, and `repr.Person` / `repr.Trait` do not publish one.

37. **Person `links[]` also mints from the two exact anchors that are addressable pages** (2026-08-27). `personLinks` selected only person-level `link_kind=related` rows, so the page-addressable identity anchors — the ones a staff page actually wants to link — were unreachable on both wires. `link_kind=exact` now mints for exactly two sources whose person-granularity id **is** a stable public page: **vndb** (`^s[0-9]+$` → `https://vndb.org/{id}`, 5,173/5,173 person rows conform) and **bangumi** (`^[0-9]+$` → `https://bgm.tv/person/{id}`, 2,767/2,767 conform, covering 2,740 distinct persons). An id of the wrong shape is skipped, never guessed. `probable` still never mints, and the other two sources holding person exact anchors stay excluded on purpose: **dlsite** (2,566 rows — creater ids have no public page) and **erogamescape** (4,428 — `creater.php` is unverified). Coverage of credit names carrying at least one link: **9,336 → 11,330 of 120,697** once vndb mints, **11,384** with bangumi added. The additions are purely additive on both wires (v1 `PublicName.Links`, shape `{source,url}` unchanged; v2 `credit-names/{id}?include=links`), the existing `link_visibility` gate is inherited unchanged, and the merged set keeps the single `ORDER BY r.source_id, r.external_id`. Minting is **person-only**: `workLinks` and the label links keep the shared `relatedLinkURL` template table, which is untouched. The incident this closes, recorded in code: the forum minted vndb URLs from the refs on a **credit name**, where a vndb ref is a staff **alias** id stored as bare digits (`1`, `10`, `100`) — `https://vndb.org/1` is an unrelated VN, and it shipped as a wrong-person page. `Ref.external_id`'s doc now says out loud that a ref is an identity anchor at that entity's own granularity and not necessarily a page, and that browseable URLs come from `links`.

38. **The silent 100-row cap on every embedded block is removed** (2026-08-27). A `cap100` helper truncated *every* `include=` block on the work, entity and credit-name faces — about 38 call sites — with no parameter, no `has_more`, and no entry in this ledger. v1 has no cap anywhere, so the two faces disagreed silently, and the truncation was already lying on production data: works with more than 100 rows in one block — tags 632 (max 264), credit rows 541 (max 340), characters 51 (max 354), releases 3 (max 160), relations 2 (max 322), covers 1 (max 104) — plus 651 characters with more than 100 trait links (max 227). It surfaced only because deviation 34's spoiler unlock pushed work-detail tag counts past 100 and the forum noticed a page that stopped at exactly 100. Blocks now return every row the read produced; the paged sub-faces (`works/{id}/tags` and the rest) remain the bounded access path and are unchanged. Live fixtures carry a work with 105 tag rows and a character with 105 trait links, and the tests assert the block agrees with the sub-face paged total.

39. **Company `latin` is filled, with the deviation-36 v1 projection extension** (2026-08-27). `repr.Company` declared `latin` from wave 3 and no lane ever populated it — a null that lies, on a column 542 of 38,317 live labels record. The root cause sat on the v1 side: the wave-209 name-primitive doctrine promises `display_name` + `latin` (when recorded) + `localized{}` on every projection that carries an entity name, but the two label head faces never got the second field — `PublicLabel` even documents the render rule `localized[yourLocale] ?? display_name ?? latin` while not carrying `latin`. Exactly like deviation 36's `lang`: `PublicLabel` and `PublicLabelListItem` gain `latin,omitempty`, `LabelWorks`/`LabelsList` select the column, and v2 maps it on the detail, cursor-list and `ids=` batch lanes. The v1 wire change is purely additive and only on `docs/catalog/public-openapi.yaml`. The deliberately thin projections stay thin: `WorkCompany` (the work-detail block), label `relations`, `via_label` and graph nodes never declared `latin` and do not gain it here.

40. **`/v2/me/playtimes` honors `include_total`** (2026-08-27). The lane parsed `include_total` like every other collection (bogus values 400) and then answered `"total": 0` unconditionally — the same accepted-then-ignored shape as deviation 10's works gap, found while fixing it. The cursor lane now counts the bearer's rows (all of them — the count ignores the `updated_at` cursor, deviation 10's count-before-cursor rule) and the `work_ids=` batch arm publishes the matched count, 0 on all-miss, instead of discarding the caller's flag.

41. **The playtime cursor could loop forever** (2026-08-27). Found by deviation 40's page-crawl test, which hung the suite at the 600s package timeout — twice. The `/v2/me/playtimes` cursor was the last row's `updated_at` in `time.RFC3339`, which truncates to whole seconds, and the next page selected `updated_at > cursor`: any two rows updated within the same second re-included the boundary row on every page, so a small-limit crawl never terminated and adjacent pages duplicated rows even when it did. The cursor is now `RFC3339Nano|work_id` — nanosecond precision plus a `work_id` tiebreak against the new `updated_at ASC, work_id ASC` order (`work_id` is unique per bearer) — and a bare-time cursor from before this change still parses, with the old semantics. The v1 `/playtime/mine` lane shares `ListMine` but keeps its strictly-after `updated_since` watermark semantics untouched: the tiebreak arm only engages when a work id is present, and v1 never passes one.

42. **`/v2/catalog/calendar` takes `content_limit=` and `olang=`** (2026-08-27). The v1 calendar validates both (`bogus` → 400) and feeds them into `CalendarFilter`; v2 declared neither, so `content_limit=bogus` answered 200 and an SFW reader got the unfiltered month — the third face to regress the editorial display gate after deviations 30 (tags `is_sexual`) and 34 (spoiler). Both are now declared on the calendar input and wired: `content_limit` through the same `closedCSV` the works lane uses, `olang` through a calendar-local parser because the defaults differ — absent `olang` on the calendar means the **home population, ja plus zh** (v1's zero `PublicOLang`, which v2 was already inheriting by passing the zero filter), while the works lane defaults to all languages; `olang=all` opts out.

43. **The calendar answers a `meta` navigation block** (2026-08-27). v1 serves `{today, min_month, max_month, has_prev, has_next}` off `CalendarBounds`; v2 returned a bare list, so a month navigator had no source for its arrows and the forum's month switcher died. The calendar output is now `CalendarList` — the list envelope plus an always-present `meta`. `today` (Asia/Tokyo) is always filled; the four navigation fields belong to the dated month window only and are `null` on the year-only and undated windows, exactly v1's shape: bounds computed under the same nsfw/olang/content_limit population, `min_month`/`max_month` null when that population has no dated release, `has_prev`/`has_next` false rather than null in that case.

44. **Work-detail roster rows carry `voices` and `identity`; covers carry `cover_kind`** (2026-08-27). `PublicRosterCharacter` has always carried both: the voice credits joined per character, and the opaque `roster:<character_id>` row identity a `catalog.work.roster.suppressed` proposal echoes back. v2's `WorkCharacter` mapped neither, so every character card lost its voice actors and no v2 client could file a roster suppression — the write engine accepts the patch, but the identity was published nowhere on /v2. `voices` maps to the same thin `CreditName` entries the appearances face already uses; `identity` is `omitempty` because a character reached only through a voice credit has no roster row to suppress (that arm reads `roster_role: unknown`, `spoiler: none`). `PublicCover.kind` — the upstream cover class from the pinning ladder (`main`, `dig`, `pkgfront`, …) — joins `Cover` as **`cover_kind`**: gate G8 forbids a bare `kind` property, so the field follows `title_kind`/`release_kind`/`tag_kind`. This reverses a recorded decision — `TestCoverHasRowIDNotKind` refused the field “until that vocabulary is closed” — because the values are upstream-derived and will never close; it ships as an explicitly **open** vocabulary under the `source`/`platform` convention (“must not be used as a discriminant”), empty when unrecorded.

45. **The company rollup lane names the intermediate imprint: `via_company`** (2026-08-27). On `company_id=&company_rollup=true`, v1 stamps each row reached through a one-hop imprint/subsidiary with `via_label` — the service computed it for v2 too (the zero `PublicFields` wants everything) and the v2 mapper threw it away, so a company page could not split its own works from its imprints' and the forum's own/imprint counts collapsed to N/0. `repr.Work` gains `via_company,omitempty`, a slim `{object, id, display_name, localized}` company stub, present only on rollup rows attributed through the hop and absent on direct attributions.

46. **`/v2/catalog/tags` honors `has_works=`** (2026-08-27). Deviation 30 restored `has_works=` on the companies lane and left the tags lane behind, though v1 carries it on both and `TagsListFilter.HasWorks` already existed — so the flag was silently ignored (the huma input never declared it) and a tag index drowned in zero-work rows. Declared and wired exactly like companies: `parse.Bool` (bogus → 400), same nsfw-gated `work_count > 0` predicate, total converges with the filter.

47. **User-token traffic is rate-limited per user, not per IP** (2026-08-28). Deviation 29 moved keyed traffic onto per-key tier limits and left "any request that never authenticates" on the per-IP default — but a user access token *does* authenticate and still resolved no limiter identity, so the whole `/v2/me` and `/v2/moderation` plane fell into the anonymous bucket. A first-party backend relays every logged-in user's call from one egress IP: the forum's entire user plane shared a single `100/min + 10k/day` bucket and answered 429 `QUOTA_EXCEEDED` from 2026-08-27T22:46Z, re-tripping after each UTC-midnight reset (`v2:quota:<forum egress IP>` measured 17,848 by 07:35Z the next day). Now `credentialLimitIdentity` falls through to the authenticated uid — key `u<uid>`, the default `100/min + 10,000/day` per user. Anonymous keyless paths (problems, vocabularies, stats, schemas, openapi.json) keep the per-IP default; an application key still wins over a uid when both are present.

48. **`claim_state=pending|declined|hidden` is readable on `/v2/catalog/works`, behind moderation authority** (2026-08-28). Wave R1 narrowed the closed set to `{none, live, draft}` and pointed the queue at `/v2/moderation/claims`, but the forum's live admin submission queue reads it from here (`claim_state=pending&claimed=true&site=kungal&sort=updated`) with an **application key**, and the moderation face demands a user token carrying `catalog.claim.review`. The queue answered 400 `UNKNOWN_ENUM_VALUE` in production and rendered as "no pending submissions" — the review POST on the same page still worked, so nothing looked broken. R1's intent is kept and only its instrument replaced: the three moderation states are admitted **only** to a credential holding the operator-granted `claim_events:read` scope, and then `site=` is **mandatory** and fenced to the caller's own catalog site (resolved from the key's oauth client, `oauth_clients.catalog_site`) — 403 `PERMISSION_REQUIRED` on another tenant's queue, 403 `SITE_NOT_BOUND` when the key's application has no site. Without the scope the request gets the **identical** 400 `UNKNOWN_ENUM_VALUE` with `allowed values: none, live, draft` it got before, byte for byte: the wider set must not be discoverable by the shape of the refusal, and no unauthorized caller sees any change at all. The adjudicated user-token half of the rule (`catalog.claim.review`) is **not reachable on this face** and is not implemented. **Amended 2026-09-06:** `catalogAuth` now does accept a user token on `/v2/catalog/*`, but the user lane sets no `catalogAuthz` at all — so the three moderation states stay out of the vocabulary for a person's token exactly as before, and for the same reason: the queue is an application's own per-site queue, and a person's token names no site to fence it against. Zero migrations; the service layer already supported the states (`WorksListFilter.ClaimStates`).

49. **Auth rejections get their own IP-keyed bucket** (2026-08-28). Deviations 29 and 47 moved the quota limiter behind the auth stack deliberately, and that left one hole nothing counted at all: a request the auth stack refuses never reaches `protocol.RateLimit`, so 401/403 volume was unbounded — a credential brute-force cost the attacker nothing and cost us one uncached `ResolveByHash` per distinct garbage token. A second, cheap bucket now counts **only the answers the quota limiter never saw** (`localsPastAuth` is set at the top of `RateLimit`, so reaching it at all is the proof auth let the request through) and blocks a source that crosses **120 failures in a rolling minute** for 60s, answering 429 `RATE_LIMITED` with `Retry-After`. It is keyed by IP because a request that failed to authenticate has no other identity, which is also its cost: a first-party backend sustaining more than 120 auth failures a minute from one egress IP blocks its own traffic for the rest of the window. The quota limiter stays behind auth — moving it back in front would reintroduce both regressions at once. A scanner-shaped test hits this: `route_gate_walk_test.go` opts out of the block marker, and says so.

50. **The limiter fails open, and now says so** (2026-08-28). `limiter.before` answered a store error with a bare `return nil` — no log, no metric — so one redis outage removed every rate limit and every daily quota across `/v2` at once, silently. Fail-open is kept **deliberately**: the store is the same redis every `/v2` read already tolerates losing, and failing closed would turn a redis blip into a total API outage; the sibling v1 limiter (`devapi/middleware.go`) has always failed open with a `slog.Warn` for the same reason. Every store error on the counting path now logs `v2 limiter store unavailable; failing open` at WARN, throttled to one line per 10s with a `suppressed` count so an outage does not melt the log pipeline.

51. **A 304 no longer refunds the limiter** (2026-08-28). `limiter.after` decremented both counters whenever `applyETag` rewrote the status to 304 — *after* the handler had already run the whole read, computed the body and hashed it. Unlimited `If-None-Match` polling therefore cost zero quota while doing full work. The refund is deleted rather than moved: the ETag is a digest of the body on every face that does not set its own, so there is nothing to short-circuit on before the work. A conditional request is a request.

52. **The idempotency key carries the authenticated caller, and is evaluated after auth** (2026-08-28). The key was `c.IP() + method + path + Idempotency-Key`, computed inside `protocol.Middleware`, which runs **before** the auth stack. A first-party backend relays every one of its users from one egress IP — the exact topology deviation 47 was written about — so two different users sending the same `Idempotency-Key` on the same path replayed each other's writes. Replay and remember moved into `protocol.Idempotency`, registered after `RateLimit`, and the key's identity segment is now the resolved application key (`k<key_id>`) or user (`u<uid>`), falling back to `ip:<addr>` only for a request that authenticated as neither. Placing it behind `RateLimit` also means a 429 short-circuits before the replay store is consulted at all, which is deviation 29's "a 429 is never memoised" made structural rather than conditional.

53. **The moderation proposal faces gate on review STANDING, resolved by the engine — type-level for the queue, entity-level for one item** (2026-08-28). `GET /v2/moderation/proposals` and `GET /v2/moderation/proposals/{id}` gated on `requireUser` + `requireSite` only, so any logged-in user with a site-bound client read the whole open queue and, with `include=patch`, every proposal's patch. The first fix asked a hand-maintained permission union (`perm.Moderates`) on both, and that was the wrong instrument for the item lane: 01-service-and-contract §4.4 says out loud that 「kungal overlay 的 owner-review 通道在队列上同样成立」 and forbids 「另造一个「队列专用」权限键」, and measurement agrees — `OwnerReview: true` exists in exactly two places, both inside the **kungal site overlay** (`editspec/work.go:65` for `catalog.work`, `release.go:54` for `catalog.release`), never in a `DefaultPolicy`, never for letmoe (whose overlay carries `AutomergeOwner` and no owner review), never for character or taxonomy. A permission union cannot see `entity_id`, so it cannot express that channel at all, and it refused precisely the callers the forum's own gate admits (`edit_handler.go` `reviewEntry`: `CanModerate(roles)` **OR** `isGameOwner(...)`; the `/galgame-edit/proposals/:id`, `/amend`, `/merge` and `/decline` routes carry no role gate of their own). The item lanes therefore ask the engine: `reviewsAnyField` derives `IsEntityOwner` from `spec.OwnerUserID` and returns true when **any** registered field's `EffectivePolicy(key, site).AllowsReview(actor)` does — the same call `AmendProposal` and `MergeProposal` already make, so site overlay, per-family permission and deviation 55's `ModerationCapped` are all honored without restating one of them. Owner-can-**decide** is kept, not narrowed to read: it is the live behaviour. The **type-level queue keeps `perm.Moderates`**, where there is no entity to own; `object=`+`entity_id=` (new, additive) narrows it to one entity that its owner may read without any permission, and the filter is applied to the query and not only to the check, because an owner arm that leaked the whole type's queue would be worse than the gap it closes. `entity_id=` without `object=` is 422 `INCONSISTENT_WITH`, matching the revisions face.

    **The engine channel is not forum's gate, and on unclaimed works it is narrower — deliberately.** Forum reaches the item face from three places, all on plain-`authed` routes and all through `proposalForReview` (`edit_handler.go:718` ProposalDetail via `reviewEntry`, `:802` Merge, `:857` Decline, at forum `2dbcd107`), and the infra call happens **first**, before forum's own `CanModerate OR isGameOwner` runs. The two owner notions resolve from different columns and are not the same person: forum's `isGameOwner` (`edit_handler.go:130`) goes `gidOf(workID)` → `ownerOf(gid)`, the **forum galgame-topic creator**, while `reviewsAnyField` derives `IsEntityOwner` from `spec.OwnerUserID` → **`catalog_work.owner_user_id`**, stamped by claim/submit. They agree wherever the work is claimed. They cannot agree where it is not: the catalog has no owner there at all, `OwnerUserID` returns nil, `IsEntityOwner` stays false, and only a review permission gets through. So a forum topic-creator holding no review permission goes 200 → 403 on the item face for a work the catalog considers unowned. **Measured on production `kun_catalog`, 2026-08-28** (`entity_type` is `catalog.work` for all 1,121 rows; `status` is the `editing` enum, `0=open 1=merged 2=declined 3=withdrawn`): `edit_proposal` total **1,121** — **1** open, **1,094** merged, 15 declined, 11 withdrawn; proposals whose work has `owner_user_id IS NULL` **73** (6.5%), of which **69 merged and 1 open**; `catalog_work` with an owner **11,307**. The residue is therefore view-only twice over: 69 of the 73 are already merged, so no decision remains to take on them, and for the rest `canDecide` reads `CanReview` from this same engine rule, so those callers were already looking at a page whose actions were refused. Narrowing is the point — `catalog_work.owner_user_id` is the catalog's statement about who owns a row, and a forum topic-creator flag is forum's, which must not confer catalog review standing on a row the catalog says nobody owns.

54. **The proposal write lanes gained the fence the read lane already had** (2026-08-28). `GetModerationProposal` has compared `rec.Site` since it shipped; `DecideProposal`, `PatchProposal`, `AmendProposal` and `RevertRevision` compared neither `Site` nor `ProposerUID`, so review authority on one tenant decided, amended and withdrew another tenant's proposals — `AmendProposal` gated on `AllowsReview` alone. All four now fence on `prop.Site` → 403 `TENANT_MISMATCH`, and patch/amend additionally require the proposer or review standing on that entity (deviation 53's `reviewsAnyField`, so the owner channel is not lost) → 403 `PERMISSION_REQUIRED`. The fences run independently of `If-Match`, because `protocol.IfMatch` treats `*` as "matches any non-empty validator" and that must not be a way past a check. `RevertRevision` additionally refuses a revision whose entity is claimed by another site (`spec.OwnerSite`; an unclaimed entity has no owner and is not fenced), and the **engine** now resolves the revert's field policy under the entity owner's site instead of the caller's, exactly as `AmendProposal`/`MergeProposal` already resolve it under `prop.Site` — a tenant whose overlay is looser than the owner's was reviewing the owner's fields under its own rules.

55. **`PolicyContext.ModerationCapped` is wired again** (2026-08-28). Wave 186b introduced the flag as "this caller's *surface* is not a place where verdicts are reached" and the v1 handler filled it from `isThirdPartyClient(clientFromCtx(ctx))`. Wave R3 deleted that surface and carried nothing to v2, so from 2026-08-27 the flag was set by **nothing** and every branch it guards was dead: a developer-owned app's token reached verdicts with whatever roles its user carried, and on an open tenant its own edits automerged. v2's `policyActor` fills it again from the token's OAuth client (`oauth_clients.owner_user_id IS NOT NULL`), plumbed through a new `handler.SiteBinding` that `LookupSite` already had to read that row for. Verified against production before shipping: every client bound to a catalog site there has `owner_user_id` NULL — forum `4ed9bc99…`, moyu `df3ff600…`, `letmoe-staging`, `news`, `trust` — so nothing first-party is capped today and the flag fires only for a future developer-owned app that is given a catalog site.

56. **`include=diff` on `/v2/catalog/revisions/{id}` still carries no display axis, deliberately, and it is a known leak** (2026-08-28). Deviation 16 keeps the revision **rows** free of `nsfw=` because the two mirror crons walk the collection ascending by id and a filtered row would be silently skipped past a watermark. `include=diff` is a different promise on the same face: it prints the entity's own field values, so an r18 work's titles and cover hashes are one query away on a plain `catalog:read` key, on a face with no axis at all. The obvious fix — declare `nsfw=` and answer 400 on an r18 entity without it — was written, measured against the consumers, and **reverted**: the forum's public `GET /galgame/:gid/edit/diff` (an unauthenticated route) proxies straight to this operation with an application key and no `nsfw`, and **5,798 of production's 12,835 revisions (45.2%) sit on works the display axis hides**, so the gate would have blanked nearly half of the edit-history diff view on the deploy that shipped it. Fixing it needs two phases, in this order: declare and honor `nsfw=` while leaving the refusal off is **not** acceptable (an accepted-and-ignored parameter is the exact defect class deviations 10, 40, 42 and 46 record), so the parameter and the refusal ship together only after forum, moyu and letmoe send `nsfw=true` on their diff reads. Until then the leak is recorded here rather than patched blind.

57. **Claim and proposal validators advance with the record** (2026-08-28). Amends deviation 15's shapes. `"c<work_id>.<state>"` was guessable without ever reading the claim and did not advance with it: an ABA round trip — pending → live → draft → pending — came back to the same string, so an `If-Match` taken before the trip still matched after it, and a `display_name` change still answered 304 on the GET. The claim validator is now `"c<id>.<sha256/128 of id, state, site, product_work_id, last_event.id, display_name>"` — the newest claim event id is the part that only ever goes up. The whole record is deliberately **not** hashed: `first_acted_at` and `acted_count` are the bearer's own aggregate and exist only on the me lane, so the write lane's pre-read would never agree with them. `ClaimByWorkID` grew a LATERAL join for that event, which also fills `last_event` on `GET /v2/moderation/claims/{id}` — its field doc has always promised it on single-claim reads — while `first_acted_at`/`acted_count` correctly stay absent there. `"p<id>.<updated_unix>"` became `UnixMicro`, matching the news validator (deviation 27): two amendments inside one second are ordinary, and at whole-second granularity the validator from before the first still matched after the second.

58. **The `/v2` user token must carry our own issuer** (2026-08-28). `jwt.ParseWithClaims` validates `exp`, `nbf` and `iat` by default and **nothing else**, so `iss` and `aud` were never checked; every service in the platform shares one HS256 secret and one JWK Set, so any token this OP ever signed parsed as a v2 user token. `cmd/catalog` now hands `/v2` a verifier requiring `iss == cfg.OIDC.Issuer` (`KUN_SITE_URL`, which sits in the shared compose env and is the OP's own issuer in every process, `https://account.nextmoe.com` in production). Only the `/v2` lane is narrowed; `middleware.JWTAuth` on the admin prefixes keeps the unrestricted verifier. **`aud` is deliberately not enforced**: a first-party login carries none at all (`AuthService.generateTokens` sets no `Audience`) and an OAuth client only carries one when its site has a domain (`clientAudience` returns nil otherwise), so a required audience would 401 the whole user plane. `alg` was already pinned, structurally — `oidctoken`'s keyfunc switches on the method type and hands an HMAC token the configured secret and an ECDSA/RSA token a JWK Set key, so `alg: none` and RS256→HS256 confusion both fail; both now have a regression test rather than only a reading of the code.

59. **A dev-app config change is a revocation** (2026-08-28). `AdminService.RevokeKey` has actively busted its own `devkey:<hash>` entry since the platform shipped, but the cached credential carries the **application's** `dev_enabled`, tier and per-app limits, not just the key's row — and `UpdateAppConfig` busted nothing. Disabling an app (which `ResolveByHash` refuses on) or tightening its tier therefore stayed unenforced for the 60s positive-cache TTL. `UpdateAppConfig` now deletes the cache entry of every key on the app; the cache key is built in one place (`credCacheKeyForStoredHash`) rather than by restating the `"devkey:" + hex` shape at each writer.

## Wave — the /v2 gate read a path fiber never matched on (2026-08-28)

`GET /v2/Catalog/works` answered **200 with no credential** on production, and so
did `/v2/CATALOG/works` and `/v2/Catalog/claim-events` — the last one returning
real operator rows (`actor_uid`, `reason`, `site`, `from_state`, `to_state`)
across every tenant. `/V2/catalog/works` 404'd, because Traefik's
`PathPrefix(/v2)` is case-sensitive; only the segments after `/v2` were
exploitable.

The mechanism is one fiber fact. `Route.match` compares against
`c.detectionPath` — `c.path` lowercased while `CaseSensitive` is off and with
trailing slashes stripped while `StrictRouting` is off — while `c.Path()`
returns the raw `c.path`. `catalogAuth` and `userAuth` both dispatched on
`c.Path()` with case-sensitive `strings.HasPrefix` over an **open**
`default: return c.Next()` arm, which is correct in itself (`/v2/me`,
`/v2/news`, `/v2/problems`, `/v2/vocabularies` legitimately take no application
key). So a case-variant path matched the route, missed every prefix in the gate,
and fell out the open arm. The same mismatch defeated the operator guard, which
compared `path == "/v2/catalog/claim-events"`: one trailing slash routed to the
same handler with the extra scope unchecked.

Three layers, because any one of them alone is a config flip away from
regressing:

1. **Both gates key on a normalized path** (`pkg/routepath.Normalize`: lowercase,
   trailing slashes trimmed), so the gate sees what fiber matched. This holds
   even if the router config is reverted. Deviation 75 moved this helper out of
   package `handler` and put the other six sites that read `c.Path()` behind it.
2. **`CaseSensitive: true`** on the shared fiber config, so variants 404 rather
   than falling through. **`StrictRouting` stays off**: `cmd/oauth` registers
   `sites.Get("/")` and `oauthClients.Get("/")` — i.e. `/api/v1/sites/` and
   `/api/v1/oauth/clients/` — while `apps/web` calls both without the trailing
   slash, so turning it on 404s the admin console's site and OAuth-client pages.
   Verified empirically against fiber v3.2.0 rather than assumed. Layer 1 covers
   the slash case instead.
3. **A walk over every published path** (`route_gate_walk_test.go`) issues the
   case-variant, `…/` and `…//` forms of every path in
   `docs/catalog/v2-openapi.yaml` with no credential and asserts the answer is
   still the gate's own (`MISSING_CREDENTIAL` / `NOT_FOUND`), never a
   handler's. Asserting merely "not a 2xx" was tried first and passed green
   against the unfixed gate — every face is unbound in a unit test, so a request
   that sails past the gate still answers 503.

`catalogAuth` also stopped treating a nil credential store as a grant: with no
lookup wired, every gated face answered anonymously. It is 503
`SERVICE_UNAVAILABLE` now, the same shape the lookup-error branch already used.
Two existing tests leaned on that escape hatch (`Bearer test` against a nil
store) and now carry a real credential store.

Zero migrations. No spec change beyond deviation 48's `claim_state` description.

60. **The list lanes published the last edit as the creation date** (2026-08-28). `workFromListItem` passed `it.Updated` into both the created and the updated argument of `repr.NewWork`, so `created_at` on the works list, the calendar and the search lane was the row's `updated_at`. Work 4 read `created_at 2026-08-26T03:08:36Z` on the list lane and `2026-07-06T10:45:35Z` on the detail lane — the same object with two creation dates. `dto.PublicWorkListItem` gains `created`, the four SQL lanes that build a `workListSourceRow` (works list, calendar page, release feed, search hydration) select `created_at`, and the mapper keeps `workFromDetail`'s fallback to `updated` for a row with no stamp.

61. **The releases lane was narrowed to the home languages** (2026-08-28). `ListReleases` and `GetRelease` built `catsvc.ReleaseFeedFilter` leaving `OLang` at its zero value, which `PublicOLang.predicate()` reads as `ja` plus `zh%` rather than "no gate" — the same trap PR #87 closed on the v1 works lane, on a struct that has since grown two more constructions. Neither operation declares an `olang=` parameter, so the narrowing was unreachable and unrecoverable: an `olang=en` work's release was published by `works/{id}/releases` and 404'd on `GET /v2/catalog/releases/{id}`. Both sites now spell out `PublicOLang{All: true}`, matching `Catalog.ListWorks`. The other three constructions were audited: the works list and search lanes take the caller's parsed `olang=` (default `All`), and the calendar's zero value is deliberate and commented (deviation 42).

62. **The work brief carries `olang`, `created_at` and `updated_at`** (2026-08-28). `workFromBrief` published empty strings for all three — required properties of the shared `Work` schema, two of them `format: date-time` — on `works/{id}/relations`, `characters/{id}/appearances` and `credit-names/{id}/credits`. A generated typed client rejects the whole page. The brief is documented as "the same type as the work collection, view=basic", so the fix fills the values rather than dropping the fields, which would have been a breaking removal from a stable 2.x schema. `dto.PublicWorkBrief` gains the three, and they are filled in `fillWorkBriefNames` — the one function every brief construction site already funnels through — rather than in each of the six callers.

63. **`/v2/catalog/changes` and `/v2/catalog/redirects` count their populations** (2026-08-28). Both feeds passed a literal `0` where every other collection passes its total, so `include_total=true` answered `total: 0` beside a non-empty `items[]` and a consumer sizing a backfill off the documented mirror lane (§8) read "nothing to mirror". `ChangesTotal` counts the same settled-galgame population `Changes` pages over and `RedirectsTotal` counts the redirect rows under the same `object=` filter, both before the cursor predicate — deviation 10's count-before-cursor rule.

64. **The redirect feed no longer drops a row with no merge time** (2026-08-28). The keyset compared `(merged_at, entity_type, old_id) > (?, ?, ?)` as a row value, and a row value containing a NULL compares NULL, never true: a `catalog_redirect` row with `merged_at IS NULL` was invisible on every page of the feed, so no mirror could learn about that merge. The comparison and the ORDER BY now run on `COALESCE(merged_at, to_timestamp(0))`, those rows publish `merged_at: 1970-01-01T00:00:00Z` (a legacy sentinel that also sorts first, which is where an unrecorded merge belongs), and the cursor advances on **every** row it returned — it previously advanced only on rows that had a merge time, which would have turned the newly visible rows into a crawl that never terminates.

65. **`/v2/catalog/persons` and `/v2/catalog/traits` fill their required fields** (2026-08-28). `PersonsList` selected only `id, display_name`, so `primary_credit_name_id` and `gender` — both required on the shared `Person` schema — were `null` on every row of the list lane while the detail face carried them; the same class as deviation 39's `Company.latin`. Both columns join the `SELECT` and `personFromRow` maps them exactly as `GetPerson` does. Alongside it, `EntityListRow.VndbTID` and `TraitRow.VndbTID` carried no column tag, so GORM looked for `vndb_t_id` and every trait row on **both** the list and the detail face shipped `vndb_tid: ""` — the recorded acronym-column trap, third occurrence after `olang` and `b_i_d`.

66. **`/v2/catalog/characters` answers `include=` and `view=`** (2026-08-28). `collect.CharacterSpec` has declared thirteen include tokens and a matching `FullSet` since wave 3, and the list lane read none of them: `include=traits` answered 200 with no block and `view=full` returned a key set byte-identical to basic. Rejected alternative — narrowing the declared vocabulary — because the detail face already serves all thirteen and a list that cannot ask for them is the weaker contract. Every token is now filled on **both** the cursor and the `ids=` lane through batched loaders that reuse the detail face's own election rules (the intro per-language fold, `entityAliasesBatch`, `entityRefsFor`, the trait join with its spoiler ceiling and `nsfw` gate), so the two faces cannot drift.

67. **A banned work leaves the public browse and search lanes unconditionally** (2026-08-28). `ban` writes only `claim_state`, never `status`, and the claim-state predicate ran only when the caller passed `claim_state=` — so a banned work stayed in the default `GET /v2/catalog/works` page and in `q=` search. The decision face's own description promises ban "hides it from any state", so that is the contract: the exclusion does not wait to be asked for, and only an explicit `claim_state=hidden` opts back in. The three service tests that asserted "no claim_state = no gate" encoded the defect and are rewritten. Beside it, `claimed=` tested only `w.site` while `claim_state=` also requires `product_work_id`, so a row with a site and no product id answered `claimed=true` and `claim_state=none` at the same time; `claimed=` now uses the shared `claimedSQL`.

68. **The work credits order is total and its curated lane is not inverted** (2026-08-28). `HumanLaneFirstNoProvenanceSQL` emitted `(source_id IN (1, 12)) DESC`; `catalog_credit.source_id` is nullable, `x IN (...)` over a NULL is NULL, and `DESC` defaults to NULLS FIRST — so the sourceless rows sorted **ahead** of the human lane the term exists to promote, inverting it for exactly the rows it was written for. `NULLS LAST` fixes it and is a no-op on the intro tables that share the helper. The same `ORDER BY` then stopped at `cn.id` while `uq_catalog_credit` is `(work_id, credit_name_id, role_id, COALESCE(character_id, 0))`: one voice actor on three characters of one work is three fully tied rows, and `works/{id}/credits` pages by OFFSET, where a tie duplicates or drops a row at the page boundary. `COALESCE(c.character_id, 0), c.id` is the tiebreak and `src.key` is pinned with `COLLATE "C"`.

69. **Blocks that were computed and thrown away, or never computed** (2026-08-28). Four of a kind, all "the schema declares it and no lane fills it": `Cover.vote_count` was a literal `0` while `ReadService.CoverVotes` sat with no caller, so the vote a reader had just cast never came back; the credit row `identity` was dropped by `creditGroupsFrom` and `repr.CreditEntry` had no field for it, which made `catalog.work.credits.suppressed` impossible to file from v2 (`role_id` is not published either, so the key cannot be rebuilt client-side) — the sibling of deviation 44's roster identity; `voices[].person_id` was declared on the shared `CreditName` schema and filled on neither the roster block nor the appearances face; and `repr.Appearance` carried no `identity` at all, so the same roster row was addressable from the work side and not from the character side. All four now project, with the person link following `link_visibility` exactly as the credit-name detail face does.

70. **`release_date` is a full date and `release_date_precision` is real** (2026-08-28). The catalog stores a fuzzy date — `partialISOFromOrdinal` yields `2024`, `2024-06` or `2024-06-15` — and v2 published it verbatim under `format: date` with the precision hard-coded to `"day"`. A year-only row shipped `"2024"`, which no date parser accepts, while claiming day precision, and a work releasing next year read `released`. The schema already said what to do: month dates sit on the 1st, year dates on January 1. Precision is now derived from the stored precision, the value is padded to match, and a date in the future reads `dated` rather than `released`. `Release.date` on the releases lane is **not** padded — that schema carries no precision field, so padding there would invent a day with no way to signal it; it is recorded here as a known partial value.

71. **The company graph declares its truncation** (2026-08-28). `LabelRelationGraph` walks at most 60 nodes and 4 hops and said so nowhere, so a family cut at the ceiling was indistinguishable on the wire from a complete one — the standing rule against silent caps, the same one deviation 38 applied to the embedded blocks. `CompanyGraph` gains `truncated`. It is not merely "the depth ran out": when the walk stops at the depth ceiling with a frontier left, one `EXISTS` asks whether that ring actually has an unvisited neighbour, so `truncated: false` means the graph is the complete connected family.

72. **Two counts and a query that meant something else** (2026-08-28). `works/{id}.series[].member_count` was a bare `count(*)` over `catalog_series_member` with no soft-delete, status, medium, claim-state or r18 predicate, so it disagreed with `series/{id}.work_count` for the same series while the spec says "members visible under the same NSFW gate"; it now comes from the same `workCountsFor(seriesWorkEdge)` the series faces use. `/v2/catalog/series?ids=5,5` returned two copies of row 5 because the series batch lane never consulted its `seen` map, unlike every sibling lane. And `credit-names?q=` was interpolated straight into `ILIKE '%' || q || '%'` with `NormalizeNameQuery` doing only `TrimSpace`: `q=%` returned a full page off an unbounded scan and `q=a_b` matched `axb`. Not injection — the value is still bound — but the caller's substring is now escaped and the pattern carries an explicit `ESCAPE`.

73. **`GET /v2/store/stats` no longer declares 502** (2026-08-28). It reused the purchase-link operation's error list, and `502 BAD_GATEWAY` is minted only by `storeErr`'s `ErrShortenerDown` arm, which only the link-minting path can reach. The stats face keeps 401/403/422/503; the minting face keeps 502.

74. **Every work search document must carry a `claim_state`** (2026-08-28). Deviation 67's unconditional `claim_state != 'hidden'` is a negated filter, and Meilisearch answers a negated filter with **zero hits and no error** when the attribute is absent from every document in the index — probed directly on v1.45: with one document carrying `claim_state` the field-less siblings come back, with none carrying it the same filter returns an empty page. `EntityDoc.ClaimState` is `omitempty` (the struct is shared with character/person/label documents, which have no claim state), so a `WorkDocInput` built without one produced a document with no such attribute and removed itself from every search; an index of them empties the whole works face silently. `BuildWorkDoc` — the only constructor of work documents — now normalises an empty `ClaimState` to `none`, which is what `model.ClaimStateKey` returns for an unclaimed work anyway. Production was never affected: `cmd/reindex-catalog` has always passed `model.ClaimStateKey(...)`, which never returns `""`, and the attribute has been in the work document since before 2026-08-09 with reindexes run since — it was the test fixtures that drifted from the production document shape, which is why the two guards are a unit assertion on `BuildWorkDoc` **and** a search over fixtures that never set the field. The rejected alternatives are recorded because each looks cheaper: dropping `omitempty` stamps `claim_state: ""` onto three unrelated document types, patching the fixtures re-creates the drift that hid this, and a positive list of the other five states silently omits the sixth the day one is added.
75. **The gate keys on what fiber matched, everywhere, from one helper** (2026-08-28). Deviation 48 fixed `catalogAuth` and `userAuth` and left six more sites reading the raw `c.Path()`: `catalog/handler/admin_gate.go` (a case variant falls to the `curation` branch), `apiv2/protocol/middleware.go` (skips the whole protocol layer), `protocol/limit.go` (skips rate limiting), `protocol/idempotency.go` (a different replay key), `middleware/rate_limit.go` (a separate limiter bucket per casing) and `protocol/headers.go` (no `Cache-Control` at all — the sixth, and the one the W1 leak actually went through). `routedPath` lived in package `handler`, which `protocol` cannot import, so the rule could not be shared and was instead missing in six places. It is now `pkg/routepath.Normalize`, a leaf package below all of them, and every site calls it. `CaseSensitive: true` (deviation 48) closes the case half at the router, but `StrictRouting` stays off — `cmd/oauth` registers `sites.Get("/")` — so the trailing-slash half is reachable today: `POST /v2/me/claims/` and `POST /v2/me/claims` routed to the same handler and took two different idempotency keys, which is one write running twice under one `Idempotency-Key`. The regression guard is a live replay through both spellings, not an assertion about the helper.

76. **Cache intent on /v2 is default-deny** (2026-08-28). `applyHeaders` stamped `private, no-store` on `/v2/me/` and `/v2/moderation/` only. That allowlist is narrower than the credentialed surface: all of `/v2/catalog/*` is application-key-gated and its bodies vary by site fence, nsfw capability and `claim_state` scope, yet declared no cache intent at all — so an intermediary was free to invent one, and one did. During the deviation-48 window Cloudflare cached `/v2/Catalog/works` and `/v2/Catalog/claim-events` 200s under a Cache Rule at `max-age=14400`, a value this origin never sets, one body carrying `actor_uid`. `Vary: Authorization` was already set and did not save us. Every /v2 response now declares an intent: the explicitly public lanes (`/v2/problems`, `/v2/vocabularies`, `/v2/catalog/schemas/*`, `/v2/catalog/openapi.json`) opt into `public, max-age=300`, and everything else is `private, no-store` because it said nothing. A third prefix was rejected as a fourth one waiting to happen. `/v2/news` is public but deliberately **not** in the opt-in set: nothing has measured its body as credential-invariant, and a wrong "public" is the failure being fixed. The rule reads `routepath.Normalize(c.Path())` (deviation 75), because a default-deny that still keys on the raw path is a default-deny with a hole in it.

77. **`/v2/me/proposals` honors `entity_type=`, `object=` and `entity_id=`, and refuses an unknown `state=`** (2026-08-28). `ListMyProposals` built `editing.ProposalFilter{ProposerUID, Limit, Status, BeforeID, Site}` by hand and set neither entity member, though `engine.go` has had both since the lane shipped and **all three consumers send them**: forum's `catalogclient/user_edit.go:229-234` sets `entity_type=catalog.work` **and** `entity_id`, moyu's `pkg/catalogv2/me.go:107-109` and letmoe's `infrastructure/catalogv2/me.go:141-143` each set `entity_id` alone. Neither parameter was declared either, so "existing proposals on this work" answered with the caller's proposals on every entity they had ever edited. The same hand-rolled block dropped an unknown `state=` on an `if ok {}` with no else and returned every state, while the public twin 400s `UNKNOWN_ENUM_VALUE` through the shared helper. Both die by routing this lane through `proposalQuery`, which the public and queue lanes already use. `entity_type=` (the editing-engine spelling `POST /v2/me/proposals` already takes in its body) and `object=` (the family spelling) name one filter; sending both with different families is 400 rather than an intersection. **`entity_id=` alone is accepted on this lane and stays 422 on the queue lanes**, deliberately: on the me lane every row is already fenced to one proposer, so an id that collides across families can at worst include the caller's own proposal, while on `/v2/moderation/proposals` naming one entity is the *authority* discriminant that admits an owner holding no review permission — an ambiguous id there is a hole, not a loose filter. `/v2/moderation/proposals` gains `entity_type=` too, because forum's single builder serves both paths and its family filter was being dropped on the queue as well.

78. **The claim and proposal decision responses carry the resulting state** (2026-08-28). `DecideClaim` returned `{object, id, decision, note}` and discarded the `From`/`To` that `ClaimActionResult` has always populated. `unban` has no fixed target — `claim_lifecycle.go` restores `priorState` — so forum hardcodes `to := "live"` (`user_claims.go:69-76`) and a moderator unbanning a claim that was banned out of `pending` is told it was published. `repr.DecisionRecord` **splits per route** into `ClaimDecisionRecord` and `ProposalDecisionRecord`, each carrying `from_state` (null when the subject had none) and `to_state`. The split is not cosmetic and is not optional: one record serving both routes can only carry the union of two disjoint state vocabularies (`none|live|draft|pending|declined|hidden` against `open|merged|declined|withdrawn`), and gate G14 refuses a string property that is in no class — the only honest class here is an enum, and a shared enum advertising the other route's values is exactly the defect D35 recorded when it split the decision *inputs* for the same reason. The old shared `decision` enum (`approve,decline,merge,ban,unban`) narrows to each route's own set as a side effect, which oasdiff does not flag: the removed values were never producible by the route that listed them. The proposal face fills the pair by **reading the proposal back** rather than deriving it from the verb, because deriving the outcome from the decision is the defect being fixed, not a shortcut worth copying.

79. **An amendment advances the proposal's validator** (2026-08-28). `editing.AmendProposal` created the `edit_proposal_amendment` row and never touched `edit_proposal`, while `proposalETag` is built from `edit_proposal.updated_at`. Reviewer A's `If-Match` therefore still matched after reviewer B amended, and the merge wrote B's `effectivePatch` while A believed they had approved their own read — the exact lost update the precondition exists to prevent (`driftedFields` only checks entity drift, not the amendment chain). The amend transaction now stamps `updated_at` with `UpdateColumn`, not `Update`, so GORM does not also auto-stamp the column it is being handed.

80. **The four proposal write operations send the ETag they declare** (2026-08-28). `createMyProposal`, `patchMyProposal`, `amendMyProposal` and `revertModeration` declared an `ETag` response header and left the field empty; huma skips empty-string headers and `protocol.applyETag` is GET/HEAD-only, so eight write operations declared the header and four never sent it. Every one of the four already holds the `*editing.Proposal` it would compute the validator from. A write that answers 201 and then requires a second GET to obtain the validator its own next call needs is a round trip the contract already promised to remove.

81. **The amendment response says what it appended** (2026-08-28). `POST /v2/me/proposals/{id}/amendments` answered a `ProposalRecord` whose `id` was the *proposal's*, with `seq` 0, `amender_uid` 0 and `note` set to the proposal's note — so a client could not learn the identity of the row it had just created. The re-read that follows the write already returns the amendment chain and was discarding it; the response now carries it in the `amendments` block, the same shape `include=amendments` publishes.

82. **`ids=` and `refs=` are refused where there is no batch read** (2026-08-28). The two parameters ride the shared `CollectionInput` onto every list operation, and four faces declared them, parsed them and had no code for them: `/v2/me/proposals`, `/v2/moderation/proposals`, `/v2/moderation/claims` and `/v2/me/news` (plus `/v2/me/claims` and `/v2/me/playtimes`, which has `work_ids=` instead). Because `q.Batch` was set, `finishList` also suppressed `next_cursor` and zeroed the limit, so `GET /v2/moderation/claims?ids=1234` answered 200 with the first 20 pending claims, no `missing[]` and no cursor. `collect.Spec` gains `NoBatch`, refused centrally in `Parse` exactly the way `sort=` is already refused when a collection declares no sort keys. Marked on the three specs that lack the lane (`ClaimSpec`, `NewsSubmissionSpec`, `PlaytimeSpec`) rather than on the many that have it: a wrong mark can then only over-refuse a named collection, never silently break the `ids=` hydration all three consumers run against the catalog lanes. No consumer sends either parameter to any of these six paths — checked against the query builders in all three repos, with the catalog lanes as the positive control that the search finds them where they exist.

83. **`fields=` is applied, once, where the ETag is computed** (2026-08-28). `collect.ApplyFields` had **zero production call sites**: `fields=` was declared on 40 operations, validated down to 400 `UNKNOWN_FIELD` on an unknown token, and then completely ignored — production returns the full 16-key work object for `works?fields=id`. It is honored in one post-response hook registered inside `protocol.Middleware`'s `c.Next()`, so the projection is already applied when `applyETag` hashes the body and the validator moves with the token set for free. `object` and `id` are always retained. The gate is **the operation's own declared parameter list**, taken from huma's document at startup, not the presence of the query string: projecting wherever `fields=` appears would honor it on the 48 operations that never declared it, `/v2/catalog/openapi.json` among them, trading an ignored parameter for an undeclared one. `fields=` absent is byte-identical to before, which is asserted rather than assumed. No consumer sends `fields=` today (positive control: they all send `include=`), so this is a promise being kept, not a behaviour change anyone is relying on.

84. **A collection that declares no facets rejects every facet** (2026-08-28). `collect.tokens()` skipped its allow-list entirely when the list was `nil` — `if allowed != nil && !contains(...)` — and `Facets` is the one `Spec` member that every specification except `WorkSpec` leaves unset. The result was measured in production: `works?facets=bogus_facet` correctly 400s while all seven entity list faces (companies, persons, characters, series, tags, traits, credit-names) answered 200 to the same token the spec promises is a 400 `UNKNOWN_FACET`. The guard is one character of logic — `nil` and empty now both mean "nothing is allowed" — and it is safe for `Include`/`Fields` because every specification sets those explicitly; the only `Spec{}` with neither is `ObjectSpec`'s `ok == false` return, which no caller reads.

85. **The search lane refuses `site=` and `platform=` instead of dropping them** (2026-08-28). `WorksSearchFilter` has no `Site` and no `Platform` member, so both parameters were accepted on `/v2/catalog/works` and silently discarded whenever the collection switched to the search index — and `facets=` alone is enough to switch it, which is how moyu and letmoe reach that lane. The answer was the unfiltered population. Neither is a filterable attribute on the works index (`WorksFilterableAttributes` in `search/index.go`), so making them work is a document-shape change plus a full reindex, not a parameter fix; until that is measured they are refused with 400 `MUTUALLY_EXCLUSIVE_PARAMETERS`, the same shape `owner_uid=` has carried on this lane since it shipped. No consumer combines either with `q=`/`facets=`/a search sort — checked in all three repos, with their `facets=` senders as the positive control. The registry lane still honours both.

86. **The three unbounded request arrays declare the shared batch bound** (2026-08-28). `POST /v2/me/playtimes` `items`, `POST /v2/me/claims` `refs` and `POST /v2/me/proposals/{id}/amendments` `unset` carried no `maxItems`, while `POST /v2/me/news` `work_ids` has declared 100 since it shipped — so the bound was an existing convention with three holes, and on the one operation whose entire contract is per-item partial failure the cap was a server surprise rather than a schema fact. Letmoe's `MintWork` sends `refs` with no chunking and forum forwards `unset` verbatim from an edit wizard; neither has a size bound of any kind. All three now declare `maxItems: 100`, and the convention is `collect.MaxBatchItems` plus a test that sweeps **every** `*InputBody` array property in the generated document, so the fourth one is caught the day it is added. Note the refusal for a request-body array is huma's 422 `VALIDATION_FAILED` with a JSON pointer, while the query-parameter batch lanes keep 400 `TOO_MANY_IDS`; that split is the API's existing one between body semantics and parameter syntax, not new drift.

87. **`If-Match` is required on the five operations that already reject its absence** (2026-08-28). Every `If-Match` header in the published document was `required: false` while `requireIfMatch` answers 428 `PRECONDITION_REQUIRED` on absence, so the document told generated SDKs the header was optional and the server refused every request that believed it. Letmoe is the live casualty: `catalogv2/me.go:155` takes an `etag` parameter its transport has no slot to send (`userDo` has no `If-Match` path) and its withdraw button is 428 on every click. The five are `patchMyClaim`, `patchMyProposal`, `amendMyProposal`, `decideModerationClaim` and `decideModerationProposal`. **`patchMyNewsItem` is deliberately not among them**: its `If-Match` is mandatory only for the withdraw transition and optional for a text edit, so `required: true` there would be a false statement — the count is five, not the six the header appears on. `spec-breaking.yml` flags all five as `request-parameter-became-required` and they are declared in `v2-openapi-breaking-ignore.txt`: this is a change to the *document*, not to the server, so no request that worked before stops working and none that failed before starts.

88. **The moderation claim queue lists every state it can decide, and its cursor carries the rows with no event** (2026-08-28). `PendingClaimsAfter` filtered `claim_state = pending` while the decision face acts on `live|draft|pending|declined` (ban) and `hidden` (unban), so **no** GET under `/v2/moderation/` could list a hidden claim and unban was reachable only by already knowing the work id. The queue now takes `claim_state=` (closed: live, draft, pending, declined, hidden) and still defaults to pending, so the widening is a parameter rather than a silent change of what the queue means. Two paging defects went with it. The watermark `(SELECT max(e.id) ... WHERE to_state = pending)` is NULL for a claim with no event in its current state, and `ORDER BY submitted_event_id ASC NULLS LAST` with a scalar `> before` cursor put those rows on page 1 and then made them unreachable — the comparison is NULL for exactly them — while the handler additionally emitted no `next_cursor` whenever a page ended on one. The key is now `(COALESCE(watermark, 9223372036854775807), work_id)` with a composite cursor, and the sentinel is inlined as literal SQL rather than bound because gorm's `Order()` understands only a string or a `clause.OrderByColumn` and **silently drops** anything else — a parameterised ORDER BY would have been no ORDER BY at all.

89. **`include_total` is the size of the collection, not of the page's remainder** (2026-08-28). `editing.ListProposalsWithTotal` and the moderation claim queue both counted a query that already carried the cursor predicate, so `total` shrank on every page of `/v2/me/proposals`, `/v2/moderation/proposals`, `/v2/catalog/proposals` and `/v2/moderation/claims` — contradicting deviation 10, which the sibling `user_claims.go` has always honoured. The count now runs on the filtered population and the cursor is added to the page query afterwards. Two findings that were *not* fixed are recorded here because both look like defects and cost a wave to disprove. **The 500 on every declared error set is huma's, not `collectionErrors`'**: `huma.Register` appends `http.StatusInternalServerError` to `op.Errors` for any operation that declares any error at all, so all 88 operations publish a 500 whatever that helper says, and removing it from the two compiled-in lanes was measured to change nothing in the generated document. **The "missing" 422 was never missing** for the same reason: huma appends it to every operation that takes a parameter or a body, which is 84 of 88 — the four without it are the four with no input parameters. Removing either would mean deleting a response huma injects, from a hand-maintained list of exceptions, which is the shape this file exists to avoid; the numbers are pinned by a test so the next reader checks them instead of the Go list.

90. **`/v2/news` declared a batch lane it never had** (2026-08-28). Deviation 82 marked `NewsSubmissionSpec`, `PlaytimeSpec` and `ClaimSpec` as `NoBatch` and missed `NewsSpec`. `ids=` and `refs=` ride the shared `CollectionInput` onto `/v2/news` too, `collect.Parse` set `q.Batch` and zeroed the limit, and `Catalog.ListNews` never reads `q.IDs` — so `GET /v2/news?ids=<a published id>` answered **200 with an empty `items[]`**, no `missing[]` and no `next_cursor`, which is worse than the page-1 answer deviation 82 was written about. `NewsSpec` is now `NoBatch`. The guard is `TestDeclaredBatchLaneIsHonouredOrRefused`, which drives `ids=<absent id>` at every one of the 26 operations declaring `ids=` and requires each to either refuse with 400 `INVALID_PARAMETER`/`parameter: ids` or answer 200 with `missing[]` present; the refusal set is a named list (10 today) so a face that stops refusing is a failure rather than a silent behaviour change. One face is unobservable in the fixture and named as such: `feedNoBatch("search")` sits behind the unbound-service 503 on `/v2/catalog/search`.

91. **`/v2/news` declared `include_total=` and never answered a total** (2026-08-28). Same face, same cause: `ListNews` built its page with `repr.NewList` instead of `finishList`, so it was the **one operation of the twenty-six declaring `include_total=` that answered no `total`** — and the forum's `newsclient.FeedQuery.values()` sets `include_total=true` on every request, so the omission was live. `news/service.FeedMeta` already computes the count over the same filter with no cursor predicate (deviation 89's rule), so the fix is one call behind `q.IncludeTotal`. The guard is `TestDeclaredIncludeTotalIsHonoured`, the sibling sweep of the one above.

92. **The contract walk sent no credential, so it only ever asserted the anonymous projection** (2026-08-28). `TestContractHitsEverySpecOperation` drove all 88 operations with no `Authorization` header; the credentialed contract had no test at all, and a gate that refused a valid key would have looked exactly like the surface working. `TestContractCredentialedArm` now walks the same app three times — anonymous, application key, user token — and requires every operation that answers 401 anonymously to open for one of the two credential kinds. It is "some credential opens it" and not "the key opens it" because an application key on `/v2/me` is a 401 by design; 78 of 88 operations are credential-gated and each opens for exactly one kind. The arm needs `liveUnlimitedStore`: three walks of mostly-401 from one httptest address blow the 120-a-minute auth-failure budget, and arms two and three came back 429 across the board — a comparison between two blocked runs.

93. **The live-read sweep was seventeen routes behind the route table** (2026-08-28). `TestLiveReads200` carried a hand-written list of concrete URLs; the document declares 71 GET operations and the list reached 54. Missing were `characters/{id}/appearances`, the whole news lane (`/v2/news`, `/v2/news/sources`, `/v2/news/{id}`, `/v2/me/news`, `/v2/me/news/{id}`), `claim-events`, `proposals` and `revisions`. The list is now templated and paired with `TestLiveReadsCoverEveryGet`, which requires every registered GET to be either swept (63) or named in `liveReadsNotSwept` with its reason (8 — four need a proposal/revision id the fixture does not mint, one needs a written playtime, and three need a service the live env does not bind). Being in both is also a failure. The substitution is longest-prefix and not `liveSubstitute`'s substring switch, which matches `/tags` inside `/v2/catalog/works/{id}/tags` and addresses a tag id as if it were a work.

94. **`embeddedCollectionPaths` checked six of forty collection faces** (2026-08-28). The one test proving collection parameters bind listed six paths by hand; the document declares 40 GETs carrying a `cursor`, so 34 — `/v2/me/news` among them — were never checked. The set is now read out of the document and classified into three shapes: 23 full `CollectionInput` faces, 14 `WorkSubInput` sub-faces, and 3 with an input of their own (`claim-events`, `proposals`, `revisions`), named with reasons. A face in none of the three fails the test. All 40 bind `limit` — the census found no new defect, which is the point of running it rather than reasoning about it.

95. **`REQUIRE_DB_TESTS` was a knob that lied, in 75 files** (2026-08-28). The flag exists so that a run which was supposed to have a database fails instead of skipping, and `dbtest.DSN()` implements it — but 75 of the 76 files reading `TEST_DATABASE_DSN` read `os.Getenv` directly and never reached it. Measured on the W2 branch: `REQUIRE_DB_TESTS=1` with no DSN printed `ok api/internal/platform/apiv2/handler 0.305s` for a wave of gate, fence, ETag and limiter tests that ran nothing. The two heaviest suites in this review, `catalog/service` and `catalog/handler`, were both in the set, so every "I ran it with the gate on" in this review rested on the DSN happening to be set. The fallback DSN is **two different defects wearing one costume**, and the difference is measurable rather than rhetorical. `origin/main` carries the literal at **62 sites**; `pg_hba_file_rules` on the development box returns `md5` for `local`, `127.0.0.1` and `::1`, so every local path authenticates by password.

- **58 sites carry `password=postgres`.** An explicit password overrides `~/.pgpass`, and under md5 a wrong one is rejected outright — measured through the same gorm/pgx driver the suites use: `failed SASL auth: FATAL: password authentication failed for user "postgres" (SQLSTATE 28P01)`. Those suites **cannot connect**, so they take the skip branch and print `ok`. Nothing ran.
- **4 sites omit the password entirely**, so `~/.pgpass` completes the DSN and they **do** connect. Same measurement, same driver: `CONNECTED, current_database()=kun_catalog_test`. They are `internal/jobs/entitylinks/db_test.go:28`, `internal/jobs/labelrelations/db_test.go:26`, `internal/jobs/orglabels/db_test.go:27` and `internal/jobs/releaselabels/releaselabels_test.go:29`. `kun_catalog_test` exists here, among 81 databases.

The credential-free shape is the more dangerous one **precisely because it succeeds**: a suite that skipped is at least visible in the runtime, while a green run that touched a database it was never assigned looks exactly like a green run that touched the right one — the iron-rule-14 breach, silent by construction. This is why `dbtest`'s header says *deliberately no default DSN* rather than *no default password*: the weaker rule would have blessed all four of these.

All 75 files now route through `dbtest`, the fallback literals are deleted, and the post-DSN refusals (unreachable server, failed migration) go through the new `dbtest.SkipMainf`/`Skipf`, which fail under the flag rather than exiting 0. Both directions are checked: nine packages across all four call shapes FAIL with the flag set and no DSN, and `go test ./...` with no DSN and no flags stays green, which is the `unit` job's contract.

**What `REQUIRE_DB_TESTS` still does not cover, by name.** The flag is now honest about `TEST_DATABASE_DSN` and about nothing else. Three families of service-gated tests remain outside it, and they are the whole of the 22 skips a full gated run reports — none of which ever came from the set swept above, because a `TestMain` that `os.Exit(0)`s emits no `--- SKIP` line at all:

- **`TEST_CATALOG_DATABASE_DSN` — 12 skips**, in `internal/jobs/catalog_image_refping_test.go` (5), `internal/jobs/labellogos/db_test.go` and `internal/jobs/personphotos/db_test.go` (7 between them).
- **`TEST_PG_DSN` — 3 skips**, in `internal/platform/auth/repository/{session_rotate,user_site_role_repository,registration_stats}_test.go`.
- **7 `"Requires mock repository implementation"` placeholders** in `internal/platform/auth/service/auth_service_test.go`, which are not service-gated at all.

The first two are the same defect shape in a different env var. They are deliberately **not** given the same treatment: `test.yml`'s integration job supplies neither service, so a hard failure would weld that job red — the 2026-08-02 outcome `dbtest` exists to prevent. What would have to be true is only that: CI provisioning a pre-migrated infra database and a catalog database, at which point routing them through `dbtest` is the same mechanical change. Until then, "`REQUIRE_DB_TESTS` is honest" means honest about one variable, not about every service a suite can need.

96. **The search suites shared one Meilisearch index prefix** (2026-08-28). `catalog/search` used `test_` and `catalog/service` used `test_svc_` against the one local instance, so two sessions running either suite at once shared every index and each test's cleanup `DeleteIndex` pulled the other run's corpus out mid-assertion. W4 made this load-bearing by removing the default host: a session that sets `MEILISEARCH_TEST_HOST` now inherits the shared prefix with it. `dbtest.SearchIndexPrefix` names indexes per process and `dbtest.SweepSearchIndexes` deletes them at the end of the run, because unique names without a sweep only trade the collision for a pile of dead indexes. Verified both ways: two concurrent copies of the search suite both pass with the per-process prefix and both fail with the prefix pinned back to `test_`, the failure naming `Index 'test_catalog_works' not found`.

97. **The `huma/v2 >= v2.39.0` floor in `CLAUDE.md` was never true** (2026-08-28). The note said a reader who "simplifies" the dependency back will break SSE. `go.mod` has pinned **v2.38.0 since the day huma was introduced** (d3fad0e9, 2026-06-22) and has never held another version; the module imports `huma/v2`, `adapters/humafiber` and `humatest` and **no** `huma/v2/sse` (positive control: `github.com/gofiber/fiber/v3` matches 123 times with the same command). The line entered in b53b39f4, a commit about *how to write comments*, as an illustration of the "invisible constraint" shape beside `merge_rehang.go`'s exclusions — which is a real example and still exists. The doc was the bug, not the pin: the example is replaced with a constraint this repo actually carries, huma dropping the query parameters of an unexported embedded input struct, which is why `CollectionInput` and `WorkSubInput` are exported and which has already cost this API two rounds of silently unbound routes (deviations 19 and 34).

98. **`/v2/news` declares and honours the four filters it was silently dropping** (2026-08-28). `Catalog.ListNews` passed a hard-coded empty `newssvc.FeedFilter{}` while the service's `FeedFilter` has always supported `Sources`, `Lanes`, `PublishedAfter` and `PublishedBefore`. The forum sends all four — `newsclient.FeedQuery.values()` sets `lane`, `source`, `published_after` and `published_before`, populated from user input by `internal/news/handler/news_handler.go` and the month/archive services — and because none was a **declared** parameter, `SkipValidateParams` dropped them without a word. Accept-and-ignore on a live public face with a known caller is the defect class this whole review exists to remove, so the four are now declared on `listNews` and wired through the existing filter. **This changes what the forum's 情報 page shows**, from the unfiltered feed to the filtered one it has been asking for since the face shipped: its lane tabs, its per-source views and its month archive have all been rendering the same unfiltered list, and they will start differing on the deploy that carries this. The change is the consumer's own expressed intent, not a new opinion about what that page should contain.

    Shapes follow what v2 already does rather than inventing new ones. `lane=` is the closed `news,column` vocabulary through the same `closedCSV` the works face uses for `content_limit=`, so an unknown lane is `400 UNKNOWN_ENUM_VALUE`. `source=` is comma-separated and **open** — its vocabulary is the `news_source` table, so an unknown key matches nothing rather than failing, exactly like `site=` on works — bounded at 20 keys because an open vocabulary with no bound is an unbounded `IN` list. `published_after=`/`published_before=` are RFC 3339 UTC instants via the already-tested `parse.DateTimeUTC`, **not** the `YYYY-MM-DD` of `released_after=`: `published_at` is a `timestamptz` the caller windows to the minute, and the one live caller already sends `time.RFC3339Nano`, which that parser accepts and which a date-only parameter would have rejected outright — turning a silent drop into a 400 for every request the forum makes. An inverted window is refused rather than served empty. All four are optional and additive; `oasdiff` reports no breaking change.

    The guard is `TestLiveNewsFeedFilters`, and its control is the half that matters: every arm asserts both what the filter **keeps** and what it drops, and `include_total=` over a narrowed population is asserted to be exactly 2 against a strictly larger unfiltered total. An empty result set is not evidence a filter ran — a filter narrowed to nothing would pass a drop-only test.

99. **The two proposal list lanes validate `fields=` against the proposal vocabulary** (2026-08-28). `/v2/me/proposals` and `/v2/moderation/proposals` parsed with `collect.ClaimSpec`, so `fields=` was the claim record's key set on a face whose items are proposals — bidirectionally wrong: `note`, `entity_id`, `entity_type`, `proposer_uid` and `decided_at` were `400 UNKNOWN_FIELD`, while `acted_count`, `product_work_id`, `last_event` and `display_name` were accepted and then projected away to nothing, which is deviation 83's silent-projection failure with the vocabularies swapped.

    Neither existing sibling fits, which is why this took a third spec rather than a one-word swap. `PublicProposalSpec` is the public transparency face and publishes no `patch`. `ProposalSpec` is the **detail** spec — `proposalInclude` uses it for `GET /v2/{me,moderation}/proposals/{id}` — and advertises `include=patch,amendments`, which these list lanes build with `proposalFrom` and never populate; adopting it would have traded one accept-and-ignore for two. It is also not `NoBatch`, so it would have opened a batch lane neither lane implements. `collect.ProposalListSpec` is therefore the proposal field vocabulary, an empty include set, the single `filed_desc` sort the shared `proposalQuery` builder actually applies, and `NoBatch` — so the refusal set the batch guard names is byte-identical before and after, which is asserted rather than assumed. No consumer sends `fields=` to these faces (positive control: the consumers that do send `fields=` send it to `/v2/catalog/works`, and every `fields`/`Fields` hit on the proposal faces is a response-body key, not a query parameter).

    **Left alone deliberately: `internal/platform/trust/**` is not gofmt-clean on `main`** — nine files, all pre-existing (verified against `HEAD`), all unrelated alignment. No gate runs gofmt, so this is invisible to CI; sweeping nine files in another track's area risks a conflict for no gain, and a whole-tree `gofmt -w` inside a test wave is exactly the unreviewable diff this file exists to prevent.

100. **The works list declared the detail face's whole include vocabulary and hydrated four blocks** (2026-08-28). `collect.WorkSpec()` was parsed by both `GET /v2/catalog/works` and `GET /v2/catalog/works/{id}`, so the list validated all eighteen tokens and `workFromListItem` answered four (`intros`, `companies`, `ratings`, `refs`). `include=tags,credits` was a **200 with neither block and no error**; ten tokens — `relations`, `releases`, `popularity`, `playtimes`, `series`, `platforms`, `screenshots`, `characters`, `engines`, `links` — did nothing at all; and `view=full`, which unions a twelve-token FULL_SET, emitted the same four. The published document said only "Unknown token is 400 UNKNOWN_INCLUDE", whose natural reading is that a known token is honoured, and deviation 10 lived in this file. A downstream consumer probed for a 400, got none, read this file, and shipped a per-work detail read behind concurrency 8 and a six-hour cache on its busiest page to recover what the list had accepted an ask for — an N+1 on the hottest page in the product, caused by the contract rather than by their code.

    The fix is split by what each token actually costs. `tags` and `credits` are **hydrated**: `loadWorkTags` was already batch-shaped (a subject slice in, a map out, two queries regardless of page size) and needed only an arm, and `WorkCredits` is widened into `workCreditsFor(ctx, []int64)` with the single-work path calling it with one id — a second batch copy would have grown a second implementation of the D9 identity projection and the D24/roster suppression predicate, which is the "third code copy" trap this repo has paid for before. Measured on `kun_catalog` before writing either: tags per work average 14.8 at the default spoiler ceiling, p99 88, max 261; credits average 6.0, p99 64, max 340 — so a 24-row browse page costs roughly 350 tag rows and 150 credit rows, and no truncation is needed or added. The other ten tokens are **refused**: `collect.WorkListSpec()` gives the collection its own `Include`/`FullSet`, so they answer the same `400 UNKNOWN_INCLUDE` any unknown token gets, through the existing check, and `view=full` on a list now means the full set that lane can serve.

    `titles` and `covers` stay narrower on a collection lane, and that is the contract rather than a remaining gap: `titles` elects `latin`/`localized` and `covers` elects the two cover slots — which is what puts the `sexual` grading on the base `cover`, load-bearing for letmoe's SFW gate. Both are on live consumer hot paths in exactly that shape (`WorkLoader.Brief` sends `include=titles,covers` on a 100-id batch; patch sends `titles,covers,refs,companies`; the forum sends `titles,covers,companies`), so emitting the detail face's full `titles[]` and `covers[]` arrays there would be a payload regression on every one of them, not a fix. The unbounded per-work galleries keep their sub-resources.

    `credits` is in `WorkListInclude` but **not** in `WorkListFullSet`, for the same reason it is not in `WorkFullSet` on the detail face: it is an explicit ask, not part of "everything".

    **What changes for a caller.** Additive: `include=tags` and `include=credits` now answer blocks, and `view=full` additionally carries `tags`. Refusing: the ten detail-only tokens 400 instead of returning 200 and nothing. No data a working request received before stops arriving — a token that produced nothing now says so. The three sibling repos were checked before the narrowing rather than after: the forum's list constants are `names,covers,labels` and `names,covers,refs` (renamed to `titles,covers,companies` / `titles,covers,refs` in `v2CatalogQuery`), patch sends `titles,covers,refs,companies`, letmoe sends `titles,covers` and `refs,covers`, and the forum's eighteen-token string is `v2CatalogDetailInclude["works"]`, which `v2DetailEntity` applies only to a two-segment path. None of them sends a refused token to a collection.

    The guards are `TestLiveWorksListHydratesTagsAndCredits` (list, `ids=` batch and detail must publish byte-identical blocks, and the blocks must be absent when not asked for), `TestLiveWorksListCreditsMatchTheSubResource`, `TestLiveWorksListRefusesDetailOnlyIncludes` (each of the ten is refused on both collections and still accepted on the detail face) and `TestLiveWorksListViewFullIsTheListFullSet`. At the service layer `TestWorksListCreditsAreTheDetailRowsBatched` pins that batching changes nothing but the round-trip count, including that one work's suppressed row cannot land in another's slice.

101. **The calendar had its own include mapper, and it never learned `titles`** (2026-08-28). `/v2/catalog/calendar` shares `workFromListItem` and `enrichWorkListItems` with the works list but translated tokens through `calendarWorksInclude`, which handled `companies`, `intros`, `ratings`, `covers` and `refs` and silently dropped `titles` — so `include=titles` on the calendar answered 200 with no `latin` and no `localized{}`, the two fields every card renders a Chinese name from, while the same token on the works list filled them. Two mappers for one shape is the defect; the calendar now calls `listWorksInclude` and `CalendarSpec` carries the same `WorkListInclude`/`WorkListFullSet` as the works list. The guard is `TestLiveCalendarHonoursTheListVocabulary`, which compares the calendar against the works list token by token over `WorkListInclude` rather than against fixture literals — one work must read the same through either collection, and both reads are taken together so an unrelated edit cannot decide it.

102. **`GET /v2/catalog/schemas/{object}` published only the detail vocabulary** (2026-08-28). The schema face is where a machine consumer discovers `include=`, and it answered `collect.ObjectSpec(object)` for both halves — which for `work` is now the detail face's eighteen tokens. Left alone, deviation 100 would have made this face hand a generator the tokens the collection refuses. `list_include` and `list_full_set` are added beside `include`/`full_set`; for every family but `work` the two pairs are equal, because those lists and details share a Spec, and `TestLiveWorkSchemaPublishesBothVocabularies` asserts both the equality and the one inequality.

103. **Listing `total` values are served through a 60-second in-process cache** (2026-09-01). Works list, labels/tags/engines/series, and the entity list faces all go through `taxonomyTotal`. That helper now caches by the full filter signature (table + WHERE clauses + bound args) for 60s, so `total` may lag writes by up to 60 seconds. Cursor predicates stay outside the key: the pre-existing "total counted before the cursor" property is preserved and strengthened — the total is now also stable across pages within the TTL.

104. **`GET /v2/store/prices/{id}` and `GET /v2/store/prices?ids=`** (2026-09-01). Storefront price quotes live in the store domain (`store_price_quotes` in the infra database), not the catalog registry. The catalog side only answers which exact live release-level DLsite/Steam anchors a visible galgame work has. **Amended 2026-09-28:** work-level exact anchors count too, so the Steam ids EG and Bangumi state about a title (and the ids VNDB lists on several editions of one title) are priced; see the Steam anchors wave below. Quotes are cached observations: a cold miss is fetched lazily, batched and coalesced per (storefront, region); the single-work face waits up to 1.5s, the batch face never waits. TTL is 6h, capped by a published sale end when that is sooner; a not-found row lasts 24h; a transport error writes `unavailable` for 15m so a down storefront is not hammered; a background loop refreshes rows requested in the last 7 days. The face is keyless (`v2Security` returns empty before the `/v2/store/` arm) and does not opt into `isPublicPath`, so Cache-Control stays the v2 default `private, no-store`. Visibility is the work-sub predicate minus nsfw: prices are content-neutral numbers, so an r18 work's quotes are served to everyone. Money is stored as int64 minor units (×100, including JPY) and published as a two-fraction decimal string (`amount`) plus ISO 4217 `currency`. FANZA/DMM and Getchu are out of this wave: the platform holds no FANZA affiliate credentials, and Getchu is HTML-only; anchors of a source without a fetcher are dropped and produce no quote row.

105. **Getchu joins the price face** (2026-09-05). Third storefront lane beside DLsite and Steam: `internal/platform/store/price/getchu.go` scrapes `https://www.getchu.com/item/{id}/` (the old `soft.phtml?id=` URLs 301 there), decoding EUC-JP and reading the cart block's tax-inclusive price plus the `定価` row's `税込` amount; discount is derived from the two, since Getchu publishes no rate. The page is served only with the `getchu_adalt_flag=getchu.com` cookie — a cookieless request is 302 → the age-gate attestation page, so the fetcher refuses redirects and turns them into loud fetch errors instead of parsing the gate page into `unavailable` rows. There is no batch endpoint: `Batch()=1` with a 2s gap makes the lane one page every two seconds, serial per the shared batcher. JPY only, `converted` stays empty (the Steam shape), region is `jp`. A dead item id is a clean 404 → not-found negative cache, which is common here: most of the ~14.9k release-level Getchu anchors are out-of-print titles whose cart says `ご注文の受付は停止中です` → `unavailable`. The anchor query in `public_store_anchors.go` now includes `'getchu'`; no config, no migration, no relay (Getchu serves the prod egress directly).

106. **Favorite folders become a catalog face** (2026-09-06). `/v2/me/folders` is nine operations — list / create / get / patch / delete on the folder, and list / batch-add / put / delete on its items — over two new tables, `catalog_user_folder` and `catalog_user_folder_item`. It is modelled on `/v2/me/playtimes` and not on anything in the forum: the forum and moyu each keep their own favorites table, and the point of putting the canonical store here is that a work id means the same thing in both. Caps are **200 folders per user** and **10,000 items per folder** (`model.FoldersPerUserMax` / `FolderItemsMax`), refused as 422 rather than silently truncated. `is_default` is single-holder per user and moves rather than toggles: setting it on one folder clears it on the previous holder, `is_default: false` is 422 (`ErrFolderDefaultOnly`), and the default folder cannot be deleted until the flag is moved — a client that could clear the flag could leave a user with no default and no way to name one. `visibility: public` is stored intent only; there is no public browsing face, and adding one later is additive. A work that is not `live` cannot be added (`ErrFolderWorkUnavailable` → 404), so a quarantined or absent id never becomes a membership row. **Spec is 2.12.0**, additive: 92 → 101 operations, three new schemas (`folder`, `folder_item`, the batch item). **This wave needs a migration**: `go run ./cmd/migrate catalog` against `KUN_CATALOG_PG_DATABASE` creates the two tables; the routes answer 503 `SERVICE_UNAVAILABLE` while `Catalog.Folders` is unbound, never a 500.

107. **The folder operations demand a scope, and the rest of `/v2/me` still does not** (2026-09-06). Every other `/v2/me` face gates on the person alone: any application the user has consented to may read their playtimes, because "the app is here with this person's token" was judged sufficient for data the person publishes anyway. Folders are not that — a folder is a private list, and "any consented app may call `/v2/me`" would hand the whole collection to every app the user ever signed into. `userAuth` therefore checks `folder:read` / `folder:write` (`folderScopeProblem`) for `/v2/me/folders` and everything under it, and for nothing else; GET and HEAD accept **either** scope, so a manager that only asked for write consent can still read back what it wrote, and every other method requires `folder:write`. Both join `selfServiceUserScopes`, so a self-service application can ask for them at consent. The gate reads `routepath.Normalize(c.Path())` for the same reason deviation 75 does — a gate keyed on the raw path is a gate with a hole in it. The refusal is 403 `SCOPE_REQUIRED` naming the missing scope, which is the only place on `/v2/me` that code appears.

108. **Re-adding a work to a folder does not touch `updated_at`** (2026-09-06). `PUT /v2/me/folders/{id}/items/{work_id}` is idempotent in the ordinary sense — the second call answers the stored row and creates nothing — and it is also idempotent on the **watermark**, which is the part that had to be decided rather than inherited. `updated_at` on a membership is the incremental-sync cursor (an `RFC3339Nano|work_id` keyset over `updated_at`, wrapped opaque per deviation 111), so a client that re-uploads its whole library on every launch — which is exactly what a desktop manager does — would, if the row were touched, move every membership to now and force every *other* client of that user to re-download the entire folder on its next pull. The upsert is `ON CONFLICT DO NOTHING` and the no-op branch re-reads the row instead of writing it; only a genuinely new membership bumps the folder's own `updated_at` and `item_count`. Deleting an absent membership is the same shape: 204, no row touched, no count moved.

109. **Folder memberships get their own merge-rehang statements, and these ones bump the cursor** (2026-09-06). The generic rehang in `workFacetStmts` repoints a facet's `work_id` from the retired id to the survivor; for `catalog_user_folder_item` that is wrong in three ways at once, so it takes three named statements instead. First, the unique key is `(folder_id, work_id)`, so a folder holding **both** sides of a merge would collide — the repoint is guarded by `NOT EXISTS` on the survivor in the same folder and the leftovers are deleted, per folder, so a user who had filed the duplicate and the original in one folder ends with one row and not an error. Second, the repoint sets `updated_at = now()` deliberately, against the invariant deviation 108 defends: a merge is precisely the case where every synced client **must** re-deliver the row, because the id it holds no longer resolves, and a membership that moved silently would leave every manager pointing at a retired work forever. Third, `item_count` is a stored counter and both of the first two statements move it, so every folder holding the survivor afterwards is recounted from `catalog_user_folder_item` rather than incremented — the merge is the one path where the delta is not knowable per folder. `merge_rehang.go`'s standing assertion is that every table referencing a merge-able entity is accounted for there by a statement or by a named exclusion; these rows are accounted for by the statements above, not by an exclusion.

110. **Two routes with an anonymous `Items []struct{…}` panic huma's schema registry at startup** (2026-09-06). `POST /v2/me/playtimes` declares its batch body as an inline anonymous struct slice, and writing `POST /v2/me/folders/{id}/items` the same way took the whole binary down at registration with `duplicate name: Item` — huma names an anonymous slice element after the field that carries it, so the second `Items` asks the registry to bind a name it already holds to a different shape. It is a startup panic, not a request-time error, so it fails every route at once and looks nothing like the two lines that caused it. The folder batch entry is the named type `folderBatchEntry`; the playtime one is left as it is, because renaming it would rename `PlaytimeBatchItem`'s request schema on a published spec for no gain. Any third batch face on `/v2/me` must name its element type.

111. **The `cur_` envelope goes on once, in the collection layer — 2.12.0 shipped the folder lanes putting it on twice** (2026-09-06; this entry replaces the one published with 2.12.0, which was wrong in both directions). `repr.List` publishes `pattern: ^cur_[A-Za-z0-9._~-]+$` on every `next_cursor`, and exactly two places apply it for the whole surface: `collect.Parse` strips it off the request, so a handler's `q.Cursor` is the **bare, already-decoded** keyset key, and `finishList` puts it back on the response. Every lane therefore reads and writes bare keys — `strconv.Atoi(q.Cursor)` for the search page number, `claimEventCursor`, `decodeRedirectInner`, the playtime lane's `RFC3339Nano|work_id`. The folder lanes were reviewed handler-locally, where a bare key assigned to `next` reads as a raw cursor going out, and were "fixed" before release by calling `collect.EncodeCursor` / `DecodeCursor` a second time. Decode-twice matches encode-twice, so it round-trips: `TestFolderCursorsAreOpaque` crawled green at `limit=1`, the `cur_` prefix was there, and only the bytes were wrong — `cur_` + base64 of `cur_` + base64 of the key. **The same review recorded that `/v2/me/playtimes` ships its key raw against the published pattern, and scheduled a wave to heal it. That was never true**: `finishList` has always wrapped it, and `TestLiveMyPlaytimesIncludeTotal` now asserts the emitted shape as the positive control the claim never had. 2.13.0 drops the second wrap; the folder lanes match their siblings and needed no legacy-cursor path, the face being two hours old with zero rows in production. The assertion that separates the two states is not the prefix — a double-wrapped cursor has it — but opening the payload: `requireOpaqueCursor` base64-decodes it and fails if the key is itself a cursor.

112. **A folder's `name` may be empty, and only the backfill can make one** (2026-09-06). `folder.name` carries `maxLength: 100` and deliberately no `minLength`, while `UserFolderService.Create` and `Patch` both refuse a blank name (`ErrFolderNameRequired`). That is not an oversight in either direction: a person naming a folder must name it, and the **default** folder was never named by anyone. The forum stores its default collections with `name = ''` — 6,656 of 6,879 — and renders the label from the owner's name at read time (`collectionDisplayName` → `${owner}的收藏夹`), so a name invented at import would freeze one viewer's language into every client's view of somebody else's folder. `cmd/import-favorites` therefore writes the empty name through, and clients must treat `name: ""` on an `is_default` folder as "unnamed, derive a label", not as a missing field. 10,230 of the 10,451 default folders the backfill produces are unnamed.

113. **The favorites backfill is re-runnable, and `catalog_user_folder_import` is what makes it so** (2026-09-06). `cmd/import-favorites` copies the forum's 7,598 collections (183,105 memberships), the forum's flat `galgame_favorite` table (129,735 rows, 98.8% of them already folded into collections by the forum's own July migration) and moyu's 59,890 flat rows into the folder tables. Re-running it must reuse folders rather than mint second copies, and `(owner_uid, name)` is not a key — three forum users hold two collections under one name — so each imported collection files a `catalog_user_folder_import` row keyed `(site, source_id)`. Four rules were adjudicated rather than inherited: (a) memberships keep the **source** `created_at`, and a work favourited on both sites keeps the earlier one and the later `updated_at`, because that column is the sync watermark of deviation 108 and must not travel backwards; (b) a flat favorite of a work its owner has already filed **anywhere** merges into the folder that holds it instead of appearing a second time in the default folder — the rule the forum used for its own fold, applied to both flat lanes so they cannot disagree; (c) a merged work is followed through `catalog_redirect` to its survivor, never skipped; (d) `moyu` ids resolve through the **exact** (`link_kind = 0`) vndb anchor only, since a probable anchor that lands a favorite on the wrong work is worse than one that does not migrate — 111 of moyu's 8,038 ids do not resolve (75 `pending-*` placeholders carrying 442 rows, 32 `wiki-<id>` which are catalog ids with a prefix and do migrate, 4 v-numbers with no anchor). Nothing in the schema keeps a user to one default folder, so the collection lane **adopts** a default a flat lane created earlier rather than landing a second one beside it. Rehearsed end to end against production snapshots: 11,172 folders / 243,543 memberships / 10,453 users, zero rows stamped at import time, `item_count` exact, one default per user, and multi-folder memberships identical to the source (2,214 pairs) — the import adds none of its own.

114. **The favorite count is a popularity row, and it is computed on read** (2026-09-07). `include=popularity` on a work now carries `{source: "nextmoe", metric: "favorites", value: N}` alongside the stored bangumi and dlsite rows, where `N` is the number of **distinct users** holding that work in any folder — a person who files the same work in three folders is one favorite, and the forum's `galgame.favorite_count`, which this replaces, counted the same way (`COUNT(DISTINCT user_id)`). Three things were decided rather than inherited. **It is not rolled up.** `catalog_user_folder_item` is the canonical favorites store, so a `catalog_work_popularity` row for it would be a second answer to a question the read path can already answer exactly; the playtime rollup in `jobs/userplaytime` exists because a median over per-user rows is genuinely a different computation, and a count is not. If this ever has to back `sort=popularity` it needs that treatment, and until then a stored copy buys only drift. **Private folders count.** The value is an aggregate over people and names none of them, excluding private folders would drop most of the imported corpus, and neither source table this replaces had a per-favorite visibility to honour. **It is emitted even when it is zero**, which no other popularity row is: every stored row is absent when its source publishes nothing, so absence there means unknown, while this count is always known and 0 means nobody. A client rendering "N people" would otherwise have to guess which absence it was looking at. **Spec is 2.14.0**, additive: no new operations, no new schemas, one new value in an open vocabulary. **Zero migrations.**

115. **Reading somebody else's folders is a new top-level family, and it is not `folder:read`** (2026-09-07). Deviation 106 shipped `visibility: public` as stored intent with no face to read it; `/v2/folders` is that face — `GET /v2/folders?owner_uid=`, `GET /v2/folders/{id}`, `GET /v2/folders/{id}/items`. Four things were decided. **The scope is `catalog:read`, not `folder:read`.** `folder:read` is the consent a person gives an application to read *their own* private lists (deviation 107); it says nothing about what its holder may see of other people, and requiring it here would mean an app needed a private-data consent to render a public page. **`owner_uid` is required**, so there is no platform-wide folder directory: a folder name is user-authored text on a public face, and an enumerable index of everyone's would be a new moderation surface nobody asked for — today you see someone's folders by going to their profile, and that is what this face reproduces. **The lane never widens for the owner.** A private folder is 404 here even to the person who owns it; `/v2/me/folders` is the face that knows about private folders, and a public URL whose bytes depend on who asked is a caching bug waiting to happen. It is 404 rather than 403 for the usual reason — a distinct refusal turns the id space into an oracle. **Items carry no editorial gate**, so `item_count` matches what the list returns; a caller that hides r18 applies its own gate when it hydrates the works, exactly as the forum already does over its own store. `folder.owner_uid` is new on the representation because a by-id fetch has to say whose folder it is — the same field the list face takes as its filter. **Spec is 2.15.0**, additive. **Zero migrations.**

116. **`contains_work_id` exists because the picker was reading 200 folders to answer one question** (2026-09-07). `GET /v2/me/folders?contains_work_id=` keeps only the folders that already hold that work. The add-to-folder picker asks exactly this on every work page, and without the filter a client had to page its owner's whole folder list — up to the 200-folder cap — and probe each one. It is one indexed join on `catalog_user_folder_item(work_id)`. It also gives the forum's `GET /galgame/{gid}/collections/mine` a one-call equivalent, which is what makes the collection cutover a like-for-like swap rather than a fan-out.

117. **Folders get a moderation face, because the cutover would otherwise drop one** (2026-09-07). `PATCH` and `DELETE /v2/moderation/folders/{id}` let a moderator rewrite or blank a folder's name and description, force it private, or delete it outright. This is not new capability: the forum has shipped `collection.edit_any` / `collection.delete_any` on its own collections all along, and moving the canonical store to the catalog without these two operations would have quietly retired a live moderator power over user-authored text that is now on a public face. Standing is `catalogPerm.Moderates` — the same union the rest of `/v2/moderation` uses. Two asymmetries against the owner's own operations are deliberate. A moderator **may blank the name**, which `UserFolderService.Create`/`Patch` refuse (`ErrFolderNameRequired`): the abuse being removed is usually the name itself, and choosing a replacement is the owner's to do — deviation 112 already has clients deriving a label for an unnamed folder. A moderator **may delete the default folder**, which the owner cannot: `is_default` is set by the folder's owner, so honouring it here would let anyone make a folder undeletable by marking it default. What a moderator may not touch is the folder's items — moderation acts on what a folder publishes, not on what somebody collected. `DELETE /v2/moderation/users/{uid}/folders` is the third operation and a different job: it is what an account deletion reaches for, removing every folder the account holds in one transaction and answering a receipt with the counts. The forum's purge has always deleted `galgame_collection` rows; without this the cutover would have left a purged person's collections sitting in the catalog with no face they could ever open again.

118. **A deleted folder used to leave its import provenance behind, and the next importer run would have written into the hole** (2026-09-07, found while planning the read cut, not yet realised in production — 0 orphans of 8,247 rows, the join verified against a positive control). `cmd/import-favorites` reads `catalog_user_folder_import` as "this source collection is already folder N" and does **not** check that N still exists: `importForumCollections` counts the collection as `FoldersReused` and writes its memberships straight at that id. Deleting a folder took its items but not its provenance row, so the first person to delete an imported collection would have armed the next re-run to write membership rows under a folder id nothing owns — invisible on every face, and still counted by the favorites popularity row of deviation 114. The row now goes with the folder on all three delete paths (`deleteFolderRows`, shared by the owner's delete, the moderator's, and the account purge), and `loadState` deletes anything already orphaned before answering, with a WARN naming the count. This was latent because the folder tables were five hours old when it was found; the read cut is what would have fired it.

119. **The news face lost the partner's own attribution text on the way to `/v2`, and 2.17.0 shipped a `410` the contract never declared** (2026-09-08). Three defects on one face, all of them things v1 or the spec already had.

    **`attribution` and `column_url` were dropped.** `news/dto.PublicNewsSource` carries four fields and its own comment says why they ride every item rather than the envelope: *"Attribution was the only condition Galgame 批评 attached, and click-through to the original was 月幕's; a consumer that renders a single item, or mixes sources into one stream, must still be able to honour both from the item alone."* `repr.NewsSource` shipped two of the four. The service loaded all four and the mapper threw two away, so the only condition either partner attached — 「可以，注明出处就行」, and the shape we promised for it was the reprint notice at the top of every item plus a link to the column index — stopped being expressible on the live face the day `/v1/news` became a tombstone. The notice is the partner's own sentence (`本条情报转载自 Galgame 批评的《Gal周报》专栏，点击标题可跳转至原文`), not a template a client composes, which is exactly why it has to be a field. Obligation 1 in `03 §2.4` now enumerates all four.

    **`lane` was a filter you could not read back.** Deviation 98 declared `lane=` on `listNews` and wired it through; `repr.NewsItem` has no `lane`. So a caller could narrow the feed by a fact the representation would not tell it — and the write face's `repr.NewsSubmission` has carried `lane` since D34, so the two faces disagreed about whether it exists. It is the source's own section label, not content: 月幕 serves `/open/topic/news` and `/open/topic/column` with an identical payload, and `lane` is the only thing that survives to tell them apart. Production is 4,585 `news` and 14 `column`.

    **The `410` was implemented and never declared.** 2.17.0 closed deviation 28 in `news/service/public.go` and `Catalog.NewsItem`, and left `getNewsItem` declaring `404, 503` with the description *"Withdrawn items are 404."* `contractWalk` cannot catch this: it asserts that a status it **observed** is in the declared set, and observing `410` needs a withdrawn row, which the credential-less walk has no database for. A mirror generating its client from the published spec therefore had no `410` branch while nine withdrawn rows sat in production — the precise failure obligation 3 exists to prevent, reintroduced one layer up. `TestNewsGoneIsDeclaredNotJustImplemented` asserts the declaration beside the behaviour, with the list face as the control.

    **Three fields were considered and deliberately left out**, and `03 §2.4` records why so the next wave does not read the omission as an oversight. `images[]` — 3,758 rows, all of them Galgame 批评's and none 月幕's, whose grant is `只取 preview message + banner image`; both partners' shape is click-through to the original, and publishing the full illustration set turns a pointer into a copy. That needs 雪阿宜's word, not a spec edit. `work_ids` — the table exists, the resolver was never written (the 12-news-feed charter says so), and `news_item_work` holds **0 rows**, so the field would be a permanent `[]` inviting downstream to depend on it. `publisher_uid` — the source-row-as-grant binding, a write-face fact with no read-side use; printing it on a credential-less face only exports the authorisation model.

    **Spec is 2.19.0**, additive: three response properties and one declared status, `oasdiff` reports no breaking change. **Zero migrations** — every column already exists and is populated.

120. **Per-work play state is its own resource, not a playtime field** (2026-09-08, spec 2.20.0, decision D38). `/v2/me/work-states` list/get/put/delete plus a 207 batch, backed by `catalog_user_work_state` — (actor_uid, work_id) unique, no client dimension. Two closed enums: `state` (`wish/doing/done/on_hold/dropped`, one-to-one onto Bangumi collection types) and a nullable `completion` (`one_route/main/all`), refused with `wish`. No scope, per the playtime precedent and the frozen-grant hazard behind deviation 107. PUT is whole-row replace: an absent `completion` clears it — the service writes SQL NULL through an untyped nil in `clause.Assignments`, because a typed `(*int16)(nil)` in a `map[string]any` is a non-nil interface and does not emit NULL. The batch input element is the named type `workStateBatchEntry` (deviation 110: another anonymous `Items []struct{…}` on `/v2/me` panics huma at startup). **Migration required**: `cmd/migrate catalog` creates the table (work FK ON DELETE CASCADE, like playtime's) and backfills only the deliberate v1 statuses — any finished→done, else dropped→dropped, else on_hold; playing(0) carries no intent (the v2 PUT has hardcoded it since the v1 retirement, and before that it was the form default) and does not migrate; `ON CONFLICT DO NOTHING` keeps re-runs from clobbering later explicit writes. The nightly aggregate joins `state = done` instead of reading the dead `catalog_user_playtime.status`; the 10–60000 minutes window and ≥3 reporters are unchanged. Work merges move state rows with the folder-item style custom move (`updated_at = now()` so incremental mirrors see the repoint); where a user holds state on both sides, the later-updated row survives.

## Stage 6 write

| Route | Bind |
|---|---|
| `POST /v2/me/playtimes` | 207 list of playtime-or-problem items |
| `POST /v2/me/work-states` | 207 list of work_state-or-problem items |
| `POST /v2/me/claims` | `work_id` → `Act(claim)`; else `refs` → `LookupEntityID` then claim or mint; else `site_work_id`, `field_values` and/or `released` → mint. Every mint is one `SubmitWork` call, `Trusted` from `catalog.claim.trusted` (wave R4 read `catalog.edit.trusted`; split 2026-09-09 so a site can grant "submissions land live" without edit automerge). `released` becomes one curated `catalog_release` row and rides the mint lanes only: with `work_id` it is 422, refs that resolve answer 409 — the same two refusals as `field_values`. A mint whose titles collide with live same-medium works is refused 409 `DUPLICATE_SUSPECTS` unless `confirm_duplicates` is set; the claiming lanes never reach that gate |
| `GET/PATCH /v2/me/claims/{id}` | `{id}` is catalog work id. PATCH `{state: live\|pending\|withdrawn}` + If-Match, one `Act` call each (publish / submit / withdraw) |
| `POST /v2/me/edit-images` | multipart `preset` + `file`; `cover`/`screenshot` map to the image service's `catalog_cover`/`catalog_screenshot` |
| `GET/POST /v2/me/proposals` | `editing.Engine` |
| `GET/PATCH /v2/me/proposals/{id}` | PATCH withdraw or amend; If-Match |
| `POST /v2/me/proposals/{id}/amendments` | `AmendProposal` + If-Match |
| `GET /v2/moderation/claims/{id}` | Site-fenced `ClaimByWorkID` |
| `POST /v2/moderation/claims/{id}/decisions` | approve/decline/ban/unban + If-Match; requires `catalog.claim.review` |
| `GET /v2/moderation/proposals` | open proposals, `SITE_NOT_BOUND` without a catalog site |
| `GET /v2/moderation/proposals/{id}` | site-fenced; `include=patch` adds `patch` + `effective_patch`; ETag feeds its own decision |
| `POST /v2/moderation/proposals/{id}/decisions` | merge/decline + If-Match |
| `GET /v2/catalog/revisions` `/{id}` | public, application key; `sort=recorded_asc` is the watermark shape; `include=diff` + `diff_base=` |
| `GET /v2/catalog/proposals` `/{id}` | public, application key; no `patch`, no `decision_note`; `include=amendments` |
| `POST /v2/moderation/reverts` | `revision_id` loads `edit_revision` then `Revert` |
| `GET /v2/moderation/snapshots/{object}/{id}` | `CurrentSnapshot` |
| `GET /v2/me/news` | Items with `submitter_uid = caller`, plus items under `news_source.publisher_uid = caller`, pending included. Keyset on `news_item.id` DESC |
| `POST /v2/me/news` | `SubmissionService.Create`. `source` defaults to `community` (any user, always `pending`, `catalog.news_submissions_per_day` quota); a partner source lands `pending`, or `published` when `news_source.auto_publish`. 201 + `Location` + full body + `ETag`. `Idempotency-Key` via the shared POST middleware |
| `GET /v2/me/news/{id}` | `{id}` is the news item id; carries the `If-Match` ETag |
| `PATCH /v2/me/news/{id}` | Pending or published: edits `title`/`summary`/`body`/`source_url`/`banner_hash`/`work_ids`; a published edit goes back to `pending` unless the source is trusted. Published: `{"status":"withdrawn"}`, `If-Match` mandatory (428 without) |
| `POST /v2/me/news-images` | multipart `file`; stored as the **news** image client under preset `news_banner`, `uploader_sub` = the central uid. 201 + `Location` + `news_image`. `catalog.news_image_uploads_per_day` per account |

`content_limit` on claim POST is not stored (no column on the claim row). Omit it.

News write specifics:

- **Zero schema change.** `upstream_category` and `banner_origin_url` are importer-only and are written as `''`; `news_item_work.confidence` is `0` (manual).
- **Re-moderation is inherited, not rebuilt.** `newsmoderate.Runner` selects `status = pending`, recomputes `NewsItem.Fingerprint()` (title + preview + lane, + body when non-empty) per row, and re-scores whenever no settled verdict exists for that exact digest. A pending text edit therefore re-enters the machine queue with no new code; a `source_url` / `banner_hash` / `work_ids` edit correctly does not.
- **`banner_hash` must be held under the news site** (since 2.38.0; it was a format check only before). After the format check, create and patch reference-ping the hash as the news image client; a hash that client's site does not hold is `422` `/banner_hash` `UNKNOWN_REFERENCE`. The ping is the same predicate the daily sweep applies, so "accepted here" and "kept alive later" cannot disagree. A patch that resends the stored hash unchanged is not pinged again.
- **Refping tolerates native rows.** `news/imagerefs` collects `banner_hash <> ''` and never reads `banner_origin_url`, so an API-submitted banner with an empty origin is inside the daily sweep. The sweep authenticates as the **news** image client and is site-scoped, which is why the only way to obtain a banner hash is `POST /v2/me/news-images`: bytes uploaded under a different site's client would `not_found` on every ping and rot at the image service's TTL.

## Stage 7–8 (this repo)

- **MCP** — `cmd/mcp` loads `GET /v2/catalog/openapi.json` (or `KUN_MCP_OPENAPI_PATH`) and registers one read-only tool per GET on `/v2/catalog`, `/v2/news`, `/v2/problems`, `/v2/vocabularies`. Tool name = operationId. `nmk_` keys only. G10 compares tool params ⊇ HTTP query/path params. Since 2026-09-13 it **re-reads that document every `KUN_MCP_SPEC_REFRESH_SECONDS` (default 300)** and installs the tool set it describes, so a v2 deploy no longer needs an mcp restart to be visible. It was a startup snapshot before, and the documented remedy — restart the container after a v2 deploy — was not reachable from the deploy UI: a redeploy runs `docker compose up -d`, which leaves an unchanged image `Running` and reports success. A fetch that fails or a document that does not parse leaves the tool set in force unchanged.
- **SDK check** — `internal/platform/apiv2/sdk` Go client compiles and hits problems/vocabularies/works. TypeScript twin is the portal docs-model + explore relay.
- **Portal** — `apps/developer` documents the v2 face from `docs/catalog/v2-openapi.yaml`, HTML problem pages at `/problems/{domain}/{kebab}`, vocabularies, design principles. Explore and landing relay `/v2`.
- **Keys** — `/v2` rejects `nm_live_` / `nm_test_`. Mint and rotate issue `nmk_live_` / `nmk_test_` with CRC32 for every tier (GA); rotation upgrades a v1 key to `nmk_`. v1 still accepts both generations (malformed `nmk_` rejected offline).
- **Edge** — `docker-compose.prod.yml` routes `Host(api.nextmoe.dev) && PathPrefix(/v2)` to catalog. Landing this branch on `main` deploys that router with the catalog image. The developer portal and MCP compose projects stay manual.

## Stage 9–10

- **9 GA — declared 2026-08-25.** Landed with it: `nmk_` minting opened to every dev tier (rotation of a v1 key returns `nmk_`), the portal preview banner and every preview qualifier dropped, `info.version 2.0.0` / `x-stability: stable`, and `docs/catalog/v2-openapi.yaml` added to the `specs=` list in `spec-breaking.yml` (G12). That last one is the whole gate: the file was already in the workflow's trigger `paths` but not in `specs=`, so oasdiff had never actually diffed it — a v2 spec that looked checked and was not. Default masks and the existing error-code registry entries are frozen from this date. Still open: notify the 17 owners.
- **10 v1 410** — Deprecation/Sunset counted from GA (2026-08-25), brownout, then `/v1/**` 410.

## Tests that exist

- Spec-driven: `TestContractHitsEverySpecOperation` hits every registered op; undeclared status fails.
- Gates G2–G16 on the generated OpenAPI document.
- Per-bind unit tests for mapping, unbound 503, auth 401, NSFW, cursor, schema `field_type`.
- Live DB: `handler/live_*_test.go` (requires track `TEST_DATABASE_DSN`). One 200 GET per bound read, write happy paths, then a spec walk against the live app.
- News write: `handler/live_news_test.go` over HTTP (source grant 403/422, POST→pending with `Location`/`ETag`/`no-store`, field-level 422, `Idempotency-Key` replay, pending edit, 428/412/200 on withdrawal, rejected terminal, cross-publisher 404) and `news/service/submission_test.go` at the service layer, which drives the **real** `newsmoderate.Runner` to prove a text edit re-enters the machine queue and a metadata edit does not.

Search 200 paths need OpenSearch — the live suites bind it via `KUN_OPENSEARCH_TEST_HOST` (OpenSearch is the search engine since 2026-09-01; Meilisearch retired 2026-09-02); with it unbound those ops return declared 503. The news tables are created in the same track database by `newsmigrate.Run`, so the news read and write faces are bound in the live tests.

When a test database is assigned, run:

`GOMAXPROCS=8 go test -count=1 -p 1 ./internal/platform/apiv2/... ./internal/platform/news/...`

A DB-backed package that "passes" in well under a second ran nothing: read the `-v` PASS counts, not the `ok` line.

## Wave R1 — v2 fills for the v1 retirement (2026-08-27)

Four new operations, and the last v1-only reads that had no v2 answer are gone.

| Operation | Notes |
| --- | --- |
| `GET /v2/catalog/claim-events` | The claim lifecycle log. `sort=recorded_asc` is the watermark walk a mirror or a reward cron reads; `site=`/`actor_uid=`/`work_id=` narrow it, `ids=` is the batch lane. Needs `claim_events:read` **on top of** `catalog:read` |
| `DELETE /v2/me/claims/{id}` | Deletes a draft the caller owns. A live or pending claim must be withdrawn to draft first (`PATCH state=withdrawn`). Soft-deletes the `catalog_work` row and writes **no** claim event, matching v1's executor. Keyed on owner uid, not site |
| `GET /v2/store/purchase-links/{product_id}` | v1 `/v1/store/purchase-links/:product_id` with RFC 9457 problems and no envelope |
| `GET /v2/store/stats` | v1 `/v1/store/me/stats`. The bearer *application* is the subject, so the path drops the `me/` segment that only made sense next to a user face |
| `GET /v2/store/prices/{id}` | Keyless cached storefront quotes for one catalog work. 404 if the work is not a live galgame; 503 if the price service is off. R18 prices are not fenced |
| `GET /v2/store/prices` | Batch `ids=` lane, at most 100. Unknown ids go to `missing[]`; never 404. Does not wait on a cold miss |

`claim_events:read` is **operator-granted, never self-service** (`selfServiceScopes`
stays `[catalog:read, store:read]`): events carry decline reasons and the
moderator uid behind every decision, which is a different disclosure than the
registry rows `catalog:read` buys. The gate is two-stage in `catalogAuth` —
`catalog:read` first, then the extra scope for that one path — so a key without
it gets `SCOPE_REQUIRED` naming the missing scope rather than a bare 403.

Read parity and hardening in the same wave:

- **`/v2/me/claims` returns what the service always carried.** `claimRecordFrom`
  dropped 9 of `UserClaimItem`'s 13 fields; `site`, `product_work_id`,
  `last_event` (id / from_state / to_state / reason / actor_uid / created_at),
  `first_acted_at` and `acted_count` are now published. The last three come from
  the actor aggregate, so they are present only when the row carries a last
  event — the moderation queue rows have no aggregate and omit the block.
- **`kind=` and filters on `/v2/me/claims`.** `submitted` (default) keeps works
  the bearer owns, `audited` the ones they reviewed but do not own, `all`
  everything they touched. `claim_state=` takes all six states here — this is
  the bearer's own history, not the public registry — and `site=` also scopes
  `first_acted_at`/`acted_count`.
- **`claim_state=` on `/v2/catalog/works` narrows to `none,live,draft`.**
  `pending`/`declined`/`hidden` are moderation-workflow states; v1 kept its
  pending queue behind a moderation gate and the first v2 cut left all six open
  to any `catalog:read` key. The queue is `/v2/moderation/claims`.
- **`owner_uid=` on `/v2/catalog/works`** requires `site=` (owner uids are the
  claiming site's own user ids, so they are ambiguous alone → 422
  `INCONSISTENT_WITH`) and is refused on the search lane with
  `MUTUALLY_EXCLUSIVE_PARAMETERS` — the search index carries no claim owner.
- **The moderation claim reads demand `catalog.claim.review`.** `ListModerationClaims`
  and `GetModerationClaim` only required a site-bound user token; only
  `DecideClaim` checked the permission. A plain user could therefore read the
  whole pending queue including decline reasons.
- **`POST /v2/me/claims` accepts `{site_work_id, display_name}`.** That payload
  used to fall through to the "work_id or refs is required" 422 — the only
  anchored-mint shape v1 offered had no v2 equivalent. An existing
  `(site, product_work_id)` anchor still returns `ALREADY_EXISTS` (409) from
  `SubmitWork`, unchanged.

Shape notes worth keeping:

- `store_stat.link_kind`, not `kind`: **G8 forbids a bare `kind` property**, the
  same rule that produced `image.cover_kind`.
- `store_stats.from_date`/`to_date`, not `from`/`to`: G8 wants one shape per
  property name and `FieldDiff.from`/`to` are untyped (`any`). The query
  parameters are still `from=`/`to=` — parameters are not properties.
- `GET /v2/store/purchase-links/{product_id}` declares 404 because **G4** requires
  it of any path-parameter operation. Nothing mints one: `product_id` is a
  DLsite number this service never resolves against a catalog, so an
  unknown-but-well-formed id still gets a link.
- Both store operations always send `Cache-Control: private`. Every response is
  keyed to the calling application; a shared cache holding one site's short
  links and serving them to another hands the clicks to the wrong site.
- One `store/service.Service` instance is shared by the v1 and v2 faces. A
  second one would mint a second alias for the same `(client, product)` pair and
  split the click count that settlement reads.
- **`GET /v2/store/stats` deliberately answers without the shortener**: only the
  purchase-links op requires `Configured()`. Stats reads the database and never
  mints, and v1's `MyStats` only required the service to exist — gating both ops
  on `Configured()` would take the stats read away from a deployment missing the
  shortener credentials, which is exactly the regression this wave exists to
  avoid. An unbound service (`Catalog.Store == nil`) is the one case both refuse.

Two new problem codes in a new `store` domain: `STORE_QUOTA_EXCEEDED` (403) and
`STORE_LINK_UNAVAILABLE` (502). The 502 is deliberate and has no fallback to a
bare affiliate URL — a raw aff link bypasses the click counter, which is the one
thing the de-duplication promise to DLsite rests on.

Edge and portal: `/v2/store` needs no new Traefik router — `infra-v2-pub` already
matches `PathPrefix(/v2)`. The portal relay allowlist gained `v2/store/`.
oasdiff against the GA baseline reports **0 error, 8 warning** (all
`response-property-enum-value-added`, from `claim.state` gaining `none` and
`problem_type.domain` gaining `store`), so no entry was added to
`v2-openapi-breaking-ignore.txt`.

## Wave R3 — the total v1 teardown (2026-08-27)

Wave R1 filled the last capability gaps; this wave deleted what they replaced.
The catalog binary no longer serves any v1 face.

Removed, by family:

- **public `/v1/catalog`** — the fiber group in `cmd/catalog`, every
  `public_*.go` handler, the spec twins `public_huma.go` +
  `public_huma_work_subresources.go`, the `/v1/catalog/openapi.json` route and
  `docs/catalog/public-openapi.yaml` (+ its breaking-ignore).
- **`/v1/playtime`** — the mount, the gate plumbing and `user_playtime.go`. The
  `UserPlaytimeService` stays: `/v2/me/playtimes` rides it.
- **`/v1/news`** — the group, `news/handler/public.go`'s `PublicHandler`,
  `SetupNewsPublicSpec` and `docs/news/public-openapi.yaml`. The parsing helpers
  the admin queue shares moved to `news/handler/params.go`; the news services and
  `/api/v1/admin/news` are untouched.
- **`/v1/store`** — the group, `store/handler/public.go`, its spec twin and
  `docs/store/public-openapi.yaml`. The store service, `dev.go` (the portal's
  owner-usage panel) and `/v2/store` are untouched, and both v2 store ops still
  ride the single shared `store/service.Service` instance.
- **S2S `/api/v1/catalog`** — `S2SAuth`/`authenticateBasic`/`enforceSiteBinding`,
  `s2s.go`, `read.go`, `edit.go`, `lifecycle.go`, `user_claims.go`, the huma API
  build, the root `/openapi.json` dump and `docs/catalog/openapi.yaml`.
- **user `/api/v1/user/catalog`** — `user.go`, `user_claims_face.go`,
  `user_edit.go`, `user_edit_reads.go`, `user_read.go`, `user_cover_votes.go`
  and `edit_images.go`.

Six prefixes now answer `410 Gone` from
`internal/platform/catalog/handler/retired.go`: `/v1/catalog`, `/v1/news`,
`/v1/store`, `/v1/playtime`, `/api/v1/catalog`, `/api/v1/user/catalog`. The body
is the house envelope with `code: 11`, the header is
`Link: <https://api.nextmoe.dev/v2>; rel="successor-version"`, and neither
`Deprecation` nor `Sunset` is sent — the face is gone, not deprecating. They are
mounted **after** the admin groups and after the v2 setup, because fiber matches
in registration order; `retired_test.go` proves the non-capture rather than
assuming it (`/api/v1/admin/catalog/*` reaches its permission gate, `/v2/catalog/works`
and `/v2/store/stats` still answer 401 problem+json).

The galgame tombstone (`internal/galgameapp/publicgone.go`) named `/v1/catalog`
as its successor, which would have become a tombstone pointing at a tombstone.
It now points at `/v2`.

Two follow-on removals the teardown forced:

- `catalog/service.WorkService` (and its `deriveAnchorRating`) had exactly one
  non-test caller, the S2S claim op. v2 mints through
  `ClaimLifecycleService.SubmitWork`, so the type is gone;
  `DeriveContentRating` and the shared `sourceRefR18` stay.
- devapi usage metering was wired into the v1 fiber groups only. Deleting them
  would have removed every writer of `developer_api_usage` and every
  `TouchLastUsed` call, leaving the portal's usage panel and each key's
  "last used" permanently empty with nothing failing. The recorder is now a
  `/v2` prefix middleware recording under the face name `v2`.

`nm_` v1 application keys were left in place as inert rows: nothing reads them
any more (only `/v1` accepted the prefix, and `/v2` refuses it with
`INVALID_CREDENTIAL`), and deleting them would take the owner's key list and
usage history with them. **This wave carries no migration** — no model, no DDL.

Plumbing that went with the specs: the `-catalog`, `-catalog-public`,
`-news-public` and `-store-public` arms of `cmd/gen-openapi`; the matching regen
lines and diff paths in `test.yml`; the four retired specs in
`spec-breaking.yml`; the catalog S2S arm of `openapi-types.yml` together with
`apps/web/shared/types/generated/catalog-api.ts` (apps/web never imported it);
the five v1 faces in `apps/developer/scripts/faces.mjs` with their `FACE_GROUPS`
table, `EDIT_EXCLUDED_OPERATION_IDS`, the per-operation auth override table and
their `EXPECTED_OPERATION_COUNTS` entries; the `v1/store/` entry in the portal
relay allowlist; and the generated per-operation Markdown twins under
`apps/developer/public/docs/{catalog,edit,news,playtime,store}`.
`docs/news/` and `docs/store/` held nothing else and are gone as directories.

Traefik/compose were deliberately **left untouched**: the v1 routers point at the
same catalog service that now answers 410 on those prefixes, so removing them
would turn a documented 410 into a 404 that names no successor.

## Wave R4 — `POST /v2/me/claims` carries the wizard's field map (2026-08-27)

R1 filled the capability gaps and R3 deleted v1, but one caller was left without
a lane: moyu's publish wizard. Its v1 call `POST /api/v1/user/catalog/works/submit`
handed an **editing-engine field map** straight to `SubmitWork` — multi-language
official titles, lang-less aliases, `olang`, an explicit content rating,
`display_nsfw` and a zh-Hans intro — and `POST /v2/me/claims` had nowhere to put
one. Every v2 mint was born with a display name and links and nothing else. This
wave adds an optional `field_values` object to the request body: additive, no new
operation (88 stays 88), no response change, **no migration**.

**The property is `field_values`, not v1's `fields`.** Gate G8 wants one shape
per property name, and `object_schema.fields` is already an array of
`schema_field` descriptors — `fields` as an object fails `TestG7toG16`, the same
rule that produced `cover_kind` and `from_date`/`to_date`. `field_values` is not
a coined name: `snapshot.field_values` already carries exactly this map, so
`POST /v2/me/claims {field_values}` mints the work that
`GET /v2/moderation/snapshots/work/{id}` answers with the same key. (`patch`,
the proposal faces' spelling of the same map, was the other candidate; it reads
as an edit to something that exists.)

`field_values` is a bare `map[string]any` in the schema on purpose. The accepted
keys are the service's whitelist (`editspec.submissionFields`), and duplicating
it in the huma input would be a second copy to drift. An unrecognised key answers
`VALIDATION_FAILED` with pointer `/field_values/<key>`, from
`editspec.SubmissionFieldError` — which `claimWriteErr` had never mapped, so
before this wave it would have escaped as a 500.

The lanes:

| Body | Result |
|---|---|
| `work_id` + `field_values` | **422** `VALIDATION_FAILED`, pointer `/field_values` |
| `refs` that resolve to a work, **with** `field_values` | **409** `ALREADY_EXISTS`, naming the anchor and that work's id; `suspects[]` carries the work |
| `refs` that resolve to a work, no `field_values` | claims it — unchanged |
| `refs` with no match, `field_values` | mints; the ref-derived URLs are unioned into `catalog.work.links` |
| `site_work_id` + `field_values` | mints anchored to the site's own id |
| `field_values` alone | mints — moyu's exact shape |

Decisions behind that table:

- **A ref that already resolves is 409, not a silent claim.** Without
  `field_values` the old behaviour stands. With them the caller asserted content
  for a work they believe is new, so claiming the match would answer 201 while
  dropping the whole map on the floor. The last-resort problem now reads
  "work_id, refs, site_work_id, or field_values is required."
- **A ref is looked up on releases too.** DLsite, Getchu, Steam and VNDB `r` ids
  hang on releases, so `refs` (here and on `GET /v2/catalog/works?refs=`) and an
  id typed into `GET /v2/catalog/works?q=` resolve to the release's work when no
  work carries the id itself.
- **The ref anchors survive a caller who also sends links.** The URLs derived
  from `refs` are unioned into `catalog.work.links` rather than replacing or
  being replaced by the caller's list, deduped on the exact URL string. They are
  what `SubmissionAnchorsOf` turns into the identity anchors a later submission
  is recognised by, so losing them to a caller-supplied `links` would make the
  mint unrecognisable to its own retry.
- **`display_name` resolution.** Top-level `display_name` wins and is written
  into the map; otherwise `field_values["catalog.work.display_name"]` must be present;
  otherwise the existing `/display_name` required problem. The map's display name
  is only a **seed**: inside the same transaction `applyTitles` runs after
  `olang` and rewrites `catalog_work.display_name` to the official title in the
  work's `olang`. That is `ApplyWorkFields`'s standing behaviour and was v1's
  too — the wizard sends the zh-Hans name first with `olang: ja`, and the work is
  born under its Japanese title.
- **An explicit `content_rating` is honored.** When
  `field_values["catalog.work.content_rating"]` is present `DeriveContentRating` is
  skipped entirely: the field goes through editspec and stamps curated
  provenance, where the derived value is written straight to the column with no
  stamp so the weekly releasemeta lane can still correct it. When it is absent
  the derivation is exactly what it was.
- **The trusted fast lane came back.** v1 computed
  `catperm.Resolver.Can(roles, EditTrusted)` and passed it as
  `SubmitWorkParams.Trusted`, which mints `live` instead of `pending`; v2's
  `CreateClaim` never set it, so an editor holding `catalog.edit.trusted` lost
  the privilege by moving to /v2. It is now set on every mint lane. v1 also
  required `!isThirdPartyClient`; that half is **not** reproduced — see below.
  Since 2026-09-09 the lane reads its own key, **`catalog.claim.trusted`**:
  on the single `catalog.edit.trusted` key the forum could not grant its
  moderators "submissions land live, edits still queue" — the same key also
  switches edit automerge (`AutomergeTrusted`) and `ProposeTrusted` reachability
  across every site. The code bundles grant admin/ren both keys, so nothing
  changed for them; the editing engine's `TrustTier` still reads only
  `catalog.edit.trusted`.
- **A sliding-window write quota, since 2.23.0.** Every claim-shaped write —
  the mint, `claim`, `submit`, `publish`, `withdraw` — is counted per actor over
  `catalog.write_quota_window_hours` (default 24) and refused `429
  QUOTA_EXCEEDED` past `catalog.claim_writes_per_day` (default 100), or past
  `catalog.claim_writes_per_day_trusted` (default 500) for a holder of
  `catalog.claim.trusted`. `POST /v2/me/proposals` has the same pair,
  `catalog.proposals_per_day` / `_trusted`, keyed on `catalog.edit.trusted`.
  **The cap is on the action, not on a role**, and that is the point: minting
  needs no permission at all — only a user token bound to a catalog site — and a
  mint that lands `pending` is already in the default public works list and
  search, both of which filter `hidden` and nothing else. `catalog.claim.trusted`
  only chooses `live` over `pending`; without it the owner still reaches `live`
  in two more calls (`PATCH state=withdrawn`, then `PATCH state=live`, both owner
  actions with no permission key). A quota gated on the permission would have
  capped nobody. The counter is `catalog_claim_event.actor_uid`, which every lane
  including the mint already appends to, so there is no new table and no new
  write. A moderator's own decisions land in that same count, deliberately: a
  runaway is a runaway whichever lane it came from, and measured decision volume
  is about one a day against a limit of 500. `0` is an emergency stop for that
  tier, not a disabled limit — there is no "unlimited" value, only a high one.
  Defaults were chosen against the measured floor: over 323 contributor-days
  since 2026-08-05, claim writes per contributor per day ran p50 1 / p90 6 / p99
  17, all-time max 31; proposals over 182 contributor-days ran p50 1 / p90 4 /
  p99 17, max 17.
- **The document admits every null the server sends, since 2.23.1.** Two
  defects, both invisible to huma's own validator and both caught by a
  downstream standard JSON Schema validator. A pointer-to-struct field without
  `omitempty` was published as a bare, required `$ref` while the code sent
  `null` (ten fields: `NewsItem.banner`, `NewsSubmission.banner`,
  `Work.cover`/`banner`/`claim`, `WorkCharacter.image`/`figure`,
  `PriceQuote.list`/`current`, `StorePurchaseLinks.campaign`); it is now
  `anyOf: [{$ref}, {type: null}]`, decided from the Go type. A nullable enum
  was published as `type: [string, null]` with an `enum` that had no `null`, so
  `null` failed the `enum` keyword on 23 properties (`Image.sexual`/`violence`
  on every image, `Person.gender`, `Work.release_date_precision`, …); `null` is
  now listed. The wire did not change. Gate G18 holds both from the Go types,
  and a test validates marshalled `repr` values with a standard validator
  against both the fixed and the unfixed document. `CalendarList.meta`, which is
  always present, stopped being a pointer so it stays required and non-null.
- **Field errors a client can localise, since 2.24.0.** `errors[]` items carry
  `params` keyed by `reason` (`max_length`, `min_length`, `minimum`/`maximum`,
  `max_items`, `min_items`, `allowed`), and `GET /v2/problems/reasons`
  publishes each reason's `param_names`. The shape is the kungal forum's
  `/api/v1` one verbatim, so a client decodes both with one type. huma's own
  validation failures now map to their exact reason: before this, every one
  was `INVALID_FORMAT`, so a title over its `maxLength` said `INVALID_FORMAT`
  although `TOO_LONG` existed, and a `REQUIRED` body error pointed at the
  parent object instead of the missing property. `TOO_FEW_ITEMS` joins the
  reason registry (no v2 schema uses `minItems` yet; it keeps the platform to
  one reason table).
- **`Idempotency-Key` has an in-flight state, since 2.24.0.** The middleware
  used to read, run the handler, then write, so a retry that overlapped the
  first request (the weak-network retry the header exists for) ran the handler
  twice. It now claims the key with a pending record (`SETNX`, 2 minutes)
  before the handler runs; an overlapping retry answers `409
  IDEMPOTENCY_REQUEST_IN_PROGRESS` (platform domain; the forum had it in its own
  domain first). A 5xx, 429 or panic deletes the claim so the client may retry.
  A record without the `pending` member is a completed one, which is what keeps
  the records written before this deploy replaying. Keys over 255 bytes are
  `400 TOO_LONG`. Every `/v2` POST now declares the header and a `409`; none
  did before, so no generated client could send the key.
- **`DELETE /v2/me/playtimes/{work_id}` deletes only the calling app's row,
  since 2.24.1.** Playtime is keyed `(actor_uid, work_id, client_id)` and PUT
  writes only the caller's row, but DELETE matched `(actor_uid, work_id)`, so a
  user withdrawing on one app erased what every other app had reported for that
  work. It now also matches the token's client id. GET still answers the
  largest minutes across apps, so after one app deletes, GET keeps answering
  from the others. No rows were lost: at the fix every production row was
  kungal's.
- **Page mode on the two search-backed collections, since 2.29.0.**
  `GET /v2/catalog/works` and `GET /v2/catalog/search` take `page=` (1-based,
  `page × limit ≤ 10000`, exclusive with `cursor`/`ids`/`refs`). The response
  omits `next_cursor`, always carries `total`, and carries `total_relation`
  (`eq`; the enum also has `gte` because the forum's page collections can
  emit it). On works, `page=` selects the search lane like `q=`/`facets=` do.
  This is a named exception to B17, not a second platform style: these two
  collections are served by the search index, which pages by `from + size`
  and counts exactly, and their cursor already carried a page number. The
  forum's `/galgame` paginator forged that cursor (`cur_` + base64 of a page
  number, plus `facets=` to force the search lane) because no page mode
  existed; it should switch to `page=`. Every other collection stays
  cursor-only.
- **`released` is accepted since 2.21.0** (it was deliberately absent through
  2.20.x — no caller had ever sent it). The v1 shape returned: `{y, m?, d?}`
  becomes ONE curated `catalog_release` row on the minted work, because a fresh
  work has no release row for a `catalog.release` proposal to edit.
  `ErrSubmitInvalidDate` maps to 422 with pointer `/released`.

On the third-party half of v1's trusted condition: v2 has no notion of a
third-party client anywhere in `apiv2`, and site binding is **not** structurally
first-party-only. `ctxSite` is filled from `Options.LookupSite`, which in
`cmd/catalog` is `clientRepo.FindByClientID(clientID).CatalogSite` with no
first-party check, while third-party-ness is the independent column
`oauth_clients.owner_user_id`. Nothing in the schema forbids a row from carrying
both. What does hold is that **no code path can produce that row**: the only
writer of `owner_user_id` is `devapi.SelfServiceService.CreateApp`, which never
sets `catalog_site`; `devapi.AdminService.UpdateAppConfig` cannot write
`catalog_site`; and `site/service`'s first-party client creation does not set it
either. A third-party app with a catalog site can only be made by an operator
editing the column by hand. The guard would also not be a privilege boundary on
/v2: `patchMyClaim` lets a claim's owner move `pending → withdrawn → live`
(publish requires ownership, not a permission), so the same actor reaches `live`
in two more calls with or without `Trusted`. Adding the check would mean
widening `Options.LookupSite` to carry the client's owner, for a fence that is
already open next door.

## Wave — the changes feed is the display-axis mirror channel (2026-08-28)

Downstream mirrors of the editorial display verdict (`content_limit`) had no
declared change channel, so both the forum and moyu fell back to a nightly full
sweep — ~300 requests over ~7.8k rows to learn about a handful of editor flips.
The forum's code carries the lament verbatim: *"There is no feed for that field
— the claim-event feed carries claim state only — so a full sweep is the only
way an editor's flip reaches the local lists."* The channel already existed:
`GET /v2/catalog/changes` keysets `catalog_work` on `(updated_at, id)`. This
wave declares it, and closes the two holes that stopped it from being usable.

**Spec is 2.1.0.** Additive only: one optional response property, one longer
operation description, zero new operations (88 stays 88), **zero migrations**.

**Hole 1 — disappearances were invisible.** `PublicService.Changes` filtered
`deleted_at IS NULL AND status = live`, so a work that left the population left
the feed too and downstream kept the dead id until its next sweep. The
population is now every galgame row, with `gone = (deleted_at IS NOT NULL OR
status <> live)` computed per row and rendered as an **optional** `gone`
property — present only when true, following the repr package's pointer +
`omitempty` house style. `gone` is now exactly the complement of the works face:
the `ids=` lane serves live, non-deleted works regardless of claim state. The
widened query still rides `idx_catalog_work_updated_id` (a full index on
`(updated_at, id)`); EXPLAIN on the 229k-row dev catalog shows the same Index
Scan as before, with one fewer filter.

**Hole 2 — the one retirement write that did not bump.** `retireSource` in
`merge_execute.go` set `status = merged, site = NULL, product_work_id = NULL`
without touching `updated_at`, and the GORM soft delete that follows writes
`deleted_at` only — so an executed merge retired an id in total silence. It now
carries `updated_at = now()`. Every other recurring writer of the promised axis
was audited and already bumps: `editspec.applyWorkColumn` (GORM `Model.Update`,
`display_nsfw` / `content_rating`), the claim lifecycle's `Model.Updates` on
`catalog_work`, `releasemeta`'s rating lane (explicit `updated_at = now()`),
survivorship's claim move (explicit `now()`), importers (INSERT-only for these
columns), and `repository.TouchWorks` for every subresource write. The
survivorship merge of `display_name` / `olang` writes through
`tx.Table("catalog_work")`, which has no schema and therefore no auto
`updated_at` — it is covered because `ExecuteMerge` appends the target to
`TouchWorks`.

**What is promised, and what is not.** Claim state, the display axis and
existence surface here by contract. Covers, tags, titles, intros and ratings
surface best-effort — most of those writers touch the work as well, but no
touch-audit was done for them and the feed does not promise them.

Consumer recipe (bootstrap from an empty cursor, hydrate `ids=` in ≤100 batches
with both gates open, `gone` → drop, redirects → repoint, `NULL` cache column
means not-synced-yet and passes): [01 §8](./01-service-and-contract.md).

## Wave — the instruments (2026-08-28)

The four waves before this one fixed the API. This one fixes the tests that were
supposed to have caught them, so the findings are mostly about the shape of the
checks rather than about the surface. Four API defects fell out of building the
checks and all four are one shape — a parameter declared, parsed and then
ignored, or validated against the wrong vocabulary. Three are on `/v2/news`
(deviations 90, 91 and 98) and one on the proposal list lanes (99). The last of
them changes what a live consumer page renders, which is recorded in 98 rather
than left for the next reader to rediscover on deploy day.

**Spec is 2.2.0.** Additive only: four optional query parameters on `listNews`
(deviation 98) and its longer description, zero new operations (88 stays 88),
zero schema or response changes. `oasdiff` 1.21.0 reports "no breaking changes"
against `origin/main` and the other eight specs report "no changes detected".
The `listNews` MCP tool grows the same four parameters, so the **mcp container
must be restarted after the deploy** or it serves the pre-bump tool signature.

Three hand-maintained lists that a growing route table had already outgrown are
now derived from the document and guarded, each with a named exclusion list
carrying reasons: the live-read sweep (deviation 93), the collection-binding set
(94) and the batch-lane contract (90). The pattern is the one the repo doctrine
asks for — the list is the contract, and what is deliberately out of it says why.

**Zero migrations.**

## Wave — the works list answers what it accepts (2026-08-28)

Deviations 100, 101 and 102. One defect in three places: the collection faces
of the work family declared the **detail** face's include vocabulary. The works
list validated eighteen tokens and served four, the calendar translated through
a second mapper that had never learned `titles`, and the schema face published
the detail list as if it were the only one.

This is the same class the five preceding waves were written against — a
parameter declared, parsed, validated and then answered by nothing — and it is
the first one a consumer paid a production cost for rather than reporting from a
reading. Moyu's browse page carries a per-work detail read behind concurrency 8
and a six-hour in-process cache, on the site's busiest page, because
`include=tags,credits` answered 200 with neither block. That read becomes one
request on the deploy that carries this.

**Two halves, deliberately unequal.** `tags` and `credits` are hydrated, because
both are batch reads and the page cost was measured before either was written
(tags average 14.8 rows per work at the default ceiling, credits 6.0). The ten
tokens a list cannot serve in batch are refused through the collection's own
`Spec`, so they answer the existing `400 UNKNOWN_INCLUDE` instead of 200 and
silence. `titles` and `covers` keep their narrower collection meanings, which
three live consumers depend on in exactly that shape and which are now written
into the operation description instead of into this file only.

**Spec is 2.3.0.** Additive: two response properties on `object_schema`
(`list_include`, `list_full_set`), longer descriptions on `listCatalogWorks`,
`listCatalogCalendar` and `getCatalogSchema`. Zero new operations (88 stays 88),
zero request-schema changes. `oasdiff` 1.21.0 reports "no breaking changes"
against `origin/main`.

**One behaviour change a caller can see beyond the additions:** the ten
detail-only tokens now 400 on `/v2/catalog/works` and `/v2/catalog/calendar`.
The three sibling repos were enumerated before the narrowing, not after, and
none of them sends one; the eighteen-token string in the forum is its
`v2CatalogDetailInclude["works"]`, applied only to two-segment detail paths.

**Zero migrations.**

## Wave — the credit-role registry gets a face (2026-09-03)

Credit groups publish `role_key` and nothing answered what a key was: the
registry (`catalog_role`, ~231 live rows) had no route, so an editing client
made users hand-type integer role ids. `GET /v2/catalog/roles` and
`/v2/catalog/roles/{id}` mirror the engines lane — keyset cursor, `ids=` batch
lane — with two deliberate absences: `refs=` is not resolved (role has no
`catalog_external_ref` entity type; unknown refs land in `missing[]`, the
series precedent) and there are no work counts (`catalog_credit.role_id` is
unindexed and this face must not force an index for a picker).

**The incident the wave surfaced:** `CreditGroup.RoleKey` and
`NameCreditRole.RoleKey` declared pattern `^[a-z][a-z0-9_]*$` while 189 of the
231 live registry keys violate it — 39 are CJK (原画 alone heads 11,937 live
credit groups) and others start with a digit. Every real credit response was
already contradicting the published spec; a client that validated against it
would have rejected most of production. The pattern is removed and the docs on
both fields now say the key is not always ASCII.

**Spec is 2.5.0.** Additive: two new operations (90 → 92), one new `role`
schema, zero request-schema changes, and the `RoleKey` pattern removal — a
constraint loosening, not breaking.

**Zero migrations.**

## Wave — the schema face declares value shapes (2026-09-04)

`GET /v2/catalog/schemas/{object}` listed fields but said nothing about their
values: an editing client saw `field_type: enum` with no token set, `list`
with no element shape, and could not tell a nullable scalar from a required
one. Every `editing.FieldSpec` now carries an optional `ValueSpec` — the
declarative twin of its `Validate` closure — mirrored on the wire as
`vocabulary` / `base` / `nullable` / `element{type, members[]}`. Metadata
only: nothing reads it on the write path, so honesty rests entirely on the
editspec gates (`TestSchemaValueSpecCompleteness` fails on an undeclared
enum/list unless it sits on a named exclusion list with a reason;
`TestVocabularyTokensPassValidators` pushes every declared vocabulary through
the real validator, string tokens or integer codes with both out-of-range
ends; `TestScalarNullabilityMatchesValidators` probes `Validate(nil)` on
every scalar).

**The incident the wave surfaced:** the first draft of the contract said
"the wire carries the token's 0-based index in the vocabulary's published
order" — and `gender` / `blood_type` are 1-based, because their models
reserve 0 for null. A bare index contract would have made those two
vocabularies undeclarable (or worse, declared and off by one). The contract
is now `base + index` with `base` explicit on the wire, defaulting to 0.

Four vocabularies joined the registry so declarations could name them:
`olang` (49 language tags), `release_lang` (olang plus six release-only
codes, derived from the same slice so the union rule has one copy per side —
an internal editspec gate asserts the vocab and validator sets stay equal),
`platform` (47), and `intro_lang` (the closed 4-set intro languages). Their
values carry empty descriptions — a language name does not need prose — and
the vocabularies-zh coverage gate now skips empty sources instead of
demanding a translation of "".

**Spec is 2.6.0.** Additive: no new operations (92), new always-present
`vocabulary`/`base`/`nullable` properties and an optional `element` on the
schema field, four new vocabularies.

**Zero migrations.**

## Wave — the mint asks before it makes a duplicate (2026-09-05)

`POST /v2/me/claims` hard-blocked a mint on two collisions — the
`(site, product_work_id)` claim key and an exact source anchor — and let a
title collision through, filing it as a match candidate *after* the row
existed. That is the right answer for the machine reconciliation lane, which
judges with dates, refs and labels the submitter never sends, and the wrong
answer for a person who is about to create the second copy of a work that is
already there: nobody told them, and the receipt they never see is worked by
somebody else weeks later.

`SubmitWork` now runs a pre-mint gate inside the same transaction, after the
claim/anchor checks and before the insert. It folds the submission's
`display_name` and every `catalog.work.titles` string and matches them against
live works of the same medium; any hit aborts the transaction with 409
`DUPLICATE_SUSPECTS`, naming the works in `suspects[]` (`id` + `display_name`,
at most 8 — the answer is a confirm prompt, not a census). Nothing is written.
Re-sending the same body with `confirm_duplicates: true` mints exactly as
before, and the post-mint receipt still files the pairs as pending candidates:
confirming is the submitter saying "these are different works", not a verdict
that ends the reconciliation.

The folding and the eligibility floor are the detector's own SQL —
`WorkTitleFoldSQL` (NFKC lower, every whitespace rune including U+3000
removed) and `WorkDupeNormEligibleSQL` (≥4 runes, or exactly 3 CJK-unified
runes, so `PC版` and `abc` never gate anything). Sharing the expressions
rather than restating them is the point: a gate that refuses a mint the
detector would not have flagged, or lets through one it would, is worse than
no gate. The medium filter comes from the same lane — the cross-media import
deliberately mints an adaptation under the same title, and those are never
duplicates of each other.

Only the mint lanes reach the gate. `work_id`, and `refs` that resolve to an
existing work, are claims: there is no new row to be a duplicate of.

**The trap the wave surfaced:** the service suite's shared `submitFields`
fixture gives every submission the same zh-Hans alias title, so once the gate
existed, every fixture in the file was a duplicate of every other. The three
lanes in `TestSubmitWorkIssuedIdempotency` that deliberately re-send one title
through another door now go through `ConfirmDuplicates` — they are anchor
assertions, and routing them around the gate instead would have meant weakening
it to keep a fixture green.

**Spec is 2.7.0.** Additive: no new operations (92), one optional
`confirm_duplicates` request property on `createMyClaim`, one new problem code
`DUPLICATE_SUSPECTS` (409, domain `me`) and the optional `suspects[]` it
carries on `Problem`.

**Zero migrations.**

## Wave — the schema face says how an enum is carried (2026-09-05)

The previous wave published `vocabulary` and `base` on every field of
`GET /v2/catalog/schemas/{object}` and still left the wire encoding of a
scalar enum undiscoverable. `catalog.work.content_rating` and
`catalog.release.kind` take an **integer** (`base` plus the token's index in
the vocabulary's published order); `catalog.work.olang`,
`catalog.character.lang`, `catalog.release.lang` and
`catalog.release.platform` take the **token string** itself. Both looked
identical on the face — `field_type: enum`, a vocabulary, `base: 0` — so an
editing client had to guess, or probe the write face and read the 422. List
element members never had the problem: member `type` is `int` for the coded
ones and `enum` for the token ones.

`editing.ValueSpec` gains `Coded bool`, and the face publishes it as
`encoding: "int" | "token"`, present exactly when `vocabulary` is set. Four
FieldSpecs declare `Coded: true` — `content_rating`, `release.kind`, and
`character.gender` / `character.blood_type` (the two 1-based ones). No mirror
field on `ElementMember`: `type` already discriminates there, and a second
declaration of the same fact is a second thing to keep in step.

**The inference became an assertion.** `TestVocabularyTokensPassValidators`
used to *infer* string-coding by trying every token against the validator and
watching what stuck; it now reads the declaration and checks both directions,
so a lying `Coded` fails. A token field must accept every token, reject an
unknown token, and reject `Validate(float64(base))`; an int field must accept
every code in range, reject the first code past either end, and reject
`Validate(tokens[0])`. `TestSchemaValueSpecCompleteness` adds the two
coherence rules: `Coded` needs a vocabulary to index, and a nonzero `Base` is
meaningless without `Coded`.

**Vocabulary order, stated out loud.** A vocabulary's published order is
contractual **only** where it is read as `int` — there the wire value *is*
`base + index`. Under `token` encoding the order is presentational and may be
sorted for display. This came up on `platform`, which publishes `wiu` before
`win` (label-sorted) while the validator's accept set lists `win` before `wiu`
(a map literal, which has no order at all). Nothing contractual disagrees —
`platform` is token-encoded — but until now no document said so, and a client
reading the two orders side by side had no way to know which one it was
allowed to depend on.

**Spec is 2.8.0.** Additive: no new operations (92), one optional `encoding`
property on the schema field.

**Zero migrations.**

## Wave — the SFW face stops serving vandalized art (2026-09-05)

The default cover face used to show whatever legacy-wiki upload happened to be
graded safe — for pure R18 titles that was a hand-censored derivative (black
bars, white-block erasure, sticker overlays), because every official cover is
explicit and the round-1 scan skips `sexual >= 2`. The remediation replaces
those rows with first-party **blurred stand-ins**: a new `censored` source
(registry id 21, open `sources` vocabulary) whose bytes are derived from the
work's best explicit official art by collapsing it through a 24px intermediate
— a color-field ghost with no recoverable detail, safe for crawlers and
content raters.

**The election ladder, in order:** real safe art → (R18 opt-in only) real
explicit art → the censored ghost. The ghost fills **only the portrait slot**
and only when nothing else may: it never competes inside the main scans, so it
cannot shadow the explicit cover an R18 viewer should get, and it cannot
outrank real safe art. The banner keeps the real-art → screenshot ladder and
may stay null. `origin` on a slot gains the third value `censored` (WARN-level
per oasdiff, not ERR — additive on an already-open reading).

Stand-ins are pre-staged by `cmd/backfill-censored-covers`, whose candidate
gate judges the world as if the wiki-lineage rows (`curated`, `upscale`) were
already deleted — so ghosts land while the curated covers still serve, and the
face flips with no blank window when the deletion runs. `imagegradesync` lists
`censored` as never-refined: its `sexual=0` is true by construction, and a
grader that saw through the blur would blank the face the stand-in exists to
fill.

**Spec is 2.10.0.** Additive: no new operations (92), one enum value on
`origin`, one `sources` vocabulary value.

**Zero migrations** (the new source row seeds through the ordinary catalog
migrate).

## Wave — the catalog read surface takes either credential (2026-09-06)

A desktop manager (Tauri / Wails) that ships to users has nowhere to keep an
`nmk_` key: the binary is on the user's machine, `strings` reads it out, and a
leak is the developer's key with the developer's quota being spent by someone
else. Until now that was the only credential `/v2/catalog` took, so the advice
was "put a backend of your own in front" — which is not advice a client-only
application can follow.

`/v2/catalog/**` now accepts **an application key or a user access token**, and
the token must carry `catalog:read`, which joins `selfServiceUserScopes` so a
self-service login app can ask for it at consent. `/v2/store`, `/v2/me` and
`/v2/moderation` are untouched.

**One request, one credential** (refs/api-v2 D1) survives intact. The gate
dispatches on the single `Authorization: Bearer` value's own prefix: `nmk_` is
an application key, anything else is a user token. There is no second header,
and no fall-through — a key that fails its lane is refused, never re-read as a
token, or a revoked key would get a second reading it should not have.

Two catalog paths deliberately stay key-only, in the document as well as in the
gate: `GET /v2/catalog/claim-events`, whose extra `claim_events:read` is
operator-granted and has no consent form a person could tick, and everything
under `/v2/store`.

**Rate limiting** reuses the `u<uid>` bucket deviation 47 built: a user token on
the catalog face counts against that person's own `100/min + 10,000/day`
default, **pooled across every application they have authorised**. Per-`(client,
uid)` buckets were considered and rejected — that would make "register three
applications" a way to triple a person's quota. An application key still wins
over a uid when both are somehow present.

`UserIdentity` grows `Scopes`, read from the access token's own `scope` claim;
nothing else about token lookup changed, and there is no second validator. The
catalog lane and `userAuth` set the same Locals through one `applyUserIdentity`,
because the limiter reads `user_id` and would otherwise see a user bucket on one
face and the anonymous per-IP one on the other.

Tokens issued before this wave do not carry `catalog:read`, and nothing
grandfathers them: the user re-consents once.

**Spec is 2.11.0.** Additive: no new operations (92); 46 catalog operations gain
`userToken` as a second, alternative security requirement (an OR, never an AND)
and say so in their descriptions. oasdiff reports no breaking change.

**Zero migrations.**

## Wave — the folder domain gets its three missing reads (2026-09-09)

The patch site (moyu) filed three gaps against the folder domain, all of the
same shape: the canonical store holds the answer and no face publishes it.

| Operation | The gap it closes |
| --- | --- |
| `GET /v2/me/folders/holdings` | **Batch membership.** A calendar page shows ~24 works and the only membership question available was `GET /v2/me/folders?contains_work_id=`, one work per request: the page's p99 was four round trips deep and the client cached a shape it could not invalidate. `work_ids=` takes up to 100 and answers `{work_id, folder_ids[]}` per held work |
| `GET /v2/folders/holders` | **Notification fan-out.** "Who follows this work" had no face at all, so the downstream job was running off a hand-exported list dated 2026-09-06 and every folder created after it was invisible. Answers distinct `owner_uid`s, cursor-paginated |
| `GET /v2/moderation/users/{uid}/folders` | **The purge had no preview.** `DELETE /v2/moderation/users/{uid}/folders` reported its counts only after it had run, so a moderator confirmed a deletion whose size they could not see |

**`folder_holders:read` is a new operator-granted scope**, registered exactly the
way `claim_events:read` is: a constant in `devapi`, absent from
`selfServiceScopes` (which stays `[catalog:read, store:read]`), a two-stage check
in `catalogAppKeyAuth`, and `[]string{securityAppKey}` from `v2Security` so the
published document says key-only as well as the gate. Nothing in the portal may
offer it as a tick-box — the answer is somebody else's private collection, not a
catalog row, and there is no consent form on which a person could grant it.

**Holders answers uids and nothing else.** No folder ids, names, visibility or
counts: any of those turns a fan-out lane into a walkable "who favourited what"
index. Private folders are deliberately *in* the answer — the whole point is to
reach the person who is waiting to hear about the work, and a holders list built
from public folders alone would look healthy on every display face while
silently dropping most of its audience. That is also why the s2s credential is
the fence rather than the visibility flag.

**A user token on `/v2/folders/holders` is 403 `SCOPE_REQUIRED`, not the 401
`INVALID_CREDENTIAL` `/v2/catalog/claim-events` answers.** The token is valid;
what it lacks is a scope only an application can hold. A 401 tells a client its
token expired, and a client that believes that refreshes — forever, against a
token that was never the problem.

Ownership on the reverse lookup is read from `catalog_user_folder.owner_uid`
through a join, not from the denormalised `catalog_user_folder_item.owner_uid`:
the folder row is the only authority on who owns a membership, and this lane's
callers page people rather than render a list.

The two new paths sit in front of their parameterised siblings in `Setup`
(`registerFolderHoldings` before `registerMeFolders`, `registerFolderHolders`
before `registerPublicFolders`) — fiber matches routes in registration order, so
the other way round `/v2/folders/{id}` swallows `holders` and answers 400 for a
folder id that was never an id.

`/v2/me/folders/holdings` declares only `work_ids`: no `cursor`, `limit`, `ids`
or `refs`. A batch-only lane that declared a pagination vocabulary it never reads
is the same defect `Spec.NoBatch` exists to prevent, one parameter family over.

**Spec is 2.22.0.** Additive: three new operations (113 → 116), two new schemas
(`folder_holding`, `folder_holder`). oasdiff reports no breaking change.

**Zero migrations.** Both tables and the `work_id` index the reverse lookup needs
(`idx_catalog_user_folder_item_work_id`) already exist.

## Wave — the blurred stand-in stops standing in for works that have real art (2026-09-13)

The 2026-09-05 ladder promised the `censored` ghost fills the portrait slot
"only when nothing else may". The code kept that promise. The data did not:
**961 kungal claims sat on the SFW shelf with no safe cover art at all**, so
the ghost was the only thing the election could return — to every viewer, in
both modes. Readers saw a blurred stand-in where the work had a perfectly good
official cover, and no reader setting could reach past it.

The gate itself is not the defect. `allowSexual` is
`nsfw && effectiveDisplayNSFW(...)`, and its second term is the claiming site's
own shelf — the presentation contract, which is what a cover face should
honour. What was missing is that the contract has a precondition nothing
enforced: **a work can only be presented as SFW if something safe exists to
present.** These 961 could not satisfy it.

Opening the gate on the reader's axis instead was measured and rejected. Only
481 SFW-shelf works carry both safe and explicit art, so the change would have
reached few works — but for those it would have put explicit art in the banner
of entries the site had deliberately shelved SFW, silently overriding an
editorial decision to fix a data defect.

The repair moved the 959 r18 members off the SFW shelf (`display_nsfw` true;
kungal claims 13,759 → 14,718 on the NSFW shelf). They are the same population
as the 9,590 explicit-only works already shelved NSFW, split by accident: same
sources, 1.31 vs 1.11 real covers on average. The two non-r18 findings were
left alone — an all-ages work whose only cover art is graded explicit is more
likely mis-rated than mis-shelved, and moving it hides the wrong thing.

**`cmd/audit-cover-shelf` keeps the invariant, as a cron and not a write-path
guard.** `sexual` is written asynchronously by the nightly image grader, so a
re-grade can turn a work's last safe cover explicit with nobody touching
`display_nsfw` — there is no write to hang a check on. The job runs at 17:00
CST, two hours behind the grader; `-fix` repairs the r18 findings, a non-r18
finding raises exit 3 and alerts, and `-max-fix` refuses a runaway rather than
emptying the SFW shelf when a grader breaks.

The packaging kinds the election skips moved to `model.PackagingCoverKinds` /
`model.IsCoverArt`. The audit has to classify covers exactly as the election
does, and a second hand-maintained copy of that list would have let a future
packaging kind clear a work whose only "safe" row the election refuses to
elect.

`content_limit` reaches OpenSearch only through `cmd/reindex-catalog`, so the
repair was live on the SQL list faces at once and invisible to search until a
reindex ran — by hand here, and nightly at 06:10 CST thereafter.

The ghost keeps its place on the ladder. After the repair it can fire only for
a work with no real cover art at all, which is the case it was built for; its
16,334 rows stay, because they are the only thing standing between that case
and a blank card.

**Spec is unchanged.** No face, parameter or schema moved.

**Zero migrations.** The repair is a data UPDATE against `kun_catalog`, not a
schema change.

## Wave — the SFW shelf stops being a promise nobody checks (2026-09-14)

The 2026-09-13 repair emptied the class and the daily audit was supposed to
keep it empty. It did not have to wait long: on 2026-09-14, before the cron had
run even once on schedule, four more works had arrived, work 208100 among them
— r18, claimed, `display_nsfw = false`, and owning exactly one real cover,
graded explicit. The SFW shelf elected the blurred `censored` ghost, and because
`allowSexual` is decided by the **shelf** and not by the viewer's mode, nobody
in either mode could reach the real cover.

**The write that produces this is the claim, and that is why 2026-09-13 could
not reconstruct it.** An unclaimed work takes its shelf from `content_rating`,
which an r18 game cannot get wrong; claiming it swaps that for `display_nsfw`,
whose default is `false`. `catalog_claim_event` dates all five: 211105 at
09-13 17:13 and 217049 at 17:17 — both after that day's sweep ran at 14:42 —
then 222397 at 09-14 02:54, 208100 at 05:30, and 229339 at 07:34, this last one
while the fix was being written. Not one of them has a revision, a cover write
or a re-grade to find it by: the covers of 208100 and 229339 have not been
touched since July and 09-06 respectively. Roughly eight claims a day reach
this state, and a daily audit leaves each of them up to twenty-four hours on
the wrong shelf.

**The shelf is now derived, not asserted.** `catalog_work.cover_art_all_explicit`
answers "does this work own electable cover art, all of it explicit?", and
`model.WorkShelf.NSFW` reads it first: a work in that state is on the nsfw
shelf regardless of what its site declared. The column is maintained by a
statement-level trigger on `catalog_work_cover` (insert / update / delete /
truncate) and is read-only to GORM (`->;-:migration`), so neither a forgotten
writer nor a stale `Save()` can put the work back.

**A trigger, and not a guard in Go, because the writers cannot be enumerated.**
Sixty-odd `cmd/` binaries write cover rows and the nightly grader rewrites
`sexual` long after any request has ended; the 961 works found on 2026-09-13
are what enumerating them produces. `ALTER ... AFTER UPDATE OF sexual` is not
available — Postgres answers *transition tables cannot be specified for
triggers with column lists* (SQLSTATE 0A000) — so the update trigger fires for
every cover-row update and leans on an `IS DISTINCT FROM` guard to write
nothing. A flip bumps `updated_at`, because the display axis is mirrored
downstream through `GET /v2/catalog/changes` and a flip that does not bump
leaves every mirror stale forever.

**This is not the age axis returning through a side door.** `DisplayLimitKey`
still answers `sfw` for a claimed r18 game with safe cover art — 47,336 of them
on production the day this shipped — which is the whole reason the two axes are
separate (deviation, doc 106 §38: a downstream that gated on the rating
collapsed its indexable surface from 6,117 works to 599). What the new clause
refuses is only the unsatisfiable case. Measured against production 2026-09-14,
the backfill flips 16,329 rows and **exactly one work changes shelf** — 229339,
claimed twenty-five minutes before the measurement. The backfill bumps
`updated_at` for that one and leaves the other 16,328 alone: they already
resolved to nsfw through the rating or through `display_nsfw`, and replaying
them through the changes feed would float works that did not move to the top of
every recently-updated face.

**`cmd/audit-cover-shelf` changes job.** The state it used to repair is
unreachable, so it now verifies the derived column instead — it recomputes the
predicate from the cover rows and reports any row the trigger missed, which
`-fix` repairs in both directions. Its second finding class is unchanged and is
the one a derived column cannot answer: a work whose every cover is explicit
yet is not rated r18 is either mis-rated or mis-graded, and both are editorial.
The flags, exit codes and cron wrapper are untouched.

The two implementations of the axis — `model.WorkShelf.NSFW` and
`displayLimitNSFWSQL` — are cross-checked over the whole input space (five
claim shapes × three ratings × two editorial values × three cover states, 90
works) rather than over a table of interesting cases, and the sfw branch is
written as the negation of the nsfw one rather than as a second expression.
Deleting the new clause from the SQL copy turns that test red at 54 rows
against 36.

**Migration required**: `go run ./cmd/migrate catalog` against
`KUN_CATALOG_PG_DATABASE`. It adds the column, the function and the four
triggers, then backfills. **Run it before the deploy** — the read path selects
`cover_art_all_explicit` and GORM would otherwise scan a missing column as a
zero value, putting every work back on the shelf its site declared.

**Reindex required after the deploy**: `content_limit` reaches OpenSearch only
through `cmd/reindex-catalog`, which runs nightly at 06:10 CST.

## Wave — a work page asks once (2026-09-24)

The kungal forum hit the per-user short-window bucket (`u<uid>`, 100 a minute)
three times on 2026-09-24, each time for one signed-in person: a browser
restoring about twenty detail tabs, or someone filing a work into a folder every
eight seconds. A detail page cost four user-token calls:
`/v2/catalog/works/{id}/covers` with the token, `/v2/me/folders?contains_work_id=`,
`/v2/me/playtimes` and `/v2/me/work-states`. The first carried nothing for the
token to change (A10: a public 200 is a function of the URL), so it only spent
the bucket.

**The fix is fewer calls, not a larger bucket for first-party clients.** The
bucket is one per person across every app on purpose (the per-`(client, uid)`
split was rejected above), and a first-party multiplier would hide the fan-out
rather than remove it. `GET /v2/me/works?work_ids=` answers, for up to 100
works, the bearer's folders holding each one, their playtime and their play
state: one `user_work` item per distinct id, in request order. It answers the
same values as holdings, playtimes and work-states, so a detail page asks once
and a list page asks once for all of its works.

Unlike holdings, an item comes back for every id asked: a work nobody filed, and
an id that names no work, get empty `folder_ids` and null `playtime` and
`work_state`. A viewer face renders every work it asked about; with holdings'
shape the client would have to read an absent item as "nothing recorded".

**It takes `folder:read`**, like `/v2/me/folders`, because its answer contains
the caller's folders. The gate and `TestEveryMeAndModerationPathDeclaresItsScope`
now read one list, `folderScopedPrefixes`. Cover votes are left out: they sit on
the editing plane behind `catalog:edit`, and a client reads them once per session
from `/v2/me/cover-votes`.

It costs three `IN` queries. The `work_ids=` lanes of `/v2/me/playtimes` and
`/v2/me/work-states` ran one query per id, up to 100 a request; they now share
the same `ListMineFor` reads. Their answers are unchanged, including `missing`.

**Spec is 2.25.0.** Additive: one new operation (116 → 117), one new schema
(`user_work`). oasdiff reports no breaking change.

**Zero migrations.**

## Wave — every work carries its shelf (2026-09-24)

The kungal forum showed 18 unclaimed works to readers who had not opted into
adult content, each one with a cover graded explicit. The forum took a work's
shelf from `claim.content_limit` and, for an unclaimed work (`claim` null), fell
back on `content_rating == r18`. That fallback was the recipe this API
published: the changes-feed description, `01-service-and-contract.md` §8 and
the portal's mirror guide all gave "`claimed_by.content_limit` if present,
otherwise nsfw iff r18". The 09-14 wave put `cover_art_all_explicit` first in
`model.WorkShelf.NSFW` and left all three copies of the recipe as they were. So
an unclaimed all_ages work whose every cover is explicit was nsfw to catalog and
sfw to anyone following the docs. Reads that open the nsfw gate elect that
explicit art as the cover and banner, which is correct for them; the forum then
put the result in front of sfw readers.

**`content_limit` is now a top-level field on every work**, claimed or not: on
list rows, the detail, relations, series siblings, label works, and the works
of names and characters. It sits in `view=basic` and is selectable with
`fields=`. It is `model.DisplayLimitKey` over the same shelf facts the cover
gate reads, so it always agrees with `claim.content_limit` and with the
`content_limit=` filter. The three recipe copies now say to read the field and
not to re-derive it.

The name, character and label faces loaded shelf facts only for claimed works
(`claimedByFor`). `workShelvesFor` loads them for every id and returns the claim
alongside the verdict. The list loaded the facts only when `cover` or
`claimed_by` was requested, so `fields=content_limit` alone would have answered
from empty facts and said sfw for exactly these works; `content_limit` now
triggers the load. Deleting that trigger turns
`TestContentLimitOnEveryWorkClaimedOrNot` red, and so does dropping the cover
clause from the verdict.

The feed invariant already covered the new input: the trigger that maintains
`cover_art_all_explicit` bumps `updated_at` when it flips.

The 18 works themselves are the `cover-shelf-watch` audit's standing "needs a
human" bucket: every cover explicit, rating not r18, so either the rating or a
cover grade is wrong. Nothing here edits them.

**Spec is 2.26.0.** Additive: one new response field on `work`. No new
operation (117). oasdiff reports no breaking change.

**Zero migrations.**

## Wave — an unassessed image is not safe (2026-09-25)

moyu reported that character art with size metadata but no assessment came out
as `sexual: "safe"`. `imageFromURLMeta` took the grade as an `int16`, where 0
means both "safe" and "never assessed", and emitted a grade whenever the image
carried a width, height or thumbhash. So every ungraded portrait, figure or
logo that had a size claimed to be safe. A consumer that trusts `safe` shows it
to readers who have not opted into adult content. The reverse edge was wrong as
well: a cover graded safe but stored without a size came out `null`.

The grade is now a pointer. It is emitted exactly when it is known:
- covers, screenshots and cover slots always carry one (their column is
  `NOT NULL`);
- character art, credit-name photos and logos carry `PublicImageMeta.Sexual`,
  whose nil already meant "not yet assessed";
- a URL-only image carries none.

Every `sexual` field on the wire already documented "null means not assessed";
the code now matches it. `TestAnUnassessedImageIsNeverSafe` goes red if the
nil is defaulted to 0 again.

**Spec is 2.26.1.** No schema change; the values match what the field already
documented.

**Zero migrations.**

## Wave — the whole shelf in one walk, and patches on my proposal list (2026-09-25)

Two asks from moyu (kun-galgame-patch), after its infra-integration rebuild.

**`GET /v2/me/works` without `work_ids` walks the shelf.** moyu caches each
reader's shelf for ten minutes, and every fill walked every folder: one list
call plus one per folder. With `work_ids` the face is unchanged (up to 100 ids,
one item per distinct id, request order, no pagination). Without it the face
pages, in ascending work id, every work the bearer holds in a folder of their
own, has a playtime on, or has a play state on, each item filled exactly as
the batch lane fills it. The cursor is the last work id; `include_total`
counts the union. Ownership is read from `catalog_user_folder.owner_uid`, as
`Holdings` reads it, never from the item row's copy. The input now embeds
`CollectionInput`, so the face declares the shared collection parameters;
`ids=`/`refs=` are refused (`UserWorkSpec` is `NoBatch`) because `work_ids=`
is this face's batch lane. `include_total` is now honoured on the batch lane
too, as on `/v2/me/work-states`.

**`GET /v2/me/proposals?include=patch`** (or `view=full`) puts `patch` and
`effective_patch` on every row: the same pair the detail face answers under
`include=patch`. moyu's edit page read the list and then each row's detail to
show which fields a proposal changes. The amendments for the page are read in
one query (`Engine.EffectivePatches`) and folded by the same `effectivePatch`
the detail face uses. The moderation list keeps `ProposalListSpec` and still
refuses `include=`; publishing another contributor's patch there needs the
per-entity review check the detail face makes.

**Spec is 2.27.0.** Additive: new optional parameters on `listMyWorks`, and a
new `include` token on `listMyProposals`. No new operation (117). oasdiff
reports no breaking change.

**Zero migrations.**

## Wave — characters by trait (2026-09-25)

Downstream sites want to find characters by trait tags (Boots, Cheerful,
Magician), one or several at a time. `GET /v2/catalog/characters` now takes
`trait_id=` (comma-separated catalog trait ids, max 10) and `trait_match=`
(`all` default, or `any`). A character matches trait X iff the `include=traits`
block of this same request would list X or a descendant of X: descendants are
included transitively through `catalog_character_trait_parent`, links above the
none spoiler ceiling do not count, and sexual traits are dropped unless
`nsfw=true`. Naming a sexual trait without `nsfw=true` is 400. Unknown ids
match nothing. `ids=` combines conjunctively; ids that exist but are filtered
out land in `missing[]`. `total` counts the same filtered set, and is not
computed at all unless `include_total=true`.

The `character` schema still said `image`, `figure`, `traits`, `aliases`,
`intros` and `refs` were "detail face only", though the list lane has filled
all six since it learned `include=`. A consumer building a trait-filtered list
would have read that as "fetch every hit's detail", so the clause is gone.

**Spec is 2.28.0.** Additive: two new optional parameters on
`listCatalogCharacters`. No new operation (117). oasdiff reports no breaking
change.

The catalog migration adds `idx_catalog_character_trait_link_trait_char`
`(trait_id, character_id) INCLUDE (spoiler_level)` on `kun_catalog` via
`go run ./cmd/migrate catalog`. Additive; the `migrate-catalog` deploy job runs
it automatically. Without it a rare trait walked all ~200k characters by
primary key (~750 ms on a production-sized copy); with it every page measured
under 13 ms and the heaviest `include_total` count ~70 ms. The build took
0.7 s on that copy (116 MB), so a plain `CREATE INDEX` holds the link table's
write lock only briefly.

## Wave — page mode lands (2026-09-25)

Page mode on `/v2/catalog/works` and `/v2/catalog/search` (the bullet under
binds above) was accepted on 2026-09-18 as PR #268 with every check green,
and then never merged. Its version, 2.25.0, was reused by a different wave,
and the forum kept faking page cursors because the parameter it had been told
to use did not exist. It lands now unchanged in behaviour, rebased onto
2.28.0.

**Spec is 2.29.0.** Additive: `page=` on `listCatalogWorks` and
`searchCatalog`, `total_relation` on the list envelope. No new operation
(117). oasdiff reports no breaking change.

**Zero migrations.**

## Wave — trait vocabulary, sexual-family gate, character-list additions (2026-09-25)

The kungal forum is building a character library and a per-trait page: browse
by trait, drill into children, walk the tree by group, and a typeahead that
shows where a trait sits. `/v2/catalog/characters?trait_id=` already existed;
this wave makes the vocabulary usable and adds three things to the character
list.

**Sexual family.** `catalog_character_trait.sexual_family` is true when the
trait is sexual itself or any ancestor through
`catalog_character_trait_parent` is. Three upstream rows sit under a sexual
parent or group with `sexual=false` (Off-screen Rape 2195, Off-screen Sex
Only 2417, Naked in Front of an Audience 1551) and leaked into SFW responses
when the gate read `sexual`. The published `is_sexual` on the trait object,
the character_trait block, and the search hit is this family flag. Every
read gate on a trait's sexuality uses `sexual_family`. The upstream `sexual`
column stays the VNDB value; the chartraits job still diff-syncs it, then
recomputes `sexual_family` after the parent edges land.

Without `nsfw=true`, sexual-family traits are excluded from
`GET /v2/catalog/traits` (and land in `missing[]` on the `ids=` batch);
`GET /v2/catalog/traits/{id}` answers 404; `parent_id=` / `group_id=` naming
one is 400 `NOT_ALLOWED_VALUE`. Search `object=trait` excludes those
documents in the engine query so `total` and paging agree.

**Trait representation** is identical on the list (including `ids=`) and the
detail. New always-on fields: `localized`; the root group as `group_id`,
`group` and `group_localized` (null, null, `{}` for a root); `parents` (direct
parents as trait refs by id, empty for a root),
`child_count` (direct children visible under this request's nsfw gate),
`root_order` (`gorder` on a root, null otherwise), `is_searchable`,
`is_applicable`. Opt-in: `include=aliases` (newline-split, trimmed,
de-duplicated) and `include=description` (VNDB markup stripped to plain
text). `view=full` is both. List filters: `parent_id=`, `group_id=`,
`root=true|false`, all conjunctive, same predicate on the page and `total`.
Trait search hits carry `trait_path` `{group_id, group, group_localized,
parents}`; other families carry `trait_path: null`.

The root group is flat on purpose. The first cut published `group` as a trait
ref object, but `character_trait.group` has been the group's name string since
it shipped, and gate G8 (one property name, one type) refused the second type.
The executor added a G8 exception to make it pass; the exception was reverted
and the trait object took `character_trait`'s existing shape instead
(`group` + `group_localized`), adding only `group_id`.

**Character list.** `gender=` is the closed vocabulary `male,female,other`
(OR within the parameter). When `trait_id=` is given, each item carries
`matched_trait_ids`: the character's own spoiler-none links, under the
request's sexual-family gate, that lie in the expanded filter set.
`include=work_count` is the number of distinct works the character appears
in under the same nsfw gate as `GET /v2/catalog/characters/{id}/appearances`
(roster union voice credits, live works, r18 dropped unless `nsfw=true`).

**Spec is 2.30.0.** Additive on the surface: new optional parameters on
`listCatalogTraits` and `listCatalogCharacters`, new fields on `trait` /
`character` / `search_result`, and `include=aliases,description` on traits.
Behaviour changes: `is_sexual` now reports the family flag, and sexual-family
traits leave the vocabulary without `nsfw=true` (list exclusion / missing[] /
detail 404). No new operation (117).

The catalog migration adds `catalog_character_trait.sexual_family boolean
NOT NULL DEFAULT false` via AutoMigrate and backfills it with the idempotent
family statement on `kun_catalog`. The `migrate-catalog` deploy job runs it.
The chartraits job recomputes the column after it syncs parent edges, so a
nightly dump that moves a trait under a sexual parent is reflected without
waiting for the next migrate.

## Wave — character index lane and trait character_count (2026-09-25)

The kungal forum pages the character library with `page=` and combines `q=`
with trait filters, gender, and popularity order. Name search lived on
`GET /v2/catalog/search?object=character` and could not take those filters, so
the forum switched engines when a filter happened to be empty.

`GET /v2/catalog/characters` now has two lanes on one face. The **index lane**
is used when `q=` is non-empty, `page=` is present, or `sort` is `popularity`,
`relevance`, or `newest`. Otherwise the existing SQL **registry lane**
(`sort=id`) is unchanged. A client that always sends `page=` therefore always
gets the same engine. `q=` with no sort defaults to `relevance`.
`sort=relevance` without `q=` is 400. `ids=`/`refs=` together with `q=` or a
search sort is 400 `MUTUALLY_EXCLUSIVE_PARAMETERS`. The index lane reflects
the nightly search index; the registry lane is live. A cursor from the other
lane is 400 `INVALID_CURSOR`. `page=` omits `next_cursor` and always carries
`total` + `total_relation: "eq"`.

**Documents** (`catalog_characters`). Each character carries `catalog_id`,
`gender`, `trait_ids` (ancestors ∪ self of spoiler-none links), and
`trait_ids_sfw` (the same union over links whose trait is not
`sexual_family`). `trait_id=X` on the index lane is membership in
`trait_ids` / `trait_ids_sfw`, which equals the registry lane's descendant
expansion. Hydration loads live SQL rows in engine order and drops ids the
SQL no longer returns (a page may be short; `total` stays the engine's;
those ids are not `missing[]`).

**Popularity** for characters is `log1p(Σ_main P(w) + 0.5 × Σ_other P(w))`
over live, not-suppressed roster edges, where `P(w)` is the raw
`max(value)` of BgmCollect and Downloads on the work — the same raw signal
the works index log1p's.

`include=character_count` on `GET /v2/catalog/traits` (list, `ids=` batch)
and `GET /v2/catalog/traits/{id}` is the nightly index total that
`GET /v2/catalog/characters?trait_id=<this id>&page=1` answers under this
request's nsfw. The engine failing is 503; when the token is not asked, the
engine is not called. It is an explicit ask, out of `view=full` (the works
list's `credits` precedent): the executor's first cut put it in the trait
`FullSet`, which would have made every `view=full` read of the vocabulary
depend on OpenSearch. The registry lane now skips its COUNT whenever
`include_total` is not asked, which also stops the index lane's hydration
from counting the id set it just loaded.

**Spec is 2.31.0.** Additive: `q=` / `page=` / `sort=popularity|relevance|newest`
on `listCatalogCharacters`, `include=character_count` (and `fields=`) on
traits. The character search face's ordering changes because `popularity` is
redefined for characters. No new operation (117).

**Ops.** Search `schema_version` 2 is one global version stamped on all eight
indexes, so recreating only `catalog_characters` leaves `EnsureIndexes`
refusing the other seven: run `reindex-catalog -recreate` over every index
once after deploy. Until then the nightly job refuses and the index lane
answers from stale documents without the new fields (trait and gender filters
match nothing).

**Zero SQL migrations.**

## Wave — character popularity respects the nsfw gate (2026-09-25)

The forum reported that under `nsfw=false`, `sort=popularity` puts
characters who appear only in r18 works at the top of page 1, where they
show `work_count: 0`, because `popularity` counted r18 works.

Character documents now carry `popularity_sfw`: the same
`log1p(Σ_main P(w) + 0.5 × Σ_other P(w))` over live, not-suppressed roster
edges whose work is not r18 — the predicate `include=work_count` already
uses. `popularity` is unchanged. On the character index lane, when `nsfw`
is not true, `sort=popularity` and the `relevance` tie-break read
`popularity_sfw`; `nsfw=true` keeps `popularity`. The `catalog_id` tie-break
stays last.

**Spec is 2.31.1.** Behaviour fix; no parameter or response-shape change.

**Ops.** Search `schema_version` 3 is one global version stamped on all eight
indexes, so recreating only `catalog_characters` leaves `EnsureIndexes`
refusing the other seven: run `reindex-catalog -recreate` over every index
once after deploy.

**Zero SQL migrations.**

## Wave — trait descriptions in Simplified Chinese (2026-09-25)

Users want every trait description in natural Simplified Chinese on the
character-filter UI. English `description` stays the VNDB markup (plain text
on `include=description`); Chinese is a same-row column, published through
`include=intros`.

**Storage.** `catalog_character_trait` gains `description_zh` and
`description_zh_source_hash` (NOT NULL DEFAULT '', existing rows ''). The hash
is lowercase hex SHA-256 of the raw `description` the translation was made
from — Go `hex.EncodeToString(sha256.Sum256([]byte(desc)))` agrees with SQL
`encode(sha256(convert_to(description, 'UTF8')), 'hex')`. The nightly
chartraits job upserts an explicit column list, so these columns are
untouched. The hash is never on the API.

**`include=intros`.** Present on the list, `ids=` batch, and detail, under the
same nsfw gate as today. Items are `en` (plain text of `description`) when
non-empty, then `zh-Hans` (`description_zh`) when recorded. Both
`source: "vndb"`, `is_machine: false` — the Chinese is published as the
Simplified Chinese description. `view=full` carries it (`character_count`
stays an explicit ask). `description` is unchanged.

**Spec is 2.32.0.** Additive: one new include token and the `intros` block on
`trait`. No new operation (117).

**Ops.** `migrate-catalog` adds `description_zh` and
`description_zh_source_hash` (NOT NULL DEFAULT '', existing rows ''; the
deploy runs it). Then `ingest-trait-zh --mt-desc --out …` → review →
`--apply-desc-csv … --apply`. Re-running `--mt-desc` later picks up new
traits and those whose English changed (hash mismatch).

**Thinking fallback.** `--mt-desc` asks with thinking off. On the first full
run about 5% of answers came back as the first sentence alone (Lactation,
Dress, Earrings: the encyclopedic paragraph and `Example:` lines gone), and a
stricter completeness rule alone still missed one in thirteen. An answer with
fewer non-empty lines than the source is now asked again with thinking on,
which restored every sampled row.

**Bare trait ids.** 82 English descriptions name another trait as a bare
`iNNN` in running text ("use i568 on the penetrating partner"), outside any
`[url]` tag, and the model copies the id through. `--mt-desc` now replaces
each such id in the answer with the curated name, `「肛交」`, adding the root
group, `「肛交」（主动(性)）`, when the named trait shares this trait's name,
as every engages/subject pair does. Unknown ids are left as they are.

## Wave — the calendar can leave doujin circles out (2026-09-28)

The forum's release calendar ran 500–600 works a month (615 for 2026-06 under
the default ja+zh). `olang=ja` alone removes 3–5%; the bulk is DLsite doujin
(the forum's count on the same copy: 502 of June's 585 Japanese works carry
only an RJ id, about 90% of them attributed to a `doujin_circle` company). The
forum asked for a commercial view, on by default, with a switch to include
doujin works.

**`exclude_company_kind=`** on `GET /v2/catalog/calendar`: comma-separated,
closed over the `company_kind` vocabulary (`closedCSV`, unknown value → 400
`UNKNOWN_ENUM_VALUE`, as `content_limit=`). A work is dropped only when it has
at least one company and every one of them is of an excluded kind. A work that
also carries a company of another kind stays, because some commercial works also
carry a circle: Miel (a brand beside 「Norn/Miel/Cybele」 as a circle),
わるきゅ〜れ, and circle works published by Sekai Project would all vanish
under "any circle". A work with no company (10–30 a month) stays too.
Companies are the ones `include=companies` serves: `catalog_work_label` joined
to a live `catalog_label`, so a soft-deleted label neither drops nor keeps a
work.

It applies to the page, `total`, and all three windows (dated month,
year-only, undated), and to `meta.min_month`/`max_month`/`has_prev`/`has_next`,
so month navigation never steps onto a month the filter empties.
`CalendarFilter.PopulationKey()` carries it. On the 2026-09-26 production copy
June goes from 615 to 76 (57 with a company of another kind, 19 with none).

**Query shape.** The rule is one `NOT EXISTS (excluded company AND NOT EXISTS
other company)`, which the planner can run as an anti-join after the release
joins. The `NOT EXISTS(excluded) OR EXISTS(other)` form was probed per work
ahead of them: the undated window went from 54 ms to 321 ms (125 ms as the
anti-join), with no difference on a month page (40 ms).

**Bounds are cached.** `CalendarBounds` keeps its `min`/`max` shape with the rule
added: 294 ms filtered against 99 ms unfiltered, and every month view asks for
it. It is one answer per population, so it now goes through the totals cache
(`catalog.totals_cache_ttl_seconds`, 60 s by default) keyed by
`PopulationKey()`. The unfiltered population is cached too, so month navigation
can lag a new first or last month by up to that TTL. The first cut walked in
from each end instead (`ORDER BY ord OFFSET 0` in a subquery, the rule as an
outer filter, `LIMIT 1`): it was faster, but nothing keeps the subquery's order
once the planner runs the rule as a hash anti-join, and CI got an arbitrary kept
row back as `max_month`.

**Spec is 2.33.0.** Additive: one query parameter on one operation (117). No
schema change and no migration.

## Wave — the calendar defaults to Japanese commercial works (2026-09-28)

Owner decision, the same day as 2.33.0: the calendar's own default, not only
the forum's, lists Japanese commercial works. **This is a behaviour change for
every caller that sends neither parameter**, moyu's `/calendar` among them
(it sends neither), and it was taken knowing that.

- Absent `olang=` now means `ja`; it meant `ja` plus `zh%` (deviation 42's home
  population). `olang=all` and explicit lists are unchanged. The handler spells
  the default out (`PublicOLang{Values: ["ja"]}`) instead of passing the zero
  `PublicOLang`, which still means `ja` plus `zh%` to every other caller of it.
  The old default is `olang=ja,zh-Hans,zh-Hant`: an explicit list is matched
  exactly, and the production copy stores Chinese only as `zh-Hans` (1,817
  works) and `zh-Hant` (340), never a bare `zh`, so `olang=ja,zh` would
  match Japanese alone.
- Absent `exclude_company_kind=` now means `doujin_circle`. The new token
  `none`, alone, excludes nothing; `none` beside another value is 400
  `UNKNOWN_ENUM_VALUE`, because it is outside the vocabulary `closedCSV`
  checks.

On the 2026-09-26 production copy, 2026-06 goes from 615 to 60 works with
the nsfw gate open, and from 76 to 15 without it.

**Spec is 2.34.0.** The schema is unchanged (one new accepted token); the
defaults are not, which is why this is a minor bump and not a patch.

## Wave — Steam anchors reach the work (2026-09-28)

On the 2026-09-26 production copy 8,737 of 115,031 live galgame works held a
Steam appid, and three gaps kept known appids off the ones that mattered:

- **The store faces read only release-level anchors.** `/v2/store/prices`
  (`StoreAnchorsFor`) and the HLTB bridge (`jobs/hltbrefs`, and the chain
  verifier that confirms its refs) joined through `catalog_release`, so the
  1,726 work-level appids EG states were invisible to both — 758 works had a
  Steam id and no Steam price. All three now read `model.WorkExactRefsSQL`,
  exact refs at either grain, and the importer and the verifier share
  `repository.SteamAnchoredWorks` so they cannot see different populations.
- **An appid VNDB lists on several releases of one title was skipped.**
  `import-store-anchors` refused any id held by more than one candidate
  release. 514 of the 526 ids it refused belonged to one work each (the JA,
  EN and ZH releases of a title share one Steam page); only 12 spanned
  different works. Such a group is now written as one exact **work-level**
  anchor, which states only what the evidence proves. Ids spanning works are
  still skipped. Every lane of the job applies the rule (dmm and dlsite too).
- **Bangumi's infobox was never read for Steam.** `import-store-refs --only
  bgm` (the job's new lane; it runs with the EG lane by default) writes a
  probable `rule:bgm-steam` work ref for a work whose exact Bangumi subject
  names exactly one appid, when the work holds no Steam ref of any grain or
  tier. The nightly adjudication confirms it through a chain join: the subject
  still names that appid and no other work holds it exact. An appid another
  work holds stays probable for review — 274 of the 1,103 candidate pairs on
  the copy.

No schema change; the spec stays 2.34.0.

## Wave — engines at release grain (2026-09-28)

Before this wave the only engine data was the 2,755 work edges migrated from
the wiki (2,537 works). VNDB publishes an engine per release, and the dump's
`engines` table (id, name, description) was never staged, so
`src_vndb.releases.engine` held bare ids nothing could name. On the
2026-09-26 production copy VNDB had an engine for 40,453 anchored works;
where both sides had one, the wiki edges agreed with VNDB 98.8% of the time.

- **Model.** `catalog_release.engine_id` (nullable, FK to `catalog_engine`,
  `ON DELETE SET NULL`) holds the engine of one release. It is an editable
  release field, `catalog.release.engine_id` (`field_type: ref`, nullable),
  with row provenance like the other release columns. `catalog_work_engine`
  stays the work-level layer — curated edits and the Bangumi fallback — and
  its unique key grows `source_id`.
- **A work's engines** are its work-level edges plus the engines of its live,
  non-patch releases that are not flagged unofficial (`model.WorkEnginesSQL`).
  Fan ports and patches keep their engine on the release but do not speak for
  the work. The work `engines` block, `works?engine_id=`, engine `work_count`,
  the search index and engine popularity all read that one definition.
- **Release faces** carry `engine` (`EngineRef`: object, id, display_name)
  when one is recorded, absent otherwise — the work `releases` block, the
  release sub-resource and the release feed.
- **Importer.** `ingest-vndb` now stages the dump's `engines` table, and
  `import-work-engines --lane vndb` maps each VNDB engine to a catalog engine through an exact `catalog_external_ref` (entity_type engine,
  source vndb), matching an existing engine by normalized name before it
  creates one, and folds VNDB's own duplicates and spelling variants
  (Ren'py/Renpy, Tyranobuilder, RPG Maker MV, KRKR2/KAG3…) into one engine.
  It never renames or re-describes an existing engine and never overwrites an
  engine a person set on a release. `--lane bgm` fills works that no release
  and no person covers from Bangumi's `游戏引擎` field through the same
  vocabulary plus a spelling table, and removes those rows once something
  else covers the work. On the copy: 407 engines created, 71,109 releases
  filled, 4,869 works filled from Bangumi; works with an engine went from
  2,537 to about 44,400 of 115,031.

**Rollout.** The first pass is by hand, right after the deploy: `ingest-vndb
--only engines`, then `import-work-engines --lane vndb --apply`, then `--lane
bgm --apply` — in that order, or the Bangumi lane fills works VNDB is about to
cover and the next pass drops them. The weekly Bangumi step's 1,000-row
add/drop ceilings are sized for the steady state, not for the first fill.

**Spec is 2.35.0.** Additive: `Release.engine` and the `EngineRef` schema.

## Wave — company follows (2026-09-29)

A user follows a catalog company in order to track what that company releases. This wave is the follow edge, the owner's face over it, the public count, and a personal release calendar. Notifications are a later wave.

- **Storage.** `catalog_user_entity_follow` lives in `kun_catalog`, beside `catalog_user_work_state`, playtime and the folder tables. A follow is not a folder item and not a community row. The key is `(actor_uid, entity_type, entity_id)`. The shape is generic, but the CHECK `entity_type IN (3)` admits only companies (`model.EntityTypeLabel`). Opening a person lane later means widening that CHECK and adding that lane's merge rehang in the same change. One user may follow at most 1,000 companies.
- **Privacy.** The list is private to its owner. There is no public follow list. Items carry ids only; a client hydrates them with `/v2/catalog/companies?ids=`. The only public signal is `follower_count` on the company detail face, `GET /v2/catalog/companies/{id}`. List, batch and embedded company objects omit it.
- **No scope.** Same rule as `/v2/me/work-states` and `/v2/me/playtimes` (D38, D39): any application may call these with a user access token. A new scope would freeze grants that already exist into 403s.
- **Operations.** `listMyCompanyFollows` (`GET /v2/me/followed-companies`), `getMyCompanyFollow`, `putMyCompanyFollow`, `deleteMyCompanyFollow` (`/v2/me/followed-companies/{company_id}`), and `listMyCalendar` (`GET /v2/me/calendar`). PUT has no body and is idempotent: following a company the bearer already follows returns the stored row and writes nothing. DELETE is 204 even when the bearer was not following. An unknown or deleted company is 404, or the merged-entity problem when that id was merged away.
- **Personal calendar.** `/v2/me/calendar` runs the public calendar's query over a narrower population: works with at least one company, through `catalog_work_label`, that the bearer follows. Absent `olang` means all languages and absent `exclude_company_kind` excludes nothing. The population is already the bearer's choice, and the public defaults (Japanese, commercial only) would hide a followed doujin circle or a Chinese company. The public face's behaviour, defaults and doc strings are unchanged. A user who follows no company gets an empty window.
- **Totals cache.** `PublicService.CalendarBounds` caches by `CalendarFilter.PopulationKey()` in `totalsCache` (8,192 entries, flushed whole when full). A per-user key would churn that cache and flush the entries that protect the forum's server-to-server traffic, which overloaded production on 2026-09-01. When the filter is user-scoped (`FollowedBy > 0`), bounds are computed live: no cache get and no cache put.
- **Merge.** Merging a company moves a follow onto the target only when that user does not already follow the target, then deletes every follow still pointing at the source. A user who followed both sides keeps the target's original row, id unchanged.
- **Account purge.** `PurgeAccount` deletes that user's rows from `catalog_user_entity_follow` and reports the count as `AccountPurged.EntityFollows`.

**Migration required**: `go run ./cmd/migrate catalog` against `kun_catalog` creates `catalog_user_entity_follow`, its unique key, the `(entity_type, entity_id)` index and the CHECK. Additive: no backfill, no existing row touched. On deploy this runs as the `migrate-catalog` job.

**Spec is 2.36.0.** Additive: `listMyCompanyFollows`, `getMyCompanyFollow`, `putMyCompanyFollow`, `deleteMyCompanyFollow`, `listMyCalendar`, and `Company.follower_count` on the detail face.

## Wave — community news submissions (2026-09-29)

The user ruled that every signed-in account may submit news, with original body text, and that editing a published item sends it back to review. Before this wave `/v2/me/news` was open only to the two partner publishers bound through `news_source.publisher_uid`, and nobody had used it (0 native rows in production).

- **Community source.** A seeded `news_source` row `community` (publisher_uid 0, `auto_publish = false`) takes submissions from any user token; `source` defaults to it. A community item always lands `pending` and goes out only when a moderator publishes it in the console; the existing Tier0 + AI scoring runs on it like any pending item, now over title + summary + body.
- **Ownership.** `news_item.submitter_uid` records the author of every native submission (NULL on importer rows). "Mine" is `submitter_uid = caller OR source bound to caller`, so a partner publisher still sees everything its source imported. Another account's item is `404`, as before.
- **Body.** `news_item.body`, CommonMark Markdown, at most 20,000 runes. A DB CHECK allows it only on the community source: 月幕 granted a preview and a link, never the article, and 批评's grant is the weekly split into items — the migration test that used to pin "no body column" now pins that constraint. `source_url` becomes optional for community items (an original has no original elsewhere) and stays required, http(s) only, for partner sources.
- **Read face.** `/v2/news` items gain `submitter_uid` (null for imports) and `has_body`. `body` appears only on `GET /v2/news/{id}`; the list never carries it.
- **Edits after publication.** A pending or published item is editable; a published edit moves it back to `pending` (one `news_moderation_decision` row, actor = the submitter) and off the public face until a moderator publishes it again. rejected and withdrawn stay terminal.
- **Trusted sources.** `news_source.auto_publish` is the single review switch. It is true for `ymgal` and `galgame_hihyou` (set once, in the migration that adds the column, per the 2026-09-05 and 2026-09-29 adjudications). A partner's own submission then publishes on creation (decision row, actor 0) and an edit keeps it published; the importers' standing release (`service.ReleasePendingImports`) also acts only while the flag is on, so turning it off puts a source back behind the console without a deploy.
- **Quota.** `catalog.news_submissions_per_day` (default 10) over the shared `catalog.write_quota_window_hours` window; 429 `QUOTA_EXCEEDED`. `0` closes community submission. Partner sources are not counted.
- **Account erasure.** The catalog process runs a third `accountpurge` consumer, `news`, with its cursor in `kun_news.account_purge_cursor`: an erased account's items are withdrawn and their summary and body cleared (the title stays for the audit trail), one decision row each.

**Migration required**: `go run ./cmd/migrate news` against `kun_news` (the `migrate-news` job on deploy) adds `news_item.submitter_uid`, `news_item.body` (NOT NULL DEFAULT ''), `news_source.auto_publish` (backfilled true for the two partners on the run that adds it), the `news_item_body_community` CHECK, the `news_item_submitter` index, the `community` source row and `account_purge_cursor`. Additive; existing rows keep their values.

**Spec is 2.37.0.** Additive: `NewsItem.submitter_uid` / `has_body` / `body`, `NewsSubmission.body` / `submitter_uid`, request `body`; `source` and `source_url` become optional on `createMyNews`.

## Wave — news banner upload (2026-09-30)

The forum asked to let a submitter pick a banner. Two things stood in the way, both already written down under "News write specifics": a submitter had no way to store bytes under the news site, so any banner they sent would have been collected about thirteen months later, and `banner_hash` was checked for format only. Production held no API-submitted banner when this landed (0 of 4,695 bannered rows), so there is no legacy row to reconcile.

- **`POST /v2/me/news-images`** (`uploadMyNewsImage`). multipart `file`, JPEG / PNG / WebP (the `news_banner` preset's own list). Any user token, like `/v2/me/news`: no site binding and no `catalog:edit`. The catalog process uploads as the news image client, so the usage row lands on site `news` and the daily `news-image-refping` keeps the bytes alive. Returns `news_image` (`url`, `hash`, `width`, `height`, `thumbhash`, `size_bytes`, `is_deduplicated`). The catalog process's 4 MiB body limit is the ceiling (`413 PAYLOAD_TOO_LARGE`).
- **Existence check.** See "News write specifics". An image-service outage, or a catalog process with no news image client, answers `503` to a create or patch that carries a new banner rather than storing an unverified one; a submission without a banner never touches the image leg.
- **Per-account cap.** `catalog.news_image_uploads_per_day` (default 30, `0` closes the upload), a counter per UTC day in the v2 limiter store; `429 QUOTA_EXCEEDED`. The lane is open to every account and shares the news client's daily image quota with the 月幕 and 批评 importers, so without it one account could spend the importers' banners for the day. The counter fails open when Redis is away, as the v2 limiter does.
- **Upload errors name the file.** The shared mapper now answers `422` `/file` for a MIME the preset refuses (`NOT_ALLOWED_VALUE`) and for undecodable bytes (`INVALID_FORMAT`). Both were `503` before, on `POST /v2/me/edit-images` as well.
- **Deploy.** `docker-compose.prod.yml` now interpolates `KUN_NEWS_IMAGE_CLIENT_ID` / `_SECRET` into the `catalog` service — the same Dokploy variables the scheduler already reads. No migration.

**Spec is 2.38.0.** Additive: `uploadMyNewsImage` and the `news_image` object. Behaviour change inside the declared contract: `createMyNews` / `patchMyNewsItem` answer 422 for a `banner_hash` the news site does not hold.

## Wave — the changes feed promises `olang` (2026-10-01)

The forum now routes on a work's original language: works whose `olang` is neither `ja` nor a `zh` variant have their resources hosted on LetMoe and are left out of the forum's default lists. It mirrors `olang` into a local column off `/v2/catalog/changes`, and the feed's description promised only claim state, the display axis and existence.

- **`listCatalogChanges` names `olang` among the promised facts.** No behaviour changed. The two writers that touch `olang` on an existing row already stamped `updated_at`: the edit field `catalog.work.olang` and the merge's field survivorship. Imports write it at mint only and never re-sync it from the source.
- **Pinned.** `TestChangesFeedSurfacesOLangEdit` sits beside the display-axis and claim tests in `public_changes_mirror_test.go`.

**Spec is 2.38.1.** Description only.

## Wave — anonymous catalog reads (2026-10-11)

The user asked whether people could use the API without registering, held to strict limits that still cover personal use. Adopted as recommended. VNDB's Kana API is the precedent in this domain: reads need no authentication and are throttled per source.

- **What opened.** Every `GET /v2/catalog/*` read except `claim-events` answers with no `Authorization` header: 46 operations. `v2Security` returns a third value, `anonymous`, and both the gate (`catalogAuth`) and the published document (an empty requirement `{}` appended to `security`) read it. `/v2/me`, `/v2/moderation`, `/v2/folders`, `/v2/folders/holders`, `/v2/store` (except the already keyless prices) and `claim-events` still refuse an anonymous call with `401 MISSING_CREDENTIAL`.
- **Same body.** An anonymous call gets the projection a key gets, not a reduced one. `nsfw=true` is a request parameter, not a credential capability, and stays available: the site already lets a signed-out reader switch NSFW on locally, and any key is one self-service click away, so a gate here would stop nobody. `TestLiveAnonymousCatalogReadsMatchTheKeyedBody` compares the two bodies for every anonymous read in the live sweep.
- **Only a request with no credential at all is anonymous.** A present but bad, expired or revoked credential is still `401 INVALID_CREDENTIAL`; read as "no key", a key that lapsed would put a service on the anonymous budget with nothing in its logs. A request carrying only `X-API-Key`, which `/v2` has never read, keeps its `401 MISSING_CREDENTIAL` for the same reason. The keyless lanes (news, stats, schemas, vocabularies, problems) keep their best-effort `attachOptionalCredential`, where a bad key stays anonymous, because they never demanded one.
- **Budget.** New config-center keys `apiv2.anon_rate_per_minute` (30) and `apiv2.anon_quota_per_day` (1,000). Anonymous and user-token traffic shared `apiv2.default_*` (100/min, 10,000/day) until now, which made anonymous faster per minute than a `free` key (60/min). `default_*` now governs user tokens only. `TestAnonymousBudgetIsBelowEveryCredential` pins the order. The budget covers every anonymous `/v2` request, including the keyless lanes, which dropped from 100/10,000 to 30/1,000 with it.
- **Bucket.** IPv4 by address; IPv6 by its /64 (`addressBucket`), since one subscriber line is routed a whole /64. The auth-failure bucket uses the same key. The idempotency replay scope keeps the exact address.
- **429.** An anonymous 429 says in `detail` that requests without a credential share a per-address budget and that a self-service key has its own.
- **MCP.** A tool whose operation declares `{}` no longer demands a key (`NeedsKey`). The MCP container forwards the caller's `CF-Connecting-IP` upstream, which the catalog honours from a private peer. Without that, every anonymous MCP user would have shared the container's one address: the 2026-08-27 shape, where one egress IP's daily quota served a whole site. A hosted MCP client that calls from its vendor's cloud still shares that vendor's egress addresses, so its users need a key for anything beyond a try.
- **Not done: edge caching.** Anonymous catalog bodies stay `private, no-store`. Cloudflare keys its cache on the URL and ignores `Vary: Authorization` (the 2026-08-28 incident), so publishing them `public` would hand an anonymous body to keyed callers of the same URL. It needs a Cloudflare cache rule that bypasses requests carrying `Authorization` first. Deferred until anonymous volume asks for it.
- **First-party callers found on the anonymous bucket before the cut.** On 2026-10-11 at 07:40Z, the forum backend (`10.0.1.44`) had spent 470 anonymous calls on `/v2/news` and `/v2/news/sources`. The cause: `KUN_NEWS_API_KEY` is empty in its deployment, so `newsclient` sends no credential. At that pace a day exceeds 1,000. The fix is configuration, setting `KUN_NEWS_API_KEY` to the forum's `nmk_` key so `attachOptionalCredential` counts it per key. It goes in before this wave deploys. The MCP container (`10.0.1.55`) spends about 288 a day on its five-minute `openapi.json` refresh, inside the budget.

**Spec is 2.39.0.** Additive: the `{}` alternative on 46 operations and the anonymous sentence in their descriptions. No migration.

## Wave — tag hierarchy (2026-10-11)

Users asked to block tags, and blocking a tag should be able to take its narrower tags along (NTR with its nine variants). Canonical tags were flat, while VNDB's tag tree has been imported every week into `src_vndb.tags_parents` (3,582 edges) and read by nothing.

- **`catalog_tag_parent`** (`tag_id`, `parent_id`, `origin`, `note`): a DAG over canonical tags; a tag can have several parents. `origin` 0 is projected from VNDB, 1 is a reviewed edge.
- **Projection.** A VNDB tag resolves to its canonical through the name chain `sync-vndb-tags` stores it under (mapped name, then alias, then the VNDB name: `vndbtagmap.Resolve`). Its parents are its nearest VNDB ancestors that resolve to a different canonical; ancestors that resolve to nothing (the five roots, unmapped tags) or to the same canonical are walked through. An edge that would close a loop is skipped and counted. On a copy of production: 2,911 of 3,014 VNDB tags resolve, 2,286 edges, 1,860 tags with a parent, 612 with children, no loops. 500 canonical tags (127 of them core) have no VNDB source and stay roots until reviewed edges place them.
- **`catalog-tag-parents`** job, daily at 21:20 UTC, keeps the origin-0 edges equal to the projection and never touches origin 1. `cmd/tag-parents` runs the same sync (dry unless `-apply`), or with `-curated <file.jsonl>` applies reviewed edges: `{tag_id, tag, parent_id, parent, op, reason}` with `op` `add` or `remove`, id and name both checked as in a tag merge file. `add` on an existing VNDB edge endorses it to origin 1, so a later VNDB change cannot drop it; an edge that would close a loop is refused; `remove` deletes origin-1 edges only.
- **Tag merge** moves the loser's edges onto the winner (self-edges dropped, duplicates kept once) before deleting the loser.
- **Read face.** `Tag.parents` (`TagRef[]`, ordered by id, never null), `child_count` and `descendant_count` on the list, batch and detail lanes; `include=children` adds the direct children on the detail face. None of them is nsfw-gated: the gate never hides a tag, and `is_sexual` rides on every ref.

**Migration required**: `go run ./cmd/migrate catalog` against `kun_catalog` (the `migrate-catalog` job on deploy) creates `catalog_tag_parent` with its two foreign keys to `catalog_tag` and the `chk_catalog_tag_parent_distinct` / `chk_catalog_tag_parent_origin` CHECKs. Additive; the table starts empty and the first job run, or `tag-parents -apply`, fills it.

**Spec is 2.40.0.** Additive: `Tag.parents` / `child_count` / `descendant_count` / `children` and the `TagRef` object.

## Wave — exclude works by tag, and a per-account block list (2026-10-11)

The tag hierarchy's consumer: a reader blocks a tag and no longer sees works carrying it, optionally with every tag below it.

- **`exclude_tag_id=` / `exclude_tag_tree=`** on `/v2/catalog/works` (the SQL lane, the search lane and the `ids=` batch lane), `/v2/catalog/calendar` and `/v2/me/calendar`. Each takes up to 100 canonical tag ids. A work is dropped when it carries any excluded tag from any source at any spoiler level: blocking is for avoiding content, so a spoiler-level tag hides the work too. `exclude_tag_tree` adds every tag below each id. The exclusions AND with every other filter, `tag_id` included; naming one tag in both returns an empty page rather than a 400, so a tag page can pass a reader's blocks through unchanged.
- **Mechanics.** Trees expand per request with a recursive CTE over `catalog_tag_parent` (about 3.5k tags; no cache). The SQL lane adds one `NOT EXISTS` anti-join over `catalog_work_tag ⋈ catalog_tag_source_map`; the search lane adds `must_not terms tag_ids`, a field that already carries every source and spoiler level, so no reindex. The calendar folds the exclusion into its population predicate, so the page, `total` and the month navigation in `meta` agree; bounds under an exclusion skip the shared totals cache, as `FollowedBy` bounds do.
- **`catalog_user_tag_block`** (`actor_uid`, `tag_id`, `mode`, `client_id`, `site`): `mode` 0 is `tree` (the default), 1 is `exact`. At most 100 per account, the parameters' cap, so a whole list always fits one request.
- **`/v2/me/blocked-tags`**: list newest first with a `cur_` cursor and a `tag_ids=` batch read, get, PUT with an optional `{mode}` body (an existing block only changes mode), DELETE. No scope, as with company follows; the list is private. Items carry ids and `mode` only.
- **The catalog does not apply a list by itself.** A client reads the list once and sends the `tree` ids in `exclude_tag_tree` and the `exact` ids in `exclude_tag_id`. Most callers reach the catalog with an application key from their own backend, and parameters they compose themselves stay cacheable.
- **Lifecycle.** The account purge deletes an erased account's blocks. A tag merge moves the loser's blocks onto the winner; when a reader blocked both, the wider mode (`tree`) survives.

**Migration required**: `go run ./cmd/migrate catalog` against `kun_catalog` (the `migrate-catalog` job on deploy) creates `catalog_user_tag_block` with its unique key, its foreign key to `catalog_tag` and the `chk_catalog_user_tag_block_mode` CHECK. Additive, no backfill.

**Spec is 2.41.0.** Additive: the `exclude_tag_id` / `exclude_tag_tree` parameters, `listMyTagBlocks`, `getMyTagBlock`, `putMyTagBlock`, `deleteMyTagBlock` and the `tag_block` object.

## Wave — resolve a tag exclusion for a site's own lists (2026-10-11)

The exclusion parameters filter what the catalog serves, but the busiest lists on the downstream sites are not catalog calls: the forum's galgame list and rankings, moyu's resource lane and letmoe's home are built from each site's own tables and only hydrated through `ids=`. A site cannot pass `exclude_tag_*` to a query the catalog never sees.

- **`GET /v2/catalog/tag-exclusion?exclude_tag_id=&exclude_tag_tree=`** (`getCatalogTagExclusion`) answers what those two parameters exclude on `/v2/catalog/works`: `tag_ids` (the exact ids, and each tree id with every tag below it) and `work_ids` (every non-deleted work carrying one of them, from any source, at any spoiler level and under any rating), both ascending. Downstream work ids equal catalog work ids, so a site applies a reader's blocks to its own SQL by dropping `work_ids`, and one with a tag mirror (letmoe's `game_tag.catalog_tag_id`) can match `tag_ids` instead.
- **Same semantics as the works face**, pinned by `TestLiveTagExclusion`, which checks that `ids=` with the same parameters reports exactly those works as missing.
- **Size.** On production on 2026-10-11, 强奸 with its subtree is 12,917 works, NTR 2,367, 百合 3,223, and the largest single subtree, 色情内容 (610 tags), 48,620. The body depends only on its parameters; sites cache it per parameter set.
- At least one parameter is required (400 otherwise). Anonymous calls are allowed, like every catalog read.

**Spec is 2.42.0.** Additive: `getCatalogTagExclusion` and the `tag_exclusion` object. No migration.

## Wave — playtimes on the works list, and an include vocabulary in every work description (2026-10-11)

A local game manager's integration, built by an LLM from the published spec, planned three requests per game: `search`, then `works?q=`, then more. Two causes, both in the contract rather than in their code:

- **Playtime was the one block a library needs that the batch lane could not carry.** Everything else a manager shows — cover, release date, companies with `attribution_role`, intros, tags, ratings including `nextmoe`, refs — already rode `GET /v2/catalog/works?ids=…&view=full` 100 at a time; average playtime was detail-only, so it cost one `works/{id}` read per game. `include=playtimes` is now on the works list vocabulary (`collect.WorkListInclude`), on every lane: SQL list, `q=` search, `ids=`/`refs=` batch, and the calendar faces that share `CalendarSpec`. The block is the detail face's, byte for byte (`TestLiveWorksListHydratesPlaytimes` compares them), loaded in one `catalog_work_playtime` query per page. It is an explicit ask on the list exactly as it is on the detail face: neither `view=full` changed, so no existing consumer's payload grew.
- **The detail operation never said which tokens `include=` takes.** `getCatalogWork` described `spoiler=` and merges and nothing else; the parameter's own text is the shared "Comma-separated blocks. Unknown token is 400 UNKNOWN_INCLUDE." Both work operations now end with a sentence built from the specs themselves (`includeDoc`): the include vocabulary, what `view=full` expands to, and which tokens come only when named. The works list's list of detail-only blocks is derived the same way (`detailOnlyWorkIncludes`), so neither description can drift from the vocabulary it describes.
- **`searchCatalog` now says what a hit is not.** A hit carries names, sources and `content_rating`; the description points a caller who wants work data in the same call to `works?q=`, which queries the same index and returns work objects.

The native-app guide's anonymous-budget section is rewritten around a field-to-parameter table and a flow that spends at most one request per game plus one per hundred.

**Spec is 2.43.0.** Additive: `playtimes` joins the works list `include=` vocabulary; three operation descriptions change. No migration.

## Wave — one rating per person per work, across every site (2026-10-11)

The forum and LetMoe each kept their own rating table with the same shape: a whole 1–10 overall, eight optional 1–10 aspects, a five-step recommendation, a three-step spoiler level and a short summary. Playtime and play state were already central; ratings now are too, so a rating written on one site is the same rating on every other.

- **`catalog_user_work_rating`**: one row per `(actor_uid, work_id)`, across all sites — a score is a person's judgement, not one app's measurement, so unlike playtime it has no client dimension. `overall` 1–10, the eight aspects nullable 1–10 (null = not rated; the forum's legacy `0` imports as null), `recommend` 1–5, `spoiler_level` 0–2, `short_summary` up to 2,000 characters, and `client_id` / `site` of the app that first wrote it, which a later edit from another app does not change. CHECK constraints pin every range.
- **A rating carries its author's play state.** Both sites print how far the author had played on the rating card, and play states have no public face of their own, so every rating representation has `work_state` — the author's current state on that work, read from `catalog_user_work_state` at request time, not a copy on the rating row. Changing or deleting the state moves the rating's `changed_at`, so it reaches the feed.
- **Two clocks.** `updated_at` is when the author last edited the rating, and an import keeps the source's value. `changed_at` (not published on the rating itself) is when the catalog last changed the row — an edit, a play-state change, a merge, an import — and it is what `/v2/me/ratings` and `/v2/ratings/changes` order on. One clock would have hidden imported ratings from a mirror whose cursor had already passed their historical `updated_at`.
- **Ids are stable.** An edit keeps the id; a work merge keeps the later-updated row's id (the other leaves a tombstone); a delete writes a tombstone and a later rating gets a new id. Sites hang likes and threads on these ids.
- **`/v2/me/ratings`**: list (oldest-updated first, `cur_` cursor, `work_ids=` batch), get, PUT, DELETE. PUT replaces every field; an unchanged PUT writes nothing. No scope, as with play states. A third-party application's token is refused `403 FIRST_PARTY_ONLY` on writes: the summary is public on every site, and only the sites run their content check before sending it. On `/v2/me/work-records` such a token may not touch the rating at all: leaving it out keeps it, rather than deleting it as it would for a first-party caller.
- **`/v2/me/work-records/{work_id}`**: GET and PUT of play state, this app's playtime and the rating in one transaction, for a single rate-this-game form. PUT replaces the whole record, so an absent or null part is deleted; huma refuses a required-but-nullable object, which is why "absent" carries the deletion rather than an explicit `null`.
- **`/v2/me/works`** items gain `rating`, and a rated work counts as recorded on the walk.
- **`/v2/ratings`** (app key or user token with `catalog:read`): list by `work_id=` and/or `user_id=` (newest first by creation), `{id}`, and **`/v2/ratings/changes`**, the mirror feed: written and deleted ratings in `(changed_at, id)` order, held back five seconds like `/v2/catalog/changes`, `next_cursor` only on a full page.
- **`DELETE /v2/moderation/ratings/{id}`** for moderators; the deletion reaches every site through the feed.
- **The `nextmoe` rating on `/v2/catalog/works/{id}/ratings`** is now this table's Bayesian mean: `(10·m + Σ) / (10 + n)` where `m` is the mean of every rating on the network, published from one rating, `stats.average` the plain mean, `stats.stdev`, and the 1–10 `distribution`. A write refreshes its own work in the same transaction; the nightly `aggregate-user-ratings` (replacing `aggregate-forum-ratings`, which read the forum's database directly) carries the moving `m` to every other work. Before this wave the row was the forum's plain mean from three ratings up.
- **Lifecycle.** The account purge deletes the account's ratings (with tombstones). A work merge keeps the later-updated rating of a person who rated both works.
- **`cmd/import-user-ratings`** copies the forum's `galgame_rating` with its ids kept — the migration starts the catalog's own ids at 1,000,001, so a rating written through `/v2` before the import cannot take one — and LetMoe's `game_rating` with new ids. It seeds `catalog_user_work_state` from each rating's play status where the person has none (created at the rating's time, updated now, so state mirrors see it), and records `catalog_user_work_rating_import` so a re-run reconciles: newer source copies update, rows removed at the source and unchanged since are withdrawn unless another site's copy still points at the same rating, ratings the catalog deleted stay deleted. After its long transaction commits it restamps what it wrote, so a mirror cursor that moved on in the meantime still sees it. Each source is optional. Run it at release and once more at each site's switch, never after that site's switch.

**Migration required**: `go run ./cmd/migrate catalog` against `kun_catalog` (the `migrate-catalog` job on deploy) creates `catalog_user_work_rating` with its unique key, indexes and four CHECKs, starts its id sequence at 1,000,001, and creates `catalog_user_work_rating_tombstone` and `catalog_user_work_rating_import`. Additive; the import fills them.

**Spec is 2.44.0.** Additive: `listMyRatings`, `getMyRating`, `putMyRating`, `deleteMyRating`, `getMyWorkRecord`, `putMyWorkRecord`, `listRatings`, `getRating`, `listRatingChanges`, `deleteModerationRating`, the `rating`, `rating_change` and `work_record` objects, and `rating` on `user_work`.

## Wave — the whole subtree and the whole ancestry of a tag (2026-10-12)

A reader who blocks a tag "with its subtags" could not see which subtags those were: the detail face carried `descendant_count` and, with `include=children`, one level down. A tag page that lists nothing could not say why when the block sat on an ancestor.

- **`include=descendants`** on `GET /v2/catalog/tags/{id}` adds `descendants`: every tag below it at any depth, each once, nearest first (shortest path, then id). It is exactly the set `exclude_tag_tree` adds for that id, and its length is `descendant_count`; `TestLiveTagTree` pins both against `/v2/catalog/tag-exclusion`.
- **`include=ancestors`** adds `ancestors`: every tag above it, nearest first; the first level is `parents`. A site checks a reader's `tree` blocks against it to explain a tag hidden by a parent's block.
- **`TagNode`** (`object`, `id`, `display_name`, `is_sexual`, `parent_ids`). On `descendants`, `parent_ids` names a node's direct parents among the requested tag and the other descendants, so a parent outside the subtree is left out; on `ancestors`, all of a node's parents (every one of them is an ancestor too). The hierarchy is a DAG: a client drawing a tree draws a multi-parent node under each parent.
- Both are explicit asks, outside `view=full`: the largest subtree, 色情内容, is 610 tags. Neither is nsfw-gated, as with `parents` and `children`.

**Spec is 2.45.0.** Additive: the `descendants` and `ancestors` include tokens and fields, and the `TagNode` object. No migration.

## Wave — a work_count is the works list it links to (2026-10-12)

Wave 146 (2026-07-30) gated every taxonomy count on `claim_state=live`, on the assumption that an entity page lists its members with `works?<filter>=&claim_state=live`. The consumers do not: the forum and letmoe list members with `GET /v2/catalog/works?<filter>=` and no claim filter, so the count ran low against the list it sat beside. In production engine 46 reported `work_count` 548 while `works?engine_id=46&nsfw=true` listed 3,536, and series 1919 reported `member_count` 3 beside a member list of 6.

- **The population is the works list's default population.** Each count equals the total `GET /v2/catalog/works?<filter>={id}` reports under the same `nsfw` and no other parameter: not soft-deleted, `status` live, the galgame medium, any `olang`, and any claim state except `hidden` — none, live, draft, pending and declined all count. Without `nsfw=true`, r18 works drop out, as before.
- **One predicate.** The counts and `has_works=` call `worksListPopulation`, which is `worksListWhere` with no filter and every language, so a change to the list's default population moves the counts with it. `TestWorkCountIsTheWorksListPopulation` builds works in every claim state, both ratings, another language, and the excluded stub / soft-deleted / other-medium rows, and checks every face below against the works list total for both `nsfw` values, on the live aggregate and on the tag rollup.
- **Faces.** `work_count` on the companies, tags, engines and series lists, detail faces and `ids=` lanes; company relation-graph nodes; `imprint_work_count` (and `work_count + imprint_work_count` still equals the `company_rollup=true` total); `has_works=` on companies and tags; `work_count` on the companies, engines and tags of a work and of its releases; `series[].member_count` on the work detail and on `works/{id}/series`.
- **`has_nsfw`** on a series is whether `works?series_id={id}&nsfw=true&content_limit=nsfw` is non-empty. It does not follow the caller's `nsfw`.
- **The tag rollup follows on its next hourly refresh.** `catalog_tag_work_count` is produced by the same aggregate, so the change needs no schema work, but until `refresh-tag-counts` next runs the tag numbers keep the old population while companies, engines and series already use the new one.
- **Cost.** Companies, engines and series are counted per request through the indexes on their edge key columns (`catalog_work_label.label_id`, `catalog_work_engine.engine_id`, `idx_catalog_release_engine`, `catalog_series_member`), and the claim test was a filter on the joined work row, so the rows read are the same; only the rows aggregated grow. The hourly tag refresh now aggregates every galgame work's tags instead of the live-claimed ones.

**Spec is 2.46.0.** Description-only spec change: the ten `work_count` / `member_count` / `has_nsfw` descriptions name the works list query they equal. No shape change, no migration.

## Wave — company search puts well-known companies first (2026-10-12)

`GET /v2/catalog/search?object=company` ranked by text score and used popularity only to break exact ties, so `ゆずソフト` answered the DLsite maker duplicate (47793) ahead of the brand (5147): both names match exactly, and the brand's six aliases lengthen its title fields, which lowers its BM25 score. The popularity it would have tied on was also the wrong number: a label's count of `catalog_credit` rows carrying its `label_id` — staff credited under an agency — which on a recent copy was nonzero for 2,269 of 48,098 labels while 36,573 have works, and highest (502) for a voice agency with no works at all.

- **Popularity** on `catalog_labels` is now `ln(1 + works)`, counting distinct live galgame works through `catalog_work_label` — the population of the works index and its `label_ids` facet. Engines and series keep their work counts.
- **Ranking** for `object=company`, `object=engine` and `object=series` with a `q=`: `(text score + 10⁶ × exact) × (1 + popularity)`, where `exact` is 1 when the query, compacted the way `titles_kw` is, equals one of the entity's names or aliases. An exact match therefore ranks above every partial match, exact matches rank by work count, and partial matches weigh text score against work count. The other families, and the empty-`q=` listing (popularity order), are unchanged.

No migration and no index recreate: the mapping already has `popularity`. The query change applies on deploy; label popularity changes on the next daily `reindex-catalog` run, or at once with `reindex-catalog -index catalog_labels`. **Spec unchanged** (2.45.0): the operation's contract does not promise an order.

## Wave — a cover shared by many works loses the election (2026-10-12)

VNDB attaches a bundle release's box art to every work in the bundle. In production 592 cover images sat on three or more works each (3,231 rows); the HOOKSOFT 25th Discovery Box (VNDB r139531, 1000x705) was on 31. Being wide and sharp, such a box won the banner — and, through the any-cover fallback, sometimes the portrait and the list `cover` — of games it does not show; the patch site's resource page printed another game's box as the hero (forum todo #231).

- **Shared** means an `image_hash` held by at least three live works (`deleted_at IS NULL`, status live). Two works sharing art are usually two editions of one game and stay ordinary.
- **Every election tries the work's own rows first** and falls back to its shared rows only when its own rows elect nothing for this viewer: `cover` and `banner` on the detail face, the `covers` slots on every list lane (works list, `ids=`, calendar, release feed, search hydration), and the list's base `cover` without `include=covers`. A pin on a shared row loses too. Candidacy is the viewer's: for a display-safe viewer an explicit own cover is not a candidate, so a shared safe cover still beats it there, while an R18 viewer gets the own explicit cover.
- **Per work, not per slot.** A work whose own art is all portrait gets the screenshot banner (`origin: screenshot`) or `null`, not the shared box. `banner`'s field doc ("the fallback for a work with no landscape cover") now reads as "no landscape cover of its own".
- **One definition.** `nativeWorkCovers` flags each row `shared` in the same query that loads it; the elections only read the flag, so the faces cannot disagree.
- `cover_art_all_explicit` does not move: shared art stays electable as the fallback, so whether a work owns electable safe art is unchanged.

**Migration required**: `go run ./cmd/migrate catalog` against `kun_catalog` (the `migrate-catalog` job on deploy) creates `idx_catalog_work_cover_image_hash`. The shared count runs on every cover election; `uq_catalog_work_cover` leads with `work_id`, so without the index that count is a full scan per request (about 50 ms on a synthetic 400k-row table, about 1 ms with it). Additive; the code is correct without it, only slower, so the order against the deploy does not matter.

No API shape change.

## Wave — the machine zh translates the ja the reader sees (2026-10-12)

The intro faces fold a language to one row by `provenance`, then the human lane (user 1 / curated 12), then `source_id`. `intro-mt` elected the row it translates by `source_id` alone, so a work holding both a curated and a DLsite ja intro showed the curated one and a zh-Hans machine row translated from the DLsite one (source 4), written on that source. About 1,000 site-claimed works rendered a ja beside a translation of a different ja; on work 3993 the translated text was a DLsite promo.

- **One order.** `editspec.IntroFoldOrderSQL` is the per-language fold of the work, label and person intro faces and of the search index's work intros, and the order `intro-mt` (the ja lane and the en last-resort lane) and `entity-intro-mt` (character, person, label) elect their source row by. The character faces add the `derived` preference inside the machine tier only, which the jobs never elect from.
- **The machine row follows its source.** It is written on the elected row's `source_id`; zh-Hans machine rows on any other source are strays, deleted in the same transaction as the write, as before, so the zh-Hans fold has one machine row to show.
- **The next nightly retranslates each work whose election moved, once.** Its machine row sits on the old source, so the run finds none on the new one. Works with importer rows only elect what they did before. The person face gains the human-lane term; no person intro is written on source 1 or 12 today, so nothing moves there.

No API shape change, no migration. **Spec unchanged** (2.46.0).

## Wave — survivor-first work merges and absorb mode (2026-10-12)

A work merge used to union the loser's rows into the survivor and let each read face elect by incidental order, so a merge silently changed what the survivor showed. On production 2,720 olang=ja works showed a `localized.ja` other than their `display_name`; 2,718 were merge survivors. The full rule set is in [01 §9](./01-service-and-contract.md); what changes on the read faces:

- **`localized` (every work face that elects titles — detail, `include=names`, briefs, search hydration — and the `reindex-catalog` document builder).** Inside one provenance and kind, the title equal to `display_name` now sorts before the rest, then id. A merged-in duplicate official title with a lower id can no longer outrank the display name in its own language; elsewhere the id still decides.
- **`cover`, `banner`, the list `cover` and `include=covers` slots.** Rows a merge carried over (`catalog_work_cover.merged_in`) rank below all of the work's own rows. The banner ladder is own landscape cover → own screenshot → merged-in landscape cover → merged-in screenshot (`catalog_work_screenshot.merged_in`). `banner`'s field doc ("the fallback for a work with no landscape cover") reads as "no landscape cover of its own", as it already does for shared bundle art.
- **`covers[]` / `screenshots[]` order.** A merge numbers the loser's rows after the survivor's highest `sort_order`, so the survivor's sequence stays a prefix (screenshots keep their per-source blocks).
- **Refs.** A merge no longer demotes the survivor's own exact refs; only the loser's conflicting exact becomes probable (related for Bangumi/EGS). This applies to person, credit name, label and character merges too.

**Spec unchanged** (2.46.0): no field, enum or description changes; the merged-in flags are not on the wire.

**Migration required**: `go run ./cmd/migrate catalog` against `kun_catalog` (the `migrate-catalog` job on deploy) adds `catalog_work_cover.merged_in`, `catalog_work_screenshot.merged_in` (`boolean NOT NULL DEFAULT false`) and creates `catalog_merge_archive` with `idx_catalog_merge_archive_proposal`. The new code reads and writes these columns, so the migration must run before the new binary serves — the deploy's job ordering does that. Additive; covers moved by earlier merges cannot be identified and stay `false`.

## Wave — rating moderation has its own permission (2026-10-12)

`DELETE /v2/moderation/ratings/{id}` was gated by `requireModerator`, which passes for any catalog review key (`perm.Moderates`). Production's permission console grants `creator` all of them (`catalog.review`, `catalog.claim.review`, the four `edit.catalog.*.review` keys) for curating the catalog, so the 80 accounts holding `creator` could delete anyone's rating on every site — wider than the ruling that only the author and site staff delete ratings.

- New key **`catalog.rating.moderate`**, in the `moderator` bundle and therefore in `admin` and `ren`. It is registered in the permission console, so it can be granted to another role there; it is not moderation authority for the proposal and claim queues (`notModeration` names it).
- The rating moderation delete checks that key alone; the folder moderation faces kept `requireModerator` until the next wave.
- `client_id` on the rating object now says what downstream sites use it for: comparing it with their own client ids to tell ratings written through the site from mirrored ones. `site` is not usable for that — moyu's client is bound to the `kungal` site too.

**Spec is 2.46.1.** Description-only spec change (the two descriptions above); the gate itself narrows who may call. No shape change, no migration.

## Wave — folder moderation has its own permission (2026-10-13)

The same gap as the rating wave, on the four folder moderation faces: `PATCH` / `DELETE /v2/moderation/folders/{id}` and `GET` / `DELETE /v2/moderation/users/{uid}/folders` were gated by `requireModerator` (`perm.Moderates`), so the 80 production accounts holding `creator` could rename, blank, hide or delete anyone's folder, list any account's private folders, and remove every folder an account holds. Deviation 117 chose `perm.Moderates` as "the same union the rest of `/v2/moderation` uses"; the permission console granting `creator` the review keys made that union wider than the forum's `collection.edit_any` / `collection.delete_any`, which only moderator, admin and ren hold.

- New key **`catalog.folder.moderate`**, in the `moderator` bundle and therefore in `admin` and `ren`, registered in the permission console and named in `notModeration`. It is a separate key from `catalog.rating.moderate`; neither includes the other.
- `requireModerator` is gone. Every moderation face that is not a proposal or claim queue now names its key through `requireModerationKey`. `perm.Moderates` still gates the proposal queue.
- Callers checked before the change: the forum's staff edit and delete of someone else's collection and its account purge (`collection.edit_any`, `collection.delete_any`, `user.purge_content` are all moderator-or-above there), and moyu's purge preview, which reads the folders with the acting admin's token and already shows the 403 reason. The forum's purge also deletes ratings, so it already needed `catalog.rating.moderate`, which the same bundles hold.

**Spec is 2.46.2.** Description-only spec change (the four operation descriptions); the gate itself narrows who may call. No shape change, no migration.

## Wave — rating moderation counts only global roles (2026-10-13)

A v2 user token carries the roles of the site its client is bound to beside the global ones, and the catalog's token lookup handed `UnionRoles(claims.Roles, claims.SiteRoles)` to every gate. A site's `moderator` role therefore resolved to the `moderator` bundle and passed `catalog.rating.moderate`: production's forum and moyu each have 41 site moderators, 39 of them with no global role, and every one could delete any rating from every site through their site's token. The forum hid its button behind its own `rating.delete_any` (admin/ren), so the hole was reachable but unused; moyu's first rating PR (#104) would have shown the button to its moderators. The owner ruled that a site's moderator moderates that site, not the shared ratings.

- `UserIdentity` carries `SiteRoles` apart from `Roles`. The request's `user_roles` is still their union, so every other gate is unchanged; a new context value holds the global roles alone.
- `requireModerationKey` takes the role set to judge. The rating moderation delete passes the global roles; the four folder moderation faces pass the union as before, because the forum's site moderators edit and purge collections through them.
- The permission console's line for `catalog.rating.moderate` says a site role does not grant it.
- Callers checked: the forum's account purge deletes the target's ratings with the operator's token and refuses the whole purge before deleting anything when NextMoe answers 403, so a site-only moderator can no longer purge an account that has ratings. Every production purge so far (7) was run by a global admin. moyu deletes others' ratings only for admin/ren; letmoe's staff delete is in progress against the same key.

**Spec is 2.46.3.** Description-only spec change (the operation description); the gate itself narrows who may call. No shape change, no migration.

## Wave — works sort by one source's rating (2026-10-13)

letmoe's users asked to browse the 图鉴 (`/works`, which pages `GET /v2/catalog/works`) by Bangumi or VNDB score. The list already carried every source's `score` and `vote_count` under `include=ratings`, but nothing could order by them.

- **Five sort keys, descending only**: `rating_bangumi`, `rating_vndb`, `rating_erogamescape`, `rating_dlsite`, `rating_nextmoe`. They are search sorts (`collect.SearchSort`), so they combine with every filter the search lane takes — `tag_id`, `company_id`, `olang`, the release dates, `content_rating`, `nsfw`, `exclude_tag_*`, `facets=`, `page=` and cursors — and the `ids=`/`refs=` batch lane orders by id, as it does for `popularity`.
- **No combined score.** Each source keeps its own scale (bangumi 1-10, vndb 1-10, erogamescape 0-100, dlsite 1-5) and its own population, so each key ranks one source.
- **Shrinkage.** bangumi, erogamescape and dlsite publish a plain mean (erogamescape a median), so a work with one perfect vote would lead. They rank by `(C·m + n·score) / (C + n)`, with `n` the source's `vote_count`, `m` that source's mean score over the indexed works (recomputed by every reindex), and `C = model.RatingPriorVotes` = 10, the prior the `nextmoe` aggregate already uses. vndb's `score` is VNDB's own Bayesian `c_rating` and `nextmoe`'s is already shrunk with the same `C`, so both rank as published; shrinking them again would rank by a number no page shows. On the 2026-09-26 production copy `m` is 5.88 / 62.5 / 4.08 and the top 50 of each source holds no work under 10 votes. Empirical Bayes (`σ²_vote / τ²` from the histograms) suggests 2–7; 10 is the conservative side of that.
- **Missing last, ties by id.** An unrated work has no `rating.<source>` field and sorts `missing: _last`; the tie-break is a new numeric `catalog_id` on the works documents, ascending. `popularity` deliberately plays no part, so the unrated tail is in id order.
- **Index**: the works mapping gains `catalog_id` (long) and a `rating` object of five floats, written only by the nightly `reindex-catalog` (`loadWorkRatingSort`), so the order lags rating changes by at most a day, as `popularity` does.
- **No `SchemaVersion` bump.** `EnsureIndexes` now PUTs the current properties onto an index whose version already matches; OpenSearch adds new fields in place and refuses a changed one, and that refusal names the bump-and-recreate path. The last two bumps (1→2 for the character trait fields, 2→3 for `popularity_sfw`) were both purely additive, and each recreate left every catalog search empty for about 90 seconds; this rollout is a plain reindex with no gap.

**Spec is 2.47.0.** Additive: five sort tokens and the works list description. No SQL migration; after deploy, `reindex-catalog -index catalog_works` (or the next nightly run) adds the fields and fills them.

## Wave — relation briefs carry cover and release date (2026-10-13)

The three sites are adding a 关联作品 block to the work page. Every relation brief shipped `cover: null` and `release_date: null`. letmoe fetched covers with a second, batch call by id, and kungal and moyu would have needed that same call just to draw a card and sort it.

- **`include=relations` and `GET /v2/catalog/works/{id}/relations`** now fill the related work's `cover`, `release_date` and `release_date_precision` (`attachRelationMedia`). They take one batched query each for dates, covers and image meta, whatever the number of relations.
- **`cover`** is the portrait slot that the related work shows on its own detail: the same election (`pickCoverSlots`) and the same gate. A sexual cover can be returned only to an `nsfw=true` caller, and only when the related work is display-NSFW. A display-safe cover still wins its tier, as on the works list. `banner` stays null.
- **`release_date`** is the earliest live release, `earliestReleaseDatesFor` as on the works list, so a related work sorts by the same date it shows in the list. `release_status` follows from it.
- Series siblings, appearances and credit-name credits still ship these fields as null. Nobody has asked for them, and the credit lists can run to hundreds of works.

**Spec is 2.48.0.** Additive: existing nullable fields now carry values, plus one description. No migration.

## Wave — request examples for user-data writes (2026-10-13)

The developer portal built curl bodies from required fields only, with `0` for every number and the first enum member for every string. `PUT /v2/me/work-records/{work_id}` therefore showed `-d '{}'` (that PUT deletes any part the body omits) and `PUT /v2/me/ratings/{work_id}` showed `overall: 0` with `recommend: strong_no`, which is a 422. The write structs for work records, ratings, playtimes, work states and folders now carry `example` tags. Nothing else on those fields changed.

**Spec is 2.48.1.** Examples only; no shape change, no migration.

## Wave — third-party apps write ratings (2026-10-14)

Ratings were first-party only: `PUT /v2/me/ratings/{work_id}` and the `rating` block of `PUT /v2/me/work-records/{work_id}` answered `403 FIRST_PARTY_ONLY` to a third-party app's token, because a short review is public on every site and only the sites ran a content check before writing. The owner ruled that a user signed in to a third-party app may rate through it, as they may report playtime.

- **The gate is gone.** Any app holding a user access token may write a rating, with no scope. `FIRST_PARTY_ONLY` had no other caller and is removed from the problem registry.
- **The catalog checks third-party short reviews.** A first-party site still checks its own writes, so the catalog does nothing for them. When a third-party app sends a non-empty `short_summary` that differs from the stored one, the catalog runs trust's word-list check first (site `nextmoe`, 500 ms, fail-open). `deny` is `422 VALIDATION_FAILED` at `/short_summary` (`/rating/short_summary` on work-records) with reason `NOT_ALLOWED_VALUE`, and nothing is written; `hold` writes and logs the matched terms. After the write the review goes to trust's scan as kind `user_rating` with the rating id as subject. A flagged review is removed with `DELETE /v2/moderation/ratings/{id}`; the kind has no callback.
- **Wiring.** The catalog calls trust with the community service's forwarder client, which already sits in `KUN_TRUST_FORWARDER_CLIENT_IDS` and may therefore name the wire site `nextmoe`; no new secret. `migrate-trust` seeds `(nextmoe, user_rating)` because trust's ensure face binds the site from the caller's client and this client has none.
- **One asymmetry kept.** A third-party work-records PUT without a `rating` still leaves the rating as it is, where a first-party one deletes it. Third parties were documented to omit it, and Kireibox already reports playtime with a third-party token; turning omission into deletion would erase ratings users wrote on the sites. A third party removes a rating with `DELETE /v2/me/ratings/{work_id}`.

**Spec is 2.49.0.** A refusal disappears and a 422 reason appears on two writes; descriptions change; `FIRST_PARTY_ONLY` leaves the problem registry. Migration: the `migrate-trust` seed above, additive and idempotent; it runs with the deploy.

## Wave — Bangumi game positions use the shared roles (2026-10-13)

A data-browser user reported the same creator twice on one work's staff list, e.g. 魁 under 脚本 and again under 剧本 on work 4. Two causes; this wave fixes the first.

- **Roles.** The role registry is generated from Bangumi's position table by name, so Bangumi's game positions got roles of their own (`剧本`, `原画`, `音乐`, `导演` as `director-direction`, `制作总指挥`) beside the ones VNDB, ErogameScape and DLsite share. Production had 7,545 scenario × 剧本 pairs over 5,675 works, 2,353 music × 音乐 pairs and 405 director × director-direction pairs: one creator, one work, two roles. The generator now maps those five positions (`4:1004`, `4:1006`, `4:1013`, `4:1016`, `4:1018`) onto `scenario`, `music`, `illustration`, `director` and `executive-producer`; a generated role no position maps to is written `deprecated`, which retires `剧本`, `原画`, `音乐` and `制作总指挥`. `director-direction` stays live because the anime position `2:2` still uses it.
- **The seed only ever updated `note` on an existing mapping row**, so a changed `role_id` in the generated file would never have reached a database that already had the row. It now updates `role_id` too, and roles take `is_deprecated` from the generated file.
- **Existing credits.** `cmd/repair-bangumi-game-roles` (dry run by default, `--apply`, `--receipts` with the full row before) moves bangumi-sourced credits on game works from each generated role to its shared role, and deletes the ones whose twin (same work, credit name, character) already exists under the shared role. It touches the affected works. Run it after this deploys: until then, bangumi credits already written keep the retired roles, and new imports already use the shared ones (the importer reads `catalog_source_role_map`).
- **Not in this wave:** the same name held by several credit-name records (one per source) on one work. Those records were never merged because `catalog-dedup-batch` buckets by work, role and folded name, and the role differed; with the roles aligned, its existing `orphan-creditname`, `mixed-creditname` and `credit_name` classes see them.

**No spec change.** Role keys on credit groups change in the data, not the schema; four roles report `deprecated: true`. The migrate job reseeds the registry; the repair is a manual step after deploy.

## Wave — retire the rating importer (2026-10-13)

All three sites now write ratings through `/v2` and mirror them back, so the one-off importer had no run left: running it after a site's switch would re-import the site's own mirror.

- **Deleted** `cmd/import-user-ratings` and `internal/jobs/ratingimport`. Neo's `/root/rating-import/run.sh` had already been retired to an exit-1 stub on 10-12.
- **`catalog_user_work_rating_import`** (the importer's ledger) had no other reader. Its model is gone and `migrate` no longer creates it; the production table stays until it is dropped.
- **Kept**: the id floor of 1,000,001 on `catalog_user_work_rating`, since the forum's ids live below it.

## Wave — a merge survivor's claim is never hidden (2026-10-13)

On 2026-10-12 seven forum folds retried every 30 minutes because their merge survivors (206713, 226964, 226966, 227000, 227001) were hidden, only by the 2026-07-31 `w1-resite backfill`. Two of the eight sources were live forum pages and six were unclaimed. The 09-22 case was the same shape: 5788, a 42,200-view page, folded into the hidden stub 61101.

- **Guard** (`ErrHiddenSurvivor`): a work merge whose target's claim is hidden and whose source's is not is refused at propose, approve and execute; the admin face answers 409. Both hidden still merges.
- **Census**: a pair of one hidden claim and one unclaimed work goes to the new manual bucket `hidden-claim`; two claims stay `both-kungal`. A hidden claim therefore never lands in an auto merge group.
- **LLM queue**: the same pair is deferred with `kept_apart_hidden_claim`, a kept-apart stamp re-planned nightly.
- **`-mode approve` / `-mode execute`** hold such a proposal instead of failing the run, counted as `hidden_survivor_held`.

Why not let the unclaimed side win: the hide may be a moderation ban as easily as a stale backfill, and retiring the hidden work drops its claim. A person decides: unhide, or file the hidden side into the other.

No spec change, no migration.

## Wave — public play records and the privacy switch (2026-10-13)

The sites' profile pages want a game library: what someone wants to play, is playing, finished, paused, dropped. Until now another person's play states were visible only through the ratings they had written (a rating carries its author's `work_state`); an unrated state and every playtime were readable by their owner alone.

- **`GET /v2/work-records?user_id=`** lists the works an account has a play state on, as `work_record` items (the shape `/v2/me/work-records/{work_id}` answers its owner): `work_state` (never null here), `playtime` (the most minutes any app reported) and `rating`. Newest first by the state's `updated_at`, `cur_` cursor. A work with only a playtime or only a rating is not listed, and works that are not live are left out. Same gate as `/v2/ratings`: an application key or a user token with `catalog:read`.
- **Filters and counts**: `state=` (closed, comma-separated) and `content_limit=sfw|nsfw` (the works list's display axis, through the same `displayLimitWhere`). `facets=state` returns all five buckets in vocabulary order, zeros included, after the same filters, and `include_total` counts them; both come from one `GROUP BY`. A site that hides nsfw works sends `content_limit=sfw` and gets a list and counts that agree.
- **Privacy**: new table `catalog_user_privacy`, no row = public. Play records are public by default, existing accounts included (a product decision of 2026-10-13, taken knowing the forum's playtime page had promised privacy). An account set to private is `403 PLAY_RECORDS_PRIVATE` to everyone but its own user token; 403 rather than 404 because a profile must tell "hidden" from "nothing recorded". One switch covers states and playtimes. Ratings stay public either way and keep carrying the author's state.
- **`GET /v2/me/privacy`** and **`PATCH /v2/me/privacy`** (`{"play_records":"private"}`) answer any user token, third-party apps included, with no scope — the same rule as the rest of the person-gated `/v2/me` surface since third-party apps may write ratings. A PATCH that changes nothing leaves `updated_at` alone.
- `WorkRecord`'s field docs now say "the account's" instead of "the caller's", since the shape answers both faces.
- New problem code `PLAY_RECORDS_PRIVATE` (catalog, 403). Account purge deletes the privacy row.

**Spec is 2.50.0.** Additive: one public operation, two `/v2/me` operations, one problem code. Migration: `go run ./cmd/migrate catalog` creates the empty table (the `migrate-catalog` job on deploy); no backfill.

## Wave — the owner's own play-record list (2026-10-14)

The four downstream integrations of `/v2/work-records` (kungal, moyu, letmoe, the kungal App) all hit the same wall: the owner reading their own library through the public face needs a user token with `catalog:read`, and none of their user tokens carries it. Adding the scope would have meant changing four clients, widening every live session, and a forced re-login in the App, where an authorize request naming a scope the client lacks fails as a whole (OP error 15006).

- **`GET /v2/me/work-records`** answers the bearer's own records with the parameters, order and facets of `/v2/work-records`, minus `user_id`. The privacy switch does not apply. Same gate as `/v2/me/work-records/{work_id}`: a user token, no scope. The owner's view of their profile reads this; visitors read the public face with the site's application key. The public face still answers the account's own token, for a caller that does hold `catalog:read`.
- **Facet wording corrected.** `facets=state` counts after the same filters as the items, `state=` included, as every v2 facet does (the search lane's aggregations are the same). The 2.50.0 description said "one request fills a row of tabs", which held only for a request without `state=`; downstream read it as disjunctive faceting. The counts for a row of tabs come from a request without `state=`.
- Both list faces share `WorkRecordFilterInput` (`state`, `content_limit`), exported for the same huma reason as `CollectionInput`.

**Spec is 2.51.0.** Additive: one `/v2/me` operation and two descriptions. No migration.

## Wave — catalog mints every external link (2026-10-19)

Downstreams were building identity URLs out of `refs` themselves, and one of them got it wrong at scale: kungal built `vndb.org/s<ref>` from a credit name's vndb ref, which is a staff **alias** id, and linked 60,925 of 60,930 names to someone else (alias 447 is 小倉結衣 = s267; s447 is 村上和也). moyu had the same bug (alias 26940 = 榎木実佳 = s987, while s26940 is 甲斐祐子). Deviation 37 had already made person `links[]` mint the two page-addressable person anchors; this wave finishes the job, so that turning an anchor into a URL happens only in catalog. `refs` stay identity anchors; downstreams render `links` only.

- **`links[]` element:** `{source, url, is_identity, page_id?}`. `is_identity` is true for this entity's own page on an upstream catalog, minted from an exact anchor, and false for web presence (official site, social account, store page). It is a bool and not a `kind` enum because G8 forbids a property named `kind`, the name v1 overloaded with disjoint vocabularies. `page_id` is set on identity links only, with pattern `^[a-z]?[0-9]+$`. It is the upstream page's own id as it appears in `url`, always a JSON string: vndb `v17`/`s267`/`p24`/`c88`, numeric for the rest. Identity links come first, then related ones, each in `(source_id, external_id)` order.
- **Identity templates, each shape-guarded** (a wrong-shaped id is skipped, never guessed):

  | entity | vndb | bangumi | erogamescape | other |
  |---|---|---|---|---|
  | work | `v\d+` → vndb.org | `bgm.tv/subject/` | `game.php?game=` | howlongtobeat `/game/`, steam `/app/` |
  | company | `p\d+` → vndb.org | `bgm.tv/person/` (bangumi companies are person rows, type 2/3: 3,169/3,169 in prod) | `brand.php?brand=` | |
  | character | `c\d+` → vndb.org | `bgm.tv/character/` | `character.php?character=` | |
  | person / credit name | `s\d+` → vndb.org | `bgm.tv/person/` | `creater.php?creater=` | |

  dlsite and dmm stay out: their storefront URLs depend on a site section the stored code does not carry. curated is an internal id.
- **Credit names** list the name's own pages first. The vndb alias resolves through `src_vndb.staff_alias` (prod: 61,760/61,760 resolve, 99.7% same name). Next come the linked person's identity pages, for any source the name has none of. The person's related links come last. If the name's own anchor and the person's anchor for one source disagree (9 bangumi cases in prod), the name's own anchor wins. If `link_visibility` hides the person, both the vndb staff page (it lists every alias of the person) and every person-level link are withheld.
- **erogamescape `creater.php` is no longer "unverified":** all 38,185 credit-name EGS anchors in prod were checked against the EGS mirror's creater names. 37,899 match exactly, 278 are the EGS name plus a bracketed alias, and 8 are the same person under another spelling or a company rename. None points at someone else.
- **One link per address.** Links are compared after lower-casing the host, dropping `www.` and a trailing `/`, and treating `twitter.com` as `x.com`. Of duplicates, the more specific is kept: identity, then a named source (twitter/cien/steam/pixiv), then `official_site`, then `web`. The forum counted 32 companies and 55 works whose `official_site` and `cien`/`web` rows named the same page twice.
- **Related templates are now shape-guarded too.**
  - Company `steam` rows hold whole store URLs, and the bare app template had produced `…/app/https://…`. A whole URL now passes through only for steam and pixiv, and only on their own host.
  - `web` must be an http(s) URL.
  - `official_site` must be an http(s) URL or a bare host, so values like `（已失效）http://…` are skipped.
- `characters` gains `include=links` on every lane. `works/{id}/links` answers the same items as `include=links`, identity first.
- `dto.PublicWorkLink` / `PublicPersonLink` / `PublicLabelLink` collapsed into `dto.PublicLink`, minted by `service/public_links.go`.

**Spec is 2.52.0.** Additive: a required `is_identity` and an optional `page_id` on `WorkLink`, and `links` on `Character`. Behaviour change: identity entries now appear in `links[]`; a consumer that still builds identity URLs from `refs` should skip `is_identity` entries until it stops. No migration.

## Wave — one editing policy, runtime-configurable, with quota tiers and a central editor (2026-10-19)

Every first-party site now proposes under the same policy, and the policy is data. Before this wave each site carried a Go overlay: kungal (forum and moyu) proposed openly, letmoe needed `catalog.edit.trusted` to propose at all and automerged only on its own claims, and every other site fell back to "propose needs `edit.catalog.*`".

- **Code defaults** (`editspec/policy.go`):

  | type | propose | review | automerge | owner review |
  |---|---|---|---|---|
  | `catalog.work`, `catalog.release` | open | `perm:edit.catalog.<type>.review` | `trusted_or_review` | yes |
  | `catalog.character`, `catalog.label` / `tag` / `engine` / `series` | open | `perm:edit.catalog.<character\|taxonomy>.review` | never | no |

  `trusted_or_review` is a new automerge mode: the trusted tier (`catalog.edit.trusted`, never for a third-party app) or anyone who may review the field. Site no longer enters policy evaluation at all; `EntityTypeSpec.SiteOverlays` is gone.
- **Runtime overrides.** `edit_policy_override` (kun_catalog) holds per-type (`field_key = ''`) or per-field overrides whose NULL attributes inherit: code default → type override → (for a `.suppressed` companion) the parent field's override → the field's own. `editing.PolicyStore` reloads on every write and polls every 30 s; an orphaned row (removed field or type) is skipped with a warning instead of taking the table down. Every write lands in `edit_policy_override_audit` (who, when, before, after). Rules may only name catalog permissions (`perm.Known`).
- **Console API** on the catalog admin face, gated by the new `edit.policy.manage` (admin, ren): `GET /api/v1/admin/catalog/edit-policy` (default / override / effective per type and field), `PUT` and `DELETE …/edit-policy/overrides`, `GET …/edit-policy/audit`.
- **Bundles in code.** moderator now carries every `edit.catalog.*` key and its `.review`, plus `catalog.edit.trusted` and `catalog.claim.trusted` — production had granted exactly these through the permission overlay. New `editor` bundle: the four propose keys and `catalog.edit.trusted`, no review. creator is untouched (its production overlay rows stay authoritative).
- **Quota tiers.** reviewer (any `edit.catalog.*.review`) › editor (`catalog.edit.trusted` without review) › user. Settings, all hot: `catalog.proposals_per_day` (user, 100), `catalog.proposals_per_day_editor` (500), `catalog.proposals_per_day_reviewer` (1000), `catalog.direct_edits_per_day_editor` (100), `catalog.open_proposals_max_user` (30), `…_editor` (100), `…_reviewer` (0 = no cap). `catalog.proposals_per_day_trusted` is retired; production had no override row for any `catalog.*` key, so nothing carried over. An editor past the direct-edit allowance still files: the proposal loses the trusted tier and queues. A full open-proposal backlog answers 429 `QUOTA_EXCEEDED`, like the daily limit.
- **`GET /v2/me/edit-quota`** returns the tier and `limit` / `used` / `remaining` for proposals, direct edits and open proposals (`limit: null` = no limit). `/v2/me/edit-capabilities` gains `quota_tier`, `quota_exhausted` (then every `can_propose` and `would_automerge` is false) and `central`; `would_automerge` is false for an editor past the allowance.
- **Central editor.** catalog site `editor` (the editor.nextmoe.com client) is not a tenant: its moderation queue, proposal reads and decisions span every site, it may revert an entity another site claims, and `/v2/me/proposals` lists the caller's proposals from every site. Downstream sites keep their fences.
- New indexes: `idx_edit_proposal_proposer (proposer_uid, created_at)`, `idx_edit_revision_actor (actor_uid, created_at)`, for the quota counts.

**Behaviour deltas.** kungal (forum, moyu): unchanged for users, owners and admins; moderators now automerge their work and release edits in code as they already did in production. letmoe: anyone may propose (before: only `catalog.edit.trusted`); the trusted tier lands its edits on every work, not only letmoe's claims; a letmoe claim no longer lands an untrusted edit because it is letmoe's; character and taxonomy proposals are open to everyone and never automerge. Other sites (news, sticker, nextmoe): proposing no longer needs `edit.catalog.*`.

**Spec is 2.53.0.** Additive: `GET /v2/me/edit-quota`, three properties on `EditCapabilities`, descriptions. Migration: `go run ./cmd/migrate catalog` on `kun_catalog` (the prod `migrate-catalog` job) creates the two policy tables and two indexes.

## Wave — characters and companies become fully editable (2026-10-19)

E2e of the editor platform. New field keys (both types stay `sharedEntityPolicy`: open propose, never automerge):

| type | field | shape | protection |
|---|---|---|---|
| `catalog.character` | `traits` | `{trait_id, spoiler (vocab spoiler), lie}`, ≤300 | curated lane (`catalog_character_trait_link.source_id = 12`) + `traits.suppressed` (`trait:<id>`) |
| | `image_hash`, `figure_hash` | image hash or null; clears the `*_source_hash` twin | `field_provenance` stamp |
| | `instance_of` | character id or null; one level deep, never self, a main never becomes an instance | stamp; follows character merges |
| `catalog.label` | `latin`, `lang`, `kind` (vocab `company_kind`), `note`, `logo_hash` (null = `''`) | scalars | stamps |
| | `aliases` | the character alias shape; kind 2 search hints stay machine-owned | curated lane + `aliases.suppressed` (`alias:<kind>:<lang>:<text>`), filtered on every read path |
| | `relations` | `{label_id, relation (vocab company_relation, codes 1–8)}`, ≤200 | curated lane + `relations.suppressed` (`relation:<code>:<label_id>`, segment 3 follows label merges) |

- **Trait links gained `source_id`** (`smallint NOT NULL DEFAULT 2`): every existing link came from the VNDB importer and chartraits never names the column, so the constant default is both the backfill (metadata-only) and what it keeps writing. The unique key is still `(character_id, trait_id)`, so a curated element on an imported trait takes that row over; chartraits' upsert skips curated rows and suppressed pairs. Dropping a curated element hands the trait back to the next import; hiding it is the `.suppressed` field's job.
- **A trait that is not `applicable` is refused when the proposal is submitted** (2026-11-20), not only when it merges: `FieldSpec.ValidateDB` runs the same check `Apply` does on create, birth and amend, so the 422 on `catalog.character.traits` reaches the proposer instead of a reviewer. Before this, a contributor could pick a heading such as trait 635 ("Oral Sex") from the editor's picker, the proposal stored cleanly, and merge failed with an English message the reviewer had to decode. The reason text is now Chinese and names the trait.
- **Trait and relation suppression are enforced on write**, like work tags: the suppression edit deletes the upstream rows and every writer skips them (chartraits; labelrelations filters its rebuild through `editspec.SuppressedLabelRelations`). No read face filters those tables. Label aliases follow the character alias model instead (read-path predicate `NotSuppressedLabelAliasSQL` in public names, merge demotion, search reindex, the label matcher and both MT glossaries).
- **A company relation is a mirrored pair** (see the LabelRelation pairs). The editor writes and drops both rows together, so editing a fact from either company changes the other company's snapshot too; a suppression from either side hides both rows and keeps both out of the import.
- **Fill-only writers respect a hand-set or hand-cleared column** through `editspec.NotHumanFieldSQL`: charportraits, getchuportraits, figurecutout (never cuts a hand-set image), labellogos (candidates and write), backfill-character-instances.
- **Merges**: a curated trait link or label alias wins over the survivor's upstream twin; label suppression rows move to the survivor (`suppressedRowStmts`), and suppressed trait links / relations are purged on the survivor afterwards.
- **Image keep-alive**: the edit-history refping now also reads the scalar image fields (`catalog.character.image_hash` / `figure_hash`, `catalog.label.logo_hash`) from revision snapshots, baselines and open proposals.
- **Not editable, on purpose: `catalog_character.extra`.** It is a single `bgm` namespace holding Bangumi's infobox verbatim (15,300 characters), written by charattrs and returned only by the S2S character face, never by `/v2`. Editing it in place would make the `bgm` namespace stop meaning "what Bangumi says"; making it editable needs a first-party infobox model (a curated namespace and a read-face merge), which is a separate decision.
- New vocabulary `company_relation` (closed, 8 tokens, coded from 1). No change to the v2 document.

Migration: `go run ./cmd/migrate catalog` on `kun_catalog` (the prod `migrate-catalog` job) adds `catalog_character_trait_link.source_id`.

## Wave E2b — persons and credit names are editable (2026-10-19)

Two new editing families, both shared entities (`sharedEntityPolicy`: propose open, review by `perm:edit.catalog.person.review`, never automerge), gated by the new `edit.catalog.person` / `edit.catalog.person.review` (moderator, admin, ren; `editor` gets the propose key only).

- **`catalog.person`** — `gender` (vocabulary `gender`), `birth_year` / `birth_month` / `birth_day`, `photo` (image hash from `/v2/me/edit-images`; `""` clears it), `primary_credit_name_id` (must be one of the person's names; writes `display_name` with it), `intros` (curated lane, the per-lang fold already puts the human lane first), `links` (curated lane: the person's vndb / bangumi / EGS page is asserted as a *probable* anchor, anything else is a related link) and `links.suppressed` (identity `link:<source>:<external_id>`). Only related links can be suppressed: an identity anchor is what the importers match on, so hiding one on the page is refused and left to split/detach. `catalog_person.description` is not a field — it is empty in production; `catalog_person_intro` is the text.
- **`catalog.credit_name`** — `name` (cleaned; renaming a person's primary name renames the person), `latin`, `lang`, `kind` (new vocabulary `credit_name_kind`), `link_visibility` (new vocabulary `link_visibility`), `note`, `person_id` (attach / reassign / detach; credits keep pointing at the name, so they follow it; detaching or moving a person's last name is refused — merge the person instead; the losing person re-elects its primary name by credit count) and `aliases` / `aliases.suppressed` (same shape and identity as character aliases; search hints stay machine-owned). Credit names have no `links` field: their only external refs are identity anchors, and the page renders the person's links.
- **Human edits survive the jobs.** Every scalar column is stamped `curated`. `personphotos` no longer refills a photo a person cleared and writes only its own provenance key; `creditsplit` does not unlink a human attribution; the person-link candidate lanes leave a name a person detached as an orphan (`NeedsManual`); a person merge keeps a hand-entered birth date whichever key it was stamped under.
- **Merges.** Person and credit-name merges now decline the loser's open proposals and move (and archive) its suppression rows; a curated alias on the losing credit name wins over the survivor's upstream twin. The image refping keeps a pending `catalog.person.photo` alive.
- **Photo uploads.** `/v2/me/edit-images` accepts `preset=photo` (sized like the personphotos job, `catalog_logo`).
- **Read faces.** Name aliases and person related links honour their suppressions everywhere they render (credit-name detail, localized names, person links shown on a credit name).

**Spec is 2.54.0.** Additive: `person` and `credit_name` on every editing family enum (`target_object`, `/v2/catalog/schemas/{object}`, `/v2/me/edit-capabilities/{object}`, the proposal and revision filters), vocabularies `credit_name_kind` and `link_visibility`, `photo` on the edit-images `preset`. No migration.

## Wave — editor support faces: edit context and people on edit records (2026-10-19)

Two faces the editor at editor.nextmoe.com needs so it never shows a bare uid or guesses an identity key.

- **`GET /v2/me/edit-context/{object}/{id}`** (catalog:edit, site-bound user token, same site rules as edit-capabilities). One entry per registered field, companions included:
  - `value` — the engine snapshot, exactly what a proposal is written against. For a list field whose importers keep their own rows this is the human lane only.
  - `provenance` — for scalar fields, the `field_provenance` history of every column the field lands in (`{column, history:[{source, human, at}]}`, newest first). Read off the entity's head row once per table.
  - `rows` — for list fields stored per source, every stored row (`source {key, display}`, `human_lane`, `identity`, `suppressed`, `present`, `value`, `machine_translated`, per-row `field_provenance` where the table keeps one), then every suppression whose row is gone (`present: false`). Capped at 1000 rows per field with `rows_truncated`. `null` for scalars, `.suppressed` companions and list fields stored as one value on the entity row.
  - `identity` is computed with the same SQL helpers the read paths filter on (`WorkTitleIdentitySQL`, `WorkTagIdentitySQL`, `CreditIdentitySQL`, `RosterIdentitySQL`, `CharacterAliasIdentitySQL`, `LabelAliasIdentitySQL`, the credit-name aliases' reuse of the character-alias formula, the `link:<source>:<external_id>` key of a person's related links, and the `trait:` / `relation:` keys the write-time suppression of traits and company relations matches), so a key taken from this face and sent in `<field>.suppressed` is accepted by the companion's KeyCheck and hides that row from every read face. An upstream tag with no canonical tag has no key.
  - Source display names come from the `sources` vocabulary; `catalog_source` itself has no name column.
  - The table behind every list field lives in `service/edit_context.go` (`contextRowSources`); `TestEditContextCoversEveryListField` fails when a list field is registered with no entry and no reason in `snapshotOnlyListFields`, or when a field with a `.suppressed` companion maps to rows without identity keys. A wave that registers a new list field adds its row source there.
- **People on edit records.** `ProposalRecord` gains `proposer` and `decided_by`, `Amendment` gains `amender`, `Revision` gains `actor` and `amender`: `{object: "user", id, name, avatar}` for the uid the record already carries. A huma transformer fills them on every response body that is a proposal, a revision, or a list of either, with one batched read of the infra `users` table per response (`cmd/catalog/users.go`). Erased, soft-deleted and unknown accounts read `已注销#<id>` with no avatar, matching the name erasure writes. A failed lookup leaves the objects `null` and logs.

**Spec is 2.55.0.** Additive only: one operation and new response properties. No migration.

## Wave — humans can hide and regrade upstream rows (2026-10-19, E2a)

Until this wave a person could only **add** to the multi-source lists; a wrong upstream row could be neither hidden nor corrected.

**Row suppression.** Each list below gained a `.suppressed` companion (pillar 5: the row stays in its importer's table, every render face drops it, an importer may re-insert it and it stays hidden). Identity keys follow D13 and are built from row content, never from row ids:

| Field | Identity key | Notes |
|---|---|---|
| `catalog.work.labels` | `label:<label_id>:<kind>` | `label_id` is a TagLabel ref, so label merges follow it |
| `catalog.work.engine_ids` | `engine:<engine_id>` | hides the edge on both halves of `WorkEnginesSQL` (work table and release `engine_id`) |
| `catalog.work.series_ids` | `series:<source_id>:<external_id>` | workseries/derivedseries rebuild series under new ids, so the key is the series anchor |
| `catalog.work.links`, `catalog.label.links` | `link:<source_id>:<external_id>` | exact anchors are refused (422): they are corrected through the match queue |
| `catalog.work.covers` / `.screenshots` | `cover:<hash>` / `screenshot:<hash>` | |
| `catalog.work.intros`, `catalog.character.intros`, `catalog.label.intros` | `intro:<source_id>:<lang>` | hiding a row promotes the next row of that lang in the fold; hide every row to blank a lang |

Tag and series intros got none: neither has an upstream writer (21 and 119 rows, all single-source).

`MaxSuppressed` is about twice the production per-entity maximum (census 2026-10-19: labels 14, engines 5, series 3, work links 47, label links 21, covers 104, screenshots 79, work intros 7, character intros 6, label intros 4).

Read points that now filter: work labels (detail, `read_labels`, label works list and count, works-list label filter and rollup, taxonomy label edge, label rollup edge and `via`, calendar followed-label filter and company-kind exclusion), engines (`VisibleWorkEnginesSQL` in works list, taxonomy, work detail engines, reindex facets and popularity), series (work→series, series→works, works-list filter, taxonomy edge, reindex facets and popularity), links (the link face shared by every entity; `include=links`), covers and screenshots (`nativeWorkCovers` / `nativeWorkScreenshots`), intros (work, character detail and list, label), the search reindex (external refs, work intros), and the two MT jobs, which no longer translate a hidden source row. Deliberately not filtered: identity-anchor reads (refs, dlsite store anchors, credit-name links — anchors cannot be suppressed), image GC references, merge/dedup machinery, LLM dossiers, and `cover_art_all_explicit` (it still counts a hidden cover's grade).

`Cover` and `Screenshot` on `/v2` gained `identity` (echo it back for the companion; never rebuild). Identity keys for every other row come from the per-field edit-context face (wave E2h), not from the read faces. Its `rows` publish them through the same helpers the read paths filter on (`WorkLabelIdentitySQL`, `WorkEngineIdentitySQL`, `SeriesIdentitySQL`, `ExternalRefIdentitySQL` for non-anchor links only, `CoverIdentitySQL`, `ScreenshotIdentitySQL`, `IntroIdentitySQL`), and `covers_upstream` / `screenshots_upstream` list the same cover and screenshot rows with their per-row `field_provenance`. Spec 2.56.0.

**Regrading upstream media.** Two new UPDATE-only fields, `catalog.work.covers_upstream` (`image_hash, kind, portrait_pinned, sexual, violence`) and `catalog.work.screenshots_upstream` (`image_hash, caption, sexual, violence`). Their value is every non-curated row with its current (effective) values; all members are required so a missing grade cannot read as 0; a hash the work does not have upstream is a 422; pinning an upstream cover while a curated cover holds the pin is a 422 (the keys sort after the curated fields, so one proposal can move the pin). Every changed column is stamped `curated` on its own row (`catalog_work_cover.field_provenance`, `catalog_work_screenshot.field_provenance`, new). The jobs read the stamp: imagegradesync never rewrites a stamped `sexual`, repincovers leaves a work with a stamped pin off the ladder, and vndbcovers' byte-identical relabel keeps each stamped column (`kind`, `portrait_pinned`, `sexual`, `violence`) while still moving the row to its lane. The other media writers only insert (`ON CONFLICT DO NOTHING`).

**Titles.** Title rows carry no source, so the field keeps whole-set replacement plus its existing `.suppressed` companion. A removal sticks only when the same proposal also suppresses the row: of 224 titles people removed since titles became an engine field (111 works), 22 are back today. The editor must therefore send the removal and the suppression together; enforcing it in the engine needs a patch-normalization hook and is left open.

**Migration.** `go run ./cmd/migrate catalog` on `kun_catalog` (the prod `migrate-catalog` job): `field_provenance jsonb NOT NULL DEFAULT '{}'` on `catalog_work_cover` (134,103 rows) and `catalog_work_screenshot` (325,308 rows); a constant default, so no rewrite. Merge-archive restore now coalesces a missing `field_provenance`, so a row archived before the column existed still restores. Label merges now carry the loser's suppression rows to the survivor.

## Wave E2d — release attributes and release-level companies are editable (2026-10-20)

New `catalog.release` field keys (releases stay `ownedEntityPolicy`):

| field | shape | stored in | protection |
|---|---|---|---|
| `platforms` | platform tokens, unique, ≤64 (vocab `platform`) | `extra.platforms`, and `platform` = its first element (NULL when empty) | stamps `platform` + `platforms` |
| `languages` | release-language tokens, unique, ≤64 (vocab `release_lang`) | `extra.languages` | stamp `languages` |
| `freeware`, `official` | bool or null | `extra.freeware`, `extra.official` | stamps |
| `minage` | 0–18 or null | `extra.minage` | stamp |
| `labels` | `{label_id, kind (vocab attribution_role)}`, ≤50 | `catalog_release_label`, curated lane (`source_id = 12`) | `labels.suppressed` (`label:<label_id>:<kind>`, segment 2 follows company merges) |

An empty list or a null removes the key from `extra`; `vndb_id` and the other keys are untouched. `catalog.release.platform` is now **deprecated** (read-only, kept for the field-key contract): it is the head of `platforms`, and it is left out of the snapshot because it changes whenever `platforms` does.

**Which copy is the truth.**
- **Release platforms:** `extra.platforms` is the list; `catalog_release.platform` is its head, as every importer already wrote it (VNDB: `plats[0]`; the DLsite lane of workplatforms: `codes[0]`; 0 mismatches in prod). 4,791 releases carry a head with no list; the snapshot and every read face read them as `[head]`. The works-list and release-feed `platform=` filters now match any listed platform (`releaseOnPlatformSQL`); before, the 47,073 multi-platform releases matched only their first.
- **Work platforms** (`catalog_work_platform`) are a separate, work-level fact (Bangumi and EGS state platforms for a work, not per release), not a copy of the release lists; the works-list filter keeps OR-ing the two. Editing them is a work field (wave E2c).
- **Language:** `catalog_release.lang` is the release's original language and `extra.languages` every language it is available in — two facts, not two copies (0 releases in prod where `lang` is missing from a recorded list). Not cross-validated.
- **Engine:** `catalog_release.engine_id` is the release's engine and `catalog_work_engine` the work-level set; the work's displayed engines are their union (`WorkEnginesSQL`). Granularities differ, so neither is derived from the other.

**Importers.** The VNDB release lane only inserts releases it has not seen (keyed `(work_id, rid)`), so edited extras are never rewritten; `TestVNDBReleaseRerunKeepsHumanExtras` pins it. The DLsite lane of workplatforms fills only an empty head with no human stamp on `platform`, which an emptied `platforms` edit carries. `import-release-labels` inserts with `ON CONFLICT DO NOTHING` and never deletes, so a suppressed upstream edge stays stored and stays hidden: release labels are filtered on read (`NotSuppressedReleaseLabelSQL` in `releaseLabelsFor`, shared by work detail and the release feed). Re-adding an upstream attribution through `labels` is a 422 pointing at `labels.suppressed`; suppressing a curated attribution, or adding one that is still suppressed, is a 422 too.

**v2.** `Release` gains `languages` (array, never null), `freeware`, `official` and `min_age` (null when unrecorded), and `platforms` now includes the head of a release that has no list. **Spec is 2.57.0**, additive. No migration.

## Wave E2f — the tag and trait vocabularies are editable (2026-10-19)

Both vocabularies are shared entities under the taxonomy permissions (`sharedEntityPolicy`: propose open, review by `perm:edit.catalog.taxonomy.review`, never automerge). Three fields are reviewer-only to propose as well (`propose: perm:edit.catalog.taxonomy.review`): `catalog.tag.tier`, `catalog.tag.sexual` and `catalog.trait.sexual` — they decide what a default listing hides and what an SFW face withholds.

- **`catalog.tag`** gains `name` (unique: renaming onto another tag's name is a 422, merge the tags instead), `kind` (vocabulary `tag_kind`), `tier` (vocabulary `tier`), `sexual` (bool), `note`, `parents` (curated edges, `origin = 1`; naming an edge the VNDB sync already wrote endorses it in place, dropping a curated element hands the edge back to the next sync) and `parents.suppressed` (identity `parent:<tag_id>`; hiding deletes the VNDB edge and `tagparents.Sync` never writes it back). A parent set that would make a tag its own ancestor is a 422.
- **`catalog.trait`** (new family, object `trait`): `name`, `name_zh` (also marks `name_zh_provenance` curated), `aliases` (a list over the newline-separated `alias` column), `description`, `description_zh`, `group_id` (a top-level trait, i.e. one with no group; a trait that is the group of others cannot join a group), `group_order`, `default_spoiler` (vocabulary `spoiler`), `applicable`, `searchable`, `sexual`, `parents` and `parents.suppressed` with the same lane, suppression and cycle rules as tags. Editing `sexual` or the parents re-derives `sexual_family` in the same transaction. Traits have no merge path, so nothing follows a trait id elsewhere.
- **Human edits survive the jobs.** Every scalar column is stamped `curated`.
  - `tagsafety` no longer sets `sexual` or `tier = hidden` on a column a person set.
  - tagcanon's reviewed apply (`stampTierKind`) skips human-held `tier` / `kind`.
  - tagcanon resolves a canonical group by its members' existing source maps before its name, so a tag a person renamed is not minted again under the old name.
  - tagcanon's merge carries `parent:<loser>` suppressions over to the winner, moves the loser's own suppressions, drops a moved VNDB edge the winner hides, and declines the loser's open proposals.
  - `chartraits` keeps every human-stamped vocabulary column (and stops counting them as written on every run), prunes only VNDB-origin parent edges and skips suppressed ones.
  - `ingest-trait-zh` never writes a human-stamped `name_zh` or `description_zh`, in the plan or in the UPDATE itself.
- **Edit context.** `catalog.tag.parents` and `catalog.trait.parents` list their rows (source `curated` or `vndb` by origin, identity `parent:<id>`); `catalog.trait.aliases` is snapshot-only (one column on the trait row).
- **Not done.** Tag names have no per-language display names in the model, so there is nothing more to expose; the search index picks a rename up at its next reindex.

**Spec is 2.58.0.** Additive: `trait` on every editing family enum (`target_object`, `/v2/catalog/schemas/{object}`, `/v2/me/edit-capabilities/{object}`, `/v2/me/edit-context/{object}/{id}`, the proposal and revision filters). Migration: `go run ./cmd/migrate catalog` on `kun_catalog` (the prod `migrate-catalog` job) adds `catalog_tag.field_provenance`, `catalog_character_trait.field_provenance` (both `jsonb NOT NULL DEFAULT '{}'`) and `catalog_character_trait_parent.origin` (`smallint NOT NULL DEFAULT 0`) — constant defaults, no rewrite (3.5k, 3.3k and 3.3k rows).

## Wave E2c — work relations, platforms, series placement, tag spoilers, credit extras, roster additions (2026-10-20)

**New work fields** (owned-entity policy like every work field):

| Field | Value | Rows it writes |
|---|---|---|
| `catalog.work.relations` (+ `.suppressed`) | `[{work_id, relation, reverse?, note?}]`, `relation` from the closed `work_relation` vocabulary (the twelve domain-0 rows of `catalog_relation_type`) | curated lane (`source_id = 12`) of `catalog_work_relation` |
| `catalog.work.platforms` (+ `.suppressed`) | `["win", …]`, keys of active `catalog_platform` rows | curated lane of `catalog_work_platform` |
| `catalog.work.series_members` | `[{series_id, position, kind}]`, kind from `member_kind` | `position` / `kind` of the work's existing memberships, curated and upstream |
| `catalog.work.tag_spoilers` | `[{tag_id, spoiler}]` | `spoiler` of every `catalog_work_tag` row mapping to the tag, curated and upstream |

**Relations.** An edge is stored the way the importers store it: a directed type once, from the work that *is* the relation (`a`); a symmetric type once, smaller work id first. The value is the curated lane *seen from this work*: an edge added on the other work's page appears here with `reverse: true` (never for symmetric types), so a save from either end echoes it back instead of deleting it. Editing one end therefore also changes what the other end shows, without a revision on the other work — the same trade-off as company relations. The suppression key is `relation:<type_id>:<f|r>:<other_work_id>` (`f` when this work is the `a` side); its last segment follows work merges. An edge hidden from either end is hidden from both (`NotSuppressedWorkRelationSQL` checks both keys): the work face, the series-sibling closure, `seriesorder` and `derivedseries` all filter on it. Re-adding an upstream edge, adding a still-suppressed one, relating a work to itself, and suppressing a curated edge are 422s.

**Platforms.** The suppression key `platform:<key>` names the platform, not the source, so one key hides it from Bangumi and EGS alike. Read paths: `loadWorkPlatforms` and the works-list `platform=` filter's work-level arm. `workplatforms` only inserts (`ON CONFLICT DO NOTHING`), so hidden rows stay stored and stay hidden.

**Series placement.** `series_members` never adds or removes a membership (that is `series_ids` / `series_ids.suppressed`); it updates in place and stamps each changed column in the new `catalog_series_member.field_provenance`. `seriesorder.Apply` — used by `workseries` and `derivedseries` — keeps a human-stamped `position` or `kind`. `series_ids` now deletes only the curated memberships that leave, so a kept one keeps its placement. Known limit: when `workseries` or `derivedseries` drops a whole series and rebuilds it under a new id, the rebuilt membership starts without the stamp.

**Tag spoilers.** `tag_spoilers` stamps `spoiler` per row in the new `catalog_work_tag.field_provenance`; `vndbtags` still refreshes `count` but keeps a human-stamped `spoiler`. The snapshot value is the highest spoiler among the tag's rows on the work. `tag_ids` now deletes only the curated tags that leave and inserts only new ones, so a kept tag keeps its row and its spoiler.

**Credits.** Elements gain optional `spoiler`, `release_id` (a release of this work, hidden ones included) and `label_id`. A member left out keeps the value the same credit (same role, credit name and character) already carries; `null` clears it. Clients that predate the members — the forum's editor among them — therefore cannot wipe values set elsewhere. The identity key is unchanged.

**Roster additions.** `roster` may now name a character the work does not list yet: it becomes a curated row (`matched_by = 'curated'`). Curated rows the value leaves out are deleted; upstream rows are never deleted here (hiding stays with `roster.suppressed`). Because a roster edge is identity evidence — the vndb attach channel minted 35,714 permanent anchors from it — every identity and evidence reader now keeps importer rows only (`MachineRosterSQL`): the vndb attach channel, cross-source character pairs, LLM corroboration (both lanes), the dedup detector and the Getchu character matcher. Content readers (public faces, glossaries, intro extraction) see curated rows like any other. Naming a character that does not exist, or one hidden on this work, is a 422.

**Edit context.** Row sources added for relations (both directions through a derived table, identity as above), platforms, series_members and tag_spoilers (with per-row `field_provenance`); credit rows now carry `spoiler`, `release_id` and `label_id`.

**Migration.** `go run ./cmd/migrate catalog` on `kun_catalog` (the prod `migrate-catalog` job) adds `field_provenance jsonb NOT NULL DEFAULT '{}'` to `catalog_series_member` (24,203 rows) and `catalog_work_tag` (2.05M rows). The default is a constant, so neither table is rewritten. No spec change: the new vocabulary and fields are runtime data of `/v2/vocabularies` and `/v2/catalog/schemas/work`.

## Wave E1c — editor backend gaps: queue filters, baseline and undo, person and release search (2026-10-20)

**Proposal queues.** `GET /v2/moderation/proposals` and `GET /v2/me/proposals` take:

| parameter | meaning |
|---|---|
| `site=` | central editor: narrow to one site of origin. A downstream site may only name itself (else 403 `TENANT_MISMATCH`). |
| `field=` | a field key; keeps proposals whose patch or any amendment's `set`/`unset` names it. |
| `has_conflict=` | `true` keeps open proposals that a revision recorded after their `base_revision_seq` overlaps on a field (patch keys ∪ amendment `set` keys); `false` keeps the rest. Only open proposals can conflict. |
| `updated_since=` | RFC 3339 UTC; `updated_at` strictly later. |
| `sort=` | `filed_desc` (default), `filed_asc` (oldest waiting first), `updated_desc`, `updated_asc`. Each non-default order carries its own tagged cursor; a cursor replayed under another sort is 400 `INVALID_CURSOR`. |
| `include=patch` | now also on the moderation list: `patch`, `effective_patch`, plus `changed_fields` (sorted keys of `effective_patch`) and, on open proposals, `conflict_fields` (the keys a later revision also changed; `[]` when none). The same block is on both detail faces. |

**Baseline.** A revision's `action` is a closed enum and `seq` is 1-based, so the pre-edit state is not a synthetic revision. Instead: `has_baseline: true` on an entity's first revision when #430 recorded one; `diff_base=baseline` on `GET /v2/catalog/revisions/{id}?include=diff` diffs against it, and a first revision with a baseline diffs against it by default (previously every `from` was null); `diff_from_baseline: true` marks either case, `diff_base` stays null. `diff_base=baseline` on an entity without one is 422.

**Reverts.** `POST /v2/moderation/reverts` body gains `mode` (`restore`, default — today's behaviour; `undo`), `baseline` and `force`:
- `restore` + `baseline: true` restores the recorded pre-edit state (`revision_id` only names the entity); 422 when none was recorded (engine `ErrNoBaseline`, which `Revert(ToSeq: 0)` now returns instead of `ErrRevisionNotFound`).
- `undo` puts back, for only the fields revision N changed, their values in revision N−1 (the baseline for N = 1). When a revision after N changed one of those fields the answer is 409 `REVERT_CONFLICT` (new problem code, moderation domain) with one `errors[]` entry per field at `/fields/<key>`; nothing is written. `force: true` overwrites them.
- `undo` + `baseline` and `force` without `undo` are 422. Both modes need review standing on every written field and are recorded as a `reverted` revision, exactly like a restore.

**Search.** `GET /v2/catalog/persons?q=` matches the display name or any credit name (`name`, `latin`) whose person link is public (`link_visibility = 0`) — a hidden link must not find its person. `GET /v2/catalog/releases?q=` matches the release title or the work's display name over the same dated-release lane. Both are bounded substring `ILIKE` with LIKE metacharacters escaped; `pg_trgm` is not installed. Measured on prod: person search ≈ 45 ms, release page ≈ 175 ms and its total ≈ 160 ms.

**Spec 2.59.0**, additive (oasdiff 1.21.0: no breaking changes). No migration.

## Wave E2g — new entries through the engine, and merge requests (2026-10-20)

**Creating entries (births).** `POST /v2/me/creations` files a proposal with `entity_id = 0` and `edit_proposal.birth_params` (nullable jsonb; non-null marks a creation). It is reviewed like any proposal and appears in the moderation queue with a `creation` block. On merge, inside the engine transaction, the family's `Birth.Create` inserts the bare row, every patch field is applied through `editing.ApplyField` (so human provenance stamps land exactly as for edits), a revision `seq 1, action created` records the patch as its snapshot, and the proposal's `entity_id` is rewritten to the new id. A declined or withdrawn creation writes no row.

| object | params | required fields | notes |
|---|---|---|---|
| `character` | — | `catalog.character.display_name` | |
| `company` | — | `catalog.label.name` | |
| `credit_name` | — | `catalog.credit_name.name` | born unattributed |
| `person` | `credit_name_id` (an unattributed credit name) | — | the name becomes the person's primary name and is attributed to it in the same transaction (doc 10: credits point at names, a person is born from one) |
| `engine` | — | `catalog.engine.name` | an existing name (case-insensitive) is a 422 |
| `series` | — | `catalog.series.name` | born in the curated lane (`source_id 12`, `external_id editor:<uuid>`), so its name stays editable |
| `release` | `work_id` (a live work) | `catalog.release.kind` | revisits doc 21 D8: a release can now be created, always under an existing work |
| `tag` | — | `catalog.tag.name` | reviewer-only create policy; a name already on a tag (NFKC, case-insensitive) is a 422 |
| `trait` | — | `catalog.trait.name` | reviewer-only create policy; born with `vndb_tid = editor:<uuid>`; a name already used in the same group (`catalog.trait.group_id`, or top level) is a 422 |

**Not here:** works are still minted through the claims lane (`POST /v2/me/claims`, which owns anchors, the duplicate gate and claim state). Tags and traits are creatable with a reviewer-only create policy (propose and review need `edit.catalog.taxonomy.review`, never applied without a second reviewer): a new vocabulary entry changes what every list filters by.

**Policy.** Each creatable type has a create policy: the family's `DefaultPolicy` unless its `BirthSpec` declares one, overridable at runtime with an `edit_policy_override` row whose `field_key` is `@create` (the type-level `""` row applies first). Field policies still apply to every field in a creation's patch. The owner channel is refused on a create policy (nothing owns an entry before it exists). Under the current defaults: characters, companies, credit names, persons, engines and series queue for review (`never` automerge); a release from an editor or reviewer applies at once (`trusted_or_review`). Creations count against the proposal quota.

**Duplicates.** Unless `confirm_duplicates=true`, a creation whose name matches an existing entry is refused `409 DUPLICATE_SUSPECTS` with the matches in `suspects[]` (NFKC + lowercase over `display_name_norm`/`name_norm` and the alias tables for characters, companies and credit names; lower(name) for engines and series; same normalized title under the same work for releases). Nothing is written. The match is a seq scan bounded to ten hits; there is no index on the norm columns yet.

**Capabilities.** `/v2/me/edit-capabilities/{object}` gains `creation` for creatable families: `can_create`, `would_automerge`, `param_specs[]`, `required_fields[]`. Absent for families that cannot be created (works).

**Merge requests.** `POST /v2/me/merge-requests` files a `catalog_merge_proposal` with `origin = 'editor'` (new column, `text NOT NULL DEFAULT ''`; batch tools keep `''`). Families: work, company, character, person, credit_name — what the merge machinery supports. Two works of different mediums are refused 422 at filing (the cross-medium veto the work-dedup tool already applies at approval). Quotas: `catalog.merge_requests_per_day` / `_editor` / `_reviewer` (10 / 50 / 500) inside `catalog.write_quota_window_hours`. Reviewers holding `catalog.merge.review` (new permission; moderator, admin, ren) read the queue and decide: `approve` sets `execute_after` = now + `catalog.merge_cooling_off_hours`; `reject` needs a reason; `execute` runs an approved request whose cooling-off has ended. The scheduled job `catalog-merge-requests` (every hour, configurable under `jobs.catalog_merge_requests.*`) executes approved editor requests whose cooling-off has ended; it never touches proposals filed by batch tools, which execute their own. Undo is `decision=undo` (editor phase 2, below); the `unmerge-work` CLI remains for merges executed before undo was recorded.

**Deletion requests.** `POST /v2/me/deletion-requests` files a `catalog_deletion_request` (new table) asking reviewers to delete a work — the only deletable family today. Reasons are `not_a_work`, `out_of_scope`, `spam_or_test`, `other`; `duplicate` is refused 422 with a pointer to merge requests, because a duplicate is merged, not deleted. One open or approved request per entry (partial unique index `uq_catalog_deletion_request_pending`; another is 409). Quotas: `catalog.deletion_requests_per_day` / `_editor` / `_reviewer` (5 / 20 / 200) inside `catalog.write_quota_window_hours`. Reviewers holding `catalog.delete.review` (new permission; moderator, admin, ren) decide: `approve` sets `execute_after` = now + `catalog.deletion_cooling_off_hours` (default 48); `reject` needs a reason; `execute` runs an approved request whose cooling-off has ended; `restore` brings an executed deletion back. The scheduled job `catalog-deletion-requests` (every hour, `jobs.catalog_deletion_requests.*`) executes due requests and closes, instead of failing, a request whose work was merged or deleted meanwhile. `GET /v2/me/deletion-preview?object=work&target_id=` lists what a deletion touches: the work's source links, releases, user records, open proposals, claiming site and any pending request.

Execution is a soft delete: `catalog_work.status = 4` (deleted) plus `deleted_at`, with `updated_at` bumped so `/v2/catalog/changes` reports the id gone and the nightly reindex drops it. Every `catalog_external_ref` row stays as a tombstone — the VNDB and Bangumi pools already refuse to mint an id held by any ref, the EGS lane now also treats a probable ref on a deleted work as held, and `RejectRef` refuses a deleted entity's refs — so no importer creates the work again. Open edit proposals on the work are declined; works related to it are touched. User records keyed to the work (ratings, folder items, playtimes, play states) stay in place but every read face hides them: `/v2/ratings` and `/v2/me/*` lists and counts skip them, `/v2/ratings/changes` re-emits every rating on the work at deletion as `gone: true` and again at restore as a live record (deletion and restore bump the ratings' `changed_at`, so a mirror whose cursor is already past them still hears both), and folder `item_count` is recounted over visible works. Restore clears `deleted_at`, puts back the prior status, and everything reappears under the same id; both directions write a `catalog_revision` row (actions 8 and 9). A deleted work's detail and sub-collections answer **410 `ENTITY_DELETED`** with `object`, `deleted_reason` and `deleted_at`; a merged work keeps 404 `ENTITY_MERGED`.

**Migration** (`go run ./cmd/migrate catalog` on `kun_catalog`, run by the `migrate-catalog` job): `edit_proposal.birth_params jsonb NULL` and `catalog_merge_proposal.origin text NOT NULL DEFAULT ''` — both metadata-only, no table rewrite. **Spec 2.60.0**, additive.

**Family enums.** `EditCapabilities.entity_type` and `ObjectSchema.entity_type` now list `catalog.person`, `catalog.credit_name` and `catalog.trait` (wave E2b had shipped the first two without them). `TestFamilyEnumsCoverEveryEditingType` walks the editing registry and fails when a registered type is missing from any family enum (the capability, schema, proposal, revision and edit-context reprs, the three `{object}` routes, and the creations enum for every type with a birth spec).

## Editor UX wave — a work's covers and screenshots follow a human-set order (2026-10-20)

**New work fields** (owned-entity policy like every work field):

| Field | Value | Rows it writes |
|---|---|---|
| `catalog.work.cover_order` | `["<image_hash>", …]`, ≤300, no duplicates | `catalog_work_media_order` rows with `kind = 0`, `position` = index |
| `catalog.work.screenshot_order` | same | the same table, `kind = 1` |

An empty list deletes the work's rows of that kind, which brings back the default order. The snapshot is the stored list (`[]` when none). The list may name any image of the work, curated or upstream, and may name a hash the same proposal uploads: fields apply in key order, so `cover_order` lands before `covers`, and the hashes are not checked against the work. A hash that matches no row orders nothing.

**Read path.** `nativeWorkCovers` and `nativeWorkScreenshots` left-join the order (`WorkMediaOrderJoinSQL`): listed images come first, in list order; the rest keep the order they had before, after them — covers by `sort_order, image_hash` across every source, screenshots by `source_id, sort_order, image_hash`. A work without rows reads exactly as before. Cover slot election (`pickCoverSlots`) keeps its rules: a pin still wins, and the order only decides scan order and ties. The edit-context rows of `catalog.work.covers` / `.screenshots` (and their `_upstream` fields) are returned in the same effective order, so the editor shows what the read faces show. Both fields are snapshot-only (`snapshotOnlyListFields`): there is one order per work, not one per source.

**Merges.** `catalog_work_media_order.work_id` is in `mergeRefExclusions`: the order describes the source work's own images, the target keeps its own order with the merged-in images after it, and an unmerge revives the source with its rows untouched.

**v2.** No spec change: the fields are runtime data of `/v2/catalog/schemas/work`, and the faces' array order is not part of the contract.

**Migration.** `go run ./cmd/migrate catalog` on `kun_catalog` (the prod `migrate-catalog` job) creates the empty table `catalog_work_media_order(work_id, kind, image_hash, position, created_at)`, primary key `(work_id, kind, image_hash)`, FK to `catalog_work`. No existing row changes.

## Editor UX wave — one read per editor screen, one read for names (2026-10-20)

The v2 person bucket (`u<uid>`, 100/min across apps) answered 429 after four editor page loads a minute: opening one entity cost schema + snapshot + capabilities + edit context + quota, and its references cost one `ids=` read per family. Per the bucket policy the answer is batch faces, not a larger first-party bucket.

- **`GET /v2/me/edit-bundle/{object}/{id}`** (catalog:edit, site-bound user token — the editing plane's scope rules). `{object:"edit_bundle", schema, snapshot, capabilities?, context?, quota?}`; each member is the exact body its own face answers (`/v2/catalog/schemas/{object}`, `/v2/moderation/snapshots/{object}/{id}`, `/v2/me/edit-capabilities/{object}?entity_id={id}`, `/v2/me/edit-context/{object}/{id}`, `/v2/me/edit-quota`) — the handler calls the same `Catalog` methods. The schema and the snapshot decide the answer (unknown family or entity is 404); `capabilities`, `context` and `quota` are omitted when their own face would have answered an error, which is what the editor already tolerated per face.
- **`GET /v2/catalog/names?keys=family:id,…&nsfw=`** (catalog read lane: anonymous per IP, a key or a catalog:read user token in its own bucket). Up to 500 keys across `work, tag, company, engine, series, character, credit_name, person, role, trait, release`; duplicates collapse; items follow `keys=` order as `{object:"ref_name", key, family, id, display_name, name_zh?}`; keys that name nothing visible land in `missing[]`. Each family is resolved by calling that family's `ids=` batch-lane handler in chunks of 100, so names, visibility and the nsfw gate are exactly what those lanes answer. `name_zh` is a trait's `name_zh`, otherwise the `zh-Hans` / `zh-Hant` / `zh` entry of the record's `localized` when the family carries one; `display_name` stays the lane's own label (a release's title, empty when it has none).
- `TestLiveEditBundleIsTheSingleFacesInOneCall` compares every bundle member with its face's body; `TestLiveCatalogNamesMatchEachFamilysBatchLane` compares names and visibility with each family's lane under both `nsfw` values and requires the fixture to contain something `nsfw=true` reveals.

**Spec 2.61.0**, additive. No migration.

## Edit origin attribution (2026-10-21)

`site` on an edit record is the token's catalog site — a tenant fence that also drives owner automerge, queue scope and `site_work_id`. It could not say where an edit came from: every proposal filed through the editor was `site=editor`, and moyu files under the forum's `catalog_site=kungal`. Attribution is therefore a separate column and never feeds permissions, quotas, rewards or fencing.

- **`origin_site`** (nullable `varchar(16)`, closed: `kungal, moyu, letmoe, nextmoe, editor`) on `edit_proposal`, `edit_revision` and `catalog_merge_proposal`. A revision copies its proposal's value — the proposer's origin, not the reviewer's; a revert records the reverting actor's. Batch tools and jobs write NULL. Rows written before this change stay NULL: editor-filed rows never recorded an origin and `kungal`-tenant rows cannot be split between the forum and moyu, so there is no backfill.
- **Derivation** (`internal/platform/editorigin`): a site token's origin is its client's community tenant (`community_site`, else `catalog_site`) when that is on the list — the same "which property" key community and trust use. The central editor token (`catalog_site=editor`) may declare an origin in `X-NextMoe-Origin-Site`; off-list values fall back to `editor`, and the header is ignored on every other token. The editor BFF sets the header itself from an httpOnly cookie written when a validated `from=`/`return=` deep link lands; a browser-sent header is not forwarded.
- **Faces**: `origin_site` on revision, proposal and merge-request records; `origin_site=` filters on `/v2/catalog/revisions`, `/v2/catalog/proposals`, `/v2/me/proposals`, `/v2/moderation/proposals` (400 `UNKNOWN_ENUM_VALUE` off the list) and on the merge-request lists (schema enum, like their `state=`). The `*_uid` field docs on edit records now say what they are: the central account id, which kungal, moyu and letmoe also use as their own user id.
- **Vocabulary `origin_site`** carries display names and, for properties with user pages, `profile_url` (`format: uri-template`, `{id}` = central account id). `TestOriginSiteVocabularyMatchesEditOrigins` keeps its tokens equal to `editorigin.Sites()`.
- Tests: `TestLiveOriginSiteAttribution` (site token, spoof attempt from a site token, moyu's shared catalog site, editor declaration, off-list fallback, revision copy, filters, 400 on unknown), `TestLiveMergeRequestOriginSite`, `TestSiteBindingOrigin` (production client shapes), `editorigin` unit tests.

**Migration**: `cmd/migrate catalog` (prod `migrate-catalog` job) adds the three nullable `origin_site` columns through GORM AutoMigrate. Additive; existing rows stay NULL.

### Correcting imported credits (editor phase 2, 2026-10-21)

**`catalog.work.credits_upstream`**, an UPDATE-only field over the work's imported credit rows (every row outside the curated lane), the credit sibling of `covers_upstream`. Element `{role_id, credit_name_id, character_id?, note?, spoiler, release_id?, label_id?}`: the three identity members only locate the row (a key the work has no imported row for, a curated row included, is a 422 on this field); `note`, `spoiler`, `release_id` and `label_id` are written in place. Unlike `catalog.work.credits`, an element states the whole row — an absent nullable member means empty, not "keep" — and `spoiler` is required. A release must belong to the work and a company must exist (422 otherwise). Each changed column is stamped `curated` on its own row in the new `catalog_credit.field_provenance`; the snapshot lists every imported row with its current values and the edit-context face carries the per-row provenance.

Nothing machine-side overwrites a stamped column. The importers only insert credits (`ON CONFLICT DO NOTHING`). Where a machine step keeps one row of a key collision and archives the other — work, credit-name and character merges, `repair-bangumi-game-roles` — the corrected columns of the archived imported row move to the kept imported row with their stamps, unless that row has its own correction. `catalog-dedup-batch -cleanup` no longer deletes a corrected row (it reports `kept_human`), and `refine-staff-notes` leaves a row with a corrected note in place. `creditsplit` moves rows in place, stamps included.

The hide-and-re-add correction the editor used to offer never worked: `uq_catalog_credit` has no lane column, so the re-added copy was refused (and would have been hidden with the original, whose suppression key it shares). Hiding stays the way to say an imported credit is wrong altogether; a wrong role, name or character is fixed by hiding the row and adding a human credit with a different identity.

**Migration.** `go run ./cmd/migrate catalog` on `kun_catalog` (the prod `migrate-catalog` job): `field_provenance jsonb NOT NULL DEFAULT '{}'` on `catalog_credit` (~1.02M rows; constant default, no rewrite). Additive; no backfill.

## Editor phase 2 — discussions under proposals and requests (2026-10-21)

A thread hangs under an **anchor**: `(anchor_kind, anchor_id)`, where `anchor_kind` is the anchor's object discriminant (`proposal`, `merge_request`; split and deletion requests register theirs the same way). The catalog owns the threads rather than the community service: community authenticates sites server-to-server with a client secret, the editor is a public client without one, and every visibility rule a thread needs (who may read a merge request, who filed it, who decided it) lives in `kun_catalog` next to the anchor.

- **`GET /v2/catalog/discussions/{object}/{id}`** — posts oldest first, keyset `cur_<id>`, `total` excludes deleted posts, `owner_uid` is the proposer or requester. A `proposal` thread is public like the proposal (anonymous per IP, a key, or a catalog:read user token); a `merge_request` thread is readable by its requester and by `catalog.merge.review` holders, and is 404 to everyone else. With a user token the page carries `viewer {can_post, can_moderate, watching, muted}`.
- **`POST /v2/me/discussions`** `{anchor_kind, anchor_id, body, reply_to_id?, mention_uids?}` — first-party sites only (catalog:edit, site-bound, not third-party); the caller must be able to read the anchor. `body` ≤ 2000 characters after trimming; `reply_to_id` must be a post in the same thread; at most 10 mentions (the author is dropped). `author_reviewer` records whether the author held the anchor kind's review permission when posting (`ReviewsEdits` for proposals, `catalog.merge.review` for merge requests). Limited by `catalog.discussion_posts_per_hour` (default 30) → 429. The text goes through the trust check (`deny` → 422, error → fail-open) and is scanned afterwards under `(nextmoe, edit_discussion)`.
- **`PATCH /v2/me/discussions/{id}`** edits the author's visible post (stamps `edited_at`, re-checked and re-scanned); **`DELETE`** leaves a `deleted` placeholder with the text removed.
- **`GET /v2/me/discussion-notices?since=`** — posts by others newer than `since` (default 14 days) in threads the caller watches, plus posts that mention them; a muted thread reaches the caller only through mentions. `reason` is `reply` or `mention`; `viewer_is_owner` lets a client pick the page to open.
- **`PUT /v2/me/discussion-watches`** `{anchor_kind, anchor_id, muted}` watches or mutes a thread.
- **`POST /v2/moderation/discussions/{id}/visibility`** `{hidden, note?}` — new permission `catalog.discussion.moderate` (moderator, admin, ren). A hidden post's text and the note are served to moderators only.

**Watchers.** Every post puts its author, everyone it mentions and the anchor kind's participants (proposal: proposer, decider, amenders; merge request: requester) on `edit_discussion_watcher`; existing rows keep their `muted` flag.

**Anchor contract for new request types.** Register a `discussion.Kind` in `cmd/catalog/main.go` (`discussion.New(db, …kinds)`): `Name` (the object discriminant), `Public`, `Exists(id)`, `CanSee(viewer, id)` for non-public kinds, `Owner(id)`, `Participants(id)` and `Reviewer(roles)`. Nothing else changes; the faces, notices and watchers are generic.

**Account erasure.** `PurgeAccount` blanks the erased account's posts to `deleted` placeholders (replies keep their place) and drops its watcher rows.

**Migration.** `go run ./cmd/migrate catalog` on `kun_catalog` (the `migrate-catalog` job) creates the empty tables `edit_discussion_post` and `edit_discussion_watcher`. `go run ./cmd/migrate trust` on `kun_trust` (the `migrate-trust` job) seeds the subject kind `(nextmoe, edit_discussion)`. Both additive. Spec: additive (the version is set by the integration PR).

## Merge workbench: preview, choices, undo under the original id (editor phase 2, 2026-10-21)

- **`GET /v2/me/merge-preview?object=&source_id=&target_id=`** computes a merge without writing: both sides' values for the resolvable fields (`human_protected` marks a target value a person entered, which survivorship never replaces with a machine value), the fate of every external id (`moves` / `stays` / `demoted_related` / `demoted_probable` / `duplicate`, mirroring `mergeExternalRefs`), both works' releases with source duplicates marked (`duplicate_by`: same VNDB rid, or same platform + full date with compatible release class — `default` matches `digital`/`physical`), title and intro fates (mirroring `workTitleStmts` / `introStmts`), row counts with the share already on the target, the claim fate, blockers (`same_entity`, `not_live`, `cross_medium`, `hidden_survivor`) and warnings (`conflicting_anchor`, `claim_dropped`), plus `facts` — plain sentences of evidence the editor offers for the reason. A retired id answers 200 with a `not_live` blocker, not an error.
- **`GET /v2/me/merge-candidates?object=&id=`**: up to ten likely duplicates — undecided `catalog_match_candidate` pairs (pending / deferred / needs-manual), then live entries with exactly the same name.
- **Choices.** `POST /v2/me/merge-requests` takes `field_resolution` (field → `source`) and `hide_release_ids` (source releases to hide once they land on the target). Both live in the existing `field_resolution` JSONB, which stays a flat object so earlier rows parse: string values are field choices, `mode` is the absorb marker, `hide_releases` is the id list. `PATCH /v2/moderation/merge-requests/{id}` lets a reviewer replace them while open or approved; `amended_by` / `amended_at` record who. The executor hides the listed releases after the rehang.
- **Undo** (`decision=undo`, reason required) revives the source under its **own id** within `catalog.merge_undo_window_days` (default 30, 0 turns it off). `ExecuteMerge` now writes `catalog_merge_movement` in its transaction: every row that referenced the source (per `mergeRefs`), the source and target rows as they were, the title/alias copies it inserted on the target, the releases it hid, the redirects it flattened, and suppression rows whose identity key names the source. Undo reverts the target's survivorship columns that still hold the source's value, revives the source row, removes the inserted copies, moves recorded rows back, restores the archive, restores the recorded pre-merge state of re-sorted / demoted rows, un-hides the releases, re-points the flattened redirects, and revokes the source's redirect. A row whose key collides with a survivor row (tables whose primary key contains the moved column, e.g. `catalog_external_ref`) is recorded as **folded** and comes back from the archive only — matching it by key would take the survivor's own row. Data the merge folded into one row (a user's rating on both works, roster survivorship, playtime maxima) stays with the survivor and is reported under `undo_report.not_restored`. Merges executed before this have no movement record and answer 409; the `unmerge-work` CLI (new id) remains for them.
- **Records.** `MergeRequestRecord` gains `field_resolution`, `hide_release_ids`, `amended_*`, `undone_*`, `undo_until`, `moved` (rows per kind, `MergeMovedCount.key` a closed vocabulary that several tables can share; `TestMovementKeysCoverEveryRecordedTable` keeps it covering every recorded table), `source_name` / `target_name` (retired rows included), and state `undone`.
- **Redirects feed.** A redirect that changes now bumps `merged_at`, which the feed documents as the time the redirect last changed: flattening an older redirect onto a new survivor, re-pointing it (CLI unmerge), and revoking it. A revoked redirect stays a row with `current_id = old_id` and `revoked: true` on the feed; every resolver (`Get`, `GetBatch`, the straggler sweep, `work-dedup`, `retire-merged-comments`, `catalog-char-xsrc`) skips it. Re-merging the same id upserts the row and clears `revoked_at`.

**Migration**: `go run ./cmd/migrate catalog` against `kun_catalog` (prod `migrate-catalog` job): new table `catalog_merge_movement` (FK to `catalog_merge_proposal`, cascade), nullable `amended_by`, `amended_at`, `undone_by`, `undone_at` on `catalog_merge_proposal`, nullable `revoked_at` on `catalog_redirect`. Additive; existing rows stay NULL and earlier merges simply cannot be undone from the editor.

### Split requests (editor phase 2, 2026-10-21)

`POST /v2/me/split-requests` files a `catalog_split_request` (new table): move the chosen releases of a work into a new work, with the new work's display name, `olang`, titles and the Bangumi / ErogameScape entries (linked to the work as related or probable — `model.EditionSplittingSourceIDs`) to promote to its identity. VNDB keeps one VN per game, so a VNDB-anchored work keeps its VNDB anchor and the split is an exception a reviewer (`catalog.merge.review`) accepts; `GET /v2/me/split-preview` lays out the facts (`vndb_same_vn`, `listed_separately`) next to blockers (`all_releases`, `anchor_held`, `pending_request`) and warnings. Reviewers may amend the selection (`PATCH /v2/moderation/split-requests/{id}`), approve (cooling-off `catalog.merge_cooling_off_hours`), reject, execute after the cooling-off, and undo within `catalog.merge_undo_window_days`. The `catalog-split-requests` job executes due requests hourly. Quotas: `catalog.split_requests_per_day` / `_editor` / `_reviewer`.

Execution (`SplitService.Execute`, one transaction): create the work (medium, rating and NSFW flag from the original; `product_work_id` = its own id), insert its titles, leave a soft-deleted tombstone on the original for each moved release that carries `extra.vndb_id` (`extra` = `{vndb_id, moved_to_work, moved_by: "split:<id>"}`) — the VNDB release import keys existence by `(work, rid)` including retired rows, so it skips instead of minting the release again — move the releases, move the work-owned rows limited to a moved release (`releaseScopedWorkRows`: `catalog_credit`; `TestReleaseColumnsAreAllAccountedFor` fails on a new release column in neither list), promote the chosen refs to exact on the new work, write `catalog_match_rejection` rows for them on the original, park the pair in `catalog_match_candidate` as rejected (the dedup census skips any pair already there), and write a `RevisionActionSplit` revision on both works. Everything created or changed is recorded in `execution` (release, tombstone, title and credit ids; each promoted ref's prior row; inserted rejections; any prior candidate row) and replayed by undo.

Undo (`SplitService.Undo`): restore the recorded refs exactly (link kind and `matched_by`), delete the rejections and the parked candidate (restoring a prior candidate row if there was one), drop the tombstones, return the credits and releases, delete the titles the split created, then merge the new work into the original through an executed `catalog_merge_proposal` (`origin = 'split_undo'`), so anything the new work gained after the split is folded in by the merge machinery and the new id redirects to the original.

`GET /v2/catalog/splits` is the downstream feed: executed and undone splits by `changed_at` (set on execution and undo), keyset cursor `sp_<micros>_<id>`.

**Migration**: `cmd/migrate catalog` (prod `migrate-catalog` job) creates the empty table `catalog_split_request` and the partial unique index `uq_catalog_split_request_pending` (one open or approved split per work). Additive; no existing row changes.


### Structural operations restore what they changed (2026-10-21)

Owner rule: every side effect of a merge and its relatives must be handled completely, preserving as much as possible. The downstream-facing per-operation table is in `01-service-and-contract.md` §8 (结构性操作对照表). Infra-side changes:

- **Folded user rows come back on merge undo.** A merge folds per-user rows where one user has a row on both entities (work ratings: the older is deleted with a tombstone; folder items, play states, cover votes and label follows: the source duplicate is deleted; playtime: the survivor takes the maximum; play state: the newer wins). `captureMovements` also records the survivor's colliding rows (`__survivor_user__`), and `restoreUserCollisions` re-splits **only those pairs, and only while the row each half was folded into still exists**: a row the user deleted after the merge, a row in a folder they deleted, a vote on a cover deleted since, or any row of an account erased in between (its purge removed both halves) stays gone. Re-inserted rows keep their ids; survivor rows the merge overwrote are restored unless the user changed them after the merge; only the tombstones the merge itself wrote (within the merge's own window) are deleted; each table's sync clock is bumped (`changed_at` for ratings, `updated_at` where the table has one).
- **Closed proposals reopen.** Merge and deletion close the entity's open edit proposals with a fixed note naming the survivor or the request (`mergeDeclineNote`, `deletionDeclineNote`); merge undo and restore reopen exactly the proposals declined with that note at or after the operation (`editing.ReopenDeclinedProposals`). A proposal a reviewer declined for its own reasons stays declined.
- **Restore resurfaces user rows.** Folder items, playtime and play states sync incrementally off `updated_at` and their faces simply omit rows on a deleted work, so a restore bumps `updated_at` on the work's rows; a mirror whose cursor passed them gets them back. Ratings already re-emit on deletion and restore (#454).
- **Comments follow the undo.** `retire-merged-comments` now logs every action it takes on a merged-away work's comments thread in `community_rehome_log` (kun_community): a move to the survivor's anchor, a fold into the survivor's existing thread (with the original post numbers and content ratings, read state, notification ids and the old anchor's subscriptions), or a retirement. Each run first reverses, newest first, logged actions whose catalog merge has been undone (the work is live and its redirect revoked), each only while the conversation is still where its log left it (a chain B→A→Z undone in reverse unwinds in order; anything else stays pending to the next run). An empty comments thread minted on the restored page by a page view is retired first so it cannot block the return: moved threads go back to the old anchor, folded posts return to their original thread under their original numbers with read state, notifications and subscriptions, retired threads come back. When a new live thread already holds the old anchor, or the moved thread received posts on the survivor's page afterwards, the conversation stays where it is and the run reports it — nothing is deleted. Moves made before this change have no log and stay where they are.
- **Unchanged, documented:** claims follow the entity through merge and undo (same ids, no claim events); news items keep the work ids they were linked to and resolve through redirects; search catches up at the nightly reindex; the legacy `unmerge-work` CLI still rebuilds under a new id and only serves merges executed before same-id undo existed.

**Migrations**: `cmd/migrate catalog` — none (the survivor rows ride the existing `catalog_merge_movement` table). `cmd/migrate community` (prod `migrate-community` job) creates the empty table `community_rehome_log`. Both additive.

## If-Match ignores the W/ prefix Cloudflare adds (2026-10-23)

Cloudflare rewrites the `ETag` of every response it compresses to the weak form `W/"…"`, and every browser sends `Accept-Encoding`, so the editor only ever held the weak form of a proposal's validator. `protocol.IfMatch` used the strong comparison of RFC 9110 and skipped any `W/` candidate, so every `POST /v2/moderation/proposals/{id}/decisions` and `POST /v2/me/proposals/{id}/amendments` from editor.nextmoe.com answered 412 `PRECONDITION_FAILED` (7 of 7 decisions on 2026-10-23, e.g. proposal 1704), which the editor shows as 「提案刚被其他人修改过，已重新加载，请再确认一遍」.

`IfMatch` now compares with the `W/` prefix stripped on both sides, as `IfNoneMatch` already did. This is safe because no `If-Match` lane validates a byte digest: claim, proposal and news validators are version tokens (deviations 15, 27, 57), and compression does not change the version a token names. `*` keeps its meaning. No spec, schema or migration change.

## Text safety verdicts for work titles and intros (2026-10-24)

The display axis read the age rating for every unclaimed work and a flag migrated from the old wiki for claimed ones, so 22,632 unclaimed r18 works sat on the nsfw shelf with safe covers and ordinary names, and 404'd for every crawler, while an sfw work could still render an intro that described its sex scenes. This change adds the LLM review of the text the page actually shows; nothing reads the verdicts yet.

- **Titles.** `cmd/text-safety -mode titles` judges each live galgame's displayed names (display name plus official and alias titles; search hints are never rendered) as `safe` / `suggestive` / `explicit` and stores the verdict in `catalog_work_title_safety`, keyed by the md5 of the sorted name set. `-mode apply` writes `catalog_work.title_nsfw` (true unless `safe` at confidence ≥ 0.8) and, on a claimed work whose `display_nsfw` no person set (provenance head not `user`/`curated`), writes the same value into `display_nsfw` with a `derived` provenance entry. Both writes touch the work, so `/v2/catalog/changes` carries them.
- **Intros.** `-mode intros` classifies every distinct intro text (`safe` / `mild` / `explicit`, plus the sentence numbers to drop), keeps the original when it is `safe` at ≥ 0.85, otherwise keeps the redaction if a second classification clears it and at least 30% (and 40 characters) survives, otherwise asks for a 1–3 sentence rewrite from the non-sexual facts and keeps it if it clears the same check, otherwise drops it. The result is `catalog_work_intro_safety`, keyed by `md5(intro)`, so a changed intro is unjudged again and identical texts share one verdict.
- **The model.** The jobs speak OpenAI-compatible `/v1/chat/completions`. In production that is `infra-cursor-llm` (`docker/cursor-llm/`), a shim over the Cursor SDK's local runtime with every tool disabled, started by `scripts/prod-cron/text-safety-nightly` as a sidecar for the length of the run. On a 400-title / 200-intro sample, `grok-4.7` (low effort, fast) agreed with `claude-opus-5-5` on the final decision for 94% of titles and 97% of intros; every case where it was laxer was text both models called safe at a confidence near the bar.
- **Refusals.** The provider refuses some texts outright on every retry; the shim answers 422 and the jobs halve the batch until the refused text stands alone, then record it as explicit (an intro is dropped from the sfw face).

**Migration**: `cmd/migrate catalog` (prod `migrate-catalog` job) creates the empty tables `catalog_work_title_safety` and `catalog_work_intro_safety` and adds the nullable `catalog_work.title_nsfw`. Additive; no existing row changes until `text-safety -mode apply -run`.

## Walkthroughs: per-character choice graphs (2026-10-24)

A new catalog family, `walkthrough`, carries the choice graph of a visual-novel walkthrough, so a site can show "how to reach this character's ending" as a graph or as a per-character route list instead of a page of fixed text.

- **Source and rights.** Charts are derived from two crawled walkthrough sites, 誠也の部屋 (`seiya`, source 22) and 愚者の館 (`sagaoz_foolmaker`, source 23); the crawl is one-off and lives in the `walkthrough_save` database. Only the structure is kept: entry points, save points, in-game choice texts, endings and which characters they belong to. The authors' prose (tips, notes, afterwords) is never stored or served; `source_url` and `source_author` are published for attribution.
- **Shape.** `chart` holds `sections` (the page's headings, usually one per route), `entries`, `saves`, `endings` (one per occurrence: seven `ＢＡＤ ＥＮＤ` lines are seven endings) and `segments`. A segment runs from a node (`from_node`: an entry, a save, or the ending an after-story follows) through its `steps` to a node (`to_node`: an ending, `collect` for a CG/scene collection stop, or `open`). A `save` step inside a segment creates that save there, so a graph splits each segment at its save steps. Text fields are in `lang` (`ja`); `localized` beside each holds the zh-Hans machine translation. Personal names are translated only from a source-provenance zh-Hans alias of the work's roster (`catalog_character_alias.provenance = 0`); a string whose translation renamed any other roster or chart name is dropped and the Japanese stands alone.
- **Characters.** `catalog_walkthrough_character` pins each chart character key to a catalog character: matched inside the work's roster by exact name or alias (`rule:walkthrough-same-name`) or by a unique part of one (`rule:walkthrough-name-part`), otherwise created name-only (`lang = ja`, aliases from the chart, an `import:walkthrough` roster edge with kind unknown, an Imported revision, `field_provenance.display_name` naming the source). Real roster characters are tried before name-only ones: a re-match against a roster that already holds the first import's name-only characters picks, in order, a real same name, a real name part, a name-only same name, a name-only name part. A one-rune name counts as a name part only at the end of a full name of three or more runes (鏡 → 敷島 鏡, never 空 → 美空). Roster entries that share a display name count as one person, and the copy with an image wins. A link whose character the re-match did not change keeps its `matched_by`. After writing, `apply --apply` soft-deletes every name-only character that no chart links any more and that nothing else has touched (no edit, credit, intro, trait, relation, external ref or usage row). It drops the character's `import:walkthrough` edge and writes a Deleted revision. On 2026-10-25 this rule moved ~800 links from name-only duplicates to the real roster character, e.g. 鏡 had been created beside 敷島 鏡 because the name-part rule then required two runes.
- **Faces.** `GET /v2/catalog/walkthroughs` (keyset by id; `work_id=`, `character_id=`, `ids=` batch lane, `include_total=`) lists summaries without the chart; `GET /v2/catalog/walkthroughs/{id}` adds it. Both are visible exactly when the work is under the works-list population for the same `nsfw`, so an r18 work's walkthroughs need `nsfw=true`.
- **Import.** `cmd/import-walkthroughs` runs `extract` (glm-5.2 over each page with a strict JSON schema; every choice, alternative, ending, heading and character name must reappear verbatim in the page or the chart is refused, paraphrased conditions are dropped, and a page whose END markers outnumber the chart's reached endings goes to `review`), `regate` (re-runs the repair and gate over the stored raw output with no model calls), `match`, `translate` and `apply` (dry unless `--apply`). Staging rows live in `walkthrough_save.wt_stage`; only `ok` charts on a matched work reach `kun_catalog`.
- **Merges.** `catalog_walkthrough.work_id` and `catalog_walkthrough_character.character_id` are rehung by work and character merges (`mergeRefs`), an absorbed edition's walkthroughs move to the base work (`absorbKept`), and the editor's merge movement list counts them as `walkthroughs`.

**Migration**: `cmd/migrate catalog` (prod `migrate-catalog` job) creates the empty tables `catalog_walkthrough` and `catalog_walkthrough_character` with their checks and foreign keys, and seeds sources 22 `seiya` and 23 `sagaoz_foolmaker`. Additive; no existing row changes until `import-walkthroughs --stage apply --apply`. **Spec 2.64.0**, additive.

## Text safety on the display axis and the sfw intro face (spec 2.65.0, 2026-10-25)

The verdicts of the previous section now move works between shelves and decide which intro an sfw page gets.

- **The axis.** `model.WorkShelf.NSFW` and `displayLimitNSFWSQL` read `catalog_work.title_nsfw` for an unclaimed work before the age rating; NULL (never judged) keeps the age rating, so nothing moves until a verdict exists. A claimed work still reads `display_nsfw`, which `text-safety -mode apply` keeps equal to the title verdict wherever no person set it. The cross-check fixture now walks all 270 combinations, the title verdict included, and the apply job's own shelf arithmetic calls `model.WorkShelf` instead of a third copy of the rule.
- **The sfw intro face.** The read service loads both elections in one query. The original face is served only to an `nsfw=true` caller on an nsfw-shelf work, the condition the cover election already uses; everyone else gets the judged face, where an unjudged or dropped text is skipped and the language falls back to its next source. Downstreams hydrate with `nsfw=true` and gate on `content_limit` themselves, so the request cannot tell an indexable page from an adult one, which is why an sfw work's intros do not depend on `nsfw`. The detail, `include=intros` and `/works/{id}/intros` faces share the election.
- **Doubtful safe verdicts get a second opinion.** grok-4.7 scored many plain names 0.66–0.78 (Uncle Merton & Baby Mergle, Hooked, ひとふたエイプリルフール特別編), apparently because it knew the game was adult, and those works fell below the 0.8 bar; a 40-work sample of the claimed works that would leave the sfw shelf was about half such names. `-mode title-review` re-judges every name set the first judge called safe below `model.SafeTitleConfidence` with `claude-sonnet-5-5` and stores its verdict in place under `prompt_version = title-v1-review`, so a set is reviewed once. The bar itself is unchanged. On the 400-title reference sample Sonnet agreed with the reference (`claude-opus-5-5`) on 95.5% of decisions; Haiku and both Workers AI DeepSeek models (`v4.1-flash`, `v4-pro`) were at 92% and called borderline names like 破戒シスター or 篭絡の村 safe at 0.9+, which is the one mistake a reviewer must not make.
- **Two upstreams per intro lane.** `-shard k/n` splits an intro lane by hash so a Cursor-backed run and a Workers AI run (`@cf/deepseek-ai/deepseek-v4.1-flash-1017`, 94% agreement with the reference on the 200-intro sample) share it without overlap; each upstream rate-limits on its own. The job falls back to `KUN_AI_UPSTREAM_BASE_URL` / `KUN_AI_UPSTREAM_TOKEN` when the text-safety variables are unset.
- **Release titles are judged on their own.** Folding them into a work's name set let one bundle, crash-fix or "Hシーン限定体験版" release move the whole work: on the full run 3,839 of the 7,849 works that would have left the sfw shelf carried a name only a release had, though for most of them the work's own names were doubtful too: judging releases apart brought the count down to 7,178. `-mode release-titles` now judges each distinct trimmed release title as a one-name set (hash `md5(btrim(title))`, the same table), and on an sfw face a release whose title is not safe at `model.SafeTitleConfidence`, or not judged yet, is served with an empty `title`. Detail and `/works/{id}/releases` share `hideUnsafeReleaseTitles`.
- **Character intros.** `-mode char-intros` runs the same pipeline over `catalog_character_intro` with a character-profile prompt into `catalog_character_intro_safety`. A character's page is an sfw page as soon as it appears in one sfw-shelf work, so the original face goes only to an `nsfw=true` caller on a character whose every live work is on the nsfw shelf; the detail face and `include=intros` on the list share one batch loader.
- **Only what an sfw page can show is judged.** `-mode intros` and `-mode char-intros` pick up texts that hang on a work on the sfw shelf (`NOT service.DisplayLimitNSFWSQL`, the axis's own SQL), so a backfill runs titles and apply first. An nsfw-shelf work's unjudged intros simply stay out of its judged face; a work that moves to the sfw shelf is judged on the next run.
- **Models per lane.** Titles stay on `grok-4.7` (low, fast): on a 120-title sample `grok-4.6` called nine borderline names safe that 4.7 did not (誘惑ラボ, 義妹との同棲せいかつ!, 禁忌 TABOO). Intros use `grok-4.6` (low, fast): it agreed with the reference on 88% of a 60-intro sample, every disagreement a text both models called safe, and ran a 20-intro pipeline batch in 173 s against 4.7's 279 s. Batches are 40 titles / 20 intros of at most 5,000 characters; larger ones ran into the shim's 600 s timeout, and the Cursor key starts answering 429 above roughly 50 concurrent calls.
- **Search.** The OpenSearch documents still carry every intro for `search_intro=1` matching; nothing from them is rendered.

**Migration**: `cmd/migrate catalog` (prod `migrate-catalog` job) creates the empty table `catalog_character_intro_safety`. Additive. Run `text-safety -mode titles`, `-mode apply -run`, then `-mode intros` and `-mode char-intros` after the deploy (the `text-safety-nightly` cron runs all of them), then `reindex-catalog` so the search index serves the moved `content_limit`.

## Walkthroughs on the display axis (spec 2.66.0, 2026-10-25)

The walkthrough faces gated only on the age axis, `nsfw=` against `content_rating`, while downstream sites hide adult content on the display axis, the work's `content_limit`. About 93% of galgames are r18 and most of them are sfw, so kungal's sfw readers, who were served `nsfw=false`, saw 31 walkthroughs in the whole catalog, and work 5882 (r18, sfw) showed none. A site could not fix it on its side: the faces neither filtered on `content_limit` nor reported it, and filtering an `nsfw=true` page after the fact empties pages and breaks counts.

- `GET /v2/catalog/walkthroughs` takes `content_limit=sfw|nsfw`, applied to each walkthrough's work with the works list's own predicate (`displayLimitWhere`), so it filters in SQL and the id keyset is unaffected; `include_total` counts after it.
- Items and the detail carry `work_content_limit`, computed by `shelfLimitKey` from the same row, so it is the value `GET /v2/catalog/works/{id}` reports.
- The two axes stay independent: `content_limit` never opens the age gate. A site that hides adult content passes `nsfw=true&content_limit=sfw` on the list and gates the detail page on `work_content_limit`.

**Migration**: none. **Spec 2.66.0**, additive.

## Editable walkthroughs (spec 2.67.0, 2026-10-25)

Walkthroughs join the editing engine as `catalog.walkthrough`, editable from the editor and creatable from scratch on a work.

- **One document field.** `catalog.walkthrough.chart` is the whole chart, as the new field kind `document` with diff hint `tree`. It is one field and not one field per collection because `Validate` sees a single value: segments point at entries, saves and endings, and endings and sections at characters, so the references can only be checked when the chart is whole. The cost is coarse conflicts, since two edits of one chart on the same base always conflict. The editor merges them three-way on the client.
- **Strict decode.** Validation decodes into `walkthrough.Chart` with unknown keys refused, fills nil slices (`walkthrough.FillNil`), checks key shape and uniqueness, text bounds and collection caps, then runs `walkthrough.Validate`. It never runs `walkthrough.Normalize`: that rewrites ending types, drops unreached endings and edits step text, which is right for an LLM extraction and wrong for a person's edit.
- **Pins after the chart.** Fields apply in key order, so `catalog.walkthrough.pins` (`[{chart_key, character_id}]`) applies after the chart. A patch that adds a character and pins it in one go sees the new key. Applying a chart deletes the links of character keys it no longer has. A pin a person sets is stored with `matched_by = 'curated'`, and a link whose character did not change keeps its label.
- **Work.** `catalog.walkthrough.work_id` moves a walkthrough to another work: the import's work match can be wrong, and the editor needs the work id to load the roster, which a hidden walkthrough's public detail cannot give it. The importer keeps a work id a person chose.
- **Policy.** It is the owned policy, as for works and releases: trusted editors and reviewers apply at once and the work's owner may review. The review permission is `edit.catalog.walkthrough.review`. `OwnerSite` and `OwnerUserID` read the parent work.
- **Birth.** `POST /v2/me/creations` takes `object = walkthrough` with `params.work_id`, and the patch must carry chart and lang. The row is `source_id = nextmoe` with `source_url = 'editor:<uuid>'`; the uuid only keeps `(source_id, source_url)` unique, and the read face reports `source_url = null`. Translations in such a chart are people's, so `localized` says `is_machine: false`. A `zh-Hans` chart has no zh-Hans entries.
- **Importer guard.** The table gains `field_provenance`. When the head of `chart` is a human source, `apply` leaves the walkthrough alone (`kept_edited`). When only `pins` is human, it writes the chart and drops links whose key is gone, but neither re-pins nor creates characters.
- **Edit context.** The pins list publishes context rows (`matched_by` per link), so the editor can tell an auto-matched link from a confirmed one.

**Migration**: `go run ./cmd/migrate catalog` against kun_catalog (the `migrate-catalog` job on deploy). It is additive: `catalog_walkthrough.lang text NOT NULL DEFAULT 'ja'` and `field_provenance jsonb NOT NULL DEFAULT '{}'` via AutoMigrate, plus `chk_catalog_walkthrough_lang`. Existing rows take the defaults. **Spec 2.67.0**: `source_url` becomes nullable, `lang` is read from the row, and the family enums gain `walkthrough`.

## Walkthrough backlog (spec 2.68.0, 2026-10-26)

The extraction gate sent 331 charts to `review`: they are structurally valid and every text in them is verbatim, but they miss choices (coverage under 0.9) or reach fewer endings than the page marks. Until now they were dropped like rejected ones, so a work such as 穢翼のユースティア had no walkthrough although both sites cover it. They are now imported hidden, so an editor can finish them instead of starting from nothing.

- `gatedCharts` takes verdicts `ok` and `review`, so match, translate and apply all carry review charts. `rejected` (a non-verbatim text or a `Validate` problem) stays out.
- `apply` creates a review chart with `status = hidden` and fills `catalog_walkthrough.import_review` from the extraction metrics: `missed` choice texts, `end_markers`, `endings_reached`, `coverage`. It never changes the status of an existing row; that stays with people.
- `GET /v2/me/walkthrough-backlog` is `WalkthroughsList` with `Backlog`: hidden and `import_review IS NOT NULL`, with no age gate. It lives on the editing plane (`catalog:edit`), and items carry `import_review`.
- Unhiding through `catalog.walkthrough.hidden` clears `import_review`, so a walkthrough a person later hides for another reason does not reappear in the backlog.
- The editor lists the backlog at `/walkthroughs` and in the work's 攻略 section. An imported-incomplete walkthrough's editor shows the missed choices; one is struck through once the chart carries its text.

**Migration**: `go run ./cmd/migrate catalog` against kun_catalog (the `migrate-catalog` job). It adds `catalog_walkthrough.import_review jsonb NULL`; every existing row is NULL. **Spec 2.68.0**, additive: one new operation and the optional `import_review` member.

## Route hints (spec 2.69.0, 2026-10-26)

Some games show their own route or choice hints, such as the 2024 ToHeart remake, and a player may prefer those to a walkthrough that spoils every route (kungal topic 4548, floor 1). The flag belongs to the game, so it is a work field: `catalog.work.route_hints`, stored in `catalog_work.has_route_hints` and edited in the work's 基础 section. Walkthrough items and the detail carry it as `work_route_hints`, so a site can show the notice before the routes without a second read. It is not part of the claims mint lane, because it is learned by playing a game rather than listing it.

**Migration**: `go run ./cmd/migrate catalog` (the `migrate-catalog` job) adds `catalog_work.has_route_hints boolean NOT NULL DEFAULT false`. The default is a constant, so PG adds the column without rewriting the rows, and every work takes false. **Spec 2.69.0**, additive.

## Walkthrough release (spec 2.70.0, 2026-10-26)

A walkthrough can name the release it follows: an official translation or a fan patch changes the choice texts, and the translator is credited on the release already (catalog_release_label). So translation credit needs no field of its own (kungal topic 4548, Q5).

- `catalog.walkthrough.work_release_id` (nullable ref, column `release_id`, FK `ON DELETE SET NULL`). Apply checks that the release belongs to the walkthrough's current work. The key sorts after `work_id`, so a patch that moves the walkthrough and names the new work's release is checked against the new work. Applying `work_id` clears a release of the old work.
- Split: `catalog_walkthrough` is in `releaseScopedWorkRows`, so a walkthrough that follows a split-off edition moves with it. `SplitExecution.walkthroughs` records the moved ids, and undo moves them back.
- The read face embeds `release` with its title, kind, lang and credited company names, so the forum can say 「适用于 某汉化组 汉化补丁」 without another call.

**Migration**: `go run ./cmd/migrate catalog` adds `catalog_walkthrough.release_id bigint NULL` (every row NULL), its index, and `fk_catalog_walkthrough_release`. **Spec 2.70.0**, additive.

## Walkthrough drafts from text (spec 2.71.0, 2026-10-26)

An editor can paste a text walkthrough and get a draft chart to edit (kungal topic 4548, Q6).

- **Shared code.** The extraction prompt, schema, conversion (`Extracted.Chart`) and gate (`Settle` / `Gate`, verdicts and metrics) moved from `cmd/import-walkthroughs` to `internal/platform/catalog/walkthrough/extract`. The import and the online face use one implementation, so a draft is held to the same verbatim rule as an import.
- **Service.** `walkthroughdraft.Service` calls the model once, retrying once on an unparsable reply. A `length` finish is an error rather than a truncated chart. It lives in its own package because `llmsuggest` imports `service`.
- **Cap.** 20 drafts per user per rolling 24 hours, counted in `catalog_walkthrough_draft_log` under a per-user advisory lock. A row is written before the model is called, so failures count too. The table keeps who and how long, never the text, and account purge deletes it.
- **Model.** The catalog container gets `KUN_AI_UPSTREAM_BASE_URL` / `TOKEN` / `MODEL` from the same Dokploy variables as the ai service, so there is no new secret. When the base URL is empty, the face answers 503.
- **Editor.** 「从文字生成」 in the outline toolbar opens a paste box with a copyright notice and shows the verdict, coverage and missed lines. Loading the draft replaces the chart (undoable) and switches lang to `ja` when the draft contains kana.

**Migration**: `go run ./cmd/migrate catalog` creates the empty `catalog_walkthrough_draft_log` table. **Deploy**: `docker-compose.prod.yml` passes the AI upstream variables to `catalog`. **Spec 2.71.0**, additive: one new operation.

## Nullable list members accept null (2026-10-26)

The editor's create-work page sent the original title as `{"lang": …, "title": …, "kind": 0, "latin": null}`, which the schema allows, since `latin` is published as a nullable member. `catalog.work.titles` refused it with `element 0: latin must be a non-empty string when present`, so a new work with an original title could not be created at all. This was not specific to that field: 17 nullable members across `aliases` (character, credit name, label), `titles`, `covers`, `screenshots`, `credits` and `relations` read JSON `null` as a wrong type.

- **The fix is in the validators, not in the engine.** The shared element helpers `objString` / `objInt` / `objBool` read `null` the way they read an absent member, so a required member still answers `is required`. `titles` and `credits` read their own `lang`, `latin` and `character_id` the same way. Dropping `null` members in the engine before `Validate` was tried and reverted: on `catalog.work.credits` an absent `release_id`, `label_id` or `spoiler` keeps the stored value while `null` clears it (`TestCreditOptionalMembersSurviveAClientThatOmitsThem`), so the two cannot be merged above the field.
- **Gate.** `TestNullableMembersAcceptNull` builds a valid element for every object-list field from its declared members. It then requires the real validator to give `null` the same verdict as the absent member. A new nullable member that refuses `null` fails it.
- **Titles.** An absent or `null` `lang` reads as `""`, so only an alias may leave it out, as before. A blank `latin` is stored as no latin instead of being refused, which matches the alias fields.

No spec change: the schema already published these members as nullable. **Zero migrations.**

## A work's release date is its full release (spec 2.72.0, 2026-10-26)

A user reported that games with a trial out and the full version still to come were missing from the release calendar. Work 5769 has a 体験版 dated 2026-09-04 and its 通常版 / 豪華限定版 dated 2026-10-30. Every face took a work's date as the earliest dated release of any kind. So the calendar put 5769 in September, a month that had already passed. Its card printed 2026-09-04, and `release_status` read `released` a month before the game was out. On the local catalog copy, 6,778 live galgame works were dated by an earlier trial or patch, and 116 of them belong to a month from 2026-10 on.

- **The rule.** A work's date is its earliest dated default, digital or physical release. A trial or a patch dates the work only when the work has no release of those three kinds at all. A full release that exists but is undated leaves the work undated (the TBA bucket), even if a trial has a date: 409 works moved there. The 2,287 works known only as trials or patches keep their dates.
- **One definition.** `model.WorkReleaseOrdSQL` (the aggregate), `model.ReleaseDatesWorkSQL` (the row predicate) and `model.IsFullReleaseKind` (detail, in Go). These three are now the only definitions, and every face reads its date from them: the calendar month, pending and TBA buckets and their bounds, the works list `release_date` and `released_after` / `released_before`, the work detail `release_date`, related works, the release feed's `is_first`, the search index's `released_ord` (`cmd/reindex-catalog`) and series ordering (`jobs/seriesorder`).
- **Query cost.** The TBA bucket is a nested anti-join, "no dated row that dates the work". Written as the aggregate it was an `OR` of subplans that the planner costed at 1.3M, and it took 140 ms instead of 17 ms. The month bucket (about 30 ms), the bounds (about 23 ms) and the works list release filter (about 115 ms) are unchanged.
- **Gate.** `TestWorkReleaseDateIsTheFullRelease` covers the four shapes across every service face: trial before full, undated full plus a dated trial, trial only, and patch before digital.
- **Search.** The OpenSearch `released_ord` is written only by `cmd/reindex-catalog`, which is run by hand (`docker compose -f docker-compose.prod.yml --profile jobs run --rm tools reindex-catalog --batch=5000`). Until that run after the deploy, `released_*` sorting and filtering on `works/search` still use the old date.

**Spec 2.72.0**: doc strings only (`release_date`, `released_after` / `released_before`, the calendar description). **Zero migrations.**

## Search: prefixes, live index, ranking, people (spec 2.73.0, 2026-10-26)

A user reported that searching the editor's engines for `gpk` did not find GPK2; only `gpk2` did. Every OpenSearch family had the same gap. A Latin query matched only a whole name (`titles_kw`) or a whole token, so `kiri`, `siglus`, `nave`, `cuff`, `ridd`, `riddle jok` and `little bus` all came back empty on prod.

- **Prefixes.** A Latin query adds a `prefix` on `titles_kw` (the whole name, compacted) and a `match_bool_prefix` on `titles` (the last word is a prefix). Exact matches still rank first.
- **Keyword normalizer (SchemaVersion 4).** `kw_strip` now also drops apostrophes, periods, commas, brackets, quotes, `~` and the full-width forms of every stripped ASCII mark, so `renpy` finds Ren'Py and `dc` finds D.C. The pattern is built from `osengine.kwStripPunct`, the same list `CompactKeyword` strips, instead of a second hand-kept copy in `analysis.json`. `TestCompactKeywordMatchesTheIndexNormalizer` asks a live `_analyze` for the normalizer's output and compares it with the Go side. Every index needs `reindex-catalog -recreate`, and catalog search is empty for the length of that run.
- **Live index.** Edits used to reach OpenSearch only through the daily reindex, so a company or engine created in the editor could not be found in a picker until the next day. `editing.Registry.Observe` now fires after every committed revision (direct edit, merged proposal, birth, revert). The catalog service's `docsync.Syncer` debounces those events for a second, then rebuilds exactly the touched documents and deletes the ones that left the population. A release edit reindexes its work, and a person edit reindexes their credit names. The loaders moved from `cmd/reindex-catalog` into `search/docsync`, and every query takes an optional id scope. `TestScopedSyncBuildsTheSameDocumentAsAFullReindex` holds the scoped run byte-equal to a full one. Entity merges and deletions still reach the index through the daily run.
- **Work ranking.** A relevance-sorted works search multiplies the score by `1 + 0.1 * popularity`. Before, popularity only broke ties, so `fate` led with obscure titles that contain the word. An exact title gets a constant 1e4 tier, so popularity never buries it. A starts-with match on a work weighs 100 rather than the entities' 10, so `clan` reaches CLANNAD.
- **Tags.** A tag's mapped source names (`catalog_tag_source_map`) are indexed as aliases: `loli` finds 萝莉, and the traditional 傲嬌 finds 傲娇.
- **People and credit names.** `credit-names?q=` and `persons?q=` switch to the search index, as `characters?q=` already did. They return results in relevance order, with a page-number cursor. Persons collapse the credit-name hits on `person_id`, and the index carries `person_id` only for a public link, so a hidden link still finds nobody. Without a bound search engine, both keep the substring lane.
- **Releases.** `releases?q=` keeps its date order and keyset cursor. It also matches the releases of the 200 works that the works index finds for `q`, which brings in prefixes, aliases, pinyin and script variants through the work's titles.

**Spec 2.73.0**: the `q` descriptions of `persons`, `credit-names` and `releases`. **Zero migrations.** One `reindex-catalog -recreate` is needed for the SchemaVersion bump.

## Engines rank by raters (spec 2.74.0, 2026-10-27)

A user pointed out that Ren'Py (about 17k works) and TyranoScript (about 4.9k) outnumber KiriKiri (about 4.8k) on `work_count`, though most of their works nobody has played. On the local catalog copy, 72% of Ren'Py's works carry no rating at all, against 26% of KiriKiri's.

- **Fields.** `Engine` gains `rater_count`: over the works `work_count` counts, each work's largest rater count on VNDB, Bangumi or ErogameScape, summed. A work counts once, so a player who rated it on all three sites is not counted three times. DLsite is left out: its rating counts measure a different storefront population. `rated_work_count` is the number of those works with at least 10 raters. Both are on the list and the detail.
- **Sort.** `GET /v2/catalog/engines?sort=popularity` orders by `rater_count` descending, then id. The cursor carries the rater count, so a page boundary survives a refresh of the aggregate. `ids=` batches rank too and still do not paginate.
- **Cost.** One aggregate over every engine edge, about 60–110 ms on the local copy (273k works), cached in process for an hour per nsfw population. No table, no job. On local data the nsfw ranking reads KiriKiri 582,656 / Unity 369,181 / Ren'Py 302,277.

**Spec 2.74.0**, additive. **Zero migrations.**

## The portrait follows votes and prefers official art (spec 2.75.0, 2026-10-28)

The portrait a work showed ignored its cover votes, and works the legacy wiki had covered kept a user upload in front of the VNDB or Bangumi art they already held. On the 2026-10-24 local copy, 342 of the 400 works with votes did not show their top-voted cover, and 275 works showed an upload.

- **Election order.** The `cover` slot (works detail, list, relation briefs) is now: an editor's pin (a pinned row in the curated lane, or an upstream row whose `portrait_pinned` carries human provenance; a measured landscape pin is still refused) → the cover row with strictly the most votes among the rows the reader may see (a tie elects neither, so the old ladder decides) → the existing ladder. Pins written by importers and `repin-portrait-covers` no longer beat a vote. The vote leader is taken whatever its shape or kind: the readers chose it.
- **Official art first.** Covers from `user`, `curated` and `upscale` take part only while the work owns no official cover art (a non-packaging, non-censored row from any other source). An editor's pin keeps an upload in. The banner follows the same rule.
- **Shelf.** `cover_art_all_explicit` grades the same set, so a work whose official art is all explicit stops resting on the sfw shelf behind a hand-censored upload. The `migrate-catalog` job replaces the trigger function, and its backfill flips the stored column (locally 53 works, 8 of them change shelf; those 8 get an `updated_at` bump so mirrors re-read `content_limit`).
- **Backfill.** `cmd/backfill-official-covers` fetches, for live works that hold an upload, the largest portrait digital-edition (`dig`) release image from VNDB (Kana `/release`) and the Bangumi subject cover. It writes them as `vndb`/`dig` and `bangumi`/`main` rows, then lifts the machine pins of a work that gained a portrait, so the sharpest official portrait wins. Dry run by default; `KUN_BANGUMI_TOKEN` is needed for NSFW subjects (52 of 72 came back 404 without it). Locally: 123 works, 42 VNDB `dig` covers, 72 Bangumi covers.

- **Editor saves kept no votes.** Saving `catalog.work.covers` deleted the whole curated lane and inserted it again. Every kept cover got a new row id, and `catalog_cover_vote.cover_id` cascades on delete, so each save erased the votes on every curated cover it kept. The save now deletes only the hashes that left the list and updates the rest in place.

**Spec 2.75.0**: the `cover`, `Cover.vote_count` and `Cover.portrait_pinned` descriptions. `portrait_pinned` no longer names the portrait; read `cover`. **No schema change**; the trigger function is replaced by the catalog migration.

## Hybrid works search (spec 2.76.0, 2026-10-28)

Users describe a game they half remember ("魔王被逐后为解咒寻四宝石") as often as they type its title. Lexical ranking finds almost none of those. `GET /v2/catalog/works?q=…&search_mode=hybrid` also ranks `q` by meaning.

- **Vectors.** `catalog_work_vectors` is its own kNN index (faiss HNSW, `on_disk` with 16x compression, cosine) with one 1024-dim `@cf/qwen/qwen3-embedding-0.6b` vector per live work. It also copies the works index's filter fields, so every filter `works?` accepts, plus the nsfw and ban gates, applies inside the kNN search. The vectors live outside `catalog_works` because that index's bulk upserts replace whole documents. A work's card is its titles, its tag names and one intro per language bucket. `cmd/embed-catalog` embeds only cards whose text hash changed. The catalog service's `docsync.Syncer` re-embeds edited works and deletes the vectors of works that left the population. `catalog_character_vectors` is built the same way but is not exposed yet: its ranking has no goldset.
- **Ranking.** The lexical query (intros included) and the kNN query each fetch 100 candidates, fused by reciprocal rank fusion (k = 60, equal weights). Works whose compacted title equals `q` (`titles_kw`) are pinned first, so a title query ranks as it did. A query embedding carries Qwen3's retrieval instruction.
- **Measured.** On a 238-query goldset over the local 110,276 works (`cmd/eval-search`, `search/testdata/goldset_nl.jsonl`):
  - describe-style recall@20 is 0.083 lexical against 0.400 hybrid;
  - title MRR@10 is 0.996 lexical against 0.985 fused without the pin;
  - the retrieval instruction lifts kNN describe recall@20 from 0.242 to 0.367;
  - 8x and 16x compression rank the same; the kNN graph takes 44 MB at 16x.
- **Degrading.** The query embedding has a 3 s budget. When the embedder is unconfigured, slow or failing (Workers AI answered `3048 Unknown internal error` for minutes on 2026-10-27), the list is the lexical ranking and the response's `search_mode` says `lexical`.
- **Contract.** `search_mode=lexical|hybrid` (default lexical). hybrid requires `q=`, ranks at most 100 hits (`total` ≤ 100), and is refused with `facets=`, `ids=`/`refs=` or a sort other than relevance. `ListWork.search_mode` is present only when the parameter is.
- **Script folding (SchemaVersion 5).** The `zh` and `cjk_ngram` analyzers gain ICU `Traditional-Simplified` on both index and query sides, so 秋葉/秋叶 and 戀愛/恋爱 produce the same ngram tokens. The `ja` analyzer is unchanged. Only the ngram lane folds reliably: `icu_tokenizer` segments by dictionary before any token filter, so 秋葉 is one word and 秋叶 two characters. `TestChineseAnalyzersFoldTraditionalOntoSimplified` asks a live `_analyze` and fails without the filter.

**Spec 2.76.0**, additive. **Zero migrations.**

Deploy:
- One `reindex-catalog -recreate` for SchemaVersion 5. The daily `reindex-catalog` refuses schema-4 indexes until then, and catalog search is empty for the length of the rebuild.
- One `embed-catalog` run (about 55 minutes for 110k works on Workers AI), plus `embed-catalog -entity characters` if the character vectors should be warm.
- The catalog service reads `KUN_AI_UPSTREAM_BASE_URL` / `KUN_AI_UPSTREAM_TOKEN` for the query embedder.

## Adult covers come from VNDB, not Bangumi (spec 2.77.0, 2026-10-28)

Bangumi serves the covers of adult games blurred or mosaicked, and the ladder picked them because they are usually the sharper portrait.

- **Election.** When the response may carry sexual art (the viewer opted in and the work is on the nsfw shelf), a work that holds a VNDB cover-art row drops its Bangumi cover rows from the pool, for the portrait and the banner alike. An editor's pin and the vote leader still come first. Without a VNDB cover, Bangumi stays.
- **Backfill gap.** `cmd/backfill-vndb-covers` skipped every work that already held a cover from any official source, so a work with a Bangumi cover or a `censored` stand-in never got its VNDB cover. On production 3,456 vndb-anchored works had none (1,756 of them behind a Bangumi cover; v2868 was the report). The candidate gate now counts only VNDB's own non-packaging rows. The production run uploaded 2,396 covers; the 1,059 works left have no VNDB image.
- **No portrait, sharpest wins.** When a work holds no portrait-shaped cover, the ladder took the first row by sort order, and importer rows all share sort order 0, so the image hash decided. After the backfill, work 30923 showed a 256x144 VNDB image over its 1668x940 Bangumi cover. The slot now takes the sharpest measured cover before falling back to the first row.

**Spec 2.77.0**: the `cover` description. **No schema change.**

## AI-redrawn covers (spec 2.78.0, 2026-10-28)

Japanese games with real readers often have no usable portrait: the official art is landscape, or a portrait too small to show. Of the Japanese galgames viewed more than 100 times on the forum, the patch site or letmoe, 10,268 had none at 1080px on the long edge: 1,726 with only landscape art and 8,542 with portraits under the target.

- **Source.** A new first-party source `ai_redraw` (id 24) holds covers grok's image edit made from the work's own official art: a 2:3 redraw of a landscape cover, or a faithful enlargement of a small portrait. Each row copies the kind, `sexual` and `violence` of the cover it was made from; the nightly grader then grades it like any machine row. It is not an upload, so the official-art-first rule does not hide it.
- **Election.** `cmd/import-ai-covers` machine-pins each row it writes, so the redraw takes the portrait slot over landscape or small official art. Once the work holds an official portrait at least 1080px on its long edge that the reader may see, the redraw leaves the pool and that portrait wins. An editor's pin on a redraw keeps it. Votes still come before both.
- **Import.** `cmd/import-ai-covers -dsn … -dir …` reads `<work_id>__<origin_hash>.<ext>` products, skips works that are gone, merged, already hold a redraw, or no longer carry the origin cover, uploads to the catalog image scope and writes the row. It never lifts an editor's pin. Dry run by default.
- **Replace and drop.** `-replace` swaps a work's existing redraw for the new product in one transaction instead of skipping it; `-drop <file>` deletes the redraws of the listed work ids with no replacement, so the slot falls back to the election. Both leave a work alone while an editor has pinned its portrait. Added after the first enlargement pass used an image tool that stretched sources to fixed ratios and rewrote small text on about a quarter of its outputs.
- **SFW variants.** `-sfw` imports all-ages redraws of works whose every cover is graded explicit (`cover_art_all_explicit`), so a work an editor moved to the safe shelf has a cover to show there. The row goes in unpinned and graded `sexual=0`, a second `ai_redraw` row beside any existing enlargement; when nothing on the work is pinned the origin cover takes the machine pin. The election's safe pass then finds only the variant, and an NSFW reader still gets the pinned original. The grade is provisional: the nightly grader re-grades the row from the image service's verdict, so an output that is not clean returns the work to the explicit set. A work that already holds an `ai_redraw` row below explicit is skipped. Not combinable with `-replace` or `-drop`.

**Spec 2.78.0**: the `cover` description. **No schema change**; `migrate-catalog` seeds the source row.

## Walkthrough fidelity: step kinds, remarks, legend, re-alignment to the source (spec 2.79.0, 2026-10-30)

Two reports, one root cause: the extraction model drops or reinterprets what it does not understand, and nothing checked the chart against the page beyond "every text is a substring of it".

- **2026-10-28, forum, walkthrough 1039** (Little Busters!): long charts were hard to read. Every line was typed `choice`: 77 of its 794 choices were day headers, others ※ remarks and map routes.
- **2026-10-30, user report, walkthrough 3046** (時計仕掛けのレイライン -残影の夜が明ける時-, seiya): every 推理正解 / 不正解 after a ★ choice was gone, so the D-rank normal route — which needs the wrong answers — read like the SSS route; ★ steps showed as achievements; 二人's route was cut at ■４話 into a stub ending `open` and a second segment "from START"; the heading アーデルハイト、九折坂 二人 became one character with 二人 as an alias, so アーデルハイト's chart key was pinned to 九折坂 二人 and 二人END had no character; and the zh-Hans for 我慢せず噴出す (burst out laughing) was 忍不住射出来.

Measured over the 5,362 stored extractions (4,048 imported): 836 cut routes in 158 charts, ~11k dropped heading lines in 399 charts, trailing results/effects lost on ~1.4k steps, and 4,627 ★ steps in 472 charts flagged as achievements. ★ / ☆ mean whatever the page's legend says (an extra choice, a deduction answer, an H event, a timed choice); only 5 pages tie a mark to 実績 / トロフィー.

**Repairs from the source** (`extract.RepairFromSource`, run by `Settle` after the model, so the import's `regate` and the draft face both get them). Every step is aligned back to the page line it was copied from, searching forward from the previous hit so a line repeated across routes resolves in the right route. Then, all deterministic and verbatim:

- **Cut routes rejoin.** An `open` segment followed, in the same section and without a condition, by a segment from an entry is one segment when only headings, rule lines or ※ lines lie between them on the page.
- **Headings return.** Heading lines (dates, in-game days, `第N話` / `■N話(EpisodeN)━━━`, chapters, floors, `■…━━` bars) between two aligned steps, or directly above a segment's first step, are inserted as `heading` steps. Rule-only lines (`━`) that the model kept as `action` are dropped.
- **`remark`.** A trailing result or effect on the step's own line — `推理正解`, `不正解`, `○`, `好感度+1`, `淫乱+1＆独占欲+1`, `：雪乃+1` — becomes `remark`; one the model left inside `text` is split off. A minus effect needs a Japanese label, so `シナリオ1-02` and `Ｂ８－２` stay out. Lines that carry more than one step are left alone. A mark the model stripped from the start of the line (★ ☆ ⇒) is put back on `text`.
- **`legend`.** Sentences of the page that define a mark the chart uses (`★の選択肢は…`, `（　）の選択肢は差分CG回収の為に…`, `⇒の選択肢は好きな順番に…`), at most 16; no other page prose is kept.
- **`achievement`** is recomputed: true only when the step itself says 実績 / トロフィー or a legend line defines its mark as one. `Normalize` no longer strips ☆ into the flag.
- **Characters.** An alias that is another character's name, or ends with one (`ことみ` aliased `古河 渚` beside `渚`), moves to that character. A section heading listing several names (`、` `/` `&` …) whose second name the model filed as an alias of the first gets a character of its own, and the section's `characters` become the listed names. An ending with no character whose name is a character's name or name part (`二人END`) gets that character.

Over the stored extractions this rejoins 162 segments, inserts ~28.6k headings, restores ~1.4k remarks and keeps 1,291 legend lines in 1,060 charts; achievement flags drop from 10,947 to 48. 151 charts move from `review` to `ok` because their only missed lines were the headings now restored; `apply` now also writes `status` (unless a human set it), so they leave the 待补全 backlog and go live instead of staying hidden with no `import_review`.

**`extract-v3` prompt**: adds `heading` / `note` / `remark` to the schema, says a heading never starts a segment, keeps marks in `text`, defines `achievement` by 実績 / トロフィー only, and splits multi-name headings into characters. Existing pages are not re-extracted: the stages read each entry's newest settled extraction of any prompt version, and `regate` re-settles every stored raw output.

**Retyped steps** (from the 1039 report): `Normalize` retypes a `choice` with no alternatives from its NFKC text. A whole-line date, in-game day, chapter or floor is a `heading`; a line starting with ※ is a `note` (a few are real choices the page prefixed with ※; their text still shows, unnumbered); numbers joined by arrows (`１→２→３`) are an `action`. **`requires_endings`** (read face `requires_ending_keys`) is matched from the segment's condition against the chart's ending names after NFKC, uppercasing and dropping whitespace, longest name first; a condition saying either of two (`or`, `または`, `いずれか`, `どちらか`) or with a joiner next to a matched name on one side only is skipped, because a partial list would read as complete. **Bad endings take their section's character** when that section names exactly one. **`label_zh`** on saves and entries is read as `localized`.

**`translate-v3`** (grok-4.7 through the cursor gateway, because glm-5.2 has answered 429 "at capacity" since 2026-10-27): every string is translated again — headings, remarks and legend lines included — and nothing is reused from v1/v2, so earlier mistranslations are replaced too. The prompt adds result/effect wording (推理正解 → 推理正确) and says a choice takes the everyday sense a player would read in the scene. A one-rune kept name stays unmasked at first, but the model wrote 鈴を追う as 追铃 and the keep-names guard dropped 1,556 choice steps, so a refused string is asked once more with one-rune names masked too.

Editor: step types 小标题 / 说明, a 备注 field on choices and actions, a 符号说明 rail list, the segment's 前提 as a multi-select of required endings; `walkthrough.Validate` refuses a remark on any other step type, an empty legend line, or a required ending the chart lacks.

**Rollout** (local staging, manual, not part of the deploy): `import-walkthroughs --stage regate`, `--stage match`, `--stage translate`, then `--stage apply --apply` on prod as in the import notes. Charts whose `chart` head is human-edited are kept as they are. **Spec 2.79.0**: `step_type` `heading` / `note`, `WalkthroughStep.remark` / `remark_localized`, `WalkthroughChart.legend`, `WalkthroughSave.localized`, `WalkthroughEntry.localized`, `WalkthroughSegment.requires_ending_keys`. **No schema change**; the chart is jsonb.

## Tag categories (spec 2.80.0, 2026-10-30)

letmoe's tag filter wanted to drill into a handful of broad groups. The hierarchy could not serve that: VNDB's five roots (Theme, Character, Setting, Plot, Style) resolve to no canonical tag, so 1,472 of 3,470 tags are roots and 1,219 of those have no children. The groups are NextMoe's data, so they live in the catalog and every site reads the same ones.

- **`catalog_tag_category`** (`id`, `slug`, `name`, `sort_order`): nine groups, seeded once by `migrate-catalog` and then owned by the database (`ON CONFLICT DO NOTHING`), so a renamed or reordered row stays as an operator left it. The slug is the public id and is never renamed. In order: `genre` 题材类型, `character` 角色, `relationship` 恋爱与关系, `setting` 舞台与时代, `story` 剧情要素, `system` 玩法与系统, `presentation` 美术与演出, `format` 作品形式, `adult` 成人内容. Only `system` is game-specific; a light-novel, anime or manga site hides it.
- **`catalog_tag.category_id`**: nullable, `ON DELETE SET NULL`. NULL is "其他". Deleting a group drops its tags back to 其他 rather than deleting them; a site that sends the deleted slug gets 400, so tell the sites first.
- **What goes where.** The group is the dimension a tag describes, independent of `sexual`. A character's body, role or occupation is `character` even when the tag is sexual (人妻, 巨乳/爆乳, 扶她女主角); `adult` holds sexual acts, fetishes and sexual-content density (拔作). The NTR family, incest romance (骨科) and the romance pairings are `relationship`. Ratings, platforms, engines, fan-work origins (东方Project and the other franchise "universes"), adaptations and game jams are `format`. Routes and endings go to `system`, tone (治愈, 致郁, 燃) to `genre`.
- **Reviewed assignment.** Every one of the 3,470 tags was classified by hand: VNDB's branch drafted the ~2,900 tags with a VNDB source, and the ~440 without one (mostly DLsite and Bangumi genres) were classified by name and, for the ambiguous DLsite ones, by the works carrying them (教育 is 調教, 暗示 is 催眠/暗示, 造孽 is 鬼畜). 13 junk tags (库存, 云过, dd2, …) are a reviewed 其他. Totals: 1,314 character, 765 adult, 261 system, 260 setting, 251 story, 201 genre, 166 format, 127 presentation, 112 relationship. The file is `apps/api/cmd/tag-categories/reviewed-2026-10-30.jsonl`.
- **`cmd/tag-categories -curated <file.jsonl>`** applies `{tag_id, tag, category}` records (`category` a slug, `""` for 其他). Id and name must both match, every record is checked before any is written, and the writes go in one transaction. Each written tag is stamped `curated` in `field_provenance.category_id`. Dry unless `-apply`; re-applying the same file changes nothing.
- **New tags.** The `catalog-tag-parents` job, after its edge sync, derives a group for tags that are NULL and carry no human stamp: the VNDB branch their source tags sit under (`tagcategory.byBranch`, then `byRoot`), first by a fixed precedence, and `adult` for a sexual tag unless it derived `character`. A tag with no VNDB source stays NULL until reviewed. Against the reviewed file the derivation agrees on 2,749 of the 3,036 tags it can classify; most of the rest are fan-work universes (VNDB: Setting, reviewed: format) and the NTR family (VNDB: Sexual Content, reviewed: relationship).
- **Read face.** `GET /v2/catalog/tag-categories` (`listCatalogTagCategories`) returns all groups on one page in display order, with `tag_count`. `Tag.tag_category` (`{object: "tag_category", id, display_name}` or null) rides on the list, batch and detail lanes; it is named after `tag_kind`, since `Role.category` already exists with another shape. `/v2/catalog/tags` gains `category=<id>` (or `none`; an unknown id is 400 `UNKNOWN_ENUM_VALUE`) and `sort=work_count`, which orders by the hourly `catalog_tag_work_count` rollup under the request's nsfw gate, then id; its keyset cursor carries the count.
- **Not done: editor field.** The group is changed with the curated file for now; `catalog.tag.category_id` is not yet an editor field.

**Migration required**: `go run ./cmd/migrate catalog` against `kun_catalog` (the `migrate-catalog` job on deploy) creates `catalog_tag_category` with its nine rows and adds `catalog_tag.category_id` with its index and FK. Additive; every tag starts NULL. Then, once: `tag-categories -dsn … -curated reviewed-2026-10-30.jsonl -apply` from the infra-tools image.

**Spec 2.80.0.** Additive: `listCatalogTagCategories`, the `tag_category` object, `Tag.tag_category`, `category=` and `sort=work_count` on `listCatalogTags`.

## Browsing history (spec 2.81.0, 2026-10-31)

Users asked for a "recently viewed" list. History is personal and can be sensitive (adult works), so it is kept per app by default and the account can switch it off entirely.

- **Faces.** `PUT /v2/me/history/works/{work_id}` records a visit for the bearer in the calling app (204; visits less than a minute apart count once). `GET /v2/me/history` lists the app's entries newest first, with `content_limit=` so an sfw site never shows a work the account opened on an adult one. `DELETE /v2/me/history` and `DELETE /v2/me/history/works/{work_id}` clear one app's entries, or every app's with `scope=all`. Items carry ids only.
- **Cross-app reads.** `GET /v2/me/history?scope=all` merges every app's rows per work. It needs the new `history:read` scope (gate in `identity.go`, `historyScopedPrefixes`) and the account's `browsing_history_sharing` set to `shared`; otherwise 403 `SCOPE_REQUIRED` or the new 403 `BROWSING_HISTORY_NOT_SHARED`.
- **Switches.** `/v2/me/privacy` gains `browsing_history` (`on`/`off`) and `browsing_history_sharing` (`per_app`/`shared`). `off` deletes every app's rows in the same transaction, and recording while off stores nothing; recording and switching serialize on a per-user advisory lock. A third-party app may only move a switch towards private (422 `NOT_PERMITTED` otherwise), so no app can grant itself every app's history.
- **Retention.** 90 days and the newest 500 entries per app. The cap is enforced on insert, expiry by an hourly sweep in the catalog process; reads also hide expired rows.
- **Merges, deletions, purge.** The table is excluded from merge rehang, because a moved row is copied into `catalog_merge_movement` and that copy would outlive "clear" and "off"; a merged-away work drops out of reads and its rows age out. A deleted work cascades. Account purge deletes the rows.

**Spec 2.81.0**, additive. **Migration:** `go run ./cmd/migrate catalog` creates `catalog_user_work_view` (empty) and adds two `NOT NULL DEFAULT false` columns to `catalog_user_privacy`; the `migrate-catalog` deploy job runs it.

## Walkthrough import coverage (2026-10-31)

After the fidelity apply, the gate still passed charts that missed choices: `coverage` cut the missed list to 8 lines **before** computing the ratio, so a chart missing 40 of 60 lines scored 0.87. It counted lines the chart cannot hold as missed, too.

- The ratio counts every missed line; `metrics.missed` still lists the first 8.
- A page line is covered when what is left after removing every known text (longest first, legend lines included) has fewer than two letters or digits, so a line split across a step's `text` and `remark` counts once.
- Lines that cannot be choices are not counted: start labels (`【はじめから】`, `【Y1】開始`, `「…」からスタート`, `Start`), the heading lines the repair step recognises, numbered `01■名前` lines, and the `A or B` connector between two known texts.
- Headings now also include whole-line in-game time: `24日`, `日曜日`, `２周目`, `残り3日`, `ターン5`, `午後3時`.
- Each stage reads an entry's **best** settled extraction (`ok` first, then higher coverage, then newer prompt), not its newest. grok-4.7 re-extracted the incomplete charts with `extract-v3`; where it did worse, the `extract-v2` chart stays.
- `--llm-timeout` (default 180s) sets the gateway call timeout; a whole page through the cursor shim can take 10 minutes. The shim appends the `response_format` schema to the prompt, because the cursor agent never sees it and answered in prose.

Over the 5,402 stored charts, 4,061 stay live, 91 live charts go to the 待补全 backlog with their missed lines, and 12 hidden ones go live. **No schema change.**

## Walkthrough import v4: sectioned extraction (2026-10-31)

After the coverage gate, 280 charts were in review and 160 rejected. Most of what they missed were progress lines on game-system pages (map picks, menu commands, time-slot events) that `extract-v3` typed as headings or dropped. Long pages also failed outright, because a whole 10k+ rune page took 10 to 15 minutes per call.

- **`extract-v4`** asks for every choice and every progress line. Whatever the player picks is a `choice`, however the page decorates it (`■瞳：通学路`, `【喫茶店】⇒店`, `■1日目午前│…│恭香`, `選択肢「…」` → the quoted text). `heading` is only for a line that says nothing but where the player is in time or in the story. Site chrome (`★拡大リンク★`, `▼クリックで⇒参考画像表示▼`) is skipped, and the coverage gate skips it too.
- **Long pages are extracted in parts.** `extract.SplitPage` cuts a page over `PartRunes` (5,000) after an END line, falling back to a route start or a heading, with a hard cut at 1.5×. Each later part is told the characters, sections, entries, saves and endings the earlier parts defined. `extract.Merge` joins the parts: it matches characters by name or alias, sections by title, entries and saves by label, and prefixes the new keys with `p{k}_`. It resolves a part's key with or without that prefix, because deepseek defined `p2_s7` and then filed segments under `s7`.
- **The repair step** turns a heading that repeats at least three times and is not a time line (`■リーゼ`) into a choice. It also drops a step left with no text.
- **Headings** also cover `3回目`, `フェイズ2`, `期限まで：5日`, `10/23` and `4月5日（月）`.
- **A worse run never replaces a stored one.** `storeExtraction` keeps the stored row unless the new one is not an error and ranks at least as high (`ok` > `review` > `no_chart` > `rejected`, then coverage), or the page itself changed. Before this, a timed-out call overwrote a v3 chart with an error row. `regate` still rewrites in place. Translation rows likewise keep a good row over a failed one.
- **Translation reuses strings.** `translate` sends only the strings that the entry's previous translation does not already hold (`--redo` sends all of them). A mixed row's model is `prev+model`.
- `--reasoning-effort` passes `reasoning_effort` to the provider.

The runs used Cloudflare Workers AI, through its OpenAI-compatible endpoint, instead of the cursor shim, whose quota ran out: two passes of `deepseek-v4.1-flash` over 803 charts, then `deepseek-v4-pro` on 168 charts that were still not ok. `glm-5.3` is unusable under a `json_schema` response format, because it returns empty output or whitespace. Best settled charts went from 5,111 ok / 280 review / 160 rejected to 5,389 ok / 124 review / 11 rejected (646 pages have no chart). **No schema change.**

## Cover list is not the portrait (spec 2.81.1, 2026-11-01)

A downstream site rendered `covers[0]` as the work's portrait and got Bangumi's censored art of adult games, while the NextMoe sites showed a clear VNDB cover. `covers[]` and `/v2/catalog/works/{id}/covers` list every row in gallery order (editor media order, then `sort_order`), unranked, with every sexual grade whatever `nsfw` says; the election lives only in `cover`. And the VNDB-over-Bangumi swap runs only for `nsfw=true` on a work whose `content_limit` is `nsfw`. Locally, among r18 works that hold both a VNDB and a Bangumi cover, `sort_order` puts a Bangumi row first on 2,088 and a VNDB row first on 711.

The `covers` and `cover` descriptions and the covers sub-resource description now say so, and the best-practices guide has a covers section. Description-only, so **spec 2.81.1**. **No schema change.**

## Rankings (spec 2.82.0, 2026-11-01)

`GET /v2/catalog/rankings` ranks works by their ratings across every source (a consensus) or by one source, with every filter of the works search lane plus `year=`, `circulation=`, `platform=`, `playtime_min/max=`, `min_votes=`/`max_votes=`, `score_min/max=` and `min_sources=`. The contract is in 01 §11; this records what the data decided.

- **The cross-source score reverses ruling 58's "no combined score".** Native scores stay untouched (`per_source[].score`); the consensus is a separate, versioned derivation (`model.version`).
- **Prior strength comes from moments, not from a Dirichlet.** The first fit was a Dirichlet-multinomial MLE over each source's histogram. It put the prior at 11–28 votes, and a backtest that thins well-voted works to 1–60 random votes ranked worse with it than with the existing `C = 10`. The Dirichlet treats score buckets as unordered, so it underestimates how much works differ in their mean. The normal–normal method-of-moments estimate (`Within/τ²`) lands at 1.5–8.5. That is within one grid step of the best C for every source in the same backtest (vndb best 4 / estimated 3.6, bangumi 2 / 1.5, dlsite 8–16 / 8.5, erogamescape 4–8 / 2.0, howlongtobeat 2–4 / 1.6).
- **The prior mean depends on the vote count.** Mean score rises with log(votes) in every source (erogamescape: 57.0 under 3 votes, 80.0 over 1,000). A flat prior shrinks a three-vote work toward a mean it does not belong to, so the prior mean is a linear spline in log1p(votes) with knots at 3/10/30/100/300/1000/3000 votes, each kept only where at least 50 works lie on either side.
- **The interval uses the pooled vote spread.** With the work's own spread, the Rance 35th Anniversary Box (12 near-unanimous 9.9s on Bangumi, a single source) ranked #13 by lower bound. With the pooled spread it falls out of the top 25.
- **σ² floor 0.1.** EM drove erogamescape's residual variance to zero, a Heywood case. The consensus then became erogamescape alone, and held-out nextmoe and howlongtobeat were predicted worse than by a plain average of percentiles. The held-out agreement backtest (Spearman of a held-out source's percentile against the others) was swept over floors {0.001, 0.05, 0.1, 0.2}. 0.1 is the only floor where the consensus beats the plain average on all six sources: vndb .660 / .639, bangumi .664 / .616, dlsite .592 / .565, erogamescape .714 / .691, nextmoe .619 / .592, howlongtobeat .639 / .627.
- **The normal-score map is clamped at ±4σ for the point only.** Clamping the interval too set a top-tail work's measurement variance to zero, which is how the single-source box reached the top 25.
- **Divergence counts a source only at 4·prior_votes.** At prior_votes, nextmoe's three-vote ratings produced the "most divisive" works in the catalog.
- **Display is a deviation score**, `50 + 10θ`. Percentiles saturate at 99.9x across the whole top of the list, so they are kept only as a second field.
- **Visual novels only by default (`scope=vn`).** The galgame medium also holds every game the erogamescape, Bangumi and HowLongToBeat imports brought in. The first full ranking had SEKIRO at #5, Outer Wilds at #7 and Persona 5 at #16, and 44 of its top 300 were console or PC games. erogamescape's `erogame` flag cannot separate them, since it only marks adult content and marks Red Dead Redemption 2. The rule asks for a source that only lists visual novels or adult games: VNDB, DLsite, a site claim, a Bangumi listing tagged Galgame/VN/乙女, ADV/AVG together with an age tag, or a galgame-type user tag with at least 3 votes, or an adult rating with no Steam or HowLongToBeat listing. Bangumi's ADV/AVG alone let Outer Wilds, The Last of Us and Pentiment back in. The rule marks 3,083 of 71,433 rated works. Leaks remain: Fire Emblem: Three Houses is tagged Galgame on Bangumi, and Persona 3 Reload and the Trails in the Sky line carry DLsite listings. DLsite doujin RPGs (BLACK SOULS II) stay in, as DLsite's own ranking expects.
- **A full reindex fits the model first.** It fits in about 4 s over 125k rating rows. The works reindex on a copy of the catalog took about 60 s at batch 1,000; the dev OpenSearch (512 MB heap) tripped its parent circuit breaker at batch 5,000, already at 480 MB real usage before the request.

Defaults and scale: `metric=lower` for `order=desc` and `metric=upper` for `order=asc`. On a copy of the catalog the default query answers in about 20 ms, and a scripted `sources=` subset in 60–140 ms. **Spec 2.82.0**, additive. **Migration:** `go run ./cmd/migrate catalog` creates `catalog_rating_model` (empty); the next `reindex-catalog` fits the first model and fills the new index fields.

## Duplicate-work gaps: adult Bangumi games, cross-grain store ids, held same verdicts (2026-11-01)

Three user reports, three holes:

- **"Hentai Girl Karen" was missing** (bgm 280923). The Bangumi gate minted only subjects carrying P (PC + VN/乙女, or ADV/AVG + age tag), T (Galgame tags) or X (title in EG/DLsite/VNDB); a PC adult puzzle game carries none. A fourth signal, **A**, admits a subject Bangumi marks `nsfw` or tags `R18`, unless its platforms are console/mobile only. The same expression now sets the minted work's rating, so an `R18`-tagged subject with `nsfw=false` is minted R18 too. Measured on the 10-30 copy: 4,563 subjects carry A, 2,683 would mint live and 1,953 collide with an existing title (minted quarantined for the judge). The weekly `to_create=150` ceiling stays; the backlog is a one-off unlimited `expand-bgm-type4-gated --apply`.
- **6253 / 217311 never became a candidate.** VNDB lists dmm `hobc_0507` on 6253's release; EG anchors it on 217311 itself. The census paired work-level refs only. A third `refpairs` branch now pairs a release-level exact ref with another work's work-level exact/probable ref (anchor-conflicting pairs excluded). Such a pair lands in the new manual bucket `release-ref`, never `auto`: the 694 production pairs mix true duplicates with DLC sets, packs and bundles that share the base game's store id.
- **273420 was published as a twin of 61790.** Minted quarantined on a title collision, judged same at 0.95, then deferred for want of a corroborator; deferral releases quarantine. Two changes:
  - **Dated corroborators** (same verdict only): a source title (not machine) official on at least one side that exactly these two works hold, or a dmm/Steam id one work holds on a release and the other on the work with exactly two holders — each only when both works have a release date (month known) or Bangumi date within 62 days. Neither fact alone: ラブレッスン (1999) and Lessons in Love (2022) share an exclusive machine title, and a DLC set shares its base game's store id.
  - **`held_same_uncorroborated`**: a same verdict nothing corroborates moves the candidate to `needs_manual` (from pending or deferred) instead of deferring it, which keeps a quarantined side quarantined. The stamp is re-planned nightly, so a later corroborator still accepts it. `unsure` keeps `kept_apart_uncorroborated`.

No spec change, no migration.

## Org anchors: co-works alone no longer make a company, and the 2026-11-04 audit (2026-11-04)

A user saw ぱんみみそふと credited as publisher of ディメンション凸ラバース！！. The label held VNDB p18414, which is **Can/need**, a zh fan group, together with Can/need's ten zh releases, its intro and its website. `reconcile-org-labels` had anchored it on 2026-07-23 by `rule:vndb-org-coworks`: two shared works and no name evidence at all. A translator, localiser or overseas publisher shares every work it ships with the original developer, so the same rule had pinned Numskull Games on スパイク・チュンソフト, Ghostlight on アイディアファクトリー, Cherry Kiss Games on Norn/Miel/Cybele and Nyu Media on 773.

- **The rule.** `grade()` now anchors on shared works only when the label also carries the org's name, exactly or after the 株式会社/punctuation loose fold. Shared works with no name are `skip_ungradeable`. The new rule loses renamed companies whose names share nothing; those now stay unanchored instead of being anchored wrongly.
- **The audit covered every one of the 36k label anchors** (VNDB 25.7k, ErogameScape 6.8k, Bangumi 3.3k, DLsite maker 20.8k). A deterministic pass passed an anchor whose names or official links agree with the label's own name or with an independently established anchor. Two kinds of anchor went to an LLM review: those that failed the pass, and every name-only/name-loose/graph-name anchor, as a homonym check. That was 2,334 labels, judged by GLM 5.3, with DeepSeek V4 Pro on the 124 labels GLM's content filter refused. Low-confidence and unsure items were read by hand. One trap: two co-work anchors that are the **same wrong company** corroborate each other. STUDIO ANGEL carried 全流通 from both VNDB and ErogameScape, plus the alias ゼンリュウツウ, so the strict pass lets a co-work anchor be confirmed only by the label's display name or a non-co-work anchor.
- **The outcome:** 310 anchors detached and 242 probable anchors promoted to exact (for example スパイク・チュンソフト's own p2807, which had been pushed to `link_kind 2` because the localiser held the exact slot).
- **`repair-org-anchors`** applies such a decision file. A detach deletes the anchor and records a `catalog_match_rejection`, so reconcile never re-pairs it. It then rehomes the entry, in this order: an explicit target, `target_ref` (the label an earlier decision gave another anchor of the same company), the one label that already holds the entry as probable, one unanchored label of that name, or a minted label (VNDB co/ng, ErogameScape, DLsite; Bangumi and VNDB individuals never mint). Last, it moves exactly what came through the entry:
  - VNDB: release and work rows whose release VNDB credits to that producer, unless another exact VNDB anchor of the label also produced it.
  - ErogameScape and DLsite: work rows reached through the brand's games or the maker's worknos, minus those another anchor of the same source reaches.
  - Bangumi: company credits.
  - Every source: intros and aliases of that source, aliases spelling the detached company's name whatever wrote them, links whose `matched_by` names that source, and a logo whose provenance names it.
- **Duplicate labels surfaced.** Eleven rehomes found two labels of the target's name. Most of these pairs are a Bangumi-imported publisher label with no works next to the VNDB/DLsite label of the same company (Cherry Kiss Games, Banpresto, Factor, Dogenzaka Lab). These were pinned by hand; merging the duplicates is a separate label-dedup pass.

No schema change, no migration.

### The label-dedup pass, and homonyms rehomed by name (2026-11-05)

- **Candidates.** Labels sharing a normalized name or latin, a name equal to another's alias, or an official site / twitter: 5,423 pairs. Pairs whose two sides hold different exact VNDB or ErogameScape ids were left out (1,910): those sources keep a brand apart from its parent company, imprint or team (アイル and its チーム labels, ザウス【本醸造】, HARD and Hard Co.), and their granularity is the one the catalog follows. That left 3,513 pairs in 2,385 groups, each judged as a partition by GLM 5.3 (Workers AI GLM 5.2 where GLM's filter refused) and independently by Workers AI DeepSeek V4 Flash. Identical partitions at ≥ 0.8 were accepted. The 168 disagreeing or low-confidence groups were read by hand, as were the 88 agreed merges with no shared work, link or title between their members.
- **What was not merged.** Differently named circles that share one twitter/ci-en (one creator running several brands), storefront variants (`(乙女)`, `(マニア向け)`, `【女性向け】`), and joint DLsite storefronts (`Norn/Miel/Cybele`, `Riddle Soft/Cronus`). A rename merges when VNDB carries both names on one producer (5pb. into MAGES., Degica into Komodo).
- **The result:** 1,992 merge groups, 2,186 merges, filed under the note `rule:label-dedup-20261105` through `catalog-dedup-batch -worklist`. A merge demotes the loser's conflicting DLsite/Bangumi exact to probable; for audited groups those are promoted back with `repair-org-anchors`, because `dlsite-maker-import` and `bangumi-person-import` mint a new label for an entry no label holds exactly. A merge also leaves `catalog_match_rejection` on the retired id, which reconcile reads by id, so the loser's rejections are copied onto the survivor.
- **Homonyms rehomed by name went wrong.** Ten detaches judged homonym were rehomed by the same-name step; eight landed on the wrong company again, mostly a duplicate of the label they left (ALIBI 2008 onto the 2014 circle アリバイ, the band NAZCA onto Nasska, the duo ゆず onto ももや本舗). A decision now takes `"mint": true`, which skips the probable-holder and name steps; those eight were redone with it. Sixteen rejections from the anchor audit sat between two labels this pass wanted to merge; where the merge has evidence (a shared series, a VNDB alias, the same official site) the rejection was deleted, otherwise the merge was rejected.

No schema change, no migration.

## Rating short reviews are Markdown, cooked by the catalog (spec 2.83.0, 2026-11-05)

The owner ruled that a rating's `short_summary` is Markdown and that the catalog renders it, so forum, moyu and letmoe all show the same thing. The forum had briefly parsed the field itself (kungal #360, reverted) while this contract still said plain text.

- **Source.** `short_summary` stays the stored text, ≤2000 runes, in the dialect @kungal/editor writes. Every newline is a hard line break, so legacy plain-text reviews keep their lines. No stored text is rewritten. Moderation (the trust check and scan) still reads the source.
- **Cooked fields.** UserRating gains read-only fields, on every representation (`/v2/ratings`, `/v2/ratings/{id}`, `/v2/ratings/changes`, `/v2/me/ratings`, `/v2/me/works`, `WorkRecord.rating`) and in the `fields=` whitelist:
  - `short_summary_html`: sanitized HTML.
  - `short_summary_text`: plain text with every spoiler shown as `███`, line breaks kept.
  - `short_summary_has_spoiler`.

  `markdown.CookShort` cooks them on every write. It renders paragraphs, breaks, emphasis, strikethrough, code, http(s) links (`rel="nofollow ugc"`), lists, blockquotes and spoilers (`class="kun-spoiler kun-spoiler-hidden"`). Raw HTML, images (as their alt text), headings, tables, thematic breaks and math stay text. The output then passes a bluemonday allowlist.
- **Indented code blocks are off.** In the local catalog copy, 18 of the 3,935 non-empty reviews indent paragraphs CJK-style with spaces, and they came out as `<pre>`. The dialect therefore has no indented code. A goldmark paragraph does not accept a four-space-indented line once the code block parser is gone, and such lines vanished from the output; the paragraph parser is wrapped to take them. Over that corpus no review loses text, and the HTML is 1.03× the source. GFM still turns `(*^_^*)` and `已~经~` into emphasis and strikethrough. Quotes and lists nest at most 16 deep; deeper ones are unwrapped, spoiler blocks never are. `x/net/html` refuses more than 512 open elements, and a review of 600 `>` had cooked to an empty `short_summary_text`. That cap also bounds the output: `short_summary_html` ≤ 24,000 and `short_summary_text` ≤ 4,000 characters, the `maxLength` the spec declares; the densest real input, back-to-back `||a||`, reaches about 9× its source.
- **Shared spoiler syntax.** The spoiler extension moved from `community/sanitize` to `internal/platform/markdown`, so community excerpts and ratings parse spoilers alike. Community still emits no HTML from it.
- **Merge undo.** A folded rating re-inserted from `catalog_merge_movement` skips the cooked columns and is cooked again afterwards. A snapshot taken before the columns existed holds no keys for them, and `jsonb_populate_record` turned that into NULL in a NOT NULL column.

**Spec 2.83.0**, additive. **Migration, in two steps:**
1. `go run ./cmd/migrate catalog` (the `migrate-catalog` deploy job) adds `short_summary_html`, `short_summary_text`, `short_summary_has_spoiler` and `short_summary_cooker` to `catalog_user_work_rating`, all with constant defaults. It then cooks every row whose `short_summary_cooker` is not `markdown.ShortVersion`. It moves neither `updated_at` nor `changed_at`, so no mirror re-pulls anything yet.
2. **By hand, only after forum, moyu and letmoe have deployed readers for the new fields:** `recook-rating-summaries -dsn <catalog DSN> -apply -bump` (in `infra-tools`; dry run without `-apply`). It first re-cooks every row, which repairs any review written by the old image while the deploy rolled. It then stamps `changed_at = clock_timestamp()` on every rating with a summary, 200 per batch with a 1 s pause, each batch committing well inside the feed's 5 s settle. `updated_at` stays the author's. Run it off-peak. The order matters because a mirror only re-pulls a row whose `changed_at` passes its cursor: a bump that a site reads before it can decode the new fields is consumed, and that site's legacy reviews stay empty for good. A later `ShortVersion` bump repeats the same two steps.

## Getchu SKUs join their edition instead of founding a second row (2026-11-05)

A letmoe user saw 君色パトラIF (VNDB v58614) in the 2026-11 new-release calendar after its delay to 2027-01-28. VNDB and ErogameScape had moved all three platform releases. Getchu still listed its three 完全生産限定版 SKUs on 2026-11-26, and still did after the 10-27 recrawl. `reconcile-getchu` had matched those SKUs to the work by title and date, then founded a separate physical release for each one. A work's date is the earliest of its full releases, so one edition held two dates, each following its own source, and the stale earlier one won. `import-getchu-refs` could not repair it: when a VNDB release later lists the Getchu page, the insert hits the one-exact-row-per-Getchu-id index and is counted as `conflict`.

- **Placement.** Before founding a row, an item that matched a work now looks for the release already standing for its edition, in this order:
  1. a VNDB release whose extlinks name the Getchu id;
  2. a VNDB release whose gtin is the item's JAN;
  3. a release on the same day whose platform and format fit. Platform comes from the title suffix and メディア: `PlayStation 5版`, `Nintendo Switch2版`, `[PS2ソフト]`, `DVD PlayersGame`, and PC when none of these. A row's platforms are the union of its column, `extra.platforms` and `src_vndb.releases_platforms`, because the column holds only the first platform and was never refreshed after import: r140215 had none while VNDB said `win`. Format is digital vs physical, from the kind, or for VNDB rows from `ダウンロード`/`DL`/`パッケージ`/`初回`/`限定` in the title. A known mismatch on either axis excludes the row, and an exact fit beats an unknown one.

  A row this lane founded never counts as a counterpart. Such a row is physical or digital and carries only Getchu refs; the lane never writes kind 0. The first prod pass joined 74 SKUs to `eg-work-import`'s ref-less kind-0 rows, and with refs alone as the test those rows then read as Getchu-founded, so later SKUs could not join them (#516). When several rows fit (初回限定版 and 通常版 on one day), the title with the highest character-bigram similarity wins, and the lowest id breaks a remaining tie. Every candidate shares the day, so the choice decides only which sibling edition carries the link, never the date. A console SKU whose platform no row has (a PS5 package beside a win-only VNDB work) still founds its own row, because that edition is missing upstream.
- **Folding.** Every run also re-examines the Getchu-only physical rows it founded earlier, with the same placement. A row is folded only while it is bare: no other source's ref, no credit, label, walkthrough, `extra` or `field_provenance`, and no unexecuted split request naming it (`TestParallelCheckCoversEveryReleaseReference` pins the foreign-key list). Its Getchu ref moves to the counterpart, keeping its `matched_by`. The row is soft-deleted with a `Deleted` revision (`getchu edition folded into release N`), and the work is touched. Afterwards the release-date sync reads the joined row VNDB-first, and Getchu only dates it when VNDB has no date.
- **Measured on the local catalog copy (2026-10-24):** 2,132 of 2,431 parallel rows fold: 1,319 by JAN, 112 by VNDB extlink and 701 by same day (107 settled by title, 14 by lowest id). 299 rows stay. In simulation, no work's computed date changes. The fold removes rows that would drift, not dates in use today. 君色パトラIF is not among the folds: its VNDB releases carry no gtin or Getchu extlink, and the dates no longer agree. It and the three older works whose earliest date came from such a row are corrected by hand as a one-off data repair.
- **Cron.** `reconcile-getchu` prints `edition_anchored folds rows_retired parallel_kept tie_title tie_lowest`. source-import refuses a pass planning more than 300 folds, and reconcile-watch counts folds in the getchu backlog.

No schema change, no migration.

## Works listings carry the SFW portrait beside the elected one (spec 2.84.0, 2026-11-06)

The forum's topic entity cards blur an adult work's cover for a reader who chose blur, or when the topic author asked for blurred entity covers. It read the works list with `nsfw=true`, which it must: with `nsfw=false` r18 works drop out of the population. Under `nsfw=true` an nsfw-shelf work's `cover` is the explicit election, so the forum CSS-blurred the real explicit art. What the owner wants is the cover the catalog itself elects for SFW readers. The list could not supply it: its `covers` token carries only the two elected slots, and the censored stand-in sits in the per-work gallery, an N+1 that would also make the forum rebuild the election.

- **`cover_sfw`** (Work, `CoverSlot`): present on the works listings (works list and search, rankings, calendar) when `include=covers`. It is the portrait `pickCoverSlots` returns with sexual art disallowed, whatever `nsfw` says, so the ladder is the one an SFW reader gets: an editor's pin, strict top votes, then the official art ladder; real safe or suggestive art first, the `censored` stand-in (origin `censored`) when the work has none.
- **Duplicate, not null.** When the reader's own election already excluded sexual art (`nsfw=false`, or a work whose content_limit is sfw), `cover_sfw` is the same slot as `cover` and is still emitted. The election runs a second time only for works whose `cover` was elected with sexual art allowed.
- **Absent means none.** The field is omitted when that election finds no portrait, so under `include=covers` its absence means the work has no SFW portrait. It is never on work detail, which carries the full gallery.
- **Series.** `GET /v2/catalog/series/{id}` carries no member works. Members are read through `GET /v2/catalog/works?series_id=`, a works listing, so they get the field there.

Spec 2.84.0, additive. No schema change, no migration.

## Work identity: one key projection, short titles, claims merge, every mint screened (spec 2.85.0, 2026-11-06)

A user reported 54607 and 224163 as one game, 黄莓C. Bangumi 589607 had minted 224163 live on 07-22 beside 54607. Forum published a page on the twin while its page for 54607 stayed an unpublished draft. On 11-05 the judge said `same` at 0.9 and the apply step parked the pair as `kept_apart_both_claimed`. Each of the three steps failed for a structural reason, not a missing rule.

- **The title was invisible.** `黄莓C` folds to three runes with a Latin one. Every detector and mint guard read `WorkDupeCorpusSQL`, which only kept norms of ≥4 runes or exactly three Han characters. Official titles and `display_name` now enter the corpus at ≥2 runes; aliases keep the old rule. The corpus carries a `long` flag. A pair whose shared names are all short goes to the judge (`short-title`) unless it also shares an identity key. On the 2026-10-24 copy that adds 214 pairs, mostly generic names (告白 ×6, 約束 ×5).
- **The id was read in pieces.** The census paired work-level refs, and from #509 release-to-work refs, in separate branches with separate case rules. `service.WorkIdentityKeysSQL` is now the one projection: refs on the work and on its live releases, exact or probable, lower-cased. VNDB release ids are left out. The census and the mint screen both read it.
- **Which ids prove what.** `service.WorkRegistrySourceIDs` (VNDB, Bangumi, ErogameScape, AniList, MAL, curated) name the game itself, so sharing one is identity. Store ids (DLsite, Steam, DMM, Getchu, HowLongToBeat) name a SKU. On 2026-11-06, 466 live pairs shared one DMM or Steam id between EG's work-level ref and VNDB's release-level ref. The sample was fan discs, append discs, packs and free cuts beside their parent game. A shared store id therefore merges only together with a shared official title; alone it goes to the judge (`shared-key`). Two pairs the old rules auto-merged on a shared Steam id alone now go to the judge: あめちゃん わくわくデートゲーム ⇔ てんしのたからばこ (a mini-game collection) and アイリス・オデッセイ ⇔ アイリス・オデッセイ パンドラの少女.
- **Which conflicts veto.** `model.WorkIdentityVetoSourceIDs` (VNDB, AniList, MAL) replaces the exempt-list reading for works in the census, `seed-keys`, `approve` and the judge's apply step. A conflict under them is `veto-conflict`. A conflict under any other source no longer rejects a pair. It still keeps a title-only pair from merging without the judge (`anchor-conflict`), because same-titled distinct games such as 銀河英雄伝説 differ only there. A shared registry id, or a shared store id with the official title, merges across it. Before this change, 25 workpair candidates had been rejected solely on a DMM or Steam id disagreement, four of them judged same.
- **Claims.** `both-kungal`, `bridged`, `kept_apart_both_claimed` and `frozen_both_claimed` are gone. The survivor is the stronger claim by `model.ClaimWeight` (live > pending > draft > declined/none), then more exact anchors, then the lower id. `ErrWeakerSurvivorClaim` refuses the other direction everywhere a merge is filed, approved or executed, and the preview shows the `weaker_survivor_claim` blocker. A moving claim now carries `claim_state` and `owner_user_id`; before, a draft claim became live when it moved. Rows already stamped `kept_apart_both_claimed` are re-planned by the next apply.
- **The judge's names need a sure verdict.** Lifting the both-claimed freeze exposed claimed works to the apply step's corroborators. A dry run on prod was about to merge Doll House (VNDB v29286, 2020) into Dollhouse (Bangumi, 2026) on an unsure verdict at confidence 0.2, because the two were the sole holders of the folded name. The Censor (VNDB, 2015) and The Censor (Bangumi + Steam, 2025) would have gone the same way. VenusBlood -HYPNO- would have merged into the VenusBlood collection, because its Bangumi subject declares the original's DLsite VJ003627. A registry record held exclusively by the two works (VNDB, Bangumi, ErogameScape) still decides any verdict but different. Every other corroborator now needs a same verdict at `--min-confidence` and release years that agree: a shared store record, the folded, loose or stripped name, the dated title, the dated cross-grain store id. A same verdict below that bar is held for a person, and an unsure one is kept apart. The Bangumi-declares-DLsite corroborator is gone: its measured precision was 9,384 of 10,175 (92%). `seed-keys` still files the pairs it finds.
- **Every mint is screened.** `service.ScreenMintedWorks` runs at the end of vndb-works, bgm-type4-gated, eg-dlsite, dlsite-games, eg-works and getchu mints. A new work that shares an official name or an identity key with a live work of its medium is quarantined, and the pair filed pending, at most three per work. A VNDB veto or a `catalog_match_rejection` for one of the mint's records is no hit. bgm-type4-gated also passes the Steam appids its infobox states, because the store lane writes those refs only later. The Bangumi cross-media import is not screened: those media have no pair lane, and same-named novels and manga would sit in quarantine with nothing to release them.
- **Measured on the 2026-10-24 local copy.** Auto pairs went from 7 to 36. All 29 new ones were read: short CJK titles with a shared Steam/DMM id (黄莓C, 雪华, 荷莱, 花母, 井底, 浊令, 白线, 盗作, 辱島 …), Android ports and DLC bundles of the same game sharing a Bangumi subject, and two claimed twins. Of the 77 pairs the store-ref lanes had flagged `already anchors work …`, the old census missed 26. The new one misses one, 極限脱出 1 ⇔ 2, which is a VNDB veto.

Spec 2.85.0: the merge-preview blocker vocabulary gains `weaker_survivor_claim`. No schema change, no migration.

### Accepts still cooling are planned again (2026-11-07)

The tightened judge rules only reached verdicts applied after the deploy. The approve step had already approved 1,200 work-pair merges from 11-05 and 11-06, and 82 more were open. `execute` checks only the survivor claim, so all of them would have merged once their 48 h ran out. The work-pair apply step now starts with a recheck pass. It plans every verdict stamped `accept` whose proposal is still open or approved under the rules this build ships, and takes one of three actions:

- **Still accepted, same direction:** left alone (`recheck_kept`).
- **Accepted, but the current rules pick the other survivor:** the proposal is rejected, the candidate goes back to pending, and the same run files the merge again (`accept_redirected_on_recheck`).
- **Not accepted:** the proposal is rejected, the candidate goes to needs_manual and its quarantined side stays quarantined (`withdrawn_on_recheck`, a terminal stamp). The kept-apart stamps would have released and published it. A verdict good enough to merge once is a person's call.

Each withdrawal is one transaction (`AdminQueueService.WithdrawWorkAccept`): the proposal, the candidate and the verdict stamp. On prod, 2026-11-07, the pass kept 349 of the 1,282 and withdrew 933 (468 same with no corroborator, 465 unsure). None needed redirecting.

`work-dedup -mode decide -decisions <tsv> -note <tag>` applies a reviewed decision file (`a_id, b_id, merge|reject|defer, source_id, target_id, evidence`) through `DecideCandidate`, the same path a person takes in the admin queue. A merge files an open proposal under the note, which `-mode approve -note <tag>` and `-mode execute -note <tag>` then carry. A reject records the rejection and releases quarantine. A candidate that is no longer pending, deferred or needs_manual is skipped.

## Folder lists: order, notes, follows, a directory, reports (spec 2.86.0, 2026-11-07)

Folders become curated lists that other people can find, follow, comment on and report, instead of a new list system next to them. Positions, notes and follows hang off the same `catalog_user_folder` / `catalog_user_folder_item` rows. Merges, undo, deletion and account purge therefore already reach them. Items key on catalog work ids only, never on a source id.

- **Order.** `catalog_user_folder_item.position` (bigint). New works go to the end at the folder's highest position + 1024. `PATCH /v2/me/folders/{id}/items/{work_id}` takes `after_work_id` or `before_work_id` (not both) and moves the item to the midpoint of its new neighbours. When no gap is left, the whole folder is renumbered onto the 1024 grid. The renumber moves `updated_at` on every row it repositions, because a synced client that held old and new values side by side would misorder the folder. Positions stay positive: `0` is the column default, which the migration reads as "never placed". The move locks the folder row (`FOR UPDATE`), and so does `PutItem`, so two concurrent appends cannot take the same slot. `GET …/items?sort=position` lists by `(position, work_id)` with a `position|work_id` cursor. `sort=updated` stays the default and the sync lane, and a cursor belongs to the sort it was issued for.
- **Notes.** `note` (≤500 characters after trimming, `''` = none) on the same PATCH. A note change moves the item's `updated_at` and the folder's. An unchanged note writes nothing. When a merge folds two memberships of one folder, the survivor keeps its own note, or takes the folded row's note when it had none. Merge undo restores the survivor's original row: `catalog_user_folder_item` is now an `overwrites` collision table.
- **Follows.** `catalog_user_folder_follow (actor_uid, folder_id)` is unique, and `catalog_user_folder.follower_count` is denormalised. `PUT|GET|DELETE /v2/me/followed-folders/{folder_id}` and `GET /v2/me/followed-folders` (newest first, `folder_ids=` batch) work like followed-companies: a user token, no scope. Each item embeds the folder view. Only public folders can be followed, never the bearer's own (422), and at most 1000 per user. A follow on a folder that later goes private is kept, but it drops out of the follower's list and batch reads until the folder is public again. A follow does not move the folder's `updated_at`. Deleting a folder deletes its follows. Purging the follower deletes theirs and recounts the folders they followed.
- **Directory.** `GET /v2/folders` without `owner_uid` is the folder directory. Before this wave `owner_uid` was required. The directory lists public folders that are not the owner's default, have a non-blank name and hold at least 3 works (`model.FolderDirectoryMinItems`). On the 2026-11-07 local copy, 13,432 of 15,882 folders were public, but 11,719 of those were defaults and 10,640 had an empty name, both left over from the favourites import. Listing every public folder would have been mostly unnamed default shelves. About 1,130 folders qualified. Sorts are `followers_desc` (the directory default), `updated_desc`, `created_desc` and `id`, and `contains_work_id=` narrows the list. The owner lane (`owner_uid=`) is unchanged apart from taking the same sorts, and still lists every public folder.
- **Age rating.** Every folder view carries `content_rating`: the strictest rating among the live works it holds, `all_ages` when it holds none. It is computed per page with two `EXISTS` probes, not stored, because a work's rating changes under editing and a stored copy would drift. `nsfw=false` (or absent) leaves r18 folders out of the directory lane. This empties most of the directory: 12,575 of the 13,432 public folders hold an r18 work, and only one folder with five or more works holds none. That is the same rule the works lists apply, so a site that shows r18 works passes `nsfw=true` and reads `content_rating`. The owner lane ignores `nsfw`. Before this wave it had no filter, and adding one would have hidden most profiles' folders.
- **Content checks.** A changed name, description or note passes trust's word-list check for every caller, first-party sites included. No site screens folder text before sending it. A `deny` is 422 at `/name`, `/description` or `/note` and nothing is written; if the check is unreachable, the write goes through. While a folder is public, its text is scanned after every change under `(nextmoe, user_folder)`, with subject id = folder id and text `名称: …\n简介: …`. A changed note on a public folder is scanned under `(nextmoe, user_folder_note)`, subject id `<folder_id>:<work_id>`. Making a folder public scans its text and every non-empty note. Private folder text is never sent to the scan.
- **Reports.** `POST /v2/me/folder-reports {folder_id, reason, note?, work_id?}` files a trust report for any user token, no scope. It sits under `/v2/me` because `/v2/folders` takes `catalog:read` from user tokens, which no first-party site's token carries. `reason` is one of trust's global reasons. The subject is the folder, or with `work_id` that item's note (422 when it has none). The current text travels as the snapshot, and the folder's owner as the author. Neither kind has a trust callback, the same as `user_rating`: a moderator acts through `PATCH /v2/moderation/folders/{id}` (blank the name, which also takes the folder out of the directory, or force it private), `DELETE /v2/moderation/folders/{id}`, or the new `PATCH /v2/moderation/folders/{id}/items/{work_id} {note}`. The catalog calls trust with the forwarder client, which has no site binding. Trust's `/reports` therefore takes the same allowlist-gated `site` relay field `/scan` and `/check` already have. A 429 from trust is answered `RATE_LIMITED`; any other failure is 503.
- **Card previews and the note prefill.** Every folder view carries `recent_work_ids`: up to four live works, newest `created_at` first. Sites asked for it so a directory card can show a cover and titles without one `/items` call per folder; the ids from a whole page are hydrated in one works request, and the r18 gate is applied there. One batched `LATERAL … LIMIT 4` per page, served by `idx_catalog_user_folder_item_recent (folder_id, created_at, work_id)`. Without that index the 25 largest local folders took 93ms, because each folder's items were sorted in full. `GET /v2/me/folders/{id}/items/{work_id}` reads one membership of the bearer's own folder, so the add-to-folder dialog can prefill an existing note. It answers 404 for another account's folder and for a work that is not in it.
- **Directory speed.** The r18 probe carries `OFFSET 0` so the planner keeps it as a per-folder subplan. Pulled up into an anti join, the default directory query hash-joined all ~394k items against `catalog_work` (≈120ms locally). As a subplan it stops at the first r18 work, and ~97% of works are r18 (≈3ms).
- **Comments.** Folder comment walls live in community as `anchor_kind=5` (`catalog_folder`, `anchor_id` = folder id), shared across sites like the other catalog anchors. Community does not check that the folder exists or is public. A site opens a wall only on a folder `GET /v2/folders/{id}` answers, and stops rendering it when that turns 404.
- **Migration.** `go run ./cmd/migrate catalog` against `kun_catalog` (the `migrate-catalog` job) adds `follower_count`, `position` and `note` as NOT NULL with defaults, creates `idx_catalog_user_folder_item_order`, `idx_catalog_user_folder_item_recent` and the empty `catalog_user_folder_follow` table, and numbers every item that still holds position 0 after its folder's highest position, in `created_at` order. The numbering does not move `updated_at`, so no sync client re-pulls ~400k memberships. Rows written by the previous image during the rollout are numbered by the next run. `go run ./cmd/migrate trust` (`migrate-trust`) seeds `(nextmoe, user_folder)` and `(nextmoe, user_folder_note)`. `go run ./cmd/migrate community` (`migrate-community`) rebuilds `uq_community_thread_anchor_comments_global` with `anchor_kind IN (3, 4, 5)`. It drops the index only while the old predicate is live, so later runs are no-ops. All three are additive and run with the deploy.

- **Second wave, same release (cover, unlisted, copy, tags, search, follow updates, progress).**
  - *Cover.* `PATCH /v2/me/folders/{id} {cover_work_id}` picks a work the folder holds; `""` clears it. The pick is `catalog_user_folder_item.is_cover`, at most one per folder through the partial unique index `uq_catalog_user_folder_item_cover`. It is a flag on the membership rather than a work-id column on the folder, so removing the work clears it and a merge moves it with the item. Where a merge folds two memberships of one folder, the survivor takes the flag inside the statement that deletes the folded row (`WITH gone AS (DELETE … RETURNING)`): setting it first would trip the unique index while the folded row still held it. Views carry `cover_work_id`, null when nothing is picked.
  - *Unlisted.* `visibility` gains `unlisted` (2). `GET /v2/folders/{id}`, its items, follows, reports and copies treat it like public. The directory, the owner lane, `contains_work_id`, tags and search list only public. Text is scanned while a folder is public or unlisted, since a link spreads it. Adding an enum value to a response property is the one oasdiff warning of this wave; no row holds it until an owner picks it.
  - *Copy.* `POST /v2/me/folders/copies {folder_id, name?}` creates a private folder holding the source's live works in the source's order, with notes, tags and the cover pick. The description starts with `源自「<name>」`, then the source's description, cut to 500 characters. Users asked to decide for themselves whether to keep the credit, so the text is editable; the link a site renders and the "you already copied this" check read `copied_from_folder_id`, set at copy time and never changed. It keeps the id after the source is deleted or made private, so a site shows the link only when the source still reads. Copying a source twice is allowed; sites warn from the owner's own folders. Sources are public, unlisted or the bearer's own; the 200-folder cap applies.
  - *Tags.* `catalog_user_folder_tag (folder_id, tag, position)` holds up to 5 tags per folder, ≤ 16 characters each. They are trimmed, a leading `#` is dropped, and duplicates are dropped ignoring case. Tags pass the word-list check at `/tags` and travel in the scan text as `标签: …`. `GET /v2/folders?tag=` filters by exact match; `GET /v2/folders/tags` counts the tags that directory folders carry, under the directory's nsfw rule. A request array is held to the shared batch bound of 100 by `TestEveryRequestBodyArrayDeclaresTheBatchBound`; `tags` is a field, not a batch, and is listed there with its own bound of 5.
  - *Search.* `GET /v2/folders?q=` is a case-insensitive substring match on the name, the description and the tags (escaped, so `%` and `_` are literal). It is a filter that keeps the requested sort. The directory is ~1,100 folders, so this is a plain `ILIKE` and not an OpenSearch index.
  - *Follow updates.* `catalog_user_folder_follow.seen_at` is set at follow time. Each follow view carries `new_item_count`: the live works whose membership `created_at` is after `seen_at`, read through `idx_catalog_user_folder_item_recent` and capped at 100. `GET /v2/me/followed-folders/updates` is the red-dot count. `POST /v2/me/followed-folders/{folder_id}/seen {at?}` moves the mark forward only, never past now. These are folder followers. Community's following feed is keyed by the people a user follows, so a site that wants "X published a list" in that feed pushes it as its own activity.
  - *Progress.* `GET /v2/me/folders/progress?folder_ids=` (1–50, `folder:read`) answers, per readable folder, its live item count, how many of those works the bearer keeps in another folder of their own, and the count for each play state. Per-work badges stay on `GET /v2/me/works?work_ids=`.
  - *Migration.* `go run ./cmd/migrate catalog` adds `is_cover` (NOT NULL DEFAULT false) and `seen_at` (NOT NULL DEFAULT now(); the follow table ships in this release, so no row predates it). It also creates `uq_catalog_user_folder_item_cover` and the empty `catalog_user_folder_tag`. Unlisted is a new value of an existing column.

Spec 2.86.0, additive. The `folder` object gains `follower_count`, `content_rating`, `recent_work_ids`, `tags`, `cover_work_id` and `copied_from_folder_id`, and `visibility` gains `unlisted`; `folder_item` gains `position` and `note`, `folder_follow` gains `new_item_count` and `seen_at`. `GET /v2/me/folders/{id}/items/{work_id}`, `GET /v2/folders/tags`, `POST /v2/me/folders/copies`, `GET /v2/me/folders/progress`, `GET /v2/me/followed-folders/updates` and `POST /v2/me/followed-folders/{folder_id}/seen` are new, and `owner_uid` on `GET /v2/folders` becomes optional.

## Work counts on credit-name credits and character appearances (spec 2.88.0, 2026-11-16)

kungal's staff and character pages could only show "50+": neither list carried a total. `ReadService.NameWorks` and `CharacterWorks` already ran a `count(DISTINCT work_id)` on every call, and the public layer dropped it. Both now take an `EntityWorksGate` (`NSFW`, `DisplayLimits`, `WithTotal`). The gate is applied in SQL to the count and to the page alike, and the count runs only when `WithTotal` is set. The credit-name detail GET and the lookup lane no longer pay for a count they never returned.

- `GET /v2/catalog/credit-names/{id}/credits` and `GET /v2/catalog/characters/{id}/appearances` take `content_limit=` (the display axis, `displayLimitWhere`) and `include_total=true`. `total` is the number of distinct live works every page lists together under the request's `nsfw` and `content_limit`.
- The r18 gate (`nsfw=false`) moved from `briefFromRow`, which ran after the page was cut, into the same SQL. Pages were short and offsets counted hidden works; both now cover only visible works. `briefFromRow` still checks, which is now redundant on these two lanes.
- `nameWorkScope` joins `catalog_work w` instead of the `LiveWorkSQL` EXISTS, because `DisplayLimitNSFWSQL` reads `w.*`. The character union is wrapped and joined the same way.
- Cost, local copy 2026-11-16: the most prolific credit name (4,608 credit rows) counts in ≈7ms warm under `content_limit=sfw`, the same as the ungated count it replaces. The busiest character (61 works) takes ≈1.5ms. No counter table.

Spec 2.88.0, additive: two optional query parameters on two routes; `total` was already part of the shared list envelope.

## Claim writes reach the live index (2026-11-17)

A kungal user created 《時計仕掛けのレイライン -陽炎に彷徨う魔女-》 (work 278778) and could not find it in search. The live index (spec 2.73.0) listens to `editing.Registry.Observe`, but `ClaimLifecycleService` writes in its own transactions and never goes through the engine. So a work minted from a site (`SubmitWork`), a claim transition (`Act`: claim, submit, publish, withdraw, approve, decline, ban, unban) and a deleted draft (`DeleteDraft`) reached OpenSearch only through the daily reindex at 06:10 CST.

- `ClaimLifecycleService.ObserveWorkWrites` takes a callback. It runs after each of those three writes commits, and never runs for a refused one. `cmd/catalog` points it at `docsync.Syncer.Enqueue(work, …)`, so the work is rebuilt (or removed, for a deleted draft) within the syncer's one-second debounce, like an edit.
- `TestClaimWritesNotifyWorkObserver` holds the contract.

No spec change. **Zero migrations.**

## Edit history records what an edit replaced; editor uploads rank as pins (spec 2.89.0, 2026-11-17)

A reviewer read work 206751's history as an editor deleting its Fox House brand. The edit had only added Mango Party. Revision diffs and Undo took the "before" of an edit from the previous revision's snapshot, and that snapshot was a galgame-era revision: the 2026-07-30 rekey mapped the wiki's labels, covers, screenshots and links onto catalog keys whose loaders read the curated lane alone, while the rows they named live in other lanes (Fox House is a `source_id` NULL edge). Measured on production, the latest snapshot disagreed with the live curated lane for labels on ~10k works, covers on ~10k and screenshots on 7.2k. A second report, uploaded covers "replaced by VNDB", had two causes: the 2026-09 wiki-lineage cleanup deleted curated covers by source with no revision, taking 18 covers users had uploaded through the editor in August (12 works); and the 2026-10-28 rule put every upload behind official art.

- **Prior values.** `edit_revision.prior_values` (jsonb, nullable) holds each changed field's value as the engine loaded it just before the write, for merges and mirror revisions. `Engine.Diff` between adjacent revisions reads `prior_values -> snapshot` when present; `Undo` restores `prior_values`. Revisions without it keep the old behavior.
- **Restore narrowing.** `FieldSpec.Restore` drops from a value read back from history the items an importer now holds, which `Apply` would reject with a 422. `catalog.work.labels`, `.covers`, `.screenshots`, `.links` and `catalog.label.links` have it; Revert and Undo apply it.
- **Editor uploads.** `applyCovers` stamps every cover row it inserts under `field_provenance.image_hash`. A stamped curated cover is elected after an explicit pin and ahead of votes and official art, and `cover_art_all_explicit` grades it; unstamped curated rows (legacy wiki uploads) still yield to official art.
- **Machine writers.** `officialcovers` no longer re-sources a curated row that is byte-identical to official art. `archtest.TestMachineWritersOfCuratedLaneTablesAreReviewed` lists every raw UPDATE/DELETE that `cmd/` and `internal/jobs` issue against `catalog_work_cover`, `catalog_work_screenshot` and `catalog_work_label`, with why each keeps out of source 12.
- **Repair.** `cmd/repair-edit-history -mode prior | stamp-uploads | restore-covers` (dry-run unless `-apply`): fills `prior_values` on catalog-engine revisions (labels after a galgame-era revision start from `[]`, since no curated label row predates 2026-08-01; covers, screenshots and links drop upstream-held items); stamps curated covers created on or after 2026-08-01; restores the covers an engine revision added that no row holds, one revision per work.

Spec 2.89.0: the `cover` description. **Migration:** `go run ./cmd/migrate catalog` adds `edit_revision.prior_values` (nullable, no backfill in the migration; the repair command fills existing rows).

## Text safety through the gateway (2026-11-18)

From 2026-11-16 the text-safety nightly judged no intros. The intro lanes called `@cf/deepseek-ai/deepseek-v4.1-flash-1017` by model name, so the gateway sent no reasoning control. Every call spent the model's 8192-token `max_output` thinking and stopped with `finish_reason=length`. The client retried each identical request eight times, then failed the batch. `set -e` then skipped char-intros and the shelf reindex. The title lanes went around the gateway altogether, through a Cursor sidecar that the script started with its own copy of the Cursor key.

- **One path.** Every lane now calls a gateway scene with the cron access key: `catalog.text-safety.title` (grok, falling back to claude), `catalog.text-safety.review` (claude, with no fallback, since a review must not be the first judge again) and `catalog.text-safety.intro` (deepseek with `reasoning=off`, falling back to grok). The Cursor models reach the gateway through the new `cursor-llm` compose service, whose bearer token is the Cursor key sealed in the `cursor` provider. `docs/ai/llm-gateway.md` describes it.
- **Client.** A `length` stop is `ErrTruncated`: it is not retried, and `bisect` halves the batch as it does for a refusal. A single item that is still cut off stays pending (fail-closed); it is not recorded as refused. The gateway's `content_filtered` maps to `ErrBlocked`. Verdict rows record the model that served the call, which can be a fallback, instead of the requested scene.
- **Nightly.** A failed lane is logged and the run continues. The reindex follows `apply`'s output, and the run exits non-zero naming every failed lane. `scripts/prod-cron/text-safety-nightly/test.sh` checks this.
- **CI.** A push that changes only a compose file now redeploys its Dokploy project. #540 built no image and went live only after a manual dispatch.
- **Ops.** `cmd/llm-config import | set-key` applies a gateway config export and seals a provider key from the host, with no admin session.

No spec change. **Zero migrations.** The gateway rows are data in `kun_ai`, imported once with `llm-config`.

## Mint screens no longer spill the veto to disk (2026-11-18)

On 2026-11-15 the mint screens of two source-import lanes, bgm-type4-gated and dlsite-games, wrote temp files until the disk was full ("No space left on device", SQLSTATE 53100). One of them was screening a single work. `ScreenMintedWorks` checked the identity veto as `NOT EXISTS` over a self-joined CTE. The planner turned that into an anti join, whose inner side was every same-source pair of exact refs: 2,333,101,295 estimated rows, cost 92M.

- The candidate pairs are now grouped and materialized first. The vetoed pairs are inner joins from those pairs to each side's exact refs through the `(entity_type, entity_id, …)` primary key, and `NOT EXISTS` reads only that small set. On prod the same statement plans at cost 289k and runs in about 6 s.
- The results are unchanged. `TestScreenMintedWorks*` pass, including the veto case, and so do the importer, egworks and getchuattach mint tests.
- `temp_file_limit` 20GB is now set on the cluster with ALTER SYSTEM. The next runaway query fails on its own instead of filling the disk.

No spec change. **Zero migrations.**

## Playtime sources: which app reported it, and a delete across apps (spec 2.90.0, 2026-11-18)

A user had no way to remove their own playtime. GET `/v2/me/playtimes/{work_id}` answers the most minutes any app reported, and DELETE removes only the calling app's row. Most of a user's minutes come from developer-platform timers and the kungal App, so a forum delete removed nothing the user could see, and many timers have no delete at all. The forum asked for a per-app read and a delete the user owns.

- `GET /v2/me/playtimes/{work_id}/sources` lists one row per app, most minutes first: `client_id`, `app_name` (the oauth client's name, null once the client is gone), `minutes`, `last_played_at`, `updated_at`, and `self` for the calling app's row. Nothing recorded is an empty list, not a 404.
- `DELETE /v2/me/playtimes/{work_id}/sources/{client_id}` removes that app's row, whichever first-party app asks; 404 when it has no row. `DELETE /v2/me/playtimes/{work_id}/sources` removes every app's row and is idempotent.
- All three require a user token from a first-party site client: `requireFirstPartyUser`, site-bound and not third-party. The kungal App's public clients carry `catalog_site=kungal` and pass. A third-party app gets 403, because the list names the other apps the user runs.
- The cascade is the existing one. When no row is left on the work, its `pt:` daily play activity items are retracted, and the community push carries the removal. While other rows remain, the day items stay. The public median recomputes from the rows at the next playtime-aggregate run.

Spec 2.90.0: three operations, the `PlaytimeSource` schema. **Zero migrations.**

## Walkthroughs only on galgame works (2026-11-21)

75 imported walkthroughs sat on non-galgame works: 44 on ASMR, 18 on anime, 12 on novels, 1 on manga. No face showed them, because the walkthrough faces read the works-list population (`medium_id = galgame`), so 75 galgames lost a walkthrough instead of a wrong one leaking. The `match` stage had no medium filter. A crawled game page's `dlsite_id` is often its tie-in ASMR's code (ハピメア's page carries the voice drama's RJ281791), and the DLsite lane wins over the title lane. A short page title (姉☆孕みっくす) also matched only the anime adaptation, whose title it equals; the galgame's title carries a subtitle.

- `match` (and `saves`, which shares the matcher) now looks only at live galgame works in every lane, so such a page falls through to the next lane or stays unmatched. `apply` also skips a staged match whose work is not a live galgame (`skipped_not_galgame`), so a stale `wt_stage.match` cannot write one.
- The editor field `catalog.walkthrough.work_id` refuses a work of another medium (422), so a person cannot move a walkthrough to where no face shows it either.
- A store code that disagrees with a unique exact galgame title no longer wins. The code on a crawled page often belongs to a sibling product (the original of a sequel, remake or FD), and 61 walkthroughs sat on that sibling: 叛逆の堕聖女ビアンカ on CHAOS∞VERSE, 淫獣艦獄：RE on the original, 星空へ架かる橋 on 彼女のセイイキ. A code still decides when the title is ambiguous or absent, or agrees.
- If a person chose a walkthrough's `work_id` and the staged work is a different one, `apply` no longer applies the staged pins, because they were matched against the other work's roster.
- `--stage repair --plan <tsv>` reads a reviewed plan of `walkthrough_id`, current `work_id`, and target galgame work id or `hide`. It needs only `--dsn` and is dry unless `--apply`. A walkthrough that has moved since the plan, has any human-edited field, or names a target that is not a live galgame is skipped; a row already on a galgame may be re-pointed to another one, since the plan is reviewed. A re-pointed row gets its `work_id` stamped `curated`, which keeps a later `apply` from moving it back. Its `release_id` is cleared unless the release belongs to the new work. Its chart characters are re-pinned against the new roster, and links to characters off that roster are replaced: a pin wins, and a name-only character is created otherwise. Orphaned placeholders are then retired as in `apply`. `hide` sets `status = hidden` and stamps `status` curated.
- The reviewed plan holds the 75 off-galgame strays and the 61 sibling-code ones, each target a unique exact galgame title; the local dry run re-points all 136 with no skip (565 characters re-pinned, 71 name-only ones created). All 75 had a galgame counterpart. The 31 title-lane strays follow their `adaptation_of` edge; 134, 209 and 1074 had two candidates and were resolved by brand, the sibling page, or edge type. The 44 DLsite-lane strays use an exact galgame-only title match, except 1125 (title prefix + brand), 3829 (fanza) and the cases where the page's fanza id belonged to a sibling game (3639, 3869, 3870, 4284). In the local dry run, 343 of the 407 chart characters re-pin onto the galgame roster, 36 are already on it, and 28 get a new name-only character.

No contract change: the public faces already exclude these walkthroughs. **Zero migrations.**

## Walkthrough endings on two axes, and single-ending works (spec 2.91.0, 2026-11-23)

Editors asked for the ending type to be split. A heroine's bad end, a heroine's true end and a harem's bad end had no type of their own: `ending_type` mixed whose route an ending closes with how it turns out, and `heroine` stood for HE without saying so.

- A chart ending now carries `route_type` (`heroine`, `harem`, `common`), `outcome` (`happy`, `true`, `normal`, `bad`), `after`, and `other` with an optional `other_label` (at most 32 runes). `other` takes no route_type or outcome. A `heroine` route belongs to at most one character; a `harem` one to any number.
- `ending_type` stays on the face, now projected from the axes: `after`, then `other`, then a non-happy outcome, then a heroine or harem route, else `other`. Every chart stored before keeps serving the value it served.
- Stored charts are not rewritten. `walkthrough.ClassifyEndings` reads an ending that has only `ending_type` into the axes wherever a chart is read: the public detail, the edit snapshot, an incoming edit, the import and its unchanged-check. A route follows the pinned characters: none is common, one a heroine's, more a harem's. A `heroine` ending pinned to several characters reads as a harem; 20 such endings were live, 14 of them double-heroine endings. Walkthrough 1969 (夫の居ぬ間に…) pins the male partners too, and needs a hand edit to drop them.
- The import still asks the model for `ending_type`, and the edit chart still accepts it, so a stale editor tab saves.
- `catalog.work.single_ending` (`catalog_work.single_ending`, NOT NULL DEFAULT false) marks a game with one ending. Anyone may propose it, but it never automerges, not even for the owning site: a reviewer applies it. Work detail serves it as `single_ending`, so a site can say no walkthrough is needed where the walkthrough list is empty. The 无分支 tags are not read for it: 130 works tagged 无分支/选项无影响 carry a walkthrough with choices.

Spec 2.91.0: `WalkthroughEnding` gains `route_type`, `outcome`, `after`, `other`, `other_label`; `Work` gains `single_ending` on detail. **One additive migration:** `go run ./cmd/migrate catalog` adds `catalog_work.single_ending` (constant default, no rewrite); the `migrate-catalog` job runs it on deploy.

## Duplicate works and characters the detectors could not see (2026-11-26)

A user reported 458 / 212193 (妹ぱらだいす！ and its Android port) as one game, and characters on work 2452 listed twice: once in the cast, once under "other characters".

- **Upstream-declared work pairs.** `llmsuggest.LoadUpstreamIndex` reads two facts no identity key carried. A VNDB release attached to one work lists a store id (DLsite, DMM, Getchu, Steam, EGS) that exactly one other work holds; packs (a release of several VNs) declare nothing. And ErogameScape records one work's game as a transplant of the other's (`catalog_work_relation` alternative_version, source EG). `work-dedup -mode seed-keys` files both kinds as pending candidates (484 declared pairs on prod, 458/212193 among them). The apply gate accepts either on a same verdict at `--min-confidence` without agreeing years, since a port ships later by construction. The EG relation lane now anchors an EG id to the sole holder of its `eg-xlink-twin` when no work holds it exact: 212193's transplant object 14276 was a twin of 458.
- **Characters on a work through a voice credit alone.** The EG and Bangumi credit lanes minted a character for every cast row they had no anchor for, and the VNDB roster lane's same-name attach looked at the roster only and kept the space in 吉宮 舞冬. On 2026-11-26, 11,619 same-name cross-source twins sat on one work with one side only on a credit; 6,299 of them were VNDB roster rows beside Bangumi credit rows. Every credit and roster lane now attaches the source record to the one character already on the work (roster or credit) whose name or alias folds to the same key (`charname.Fold`: NFKC, lower case, no separators, itaiji) and that has no record of that source; an ambiguous name still mints. The VNDB attach also requires the target to hold no VNDB id yet and to be the only match.
- **`catalog-char-xsrc`.** Pairs now come from characters on a work through the roster or a credit. `-mode same-work` merges a credit-only character into the one roster character of the work answering to its folded name when no third character does and the two share no source (11,153 on prod; a 30-row sample was all one character). The nightly `packets` step writes those as `-samework` and `emit-all` folds them into the worklist; the judge sees the rest, and only the folded-equal ones among credit-only pairs (153,507 credit-only co-residences on prod are mostly two characters of one cast).

No schema change, no spec change.

## A character's voice is the name the game credits (spec 2.92.0, 2026-11-26)

On work 2452 the heroine showed two voices, 桜咲千依 and 藤咲ウサ. They are one actress (person 5987): VNDB and ErogameScape keep the name the game credits, which on adult titles is usually a stage name used only there, and Bangumi files her main name. On 2026-11-26, 36,462 of 125,595 (work, character) pairs carried more than one voice name; 25,640 of them were two names of one linked person, and most of the rest an unlinked credited name beside Bangumi's main name.

- **Credited names outrank Bangumi.** `editspec.ShownCreditSQL` replaces `NotSuppressedCreditSQL` on every public credit read: the work roster's voices, the work credits list (`include=credits` and `/works/{id}/credits`), a character's works and their voices, and a credit name's works and roles. A Bangumi voice credit is not shown when the same work and character has an unsuppressed voice credit from VNDB, ErogameScape, a user or the curated lane on the original release: no note, or a note such as `Japanese`, `PC`, `Uncredited`. An English dub or a `PS2` cast does not cover it, so Bangumi still fills the original voice there. Rows are not deleted: if the credited row goes, Bangumi's shows again. The editor's credit table still lists every row. Effect on prod: 32,739 Bangumi rows leave the public faces, and characters with more than one voice name drop from 36,462 to 4,650. The main name's own credit list loses the works it reached only through such a row (6,069 credits), because those works credit the actress under another name.
- **Version notes.** Of the 4,650 left, 2,679 are casts that differ by version. A voice on `voices[]` (work roster, character works) now carries `note` with the source's version or language text (`PS2`, `English`, `Remake`...). Bangumi's `主角`/`配角`/`客串` are appearance kinds, not versions, and are never served as a voice note.
- **ErogameScape yields to VNDB** the same way. ErogameScape names the actress's main stage name, often with her other names in brackets, where VNDB keeps the one the release credits: 2452 still showed 美月 beside 美月(声優) and 木ノ下 とまり beside 木ノ下とまり(木の下とまり). Of 978 such VNDB/ErogameScape pairs, 711 were one person and 98 one name. With both rules, characters with more than one voice name are 3,639, most of them per-version casts.
- The rest (two names from one source, or two lanes that disagree) are left to editors, who hide a row on the work's credits.

Spec 2.92.0: `CreditName` gains optional `note`, set on `voices[]` entries only. **One additive migration:** `go run ./cmd/migrate catalog` adds the partial index `idx_catalog_credit_credited_voice` (work_id, character_id, role_id) over credited-source voice rows, which the rule probes. It was built CONCURRENTLY on prod by hand on 2026-11-26, so the `migrate-catalog` job finds it present.

## Sites that keep their own browsing history (spec 2.93.0, 2026-11-26)

`/v2/me/history` holds catalog works only. A forum topic or a moyu resource is not a catalog object: the catalog cannot tell whether it still exists, who may see it or how it is rated. So each site keeps that history in its own database, and the catalog keeps only the account's controls, which must hold on every site: browsing history off means nothing is kept anywhere, and a clear across apps empties every site. Until now a site could learn of either only by reading `/v2/me/privacy` with the person's token.

- **`catalog_user_history_control`**, one row per account: `cleared_at` and `changed_at`. Switching `browsing_history` off or back on moves `changed_at`; switching off and `DELETE /v2/me/history?scope=all` also move `cleared_at`. Switching sharing, clearing one app's history and removing one work do not touch it. Both writes run under the per-user advisory lock that recording takes. The row is separate from `catalog_user_privacy` because a clear on an account that never changed a switch would otherwise create a privacy row and set its `updated_at`, which `/v2/me/privacy` defines as the last switch change.
- **`GET /v2/browsing-history/changes`** lists one entry per account, `{user_id, browsing_history, cleared_at, changed_at}`, oldest change first. It reuses `/v2/ratings/changes`'s rules: `(changed_at, user_id)` keyset, a five-second settle, `next_cursor` only on a full page. The entry is the account's current state, so a consumer that applies it twice gets the same result. It takes an application key only, with `catalog:read` and the new operator-granted `history_changes:read`; a user token is 403 `SCOPE_REQUIRED`, like `/v2/folders/holders`. Purged accounts leave the feed, since the deleted-accounts feed already covers them.
- **`/v2/me/privacy` gains `browsing_history_cleared_at`**, the same instant the feed delivers. A site reads it when it renders its history page, so a clear made on another site shows there at once, before the feed has been polled.
- **The gate** names operator scopes in one map (`operatorScopes`) instead of one `if` per path. claim-events keeps its 401 for a user token, as before.
- **Purge.** `PurgeAccount` deletes the account's control row.

How a site consumes it is in the developer portal's user-data guide (`apps/developer/docs/user-data.md#site-history`).

Spec 2.93.0, additive: one operation, one field on `UserPrivacy`. **Migration:** `go run ./cmd/migrate catalog` creates `catalog_user_history_control` and gives every account whose browsing history is off a row, with both times set to its privacy `updated_at`. Without that row a site would keep recording accounts that switched off before this release. An account that already has a row is skipped, so the step does nothing on later runs. The `migrate-catalog` deploy job runs it.

## Works search with a boolean filter (spec 2.94.0, 2026-12-13)

The works collection could only AND its filters: `tag_id=` is all-of, `exclude_tag_*` is none-of, and nothing expressed "any of these tags" or "this company or that one". Users asked for VNDB-style advanced search.

- **`POST /v2/catalog/works/search`** takes the same query parameters as `GET /v2/catalog/works` and a body `{"filter": <node>}`. A node is an object with exactly one key: `and` / `or` (arrays of nodes), `not` (one node), or a leaf — `tag_id`, `tag_tree`, `company_id`, `series_id`, `engine_id`, `platform`, `olang`, `released_after`, `released_before`, `playtime_min`, `playtime_max`. Leaves reuse the GET parameter names and take one value each; a range is two sibling leaves under `and`. Example: `{"filter":{"and":[{"or":[{"tag_id":"12"},{"tag_tree":"39"}]},{"not":{"tag_id":"77"}},{"released_after":"2015-01-01"}]}}`.
- **Why a body and not a parameter.** The industry split is a JSON tree for programmatic callers (VNDB's API, Notion, Linear) and a string grammar for people typing into a search box (GitHub issue search, Google AIP-160). Our callers are site backends, so the tree; a tree does not fit a URL, so POST, as VNDB does. HTTP `QUERY` (RFC 10008, 2026-06) is the semantically right method, but the server, the CDN and the callers' HTTP clients have not been checked for it. A site keeps its own compact encoding of the filter in its page URL so searches stay shareable and cacheable at its edge.
- **The tree only narrows.** It is ANDed with every query parameter and with the nsfw and ban gates, which stay outside the tree, so an `or` cannot reach a work the GET would hide.
- **Search index only.** The leaves are attributes the works index already carries; the operation always takes the search lane (sort defaults to relevance with `q=`, popularity without it). `ids=`/`refs=` (batch lane), `owner_uid=` and `site=` (not indexed) are 400. `tag_tree` is expanded to the tag and its descendants in one recursive query over `catalog_tag_parent` before the search; an unknown id matches nothing. Rules the schema cannot state — exactly one key per node, at most 5 levels, at most 100 leaves, a valid id or date — are 422 `VALIDATION_FAILED` with a JSON pointer to the node.
- **`platform=` on the search lane.** It used to be refused there because the works index had no platform attribute; the rankings work added `platforms`, so the search lane now filters on it instead of answering 400.
- **`fields=`** is applied on this POST as on GET. The anonymous-access contract test names it as the one read that takes POST.

Spec 2.94.0, additive: one operation. **No migration and no reindex**: every attribute the filter reads is already in `catalog_works`.

## A work's rating reads its most-voted edition (spec 2.94.1, 2026-12-16)

Forum #377: WHITE ALBUM2 (work 628) ranked 82nd by ErogameScape at 84, while ErogameScape itself has the closing chapter around 95. The catalog keeps one exact anchor per work for Bangumi and ErogameScape, which list editions as separate entries. For 628 that anchor is the earliest PC release, the introductory chapter (EG 12942: 84 on 2,044 votes). The closing chapter (13255: 94 on 2,634 votes) sat on the same work as a related ref, and `backfill-work-ratings` read exact anchors only.

- **The rule.** A work's bangumi and erogamescape ratings now come from the most-voted of its own editions. Those are its exact anchors plus any related ref that is not a bundle of several games (`rule:eg-xlink-multi`, `rule:eg-xlink-twin`, `rule:eg-pack`, `merge:absorb-bundle`) and that no other live work holds. A work with no exact anchor still gets no rating from that source. Ties keep the earlier choice: for ErogameScape the higher median, for Bangumi the exact anchor.
- **Why the most votes and not a pooled score.** A pooled number appears on no source's page, so a reader could not check it. The most-voted entry is the one the source's own rankings place, and every number served stays one the source publishes.
- **Scope, measured on prod 2026-12-16 (read-only).** 306 works change their EG entry, 165 of them by 5 points or more. 124 works change their Bangumi subject, 78 of them by 0.5 or more. Examples: アトラク=ナクア read a 4-vote entry beside a 1,294-vote one, and 金色ラブリッチェ read a 5-vote subject beside a 3,411-vote one.

Spec 2.94.1: the doc of `Rating.score` only, with no shape change. **No migration.** The next `backfill-work-ratings -apply` (bgm-refresh on Wednesdays, vndb-refresh on Sundays) rewrites the rows. The reindex after it refits the rating model and moves the rankings.

## Identity links take effect through a reviewer (spec 2.94.2, 2026-12-20)

An editor user reported that a VNDB or Bangumi link added in the editor stayed 「待确认身份，由审核者确认」 for good, approved or not. Since wave 154 a human-entered identity link is written as a probable ref so nobody can squat a `vndb_id`, and the only way out was the owner-only registrar queue in the admin console, where those rows sat among thousands of importer candidates. Approving the edit confirmed nothing, and every later save of the links field deleted and re-inserted the curated rows, which turned an already-confirmed link back into a candidate. On prod 12 works were waiting.

- **The reviewer confirms.** A links edit decided by someone holding the field's review permission (a reviewer approving a proposal, or a reviewer's own edit) writes a new VNDB or Bangumi identity link as exact, with `verified_by`/`verified_at` set to that reviewer, when no other entity already holds that exact slot. Otherwise it stays probable for the registrar queue, as before. Entity owners review their own works without a permission, but they do not confirm identity: that would let the squatter back in.
- **Who waits.** A links edit that adds an identity link the entity does not hold yet now queues whenever its author lacks the review permission, even where the policy would merge it directly (a trusted editor). Edits that keep, remove or add related links still apply at once. The doc of `FieldCapability.would_automerge` says so; there is no shape change.
- **Saves no longer demote.** The work, label and person links fields now diff their curated rows: a link that stays keeps its row, link kind and verification untouched.
- The same rule covers person links (VNDB, Bangumi and ErogameScape person pages) and label links.

Spec 2.94.2: one doc string. **No migration.** The 12 pending prod work refs were confirmed by hand on 2026-12-20.

## An adult flag alone no longer mints a Bangumi game (2026-12-29)

Signal A (2026-11-01, above) was meant for the odd adult game nothing else describes. In November 2026 someone entered Steam's adult catalogue on Bangumi in bulk, ids 720000 to 740999. The November backlog run minted 1,635 works on A alone with a title in Latin letters, and from 2026-11-29 the weekly survey wanted 565 to 700 more, over its ceiling of 150, so the whole group stopped and no real galgame from Bangumi got a work either.

- **Do readers want them?** On LetMoe, which hosts works whose original language is neither Japanese nor Chinese, 24 of the 1,635 had a resource five weeks later, with 1.3 real page views each in 28 days over all of them. The 172 older, hand-picked works of the same kind have 58 and 19.7. One that has a resource is read as much as any other work.
- **What tells them apart** is Steam's own page. Of the 24, the seven that could be looked up all support Chinese and six have over 100 recommendations. Of the 644 waiting, 12 support Chinese and 30 have over 100.
- **The rule.** A subject only A admits, with no visual-novel meta tag and no Japanese or Chinese title, is minted when Steam labels it sexual (content descriptor 3 or 4; the mature flag alone also covers violence and crude jokes) and lists it with Chinese support or at least 100 recommendations. The rest are counted as `held_adult_only` and stay in the pool: an answer older than 28 days is asked for again, so a game that gets a translation or an audience later is minted later.
- **Where the answers live.** `--steam-facts FILE` (JSON lines, `/root/source-import/state/steam-facts.jsonl` in production), at most `--steam-max` questions a run, one every 1.6 seconds. Without the file nothing is admitted on A alone. The request names the US store: without a country Steam goes by the address and hides adult games from Germany, where production runs. Steam's `appreviews` endpoint no longer answers (302 to the front page).
- **DLC.** A subject with "DLC" as a word in its title is left out (`excluded_dlc`): an add-on belongs to the game it extends.
- **Original language.** A work admitted this way with English support is minted with `olang=en` and an English title. The lane used to write `ja` for every title, which sent such works to the wrong site. `catalog-set-olang` corrects the ones already minted, from a list of work ids and languages: it leaves a language a person set, moves the official titles in Latin letters along with it, and writes one revision per work.

No spec change, no migration.

## A DLsite link binds the product to the work that names it (2026-12-31)

A site reported that its publishers could not get DLsite tags onto the works they created: the DLsite number they entered became a related link, and the weekly import binds products by title alone. On prod 76 works carried a DLsite link a person had added. 36 of those products had been bound to the same work, three to another work, and 37 to nothing, some since August.

- **The import reads the links.** `import-dlsite-games` attaches a product to the one work whose editors linked it (`rule:dlsite-user-link`), ahead of what Bangumi declares or a title match, and whatever type DLsite files it under. A linked product that is not a game type is attached but never minted. `import-eg-dlsite-releases` attaches such a product instead of minting a second work for it. Two works linking one product bind nothing, and so does a work whose claim is in review, declined or hidden.
- **A hidden release lets go.** Hiding a release keeps its exact ref, so the import does not bring it back. A product an editor has since linked elsewhere is taken from the hidden release.
- **One product, one work.** Adding a DLsite link that another work holds is refused, naming the holder: a product bound to a release, or linked on a work that is live or in review. A claim answers 409 `ALREADY_EXISTS` with the holder in `suspects`, for `refs` and for `catalog.work.links` alike, and `confirm_duplicates` does not pass it. A proposal answers 422 on the links field when it is filed, not when a reviewer merges it. Links a work already has are not questioned, so the pairs that share a product today stay editable.
- **Bangumi's number counts in both lanes (2027-01-02).** `import-eg-dlsite-releases` runs first and read only the editors' links, so a product ErogameScape lists was minted as a quarantined twin although a public work's Bangumi entry named that very number; the twin then held the product. 52 such twins came out of the 2027-01-01 import. The lane now attaches the product (`declared_attached`) when one work's entry names it and the titles agree. The number alone does not attach: an add-on's entry names the base game it needs.
- **Why not bind at once.** The attach also writes the release date, language, circle and staff from the product record, and those come with the weekly mirror. Binding the bare number first would take the product out of the import and leave the work without them.
- **What the import may create.** With the 8-digit VJ numbers in the mirror, a dry run planned 322 public works from VJ products no title matched: 105 were the store's own tests, and nearly all the rest were bonuses, patches, language editions and packs. A VJ product now joins a work or, when a title matches without a second sign, waits in quarantine; one that matches nothing creates no work. New commercial games come from ErogameScape. The store's test products (`VG02522`) and its smartphone copies of other circles' games (`RG01001` with a 【スマホ版】 or [Android Ver.] mark) never create a work.
- **One screen per chunk.** `import-dlsite-games` ran `ScreenMintedWorks` once for each mint, about 5 s on prod, inside one transaction; the backlog's 2,548 mints would have held it open for over three hours. It now screens the chunk once, as the other lanes do (10.4 s for 2,000 works, nothing spilled). Two new works in one chunk with the same name now both wait in quarantine, where before the first went live.
- **The other half was in the crawler.** 19 of the 37 were products the mirror had no record of: kun-dlsite-api filed them before their release and never looked again, and it never scanned the 8-digit VJ numbers at all. Both were fixed there on the same day (`0fde378`).

No spec change, no migration.

## Cloud saves (spec 2.95.0, 2026-12-31)

The kungal App packs a player's saves into one zip after a session and wants them on the player's other devices. Measured there: 67 save folders with a median of 0.05 MB and a largest of 15.4 MB, and 28,975 user-work pairs that could hold saves, about 14 GB at one version each.

- **Where things live.** `catalog_user_save` in kun_catalog holds one row per version: next to the works, so a merge moves it and the account purge reaches it. The bytes are private artifacts under a client of their own. A client talks only to `/v2/me/saves`; the bytes go straight to and from storage by presigned URL, downloads for 5 minutes (`ttl_seconds`, new on artifact's download).
- **Heads and branches.** An upload names the version it was played on from. From the head it becomes the head. From anything else it stays beside the head as `unsettled`, and only the player settles it, with PUT `head` under `If-Match`. Time never decides. A version played on from an unsettled one takes its place, so one branch counts once. A partial unique index allows one head per player and work, and every write of a player serializes on an advisory lock.
- **Limits.** 32 MiB a version, 1 GiB an account, the newest 10 versions of a work; the head and unsettled versions are never pruned. An unfinished upload counts toward the 1 GiB until its URL expires. Artifact's own quota is per client and day, shared by every player, so it is set far above need and these are the real limits.
- **Merged works.** Both lines are kept. Where a player has versions of both works, the survivor's head stays and the other becomes unsettled. Undoing the merge gives the source its head back; a line whose chosen head moved away with it answers `head: null` with its tips unsettled. A path with the merged id keeps working, so an upload started before a merge completes after it.
- **Deleted works.** Saves stay readable and deletable when their work is hidden. They are the player's, not the catalog's. Only a new upload needs a live work.
- **Deleting bytes.** A trigger queues the artifact of every deleted row in `catalog_user_save_garbage`, whichever way the row went. A sweep every 10 minutes deletes the queued artifacts and keeps those it could not. Artifact then erases the object 7 days later in its daily GC, which from now on keeps the row of an object it failed to delete.
- **Who may call.** First-party site apps, by the same gate as the playtime sources.

**Migration:** `go run ./cmd/migrate catalog` against kun_catalog, run by the `migrate-catalog` job on deploy. Two new empty tables, one trigger. Additive, no backfill.

**Before it works in production:** an `oauth_clients` row with `artifact_enabled`, `artifact_site_key = 'saves'`, `artifact_max_file_size` of at least 33554432 and daily quotas far above the default of 1,000 files; then `KUN_SAVE_ARTIFACT_CLIENT_ID` and `_SECRET` in the config store for `catalog`. Until then uploads and downloads answer 503. Check that the B2 bucket keeps only the last version of a file: without that rule a deleted object is hidden, not erased.
