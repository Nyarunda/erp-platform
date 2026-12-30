<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRouter } from 'vue-router'
import type { Ledger } from '../api'
import AccountInput from '../components/AccountInput.vue'
import ErrorNote from '../components/ErrorNote.vue'
import ValueSelect from '../components/ValueSelect.vue'
import { amountOrNothing, balanceText, dayName, shown } from '../journals'
import { dayBefore } from '../periods'
import { useLedgerView } from '../useLedgerView'

const ledger = ref<Ledger>()
/** What is typed. It counts after Show. */
const form = ref<{ account: number; from: string; to: string; value: number | null }>()
const { companies, companyId, company, may, busy, error, run, accounts, dimensions, from, to, accountId, valueId, valueIds, subId, figure, address, choose, chooseCompany, read } =
  useLedgerView('/ledger', async () => {
    ledger.value = undefined
    form.value = { account: accountId.value ?? 0, from: from.value, to: to.value, value: valueId.value }
    if (accountId.value || subId.value || figure.value) ledger.value = await read<Ledger>('ledger', asked())
    if (ledger.value?.sub) form.value.account = ledger.value.sub.accountId
  })

const asked = (): Record<string, string> => (figure.value ? figure.value : subId.value ? { sub: String(subId.value) } : { account: String(accountId.value) })
const account = computed(() => accounts.value.find((a) => a.id === accountId.value))
/** Another account in the form leaves the customer or the figure that was shown. */
const show = (f: NonNullable<typeof form.value>) =>
  figure.value && !f.account ? choose({ from: f.from, to: f.to }) : choose(subId.value && f.account === ledger.value?.sub?.accountId ? { ...f, account: null } : { ...f, sub: null })
/** Whether the lines can be of more than one account. */
const several = computed(() => !!account.value?.group || !!figure.value)

/** What a figure of a statement is limited to, in words. */
const limits = computed(() => {
  const without = dimensions.value.find((d) => d.id === Number(figure.value?.without))
  const names = dimensions.value.flatMap((d) => d.values).filter((v) => valueIds.value.includes(v.id)).map((v) => v.name)
  return [names.length ? `Only for ${names.join(', ')}.` : '', without ? `Only lines without a value for ${without.name}.` : ''].filter(Boolean).join(' ')
})
/** The statement as it was, or else as it opens. */
const back = useRouter().options.history.state.back
const statement = computed(() =>
  typeof back === 'string' && back.startsWith('/statements') ? back : { path: '/statements', query: { company: companyId.value, report: figure.value?.report } })
const readMore = () =>
  run(async () => {
    const more = await read<Ledger>('ledger', { ...asked(), after: ledger.value!.next })
    ledger.value = { ...more, lines: [...ledger.value!.lines, ...more.lines] }
  })
</script>

<template>
  <RouterLink v-if="figure" class="link" :to="statement">Back to the statement</RouterLink>
  <RouterLink v-else class="link" :to="address('/trial-balance')">Trial balance</RouterLink>
  <h1 class="page-title mt-3">Ledger<template v-if="ledger?.sub">: {{ ledger.sub.name }}</template><template v-else-if="ledger?.figure">: {{ ledger.figure }}</template><template v-else-if="account">: {{ account.code }} {{ account.name }}</template></h1>
  <p v-if="ledger?.sub" class="mt-1">Only this {{ ledger.sub.typeName.toLowerCase() }}. <RouterLink class="link" :to="address('/ledger', { sub: null, account: ledger.sub.accountId })">Show the whole account</RouterLink></p>
  <p v-if="figure" class="hint">Every line behind a figure of the statement. {{ limits }}</p>
  <p v-else class="hint">Every line of an account, or of a group and everything in it, with the balance after each one.</p>
  <form v-if="form" class="card mt-4 grid items-end gap-4 sm:grid-cols-2 lg:grid-cols-[1.4fr_1.6fr_1fr_1fr_1.2fr_auto]" @submit.prevent="show(form)">
    <label class="label">
      Company
      <select class="input" name="company" :value="companyId" :disabled="busy" @change="chooseCompany(Number(($event.target as HTMLSelectElement).value))">
        <option v-for="c in companies" :key="c.id" :value="c.id">{{ c.name }}</option>
      </select>
    </label>
    <label class="label">
      Account
      <AccountInput v-model="form.account" class="mt-1.5!" :accounts="accounts" list="ledger-accounts" name="account" :placeholder="figure ? 'The accounts of the figure' : 'Type a code or name'" :required="!figure" />
    </label>
    <datalist id="ledger-accounts"><option v-for="a in accounts" :key="a.id" :value="`${a.code} ${a.name}`" /></datalist>
    <label class="label">From <input v-model="form.from" type="date" class="input" name="from" :max="form.to" /></label>
    <label class="label">To <input v-model="form.to" type="date" class="input" name="to" required /></label>
    <label v-if="!figure && dimensions.some((d) => d.values.length)" class="label">Only for <ValueSelect v-model="form.value" :dimensions="dimensions" /></label>
    <button class="button" :disabled="busy || (!form.account && !figure)">Show</button>
  </form>
  <p v-if="!companies.length" class="hint mt-6">Each company has its own books, and there are no companies yet.</p>
  <ErrorNote :text="error" />
  <p v-if="form && !accountId && !subId && !figure && !busy" class="hint mt-6">Choose an account to see its lines.</p>

  <template v-if="ledger">
    <p v-if="!ledger.complete" class="mt-4 rounded-lg border border-warning/20 bg-warning/10 px-4 py-3">
      Your access is limited, so this shows only your part.
    </p>
    <dl class="card mt-4 flex flex-wrap gap-x-12 gap-y-3 tabular-nums">
      <div><dt class="text-muted-foreground">Opening balance</dt><dd class="font-medium">{{ balanceText(ledger.opening) }}</dd></div>
      <div><dt class="text-muted-foreground">Debits</dt><dd class="font-medium">{{ shown(ledger.movement.debit) }}</dd></div>
      <div><dt class="text-muted-foreground">Credits</dt><dd class="font-medium">{{ shown(ledger.movement.credit) }}</dd></div>
      <div><dt class="text-muted-foreground">Closing balance</dt><dd class="font-medium">{{ balanceText(ledger.closing) }}</dd></div>
      <div><dt class="text-muted-foreground">Currency</dt><dd class="font-medium">{{ company?.currency }}</dd></div>
    </dl>
    <div class="card mt-4 overflow-x-auto p-0!">
      <table class="table">
        <thead>
          <tr>
            <th>Date</th><th>Document</th><th v-if="several">Account</th><th>What for</th><th>Dimensions</th>
            <th class="text-right!">Debit</th><th class="text-right!">Credit</th><th class="text-right!">Balance</th>
          </tr>
        </thead>
        <tbody>
          <tr v-if="from" class="font-medium">
            <td class="whitespace-nowrap">{{ dayName(from) }}</td>
            <td :colspan="several ? 6 : 5">
              Opening balance
              <RouterLink class="link ml-3" :to="address('/ledger', { from: '', to: dayBefore(from) })">Show the lines before</RouterLink>
            </td>
            <td class="text-right whitespace-nowrap">{{ balanceText(ledger.opening) }}</td>
          </tr>
          <tr v-for="l in ledger.lines" :key="`${l.batchId}-${l.line}`">
            <td class="whitespace-nowrap">{{ dayName(l.date) }}</td>
            <td class="whitespace-nowrap">
              <RouterLink v-if="l.journal && may('journals.view')" class="link" :to="{ path: `/journals/${l.batchId}`, query: { company: companyId } }">{{ l.document }}</RouterLink>
              <template v-else>{{ l.document }}</template>
            </td>
            <td v-if="several">{{ l.account }}</td>
            <td>{{ l.description }}<span v-if="l.sub || l.note || l.reference" class="block text-xs text-muted-foreground">{{ [l.sub, l.note, l.reference].filter(Boolean).join(' · ') }}</span></td>
            <td>{{ l.values.map((v) => v.name).join(', ') }}</td>
            <td v-for="side in ['debit', 'credit'] as const" :key="side" class="text-right whitespace-nowrap">
              {{ amountOrNothing(l[side]) }}
              <span v-if="amountOrNothing(l[side]) && l.currency !== company?.currency" class="block text-xs text-muted-foreground">{{ l.currency }} {{ shown(l.currencyAmount.replace('-', '')) }}</span>
            </td>
            <td class="text-right whitespace-nowrap">{{ balanceText(l.balance) }}</td>
          </tr>
          <tr v-if="!ledger.next" class="font-medium">
            <td class="whitespace-nowrap">{{ dayName(to) }}</td>
            <td :colspan="several ? 4 : 3">{{ ledger.lines.length ? 'Closing balance' : 'Closing balance. Nothing is posted between these dates' }}</td>
            <td class="text-right whitespace-nowrap">{{ shown(ledger.movement.debit) }}</td>
            <td class="text-right whitespace-nowrap">{{ shown(ledger.movement.credit) }}</td>
            <td class="text-right whitespace-nowrap">{{ balanceText(ledger.closing) }}</td>
          </tr>
        </tbody>
      </table>
    </div>
    <button v-if="ledger.next" type="button" class="button-plain mt-4" :disabled="busy" @click="readMore">Show the next lines</button>
  </template>
</template>
