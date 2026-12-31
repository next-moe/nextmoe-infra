import { describe, expect, it } from 'vitest'
import en from '../i18n/locales/en.json'
import ja from '../i18n/locales/ja.json'
import zh from '../i18n/locales/zh-Hans.json'
import {
  acceptedLanguages,
  matchLocale,
  requestedLanguages,
  withoutRequestedLanguages
} from '../shared/utils/locale'

describe('which language a page opens in', () => {
  it('takes the first language it has, whatever the region or script', () => {
    expect(matchLocale(['ko', 'ja-JP', 'en'])).toBe('ja')
    expect(matchLocale(['zh-TW'])).toBe('zh-Hans')
    expect(matchLocale(['EN_us'])).toBe('en')
    expect(matchLocale(['ko', '*', ''])).toBeUndefined()
  })

  it('reads the browser header by weight and drops what it refuses', () => {
    expect(acceptedLanguages('en;q=0.5, ja, ko;q=0')).toEqual(['ja', 'en'])
    expect(acceptedLanguages('')).toEqual([])
  })

  it('finds the request on the authorize page and behind redirect', () => {
    const authorize = '/oauth/authorize?client_id=a&ui_locales=ja%20en&state=s'
    expect(requestedLanguages(authorize)).toEqual(['ja', 'en'])
    const login = `/auth/login?force=1&redirect=${encodeURIComponent(authorize)}`
    expect(requestedLanguages(login)).toEqual(['ja', 'en'])
    expect(requestedLanguages('/auth/login?redirect=%2Fprofile')).toEqual([])
    expect(requestedLanguages('/profile')).toEqual([])
  })

  it('drops the request everywhere once the visitor chose a language', () => {
    const authorize = '/oauth/authorize?client_id=a&ui_locales=ja&state=s'
    const login = `/auth/login?redirect=${encodeURIComponent(authorize)}`
    const left = withoutRequestedLanguages(login)
    expect(requestedLanguages(left)).toEqual([])
    expect(new URLSearchParams(left.split('?')[1]).get('redirect')).toBe(
      '/oauth/authorize?client_id=a&state=s'
    )
    expect(withoutRequestedLanguages('/profile')).toBe('/profile')
  })
})

type Messages = { [key: string]: string | Messages }

const flatten = (messages: Messages, prefix = ''): [string, string][] =>
  Object.entries(messages).flatMap(([key, value]) =>
    typeof value === 'string'
      ? [[prefix + key, value] as [string, string]]
      : flatten(value, `${prefix}${key}.`)
  )

const placeholders = (text: string) =>
  [...text.matchAll(/\{(\w+)\}/g)].map((m) => m[1]).sort()

describe('the translations', () => {
  const source = new Map(flatten(zh))

  it.each([
    ['en', en],
    ['ja', ja]
  ])('%s says everything the Chinese does', (_, messages) => {
    const target = new Map(flatten(messages as Messages))
    const extra = [...target.keys()].filter(
      (key) => !source.has(key) && !key.startsWith('apiError.')
    )
    expect(extra).toEqual([])
    for (const [key, text] of source) {
      expect(target.get(key), key).toBeTruthy()
      expect(placeholders(target.get(key)!), key).toEqual(placeholders(text))
    }
  })

  it('translates the same API errors into both', () => {
    expect(Object.keys(ja.apiError)).toEqual(Object.keys(en.apiError))
  })
})
