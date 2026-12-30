<script setup lang="ts">
import { Plus, X } from '@lucide/vue'
import { computed, ref, watch } from 'vue'
import { call, type Account, type AccountRule, type AccountRules, type BuiltLine, type Category, type Dimension, type ItemSetup, type SubAccounts } from '../api'
import AccountInput from '../components/AccountInput.vue'
import ErrorNote from '../components/ErrorNote.vue'
import ItemCategories from '../components/ItemCategories.vue'
import RowActions from '../components/RowActions.vue'
import ValueSelect from '../components/ValueSelect.vue'
import { plain, shown, today } from '../journals'
import { choicesOf, noSubAccounts } from '../subAccounts'
import { priorityHint, strongestFirst } from '../tax'
import { indent, inOrder } from '../tree'
import { useSession } from '../stores/session'
import { useAction } from '../useAction'
import { useCompany } from '../useCompany'

const { companies, companyId, company, may } = useCompany('accounts.view')
const { busy, error, run } = useAction()
const trying = useAction()
const session = useSession()
const accounts = ref<Account[]>([])
const kinds = ref<Record<number, string>>({})
const subs = ref<SubAccounts>(noSubAccounts)
const dimensions = ref<Dimension[]>([])
const items = ref<ItemSetup>({ taxGroups: [], categories: [] })
const setup = ref<AccountRules>()
const form = ref<AccountRule>()
const mayChange = computed(() => may('posting.manage'))

const load = async () => {
  const from = `companies/${companyId.value}`
  const [a, c, s, d, i, r] = await Promise.all([
    call<Account[]>('GET', `${from}/accounts`), call<Category[]>('GET', 'categories'), call<SubAccounts>('GET', `${from}/sub-accounts`),
    call<Dimension[]>('GET', 'dimensions'), call<ItemSetup>('GET', 'item-setup'), call<AccountRules>('GET', `${from}/account-rules`),
  ])
  accounts.value = a
  kinds.value = Object.fromEntries(c.map((one) => [one.id, one.kind]))
  subs.value = s
  dimensions.value = d.filter((one) => one.companyIds.includes(companyId.value!))
  items.value = i
  setup.value = r
  test.value ??= { document: documents.value[0]?.code ?? '', date: today(), partyId: 0, included: false, lines: [newLine()] }
}

const role = (code: string) => setup.value?.roles.find((r) => r.code === code)
/** The documents whose lines get their account from a rule. */
const documents = computed(() => setup.value?.documents.filter((d) => d.role) ?? [])
const rules = computed(() => (setup.value?.roles ?? []).flatMap((one) =>
  strongestFirst(setup.value!.rules.filter((r) => r.role === one.code), (r) => [r.document, r.groupId, r.categoryId, r.valueId])))
const accountName = (id: number) => accounts.value.filter((a) => a.id === id).map((a) => `${a.code} ${a.name}`)[0] ?? ''
const documentName = (code: string | null) => documents.value.find((d) => d.code === code)?.name ?? 'All'
const groupName = (id: number | null) => subs.value.groups.find((g) => g.id === id)?.name ?? 'All'
const categoryName = (id: number | null) => items.value.categories.find((c) => c.id === id)?.name ?? 'All'
const valueName = (id: number | null) => dimensions.value.flatMap((d) => d.values).find((v) => v.id === id)?.name ?? 'All'
/** The server checks the same. */
const fitting = computed(() => accounts.value.filter((a) =>
  a.id === form.value?.accountId || (!a.group && a.active && !a.control && !a.keptFor && a.type !== 'tax' && (!a.currency || a.currency === company.value?.currency)
    && role(form.value?.role ?? '')?.kinds.includes(kinds.value[a.categoryId] ?? ''))))

function edit(rule?: AccountRule) {
  error.value = ''
  form.value = rule ? { ...rule } : { id: 0, role: setup.value!.roles[0]!.code, document: null, groupId: null, categoryId: null, valueId: null, priority: 0, accountId: 0 }
}
function cancel() {
  error.value = ''
  form.value = undefined
}
const change = (method: string, id: number, done: string, body?: AccountRule) =>
  run(async () => {
    await call(method, `companies/${companyId.value}/account-rules${id ? `/${id}` : ''}`, body)
    form.value = undefined
    await load()
  }, done)

/** A document to see what the rules do with it. Nothing of it is saved. */
interface TestLine { categoryId: number | null; amount: string; values: Record<number, number | null> }
const newLine = (): TestLine => ({ categoryId: null, amount: '1,000.00', values: {} })
const test = ref<{ document: string; date: string; partyId: number; included: boolean; lines: TestLine[] }>()
const result = ref<BuiltLine[]>()
const party = computed(() => documents.value.find((d) => d.code === test.value?.document)?.party ?? '')
const parties = computed(() => choicesOf(party.value, accounts.value, subs.value).filter(() => party.value))
const partyName = computed(() => subs.value.types.find((t) => t.code === party.value)?.name ?? '')
watch(party, () => { if (test.value) test.value.partyId = 0 })
watch(test, () => { result.value = undefined }, { deep: true })
watch(
  companyId,
  () => {
    form.value = setup.value = test.value = undefined
    if (companyId.value !== undefined) void run(load)
  },
  { immediate: true },
)
const tryRules = (t: NonNullable<typeof test.value>) =>
  trying.run(async () => {
    result.value = (await call<{ lines: BuiltLine[] }>('POST', `companies/${companyId.value}/try-rules`, {
      ...t, valueIds: [], lines: t.lines.map((l) => ({ categoryId: l.categoryId, amount: plain(l.amount), note: '', valueIds: Object.values(l.values).filter(Boolean) })),
    })).lines
  })
</script>

<template>
  <RouterLink class="link" :to="{ path: '/finance-setup', query: { company: companyId } }">Finance setup</RouterLink>
  <h1 class="page-title mt-3">Account rules</h1>
  <p class="hint max-w-2xl">Which account the lines of an invoice or credit note post to. The account of the customer or supplier itself comes from its group on the page Finance setup.</p>
  <label v-if="companies.length" class="label mt-4 max-w-sm">
    Company
    <select v-model="companyId" class="input" name="company" :disabled="busy"><option v-for="c in companies" :key="c.id" :value="c.id">{{ c.name }}</option></select>
  </label>
  <p v-else class="hint mt-6">Each company has its own rules, and there are no companies yet.</p>
  <ErrorNote :text="error" />

  <template v-if="setup">
    <div class="mt-6 flex flex-wrap items-center justify-between gap-3">
      <div>
        <h2 class="section-title">Rules</h2>
        <p class="hint max-w-2xl">The rule with the most conditions that fit is the one that counts. With equally many, the highest priority wins, and then the value deepest in its dimension. Two rules that could tie are refused when you save.</p>
      </div>
      <button v-if="mayChange && !form" type="button" class="button" @click="edit()"><Plus class="size-4" aria-hidden="true" />Add account rule</button>
    </div>
    <form v-if="form" class="card my-4 space-y-4" @submit.prevent="change(form.id ? 'PUT' : 'POST', form.id, 'Account rule saved', form)">
      <h3 class="section-title">{{ form.id ? 'Change account rule' : 'New account rule' }}</h3>
      <div class="grid gap-4 sm:grid-cols-2">
        <label class="label">
          Account for
          <select v-model="form.role" class="input" name="role" @change="Object.assign(form, { document: null, groupId: null, accountId: 0 })"><option v-for="r in setup.roles" :key="r.code" :value="r.code">{{ r.name }}</option></select>
        </label>
        <label class="label">
          Account
          <select v-model="form.accountId" class="input" name="account" required>
            <option v-for="a in fitting" :key="a.id" :value="a.id">{{ a.code }} {{ a.name }}</option>
          </select>
        </label>
      </div>
      <fieldset>
        <legend class="font-medium">When</legend>
        <div class="mt-2 grid gap-4 sm:grid-cols-2">
          <label class="label">
            Document
            <select v-model="form.document" class="input" name="document">
              <option :value="null">All</option>
              <option v-for="d in documents.filter((one) => one.role === form?.role)" :key="d.code" :value="d.code">{{ d.name }}</option>
            </select>
          </label>
          <label class="label">
            Group of {{ role(form.role)?.party }}s
            <select v-model="form.groupId" class="input" name="group">
              <option :value="null">All</option>
              <option v-for="g in subs.groups.filter((one) => one.type === role(form!.role)?.party)" :key="g.id" :value="g.id">{{ g.name }}</option>
            </select>
          </label>
          <label class="label">
            Category of goods and services
            <select v-model="form.categoryId" class="input" name="category">
              <option :value="null">All</option>
              <option v-for="c in items.categories" :key="c.id" :value="c.id">{{ c.name }}</option>
            </select>
          </label>
          <label class="label">Dimension value <ValueSelect v-model="form.valueId" :dimensions="dimensions" none="All" /></label>
        </div>
      </fieldset>
      <label class="label">
        Priority <input v-model.number="form.priority" type="number" min="0" max="99" class="input max-w-28" name="priority" required />
        <span class="hint block font-normal">{{ priorityHint }}</span>
      </label>
      <div class="flex gap-3">
        <button class="button" :disabled="busy || !form.accountId">Save</button>
        <button type="button" class="button-plain" @click="cancel">Cancel</button>
      </div>
    </form>
    <p v-if="!rules.length && !form" class="hint mt-4">There are no rules yet. Start with one for income and one for costs without any condition, and add the exceptions after that.</p>
    <div v-if="rules.length" class="card mt-4 overflow-x-auto p-0!">
      <table class="table">
        <thead><tr><th>Account for</th><th>Document</th><th>Group</th><th>Category</th><th>Dimension value</th><th>Priority</th><th>Account</th><th v-if="mayChange"><span class="sr-only">Actions</span></th></tr></thead>
        <tbody>
          <tr v-for="r in rules" :key="r.id">
            <td>{{ role(r.role)?.name }}</td><td>{{ documentName(r.document) }}</td><td>{{ groupName(r.groupId) }}</td><td>{{ categoryName(r.categoryId) }}</td>
            <td>{{ valueName(r.valueId) }}</td><td>{{ r.priority }}</td><td class="font-medium">{{ accountName(r.accountId) }}</td>
            <td v-if="mayChange"><RowActions :name="`rule to ${accountName(r.accountId)}`" :busy="busy" @change="edit(r)" @remove="change('DELETE', r.id, 'Account rule removed')" /></td>
          </tr>
        </tbody>
      </table>
    </div>

    <ItemCategories :setup="items" :may-change="session.can('posting.manage')" @changed="run(load)" />

    <section v-if="test && documents.length" class="mt-8" aria-labelledby="try">
      <h2 id="try" class="section-title">Try the rules</h2>
      <p class="hint">Shows what a document would post, and which rules chose it. Nothing is saved or posted.</p>
      <form class="card mt-4 space-y-4" @submit.prevent="tryRules(test)">
        <div class="grid gap-4 sm:grid-cols-3">
          <label class="label">
            Document
            <select v-model="test.document" class="input" name="try-document"><option v-for="d in documents" :key="d.code" :value="d.code">{{ d.name }}</option></select>
          </label>
          <label class="label">Date <input v-model="test.date" type="date" class="input" name="try-date" required /></label>
          <div>
            <label for="try-party" class="label">{{ partyName }}</label>
            <datalist id="parties"><option v-for="p in parties" :key="p.id" :value="`${p.code} ${p.name}`" /></datalist>
            <AccountInput id="try-party" :key="party" v-model="test.partyId" class="mt-1.5!" :accounts="parties" list="parties" placeholder="Part of the code or name" />
          </div>
        </div>
        <div v-for="(l, i) in test.lines" :key="i" class="flex flex-wrap items-end gap-3">
          <label class="label min-w-40 grow">
            Category
            <select v-model="l.categoryId" class="input" :name="`try-category-${i}`">
              <option :value="null">None</option>
              <option v-for="c in items.categories" :key="c.id" :value="c.id">{{ c.name }}</option>
            </select>
          </label>
          <label v-for="d in dimensions" :key="d.id" class="label min-w-40 grow">
            {{ d.name }}
            <select v-model="l.values[d.id]" class="input" :name="`try-${d.code}-${i}`">
              <option :value="undefined">None</option>
              <option v-for="{ row: v, depth } in inOrder(d.values)" :key="v.id" :value="v.id" :disabled="v.group || !v.active">{{ indent(depth) }}{{ v.name }}</option>
            </select>
          </label>
          <label class="label w-36">Amount <input v-model="l.amount" class="input text-right" :name="`try-amount-${i}`" inputmode="decimal" autocomplete="off" required /></label>
          <button v-if="test.lines.length > 1" type="button" class="button-icon" :aria-label="`Remove line ${i + 1}`" @click="test.lines.splice(i, 1)"><X class="size-4" aria-hidden="true" /></button>
        </div>
        <button type="button" class="button-plain button-small" @click="test.lines.push(newLine())"><Plus class="size-4" aria-hidden="true" />Add line</button>
        <label class="flex items-center gap-3"><input v-model="test.included" type="checkbox" class="check" name="included" /> The amounts include tax</label>
        <button class="button" :disabled="trying.busy.value || !test.partyId">Show what it posts</button>
      </form>
      <ErrorNote :text="trying.error.value" />
      <div v-if="result" class="card mt-4 overflow-x-auto p-0!">
        <table class="table">
          <thead><tr><th>Account</th><th class="text-right!">Debit</th><th class="text-right!">Credit</th><th>Why</th></tr></thead>
          <tbody>
            <tr v-for="(l, i) in result" :key="i">
              <td>{{ l.accountName }}<span v-if="l.party" class="block text-xs text-muted-foreground">{{ l.party }}</span></td>
              <td class="text-right whitespace-nowrap">{{ l.amount.startsWith('-') ? '' : shown(l.amount) }}</td>
              <td class="text-right whitespace-nowrap">{{ l.amount.startsWith('-') ? shown(l.amount.slice(1)) : '' }}</td>
              <td>{{ l.why }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>
  </template>
</template>
