<script setup lang="ts">
const { t } = useI18n()
useKunDisableSeo(t('site.account'))
definePageMeta({
  layout: false
})
</script>

<template>
  <HomeContainer />
</template>
