<script setup lang="ts">
import { Check, X } from '@lucide/vue'
import { useToasts } from '../stores/toasts'

const toasts = useToasts()
</script>

<template>
  <div role="status" class="pointer-events-none print:hidden fixed right-4 bottom-4 z-50 flex w-80 max-w-[calc(100vw-2rem)] flex-col gap-2">
    <div v-for="t in toasts.list" :key="t.id" class="pointer-events-auto flex items-center gap-2.5 rounded-[14px] border border-border bg-card py-2 pr-2 pl-4 shadow-lg">
      <Check class="size-4 shrink-0 text-success" aria-hidden="true" />
      <span class="min-w-0 flex-1 wrap-break-word">{{ t.text }}</span>
      <button type="button" class="button-icon" aria-label="Close message" @click="toasts.close(t.id)"><X class="size-4" aria-hidden="true" /></button>
    </div>
  </div>
</template>
