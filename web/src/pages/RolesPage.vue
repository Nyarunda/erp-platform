<script setup lang="ts">
import { Plus } from '@lucide/vue'
import { onMounted, ref } from 'vue'
import { call, type Role } from '../api'
import ErrorNote from '../components/ErrorNote.vue'
import { permissionLabels, permissionNames } from '../permissions'
import { useSession } from '../stores/session'
import { useAction } from '../useAction'

const session = useSession()
const { busy, error, run } = useAction()
const roles = ref<Role[]>()
const form = ref<Role>()
const removing = ref<Role>()

const load = async () => {
  roles.value = await call<Role[]>('GET', 'roles')
}
onMounted(() => run(load))

function edit(role?: Role) {
  error.value = ''
  removing.value = undefined
  form.value = role
    ? { ...role, permissions: [...role.permissions] }
    : { id: 0, name: '', administrator: false, permissions: [] }
}

const save = (role: Role) =>
  run(async () => {
    await (role.id ? call('PUT', `roles/${role.id}`, role) : call('POST', 'roles', role))
    form.value = undefined
    await Promise.all([load(), session.load()]) // the user may have this role too
  }, `${role.name} saved`)

const remove = (role: Role) =>
  run(async () => {
    removing.value = undefined
    await call('DELETE', `roles/${role.id}`)
    await load()
  }, `${role.name} removed`)
</script>

<template>
  <div class="flex flex-wrap items-center justify-between gap-3">
    <h1 class="page-title">Roles</h1>
    <button v-if="!form" type="button" class="button" @click="edit()"><Plus class="size-4" aria-hidden="true" />Add role</button>
  </div>
  <p class="mt-2 text-muted-foreground">A role is a list of what its users may do. Give roles to people on the Users page.</p>
  <ErrorNote :text="error" />

  <form v-if="form" class="card my-6 space-y-4" @submit.prevent="save(form)">
    <h2 class="section-title">{{ form.id ? 'Change role' : 'New role' }}</h2>
    <label class="label max-w-sm">Name <input v-model="form.name" class="input" name="name" maxlength="200" required /></label>
    <fieldset class="space-y-3">
      <legend class="label">Permissions</legend>
      <label v-for="(label, permission) in permissionLabels" :key="permission" class="flex items-start gap-3">
        <input v-model="form.permissions" type="checkbox" class="mt-0.5 check" :value="permission" :disabled="!session.can(String(permission))" />
        <span>{{ label.name }}<span class="hint mt-0 block">{{ label.hint }}</span></span>
      </label>
    </fieldset>
    <p class="hint">A role without permissions still lets a user sign in and see their companies.</p>
    <div class="flex gap-3">
      <button class="button" :disabled="busy">Save</button>
      <button type="button" class="button-plain" @click="form = undefined">Cancel</button>
    </div>
  </form>

  <div v-if="roles" class="card mt-6 overflow-x-auto p-0!">
    <table class="table">
      <thead>
        <tr><th>Role</th><th>Permissions</th><th><span class="sr-only">Actions</span></th></tr>
      </thead>
      <tbody>
        <tr v-for="r in roles" :key="r.id">
          <td>{{ r.name }}</td>
          <td>{{ r.administrator ? 'Everything' : permissionNames(r.permissions) || 'None' }}</td>
          <td class="text-right">
            <div v-if="removing?.id === r.id" class="flex flex-wrap items-center justify-end gap-2">
              <span>Remove this role?</span>
              <button type="button" class="button button-small" :disabled="busy" @click="remove(r)">Remove</button>
              <button type="button" class="button-plain button-small" @click="removing = undefined">Keep</button>
            </div>
            <div v-else-if="!r.administrator" class="flex justify-end gap-2">
              <button type="button" class="button-plain button-small" :aria-label="`Change ${r.name}`" @click="edit(r)">Change</button>
              <button type="button" class="button-plain button-small" :aria-label="`Remove ${r.name}`" @click="removing = r">Remove</button>
            </div>
          </td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
