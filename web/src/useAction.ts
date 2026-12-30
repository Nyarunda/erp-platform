import { ref } from 'vue'
import { ApiError } from './api'

/** Runs one request at a time and keeps the message to show when it fails. */
export function useAction() {
  const busy = ref(false)
  const error = ref('')

  /** Returns whether the work succeeded. */
  async function run(work: () => Promise<unknown>): Promise<boolean> {
    if (busy.value) return false
    busy.value = true
    error.value = ''
    try {
      await work()
      return true
    } catch (e) {
      if (!(e instanceof ApiError)) throw e
      error.value = e.message
      return false
    } finally {
      busy.value = false
    }
  }

  return { busy, error, run }
}
