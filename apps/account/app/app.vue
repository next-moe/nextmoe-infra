<script setup lang="ts">
import { account } from '~/config/account'
import { OG_LOCALES } from '~/constants/og-locale'

const { t, locale } = useI18n()

useHead({
  htmlAttrs: { lang: locale },
  titleTemplate: (title) =>
    title ? `${title} - ${t('site.account')}` : t('site.account')
})

useSeoMeta({
  description: () => t('site.description'),
  themeColor: account.themeColor,
  ogSiteName: () => t('site.account'),
  ogLocale: () => OG_LOCALES[locale.value],
  ogType: 'website'
})
</script>

<template>
  <div>
    <NuxtRouteAnnouncer />
    <NuxtLoadingIndicator color="var(--color-primary)" />
    <KunMessageProvider />
    <KunAlertProvider />
    <NuxtLayout>
      <NuxtPage />
    </NuxtLayout>
  </div>
</template>
