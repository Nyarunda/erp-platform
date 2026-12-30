<script setup lang="ts">
import { ArrowDown, ArrowUp, Plus, X } from '@lucide/vue'
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { call, type Category, type Definition, type ReportColumn, type ReportRow } from '../api'
import ErrorNote from '../components/ErrorNote.vue'
import ProblemList from '../components/ProblemList.vue'
import ReportRowForm from '../components/ReportRowForm.vue'
import { chosenWords, columnPeriods, measures, statementTypes, versionStatuses } from '../statements'
import { useAction } from '../useAction'

/** A row and a column have a number of their own here, because codes change while the user types. */
type Row = ReportRow & { key: number }
type Column = ReportColumn & { key: number }

const { busy, error, run } = useAction()
const route = useRoute()
const router = useRouter()
const stored = ref<Definition>()
const categories = ref<Category[]>([])
const name = ref('')
const rows = ref<Row[]>([])
const columns = ref<Column[]>([])
const proof = ref({ left: '', right: '' })
/** The row that is open. */
const opened = ref<number>()
const removing = ref(false)
let keys = 0
/** The server refuses more. Its limits are in internal/finance/reports.go. */
const most = { rows: 300, columns: 12 }

const layout = computed(() => ({
  rows: rows.value.map(({ key: _, ...r }) => r),
  columns: columns.value.map(({ key: _, ...c }) => c),
  proof: proof.value,
}))
let saved = ''
const state = () => JSON.stringify([name.value, layout.value])
const changed = computed(() => !!stored.value && state() !== saved)
const mayChange = computed(() => !!stored.value && !stored.value.standard)

function show(d: Definition) {
  stored.value = d
  name.value = d.name
  rows.value = d.layout.rows.map((r) => ({ ...r, key: ++keys }))
  columns.value = d.layout.columns.map((c) => ({ ...c, key: ++keys }))
  proof.value = { ...d.layout.proof }
  saved = state()
}
const load = async () => {
  const [d, c] = await Promise.all([
    call<Definition>('GET', `reports/${route.params.id}${route.query.version ? `?version=${route.query.version}` : ''}`), call<Category[]>('GET', 'categories'),
  ])
  categories.value = c
  opened.value = undefined
  show(d)
}
/** Saving a version that was in use makes a new one, and then the address changes without loading again. */
watch(() => [route.params.id, route.query.version], ([id, version]) => {
  if (id && !(stored.value?.id === Number(id) && stored.value.version === Number(version))) void run(load)
}, { immediate: true })

const categoryName = (id: number) => categories.value.find((c) => c.id === id)?.name ?? ''
const rowWords = (r: Row) =>
  r.type === 'heading' ? 'Heading' : r.type === 'formula' ? r.formula : `${measures[r.measure]?.name ?? ''}: ${chosenWords(r, categoryName) || 'no accounts chosen'}`

function addRow() {
  const at = rows.value.findIndex((r) => r.key === opened.value)
  let n = rows.value.length + 1
  while (rows.value.some((r) => r.code === `ROW_${n}`)) n++
  const row: Row = {
    key: ++keys, code: `ROW_${n}`, label: '', type: 'accounts', categories: [], kinds: [], cashFlow: [], measure: rows.value.find((r) => r.measure)?.measure ?? 'movement',
    reverse: false, split: false, memo: false, formula: '', percent: false, hidden: false, hideNil: false, style: '',
  }
  rows.value.splice(at < 0 ? rows.value.length : at + 1, 0, row)
  opened.value = row.key
}
const addColumn = () => {
  let n = columns.value.length + 1
  while (columns.value.some((c) => c.code === `COLUMN_${n}`)) n++
  columns.value.push({ key: ++keys, code: `COLUMN_${n}`, label: '', period: 'period', formula: '', percent: false })
}
function move<T>(list: T[], at: number, by: number) {
  const [one] = list.splice(at, 1)
  list.splice(at + by, 0, one!)
}

const save = () =>
  run(async () => {
    const { id, version, revision } = stored.value!
    const next = await call<Definition>('PUT', `reports/${id}`, { name: name.value, version, revision, layout: layout.value })
    const place = rows.value.findIndex((r) => r.key === opened.value)
    show(next)
    opened.value = rows.value[place]?.key
    await router.replace({ path: route.path, query: { version: next.version } })
  }, 'Draft saved')
const use = () =>
  run(async () => {
    const { id, version, revision } = stored.value!
    await call('POST', `reports/${id}/use`, { version, revision })
    await load()
  }, `${stored.value!.name} is in use`)
async function removeDraft() {
  removing.value = false
  let done = false
  await run(async () => {
    await call('DELETE', `reports/${stored.value!.id}/draft`)
    done = true
  }, 'Draft removed')
  if (done) await router.push('/statement-setup')
}
</script>

<template>
  <RouterLink class="link" to="/statement-setup">Statement setup</RouterLink>
  <ErrorNote :text="error" />
  <form v-if="stored" class="mt-3" @submit.prevent="save">
    <h1 class="page-title">
      {{ stored.name }} <span class="badge ml-1 align-middle" :class="versionStatuses[stored.status]?.badge">{{ versionStatuses[stored.status]?.name }}</span>
    </h1>
    <p class="hint">
      {{ statementTypes[stored.statement] }}, version {{ stored.version }}.
      <template v-if="stored.standard">A standard statement stays as it is. Copy it to make changes.</template>
      <template v-else-if="stored.status !== 'draft'">This version stays as it is. When you save a change, it becomes a new draft.</template>
    </p>

    <div v-if="stored.problems.length" class="mt-4 rounded-lg border border-warning/20 bg-warning/10 px-4 py-3">
      <p class="font-medium">This statement is not complete yet, so it cannot be put into use.</p>
      <ProblemList :problems="stored.problems" />
      <p v-if="changed" class="mt-2">Save the draft to check it again.</p>
    </div>
    <p v-else-if="stored.status === 'draft' && !changed" class="mt-4 rounded-lg border border-success/20 bg-success/10 px-4 py-3">Every account is in this statement once, and both sides of the proof are always equal.</p>

    <fieldset class="contents" :disabled="!mayChange">
      <label v-if="mayChange" class="label mt-4 max-w-lg">Name of the statement <input v-model="name" class="input" name="name" maxlength="200" required /></label>

      <h2 class="section-title mt-8">Rows</h2>
      <ol class="card mt-3 divide-y divide-border p-0!">
        <li v-for="(r, i) in rows" :key="r.key" class="px-4 py-2.5">
          <div class="flex flex-wrap items-center gap-x-4 gap-y-1">
            <div class="min-w-0 flex-1 basis-60" :class="{ 'font-medium': r.style || r.type === 'heading', 'text-muted-foreground': r.hidden }">
              {{ r.label || 'New row' }} <span class="font-mono text-xs font-normal text-muted-foreground">{{ r.code }}</span>
              <span v-if="r.hidden" class="badge ml-1.5">Hidden</span><span v-if="r.memo" class="badge ml-1.5">Not checked</span>
              <p class="truncate font-normal text-muted-foreground">{{ rowWords(r) }}</p>
            </div>
            <div v-if="mayChange" class="flex items-center">
              <button type="button" class="button-icon" :disabled="!i" :aria-label="`Move ${r.label || r.code} up`" @click="move(rows, i, -1)"><ArrowUp class="size-4" aria-hidden="true" /></button>
              <button type="button" class="button-icon" :disabled="i === rows.length - 1" :aria-label="`Move ${r.label || r.code} down`" @click="move(rows, i, 1)"><ArrowDown class="size-4" aria-hidden="true" /></button>
              <button type="button" class="button-icon" :aria-label="`Remove ${r.label || r.code}`" @click="rows.splice(i, 1)"><X class="size-4" aria-hidden="true" /></button>
              <button type="button" class="button-plain button-small ml-1" :aria-expanded="opened === r.key" :aria-label="`${opened === r.key ? 'Close' : 'Change'} ${r.label || r.code}`" @click="opened = opened === r.key ? undefined : r.key">
                {{ opened === r.key ? 'Close' : 'Change' }}
              </button>
            </div>
          </div>
          <ReportRowForm v-if="opened === r.key" v-model="rows[i]!" class="my-3 border-t border-border pt-4" :categories="categories" />
        </li>
      </ol>
      <button v-if="mayChange" type="button" class="button-plain button-small mt-3" :disabled="rows.length >= most.rows" @click="addRow"><Plus class="size-4" aria-hidden="true" />Add row</button>
      <p v-if="mayChange" class="hint">A new row goes under the row that is open, or else at the end. A statement has up to {{ most.rows }} rows.</p>

      <h2 class="section-title mt-8">Columns</h2>
      <p class="hint">Without a name, a column shows its dates. A statement has up to {{ most.columns }} columns.</p>
      <ol class="card mt-3 divide-y divide-border p-0!">
        <li v-for="(c, i) in columns" :key="c.key" class="flex flex-wrap items-end gap-3 p-4">
          <label class="label min-w-52 flex-[2]">
            What it shows
            <select v-model="c.period" class="input" :name="`period-${i + 1}`">
              <option v-for="(words, value) in columnPeriods" :key="value" :value="value">{{ words }}</option>
              <option value="">A calculation with other columns</option>
            </select>
          </label>
          <label class="label min-w-32 flex-1">Code <input v-model="c.code" class="input uppercase" :name="`column-code-${i + 1}`" maxlength="30" required /></label>
          <label class="label min-w-32 flex-1">Name <input v-model="c.label" class="input" :name="`column-name-${i + 1}`" maxlength="200" :required="!c.period" :placeholder="c.period ? 'Its dates' : ''" /></label>
          <template v-if="!c.period">
            <label class="label min-w-52 flex-[2]">Calculation <input v-model="c.formula" class="input font-mono" :name="`column-formula-${i + 1}`" maxlength="1000" placeholder="Such as NOW - BEFORE" required /></label>
            <label class="flex min-h-9 items-center gap-2"><input v-model="c.percent" type="checkbox" class="check" /> Percentage</label>
          </template>
          <span v-if="mayChange" class="flex">
            <button type="button" class="button-icon" :disabled="!i" :aria-label="`Move column ${i + 1} up`" @click="move(columns, i, -1)"><ArrowUp class="size-4" aria-hidden="true" /></button>
            <button type="button" class="button-icon" :disabled="i === columns.length - 1" :aria-label="`Move column ${i + 1} down`" @click="move(columns, i, 1)"><ArrowDown class="size-4" aria-hidden="true" /></button>
            <button type="button" class="button-icon" :aria-label="`Remove column ${i + 1}`" @click="columns.splice(i, 1)"><X class="size-4" aria-hidden="true" /></button>
          </span>
        </li>
      </ol>
      <button v-if="mayChange" type="button" class="button-plain button-small mt-3" :disabled="columns.length >= most.columns" @click="addColumn"><Plus class="size-4" aria-hidden="true" />Add column</button>

      <h2 class="section-title mt-8">Proof</h2>
      <p class="hint max-w-2xl">Two calculations that must always give the same amount, such as total assets, and total liabilities and equity. The system uses them to find a total that leaves out a row.</p>
      <div class="card mt-3 grid gap-4 sm:grid-cols-2">
        <label class="label">This <input v-model="proof.left" class="input font-mono" name="proof-left" maxlength="1000" /></label>
        <label class="label">Equals this <input v-model="proof.right" class="input font-mono" name="proof-right" maxlength="1000" /></label>
      </div>
    </fieldset>

    <div class="sticky bottom-0 mt-6 flex flex-wrap items-center gap-3 border-t border-border bg-background py-3">
      <template v-if="removing">
        <span>Remove this draft?</span>
        <button type="button" class="button button-small" :disabled="busy" @click="removeDraft">Remove</button>
        <button type="button" class="button-plain button-small" @click="removing = false">Keep</button>
      </template>
      <template v-else>
        <button v-if="mayChange" class="button" :disabled="busy || !changed">Save draft</button>
        <button v-if="stored.status === 'draft'" type="button" class="button-plain" :disabled="busy || changed || !!stored.problems.length" @click="use">Put into use</button>
        <RouterLink v-if="!changed" class="button-plain" :to="{ path: '/statements', query: { report: stored.id, version: stored.version } }">See the figures</RouterLink>
        <button v-if="stored.status === 'draft'" type="button" class="button-plain" :disabled="busy" @click="removing = true">Remove draft</button>
        <span v-if="changed" class="text-muted-foreground">Not saved yet</span>
      </template>
    </div>
  </form>
</template>
