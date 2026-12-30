<script setup lang="ts">
import { Plus } from '@lucide/vue'
import { computed, onMounted, ref } from 'vue'
import { call, type Category } from '../api'
import ErrorNote from '../components/ErrorNote.vue'
import ParentSelect from '../components/ParentSelect.vue'
import RowActions from '../components/RowActions.vue'
import { cashFlowClasses, ifrs18Classes, kinds } from '../finance'
import { useSession } from '../stores/session'
import { inOrder, outside } from '../tree'
import { useAction } from '../useAction'

const session = useSession()
const { busy, error, run } = useAction()
const categories = ref<Category[]>()
const form = ref<Category>()
const mayChange = computed(() => session.can('dimensions.manage'))
const hasResult = computed(() => form.value?.kind === 'income' || form.value?.kind === 'expense')
const parents = computed(() => outside(categories.value ?? [], form.value?.id ?? 0).filter((c) => c.kind === form.value?.kind))

const load = async () => {
  categories.value = await call<Category[]>('GET', 'categories')
}
onMounted(() => run(load))

function edit(category?: Category) {
  error.value = ''
  form.value = category
    ? { ...category }
    : { id: 0, code: '', name: '', parentId: null, kind: 'asset', cashFlowClass: null, ifrs18Class: null }
}

function kindChanged() {
  if (!form.value) return
  form.value.parentId = null
  if (!hasResult.value) form.value.ifrs18Class = null
}

const save = (category: Category) =>
  run(async () => {
    await (category.id ? call('PUT', `categories/${category.id}`, category) : call('POST', 'categories', category))
    form.value = undefined
    await load()
  }, `${category.name} saved`)

const remove = (category: Category) =>
  run(async () => {
    await call('DELETE', `categories/${category.id}`)
    await load()
  }, `${category.name} removed`)
</script>

<template>
  <div class="flex flex-wrap items-center justify-between gap-3">
    <h1 class="page-title">Account categories</h1>
    <button v-if="mayChange && !form" type="button" class="button" @click="edit()"><Plus class="size-4" aria-hidden="true" />Add category</button>
  </div>
  <p class="mt-2 text-muted-foreground">Categories group accounts for reports. All companies share them.</p>
  <ErrorNote :text="error" />

  <form v-if="form" class="card my-6 space-y-4" @submit.prevent="save(form)">
    <h2 class="section-title">{{ form.id ? 'Change category' : 'New category' }}</h2>
    <div class="grid gap-4 sm:grid-cols-[1fr_2fr]">
      <label class="label">Code <input v-model="form.code" class="input uppercase" name="code" maxlength="20" required /></label>
      <label class="label">Name <input v-model="form.name" class="input" name="name" maxlength="200" required /></label>
    </div>
    <div class="grid gap-4 sm:grid-cols-[1fr_2fr]">
      <label class="label">
        Kind
        <select v-model="form.kind" class="input" name="kind" @change="kindChanged">
          <option v-for="(name, kind) in kinds" :key="kind" :value="kind">{{ name }}</option>
        </select>
      </label>
      <label class="label">Inside <ParentSelect v-model="form.parentId" :rows="parents" top="No other category" /></label>
    </div>
    <div class="grid gap-4 sm:grid-cols-2">
      <label class="label">
        Cash flow statement
        <select v-model="form.cashFlowClass" class="input" name="cashFlowClass">
          <option :value="null">Not set</option>
          <option v-for="(name, value) in cashFlowClasses" :key="value" :value="value">{{ name }}</option>
        </select>
      </label>
      <label v-if="hasResult" class="label">
        IFRS 18 class
        <select v-model="form.ifrs18Class" class="input" name="ifrs18Class">
          <option :value="null">Not set</option>
          <option v-for="(name, value) in ifrs18Classes" :key="value" :value="value">{{ name }}</option>
        </select>
      </label>
    </div>
    <div class="flex gap-3">
      <button class="button" :disabled="busy">Save</button>
      <button type="button" class="button-plain" @click="form = undefined">Cancel</button>
    </div>
  </form>

  <p v-if="categories && !categories.length" class="mt-6 text-muted-foreground">There are no categories yet. Accounts need at least one.</p>
  <div v-if="categories?.length" class="card mt-6 overflow-x-auto p-0!">
    <table class="table">
      <thead>
        <tr><th>Category</th><th>Kind</th><th>Cash flow</th><th>IFRS 18</th><th v-if="mayChange"><span class="sr-only">Actions</span></th></tr>
      </thead>
      <tbody>
        <tr v-for="{ row: c, depth } in inOrder(categories)" :key="c.id">
          <td><span class="block" :style="{ paddingLeft: `${depth * 1.5}rem` }"><span class="font-mono text-xs font-normal text-muted-foreground">{{ c.code }}</span> {{ c.name }}</span></td>
          <td>{{ kinds[c.kind] }}</td>
          <td>{{ cashFlowClasses[c.cashFlowClass ?? ''] }}</td>
          <td>{{ ifrs18Classes[c.ifrs18Class ?? ''] }}</td>
          <td v-if="mayChange"><RowActions :name="c.name" :busy="busy" @change="edit(c)" @remove="remove(c)" /></td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
