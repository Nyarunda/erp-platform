<script setup lang="ts">
import { Plus, X } from '@lucide/vue'
import { computed, ref, watch } from 'vue'
import { call, type Account, type ItemSetup, type TaxCode, type TaxRate, type TaxRule, type TaxSetup } from '../api'
import ErrorNote from '../components/ErrorNote.vue'
import RowActions from '../components/RowActions.vue'
import TaxGroups from '../components/TaxGroups.vue'
import { dayName, today } from '../journals'
import { priorityHint, roundings, strongestFirst, taxKinds, taxRateText, taxSides } from '../tax'
import { useSession } from '../stores/session'
import { useAction } from '../useAction'
import { useCompany } from '../useCompany'

const { companies, companyId, may } = useCompany('accounts.view')
const { busy, error, run } = useAction()
const session = useSession()
const accounts = ref<Account[]>([])
const setup = ref<TaxSetup>()
const items = ref<ItemSetup>({ taxGroups: [], categories: [] })
const rounding = ref('line')
const code = ref<TaxCode>()
const rule = ref<TaxRule>()
const mayChange = computed(() => may('posting.manage'))

const load = async () => {
  const from = `companies/${companyId.value}`
  const [a, s, i] = await Promise.all([call<Account[]>('GET', `${from}/accounts`), call<TaxSetup>('GET', `${from}/tax`), call<ItemSetup>('GET', 'item-setup')])
  accounts.value = a
  setup.value = s
  rounding.value = s.rounding
  items.value = i
}
watch(
  companyId,
  () => {
    code.value = rule.value = setup.value = undefined
    if (companyId.value !== undefined) void run(load)
  },
  { immediate: true },
)

const accountName = (id: number | null) => accounts.value.filter((a) => a.id === id).map((a) => `${a.code} ${a.name}`)[0]
const taxAccounts = computed(() => accounts.value.filter((a) => a.type === 'tax' && !a.group && a.active))
const groupName = (id: number | null) => items.value.taxGroups.find((g) => g.id === id)?.name
const groupsOf = (kind: string) => items.value.taxGroups.filter((g) => g.kind === kind)
const codeName = (id: number | null) => (id === null ? 'No tax' : (setup.value?.codes.find((c) => c.id === id)?.code ?? ''))
const rules = computed(() => strongestFirst(setup.value?.rules ?? [], (r) => [r.partyGroupId, r.itemGroupId]))
const ruleText = (r: TaxRule) => `${taxSides[r.side]} for ${[groupName(r.partyGroupId), groupName(r.itemGroupId)].filter(Boolean).join(' and ') || 'everything'}`
const rateLine = (r: TaxRate) => `${taxRateText(r.rate)} from ${dayName(r.from)}${r.recoverable === '100' ? '' : `, ${r.recoverable}% of it comes back`}`

const newRate = (): TaxRate => ({ from: today(), rate: '', recoverable: '100' })
function editCode(c?: TaxCode) {
  error.value = ''
  rule.value = undefined
  code.value = c
    ? { ...c, rates: c.rates.map((r) => ({ ...r })) }
    : { id: 0, code: '', name: '', kind: 'taxed', outputAccountId: null, inputAccountId: null, active: true, rates: [newRate()] }
}
function setKind(c: TaxCode) {
  if (c.kind === 'exempt') Object.assign(c, { rates: [], outputAccountId: null, inputAccountId: null })
  else if (!c.rates.length) c.rates = [newRate()]
}
function editRule(r?: TaxRule) {
  error.value = ''
  code.value = undefined
  rule.value = r ? { ...r } : { id: 0, side: 'sales', partyGroupId: null, itemGroupId: null, priority: 0, taxCodeId: setup.value!.codes.find((c) => c.active)?.id ?? null }
}
function cancel() {
  error.value = ''
  code.value = rule.value = undefined
}
const change = (method: string, what: string, id: number, done: string, body?: unknown) =>
  run(async () => {
    await call(method, `companies/${companyId.value}/${what}${id ? `/${id}` : ''}`, body)
    code.value = rule.value = undefined
    await load()
  }, done)
const save = (what: string, one: TaxCode | TaxRule, done: string) => change(one.id ? 'PUT' : 'POST', what, one.id, done, one)
</script>

<template>
  <RouterLink class="link" :to="{ path: '/finance-setup', query: { company: companyId } }">Finance setup</RouterLink>
  <h1 class="page-title mt-3">Tax</h1>
  <p class="hint max-w-2xl">Tax codes with their rates, and the rules that say which one counts. A change counts for new documents only. What is posted stays as it is.</p>
  <label v-if="companies.length" class="label mt-4 max-w-sm">
    Company
    <select v-model="companyId" class="input" name="company" :disabled="busy"><option v-for="c in companies" :key="c.id" :value="c.id">{{ c.name }}</option></select>
  </label>
  <p v-else class="hint mt-6">Each company has its own tax codes, and there are no companies yet.</p>
  <ErrorNote v-if="!rule" :text="error" />

  <template v-if="setup">
    <div class="mt-6 flex flex-wrap items-center justify-between gap-3">
      <div>
        <h2 class="section-title">Tax codes</h2>
        <p class="hint">Make one for each way in which something is taxed. When a rate changes by law, add the new rate with its first day.</p>
      </div>
      <button v-if="mayChange && !code" type="button" class="button" @click="editCode()"><Plus class="size-4" aria-hidden="true" />Add tax code</button>
    </div>
    <form v-if="code" class="card my-4 space-y-4" @submit.prevent="save('tax-codes', code, `${code.name} saved`)">
      <h3 class="section-title">{{ code.id ? 'Change tax code' : 'New tax code' }}</h3>
      <div class="grid gap-4 sm:grid-cols-[1fr_2fr_1fr]">
        <label class="label">Code <input v-model="code.code" class="input uppercase" name="code" maxlength="20" placeholder="Such as VAT16" required /></label>
        <label class="label">Name <input v-model="code.name" class="input" name="name" maxlength="100" required /></label>
        <label class="label">
          Kind
          <select v-model="code.kind" class="input" name="kind" @change="setKind(code)"><option v-for="(k, name) in taxKinds" :key="name" :value="name">{{ k.name }}</option></select>
        </label>
      </div>
      <p class="hint">{{ taxKinds[code.kind]?.hint }}.</p>
      <template v-if="code.kind !== 'exempt'">
        <p v-if="!taxAccounts.length">First add accounts of the type <strong>Tax</strong> on the <RouterLink class="link" :to="{ path: '/accounts', query: { company: companyId } }">Accounts</RouterLink> page.</p>
        <div v-else class="grid gap-4 sm:grid-cols-2">
          <label class="label">
            Account for tax on sales
            <select v-model="code.outputAccountId" class="input" name="output" :required="code.kind === 'reverse'">
              <option :value="null">Not used for sales</option>
              <option v-for="a in taxAccounts" :key="a.id" :value="a.id">{{ a.code }} {{ a.name }}</option>
            </select>
          </label>
          <label class="label">
            Account for tax on purchases
            <select v-model="code.inputAccountId" class="input" name="input" :required="code.kind === 'reverse'">
              <option :value="null">Not used for purchases</option>
              <option v-for="a in taxAccounts" :key="a.id" :value="a.id">{{ a.code }} {{ a.name }}</option>
            </select>
          </label>
        </div>
        <fieldset>
          <legend class="font-medium">Rates</legend>
          <p class="hint">A rate counts from its first day until the next one starts. One that is already used stays as it is.</p>
          <div v-for="(r, i) in code.rates" :key="i" class="mt-3 flex flex-wrap items-end gap-3">
            <label class="label">From <input v-model="r.from" type="date" class="input" :name="`from-${i}`" required /></label>
            <label class="label w-28">Rate, % <input v-model="r.rate" class="input" :name="`rate-${i}`" inputmode="decimal" autocomplete="off" pattern="\d{1,3}(\.\d{1,4})?" title="A number such as 16 or 7.5" required /></label>
            <label v-if="code.inputAccountId" class="label w-44">Comes back, % <input v-model="r.recoverable" class="input" :name="`recoverable-${i}`" inputmode="decimal" autocomplete="off" pattern="\d{1,3}(\.\d{1,4})?" title="A number such as 100 or 50" required /></label>
            <button v-if="code.rates.length > 1" type="button" class="button-icon" :aria-label="`Remove rate ${i + 1}`" @click="code.rates.splice(i, 1)"><X class="size-4" aria-hidden="true" /></button>
          </div>
          <p v-if="code.inputAccountId" class="hint mt-2"><strong>Comes back</strong> is how much of the tax on purchases you can take back. The rest becomes part of the cost.</p>
          <button type="button" class="button-plain button-small mt-3" @click="code.rates.push(newRate())"><Plus class="size-4" aria-hidden="true" />Add rate</button>
        </fieldset>
      </template>
      <label v-if="code.id" class="flex items-center gap-3"><input v-model="code.active" type="checkbox" class="check" name="active" /> Can be used on new documents</label>
      <div class="flex gap-3">
        <button class="button" :disabled="busy">Save</button>
        <button type="button" class="button-plain" @click="cancel">Cancel</button>
      </div>
    </form>
    <p v-if="!setup.codes.length && !code" class="hint mt-4">There are no tax codes yet, so nothing is taxed.</p>
    <div v-if="setup.codes.length" class="card mt-4 overflow-x-auto p-0!">
      <table class="table">
        <thead><tr><th>Tax code</th><th>Kind</th><th>Rates</th><th>Accounts</th><th v-if="mayChange"><span class="sr-only">Actions</span></th></tr></thead>
        <tbody>
          <tr v-for="c in setup.codes" :key="c.id">
            <td><span class="font-mono text-xs text-muted-foreground">{{ c.code }}</span> {{ c.name }} <span v-if="!c.active" class="badge ml-1.5">Switched off</span></td>
            <td>{{ taxKinds[c.kind]?.name }}</td>
            <td><span v-for="r in c.rates.toReversed()" :key="r.from" class="block">{{ rateLine(r) }}</span></td>
            <td>
              <span v-if="c.outputAccountId" class="block">Sales: {{ accountName(c.outputAccountId) }}</span>
              <span v-if="c.inputAccountId" class="block">Purchases: {{ accountName(c.inputAccountId) }}</span>
            </td>
            <td v-if="mayChange"><RowActions :name="c.name" :busy="busy" @change="editCode(c)" @remove="change('DELETE', 'tax-codes', c.id, `${c.name} removed`)" /></td>
          </tr>
        </tbody>
      </table>
    </div>

    <div class="mt-8 flex flex-wrap items-center justify-between gap-3">
      <div>
        <h2 class="section-title">Tax rules</h2>
        <p class="hint">Which code an invoice line gets. The first rule in the list that fits is the one that counts.</p>
      </div>
      <button v-if="mayChange && !rule" type="button" class="button" @click="editRule()"><Plus class="size-4" aria-hidden="true" />Add tax rule</button>
    </div>
    <form v-if="rule" class="card my-4 space-y-4" @submit.prevent="save('tax-rules', rule, 'Tax rule saved')">
      <h3 class="section-title">{{ rule.id ? 'Change tax rule' : 'New tax rule' }}</h3>
      <ErrorNote :text="error" />
      <div class="grid gap-4 sm:grid-cols-3">
        <label class="label">
          For tax
          <select v-model="rule.side" class="input" name="side"><option v-for="(name, side) in taxSides" :key="side" :value="side">{{ name }}</option></select>
        </label>
        <label class="label">
          Customers or suppliers
          <select v-model="rule.partyGroupId" class="input" name="party-group">
            <option :value="null">All</option>
            <option v-for="g in groupsOf('party')" :key="g.id" :value="g.id">{{ g.name }}</option>
          </select>
        </label>
        <label class="label">
          Goods and services
          <select v-model="rule.itemGroupId" class="input" name="item-group">
            <option :value="null">All</option>
            <option v-for="g in groupsOf('item')" :key="g.id" :value="g.id">{{ g.name }}</option>
          </select>
        </label>
        <label class="label">
          Tax code
          <select v-model="rule.taxCodeId" class="input" name="tax-code">
            <option :value="null">No tax</option>
            <option v-for="c in setup.codes.filter((one) => one.active || one.id === rule?.taxCodeId)" :key="c.id" :value="c.id">{{ c.code }} {{ c.name }}</option>
          </select>
        </label>
        <label class="label sm:col-span-2">
          Priority <input v-model.number="rule.priority" type="number" min="0" max="99" class="input max-w-28" name="priority" required />
          <span class="hint block font-normal">{{ priorityHint }}</span>
        </label>
      </div>
      <div class="flex gap-3">
        <button class="button" :disabled="busy">Save</button>
        <button type="button" class="button-plain" @click="cancel">Cancel</button>
      </div>
    </form>
    <p v-if="!rules.length && !rule" class="hint mt-4">There are no tax rules yet, so invoices are without tax. A journal line can still name a tax code.</p>
    <div v-if="rules.length" class="card mt-4 overflow-x-auto p-0!">
      <table class="table">
        <thead><tr><th>For tax</th><th>Customers or suppliers</th><th>Goods and services</th><th>Priority</th><th>Tax code</th><th v-if="mayChange"><span class="sr-only">Actions</span></th></tr></thead>
        <tbody>
          <tr v-for="r in rules" :key="r.id">
            <td>{{ taxSides[r.side] }}</td><td>{{ groupName(r.partyGroupId) ?? 'All' }}</td><td>{{ groupName(r.itemGroupId) ?? 'All' }}</td><td>{{ r.priority }}</td>
            <td class="font-medium">{{ codeName(r.taxCodeId) }}</td>
            <td v-if="mayChange"><RowActions :name="`tax rule ${ruleText(r)}`" :busy="busy" @change="editRule(r)" @remove="change('DELETE', 'tax-rules', r.id, 'Tax rule removed')" /></td>
          </tr>
        </tbody>
      </table>
    </div>

    <TaxGroups :groups="items.taxGroups" :may-change="session.can('posting.manage')" @changed="run(load)" />

    <form class="card mt-8 space-y-4" @submit.prevent="change('PUT', 'tax', 0, 'Rounding saved', { rounding })">
      <h2 class="section-title">Rounding</h2>
      <label class="label max-w-sm">
        Round tax to the cent
        <select v-model="rounding" class="input" name="rounding" :disabled="!mayChange"><option v-for="(name, value) in roundings" :key="value" :value="value">{{ name }}</option></select>
        <span class="hint block font-normal">Ask your accountant or tax office which one fits. The two can differ by a few cents</span>
      </label>
      <button v-if="mayChange" class="button" :disabled="busy">Save rounding</button>
    </form>
  </template>
</template>
