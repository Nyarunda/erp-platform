<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { call, type Approval } from '../api'
import { amountOf, approvalStatuses, waitedFor } from '../approvals'
import ErrorNote from '../components/ErrorNote.vue'
import { useNotifications } from '../stores/notifications'
import { useProgress } from '../stores/progress'
import { useSession } from '../stores/session'
import { useToasts } from '../stores/toasts'
import { useAction } from '../useAction'

const pageSize = 50 // the server sends at most this many, except of those that wait
const session = useSession()
const progress = useProgress()
const toasts = useToasts()
const news = useNotifications()
const route = useRoute()
const router = useRouter()
const { busy, error, run } = useAction()

const lists = [
  { name: 'waiting', label: 'Waiting for you', empty: 'Nothing waits for your approval.' },
  { name: 'sent', label: 'Sent by you', empty: 'You have not sent anything for approval.' },
  { name: 'answered', label: 'Answered by you', empty: 'You have not answered any request.' },
  { name: 'all', label: 'All', empty: 'Nothing was sent for approval yet.' },
]
const mayOpen = computed(() => lists.filter((l) => l.name !== 'all' || session.canIn('approvals.view')))
const list = computed(() => mayOpen.value.find((l) => l.name === route.query.list) ?? lists[0]!)
const rows = ref<Approval[]>()
const hasOlder = ref(false)
const chosen = ref<number[]>([])
const asking = ref(false)

const load = async () => {
  rows.value = await call<Approval[]>('GET', `approvals?list=${list.value.name}`)
  hasOlder.value = list.value.name !== 'waiting' && rows.value.length === pageSize
}
watch(
  () => list.value.name,
  () => {
    rows.value = undefined
    chosen.value = []
    asking.value = false
    void run(load)
  },
  { immediate: true },
)
const loadOlder = () =>
  run(async () => {
    const older = await call<Approval[]>('GET', `approvals?list=${list.value.name}&before=${rows.value!.at(-1)!.id}`)
    rows.value!.push(...older)
    hasOlder.value = older.length === pageSize
  })

const allChosen = computed({
  get: () => !!rows.value?.length && chosen.value.length === rows.value.length,
  set: (all) => (chosen.value = all ? rows.value!.map((r) => r.id) : []),
})

async function approve() {
  asking.value = false
  const { done, problems } = await progress.runAll(
    'Approving',
    rows.value!.filter((r) => chosen.value.includes(r.id)),
    (r) => `${r.kindName}: ${r.title}, ${amountOf(r)}`,
    (r) => call('POST', `approvals/${r.id}/approve`, { step: r.step, comment: '' }),
  )
  const count = done - problems.length
  if (count) toasts.show(count === 1 ? '1 request approved' : `${count} requests approved`)
  chosen.value = []
  await run(load)
  void news.count()
}
</script>

<template>
  <h1 class="page-title">Approvals</h1>
  <p class="hint">Documents that need a second person before they count.</p>
  <nav class="mt-4 flex flex-wrap gap-2" aria-label="Lists">
    <button
      v-for="l in mayOpen" :key="l.name" type="button" class="button-plain button-small" :class="{ 'bg-accent!': l === list }" :aria-current="l === list ? 'page' : undefined"
      @click="router.replace({ query: l.name === 'waiting' ? {} : { list: l.name } })"
    >
      {{ l.label }}
    </button>
  </nav>
  <ErrorNote :text="error" />
  <p v-if="rows && !rows.length" class="hint mt-6">{{ list.empty }}</p>
  <template v-if="rows?.length">
    <div v-if="list.name === 'waiting'" class="mt-4 flex min-h-9 flex-wrap items-center gap-3">
      <template v-if="asking">
        <span>Approve {{ chosen.length }} without opening {{ chosen.length === 1 ? 'it' : 'them' }}?</span>
        <button type="button" class="button button-small" @click="approve">Approve</button>
        <button type="button" class="button-plain button-small" @click="asking = false">Cancel</button>
      </template>
      <button v-else type="button" class="button button-small" :disabled="busy || !chosen.length" @click="asking = true">
        Approve chosen<template v-if="chosen.length">, {{ chosen.length }}</template>
      </button>
    </div>
    <div class="card mt-3 overflow-x-auto p-0!">
      <table class="table">
        <thead>
          <tr>
            <th v-if="list.name === 'waiting'" class="w-10"><input v-model="allChosen" type="checkbox" class="check" aria-label="Choose all" /></th>
            <th>Document</th><th>Sent by</th><th class="text-right!">Amount</th><th>{{ list.name === 'waiting' ? 'Step' : 'State' }}</th><th>Waiting</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="r in rows" :key="r.id">
            <td v-if="list.name === 'waiting'"><input v-model="chosen" type="checkbox" class="check" :value="r.id" :aria-label="`Choose ${r.title}`" /></td>
            <td>
              <RouterLink class="link" :to="`/approvals/${r.id}`">{{ r.title }}</RouterLink>
              <span class="block text-xs text-muted-foreground">{{ [r.kindName, r.result].filter(Boolean).join(' ') }}, {{ r.company }}</span>
            </td>
            <td>{{ r.sender }}</td>
            <td class="text-right whitespace-nowrap">{{ amountOf(r) }}</td>
            <td>
              <template v-if="list.name === 'waiting'">{{ r.steps[r.step - 1]?.name }}<span v-if="r.answersFor" class="badge ml-1.5">For {{ r.answersFor }}</span></template>
              <template v-else>
                <span class="badge" :class="approvalStatuses[r.status]?.badge">{{ approvalStatuses[r.status]?.name ?? r.status }}</span>
                <span v-if="r.stuck" class="badge badge-destructive ml-1.5">Nobody can answer</span>
                <span v-if="r.status === 'waiting'" class="block text-xs text-muted-foreground">{{ r.steps[r.step - 1]?.name }}</span>
              </template>
            </td>
            <td class="whitespace-nowrap">{{ r.status === 'waiting' ? waitedFor(r.stepSince) : '' }}</td>
          </tr>
        </tbody>
      </table>
    </div>
    <button v-if="hasOlder" type="button" class="button-plain mt-4" :disabled="busy" @click="loadOlder">Show older</button>
  </template>
</template>
