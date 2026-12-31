<script setup lang="ts">
import { SHOP_KIND_ICON, SHOP_SLOTS } from '~/constants/shop'

const { t, locale } = useI18n()
const apiMessage = useApiMessage()

const props = defineProps<{
  items: ShopOwnedItem[]
  loadout: ShopLoadout[]
  orders: ShopOrder[]
  userName: string
  avatar: string
}>()

const emit = defineEmits<{ equipped: []; goStore: [] }>()

const api = useApi()
const pending = ref('')

const ownedIn = (slot: ShopSlot) =>
  props.items.filter((o) => o.item.kind === slot && o.active)
const wornIn = (slot: ShopSlot) =>
  props.loadout.find((l) => l.slot === slot && l.site_id === 0)?.item_id ?? null
const lapsed = computed(() => props.items.filter((o) => !o.active))
const perks = computed(() =>
  props.items.filter((o) => o.active && o.item.kind === 'profile_about')
)
const codes = computed(() =>
  props.orders
    .filter((o) => o.status === 'completed')
    .flatMap((o) =>
      (o.codes ?? []).map((c) => ({
        ...c,
        name:
          o.rewards.find((r) => r.item.id === c.item_id)?.item.name ??
          t('wardrobe.code'),
        boughtAt: o.created_at
      }))
    )
)

const wear = async (slot: ShopSlot, itemId: number | null) => {
  pending.value = `${slot}:${itemId ?? 'off'}`
  try {
    const res = await api.put('/shop/me/loadout', {
      slot,
      site_id: 0,
      item_id: itemId
    })
    if (res.code !== 0) {
      useKunMessage(apiMessage(res, t('common.changeFailed')), 'error')
      return
    }
    useKunMessage(
      itemId ? t('wardrobe.worn') : t('wardrobe.takenOff'),
      'success'
    )
    emit('equipped')
  } finally {
    pending.value = ''
  }
}

const formatDate = (s: string) =>
  new Date(s).toLocaleDateString(locale.value, {
    year: 'numeric',
    month: 'long',
    day: 'numeric'
  })
</script>

<template>
  <div class="space-y-8">
    <div
      v-if="items.length === 0 && codes.length === 0"
      class="text-default-400 flex flex-col items-center gap-3 py-16 text-sm"
    >
      <KunIcon name="lucide:shirt" class="size-8" />
      {{ t('wardrobe.empty') }}
      <KunButton size="sm" variant="flat" @click="emit('goStore')"
        >{{ t('wardrobe.goStore') }}</KunButton
      >
    </div>

    <template v-else>
      <section v-for="slot in SHOP_SLOTS" :key="slot" class="space-y-3">
        <div class="flex items-center justify-between gap-3">
          <h2 class="text-foreground font-semibold">{{ t(`shop.slot.${slot}.label`) }}</h2>
          <KunButton
            v-if="wornIn(slot) !== null"
            size="sm"
            variant="light"
            color="default"
            :loading="pending === `${slot}:off`"
            @click="wear(slot, null)"
          >
            {{ t(`shop.slot.${slot}.remove`) }}
          </KunButton>
        </div>
        <p v-if="ownedIn(slot).length === 0" class="text-default-400 text-sm">
          {{ t(`shop.slot.${slot}.empty`) }}
        </p>
        <div v-else class="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          <KunCard
            v-for="owned in ownedIn(slot)"
            :key="owned.item.id"
            padding="none"
            class-name="gap-0 overflow-hidden"
            content-class="gap-0"
          >
            <ShopStage
              :item="owned.item"
              :user-name="userName"
              :avatar="avatar"
              class-name="h-44"
            >
              <KunChip
                v-if="wornIn(slot) === owned.item.id"
                color="success"
                variant="solid"
                size="sm"
                class-name="absolute top-3 right-3"
              >
                {{ t('wardrobe.wearing') }}
              </KunChip>
            </ShopStage>
            <div class="flex flex-1 items-end justify-between gap-3 p-5">
              <div class="min-w-0">
                <h3 class="text-foreground font-semibold">
                  {{ owned.item.name }}
                </h3>
                <p class="text-default-400 mt-1 text-xs">
                  {{
                    owned.expires_at
                      ? t('wardrobe.until', { date: formatDate(owned.expires_at) })
                      : t('wardrobe.forever')
                  }}
                  ·
                  {{
                    t(
                      owned.source === 'grant'
                        ? 'wardrobe.givenOn'
                        : 'wardrobe.boughtOn',
                      { date: formatDate(owned.acquired_at) }
                    )
                  }}
                </p>
              </div>
              <KunButton
                v-if="wornIn(slot) !== owned.item.id"
                size="sm"
                :loading="pending === `${slot}:${owned.item.id}`"
                @click="wear(slot, owned.item.id)"
              >
                {{ t('wardrobe.wear') }}
              </KunButton>
            </div>
          </KunCard>
        </div>
      </section>
    </template>

    <section v-if="perks.length" class="space-y-3">
      <h2 class="text-foreground font-semibold">{{ t('wardrobe.features') }}</h2>
      <div class="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
        <KunCard
          v-for="owned in perks"
          :key="owned.item.id"
          class="p-5"
          content-class="flex-row items-center justify-start gap-4"
        >
          <div
            class="bg-primary-50 text-primary-600 flex size-12 shrink-0 items-center justify-center rounded-xl"
          >
            <KunIcon :name="SHOP_KIND_ICON.profile_about!" class="size-6" />
          </div>
          <div class="min-w-0 flex-1">
            <h3 class="text-foreground font-semibold">{{ owned.item.name }}</h3>
            <p class="text-default-400 text-xs">
              {{
                owned.expires_at
                  ? t('wardrobe.until', { date: formatDate(owned.expires_at) })
                  : t('wardrobe.forever')
              }}
            </p>
          </div>
          <KunButton href="/profile" size="sm" variant="flat"
            >{{ t('wardrobe.writeAbout') }}</KunButton
          >
        </KunCard>
      </div>
    </section>

    <section v-if="codes.length" class="space-y-3">
      <h2 class="text-foreground font-semibold">{{ t('wardrobe.codes') }}</h2>
      <div class="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
        <KunCard
          v-for="c in codes"
          :key="c.code"
          padding="md"
          class-name="border-warning-300 border-dashed"
        >
          <div class="flex items-center gap-2">
            <div
              class="bg-warning-100 text-warning-600 flex size-8 shrink-0 items-center justify-center rounded-lg"
            >
              <KunIcon :name="SHOP_KIND_ICON.redeem_code!" class="size-4" />
            </div>
            <h3 class="text-foreground truncate font-semibold">{{ c.name }}</h3>
          </div>
          <KunCopy :text="c.code" variant="flat" class-name="font-mono" />
          <p class="text-default-400 text-xs">
            {{ t('wardrobe.boughtAt', { date: formatDate(c.boughtAt) }) }}
            <template v-if="c.expires_on">
              · {{ t('purchase.validUntil', { date: c.expires_on }) }}
            </template>
          </p>
        </KunCard>
      </div>
    </section>

    <div v-if="lapsed.length" class="space-y-2">
      <h3 class="text-default-500 text-sm font-medium">{{ t('wardrobe.lapsed') }}</h3>
      <div class="flex flex-wrap gap-2">
        <KunChip v-for="o in lapsed" :key="o.item.id" size="sm">{{
          o.item.name
        }}</KunChip>
      </div>
    </div>
  </div>
</template>
