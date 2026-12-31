<script setup lang="ts">
import { AUTH_ART } from '~/constants/auth-art'

const { t } = useI18n()
const apiMessage = useApiMessage()
const auth = useAuth()
const route = useRoute()
const router = useRouter()

const token = computed(() => route.query.token as string)
const password = ref('')
const confirmPassword = ref('')
const error = ref('')
const success = ref(false)
const isLoading = ref(false)

const goLogin = () => router.push('/auth/login')

const handleSubmit = async () => {
  error.value = ''

  if (!token.value) {
    error.value = t('reset.badLink')
    return
  }
  if (password.value !== confirmPassword.value) {
    error.value = t('form.passwordMismatch')
    return
  }
  if (password.value.length < 6) {
    error.value = t('form.passwordShort')
    return
  }

  isLoading.value = true
  try {
    const response = await auth.resetPassword(token.value, password.value)
    if (response.code === 0) {
      success.value = true
      setTimeout(() => router.push('/auth/login'), 3000)
    } else {
      error.value = apiMessage(response, t('reset.failed'))
    }
  } catch (e: unknown) {
    error.value = e instanceof Error ? e.message : t('reset.failed')
  } finally {
    isLoading.value = false
  }
}

onMounted(() => {
  if (!token.value) {
    error.value = t('reset.badLinkHint')
  }
})
</script>

<template>
  <AuthShell :art="AUTH_ART.reset">
    <template v-if="success">
      <AuthOutcome
        icon="lucide:shield-check"
        :title="t('reset.done')"
        :description="t('reset.doneHint')"
      />
      <KunButton color="primary" size="lg" full-width @click="goLogin">
        {{ t('reset.login') }}
      </KunButton>
    </template>

    <template v-else>
      <AuthHeading
        :title="t('reset.heading')"
        :subtitle="t('reset.subtitle')"
      />

      <form @submit.prevent="handleSubmit">
        <div class="space-y-5">
          <KunInput
            v-model="password"
            :label="t('field.newPassword')"
            type="password"
            size="lg"
            :placeholder="t('field.passwordRule')"
            required
            autofocus
            reveal-password
          />
          <KunInput
            v-model="confirmPassword"
            :label="t('field.passwordAgain')"
            type="password"
            size="lg"
            :placeholder="t('field.newPasswordAgainHint')"
            required
            reveal-password
          />

          <AuthNotice v-if="error">{{ error }}</AuthNotice>

          <KunButton
            type="submit"
            color="primary"
            size="lg"
            full-width
            :loading="isLoading"
            :disabled="isLoading || !token"
          >
            {{ isLoading ? t('reset.submitting') : t('reset.submit') }}
          </KunButton>
        </div>
      </form>

      <p class="text-default-500 mt-8 text-center text-sm">
        {{ t('reset.expired') }}
        <NuxtLink
          to="/auth/forgot-password"
          class="text-primary font-medium hover:underline"
        >
          {{ t('reset.again') }}
        </NuxtLink>
      </p>
    </template>
  </AuthShell>
</template>
