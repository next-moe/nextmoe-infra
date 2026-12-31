<script setup lang="ts">
const { t } = useI18n()
useKunDisableSeo(t('profile.title'))
definePageMeta({
  middleware: ['auth'],
})
</script>

<template>
  <ProfileContainer />
</template>
