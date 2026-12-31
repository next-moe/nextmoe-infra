<script setup lang="ts">
import { resolveAvatarUrl } from '~~/shared/utils/resolveImage'
import { roleColor, roleLabel, primaryRole, needsStepUp } from '~/constants/roles'

const { t } = useI18n()

const props = defineProps<{
  sessions: BagSession[]
  clientName?: string
  switchingSub?: string | null
}>()

const emit = defineEmits<{
  pick: [sub: string]
  add: []
}>()

const cdnBase = useRuntimeConfig().public.imageCdnBase as string

const avatarSrc = (session: BagSession) =>
  resolveAvatarUrl(session, { cdnBase, variant: '100' }, '')

const isSwitching = computed(() => !!props.switchingSub)
</script>

<template>
  <div class="space-y-6">
    <div class="text-center">
      <div class="bg-primary-50 mx-auto mb-4 inline-flex size-14 items-center justify-center rounded-2xl">
        <KunIcon name="lucide:users" class="text-primary size-7" />
      </div>
      <h1 class="text-foreground text-xl font-bold">{{ t('chooser.title') }}</h1>
      <i18n-t
        keypath="chooser.continue"
        tag="p"
        class="text-default-500 mt-2 text-sm"
        scope="global"
      >
        <template #app>
          <span class="text-foreground font-medium">{{
            clientName
              ? t('authorize.appName', { name: clientName })
              : t('authorize.app')
          }}</span>
        </template>
      </i18n-t>
    </div>

    <ul class="space-y-2">
      <li v-for="session in sessions" :key="session.sub">
        <button
          type="button"
          class="border-default-200 hover:border-primary-200 hover:bg-primary-50 flex w-full items-center gap-3 rounded-xl border p-3 text-left transition-colors disabled:cursor-not-allowed disabled:opacity-60"
          :disabled="isSwitching"
          @click="emit('pick', session.sub)"
        >
          <KunAvatar
            :user="{ id: 0, name: session.name, avatar: avatarSrc(session) }"
            size="md"
            :is-navigation="false"
          />
          <div class="min-w-0 flex-1">
            <div class="flex items-center gap-2">
              <span class="text-foreground truncate font-medium">{{ session.name }}</span>
              <KunChip
                v-if="primaryRole(session.roles)"
                :color="roleColor(primaryRole(session.roles))"
                variant="flat"
                size="sm"
              >
                {{ t(roleLabel(primaryRole(session.roles))) }}
              </KunChip>
              <KunChip
                v-if="session.active"
                color="primary"
                variant="flat"
                size="sm"
              >
                {{ t('switcher.current') }}
              </KunChip>
            </div>
            <p class="text-default-400 truncate text-sm">{{ session.email }}</p>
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
            class="text-primary size-5 shrink-0 animate-spin"
          />
          <KunIcon
            v-else
            name="lucide:chevron-right"
            class="text-default-300 size-5 shrink-0"
          />
        </button>
      </li>
    </ul>

    <KunDivider />

    <button
      type="button"
      class="hover:bg-default-100 flex w-full items-center gap-3 rounded-xl p-3 text-left transition-colors disabled:cursor-not-allowed disabled:opacity-60"
      :disabled="isSwitching"
      @click="emit('add')"
    >
      <span class="border-default-200 text-default-400 flex size-10 shrink-0 items-center justify-center rounded-full border border-dashed">
        <KunIcon name="lucide:plus" class="size-5" />
      </span>
      <span class="text-default-500 font-medium">{{ t('chooser.other') }}</span>
    </button>
  </div>
</template>
