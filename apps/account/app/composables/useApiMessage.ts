/**
 * The API answers in Chinese with a stable code. Chinese readers get its own
 * words, which may name the exact field; the others get the code's translation.
 */
export const useApiMessage = () => {
  const { t, te, locale } = useI18n()

  return (
    response: { code: number; message?: string },
    fallback: string
  ): string => {
    if (locale.value === 'zh-Hans') return response.message || fallback
    const key = `apiError.${response.code}`
    return te(key) ? t(key) : fallback
  }
}
