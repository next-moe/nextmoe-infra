<script setup lang="ts">
import { cn } from '@kungal/ui-core'

const { t } = useI18n()

defineProps<{ disabled?: boolean }>()
const emit = defineEmits<{ crop: [blob: Blob] }>()
</script>

<template>
  <div :class="cn(disabled && 'pointer-events-none opacity-50')">
    <KunUpload
      :size="512"
      :aspect="1"
      :description="t('edit.avatarDrop')"
      class-name="mx-auto w-48"
      @set-image="emit('crop', $event)"
    />
  </div>
</template>
