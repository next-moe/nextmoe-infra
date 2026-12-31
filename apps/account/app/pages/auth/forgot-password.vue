<script setup lang="ts">
const { t } = useI18n()
useKunSeoMeta({
  title: t('forgot.title'),
  description: t('forgot.description')
})
definePageMeta({
  layout: 'auth',
})
</script>

<template>
  <AuthForgotPasswordForm />
</template>
