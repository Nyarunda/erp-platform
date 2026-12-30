<script setup lang="ts">
import type { Conditions, Dimension, Named } from '../api'
import { indent, inOrder } from '../tree'

defineProps<{ dimensions: Dimension[]; roles: Named[] }>()
const conditions = defineModel<Conditions>({ required: true })
</script>

<template>
  <div class="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
    <label class="label">Amount from <input v-model="conditions.amountFrom" class="input text-right" name="amount-from" inputmode="decimal" autocomplete="off" placeholder="Any" /></label>
    <label class="label">Amount below <input v-model="conditions.amountBelow" class="input text-right" name="amount-below" inputmode="decimal" autocomplete="off" placeholder="Any" /></label>
    <label class="label">
      A line has
      <select v-model="conditions.valueId" class="input" name="value">
        <option :value="null">Any dimension value</option>
        <optgroup v-for="d in dimensions.filter((d) => d.values.length)" :key="d.id" :label="d.name">
          <option v-for="v in inOrder(d.values)" :key="v.row.id" :value="v.row.id">{{ indent(v.depth) }}{{ v.row.name }}</option>
        </optgroup>
      </select>
    </label>
    <label class="label">
      Sent by
      <select v-model="conditions.senderRoleId" class="input" name="sender">
        <option :value="null">Anyone</option>
        <option v-for="r in roles" :key="r.id" :value="r.id">Someone with the role {{ r.name }}</option>
      </select>
    </label>
  </div>
</template>
