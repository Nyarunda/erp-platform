import { flushPromises } from '@vue/test-utils'
import { expect, test } from 'vitest'
import { answers, open, press } from './testing'
import { nextTheme, theme } from './theme'

test('groups the menu', async () => {
  const page = await open('/')
  expect(page.findAll('nav p').map((p) => p.text())).toEqual(['Finance', 'Set-up'])
  expect(page.get('nav [aria-current=page]').text()).toBe('Home')
})

test('remembers that the menu is put away', async () => {
  const first = await open('/')
  expect(first.get('aside').classes()).toContain('lg:block')
  await press(first, 'Show or hide the menu')
  expect(first.get('aside').classes()).toContain('lg:hidden')
  first.unmount()
  const again = await open('/')
  expect(again.get('aside').classes()).toContain('lg:hidden')
})

test('closes the menu after a choice', async () => {
  answers['GET roles'] = { body: [] }
  const page = await open('/')
  await press(page, 'Open the menu')
  expect(page.get('aside').classes()).toContain('fixed')
  await page.findAll('nav a').find((a) => a.text() === 'Roles')!.trigger('click')
  await flushPromises()
  expect(page.get('h1').text()).toBe('Roles')
  expect(page.get('aside').classes()).not.toContain('fixed')
})

test('remembers the colours', () => {
  const shown = () => document.documentElement.dataset.theme
  expect(theme.value).toBe('automatic')
  nextTheme()
  expect([shown(), localStorage.getItem('theme')]).toEqual(['light', 'light'])
  nextTheme()
  expect([shown(), localStorage.getItem('theme')]).toEqual(['dark', 'dark'])
  nextTheme()
  expect(shown()).toBeUndefined()
})

test('opens the accounts of the company chosen on the first page', async () => {
  answers['GET categories'] = { body: [] }
  answers['GET companies/5/accounts'] = { body: [] }
  const page = await open('/')
  await page.get('main li a').trigger('click')
  await flushPromises()
  expect((page.get('[name=company]').element as HTMLSelectElement).value).toBe('5')
})
