# Choose the head · Public API v2

> NextMoe·未萌 开放 API —— ACGN 数据，以此为准。同一部作品在六个源各有一个页面，NextMoe 把它们对齐成一条记录，逐字段给出裁定后的标准答案，并附上答案取自哪个源。

- Base URL：https://api.nextmoe.dev
- 文档：https://developer.nextmoe.dev/docs
- MCP 端点：https://mcp.nextmoe.dev/mcp
- 调用与编辑都完全免费，没有付费档位，只有一层防滥用的限流。

**署名**：目前阶段使用 NextMoe·未萌 API，可以将 API 的名字标记为『鲲 Galgame 论坛』（如果你使用 Galgame 数据）或『LetMoe·一启萌』（如果你使用同人游戏数据）。

## PUT /v2/me/saves/{work_id}/head

Choose the head

Settles the work: the named version becomes the head and every unsettled version becomes past. Naming the current head keeps it and settles the rest; naming a past version goes back to it. If-Match required, and 412 PRECONDITION_FAILED means the saves have changed since they were shown: read them and ask again. Requires a user access token from a first-party site app; any other app gets 403 PERMISSION_REQUIRED or SITE_NOT_BOUND.

- 所属 API：Public API v2（/v2）
- 鉴权：Authorization: Bearer <用户访问令牌>
- scope：无需凭据

| 参数 | 位置 | 必填 | 类型 | 说明 |
| --- | --- | --- | --- | --- |
| `work_id` | path | 是 | string | Catalog work id. The id of a merged work reaches the saves of the surviving one. |
| `If-Match` | header | 是 | string | Current ETag of GET /v2/me/saves/{work_id}. Required; its absence is 428 PRECONDITION_REQUIRED. |

请求体

| 字段 | 必填 | 类型 | 说明 |
| --- | --- | --- | --- |
| `version_id` | 是 | string | The version to play on from. The current head is allowed and means the player keeps it. |

```bash
curl -X PUT "https://api.nextmoe.dev/v2/me/saves/1/head" \
  -H "Authorization: Bearer <ACCESS_TOKEN>" \
  -H "Content-Type: application/json" \
  -d '{"version_id":"51241"}'
```

---
本页来源 · NextMoe 开发者平台 · https://developer.nextmoe.dev/docs/v2/putMySaveHead
