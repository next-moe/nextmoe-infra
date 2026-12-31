import { OG_LOCALES } from '~/constants/og-locale'

export const useKunDisableSeo = (title: string) => {
  const { locale } = useI18n()

  useHead({
    htmlAttrs: { lang: locale },
    meta: [
      { name: 'title', content: '' },
      { name: 'robots', content: 'noindex, nofollow' },
    ],
    templateParams: {
      schemaOrg: {
        host: '',
        path: '',
        inLanguage: locale.value,
      },
    },
  })

  useSeoMeta({
    title,
    description: '',
    themeColor: '',

    ogDescription: '',
    ogLocale: () => OG_LOCALES[locale.value],
    ogTitle: '',
    ogSiteName: '',
    ogType: 'website',

    ogImage: '',
    ogImageAlt: '',

    ogImageWidth: '',
    ogImageHeight: '',
    ogImageType: undefined,
    ogImageUrl: '',

    twitterCard: undefined,
    twitterImage: '',
    twitterTitle: '',
    twitterDescription: '',
  })

  useSchemaOrg([defineOrganization({}), defineWebSite({}), defineWebPage()])
}
