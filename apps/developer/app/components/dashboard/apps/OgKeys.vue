<script setup lang="ts">
import type { DevOgKey, DevOgKeyMinted } from '~~/shared/types/og'

const MAX_BRAND_LENGTH = 24
const MAX_KEYS = 5

const props = defineProps<{
  clientId: string
  appName: string
  blockedReason?: string
}>()

const api = useApi()
const path = computed(() => `/dev/apps/${props.clientId}/og-keys`)
const { data, refresh } = await useApiFetch<DevOgKey[]>(() => path.value)
const keys = computed(() => data.value ?? [])
const isFull = computed(() => keys.value.length >= MAX_KEYS)

const mintOpen = ref(false)
const brand = ref('')
const minted = ref<DevOgKeyMinted | null>(null)
const error = ref('')
const busy = ref(false)

const openMint = () => {
  brand.value = [...props.appName].slice(0, MAX_BRAND_LENGTH).join('')
  minted.value = null
  error.value = ''
  mintOpen.value = true
}

const mint = async () => {
  const name = brand.value.trim()
  if (!name || [...name].length > MAX_BRAND_LENGTH) {
    error.value = `请填写 1–${MAX_BRAND_LENGTH} 个字的站名`
    return
  }
  error.value = ''
  busy.value = true
  try {
    const res = await api.post<DevOgKeyMinted>(path.value, { brand: name })
    if (res.code === 0 && res.data) {
      minted.value = res.data
      await refresh()
    } else {
      error.value = res.message || '生成失败'
    }
  } finally {
    busy.value = false
  }
}

const removeOpen = ref(false)
const removing = ref<DevOgKey | null>(null)

const askRemove = (key: DevOgKey) => {
  removing.value = key
  removeOpen.value = true
}

const remove = async () => {
  if (!removing.value) return
  busy.value = true
  try {
    const res = await api.delete(`${path.value}/${removing.value.id}`)
    if (res.code === 0) {
      useKunMessage('密钥已删除', 'success')
      removeOpen.value = false
      await refresh()
    } else {
      useKunMessage(res.message || '删除失败', 'error')
    }
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <section class="space-y-6">
    <div class="flex items-center justify-between">
      <h2 class="text-foreground text-lg font-semibold">分享图</h2>
      <KunButton
        color="primary"
        variant="flat"
        size="sm"
        :disabled="!!blockedReason || isFull"
        @click="openMint"
      >
        <KunIcon name="lucide:plus" class="mr-1 size-4" />
        生成分享图密钥
      </KunButton>
    </div>

    <KunCard content-class="justify-start gap-0" class-name="p-6">
      <ul v-if="keys.length" class="divide-default-200 mb-4 divide-y">
        <li
          v-for="key in keys"
          :key="key.id"
          class="flex flex-wrap items-center justify-between gap-3 py-3 first:pt-0"
        >
          <div class="min-w-0">
            <p class="text-foreground font-medium">{{ key.brand }}</p>
            <p class="text-default-500 mt-1 font-mono text-sm break-all">
              {{ key.id }}
            </p>
            <p class="text-default-500 mt-1 text-xs">
              {{
                formatDate(key.created_at, {
                  isShowYear: true,
                  isPrecise: true
                })
              }}
              生成
            </p>
          </div>
          <KunButton
            color="danger"
            variant="light"
            size="sm"
            :aria-label="`删除 ${key.brand} 的密钥 ${key.id}`"
            @click="askRemove(key)"
          >
            <KunIcon name="lucide:trash-2" class="mr-1 size-4" />
            删除
          </KunButton>
        </li>
      </ul>

      <p class="text-default-500 text-sm">
        <template v-if="blockedReason">{{ blockedReason }}</template>
        <template v-else-if="isFull">
          每个应用最多 {{ MAX_KEYS }} 枚分享图密钥，删除不用的才能再生成。
        </template>
        <template v-else>
          用密钥给链接签名，og.nextmoe.dev
          就会为你的页面画出分享到社交平台时显示的预览图。
        </template>
        <NuxtLink to="/docs/share-cards" class="text-primary hover:underline">
          接入步骤与示例
        </NuxtLink>
      </p>
    </KunCard>

    <KunModal
      v-model="mintOpen"
      size="md"
      :is-dismissable="!minted"
      :aria-label="minted ? '分享图密钥已生成' : '生成分享图密钥'"
    >
      <div v-if="minted" class="space-y-4">
        <h2 class="text-foreground text-xl font-bold">分享图密钥已生成</h2>

        <p class="bg-warning-50 text-warning rounded-lg p-3 text-sm">
          请立即复制到你的服务端配置里，<strong>关闭后将无法再次查看</strong>。不要放进前端代码或公开仓库。
        </p>

        <div class="bg-default-50 rounded-lg p-3">
          <div class="flex items-center justify-between">
            <p class="text-default-500 text-xs">OG_SITE_KEY</p>
            <KunCopy :text="minted.key" name="复制" size="sm" />
          </div>
          <p class="text-foreground mt-1 font-mono text-sm break-all">
            {{ minted.key }}
          </p>
        </div>

        <div class="flex justify-end">
          <KunButton color="primary" @click="mintOpen = false">
            我已保存，关闭
          </KunButton>
        </div>
      </div>

      <form v-else class="space-y-4" @submit.prevent="mint">
        <h2 class="text-foreground text-xl font-bold">生成分享图密钥</h2>

        <KunInput
          v-model="brand"
          label="站名"
          :placeholder="`最多 ${MAX_BRAND_LENGTH} 个字`"
          required
        />
        <p class="text-default-500 text-sm">
          会印在每张分享图的角落。之后不能修改，要换名字就再生成一枚。
        </p>

        <div
          v-if="error"
          role="alert"
          class="bg-danger-50 text-danger rounded-lg p-3 text-sm"
        >
          {{ error }}
        </div>

        <div class="flex justify-end gap-3">
          <KunButton color="default" variant="flat" @click="mintOpen = false">
            取消
          </KunButton>
          <KunButton type="submit" color="primary" :disabled="busy">
            <KunIcon
              v-if="busy"
              name="lucide:loader-circle"
              class="mr-2 size-4 animate-spin"
            />
            生成
          </KunButton>
        </div>
      </form>
    </KunModal>

    <KunModal
      v-model="removeOpen"
      role="alertdialog"
      aria-label="删除分享图密钥"
    >
      <div class="space-y-4">
        <h2 class="text-foreground text-xl font-bold">删除分享图密钥</h2>
        <p class="text-default-500 text-sm">
          约一分钟后，用「{{
            removing?.brand
          }}」这枚密钥签过的链接全部不再出图，包括已经分享出去的。要换密钥，请先让网站用上新的，再删旧的。
        </p>
        <div class="flex justify-end gap-3">
          <KunButton
            color="default"
            variant="flat"
            :disabled="busy"
            @click="removeOpen = false"
          >
            取消
          </KunButton>
          <KunButton color="danger" :disabled="busy" @click="remove">
            删除
          </KunButton>
        </div>
      </div>
    </KunModal>
  </section>
</template>
