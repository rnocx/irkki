export type Run = {
  Text: string; FG?: string; BG?: string; ArtFG?: string; ArtBG?: string
  Bold?: boolean; Italic?: boolean; Underline?: boolean; Strike?: boolean
}
export type Line = { Source?: { network:number; buffer:number; label:string }; Membership?:boolean; At: string; Text: string; Highlight: boolean; Mode?:boolean; Nick?: string; Art?: boolean; Runs?: Run[] }

export function body(row: Line) {
  return row.Nick ? row.Text.slice(row.Nick.length + 3) : row.Text
}

const day = new Intl.DateTimeFormat([], { dateStyle: 'medium' })

// Banners often include a caption or ASCII shading that doesn't look like a
// picture in isolation. Keep these rows with their neighbours, never across
// speakers, dates, or gaps in filtered search results.
export function groupRows(rows: Line[], filtered: boolean) {
  const groups: { time: Date; date: string; first: Line; rows: Line[]; art: boolean; highlight: boolean }[] = []
  const data = rows.map(row => {
    const time = new Date(row.At), text = body(row)
    const graphic = /[\u2500-\u259f]/u.test(text)
    const ascii = !/https?:\/\//i.test(text) && (
      /^[\s|_\\/=~+.*:#-]{3,}$/.test(text) || (text.match(/[|_\\/]/g)?.length ?? 0) >= 3)
    const painted = row.Runs?.some(r => r.BG)
    const candidate = !!row.Art || graphic || ascii || !text.trim() ||
      (painted && / {2}/.test(text)) || / {4}/.test(text)
    return { time, date: day.format(time), candidate, art: !!row.Art }
  })
  const adjacent = (i: number, j: number) => !filtered && !rows[i].Source && !!rows[j] && !rows[i].Mode && !rows[j].Mode &&
    rows[i].Nick === rows[j].Nick && data[i].date === data[j].date
  for (let i = 0; i < rows.length; i++) {
    const row = rows[i], { time, date, candidate } = data[i]
    const before = adjacent(i, i-1), after = adjacent(i, i+1)
    const art = data[i].art || (candidate && ((before && data[i-1].candidate) || (after && data[i+1].candidate))) ||
      (before && after && data[i-1].art && data[i+1].art)
    const prev = groups.at(-1)
    if (art && before && prev?.art) {
      prev.rows.push(row)
      prev.highlight ||= row.Highlight
    } else {
      groups.push({ time, date, first: row, rows: [row], art, highlight: row.Highlight })
    }
  }
  return groups
}

// Paint block elements to the cell edges instead of using font glyphs with
// bearings. The original characters stay selectable in the document.
function blockPaint(char: string) {
  const code = char.charCodeAt(0)
  const ink = 'var(--ink-cell)'
  const fill = (direction: string, eighths: number) =>
    'linear-gradient(to ' + direction + ', ' + ink + ' ' + eighths * 12.5 + '%, transparent 0)'
  if (char === '▀') return fill('bottom', 4)
  if (code >= 0x2581 && code <= 0x2588) return fill('top', code - 0x2580)
  if (code >= 0x2589 && code <= 0x258f) return fill('right', 0x2590 - code)
  if (char === '▐') return fill('left', 4)
  if (char === '▔') return fill('bottom', 1)
  if (char === '▕') return fill('left', 1)
  if (code >= 0x2591 && code <= 0x2593) {
    const shade = 'color-mix(in srgb, ' + ink + ' ' + (code - 0x2590) * 25 + '%, transparent)'
    return 'linear-gradient(' + shade + ',' + shade + ')'
  }
  if (code >= 0x2596 && code <= 0x259f) {
    // Bits in reading order: top left, top right, bottom left, bottom right.
    const mask = [4,8,1,13,9,7,11,2,6,14][code - 0x2596]
    return [1,2,4,8].flatMap((bit,i) => mask & bit
      ? ['linear-gradient(' + ink + ',' + ink + ') ' + (i%2 ? 'right' : 'left') +
        ' ' + (i<2 ? 'top' : 'bottom') + ' / 50% 50% no-repeat'] : []).join(',')
  }
}

export function cells(row: Line) {
  const pieces = []
  for (const run of row.Runs ?? [{ Text: body(row) }]) {
    const text = run.Text.replace(/[\u200b\ufeff]/g, '').replaceAll('\t','    ')
    for (const [part] of text.matchAll(/([▀-█░-▓])\1*|[▉-▐▔-▟]|[^▀-▟]+/gu)) {
      const paint = blockPaint(part[0])
      const bg = run.ArtBG ?? run.BG ?? 'transparent'
      pieces.push({ run, text: part, width: Array.from(part).length, painted: !!paint,
        background: paint ? paint + ' ' + bg : bg })
    }
  }
  return pieces
}
