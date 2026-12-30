import { ref } from 'vue'

/** The user's choice of colours, kept in this browser. Automatic follows the computer or phone. */
export const themes = ['automatic', 'light', 'dark'] as const
export type Theme = (typeof themes)[number]

const place = 'theme'
const saved = localStorage.getItem(place)
export const theme = ref<Theme>(themes.find((t) => t === saved) ?? 'automatic')

function show() {
  if (theme.value === 'automatic') delete document.documentElement.dataset.theme
  else document.documentElement.dataset.theme = theme.value
}
show()

export function nextTheme() {
  theme.value = themes[(themes.indexOf(theme.value) + 1) % themes.length]!
  localStorage.setItem(place, theme.value)
  show()
}
