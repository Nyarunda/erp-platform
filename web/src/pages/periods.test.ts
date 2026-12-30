import { flushPromises } from '@vue/test-utils'
import { expect, test } from 'vitest'
import type { FiscalYear } from '../api'
import { dayAfter, monthName } from '../periods'
import { answers, me, open, press, sent, type Page } from '../testing'

/** A short year of company 5 from November 2026, with these statuses. */
const year = (...statuses: string[]): FiscalYear => {
  const months = [['2026-11-01', '2026-11-30'], ['2026-12-01', '2026-12-31'], ['2027-01-01', '2027-01-31'], ['2027-02-01', '2027-02-28']]
  const periods = statuses.map((status, i) => ({ id: 21 + i, number: i + 1, starts: months[i]![0]!, ends: months[i]![1]!, status }))
  return { id: 2, starts: '2026-11-01', ends: periods.at(-1)!.ends, periods }
}
const buttons = (page: Page) => page.findAll('main button').map((b) => b.attributes('aria-label') ?? b.text())
const lastSent = () => sent.findLast((s) => !s.address.startsWith('GET'))
const show = (...statuses: string[]) => {
  answers['GET companies/5/years'] = { body: statuses.length ? [year(...statuses)] : [] }
  return open('/periods')
}
const submit = async (page: Page) => {
  await page.get('main form').trigger('submit')
  await flushPromises()
}

test('names months and finds the next day', () => {
  expect(monthName('2026-07-01')).toBe('July 2026')
  expect(dayAfter('2026-12-31')).toBe('2027-01-01')
  expect(dayAfter('2028-02-28')).toBe('2028-02-29')
})

test('adds a first year from any month', async () => {
  answers['POST companies/5/years'] = {}
  const page = await show()
  await press(page, 'Add fiscal year')
  await page.get('[name=month]').setValue(7)
  await page.get('[name=year]').setValue('2026')
  await submit(page)
  expect(lastSent()).toEqual({ address: 'POST companies/5/years', body: { starts: '2026-07-01', months: 12 } })
})

test('the next year follows the last one without a choice', async () => {
  answers['POST companies/5/years'] = {}
  const page = await show('open', 'future')
  await press(page, 'Add fiscal year')
  expect(page.find('[name=month]').exists()).toBe(false)
  expect(page.get('main form').text()).toContain('starts in January 2027')
  await submit(page)
  expect(lastSent()?.body).toEqual({ starts: '2027-01-01', months: 12 })
})

test.each([
  [
    ['closed', 'closed', 'open', 'future'],
    ['Add fiscal year', 'Reopen December 2026', 'Set January 2027 to adjusting', 'Close January 2027', 'Open February 2027'],
  ],
  [
    ['adjusting', 'open', 'future'],
    ['Add fiscal year', 'Remove year', 'Set November 2026 to open', 'Close November 2026', 'Set December 2026 to adjusting', 'Open January 2027'],
  ],
])('offers only the changes that are possible: %j', async (statuses, expected) => {
  expect(buttons(await show(...statuses))).toEqual(expected)
})

test('asks before opening several periods', async () => {
  answers['PUT companies/5/periods/21'] = {}
  answers['PUT companies/5/periods/23'] = {}
  const page = await show('future', 'future', 'future')
  await press(page, 'Open January 2027')
  expect(page.text()).toContain('Open all 3 periods up to January 2027?')
  expect(lastSent()).toBeUndefined()
  await press(page, 'Open')
  expect(lastSent()).toEqual({ address: 'PUT companies/5/periods/23', body: { status: 'open' } })
  await press(page, 'Open November 2026') // a single one opens at once
  expect(lastSent()?.address).toBe('PUT companies/5/periods/21')
})

test('closes after a second press, and reopens with a reason', async () => {
  answers['PUT companies/5/periods/22'] = { status: 422, body: { error: 'Close the earlier periods first.' } }
  answers['POST companies/5/periods/21/reopen'] = {}
  const page = await show('closed', 'open')
  await press(page, 'Close December 2026')
  expect(lastSent()).toBeUndefined()
  await press(page, 'Close')
  expect(lastSent()).toEqual({ address: 'PUT companies/5/periods/22', body: { status: 'closed' } })
  expect(page.get('[role=alert] p').text()).toBe('Close the earlier periods first.')

  await press(page, 'Reopen November 2026')
  await page.get('[name=reason]').setValue('Late invoice')
  await submit(page)
  expect(lastSent()).toEqual({ address: 'POST companies/5/periods/21/reopen', body: { reason: 'Late invoice' } })
})

test('removes the last year after a second press', async () => {
  answers['DELETE companies/5/years/2'] = {}
  const page = await show('future')
  await press(page, 'Remove year')
  expect(lastSent()).toBeUndefined()
  await press(page, 'Remove')
  expect(lastSent()?.address).toBe('DELETE companies/5/years/2')
})

test.each([
  [['periods.view'], []],
  [['periods.view', 'periods.reopen'], ['Reopen November 2026']],
  [['periods.view', 'periods.manage'], ['Add fiscal year', 'Set December 2026 to adjusting', 'Close December 2026']],
])('shows the buttons for %j', async (permissions, expected) => {
  answers['GET me'] = { body: { ...me, permissions: [], companies: [{ ...me.companies[0], permissions }] } }
  expect(buttons(await show('closed', 'open'))).toEqual(expected)
})
