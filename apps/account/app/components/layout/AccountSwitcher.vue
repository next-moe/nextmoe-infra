<script setup lang="ts">
import { cn } from '@kungal/ui-core'
import { resolveAvatarUrl } from '~~/shared/utils/resolveImage'
import type { BagSession } from '~~/shared/types/user'
import { roleColor, roleLabel, primaryRole, needsStepUp } from '~/constants/roles'


const { t } = useI18n()
const auth = useAuth()
const { listBagSessions, switchAccount, logoutAccount, logoutAllAccounts } =
  useAccountSwitch()

const cdnBase = useRuntimeConfig().public.imageCdnBase as string

const headerAvatar = computed(() =>
  resolveAvatarUrl(auth.user.value, { cdnBase, variant: '100' }, '')
)

// second KunPopover (no competing focus-trap / collision logic).
const isSwitcherOpen = ref(false)
const sessions = ref<BagSession[]>([])
const isLoading = ref(false)
const hasLoaded = ref(false)
const switchingSub = ref<string | null>(null)

const popoverRef = useTemplateRef('popover')

const loadSessions = async () => {
  if (hasLoaded.value || isLoading.value) return
  isLoading.value = true
  try {
    sessions.value = await listBagSessions()
  } finally {
    isLoading.value = false
    hasLoaded.value = true
  }
}

const onTriggerClick = () => {
  if (!hasLoaded.value) loadSessions()
}

const toggleSwitcher = () => {
  isSwitcherOpen.value = !isSwitcherOpen.value
  if (isSwitcherOpen.value) loadSessions()
}

const sessionAvatar = (session: BagSession) =>
  resolveAvatarUrl(session, { cdnBase, variant: '100' }, '')

const goStepUp = (session: BagSession) =>
  navigateTo(`/auth/login?force=1&account=${encodeURIComponent(session.email)}`)

const handleSwitch = async (session: BagSession) => {
  if (session.active || switchingSub.value) return
  if (needsStepUp(session.roles)) {
    await goStepUp(session)
    return
  }
  switchingSub.value = session.sub
  try {
    const result = await switchAccount(session.sub)
    if (result.ok) {
      window.location.reload()
      return
    }
    if (result.stepUp) {
      await goStepUp(session)
      return
    }
    hasLoaded.value = false
    await loadSessions()
  } finally {
    switchingSub.value = null
  }
}

const handleAddAccount = async () => {
  popoverRef.value?.close()
  await navigateTo('/auth/login?force=1')
}

const handleSettings = async () => {
  popoverRef.value?.close()
  await navigateTo('/settings')
}

const handleLogoutCurrent = async () => {
  popoverRef.value?.close()
  if (!hasLoaded.value) await loadSessions()
  const currentSub = auth.user.value?.uuid
  const next = sessions.value.find(
    (s) => s.sub !== currentSub && !needsStepUp(s.roles)
  )
  if (next && currentSub) {
    const result = await switchAccount(next.sub)
    if (result.ok) {
      try {
        await logoutAccount(currentSub)
      } catch {
        // ignore — proceed to reload as the new account
      }
      window.location.reload()
      return
    }
  }
  await auth.logout()
}

const handleLogoutAll = async () => {
  popoverRef.value?.close()
  await logoutAllAccounts()
  await auth.logout()
}
</script>

<template>
  <KunPopover
    v-if="auth.user.value"
    ref="popover"
    position="bottom-end"
    inner-class="w-72"
  >
    <template #trigger>
      <button
        type="button"
        class="flex items-center gap-2 rounded-full transition-opacity hover:opacity-80 md:gap-3"
        :aria-label="t('switcher.menu')"
        @click="onTriggerClick"
      >
        <span class="text-default-500 hidden text-sm sm:inline">
          {{ auth.user.value.name }}
        </span>
        <KunAvatar
          :user="{ id: 0, name: auth.user.value.name, avatar: headerAvatar }"
          size="md"
          :is-navigation="false"
        />
      </button>
    </template>

    <div class="py-1">
      <div class="border-default-200 flex items-center gap-3 border-b px-3 pb-3 pt-2">
        <KunAvatar
          :user="{ id: 0, name: auth.user.value.name, avatar: headerAvatar }"
          size="md"
          :is-navigation="false"
        />
        <div class="min-w-0 flex-1">
          <div class="flex items-center gap-1.5">
            <p class="text-foreground truncate text-sm font-medium">
              {{ auth.user.value.name }}
            </p>
            <KunChip
              v-if="primaryRole(auth.user.value.roles)"
              :color="roleColor(primaryRole(auth.user.value.roles))"
              variant="flat"
              size="sm"
            >
              {{ t(roleLabel(primaryRole(auth.user.value.roles))) }}
            </KunChip>
          </div>
          <p class="text-default-400 truncate text-xs">
            {{ auth.user.value.email }}
          </p>
        </div>
      </div>

      <button
        type="button"
        class="text-default-500 hover:bg-default-100 hover:text-foreground flex w-full items-center gap-3 px-3 py-2 text-sm transition-colors"
        @click="handleSettings"
      >
        <KunIcon name="lucide:settings" class="size-4 shrink-0" />
        <span class="flex-1 text-left">{{ t('layout.settings') }}</span>
      </button>

      <button
        type="button"
        class="text-default-500 hover:bg-default-100 hover:text-foreground flex w-full items-center gap-3 px-3 py-2 text-sm transition-colors"
        @click="toggleSwitcher"
      >
        <KunIcon name="lucide:users" class="size-4 shrink-0" />
        <span class="flex-1 text-left">{{ t('switcher.switch') }}</span>
        <KunIcon
          :name="isSwitcherOpen ? 'lucide:chevron-up' : 'lucide:chevron-down'"
          class="size-4 shrink-0"
        />
      </button>

      <div v-if="isSwitcherOpen" class="bg-default-50 py-1">
        <div
          v-if="isLoading"
          class="text-default-400 flex items-center justify-center gap-2 px-3 py-3 text-sm"
        >
          <KunIcon name="lucide:loader-circle" class="size-4 animate-spin" />
          <span>{{ t('common.loading') }}</span>
        </div>

        <template v-else>
          <button
            v-for="session in sessions"
            :key="session.sub"
            type="button"
            :disabled="!!switchingSub"
            :class="
              cn(
                'flex w-full items-center gap-3 px-3 py-2 text-left transition-colors',
                session.active
                  ? 'cursor-default'
                  : 'hover:bg-default-100 disabled:cursor-not-allowed disabled:opacity-60'
              )
            "
            @click="handleSwitch(session)"
          >
            <KunAvatar
              :user="{ id: 0, name: session.name, avatar: sessionAvatar(session) }"
              size="sm"
              :is-navigation="false"
            />
            <div class="min-w-0 flex-1">
              <div class="flex items-center gap-1.5">
                <p class="text-foreground truncate text-sm">{{ session.name }}</p>
                <KunChip
                  v-if="primaryRole(session.roles)"
                  :color="roleColor(primaryRole(session.roles))"
                  variant="flat"
                  size="sm"
                >
                  {{ t(roleLabel(primaryRole(session.roles))) }}
                </KunChip>
              </div>
              <p class="text-default-400 truncate text-xs">{{ session.email }}</p>
              <p
                v-if="!session.active && needsStepUp(session.roles)"
                class="text-warning text-xs"
              >
                {{ t('switcher.stepUp') }}
              </p>
            </div>
            <KunIcon
              v-if="switchingSub === session.sub"
              name="lucide:loader-circle"
              class="text-default-400 size-4 shrink-0 animate-spin"
            />
            <span
              v-else-if="session.active"
              class="text-primary shrink-0 text-xs font-medium"
            >
              {{ t('switcher.current') }}
            </span>
          </button>

          <p
            v-if="!sessions.length"
            class="text-default-400 px-3 py-2 text-xs"
          >
            {{ t('switcher.empty') }}
          </p>
        </template>

        <button
          type="button"
          class="text-primary hover:bg-default-100 flex w-full items-center gap-3 px-3 py-2 text-sm transition-colors"
          @click="handleAddAccount"
        >
          <KunIcon name="lucide:plus" class="size-4 shrink-0" />
          <span>{{ t('switcher.add') }}</span>
        </button>
      </div>

      <button
        type="button"
        class="text-danger hover:bg-danger-50 border-default-200 mt-1 flex w-full items-center gap-3 border-t px-3 py-2 text-sm transition-colors"
        @click="handleLogoutCurrent"
      >
        <KunIcon name="lucide:log-out" class="size-4 shrink-0" />
        <span>{{ t('switcher.logout') }}</span>
      </button>
      <button
        v-if="sessions.length > 1"
        type="button"
        class="text-default-500 hover:bg-default-100 hover:text-danger flex w-full items-center gap-3 px-3 py-2 text-sm transition-colors"
        @click="handleLogoutAll"
      >
        <KunIcon name="lucide:log-out" class="size-4 shrink-0" />
        <span>{{ t('switcher.logoutAll') }}</span>
      </button>
    </div>
  </KunPopover>
</template>
