<script setup lang="ts">
import { Check, Clock, X } from '@lucide/vue'
import { computed, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { call, type Approval, type Named } from '../api'
import { amountOf, approvalStatuses, timeName, waitedFor } from '../approvals'
import ErrorNote from '../components/ErrorNote.vue'
import { dayName, shown } from '../journals'
import { useNotifications } from '../stores/notifications'
import { useAction } from '../useAction'

const route = useRoute()
const news = useNotifications()
const { busy, error, run } = useAction()
const request = ref<Approval>()
const colleagues = ref<Named[]>([])
const comment = ref('')
/** The small form that is open. */
const form = ref<'reject' | 'pass' | 'approvers'>()
const other = ref<number | null>(null)

const load = async () => {
  request.value = await call<Approval>('GET', `approvals/${route.params.id}`)
  form.value = undefined
  comment.value = ''
  other.value = null
}
watch(
  () => route.params.id,
  (id) => {
    request.value = undefined
    if (id) void run(load)
  },
  { immediate: true },
)

const status = computed(() => approvalStatuses[request.value?.status ?? ''])
const stateOf = (step: number, r: Approval) =>
  step < r.step || ['approved', 'finished', 'outdated'].includes(r.status) ? 'done' : step > r.step ? 'later' : r.status === 'waiting' ? 'now' : 'ended'
/** Where the document itself is, while it can still be opened there. */
const documentAddress = (r: Approval) =>
  r.kind === 'journal' && r.document && r.status !== 'finished' ? { path: '/journals/new', query: { company: r.companyId, draft: r.document } } : undefined

const send = (what: string, body: unknown, done: string) =>
  run(async () => {
    await call('POST', `approvals/${route.params.id}/${what}`, body)
    // After passing it on, or as the last thing with a request, the page may still be read.
    await load()
    void news.count()
  }, done)

function openForm(which: 'pass' | 'approvers') {
  form.value = which
  comment.value = ''
  other.value = null
  void run(async () => (colleagues.value = await call<Named[]>('GET', 'colleagues')))
}
</script>

<template>
  <RouterLink class="link" to="/approvals">All approvals</RouterLink>
  <ErrorNote :text="error" />
  <template v-if="request">
    <div class="mt-3 flex flex-wrap items-start justify-between gap-3">
      <div>
        <h1 class="page-title">
          {{ [request.kindName, request.result].filter(Boolean).join(' ') }}: {{ request.title }}
          <span class="badge ml-1 align-middle" :class="status?.badge">{{ status?.name ?? request.status }}</span>
        </h1>
        <p class="hint">
          {{ amountOf(request) }}, {{ request.company }}. Sent by {{ request.sender }}, {{ timeName(request.sentAt) }}.
          <RouterLink v-if="documentAddress(request) && (request.mayWithdraw || request.status !== 'waiting')" class="link" :to="documentAddress(request)!">Open the draft</RouterLink>
        </p>
      </div>
      <button v-if="request.mayWithdraw" type="button" class="button-plain" :disabled="busy" @click="send('withdraw', undefined, 'Withdrawn')">Withdraw</button>
    </div>

    <form v-if="request.mayAnswer" class="card mt-4 space-y-3" aria-labelledby="answer" @submit.prevent="send('approve', { step: request.step, comment }, 'Approved')">
      <h2 id="answer" class="section-title">Your answer<template v-if="request.answersFor">, for {{ request.answersFor }}</template></h2>
      <template v-if="form === 'pass'">
        <label class="label max-w-sm">
          Colleague
          <select v-model="other" class="input" name="colleague"><option :value="null">Choose</option><option v-for="c in colleagues" :key="c.id" :value="c.id">{{ c.name }}</option></select>
        </label>
        <label class="label">Reason <input v-model="comment" class="input" name="reason" maxlength="500" /></label>
        <p class="hint">Your colleague answers for you. You can still answer too, and the first answer counts.</p>
        <div class="flex flex-wrap gap-2">
          <button type="button" class="button" :disabled="busy || !other || !comment.trim()" @click="send('pass', { userId: other, reason: comment }, 'Passed on')">Pass on</button>
          <button type="button" class="button-plain" @click="form = undefined">Cancel</button>
        </div>
      </template>
      <template v-else>
        <label class="label">
          {{ form === 'reject' ? 'What must change?' : 'Comment, if you like' }}
          <input v-model="comment" class="input" name="comment" maxlength="500" />
        </label>
        <div v-if="form === 'reject'" class="flex flex-wrap gap-2">
          <button type="button" class="button" :disabled="busy || !comment.trim()" @click="send('reject', { step: request.step, comment }, 'Rejected')">Reject</button>
          <button type="button" class="button-plain" @click="form = undefined">Cancel</button>
        </div>
        <div v-else class="flex flex-wrap gap-2">
          <button class="button" :disabled="busy"><Check class="size-4" aria-hidden="true" />Approve</button>
          <button type="button" class="button-plain" :disabled="busy" @click="form = 'reject'"><X class="size-4" aria-hidden="true" />Reject</button>
          <button type="button" class="button-plain" :disabled="busy" @click="openForm('pass')">Pass to a colleague</button>
        </div>
      </template>
    </form>
    <div v-if="request.stuck" class="card mt-4" role="note">
      Nobody can answer this step now. {{ request.mayAdd ? 'Add an approver below.' : 'Ask someone who manages approvals to add an approver.' }}
    </div>

    <div class="mt-4 grid items-start gap-4 xl:grid-cols-[minmax(0,1fr)_22rem]">
      <section class="min-w-0 space-y-4" aria-label="The document as it was sent">
        <p v-if="request.note" class="card"><span class="label">Message from {{ request.sender }}</span>{{ request.note }}</p>
        <dl v-if="request.picture?.facts.length" class="card grid gap-4 sm:grid-cols-3">
          <div v-for="f in request.picture.facts" :key="f.label"><dt class="text-muted-foreground">{{ f.label }}</dt><dd class="font-medium">{{ /^\d{4}-\d\d-\d\d$/.test(f.value) ? dayName(f.value) : f.value || 'None' }}</dd></div>
        </dl>
        <div v-if="request.picture?.rows.length" class="card overflow-x-auto p-0!">
          <table class="table">
            <thead><tr><th v-for="c in request.picture.columns" :key="c.name" :class="{ 'text-right!': c.number }">{{ c.name }}</th></tr></thead>
            <tbody>
              <tr v-for="(row, i) in request.picture.rows" :key="i">
                <td v-for="(cell, n) in row" :key="n" :class="{ 'text-right whitespace-nowrap': request.picture.columns[n]?.number }">{{ request.picture.columns[n]?.number && cell ? shown(cell) : cell }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>
      <section class="card" aria-labelledby="steps">
        <h2 id="steps" class="section-title">Steps</h2>
        <ol class="mt-2 divide-y divide-border">
          <li v-for="(t, i) in request.steps" :key="i" class="flex gap-2.5 py-3">
            <Check v-if="stateOf(i + 1, request) === 'done'" class="mt-0.5 size-4 shrink-0 text-success" aria-hidden="true" />
            <Clock v-else class="mt-0.5 size-4 shrink-0" :class="stateOf(i + 1, request) === 'now' ? 'text-warning' : 'text-muted-foreground'" aria-hidden="true" />
            <div class="min-w-0 space-y-1.5">
              <p class="font-medium">{{ t.name }}<span v-if="stateOf(i + 1, request) === 'now'" class="font-normal text-muted-foreground">, waiting {{ waitedFor(request.stepSince) }}</span></p>
              <p class="text-muted-foreground">
                {{ t.needed }} of {{ t.approvers.map((a) => (a.role ? `the role ${a.name}` : a.name) + (a.afterDays ? ` after ${a.afterDays} days` : '')).join(', ') }}
              </p>
              <p v-for="p in t.passes" :key="p.at">{{ p.from }} passed this to {{ p.to }}<span class="block text-muted-foreground">{{ p.reason }}</span></p>
              <p v-for="a in t.answers" :key="a.at">
                <span :class="a.approved ? 'text-success' : 'text-destructive'">{{ a.approved ? 'Approved' : 'Rejected' }}</span> by {{ a.user }}<template v-if="a.for">, for {{ a.for }}</template>
                <span class="block text-xs text-muted-foreground">{{ timeName(a.at) }}</span>
                <span v-if="a.comment" class="block">{{ a.comment }}</span>
              </p>
            </div>
          </li>
        </ol>
        <template v-if="request.mayAdd">
          <button v-if="form !== 'approvers'" type="button" class="button-plain button-small mt-2" @click="openForm('approvers')">Add an approver</button>
          <form v-else class="mt-2 space-y-3 border-t border-border pt-3" @submit.prevent="send('approvers', { userId: other, reason: comment }, 'Approver added')">
            <label class="label">
              New approver
              <select v-model="other" class="input" name="approver"><option :value="null">Choose</option><option v-for="c in colleagues" :key="c.id" :value="c.id">{{ c.name }}</option></select>
            </label>
            <label class="label">Reason <input v-model="comment" class="input" name="reason" maxlength="500" required /></label>
            <div class="flex gap-2">
              <button class="button button-small" :disabled="busy || !other">Add</button>
              <button type="button" class="button-plain button-small" @click="form = undefined">Cancel</button>
            </div>
          </form>
        </template>
        <p class="border-t border-border pt-3 text-muted-foreground">By the flow {{ request.flow }}.</p>
      </section>
    </div>
  </template>
</template>
