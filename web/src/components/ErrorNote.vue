<script setup lang="ts">
defineProps<{ text: string }>()
</script>

<template>
  <div role="alert">
    <p v-if="text" class="my-4 rounded-md border border-red-200 bg-red-50 px-4 py-3 text-red-900">{{ text }}</p>
  </div>
</template>
