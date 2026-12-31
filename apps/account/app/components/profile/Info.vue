<script setup lang="ts">
import { resolveAvatarUrl } from '~~/shared/utils/resolveImage'
import { MOEMOEPOINT_ICON } from '~/constants/moemoepoint'
import { roleColor, roleLabel } from '~/constants/roles'

const { t, locale } = useI18n()
const auth = useAuth()
const user = auth.user

const cdnBase = useRuntimeConfig().public.imageCdnBase as string
const avatarSrc = computed(() =>
  resolveAvatarUrl(user.value ?? null, { cdnBase, variant: '256' }, '')
)

const formattedDate = computed(() => {
  if (!user.value?.created_at) return ''
  return new Date(user.value.created_at).toLocaleDateString(locale.value, {
    year: 'numeric',
    month: 'long',
    day: 'numeric',
    timeZone: 'Asia/Shanghai'
  })
})
</script>

<template>
  <KunCard v-if="user" padding="none" class="overflow-hidden">
    <ShopBanner
      v-if="user.cosmetics?.profile_background"
      :decoration="user.cosmetics.profile_background"
    />
    <div class="p-6">
      <div class="flex flex-col items-center text-center">
        <KunAvatar
          :user="{
            id: 0,
            name: user.name,
            avatar: avatarSrc,
            avatarDecoration: toAvatarDecoration(user.cosmetics?.avatar_frame)
          }"
          size="original-sm"
          :is-navigation="false"
        />
        <KunButton href="/shop" size="sm" variant="light" class="mt-2">
          {{
            user.cosmetics?.avatar_frame || user.cosmetics?.profile_background
              ? t('profile.changeCosmetic')
              : t('profile.pickCosmetic')
          }}
        </KunButton>

        <h2 class="text-foreground mt-4 text-lg font-semibold">
          {{ user.name }}
        </h2>
        <p class="text-default-400 mt-1 text-sm break-all">{{ user.email }}</p>

        <div
          v-if="user.roles?.length"
          class="mt-4 flex flex-wrap justify-center gap-2"
        >
          <KunChip
            v-for="role in user.roles"
            :key="role"
            :color="roleColor(role)"
            size="sm"
          >
            {{ t(roleLabel(role)) }}
          </KunChip>
        </div>

        <p
          v-if="user.bio"
          class="text-default-500 mt-4 text-sm leading-relaxed"
        >
          {{ user.bio }}
        </p>
      </div>

      <KunContent
        v-if="user.about_html"
        :content="user.about_html"
        compact
        class="border-default-200 mt-6 border-t pt-5 text-sm"
      />

      <div class="border-default-200 mt-6 space-y-3 border-t pt-5 text-sm">
        <div class="flex items-center justify-between gap-3">
          <span class="text-default-400 flex items-center gap-1.5">
            <KunIcon :name="MOEMOEPOINT_ICON" class="size-4" />
            {{ t('profile.points') }}
          </span>
          <span class="text-foreground font-medium">{{
            user.moemoepoint
          }}</span>
        </div>
        <div
          v-if="formattedDate"
          class="flex items-center justify-between gap-3"
        >
          <span class="text-default-400 flex items-center gap-1.5">
            <KunIcon name="lucide:calendar" class="size-4" />
            {{ t('profile.joined') }}
          </span>
          <span class="text-foreground">{{ formattedDate }}</span>
        </div>
      </div>
    </div>
  </KunCard>
</template>
