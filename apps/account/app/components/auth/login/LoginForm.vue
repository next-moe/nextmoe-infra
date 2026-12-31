<script setup lang="ts">
import { AUTH_ART } from '~/constants/auth-art'

const { t } = useI18n()
const apiMessage = useApiMessage()
const auth = useAuth()
const router = useRouter()
const route = useRoute()

// federation_stepup comes from hasAdminOrRen in federation_service.go — it
// covers ren too, so its text cannot name a single role.
const FEDERATION_ERRORS = [
  'federation_denied',
  'federation_state',
  'federation_failed',
  'federation_banned',
  'federation_stepup',
  'federation_conflict',
  'federation_disabled'
]

const account = ref((route.query.account as string) || '')
const password = ref('')
const error = ref(
  FEDERATION_ERRORS.includes(String(route.query.error))
    ? t(`login.error.${route.query.error}`)
    : ''
)
const isLoading = ref(false)
const sameAccountName = ref('')

const redirectUrl = computed(() => route.query.redirect as string | undefined)

const forceLogin = computed(() => route.query.force === '1')
const reauth = computed(() => route.query.reauth === '1')

const isSafeRedirect = (url: string): boolean => {
  if (url.startsWith('//')) return false
  if (url.startsWith('/')) return true
  try {
    return new URL(url).origin === window.location.origin
  } catch {
    return false
  }
}

const navigateAfterLogin = () => {
  const r = redirectUrl.value
  if (r && isSafeRedirect(r)) {
    if (r.startsWith('/')) router.push(r)
    else window.location.href = r
  } else {
    router.push('/profile')
  }
}

const handleSubmit = async () => {
  error.value = ''
  sameAccountName.value = ''
  isLoading.value = true

  try {
    const prevUuid = auth.user.value?.uuid
    const response = await auth.login(account.value, password.value)
    if (response.code !== 0) {
      error.value = apiMessage(response, t('login.failed'))
      return
    }

    const next = response.data.user
    // Re-logged the account that's already active → no-op. Don't silently
    if (!reauth.value && prevUuid && next.uuid === prevUuid) {
      sameAccountName.value = next.name
      return
    }
    if (!redirectUrl.value && forceLogin.value && prevUuid) {
      useKunMessage(t('login.switched', { name: next.name }), 'success')
    }
    navigateAfterLogin()
  } catch (e: unknown) {
    error.value = e instanceof Error ? e.message : t('login.failed')
  } finally {
    isLoading.value = false
  }
}

const goBack = () => router.back()

onMounted(async () => {
  if (FEDERATION_ERRORS.includes(String(route.query.error))) {
    const nextQuery = { ...route.query }
    delete nextQuery.error
    await router.replace({ query: nextQuery })
  }

  if (auth.isLoggedIn.value && !forceLogin.value) {
    navigateAfterLogin()
  }
})
</script>

<template>
  <AuthShell :art="AUTH_ART.login">
    <AuthHeading
      :title="forceLogin ? t('login.other') : t('login.welcome')"
      :subtitle="
        forceLogin ? t('login.otherSubtitle') : t('login.subtitle')
      "
    />

    <div
      v-if="sameAccountName"
      class="border-default-200 bg-default-50 mb-6 rounded-xl border p-4 text-sm"
    >
      <i18n-t keypath="login.same" tag="p" class="text-foreground" scope="global">
        <template #name>
          <span class="font-medium">{{ sameAccountName }}</span>
        </template>
      </i18n-t>
      <p class="text-default-500 mt-1">{{ t('login.sameHint') }}</p>
      <KunButton
        color="primary"
        variant="flat"
        size="sm"
        class="mt-3"
        @click="redirectUrl ? navigateAfterLogin() : goBack()"
      >
        {{ redirectUrl ? t('login.continue') : t('login.back') }}
      </KunButton>
    </div>

    <form @submit.prevent="handleSubmit">
      <div class="space-y-5">
        <KunInput
          v-model="account"
          :label="t('field.account')"
          type="text"
          size="lg"
          :placeholder="t('field.accountHint')"
          required
          autofocus
        />

        <div>
          <KunInput
            v-model="password"
            :label="t('field.password')"
            type="password"
            size="lg"
            :placeholder="t('field.passwordHint')"
            required
            reveal-password
          />
          <div class="mt-2 flex justify-end">
            <NuxtLink
              to="/auth/forgot-password"
              class="text-default-400 hover:text-primary text-xs transition-colors"
            >
              {{ t('login.forgot') }}
            </NuxtLink>
          </div>
        </div>

        <AuthNotice v-if="error">{{ error }}</AuthNotice>

        <KunButton
          type="submit"
          color="primary"
          size="lg"
          full-width
          :loading="isLoading"
          :disabled="isLoading"
        >
          {{ isLoading ? t('login.submitting') : t('login.submit') }}
        </KunButton>
      </div>
    </form>

    <AuthFederationButtons />

    <p class="text-default-500 mt-8 text-center text-sm">
      {{ t('login.noAccount') }}
      <NuxtLink
        :to="
          redirectUrl
            ? `/auth/register?redirect=${encodeURIComponent(redirectUrl)}`
            : '/auth/register'
        "
        class="text-primary font-medium hover:underline"
      >{{ t('login.register') }}</NuxtLink>
    </p>
  </AuthShell>
</template>
