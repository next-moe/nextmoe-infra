export const DEV_TIER_COLORS: Record<
  string,
  'default' | 'primary' | 'success'
> = {
  free: 'default',
  trusted: 'primary',
  internal: 'success'
}

export const DEV_TIER_LABELS: Record<string, string> = {
  free: 'Free（免费）',
  trusted: 'Trusted（信任）',
  internal: 'Internal（内部）'
}

// moyu:read and sticker:read were listed here for less than a day (2026-09-08)
// and are gone on purpose, not forgotten: the downstream faces take any valid
// key, and the API refuses both strings at mint time (ErrScopeNotAllowed).
export const DEV_MINTABLE_SCOPES = ['catalog:read', 'store:read'] as const

// What a fresh mint dialog pre-ticks. store:read is mintable but deliberately
// not defaulted: it opens per-site link minting with a per-app product cap, so
// holding it should be the caller's explicit choice.
export const DEV_DEFAULT_SCOPES = ['catalog:read'] as const

// openid is absent on purpose: the API seeds it into every user_login and
// returns it in the view, so a checkbox for it could only be a lie. catalog:read
// is absent for the mirror reason — appAllowedScopes injects it into every app,
// so it is requestable at /oauth/authorize whether or not it was registered.
export const DEV_USER_LOGIN_SCOPES: {
  value: string
  label: string
  description: string
}[] = [
  {
    value: 'profile',
    label: '基本资料',
    description: '读取用户名、头像等公开资料'
  },
  { value: 'email', label: '邮箱', description: '读取用户邮箱地址' },
  {
    value: 'playtime:read',
    label: '游玩时长（读）',
    description: '读取该用户的游玩时长记录'
  },
  {
    value: 'playtime:write',
    label: '游玩时长（写）',
    description: '代该用户上报游玩时长'
  },
  {
    value: 'folder:read',
    label: '收藏夹（读）',
    description: '敏感：读取用户的私人收藏夹，需用户明确同意'
  },
  {
    value: 'folder:write',
    label: '收藏夹（写）',
    description: '敏感：增删收藏夹与夹内条目，并同时满足读权限'
  },
  {
    value: 'catalog:edit',
    label: '资料编辑',
    description: '以用户身份提交条目编辑提案'
  },
  {
    value: 'preferences',
    label: '云端偏好',
    description:
      '读写该用户在本应用命名空间与 global 里的偏好，并可改其成人内容显示方式'
  }
]

export type DevClientType = 'public' | 'confidential'

export const DEV_CLIENT_TYPE_OPTIONS: {
  value: DevClientType
  label: string
  description: string
}[] = [
  {
    value: 'public',
    label: '桌面、手机应用，或不用密钥的网站',
    description: '不发 client_secret，强制 PKCE'
  },
  {
    value: 'confidential',
    label: '有自己服务端的网站',
    description:
      '发放 client_secret，只能放在服务端。建站程序要求填写密钥时选这个'
  }
]

export const MAX_REDIRECT_URIS_PER_APP = 5

export const DEV_CAP_APP_CREATE = 'app.create'
export const DEV_CAP_APP_MANAGE = 'app.manage'
export const DEV_CAP_KEY_MINT = 'key.mint'
export const DEV_CAP_OG_KEY_MINT = 'og_key.mint'

// A row written before the approval flow existed carries an empty status and is
// a live application, so the portal must read it as approved rather than as an
// unknown state.
export const DEV_APP_REVIEW_LABELS: Record<string, string> = {
  approved: '已通过',
  pending: '待审核',
  declined: '未通过'
}

export const DEV_APP_REVIEW_COLORS: Record<
  string,
  'success' | 'warning' | 'danger'
> = {
  approved: 'success',
  pending: 'warning',
  declined: 'danger'
}

export const isAppUnderReview = (status: string): boolean =>
  status === 'pending' || status === 'declined'

// Mirrors apperr.ErrValidationFailed in apps/api/pkg/errors/codes.go: the
// envelope code for a request the API understood and refused. Its message is
// English prose, so the portal branches on the code and writes its own Chinese.
export const API_CODE_VALIDATION_FAILED = 7

export const DEV_DISABLED_HINT = '该功能当前已由平台关闭'

export const MAX_APPS_PER_ACCOUNT = 5

export const DEV_USAGE_DAY_OPTIONS = [7, 14, 30]
export const MAX_ACTIVE_KEYS_PER_APP = 5

export const API_BASE_URL = 'https://api.nextmoe.dev/v2'

export const MCP_ENDPOINT = 'https://mcp.nextmoe.dev/mcp'
