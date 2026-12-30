<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRouter } from 'vue-router'
import { call, type Report } from '../api'
import ErrorNote from '../components/ErrorNote.vue'
import { statementTypes, versionStatuses } from '../statements'
import { useAction } from '../useAction'

const { busy, error, run } = useAction()
const router = useRouter()
const reports = ref<Report[]>()
const copying = ref<{ reportId: number; version: number; from: string; name: string }>()
/** The statement that the user is asked about before it goes out of use. */
const retiring = ref<number>()
const time = new Intl.DateTimeFormat(undefined, { dateStyle: 'medium' })

const load = async () => {
  reports.value = await call<Report[]>('GET', 'reports')
}
void run(load)

const active = (r: Report) => r.versions.find((v) => v.status === 'active')
const draft = (r: Report) => r.versions.find((v) => v.status === 'draft')
const parts = computed(() => [
  { name: 'Your statements', hint: 'You can change these. A change becomes a new version, and the one in use stays until you replace it.', list: (reports.value ?? []).filter((r) => !r.standard) },
  { name: 'Standard statements', hint: 'These follow your account categories by themselves. They stay as they are, so copy one to change it.', list: (reports.value ?? []).filter((r) => r.standard) },
])
const address = (r: Report, version: number) => ({ path: `/statement-setup/${r.id}`, query: { version } })

function startCopy(r: Report) {
  error.value = ''
  copying.value = { reportId: r.id, version: (active(r) ?? r.versions[0]!).version, from: r.name, name: `${r.name}, copy` }
}
async function copy(c: NonNullable<typeof copying.value>) {
  let made: { id: number; version: number } | undefined
  await run(async () => {
    made = await call('POST', 'reports', { name: c.name, reportId: c.reportId, version: c.version })
  }, `${c.name} added as a draft`)
  if (made) await router.push({ path: `/statement-setup/${made.id}`, query: { version: made.version } })
}
const retire = (r: Report) =>
  run(async () => {
    retiring.value = undefined
    await call('POST', `reports/${r.id}/retire`)
    await load()
  }, `${r.name} is out of use`)
</script>

<template>
  <RouterLink class="link" to="/statements">Statements</RouterLink>
  <h1 class="page-title mt-3">Statement setup</h1>
  <p class="hint max-w-2xl">The rows and columns of each statement. All companies share them.</p>
  <ErrorNote :text="error" />

  <form v-if="copying" class="card mt-4 space-y-4" @submit.prevent="copy(copying)">
    <h2 class="section-title">Copy {{ copying.from }}</h2>
    <label class="label max-w-lg">Name of the new statement <input v-model="copying.name" class="input" name="name" maxlength="200" required /></label>
    <p class="hint">The copy starts as a draft. Nobody else sees it until you put it into use.</p>
    <div class="flex gap-3">
      <button class="button" :disabled="busy">Make the copy</button>
      <button type="button" class="button-plain" @click="copying = undefined">Cancel</button>
    </div>
  </form>

  <template v-if="reports">
    <section v-for="p in parts" :key="p.name" class="mt-8">
      <h2 class="section-title">{{ p.name }}</h2>
      <p class="hint max-w-2xl">{{ p.hint }}</p>
      <p v-if="!p.list.length" class="mt-3">There are none yet. Copy a standard statement to start.</p>
      <ul v-else class="card mt-3 divide-y divide-border p-0!">
        <li v-for="r in p.list" :key="r.id" class="p-4">
          <div class="flex flex-wrap items-start justify-between gap-3">
            <div class="min-w-0">
              <h3 class="font-medium">
                {{ r.name }}
                <span v-if="active(r)" class="badge badge-success ml-1.5">In use</span>
                <span v-else class="badge ml-1.5">Not in use</span>
                <span v-if="draft(r)" class="badge badge-warning ml-1.5">Has a draft</span>
              </h3>
              <p v-if="statementTypes[r.statement] !== r.name" class="text-muted-foreground">{{ statementTypes[r.statement] }}</p>
            </div>
            <div v-if="retiring === r.id" class="flex flex-wrap items-center gap-2">
              <span>Take {{ r.name }} out of use?</span>
              <button type="button" class="button button-small" :disabled="busy" @click="retire(r)">Take out of use</button>
              <button type="button" class="button-plain button-small" @click="retiring = undefined">Keep</button>
            </div>
            <div v-else class="flex flex-wrap gap-2">
              <RouterLink class="button-plain button-small" :aria-label="`${r.standard ? 'Look at' : 'Change'} ${r.name}`" :to="address(r, (draft(r) ?? active(r) ?? r.versions[0]!).version)">{{ r.standard ? 'Look at it' : 'Change' }}</RouterLink>
              <button type="button" class="button-plain button-small" :aria-label="`Copy ${r.name}`" @click="startCopy(r)">Copy</button>
              <button v-if="!r.standard && active(r)" type="button" class="button-plain button-small" :aria-label="`Take ${r.name} out of use`" @click="retiring = r.id">Take out of use</button>
            </div>
          </div>
          <details v-if="r.versions.length > 1 || !r.standard" class="mt-2">
            <summary class="cursor-pointer text-muted-foreground">Versions</summary>
            <ul class="mt-2 space-y-1">
              <li v-for="v in r.versions" :key="v.version">
                <RouterLink class="link" :to="address(r, v.version)">Version {{ v.version }}</RouterLink>
                {{ versionStatuses[v.status]?.name.toLowerCase() }}, saved {{ time.format(new Date(v.savedAt)) }}<template v-if="v.savedBy"> by {{ v.savedBy }}</template>
              </li>
            </ul>
          </details>
        </li>
      </ul>
    </section>
  </template>
</template>
