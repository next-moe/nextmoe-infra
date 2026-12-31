<script setup lang="ts">
const { t } = useI18n()
const apiMessage = useApiMessage()
const auth = useAuth()

const oldPassword = ref('')
const newPassword = ref('')
const confirmPassword = ref('')
const error = ref('')
const success = ref('')
const isLoading = ref(false)

const handleSubmit = async () => {
  error.value = ''
  success.value = ''

  if (newPassword.value.length < 6) {
    error.value = t('password.short')
    return
  }

  if (newPassword.value !== confirmPassword.value) {
    error.value = t('form.passwordMismatch')
    return
  }

  isLoading.value = true
  try {
    const response = await auth.changePassword(oldPassword.value, newPassword.value)
    if (response.code === 0) {
      success.value = t('password.done')
      oldPassword.value = ''
      newPassword.value = ''
      confirmPassword.value = ''
    } else {
      error.value = apiMessage(response, t('common.changeFailed'))
    }
  } catch (e: unknown) {
    error.value = e instanceof Error ? e.message : t('common.changeFailed')
  } finally {
    isLoading.value = false
  }
}
</script>

<template>
  <KunCard class="p-6">
    <h3 class="mb-4 text-lg font-semibold text-foreground">
      <KunIcon name="lucide:lock" class="mr-2 inline size-5" />
      {{ t('password.title') }}
    </h3>

    <form class="space-y-4" @submit.prevent="handleSubmit">
      <KunInput
        v-model="oldPassword"
        :label="t('password.current')"
        type="password"
        :placeholder="t('password.currentHint')"
        autocomplete="current-password"
      />

      <KunInput
        v-model="newPassword"
        :label="t('field.newPassword')"
        type="password"
        :placeholder="t('password.newHint')"
        autocomplete="new-password"
      />

      <KunInput
        v-model="confirmPassword"
        :label="t('password.again')"
        type="password"
        :placeholder="t('field.newPasswordAgainHint')"
        autocomplete="new-password"
      />

      <div v-if="error" class="rounded-lg bg-danger-50 p-3 text-sm text-danger">
        {{ error }}
      </div>

      <div v-if="success" class="rounded-lg bg-success-50 p-3 text-sm text-success">
        {{ success }}
      </div>

      <KunButton type="submit" color="primary" class="w-full" :disabled="isLoading">
        <KunIcon v-if="isLoading" name="lucide:loader-circle" class="mr-2 size-4 animate-spin" />
        {{ isLoading ? t('password.submitting') : t('password.title') }}
      </KunButton>

      <p class="text-center text-sm">
        <NuxtLink to="/auth/forgot-password" class="text-primary hover:underline">
          {{ t('password.forgot') }}
        </NuxtLink>
      </p>
    </form>
  </KunCard>
</template>
