<script setup lang="ts">
import { AUTH_ART } from '~/constants/auth-art'
import { CONSENT_CLAIMS, IDENTITY_SCOPES } from '~/constants/consent'
import { needsStepUp, roleLabel } from '~/constants/roles'
import { resolveAvatarUrl } from '~~/shared/utils/resolveImage'

interface ClientPublicInfo {
  id: string
  name: string
  auto_consent: boolean
  site_domain: string
  logo_url?: string
  third_party: boolean
}

const { t, te } = useI18n()
const apiMessage = useApiMessage()
const route = useRoute()
const router = useRouter()
const auth = useAuth()
const api = useApi()
const accountSwitch = useAccountSwitch()

const isLoading = ref(false)
const error = ref('')
const showChooser = ref(false)
const bagSessions = ref<BagSession[]>([])
const switchingSub = ref<string | null>(null)
const clientInfo = ref<ClientPublicInfo | null | undefined>(undefined)
const autoConsenting = ref(false)
const needsLogin = ref(false)

const clientId = computed(() => route.query.client_id as string)
const redirectUri = computed(() => route.query.redirect_uri as string)
const responseType = computed(() => route.query.response_type as string)
const scope = computed(() => route.query.scope as string)
const state = computed(() => route.query.state as string)
const codeChallenge = computed(() => route.query.code_challenge as string | undefined)
const codeChallengeMethod = computed(() => route.query.code_challenge_method as string | undefined)
const forceLogin = computed(() => route.query.prompt === 'login')
const promptSelectAccount = computed(() => route.query.prompt === 'select_account')
const promptNone = computed(() => route.query.prompt === 'none')
const loginHint = computed(() => route.query.login_hint as string | undefined)
const nonce = computed(() => route.query.nonce as string | undefined)
const uiLocales = computed(() => route.query.ui_locales as string | undefined)

const buildAuthorizeUrl = (extra?: Record<string, string>) => {
  const params = new URLSearchParams()
  params.set('client_id', clientId.value)
  params.set('redirect_uri', redirectUri.value)
  params.set('response_type', responseType.value)
  if (scope.value) params.set('scope', scope.value)
  params.set('state', state.value)
  if (codeChallenge.value) params.set('code_challenge', codeChallenge.value)
  if (codeChallengeMethod.value) params.set('code_challenge_method', codeChallengeMethod.value)
  if (nonce.value) params.set('nonce', nonce.value)
  if (uiLocales.value) params.set('ui_locales', uiLocales.value)
  if (extra) {
    for (const [k, v] of Object.entries(extra)) params.set(k, v)
  }
  return `/oauth/authorize?${params.toString()}`
}

const currentUrl = computed(() => buildAuthorizeUrl())

const scopeList = computed(() => {
  if (!scope.value) return []
  return scope.value.split(/[\s+]/).filter(Boolean)
})

// ScopeGrants in oauth_service.go reads an empty scope as "grants everything",
// so an empty one must widen this list rather than empty it.
const grantsScope = (name: string) =>
  scopeList.value.length === 0 || scopeList.value.includes(name)

const cdnBase = useRuntimeConfig().public.imageCdnBase as string

const claimRows = computed(() => {
  const user = auth.user.value
  if (!user) return []
  const values: Record<string, string> = {
    picture: resolveAvatarUrl(user, { cdnBase, variant: '256' }, ''),
    name: user.name,
    email: user.email,
    sub: user.uuid,
    roles: (user.roles ?? [])
      .map((role) => t(roleLabel(role)))
      .join(t('common.listSeparator')),
    // Blank rather than a guess: the two fields ride only on /auth/me, and a
    // store restored from an older session has them undefined — which the
    // effective rule would read as hide even for an account set to show.
    content: user.nsfw_display
      ? t(
          `nsfw.${effectiveNsfwDisplay(user.adult_confirmed_at, user.nsfw_display)}.label`
        )
      : '',
  }
  return CONSENT_CLAIMS.filter((c) => !c.scope || grantsScope(c.scope)).map(
    (c) => ({ ...c, value: values[c.key] ?? '' })
  )
})

const actionScopes = computed(() =>
  scopeList.value.filter((s) => !IDENTITY_SCOPES.includes(s))
)

const respondWithError = async (errCode: string): Promise<void> => {
  const res = await api.post<{ redirect_url: string }>(
    '/oauth/authorize/error',
    {
      client_id: clientId.value,
      redirect_uri: redirectUri.value,
      state: state.value,
      error: errCode,
    }
  )
  if (res.code === 0) {
    window.location.href = res.data.redirect_url
    return
  }
  autoConsenting.value = false
  needsLogin.value = false
  error.value = apiMessage(res, t('authorize.badCallback'))
}

onMounted(async () => {
  if (!clientId.value || !redirectUri.value || !state.value) {
    error.value = t('authorize.missingParams')
    return
  }

  if (forceLogin.value) {
    needsLogin.value = true
  } else if (!auth.isLoggedIn.value) {
    const refreshed = await auth.refreshAccessToken()
    if (!refreshed) {
      needsLogin.value = true
    }
  }

  // A live refresh cookie with an empty user store is a real state — the
  // persisted user is browser storage and can be cleared on its own. Without
  // this the consent screen would name the fields it is about to hand over and
  // have no values to put beside them.
  if (!needsLogin.value && !auth.user.value) {
    if (!(await auth.fetchUser())) {
      needsLogin.value = true
    }
  }

  try {
    const meta = await api.get<ClientPublicInfo>('/oauth/client-info', {
      client_id: clientId.value,
    })
    if (meta.code === 0) {
      clientInfo.value = meta.data
    } else {
      clientInfo.value = null
    }
  } catch {
    clientInfo.value = null
  }

  if (promptNone.value) {
    if (needsLogin.value || !auth.isLoggedIn.value) {
      await respondWithError('login_required')
      return
    }
    if (!clientInfo.value?.auto_consent) {
      await respondWithError('consent_required')
      return
    }
    await maybeAutoConsent()
    return
  }

  if (!needsLogin.value && auth.isLoggedIn.value) {
    const handled = await handleMultiAccount()
    if (handled) return
  }

  await maybeAutoConsent()
})

const handleMultiAccount = async (): Promise<boolean> => {
  if (!loginHint.value && !promptSelectAccount.value) return false

  bagSessions.value = await accountSwitch.listBagSessions()

  if (loginHint.value) {
    const hint = loginHint.value
    const match = bagSessions.value.find(
      (s) => s.sub === hint || s.email === hint
    )
    if (match) {
      if (match.active) return false
      const result = await accountSwitch.switchAccount(match.sub)
      if (result.ok) {
        window.location.href = buildAuthorizeUrl()
        return true
      }
      if (result.stepUp) {
        redirectStepUp(match.sub)
        return true
      }
      showChooser.value = true
      return true
    }
    if (!promptSelectAccount.value) return false
  }

  showChooser.value = true
  return true
}

const maybeAutoConsent = async () => {
  if (
    !needsLogin.value &&
    auth.isLoggedIn.value &&
    clientInfo.value?.auto_consent
  ) {
    autoConsenting.value = true
    await handleApprove()
  }
}

const redirectStepUp = (sub: string) => {
  const target = buildAuthorizeUrl({ login_hint: sub })
  router.push(`/auth/login?force=1&redirect=${encodeURIComponent(target)}`)
}

const handleChooserPick = async (sub: string) => {
  if (switchingSub.value) return
  const target = bagSessions.value.find((s) => s.sub === sub)
  if (target && needsStepUp(target.roles)) {
    redirectStepUp(sub)
    return
  }
  switchingSub.value = sub
  error.value = ''
  try {
    const result = await accountSwitch.switchAccount(sub)
    if (result.ok) {
      window.location.href = buildAuthorizeUrl()
      return
    }
    if (result.stepUp) {
      redirectStepUp(sub)
      return
    }
    error.value = t('authorize.switchFailed')
  } finally {
    switchingSub.value = null
  }
}

const handleChooserAdd = () => {
  router.push(`/auth/login?force=1&redirect=${encodeURIComponent(currentUrl.value)}`)
}

const goLogin = () => {
  // force/reauth only on step-up re-entry (authorize reloaded with force=1);
  // a first-time anonymous login must not get the "switch account" copy.
  const stepUp = forceLogin.value ? 'force=1&reauth=1&' : ''
  router.push(
    `/auth/login?${stepUp}redirect=${encodeURIComponent(currentUrl.value)}`
  )
}

const goRegister = () => {
  router.push(`/auth/register?redirect=${encodeURIComponent(currentUrl.value)}`)
}

const handleApprove = async () => {
  isLoading.value = true
  error.value = ''

  try {
    const body: Record<string, unknown> = {
      client_id: clientId.value,
      redirect_uri: redirectUri.value,
      response_type: responseType.value,
      scope: scope.value,
      state: state.value,
    }
    if (codeChallenge.value) body.code_challenge = codeChallenge.value
    if (codeChallengeMethod.value) body.code_challenge_method = codeChallengeMethod.value
    if (nonce.value) body.nonce = nonce.value

    const response = await api.post<{ redirect_url: string }>('/oauth/authorize/consent', body)

    if (response.code === 0) {
      window.location.href = response.data.redirect_url
    } else {
      error.value = apiMessage(response, t('authorize.failed'))
      autoConsenting.value = false
    }
  } catch (e: unknown) {
    error.value = e instanceof Error ? e.message : t('authorize.failed')
    autoConsenting.value = false
  } finally {
    isLoading.value = false
  }
}

const handleDeny = async () => {
  isLoading.value = true
  try {
    await respondWithError('access_denied')
  } finally {
    isLoading.value = false
  }
}
</script>

<template>
  <AuthShell :art="AUTH_ART.authorize">
    <template v-if="error && !clientId">
      <AuthOutcome
        tone="danger"
        icon="lucide:circle-alert"
        :title="t('authorize.impossible')"
        :description="error"
      />
    </template>

    <template v-else-if="needsLogin">
      <OauthAuthorizeHandshake
        :client-name="clientInfo?.name"
        :client-logo="clientInfo?.logo_url"
      />

      <div class="mt-8 mb-8">
        <h1
          class="text-foreground text-[1.75rem] leading-tight font-semibold tracking-tight"
        >
          {{ t('authorize.loginNeeded') }}
        </h1>
        <i18n-t
          v-if="clientInfo"
          keypath="authorize.wants"
          tag="p"
          class="text-default-500 mt-3 text-sm leading-relaxed"
          scope="global"
        >
          <template #app>
            <span class="text-foreground font-medium">{{
              t('authorize.appName', { name: clientInfo.name })
            }}</span>
          </template>
        </i18n-t>
        <p v-else class="text-default-500 mt-3 text-sm leading-relaxed">
          {{ t('authorize.someApp') }}
        </p>
        <p class="text-default-400 mt-2 text-xs">
          {{ t('authorize.autoAfterLogin') }}
        </p>
      </div>

      <div class="space-y-2.5">
        <KunButton color="primary" size="lg" full-width @click="goLogin">
          {{ t('authorize.loginContinue') }}
        </KunButton>
        <KunButton
          color="default"
          variant="light"
          size="lg"
          full-width
          @click="handleDeny"
        >
          {{ t('common.cancel') }}
        </KunButton>
      </div>

      <p class="text-default-500 mt-8 text-center text-sm">
        {{ t('login.noAccount') }}
        <button
          type="button"
          class="text-primary font-medium hover:underline"
          @click="goRegister"
        >{{ t('login.register') }}</button>
      </p>
    </template>

    <div
      v-else-if="autoConsenting || clientInfo === undefined"
      class="flex flex-col items-center py-14 text-center"
    >
      <KunIcon
        name="lucide:loader-circle"
        class="text-primary mb-5 size-8 animate-spin"
      />
      <p class="text-default-500 text-sm">
        {{ autoConsenting ? t('authorize.returning') : t('common.loading') }}
      </p>
    </div>

    <div v-else-if="showChooser" class="space-y-4">
      <OauthAuthorizeAccountChooser
        :sessions="bagSessions"
        :client-name="clientInfo?.name"
        :switching-sub="switchingSub"
        @pick="handleChooserPick"
        @add="handleChooserAdd"
      />
      <AuthNotice v-if="error">{{ error }}</AuthNotice>
    </div>

    <template v-else>
      <OauthAuthorizeHandshake
        :client-name="clientInfo?.name"
        :client-logo="clientInfo?.logo_url"
      />

      <div class="mt-7 mb-6">
        <h1
          class="text-foreground text-[1.75rem] leading-tight font-semibold tracking-tight"
        >
          {{ t('authorize.request') }}
        </h1>
        <i18n-t
          v-if="clientInfo"
          keypath="authorize.asking"
          tag="p"
          class="text-default-500 mt-3 text-sm"
          scope="global"
        >
          <template #app>
            <span class="text-foreground font-medium">{{
              t('authorize.appName', { name: clientInfo.name })
            }}</span>
          </template>
        </i18n-t>
        <p v-else class="text-default-500 mt-3 text-sm">
          {{ t('authorize.someApp') }}
        </p>
      </div>

      <AuthNotice v-if="clientInfo?.third_party" tone="warning" class="mb-5">
        <i18n-t keypath="authorize.thirdParty" tag="span" scope="global">
          <template #kind>
            <span class="font-medium">{{ t('authorize.thirdPartyKind') }}</span>
          </template>
        </i18n-t>
      </AuthNotice>

      <div
        v-if="claimRows.length"
        class="border-default-200 mb-4 overflow-hidden rounded-xl border"
      >
        <p
          class="border-default-200 text-default-500 border-b px-4 py-2.5 text-xs tracking-wide"
        >
          {{ t('authorize.reads') }}
        </p>
        <ul class="divide-default-100 divide-y">
          <li
            v-for="c in claimRows"
            :key="c.key"
            class="flex items-center justify-between gap-4 px-4 py-2.5"
          >
            <span class="flex shrink-0 flex-col">
              <span class="text-foreground text-sm">{{ t(`claim.${c.key}`) }}</span>
              <span class="text-default-300 font-mono text-[0.7rem]">
                {{ c.field }}
              </span>
            </span>
            <img
              v-if="c.key === 'picture' && c.value"
              :src="c.value"
              alt=""
              width="32"
              height="32"
              class="border-default-200 size-8 shrink-0 rounded-lg border object-cover"
            >
            <span
              v-else
              class="min-w-0 truncate text-sm"
              :class="[
                c.value ? 'text-default-600' : 'text-default-300',
                c.key === 'sub' && 'font-mono text-xs'
              ]"
            >
              {{ c.value || t('authorize.unset') }}
            </span>
          </li>
        </ul>
      </div>

      <div
        v-if="actionScopes.length"
        class="border-default-200 mb-4 overflow-hidden rounded-xl border"
      >
        <p
          class="border-default-200 text-default-500 border-b px-4 py-2.5 text-xs tracking-wide"
        >
          {{ t('authorize.actions') }}
        </p>
        <ul class="divide-default-100 divide-y">
          <li
            v-for="s in actionScopes"
            :key="s"
            class="text-foreground flex items-center gap-3 px-4 py-2.5 text-sm"
          >
            <KunIcon name="lucide:check" class="text-success size-4 shrink-0" />
            {{ te(`scope.${s}`) ? t(`scope.${s}`) : s }}
          </li>
        </ul>
      </div>

      <p class="text-default-400 mb-5 text-xs leading-relaxed">
        {{ t('authorize.notShared') }}
      </p>

      <AuthNotice v-if="error" class="mb-4">{{ error }}</AuthNotice>

      <div class="space-y-2.5">
        <KunButton
          color="primary"
          size="lg"
          full-width
          :loading="isLoading"
          :disabled="isLoading"
          @click="handleApprove"
        >
          {{ isLoading ? t('authorize.approving') : t('authorize.approve') }}
        </KunButton>
        <KunButton
          color="default"
          variant="light"
          size="lg"
          full-width
          @click="handleDeny"
        >
          {{ t('authorize.deny') }}
        </KunButton>
      </div>

      <p class="text-default-400 mt-6 text-center text-xs break-all">
        {{ t('authorize.returnTo', { address: redirectUri }) }}
      </p>
    </template>
  </AuthShell>
</template>
