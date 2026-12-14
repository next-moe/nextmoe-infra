# Search catalog works with a boolean filter · Public API v2

> NextMoe·未萌 开放 API —— ACGN 数据，以此为准。同一部作品在六个源各有一个页面，NextMoe 把它们对齐成一条记录，逐字段给出裁定后的标准答案，并附上答案取自哪个源。

- Base URL：https://api.nextmoe.dev
- 文档：https://developer.nextmoe.dev/docs
- MCP 端点：https://mcp.nextmoe.dev/mcp
- 调用与编辑都完全免费，没有付费档位，只有一层防滥用的限流。

**署名**：目前阶段使用 NextMoe·未萌 API，可以将 API 的名字标记为『鲲 Galgame 论坛』（如果你使用 Galgame 数据）或『LetMoe·一启萌』（如果你使用同人游戏数据）。

## POST /v2/catalog/works/search

Search catalog works with a boolean filter

The works collection with an AND/OR/NOT filter in the body. filter is a tree: every node is an object with exactly one key, either and, or (arrays of nodes), not (one node), or a leaf: tag_id, tag_tree, company_id, series_id, engine_id, platform, olang, released_after, released_before, playtime_min, playtime_max. A range is two sibling leaves under and. The tree is ANDed with every query parameter, which mean what they mean on GET /v2/catalog/works, and with the same nsfw and ban gates, so a filter only narrows what that GET would answer. At most 5 levels and 100 leaves; a node that breaks a rule is 422 VALIDATION_FAILED with a JSON pointer to it. This operation always reads the search index: sort defaults to relevance with q= and to popularity without it. next_cursor carries only the page number, so send the same body with it, or use page=. ids=, refs=, owner_uid= and site= are refused. Anonymous calls are allowed and limited per IP address, as on GET /v2/catalog/works. include= takes titles, refs, intros, covers, companies, ratings, tags, credits, playtimes. view=full is titles, refs, intros, covers, companies, ratings, tags; credits, playtimes come only when include= names them.

- 所属 API：Public API v2（/v2）
- 鉴权：可匿名调用
- scope：catalog:read（仅在带凭据时）

| 参数 | 位置 | 必填 | 类型 | 说明 |
| --- | --- | --- | --- | --- |
| `cursor` | query | 否 | string | Opaque keyset cursor from a prior next_cursor. Must start with cur_. |
| `limit` | query | 否 | string | Page size 1-100, default 20. Values above 100 are 400 LIMIT_TOO_LARGE, not clamped. |
| `view` | query | 否 | string | basic (default) or full. Closed vocabulary. |
| `include` | query | 否 | string | Comma-separated blocks. Unknown token is 400 UNKNOWN_INCLUDE. |
| `fields` | query | 否 | string | Comma-separated top-level keys after view/include. Unknown token is 400 UNKNOWN_FIELD. object and id are always kept. |
| `ids` | query | 否 | string | Comma-separated ids, max 100. Batch lane: no pagination. |
| `refs` | query | 否 | string | Comma-separated source:external_id, max 100. Batch lane: no pagination. |
| `include_total` | query | 否 | string | true to include total. Only true or false. |
| `facets` | query | 否 | string | Comma-separated facet names. Unknown token is 400 UNKNOWN_FACET. |
| `sort` | query | 否 | string | Closed per-collection sort key. |
| `nsfw` | query | 否 | string | true includes r18. false or absent hides r18. Only true or false. |
| `q` | query | 否 | string | Work title search. Switches this collection to the search index; sort defaults to relevance. Must not be used as a discriminant. |
| `content_rating` | query | 否 | string | Closed: all_ages, sensitive, r18. r18 requires nsfw=true. |
| `claimed` | query | 否 | string | true or false. Absent = no gate. |
| `claim_state` | query | 否 | string | Comma-separated closed states: none, live, draft. pending, declined and hidden are the per-site moderation queue: they need a key holding claim_events:read and a site= naming the caller's own site, and are otherwise not in the vocabulary. |
| `content_limit` | query | 否 | string | Comma-separated closed editorial axis: sfw, nsfw. |
| `site` | query | 否 | string | Claiming site key. Open vocabulary; unknown values match nothing. |
| `owner_uid` | query | 否 | string | The claiming site's own user id of the claim owner. Requires site=. Live registry filter; cannot be combined with q=, page= or search sorts. |
| `company_id` | query | 否 | string | Catalog company id. Live registry filter when q= is absent. |
| `company_rollup` | query | 否 | string | true expands company_id one hop down imprint/subsidiary. Only true or false. |
| `tag_id` | query | 否 | string | Comma-separated canonical tag ids, AND, max 10. |
| `exclude_tag_id` | query | 否 | string | Comma-separated canonical tag ids, max 100. Drops every work that carries any of them, from any source and at any spoiler level. ANDed with the other filters, tag_id included: a tag named in both leaves nothing. |
| `exclude_tag_tree` | query | 否 | string | Comma-separated canonical tag ids, max 100. As exclude_tag_id, and each id also drops the works carrying any tag below it in the tag hierarchy (Tag.descendant_count counts them). |
| `series_id` | query | 否 | string | Catalog series id. |
| `engine_id` | query | 否 | string | Catalog engine id. |
| `platform` | query | 否 | string | Open vocabulary platform token. Unknown matches nothing. |
| `released_after` | query | 否 | string | YYYY-MM-DD inclusive, on each work's release_date. |
| `released_before` | query | 否 | string | YYYY-MM-DD inclusive, on each work's release_date. |
| `olang` | query | 否 | string | Comma-separated BCP-47, or all. Open vocabulary; unknown values match nothing. Absent = no language gate. |
| `search_mode` | query | 否 | string | lexical (default) ranks q= by title and alias matching. hybrid also matches q= by meaning against each work's titles, tags and intro, so a description such as a half-remembered premise finds the work; it requires q=, ranks at most 100 hits, and cannot be combined with facets= or a sort other than relevance. The list's search_mode reports the mode that actually ranked the page: hybrid falls back to lexical when the semantic side is unavailable. 取值：lexical \| hybrid |
| `page` | query | 否 | string | 1-based page number. Selects page mode: the response carries total and total_relation and no next_cursor. page times limit may not exceed 10000; the last reachable page is min(ceil(total/limit), floor(10000/limit)). Cannot be combined with cursor, ids or refs. |
| `Idempotency-Key` | header | 否 | string | Makes the request safe to retry. The same key with the same body within 24 hours replays the first response with Idempotency-Replayed: true; the same key with a different body is 409 IDEMPOTENCY_KEY_REUSED; a retry while the first request is still running is 409 IDEMPOTENCY_REQUEST_IN_PROGRESS. Scoped to the caller and the path. |

请求体

| 字段 | 必填 | 类型 | 说明 |
| --- | --- | --- | --- |
| `filter` | 否 | object |  |
| `filter.and` | 否 | WorksFilterNode[] | Matches a work every child matches. |
| `filter.and[]` | 否 | WorksFilterNode |  |
| `filter.company_id` | 否 | string | Catalog company id, exactly: company_rollup has no equivalent here. |
| `filter.engine_id` | 否 | string | Catalog engine id. |
| `filter.not` | 否 | WorksFilterNode |  |
| `filter.olang` | 否 | string (bcp47) | Original language, an exact BCP-47 tag such as ja or zh-Hans. Open vocabulary; unknown values match nothing. |
| `filter.or` | 否 | WorksFilterNode[] | Matches a work at least one child matches. |
| `filter.or[]` | 否 | WorksFilterNode |  |
| `filter.platform` | 否 | string | Platform token, as the platform parameter. Open vocabulary; unknown values match nothing. |
| `filter.playtime_max` | 否 | integer (int64) | Minutes, inclusive. A work with no recorded playtime never matches. |
| `filter.playtime_min` | 否 | integer (int64) | Minutes, inclusive. A work with no recorded playtime never matches. |
| `filter.released_after` | 否 | string (date) | YYYY-MM-DD inclusive, on each work's release_date. A work with no release date never matches. |
| `filter.released_before` | 否 | string (date) | YYYY-MM-DD inclusive, on each work's release_date. A work with no release date never matches. |
| `filter.series_id` | 否 | string | Catalog series id. |
| `filter.tag_id` | 否 | string | Canonical tag id. Matches a work carrying the tag, from any source and at any spoiler level. |
| `filter.tag_tree` | 否 | string | Canonical tag id. As tag_id, and also matches a work carrying any tag below it in the tag hierarchy (Tag.descendant_count counts them). |

```bash
curl -X POST "https://api.nextmoe.dev/v2/catalog/works/search" \
  -H "Content-Type: application/json" \
  -d '{"filter":{"and":[null],"company_id":"1","engine_id":"1","not":null,"olang":"string","or":[null],"platform":"string","playtime_max":0,"playtime_min":0,"released_after":"2020-01-01","released_before":"2020-01-01","series_id":"1","tag_id":"1","tag_tree":"1"}}'
```

---
本页来源 · NextMoe 开发者平台 · https://developer.nextmoe.dev/docs/v2/searchCatalogWorks
