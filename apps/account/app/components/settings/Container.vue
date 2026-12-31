<script setup lang="ts">
const { t } = useI18n()
</script>

<template>
  <div class="space-y-8">
    <div>
      <h1
        class="text-foreground text-[1.75rem] leading-tight font-semibold tracking-tight"
      >
        {{ t('layout.settings') }}
      </h1>
      <p class="text-default-500 mt-2 text-sm">
        {{ t('settings.subtitle') }}
      </p>
    </div>

    <div class="space-y-6">
      <SettingsContentRating />
      <SettingsAppData />
    </div>
  </div>
</template>
