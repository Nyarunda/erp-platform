<script setup lang="ts">
import { ref } from 'vue'

defineProps<{ name: string; busy: boolean }>()
const emit = defineEmits<{ change: []; remove: [] }>()
const removing = ref(false)

function remove() {
  removing.value = false
  emit('remove')
}
</script>

<template>
  <div v-if="removing" class="flex flex-wrap items-center justify-end gap-2">
    <span>Remove {{ name }}?</span>
    <button type="button" class="button button-small" :disabled="busy" @click="remove">Remove</button>
    <button type="button" class="button-plain button-small" @click="removing = false">Keep</button>
  </div>
  <div v-else class="flex justify-end gap-2">
    <button type="button" class="button-plain button-small" :aria-label="`Change ${name}`" @click="emit('change')">Change</button>
    <button type="button" class="button-plain button-small" :aria-label="`Remove ${name}`" @click="removing = true">Remove</button>
  </div>
</template>
