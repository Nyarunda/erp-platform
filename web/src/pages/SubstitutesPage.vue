<script setup lang="ts">
import { computed, ref } from 'vue'
import { call, type Absence, type Named } from '../api'
import ErrorNote from '../components/ErrorNote.vue'
import { dayName, today } from '../journals'
import { useSession } from '../stores/session'
import { useAction } from '../useAction'

const session = useSession()
const { busy, error, run } = useAction()
const absences = ref<Absence[]>()
const colleagues = ref<Named[]>([])
const empty = () => ({ userId: session.me!.userId, substituteId: null as number | null, first: today(), last: today() })
const form = ref(empty())
const removing = ref<number>()
const manages = computed(() => session.can('approvals.manage'))

const load = async () => {
  ;[absences.value, colleagues.value] = await Promise.all([call<Absence[]>('GET', 'substitutes'), call<Named[]>('GET', 'colleagues')])
}
void run(load)

/** Whole days, as the clock on this computer counts them. */
const startOf = (date: string, after = 0) => {
  const at = new Date(`${date}T00:00:00`)
  at.setDate(at.getDate() + after)
  return at.toISOString()
}
const localDay = (at: string, before = 0) => {
  const d = new Date(Date.parse(at) - before)
  return dayName([d.getFullYear(), String(d.getMonth() + 1).padStart(2, '0'), String(d.getDate()).padStart(2, '0')].join('-'))
}

const add = () =>
  run(async () => {
    const f = form.value
    await call('POST', 'substitutes', { userId: f.userId, substituteId: f.substituteId, startsAt: startOf(f.first), endsAt: startOf(f.last, 1) })
    form.value = empty()
    await load()
  }, 'Substitute saved')
const remove = (a: Absence) =>
  run(async () => {
    removing.value = undefined
    await call('DELETE', `substitutes/${a.id}`)
    await load()
  }, 'Substitute removed')
const mayRemove = (a: Absence) => manages.value || a.userId === session.me?.userId
const isNow = (a: Absence) => Date.parse(a.startsAt) <= Date.now()
</script>

<template>
  <h1 class="page-title">Substitutes</h1>
  <p class="hint max-w-2xl">Choose who answers approvals while you are away. On those days your substitute can answer everything that waits for you, and the records show that it was for you.</p>
  <ErrorNote :text="error" />
  <form class="card mt-4 grid items-end gap-4 sm:grid-cols-2 lg:grid-cols-[repeat(4,minmax(0,1fr))_auto]" @submit.prevent="add">
    <label v-if="manages" class="label">
      Who is away
      <select v-model="form.userId" class="input" name="user"><option v-for="c in colleagues" :key="c.id" :value="c.id">{{ c.name }}</option></select>
    </label>
    <label class="label">
      Substitute
      <select v-model="form.substituteId" class="input" name="substitute" required>
        <option :value="null" disabled>Choose</option>
        <option v-for="c in colleagues.filter((c) => c.id !== form.userId)" :key="c.id" :value="c.id">{{ c.name }}</option>
      </select>
    </label>
    <label class="label">First day <input v-model="form.first" type="date" class="input" name="first" required /></label>
    <label class="label">Last day <input v-model="form.last" type="date" class="input" name="last" :min="form.first" required /></label>
    <button class="button" :disabled="busy || !form.substituteId">Save</button>
  </form>
  <p v-if="absences && !absences.length" class="hint mt-6">No substitutes are set for today or later.</p>
  <div v-if="absences?.length" class="card mt-6 overflow-x-auto p-0!">
    <table class="table">
      <thead><tr><th>Away</th><th>Substitute</th><th>First day</th><th>Last day</th><th><span class="sr-only">Actions</span></th></tr></thead>
      <tbody>
        <tr v-for="a in absences" :key="a.id">
          <td>{{ a.user }}<span v-if="isNow(a)" class="badge badge-warning ml-1.5">Away now</span></td>
          <td>{{ a.substitute }}</td>
          <td class="whitespace-nowrap">{{ localDay(a.startsAt) }}</td>
          <td class="whitespace-nowrap">{{ localDay(a.endsAt, 1) }}</td>
          <td>
            <div v-if="removing === a.id" class="flex flex-wrap items-center justify-end gap-2">
              <span>Remove this substitute?</span>
              <button type="button" class="button button-small" :disabled="busy" @click="remove(a)">Remove</button>
              <button type="button" class="button-plain button-small" @click="removing = undefined">Keep</button>
            </div>
            <div v-else-if="mayRemove(a)" class="flex justify-end">
              <button type="button" class="button-plain button-small" :aria-label="`Remove ${a.substitute} for ${a.user}`" @click="removing = a.id">Remove</button>
            </div>
          </td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
