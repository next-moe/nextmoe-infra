<script setup lang="ts">
const { t } = useI18n()
useKunSeoMeta({
  title: t('register.title'),
  description: t('register.description')
})
definePageMeta({
  layout: 'auth',
})
</script>

<template>
  <AuthRegisterForm />
</template>
