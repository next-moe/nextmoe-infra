<script setup lang="ts">
const { t } = useI18n()
useKunDisableSeo(t('delete.title'))
definePageMeta({
  middleware: ['auth'],
})
</script>

<template>
  <DeleteAccountContainer />
</template>
