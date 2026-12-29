import type { Run } from './art'

type Fragment = Run & { href?: string }

// Recognize the visible URL only. IRC style boundaries can fall inside it,
// but sender-provided styles must never hide part of the destination.
export function fragments(text: string, runs?: Run[]): Fragment[] {
  const styles = runs ?? [{ Text: text }]
  if (!/https?:\/\//i.test(text)) return styles
  const result: Fragment[] = []
  let pos = 0, index = 0, start = 0
  function advance(end: number, keep: boolean) {
    while (pos < end && index < styles.length) {
      const run = styles[index]
      const next = start + run.Text.length
      if (keep) result.push({ ...run, Text: run.Text.slice(pos-start, end-start) })
      pos = Math.min(end, next)
      if (pos === next) {
        start = next
        index++
      }
    }
  }
  for (const match of text.matchAll(/(?:^|[\s(<['"])(https?:\/\/[^\s<>"']+)/gi)) {
    const raw = match[1]
    let url = raw.replace(/[.,!?:;]+$/, '')
    if (url.endsWith(')') && !url.includes('(')) url = url.slice(0,-1)
    if (url.endsWith(']') && !url.includes('[')) url = url.slice(0,-1)
    if (/[\\\p{Cc}\p{Cf}]/u.test(url)) continue
    let dest: URL
    try { dest = new URL(url) } catch { continue }
    if (!dest.hostname || dest.username || dest.password) continue
    const offset = match.index! + match[0].length - raw.length
    advance(offset, true)
    result.push({ Text: url, href: dest.href })
    advance(offset + url.length, false)
  }
  advance(text.length, true)
  return result
}

export function previewable(href:string) {
  try {
    const url = new URL(href)
    return url.protocol === 'https:' && !url.username && !url.password &&
      /\.(avif|gif|jpe?g|png|webp)$/i.test(url.pathname)
  } catch { return false }
}
