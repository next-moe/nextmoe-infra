# 分享图密钥

返回 [README](./README.md)

> 状态:已实现(2026-12-29)。渲染服务在仓库 `next-moe/nextmoe-og`,公开接入文档是
> `developer.nextmoe.dev/docs/share-cards`。本篇只写 infra 这一侧:密钥怎么存、怎么发给渲染服务。

## 1. 为什么在这里

`og.nextmoe.dev` 原先把所有站点的密钥放在一个环境变量 `OG_SITE_KEYS` 里:加一个站要改 Dokploy 并
重部署,写错一项会让全部站点出不了图,角标站名还写死在渲染服务的代码里。要开放给大量第三方站点,
这三件事都得变成自助的,而应用、归属、停用、策略开关在开发者平台里已经有了。

## 2. 密钥

`ogk_<12 位>.<32 位>`,base62。点号前是公开编号,写进链接的 `k`;HMAC 用**整枚**密钥。

- 存在主库 `developer_og_keys`。HMAC 是对称的,渲染服务必须拿到明文,所以不能像 API 密钥那样只存
  哈希,而是用 `KUN_CONFIG_KEK` 封存。没有主密钥时(本地开发默认如此)相关接口回 503。
- 站名(`brand`)跟着密钥走,创建后不可改:链接是永久缓存的,改名等于换图,换图就该换链接。
- 每个应用最多 5 枚。没有「吊销」状态,删除即失效;归档应用时一并删除。
- 自助创建的站名走保留名检查(平台名加上自家站名),管理台创建的不查——自家站点从管理台发。

| 端点 | 谁 |
|---|---|
| `GET` / `POST /api/v1/dev/apps/:client_id/og-keys`,`DELETE …/og-keys/:key_id` | 应用归属用户 |
| `GET` / `POST /api/v1/admin/devapi/apps/:client_id/og-keys`,`DELETE …/og-keys/:key_id` | `devapi.manage` |

策略矩阵([05 §9.4](./05-developer-portal.md))多一行 `og_key.mint`(自助 / 关闭)。关闭只挡新建,已有
密钥照常用,删除永远不受限。

## 3. 名单接口

`GET /api/v1/og/registry`,OAuth Client Basic Auth,且该 client 的 `allowed_scopes` 必须含
`og:registry`。它一次交出全部签名密钥,所以这个 scope 只有 ren 能授予,全平台只该有渲染服务一个
client 持有。

```json
{ "code": 0, "message": "成功", "data": {
    "etag": "\"…\"",
    "keys": [{ "id": "ogk_…", "secret": "ogk_….…", "client_id": "…", "brand": "一个博客",
               "renders_per_minute": 60, "renders_per_day": 10000 }] } }
```

- 只含 `dev_enabled` 且未归档的应用。停用应用 = 它的密钥从名单里消失,重新启用即恢复。
- 带强 `ETag`,`If-None-Match` 相同回 304,此时不解密任何密钥。渲染服务每 30 秒问一次;
  遇到名单里没有的编号时提前问,至多 5 秒一次,所以新密钥几秒内生效。
- 限额为 0 表示不限。free 档取配置中心的 `developer.og_renders_per_minute` / `og_renders_per_day`,
  trusted 为其 10 倍,internal 不限。计数在渲染服务里做,只数真正画的图。

## 4. 接上渲染服务(一次性)

1. 管理台新建一个 OAuth 客户端(名称如「NextMoe OG」),勾选 `og:registry`,记下 `client_id` 与
   `secret`。回调地址是必填项但用不上,填 `https://og.nextmoe.dev/callback`。
2. 在 nextmoe-og 的 Dokploy 环境变量里加 `OG_REGISTRY_CLIENT_ID` 与 `OG_REGISTRY_CLIENT_SECRET`,
   重部署。
3. `curl https://og.nextmoe.dev/health`,`registry.status` 应为 `ok`。

此后加站、停站、换密钥都不再碰 Dokploy。原来的 `OG_SITE_KEYS` 继续有效,已经发出去的链接不受影响;
老站换成新密钥后,可以把它在 `OG_SITE_KEYS` 里的那一项删掉。
