<script setup lang="ts">
import { Plus } from '@lucide/vue'
import { computed, ref, watch } from 'vue'
import { call, type Account, type Dimension, type DimensionRule, type PostingRules } from '../api'
import ErrorNote from '../components/ErrorNote.vue'
import RowActions from '../components/RowActions.vue'
import { plain, ruleWords, shown } from '../journals'
import { indent, inOrder } from '../tree'
import { useAction } from '../useAction'
import { useCompany } from '../useCompany'

const { companies, companyId, company, may } = useCompany('accounts.view')
const { busy, error, run } = useAction()
const accounts = ref<Account[]>([])
const dimensions = ref<Dimension[]>([])
const rules = ref<DimensionRule[]>()
const settings = ref({ dimensionId: null as number | null, clearingAccountId: null as number | null, limit: '' })
const saved = ref(false)
const form = ref<DimensionRule>()
const mayChange = computed(() => may('posting.manage'))

const clearingAccounts = computed(() =>
  accounts.value.filter((a) => !a.group && !a.control && a.active && (!a.currency || a.currency === company.value?.currency)))
const needsValue = (rule: string) => rule === 'default' || rule === 'within'
const valuesFor = (r: DimensionRule) => inOrder(dimensions.value.find((d) => d.id === r.dimensionId)?.values ?? [])
const accountName = (id: number | null) => {
  const found = accounts.value.find((a) => a.id === id)
  return found ? `${found.code} ${found.name}` : 'All accounts'
}
const dimensionName = (id: number) => dimensions.value.find((d) => d.id === id)?.name ?? ''
const valueName = (r: DimensionRule) => dimensions.value.flatMap((d) => d.values).find((v) => v.id === r.valueId)?.name ?? ''

const load = async () => {
  const from = `companies/${companyId.value}`
  const [a, d, r] = await Promise.all([
    call<Account[]>('GET', `${from}/accounts`), call<Dimension[]>('GET', 'dimensions'), call<PostingRules>('GET', `${from}/posting-rules`),
  ])
  accounts.value = a
  dimensions.value = d.filter((one) => one.companyIds.includes(companyId.value!))
  rules.value = r.rules
  settings.value = {
    dimensionId: r.balancing?.dimensionId ?? null,
    clearingAccountId: r.balancing?.clearingAccountId ?? null,
    limit: r.journalLimit === null ? '' : shown(r.journalLimit),
  }
}
watch(
  companyId,
  () => {
    form.value = undefined
    rules.value = undefined
    saved.value = false
    if (companyId.value !== undefined) void run(load)
  },
  { immediate: true },
)

const saveSettings = async () => {
  saved.value = false
  const { dimensionId, clearingAccountId, limit } = settings.value
  saved.value = await run(async () => {
    await call('PUT', `companies/${companyId.value}/posting-rules`, {
      balancing: dimensionId ? { dimensionId, clearingAccountId } : null,
      journalLimit: limit.trim() ? plain(limit) : null,
    })
    await load()
  })
}

function edit(rule?: DimensionRule) {
  error.value = ''
  form.value = rule ? { ...rule } : { id: 0, accountId: null, dimensionId: dimensions.value[0]!.id, rule: 'required', valueId: null }
}

const change = (method: string, id: number, body?: DimensionRule) =>
  run(async () => {
    await call(method, `companies/${companyId.value}/dimension-rules${id ? `/${id}` : ''}`, body)
    form.value = undefined
    await load()
  })
const save = (r: DimensionRule) => change(r.id ? 'PUT' : 'POST', r.id, { ...r, valueId: needsValue(r.rule) ? r.valueId : null })
</script>

<template>
  <h1 class="page-title">Posting rules</h1>
  <p class="hint">What every posting of a company must follow. A change counts from the next posting.</p>
  <label v-if="companies.length" class="label mt-4 max-w-sm">
    Company
    <select v-model="companyId" class="input" name="company" :disabled="busy">
      <option v-for="c in companies" :key="c.id" :value="c.id">{{ c.name }}</option>
    </select>
  </label>
  <p v-else class="hint mt-6">Each company has its own rules, and there are no companies yet.</p>
  <ErrorNote :text="error" />

  <template v-if="rules">
    <form class="card mt-6" @submit.prevent="saveSettings">
      <fieldset class="space-y-4" :disabled="!mayChange">
        <legend class="section-title float-left mb-4 w-full">All postings</legend>
        <div class="clear-both grid gap-4 sm:grid-cols-2">
          <label class="label">
            Balancing dimension
            <select v-model="settings.dimensionId" class="input" name="balancing">
              <option :value="null">None</option>
              <option v-for="d in dimensions" :key="d.id" :value="d.id">{{ d.name }}</option>
            </select>
            <span class="hint block font-normal">Every value of it, such as every branch, then balances by itself, and every line needs one</span>
          </label>
          <label v-if="settings.dimensionId" class="label">
            Clearing account
            <select v-model="settings.clearingAccountId" class="input" name="clearing" required>
              <option v-for="a in clearingAccounts" :key="a.id" :value="a.id">{{ a.code }} {{ a.name }}</option>
            </select>
            <span class="hint block font-normal">Takes the lines that are added when a posting crosses from one to another</span>
          </label>
        </div>
        <label class="label max-w-sm">
          Largest journal<template v-if="company">, in {{ company.currency }}</template>
          <input v-model="settings.limit" class="input" name="limit" inputmode="decimal" autocomplete="off" />
          <span class="hint block font-normal">Stops typing mistakes, such as a nil too many. Leave it empty for no limit</span>
        </label>
        <div v-if="mayChange" class="flex items-center gap-3">
          <button class="button" :disabled="busy">Save</button>
          <span role="status" class="text-muted-foreground">{{ saved ? 'Saved' : '' }}</span>
        </div>
      </fieldset>
    </form>

    <div class="mt-8 flex flex-wrap items-center justify-between gap-3">
      <div>
        <h2 class="section-title">Dimension rules</h2>
        <p class="hint">The nearest rule counts: that of the account itself, then of the group above it, then of all accounts.</p>
      </div>
      <button v-if="mayChange && dimensions.length && !form" type="button" class="button" @click="edit()"><Plus class="size-4" aria-hidden="true" />Add rule</button>
    </div>
    <form v-if="form" class="card my-4 space-y-4" @submit.prevent="save(form)">
      <h3 class="section-title">{{ form.id ? 'Change rule' : 'New rule' }}</h3>
      <div class="grid gap-4 sm:grid-cols-2">
        <label class="label">
          Account or group
          <select v-model="form.accountId" class="input" name="account">
            <option :value="null">All accounts</option>
            <option v-for="{ row: a, depth } in inOrder(accounts)" :key="a.id" :value="a.id">{{ indent(depth) }}{{ a.code }} {{ a.name }}</option>
          </select>
        </label>
        <label class="label">
          Dimension
          <select v-model="form.dimensionId" class="input" name="dimension" @change="form.valueId = null">
            <option v-for="d in dimensions" :key="d.id" :value="d.id">{{ d.name }}</option>
          </select>
        </label>
        <label class="label">
          Rule
          <select v-model="form.rule" class="input" name="rule" @change="form.valueId = null">
            <option v-for="(r, name) in ruleWords" :key="name" :value="name">{{ r.name }}</option>
          </select>
          <span class="hint block font-normal">{{ ruleWords[form.rule]?.hint }}</span>
        </label>
        <label v-if="needsValue(form.rule)" class="label">
          Value
          <select v-model="form.valueId" class="input" name="value" required>
            <option v-for="{ row: v, depth } in valuesFor(form)" :key="v.id" :value="v.id" :disabled="form.rule === 'default' && v.group">{{ indent(depth) }}{{ v.code }} {{ v.name }}</option>
          </select>
        </label>
      </div>
      <div class="flex gap-3">
        <button class="button" :disabled="busy">Save</button>
        <button type="button" class="button-plain" @click="form = undefined">Cancel</button>
      </div>
    </form>
    <p v-if="!dimensions.length" class="hint mt-4">This company uses no dimensions yet.</p>
    <p v-else-if="!rules.length && !form" class="hint mt-4">There are no rules yet, so dimensions are optional.</p>
    <div v-if="rules.length" class="card mt-4 overflow-x-auto p-0!">
      <table class="table">
        <thead>
          <tr><th>Account or group</th><th>Dimension</th><th>Rule</th><th v-if="mayChange"><span class="sr-only">Actions</span></th></tr>
        </thead>
        <tbody>
          <tr v-for="r in rules" :key="r.id">
            <td>{{ accountName(r.accountId) }}</td>
            <td>{{ dimensionName(r.dimensionId) }}</td>
            <td>{{ ruleWords[r.rule]?.name ?? r.rule }} <span class="font-medium">{{ valueName(r) }}</span></td>
            <td v-if="mayChange"><RowActions :name="`rule for ${dimensionName(r.dimensionId)} on ${accountName(r.accountId)}`" :busy="busy" @change="edit(r)" @remove="change('DELETE', r.id)" /></td>
          </tr>
        </tbody>
      </table>
    </div>
  </template>
</template>
