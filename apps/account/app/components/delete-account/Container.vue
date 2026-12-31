<script setup lang="ts">
const { t, locale } = useI18n()
const apiMessage = useApiMessage()
const auth = useAuth()

const code = ref('')
const error = ref('')
const isLoading = ref(false)
const codeSent = ref(false)
const countdown = ref(0)

let timer: ReturnType<typeof setInterval> | null = null

const dueAt = computed(() => auth.user.value?.deletion_due_at ?? null)

const consequences = ['identity', 'federation', 'devices', 'points', 'sites']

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

const failed = (e: unknown, fallback: string) => {
  error.value = e instanceof Error ? e.message : fallback
}

const handleSendCode = async () => {
  error.value = ''
  isLoading.value = true
  try {
    const response = await auth.sendDeletionCode()
    if (response.code === 0) {
      codeSent.value = true
      startCountdown()
    } else {
      error.value = apiMessage(response, t('form.sendFailed'))
    }
  } catch (e: unknown) {
    failed(e, t('form.sendFailed'))
  } finally {
    isLoading.value = false
  }
}

const handleRequest = async () => {
  error.value = ''
  if (code.value.length !== 6) {
    error.value = t('form.codeRequired')
    return
  }
  const confirmed = await useKunAlert({
    title: t('delete.confirmTitle'),
    message: t('delete.confirmMessage'),
    showCancel: true,
    confirmText: t('delete.confirm'),
    cancelText: t('delete.reconsider'),
    type: 'danger',
  })
  if (!confirmed) return

  isLoading.value = true
  try {
    const response = await auth.requestDeletion(code.value)
    if (response.code === 0) {
      code.value = ''
      codeSent.value = false
      await auth.fetchUser()
    } else {
      error.value = apiMessage(response, t('delete.submitFailed'))
    }
  } catch (e: unknown) {
    failed(e, t('delete.submitFailed'))
  } finally {
    isLoading.value = false
  }
}

const handleCancel = async () => {
  error.value = ''
  isLoading.value = true
  try {
    const response = await auth.cancelDeletion()
    if (response.code === 0) {
      await auth.fetchUser()
      useKunMessage(t('delete.undone'), 'success')
    } else {
      error.value = apiMessage(response, t('delete.undoFailed'))
    }
  } catch (e: unknown) {
    failed(e, t('delete.undoFailed'))
  } finally {
    isLoading.value = false
  }
}

onUnmounted(() => {
  if (timer) clearInterval(timer)
})
</script>

<template>
  <div class="mx-auto max-w-2xl space-y-6">
    <div>
      <h1 class="text-foreground text-[1.75rem] leading-tight font-semibold tracking-tight">
        {{ t('delete.title') }}
      </h1>
      <p class="text-default-500 mt-2 text-sm">
        {{ t('delete.subtitle') }}
      </p>
    </div>

    <KunCard v-if="dueAt" class="border-warning-200 border p-6">
      <h3 class="text-foreground mb-2 text-lg font-semibold">
        <KunIcon name="lucide:clock" class="text-warning mr-2 inline size-5" />
        {{ t('delete.scheduled') }}
      </h3>
      <i18n-t
        keypath="delete.due"
        tag="p"
        class="text-default-500 mb-4 text-sm"
        scope="global"
      >
        <template #time>
          <span class="text-foreground font-medium">{{
            formatDeletionDue(dueAt, locale)
          }}</span>
        </template>
      </i18n-t>
      <div v-if="error" class="bg-danger-50 text-danger mb-4 rounded-lg p-3 text-sm">
        {{ error }}
      </div>
      <KunButton color="primary" :disabled="isLoading" @click="handleCancel">
        <KunIcon v-if="isLoading" name="lucide:loader-circle" class="mr-2 size-4 animate-spin" />
        {{ t('delete.undo') }}
      </KunButton>
    </KunCard>

    <KunCard v-else class="border-danger-200 border p-6">
      <h3 class="text-foreground mb-3 text-lg font-semibold">
        <KunIcon name="lucide:triangle-alert" class="text-danger mr-2 inline size-5" />
        {{ t('delete.after') }}
      </h3>
      <ul class="text-default-500 mb-4 list-disc space-y-1 pl-5 text-sm">
        <li v-for="item in consequences" :key="item">
          {{ t(`delete.effect.${item}`) }}
        </li>
      </ul>
      <i18n-t
        keypath="delete.cooling"
        tag="p"
        class="text-default-500 mb-4 text-sm"
        scope="global"
      >
        <template #days>
          <span class="text-foreground font-medium">{{
            t('delete.coolingDays')
          }}</span>
        </template>
        <template #email>{{ auth.user.value?.email }}</template>
      </i18n-t>

      <div class="space-y-4">
        <KunInput
          v-if="codeSent"
          v-model="code"
          :label="t('field.code')"
          type="text"
          :placeholder="t('field.codeHint')"
          maxlength="6"
          autocomplete="one-time-code"
        />

        <div v-if="error" class="bg-danger-50 text-danger rounded-lg p-3 text-sm">
          {{ error }}
        </div>

        <div class="flex gap-3">
          <KunButton
            v-if="!codeSent"
            color="danger"
            variant="light"
            class="w-full"
            :disabled="isLoading"
            @click="handleSendCode"
          >
            <KunIcon v-if="isLoading" name="lucide:loader-circle" class="mr-2 size-4 animate-spin" />
            {{ t('form.sendCode') }}
          </KunButton>
          <template v-else>
            <KunButton
              color="default"
              :disabled="countdown > 0 || isLoading"
              @click="handleSendCode"
            >
              {{ countdown > 0 ? `${countdown}s` : t('form.resend') }}
            </KunButton>
            <KunButton
              color="danger"
              class="flex-1"
              :disabled="isLoading || code.length !== 6"
              @click="handleRequest"
            >
              <KunIcon v-if="isLoading" name="lucide:loader-circle" class="mr-2 size-4 animate-spin" />
              {{ t('delete.submit') }}
            </KunButton>
          </template>
        </div>
      </div>
    </KunCard>
  </div>
</template>
