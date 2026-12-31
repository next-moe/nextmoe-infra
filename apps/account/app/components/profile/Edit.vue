<script setup lang="ts">
import { resolveAvatarUrl } from '~~/shared/utils/resolveImage'
import { PROFILE_ABOUT_MAX } from '~/constants/shop'

const { t } = useI18n()
const apiMessage = useApiMessage()
const auth = useAuth()
const user = auth.user
const userStore = useUserStore()

const name = ref('')
const bio = ref('')
const about = ref('')
const error = ref('')
const success = ref('')
const isLoading = ref(false)

const cdnBase = useRuntimeConfig().public.imageCdnBase as string
const avatarSrc = computed(() =>
  resolveAvatarUrl(user.value, { cdnBase, variant: '256' }, '')
)

const cropKey = ref(0)
const {
  uploading: avatarUploading,
  error: avatarError,
  upload: uploadAvatar,
} = useImageUpload()

// Both writes land in the user store, so never let them overlap: a profile PATCH
// that started before the upload answers with the old hash and would undo it.
const handleAvatarCropped = async (blob: Blob) => {
  if (isLoading.value) return
  const res = await uploadAvatar<{ hash: string }>(
    '/auth/me/avatar',
    blob,
    'avatar.webp'
  )
  if (res && userStore.user) {
    userStore.setUser({ ...userStore.user, avatar_image_hash: res.hash })
    useKunMessage(t('edit.avatarDone'), 'success')
    cropKey.value++
  }
}

watchEffect(() => {
  if (!user.value) return
  name.value = user.value.name ?? ''
  bio.value = user.value.bio ?? ''
  about.value = user.value.about ?? ''
})

const canWriteAbout = computed(
  () => user.value?.perks?.includes('profile_about') ?? false
)
const aboutChanged = computed(() => about.value !== (user.value?.about ?? ''))

const dirty = computed(
  () =>
    !!user.value &&
    (name.value !== (user.value.name ?? '') ||
      bio.value !== (user.value.bio ?? '') ||
      aboutChanged.value)
)

const handleSubmit = async () => {
  if (isLoading.value || avatarUploading.value) return
  error.value = ''
  success.value = ''

  if (name.value.trim().length < 2 || name.value.trim().length > 17) {
    error.value = t('edit.nameLength')
    return
  }
  if (bio.value.length > 107) {
    error.value = t('edit.bioLength')
    return
  }
  if (about.value.length > PROFILE_ABOUT_MAX) {
    error.value = t('edit.aboutLength', { max: PROFILE_ABOUT_MAX })
    return
  }
  if (!dirty.value) {
    error.value = t('edit.unchanged')
    return
  }

  const payload: { name?: string; bio?: string; about?: string } = {}
  if (name.value !== (user.value?.name ?? '')) payload.name = name.value.trim()
  if (bio.value !== (user.value?.bio ?? '')) payload.bio = bio.value
  if (aboutChanged.value) payload.about = about.value

  isLoading.value = true
  try {
    const response = await auth.updateProfile(payload)
    if (response.code === 0) {
      success.value = t('edit.done')
    } else {
      error.value = apiMessage(response, t('common.updateFailed'))
    }
  } catch (e: unknown) {
    error.value = e instanceof Error ? e.message : t('common.updateFailed')
  } finally {
    isLoading.value = false
  }
}
</script>

<template>
  <KunCard class="p-6">
    <h3 class="mb-4 text-lg font-semibold text-foreground">
      <KunIcon name="lucide:user-pen" class="mr-2 inline size-5" />
      {{ t('edit.title') }}
    </h3>

    <div class="mb-4 space-y-2">
      <div class="flex items-center gap-4">
        <KunAvatar
          :user="{ id: 0, name: name || t('common.user'), avatar: avatarSrc }"
          size="lg"
          :is-navigation="false"
        />
        <div class="flex-1">
          <p class="text-sm font-medium text-default-500">{{ t('edit.avatar') }}</p>
          <p class="text-xs text-default-400">
            {{ t('edit.avatarHint') }}
          </p>
        </div>
      </div>
      <CommonAvatarCrop
        :key="cropKey"
        :disabled="avatarUploading"
        @crop="handleAvatarCropped"
      />
      <p
        v-if="avatarUploading"
        class="flex items-center justify-center gap-1 text-xs text-default-400"
      >
        <KunIcon name="lucide:loader-circle" class="size-3 animate-spin" />
        {{ t('edit.uploading') }}
      </p>
      <p v-if="avatarError" class="text-center text-sm text-danger">
        {{ avatarError }}
      </p>
    </div>

    <form class="space-y-4" @submit.prevent="handleSubmit">
      <KunInput
        v-model="name"
        :label="t('field.name')"
        :placeholder="t('edit.nameHint')"
        required
        autocomplete="username"
      />

      <KunTextarea
        v-model="bio"
        :label="t('edit.bio')"
        :placeholder="t('edit.bioHint')"
        :rows="3"
      />

      <KunTextarea
        v-if="canWriteAbout"
        v-model="about"
        :label="t('edit.about')"
        :placeholder="t('edit.aboutHint')"
        :description="t('edit.aboutNote')"
        :rows="6"
        :maxlength="PROFILE_ABOUT_MAX"
        show-char-count
        auto-grow
        max-height="384px"
      />
      <div
        v-if="!canWriteAbout"
        class="border-default-200 flex items-center justify-between gap-3 rounded-lg border p-3 text-sm"
      >
        <span class="text-default-500">
          {{
            about
              ? t('edit.aboutLapsed')
              : t('edit.aboutOffer')
          }}
        </span>
        <KunButton href="/shop" size="sm" variant="flat">{{
          t('edit.goShop')
        }}</KunButton>
      </div>

      <div v-if="error" class="rounded-lg bg-danger-50 p-3 text-sm text-danger">
        {{ error }}
      </div>

      <div v-if="success" class="rounded-lg bg-success-50 p-3 text-sm text-success">
        {{ success }}
      </div>

      <KunButton
        type="submit"
        color="primary"
        class="w-full"
        :disabled="isLoading || !dirty || avatarUploading"
      >
        <KunIcon
          v-if="isLoading"
          name="lucide:loader-circle"
          class="mr-2 size-4 animate-spin"
        />
        {{ isLoading ? t('edit.saving') : t('edit.save') }}
      </KunButton>
    </form>
  </KunCard>
</template>
