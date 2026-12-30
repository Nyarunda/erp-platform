<script setup lang="ts">
import { computed } from 'vue'
import type { Category, ReportRow } from '../api'
import { cashFlowClasses, kinds } from '../finance'
import { measures } from '../statements'
import { inOrder } from '../tree'

/** Changes one row of a statement. The page owns the row, and saves it with the rest. */
defineProps<{ categories: Category[] }>()
const row = defineModel<ReportRow>({ required: true })

const types = [
  { value: 'accounts', name: 'An amount of accounts' },
  { value: 'formula', name: 'A calculation with other rows' },
  { value: 'heading', name: 'A heading' },
]
/** A few choices are one word for the user, and two or three switches for the server. */
const look = computed({
  get: () => (row.value.hidden ? 'hidden' : row.value.style),
  set: (value) => {
    row.value.hidden = value === 'hidden'
    row.value.style = value === 'hidden' ? '' : value
  },
})
</script>

<template>
  <div class="space-y-4">
    <div class="grid gap-4 sm:grid-cols-[2fr_1fr_1.5fr]">
      <label class="label">Name <input v-model="row.label" class="input" name="label" maxlength="200" required /></label>
      <label class="label">Code <input v-model="row.code" class="input uppercase" name="code" maxlength="30" pattern="[A-Za-z][A-Za-z0-9_]*" title="Letters, digits and low lines, such as NET_SALES" required /></label>
      <label class="label">
        What it holds
        <select v-model="row.type" class="input" name="type"><option v-for="t in types" :key="t.value" :value="t.value">{{ t.name }}</option></select>
      </label>
    </div>

    <template v-if="row.type === 'accounts'">
      <label class="label max-w-md">
        Amount
        <select v-model="row.measure" class="input" name="measure"><option v-for="(m, value) in measures" :key="value" :value="value">{{ m.name }}</option></select>
        <span class="hint block font-normal">{{ measures[row.measure]?.hint }}</span>
      </label>
      <p>Which accounts. When you choose in more than one list, an account must fit each of them.</p>
      <div class="grid gap-4 lg:grid-cols-[2fr_1fr_1fr]">
        <fieldset>
          <legend class="label">Categories, with everything inside them</legend>
          <div class="mt-1.5 max-h-64 space-y-1.5 overflow-y-auto rounded-lg border border-input p-3">
            <p v-if="!categories.length" class="text-muted-foreground">There are no categories yet.</p>
            <label v-for="{ row: c, depth } in inOrder(categories)" :key="c.id" class="flex items-center gap-2.5" :style="{ paddingLeft: `${depth * 1.5}rem` }">
              <input v-model="row.categories" type="checkbox" class="check" :value="c.id" /> {{ c.name }}
            </label>
          </div>
        </fieldset>
        <fieldset>
          <legend class="label">Every category of a kind</legend>
          <div class="mt-1.5 space-y-1.5 rounded-lg border border-input p-3">
            <label v-for="(name, kind) in kinds" :key="kind" class="flex items-center gap-2.5"><input v-model="row.kinds" type="checkbox" class="check" :value="kind" /> {{ name }}</label>
          </div>
        </fieldset>
        <fieldset>
          <legend class="label">Every category with a cash flow class</legend>
          <div class="mt-1.5 space-y-1.5 rounded-lg border border-input p-3">
            <label v-for="(name, value) in cashFlowClasses" :key="value" class="flex items-center gap-2.5"><input v-model="row.cashFlow" type="checkbox" class="check" :value="value" /> {{ name }}</label>
          </div>
        </fieldset>
      </div>
      <div class="space-y-2.5">
        <label class="flex items-center gap-3"><input v-model="row.reverse" type="checkbox" class="check" name="reverse" /> Turn the sign, so that a credit is a positive amount. For income, costs, liabilities and equity</label>
        <label class="flex items-center gap-3"><input v-model="row.split" type="checkbox" class="check" name="split" /> Show each category as its own line</label>
        <label class="flex items-center gap-3"><input v-model="row.memo" type="checkbox" class="check" name="memo" /> Do not count this row when the system checks that every account is there once</label>
      </div>
    </template>
    <template v-if="row.type === 'formula'">
      <label class="label">
        Calculation
        <input v-model="row.formula" class="input font-mono" name="formula" maxlength="1000" placeholder="Such as SALES - COSTS" required />
        <span class="hint block font-normal">Use the codes of other rows, numbers, + − × ÷ and brackets.</span>
      </label>
      <label class="flex items-center gap-3"><input v-model="row.percent" type="checkbox" class="check" name="percent" /> The result is a percentage</label>
    </template>
    <div v-if="row.type !== 'heading'" class="flex flex-wrap items-end gap-x-6 gap-y-3">
      <label class="label w-full max-w-xs">
        Look
        <select v-model="look" class="input" name="look">
          <option value="">Normal</option><option value="subtotal">Subtotal</option><option value="total">Total</option><option value="hidden">Hidden, only for calculations</option>
        </select>
      </label>
      <label class="flex min-h-9 items-center gap-3"><input v-model="row.hideNil" type="checkbox" class="check" name="hideNil" /> Leave it out while it is nil</label>
    </div>
  </div>
</template>
