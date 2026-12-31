import { account } from '~/config/account'
import type {
  ActiveHeadEntry,
  UseHeadOptions,
  UseSeoMetaInput
} from '@unhead/vue'
import type { NuxtApp } from '#app/nuxt'

interface NuxtUseHeadOptions extends UseHeadOptions {
  nuxt?: NuxtApp
}

/**
 * title, description, ogType?, ogImage? required
 */
export const useKunSeoMeta = (
  input: Omit<
    UseSeoMetaInput,
    | 'ogUrl'
    | 'ogTitle'
    | 'ogDescription'
    | 'twitterCard'
    | 'twitterTitle'
    | 'twitterDescription'
    | 'twitterImage'
    | 'twitterImageAlt'
  >,
  options?: NuxtUseHeadOptions
  // eslint-disable-next-line @typescript-eslint/no-invalid-void-type
): ActiveHeadEntry<UseSeoMetaInput> | void => {
  const { t } = useI18n()
  const pageTitle = input.title?.toString() ?? ''
  const fullTitle = pageTitle
    ? `${pageTitle} - ${t('site.account')}`
    : t('site.account')
  const description = input.description?.toString() ?? t('site.description')
  const route = useRoute()

  const pageUrl = `${account.domain.main}${route.path}`
  const image = input.ogImage
    ? input.ogImage
    : account.images[0]
      ? account.images[0].fullUrl
      : '/favicon.webp'

  useSeoMeta(
    {
      title: pageTitle,
      description,
      ogUrl: pageUrl,
      ogType: input.ogType || 'website',
      ogTitle: fullTitle,
      ogDescription: description,
      ogImage: image,
      ogImageAlt: fullTitle,
      twitterCard: 'summary_large_image',
      twitterTitle: fullTitle,
      twitterDescription: description,
      twitterImage: image,
      twitterImageAlt: fullTitle,
      ...input
    },
    options
  )


  // unhead v2 dropped `keywords` from UseSeoMetaInput, so the tag is written
  // here to keep it in the rendered head.
  useHead({
    meta: [{ name: 'keywords', content: account.keywords.toString() }],
    link: [{ rel: 'canonical', href: pageUrl }]
  })
}
