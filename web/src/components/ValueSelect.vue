<script setup lang="ts">
import type { Dimension } from '../api'
import { indent, inOrder } from '../tree'

/** Chooses one value of any dimension, such as a branch, or none. A group stands for everything in it. */
withDefaults(defineProps<{ dimensions: Dimension[]; none?: string }>(), { none: 'Everything' })
const chosen = defineModel<number | null>({ required: true })
</script>

<template>
  <select v-model="chosen" class="input" name="value">
    <option :value="null">{{ none }}</option>
    <optgroup v-for="d in dimensions.filter((one) => one.values.length)" :key="d.id" :label="d.name">
      <option v-for="{ row, depth } in inOrder(d.values)" :key="row.id" :value="row.id">{{ indent(depth) }}{{ row.name }}</option>
    </optgroup>
  </select>
</template>
