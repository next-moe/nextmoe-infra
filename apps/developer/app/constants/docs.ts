import type { DocsMethod, DocsFaceKey } from '~~/shared/types/docs'

export const DOCS_METHOD_BADGE: Record<DocsMethod, string> = {
  get: 'bg-success-50 text-success-600',
  post: 'bg-primary-50 text-primary-600',
  put: 'bg-warning-50 text-warning-600',
  patch: 'bg-warning-50 text-warning-600',
  delete: 'bg-danger-50 text-danger-600'
}

export const DOCS_FACE_META: Record<
  DocsFaceKey,
  { icon: string; label: string; tagline: string; badge?: string }
> = {
  v2: {
    icon: 'lucide:sparkles',
    label: 'API v2',
    tagline:
      'NextMoe 公开 API v2，正式公开面。无信封、RFC 9457 错误、字符串 id、keyset 游标。目录只读面不带凭据就能调，按 IP 限流；应用密钥是 nmk_live_（CRC32 校验位），任何应用都能在门户自助铸造，无需申请。'
  },
  store: {
    icon: 'lucide:shopping-bag',
    label: 'DLsite 分销',
    tagline:
      '为你的站点铸一条只属于你的应用的 DLsite 购买短链，读者经它购买，平台按去重点击把 DLsite 返还的优惠券分给你。铸链接与读点击统计要带 store:read 的应用密钥（控制台自助勾选）；DLsite、Getchu、Steam 的商店价格免凭据可读。'
  },
  moyu: {
    icon: 'lucide:package',
    label: 'moyu 补丁',
    badge: '下游站点面',
    tagline:
      '鲲 Galgame 补丁（www.moyu.moe）联邦进来的只读面：一部游戏在 moyu 上有哪些补丁资源。任意有效应用密钥即可调用，不需要任何 scope。按契约不带下载直链与提取码，游戏名与封面请拿 catalog_work_id 去 v2 目录面解析。'
  },
  sticker: {
    icon: 'lucide:smile',
    label: 'sticker 表情包',
    badge: '下游站点面',
    tagline:
      'sticker.kungal.com 联邦进来的只读面：按 catalog 作品与角色身份索引的 Galgame 表情包素材。任意有效应用密钥即可调用，不需要任何 scope。标题是多语言映射，id 与翻页约定与 catalog /v2 相同。'
  },
  letmoe: {
    icon: 'lucide:download',
    label: 'letmoe 下载资源链接',
    badge: '下游站点面',
    tagline:
      '一起萌（www.letmoe.com）联邦进来的只读面：一部游戏在 letmoe 上能下载到哪些资源。任意有效应用密钥即可读元数据；下载直链、网盘链接与解压密码只在 /file 上给持有 letmoe:files 的密钥（每把密钥创建时自动带上）。作品 id 就是 catalog 作品 id。'
  }
}

export const docsFaceLabel = (face: string): string =>
  DOCS_FACE_META[face as DocsFaceKey]?.label ?? face

// The reference half of the docs sidebar. The guide half is generated —
// app/generated/guides-nav.ts, ordered by scripts/guides.mjs.
export const DOCS_REFERENCE_NAV = [
  { to: '/docs/vocabularies', label: '词表' },
  { to: '/problems', label: '错误码' },
  { to: '/docs/mcp', label: 'AI / MCP 接入' }
] as const

export const DOCS_GUIDE_ICONS: Record<string, string> = {
  '/docs/quickstart': 'lucide:rocket',
  '/docs/authentication': 'lucide:key-round',
  '/docs/oauth-login': 'lucide:log-in',
  '/docs/concepts': 'lucide:network',
  '/docs/design': 'lucide:drafting-compass',
  '/docs/conventions': 'lucide:file-json',
  '/docs/pagination': 'lucide:layers',
  '/docs/shaping': 'lucide:scissors',
  '/docs/errors': 'lucide:octagon-alert',
  '/docs/rate-limits': 'lucide:gauge',
  '/docs/caching': 'lucide:database-zap',
  '/docs/versioning': 'lucide:git-branch',
  '/docs/example': 'lucide:route',
  '/docs/mirror': 'lucide:refresh-cw',
  '/docs/user-data': 'lucide:user-round-cog',
  '/docs/play-records': 'lucide:star',
  '/docs/folders': 'lucide:folder-heart',
  '/docs/share-cards': 'lucide:image',
  '/docs/best-practices': 'lucide:list-checks',
  '/docs/moyu-patches': 'lucide:package',
  '/docs/sticker-packs': 'lucide:smile'
}

// The three integrations people actually build. Each names the guide that
// carries the whole recipe, so the overview stays a map rather than a summary.
export const DOCS_SCENARIOS = [
  {
    to: '/docs/example',
    icon: 'lucide:search',
    title: '按需查询',
    body: '做一个展示站或机器人：搜索、详情、反查外部 id，全部按需调用，配合 ETag 缓存即可。'
  },
  {
    to: '/docs/mirror',
    icon: 'lucide:refresh-cw',
    title: '镜像到自己的库',
    body: '要在自己的 SQL 里过滤排序：冷启动一次全量，之后订增量信道保持新鲜。'
  },
  {
    to: '/docs/user-data',
    icon: 'lucide:user-round-check',
    title: '代表用户读写',
    body: '评分、游玩记录、收藏夹、编辑提案与认领：走 OAuth 拿用户令牌，而不是应用密钥。'
  }
] as const
