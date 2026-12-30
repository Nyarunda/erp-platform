<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { useHealth, type State } from '../stores/health'

const health = useHealth()
onMounted(health.check)

const labels: Record<State, { text: string; style: string }> = {
  checking: { text: 'Checking', style: 'bg-slate-100 text-slate-700' },
  working: { text: 'Working', style: 'bg-emerald-100 text-emerald-800' },
  unavailable: { text: 'Not available', style: 'bg-red-100 text-red-800' },
  unknown: { text: 'Not known', style: 'bg-amber-100 text-amber-900' },
}
const parts = computed(() => [
  { name: 'Server', ...labels[health.server] },
  { name: 'Database', ...labels[health.database] },
])
</script>

<template>
  <h1 class="text-2xl font-semibold">System status</h1>
  <p class="mt-2 text-slate-600">Shows whether the parts of the system are working.</p>

  <dl
    class="mt-6 max-w-md divide-y divide-slate-200 rounded-lg border border-slate-200 bg-white"
    aria-live="polite"
  >
    <div v-for="part in parts" :key="part.name" class="flex items-center justify-between px-4 py-3">
      <dt>{{ part.name }}</dt>
      <dd class="rounded-full px-3 py-1 text-sm font-medium" :class="part.style">{{ part.text }}</dd>
    </div>
  </dl>

  <button
    type="button"
    class="mt-6 rounded-md bg-teal-700 px-4 py-2 font-medium text-white hover:bg-teal-800 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-teal-700 disabled:opacity-60"
    :disabled="health.server === 'checking'"
    @click="health.check"
  >
    Check again
  </button>
</template>
