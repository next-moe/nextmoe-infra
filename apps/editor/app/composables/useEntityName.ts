import type { CatalogEntitySummary } from '#shared/types/catalog'
import type { EditFamily } from '~/constants/editEntities'

export const useEntityName = (
  family: EditFamily,
  summary: MaybeRefOrGetter<CatalogEntitySummary | null | undefined>
) => {
  const preferences = useEditorPreferences()
  const refs = useRefNames()

  const workId = computed(() => {
    const id = family === 'release' ? toValue(summary)?.work_id : null
    return id === null || id === undefined || id === '' ? '' : String(id)
  })
  watch(
    workId,
    (id) => {
      if (id) {
        refs.resolve('work', [id])
      }
    },
    { immediate: true }
  )
  const workName = computed(() => refs.nameOf('work', workId.value))

  const name = computed(() => {
    const value = toValue(summary)
    return preferences.nameOf(value) || value?.title || workName.value
  })

  return { name, workId, workName }
}
