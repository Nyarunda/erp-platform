<script setup lang="ts">
import { Plus } from '@lucide/vue'
import { computed, ref } from 'vue'
import { call, type Account, type PostingGroup, type SubAccounts } from '../api'
import { accountTypes } from '../finance'
import { useAction } from '../useAction'
import ErrorNote from './ErrorNote.vue'
import RowActions from './RowActions.vue'

/** Which ledger account the customers, suppliers and bank accounts of a company post to. */
const props = defineProps<{ companyId: number; accounts: Account[]; mayChange: boolean }>()
const { busy, error, run } = useAction()
const subs = ref<SubAccounts>()
const form = ref<PostingGroup>()

const typeOf = (code: string) => subs.value?.types.find((t) => t.code === code)
const fitting = computed(() => props.accounts.filter((a) =>
  !a.group && a.active && typeOf(form.value?.type ?? '')?.accountTypes.includes(a.type) && (!a.keptFor || a.keptFor === form.value?.type)))
const needed = computed(() => typeOf(form.value?.type ?? '')?.accountTypes.map((t) => (accountTypes[t]?.name ?? t).toLowerCase()).join(' or '))
const accountName = (id: number) => {
  const found = props.accounts.find((a) => a.id === id)
  return found ? `${found.code} ${found.name}` : ''
}

const load = async () => {
  subs.value = await call<SubAccounts>('GET', `companies/${props.companyId}/sub-accounts`)
}
void run(load)

function edit(group?: PostingGroup) {
  error.value = ''
  form.value = group ? { ...group } : { id: 0, type: subs.value!.types[0]!.code, name: '', accountId: 0 }
}
const change = (method: string, id: number, done: string, body?: PostingGroup) =>
  run(async () => {
    await call(method, `companies/${props.companyId}/posting-groups${id ? `/${id}` : ''}`, body)
    form.value = undefined
    await load()
  }, done)
</script>

<template>
  <section aria-labelledby="groups">
    <div class="mt-8 flex flex-wrap items-center justify-between gap-3">
      <div>
        <h2 id="groups" class="section-title">Groups of customers, suppliers and bank accounts</h2>
        <p class="hint">A group says which ledger account its members post to. That account then takes no other lines, so both always agree.</p>
      </div>
      <button v-if="mayChange && subs && !form" type="button" class="button" @click="edit()"><Plus class="size-4" aria-hidden="true" />Add group</button>
    </div>
    <ErrorNote :text="error" />
    <form v-if="form" class="card my-4 space-y-4" @submit.prevent="change(form.id ? 'PUT' : 'POST', form.id, 'Group saved', form)">
      <h3 class="section-title">{{ form.id ? 'Change group' : 'New group' }}</h3>
      <div class="grid gap-4 sm:grid-cols-3">
        <label class="label">
          For
          <select v-model="form.type" class="input" name="group-type" :disabled="!!form.id" @change="form.accountId = 0">
            <option v-for="t in subs?.types" :key="t.code" :value="t.code">{{ t.plural }}</option>
          </select>
        </label>
        <label class="label">Name <input v-model="form.name" class="input" name="group-name" maxlength="100" placeholder="Such as Shops" required /></label>
        <label class="label">
          Ledger account
          <select v-model="form.accountId" class="input" name="group-account" required>
            <option v-for="a in fitting" :key="a.id" :value="a.id">{{ a.code }} {{ a.name }}</option>
          </select>
          <span class="hint block font-normal">{{ fitting.length ? `Its type is ${needed}` : `First add an account of the type ${needed} on the Accounts page` }}</span>
        </label>
      </div>
      <div class="flex gap-3">
        <button class="button" :disabled="busy || !form.accountId">Save</button>
        <button type="button" class="button-plain" @click="form = undefined">Cancel</button>
      </div>
    </form>
    <p v-if="subs && !subs.groups.length && !form" class="hint mt-4">There are no groups yet. Add one before the first customer, supplier or bank account.</p>
    <div v-if="subs?.groups.length" class="card mt-4 overflow-x-auto p-0!">
      <table class="table">
        <thead><tr><th>For</th><th>Group</th><th>Ledger account</th><th v-if="mayChange"><span class="sr-only">Actions</span></th></tr></thead>
        <tbody>
          <tr v-for="g in subs.groups" :key="g.id">
            <td>{{ typeOf(g.type)?.plural }}</td><td>{{ g.name }}</td><td>{{ accountName(g.accountId) }}</td>
            <td v-if="mayChange"><RowActions :name="`group ${g.name}`" :busy="busy" @change="edit(g)" @remove="change('DELETE', g.id, 'Group removed')" /></td>
          </tr>
        </tbody>
      </table>
    </div>
  </section>
</template>
