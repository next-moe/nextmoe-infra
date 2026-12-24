<script setup lang="ts">
import type {
  CatalogObjectSchema,
  CatalogWorkList
} from '#shared/types/catalog'
import { EDIT_CONFIGS } from '~/constants/editEntities'
import {
  duplicateSuspects,
  existingWorks,
  parseReleaseDate,
  type DuplicateSuspect
} from '~/utils/creation'
import { newIdempotencyKey, problemMessage } from '~/utils/review/problem'
import { parseWorkRefs, workRefKey } from '~/utils/workRefs'

const OLANG = 'catalog.work.olang'
const TITLES = 'catalog.work.titles'

const api = useEditorApi()
const preferences = useEditorPreferences()

const { data: schema, pending: schemaPending } = useLazyAsyncData(
  'create-work-schema',
  () => api<CatalogObjectSchema>('/v2/catalog/schemas/work').catch(() => null)
)

const olangField = computed(() =>
  schema.value?.fields.find((field) => field.key === OLANG)
)
const titleKindBase = computed(() => {
  const member = schema.value?.fields
    .find((field) => field.key === TITLES)
    ?.element?.members?.find((m) => m.key === 'kind')
  return member ? (memberVocabSlot(member)?.base ?? 0) : 0
})

const displayName = ref('')
const originalTitle = ref('')
const olang = ref<unknown>(null)
const refsText = ref('')
const releasedText = ref('')
const submitting = ref(false)
const suspects = ref<DuplicateSuspect[]>([])
const duplicateOpen = ref(false)
const alreadyExists = ref(false)

const refs = computed(() => parseWorkRefs(refsText.value))
const released = computed(() =>
  releasedText.value.trim() ? parseReleaseDate(releasedText.value) : null
)
const releasedInvalid = computed(
  () => releasedText.value.trim() !== '' && released.value === null
)
const titleNeedsLang = computed(
  () => originalTitle.value.trim() !== '' && !olang.value
)
const canSubmit = computed(
  () =>
    displayName.value.trim() !== '' &&
    !releasedInvalid.value &&
    !titleNeedsLang.value &&
    !refs.value.unknown.length
)

const worksOfRefs = async (): Promise<DuplicateSuspect[]> => {
  if (!refs.value.refs.length) {
    return []
  }
  const list = await api<CatalogWorkList>('/v2/catalog/works', {
    query: { refs: refs.value.refs.map(workRefKey).join(','), nsfw: true }
  }).catch(() => null)
  return (list?.items ?? []).map((work) => ({
    id: work.id,
    display_name: preferences.nameOf(work) || work.display_name
  }))
}

const showSuspects = (found: DuplicateSuspect[], exact: boolean) => {
  suspects.value = found
  alreadyExists.value = exact
  duplicateOpen.value = true
}

let idempotencyKey: string | null = null

const submit = async (confirmDuplicates = false) => {
  if (!canSubmit.value || submitting.value) {
    return
  }
  submitting.value = true
  idempotencyKey ??= newIdempotencyKey()
  const fieldValues: Record<string, unknown> = {}
  if (olang.value) {
    fieldValues[OLANG] = olang.value
  }
  if (originalTitle.value.trim()) {
    fieldValues[TITLES] = [
      {
        lang: olang.value,
        title: originalTitle.value.trim(),
        kind: titleKindBase.value
      }
    ]
  }
  try {
    const known = await worksOfRefs()
    if (known.length) {
      showSuspects(known, true)
      return
    }
    const claim = await api<{ id: string; state: string }>('/v2/me/claims', {
      method: 'POST',
      headers: { 'Idempotency-Key': idempotencyKey },
      body: {
        display_name: displayName.value.trim(),
        ...(Object.keys(fieldValues).length
          ? { field_values: fieldValues }
          : {}),
        ...(refs.value.refs.length ? { refs: refs.value.refs } : {}),
        ...(released.value ? { released: released.value } : {}),
        ...(confirmDuplicates ? { confirm_duplicates: true } : {})
      }
    })
    idempotencyKey = null
    duplicateOpen.value = false
    useKunMessage(
      claim.state === 'live'
        ? '作品已创建，继续完善资料吧'
        : '作品已提交，审核通过后会公开显示',
      'success'
    )
    await navigateTo(`/works/${claim.id}/edit`)
  } catch (error) {
    idempotencyKey = null
    const existing = existingWorks(error)
    const found = existing ?? duplicateSuspects(error)
    if (found) {
      showSuspects(found, Boolean(existing))
      return
    }
    useKunMessage(problemMessage(error, '创建失败'), 'error')
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <div class="space-y-5">
    <KunHeader
      name="新建作品"
      description="填写最基本的信息创建作品，创建后在编辑页继续补充标题、简介、厂商、职员等资料。"
    />

    <KunCard bordered padding="md" content-class="space-y-4">
      <div class="space-y-1">
        <span class="text-default-700 text-sm font-medium">
          显示名 <span class="text-danger-500">*</span>
        </span>
        <KunInput v-model="displayName" aria-label="显示名" />
        <p class="text-default-400 text-xs">
          列表与页面标题使用的名称，通常是作品的正式名。
        </p>
      </div>

      <CreateFieldInput
        v-if="olangField"
        v-model="olang"
        :field="olangField"
        :config="EDIT_CONFIGS.work.fields[OLANG]"
      />
      <div v-else-if="schemaPending" class="space-y-1.5" aria-busy="true">
        <KunSkeleton variant="text" class-name="text-sm" width="4rem" />
        <KunSkeleton height="2.5rem" rounded="lg" />
      </div>

      <div class="space-y-1">
        <span class="text-default-700 text-sm font-medium">原文标题</span>
        <KunInput
          v-model="originalTitle"
          aria-label="原文标题"
          :is-invalid="titleNeedsLang"
        />
        <p v-if="titleNeedsLang" class="text-danger-500 text-xs">
          填写原文标题时，请先在上方选择原语言。
        </p>
        <p v-else class="text-default-400 text-xs">
          作品原语言的正式名；和显示名相同时也可以填上，用于查重与搜索。
        </p>
      </div>

      <div class="space-y-1">
        <span class="text-default-700 text-sm font-medium">资料站链接</span>
        <KunInput
          v-model="refsText"
          aria-label="资料站链接"
          placeholder="粘贴作品页网址，或填 RJ162718、v17"
          :is-invalid="refs.unknown.length > 0"
        />
        <p
          v-if="refs.unknown.length"
          class="text-danger-500 text-xs wrap-anywhere"
        >
          无法识别「{{ refs.unknown.join('、') }}」。这里只填
          VNDB、Bangumi、DLsite、Steam
          的作品页网址或编号，其他链接请在创建后的编辑页补充。
        </p>
        <p v-else class="text-default-400 text-xs">
          可选，多个用空格分隔，支持 VNDB、Bangumi、DLsite 和
          Steam。作品已经收录时会告诉你是哪一部，不会重复创建。
        </p>
      </div>

      <div class="space-y-1">
        <span class="text-default-700 text-sm font-medium">发售日期</span>
        <KunInput
          v-model="releasedText"
          aria-label="发售日期"
          placeholder="YYYY、YYYY-MM 或 YYYY-MM-DD，未定可留空"
          :is-invalid="releasedInvalid"
        />
      </div>

      <div class="flex justify-end">
        <KunButton
          color="primary"
          :loading="submitting"
          :disabled="!canSubmit"
          @click="submit()"
        >
          <KunIcon name="lucide:plus" class="size-4" />
          创建作品
        </KunButton>
      </div>
    </KunCard>

    <CreateDuplicateModal
      v-model="duplicateOpen"
      :suspects="suspects"
      path="/works"
      :exact="alreadyExists"
      :submitting="submitting"
      @confirm="submit(true)"
    />
  </div>
</template>
