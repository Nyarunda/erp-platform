<script setup lang="ts">
import { Plus } from '@lucide/vue'
import { computed, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { call, type FiscalYear, type Period } from '../api'
import ErrorNote from '../components/ErrorNote.vue'
import { dayAfter, monthName, monthNames, periodStatuses } from '../periods'
import { useSession } from '../stores/session'
import { useAction } from '../useAction'

const session = useSession()
const { busy, error, run } = useAction()
const companies = computed(() => (session.me?.companies ?? []).filter((c) => session.canIn('periods.view', c.id)))
const asked = Number(useRoute().query.company)
const companyId = ref((companies.value.find((c) => c.id === asked) ?? companies.value[0])?.id)
const mayChange = computed(() => companyId.value !== undefined && session.canIn('periods.manage', companyId.value))
const mayReopen = computed(() => companyId.value !== undefined && session.canIn('periods.reopen', companyId.value))

/** Oldest first. The page shows them the other way round. */
const years = ref<FiscalYear[]>()
const periods = computed(() => (years.value ?? []).flatMap((y) => y.periods))
const last = computed(() => years.value?.at(-1))
/** The only period that can be closed, and the only one that can be reopened. */
const firstNotClosed = computed(() => periods.value.find((p) => p.status !== 'closed'))
const lastClosed = computed(() => periods.value.findLast((p) => p.status === 'closed'))
const canRemove = (year: FiscalYear) => mayChange.value && year === last.value && year.periods.every((p) => p.status !== 'closed')

const form = ref<{ month: number; year: number; months: number }>()
/** The question that is open, about a period or a year. */
const question = ref<{ what: 'open' | 'close' | 'reopen' | 'remove'; id: number }>()
const reason = ref('')
const asks = (what: string, id: number) => question.value?.what === what && question.value.id === id

const load = async () => {
  years.value = await call<FiscalYear[]>('GET', `companies/${companyId.value}/years`)
}
watch(
  companyId,
  () => {
    form.value = undefined
    question.value = undefined
    years.value = undefined
    if (companyId.value !== undefined) void run(load)
  },
  { immediate: true },
)

function ask(what: 'open' | 'close' | 'reopen' | 'remove', id: number) {
  error.value = ''
  reason.value = ''
  question.value = { what, id }
}

function startYear() {
  error.value = ''
  form.value = { month: 1, year: new Date().getFullYear(), months: 12 }
}

/** Sends a change and shows the new state. */
const send = (method: string, address: string, body?: unknown) =>
  run(async () => {
    await call(method, `companies/${companyId.value}/${address}`, body)
    form.value = undefined
    question.value = undefined
    await load()
  }, 'Saved')

const addYear = (choice: { month: number; year: number; months: number }) =>
  send('POST', 'years', {
    starts: last.value ? dayAfter(last.value.ends) : `${choice.year}-${String(choice.month).padStart(2, '0')}-01`,
    months: choice.months,
  })
const setStatus = (p: Period, status: string) => send('PUT', `periods/${p.id}`, { status })

/** How many periods open together with this one. */
const opening = (p: Period) => periods.value.filter((o) => o.status === 'future' && o.starts <= p.starts).length
const open = (p: Period) => (opening(p) > 1 ? ask('open', p.id) : setStatus(p, 'open'))
</script>

<template>
  <div class="flex flex-wrap items-center justify-between gap-3">
    <div>
      <h1 class="page-title">Fiscal years and periods</h1>
      <p class="hint">Months open and close in order. Nobody can post in a closed one.</p>
    </div>
    <button v-if="mayChange && years && !form" type="button" class="button" @click="startYear"><Plus class="size-4" aria-hidden="true" />Add fiscal year</button>
  </div>
  <label v-if="companies.length" class="label mt-4 max-w-sm">
    Company
    <select v-model="companyId" class="input" name="company" :disabled="busy">
      <option v-for="c in companies" :key="c.id" :value="c.id">{{ c.name }}</option>
    </select>
  </label>
  <p v-else class="hint mt-6">Each company has its own fiscal years, and there are no companies yet.</p>
  <ErrorNote :text="error" />

  <form v-if="form" class="card my-6 space-y-4" @submit.prevent="addYear(form)">
    <h2 class="section-title">New fiscal year</h2>
    <p v-if="last">It starts in {{ monthName(dayAfter(last.ends)) }}, right after the last year.</p>
    <div v-else class="grid gap-4 sm:grid-cols-2">
      <label class="label">
        First month
        <select v-model="form.month" class="input" name="month">
          <option v-for="(name, i) in monthNames" :key="name" :value="i + 1">{{ name }}</option>
        </select>
      </label>
      <label class="label">
        Year of the first month
        <input v-model.number="form.year" type="number" class="input" name="year" min="1900" max="2200" required />
      </label>
    </div>
    <label class="label max-w-sm">
      Number of monthly periods
      <input v-model.number="form.months" type="number" class="input" name="months" min="1" max="18" required />
      <span class="hint block font-normal">Usually 12. Change it only for a short first year or to move the year end</span>
    </label>
    <div class="flex gap-3">
      <button class="button" :disabled="busy">Save</button>
      <button type="button" class="button-plain" @click="form = undefined">Cancel</button>
    </div>
  </form>

  <p v-if="years && !years.length && !form" class="hint mt-6">There are no fiscal years yet.</p>
  <section v-for="y in (years ?? []).toReversed()" :key="y.id" class="mt-8" :aria-label="`${monthName(y.starts)} to ${monthName(y.ends)}`">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <h2 class="section-title">{{ monthName(y.starts) }} to {{ monthName(y.ends) }}</h2>
      <div v-if="asks('remove', y.id)" class="flex flex-wrap items-center gap-2">
        <span>Remove this year?</span>
        <button type="button" class="button button-small" :disabled="busy" @click="send('DELETE', `years/${y.id}`)">Remove</button>
        <button type="button" class="button-plain button-small" @click="question = undefined">Keep</button>
      </div>
      <button v-else-if="canRemove(y)" type="button" class="button-plain button-small" @click="ask('remove', y.id)">Remove year</button>
    </div>
    <div class="card mt-3 overflow-x-auto p-0!">
      <table class="table">
        <thead>
          <tr><th class="max-sm:hidden">Period</th><th>Month</th><th>Status</th><th v-if="mayChange || mayReopen"><span class="sr-only">Actions</span></th></tr>
        </thead>
        <tbody>
          <tr v-for="p in y.periods" :key="p.id">
            <td class="max-sm:hidden">{{ p.number }}</td>
            <td>{{ monthName(p.starts) }}</td>
            <td>
              <span class="badge" :class="periodStatuses[p.status]?.badge">{{ periodStatuses[p.status]?.name ?? p.status }}</span>
              <span class="ml-2 text-muted-foreground max-sm:hidden">{{ periodStatuses[p.status]?.hint }}</span>
            </td>
            <td v-if="mayChange || mayReopen">
              <form v-if="asks('reopen', p.id)" class="flex flex-wrap items-end justify-end gap-2" @submit.prevent="send('POST', `periods/${p.id}/reopen`, { reason })">
                <label class="label">Reason for reopening <input v-model="reason" class="input" name="reason" maxlength="500" required /></label>
                <button class="button button-small" :disabled="busy">Reopen</button>
                <button type="button" class="button-plain button-small" @click="question = undefined">Cancel</button>
              </form>
              <div v-else-if="asks('open', p.id)" class="flex flex-wrap items-center justify-end gap-2">
                <span>Open all {{ opening(p) }} periods up to {{ monthName(p.starts) }}?</span>
                <button type="button" class="button button-small" :disabled="busy" @click="setStatus(p, 'open')">Open</button>
                <button type="button" class="button-plain button-small" @click="question = undefined">Cancel</button>
              </div>
              <div v-else-if="asks('close', p.id)" class="flex flex-wrap items-center justify-end gap-2">
                <span>Close {{ monthName(p.starts) }}?</span>
                <button type="button" class="button button-small" :disabled="busy" @click="setStatus(p, 'closed')">Close</button>
                <button type="button" class="button-plain button-small" @click="question = undefined">Cancel</button>
              </div>
              <div v-else class="flex flex-wrap justify-end gap-2">
                <template v-if="mayChange">
                  <button v-if="p.status === 'future'" type="button" class="button-plain button-small" :disabled="busy" :aria-label="`Open ${monthName(p.starts)}`" @click="open(p)">Open</button>
                  <button v-if="p.status === 'open'" type="button" class="button-plain button-small" :disabled="busy" :aria-label="`Set ${monthName(p.starts)} to adjusting`" @click="setStatus(p, 'adjusting')">Set to adjusting</button>
                  <button v-if="p.status === 'adjusting'" type="button" class="button-plain button-small" :disabled="busy" :aria-label="`Set ${monthName(p.starts)} to open`" @click="setStatus(p, 'open')">Set to open</button>
                  <button v-if="p === firstNotClosed && p.status !== 'future'" type="button" class="button-plain button-small" :aria-label="`Close ${monthName(p.starts)}`" @click="ask('close', p.id)">Close</button>
                </template>
                <button v-if="mayReopen && p === lastClosed" type="button" class="button-plain button-small" :aria-label="`Reopen ${monthName(p.starts)}`" @click="ask('reopen', p.id)">Reopen</button>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </section>
</template>
