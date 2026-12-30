import { flushPromises } from '@vue/test-utils'
import { beforeEach, expect, test } from 'vitest'
import type { Approval, ApprovalSetup, Draft } from '../api'
import { router } from '../router'
import { answers, branches, me, open, press, sent } from '../testing'

const request: Approval = {
  id: 12, kind: 'journal', kindName: 'Journal', companyId: 5, company: 'ONE', document: '7', title: 'Rent', amount: '1250.5', currency: 'KES',
  note: 'For January', flow: 'Large journals', sender: 'Sam', sentAt: '2026-01-05T09:00:00Z', status: 'waiting', step: 1, stepSince: new Date().toISOString(),
  endedAt: null, result: '', mayAnswer: true, answersFor: '', mayWithdraw: false, mayAdd: false, stuck: false, picture: null,
  steps: [
    { name: 'Manager', needed: 1, remindDays: 2, approvers: [{ name: 'Asha', role: false, afterDays: 0 }, { name: 'Finance', role: true, afterDays: 3 }], answers: [], passes: [] },
    { name: 'Director', needed: 1, remindDays: null, approvers: [{ name: 'Ben', role: false, afterDays: 0 }], answers: [], passes: [] },
  ],
}
const picture = { facts: [{ label: 'Date', value: '2026-01-31' }], columns: [{ name: 'Account', number: false }, { name: 'Debit', number: true }], rows: [['6100 Rent', '1250.5'], ['1010 Bank', '']] }
const setup: ApprovalSetup = {
  kinds: [{ code: 'journal', name: 'Journal' }],
  flows: [],
  users: [{ id: 1, name: 'Asha', active: true, managerId: null }, { id: 2, name: 'Ben', active: true, managerId: 1 }],
  roles: [{ id: 4, name: 'Finance' }],
}
const colleagues = [{ id: 1, name: 'Asha' }, { id: 2, name: 'Ben' }]
const lastSent = () => sent.findLast((s) => !s.address.startsWith('GET'))

beforeEach(() => {
  answers['GET approvals?list=waiting'] = { body: [request, { ...request, id: 13, title: 'Water', answersFor: 'Ben' }] }
  answers['GET approvals/12'] = { body: { ...request, picture } }
  answers['GET colleagues'] = { body: colleagues }
  answers['GET approval-setup'] = { body: setup }
  answers['GET companies'] = { body: me.companies }
  answers['GET dimensions'] = { body: [{ id: 3, code: 'BRANCH', name: 'Branch', companyIds: [5], values: branches }] }
})

test('approves several requests and names the one that was refused', async () => {
  answers['POST approvals/12/approve'] = {}
  answers['POST approvals/13/approve'] = { status: 422, body: { error: 'This has moved on.' } }
  const page = await open('/approvals')
  expect(page.text()).toContain('KES 1,250.50')
  expect(page.text()).toContain('For Ben')
  await page.get('[aria-label="Choose all"]').setValue(true)
  await press(page, 'Approve chosen, 2')
  expect(lastSent()).toBeUndefined()
  await press(page, 'Approve')
  expect(sent.filter((s) => s.address.startsWith('POST')).map((s) => s.body)).toEqual([{ step: 1, comment: '' }, { step: 1, comment: '' }])
  expect(page.text()).toContain('This has moved on.')
  expect(page.text()).toContain('1 request approved')
})

test('shows what was sent, and needs a reason to reject it', async () => {
  answers['POST approvals/12/reject'] = {}
  const page = await open('/approvals/12')
  expect(page.text()).toContain('For January')
  expect(page.text()).toContain('1 of Asha, the role Finance after 3 days')
  expect(page.findAll('td').map((c) => c.text())).toEqual(['6100 Rent', '1,250.50', '1010 Bank', ''])
  await press(page, 'Reject')
  const reject = () => page.findAll('button').find((b) => b.text() === 'Reject')!
  expect(reject().attributes('disabled')).toBeDefined()
  await page.get('[name=comment]').setValue('Wrong month')
  await reject().trigger('click')
  await flushPromises()
  expect(lastSent()).toEqual({ address: 'POST approvals/12/reject', body: { step: 1, comment: 'Wrong month' } })
})

test('passes one request to a colleague', async () => {
  answers['POST approvals/12/pass'] = {}
  const page = await open('/approvals/12')
  await press(page, 'Pass to a colleague')
  await page.get('[name=colleague]').setValue(2)
  await page.get('[name=reason]').setValue('You know this')
  await press(page, 'Pass on')
  expect(lastSent()).toEqual({ address: 'POST approvals/12/pass', body: { userId: 2, reason: 'You know this' } })
})

test('someone who cannot answer sees no buttons for it', async () => {
  answers['GET approvals/12'] = { body: { ...request, mayAnswer: false, stuck: true } }
  const page = await open('/approvals/12')
  expect(page.findAll('main button')).toHaveLength(0)
  expect(page.text()).toContain('Nobody can answer this step now')
})

test('a substitute is chosen for whole days', async () => {
  answers['GET substitutes'] = { body: [] }
  answers['POST substitutes'] = {}
  const page = await open('/substitutes')
  await page.get('[name=substitute]').setValue(2)
  await page.get('[name=first]').setValue('2026-02-02')
  await page.get('[name=last]').setValue('2026-02-02')
  await page.get('main form').trigger('submit')
  await flushPromises()
  const body = lastSent()!.body as { startsAt: string; endsAt: string }
  expect(body).toMatchObject({ userId: 1, substituteId: 2 })
  expect(Date.parse(body.endsAt) - Date.parse(body.startsAt)).toBe(24 * 60 * 60 * 1000)
  expect(new Date(body.startsAt).getHours()).toBe(0)
})

test('the bell counts, and opening a notification marks it as read', async () => {
  answers['GET notifications/unread'] = { body: { unread: 3 } }
  answers['GET notifications'] = { body: [{ id: 8, at: '2026-01-05T09:00:00Z', title: 'Journal: Rent', detail: 'Waits for your approval.', link: '/approvals/12', read: false }] }
  answers['POST notifications/read'] = {}
  const page = await open('/notifications')
  expect(page.find('[aria-label="Notifications, 3 unread"]').exists()).toBe(true)
  await page.get('main li button').trigger('click')
  await flushPromises()
  expect(lastSent()).toEqual({ address: 'POST notifications/read', body: { id: 8, andOlder: false } })
  expect(router.currentRoute.value.path).toBe('/approvals/12')
})

test('sets up a flow with a limited step', async () => {
  answers['POST approval-flows'] = {}
  const page = await open('/approval-setup')
  expect(page.text()).toContain('approval is off')
  await press(page, 'Add flow')
  await page.get('[name=name]').setValue('Large journals')
  await page.get('[name=amount-from]').setValue('50,000')
  await page.get('[name=step-1]').setValue('Finance')
  await page.get('[aria-label="Approver 1 of step 1"]').setValue('role:4')
  await press(page, 'Add approver')
  await page.get('[aria-label="Approver 2 of step 1"]').setValue('manager')
  await page.get('[aria-label="Days before approver 2 of step 1 joins"]').setValue(3)
  await page.get('main form').trigger('submit')
  await flushPromises()
  const always = { amountFrom: null, amountBelow: null, valueId: null, senderRoleId: null }
  expect(lastSent()!.body).toEqual({
    id: 0, kind: 'journal', name: 'Large journals', active: true, allowOwn: false, companyId: null, ...always, amountFrom: '50000',
    steps: [{ ...always, name: 'Finance', needed: 1, remindDays: 2, approvers: [{ userId: null, roleId: 4, afterDays: 0 }, { userId: null, roleId: null, afterDays: 3 }] }],
  })
})

test('a flow keeps its values when it is changed, and flows can be put in order', async () => {
  const flow = {
    id: 1, kind: 'journal', name: 'Small', active: true, allowOwn: false, companyId: 5, amountFrom: null, amountBelow: '1000', valueId: 31, senderRoleId: null,
    steps: [{ name: 'Check', needed: 1, remindDays: null, amountFrom: null, amountBelow: null, valueId: null, senderRoleId: 4, approvers: [{ userId: 2, roleId: null, afterDays: 0 }] }],
  }
  answers['GET approval-setup'] = { body: { ...setup, flows: [flow, { ...flow, id: 2, name: 'Rest', steps: [] }] } }
  answers['PUT approval-flows/1'] = {}
  answers['PUT approval-order'] = {}
  const page = await open('/approval-setup')
  expect(page.text()).toContain('First company, below 1,000.00, Branch Coast')
  expect(page.text()).toContain('Check: 1 of Ben. Only sent by Finance')
  expect(page.text()).toContain('No approval needed')
  await press(page, 'Move Rest up')
  expect(lastSent()!.body).toEqual({ kind: 'journal', ids: [2, 1] })
  await press(page, 'Change flow Small')
  await page.get('main form').trigger('submit')
  await flushPromises()
  expect(lastSent()!.body).toEqual({ ...flow, amountBelow: '1000.00' })
})

const draft: Draft = {
  id: 7, version: 2, batchId: 4, date: '2026-01-31', reference: '', description: 'Rent', savedAt: '2026-01-05T09:00:00Z', savedBy: 'Asha', approval: null,
  lines: [{ type: '', accountId: 6, note: '', debit: '10', credit: '', currencyAmount: '', valueIds: [], tax: null }, { type: '', accountId: 1, note: '', debit: '', credit: '10', currencyAmount: '', valueIds: [], tax: null }],
}
const account = { parentId: null, group: false, categoryId: 1, type: 'general', currency: null, active: true, control: false, keptFor: '' }
function journals(drafts: Draft[]) {
  const period = { id: 1, number: 1, starts: '2026-01-01', ends: '2026-01-31', status: 'open' }
  Object.assign(answers, {
    'GET companies/5/accounts': { body: [{ ...account, id: 1, code: '1010', name: 'Bank' }, { ...account, id: 6, code: '6100', name: 'Rent' }] },
    'GET companies/5/years': { body: [{ id: 1, starts: '2026-01-01', ends: '2026-01-31', periods: [period] }] },
    'GET companies/5/posting-rules': { body: { balancing: null, journalLimit: null, posted: false, rules: [] } },
    'GET companies/5/journals': { body: [] },
    'GET companies/5/journal-drafts': { body: drafts },
    'GET companies/5/journal-batches': { body: [{ id: 4, name: 'January' }] },
    'GET companies/5/journal-templates': { body: [] },
    'GET companies/5/journal-approval': { body: { on: true } },
    'GET dimension-combinations': { body: [] },
  })
}

test('sends a journal for approval from its page', async () => {
  journals([draft])
  answers['PUT companies/5/journal-drafts/7'] = {}
  answers['POST companies/5/journal-drafts/7/send'] = { body: { requestId: 12 } }
  const page = await open('/journals/new?draft=7')
  await press(page, 'Send for approval')
  await page.get('[name=note]').setValue('Please')
  await press(page, 'Send')
  expect(lastSent()).toEqual({ address: 'POST companies/5/journal-drafts/7/send', body: { version: 3, note: 'Please' } })
  expect(router.currentRoute.value.path).toBe('/approvals/12')
})

test('posts an approved draft with only its number and version', async () => {
  journals([{ ...draft, approval: { requestId: 12, status: 'approved' } }])
  answers['POST companies/5/journals'] = { status: 422, body: { error: 'No' } }
  const page = await open('/journals/new?draft=7')
  await page.get('main form').trigger('submit')
  await flushPromises()
  expect(lastSent()!.body).toMatchObject({ draft: { id: 7, version: 2 } })
  expect((lastSent()!.body as { draft: object }).draft).toEqual({ id: 7, version: 2 })
})

test('a journal that waits for approval cannot change', async () => {
  journals([{ ...draft, approval: { requestId: 12, status: 'waiting' } }])
  const page = await open('/journals/new?draft=7')
  expect(page.text()).toContain('waits for approval, so it cannot change')
  for (const name of ['Save draft', 'Post journal']) {
    expect(page.findAll('button').find((b) => b.text() === name)!.attributes('disabled')).toBeDefined()
  }
})

test('sends the drafts of a batch that were not sent yet', async () => {
  journals([draft, { ...draft, id: 8, approval: { requestId: 3, status: 'approved' } }, { ...draft, id: 9, approval: { requestId: 4, status: 'rejected' } }])
  answers['POST companies/5/journal-drafts/7/send'] = { body: { requestId: 12 } }
  answers['POST companies/5/journal-drafts/9/send'] = { body: { requestId: 0 } }
  const page = await open('/journals')
  await press(page, 'Send for approval')
  expect(sent.filter((s) => s.address.startsWith('POST')).map((s) => s.address)).toEqual(['POST companies/5/journal-drafts/7/send', 'POST companies/5/journal-drafts/9/send'])
  expect(page.text()).toContain('1 journal sent for approval')
})
