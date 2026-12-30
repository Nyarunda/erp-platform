import type { FiscalYear } from './api'

/** The words for each status of a period. The names on the left come from the server. */
export const periodStatuses: Record<string, { name: string; hint: string; badge?: string }> = {
  future: { name: 'Not open yet', hint: 'Nobody can post' },
  open: { name: 'Open', hint: 'Daily work', badge: 'badge-success' },
  adjusting: { name: 'Adjusting', hint: 'Adjustments only', badge: 'badge-warning' },
  closed: { name: 'Closed', hint: 'Nobody can post' },
}

// Dates are text, such as 2026-07-01. They are read as UTC throughout, so that the time zone of the
// browser cannot move them by a day.
const words = new Intl.DateTimeFormat('en', { month: 'long', year: 'numeric', timeZone: 'UTC' })
const monthOnly = new Intl.DateTimeFormat('en', { month: 'long', timeZone: 'UTC' })

/** The month of a date, such as July 2026. */
export const monthName = (date: string) => words.format(new Date(date))

export const monthNames = Array.from({ length: 12 }, (_, i) => monthOnly.format(Date.UTC(2026, i)))

function moved(date: string, days: number): string {
  const day = new Date(date)
  day.setUTCDate(day.getUTCDate() + days)
  return day.toISOString().slice(0, 10)
}
export const dayAfter = (date: string) => moved(date, 1)
export const dayBefore = (date: string) => moved(date, -1)

/** The fiscal year with this day, up to the period of the day. Without one it is the whole last year. */
export function yearToDate(years: FiscalYear[], day: string): { from: string; to: string } {
  const now = years.find((y) => y.starts <= day && day <= y.ends)
  const year = now ?? years.at(-1)
  return { from: year?.starts ?? '', to: now?.periods.find((p) => day <= p.ends)?.ends ?? year?.ends ?? day }
}
