<script setup lang="ts">
import { Copy, Printer, Undo2 } from '@lucide/vue'
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { call, type Entry, type Journal, type JournalRef } from '../api'
import ErrorNote from '../components/ErrorNote.vue'
import { dayName, money, newKey, shown, sum, today, toUnits } from '../journals'
import { taxKinds, taxRateText } from '../tax'
import { useAction } from '../useAction'
import { useCompany } from '../useCompany'

const { companyId, company, may } = useCompany('journals.view')
const { busy, error, run } = useAction()
const route = useRoute()
const router = useRouter()
const journal = ref<Journal>()
const form = ref<{ key: string; date: string; reason: string }>()

const address = (id: number | string, more = {}) => ({ path: `/journals/${id}`, query: { company: companyId.value, ...more } })
const mayReverse = computed(() => may('journals.post') && journal.value?.complete && !journal.value.reverses && !journal.value.reversedBy)
/** The dimensions that this journal uses, each in its own column, in the order that was set up. */
const dimensions = computed(() => {
  const places = new Map((journal.value?.entries ?? []).flatMap((e) => e.values.map((v) => [v.dimension, v.column ?? Infinity] as const)))
  return [...places.keys()].sort((a, b) => (places.get(a) === places.get(b) ? a.localeCompare(b) : places.get(a)! - places.get(b)!))
})
const valueOf = (e: Entry, dimension: string) => e.values.find((v) => v.dimension === dimension)?.name
const total = (side: 'debit' | 'credit') => money(sum((journal.value?.entries ?? []).map((e) => toUnits(e[side]) ?? 0n)))
const taxText = (t: NonNullable<Entry['tax']>) =>
  [t.code, taxRateText(t.rate), t.kind === 'taxed' ? `${shown(t.typed.replace('-', ''))} with tax` : taxKinds[t.kind]?.name].filter(Boolean).join(', ')
const amount = (text: string) => (toUnits(text) ? shown(text) : '')
const time = new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' })

const print = () => window.print()

const load = async () => {
  journal.value = await call<Journal>('GET', `companies/${companyId.value}/journals/${route.params.id}`)
}
// A reversal opens the next journal on this same page.
watch(
  () => route.params.id,
  (id) => {
    form.value = undefined
    journal.value = undefined
    if (id) void run(load)
  },
  { immediate: true },
)

function startReversal(j: Journal) {
  error.value = ''
  const now = today()
  form.value = { key: newKey(), date: now > j.date ? now : j.date, reason: '' }
}

async function reverse(j: Journal) {
  let next: JournalRef | undefined
  await run(async () => {
    next = await call<JournalRef>('POST', `companies/${companyId.value}/journals/${j.id}/reverse`, form.value)
  }, `${j.number} reversed`)
  if (next) await router.push(address(next.id))
}
</script>

<template>
  <RouterLink class="link print:hidden" :to="{ path: '/journals', query: { company: companyId } }">All journals</RouterLink>
  <ErrorNote :text="error" />
  <template v-if="journal">
    <div class="mt-3 flex flex-wrap items-start justify-between gap-3">
      <div>
        <h1 class="page-title">
          Journal {{ journal.number }} <span class="badge badge-success ml-1 align-middle">Posted</span>
          <span v-if="journal.adjustment" class="badge badge-warning ml-1.5 align-middle">Adjustment</span>
        </h1>
        <p class="hint">{{ company?.name }}. Posted {{ time.format(new Date(journal.postedAt)) }}<template v-if="journal.postedBy"> by {{ journal.postedBy }}</template>.</p>
      </div>
      <div class="flex flex-wrap gap-2 print:hidden">
        <button type="button" class="button-plain" @click="print"><Printer class="size-4" aria-hidden="true" />Print</button>
        <RouterLink v-if="may('journals.post')" class="button-plain" :to="address('new', { copy: journal.id })"><Copy class="size-4" aria-hidden="true" />Copy</RouterLink>
        <button v-if="mayReverse && !form" type="button" class="button-plain" @click="startReversal(journal)"><Undo2 class="size-4" aria-hidden="true" />Reverse</button>
      </div>
    </div>
    <p v-if="journal.reversedBy" class="mt-3">Reversed by <RouterLink class="link" :to="address(journal.reversedBy.id)">{{ journal.reversedBy.number }}</RouterLink>.</p>
    <p v-if="journal.reverses" class="mt-3">This reverses <RouterLink class="link" :to="address(journal.reverses.id)">{{ journal.reverses.number }}</RouterLink>.</p>

    <form v-if="form" class="card mt-4 space-y-4 print:hidden" @submit.prevent="reverse(journal)">
      <h2 class="section-title">Reverse {{ journal.number }}</h2>
      <p>This posts a new journal with the opposite amounts. {{ journal.number }} itself stays as it is.</p>
      <div class="grid gap-4 sm:grid-cols-[1fr_3fr]">
        <label class="label">Date <input v-model="form.date" type="date" class="input" name="date" :min="journal.date" required /></label>
        <label class="label">Reason <input v-model="form.reason" class="input" name="reason" maxlength="500" required /></label>
      </div>
      <div class="flex gap-3">
        <button class="button" :disabled="busy">Reverse journal</button>
        <button type="button" class="button-plain" @click="form = undefined">Cancel</button>
      </div>
    </form>

    <dl class="card mt-4 flex flex-wrap gap-x-12 gap-y-3">
      <div><dt class="text-muted-foreground">Date</dt><dd class="font-medium">{{ dayName(journal.date) }}</dd></div>
      <div v-if="journal.reference"><dt class="text-muted-foreground">Reference</dt><dd class="font-medium">{{ journal.reference }}</dd></div>
      <div><dt class="text-muted-foreground">What for</dt><dd class="font-medium">{{ journal.description }}</dd></div>
    </dl>
    <p v-if="!journal.complete" class="mt-4 rounded-lg border border-warning/20 bg-warning/10 px-4 py-3">
      This journal has other lines that your access does not show, so the debits and credits here may differ.
    </p>
    <div class="card mt-4 overflow-x-auto p-0!">
      <table class="table">
        <thead>
          <tr>
            <th>Line</th><th>Account</th><th>Note</th><th v-for="d in dimensions" :key="d">{{ d }}</th>
            <th class="text-right!">Debit, {{ company?.currency }}</th><th class="text-right!">Credit, {{ company?.currency }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="e in journal.entries" :key="e.line">
            <td class="text-muted-foreground">{{ e.line }}</td>
            <td>
              <template v-if="e.sub">{{ e.sub.typeName }} <span class="font-medium">{{ e.sub.code }} {{ e.sub.name }}</span><span class="block text-xs text-muted-foreground">{{ e.account }}</span></template>
              <template v-else>{{ e.account }}</template> <span v-if="e.automatic" class="badge ml-1.5">Added automatically</span>
              <span v-if="e.taxOf" class="badge ml-1.5">Tax of line {{ e.taxOf }}</span>
              <span v-if="e.tax" class="block text-xs text-muted-foreground">{{ taxText(e.tax) }}</span>
            </td>
            <td>{{ e.note }}</td>
            <td v-for="d in dimensions" :key="d">{{ valueOf(e, d) }}</td>
            <td v-for="side in ['debit', 'credit'] as const" :key="side" class="text-right whitespace-nowrap">
              {{ amount(e[side]) }}
              <span v-if="amount(e[side]) && e.currency !== company?.currency" class="block text-xs text-muted-foreground">{{ e.currency }} {{ shown(e.currencyAmount.replace('-', '')) }}</span>
            </td>
          </tr>
          <tr class="font-medium">
            <td :colspan="3 + dimensions.length">Total</td>
            <td class="text-right">{{ total('debit') }}</td><td class="text-right">{{ total('credit') }}</td>
          </tr>
        </tbody>
      </table>
    </div>
    <dl class="mt-16 hidden grid-cols-3 gap-8 break-inside-avoid print:grid">
      <div v-for="who in ['Prepared by', 'Checked by', 'Approved by']" :key="who" class="border-t border-foreground pt-2"><dt>{{ who }}</dt><dd class="text-muted-foreground">Name, signature and date</dd></div>
    </dl>
  </template>
</template>
