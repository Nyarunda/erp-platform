<script setup lang="ts">
import { computed, ref } from 'vue'
import type { Amounts, BalanceRow, TrialBalance } from '../api'
import ErrorNote from '../components/ErrorNote.vue'
import ValueSelect from '../components/ValueSelect.vue'
import { amountOrNothing, dayName, shown } from '../journals'
import { dayBefore, monthName } from '../periods'
import { inOrder } from '../tree'
import { useLedgerView } from '../useLedgerView'

const balance = ref<TrialBalance>()
const { companies, companyId, company, may, busy, error, years, dimensions, from, to, valueId, address, choose, chooseCompany, read } = useLedgerView(
  '/trial-balance',
  async () => {
    balance.value = undefined
    if (years.value?.length) balance.value = await read<TrialBalance>('trial-balance')
  },
)

const parts = [
  { key: 'opening', name: 'Opening balance' },
  { key: 'movement', name: 'Movement' },
  { key: 'closing', name: 'Closing balance' },
] as const
const sides = ['debit', 'credit'] as const
const periods = computed(() => (years.value ?? []).flatMap((y) => y.periods).reverse())
const differs = computed(() => parts.some(({ key }) => balance.value && shown(balance.value.total[key].debit) !== shown(balance.value.total[key].credit)))

/** The lines behind an amount. An opening balance is made of everything before the first period. */
const lines = (row: BalanceRow, part: keyof Amounts) =>
  address('/ledger', { account: row.id, ...(part === 'opening' ? { from: '', to: dayBefore(from.value) } : {}) })

const chooseFrom = (day: string) => choose({ from: day, to: to.value < day ? periods.value.find((p) => p.starts === day)!.ends : to.value })
const chooseTo = (day: string) => choose({ to: day, from: from.value > day ? periods.value.find((p) => p.ends === day)!.starts : from.value })
const picked = (event: Event) => (event.target as HTMLSelectElement).value
</script>

<template>
  <h1 class="page-title">Trial balance</h1>
  <p class="hint">The balance of every account. Press an amount to see the lines behind it.</p>
  <div v-if="companies.length" class="mt-4 grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
    <label class="label">
      Company
      <select class="input" name="company" :value="companyId" :disabled="busy" @change="chooseCompany(Number(picked($event)))">
        <option v-for="c in companies" :key="c.id" :value="c.id">{{ c.name }}</option>
      </select>
    </label>
    <template v-if="periods.length">
      <label class="label">
        From
        <select class="input" name="from" :value="from" :disabled="busy" @change="chooseFrom(picked($event))">
          <option v-for="p in periods" :key="p.id" :value="p.starts">{{ monthName(p.starts) }}</option>
        </select>
      </label>
      <label class="label">
        To
        <select class="input" name="to" :value="to" :disabled="busy" @change="chooseTo(picked($event))">
          <option v-for="p in periods" :key="p.id" :value="p.ends">{{ monthName(p.ends) }}</option>
        </select>
      </label>
      <label v-if="dimensions.some((d) => d.values.length)" class="label">
        Only for <ValueSelect :model-value="valueId" :dimensions="dimensions" :disabled="busy" @update:model-value="choose({ value: $event })" />
      </label>
    </template>
  </div>
  <p v-else class="hint mt-6">Each company has its own books, and there are no companies yet.</p>
  <ErrorNote :text="error" />

  <p v-if="years && !years.length" class="hint mt-6">
    This company has no fiscal year yet, so nothing can be posted.
    <RouterLink v-if="may('periods.manage')" class="link" :to="{ path: '/periods', query: { company: companyId } }">Add the first one</RouterLink>
  </p>
  <template v-if="balance">
    <p v-if="!balance.complete" class="mt-4 rounded-lg border border-warning/20 bg-warning/10 px-4 py-3">
      Your access is limited, so this shows only your part of the books. Debits and credits may differ.
    </p>
    <p v-else-if="differs" class="mt-4 rounded-lg border border-warning/20 bg-warning/10 px-4 py-3">
      Debits and credits differ because this is only a part of the books. The whole company balances.
    </p>
    <p v-if="!balance.rows.length" class="hint mt-6">Nothing is posted up to {{ dayName(to) }}.</p>
    <div v-else class="card mt-6 overflow-x-auto p-0!">
      <table class="table">
        <thead>
          <tr>
            <th rowspan="2" class="align-bottom! pb-2.5!">Account</th>
            <th v-for="p in parts" :key="p.key" colspan="2" scope="colgroup" class="border-b-0! border-l text-center!">{{ p.name }}, {{ company?.currency }}</th>
          </tr>
          <tr>
            <template v-for="p in parts" :key="p.key">
              <th class="h-8! border-l text-right!">Debit</th><th class="h-8! text-right!">Credit</th>
            </template>
          </tr>
        </thead>
        <tbody>
          <tr v-for="{ row, depth } in inOrder(balance.rows)" :key="row.id" :class="{ 'font-medium': row.group }">
            <td>
              <span class="block min-w-44" :style="{ paddingLeft: `${depth * 1.5}rem` }">
                <span class="font-mono text-xs font-normal text-muted-foreground">{{ row.code }}</span> {{ row.name }}
              </span>
            </td>
            <template v-for="p in parts" :key="p.key">
              <td v-for="side in sides" :key="side" class="text-right whitespace-nowrap" :class="{ 'border-l': side === 'debit' }">
                <RouterLink
                  v-if="amountOrNothing(row[p.key][side])" :to="lines(row, p.key)" class="underline-offset-4 hover:underline"
                  :aria-label="`${row.name}, ${p.name.toLowerCase()}, ${side} ${shown(row[p.key][side])}. Show the lines`"
                >{{ shown(row[p.key][side]) }}</RouterLink>
              </td>
            </template>
          </tr>
        </tbody>
        <tfoot>
          <tr class="font-medium *:border-t *:border-border">
            <td>Total of the accounts</td>
            <template v-for="p in parts" :key="p.key">
              <td v-for="side in sides" :key="side" class="text-right whitespace-nowrap" :class="{ 'border-l': side === 'debit' }">{{ shown(balance.total[p.key][side]) }}</td>
            </template>
          </tr>
        </tfoot>
      </table>
    </div>
  </template>
</template>
