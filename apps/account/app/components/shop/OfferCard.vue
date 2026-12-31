<script setup lang="ts">
const { t, locale } = useI18n()

const props = defineProps<{
  offer: ShopOffer
  userName: string
  avatar: string
  balance: number
  owned: boolean
  used: number
}>()

const emit = defineEmits<{ buy: [] }>()

const lead = computed(() => props.offer.rewards[0])
const title = computed(() =>
  props.offer.rewards.map((r) => r.item.name).join(' + ')
)
const isCode = computed(() => lead.value?.item.kind === 'redeem_code')
const unit = computed(() => (isCode.value ? 'Codes' : 'Items'))

const shortDate = (s: string) =>
  new Date(s).toLocaleDateString(locale.value, {
    month: 'long',
    day: 'numeric',
    timeZone: 'Asia/Shanghai'
  })

const facts = computed(() => {
  const o = props.offer
  const out: string[] = []
  if (o.stock !== null) out.push(t('offer.limited', { count: o.stock }))
  if (o.remaining !== null && o.remaining > 0)
    out.push(t(`offer.left${unit.value}`, { count: o.remaining }))
  if (o.sold > 0) out.push(t(`offer.sold${unit.value}`, { count: o.sold }))
  if (o.restocked_at)
    out.push(t('offer.restocked', { date: shortDate(o.restocked_at) }))
  if (o.per_user_limit) {
    const limit = o.limit_period === 'month' ? 'limitMonth' : 'limitTotal'
    out.push(
      t(props.used ? `offer.${limit}Used` : `offer.${limit}`, {
        limit: o.per_user_limit,
        used: props.used
      })
    )
  }
  return out
})

const action = computed(() => {
  const o = props.offer
  if (o.remaining === 0) return { label: t('offer.soldOut'), disabled: true }
  if (o.per_user_limit && props.used >= o.per_user_limit)
    return {
      label: o.limit_period === 'month' ? t('offer.monthFull') : t('offer.limitFull'),
      disabled: true
    }
  const short = o.price - props.balance
  if (short > 0) return { label: t('offer.short', { count: short }), disabled: true }
  return { label: t('offer.buy'), disabled: false }
})
</script>

<template>
  <KunCard
    padding="none"
    :is-hoverable="true"
    class-name="gap-0 overflow-hidden"
    content-class="gap-0"
  >
    <ShopStage
      :item="lead?.item"
      :user-name="userName"
      :avatar="avatar"
      class-name="h-52"
    >
      <KunChip
        v-if="lead?.duration_days"
        size="sm"
        color="info"
        variant="solid"
        class-name="absolute top-3 right-3"
      >
        {{ t('offer.days', { count: lead.duration_days }) }}
      </KunChip>
    </ShopStage>

    <div class="flex flex-1 flex-col p-5">
      <h3 class="text-foreground leading-snug font-semibold">{{ title }}</h3>
      <p
        v-if="lead?.item.description"
        class="text-default-500 mt-1.5 line-clamp-2 text-sm"
      >
        {{ lead.item.description }}
      </p>
      <p v-if="facts.length" class="text-default-400 mt-3 text-xs">
        {{ facts.join(' · ') }}
      </p>

      <div class="mt-auto flex items-center justify-between gap-3 pt-5">
        <ShopPrice :amount="offer.price" class-name="text-xl" />
        <KunChip v-if="owned" color="success" size="md">
          <span class="flex items-center gap-1">
            <KunIcon name="lucide:check" class="size-4" />
            {{ t('offer.owned') }}
          </span>
        </KunChip>
        <KunButton
          v-else
          :color="action.disabled ? 'default' : 'primary'"
          :variant="action.disabled ? 'flat' : 'solid'"
          :disabled="action.disabled"
          @click="emit('buy')"
        >
          {{ action.label }}
        </KunButton>
      </div>
    </div>
  </KunCard>
</template>
