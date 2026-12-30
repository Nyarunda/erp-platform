<script setup lang="ts">
import { Plus } from '@lucide/vue'
import { computed, ref, watch } from 'vue'
import { call, type Draft, type Journal, type JournalBatch } from '../api'
import DraftTable from '../components/DraftTable.vue'
import ErrorNote from '../components/ErrorNote.vue'
import JournalBatchCard from '../components/JournalBatchCard.vue'
import { dayName, shown } from '../journals'
import { useToasts } from '../stores/toasts'
import { useAction } from '../useAction'
import { useCompany } from '../useCompany'

const pageSize = 50 // the server sends at most this many
const { companies, companyId, company, may } = useCompany('journals.view')
const { busy, error, run } = useAction()
const journals = ref<Journal[]>()
const drafts = ref<Draft[]>([])
const hasOlder = ref(false)
const batches = ref<JournalBatch[]>([])
const alone = computed(() => drafts.value.filter((d) => !d.batchId))
const newBatch = ref<string>()
const toasts = useToasts()
/** Whether some journals of this company need approval. */
const approval = ref(false)

const address = (id?: number | string) => ({ path: `/journals${id ? `/${id}` : ''}`, query: { company: companyId.value } })

const loadDrafts = async () => {
  if (!may('journals.post')) return
  let state: { on: boolean }
  ;[drafts.value, batches.value, state] = await Promise.all([
    call<Draft[]>('GET', `companies/${companyId.value}/journal-drafts`),
    call<JournalBatch[]>('GET', `companies/${companyId.value}/journal-batches`),
    call<{ on: boolean }>('GET', `companies/${companyId.value}/journal-approval`),
  ])
  approval.value = state.on
}
const load = async () => {
  const [rows] = await Promise.all([call<Journal[]>('GET', `companies/${companyId.value}/journals`), loadDrafts()])
  journals.value = rows
  hasOlder.value = rows.length === pageSize
}
watch(
  companyId,
  () => {
    journals.value = undefined
    drafts.value = []
    batches.value = []
    newBatch.value = undefined
    if (companyId.value !== undefined) void run(load)
  },
  { immediate: true },
)

const loadOlder = () =>
  run(async () => {
    const rows = await call<Journal[]>('GET', `companies/${companyId.value}/journals?before=${journals.value!.at(-1)!.id}`)
    journals.value!.push(...rows)
    hasOlder.value = rows.length === pageSize
  })

/** Sends a change to drafts or batches and shows the new state. */
const change = (method: string, address: string, done: string, body?: unknown) =>
  run(async () => {
    await call(method, `companies/${companyId.value}/${address}`, body)
    newBatch.value = undefined
    await loadDrafts()
  }, done)

const addBatch = (name: string) => change('POST', 'journal-batches', `Batch ${name} added`, { name })
const renameBatch = (b: JournalBatch, name: string) => change('PUT', `journal-batches/${b.id}`, `Batch ${name} saved`, { name })
const removeBatch = (b: JournalBatch) => change('DELETE', `journal-batches/${b.id}`, `Batch ${b.name} removed`)
const removeDraft = (d: Draft) => change('DELETE', `journal-drafts/${d.id}`, 'Draft removed')

function sentForApproval(count: number) {
  toasts.show(count === 1 ? '1 journal sent for approval' : count ? `${count} journals sent for approval` : 'No journal of this batch was sent for approval')
  void run(loadDrafts)
}
function posted(count: number) {
  if (count) toasts.show(count === 1 ? '1 journal posted' : `${count} journals posted`)
  void run(load)
}
</script>

<template>
  <div class="flex flex-wrap items-center justify-between gap-3">
    <div>
      <h1 class="page-title">Journals</h1>
      <p class="hint">For what no other page records, such as corrections. A posted journal cannot be changed, only reversed.</p>
    </div>
    <div v-if="may('journals.post')" class="flex flex-wrap gap-2">
      <button type="button" class="button-plain" @click="newBatch = ''">New batch</button>
      <RouterLink class="button" :to="address('new')"><Plus class="size-4" aria-hidden="true" />New journal</RouterLink>
    </div>
  </div>
  <label v-if="companies.length" class="label mt-4 max-w-sm">
    Company
    <select v-model="companyId" class="input" name="company" :disabled="busy">
      <option v-for="c in companies" :key="c.id" :value="c.id">{{ c.name }}</option>
    </select>
  </label>
  <p v-else class="hint mt-6">Each company has its own journals, and there are no companies yet.</p>
  <ErrorNote :text="error" />

  <section v-if="journals && may('journals.post') && (batches.length || drafts.length || newBatch !== undefined)" class="mt-8 space-y-3" aria-labelledby="drafts">
    <h2 id="drafts" class="section-title">Drafts</h2>
    <form v-if="newBatch !== undefined" class="card flex flex-wrap items-end gap-3" @submit.prevent="addBatch(newBatch)">
      <label class="label w-full max-w-sm">Name of the new batch <input v-model="newBatch" class="input" name="batch" maxlength="100" placeholder="Such as December rent" required /></label>
      <button class="button" :disabled="busy">Save</button>
      <button type="button" class="button-plain" @click="newBatch = undefined">Cancel</button>
    </form>
    <JournalBatchCard
      v-for="b in batches" :key="b.id" :batch="b" :drafts="drafts.filter((d) => d.batchId === b.id)" :company-id="companyId!" :currency="company?.currency" :busy="busy" :approval="approval"
      @rename="renameBatch(b, $event)" @remove="removeBatch(b)" @remove-draft="removeDraft" @posted="posted" @sent="sentForApproval"
    />
    <div v-if="alone.length" class="card overflow-x-auto p-0!">
      <DraftTable :drafts="alone" :company-id="companyId!" :currency="company?.currency" :busy="busy" @remove="removeDraft" />
    </div>
  </section>

  <p v-if="journals && !journals.length" class="hint mt-6">Nothing is posted yet.</p>
  <section v-if="journals?.length" class="mt-8" aria-labelledby="posted">
    <h2 id="posted" class="section-title">Posted</h2>
    <div class="card mt-3 overflow-x-auto p-0!">
      <table class="table">
        <thead>
          <tr><th>Number</th><th>Date</th><th>What for</th><th>Reference</th><th class="text-right!">Amount, {{ company?.currency }}</th></tr>
        </thead>
        <tbody>
          <tr v-for="j in journals" :key="j.id">
            <td class="whitespace-nowrap"><RouterLink class="link" :to="address(j.id)">{{ j.number }}</RouterLink></td>
            <td class="whitespace-nowrap">{{ dayName(j.date) }}</td>
            <td>
              {{ j.description }}
              <span v-if="j.reverses" class="badge ml-1.5">Reverses {{ j.reverses.number }}</span>
              <span v-if="j.reversedBy" class="badge ml-1.5">Reversed by {{ j.reversedBy.number }}</span>
              <span v-if="j.adjustment" class="badge badge-warning ml-1.5">Adjustment</span>
            </td>
            <td>{{ j.reference }}</td>
            <td class="text-right whitespace-nowrap">
              {{ shown(j.total) }}
              <span v-if="!j.complete" class="block text-xs text-muted-foreground">Your lines only</span>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <button v-if="hasOlder" type="button" class="button-plain mt-4" :disabled="busy" @click="loadOlder">Show older</button>
  </section>
</template>
