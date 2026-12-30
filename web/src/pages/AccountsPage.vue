<script setup lang="ts">
import { Lock, Plus } from '@lucide/vue'
import { computed, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { call, type Account, type Category } from '../api'
import ErrorNote from '../components/ErrorNote.vue'
import ParentSelect from '../components/ParentSelect.vue'
import RowActions from '../components/RowActions.vue'
import { accountTypes } from '../finance'
import { useSession } from '../stores/session'
import { indent, inOrder, outside } from '../tree'
import { useAction } from '../useAction'

const session = useSession()
const { busy, error, run } = useAction()
const companies = computed(() => (session.me?.companies ?? []).filter((c) => session.canIn('accounts.view', c.id)))
const asked = Number(useRoute().query.company)
const companyId = ref((companies.value.find((c) => c.id === asked) ?? companies.value[0])?.id)
const company = computed(() => companies.value.find((c) => c.id === companyId.value))
const categories = ref<Category[]>([])
const accounts = ref<Account[]>()
const form = ref<Account>()

const mayChange = computed(() => companyId.value !== undefined && session.canIn('accounts.manage', companyId.value))
const kindOf = (categoryId: number) => categories.value.find((c) => c.id === categoryId)?.kind ?? ''
const kind = computed(() => kindOf(form.value?.categoryId ?? 0))
const types = computed(() => Object.entries(accountTypes).filter(([, type]) => type.kinds.includes(kind.value)))
const groups = computed(() => outside(accounts.value ?? [], form.value?.id ?? 0).filter((a) => a.group && kindOf(a.categoryId) === kind.value))

const load = async () => {
  ;[categories.value, accounts.value] = await Promise.all([
    call<Category[]>('GET', 'categories'),
    call<Account[]>('GET', `companies/${companyId.value}/accounts`),
  ])
}
watch(
  companyId,
  () => {
    form.value = undefined
    accounts.value = undefined
    if (companyId.value !== undefined) void run(load)
  },
  { immediate: true },
)

function edit(account?: Account) {
  error.value = ''
  form.value = account
    ? { ...account }
    : {
        id: 0, code: '', name: '', parentId: null, group: false, categoryId: inOrder(categories.value)[0]!.row.id,
        type: 'general', currency: null, active: true, control: false, keptFor: '',
      }
}

/** Clears the choices that the new category or a group does not allow. */
function tidy() {
  const account = form.value
  if (!account) return
  if (!types.value.some(([type]) => type === account.type)) account.type = 'general'
  if (!groups.value.some((g) => g.id === account.parentId)) account.parentId = null
  if (account.group) Object.assign(account, { type: 'general', currency: null, active: true })
}

const save = (account: Account) =>
  run(async () => {
    const address = `companies/${companyId.value}/accounts`
    const body = { ...account, currency: account.currency || null }
    await (account.id ? call('PUT', `${address}/${account.id}`, body) : call('POST', address, body))
    form.value = undefined
    await load()
  }, `${account.name} saved`)

const remove = (account: Account) =>
  run(async () => {
    await call('DELETE', `companies/${companyId.value}/accounts/${account.id}`)
    await load()
  }, `${account.name} removed`)
</script>

<template>
  <div class="flex flex-wrap items-center justify-between gap-3">
    <div>
      <h1 class="page-title">Accounts</h1>
      <p class="hint">Each company has its own chart of accounts.</p>
    </div>
    <button v-if="mayChange && accounts && categories.length && !form" type="button" class="button" @click="edit()"><Plus class="size-4" aria-hidden="true" />Add account</button>
  </div>
  <label v-if="companies.length" class="label mt-4 max-w-sm">
    Company
    <select v-model="companyId" class="input" name="company" :disabled="busy">
      <option v-for="c in companies" :key="c.id" :value="c.id">{{ c.name }}</option>
    </select>
  </label>
  <p v-else class="mt-6 text-muted-foreground">Each company has its own accounts, and there are no companies yet.</p>
  <ErrorNote :text="error" />

  <form v-if="form" class="card my-6 space-y-4" @submit.prevent="save(form)">
    <h2 class="section-title">{{ form.id ? 'Change account' : 'New account' }}</h2>
    <div class="grid gap-4 sm:grid-cols-[1fr_2fr]">
      <label class="label">Code <input v-model="form.code" class="input uppercase" name="code" maxlength="20" required /></label>
      <label class="label">Name <input v-model="form.name" class="input" name="name" maxlength="200" required /></label>
    </div>
    <label class="flex items-start gap-3">
      <input v-model="form.group" type="checkbox" class="mt-0.5 check" name="group" @change="tidy" />
      <span>Group<span class="hint mt-0 block">A group holds other accounts. Nothing can be posted to it.</span></span>
    </label>
    <div class="grid gap-4 sm:grid-cols-2">
      <label class="label">
        Category
        <select v-model="form.categoryId" class="input" name="category" @change="tidy">
          <option v-for="{ row, depth } in inOrder(categories)" :key="row.id" :value="row.id">{{ indent(depth) }}{{ row.name }}</option>
        </select>
      </label>
      <label class="label">Inside <ParentSelect v-model="form.parentId" :rows="groups" top="No group" /></label>
    </div>
    <div v-if="!form.group" class="grid gap-4 sm:grid-cols-2">
      <label class="label">
        Type
        <select v-model="form.type" class="input" name="type">
          <option v-for="[type, { name }] in types" :key="type" :value="type">{{ name }}</option>
        </select>
      </label>
      <label class="label">
        Currency
        <input v-model="form.currency" class="input uppercase" name="currency" maxlength="3" :placeholder="company?.currency" />
        <span class="hint block font-normal">Leave it empty to use the company's currency</span>
      </label>
    </div>
    <label v-if="form.id && !form.group" class="flex items-center gap-3">
      <input v-model="form.active" type="checkbox" class="check" name="active" /> Can be used
    </label>
    <div class="flex gap-3">
      <button class="button" :disabled="busy">Save</button>
      <button type="button" class="button-plain" @click="form = undefined">Cancel</button>
    </div>
  </form>

  <p v-if="accounts && !categories.length" class="mt-6 text-muted-foreground">
    Accounts need categories, and there are none yet.
    <RouterLink v-if="session.can('dimensions.manage')" to="/categories" class="link">Add the first one</RouterLink>
  </p>
  <p v-else-if="accounts && !accounts.length" class="mt-6 text-muted-foreground">There are no accounts yet.</p>
  <div v-if="accounts?.length" class="card mt-6 overflow-x-auto p-0!">
    <table class="table">
      <thead>
        <tr><th>Account</th><th>Category</th><th>Type</th><th>Currency</th><th v-if="mayChange"><span class="sr-only">Actions</span></th></tr>
      </thead>
      <tbody>
        <tr v-for="{ row: a, depth } in inOrder(accounts)" :key="a.id">
          <td>
            <span class="block" :class="{ 'font-medium': a.group }" :style="{ paddingLeft: `${depth * 1.5}rem` }">
              <span class="font-mono text-xs font-normal text-muted-foreground">{{ a.code }}</span> {{ a.name }}
            </span>
          </td>
          <td>{{ categories.find((c) => c.id === a.categoryId)?.name }}</td>
          <td>
            {{ a.group ? 'Group' : (accountTypes[a.type]?.name ?? a.type) }}
            <span v-if="a.control" class="badge ml-1.5"><Lock class="size-3" aria-hidden="true" />Control account</span>
            <span v-if="!a.active" class="badge ml-1.5">Switched off</span>
          </td>
          <td>{{ a.group ? '' : (a.currency ?? company?.currency) }}</td>
          <td v-if="mayChange"><RowActions :name="a.name" :busy="busy" @change="edit(a)" @remove="remove(a)" /></td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
