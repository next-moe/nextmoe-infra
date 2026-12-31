import { installKunUIConfig } from '@kungal/ui-vue'
import { KUN_UI_LOCALES } from '~/constants/kun-ui-locale'
import {
  acceptedLanguages,
  DEFAULT_LOCALE,
  LOCALE_COOKIE,
  matchLocale,
  requestedLanguages
} from '~~/shared/utils/locale'
import type { AccountLocale } from '~~/shared/utils/locale'

export default defineNuxtPlugin({
  name: 'account-locale',
  dependsOn: ['i18n:plugin'],
  async setup(nuxtApp) {
    const chosen = useCookie(LOCALE_COOKIE)
    const accept = useRequestHeader('accept-language')
    const locale = useState<AccountLocale>(
      'account-locale',
      () =>
        matchLocale(requestedLanguages(useRoute().fullPath)) ??
        matchLocale(chosen.value ? [chosen.value] : []) ??
        matchLocale(acceptedLanguages(accept ?? '')) ??
        DEFAULT_LOCALE
    )
    await nuxtApp.$i18n.setLocale(locale.value)
    // An undefined locale would replace KunUI's own Chinese default.
    const kunUi = KUN_UI_LOCALES[locale.value]
    if (kunUi) installKunUIConfig(nuxtApp.vueApp, { locale: kunUi })
  }
})
