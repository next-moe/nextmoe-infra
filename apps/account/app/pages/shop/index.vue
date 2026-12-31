<script setup lang="ts">
const { t } = useI18n()
useKunDisableSeo(t('shop.title'))
definePageMeta({
  middleware: ['auth'],
})
</script>

<template>
  <ShopContainer />
</template>
