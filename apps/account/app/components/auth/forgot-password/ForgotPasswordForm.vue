<script setup lang="ts">
import { AUTH_ART } from '~/constants/auth-art'

const { t } = useI18n()
const apiMessage = useApiMessage()
const auth = useAuth()

const email = ref('')
const error = ref('')
const success = ref(false)
const isLoading = ref(false)

const goLogin = () => navigateTo('/auth/login')

const handleSubmit = async () => {
  error.value = ''
  isLoading.value = true

  try {
    const response = await auth.forgotPassword(email.value)
    if (response.code === 0) {
      success.value = true
    } else {
      error.value = apiMessage(response, t('form.sendFailed'))
    }
  } catch (e: unknown) {
    error.value = e instanceof Error ? e.message : t('form.sendFailed')
  } finally {
    isLoading.value = false
  }
}
</script>

<template>
  <AuthShell :art="AUTH_ART.forgot">
    <template v-if="success">
      <AuthOutcome
        icon="lucide:mail-check"
        :title="t('forgot.sent')"
        :description="t('forgot.sentHint')"
      />
      <KunButton color="primary" size="lg" full-width @click="goLogin">
        {{ t('forgot.back') }}
      </KunButton>
    </template>

    <template v-else>
      <AuthHeading
        :title="t('forgot.heading')"
        :subtitle="t('forgot.subtitle')"
      />

      <form @submit.prevent="handleSubmit">
        <div class="space-y-5">
          <KunInput
            v-model="email"
            :label="t('field.email')"
            type="email"
            size="lg"
            :placeholder="t('field.emailHint')"
            required
            autofocus
          />

          <AuthNotice v-if="error">{{ error }}</AuthNotice>

          <KunButton
            type="submit"
            color="primary"
            size="lg"
            full-width
            :loading="isLoading"
            :disabled="isLoading"
          >
            {{ isLoading ? t('form.sending') : t('forgot.submit') }}
          </KunButton>
        </div>
      </form>

      <p class="text-default-500 mt-8 text-center text-sm">
        {{ t('forgot.remembered') }}
        <NuxtLink to="/auth/login" class="text-primary font-medium hover:underline">
          {{ t('forgot.back') }}
        </NuxtLink>
      </p>
    </template>
  </AuthShell>
</template>
