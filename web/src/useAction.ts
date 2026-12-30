import { ref } from 'vue'
import { ApiError } from './api'
import { useToasts } from './stores/toasts'

/** Runs one request at a time and keeps the message to show when it fails. */
export function useAction() {
  const busy = ref(false)
  const error = ref('')
  const toasts = useToasts()

  /** Returns whether the work succeeded. The text, such as 'Account saved', then appears for a moment. */
  async function run(work: () => Promise<unknown>, done = ''): Promise<boolean> {
    if (busy.value) return false
    busy.value = true
    error.value = ''
    try {
      await work()
      if (done) toasts.show(done)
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
