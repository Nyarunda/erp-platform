import { flushPromises, mount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { afterEach, expect, test, vi } from 'vitest'
import StatusPage from './StatusPage.vue'

afterEach(() => vi.unstubAllGlobals())

async function open(fetch: () => Promise<Response>) {
  vi.stubGlobal('fetch', vi.fn(fetch))
  const page = mount(StatusPage, { global: { plugins: [createPinia()] } })
  await flushPromises()
  return page
}

const states = (page: Awaited<ReturnType<typeof open>>) => page.findAll('dd').map((d) => d.text())

test('shows that everything is working', async () => {
  const page = await open(async () => Response.json({ server: 'ok', database: 'ok' }))
  expect(states(page)).toEqual(['Working', 'Working'])
})

test('shows that the database is down, and recovers with Check again', async () => {
  let database = 'unavailable'
  const page = await open(async () =>
    Response.json({ server: 'ok', database }, { status: database === 'ok' ? 200 : 503 }),
  )
  expect(states(page)).toEqual(['Working', 'Not available'])

  database = 'ok'
  await page.get('button').trigger('click')
  await flushPromises()
  expect(states(page)).toEqual(['Working', 'Working'])
})

test('shows that the server is down without technical text', async () => {
  const page = await open(async () => {
    throw new TypeError('Failed to fetch')
  })
  expect(states(page)).toEqual(['Not available', 'Not known'])
  expect(page.text()).not.toContain('fetch')
})
