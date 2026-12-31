<script setup lang="ts">
const { t } = useI18n()
useKunDisableSeo(t('logout.title'))
definePageMeta({
  layout: 'auth',
})
</script>

<template>
  <AuthLogoutContainer />
</template>
