import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, expect, test, vi } from 'vitest'
import type { Me, User } from '../api'
import App from '../App.vue'
import { router } from '../router'
import { useSession } from '../stores/session'

type Answer = { status?: number; body?: unknown }
let answers: Record<string, Answer | ((body: unknown) => Answer)>
let sent: { address: string; body: unknown }[]

const me: Me = {
  organisation: 'Demo',
  userId: 1,
  name: 'Asha',
  email: 'asha@demo.example',
  permissions: ['activity.view', 'companies.manage', 'roles.manage', 'users.manage'],
  companies: [{ id: 5, code: 'ONE', name: 'First company', currency: 'KES' }],
}
const jane: User = { id: 2, email: 'jane@demo.example', name: 'Jane', active: true, setUp: true, roles: [] }

beforeEach(() => {
  localStorage.clear()
  sent = []
  answers = { 'GET me': { body: me } }
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string, init: RequestInit) => {
      const address = `${init.method} ${url.replace('/api/', '')}`
      const body = init.body ? JSON.parse(init.body as string) : undefined
      sent.push({ address, body })
      const found = answers[address]
      if (!found) throw new Error(`no answer for ${address}`)
      const answer = typeof found === 'function' ? found(body) : found
      return answer.body === undefined
        ? new Response(null, { status: answer.status ?? 204 })
        : Response.json(answer.body, { status: answer.status ?? 200 })
    }),
  )
})

let page: ReturnType<typeof mount>
afterEach(() => page.unmount())

async function open(address: string) {
  const pinia = createPinia()
  setActivePinia(pinia)
  // The router is shared between tests, so go somewhere neutral first.
  await router.replace('/status')
  await router.replace(address)
  page = mount(App, { global: { plugins: [pinia, router] } })
  await flushPromises()
  return page
}

const signedOut = { status: 401, body: { error: 'Please sign in.' } }
const menu = (page: Awaited<ReturnType<typeof open>>) => page.findAll('nav a').map((a) => a.text())

test('asks a stranger to sign in, then opens the page they wanted', async () => {
  answers['GET me'] = signedOut
  answers['GET users'] = { body: [jane] }
  answers['GET roles'] = { body: [] }
  answers['GET companies'] = { body: [] }
  answers['POST sign-in'] = () => {
    answers['GET me'] = { body: me }
    return {}
  }
  const page = await open('/users')
  expect(page.get('h1').text()).toBe('Sign in')
  expect(page.find('nav').exists()).toBe(false)

  await page.get('[name=organisation]').setValue('demo')
  await page.get('[name=email]').setValue('asha@demo.example')
  await page.get('[name=password]').setValue('a long password')
  await page.get('[name=code]').setValue('123456')
  await page.get('form').trigger('submit')
  await flushPromises()
  expect(sent.find((s) => s.address === 'POST sign-in')?.body).toEqual({
    organisation: 'demo', email: 'asha@demo.example', password: 'a long password', code: '123456',
  })
  expect(page.get('h1').text()).toBe('Users')
})

test('shows why sign-in failed and clears the used code', async () => {
  answers['POST sign-in'] = { status: 401, body: { error: 'These details are not right.' } }
  const page = await open('/sign-in')
  await page.get('[name=code]').setValue('123456')
  await page.get('form').trigger('submit')
  await flushPromises()
  expect(page.get('[role=alert] p').text()).toBe('These details are not right.')
  expect((page.get('[name=code]').element as HTMLInputElement).value).toBe('')
})

test('shows only what the user may do', async () => {
  answers['GET me'] = { body: { ...me, permissions: ['activity.view'] } }
  const page = await open('/users') // not allowed, so the first page opens
  expect(page.get('h1').text()).toBe('Welcome, Asha')
  expect(page.text()).toContain('First company')
  expect(menu(page)).toEqual(['Home', 'Activity'])
})

test('sets up a sign-in from the link', async () => {
  answers['POST set-up'] = {
    body: {
      organisation: 'Demo', organisationCode: 'demo', name: 'Asha', email: 'asha@demo.example',
      secret: 'ABCDEFGH', address: 'otpauth://totp/x?secret=ABCDEFGH',
    },
  }
  answers['POST set-up/finish'] = {}
  const page = await open('/set-up#1.SECRET')
  expect(page.text()).toContain('ABCD EFGH')
  expect(page.find('svg[role=img] path').attributes('d')).toContain('M')

  await page.get('[name=password]').setValue('maize teapot violin')
  await page.get('[name=again]').setValue('something else')
  await page.get('[name=code]').setValue('123456')
  await page.get('form').trigger('submit')
  await flushPromises()
  expect(page.text()).toContain('The two passwords are not the same.')

  await page.get('[name=again]').setValue('maize teapot violin')
  await page.get('form').trigger('submit')
  await flushPromises()
  expect(sent.find((s) => s.address === 'POST set-up/finish')?.body).toEqual({
    token: '1.SECRET', password: 'maize teapot violin', code: '123456',
  })
  expect(page.get('h1').text()).toBe('Welcome, Asha')
})

test('adds a user with a role for one company and shows the link once', async () => {
  answers['GET users'] = { body: [] }
  answers['GET roles'] = { body: [{ id: 9, name: 'Staff', administrator: false, permissions: [] }] }
  answers['GET companies'] = { body: me.companies }
  answers['POST users'] = { body: { token: '1.NEW' } }
  const page = await open('/users')
  const press = async (text: string) => {
    await page.findAll('button').find((b) => b.text() === text)!.trigger('click')
    await flushPromises()
  }
  await press('Add user')
  await page.get('[name=name]').setValue('Jane')
  await page.get('[name=email]').setValue('jane@demo.example')
  await press('Add role')
  await page.get('[aria-label=Company]').setValue(5)
  await page.get('form').trigger('submit')
  await flushPromises()
  expect(sent.find((s) => s.address === 'POST users')?.body).toMatchObject({
    name: 'Jane', email: 'jane@demo.example', roles: [{ roleId: 9, companyId: 5 }],
  })
  const link = page.get('[aria-label="Set-up link"]').element as HTMLInputElement
  expect(link.value).toBe(`${location.origin}/set-up#1.NEW`)
  await press('Close')
  expect(page.find('[aria-label="Set-up link"]').exists()).toBe(false)
})

test('signs out', async () => {
  answers['POST sign-out'] = {}
  const page = await open('/')
  await page.findAll('button').find((b) => b.text() === 'Sign out')!.trigger('click')
  await flushPromises()
  expect(useSession().me).toBeNull()
  expect(page.get('h1').text()).toBe('Sign in')
})
