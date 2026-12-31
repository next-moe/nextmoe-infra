<script setup lang="ts">
const { t } = useI18n()
useKunDisableSeo(t('federation.title'))
definePageMeta({
  layout: 'auth',
})
</script>

<template>
  <AuthFederationCompleteForm />
</template>
