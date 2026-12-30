<script setup lang="ts">
import { Plus } from '@lucide/vue'
import { onMounted, ref } from 'vue'
import { call, type Assignment, type Company, type Dimension, type Role, type User } from '../api'
import ErrorNote from '../components/ErrorNote.vue'
import SetUpLink from '../components/SetUpLink.vue'
import { useSession } from '../stores/session'
import { indent, inOrder } from '../tree'
import { useAction } from '../useAction'

const session = useSession()
const { busy, error, run } = useAction()
const users = ref<User[]>()
const roles = ref<Role[]>([])
const companies = ref<Company[]>([])
const dimensions = ref<Dimension[]>([])
const form = ref<User>()
const resetting = ref<User>()
const link = ref<{ token: string; name: string }>()

const load = async () => {
  ;[users.value, roles.value, companies.value, dimensions.value] = await Promise.all([
    call<User[]>('GET', 'users'),
    call<Role[]>('GET', 'roles'),
    call<Company[]>('GET', 'companies'),
    call<Dimension[]>('GET', 'dimensions'),
  ])
}
onMounted(() => run(load))

function edit(user?: User) {
  error.value = ''
  link.value = undefined
  resetting.value = undefined
  form.value = user
    ? { ...user, roles: user.roles.map((r) => ({ ...r })) }
    : { id: 0, email: '', name: '', active: true, setUp: false, roles: [] }
}

const save = (user: User) =>
  run(async () => {
    if (user.id) {
      await call('PUT', `users/${user.id}`, user)
    } else {
      const { token } = await call<{ token: string }>('POST', 'users', user)
      link.value = { token, name: user.name }
    }
    form.value = undefined
    await load()
  }, `${user.name} saved`)

const reset = (user: User) =>
  run(async () => {
    resetting.value = undefined
    link.value = undefined
    const { token } = await call<{ token: string }>('POST', `users/${user.id}/reset`)
    link.value = { token, name: user.name }
    await load()
  }, `Sign-in of ${user.name} reset`)

const state = (user: User) => (!user.active ? 'Switched off' : user.setUp ? 'Active' : 'Waiting for set-up')

const stateStyle = (user: User) => (!user.active ? '' : user.setUp ? 'badge-success' : 'badge-warning')

function roleText(given: Assignment) {
  const role = roles.value.find((r) => r.id === given.roleId)?.name
  const company = companies.value.find((c) => c.id === given.companyId)?.name
  const limits = dimensions.value.flatMap((d) => d.values.map((v) => ({ id: v.id, text: `, ${d.name} ${v.name} only` })))
  const limit = limits.find((l) => l.id === given.valueId)?.text ?? ''
  return `${role}, ${given.companyId === null ? 'all companies' : company}${limit}`
}
</script>

<template>
  <div class="flex flex-wrap items-center justify-between gap-3">
    <h1 class="page-title">Users</h1>
    <button v-if="!form" type="button" class="button" @click="edit()"><Plus class="size-4" aria-hidden="true" />Add user</button>
  </div>
  <ErrorNote :text="error" />
  <SetUpLink v-if="link" v-bind="link" @close="link = undefined" />

  <form v-if="form" class="card my-6 space-y-5" @submit.prevent="save(form)">
    <h2 class="section-title">{{ form.id ? `Change ${form.email}` : 'New user' }}</h2>
    <div class="grid gap-4 sm:grid-cols-2">
      <label class="label">Name <input v-model="form.name" class="input" name="name" maxlength="200" required /></label>
      <label v-if="!form.id" class="label">Email <input v-model="form.email" class="input" name="email" type="email" required /></label>
    </div>
    <fieldset class="space-y-3">
      <legend class="label">Roles</legend>
      <p v-if="!form.roles.length" class="hint">Without a role, the user can sign in but sees nothing.</p>
      <div v-for="(given, i) in form.roles" :key="i" class="flex flex-wrap gap-3">
        <select v-model="given.roleId" class="input mt-0 w-auto min-w-40 flex-1" aria-label="Role">
          <option v-for="r in roles" :key="r.id" :value="r.id">{{ r.name }}</option>
        </select>
        <select v-model="given.companyId" class="input mt-0 w-auto min-w-40 flex-1" aria-label="Company">
          <option :value="null">All companies</option>
          <option v-for="c in companies" :key="c.id" :value="c.id">{{ c.name }}</option>
        </select>
        <select v-model="given.valueId" class="input mt-0 w-auto min-w-40 flex-1" aria-label="Limited to">
          <option :value="null">No limit</option>
          <optgroup v-for="d in dimensions.filter((d) => d.values.length)" :key="d.id" :label="d.name">
            <option v-for="v in inOrder(d.values)" :key="v.row.id" :value="v.row.id">{{ indent(v.depth) }}{{ v.row.name }}</option>
          </optgroup>
        </select>
        <button type="button" class="button-plain" @click="form.roles.splice(i, 1)">Remove</button>
      </div>
      <p v-if="form.roles.length && dimensions.some((d) => d.values.length)" class="hint">
        A role limited to a branch or other value also covers everything inside it.
      </p>
      <button
        type="button"
        class="button-plain button-small"
        :disabled="!roles.length"
        @click="form.roles.push({ roleId: roles[roles.length - 1]!.id, companyId: null, valueId: null })"
      >
        Add role
      </button>
    </fieldset>
    <label v-if="form.id" class="flex items-center gap-3">
      <input v-model="form.active" type="checkbox" class="check" name="active" /> Can sign in
    </label>
    <div class="flex gap-3">
      <button class="button" :disabled="busy">Save</button>
      <button type="button" class="button-plain" @click="form = undefined">Cancel</button>
    </div>
  </form>

  <div v-if="users" class="card mt-6 overflow-x-auto p-0!">
    <table class="table">
      <thead>
        <tr><th>User</th><th>Roles</th><th>State</th><th><span class="sr-only">Actions</span></th></tr>
      </thead>
      <tbody>
        <tr v-for="u in users" :key="u.id">
          <td><span class="font-medium">{{ u.name }}</span><span class="block text-muted-foreground">{{ u.email }}</span></td>
          <td>
            <span v-for="(given, i) in u.roles" :key="i" class="block">{{ roleText(given) }}</span>
            <span v-if="!u.roles.length">None</span>
          </td>
          <td><span class="badge" :class="stateStyle(u)">{{ state(u) }}</span></td>
          <td class="text-right">
            <span v-if="u.id === session.me?.userId" class="text-muted-foreground">You</span>
            <div v-else-if="resetting?.id === u.id" class="flex flex-wrap items-center justify-end gap-2">
              <span>The old password and phone stop working.</span>
              <button type="button" class="button button-small" :disabled="busy" @click="reset(u)">Reset</button>
              <button type="button" class="button-plain button-small" @click="resetting = undefined">Keep</button>
            </div>
            <div v-else class="flex justify-end gap-2">
              <button type="button" class="button-plain button-small" :aria-label="`Change ${u.name}`" @click="edit(u)">Change</button>
              <button v-if="u.active" type="button" class="button-plain button-small whitespace-nowrap" :aria-label="`Reset sign-in of ${u.name}`" @click="resetting = u">
                Reset sign-in
              </button>
            </div>
          </td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
