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

export function dayAfter(date: string): string {
  const day = new Date(date)
  day.setUTCDate(day.getUTCDate() + 1)
  return day.toISOString().slice(0, 10)
}
