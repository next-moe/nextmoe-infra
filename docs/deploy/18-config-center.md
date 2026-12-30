# 18 · 配置中心(运行期可调项)

> 你在这里:某个开关或阈值要改(比如关闭上传、把 trust 从 shadow 切到 live),不想改面板再重部署。
> 本篇说明配置中心管什么、值从哪来、怎么改、改了怎么验证。环境变量全集仍在
> [15-environment](./15-environment.md);配置中心是它之上的**运行期一层**,不是替代。

## 18.0 一句话模型

每个可调项是代码里声明的一个**键**(`internal/platform/settings/keys`),有类型、默认值、范围和说明。
进程内的生效值按三层解析,后者压前者:

| 层 | 载体 | 何时生效 | 谁能改 |
|---|---|---|---|
| 1. 代码默认 | `keys.go` 里的声明 | 编译期 | 改代码 + 部署 |
| 2. 环境变量地板 | 键声明的 `EnvVar`(和 15-environment 里的同名变量) | 进程启动时读一次 | 面板 / compose + 重部署 |
| 3. 数据库覆盖值 | 主库 `kun_galgame_infra` 的 `setting_overrides` | 写入后 30 秒内所有服务生效(oauth / image / artifact 经 Redis 推送为毫秒级) | 控制台 `/settings`,需 `settings.write` |

第 3 层有两种行:**平台行**(所有服务读的那一份)和**站点行**(`scope=site:<sites.id>`,只对声明了
「可按站点覆盖」的键存在)。自 W3-c 起站点行也进程内生效:`keys.X.Get()` 仍只看平台行,
`keys.X.ForSite(siteID)` 有站点行时返回站点值、否则退回平台生效值。

读取是进程内原子指针,请求路径零网络;每个服务每 30 秒向主库拉一次平台行与站点行(各几十行),
两批都取到才一起应用——站点查询失败时整份沿用上一份快照。
刷新失败沿用上一份;启动时连续失败则只带 1+2 两层运行并打 `settings: initial load failed` 的
ERROR 日志。数据库里的一行若类型不符、越界或枚举外,会被忽略并退回 2/1 层,日志有 WARN。

**边界**:本篇 18.0–18.8 的键只收运行期可调项(开关、阈值、TTL、配额),30 秒内热生效。环境变量
与密钥(S3 keys、client secret、bucket、aff 模板……)走同一个控制台的另一层——启动时读取的加密
存储,见 [18.9](#189-环境变量与密钥启动期存储)。只有**启动接线**(数据库连接与主密钥)和**拓扑**
(各服务的 host/port、`KUN_ENV`)永远留在 compose / Dokploy。

## 18.1 现有键

| 域 | 键数 | 来源 |
|---|---|---|
| `platform` | 2 | W2,站点契约 |
| `auth` | 9 | W1 1 + W3-a 8 |
| `image` | 5 | W1 1 + W3-b 4(GC) |
| `artifact` | 9 | W1 8 + W3-b 1(GC) |
| `trust` | 11 | W1 4 + W3-a 7 |
| `ai` | 6 | W1 3 + W3-a 1 + W3-b 2(模型名) |
| `store` | 7 | W1 1 + W3-b 6(价格面) |
| `apiv2` / `catalog` / `community` / `developer` | 4 / 7 / 7 / 4 | W3-a 新域;`developer` 2026-12-29 加 2(分享图限额) |
| `jobs` | 32 | W2,16 任务 × 2 |
| `app` | 3 | 2026-10-21,一方原生 App 的产品参数(只下发给该 App,见 18.8) |

全目录以控制台 `/settings` 为准——**注册表即界面**,每个键的类型、范围与中英文说明都在
`internal/platform/settings/keys` 的声明里(`keys.go` = platform + W1,`policy.go` = W3-a,
`boot.go` = W3-b,`jobs.go` = 任务表)。下面只展开 platform 与 W1 的详表,W3 两批列到键名。

### 平台策略(`platform`,W2)

没有环境变量地板;没有仓内消费者——它们是下发给各站点的契约,读面见 18.7。

| 键 | 类型 | 默认 | 公开 | 可按站点覆盖 | 站点必须做什么 |
|---|---|---|---|---|---|
| `platform.read_only` | bool | false | 是 | 是 | 拒绝一切写操作并展示提示;为整机搬迁的只读窗口准备 |
| `platform.notice` | string(≤ 500,单行) | 空 | 是 | 是 | 页面顶部展示这行公告 |

### 运行期可调项(W1,18 个)

`image.upload_enabled` 与 `artifact.upload_enabled` 同时是**公开键**(随读面下发,站点据此隐藏上传入口),
自 W3-c 起也**可按站点覆盖**并按调用站执法:image 上传门与 artifact 三个上传入口按 client 绑定的
站点读 `ForSite`,未绑定站点的 client 用平台值。image 的上传门排在鉴权之后——未认证请求在上传
关闭时回的是 401,不再是 503(认证过的仍是 503)。

| 键 | 类型 | 默认 | 环境变量地板 | 生效位置 |
|---|---|---|---|---|
| `auth.verification_code_ttl_minutes` | int 1..1440 | 15 | `KUN_AUTH_VERIFICATION_CODE_TTL_MINUTES` | oauth 注册/改邮箱验证码 |
| `image.upload_enabled` | bool | false | `KUN_IMAGE_UPLOAD_ENABLED` | image `POST /image/upload`(关闭时 503) |
| `artifact.upload_enabled` | bool | false | `KUN_ARTIFACT_UPLOAD_ENABLED` | artifact 上传/续传/完成三个入口 |
| `artifact.multipart_threshold_bytes` | int | 52428800 | `KUN_ARTIFACT_MULTIPART_THRESHOLD` | 超过此大小走分片 |
| `artifact.part_size_bytes` | int ≥ 5 MiB | 16777216 | `KUN_ARTIFACT_PART_SIZE` | 分片大小 |
| `artifact.presign_upload_ttl_seconds` | int | 3600 | `KUN_ARTIFACT_PRESIGN_UPLOAD_TTL_SECONDS` | 上传预签名有效期 |
| `artifact.presign_download_ttl_seconds` | int | 86400 | `KUN_ARTIFACT_PRESIGN_DOWNLOAD_TTL_SECONDS` | 下载预签名有效期 |
| `artifact.orphan_ttl_hours` | int | 24 | `KUN_ARTIFACT_ORPHAN_TTL_HOURS` | `artifact-gc` 孤儿上传回收 |
| `artifact.softdelete_ttl_hours` | int | 168 | `KUN_ARTIFACT_SOFTDELETE_TTL_HOURS` | `artifact-gc` 软删物理回收 |
| `artifact.reclaim_min_idle_seconds` | int | 3600 | `KUN_ARTIFACT_RECLAIM_MIN_IDLE_SECONDS` | 控制台回收文件的最小空闲时长 |
| `trust.scan_enabled` | bool | false | `KUN_TRUST_SCAN_ENABLED` | community 异步扫描是否发往 trust |
| `trust.check_enabled` | bool | false | `KUN_TRUST_CHECK_ENABLED` | community 同步词表门 |
| `trust.scan_mode` | enum shadow / live | shadow | `KUN_TRUST_SCAN_MODE` | trust 平台默认执法姿态(站点策略可再覆盖) |
| `trust.scan_sample_rate` | float 0..0.05 | 0 | `KUN_TRUST_SCAN_SAMPLE_RATE` | trust 平台默认抽检比例 |
| `ai.escalate_threshold` | float 0..1 | 0.4 | `KUN_AI_ESCALATE_THRESHOLD` | Tier1 → Tier2 升级阈值 |
| `ai.negative_sample_rate` | float 0..1 | 0.05 | `KUN_AI_NEGATIVE_SAMPLE_RATE` | 阴性抽样比例 |
| `ai.force_escalate` | 列表,每项 `site:kind` | 空 | `KUN_AI_FORCE_ESCALATE`(逗号分隔) | 强制升级的 (站点, 内容类型) 对 |
| `store.link_quota_per_client` | int | 5000 | `KUN_STORE_LINK_QUOTA_PER_CLIENT` | 每个调用站可铸链的商品数上限 |

单位写在键名里,环境变量的写法与迁入前完全一致。

### 请求路径策略(W3-a,35 个)

原代码常量收编,无环境变量地板、无公开/站点覆盖;改了 30 秒内在请求路径生效:

- `apiv2.*`:`default_rate_per_minute` / `default_quota_per_day`(用户令牌,按人) / `anon_rate_per_minute` / `anon_quota_per_day`(无凭证,按 IPv4 地址或 IPv6 /64;2026-10-11 拆出,此前匿名与用户令牌共用前两个键) / `auth_fail_per_minute` / `auth_fail_block_seconds`
- `auth.*`:`ip_rate_per_minute` / `token_endpoint_rate_per_minute` / `strict_rate_per_minute` / `allowed_email_domains` / `verification_resend_cooldown_seconds` / `register_gift_points` / `name_change_cost`(公开,随读面下发给站点展示改名价格)
- `trust.*`:`report_rate_window_minutes` / `report_rate_max_per_window` / `aggregate_threshold` / `new_account_age_days` / `new_account_reporter_weight` / `policy_cache_ttl_seconds` / `term_cache_ttl_seconds`
- `ai.moderate_max_tokens`
- `community.*`:`sandbox_max_links` / `sandbox_max_images` / `sandbox_max_mentions` / `sandbox_max_topics_per_day` / `sandbox_max_replies_per_day` / `sandbox_window_hours` / `flag_hide_threshold`
- `catalog.*`:`totals_cache_ttl_seconds` / `merge_cooling_off_hours` / `merge_undo_window_days` / `deletion_cooling_off_hours` / `split_requests_per_day` / `split_requests_per_day_editor` / `split_requests_per_day_reviewer` / `discussion_posts_per_hour` / `write_quota_window_hours` / `claim_writes_per_day` / `claim_writes_per_day_trusted` / `proposals_per_day` / `proposals_per_day_editor` / `proposals_per_day_reviewer` / `direct_edits_per_day_editor` / `open_proposals_max_user` / `open_proposals_max_editor` / `open_proposals_max_reviewer`(2026-10-19 按用户/编辑者/审核者分档,取代 `proposals_per_day_trusted`) / `news_submissions_per_day` / `news_image_uploads_per_day` / `edit_merge_reward` / `edit_merge_reward_window_days`(2026-10-20 编辑奖励统一由 infra 发放) / `deletion_cooling_off_hours` / `deletion_requests_per_day` / `deletion_requests_per_day_editor` / `deletion_requests_per_day_reviewer`(2026-10-21 删除请求)
- `developer.*`:`credential_cache_ttl_seconds` / `credential_cache_negative_ttl_seconds` / `og_renders_per_minute` / `og_renders_per_day`(2026-12-29,每个应用的分享图限额,见 [developer-platform/11](../developer-platform/11-share-card-keys.md))

### 启动期旋钮收编(W3-b,13 个)

原 `pkg/config` 字段迁入,六个键保留原环境变量作地板
(`KUN_STORE_PRICE_ENABLED` / `_USER_AGENT` / `_STEAM_REGIONS` / `_DLSITE_CURRENCIES`、
`KUN_AI_UPSTREAM_MODEL` / `KUN_AI_OMNI_MODEL`),其余无地板:

- `image.gc_*`:`cold_after_days` / `softdelete_after_days` / `harddelete_after_days` / `max_per_run`(image-gc 任务开跑时读)
- `artifact.gc_max_per_run`(artifact-gc 任务开跑时读)
- `store.price_*`:`enabled`(总开关,关闭时报价请求 503、后台刷新跳过)/ `user_agent` / `steam_regions` / `dlsite_currencies` / `wait_on_miss_ms` / `fresh_for_hours`
- ~~`ai.upstream_model` / `ai.omni_model`~~:2026-10-28 移除。审核用的模型改由 LLM 网关的场景(`ai.moderation.llm` / `ai.moderation.omni`)决定,在 LLM 网关后台里改。2026-12-10 网关拆为独立服务(`KunMoe/nextmoe-ai-geteway`),这两个变量不再有读者。

**例外:`store.price_steam_regions` 与 `store.price_dlsite_currencies` 在 catalog 启动时读一次**,
改了要重启 catalog 才生效(fetcher 构造期定型);其余 93 个键都是使用时读。

### 后台任务(`jobs`,W2,16 × 2)

oauth 上的调度器(`internal/jobs`)每个任务两把键,没有环境变量地板,默认值就是迁入前 `all.go`
里写死的时刻;详见 18.6。

| 任务 | `jobs.<n>.enabled` 默认 | `jobs.<n>.schedule` 默认 |
|---|---|---|
| `image-gc` | true | `daily@03:30` |
| `galgame-image-refping` | true | `daily@04:00` |
| `catalog-image-refping` | true | `daily@04:15` |
| `news-image-refping` | true | `daily@04:20` |
| `user-avatar-refping` | true | `daily@04:30` |
| `image-ref-audit` | true | `daily@04:45` |
| `catalog-merge-stragglers` | true | `daily@21:40` |
| `catalog-merge-requests` | true | `every:1h` |
| `catalog-deletion-requests` | true | `every:1h` |
| `catalog-split-requests` | true | `every:1h` |
| `catalog-edit-rewards` | true | `every:15m` |
| `catalog-tag-parents` | true | `daily@21:20` |
| `artifact-gc` | true | `daily@05:30` |
| `prune-developer-usage` | true | `daily@06:00` |
| `ymgal-news-poll` | true | `every:10m` |
| `ymgal-news-sweep` | true | `daily@04:05` |
| `hihyou-weekly-poll` | true | `daily@13:00` |
| `store-stats-sync` | true | `every:1h` |
| `store-stats-resync` | true | `daily@05:10` |
| `news-moderate` | true | `every:5m` |

键名里的 `<n>` 是任务名把 `-` 换成 `_`(`jobs.image_gc.schedule`)。

## 18.2 怎么改

控制台 `admin.nextmoe.dev` → 侧栏「配置中心」(`/settings`)。页面按域列出全部键:生效值、来源
(`已覆盖` = 有数据库行;`默认` = 无行)、环境变量名、备注与最后修改人。持有 `settings.write`
(默认只有 ren;可在权限矩阵委派给 admin)的人可「编辑」或「撤销覆盖」,每次变更记审计
(旧值 → 新值 + 备注),页面底部可见。

页面顶部的「作用域」默认是「平台(全局)」;选中某个站点后只列出可按站点覆盖的键,来源多一种
`站点覆盖`,没有站点行的键显示它继承的平台生效值。站点行自 W3-c 起与平台行同样进程内生效
(上传两开关按调用站执法)并同样触发推送/轮询刷新,也继续喂 18.7 的读面。

页面显示的「来源」不含环境变量:oauth 进程看不见其他容器的环境。所以当某键显示「默认」而所属
服务的 compose 里仍设着同名变量时,该服务实际用的是变量值。真值看 18.3。

API(供脚本):
```
GET    /api/v1/admin/settings                总览(domains[].keys[]:key/kind/default/effective/source/override/site_scoped/public)
GET    /api/v1/admin/settings?site=<id>      某站点的总览(只含可按站点覆盖的键;source 可为 site;inherited = 平台生效值)
GET    /api/v1/admin/settings/audit?limit=   最近变更(含 scope_kind / scope_id)
PUT    /api/v1/admin/settings/{key}[?site=]  {"value": <json>, "note": "...", "version": <上次看到的 version,可选>}
DELETE /api/v1/admin/settings/{key}?note=[&site=]   撤销覆盖
```
`version` 不符返回 409;类型/范围/枚举不符返回 400 并带原因;对不可按站点覆盖的键带 `site` 写入返回
400「该配置不支持按站点覆盖」;`site` 不存在返回 404。

## 18.3 怎么验证真的生效了

每个服务启动时打一行 `settings: loaded keys=86 overrides=N env_floor=M site_overrides=K`,之后每当
某键的值或来源变化打一行 `settings: applied key=... value=... source=db|env|default`;站点行的增删改
打 `settings: site override applied|removed key=... site=...`。改完值后 30 秒内在目标服务的
容器日志里应看到对应的 `applied` 行;没看到 = 该服务没连上主库或没启动分发器,先查它的启动日志。

```bash
docker logs --since 2m <container> 2>&1 | rg 'settings: (loaded|applied|initial load failed)'
```

## 18.4 首次上线顺序(从环境变量迁过来)

1. 主库先建表:`go run ./cmd/migrate`(`setting_overrides` / `setting_audit_logs`;部署不会自动跑)。
2. 部署。此时所有键仍由 compose 里的环境变量地板决定,行为不变。
3. 在控制台把 compose 里现设的值写成数据库行(至少 `image.upload_enabled` /
   `artifact.upload_enabled` / `trust.scan_enabled` / `trust.check_enabled` = true,以及面板上
   设过的 `trust.scan_mode` / `trust.scan_sample_rate` / `ai.*`)。
4. 确认各服务日志出现 `applied ... source=db` 后,再从 compose 拔掉这些环境变量行。**先建行再拔
   env**,反过来会有一段上传被关闭的窗口。

生产已于 2026-09-03 走完这四步(W3-e):控制台建了 7 行(上传两开关 / trust 三键 /
`ai.force_escalate` / `store.link_quota_per_client`),`docker-compose.prod.yml` 里这 7 键的
env 行已拔。此后删掉某行 DB 值,回落的是**代码默认**(不再有 env 地板)。

## 18.5 怎么新增一个键

1. 在 `internal/platform/settings/keys` 里对应域的文件声明(App 的键在 `keys/app.go`,另需把 client_id
   映射到该 App 的键列表,见 18.8)(`settings.Bool/Int/Float/String/Enum/StringList`),
   给默认值、范围/枚举、中英说明;要保留环境变量地板就填 `EnvVar`;要随读面下发给站点就标 `Public`,
   允许站点单独覆盖就标 `SiteScoped`(两者都是契约,加了就不能撤)。新的定时任务不在这里声明,
   而是在 `keys/jobs.go` 的表里加一行(见 18.6)。
2. 把它加进该域的 `Keys` 列表;`TestLiveRegistryIsWellFormed` 的 golden 表补一行。
3. 消费处在**使用时**读 `keys.X.Get()`(可按站点覆盖的键在知道调用站时读
   `keys.X.ForSite(siteID)`),不要在构造时读进结构体字段(那正是迁走的东西)。
4. 测试里用 `settings.Override(t, keys.X, v)` 注入,cleanup 自动还原。
5. 不需要迁移、不需要改控制台:注册表即界面。

不进运行期键的:环境变量与密钥(走 18.9)、一次性 cmd 工具专用的 `KUN_*`(它们仍直接读 env)。

## 18.6 后台任务的开关与时刻

调度器只跑在 oauth 上。每个任务的 `jobs.<n>.enabled` / `jobs.<n>.schedule` 由调度循环每 30 秒重读:
改了 `schedule`,下一次触发时刻按新值重算;`enabled=false` 到点时跳过并记一行
`jobs: skipped, disabled`,再前进到下一个时刻;控制台「立即运行」不看 `enabled`。

`schedule` 只有两种写法:`daily@HH:MM`(进程本地时间,生产容器是 UTC)与 `every:<N>m` / `every:<N>h`
(N ≥ 1 的整数)。控制台按这个正则拦截其它写法;直接改库写了坏值,该任务空转并打
`jobs: bad schedule` 的 ERROR,改回来即恢复。

新增一个定时任务:`internal/jobs/all.go` 里 `Register`,并在 `internal/platform/settings/keys/jobs.go`
的表里加 `{"<name>", "<默认 schedule>"}` 一行。漏了后者,进程启动即 panic,单元测试也会指名。

## 18.7 下发给站点的读面

`GET /api/v1/settings`(OAuth Client Basic Auth)返回调用方站点应遵守的全部公开键,带强 `ETag`,
`If-None-Match` 相同回 304。站点每 30–60 秒轮询,内存快照,失败沿用上一份。契约与参考客户端见
[docs/integration/oauth/14-settings.md](../integration/oauth/14-settings.md)。

读面报告的是 oauth 进程看到的值(数据库行,否则代码默认),看不见其它服务的环境变量地板——这也是
18.4「先建行再拔 env」的另一个理由。

## 18.8 下发给原生 App 的读面

一方原生 App 是公开客户端,没有 secret,读 `GET https://api.nextmoe.dev/v2/apps/{client_id}/settings`
(catalog 上,免凭证、走匿名 `/v2` 限额、带 ETag 与 304)。它返回该 client 所属站点的全部公开键(按站点覆盖,
与 18.7 的读面同值)加上为这个 App 声明的 `app.<app>.*` 键。App 的产品参数放进配置中心是所有者
2026-10-20 的决定;站点网页自己的产品开关仍留在站点。`app` 域的键不标 `Public`,所以不会出现在
18.7 给站点的读面里。契约与客户端行为见 [docs/app-settings/README.md](../app-settings/README.md)。

## 18.9 环境变量与密钥(启动期存储)

控制台 `/settings/env`。与运行期键不同,这一层是**进程启动时读一次**的:改了要重启对应服务。

### 18.9.1 一个变量的值从哪来

每个服务的 `config.LoadService("<服务名>")` 对每个变量按三层取值,前者压后者:

| 层 | 载体 | 说明 |
|---|---|---|
| 1. 环境变量 | compose `environment:` / Dokploy 面板 | 应急覆盖;非空即生效 |
| 2. 配置中心 | 主库 `config_secrets`,AES-256-GCM,主密钥 `KUN_CONFIG_KEK` | 作用域为某个服务的行压过「全部服务」的行 |
| 3. 代码默认 | `pkg/config/config.go` | |

注意顺序和运行期键**相反**:这里环境变量优先,所以 Dokploy 里残留的旧值会挡住配置中心——控制台会把它
标成「面板值覆盖了配置中心」。服务名(=compose 服务名)决定读哪些作用域;`cmd/migrate` 是 `migrate`,
其余一次性 cmd 工具是 `tools`。

变量分三类,由名字决定:

- **启动接线**:`KUN_PG_*`、`*_PG_*`、`KUN_CONFIG_KEK`——读配置中心之前就要用,只能在 compose / Dokploy。
  等于代码默认值也要在 compose 里写出来:主机上的 root cron 用 `docker inspect` 读容器环境来拼 DSN,
  2026-11-16 删掉这些字面量后,这类 cron 全部静默失败。邮件的 `HOST`/`PORT`/`ACCOUNT` 同理(告警脚本读 oauth 容器)。
- **拓扑**:`*_HOST`、`*_PORT`、`KUN_ENV`——随部署在 compose 里评审,控制台只读。
- **其余都可存储**。名字含 `SECRET` / `PASSWORD` / `TOKEN` / `KEK` / `_KEY` / `_KEYS` 的是**密钥**:
  控制台与上报只出现指纹(以主密钥为键的 HMAC 前 12 位)和末尾 4 位,审计只记指纹;其余变量明文显示。
  分类按名字、默认从严,新加的变量不用登记。

### 18.9.2 每个服务都会上报自己读到了什么

服务启动时把它解析到的**每一个**变量(值或指纹、来源)写进 `config_boot_snapshots`,连同「容器里有、
但没有代码读取」的变量(多半是消费者删了或名字拼错)。控制台据此列出全部变量——包括一直用代码默认值、
在别处根本看不到的那些——并标出四种问题:

| 标记 | 含义 | 怎么办 |
|---|---|---|
| 面板值可删除 | 环境变量与存储值一致 | 从 Dokploy 删掉,重部署 |
| 面板值覆盖了配置中心 | 两者不一致,环境变量生效 | 确认哪个对,删面板值或改存储值 |
| 待重启生效 | 存储值在该服务启动后改过 | 重启该服务 |
| 服务缺少主密钥 | 该服务启动时没有 `KUN_CONFIG_KEK` | 补上主密钥 |

服务路径(`internal/` 与各服务的 `cmd/`)不许直接 `os.Getenv`,`TestServicesReadEnvironmentThroughConfig`
会拦;要读新变量用 `config.Env`(或在 `config.go` 里加字段),否则它不会出现在控制台。

快照每个服务只留最近一次启动,所以控制台看不出「上次有值、这次没了」。这件事由宿主机的
`config-watch` cron 每小时检查(`scripts/prod-cron/config-watch`):它记住每个曾经有值的
`服务|变量`,一旦某次启动后变成没值就发 `[CONFIG]` 告警,直到补回为止。2026-11-16 面板瘦身时
agent 的 `KUN_AGENT_CLIENT_ID` 既没导入存储也不在保留清单里,萌萌点扣费因此停了两天才被发现。
有意删除一个变量时,把它那一行从 `/root/config-watch/state/seen-set` 删掉。

### 18.9.3 Dokploy 里最终只剩

| 变量 | 为什么 |
|---|---|
| `POSTGRES_USER` / `POSTGRES_PASSWORD` | 连上主库才能读配置中心;postgres 容器也读它 |
| `KUN_CONFIG_KEK` | 打开配置中心的钥匙(infra 与 agent 两个项目都要) |
| `MINIO_ROOT_USER` / `MINIO_ROOT_PASSWORD` | minio 容器自己读 |
| `KUN_CHAT_CENTRIFUGO_API_KEY` / `KUN_CHAT_REALTIME_TOKEN_SECRET` | centrifugo 容器以自己的变量名读,导入工具会跳过它们 |
| `NUXT_OAUTH_CLIENT_SECRET`(及 `NUXT_PUBLIC_OAUTH_CLIENT_ID`) | admin 是 Nuxt,不读配置中心 |

`KUN_LLM_KEK`、`KUN_OIDC_KEY_ENC_KEY` 本身也是主密钥,但用 `KUN_CONFIG_KEK` 封存后安全性不变(拿到库
没有主密钥打不开;两者都拿到则一切都已失守),所以也进配置中心。

**安全边界**:每个持有 `KUN_CONFIG_KEK` 的服务都能打开每一行;这与它们今天共用同一个 Postgres 超级用户
是同一个边界。异地备份(R2)里只有密文;`refresh-dev-db` 的脱敏会清空这三张表,开发机拿不到生产密钥。
本地开发默认不设 `KUN_CONFIG_KEK`,存储层关闭,只用环境变量与默认值。

### 18.9.4 从 Dokploy 迁过来(一次性)

顺序同 18.4:**先存入、核对一致,再从面板删**。反过来会有一段服务拿到空密钥的窗口。

1. 生成主密钥 `openssl rand -base64 32`,在 infra 与 agent 两个 Dokploy 项目里都加上
   `KUN_CONFIG_KEK`,重部署(`migrate` 会建出三张表;此时一切仍来自面板,行为不变)。
2. 在主机上把正在运行的容器原样导入。工具从 `docker inspect` 读每个容器的环境:所有 Go 容器取值都相同的
   变量存成「全部服务」,其余按容器各存一行——不会把某个服务原本为空的值填上。先 dry-run 看计划,
   再加 `-apply`:

   ```bash
   PROJ=kun-visual-novel-infra-vqvqbc
   dump_env "${PROJ}-oauth-1"          # catalog-cutover-runbook §6.0 的配方
   NONSECRET=KUN_IMAGE_S3_ENDPOINT,KUN_IMAGE_S3_REGION,KUN_IMAGE_S3_BUCKET,KUN_IMAGE_S3_FORCE_PATH_STYLE,\
   KUN_IMAGE_CLIENT_ID,KUN_GALGAME_IMAGE_CLIENT_ID,KUN_CATALOG_CLIENT_ID,KUN_CATALOG_IMAGE_CLIENT_ID,\
   KUN_CATALOG_COMMUNITY_CLIENT_ID,KUN_CHAT_IMAGE_CLIENT_ID,KUN_NEWS_IMAGE_CLIENT_ID,KUN_TRUST_CLIENT_ID,\
   KUN_OIDC_SIGN_ASYMMETRIC,KUN_CATALOG_ACTIVITY_PUSH,KUN_DEV_PORTAL_CLIENT_IDS,KUN_YMGAL_CLIENT_ID,\
   KUN_FEDERATION_GOOGLE_CLIENT_ID,KUN_FEDERATION_GITHUB_CLIENT_ID,KUN_FEDERATION_HIKARINAGI_CLIENT_ID,\
   KUN_STORE_DLSITE_AFF_URL_TMPL_MANIAX,KUN_STORE_DLSITE_AFF_URL_TMPL_PRO,KUN_STORE_PRICE_DLSITE_BASE,\
   KUN_AI_UPSTREAM_BASE_URL,KUN_AI_UPSTREAM_MODEL,KUN_TELEMETRY_S3_ENDPOINT,KUN_TELEMETRY_S3_BUCKET
   sudo docker inspect $(sudo docker ps -q --filter label=com.docker.compose.project=$PROJ) \
     | sudo docker run -i --rm --network dokploy-network --env-file /tmp/x.env \
         ghcr.io/next-moe/infra-tools:latest config-secrets import -keys "$NONSECRET"
   # 核对计划后同一条命令加 -apply;agent 项目单独导入并加 -global=false
   sudo shred -u /tmp/x.env
   ```

3. 重部署,让服务带着存储值重新启动。控制台 `/settings/env` 筛「有问题」:迁过来的每个变量都应是
   「面板值可删除」,不应出现「面板值覆盖了配置中心」。
4. 从 Dokploy 删掉这些变量(18.9.3 那张表之外的全部),重部署。控制台里它们的来源变成「配置中心」、
   没有问题标记。
5. 之后的清理 PR 再把 compose 里对应的 `${VAR:-}` 行删掉;在那之前它们只是插值成空串。

生产已于 2026-11-16 走完这五步:导入 76 行(infra 72 + agent 4),Dokploy 只剩 18.9.3 那张表,
compose 里原来的位置换成了 `# in the config store: …` 行。

### 18.9.5 把一个作用域的值复制到另一个

`tools`(定时脚本里的 cmd 工具)也要用某个服务的密钥时,不要在控制台手填:
2026-12-11 `tools` 的 `KUN_CATALOG_IMAGE_CLIENT_ID` / `_SECRET` 被填成了另一个客户端,图片同步因此一直被拒。
用工具从已有的作用域复制,全程不显示值。环境文件的做法同 18.9.4;先看计划,再加 `-apply`:

```bash
config-secrets copy -from catalog -to tools -keys KUN_CATALOG_IMAGE_CLIENT_ID,KUN_CATALOG_IMAGE_CLIENT_SECRET
```


