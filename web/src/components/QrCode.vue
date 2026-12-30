<script setup lang="ts">
import { computed } from 'vue'
import { encode } from 'uqr'

const props = defineProps<{ text: string }>()

const code = computed(() => encode(props.text, { border: 3 }))
const path = computed(() =>
  code.value.data.flatMap((row, y) => row.map((dark, x) => (dark ? `M${x} ${y}h1v1h-1z` : ''))).join(''),
)
</script>

<template>
  <svg :viewBox="`0 0 ${code.size} ${code.size}`" role="img" aria-label="QR code" shape-rendering="crispEdges">
    <rect width="100%" height="100%" fill="white" />
    <path :d="path" fill="black" />
  </svg>
</template>
