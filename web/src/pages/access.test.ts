import { flushPromises } from '@vue/test-utils'
import { expect, test } from 'vitest'
import type { User } from '../api'
import { useSession } from '../stores/session'
import { answers, branches, me, open, press, sent, type Page } from '../testing'

const jane: User = { id: 2, email: 'jane@demo.example', name: 'Jane', active: true, setUp: true, roles: [] }

const signedOut = { status: 401, body: { error: 'Please sign in.' } }
const menu = (page: Page) => page.findAll('nav a').map((a) => a.text())

test('asks a stranger to sign in, then opens the page they wanted', async () => {
  answers['GET me'] = signedOut
  answers['GET users'] = { body: [jane] }
  answers['GET roles'] = { body: [] }
  answers['GET companies'] = { body: [] }
  answers['GET dimensions'] = { body: [] }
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
  answers['GET me'] = { body: { ...me, permissions: ['activity.view'], companies: [{ ...me.companies[0], permissions: ['activity.view'] }] } }
  const page = await open('/users') // not allowed, so the first page opens
  expect(page.get('h1').text()).toBe('Welcome, Asha')
  expect(page.text()).toContain('First company')
  expect(menu(page)).toEqual(['Home', 'Approvals', 'Substitutes', 'Activity'])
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

test('adds a user with a role for one branch of one company and shows the link once', async () => {
  answers['GET users'] = { body: [] }
  answers['GET roles'] = { body: [{ id: 9, name: 'Staff', administrator: false, permissions: [] }] }
  answers['GET companies'] = { body: me.companies }
  answers['GET dimensions'] = { body: [{ id: 3, code: 'BRANCH', name: 'Branch', companyIds: [5], values: branches }] }
  answers['POST users'] = { body: { token: '1.NEW' } }
  const page = await open('/users')
  await press(page, 'Add user')
  await page.get('[name=name]').setValue('Jane')
  await page.get('[name=email]').setValue('jane@demo.example')
  await press(page, 'Add role')
  await page.get('[aria-label=Company]').setValue(5)
  await page.get('[aria-label="Limited to"]').setValue(32)
  await page.get('form').trigger('submit')
  await flushPromises()
  expect(sent.find((s) => s.address === 'POST users')?.body).toMatchObject({
    name: 'Jane', email: 'jane@demo.example', roles: [{ roleId: 9, companyId: 5, valueId: 32 }],
  })
  const link = page.get('[aria-label="Set-up link"]').element as HTMLInputElement
  expect(link.value).toBe(`${location.origin}/set-up#1.NEW`)
  await press(page, 'Close')
  expect(page.find('[aria-label="Set-up link"]').exists()).toBe(false)
})

test('signs out', async () => {
  answers['POST sign-out'] = {}
  const page = await open('/')
  await press(page, 'Sign out')
  expect(useSession().me).toBeNull()
  expect(page.get('h1').text()).toBe('Sign in')
})
