<script setup lang="ts" generic="T extends { id: number; parentId: number | null; code: string; name: string }">
import { indent, inOrder } from '../tree'

/** Chooses the row above. The rows are the ones that may be chosen. */
defineProps<{ rows: T[]; top: string }>()
const chosen = defineModel<number | null>({ required: true })
</script>

<template>
  <select v-model="chosen" class="input" name="parent">
    <option :value="null">{{ top }}</option>
    <option v-for="{ row, depth } in inOrder(rows)" :key="row.id" :value="row.id">{{ indent(depth) }}{{ row.code }} {{ row.name }}</option>
  </select>
</template>
