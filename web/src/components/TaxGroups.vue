<script setup lang="ts">
import { Plus } from '@lucide/vue'
import { ref } from 'vue'
import { call, type TaxGroup } from '../api'
import { taxGroupKinds } from '../tax'
import { useAction } from '../useAction'
import ErrorNote from './ErrorNote.vue'
import RowActions from './RowActions.vue'

/** What customers and suppliers, or goods and services, have in common for tax. All companies share the list. */
defineProps<{ groups: TaxGroup[]; mayChange: boolean }>()
const emit = defineEmits<{ changed: [] }>()
const { busy, error, run } = useAction()
const form = ref<TaxGroup>()

function edit(group?: TaxGroup) {
  error.value = ''
  form.value = group ? { ...group } : { id: 0, kind: 'party', code: '', name: '' }
}
const change = (method: string, g: TaxGroup, done: string) =>
  run(async () => {
    await call(method, `tax-groups${g.id ? `/${g.id}` : ''}`, method === 'DELETE' ? undefined : g)
    form.value = undefined
    emit('changed')
  }, done)
</script>

<template>
  <section aria-labelledby="tax-groups">
    <div class="mt-8 flex flex-wrap items-center justify-between gap-3">
      <div>
        <h2 id="tax-groups" class="section-title">Tax groups</h2>
        <p class="hint">Only for what is taxed in another way than the rest, such as customers abroad or basic food. All companies share them.</p>
      </div>
      <button v-if="mayChange && !form" type="button" class="button" @click="edit()"><Plus class="size-4" aria-hidden="true" />Add tax group</button>
    </div>
    <ErrorNote :text="error" />
    <form v-if="form" class="card my-4 space-y-4" @submit.prevent="change(form.id ? 'PUT' : 'POST', form, `${form.name} saved`)">
      <h3 class="section-title">{{ form.id ? 'Change tax group' : 'New tax group' }}</h3>
      <div class="grid gap-4 sm:grid-cols-[1fr_1fr_2fr]">
        <label class="label">
          For
          <select v-model="form.kind" class="input" name="group-kind" :disabled="!!form.id"><option v-for="(name, kind) in taxGroupKinds" :key="kind" :value="kind">{{ name }}</option></select>
        </label>
        <label class="label">Code <input v-model="form.code" class="input uppercase" name="group-code" maxlength="20" required /></label>
        <label class="label">Name <input v-model="form.name" class="input" name="group-name" maxlength="100" required /></label>
      </div>
      <div class="flex gap-3">
        <button class="button" :disabled="busy">Save</button>
        <button type="button" class="button-plain" @click="form = undefined">Cancel</button>
      </div>
    </form>
    <p v-if="!groups.length && !form" class="hint mt-4">There are none yet, so everything is taxed in the same way.</p>
    <div v-if="groups.length" class="card mt-4 overflow-x-auto p-0!">
      <table class="table">
        <thead><tr><th>Tax group</th><th>For</th><th v-if="mayChange"><span class="sr-only">Actions</span></th></tr></thead>
        <tbody>
          <tr v-for="g in groups" :key="g.id">
            <td><span class="font-mono text-xs text-muted-foreground">{{ g.code }}</span> {{ g.name }}</td>
            <td>{{ taxGroupKinds[g.kind] }}</td>
            <td v-if="mayChange"><RowActions :name="g.name" :busy="busy" @change="edit(g)" @remove="change('DELETE', g, `${g.name} removed`)" /></td>
          </tr>
        </tbody>
      </table>
    </div>
  </section>
</template>
