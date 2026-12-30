import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, expect, test, vi } from 'vitest'
import { ApiError } from './api'
import { useProgress } from './stores/progress'
import { useToasts } from './stores/toasts'
import { answers, open, press } from './testing'
import { flushPromises } from '@vue/test-utils'

beforeEach(() => setActivePinia(createPinia()))
afterEach(() => vi.useRealTimers())

const name = (n: number) => `Item ${n}`

test('counts, lists problems and goes on', async () => {
  const progress = useProgress()
  const seen: number[] = []
  const result = await progress.runAll('Posting', [1, 2, 3], name, async (n) => {
    seen.push(progress.percent)
    if (n === 2) throw new ApiError(422, 'No')
  })
  expect(seen).toEqual([0, 33, 66])
  expect(result).toEqual({ done: 3, problems: [{ name: 'Item 2', text: 'No' }] })
  expect(progress.job).toMatchObject({ state: 'finished', done: 3 })
})

test('stops after the item it is working on', async () => {
  const progress = useProgress()
  const result = await progress.runAll('Posting', [1, 2, 3], name, async () => progress.stop())
  expect(result.done).toBe(1)
  expect(progress.job?.state).toBe('stopped')
})

test('stops when the connection is lost, because every other item would fail too', async () => {
  const progress = useProgress()
  const work = vi.fn().mockRejectedValue(new ApiError(0, 'No answer'))
  const result = await progress.runAll('Posting', [1, 2], name, work)
  expect(work).toHaveBeenCalledOnce()
  expect(result).toEqual({ done: 0, problems: [] })
  expect(progress.job).toMatchObject({ state: 'stopped', note: 'No answer' })
})

test('waits and tries the same item again when there are too many requests', async () => {
  vi.useFakeTimers()
  const progress = useProgress()
  const work = vi.fn().mockRejectedValueOnce(new ApiError(429, 'Wait')).mockResolvedValue(undefined)
  const all = progress.runAll('Posting', [1], name, work)
  await vi.advanceTimersByTimeAsync(4_000)
  expect(progress.job?.note).toContain('goes on by itself')
  await vi.advanceTimersByTimeAsync(2_000)
  expect(await all).toEqual({ done: 1, problems: [] })
  expect(work.mock.calls.map(([n]) => n)).toEqual([1, 1])
})

test('a message appears when something is saved, and goes away', async () => {
  answers['GET companies'] = { body: [] }
  answers['POST companies'] = {}
  const page = await open('/companies')
  await press(page, 'Add company')
  await page.get('[name=name]').setValue('Shop')
  vi.useFakeTimers()
  await page.get('main form').trigger('submit')
  await flushPromises()
  expect(useToasts().list.map((t) => t.text)).toEqual(['Shop saved'])
  expect(page.text()).toContain('Shop saved')
  await vi.advanceTimersByTimeAsync(7_000)
  expect(page.text()).not.toContain('Shop saved')
})

test('a text that the work gives back is a warning, not a problem', async () => {
  const progress = useProgress()
  const result = await progress.runAll('Checking', [1, 2], name, async (n) => (n === 2 ? 'Used before' : undefined))
  expect(result).toEqual({ done: 2, problems: [{ name: 'Item 2', text: 'Used before', warning: true }] })
})
