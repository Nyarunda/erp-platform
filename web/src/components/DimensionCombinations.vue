<script setup lang="ts">
import { Plus } from '@lucide/vue'
import { ref } from 'vue'
import { call, type Combination, type Dimension } from '../api'
import { indent, inOrder } from '../tree'
import { useAction } from '../useAction'
import ErrorNote from './ErrorNote.vue'

/** The values that may not be used together, with a form to add one. */
const props = defineProps<{ combinations: Combination[]; dimensions: Dimension[]; mayChange: boolean }>()
const emit = defineEmits<{ changed: [] }>()
const { busy, error, run } = useAction()

type Side = { dimensionId: number; valueId: number | null }
const form = ref<[Side, Side]>()
const removing = ref<number>()

const sides = (c: Combination): [Side, Side] => [
  { dimensionId: c.firstDimensionId, valueId: c.firstValueId },
  { dimensionId: c.secondDimensionId, valueId: c.secondValueId },
]
const dimensionOf = (side: Side) => props.dimensions.find((d) => d.id === side.dimensionId)
function nameOf(side: Side) {
  const dimension = dimensionOf(side)
  const value = dimension?.values.find((v) => v.id === side.valueId)
  if (!value) return `any ${dimension?.name}`
  return `${dimension?.name} ${value.name}${value.group ? ' and everything in it' : ''}`
}
const textOf = (c: Combination) => sides(c).map(nameOf).join(' with ')

function add() {
  error.value = ''
  form.value = [{ dimensionId: props.dimensions[0]!.id, valueId: null }, { dimensionId: props.dimensions[1]!.id, valueId: null }]
}

const save = ([first, second]: [Side, Side]) =>
  run(async () => {
    await call('POST', 'dimension-combinations', {
      firstDimensionId: first.dimensionId, firstValueId: first.valueId, secondDimensionId: second.dimensionId, secondValueId: second.valueId,
    })
    form.value = undefined
    emit('changed')
  }, 'Combination saved')

const remove = (c: Combination) =>
  run(async () => {
    removing.value = undefined
    await call('DELETE', `dimension-combinations/${c.id}`)
    emit('changed')
  }, 'Combination removed')
</script>

<template>
  <section class="card mt-6" aria-labelledby="combinations">
    <div class="flex flex-wrap items-start justify-between gap-3">
      <div>
        <h2 id="combinations" class="section-title">Combinations that are not allowed</h2>
        <p class="hint">Values that do not belong together on one line, such as a branch and an activity that it does not have.</p>
      </div>
      <button v-if="mayChange && !form" type="button" class="button button-small" @click="add"><Plus class="size-4" aria-hidden="true" />Add combination</button>
    </div>
    <ErrorNote :text="error" />

    <form v-if="form" class="mt-4 space-y-4 rounded-lg bg-muted/60 p-4" @submit.prevent="save(form)">
      <div v-for="(side, i) in form" :key="i" class="grid gap-4 sm:grid-cols-2">
        <label class="label">
          {{ i ? 'Not together with' : 'Dimension' }}
          <select v-model="side.dimensionId" class="input" :name="`dimension${i + 1}`" @change="side.valueId = null">
            <option v-for="d in dimensions" :key="d.id" :value="d.id">{{ d.name }}</option>
          </select>
        </label>
        <label class="label">
          Value
          <select v-model="side.valueId" class="input" :name="`value${i + 1}`">
            <option :value="null">Any value</option>
            <option v-for="{ row: v, depth } in inOrder(dimensionOf(side)?.values ?? [])" :key="v.id" :value="v.id">{{ indent(depth) }}{{ v.name }}{{ v.group ? ' and everything in it' : '' }}</option>
          </select>
        </label>
      </div>
      <p class="hint">It counts for all companies, from the next posting. What is posted already stays as it is.</p>
      <div class="flex gap-3">
        <button class="button" :disabled="busy">Save</button>
        <button type="button" class="button-plain" @click="form = undefined">Cancel</button>
      </div>
    </form>

    <p v-if="!combinations.length" class="mt-4 text-muted-foreground">Every combination is allowed.</p>
    <ul v-else class="mt-4 divide-y divide-border">
      <li v-for="c in combinations" :key="c.id" class="flex flex-wrap items-center justify-between gap-3 py-2.5">
        {{ textOf(c) }}
        <div v-if="mayChange && removing === c.id" class="flex gap-2">
          <button type="button" class="button button-small" :disabled="busy" @click="remove(c)">Remove</button>
          <button type="button" class="button-plain button-small" @click="removing = undefined">Keep</button>
        </div>
        <button v-else-if="mayChange" type="button" class="button-plain button-small" :aria-label="`Remove ${textOf(c)}`" @click="removing = c.id">Remove</button>
      </li>
    </ul>
  </section>
</template>
