<script setup lang="ts">
const { t } = useI18n()
useKunDisableSeo(t('authorize.title'))
definePageMeta({
  layout: 'auth',
})
</script>

<template>
  <OauthAuthorizeContainer />
</template>
