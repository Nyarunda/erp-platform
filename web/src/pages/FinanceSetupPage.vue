<script setup lang="ts">
import { Plus } from '@lucide/vue'
import { computed, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { call, type Account, type Dimension, type DimensionRule, type JournalTemplate, type PostingRules } from '../api'
import ErrorNote from '../components/ErrorNote.vue'
import PostingGroups from '../components/PostingGroups.vue'
import RowActions from '../components/RowActions.vue'
import { plain, ruleWords, shown } from '../journals'
import { useSession } from '../stores/session'
import { indent, inOrder } from '../tree'
import { useAction } from '../useAction'
import { useCompany } from '../useCompany'

const { companies, companyId, company, may } = useCompany('accounts.view')
const { busy, error, run } = useAction()
const accounts = ref<Account[]>([])
const dimensions = ref<Dimension[]>([])
const rules = ref<DimensionRule[]>()
const settings = ref({ dimensionId: null as number | null, clearingAccountId: null as number | null, limit: '', refuseLater: false, timeZone: '' })
const ownZone = Intl.DateTimeFormat().resolvedOptions().timeZone
const zones = computed(() => [...new Set([...Intl.supportedValuesOf('timeZone'), ownZone, settings.value.timeZone])].filter(Boolean).sort())
const stored = ref<PostingRules>()
const templates = ref<JournalTemplate[]>([])
const reason = ref('')
/** A company with postings must say why it changes how they balance. */
const needsReason = computed(() => !!stored.value?.posted
  && (settings.value.dimensionId !== (stored.value.balancing?.dimensionId ?? null)
    || (!!settings.value.dimensionId && settings.value.clearingAccountId !== (stored.value.balancing?.clearingAccountId ?? null))))
const form = ref<DimensionRule>()
const router = useRouter()
const session = useSession()
/** Setup that has its own page. Add a line here with each new one. */
const otherPages = [
  { path: '/accounts', name: 'Accounts', hint: 'The chart of accounts of the company', permission: 'accounts.view' },
  { path: '/categories', name: 'Categories', hint: 'How accounts are grouped in reports', permission: 'accounts.view' },
  { path: '/dimensions', name: 'Dimensions', hint: 'What you compare results by, such as branch', permission: 'accounts.view' },
  { path: '/periods', name: 'Periods', hint: 'Fiscal years, and which months are open', permission: 'periods.view' },
  { path: '/tax', name: 'Tax', hint: 'Tax codes with their rates, and which one counts', permission: 'accounts.view' },
  { path: '/account-rules', name: 'Account rules', hint: 'Which account an invoice line posts to', permission: 'accounts.view' },
  { path: '/statement-setup', name: 'Statement setup', hint: 'The rows and columns of each statement, for all companies', permission: 'reports.manage' },
  { path: '/approval-setup', name: 'Approval setup', hint: 'Who approves what, for all companies', permission: 'approvals.manage' },
].filter((p) => session.canIn(p.permission))
const mayChange = computed(() => may('posting.manage'))

const clearingAccounts = computed(() =>
  accounts.value.filter((a) => !a.group && !a.control && !a.keptFor && a.active && (!a.currency || a.currency === company.value?.currency)))
const needsValue = (rule: string) => rule === 'default' || rule === 'within'
const valuesFor = (r: DimensionRule) => inOrder(dimensions.value.find((d) => d.id === r.dimensionId)?.values ?? [])
const accountName = (id: number | null) => {
  const found = accounts.value.find((a) => a.id === id)
  return found ? `${found.code} ${found.name}` : 'All accounts'
}
const dimensionName = (id: number) => dimensions.value.find((d) => d.id === id)?.name ?? ''
const documentName = (code: string | null) => (code === null ? 'All documents' : (stored.value?.documents.find((d) => d.code === code)?.name ?? code))
const valueName = (r: DimensionRule) => dimensions.value.flatMap((d) => d.values).find((v) => v.id === r.valueId)?.name ?? ''

const load = async () => {
  const from = `companies/${companyId.value}`
  const [a, d, r, t] = await Promise.all([
    call<Account[]>('GET', `${from}/accounts`), call<Dimension[]>('GET', 'dimensions'), call<PostingRules>('GET', `${from}/posting-rules`),
    call<JournalTemplate[]>('GET', `${from}/journal-templates`),
  ])
  accounts.value = a
  dimensions.value = d.filter((one) => one.companyIds.includes(companyId.value!))
  rules.value = r.rules
  stored.value = r
  templates.value = t
  reason.value = ''
  settings.value = {
    dimensionId: r.balancing?.dimensionId ?? null,
    clearingAccountId: r.balancing?.clearingAccountId ?? null,
    limit: r.journalLimit === null ? '' : shown(r.journalLimit),
    refuseLater: r.todayIn !== null,
    timeZone: r.todayIn ?? ownZone,
  }
}
watch(
  companyId,
  () => {
    form.value = undefined
    rules.value = undefined
    if (companyId.value !== undefined) void run(load)
  },
  { immediate: true },
)

const saveSettings = () => {
  const { dimensionId, clearingAccountId, limit, refuseLater, timeZone } = settings.value
  return run(async () => {
    await call('PUT', `companies/${companyId.value}/posting-rules`, {
      balancing: dimensionId ? { dimensionId, clearingAccountId } : null,
      journalLimit: limit.trim() ? plain(limit) : null,
      todayIn: refuseLater ? timeZone : null,
      reason: reason.value,
    })
    await load()
  }, 'Settings saved')
}

function edit(rule?: DimensionRule) {
  error.value = ''
  form.value = rule ? { ...rule } : { id: 0, accountId: null, dimensionId: dimensions.value[0]!.id, document: null, rule: 'required', valueId: null }
}

const change = (method: string, id: number, body?: DimensionRule) =>
  run(async () => {
    await call(method, `companies/${companyId.value}/dimension-rules${id ? `/${id}` : ''}`, body)
    form.value = undefined
    await load()
  }, method === 'DELETE' ? 'Rule removed' : 'Rule saved')
/** The journal page is also where a template is changed. */
function changeTemplate(t: JournalTemplate) {
  if (may('journals.post')) void router.push({ path: '/journals/new', query: { company: companyId.value, template: t.id } })
  else error.value = 'To change a template, you also need the permission Post journals.'
}
const removeTemplate = (t: JournalTemplate) =>
  run(async () => {
    await call('DELETE', `companies/${companyId.value}/journal-templates/${t.id}`)
    await load()
  }, `Template ${t.name} removed`)
const save = (r: DimensionRule) => change(r.id ? 'PUT' : 'POST', r.id, { ...r, valueId: needsValue(r.rule) ? r.valueId : null })
</script>

<template>
  <h1 class="page-title">Finance setup</h1>
  <p class="hint">What every posting of a company must follow. A change counts from the next posting, and is recorded.</p>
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
        <label v-if="needsReason" class="label">
          Reason for changing how postings balance
          <input v-model="reason" class="input" name="reason" maxlength="500" required />
          <span class="hint block font-normal">Earlier postings keep their lines, so a balance sheet for the new choice is complete only from now on</span>
        </label>
        <label class="label max-w-sm">
          Largest journal<template v-if="company">, in {{ company.currency }}</template>
          <input v-model="settings.limit" class="input" name="limit" inputmode="decimal" autocomplete="off" />
          <span class="hint block font-normal">Stops typing mistakes, such as a nil too many. Leave it empty for no limit</span>
        </label>
        <div class="grid gap-4 sm:grid-cols-2">
          <label class="flex items-start gap-2.5">
            <input v-model="settings.refuseLater" type="checkbox" class="mt-0.5 size-4" name="refuse-later" />
            <span><span class="font-medium">Refuse dates after today</span><span class="hint block">Stops a wrong month or year. It counts for every posting, also for reversals</span></span>
          </label>
          <label v-if="settings.refuseLater" class="label">
            Time zone
            <select v-model="settings.timeZone" class="input" name="time-zone"><option v-for="z in zones" :key="z" :value="z">{{ z.replaceAll('_', ' ') }}</option></select>
            <span class="hint block font-normal">Says when a new day starts for this company</span>
          </label>
        </div>
        <div v-if="mayChange" class="flex items-center gap-3">
          <button class="button" :disabled="busy">Save</button>
        </div>
      </fieldset>
    </form>

    <PostingGroups v-if="companyId !== undefined" :key="companyId" :company-id="companyId" :accounts="accounts" :may-change="mayChange" />

    <div class="mt-8 flex flex-wrap items-center justify-between gap-3">
      <div>
        <h2 class="section-title">Dimension rules</h2>
        <p class="hint">The nearest rule counts: that of the account itself, then of the group above it, then of all accounts. In each of these places, a rule for one kind of document comes before a rule for all.</p>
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
          Document
          <select v-model="form.document" class="input" name="document">
            <option :value="null">All documents</option>
            <option v-for="d in stored?.documents" :key="d.code" :value="d.code">{{ d.name }}</option>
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
          <tr><th>Account or group</th><th>Dimension</th><th>Document</th><th>Rule</th><th v-if="mayChange"><span class="sr-only">Actions</span></th></tr>
        </thead>
        <tbody>
          <tr v-for="r in rules" :key="r.id">
            <td>{{ accountName(r.accountId) }}</td>
            <td>{{ dimensionName(r.dimensionId) }}</td>
            <td>{{ documentName(r.document) }}</td>
            <td>{{ ruleWords[r.rule]?.name ?? r.rule }} <span class="font-medium">{{ valueName(r) }}</span></td>
            <td v-if="mayChange"><RowActions :name="`rule for ${dimensionName(r.dimensionId)} on ${accountName(r.accountId)}`" :busy="busy" @change="edit(r)" @remove="change('DELETE', r.id)" /></td>
          </tr>
        </tbody>
      </table>
    </div>

    <div class="mt-8 flex flex-wrap items-center justify-between gap-3">
      <div>
        <h2 class="section-title">Journal templates</h2>
        <p class="hint">Journals to start from. To make one, open <strong>New journal</strong>, fill it in and press <strong>Save as template</strong>.</p>
      </div>
      <RouterLink v-if="mayChange && may('journals.post')" class="button-plain" :to="{ path: '/journals/new', query: { company: companyId } }">New journal</RouterLink>
    </div>
    <p v-if="!templates.length" class="hint mt-4">There are no templates yet.</p>
    <div v-else class="card mt-4 overflow-x-auto p-0!">
      <table class="table">
        <thead>
          <tr><th>Template</th><th>What for</th><th>Lines</th><th v-if="mayChange"><span class="sr-only">Actions</span></th></tr>
        </thead>
        <tbody>
          <tr v-for="t in templates" :key="t.id">
            <td>{{ t.name }}</td>
            <td>{{ t.description }}</td>
            <td>{{ t.lines.length }}</td>
            <td v-if="mayChange"><RowActions :name="`template ${t.name}`" :busy="busy" @change="changeTemplate(t)" @remove="removeTemplate(t)" /></td>
          </tr>
        </tbody>
      </table>
    </div>

    <h2 class="section-title mt-8">Other finance setup</h2>
    <ul class="mt-3 grid gap-3 sm:grid-cols-2">
      <li v-for="p in otherPages" :key="p.path" class="card">
        <RouterLink class="link" :to="{ path: p.path, query: { company: companyId } }">{{ p.name }}</RouterLink>
        <p class="hint">{{ p.hint }}</p>
      </li>
    </ul>
  </template>
</template>
