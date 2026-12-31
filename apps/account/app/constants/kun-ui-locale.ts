import { defineKunLocale } from '@kungal/ui-vue'
import type { KunLocale } from '@kungal/ui-vue'
import en from '@kungal/ui-vue/locale/en'
import type { AccountLocale } from '~~/shared/utils/locale'

// KunUI ships zh-CN (its default) and en. Only the texts of the components this
// site uses are translated here; the rest would show in English.
const ja = defineKunLocale({
  ...en,
  name: '日本語',
  code: 'ja',
  dateLocale: undefined,
  messages: {
    ...en.messages,
    alert: { title: '確認', confirm: 'OK', cancel: 'キャンセル' },
    avatar: { unknownUser: '不明なユーザー' },
    chip: { remove: '削除' },
    copy: {
      copied: 'コピーしました',
      success: '{text} をコピーしました',
      failure:
        '{text} をコピーできませんでした。ブラウザーがクリップボードの使用を許可していません。'
    },
    input: {
      clear: 'クリア',
      reveal: 'パスワードを表示',
      hide: 'パスワードを隠す'
    },
    loading: { description: '読み込み中...' },
    message: { close: '閉じる' },
    modal: { close: '閉じる' },
    upload: {
      imageAlt: 'アップロードした画像',
      cropTitle: '画像を切り抜く',
      cancel: 'キャンセル',
      confirm: 'OK'
    }
  }
})

export const KUN_UI_LOCALES: Partial<Record<AccountLocale, KunLocale>> = {
  en,
  ja
}
