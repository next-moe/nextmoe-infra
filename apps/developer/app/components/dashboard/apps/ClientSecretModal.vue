<script setup lang="ts">
defineProps<{ secret: string }>()

const open = defineModel<boolean>('open', { required: true })
</script>

<template>
  <KunModal
    v-model="open"
    :is-dismissable="false"
    aria-label="client_secret 已生成"
  >
    <div class="space-y-4">
      <h2 class="text-foreground text-xl font-bold">client_secret 已生成</h2>

      <p class="bg-warning-50 text-warning rounded-lg p-3 text-sm">
        请立即复制到你的服务端配置里，<strong>关闭后将无法再次查看</strong>。不要放进前端代码、安装包或公开仓库。
      </p>

      <div class="bg-default-50 rounded-lg p-3">
        <div class="flex items-center justify-between">
          <p class="text-default-400 text-xs">client_secret</p>
          <KunCopy :text="secret" name="复制" size="sm" />
        </div>
        <p class="text-foreground mt-1 font-mono text-sm break-all">
          {{ secret }}
        </p>
      </div>

      <div class="flex justify-end">
        <KunButton color="primary" @click="open = false">
          我已保存，关闭
        </KunButton>
      </div>
    </div>
  </KunModal>
</template>
