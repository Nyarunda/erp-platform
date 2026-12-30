<script setup lang="ts">
import { ref, watch } from 'vue'
import type { Choice } from '../subAccounts'

defineOptions({ inheritAttrs: false })
/** Finds an account, or a customer and so on, by typing part of its code or name. The list with this id belongs to the page. */
const props = defineProps<{ accounts: Choice[]; list: string }>()
const chosen = defineModel<number>({ required: true })

const nameOf = (a: Choice) => `${a.code} ${a.name}`
const text = ref('')
const unknown = ref(false)
watch(
  [chosen, () => props.accounts],
  () => {
    const account = props.accounts.find((a) => a.id === chosen.value)
    if (account) text.value = nameOf(account)
    else if (!unknown.value) text.value = ''
    if (account) unknown.value = false
  },
  { immediate: true },
)

/** Takes an exact code or name, or else the only account that fits. */
function choose() {
  const typed = text.value.trim().toLowerCase()
  const exact = props.accounts.find((a) => [a.code, a.name, nameOf(a)].some((t) => t.toLowerCase() === typed))
  const fitting = typed ? props.accounts.filter((a) => nameOf(a).toLowerCase().includes(typed)) : []
  const found = exact ?? (fitting.length === 1 ? fitting[0] : undefined)
  unknown.value = !found && typed !== ''
  chosen.value = found?.id ?? 0
  if (found) text.value = nameOf(found)
}
</script>

<template>
  <input v-bind="$attrs" v-model="text" class="input mt-0" :class="{ 'border-destructive!': unknown }" :list="list" :aria-invalid="unknown" autocomplete="off" @change="choose" />
  <span v-if="unknown" class="text-xs text-destructive">Choose an account from the list</span>
</template>
