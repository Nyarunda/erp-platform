<script setup lang="ts">
import { Plus } from '@lucide/vue'
import { computed, onMounted, ref } from 'vue'
import { call, type Dimension, type Value } from '../api'
import ErrorNote from '../components/ErrorNote.vue'
import ParentSelect from '../components/ParentSelect.vue'
import RowActions from '../components/RowActions.vue'
import { useSession } from '../stores/session'
import { inOrder, outside } from '../tree'
import { useAction } from '../useAction'

const session = useSession()
const { busy, error, run } = useAction()
const dimensions = ref<Dimension[]>()
const form = ref<Dimension>()
const valueForm = ref<Value>()
const mayChange = computed(() => session.can('dimensions.manage'))
const companies = computed(() => session.me?.companies ?? [])

const load = async () => {
  dimensions.value = await call<Dimension[]>('GET', 'dimensions')
}
onMounted(() => run(load))

function edit(dimension?: Dimension) {
  error.value = ''
  valueForm.value = undefined
  form.value = dimension
    ? { ...dimension, companyIds: [...dimension.companyIds] }
    : { id: 0, code: '', name: '', companyIds: companies.value.map((c) => c.id), values: [] }
}

function editValue(dimension: Dimension, value?: Value) {
  error.value = ''
  form.value = undefined
  valueForm.value = value
    ? { ...value }
    : { id: 0, dimensionId: dimension.id, code: '', name: '', parentId: null, group: false, active: true }
}

const groups = (dimension: Dimension, id: number) => outside(dimension.values, id).filter((v) => v.group)

const usedBy = (dimension: Dimension) =>
  companies.value.filter((c) => dimension.companyIds.includes(c.id)).map((c) => c.name).join(', ') || 'no company'

const save = (dimension: Dimension) =>
  run(async () => {
    await (dimension.id ? call('PUT', `dimensions/${dimension.id}`, dimension) : call('POST', 'dimensions', dimension))
    form.value = undefined
    await load()
  }, `${dimension.name} saved`)

const saveValue = (value: Value) =>
  run(async () => {
    const body = { ...value, active: value.group || value.active }
    await (value.id ? call('PUT', `dimension-values/${value.id}`, body) : call('POST', 'dimension-values', body))
    valueForm.value = undefined
    await load()
  }, `${value.name} saved`)

const remove = (address: string, name: string) =>
  run(async () => {
    await call('DELETE', address)
    await load()
  }, `${name} removed`)
</script>

<template>
  <div class="flex flex-wrap items-center justify-between gap-3">
    <h1 class="page-title">Dimensions</h1>
    <button v-if="mayChange && !form" type="button" class="button" @click="edit()"><Plus class="size-4" aria-hidden="true" />Add dimension</button>
  </div>
  <p class="mt-2 text-muted-foreground">
    Dimensions are what you compare results by, such as branch, product or fund. Do not add single customers, members or students here.
  </p>
  <ErrorNote :text="error" />

  <form v-if="form" class="card my-6 space-y-4" @submit.prevent="save(form)">
    <h2 class="section-title">{{ form.id ? 'Change dimension' : 'New dimension' }}</h2>
    <div class="grid gap-4 sm:grid-cols-[1fr_2fr]">
      <label class="label">Code <input v-model="form.code" class="input uppercase" name="code" maxlength="20" required /></label>
      <label class="label">Name <input v-model="form.name" class="input" name="name" maxlength="200" required /></label>
    </div>
    <fieldset v-if="companies.length" class="space-y-2">
      <legend class="label">Companies that use it</legend>
      <label v-for="c in companies" :key="c.id" class="flex items-center gap-3">
        <input v-model="form.companyIds" type="checkbox" class="check" :value="c.id" /> {{ c.name }}
      </label>
    </fieldset>
    <div class="flex gap-3">
      <button class="button" :disabled="busy">Save</button>
      <button type="button" class="button-plain" @click="form = undefined">Cancel</button>
    </div>
  </form>

  <p v-if="dimensions && !dimensions.length" class="mt-6 text-muted-foreground">There are no dimensions yet.</p>
  <section v-for="d in dimensions" :key="d.id" class="card mt-6" :aria-label="d.name">
    <div class="flex flex-wrap items-start justify-between gap-3">
      <div>
        <h2 class="section-title">{{ d.name }}</h2>
        <p class="hint">{{ d.code }}, used by {{ usedBy(d) }}</p>
      </div>
      <div v-if="mayChange" class="flex flex-wrap justify-end gap-2">
        <button type="button" class="button button-small" :aria-label="`Add value to ${d.name}`" @click="editValue(d)">Add value</button>
        <RowActions :name="d.name" :busy="busy" @change="edit(d)" @remove="remove(`dimensions/${d.id}`, d.name)" />
      </div>
    </div>

    <form v-if="valueForm?.dimensionId === d.id" class="mt-4 space-y-4 rounded-lg bg-muted/60 p-4" @submit.prevent="saveValue(valueForm)">
      <h3 class="font-semibold">{{ valueForm.id ? 'Change value' : 'New value' }}</h3>
      <div class="grid gap-4 sm:grid-cols-[1fr_2fr_2fr]">
        <label class="label">Code <input v-model="valueForm.code" class="input uppercase" name="code" maxlength="20" required /></label>
        <label class="label">Name <input v-model="valueForm.name" class="input" name="name" maxlength="200" required /></label>
        <label class="label">Inside <ParentSelect v-model="valueForm.parentId" :rows="groups(d, valueForm.id)" top="No group" /></label>
      </div>
      <label class="flex items-start gap-3">
        <input v-model="valueForm.group" type="checkbox" class="mt-0.5 check" name="group" />
        <span>Group<span class="hint mt-0 block">A group, such as a region, holds other values. It cannot be used on entries itself.</span></span>
      </label>
      <label v-if="valueForm.id && !valueForm.group" class="flex items-center gap-3">
        <input v-model="valueForm.active" type="checkbox" class="check" name="active" /> Can be used
      </label>
      <p v-if="valueForm.id" class="hint">Moving a value also changes which users can see it.</p>
      <div class="flex gap-3">
        <button class="button" :disabled="busy">Save</button>
        <button type="button" class="button-plain" @click="valueForm = undefined">Cancel</button>
      </div>
    </form>

    <p v-if="!d.values.length" class="mt-4 text-muted-foreground">No values yet.</p>
    <div v-else class="mt-4 overflow-x-auto">
      <table class="table">
        <thead class="sr-only">
          <tr><th>Value</th><th>State</th><th v-if="mayChange">Actions</th></tr>
        </thead>
        <tbody>
          <tr v-for="{ row: v, depth } in inOrder(d.values)" :key="v.id">
            <td>
              <span class="block" :class="{ 'font-medium': v.group }" :style="{ paddingLeft: `${depth * 1.5}rem` }">
                <span class="font-mono text-xs font-normal text-muted-foreground">{{ v.code }}</span> {{ v.name }}
              </span>
            </td>
            <td><span v-if="!v.active" class="badge">Switched off</span></td>
            <td v-if="mayChange"><RowActions :name="v.name" :busy="busy" @change="editValue(d, v)" @remove="remove(`dimension-values/${v.id}`, v.name)" /></td>
          </tr>
        </tbody>
      </table>
    </div>
  </section>
</template>
