interface UploadResponse<T> {
  code: number
  message: string
  data?: T
}

// Multipart, so it cannot go through useApi (that one JSON-encodes every body).
export const useImageUpload = () => {
  const { t, locale } = useI18n()
  const apiMessage = useApiMessage()
  const uploading = ref(false)
  const error = ref('')

  const upload = async <T extends object>(
    endpoint: string,
    blob: Blob,
    filename: string
  ): Promise<T | null> => {
    if (uploading.value) return null
    uploading.value = true
    error.value = ''

    try {
      const fd = new FormData()
      fd.append('file', blob, filename)

      const cookie = useCookie('access_token')
      const res = await $fetch<UploadResponse<T>>(
        `${resolveApiBase()}${endpoint}`,
        {
          method: 'POST',
          body: fd,
          headers: cookie.value
            ? { Authorization: `Bearer ${cookie.value}` }
            : {},
          credentials: 'include',
        }
      )

      if (res.code === 0 && res.data) {
        return res.data
      }
      error.value = apiMessage(res, t('common.uploadFailed'))
      return null
    } catch (err) {
      const e = err as {
        data?: { code?: number; message?: string }
        statusMessage?: string
        message?: string
      }
      if (e?.data?.code) {
        error.value = apiMessage(
          { code: e.data.code, message: e.data.message },
          t('common.uploadFailed')
        )
      } else {
        const said = e?.data?.message || e?.statusMessage || e?.message
        error.value =
          (locale.value === 'zh-Hans' && said) || t('common.networkError')
      }
      return null
    } finally {
      uploading.value = false
    }
  }

  return { uploading, error, upload }
}
