import { isApiError } from '@ostendorf-cloud/govue'
import { onMounted, ref, shallowRef, type Ref, type ShallowRef } from 'vue'

export interface Loaded<T> {
  data: ShallowRef<T | undefined>
  loading: Ref<boolean>
  failed: Ref<boolean>
  /** The request id of a failed call, empty when the server sent none. */
  requestId: Ref<string>
  reload: () => Promise<void>
}

/**
 * useLoad runs a loader on mount and again on reload(). A late answer of an older call
 * never overwrites a newer one. A failure sets `failed`, the view shows an error state
 * with a retry.
 */
export function useLoad<T>(loader: () => Promise<T>): Loaded<T> {
  const data = shallowRef<T>()
  const loading = ref(true)
  const failed = ref(false)
  const requestId = ref('')
  let generation = 0

  async function reload(): Promise<void> {
    const current = ++generation
    loading.value = true
    failed.value = false
    try {
      const answer = await loader()
      if (current === generation) {
        data.value = answer
      }
    } catch (error) {
      if (current === generation) {
        failed.value = true
        requestId.value = isApiError(error) ? (error.requestId ?? '') : ''
      }
    } finally {
      if (current === generation) {
        loading.value = false
      }
    }
  }

  onMounted(reload)
  return { data, loading, failed, requestId, reload }
}
