<script setup lang="ts">
import { ArrowDown, ArrowUp, Plus, X } from '@lucide/vue'
import { computed, ref } from 'vue'
import { call, type ApprovalSetup, type Approver, type Company, type Conditions, type Dimension, type Flow, type FlowStep } from '../api'
import { conditionWords } from '../approvals'
import ConditionFields from '../components/ConditionFields.vue'
import ErrorNote from '../components/ErrorNote.vue'
import RowActions from '../components/RowActions.vue'
import { plain, shown } from '../journals'
import { useAction } from '../useAction'

const mostSteps = 10
const { busy, error, run } = useAction()
const setup = ref<ApprovalSetup>()
const companies = ref<Company[]>([])
const dimensions = ref<Dimension[]>([])
const kind = ref('')
const flows = computed(() => setup.value?.flows.filter((f) => f.kind === kind.value) ?? [])
const users = computed(() => setup.value?.users.filter((u) => u.active) ?? [])
const roles = computed(() => setup.value?.roles ?? [])

/** Each step and approver has its own number while it is edited, so that the fields stay with it. */
type ApproverRow = { row: number; who: string; afterDays: number }
type StepRow = Omit<FlowStep, 'approvers' | 'remindDays'> & { row: number; remindDays: number | ''; approvers: ApproverRow[]; limited: boolean }
type Form = Omit<Flow, 'steps'> & { steps: StepRow[] }
const form = ref<Form>()
let rows = 0

const load = async () => {
  ;[setup.value, companies.value, dimensions.value] = await Promise.all([
    call<ApprovalSetup>('GET', 'approval-setup'), call<Company[]>('GET', 'companies'), call<Dimension[]>('GET', 'dimensions'),
  ])
  kind.value ||= setup.value.kinds[0]?.code ?? ''
}
void run(load)

const always: Conditions = { amountFrom: null, amountBelow: null, valueId: null, senderRoleId: null }
const typed = (c: Conditions): Conditions => ({
  amountFrom: c.amountFrom && shown(c.amountFrom), amountBelow: c.amountBelow && shown(c.amountBelow), valueId: c.valueId, senderRoleId: c.senderRoleId,
})
const sentAs = (c: Conditions): Conditions => ({
  amountFrom: c.amountFrom?.trim() ? plain(c.amountFrom) : null, amountBelow: c.amountBelow?.trim() ? plain(c.amountBelow) : null,
  valueId: c.valueId, senderRoleId: c.senderRoleId,
})
const isLimited = (c: Conditions) => !!(c.amountFrom || c.amountBelow || c.valueId || c.senderRoleId)

// An approver is written as user:3, role:2 or manager, so that one list offers all three.
const whoOf = (a: Approver) => (a.userId ? `user:${a.userId}` : a.roleId ? `role:${a.roleId}` : 'manager')
const approverRow = (who = '', afterDays = 0): ApproverRow => ({ row: ++rows, who, afterDays })
function approverOf(a: ApproverRow): Approver {
  const [type, id] = a.who.split(':')
  return { userId: type === 'user' ? Number(id) : null, roleId: type === 'role' ? Number(id) : null, afterDays: a.afterDays || 0 }
}
const newStep = (): StepRow => ({ ...always, row: ++rows, name: '', needed: 1, remindDays: 2, approvers: [approverRow()], limited: false })

function edit(flow?: Flow) {
  error.value = ''
  form.value = flow
    ? { ...flow, ...typed(flow), steps: flow.steps.map((t) => ({
        ...t, ...typed(t), row: ++rows, remindDays: t.remindDays ?? '', limited: isLimited(t), approvers: t.approvers.map((a) => approverRow(whoOf(a), a.afterDays)),
      })) }
    : { ...always, id: 0, kind: kind.value, name: '', active: true, allowOwn: false, companyId: null, steps: [newStep()] }
}
const complete = computed(() => form.value?.steps.every((t) => t.name.trim() && t.approvers.length && t.approvers.every((a) => a.who)) ?? false)

const save = (f: Form) =>
  run(async () => {
    const body: Flow = {
      id: f.id, kind: f.kind, name: f.name, active: f.active, allowOwn: f.allowOwn, companyId: f.companyId, ...sentAs(f),
      steps: f.steps.map((t) => ({
        ...sentAs(t.limited ? t : always), name: t.name, needed: t.needed || 1, remindDays: t.remindDays || null, approvers: t.approvers.map(approverOf),
      })),
    }
    await (f.id ? call('PUT', `approval-flows/${f.id}`, body) : call('POST', 'approval-flows', body))
    form.value = undefined
    await load()
  }, `Flow ${f.name} saved`)
const remove = (f: Flow) =>
  run(async () => {
    await call('DELETE', `approval-flows/${f.id}`)
    await load()
  }, `Flow ${f.name} removed`)
const move = (index: number, by: number) =>
  run(async () => {
    const ids = flows.value.map((f) => f.id)
    ids.splice(index + by, 0, ...ids.splice(index, 1))
    await call('PUT', 'approval-order', { kind: kind.value, ids })
    await load()
  }, 'Order saved')
const moveStep = (index: number, by: number) => form.value!.steps.splice(index + by, 0, ...form.value!.steps.splice(index, 1))

const setManager = (user: { id: number; name: string }, managerId: number | null) =>
  run(async () => {
    await call('PUT', 'approval-managers', { userId: user.id, managerId })
    await load()
  }, `Manager of ${user.name} saved`)

const approverName = (a: Approver) => {
  const name = a.userId ? setup.value?.users.find((u) => u.id === a.userId)?.name : a.roleId ? `the role ${roles.value.find((r) => r.id === a.roleId)?.name}` : 'the manager of the sender'
  return a.afterDays ? `${name} after ${a.afterDays} days` : name
}
const flowWords = (f: Flow) =>
  [f.companyId ? companies.value.find((c) => c.id === f.companyId)?.name : 'All companies', conditionWords(f, dimensions.value, roles.value)].filter(Boolean).join(', ')
const stepWords = (t: FlowStep) => {
  const when = conditionWords(t, dimensions.value, roles.value)
  return `${t.name}: ${t.needed} of ${t.approvers.map(approverName).join(', ')}${when ? `. Only ${when}` : ''}`
}
</script>

<template>
  <h1 class="page-title">Approval setup</h1>
  <p class="hint max-w-2xl">A flow says who approves a type of document. The first active flow that fits a document counts. Without one, the document needs no approval.</p>
  <ErrorNote :text="error" />

  <template v-if="setup">
    <div class="mt-4 flex flex-wrap items-end justify-between gap-3">
      <label class="label w-full max-w-sm">
        Type of document
        <select v-model="kind" class="input" name="kind" :disabled="!!form"><option v-for="k in setup.kinds" :key="k.code" :value="k.code">{{ k.name }}</option></select>
      </label>
      <button v-if="!form" type="button" class="button" @click="edit()"><Plus class="size-4" aria-hidden="true" />Add flow</button>
    </div>

    <form v-if="form" class="card mt-4 space-y-6" @submit.prevent="save(form)">
      <h2 class="section-title">{{ form.id ? 'Change flow' : 'New flow' }}</h2>
      <div class="grid gap-4 sm:grid-cols-2">
        <label class="label">Name of the flow <input v-model="form.name" class="input" name="name" maxlength="200" placeholder="Such as Large journals" required /></label>
        <label class="label">
          Company
          <select v-model="form.companyId" class="input" name="company"><option :value="null">All companies</option><option v-for="c in companies" :key="c.id" :value="c.id">{{ c.name }}</option></select>
        </label>
      </div>
      <fieldset>
        <legend class="label">Which documents</legend>
        <p class="hint mb-3">Leave a field open when it does not matter. Amounts are in the currency of the company.</p>
        <ConditionFields :model-value="form" :dimensions="dimensions" :roles="roles" />
      </fieldset>
      <div class="space-y-3">
        <h3 class="label">Steps</h3>
        <p v-if="!form.steps.length" class="hint">Without a step, these documents need no approval.</p>
        <fieldset v-for="(t, i) in form.steps" :key="t.row" class="space-y-4 rounded-lg border border-border p-4">
          <legend class="sr-only">Step {{ i + 1 }}</legend>
          <div class="flex items-center justify-between gap-2">
            <span class="font-medium">Step {{ i + 1 }}</span>
            <span class="flex">
              <button type="button" class="button-icon" :disabled="!i" :aria-label="`Move step ${i + 1} up`" @click="moveStep(i, -1)"><ArrowUp class="size-4" aria-hidden="true" /></button>
              <button type="button" class="button-icon" :disabled="i === form.steps.length - 1" :aria-label="`Move step ${i + 1} down`" @click="moveStep(i, 1)"><ArrowDown class="size-4" aria-hidden="true" /></button>
              <button type="button" class="button-icon" :aria-label="`Remove step ${i + 1}`" @click="form.steps.splice(i, 1)"><X class="size-4" aria-hidden="true" /></button>
            </span>
          </div>
          <div class="grid gap-4 sm:grid-cols-3">
            <label class="label">Name <input v-model="t.name" class="input" :name="`step-${i + 1}`" maxlength="200" placeholder="Such as Finance manager" required /></label>
            <label class="label">How many must approve <input v-model.number="t.needed" type="number" min="1" max="20" class="input" :name="`needed-${i + 1}`" required /></label>
            <label class="label">Remind after days <input v-model.number="t.remindDays" type="number" min="1" max="90" class="input" :name="`remind-${i + 1}`" placeholder="Never" /></label>
          </div>
          <div class="space-y-2">
            <span class="label">Approvers</span>
            <div v-for="(a, n) in t.approvers" :key="a.row" class="flex flex-wrap items-center gap-2">
              <select v-model="a.who" class="input mt-0 w-auto min-w-52 flex-1" :aria-label="`Approver ${n + 1} of step ${i + 1}`">
                <option value="" disabled>Choose</option>
                <option value="manager">The manager of the sender</option>
                <optgroup label="Roles"><option v-for="r in roles" :key="r.id" :value="`role:${r.id}`">Anyone with the role {{ r.name }}</option></optgroup>
                <optgroup label="Users"><option v-for="u in users" :key="u.id" :value="`user:${u.id}`">{{ u.name }}</option></optgroup>
              </select>
              <label class="flex items-center gap-2 whitespace-nowrap">joins after <input v-model.number="a.afterDays" type="number" min="0" max="90" class="input mt-0 w-20" :aria-label="`Days before approver ${n + 1} of step ${i + 1} joins`" /> days</label>
              <button type="button" class="button-icon" :aria-label="`Remove approver ${n + 1} of step ${i + 1}`" @click="t.approvers.splice(n, 1)"><X class="size-4" aria-hidden="true" /></button>
            </div>
            <button type="button" class="button-plain button-small" @click="t.approvers.push(approverRow())">Add approver</button>
          </div>
          <label class="flex items-center gap-3"><input v-model="t.limited" type="checkbox" class="check" /> Only for some of these documents</label>
          <ConditionFields v-if="t.limited" :model-value="t" :dimensions="dimensions" :roles="roles" />
        </fieldset>
        <button type="button" class="button-plain button-small" :disabled="form.steps.length >= mostSteps" @click="form.steps.push(newStep())"><Plus class="size-4" aria-hidden="true" />Add step</button>
      </div>
      <div class="space-y-3">
        <label class="flex items-center gap-3"><input v-model="form.active" type="checkbox" class="check" name="active" /> This flow is active</label>
        <label class="flex items-center gap-3"><input v-model="form.allowOwn" type="checkbox" class="check" name="own" /> People may approve their own documents. Only for very small teams</label>
      </div>
      <div class="flex gap-3">
        <button class="button" :disabled="busy || !complete">Save</button>
        <button type="button" class="button-plain" @click="form = undefined">Cancel</button>
      </div>
      <p class="hint">Requests that were sent already keep the steps they were sent with.</p>
    </form>

    <p v-else-if="!flows.length" class="hint mt-6">There is no flow, so approval is off for this type of document.</p>
    <ol v-else class="card mt-4 divide-y divide-border p-0!">
      <li v-for="(f, i) in flows" :key="f.id" class="flex flex-wrap items-start justify-between gap-3 p-4">
        <div class="min-w-0 flex-1">
          <h2 class="font-medium">{{ i + 1 }}. {{ f.name }}<span v-if="!f.active" class="badge ml-1.5">Switched off</span><span v-if="f.allowOwn" class="badge badge-warning ml-1.5">Own documents allowed</span></h2>
          <p class="text-muted-foreground">{{ flowWords(f) }}</p>
          <ol v-if="f.steps.length" class="mt-2 list-inside list-decimal"><li v-for="(t, n) in f.steps" :key="n">{{ stepWords(t) }}</li></ol>
          <p v-else class="mt-2">No approval needed</p>
        </div>
        <div class="flex items-center gap-1">
          <button type="button" class="button-icon" :disabled="busy || !i" :aria-label="`Move ${f.name} up`" @click="move(i, -1)"><ArrowUp class="size-4" aria-hidden="true" /></button>
          <button type="button" class="button-icon" :disabled="busy || i === flows.length - 1" :aria-label="`Move ${f.name} down`" @click="move(i, 1)"><ArrowDown class="size-4" aria-hidden="true" /></button>
          <RowActions :name="`flow ${f.name}`" :busy="busy" @change="edit(f)" @remove="remove(f)" />
        </div>
      </li>
    </ol>

    <section class="mt-8" aria-labelledby="managers">
      <h2 id="managers" class="section-title">Managers</h2>
      <p class="hint">For steps that ask the manager of the sender.</p>
      <div class="card mt-3 overflow-x-auto p-0!">
        <table class="table">
          <thead><tr><th>User</th><th>Manager</th></tr></thead>
          <tbody>
            <tr v-for="u in users" :key="u.id">
              <td>{{ u.name }}</td>
              <td>
                <select class="input mt-0 max-w-sm" :value="u.managerId ?? ''" :disabled="busy" :aria-label="`Manager of ${u.name}`" @change="setManager(u, Number(($event.target as HTMLSelectElement).value) || null)">
                  <option value="">None</option>
                  <option v-for="m in users.filter((m) => m.id !== u.id)" :key="m.id" :value="m.id">{{ m.name }}</option>
                </select>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>
  </template>
</template>
