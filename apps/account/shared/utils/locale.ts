export const ACCOUNT_LOCALES = [
  { code: 'zh-Hans', name: '简体中文' },
  { code: 'en', name: 'English' },
  { code: 'ja', name: '日本語' }
] as const

export type AccountLocale = (typeof ACCOUNT_LOCALES)[number]['code']

export const DEFAULT_LOCALE: AccountLocale = 'zh-Hans'
export const LOCALE_COOKIE = 'nextmoe-account-locale'

const BY_LANGUAGE: Record<string, AccountLocale> = {
  zh: 'zh-Hans',
  en: 'en',
  ja: 'ja'
}

export const matchLocale = (
  tags: readonly string[]
): AccountLocale | undefined => {
  for (const tag of tags) {
    const language = tag.trim().split(/[-_]/)[0]?.toLowerCase() ?? ''
    const locale = BY_LANGUAGE[language]
    if (locale) return locale
  }
  return undefined
}

export const acceptedLanguages = (header: string): string[] =>
  header
    .split(',')
    .map((part) => {
      const [tag = '', ...params] = part.split(';').map((s) => s.trim())
      const q = params.find((p) => p.startsWith('q='))
      return { tag, q: q ? Number(q.slice(2)) : 1 }
    })
    .filter(({ tag, q }) => tag && q > 0)
    .sort((a, b) => b.q - a.q)
    .map(({ tag }) => tag)

const splitAddress = (address: string): [string, URLSearchParams] => {
  const at = address.indexOf('?')
  return at < 0
    ? [address, new URLSearchParams()]
    : [address.slice(0, at), new URLSearchParams(address.slice(at + 1))]
}

// ui_locales moves into `redirect` once the visitor goes on to sign in.
export const requestedLanguages = (address: string): string[] => {
  const params = splitAddress(address)[1]
  const own = params.get('ui_locales')
  if (own) return own.split(/\s+/).filter(Boolean)
  const back = params.get('redirect')
  return back ? requestedLanguages(back) : []
}

export const withoutRequestedLanguages = (address: string): string => {
  const [path, params] = splitAddress(address)
  params.delete('ui_locales')
  const back = params.get('redirect')
  if (back) params.set('redirect', withoutRequestedLanguages(back))
  const query = params.toString()
  return query ? `${path}?${query}` : path
}
