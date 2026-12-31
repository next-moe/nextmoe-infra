# 接入用户数据

> NextMoe·未萌 开放 API —— ACGN 数据，以此为准。同一部作品在六个源各有一个页面，NextMoe 把它们对齐成一条记录，逐字段给出裁定后的标准答案，并附上答案取自哪个源。

- Base URL：https://api.nextmoe.dev
- 文档：https://developer.nextmoe.dev/docs
- MCP 端点：https://mcp.nextmoe.dev/mcp
- 调用与编辑都完全免费，没有付费档位，只有一层防滥用的限流。

**署名**：目前阶段使用 NextMoe·未萌 API，可以将 API 的名字标记为『鲲 Galgame 论坛』（如果你使用 Galgame 数据）或『LetMoe·一启萌』（如果你使用同人游戏数据）。

`/v2/me` 与 `/v2/moderation` 读写的是**某个用户自己的东西**。应用密钥在这两个前缀下一律无效——它证明不了「哪个用户」。

## 先拿到用户令牌

标准 OAuth 2.0 授权码 + PKCE，端点在 `https://account.nextmoe.com/api/v1`。怎么创建应用、怎么拿到令牌，见[接入 NextMoe 登录](/docs/oauth-login)。拿到 `access_token` 后照常放进 `Authorization: Bearer`——和应用密钥同一个位置，但**不要同时带两个**。

> [!WARNING]
> 用户面的限流按**用户**计数，不是按 IP。所以一定要带用户令牌调用；用别的方式代理会让你的全体用户挤进同一个桶。

## 各面在哪

游玩记录与收藏夹有专页。下表是 `/v2/me` 的每一族：凭据，以及语义写在哪一页。

| 一族                           | 路径                                                                              | 凭据                                                   | 写在哪                                       |
| ------------------------------ | --------------------------------------------------------------------------------- | ------------------------------------------------------ | -------------------------------------------- |
| 游玩状态、时长、评分、一次写完 | `/v2/me/work-states`、`/v2/me/playtimes`、`/v2/me/ratings`、`/v2/me/work-records` | 用户令牌，无 scope。第三方应用写的短评由中央做内容检查 | [评分与游玩记录](/docs/play-records)         |
| 隐私开关                       | `/v2/me/privacy`                                                                  | 用户令牌，无 scope                                     | [评分与游玩记录](/docs/play-records#privacy) |
| 收藏夹                         | `/v2/me/folders`                                                                  | `folder:read` / `folder:write`                         | [收藏夹](/docs/folders)                      |
| 按作品汇总                     | `/v2/me/works`                                                                    | `folder:read`（`folder:write` 也满足读）               | [本页](#works)                               |
| 关注的会社                     | `/v2/me/followed-companies`                                                       | 用户令牌，无 scope                                     | [本页](#followed-companies)                  |
| 屏蔽的标签                     | `/v2/me/blocked-tags`                                                             | 用户令牌，无 scope                                     | [本页](#blocked-tags)                        |
| 浏览记录                       | `/v2/me/history`                                                                  | 用户令牌，无 scope；`scope=all` 读要 `history:read`    | [本页](#history)                             |
| 站点自己的浏览记录             | `/v2/browsing-history/changes`                                                    | 应用密钥 + 运营授予的 `history_changes:read`           | [本页](#site-history)                        |
| 云存档                         | `/v2/me/saves`                                                                    | 用户令牌，只对第一方站点应用开放                       | [本页](#saves)                               |
| 我的发售月历                   | `/v2/me/calendar`                                                                 | 用户令牌，无 scope                                     | [本页](#calendar)                            |
| 编辑能力                       | `/v2/me/edit-capabilities`                                                        | `catalog:edit`                                         | [本页](#edit-capabilities)                   |
| 编辑配额                       | `/v2/me/edit-quota`                                                               | `catalog:edit`                                         | [本页](#edit-quota)                          |
| 认领                           | `/v2/me/claims`                                                                   | `catalog:edit`                                         | [本页](#claims)                              |
| 编辑提案与配图                 | `/v2/me/proposals`、`/v2/me/edit-images`                                          | `catalog:edit`                                         | [本页](#proposals)                           |
| 封面投票                       | `/v2/me/cover-votes`                                                              | `catalog:edit`                                         | [本页](#cover-votes)                         |
| 资讯投稿                       | `/v2/me/news`、`/v2/me/news-images`                                               | 用户令牌，无 scope                                     | [本页](#news)                                |

缺了表里点名的 scope 是 `403 SCOPE_REQUIRED`，响应里写出缺的是哪一个。

## 按作品汇总

```http
GET /v2/me/works
GET /v2/me/works?work_ids=
```

一次读回这个人对作品记下的东西：每部作品在哪些收藏夹里、游玩时长、游玩状态、评分。数值与 `/v2/me/folders/holdings`、`/v2/me/playtimes`、`/v2/me/work-states`、`/v2/me/ratings` 各自的回答相同，免得一个客户端打四次。

带 `work_ids=`（最多 100 个）是批量读，不分页：每个不重复的 id 一项，顺序与请求一致。这个人什么都没记过的作品，以及并不存在的 id，也各有一项，`folder_ids` 为空，时长、状态、评分都是 null。

不带 `work_ids` 时，列出这个人收藏过、报过时长、记过状态或评过分的每一部作品，按作品 id 升序，用 `cursor` / `limit` 翻页，`include_total` 给总数。

封面投票不在这里：它要 `catalog:edit`，清单在 `/v2/me/cover-votes`。

这一面要 `folder:read`。只申请了 `folder:write` 的应用也读得回来。

## 关注的会社

```http
GET    /v2/me/followed-companies
GET    /v2/me/followed-companies/{company_id}
PUT    /v2/me/followed-companies/{company_id}
DELETE /v2/me/followed-companies/{company_id}
```

只要用户令牌，不需要 scope。列表是这个人关注的会社，最新的关注在前。每一项只带 id，用 `/v2/catalog/companies?ids=` 水合。`company_ids=` 是批量读。这份清单只对主人可见；公开的只有计数，在 `/v2/catalog/companies/{id}` 的 `follower_count`。

`PUT` 没有 body。已经关注过的再 PUT 一次，返回存着的那一行，不再写。不存在、已删除，或这个 id 已经被合并走，是 404（合并走的是合并实体那一种 problem）。每人最多 **1000** 家，超出是 422。

`DELETE` 是 204，没有 body，本来就没关注也是 204。单条 GET 在没关注时是 404。

## 屏蔽的标签

```http
GET    /v2/me/blocked-tags
GET    /v2/me/blocked-tags/{tag_id}
PUT    /v2/me/blocked-tags/{tag_id}
DELETE /v2/me/blocked-tags/{tag_id}
```

只要用户令牌，不需要 scope。列表按最新屏蔽在前排。每一项只带 id，用 `/v2/catalog/tags?ids=` 水合。`tag_ids=` 是批量读。这份清单只对主人可见，目录自己不会拿它去过滤：客户端把 `tree` 模式的 id 放进 `/v2/catalog/works` 和两个月历的 `exclude_tag_tree`，把 `exact` 模式的 id 放进 `exclude_tag_id`。最多 **100** 条，所以整份清单放得进这两个参数。

`PUT` 的 body 可选，`mode` 是 `tree`（缺省）或 `exact`。已经屏蔽过的再 PUT，只改模式，除此之外不再写。未知标签是 404。超出 100 条是 422。

`DELETE` 是 204，没有 body，本来就没屏蔽也是 204。单条 GET 在没屏蔽时是 404。

## 浏览记录

```http
GET    /v2/me/history
PUT    /v2/me/history/works/{work_id}
DELETE /v2/me/history/works/{work_id}
DELETE /v2/me/history
```

只要用户令牌，不需要 scope。浏览记录**按应用分开**：每个应用只读、只删自己记下的。用户在作品页真正停留之后再 `PUT`，不要在预取或服务端渲染时发；一分钟内重复的访问只算一次。`PUT` 和两个 `DELETE` 都是 204，没有 body。作品不在上线状态时 `PUT` 是 404。

列表按最近一次访问排序，最新的在前，每一项只带 id，用 `/v2/catalog/works?ids=` 获取作品信息。全年龄站点要带 `content_limit=sfw`，这样用户在成人站看过的作品不会出现在它的页面上。记录保留 **90 天**，每个应用最多 **500** 条，超出的旧记录会被删掉。

`scope=all` 按作品合并所有应用的记录。读要同时满足两件事：令牌带 `history:read`，并且用户在 `/v2/me/privacy` 把 `browsing_history_sharing` 设成了 `shared`。缺前者是 `403 SCOPE_REQUIRED`，缺后者是 `403 BROWSING_HISTORY_NOT_SHARED`。删除带 `scope=all` 时两者都不需要。

用户在 `/v2/me/privacy` 把 `browsing_history` 设成 `off`，会立刻删掉所有应用的浏览记录；之后 `PUT` 仍然是 204，但服务器上什么都不存。站点可以读 `/v2/me/privacy` 来决定要不要显示「最近浏览」。第三方应用只能把这两个开关往更私密的方向改（关闭记录、取消共享），反过来改是 `422`，reason 为 `NOT_PERMITTED`。

关闭记录和 `DELETE /v2/me/history?scope=all` 都会推进 `/v2/me/privacy` 的 `browsing_history_cleared_at`：所有应用都要删掉这个时间及以前的浏览记录，包括站点存在自己库里的那些，见[下一节](#site-history)。

## 站点自己的浏览记录

```http
GET /v2/browsing-history/changes
```

`/v2/me/history` 只收目录里的作品。话题、资源这类站点自己的东西，浏览记录存在站点自己的数据库里：只有站点知道它们还在不在、谁能看。中央只管两条每个站点都得守的规则：

- 用户关闭了浏览记录，哪个站点都不留。
- 用户清空所有应用的浏览记录（`DELETE /v2/me/history?scope=all`，在哪个站点点的都算），每个站点都清空。

做法分三处。

**记录。** 一条记录一行：用户 id（中央登录的用户 id）、对象 id、第一次和最近一次浏览时间、次数，`(用户, 对象)` 唯一，再建 `(用户, 最近浏览时间)` 索引。规则和 `/v2/me/history` 一致最省事：一分钟内重复只算一次，保留 90 天，每人最多 500 条。用户在页面上真正停留之后，由前端发请求记录（`fetch(…, { keepalive: true })`，失败就算了），不要在服务端渲染或预取时记。用户关闭了就不写：看下面同步到本地的开关，不要每次浏览都去问中央。

**展示。** 渲染「最近浏览」时，用用户令牌读一次 `/v2/me/privacy`。`browsing_history` 是 `off` 就显示为空；否则只显示 `last_viewed_at` 晚于 `browsing_history_cleared_at` 的条目（它是 `null` 时全部显示）。这样用户在别的站点刚清空，你的页面马上就不显示了，不用等同步。

**同步。** 定期拉 `/v2/browsing-history/changes`，按顺序处理每一条：

| 字段               | 怎么处理                                                                          |
| ------------------ | --------------------------------------------------------------------------------- |
| `browsing_history` | `off`：删掉这个用户的全部记录，并在本地记下「关闭」，此后不再记录。`on`：恢复记录 |
| `cleared_at`       | 删掉这个用户最近浏览时间不晚于它的记录                                            |

每个账号只出现一次，位置是它最近一次变化，内容是它的当前状态，所以同一条处理两遍结果不变。第一次不带 `cursor`，从头读完，所有关闭过或清空过的账号都在里面；不在流里的账号就是开着的、也没清空过。之后**原样传回上一次收到的 `next_cursor`**，并把它存下来。`next_cursor` 只在满页时给，所以末尾那页不满时，下次从上一个游标起会再读一遍，按上面的规则处理不会出错。变化在提交五秒后才出现在流里。每分钟拉一次就够了：展示已经靠 `/v2/me/privacy` 即时生效，同步只是把数据真正删掉。

这个面只收**应用密钥**，在 `catalog:read` 之外还要运营方授予的 `history_changes:read`。这个 scope 不能在控制台自助勾选，因为它列出了谁在什么时候关闭或清空了浏览记录。用户令牌来是 `403 SCOPE_REQUIRED`，不要把它当成令牌过期去刷新。

还有三件事：

- 用户在你的站点关闭浏览记录：照常 `PATCH /v2/me/privacy`，同时立刻删掉本地记录、记下关闭，不必等同步。
- 用户在你的站点清空：只清本站，就直接删本地记录（作品的部分用 `DELETE /v2/me/history`）。要清空所有站点，就调 `DELETE /v2/me/history?scope=all`，别的站点会从这个流里收到。
- 注销的账号不在这个流里。按登录服务的已注销账号流（`GET https://account.nextmoe.com/api/v1/users/deleted`，client Basic auth）清理。

`cleared_at` 用的是中央的时钟。两边都用 NTP 校时就行，差几秒没有影响。

## 云存档

```http
GET    /v2/me/saves
GET    /v2/me/saves/{work_id}
DELETE /v2/me/saves/{work_id}
GET    /v2/me/saves/{work_id}/versions
POST   /v2/me/saves/{work_id}/versions
POST   /v2/me/saves/{work_id}/versions/{version_id}/complete
GET    /v2/me/saves/{work_id}/versions/{version_id}/download
DELETE /v2/me/saves/{work_id}/versions/{version_id}
PUT    /v2/me/saves/{work_id}/head
```

只对第一方站点应用开放，不需要 scope；其他应用是 403。存档只有本人能取，没有公开面。

一个版本是一个 zip。上传分三步：`POST …/versions` 报上大小、BLAKE3 和「从哪个版本玩下来的」（`parent_id`），拿到 `upload_url`；把 zip `PUT` 到那里，不带 `Authorization`；再 `POST …/complete`。完成之前它不算数，也不出现在任何列表里。

`state` 说明一个版本的位置：

- `head`：接着玩用的那一份。从 `head` 玩下来的新版本成为新的 `head`。
- `unsettled`：上传时 `head` 已经不是它的 `parent_id`，说明另一台设备也玩过。两份都留下，`head` 不变，由玩家选。从 `unsettled` 继续玩下来的版本接替它，一条分支只算一份。
- `past`：历史。

玩家选定后 `PUT …/head`，body 是 `{"version_id": "…"}`，所有 `unsettled` 随之变成 `past`。选当前的 `head` 也可以，意思是「就用这份」。这一步要带 `If-Match`，值取自 `GET /v2/me/saves/{work_id}` 的 `ETag`；412 表示玩家看到的画面已经过时，重新读、重新问。`head` 也可能是 `null`（目录里两部作品合并、又撤销之后），同样要问玩家。

上限：每个版本 32 MiB（`SAVE_TOO_LARGE`），每人合计 1 GiB（`SAVE_STORAGE_FULL`），不会替玩家删旧的腾位置。每部作品留最近 10 个版本，`head` 和 `unsettled` 不受此限；一部作品已有 10 个不能清掉的版本时，新的分支是 `SAVE_TOO_MANY_UNSETTLED`。

`complete` 本身可以重复调用，不要带 `Idempotency-Key`：带了的话，字节还没到时的那次 409 会被重放 24 小时。

## 我的发售月历

```http
GET /v2/me/calendar
```

这个人关注的会社名下的作品，窗口、参数和 `meta` 与 `/v2/catalog/calendar` 相同。不传 `olang` 表示全部语言，不传 `exclude_company_kind` 表示什么都不排除：人口已经是这个人自己选的，公开月历的缺省（日语、只要商业）会把关注的同人社团或中国会社藏掉。一个人一家都没关注，得到一个空窗口。

只要用户令牌，不需要 scope。不接受 `ids=`。`include=` 可以是 `titles,refs,intros,covers,companies,ratings,tags,credits`；`view=full` 是其中除 `credits` 以外的全部，`credits` 要点名才有。在集合面上，`titles` 选出 latin / localized，`covers` 选出给基础封面定级的两个封面位。完整的 `titles[]`、`covers[]`，以及 relations / releases / popularity / playtimes / series / platforms / screenshots / characters / engines / links，是单条记录的块，在 `/v2/catalog/works/{id}` 和它的子资源上；在这里要其中一块是 `400 UNKNOWN_INCLUDE`。

## 编辑能力

```http
GET /v2/me/edit-capabilities/{object}?entity_id=
```

编辑引擎对这个人算出的、每个字段的 `can_propose` / `can_review` / `would_automerge`。`object` 是 `work / company / character / release / tag / engine / series`，未知家族是 404。

这组答案不能挂在 `/v2/catalog/schemas/{object}` 上：那个面不看凭据，同一个 URL 不能按凭据变字段集。两个 URL 分开，用 `fields[].key` 对齐。作品与发行开了主人通道，要带 `entity_id=`；不带的话 `would_automerge` 回答的是类型级的问题，结果是 false。

编辑策略对所有第一方站点是同一套：任何人都能提案；作品与发行由审核者或 `catalog.edit.trusted` 持有者（编辑者）提交时立即生效，作品主人可审核自己作品上的提案；角色与共享词表（会社、标签、引擎、系列）的提案一律等审核。策略可在运行时调整，这里的答案总是当下生效的那一份。

答案已计入配额：`quota_tier` 是调用者的配额档位，`quota_exhausted` 为 true 时所有 `can_propose` 都是 false；编辑者用完当日免审直编额度后 `would_automerge` 变为 false，提交仍可，只是转为待审。`central` 为 true 表示令牌来自中央编辑站，它能查看、裁决、回滚任何站点上的提案。

要用户令牌，而且令牌必须绑在一个目录站点上，并带 `catalog:edit`。

## 编辑配额

```http
GET /v2/me/edit-quota
```

调用者所在的配额档位（`user` / `editor` / `reviewer`），以及三个计数项各自的 `limit` / `used` / `remaining`：

- `proposals`：滑动窗口内提交的提案数，立即生效的也算。用满后提交是 `429 QUOTA_EXCEEDED`。
- `direct_edits`：窗口内免审生效的编辑数。普通用户为 0；编辑者用满后提交照常，只是转为待审；审核者不设上限（`limit` 为 null）。
- `open_proposals`：仍待裁决的提案数，不按窗口。达到上限后提交是 `429 QUOTA_EXCEEDED`，直到有提案被裁决或撤回。

按人计，跨所有目录站点。上限是运行时配置，以这里返回的为准。要用户令牌，令牌须绑在目录站点上并带 `catalog:edit`。

## 认领

```http
GET    /v2/me/claims
POST   /v2/me/claims                 # 投稿一个认领
GET    /v2/me/claims/{id}
PATCH  /v2/me/claims/{id}            # 需要 If-Match
DELETE /v2/me/claims/{id}            # 只能删草稿
```

认领是把目录里的一条记录和你自己站点的条目绑起来。提交时可以带 `refs`（外部锚）或 `field_values`（向导里用户填的字段图）。

> [!NOTE]
> 带 `refs` 的提交如果命中了已存在的作品，会返回 `409` 而不是静默新建一条——这是防止你在目录里造出重复条目。先按 `refs=` 查一次，命中就走已有的那条。

## 编辑提案

```http
GET    /v2/me/proposals
POST   /v2/me/proposals              # 提一个修改
GET    /v2/me/proposals/{id}
PATCH  /v2/me/proposals/{id}         # 修改或撤回，需要 If-Match
POST   /v2/me/proposals/{id}/amendments   # 追加一条修正，需要 If-Match
POST   /v2/me/edit-images            # 提案里要用的图先传这里
```

提案是「我想把这个字段改成那个值」。可改哪些字段由 `GET /v2/catalog/schemas/{object}` 的 `fields` 给出。列表带 `include=patch`（2.27.0 起）时每一行都有 `patch` 与 `effective_patch`，与详情面一致，列表页不必逐条再读详情。提案与修订历史是**公开只读**的（`/v2/catalog/proposals`、`/v2/catalog/revisions`）——目录的每一次改动都留痕。

## 封面投票

```http
GET    /v2/me/cover-votes
PUT    /v2/me/cover-votes/{cover_id}
DELETE /v2/me/cover-votes/{cover_id}
```

封面项的 `id` 在 `GET /v2/catalog/works/{id}/covers` 里——每个能被投票的东西都在读面上有地址，这是硬性设计约束的一个具体例子。

## 资讯投稿

```http
GET    /v2/me/news
POST   /v2/me/news                   # 投稿
GET    /v2/me/news/{id}
PATCH  /v2/me/news/{id}              # 编辑或撤回
POST   /v2/me/news-images            # 上传横幅，返回 banner_hash 用的 hash
```

横幅（封面图）只能来自 `POST /v2/me/news-images`（multipart 的 `file`，JPEG / PNG / WebP）：把它返回的 `hash` 填进 `banner_hash`。用别处上传得到的 hash 会被拒为 `422`（`/banner_hash`，`UNKNOWN_REFERENCE`）——资讯横幅由资讯站点自己的图床身份续期，挂在别的站点名下的图大约一年后会被回收。

不指定源时投到社区源 `community`：任何登录用户都能投，稿件落在 `pending`，版主发布后才出现在公开的 `/v2/news`；滑动窗口内用完 `catalog.news_submissions_per_day` 的账号是 `429 QUOTA_EXCEEDED`。替合作源投稿时，这个源必须绑定在你的账号上并且处于启用状态；稿件落在 `pending`，受信任的源直接 `published`。

## 审核面

评分的删除与收藏夹的审核不在这一节：[评分与游玩记录 · 版主删除](/docs/play-records#moderation)、[收藏夹 · 审核](/docs/folders#moderation)。

`/v2/moderation/*` 是给**有审核权的用户**用的，同样是用户令牌，能不能看见由那个用户在对应站点上的权限决定。下面这一组还要 `catalog:edit`。

```http
GET  /v2/moderation/claims                     # 认领队列
POST /v2/moderation/claims/{id}/decisions      # 通过 / 拒绝，需要 If-Match
GET  /v2/moderation/proposals                  # 提案队列
POST /v2/moderation/proposals/{id}/decisions   # 需要 If-Match
POST /v2/moderation/reverts                    # 回退到某个修订
GET  /v2/moderation/snapshots/{object}/{id}    # 当前编辑快照
```

每个租户只能看见和决定自己站点的东西，跨租户操作是 `403 TENANT_MISMATCH`。

## 写操作的两个必修课

### If-Match：不是可选的礼貌

`PATCH /v2/me/claims/{id}`、`PATCH /v2/me/proposals/{id}`、`POST /v2/me/proposals/{id}/amendments` 与两个 `moderation` 决策面都**要求** `If-Match`。流程固定是「GET 拿 `ETag` → 带着它写」：

```javascript
const res = await fetch(url, { headers: auth })
const etag = res.headers.get('ETag')
const current = await res.json()

const write = await fetch(url, {
  method: 'PATCH',
  headers: { ...auth, 'If-Match': etag, 'Content-Type': 'application/json' },
  body: JSON.stringify(patch)
})
// 412 = 有人在你读之后改过：重新 GET，合并，再写一次
```

### Idempotency-Key：网络超时不该写两条

所有 `POST` 都支持 `Idempotency-Key`。同一身份、同一路径、同一个 key 的重复请求会重放首次结果（保留 24 小时）。key 请用 UUID 之类的一次性值，并且**同一个 key 只配同一个 body**——body 不同是 `409 IDEMPOTENCY_KEY_REUSED`；首个请求还没处理完就重试是 `409 IDEMPOTENCY_REQUEST_IN_PROGRESS`，写操作不会被执行两遍，稍等用同一个 key 重试即可。

- [拿用户令牌](/docs/authentication) — 授权码 + PKCE 的四步，以及刷新令牌的注意事项。
- [错误处理](/docs/errors) — 412 / 428 / 409 分别意味着什么，该怎么恢复。

---
本页来源 · NextMoe 开发者平台 · https://developer.nextmoe.dev/docs/user-data
