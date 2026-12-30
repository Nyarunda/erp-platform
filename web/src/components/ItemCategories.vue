<script setup lang="ts">
import { Plus } from '@lucide/vue'
import { computed, ref } from 'vue'
import { call, type ItemCategory, type ItemSetup } from '../api'
import { useAction } from '../useAction'
import ErrorNote from './ErrorNote.vue'
import RowActions from './RowActions.vue'

/** Categories of goods and services. All companies share the list. */
const props = defineProps<{ setup: ItemSetup; mayChange: boolean }>()
const emit = defineEmits<{ changed: [] }>()
const { busy, error, run } = useAction()
const form = ref<ItemCategory>()
const groups = computed(() => props.setup.taxGroups.filter((g) => g.kind === 'item'))

function edit(category?: ItemCategory) {
  error.value = ''
  form.value = category ? { ...category } : { id: 0, code: '', name: '', taxGroupId: null }
}
const change = (method: string, c: ItemCategory, done: string) =>
  run(async () => {
    await call(method, `item-categories${c.id ? `/${c.id}` : ''}`, method === 'DELETE' ? undefined : c)
    form.value = undefined
    emit('changed')
  }, done)
</script>

<template>
  <section aria-labelledby="categories">
    <div class="mt-8 flex flex-wrap items-center justify-between gap-3">
      <div>
        <h2 id="categories" class="section-title">Categories of goods and services</h2>
        <p class="hint">What you sell and buy, as far as it needs its own account or tax. All companies share them.</p>
      </div>
      <button v-if="mayChange && !form" type="button" class="button" @click="edit()"><Plus class="size-4" aria-hidden="true" />Add category</button>
    </div>
    <ErrorNote :text="error" />
    <form v-if="form" class="card my-4 space-y-4" @submit.prevent="change(form.id ? 'PUT' : 'POST', form, `${form.name} saved`)">
      <h3 class="section-title">{{ form.id ? 'Change category' : 'New category' }}</h3>
      <div class="grid gap-4 sm:grid-cols-[1fr_2fr_1fr]">
        <label class="label">Code <input v-model="form.code" class="input uppercase" name="category-code" maxlength="20" required /></label>
        <label class="label">Name <input v-model="form.name" class="input" name="category-name" maxlength="100" required /></label>
        <label class="label">
          Tax group
          <select v-model="form.taxGroupId" class="input" name="category-tax-group">
            <option :value="null">None</option>
            <option v-for="g in groups" :key="g.id" :value="g.id">{{ g.name }}</option>
          </select>
        </label>
      </div>
      <div class="flex gap-3">
        <button class="button" :disabled="busy">Save</button>
        <button type="button" class="button-plain" @click="form = undefined">Cancel</button>
      </div>
    </form>
    <p v-if="!setup.categories.length && !form" class="hint mt-4">There are none yet, so a rule counts for everything you sell or buy.</p>
    <div v-if="setup.categories.length" class="card mt-4 overflow-x-auto p-0!">
      <table class="table">
        <thead><tr><th>Category</th><th>Tax group</th><th v-if="mayChange"><span class="sr-only">Actions</span></th></tr></thead>
        <tbody>
          <tr v-for="c in setup.categories" :key="c.id">
            <td><span class="font-mono text-xs text-muted-foreground">{{ c.code }}</span> {{ c.name }}</td>
            <td>{{ groups.find((g) => g.id === c.taxGroupId)?.name ?? 'None' }}</td>
            <td v-if="mayChange"><RowActions :name="c.name" :busy="busy" @change="edit(c)" @remove="change('DELETE', c, `${c.name} removed`)" /></td>
          </tr>
        </tbody>
      </table>
    </div>
  </section>
</template>
