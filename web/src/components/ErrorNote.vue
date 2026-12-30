<script setup lang="ts">
defineProps<{ text: string }>()
</script>

<template>
  <div role="alert">
    <p v-if="text" class="my-4 rounded-lg border border-destructive/20 bg-destructive/10 px-4 py-3 text-destructive">{{ text }}</p>
  </div>
</template>
