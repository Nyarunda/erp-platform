<script setup lang="ts">
import { Plus } from '@lucide/vue'
import { computed, ref, watch } from 'vue'
import { call, type ItemSetup, type SubAccount, type SubAccounts, type TaxGroup } from '../api'
import ErrorNote from '../components/ErrorNote.vue'
import RowActions from '../components/RowActions.vue'
import { balanceText } from '../journals'
import { useAction } from '../useAction'
import { useCompany } from '../useCompany'

/** Customers, suppliers or bank accounts. An app can use this page for a type of its own. */
const props = defineProps<{ type: string }>()
const { companies, companyId, company, may } = useCompany('accounts.view')
const { busy, error, run } = useAction()
const subs = ref<SubAccounts>()
const balances = ref<Record<number, string>>({})
const taxGroups = ref<TaxGroup[]>([])
const form = ref<SubAccount>()
const search = ref('')

const words = computed(() => subs.value?.types.find((t) => t.code === props.type) ?? { name: '', plural: '', taxed: false })
const one = computed(() => words.value.name.toLowerCase())
const groups = computed(() => subs.value?.groups.filter((g) => g.type === props.type) ?? [])
const mine = computed(() => subs.value?.accounts.filter((a) => a.type === props.type) ?? [])
const most = 200
const found = computed(() => mine.value.filter((a) => `${a.code} ${a.name}`.toLowerCase().includes(search.value.trim().toLowerCase())))
const balanceOf = (id: number) => {
  const amount = balances.value[id] ?? '0'
  return balanceText(amount.startsWith('-') ? { debit: '0', credit: amount.slice(1) } : { debit: amount, credit: '0' })
}

const load = async () => {
  const from = `companies/${companyId.value}`
  const [s, b, i] = await Promise.all([
    call<SubAccounts>('GET', `${from}/sub-accounts`),
    may('ledger.view') ? call<{ id: number; balance: string }[]>('GET', `${from}/sub-balances`) : [],
    call<ItemSetup>('GET', 'item-setup'),
  ])
  subs.value = s
  taxGroups.value = i.taxGroups.filter((g) => g.kind === 'party')
  balances.value = Object.fromEntries(b.map((x) => [x.id, x.balance]))
}
watch(
  companyId,
  () => {
    form.value = undefined
    subs.value = undefined
    if (companyId.value !== undefined) void run(load)
  },
  { immediate: true },
)

function edit(account?: SubAccount) {
  error.value = ''
  form.value = account ? { ...account } : { id: 0, type: props.type, groupId: groups.value[0]!.id, code: '', name: '', active: true, taxGroupId: null }
}
const change = (method: string, a: SubAccount, done: string) =>
  run(async () => {
    await call(method, `companies/${companyId.value}/sub-accounts${a.id ? `/${a.id}` : ''}`, method === 'DELETE' ? undefined : a)
    form.value = undefined
    await load()
  }, done)
</script>

<template>
  <div class="flex flex-wrap items-center justify-between gap-3">
    <div>
      <h1 class="page-title">{{ words.plural }}</h1>
      <p v-if="subs" class="hint">A journal line can name a {{ one }}. It then posts to the ledger account of the group, and counts in the balance here.</p>
    </div>
    <button v-if="may('subaccounts.manage') && groups.length && !form" type="button" class="button" @click="edit()"><Plus class="size-4" aria-hidden="true" />Add {{ one }}</button>
  </div>
  <div v-if="companies.length" class="mt-4 grid max-w-2xl gap-4 sm:grid-cols-2">
    <label class="label">
      Company
      <select v-model="companyId" class="input" name="company" :disabled="busy">
        <option v-for="c in companies" :key="c.id" :value="c.id">{{ c.name }}</option>
      </select>
    </label>
    <label v-if="mine.length" class="label">Find <input v-model="search" type="search" class="input" name="search" placeholder="Part of the code or name" /></label>
  </div>
  <p v-else class="hint mt-6">Each company has its own list, and there are no companies yet.</p>
  <ErrorNote :text="error" />

  <form v-if="form" class="card my-6 space-y-4" @submit.prevent="change(form.id ? 'PUT' : 'POST', form, `${form.name} saved`)">
    <h2 class="section-title">{{ form.id ? 'Change' : 'New' }} {{ one }}</h2>
    <div class="grid gap-4 sm:grid-cols-[1fr_2fr_1fr]">
      <label class="label">Code <input v-model="form.code" class="input uppercase" name="code" maxlength="20" required /></label>
      <label class="label">Name <input v-model="form.name" class="input" name="name" maxlength="200" required /></label>
      <label class="label">
        Group
        <select v-model="form.groupId" class="input" name="group"><option v-for="g in groups" :key="g.id" :value="g.id">{{ g.name }}</option></select>
      </label>
    </div>
    <label v-if="words.taxed && taxGroups.length" class="label max-w-sm">
      Tax group
      <select v-model="form.taxGroupId" class="input" name="tax-group">
        <option :value="null">None</option>
        <option v-for="g in taxGroups" :key="g.id" :value="g.id">{{ g.name }}</option>
      </select>
      <span class="hint block font-normal">Tax rules can treat a group in another way, such as customers abroad</span>
    </label>
    <label v-if="form.id" class="flex items-center gap-3"><input v-model="form.active" type="checkbox" class="check" name="active" /> Can be used on new lines</label>
    <div class="flex gap-3">
      <button class="button" :disabled="busy">Save</button>
      <button type="button" class="button-plain" @click="form = undefined">Cancel</button>
    </div>
  </form>

  <p v-if="subs && !groups.length" class="hint mt-6">
    First add a group, which says which ledger account they post to.
    <RouterLink class="link" :to="{ path: '/finance-setup', query: { company: companyId } }">Open Finance setup</RouterLink>
  </p>
  <p v-else-if="subs && !mine.length && !form" class="hint mt-6">There are none yet.</p>
  <template v-if="mine.length">
    <div class="card mt-6 overflow-x-auto p-0!">
      <table class="table">
        <thead>
          <tr>
            <th>{{ words.name }}</th><th>Group</th>
            <th v-if="may('ledger.view')" class="text-right!">Balance, {{ company?.currency }}</th>
            <th v-if="may('subaccounts.manage')"><span class="sr-only">Actions</span></th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="a in found.slice(0, most)" :key="a.id">
            <td><span class="font-mono text-xs text-muted-foreground">{{ a.code }}</span> {{ a.name }} <span v-if="!a.active" class="badge ml-1.5">Switched off</span></td>
            <td>{{ groups.find((g) => g.id === a.groupId)?.name }}</td>
            <td v-if="may('ledger.view')" class="text-right whitespace-nowrap">
              <RouterLink class="link" :aria-label="`Lines of ${a.name}, ${balanceOf(a.id)}`" :to="{ path: '/ledger', query: { company: companyId, sub: a.id, from: '' } }">{{ balanceOf(a.id) }}</RouterLink>
            </td>
            <td v-if="may('subaccounts.manage')"><RowActions :name="a.name" :busy="busy" @change="edit(a)" @remove="change('DELETE', a, `${a.name} removed`)" /></td>
          </tr>
        </tbody>
      </table>
    </div>
    <p v-if="found.length > most" class="hint mt-3">Shows the first {{ most }} of {{ found.length }}. Type part of a code or name to find others.</p>
    <p v-else-if="!found.length" class="hint mt-3">Nothing has this code or name.</p>
  </template>
</template>
