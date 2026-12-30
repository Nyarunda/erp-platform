<script setup lang="ts">
import { Plus } from '@lucide/vue'
import { onMounted, ref } from 'vue'
import { call, type Company } from '../api'
import ErrorNote from '../components/ErrorNote.vue'
import { useSession } from '../stores/session'
import { useAction } from '../useAction'

const session = useSession()
const { busy, error, run } = useAction()
const companies = ref<Company[]>()
const form = ref<Company>()

async function load() {
  // The session keeps the user's companies too.
  ;[companies.value] = await Promise.all([call<Company[]>('GET', 'companies'), session.load()])
}
onMounted(() => run(load))

function edit(company?: Company) {
  error.value = ''
  form.value = company ? { ...company } : { id: 0, code: '', name: '', currency: 'KES' }
}

const save = (company: Company) =>
  run(async () => {
    await (company.id ? call('PUT', `companies/${company.id}`, company) : call('POST', 'companies', company))
    form.value = undefined
    await load()
  }, `${company.name} saved`)
</script>

<template>
  <div class="flex flex-wrap items-center justify-between gap-3">
    <h1 class="page-title">Companies</h1>
    <button v-if="!form" type="button" class="button" @click="edit()"><Plus class="size-4" aria-hidden="true" />Add company</button>
  </div>
  <ErrorNote :text="error" />

  <form v-if="form" class="card my-6 space-y-4" @submit.prevent="save(form)">
    <h2 class="section-title">{{ form.id ? 'Change company' : 'New company' }}</h2>
    <div class="grid gap-4 sm:grid-cols-[1fr_2fr_1fr]">
      <label class="label">Code <input v-model="form.code" class="input uppercase" name="code" maxlength="20" required /></label>
      <label class="label">Name <input v-model="form.name" class="input" name="name" maxlength="200" required /></label>
      <label class="label">Currency <input v-model="form.currency" class="input uppercase" name="currency" maxlength="3" required /></label>
    </div>
    <div class="flex gap-3">
      <button class="button" :disabled="busy">Save</button>
      <button type="button" class="button-plain" @click="form = undefined">Cancel</button>
    </div>
  </form>

  <p v-if="companies && !companies.length" class="mt-6 text-muted-foreground">There are no companies yet.</p>
  <div v-if="companies?.length" class="card mt-6 overflow-x-auto p-0!">
    <table class="table">
      <thead>
        <tr><th>Code</th><th>Name</th><th>Currency</th><th><span class="sr-only">Actions</span></th></tr>
      </thead>
      <tbody>
        <tr v-for="c in companies" :key="c.id">
          <td>{{ c.code }}</td>
          <td>{{ c.name }}</td>
          <td>{{ c.currency }}</td>
          <td class="text-right">
            <button type="button" class="button-plain button-small" :aria-label="`Change ${c.name}`" @click="edit(c)">Change</button>
          </td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
