import { strFromU8, strToU8, unzipSync, zipSync } from 'fflate'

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

/** A cell of a workbook to write. The number is text, such as -1250.5, so that nothing is lost on the way. */
export interface Cell {
  text?: string
  number?: string
  format?: 'whole' | 'cents' | 'percent'
  bold?: boolean
  right?: boolean
  /** A line above, as over a total. */
  line?: boolean
  indent?: number
}
export interface Sheet {
  name: string
  widths: number[]
  rows: Cell[][]
}

// Control characters cannot be in XML at all.
const escaped = (text: string) => text.replace(/[\u0000-\u0008\u000b\u000c\u000e-\u001f\ufffe\uffff]/g, '').replace(/[&<>"]/g, (c) => `&#${c.charCodeAt(0)};`)

/** Excel wants names of up to 31 characters, without some signs, and no two the same. */
function sheetNames(names: string[]): string[] {
  const used = new Set<string>()
  return names.map((name) => {
    const clean = name.replace(/[\\/?*[\]:]/g, ' ').replace(/^'+|'+$/g, '').trim() || 'Sheet'
    let one = clean.slice(0, 31)
    for (let n = 2; used.has(one.toLowerCase()); n++) one = `${clean.slice(0, 31 - ` ${n}`.length)} ${n}`
    used.add(one.toLowerCase())
    return one
  })
}

const placeOf = (column: number, row: number) => {
  let letters = ''
  for (let n = column + 1; n > 0; n = Math.floor((n - 1) / 26)) letters = String.fromCharCode(65 + ((n - 1) % 26)) + letters
  return `${letters}${row + 1}`
}

/** Makes an .xlsx workbook with real numbers, so that Excel can calculate with them. */
export function writeWorkbook(sheets: Sheet[]): Uint8Array<ArrayBuffer> {
  const main = 'xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"'
  const links = 'http://schemas.openxmlformats.org/officeDocument/2006/relationships'
  const types = 'application/vnd.openxmlformats-officedocument.spreadsheetml'
  const formats = { cents: 164, percent: 165, whole: 166 } // see styles.xml below; brackets are below zero
  const styles: string[] = []
  const styleOf = (c: Cell) => {
    const align = `${c.right ? ' horizontal="right"' : c.indent ? ' horizontal="left"' : ''}${c.indent ? ` indent="${c.indent}"` : ''}`
    const style = `<xf numFmtId="${c.format ? formats[c.format] : 0}" fontId="${c.bold ? 1 : 0}" fillId="0" borderId="${c.line ? 1 : 0}" xfId="0" applyNumberFormat="1" applyFont="1" applyBorder="1" applyAlignment="1">${align ? `<alignment${align}/>` : ''}</xf>`
    const at = styles.indexOf(style)
    return at >= 0 ? at : styles.push(style) - 1
  }
  styleOf({}) // the first is that of every other cell
  const names = sheetNames(sheets.map((s) => s.name))
  const files: Record<string, string> = {}
  sheets.forEach((s, i) => {
    const rows = s.rows.map((cells, r) => `<row r="${r + 1}">${cells.map((c, n) => {
      const place = `r="${placeOf(n, r)}" s="${styleOf(c)}"`
      return c.number !== undefined ? `<c ${place}><v>${escaped(c.number)}</v></c>`
        : c.text ? `<c ${place} t="inlineStr"><is><t xml:space="preserve">${escaped(c.text)}</t></is></c>` : ''
    }).join('')}</row>`)
    const widths = s.widths.map((w, n) => `<col min="${n + 1}" max="${n + 1}" width="${w}" customWidth="1"/>`).join('')
    files[`xl/worksheets/sheet${i + 1}.xml`] = `<worksheet ${main}><sheetPr><pageSetUpPr fitToPage="1"/></sheetPr><cols>${widths}</cols><sheetData>${rows.join('')}</sheetData><pageSetup paperSize="9" fitToHeight="0"/></worksheet>`
  })
  files['xl/workbook.xml'] = `<workbook ${main} xmlns:r="${links}"><sheets>${names.map((name, i) => `<sheet name="${escaped(name)}" sheetId="${i + 1}" r:id="rId${i + 1}"/>`).join('')}</sheets></workbook>`
  const relation = (id: number, type: string, target: string) => `<Relationship Id="rId${id}" Type="${links}/${type}" Target="${target}"/>`
  const relations = (list: string) => `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">${list}</Relationships>`
  files['xl/_rels/workbook.xml.rels'] = relations(sheets.map((_, i) => relation(i + 1, 'worksheet', `worksheets/sheet${i + 1}.xml`)).join('') + relation(sheets.length + 1, 'styles', 'styles.xml'))
  files['_rels/.rels'] = relations(relation(1, 'officeDocument', 'xl/workbook.xml'))
  files['xl/styles.xml'] = `<styleSheet ${main}><numFmts count="3"><numFmt numFmtId="164" formatCode="#,##0.00##;(#,##0.00##);&#34;–&#34;"/><numFmt numFmtId="165" formatCode="0.00&#34;%&#34;;(0.00&#34;%&#34;)"/><numFmt numFmtId="166" formatCode="#,##0;(#,##0);&#34;–&#34;"/></numFmts>`
    + '<fonts count="2"><font><sz val="11"/><name val="Calibri"/></font><font><b/><sz val="11"/><name val="Calibri"/></font></fonts>'
    + '<fills count="2"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill></fills>'
    + '<borders count="2"><border><left/><right/><top/><bottom/><diagonal/></border><border><left/><right/><top style="thin"/><bottom/><diagonal/></border></borders>'
    + `<cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs><cellXfs count="${styles.length}">${styles.join('')}</cellXfs><cellStyles count="1"><cellStyle name="Normal" xfId="0" builtinId="0"/></cellStyles></styleSheet>`
  files['[Content_Types].xml'] = '<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>'
    + `<Override PartName="/xl/workbook.xml" ContentType="${types}.sheet.main+xml"/><Override PartName="/xl/styles.xml" ContentType="${types}.styles+xml"/>`
    + `${sheets.map((_, i) => `<Override PartName="/xl/worksheets/sheet${i + 1}.xml" ContentType="${types}.worksheet+xml"/>`).join('')}</Types>`
  return zipSync(Object.fromEntries(Object.entries(files).map(([name, xml]) => [name, strToU8(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>${xml}`)])))
}
