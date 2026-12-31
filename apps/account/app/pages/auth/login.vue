<script setup lang="ts">
const { t } = useI18n()
useKunSeoMeta({
  title: t('login.title'),
  description: t('login.description')
})
definePageMeta({
  layout: 'auth',
})
</script>

<template>
  <AuthLoginForm />
</template>
