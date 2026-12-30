import { strFromU8, unzipSync } from 'fflate'

const most = { file: 5_000_000, part: 50_000_000 } // bytes, packed and unpacked

const parse = (xml: string) => new DOMParser().parseFromString(xml, 'application/xml')
/** Finds elements by name, whatever prefix the program that made the workbook uses. */
const all = (from: Document | Element, name: string) => [...from.getElementsByTagNameNS('*', name)]
/** The text of a cell or a shared text. Reading aids for Japanese (rPh) are not part of it. */
const textOf = (e: Element) => all(e, 't').filter((t) => t.parentElement?.localName !== 'rPh').map((t) => t.textContent).join('')

/** The number of a column: A is 0 and AB is 27. */
const columnOf = (place: string) => [.../^[A-Z]+/.exec(place)![0]].reduce((n, letter) => n * 26 + letter.charCodeAt(0) - 64, 0) - 1

/** Excel keeps 15 digits, and stores 0.3 at times as 0.30000000000000004. This gives what Excel shows. */
function numberText(stored: string): string {
  const read = Number(stored)
  return Number.isFinite(read) ? String(Number(read.toPrecision(15))) : stored
}

export interface Row {
  /** The number of the row in Excel. */
  number: number
  cells: string[]
}

/** Reads the first sheet of an .xlsx workbook as text. Throws when the file is something else. */
export function readWorkbook(file: Uint8Array): Row[] {
  if (file.length > most.file) throw new Error('too large')
  const wanted = /^xl\/(workbook\.xml|_rels\/workbook\.xml\.rels|sharedStrings\.xml|worksheets\/[^/]+\.xml)$/
  const parts = unzipSync(file, {
    filter: ({ name, originalSize }) => {
      if (!wanted.test(name)) return false
      if (originalSize > most.part) throw new Error('too large')
      return true
    },
  })
  const part = (name: string) => {
    if (!parts[name]) throw new Error(`no ${name}`)
    return parse(strFromU8(parts[name]))
  }
  const first = all(part('xl/workbook.xml'), 'sheet')[0]
  const id = [...(first?.attributes ?? [])].find((a) => a.localName === 'id')?.value
  const target = all(part('xl/_rels/workbook.xml.rels'), 'Relationship').find((r) => r.getAttribute('Id') === id)?.getAttribute('Target')
  if (!target) throw new Error('no sheet')
  const shared = parts['xl/sharedStrings.xml'] ? all(part('xl/sharedStrings.xml'), 'si').map(textOf) : []

  let last = 0
  return all(part(target.startsWith('/') ? target.slice(1) : `xl/${target}`), 'row').map((row) => {
    last = Number(row.getAttribute('r')) || last + 1
    const cells: string[] = []
    for (const c of all(row, 'c')) {
      const place = c.getAttribute('r')
      const value = all(c, 'v')[0]?.textContent ?? ''
      const kind = c.getAttribute('t') ?? 'n'
      cells[place ? columnOf(place) : cells.length] = (
        kind === 's' ? (shared[Number(value)] ?? '') : kind === 'inlineStr' ? textOf(c) : kind === 'n' && value ? numberText(value) : value
      ).trim()
    }
    return { number: last, cells: Array.from(cells, (text) => text ?? '') }
  })
}
