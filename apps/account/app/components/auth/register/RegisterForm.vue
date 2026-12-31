<script setup lang="ts">
import { AUTH_ART } from '~/constants/auth-art'

const { t } = useI18n()
const apiMessage = useApiMessage()
const auth = useAuth()
const router = useRouter()
const route = useRoute()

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

const navigateAfterRegister = () => {
  const r = redirectUrl.value
  if (r && isSafeRedirect(r)) {
    if (r.startsWith('/')) router.push(r)
    else window.location.href = r
  } else {
    router.push('/profile')
  }
}

onMounted(() => {
  if (auth.isLoggedIn.value) {
    navigateAfterRegister()
  }
})

const NAME_REGEX = /^[\p{L}\p{N}!~_@#$%^&*()+=-]{1,17}$/u
const INVISIBLE_NAME_CODEPOINTS = [
  0x0009, 0x0020, 0x00a0, 0x00ad, 0x034f, 0x061c,
  0x115f, 0x1160, 0x17b4, 0x17b5, 0x180e,
  0x2000, 0x2001, 0x2002, 0x2003, 0x2004, 0x2005,
  0x2006, 0x2007, 0x2008, 0x2009, 0x200a, 0x200b,
  0x200c, 0x200d, 0x200e, 0x200f, 0x202f, 0x205f,
  0x2060, 0x2061, 0x2062, 0x2063, 0x2064, 0x2065,
  0x206a, 0x206b, 0x206c, 0x206d, 0x206e, 0x206f,
  0x3000, 0x2800, 0x3164, 0xfeff, 0xffa0,
  0x1d159, 0x1d173, 0x1d174, 0x1d175, 0x1d176,
  0x1d177, 0x1d178, 0x1d179, 0x1d17a, 0xe0020
]
const isValidName = (name: string): boolean => {
  for (const cp of INVISIBLE_NAME_CODEPOINTS) {
    if (name.includes(String.fromCodePoint(cp))) return false
  }
  return NAME_REGEX.test(name)
}

const validateStepOne = (): boolean => {
  if (!isValidName(name.value)) {
    error.value = t('form.nameRule')
    return false
  }
  if (!email.value || !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email.value)) {
    error.value = t('form.emailInvalid')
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

  if (!validateStepOne()) return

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

const handleRegister = async () => {
  error.value = ''
  success.value = ''

  if (!code.value || code.value.length !== 6) {
    error.value = t('form.codeRequired')
    return
  }

  isLoading.value = true
  try {
    const response = await auth.register(
      name.value,
      email.value,
      password.value,
      code.value
    )
    if (response.code === 0) {
      navigateAfterRegister()
    } else {
      error.value = apiMessage(response, t('register.failed'))
    }
  } catch (e: unknown) {
    error.value = e instanceof Error ? e.message : t('register.failed')
  } finally {
    isLoading.value = false
  }
}
</script>

<template>
  <AuthShell :art="AUTH_ART.register">
    <AuthHeading
      :title="t('register.heading')"
      :subtitle="t('register.subtitle')"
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
        <KunInput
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
          v-if="codeSent"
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

        <div class="flex gap-3">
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
              @click="handleRegister"
            >
              {{ isLoading ? t('register.submitting') : t('register.submit') }}
            </KunButton>
          </template>
        </div>
      </div>
    </form>

    <AuthFederationButtons />

    <p class="text-default-500 mt-8 text-center text-sm">
      {{ t('register.haveAccount') }}
      <NuxtLink
        :to="
          redirectUrl
            ? `/auth/login?redirect=${encodeURIComponent(redirectUrl)}`
            : '/auth/login'
        "
        class="text-primary font-medium hover:underline"
      >{{ t('register.login') }}</NuxtLink>
    </p>
  </AuthShell>
</template>
