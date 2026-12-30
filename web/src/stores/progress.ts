import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import { ApiError } from '../api'

export interface Problem {
  name: string
  text: string
  /** The work was done, and this is only worth a look. */
  warning?: boolean
}

interface Job {
  title: string
  total: number
  done: number
  problems: Problem[]
  state: 'running' | 'stopping' | 'stopped' | 'finished'
  /** Why it waits or has stopped. */
  note: string
}

const pause = 5_000

/** The progress window. App shows it, so a page only calls runAll. */
export const useProgress = defineStore('progress', () => {
  const job = ref<Job>()
  const running = computed(() => job.value?.state === 'running' || job.value?.state === 'stopping')
  const percent = computed(() => (job.value?.total ? Math.floor((job.value.done / job.value.total) * 100) : 100))

  const stop = () => {
    if (job.value?.state === 'running') job.value.state = 'stopping'
  }
  const close = () => {
    if (!running.value) job.value = undefined
  }

  /**
   * Does the work for each item, one after another. When the server refuses one, its reason is
   * listed and the next one goes on. Work must be safe to repeat, because a lost connection leaves
   * open whether the last item was done. When it gives back a text, that is listed as a warning.
   */
  async function runAll<T>(title: string, items: T[], nameOf: (item: T) => string, work: (item: T) => Promise<unknown>) {
    if (running.value) return { done: 0, problems: [] as Problem[] }
    job.value = { title, total: items.length, done: 0, problems: [], state: 'running', note: '' }
    const now = job.value
    const warn = (event: BeforeUnloadEvent) => event.preventDefault()
    window.addEventListener('beforeunload', warn)
    try {
      for (let i = 0; i < items.length && now.state === 'running'; ) {
        try {
          const warning = await work(items[i]!)
          if (typeof warning === 'string' && warning) now.problems.push({ name: nameOf(items[i]!), text: warning, warning: true })
          now.note = ''
        } catch (e) {
          if (!(e instanceof ApiError)) throw e
          if (e.status === 429) {
            now.note = 'Many requests in one minute. It goes on by itself in a moment.'
            await new Promise((go) => setTimeout(go, pause))
            continue // the same item again
          }
          if (e.status === 0 || e.status === 401) {
            now.note = e.message
            break
          }
          now.problems.push({ name: nameOf(items[i]!), text: e.message })
          now.note = ''
        }
        now.done = ++i
      }
    } finally {
      window.removeEventListener('beforeunload', warn)
      now.state = now.done === now.total ? 'finished' : 'stopped'
    }
    return { done: now.done, problems: now.problems }
  }

  return { job, running, percent, stop, close, runAll }
})
