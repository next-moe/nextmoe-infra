<script setup lang="ts">
const { t } = useI18n()
useKunDisableSeo(t('layout.settings'))
definePageMeta({
  middleware: ['auth']
})
</script>

<template>
  <SettingsContainer />
</template>
