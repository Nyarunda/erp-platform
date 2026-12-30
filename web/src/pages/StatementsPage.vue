<script setup lang="ts">
import { FileSpreadsheet, Printer, X } from '@lucide/vue'
import { computed, ref } from 'vue'
import { useRouter, type LocationQueryRaw } from 'vue-router'
import { call, type Dimension, type FiscalYear, type Report, type Statement, type StatementLine } from '../api'
import ErrorNote from '../components/ErrorNote.vue'
import ProblemList from '../components/ProblemList.vue'
import ValueSelect from '../components/ValueSelect.vue'
import { today } from '../journals'
import { monthName, yearToDate } from '../periods'
import { comparisons, figure, hasCents, isProven, linesBehind, partName, sheetsOf, versionStatuses } from '../statements'
import { useSession } from '../stores/session'
import { inOrder } from '../tree'
import { useAddress } from '../useAddress'
import { useCompany } from '../useCompany'

const { companies, companyId, company, may } = useCompany('reports.view')
const session = useSession()
const router = useRouter()
const years = ref<FiscalYear[]>()
const reports = ref<Report[]>()
const dimensions = ref<Dimension[]>([])
const statement = ref<Statement>()
/** What the chosen statement can be compared with. It stays while the next figures load. */
const compares = ref<string[]>([])

let prepared: number | undefined
const { busy, error, run, asked, numberOf, numbersOf, go } = useAddress('/statements', async () => {
  statement.value = undefined
  companyId.value = (companies.value.find((c) => c.id === numberOf('company')) ?? companies.value[0])?.id
  if (companyId.value === undefined) return
  if (prepared !== companyId.value) {
    const [y, d, r] = await Promise.all([
      call<FiscalYear[]>('GET', `companies/${companyId.value}/years`), call<Dimension[]>('GET', 'dimensions'), call<Report[]>('GET', 'reports'),
    ])
    years.value = y
    dimensions.value = d.filter((one) => one.companyIds.includes(companyId.value!) && one.values.length)
    reports.value = r
    prepared = companyId.value
  }
  if (!report.value || !years.value!.length) return
  const query = new URLSearchParams({ report: String(report.value.id), to: to.value })
  for (const name of ['version', 'compare', 'split']) if (asked(name)) query.append(name, asked(name)!)
  for (const id of valueIds.value) query.append('value', String(id))
  statement.value = await call<Statement>('GET', `companies/${companyId.value}/statement?${query}`)
  compares.value = statement.value.compares
})

const inUse = (r: Report) => r.versions.some((v) => v.status === 'active')
/** Those in use, and the one in the address, which can be a draft. */
const offered = computed(() => (reports.value ?? []).filter((r) => inUse(r) || r.id === numberOf('report')))
const report = computed(() => offered.value.find((r) => r.id === numberOf('report')) ?? offered.value[0])
const periods = computed(() => (years.value ?? []).flatMap((y) => y.periods).reverse())
const to = computed(() => asked('to') ?? yearToDate(years.value ?? [], today()).to)
const valueIds = computed(() => numbersOf('value'))
const values = computed(() => dimensions.value.flatMap((d) => d.values).filter((v) => valueIds.value.includes(v.id)))
/** Each level of each dimension, such as 3:1 for the top level of dimension 3. */
const splits = computed(() => dimensions.value.flatMap((d) => {
  const levels = Math.max(...inOrder(d.values).map(({ depth }) => depth + 1))
  return Array.from({ length: levels }, (_, i) => ({ value: `${d.id}:${i + 1}`, name: levels === 1 ? d.name : `${d.name}, ${i ? `level ${i + 1}` : 'top level'}` }))
}))
const compareName = (name: string) => (name === 'last_year' && report.value?.statement !== 'balance' ? 'The whole of last year' : comparisons[name])

type Choice = { company?: number; report?: number; version?: string; to?: string; compare?: string; split?: string; value?: number[]; show?: string }
/** Shows the statement with these changes. An empty text takes a choice away. */
function choose(changes: Choice) {
  const all: Choice = { company: companyId.value, report: report.value?.id, version: asked('version'), to: to.value, compare: asked('compare'), split: asked('split'), value: valueIds.value, show: asked('show'), ...changes }
  return go({ path: '/statements', query: Object.fromEntries(Object.entries(all).filter(([, v]) => v !== undefined && v !== '')) as LocationQueryRaw })
}
/** Another company has its own periods and values. */
const chooseCompany = (id: number) => router.push({ path: '/statements', query: { company: id, ...(asked('report') ? { report: asked('report') } : {}) } })
/** Another statement has its own columns. */
const chooseReport = (id: number) => choose({ report: id, version: '', compare: '', show: '' })
const picked = (event: Event) => (event.target as HTMLSelectElement).value

const cents = computed(() => !!statement.value && hasCents(statement.value))
const shownColumn = computed(() => Math.max(statement.value?.columns.findIndex((c) => c.code === asked('show')) ?? 0, 0))
/** The columns of the table: those of the statement, or with a split one for each part. */
const columns = computed(() => {
  const s = statement.value
  if (!s) return []
  return s.parts.length > 1
    ? s.parts.map((_, part) => ({ name: partName(s, part), part, at: shownColumn.value }))
    : s.columns.map((c, at) => ({ name: c.label, part: 0, at }))
})
const textOf = (line: StatementLine, c: { part: number; at: number }) =>
  figure(line.cells[c.part]![c.at]!, cents.value, line.percent || statement.value!.columns[c.at]!.percent)
/** The address of the lines behind a figure, if there are any and the user may see them. */
function linesOf(line: StatementLine, c: { part: number; at: number }) {
  const s = statement.value!
  if (!may('ledger.view') || !Number(line.cells[c.part]![c.at])) return undefined
  const query = linesBehind(s, line, s.parts[c.part]!, s.columns[c.at]!)
  return query && { path: '/ledger', query: { company: companyId.value, ...query } }
}

const proven = computed(() => !!statement.value && isProven(statement.value))
const limits = computed(() => (values.value.length ? `Only for ${values.value.map((v) => v.name).join(', ')}.` : ''))
/** What the figures leave out. It also goes on paper and into the Excel file. */
const notes = computed(() => {
  const s = statement.value
  if (!s) return []
  return [
    s.definition.status === 'active' ? '' : `This is version ${s.definition.version} of the statement. ${s.definition.status === 'draft' ? 'It is a draft, and not in use yet.' : 'It is not in use any more.'}`,
    s.complete ? '' : 'Your access is limited, so this shows only your part of the books.',
    s.lines.length && !proven.value ? (s.complete && !values.value.length && s.parts.length === 1 ? 'The two sides of this statement differ. Ask the person who manages statements to look at it.' : 'The two sides differ because this is only a part of the books, or because a journal has different dimension values on its lines.') : '',
  ].filter(Boolean)
})
const provisional = computed(() => (statement.value && !statement.value.closed ? `Provisional: ${monthName(to.value)} is not closed` : ''))
const heading = computed(() => [company.value?.name ?? '', `Up to ${monthName(to.value)}, in ${company.value?.currency}`])
const fileName = computed(() => `${statement.value?.definition.name} ${to.value}`)

const excel = () => run(async () => {
  const { writeWorkbook } = await import('../workbook')
  const file = writeWorkbook(sheetsOf(statement.value!, heading.value, [limits.value, ...notes.value, provisional.value].filter(Boolean)))
  const link = document.createElement('a')
  link.href = URL.createObjectURL(new Blob([file], { type: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet' }))
  link.download = `${fileName.value}.xlsx`
  link.click()
  setTimeout(() => URL.revokeObjectURL(link.href), 60_000)
})
/** The browser offers the title of the page as the name of the PDF. */
function print() {
  const title = document.title
  document.title = fileName.value
  window.print()
  document.title = title
}
</script>

<template>
  <div class="flex flex-wrap items-start justify-between gap-3">
    <div>
      <p class="hidden font-medium print:block">{{ heading[0] }}</p>
      <h1 class="page-title">{{ statement?.definition.name ?? 'Statements' }}</h1>
      <p class="hint print:hidden">Choose any underlined figure to see the entries behind it.</p>
      <p class="hint hidden print:block">{{ heading[1] }}. {{ limits }} {{ provisional }}</p>
    </div>
    <div class="flex flex-wrap gap-2 print:hidden">
      <RouterLink v-if="session.can('reports.manage')" class="button-plain" to="/statement-setup">Set up</RouterLink>
      <template v-if="statement?.lines.length">
        <button type="button" class="button-plain" :disabled="busy" @click="excel"><FileSpreadsheet class="size-4" aria-hidden="true" />Excel</button>
        <button type="button" class="button-plain" @click="print"><Printer class="size-4" aria-hidden="true" />Print or save as PDF</button>
      </template>
    </div>
  </div>

  <div v-if="companies.length" class="mt-4 grid gap-4 sm:grid-cols-2 lg:grid-cols-3 print:hidden">
    <label class="label">
      Statement
      <select class="input" name="report" :value="report?.id" :disabled="busy" @change="chooseReport(Number(picked($event)))">
        <option v-for="r in offered" :key="r.id" :value="r.id">{{ r.name }}</option>
      </select>
    </label>
    <label class="label">
      Company
      <select class="input" name="company" :value="companyId" :disabled="busy" @change="chooseCompany(Number(picked($event)))">
        <option v-for="c in companies" :key="c.id" :value="c.id">{{ c.name }}</option>
      </select>
    </label>
    <template v-if="periods.length">
      <label class="label">
        Period
        <select class="input" name="to" :value="to" :disabled="busy" @change="choose({ to: picked($event) })">
          <option v-for="p in periods" :key="p.id" :value="p.ends">{{ monthName(p.ends) }}</option>
        </select>
      </label>
      <label class="label">
        Compare with
        <select class="input" name="compare" :value="asked('compare') ?? ''" :disabled="busy" @change="choose({ compare: picked($event), show: '' })">
          <option value="">As the statement is set up</option>
          <option value="none">Nothing</option>
          <option v-for="c in compares" :key="c" :value="c">{{ compareName(c) }}</option>
        </select>
      </label>
      <label v-if="splits.length" class="label">
        Split by
        <select class="input" name="split" :value="asked('split') ?? ''" :disabled="busy" @change="choose({ split: picked($event) })">
          <option value="">No split</option>
          <option v-for="s in splits" :key="s.value" :value="s.value">{{ s.name }}</option>
        </select>
      </label>
      <label v-if="dimensions.length" class="label">
        Only for
        <ValueSelect
          :key="valueIds.join()" :model-value="null" :dimensions="dimensions" :none="values.length ? 'Add another' : 'Everything'" :disabled="busy"
          @update:model-value="choose({ value: [...new Set([...valueIds, $event!])] })"
        />
      </label>
    </template>
  </div>
  <p v-else class="hint mt-6">Each company has its own books, and there are no companies yet.</p>
  <ul v-if="values.length" class="mt-3 flex flex-wrap gap-2 print:hidden" aria-label="Only for">
    <li v-for="v in values" :key="v.id">
      <button type="button" class="button-plain button-small" :disabled="busy" :aria-label="`Leave out ${v.name}`" @click="choose({ value: valueIds.filter((id) => id !== v.id) })">
        {{ v.name }}<X class="size-3.5" aria-hidden="true" />
      </button>
    </li>
  </ul>
  <ErrorNote :text="error" />

  <p v-if="years && !years.length" class="hint mt-6">
    This company has no fiscal year yet, so nothing can be posted.
    <RouterLink v-if="may('periods.manage')" class="link" :to="{ path: '/periods', query: { company: companyId } }">Add the first one</RouterLink>
  </p>
  <p v-else-if="busy && !statement" class="hint mt-6" role="status">Calculating…</p>

  <template v-if="statement">
    <div class="mt-5 flex flex-wrap items-center gap-2 print:hidden">
      <template v-if="statement.lines.length">
        <span v-if="proven && !statement.problems.length" class="badge badge-success">{{ statement.definition.statement === 'balance' ? 'Balances' : 'Adds up' }}</span>
        <span v-else-if="!proven" class="badge badge-warning">Two sides differ</span>
      </template>
      <span v-if="!statement.problems.length" class="badge badge-success">No account missing</span>
      <span v-if="provisional" class="badge badge-warning">{{ provisional }}</span>
      <span v-if="statement.definition.status !== 'active'" class="badge" :class="versionStatuses[statement.definition.status]?.badge">{{ versionStatuses[statement.definition.status]?.name }}</span>
      <span class="badge">Amounts in {{ company?.currency }}</span>
    </div>
    <p v-for="n in notes" :key="n" class="mt-3 rounded-lg border border-warning/20 bg-warning/10 px-4 py-3">{{ n }}</p>
    <div v-if="statement.problems.length" class="mt-4 rounded-lg border border-destructive/20 bg-destructive/10 px-4 py-3">
      <p class="font-medium">{{ statement.lines.length ? 'This draft is not complete, so its figures can be wrong.' : 'This statement is not complete, so it shows no figures.' }}</p>
      <ProblemList :problems="statement.problems" />
      <p class="mt-2">
        Every account belongs to a category. <RouterLink class="link" to="/categories">Open the categories</RouterLink><template v-if="session.can('reports.manage')">
          or <RouterLink class="link" :to="{ path: `/statement-setup/${statement.definition.id}`, query: { version: statement.definition.version } }">the setup of this statement</RouterLink></template>.
      </p>
    </div>

    <template v-if="statement.lines.length">
      <label v-if="statement.parts.length > 1 && statement.columns.length > 1" class="label mt-4 max-w-xs print:hidden">
        Show for each part
        <select class="input" name="show" :value="statement.columns[shownColumn]?.code" @change="choose({ show: picked($event) })">
          <option v-for="c in statement.columns" :key="c.code" :value="c.code">{{ c.label }}</option>
        </select>
      </label>
      <p v-if="statement.parts.length > 1" class="mt-4 hidden font-medium print:block">{{ statement.columns[shownColumn]?.label }}</p>
      <div class="card mt-4 overflow-x-auto p-0! print:overflow-visible print:border-0 print:shadow-none">
        <table class="table">
          <thead>
            <tr>
              <th class="sticky left-0 bg-card"><span class="sr-only">Line</span></th>
              <th v-for="c in columns" :key="`${c.part}-${c.at}`" class="text-right!">{{ c.name }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="(l, i) in statement.lines" :key="i" :class="{ 'font-medium': l.style, 'bg-muted': l.style === 'total' }">
              <th
                scope="row" class="sticky left-0 print:static print:bg-transparent h-auto! py-2.5! text-foreground! whitespace-normal!"
                :class="[l.style ? 'font-medium!' : 'font-normal!', l.style === 'total' ? 'bg-muted' : 'bg-card', { 'pt-5!': l.style === 'heading' && !l.depth && i, 'border-b-0!': i === statement.lines.length - 1 }]"
                :colspan="l.style === 'heading' ? columns.length + 1 : 1"
              >
                <span class="block min-w-32 sm:min-w-52" :style="{ paddingLeft: `${l.depth * 1.25}rem` }">{{ l.label }}</span>
              </th>
              <template v-if="l.style !== 'heading'">
                <td v-for="c in columns" :key="`${c.part}-${c.at}`" class="text-right whitespace-nowrap">
                  <RouterLink
                    v-if="linesOf(l, c)" :to="linesOf(l, c)!" class="underline decoration-input underline-offset-4 hover:decoration-foreground print:no-underline"
                    :aria-label="`${l.label}, ${c.name}: ${textOf(l, c)}. Show the lines`"
                  >{{ textOf(l, c) }}</RouterLink>
                  <template v-else>{{ textOf(l, c) }}</template>
                </td>
              </template>
            </tr>
          </tbody>
        </table>
      </div>
      <p v-if="statement.columns.some((c) => c.blank)" class="hint print:hidden">A column is empty when this company has no periods for all of its dates.</p>
    </template>
  </template>
</template>
