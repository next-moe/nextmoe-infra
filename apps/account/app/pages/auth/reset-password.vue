<script setup lang="ts">
const { t } = useI18n()
useKunDisableSeo(t('reset.title'))
definePageMeta({
  layout: 'auth',
})
</script>

<template>
  <AuthResetPasswordForm />
</template>
