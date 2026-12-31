// Face definitions and portal information architecture for the /docs reference.
//
// Split out of sync-specs.mjs when that file also grew the llms.txt / page-Markdown
// generators: this half is pure declaration (which prefix is which face, which
// credential it takes, which group each operation lands in), the other half is
// the machinery that reads the specs. Both generators import from here, so the
// reference pages and the LLM-facing text can never describe different faces.
//
// Wave R3 (2026-08-27) retired the five v1 faces (catalog, playtime, edit,
// news, store) with the code that served them, leaving v2 as the only
// first-party face; moyu, sticker and letmoe joined later as federated
// downstream faces, served by their own repos behind the same gateway.
// /v2/store is cut out of v2 as its own reference: a face owns the paths under
// its prefix unless a longer prefix on the same spec claims them.
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const __dirname = dirname(fileURLToPath(import.meta.url))
export const REPO_ROOT = join(__dirname, '..', '..', '..')

export const API_HOST = 'https://api.nextmoe.dev'

export const V2_SPEC = join(REPO_ROOT, 'docs/catalog/v2-openapi.yaml')
export const MOYU_SPEC = join(REPO_ROOT, 'docs/downstream/moyu-openapi.yaml')
export const STICKER_SPEC = join(
  REPO_ROOT,
  'docs/downstream/sticker-openapi.yaml'
)
export const LETMOE_SPEC = join(
  REPO_ROOT,
  'docs/downstream/letmoe-openapi.yaml'
)

export const PORTAL_URL = 'https://developer.nextmoe.dev'

// PR #168 (2026-09-08): the downstream faces take any valid key with no scope.
// There is no `moyu:read` / `sticker:read` — the strings do not exist and a mint
// asking for one is refused, so a read route must never print a scope. The
// scoped routes are the /file routes: moyu:files is operator-granted,
// letmoe:files is minted onto every key.
export const DOWNSTREAM_KEY_AUTH = {
  kind: 'api_key',
  curl: 'Authorization: Bearer nmk_live_<YOUR_KEY>',
  display: 'Authorization: Bearer nmk_live_…',
  note: '任意有效 v2 应用密钥即可,无需任何 scope'
}

const MOYU_FILE_PATH = '/v2/moyu/resources/{id}/file'
const LETMOE_FILE_PATH = '/v2/letmoe/resources/{id}/file'

// A face is a path prefix plus the credential that prefix accepts. The spec
// itself carries neither: OpenAPI security schemes are not emitted by the
// public gen target, and scope lives in prose. Both are derived here, from the
// prefix and the method, and they are the only place the reference pages learn
// which credential to print.
//
// specUrl is the face's live machine-readable contract, listed in llms.txt and
// on the docs pages.
export const FACES = [
  {
    key: 'v2',
    label: 'API v2',
    name: 'Public API v2',
    file: V2_SPEC,
    prefix: '/v2',
    specUrl: `${API_HOST}/v2/catalog/openapi.json`,
    scope: (method, path) => {
      if (!path) return 'catalog:read'
      // The scoped family on /v2/me, both answering from the caller's folders:
      // reads take either folder scope, every other method takes folder:write.
      if (path.startsWith('/v2/me/folders') || path === '/v2/me/works') {
        return method === 'get' ? 'folder:read 或 folder:write' : 'folder:write'
      }
      if (path.startsWith('/v2/me/') || path.startsWith('/v2/moderation/'))
        return ''
      if (
        path.startsWith('/v2/problems') ||
        path.startsWith('/v2/vocabularies') ||
        path.startsWith('/v2/news') ||
        path === '/v2/catalog/stats' ||
        path.startsWith('/v2/catalog/schemas/')
      ) {
        return ''
      }
      if (path === '/v2/catalog/claim-events')
        return 'catalog:read + claim_events:read'
      if (path === '/v2/folders/holders')
        return 'catalog:read + folder_holders:read'
      if (path === '/v2/browsing-history/changes')
        return 'catalog:read + history_changes:read'
      return 'catalog:read'
    },
    auth: {
      kind: 'api_key',
      curl: 'Authorization: Bearer nmk_live_<YOUR_KEY>',
      display: 'Authorization: Bearer nmk_live_…',
      note: 'v2 应用密钥,门户自助铸造,无需申请'
    },
    autoGroups: [
      { key: 'meta', label: '注册表', match: /^\/v2\/(problems|vocabularies)/ },
      { key: 'catalog', label: '目录', match: /^\/v2\/catalog/ },
      { key: 'news', label: '资讯', match: /^\/v2\/news/ },
      { key: 'folders', label: '公开收藏夹', match: /^\/v2\/folders/ },
      { key: 'ratings', label: '公开评分', match: /^\/v2\/ratings/ },
      {
        key: 'work-records',
        label: '公开游玩记录与关注',
        match: /^\/v2\/(work-records|followed-companies)/
      },
      {
        key: 'browsing-history',
        label: '浏览记录同步',
        match: /^\/v2\/browsing-history/
      },
      { key: 'me', label: '我的', match: /^\/v2\/me/ },
      { key: 'moderation', label: '审核', match: /^\/v2\/moderation/ }
    ],
    notes: [
      '正式公开：形状按 additive-only 演进，删除与改名由 CI 的 oasdiff 门拦下。第三方在门户自助铸 nmk_ 密钥即可调用，不需要申请。',
      '/v2/catalog 只读面（claim-events 除外）不带凭据也能调，按 IPv4 地址或 IPv6 /64 计一份很小的额度（默认 30 次/分钟、1,000 次/天），够个人脚本、浏览器扩展和纯前端小项目用；量大了就铸一把密钥，自助、不审核。带了却无效的凭据仍是 401，不会降级成匿名。',
      '/v2/me/playtimes 只要用户令牌，不需要 playtime:read / playtime:write。任何已开通用户登录的应用都可以调用。',
      '/v2/me/work-states 与 playtimes 同款：只要用户令牌，不需要任何 scope。state 五值与 Bangumi 收藏类型一一对应，completion 表示通了多少，wish 不允许携带。',
      '/v2/me/followed-companies 与 /v2/me/calendar 同样只要用户令牌、不需要任何 scope。关注列表默认只对本人可见，公开的只有 /v2/catalog/companies/{id} 详情上的 follower_count；本人经 PATCH /v2/me/privacy 把 followed_companies 设为 public 后，别人可用 /v2/followed-companies?user_id= 读（只要 catalog:read），未公开时除本人的用户令牌外一律 403 FOLLOWED_COMPANIES_PRIVATE；/v2/me/calendar 与公开月历同参数，只列关注厂商的作品，且缺省不按语言、不排除同人。',
      '/v2/me/blocked-tags 同样只要用户令牌、不需要任何 scope，最多 100 个，只对本人可见。目录不会自动套用它：客户端把 mode=tree 的 id 放进 exclude_tag_tree、mode=exact 的放进 exclude_tag_id，传给 /v2/catalog/works 与两个月历。tree 会连同 tag 层级里它下面的所有 tag 一起排除（Tag.descendant_count 是数量）。站点自己的表出的列表用 /v2/catalog/tag-exclusion 取同参数要剔除的作品 id 集，在本地查询里剔掉。',
      '/v2/me/saves 是云存档，只对第一方站点应用开放（其他应用 403）：客户端先 POST …/versions 拿到上传地址，PUT 一个 zip，再 POST …/complete。两台设备都玩过时两份都留下，由玩家用 PUT …/head 选。',
      '/v2/me/history 是浏览记录：只要用户令牌、不需要 scope，每个应用只读写自己记下的（默认 scope=app）。用户在作品页真正停留后再 PUT /v2/me/history/works/{work_id}，一分钟内重复只算一次；记录保留 90 天，每个应用最多 500 条。scope=all 合并所有应用的记录：读要 history:read，且用户在 /v2/me/privacy 把 browsing_history_sharing 设为 shared，否则 403；删不需要。用户把 browsing_history 设为 off 会立刻清空所有应用的记录，此后 PUT 照常 204 但什么都不存。全年龄站点读时带 content_limit=sfw，用户在成人站看过的作品就不会出现。第三方应用只能把这两个开关往更私密的方向拨。站点自己的对象（话题、资源）的浏览记录存在站点自己的库里：渲染时按 /v2/me/privacy 的 browsing_history_cleared_at 隐藏旧条目，并拉 /v2/browsing-history/changes（应用密钥 + 运营授予的 history_changes:read）删掉关闭或清空的账号的记录。',
      '/v2/me/ratings 是评分：全网一人一作一份，在哪个站写的都是同一份。读写只要用户令牌、不需要 scope，任何应用都能写（同游玩时长）；第三方应用送来的短评由中央做内容检查，被拒绝是 422 VALIDATION_FAILED。/v2/me/work-records/{work_id} 一次事务写游玩状态、本应用的时长和评分，PUT 替换整条记录，缺省或为 null 的部分即删除（唯一例外：第三方应用不带评分时保留原评分）。',
      '/v2/me/folders 是例外：收藏夹是私人清单，读要 folder:read（folder:write 也算），写要 folder:write，缺了是 403 SCOPE_REQUIRED。',
      '/v2/me/works 带 work_ids 时一次答最多 100 部作品的收藏夹归属、游玩时长和游玩状态，作品详情页一次调用即可；不带 work_ids 时按作品 id 升序分页走完持有人记过的全部作品（进了自己的收藏夹、有游玩时长或有游玩状态的都算）。答案里有收藏夹，所以同样要 folder:read（folder:write 也算）；封面投票要 catalog:edit，不在其中，走 /v2/me/cover-votes。',
      '/v2/folders 是别人的公开收藏夹，只要 catalog:read —— folder:read 是「读我自己的」，与能不能看别人无关。私密收藏夹在这里一律 404（对夹主本人也是），要读自己的私密夹走 /v2/me/folders。带 owner_uid 是那个人的全部公开收藏夹；不带 owner_uid 是目录广场：只列非默认、有名字、至少 3 部作品的公开收藏夹，缺省按收藏数倒序（sort=followers_desc|updated_desc|created_desc|id），contains_work_id= 给作品页的「收录此作品的目录」。广场上 nsfw=false 或不带时不列含 r18 作品的目录；每个收藏夹都带 content_rating（所含作品里最严的分级）和 follower_count。收藏夹条目带 position（夹主排的顺序，sort=position 按它列）和 note（夹主写的推荐语）。',
      '/v2/me/followed-folders 是「我收藏的目录」，/v2/me/folder-reports 举报公开收藏夹（整个夹的名称简介，或带 work_id 举报某条推荐语）：都只要用户令牌、不需要 scope。收藏列表只对本人可见，公开的只有收藏夹上的 follower_count；不能收藏自己的收藏夹。目录的评论区在社区服务，anchor_kind=5（catalog_folder），anchor_id 为收藏夹 id，跨站共用一串。',
      '/v2/ratings 是公开评分，只要 catalog:read：按 work_id / user_id 列表、按 id 读单条；/v2/ratings/changes 是给自己保留评分副本的站点用的镜像信道，删除以 gone: true 出现。作品的 nextmoe 评分（/v2/catalog/works/{id}/ratings）由这些评分算出：以全网均值为先验、权重 10 的贝叶斯均值，1 人起发布。',
      '/v2/work-records?user_id= 是别人的游玩记录，个人主页的游戏库读它：缺省（record=state）列出该账号有游玩状态的作品，每条带时长与评分；record=playtime 列出所有有时长的作品（有没有状态都算），record=any 再加上只有评分的作品，没有状态的条目 work_state 为 null，可用 state=none 单独筛出。sort 缺省 updated_desc（状态的更新时间倒序，没有状态的按时长与评分中较新的更新时间），另有 updated_asc、playtime_desc/asc、rating_desc/asc，没有该值的作品无论正序倒序都排在最后；游标只对签发它的 sort 有效。facets=state 给出五个状态各有几部（与列表同一组筛选，state= 也算在内，标签页的数字取自不带 state= 的请求；record 不是 state 时多一个 none 桶），include_playtime_total=true 另给 playtime_total_minutes（筛选后全部作品的时长合计），content_limit=sfw 时列表、total 与计数一起排除 nsfw 作品。只要 catalog:read。本人看自己的走 /v2/me/work-records，参数相同、不看隐私开关、只要用户令牌。游玩记录默认公开；本人经 PATCH /v2/me/privacy 设为 private 后，除本人的用户令牌外一律 403 PLAY_RECORDS_PRIVATE，评分仍在 /v2/ratings 公开。/v2/me/privacy 读写都只要用户令牌、不需要 scope。',
      '错误体是 RFC 9457 application/problem+json。type URI 解析到本站 /problems/{domain}/{kebab-code}。',
      '客户端必须忽略未知字段、容忍开放词表中未见过的取值，并为未知错误 code 准备一个按 HTTP status 的兜底分支。'
    ]
  },
  {
    key: 'store',
    label: 'DLsite 分销',
    name: 'DLsite 分销面',
    file: V2_SPEC,
    prefix: '/v2/store',
    specUrl: `${API_HOST}/v2/catalog/openapi.json`,
    scope: (method, path) =>
      path.startsWith('/v2/store/prices') ? '' : 'store:read',
    auth: {
      kind: 'api_key',
      curl: 'Authorization: Bearer nmk_live_<YOUR_KEY>',
      display: 'Authorization: Bearer nmk_live_…',
      note: 'v2 应用密钥,铸造时勾选 store:read,自助、无需申请;商店价格免凭据'
    },
    autoGroups: [
      {
        key: 'links',
        label: '分销链接',
        match: /^\/v2\/store\/(purchase-links|stats)/
      },
      { key: 'prices', label: '商店价格', match: /^\/v2\/store\/prices/ }
    ],
    notes: [
      '与目录同属 v2 公开面，单独成一份参考：给你的站点铸一条只属于你的应用的 DLsite 购买短链，读者经它购买，平台按点击把 DLsite 返还的优惠券分给你。',
      '/v2/store/purchase-links/{product_id} 按 DLsite 作品号（同人 RJ、商业 VJ）铸链接，同一个应用、同一个作品号重复调用拿回同一条。purchase_url 原样使用、不要改写或再包一层——结算读的就是它背后的点击计数。活动期间同时给 coupon_url 与 campaign，没有活动时两者为 null。',
      '铸链接与读统计要带 store:read 的应用密钥。这个 scope 在控制台自助勾选、不审核，缺了是 403 SCOPE_REQUIRED。',
      '/v2/store/stats 是带来请求的这个应用所铸链接的每日点击，按 JST 日统计，一次最多 92 天，缺省是最近 30 天。uniques 是去重点击：同一条短链、同一个 JST 日、同一个访问指纹只算一次，自报为爬虫、链接预览或 HTTP 库的访问照常跳转但不计入。计数每小时同步一次，当天的数字始终不完整。',
      '能铸链接不等于参与分成：每月的优惠券池是定额的，按去重点击的份额分，参与名单由运营维护。控制台「分销链接」页能看到你名下应用的点击与分到的优惠券。',
      '/v2/store/prices 是商店价格，不带凭据就能调：DLsite、Getchu、Steam 等商店按地区的报价，一次最多 100 部作品。报价是缓存的观测值，看 fetched_at / expires_at / stale；pending 表示正在抓取，稍后重试，批量车道从不等待冷启动。',
      '错误体与 v2 其余部分相同，是 RFC 9457 application/problem+json。'
    ]
  },
  {
    key: 'moyu',
    label: 'moyu 补丁',
    name: 'moyu 补丁面',
    file: MOYU_SPEC,
    prefix: '/v2/moyu',
    specUrl: `${PORTAL_URL}/specs/moyu-openapi.yaml`,
    scope: (method, path) => (path === MOYU_FILE_PATH ? 'moyu:files' : ''),
    auth: {
      ...DOWNSTREAM_KEY_AUTH,
      note: '任意有效 v2 应用密钥即可,无需任何 scope;唯一例外是 /v2/moyu/resources/{id}/file,要运营发放的 moyu:files'
    },
    autoGroups: [
      { key: 'patches', label: '补丁页', match: /^\/v2\/moyu\/patches/ },
      { key: 'resources', label: '资源', match: /^\/v2\/moyu\/resources/ },
      { key: 'changes', label: '变更流', match: /^\/v2\/moyu\/changes/ }
    ],
    notes: [
      '下游站点面：由 鲲 Galgame 补丁（www.moyu.moe）自己的服务提供，经平台网关联邦进来。契约由该站的仓库拥有，本站只镜像它的 OpenAPI 原文。',
      '它只回答一件事：这部游戏在 moyu 上有哪些补丁资源。任意有效 nmk_ 应用密钥都能调，不需要任何 scope——网关只做身份、计量与限流，不做授权。',
      '不带下载直链、提取码与解压密码，这是契约里写死的取舍而不是遗漏：在 moyu 上取链接是一次单独的、按资源限速的请求，就是为了不能被批量抓走。每行都给 web_url，把读者送过去。',
      '唯一例外是 /v2/moyu/resources/{id}/file：对持有 moyu:files 的密钥给出托管资源的下载链接与解压密码。这个 scope 由运营发放、不能自助勾选，其余密钥一律 403 SCOPE_REQUIRED；只有 storage 为 s3 的资源有文件，答案一律 no-store，别缓存 download_url。',
      '也不带游戏名、封面、标签与角色：那些归 catalog。每行都带 catalog_work_id，拿它去 /v2/catalog/works/{id} 解析——同一把密钥就能读。patch.id、vndb_id 与 catalog_work_id 是三个互不相等的 id 空间。',
      '/v2/moyu/patches/{id}/resources 可以用 type= 按资源类型筛选，type=save 就是这部游戏的存档。手上只有 catalog 作品 id 时，先用 /v2/moyu/patches?refs=catalog:<id> 拿到补丁页 id，再查它的资源。',
      '/v2/moyu/changes 是资源变更流：资源发布、换文件、改信息、隐藏、恢复、删除各记一行，按不透明 cursor 往后读。给在自己那边保留 moyu 资源副本的站点用，先全量扫一遍面，再跟这条流增量同步。',
      '/v2/moyu/patches 上的 refs= 是批量反查：一次最多 100 个 vndb:<id> 或 catalog:<id> 锚，没命中的原样回在 missing[] 里。这是「我手上这 100 部作品哪些有补丁」的一次性问法，此时 cursor 与 sort 会被拒。',
      '错误全部是 RFC 9457 application/problem+json：网关写的 401（MISSING_CREDENTIAL / INVALID_CREDENTIAL）与 429（RATE_LIMITED / QUOTA_EXCEEDED）和补丁站写的其余错误同一个形状、同一份封闭注册表。按 HTTP status 分支，再看 code。',
      '只能服务端调用。网关对包括 OPTIONS 在内的每个方法都验密钥，而预检不带认证头，所以浏览器直连必然 401——nmk_ 密钥本来也不该出现在浏览器里。'
    ]
  },
  {
    key: 'sticker',
    label: 'sticker 表情包',
    name: 'sticker 表情包面',
    file: STICKER_SPEC,
    prefix: '/v2/sticker',
    specUrl: `${PORTAL_URL}/specs/sticker-openapi.yaml`,
    scope: () => '',
    auth: DOWNSTREAM_KEY_AUTH,
    autoGroups: [
      { key: 'packs', label: '表情包', match: /^\/v2\/sticker\/packs/ },
      { key: 'stickers', label: '表情', match: /^\/v2\/sticker\/stickers/ },
      { key: 'characters', label: '角色', match: /^\/v2\/sticker\/characters/ },
      { key: 'works', label: '作品', match: /^\/v2\/sticker\/works/ },
      { key: 'tags', label: '标签', match: /^\/v2\/sticker\/tags/ }
    ],
    notes: [
      '下游站点面：由 sticker.kungal.com 自己的服务提供，经平台网关联邦进来。契约由该站的仓库拥有，本站只镜像它的 OpenAPI 原文。',
      '任意有效 nmk_ 应用密钥都能调，不需要任何 scope。不要在铸密钥时去找 sticker:read——这个 scope 字符串不存在，勾了会被拒。',
      '它不是第二份内容列表：站上每张表情都打了 catalog 的作品 id 与角色 id，所以这个面回答的是「这个 catalog 身份有哪些表情素材」。/v2/sticker/characters/{character_id}/stickers 与 /v2/sticker/works/{work_id}/packs 是主车道，其余是它们的脚手架。',
      '只暴露已发布的表情包。草稿、隐藏、已删除、评论正文、审核状态与全部创作端点都不在这个面里，将来也不会有。',
      '名字是多语言映射而不是字符串：键为 zh-cn / zh-tw / ja-jp / en-us / und，每个都可缺，und 放的是 catalog 里没有语言标记的显示名。回退链由你自己定，这个面永远不替你挑。',
      '约定与 catalog /v2 相同：作品、角色与作者 id 是十进制字符串，集合按不透明 cursor 翻页（limit 1-100，末页不出现 next_cursor，include_total=true 才给 total），200 带 ETag 可 304。nsfw 说的是表情包自己的分级，不是它所属游戏的——从 r18 游戏里剪出来的日常表情包是 all_ages，而它的 work.content_rating 仍然是 r18。',
      '错误全部是 RFC 9457 application/problem+json：网关写的 401（MISSING_CREDENTIAL / INVALID_CREDENTIAL）与 429（RATE_LIMITED / QUOTA_EXCEEDED）和表情包站写的其余错误同一个形状，code 取自平台那份封闭注册表。按 HTTP status 分支，再看 code。',
      '只能服务端调用：预检 OPTIONS 不带认证头，会被网关 401，浏览器直连没有出路。'
    ]
  },
  {
    key: 'letmoe',
    label: 'letmoe 下载资源链接',
    name: 'letmoe 下载资源链接面',
    file: LETMOE_SPEC,
    prefix: '/v2/letmoe',
    specUrl: `${PORTAL_URL}/specs/letmoe-openapi.yaml`,
    scope: (method, path) => (path === LETMOE_FILE_PATH ? 'letmoe:files' : ''),
    auth: {
      ...DOWNSTREAM_KEY_AUTH,
      note: '任意有效 v2 应用密钥即可,无需任何 scope;唯一例外是 /v2/letmoe/resources/{id}/file,要 letmoe:files——每把密钥创建时自动带上'
    },
    autoGroups: [
      { key: 'works', label: '作品', match: /^\/v2\/letmoe\/works/ },
      { key: 'resources', label: '资源', match: /^\/v2\/letmoe\/resources/ },
      { key: 'changes', label: '变更流', match: /^\/v2\/letmoe\/changes/ }
    ],
    notes: [
      '下游站点面：由 一起萌（www.letmoe.com）自己的服务提供，经平台网关联邦进来。契约由该站的仓库拥有，本站只镜像它的 OpenAPI 原文。',
      '它只回答一件事：这部游戏在 letmoe 上能下载到什么。作品 id 就是 catalog 的作品 id，也是 letmoe 自己的游戏 id——/v2/letmoe/works/{id}、站上的 /game/{id} 与 /v2/catalog/works/{id} 是同一个数。',
      '任意有效 nmk_ 应用密钥都能调元数据接口，不需要任何 scope——网关只做身份、计量与限流，不做授权。元数据里不带下载链接、提取码与解压密码，每条资源都给 web_url，把读者送过去。',
      '唯一例外是 /v2/letmoe/resources/{id}/file：对持有 letmoe:files 的密钥给出全部下载方式——letmoe 托管文件的直链、外部网盘链接连同提取码与解压密码、以及与 moyu 补丁合并的下载。每把密钥创建时都自动带上这个 scope，不用勾选；运营从某把密钥上摘掉它之后，这把密钥一律 403 SCOPE_REQUIRED。答案一律 no-store，每次成功都给资源记一次下载，所以在读者点下载时再调，不要预取。',
      '也不带游戏名、封面、标签与 staff：那些归 catalog，同一把密钥读 /v2/catalog/works 即可。',
      '/v2/letmoe/works 上的 ids= 是批量问法：一次最多 100 个作品 id，没有可见资源的原样回在 missing[] 里。这是「我手上这 100 部作品哪些能在 letmoe 下载」的一次性问法，此时 cursor、sort、limit 与 include_total 会被拒。',
      '约定与 catalog /v2、moyu 面相同：id 是十进制字符串，集合按不透明 cursor 翻页（limit 1-100，超过 100 是 LIMIT_TOO_LARGE、不截断，include_total=true 才给 total），200 带 ETag 可 304。读作品与资源的接口都接受 nsfw，缺省 false：成人作品不出现在列表里，它的资源单条读取是 404。',
      '/v2/letmoe/changes 是失效信道：缓存了某部作品的答案（尤其 /v2/letmoe/works/{id}/resources）就轮询它，凡它点名的 work_id 一律丢掉缓存重读。条目不带内容，只说这部作品的答案可能变了；成人作品不论 nsfw 都会出现。第一次不带 cursor 调，得到空列表和代表「现在」的 next_cursor，之后每次都传上一次的 next_cursor（它总在，没变化时原样返回，所以每次都存）。变更约 5 秒后出现、保留 7 天，下载量与浏览量不算变更；离开超过 7 天会丢掉中间的变更，所以缓存仍要带 TTL。元数据答案是 Cache-Control: no-cache：自己缓存、用 If-None-Match 重验，变更流点名时丢掉。',
      '错误全部是 RFC 9457 application/problem+json：网关写的 401（MISSING_CREDENTIAL / INVALID_CREDENTIAL）与 429（RATE_LIMITED / QUOTA_EXCEEDED）和 letmoe 写的其余错误同一个形状、同一份封闭注册表。按 HTTP status 分支，再看 code。',
      '只能服务端调用：预检 OPTIONS 不带认证头，会被网关 401，浏览器直连没有出路——nmk_ 密钥本来也不该出现在浏览器里。'
    ]
  }
]

export const NO_AUTH = {
  kind: 'none',
  curl: '',
  display: '无需凭据',
  note: '匿名可调 —— 不需要 API 密钥'
}

export const ANONYMOUS_OR_CREDENTIAL_AUTH = {
  kind: 'optional',
  curl: '',
  display: '可匿名调用',
  note: '不带凭据按 IPv4 地址或 IPv6 /64 限流（默认 30 次/分钟、1,000 次/天）；带 nmk_ 应用密钥或带 catalog:read 的用户访问令牌则走各自更高的额度'
}

export const USER_TOKEN_AUTH = {
  kind: 'user_token',
  curl: 'Authorization: Bearer <ACCESS_TOKEN>',
  display: 'Authorization: Bearer <用户访问令牌>',
  note: '用户授权后的访问令牌,不是 API 密钥'
}

export const EXPECTED_OPERATION_COUNTS = {
  v2: 215,
  store: 4,
  moyu: 6,
  sticker: 9,
  letmoe: 5
}
