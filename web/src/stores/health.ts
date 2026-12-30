import { defineStore } from 'pinia'
import { ref } from 'vue'

export type State = 'checking' | 'working' | 'unavailable' | 'unknown'

export const useHealth = defineStore('health', () => {
  const server = ref<State>('checking')
  const database = ref<State>('checking')

  async function check() {
    server.value = 'checking'
    database.value = 'checking'
    try {
      // The server answers 503 with the same fields when the database is down.
      const response = await fetch('/api/health', { signal: AbortSignal.timeout(5000) })
      const body: { server?: string; database?: string } = await response.json()
      server.value = body.server === 'ok' ? 'working' : 'unavailable'
      database.value =
        body.database === 'ok' ? 'working' : body.database ? 'unavailable' : 'unknown'
    } catch {
      // Without the server, nothing is known about the database.
      server.value = 'unavailable'
      database.value = 'unknown'
    }
  }

  return { server, database, check }
})
