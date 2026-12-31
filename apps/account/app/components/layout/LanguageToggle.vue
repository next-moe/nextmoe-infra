<script setup lang="ts">
import {
  ACCOUNT_LOCALES,
  LOCALE_COOKIE,
  withoutRequestedLanguages
} from '~~/shared/utils/locale'

withDefaults(
  defineProps<{
    size?: 'sm' | 'md'
  }>(),
  { size: 'sm' }
)

const { t, locale } = useI18n()
const route = useRoute()

const chosen = useCookie(LOCALE_COOKIE, {
  maxAge: 60 * 60 * 24 * 365,
  sameSite: 'lax',
  secure: !import.meta.dev
})

// KunUI reads its locale once per app, so a new language needs a new page.
const choose = async (code: string) => {
  if (code === locale.value) return
  chosen.value = code
  await nextTick()
  window.location.replace(withoutRequestedLanguages(route.fullPath))
}
</script>

<template>
  <KunPopover position="bottom-end">
    <template #trigger>
      <KunButton
        variant="light"
        :size="size"
        is-icon-only
        :aria-label="t('layout.language')"
      >
        <KunIcon
          name="lucide:languages"
          :class="size === 'sm' ? 'size-5' : 'size-6'"
        />
      </KunButton>
    </template>

    <div class="w-36 py-1">
      <button
        v-for="option in ACCOUNT_LOCALES"
        :key="option.code"
        type="button"
        :lang="option.code"
        :aria-current="locale === option.code"
        class="flex w-full items-center px-3 py-2 text-sm transition-colors"
        :class="
          locale === option.code
            ? 'bg-primary-50 text-primary'
            : 'text-default-500 hover:bg-default-100 hover:text-foreground'
        "
        @click="choose(option.code)"
      >
        {{ option.name }}
      </button>
    </div>
  </KunPopover>
</template>
