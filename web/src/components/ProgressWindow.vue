<script setup lang="ts">
import { computed, nextTick, useTemplateRef, watch } from 'vue'
import { useProgress } from '../stores/progress'

const progress = useProgress()
const warnings = computed(() => progress.job?.problems.filter((p) => p.warning).length ?? 0)
const wrong = computed(() => (progress.job?.problems.length ?? 0) - warnings.value)
const box = useTemplateRef('box')
watch(
  () => !!progress.job,
  async (open) => {
    await nextTick()
    if (open) box.value?.focus()
  },
)

/** Keeps the keyboard inside the window while it is open. It has one button at a time. */
function keepInside(event: KeyboardEvent) {
  event.preventDefault()
  box.value?.querySelector('button')?.focus()
}
</script>

<template>
  <div v-if="progress.job" class="fixed inset-0 z-40 grid place-items-center bg-black/50 p-4" @keydown.tab="keepInside" @keydown.esc="progress.close">
    <section ref="box" role="dialog" aria-modal="true" aria-labelledby="progress-title" tabindex="-1" class="card flex max-h-full w-full max-w-lg flex-col gap-3 outline-none!">
      <h2 id="progress-title" class="section-title">{{ progress.job.title }}</h2>
      <div
        class="h-2 shrink-0 overflow-hidden rounded-full bg-muted" role="progressbar" aria-labelledby="progress-title"
        :aria-valuenow="progress.percent" aria-valuemin="0" aria-valuemax="100"
      >
        <div class="h-full rounded-full bg-success transition-[width]" :style="{ width: `${progress.percent}%` }"></div>
      </div>
      <p class="flex justify-between tabular-nums"><span>{{ progress.job.done }} of {{ progress.job.total }}</span><span>{{ progress.percent }}%</span></p>
      <p v-if="progress.job.note" class="text-muted-foreground">{{ progress.job.note }}</p>
      <div role="status">
        <p v-if="!progress.running">
          {{ progress.job.state === 'stopped' ? 'Stopped.' : 'Finished.' }}
          {{ wrong ? `${wrong} with a problem.` : 'No problems.' }}
          {{ warnings ? `${warnings} to look at.` : '' }}
        </p>
      </div>
      <ul v-if="progress.job.problems.length" class="min-h-0 divide-y divide-border overflow-y-auto rounded-lg border border-border">
        <li v-for="(p, i) in progress.job.problems" :key="i" class="px-3 py-2">
          <span class="block font-medium">{{ p.name }}</span><span :class="p.warning ? 'text-warning' : 'text-destructive'">{{ p.text }}</span>
        </li>
      </ul>
      <div class="flex justify-end">
        <button v-if="progress.running" type="button" class="button-plain" :disabled="progress.job.state === 'stopping'" @click="progress.stop">Stop</button>
        <button v-else type="button" class="button" @click="progress.close">Close</button>
      </div>
    </section>
  </div>
</template>
