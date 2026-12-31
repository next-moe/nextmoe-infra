<script setup lang="ts">
import { AUTH_ART } from '~/constants/auth-art'
import { FEDERATION_PROVIDER_LABEL } from '~/constants/federation'

const { t } = useI18n()
const apiMessage = useApiMessage()
const auth = useAuth()
const api = useApi()
const router = useRouter()
const route = useRoute()

const token = ref('')
const pending = ref<FederationPendingResponse | null>(null)
const phase = ref<'loading' | 'expired' | 'ready'>(
  typeof route.query.token === 'string' && route.query.token
    ? 'loading'
    : 'expired'
)

const name = ref('')
const email = ref('')
const password = ref('')
const confirmPassword = ref('')
const code = ref('')

const error = ref('')
const success = ref('')
const isLoading = ref(false)
const codeSent = ref(false)
const countdown = ref(0)

let timer: ReturnType<typeof setInterval> | null = null

const startCountdown = () => {
  countdown.value = 60
  timer = setInterval(() => {
    countdown.value--
    if (countdown.value <= 0 && timer) {
      clearInterval(timer)
      timer = null
    }
  }, 1000)
}

onUnmounted(() => {
  if (timer) clearInterval(timer)
})

const redirectUrl = computed(() => route.query.redirect as string | undefined)

const isSafeRedirect = (url: string): boolean => {
  if (url.startsWith('//')) return false
  if (url.startsWith('/')) return true
  try {
    return new URL(url).origin === window.location.origin
  } catch {
    return false
  }
}

const providerLabel = computed(
  () =>
    FEDERATION_PROVIDER_LABEL[pending.value?.provider ?? ''] ??
    t('federation.other')
)

const emailLocked = computed(() => pending.value?.email_locked === true)

const navigateAfterComplete = () => {
  const r = redirectUrl.value
  if (r && isSafeRedirect(r)) {
    if (r.startsWith('/')) router.push(r)
    else window.location.href = r
  } else {
    router.push('/profile')
  }
}

const goLogin = () => {
  const r = redirectUrl.value
  if (r && isSafeRedirect(r)) {
    router.push(`/auth/login?redirect=${encodeURIComponent(r)}`)
  } else {
    router.push('/auth/login')
  }
}

const validateNamePassword = (): boolean => {
  if (!isValidName(name.value)) {
    error.value = t('form.nameRule')
    return false
  }
  if (password.value.length < 6) {
    error.value = t('form.passwordShort')
    return false
  }
  if (password.value !== confirmPassword.value) {
    error.value = t('form.passwordMismatch')
    return false
  }
  return true
}

const handleSendCode = async () => {
  error.value = ''
  success.value = ''

  if (!validateNamePassword()) return
  if (!email.value || !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email.value)) {
    error.value = t('form.emailInvalid')
    return
  }

  isLoading.value = true
  try {
    const response = await auth.sendRegisterCode(name.value, email.value)
    if (response.code === 0) {
      codeSent.value = true
      success.value = t('form.codeSent')
      startCountdown()
    } else {
      error.value = apiMessage(response, t('form.sendFailed'))
    }
  } catch (e: unknown) {
    error.value = e instanceof Error ? e.message : t('form.sendFailed')
  } finally {
    isLoading.value = false
  }
}

const handleComplete = async () => {
  error.value = ''
  success.value = ''

  if (!validateNamePassword()) return
  if (!emailLocked.value) {
    if (!email.value || !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email.value)) {
      error.value = t('form.emailInvalid')
      return
    }
    if (!code.value || code.value.length !== 6) {
      error.value = t('form.codeRequired')
      return
    }
  }

  isLoading.value = true
  try {
    const response = await auth.completeFederation(
      emailLocked.value
        ? {
            token: token.value,
            name: name.value,
            password: password.value
          }
        : {
            token: token.value,
            name: name.value,
            password: password.value,
            email: email.value,
            code: code.value
          }
    )
    if (response.code === 0) {
      navigateAfterComplete()
    } else {
      error.value = apiMessage(response, t('register.failed'))
    }
  } catch (e: unknown) {
    error.value = e instanceof Error ? e.message : t('register.failed')
  } finally {
    isLoading.value = false
  }
}

onMounted(async () => {
  if (phase.value === 'expired') return
  const given = route.query.token
  if (typeof given !== 'string' || !given) {
    phase.value = 'expired'
    return
  }
  token.value = given
  const response = await api.get<FederationPendingResponse>(
    '/auth/federation/pending',
    { token: given }
  )
  if (response.code !== 0 || !response.data) {
    phase.value = 'expired'
    return
  }
  pending.value = response.data
  name.value = response.data.suggested_name || ''
  phase.value = 'ready'
})
</script>

<template>
  <AuthShell :art="AUTH_ART.federation">
    <div
      v-if="phase === 'loading'"
      class="text-default-500 flex items-center gap-2 py-10 text-sm"
    >
      <KunIcon name="lucide:loader-circle" class="size-4 animate-spin" />
      {{ t('common.loading') }}
    </div>

    <template v-else-if="phase === 'expired'">
      <AuthOutcome
        tone="danger"
        icon="lucide:clock-alert"
        :title="t('federation.expired')"
        :description="t('federation.expiredHint')"
      />
      <KunButton color="primary" size="lg" full-width @click="goLogin">
        {{ t('federation.back') }}
      </KunButton>
    </template>

    <template v-else>
      <AuthHeading
        :title="t('federation.title')"
        :subtitle="t('federation.subtitle', { provider: providerLabel })"
      />

      <form @submit.prevent>
        <div class="space-y-4">
          <KunInput
            v-model="name"
            :label="t('field.name')"
            type="text"
            size="lg"
            :placeholder="t('field.nameHint')"
            required
            autofocus
            :disabled="codeSent"
          />

          <div
            v-if="emailLocked"
            class="border-default-200 bg-default-50 rounded-xl border p-4"
          >
            <p class="text-default-400 text-xs">{{ t('field.email') }}</p>
            <p class="text-foreground mt-1 text-sm break-all">
              {{ pending?.email }}
            </p>
            <p class="text-default-500 mt-2 flex items-center gap-1.5 text-xs">
              <KunIcon name="lucide:badge-check" class="text-success size-3.5" />
              {{ t('federation.verified', { provider: providerLabel }) }}
            </p>
          </div>
          <KunInput
            v-else
            v-model="email"
            :label="t('field.email')"
            type="email"
            size="lg"
            :placeholder="t('field.emailCodeHint')"
            required
            :disabled="codeSent"
          />

          <KunInput
            v-model="password"
            :label="t('field.password')"
            type="password"
            size="lg"
            :placeholder="t('field.passwordRule')"
            required
            reveal-password
            :disabled="codeSent"
          />
          <KunInput
            v-model="confirmPassword"
            :label="t('field.passwordAgain')"
            type="password"
            size="lg"
            :placeholder="t('field.passwordAgainHint')"
            required
            reveal-password
            :disabled="codeSent"
          />

          <KunInput
            v-if="!emailLocked && codeSent"
            v-model="code"
            :label="t('field.code')"
            type="text"
            size="lg"
            :placeholder="t('field.codeHint')"
            maxlength="6"
            autofocus
          />

          <AuthNotice v-if="error">{{ error }}</AuthNotice>
          <AuthNotice v-if="success" tone="success">{{ success }}</AuthNotice>

          <KunButton
            v-if="emailLocked"
            type="button"
            color="primary"
            size="lg"
            full-width
            :loading="isLoading"
            :disabled="isLoading"
            @click="handleComplete"
          >
            {{ isLoading ? t('register.submitting') : t('federation.title') }}
          </KunButton>

          <div v-else class="flex gap-3">
            <KunButton
              v-if="!codeSent"
              type="button"
              color="primary"
              size="lg"
              full-width
              :loading="isLoading"
              :disabled="isLoading"
              @click="handleSendCode"
            >
              {{ isLoading ? t('form.sending') : t('form.sendCode') }}
            </KunButton>

            <template v-else>
              <KunButton
                type="button"
                color="default"
                variant="bordered"
                size="lg"
                :disabled="countdown > 0 || isLoading"
                @click="handleSendCode"
              >
                {{ countdown > 0 ? `${countdown}s` : t('form.resend') }}
              </KunButton>
              <KunButton
                type="button"
                color="primary"
                size="lg"
                class="flex-1"
                :loading="isLoading"
                :disabled="isLoading || !code"
                @click="handleComplete"
              >
                {{ isLoading ? t('register.submitting') : t('federation.title') }}
              </KunButton>
            </template>
          </div>
        </div>
      </form>
    </template>
  </AuthShell>
</template>
