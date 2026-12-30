<script setup lang="ts">
import { Check, FileSpreadsheet, Plus, TriangleAlert, X } from '@lucide/vue'
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  call, type Account, type Combination, type Dimension, type Draft, type Entry, type FiscalYear, type Journal, type JournalBatch, type JournalLine,
  type JournalRef, type JournalTemplate, type JournalText, type PostingRules, type SubAccounts, type TaxCode, type TaxSetup, type UsedReference,
} from '../api'
import { approvalStatuses } from '../approvals'
import AccountInput from '../components/AccountInput.vue'
import ErrorNote from '../components/ErrorNote.vue'
import { linesFrom } from '../journalLines'
import { dayName, emptyLine, isEmpty, money, net, newKey, notTogether, plain, ruleFor, sum, today, todayIn, toUnits } from '../journals'
import { monthName } from '../periods'
import { choicesOf, ledgerAccountOf, ledgerType, noSubAccounts } from '../subAccounts'
import { rateOn, taxRateText, taxSides, whyNotTax } from '../tax'
import { indent, inOrder } from '../tree'
import { useToasts } from '../stores/toasts'
import { useAction } from '../useAction'
import { useCompany } from '../useCompany'

const { companyId, company, may } = useCompany('journals.post')
const { busy, error, run } = useAction()
const toasts = useToasts()
const route = useRoute()
const router = useRouter()

/** Each line has its own number, so that the fields stay with their line when another is removed. */
type Line = JournalLine & { row: number }
let rows = 0
const tidied = (text: string) => (toUnits(text) === undefined ? text : money(toUnits(text)!))
const lineOf = (l: JournalLine): Line => ({
  ...l,
  debit: tidied(l.debit),
  credit: tidied(l.credit),
  currencyAmount: tidied(l.currencyAmount),
  type: l.type ?? '', // a draft from before there were types has none
  accountId: (choices.value[l.type ?? ''] ?? []).some((a) => a.id === l.accountId) ? l.accountId : 0, // it may be switched off since
  valueIds: [...l.valueIds],
  tax: l.tax ?? null,
  row: ++rows,
})

const form = ref<Omit<JournalText, 'lines'> & { lines: Line[] }>()
const draft = ref<Pick<Draft, 'id' | 'version' | 'approval'>>()
/** A draft that waits for approval cannot change. */
const locked = computed(() => draft.value?.approval?.status === 'waiting')
/** Whether some journals of this company need approval. */
const approval = ref(false)
/** The message to the approvers, while its form is open. */
const note = ref<string>()
const batches = ref<JournalBatch[]>([])
const batchId = ref<number | null>(null)
const templates = ref<JournalTemplate[]>([])
const templateId = ref<number | null>(null)
/** The form for saving this journal as a template, while it is open. */
const naming = ref<{ id: number; name: string }>()
const accounts = ref<Account[]>([])
const subs = ref<SubAccounts>(noSubAccounts)
const taxCodes = ref<TaxCode[]>([])
const dimensions = ref<Dimension[]>([])
const combinations = ref<Combination[]>([])
const showAll = ref(false)
const years = ref<FiscalYear[]>([])
const rules = ref<PostingRules>({ balancing: null, journalLimit: null, todayIn: null, posted: false, rules: [], documents: [] })
const key = newKey() // one for this page, so that a second press cannot post twice

const types = computed(() => [ledgerType, ...subs.value.types])
/** What a line can use, for each type. */
const choices = computed(() => Object.fromEntries(types.value.map((t) => [t.code, choicesOf(t.code, accounts.value, subs.value)])))

void run(async () => {
  if (companyId.value === undefined) return
  const from = `companies/${companyId.value}`
  const [a, d, c, y, r, b, t, s, u, x] = await Promise.all([
    call<Account[]>('GET', `${from}/accounts`),
    call<Dimension[]>('GET', 'dimensions'),
    call<Combination[]>('GET', 'dimension-combinations'),
    call<FiscalYear[]>('GET', `${from}/years`),
    call<PostingRules>('GET', `${from}/posting-rules`),
    call<JournalBatch[]>('GET', `${from}/journal-batches`),
    call<JournalTemplate[]>('GET', `${from}/journal-templates`),
    call<{ on: boolean }>('GET', `${from}/journal-approval`),
    call<SubAccounts>('GET', `${from}/sub-accounts`),
    call<TaxSetup>('GET', `${from}/tax`),
  ])
  accounts.value = a
  subs.value = u
  taxCodes.value = x.codes
  dimensions.value = d.filter((one) => one.companyIds.includes(companyId.value!))
  combinations.value = c
  years.value = y
  rules.value = r
  batches.value = b
  batchId.value = b.find((one) => one.id === Number(route.query.batch))?.id ?? null
  templates.value = t
  approval.value = s.on
  form.value = await start(from)
})

/** A draft, a copy of a posted journal, or an empty journal. */
async function start(from: string) {
  if (route.query.draft) {
    const found = (await call<Draft[]>('GET', `${from}/journal-drafts`)).find((d) => d.id === Number(route.query.draft))
    if (found) {
      draft.value = { id: found.id, version: found.version, approval: found.approval }
      batchId.value = found.batchId
      return { date: found.date, reference: found.reference, description: found.description, lines: found.lines.map(lineOf) }
    }
    error.value = 'Someone has posted or removed this draft.'
  }
  if (route.query.template) {
    templateId.value = templates.value.find((t) => t.id === Number(route.query.template))?.id ?? null
    const found = fromTemplate()
    if (found) return found
  }
  if (route.query.copy) {
    const old = await call<Journal>('GET', `${from}/journals/${route.query.copy}`)
    const side = (text: string) => (toUnits(text) ? money(toUnits(text)!) : '')
    // Posting took the tax out of the amounts, and does it again for the copy.
    const typed = (e: Entry) => (!e.tax ? e : e.tax.typed.startsWith('-') ? { debit: '', credit: e.tax.typed.slice(1) } : { debit: e.tax.typed, credit: '' })
    const lines = old.entries.filter((e) => !e.automatic && !e.taxOf).map((e) => lineOf({
      type: e.sub?.type ?? '', accountId: e.sub?.id ?? e.accountId, note: e.note, debit: side(typed(e).debit), credit: side(typed(e).credit), valueIds: e.values.map((v) => v.id),
      tax: e.tax && { codeId: e.tax.codeId, side: e.tax.side },
      currencyAmount: e.currency === company.value?.currency ? '' : side(e.currencyAmount.replace('-', '')),
    }))
    return { date: today(), reference: old.reference, description: old.description, lines }
  }
  return { date: today(), reference: '', description: '', lines: [lineOf(emptyLine()), lineOf(emptyLine())] }
}

/** The journal of the chosen template, with a date of today. */
function fromTemplate() {
  const t = templates.value.find((one) => one.id === templateId.value)
  return t && { date: form.value?.date || today(), reference: t.reference, description: t.description, lines: t.lines.map(lineOf) }
}
function useTemplate() {
  form.value = fromTemplate() ?? form.value
}

/** The panel for loading lines from Excel, while it is open. */
const loading = ref<{ problems: string[] }>()
const headings = computed(() => ['Type', 'Account', 'Note', 'Debit', 'Credit', ...dimensions.value.map((d) => d.name)])

/** Only fills in the page. What it loads is saved and checked like typed lines. */
async function load(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  if (!file || !form.value) return
  loading.value = { problems: [] }
  let loaded
  try {
    const { readWorkbook } = await import('../workbook')
    loaded = linesFrom(readWorkbook(new Uint8Array(await file.arrayBuffer())), accounts.value, dimensions.value, rules.value.rules, subs.value)
  } catch {
    loaded = { lines: [], unused: [], problems: ['This file cannot be read. In Excel, press Save As and choose Excel Workbook (.xlsx), up to 5 MB.'] }
  }
  input.value = '' // so that the same file can be chosen again after a correction
  if (loaded.problems.length) {
    loading.value = { problems: loaded.problems }
    return
  }
  form.value.lines = loaded.lines.map((l) => {
    const line = lineOf(l)
    setAccount(line, line.accountId)
    return line
  })
  loading.value = undefined
  toasts.show(`${loaded.lines.length} lines loaded${loaded.unused.length ? `. Not used: ${loaded.unused.join(', ')}` : ''}`)
}

/** An earlier journal with the same reference, to warn about recording something twice. */
const earlier = ref<UsedReference | null>(null)
let asked = 0
async function findReference() {
  const text = form.value?.reference.trim() ?? ''
  const turn = ++asked
  const found = text && may('journals.view')
    ? await call<UsedReference | null>('GET', `companies/${companyId.value}/journal-reference?text=${encodeURIComponent(text)}`).catch(() => null) // it is only a warning
    : null
  if (turn === asked) earlier.value = found
}
watch(() => form.value?.reference, () => {
  earlier.value = null
  asked++ // an answer about the old text comes too late
})
watch(form, (now, before) => now && now !== before && void findReference())

const ledgerAccount = (l: JournalLine) => ledgerAccountOf(l, accounts.value, subs.value)
const otherCurrency = (l: JournalLine) => {
  const own = ledgerAccount(l)?.currency
  return own && own !== company.value?.currency ? own : ''
}
const hasOtherCurrency = computed(() => form.value?.lines.some(otherCurrency) ?? false)

const hasTax = computed(() => taxCodes.value.some((c) => c.active) || (form.value?.lines.some((l) => l.tax) ?? false))

const ruleOf = (l: JournalLine, d: Dimension) => ruleFor(rules.value.rules, accounts.value, ledgerAccount(l)?.id ?? 0, d.id)
const valueOf = (l: JournalLine, d: Dimension) => d.values.find((v) => l.valueIds.includes(v.id))?.id ?? null
function setValue(l: JournalLine, d: Dimension, value: number | null) {
  l.valueIds = l.valueIds.filter((id) => !d.values.some((v) => v.id === id))
  if (value) l.valueIds.push(value)
}

/** The columns: the numbered dimensions, and the others as soon as a line needs or has a value for them. */
const columns = computed(() =>
  dimensions.value.filter((d) =>
    showAll.value || d.column !== null || d.id === rules.value.balancing?.dimensionId ||
    form.value?.lines.some((l) => valueOf(l, d) || ['required', 'within'].includes((l.accountId && ruleOf(l, d)?.rule) || ''))))
const hidden = computed(() => dimensions.value.length - columns.value.length)

/** Fills in the values that the account asks for, and clears what it does not allow. */
function setAccount(l: JournalLine, id: number) {
  l.accountId = id
  if (!otherCurrency(l)) l.currencyAmount = ''
  for (const d of dimensions.value) {
    const rule = ruleOf(l, d)
    if (rule?.rule === 'blocked') setValue(l, d, null)
    const only = rule?.rule === 'default' || (rule?.rule === 'within' && d.values.some((v) => v.id === rule.valueId && !v.group && v.active))
    if (only && !valueOf(l, d)) setValue(l, d, rule!.valueId)
  }
}

/** Another type has other accounts. */
function setType(l: JournalLine, type: string) {
  l.type = type
  l.tax = null
  setAccount(l, 0)
}

/** The codes that a line can use for each side, and the one that it has. */
const taxChoices = (l: JournalLine) =>
  Object.entries(taxSides).map(([side, name]) => ({
    side, name, codes: taxCodes.value.filter((c) => !whyNotTax(c, side, form.value?.date ?? '') || (l.tax?.codeId === c.id && l.tax.side === side)),
  }))
const setTax = (l: JournalLine, text: string) => {
  const [side, id] = text.split(' ')
  l.tax = id ? { side: side!, codeId: Number(id) } : null
}

/** Writes an amount as it was understood. A line has a debit or a credit, not both. */
function tidy(l: JournalLine, side: 'debit' | 'credit' | 'currencyAmount') {
  l[side] = tidied(l[side])
  if (l[side] && side !== 'currencyAmount') l[side === 'debit' ? 'credit' : 'debit'] = ''
}
const isWrong = (text: string) => text !== '' && toUnits(text) === undefined

const debits = computed(() => sum((form.value?.lines ?? []).map((l) => toUnits(l.debit) ?? 0n)))
const credits = computed(() => sum((form.value?.lines ?? []).map((l) => toUnits(l.credit) ?? 0n)))
const difference = computed(() => (debits.value > credits.value ? debits.value - credits.value : credits.value - debits.value))

type Finding = { state: 'right' | 'note' | 'wrong'; text: string }
const findings = computed<Finding[]>(() => {
  const f = form.value
  if (!f) return []
  const used = f.lines.filter((l) => !isEmpty(l))
  const balanced = difference.value === 0n && debits.value > 0n
  const list: Finding[] = [
    balanced ? { state: 'right', text: 'Debits equal credits' }
    : difference.value ? { state: 'wrong', text: `Debits and credits differ by ${money(difference.value)}` }
    : { state: 'wrong', text: 'Enter a debit and a credit' },
    periodFinding(f.date),
  ]
  const unfinished = f.lines.findIndex((l) => !isEmpty(l) && (!l.accountId || !net(l) || [l.debit, l.credit, l.currencyAmount].some(isWrong) || (otherCurrency(l) && !toUnits(l.currencyAmount))))
  if (unfinished >= 0) list.push({ state: 'wrong', text: `Line ${unfinished + 1} is not finished` })
  for (const [i, l] of f.lines.entries()) {
    const pair = notTogether(combinations.value, dimensions.value, l.valueIds)
    if (pair) list.push({ state: 'wrong', text: `Line ${i + 1}: ${pair[0]} and ${pair[1]} cannot be used together` })
  }
  for (const [i, l] of f.lines.entries()) {
    const problem = l.tax && whyNotTax(taxCodes.value.find((c) => c.id === l.tax!.codeId), l.tax.side, f.date)
    if (problem) list.push({ state: 'wrong', text: `Line ${i + 1}: ${problem}` })
  }
  if (f.lines.some((l) => l.tax)) list.push({ state: 'note', text: 'Amounts with a tax code include the tax. It gets lines of its own when you post' })
  const balancing = dimensions.value.find((d) => d.id === rules.value.balancing?.dimensionId)
  if (balancing && balanced && unfinished < 0) list.push(balancingFinding(balancing, used))
  if (earlier.value) list.push({ state: 'note', text: `${earlier.value.number} of ${dayName(earlier.value.date)} has the same reference. You can still post this one` })
  return list
})
const ready = computed(() => findings.value.length > 0 && findings.value.every((f) => f.state !== 'wrong'))

function periodFinding(date: string): Finding {
  const period = years.value.flatMap((y) => y.periods).find((p) => p.starts <= date && date <= p.ends)
  if (!date) return { state: 'wrong', text: 'Choose a date' }
  if (rules.value.todayIn && date > todayIn(rules.value.todayIn)) return { state: 'wrong', text: 'This date is after today, and your company does not allow that' }
  if (!period) return { state: 'wrong', text: 'No fiscal year has this date' }
  const month = monthName(period.starts)
  if (period.status === 'open') return { state: 'right', text: `${month} is open` }
  if (period.status === 'adjusting') {
    return may('journals.adjust')
      ? { state: 'note', text: `${month} takes only adjustments, so this is posted as one` }
      : { state: 'wrong', text: `${month} takes only adjustments, and you may not post them` }
  }
  return { state: 'wrong', text: `${month} is ${period.status === 'closed' ? 'closed' : 'not open yet'}` }
}

/** What the system will add so that each branch balances by itself. */
function balancingFinding(d: Dimension, lines: JournalLine[]): Finding {
  const without = lines.find((l) => !valueOf(l, d))
  if (without) return { state: 'wrong', text: `Every line needs a value for ${d.name}` }
  const totals = new Map<number, bigint>()
  for (const l of lines) totals.set(valueOf(l, d)!, (totals.get(valueOf(l, d)!) ?? 0n) + net(l))
  const count = [...totals.values()].filter((t) => t !== 0n).length
  return count
    ? { state: 'note', text: `Every ${d.name} must balance, so ${count} clearing lines are added when you post` }
    : { state: 'right', text: `Every ${d.name} balances by itself` }
}

const text = (f: NonNullable<typeof form.value>): JournalText => ({
  ...f,
  lines: f.lines.map(({ row: _, ...l }) => ({ ...l, debit: plain(l.debit), credit: plain(l.credit), currencyAmount: plain(l.currencyAmount) })),
})

async function saveDraft(f: NonNullable<typeof form.value>) {
  const body = { ...text(f), batchId: batchId.value }
  const address = `companies/${companyId.value}/journal-drafts`
  if (draft.value) {
    await call('PUT', `${address}/${draft.value.id}`, { ...body, version: draft.value.version })
    draft.value.version++
  } else {
    draft.value = { ...(await call<{ id: number; version: number }>('POST', address, body)), approval: null }
    await router.replace({ query: { company: companyId.value, draft: draft.value.id } })
  }
  // Another content ends an approval, so ask how it stands now.
  if (draft.value.approval) {
    draft.value.approval = (await call<Draft[]>('GET', address)).find((d) => d.id === draft.value?.id)?.approval ?? null
  }
}
const save = (f: NonNullable<typeof form.value>) => run(() => saveDraft(f), 'Draft saved. It is not posted yet')

/** Saves the journal as a draft and asks for approval of it. */
async function send(f: NonNullable<typeof form.value>) {
  f.lines = f.lines.filter((l) => !isEmpty(l))
  let request = 0
  const sent = await run(async () => {
    await saveDraft(f)
    const address = `companies/${companyId.value}/journal-drafts/${draft.value!.id}/send`
    request = (await call<{ requestId: number }>('POST', address, { version: draft.value!.version, note: note.value ?? '' })).requestId
  })
  if (!sent) return
  note.value = undefined
  toasts.show(request ? 'Sent for approval' : 'This journal needs no approval. You can post it')
  if (request) await router.push(`/approvals/${request}`)
}

const saveTemplate = (f: NonNullable<typeof form.value>, as: { id: number; name: string }) =>
  run(async () => {
    const address = `companies/${companyId.value}/journal-templates`
    const body = { ...text(f), name: as.name }
    await (as.id ? call('PUT', `${address}/${as.id}`, body) : call('POST', address, body))
    naming.value = undefined
    templates.value = await call<JournalTemplate[]>('GET', address)
  }, `Template ${as.name} saved`)

function nameTemplate() {
  const from = templates.value.find((t) => t.id === templateId.value)
  naming.value = { id: from?.id ?? 0, name: from?.name ?? '' }
}

async function post(f: NonNullable<typeof form.value>) {
  // Empty lines go first, so that a line number in an answer is the one on the page.
  f.lines = f.lines.filter((l) => !isEmpty(l))
  let posted: JournalRef | undefined
  await run(async () => {
    posted = await call<JournalRef>('POST', `companies/${companyId.value}/journals`, { ...text(f), key, draft: draft.value ? { id: draft.value.id, version: draft.value.version } : null })
  })
  if (posted) toasts.show(`${posted.number} posted`)
  if (posted) await router.replace({ path: `/journals/${posted.id}`, query: { company: companyId.value } })
}
</script>

<template>
  <RouterLink class="link" :to="{ path: '/journals', query: { company: companyId } }">All journals</RouterLink>
  <form v-if="form" class="mt-3" @submit.prevent="post(form)">
    <div class="flex flex-wrap items-start justify-between gap-3">
      <div>
        <h1 class="page-title">New journal <span class="badge ml-1 align-middle">{{ draft ? 'Draft' : 'Not saved' }}</span>
          <RouterLink v-if="draft?.approval && draft.approval.status !== 'withdrawn'" class="badge ml-1 align-middle" :class="approvalStatuses[draft.approval.status]?.badge" :to="`/approvals/${draft.approval.requestId}`">{{ approvalStatuses[draft.approval.status]?.name }}</RouterLink>
        </h1>
        <p class="hint">{{ company?.name }}, in {{ company?.currency }}. It gets its number when you post it.</p>
      </div>
      <div class="flex flex-wrap gap-2">
        <button v-if="may('posting.manage') && !naming" type="button" class="button-plain" :disabled="busy" @click="nameTemplate">Save as template</button>
        <button type="button" class="button-plain" :disabled="busy || locked" @click="save(form)">Save draft</button>
        <button v-if="approval && !locked && draft?.approval?.status !== 'approved' && note === undefined" type="button" class="button-plain" :disabled="busy || !ready" @click="note = ''">Send for approval</button>
        <button class="button" :disabled="busy || !ready || locked"><Check class="size-4" aria-hidden="true" />Post journal</button>
      </div>
    </div>
    <ErrorNote :text="error" />
    <div v-if="naming" class="card mt-3 flex flex-wrap items-end gap-3">
      <label v-if="templateId" class="label">
        Save as
        <select v-model="naming.id" class="input" name="template-as"><option :value="templateId">The same template</option><option :value="0">A new template</option></select>
      </label>
      <label class="label w-full max-w-sm">Name of the template <input v-model="naming.name" class="input" name="template-name" maxlength="100" /></label>
      <button type="button" class="button" :disabled="busy || !naming.name.trim()" @click="saveTemplate(form, naming)">Save template</button>
      <button type="button" class="button-plain" @click="naming = undefined">Cancel</button>
    </div>
    <div v-if="note !== undefined" class="card mt-3 flex flex-wrap items-end gap-3">
      <label class="label w-full max-w-lg">Message for the approvers, if you like <input v-model="note" class="input" name="note" maxlength="500" /></label>
      <button type="button" class="button" :disabled="busy || !ready" @click="send(form)">Send</button>
      <button type="button" class="button-plain" @click="note = undefined">Cancel</button>
    </div>
    <p v-if="locked" class="card mt-3">This journal waits for approval, so it cannot change now. To change it, <RouterLink class="link" :to="`/approvals/${draft!.approval!.requestId}`">open the request</RouterLink> and withdraw it.</p>
    <div v-if="templates.length || batches.length" :inert="locked" class="card mt-3 grid gap-4 sm:grid-cols-2">
      <label v-if="templates.length" class="label">
        Start from
        <select v-model="templateId" class="input" name="template" @change="useTemplate">
          <option :value="null">No template</option>
          <option v-for="t in templates" :key="t.id" :value="t.id">{{ t.name }}</option>
        </select>
        <span class="hint block font-normal">Replaces the lines below with those of the template</span>
      </label>
      <label v-if="batches.length" class="label">
        Batch
        <select v-model="batchId" class="input" name="batch">
          <option :value="null">No batch</option>
          <option v-for="b in batches" :key="b.id" :value="b.id">{{ b.name }}</option>
        </select>
        <span class="hint block font-normal">Save a draft to post it later with the batch</span>
      </label>
    </div>

    <div class="mt-3 grid items-start gap-4 2xl:grid-cols-[minmax(0,1fr)_17rem]">
      <div class="min-w-0 space-y-4" :inert="locked">
        <div class="card grid gap-4 sm:grid-cols-[1fr_1fr_2fr]">
          <label class="label">Date <input v-model="form.date" type="date" class="input" name="date" required /></label>
          <label class="label">Reference <input v-model="form.reference" class="input" name="reference" maxlength="100" @change="findReference" /></label>
          <label class="label">What for <input v-model="form.description" class="input" name="description" maxlength="500" required /></label>
        </div>
        <section v-if="loading" class="card space-y-3" aria-labelledby="load">
          <h2 id="load" class="section-title">Load lines from Excel</h2>
          <p>The first row needs these headings: <strong>{{ headings.join(', ') }}</strong>. Accounts are found by their code. <strong>Type</strong> can be {{ types.map((t) => t.name).join(', ') }}; leave it out if every line is a G/L account. For an account in another currency, add the column <strong>Currency amount</strong>.</p>
          <label class="label max-w-md">Excel workbook <input type="file" class="input" name="workbook" accept=".xlsx" @change="load" /></label>
          <p class="hint">This replaces the lines below. Nothing is saved until you save or post the journal.</p>
          <div v-if="loading.problems.length" role="alert">
            <p class="font-medium text-destructive">Nothing was loaded. Correct this in Excel, save the file and choose it again.</p>
            <ul class="mt-1 max-h-60 list-disc overflow-y-auto pl-5"><li v-for="p in loading.problems" :key="p">{{ p }}</li></ul>
          </div>
          <button type="button" class="button-plain" @click="loading = undefined">Cancel</button>
        </section>
        <div class="card p-0!">
          <datalist v-for="(list, type) in choices" :id="`accounts-${type}`" :key="type"><option v-for="a in list" :key="a.id" :value="`${a.code} ${a.name}`" /></datalist>
          <div class="relative overflow-x-auto">
            <table class="w-full text-left tabular-nums">
              <thead>
                <tr class="text-muted-foreground *:h-10 *:border-b *:border-border *:px-1.5 *:font-medium">
                  <th class="w-8 pl-4!"><span class="sr-only">Line</span></th><th class="min-w-36">Type</th><th class="min-w-52">Account</th><th class="min-w-36">Note</th>
                  <th v-for="d in columns" :key="d.id" class="min-w-36">{{ d.name }}</th>
                  <th v-if="hasTax" class="min-w-36">Tax</th>
                  <th v-if="hasOtherCurrency" class="min-w-32 text-right">In its currency</th>
                  <th class="min-w-32 text-right">Debit</th><th class="min-w-32 text-right">Credit</th><th class="w-10"><span class="sr-only">Actions</span></th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="(l, i) in form.lines" :key="l.row" class="*:border-b *:border-border *:p-1.5 *:align-top">
                  <td class="pt-3.5! pl-4! text-muted-foreground">{{ i + 1 }}</td>
                  <td>
                    <select class="input mt-0" :value="l.type" :aria-label="`Type of line ${i + 1}`" @change="setType(l, ($event.target as HTMLSelectElement).value)">
                      <option v-for="t in types" :key="t.code" :value="t.code">{{ t.name }}</option>
                    </select>
                  </td>
                  <td>
                    <AccountInput :key="l.type" :model-value="l.accountId" :accounts="choices[l.type] ?? []" :list="`accounts-${l.type}`" :aria-label="`Account of line ${i + 1}`" @update:model-value="setAccount(l, $event)" />
                  </td>
                  <td><input v-model="l.note" class="input mt-0" maxlength="200" :aria-label="`Note of line ${i + 1}`" /></td>
                  <td v-for="d in columns" :key="d.id">
                    <select class="input mt-0" :value="valueOf(l, d)" :disabled="ruleOf(l, d)?.rule === 'blocked'" :aria-label="`${d.name} of line ${i + 1}`" @change="setValue(l, d, Number(($event.target as HTMLSelectElement).value))">
                      <option value="">{{ ruleOf(l, d)?.rule === 'blocked' ? 'Not used' : ['required', 'within'].includes(ruleOf(l, d)?.rule ?? '') ? 'Choose' : 'None' }}</option>
                      <option v-for="{ row: v, depth } in inOrder(d.values)" v-show="v.active || v.id === valueOf(l, d)" :key="v.id" :value="v.id" :disabled="v.group || !v.active">{{ indent(depth) }}{{ v.name }}</option>
                    </select>
                  </td>
                  <td v-if="hasTax">
                    <select v-if="!l.type" class="input mt-0" :value="l.tax ? `${l.tax.side} ${l.tax.codeId}` : ''" :aria-label="`Tax of line ${i + 1}`" @change="setTax(l, ($event.target as HTMLSelectElement).value)">
                      <option value="">No tax</option>
                      <optgroup v-for="s in taxChoices(l)" :key="s.side" :label="s.name">
                        <option v-for="c in s.codes" :key="c.id" :value="`${s.side} ${c.id}`">{{ [c.code, taxRateText(rateOn(c, form.date)?.rate ?? null)].filter(Boolean).join(', ') }}</option>
                      </optgroup>
                    </select>
                  </td>
                  <td v-if="hasOtherCurrency">
                    <label v-if="otherCurrency(l)" class="flex items-center gap-1.5 text-xs">
                      {{ otherCurrency(l) }}
                      <input v-model="l.currencyAmount" class="input mt-0 text-right" :class="{ 'border-destructive!': isWrong(l.currencyAmount) }" inputmode="decimal" autocomplete="off" :aria-label="`${otherCurrency(l)} amount of line ${i + 1}`" @change="tidy(l, 'currencyAmount')" />
                    </label>
                  </td>
                  <td v-for="side in ['debit', 'credit'] as const" :key="side">
                    <input v-model="l[side]" class="input mt-0 text-right" :class="{ 'border-destructive!': isWrong(l[side]) }" :aria-invalid="isWrong(l[side])" inputmode="decimal" autocomplete="off" :aria-label="`${side === 'debit' ? 'Debit' : 'Credit'} of line ${i + 1}`" @change="tidy(l, side)" />
                    <span v-if="isWrong(l[side])" class="text-xs text-destructive">Type it like 1,250.50</span>
                  </td>
                  <td><button type="button" class="button-icon" :aria-label="`Remove line ${i + 1}`" @click="form.lines.splice(i, 1)"><X class="size-4" aria-hidden="true" /></button></td>
                </tr>
              </tbody>
            </table>
          </div>
          <div class="flex flex-wrap items-center gap-x-6 gap-y-3 p-4">
            <div class="mr-auto flex flex-wrap gap-2">
              <button type="button" class="button-plain button-small" @click="form.lines.push(lineOf(emptyLine()))"><Plus class="size-4" aria-hidden="true" />Add line</button>
              <button v-if="hidden" type="button" class="button-plain button-small" @click="showAll = true">More dimensions</button>
              <button v-if="!loading && !locked" type="button" class="button-plain button-small" @click="loading = { problems: [] }"><FileSpreadsheet class="size-4" aria-hidden="true" />Load from Excel</button>
            </div>
            <dl class="flex flex-wrap gap-6 tabular-nums">
              <div><dt class="text-xs text-muted-foreground">Debits</dt><dd class="font-medium">{{ money(debits) }}</dd></div>
              <div><dt class="text-xs text-muted-foreground">Credits</dt><dd class="font-medium">{{ money(credits) }}</dd></div>
              <div><dt class="text-xs text-muted-foreground">Difference</dt><dd class="font-medium">{{ money(difference) }}</dd></div>
            </dl>
          </div>
        </div>
      </div>
      <section class="card" aria-labelledby="before">
        <h2 id="before" class="section-title">Before you post</h2>
        <ul class="mt-2 divide-y divide-border" aria-live="polite">
          <li v-for="f in findings" :key="f.text" class="flex gap-2.5 py-2.5">
            <Check v-if="f.state === 'right'" class="mt-0.5 size-4 shrink-0 text-success" aria-hidden="true" />
            <TriangleAlert v-else class="mt-0.5 size-4 shrink-0" :class="f.state === 'note' ? 'text-warning' : 'text-destructive'" aria-hidden="true" />
            {{ f.text }}
          </li>
        </ul>
        <p class="border-t border-border pt-3 text-muted-foreground">A posted journal cannot be changed. To correct it, reverse it and post a new one.</p>
      </section>
    </div>
  </form>
  <template v-else>
    <ErrorNote :text="error" />
    <p v-if="companyId === undefined" class="hint mt-6">Each company has its own journals, and there are no companies yet.</p>
  </template>
</template>
