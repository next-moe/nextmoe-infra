<script setup lang="ts">
import type { NsfwDisplay } from '~~/shared/types/preferences'
import { NSFW_DISPLAYS } from '~/constants/preferences'

const { t } = useI18n()
const apiMessage = useApiMessage()
const auth = useAuth()
const user = auth.user
const { setNsfwDisplay } = usePreferences()

const options = computed(() =>
  NSFW_DISPLAYS.map((value) => ({
    value,
    label: t(`nsfw.${value}.label`),
    description: t(`nsfw.${value}.description`)
  }))
)

const error = ref('')
const isSaving = ref(false)
const selected = ref<NsfwDisplay>('hide')

// nsfw_display rides only on /auth/me, so a store restored from the cookie of a
// session that logged in before this page existed has it undefined — read the
// account once rather than rendering someone else's default.
onMounted(async () => {
  if (!user.value?.nsfw_display) await auth.fetchUser()
})

watchEffect(() => {
  selected.value = user.value?.nsfw_display ?? 'hide'
})

const handleSelect = async (value: NsfwDisplay) => {
  if (isSaving.value || value === user.value?.nsfw_display) return
  error.value = ''
  isSaving.value = true
  try {
    const response = await setNsfwDisplay(value)
    if (response.code === 0) {
      useKunMessage(
        t('rating.saved', { choice: t(`nsfw.${value}.label`) }),
        'success'
      )
    } else {
      error.value = apiMessage(response, t('common.saveFailed'))
      selected.value = user.value?.nsfw_display ?? 'hide'
    }
  } finally {
    isSaving.value = false
  }
}
</script>

<template>
  <KunCard class="p-6">
    <h3 class="text-foreground mb-4 text-lg font-semibold">
      <KunIcon name="lucide:shield-check" class="mr-2 inline size-5" />
      {{ t('rating.title') }}
    </h3>

    <KunRadioGroup
      v-model="selected"
      :label="t('rating.label')"
      variant="card"
      :options="options"
      :disabled="isSaving"
      @change="handleSelect"
    />

    <p class="text-default-400 mt-3 text-xs">
      {{ t('rating.note') }}
    </p>

    <div
      v-if="error"
      class="bg-danger-50 text-danger mt-4 rounded-lg p-3 text-sm"
    >
      {{ error }}
    </div>
  </KunCard>
</template>
