const EDITS = new Set(['galgame_pr', 'catalog_edit'])

export const useMoemoepointLabel = () => {
  const { t, te } = useI18n()

  const known = (key: string, fallback: string) => (te(key) ? t(key) : fallback)

  const reasonLabel = (reason: string, ref?: string | null): string => {
    const type = (ref ?? '').split(':')[0] ?? ''
    const thing = known(`points.thing.${type || 'other'}`, t('points.thing.other'))
    switch (reason) {
      case 'content_approved':
        return t(EDITS.has(type) ? 'points.accepted' : 'points.created', {
          thing
        })
      case 'liked':
        return t('points.liked', { thing })
      default:
        return known(`points.reason.${reason}`, reason)
    }
  }

  const sourceLabel = (sourceApp: string): string =>
    known(`points.source.${sourceApp}`, sourceApp)

  return { reasonLabel, sourceLabel }
}
