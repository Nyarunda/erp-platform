<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { useHealth, type State } from '../stores/health'

const health = useHealth()
onMounted(health.check)

const labels: Record<State, { text: string; style: string }> = {
  checking: { text: 'Checking', style: '' },
  working: { text: 'Working', style: 'badge-success' },
  unavailable: { text: 'Not available', style: 'badge-destructive' },
  unknown: { text: 'Not known', style: 'badge-warning' },
}
const parts = computed(() => [
  { name: 'Server', ...labels[health.server] },
  { name: 'Database', ...labels[health.database] },
])
</script>

<template>
  <h1 class="page-title">System status</h1>
  <p class="mt-2 text-muted-foreground">Shows whether the parts of the system are working.</p>

  <dl
    class="card mt-6 max-w-md divide-y divide-border p-0!"
    aria-live="polite"
  >
    <div v-for="part in parts" :key="part.name" class="flex items-center justify-between px-4 py-3">
      <dt>{{ part.name }}</dt>
      <dd class="badge" :class="part.style">{{ part.text }}</dd>
    </div>
  </dl>

  <button
    type="button"
    class="button mt-6"
    :disabled="health.server === 'checking'"
    @click="health.check"
  >
    Check again
  </button>
</template>
