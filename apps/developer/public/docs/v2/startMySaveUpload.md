# Start uploading a version · Public API v2

> NextMoe·未萌 开放 API —— ACGN 数据，以此为准。同一部作品在六个源各有一个页面，NextMoe 把它们对齐成一条记录，逐字段给出裁定后的标准答案，并附上答案取自哪个源。

- Base URL：https://api.nextmoe.dev
- 文档：https://developer.nextmoe.dev/docs
- MCP 端点：https://mcp.nextmoe.dev/mcp
- 调用与编辑都完全免费，没有付费档位，只有一层防滥用的限流。

**署名**：目前阶段使用 NextMoe·未萌 API，可以将 API 的名字标记为『鲲 Galgame 论坛』（如果你使用 Galgame 数据）或『LetMoe·一启萌』（如果你使用同人游戏数据）。

## POST /v2/me/saves/{work_id}/versions

Start uploading a version

Answers where to PUT the zip. The version counts for nothing until POST .../complete succeeds. One zip holds one whole version. Refusals: 422 SAVE_TOO_LARGE over 32 MiB, 409 SAVE_STORAGE_FULL over 1 GiB for the account, 409 SAVE_TOO_MANY_UNSETTLED when 10 versions of the work already wait for a decision. An upload that is not finished counts toward the 1 GiB until expires_at. Use a new Idempotency-Key for every attempt: a replayed answer carries the first upload_url, which may have expired. Requires a user access token from a first-party site app; any other app gets 403 PERMISSION_REQUIRED or SITE_NOT_BOUND.

- 所属 API：Public API v2（/v2）
- 鉴权：Authorization: Bearer <用户访问令牌>
- scope：无需凭据

| 参数 | 位置 | 必填 | 类型 | 说明 |
| --- | --- | --- | --- | --- |
| `work_id` | path | 是 | string | Catalog work id. The id of a merged work reaches the saves of the surviving one. |
| `Idempotency-Key` | header | 否 | string | Makes the request safe to retry. The same key with the same body within 24 hours replays the first response with Idempotency-Replayed: true; the same key with a different body is 409 IDEMPOTENCY_KEY_REUSED; a retry while the first request is still running is 409 IDEMPOTENCY_REQUEST_IN_PROGRESS. Scoped to the caller and the path. |

请求体

| 字段 | 必填 | 类型 | 说明 |
| --- | --- | --- | --- |
| `blake3` | 是 | string | BLAKE3 of the zip, lowercase hex. |
| `device_name` | 是 | string | Shown to the player when two devices disagree. Must not be used as a discriminant. |
| `file_count` | 是 | integer (int64) | Files in the zip. |
| `fingerprint` | 否 | string | Your own fingerprint of the files inside. The server stores it and does not interpret it. Must not be used as a discriminant. |
| `pack` | 是 | object |  |
| `pack.build_id` | 否 | string | Merged build of that pack, when it was one. Must not be used as a discriminant. |
| `pack.patch_id` | 否 | string | moyu patch applied to it, when there was one. Must not be used as a discriminant. |
| `pack.resource_id` | 是 | string | LetMoe resource id of the game pack the session ran. Must not be used as a discriminant. |
| `parent_id` | 否 | string | The version this device played on from: the last one it downloaded or completed. Omit it for a first save. Never send the current head when the saves were not made from it. |
| `played_seconds` | 是 | integer (int64) | Seconds played in the session that wrote these saves. |
| `size_bytes` | 是 | integer (int64) | Exact size of the zip, at most 32 MiB; more is 422 SAVE_TOO_LARGE. |

```bash
curl -X POST "https://api.nextmoe.dev/v2/me/saves/1/versions" \
  -H "Authorization: Bearer <ACCESS_TOKEN>" \
  -H "Content-Type: application/json" \
  -d '{"blake3":"4f1c2a9be07d35f8a6c41e92b7d0583fc1ae64d9723b58e0f94ac7d1625e3b80","device_name":"Desktop","file_count":14,"fingerprint":"9b2e07c4","pack":{"resource_id":"9799"},"parent_id":"51240","played_seconds":5400,"size_bytes":482133}'
```

---
本页来源 · NextMoe 开发者平台 · https://developer.nextmoe.dev/docs/v2/startMySaveUpload
