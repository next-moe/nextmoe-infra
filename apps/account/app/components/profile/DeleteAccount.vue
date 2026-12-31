<script setup lang="ts">
const { t, locale } = useI18n()
const auth = useAuth()
</script>

<template>
  <KunCard class="border-danger-200 border p-6">
    <h3 class="text-foreground mb-2 text-lg font-semibold">
      <KunIcon name="lucide:user-x" class="text-danger mr-2 inline size-5" />
      {{ t('delete.title') }}
    </h3>
    <p class="text-default-500 mb-4 text-sm">
      <template v-if="auth.user.value?.deletion_due_at">
        {{
          t('profile.delete.scheduled', {
            time: formatDeletionDue(auth.user.value.deletion_due_at, locale)
          })
        }}
      </template>
      <template v-else>
        {{ t('profile.delete.hint') }}
      </template>
    </p>
    <KunButton href="/delete-account" color="danger" variant="light" size="sm">
      {{ auth.user.value?.deletion_due_at ? t('profile.delete.review') : t('profile.delete.go') }}
    </KunButton>
  </KunCard>
</template>
