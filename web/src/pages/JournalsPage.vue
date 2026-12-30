<script setup lang="ts">
import { Plus } from '@lucide/vue'
import { ref, watch } from 'vue'
import { call, type Draft, type Journal } from '../api'
import ErrorNote from '../components/ErrorNote.vue'
import { dayName, money, shown, sum, toUnits } from '../journals'
import { useAction } from '../useAction'
import { useCompany } from '../useCompany'

const pageSize = 50 // the server sends at most this many
const { companies, companyId, company, may } = useCompany('journals.view')
const { busy, error, run } = useAction()
const journals = ref<Journal[]>()
const drafts = ref<Draft[]>([])
const hasOlder = ref(false)
const removing = ref<number>()

const address = (id?: number | string) => ({ path: `/journals${id ? `/${id}` : ''}`, query: { company: companyId.value } })
const draftAddress = (d: Draft) => ({ path: '/journals/new', query: { company: companyId.value, draft: d.id } })
const totalOf = (d: Draft) => money(sum(d.lines.map((l) => toUnits(l.debit) ?? 0n)))

const loadDrafts = async () => {
  drafts.value = may('journals.post') ? await call<Draft[]>('GET', `companies/${companyId.value}/journal-drafts`) : []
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

const remove = (d: Draft) =>
  run(async () => {
    removing.value = undefined
    await call('DELETE', `companies/${companyId.value}/journal-drafts/${d.id}`)
    await loadDrafts()
  })
</script>

<template>
  <div class="flex flex-wrap items-center justify-between gap-3">
    <div>
      <h1 class="page-title">Journals</h1>
      <p class="hint">For what no other page records, such as corrections. A posted journal cannot be changed, only reversed.</p>
    </div>
    <RouterLink v-if="may('journals.post')" class="button" :to="address('new')"><Plus class="size-4" aria-hidden="true" />New journal</RouterLink>
  </div>
  <label v-if="companies.length" class="label mt-4 max-w-sm">
    Company
    <select v-model="companyId" class="input" name="company" :disabled="busy">
      <option v-for="c in companies" :key="c.id" :value="c.id">{{ c.name }}</option>
    </select>
  </label>
  <p v-else class="hint mt-6">Each company has its own journals, and there are no companies yet.</p>
  <ErrorNote :text="error" />

  <section v-if="drafts.length" class="mt-8" aria-labelledby="drafts">
    <h2 id="drafts" class="section-title">Drafts</h2>
    <div class="card mt-3 overflow-x-auto p-0!">
      <table class="table">
        <thead>
          <tr><th>What for</th><th>Date</th><th>Saved by</th><th class="text-right!">Debits, {{ company?.currency }}</th><th><span class="sr-only">Actions</span></th></tr>
        </thead>
        <tbody>
          <tr v-for="d in drafts" :key="d.id">
            <td><RouterLink class="link" :to="draftAddress(d)">{{ d.description || 'Draft without a description' }}</RouterLink></td>
            <td class="whitespace-nowrap">{{ d.date && dayName(d.date) }}</td>
            <td>{{ d.savedBy }}</td>
            <td class="text-right">{{ totalOf(d) }}</td>
            <td>
              <div v-if="removing === d.id" class="flex flex-wrap items-center justify-end gap-2">
                <span>Remove this draft?</span>
                <button type="button" class="button button-small" :disabled="busy" @click="remove(d)">Remove</button>
                <button type="button" class="button-plain button-small" @click="removing = undefined">Keep</button>
              </div>
              <div v-else class="flex justify-end">
                <button type="button" class="button-plain button-small" :aria-label="`Remove draft ${d.description}`" @click="removing = d.id">Remove</button>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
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
