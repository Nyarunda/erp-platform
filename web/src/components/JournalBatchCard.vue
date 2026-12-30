<script setup lang="ts">
import { computed, ref } from 'vue'
import { call, type Draft, type JournalBatch } from '../api'
import { draftName, draftTotal } from '../journals'
import { useProgress } from '../stores/progress'
import DraftTable from './DraftTable.vue'
import RowActions from './RowActions.vue'

const props = defineProps<{ batch: JournalBatch; drafts: Draft[]; companyId: number; currency?: string; busy: boolean; approval: boolean }>()
const emit = defineEmits<{ rename: [name: string]; remove: []; removeDraft: [draft: Draft]; posted: [count: number]; sent: [count: number] }>()

const progress = useProgress()
const asking = ref(false)
const name = ref<string>()
const many = 10 // a longer list starts closed
const count = computed(() => `${props.drafts.length} ${props.drafts.length === 1 ? 'draft' : 'drafts'}`)

/** Oldest first, so that the numbers follow the order in which the drafts were made. */
async function work(check: boolean) {
  asking.value = false
  const { done, problems } = await progress.runAll(
    `${check ? 'Checking' : 'Posting'} ${props.batch.name}`,
    props.drafts.toSorted((a, b) => a.id - b.id),
    (d) => `${draftName(d)}, ${draftTotal(d)}`,
    async (d) => {
      const answer = await call<{ warning?: string }>('POST', `companies/${props.companyId}/journal-drafts/${d.id}/post`, { version: d.version, check })
      return answer?.warning
    },
  )
  if (!check) emit('posted', done - problems.length)
}

/** Drafts that wait or are approved already are not sent again. */
const toSend = computed(() => props.drafts.filter((d) => !['waiting', 'approved'].includes(d.approval?.status ?? '')))
async function send() {
  let requests = 0
  await progress.runAll(
    `Sending ${props.batch.name}`,
    toSend.value.toSorted((a, b) => a.id - b.id),
    (d) => `${draftName(d)}, ${draftTotal(d)}`,
    async (d) => {
      const { requestId } = await call<{ requestId: number }>('POST', `companies/${props.companyId}/journal-drafts/${d.id}/send`, { version: d.version, note: '' })
      if (requestId) requests++
    },
  )
  emit('sent', requests)
}

function rename() {
  emit('rename', name.value!)
  name.value = undefined
}
</script>

<template>
  <section class="card p-0!" :aria-label="batch.name">
    <div class="flex flex-wrap items-center justify-between gap-3 p-4">
      <form v-if="name !== undefined" class="flex flex-wrap items-end gap-2" @submit.prevent="rename">
        <label class="label">Name of the batch <input v-model="name" class="input" name="batch-name" maxlength="100" required /></label>
        <button class="button" :disabled="busy">Save</button>
        <button type="button" class="button-plain" @click="name = undefined">Cancel</button>
      </form>
      <div v-else>
        <h3 class="font-medium">{{ batch.name }}</h3>
        <p class="hint mt-0">{{ count }}</p>
      </div>
      <div v-if="asking" class="flex flex-wrap items-center gap-2">
        <span>Post {{ count }}?</span>
        <button type="button" class="button button-small" :disabled="busy" @click="work(false)">Post</button>
        <button type="button" class="button-plain button-small" @click="asking = false">Cancel</button>
      </div>
      <div v-else class="flex flex-wrap items-center gap-2">
        <RouterLink class="button-plain button-small" :to="{ path: '/journals/new', query: { company: companyId, batch: batch.id } }">Add journal</RouterLink>
        <template v-if="drafts.length">
          <button type="button" class="button-plain button-small" :disabled="busy" @click="work(true)">Check</button>
          <button v-if="approval && toSend.length" type="button" class="button-plain button-small" :disabled="busy" @click="send">Send for approval</button>
          <button type="button" class="button button-small" :disabled="busy" @click="asking = true">Post all</button>
        </template>
        <RowActions :name="`batch ${batch.name}`" :busy="busy" @change="name = batch.name" @remove="emit('remove')" />
      </div>
    </div>
    <details v-if="drafts.length" class="border-t border-border" :open="drafts.length <= many">
      <summary class="cursor-pointer px-4 py-2 text-muted-foreground">Drafts</summary>
      <div class="relative overflow-x-auto"><DraftTable :drafts="drafts" :company-id="companyId" :currency="currency" :busy="busy" @remove="emit('removeDraft', $event)" /></div>
    </details>
  </section>
</template>
