<script setup lang="ts">
import { computed, ref, useTemplateRef } from 'vue'

const props = defineProps<{ token: string; name: string }>()
defineEmits<{ close: [] }>()

// The part after # is never sent to a server, so the link stays out of server logs.
const link = computed(() => `${location.origin}/set-up#${props.token}`)
const field = useTemplateRef('field')
const copied = ref(false)

async function copy() {
  field.value?.select()
  try {
    await navigator.clipboard.writeText(link.value)
    copied.value = true
  } catch {
    // The browser did not allow it. The text is selected, so the user can copy it.
  }
}
</script>

<template>
  <section class="card my-6 border-teal-700" aria-labelledby="link-title">
    <h2 id="link-title" class="text-lg font-semibold">Set-up link for {{ name }}</h2>
    <p class="mt-1 text-slate-600">
      Send this link to {{ name }} privately. It works once, for 72 hours, and is not shown again.
    </p>
    <div class="mt-4 flex flex-wrap gap-3">
      <input ref="field" class="input mt-0 min-w-0 flex-1" :value="link" readonly aria-label="Set-up link" />
      <button type="button" class="button" @click="copy">{{ copied ? 'Copied' : 'Copy link' }}</button>
      <button type="button" class="button-plain" @click="$emit('close')">Close</button>
    </div>
  </section>
</template>
