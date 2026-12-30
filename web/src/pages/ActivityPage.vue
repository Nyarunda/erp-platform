<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { call, type Activity } from '../api'
import ErrorNote from '../components/ErrorNote.vue'
import { useAction } from '../useAction'

const pageSize = 100 // the server sends at most this many
const { busy, error, run } = useAction()
const list = ref<Activity[]>([])
const hasOlder = ref(false)

const load = () =>
  run(async () => {
    const last = list.value.at(-1)
    const rows = await call<Activity[]>('GET', last ? `activity?before=${last.id}` : 'activity')
    list.value.push(...rows)
    hasOlder.value = rows.length === pageSize
  })
onMounted(load)

const actions: Record<string, string> = {
  'organisation.added': 'Organisation created',
  sign_in: 'Signed in',
  sign_out: 'Signed out',
  'sign_in.failed': 'Wrong sign-in details',
  'sign_in.paused': 'Sign-in paused after wrong tries',
  'user.set_up': 'Finished set-up',
  'user.added': 'User added',
  'user.changed': 'User changed',
  'user.reset': 'Sign-in reset',
  'role.added': 'Role added',
  'role.changed': 'Role changed',
  'role.removed': 'Role removed',
  'company.added': 'Company added',
  'company.changed': 'Company changed',
  'category.added': 'Category added',
  'category.changed': 'Category changed',
  'category.removed': 'Category removed',
  'account.added': 'Account added',
  'account.changed': 'Account changed',
  'account.removed': 'Account removed',
  'dimension.added': 'Dimension added',
  'dimension.changed': 'Dimension changed',
  'dimension.removed': 'Dimension removed',
  'dimension_value.added': 'Dimension value added',
  'dimension_value.changed': 'Dimension value changed',
  'dimension_value.removed': 'Dimension value removed',
  'fiscal_year.added': 'Fiscal year added',
  'fiscal_year.removed': 'Fiscal year removed',
  'period.opened': 'Period opened',
  'period.adjusting': 'Period set to adjusting',
  'period.closed': 'Period closed',
  'period.reopened': 'Period reopened',
  'journal.posted': 'Journal posted',
  'journal.reversed': 'Journal reversed',
  'posting_settings.changed': 'Posting settings changed',
  'dimension_combination.added': 'Combination stopped',
  'dimension_combination.removed': 'Combination allowed again',
  'dimension_rule.added': 'Dimension rule added',
  'dimension_rule.changed': 'Dimension rule changed',
  'dimension_rule.removed': 'Dimension rule removed',
  'journal_template.added': 'Journal template added',
  'journal_template.changed': 'Journal template changed',
  'journal_template.removed': 'Journal template removed',
  'posting_group.added': 'Group added',
  'posting_group.changed': 'Group changed',
  'posting_group.removed': 'Group removed',
  'sub_account.added': 'Customer, supplier or bank account added',
  'sub_account.changed': 'Customer, supplier or bank account changed',
  'sub_account.removed': 'Customer, supplier or bank account removed',
  'approval.sent': 'Sent for approval',
  'approval.approved': 'Approved',
  'approval.rejected': 'Rejected',
  'approval.withdrawn': 'Approval withdrawn',
  'approval.passed': 'Approval passed on',
  'approval.approver_added': 'Approver added',
  'approval_flow.added': 'Approval flow added',
  'approval_flow.changed': 'Approval flow changed',
  'approval_flow.removed': 'Approval flow removed',
  'approval_flow.ordered': 'Approval flows put in order',
  'manager.changed': 'Manager changed',
  'substitute.added': 'Substitute chosen',
  'substitute.removed': 'Substitute removed',
}
const time = new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' })
</script>

<template>
  <h1 class="page-title">Activity</h1>
  <p class="mt-2 text-muted-foreground">Sign-ins, postings, approvals, and changes to access and setup, newest first. These records cannot be changed.</p>
  <ErrorNote :text="error" />
  <div v-if="list.length" class="card mt-6 overflow-x-auto p-0!">
    <table class="table">
      <thead>
        <tr><th>Time</th><th>User</th><th>What happened</th><th>Detail</th></tr>
      </thead>
      <tbody>
        <tr v-for="a in list" :key="a.id">
          <td class="whitespace-nowrap">{{ time.format(new Date(a.at)) }}</td>
          <td>{{ a.user ?? 'Server command' }}</td>
          <td>{{ actions[a.action] ?? a.action }}</td>
          <td>{{ a.detail }}</td>
        </tr>
      </tbody>
    </table>
  </div>
  <button v-if="hasOlder" type="button" class="button-plain mt-4" :disabled="busy" @click="load">Show older</button>
</template>
