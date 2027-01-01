const encoder = new TextEncoder()
export const bytes = (text: string) => encoder.encode(text).length
// Match share.MessageBudget, including the conservative IRC sender prefix.
const budget = (target: string) => 510 - 353 - bytes('PRIVMSG ' + target + ' :')
export const literal = (text: string) => text.trimStart().startsWith('/') ? '> ' + text : text

// share.InlineBytes: a single line up to this goes into the draft, and the host
// asks before it sends more than three messages.
const inlineBytes = 1200

export function needsReview(text: string, combined: string, target: string) {
  return /[\p{Cc}\u2028\u2029]/u.test(text) || literal(text) !== text ||
    literal(combined) !== combined || bytes(combined) > inlineBytes
}

export function review(text: string, target: string): { error?:string; draft?:string; warning?:string; lines?:string[] } {
  const size = bytes(text)
  if (size > 1 << 20) return { error:'Paste exceeds 1 MiB. Share a file instead.' }
  if (!text.trim()) return { error:'Enter some text.' }
  const normalized = text.replace(/\r\n?|\u2028|\u2029/g, '\n').replaceAll('\t',' ')
  if (/\p{Cc}/u.test(normalized.replaceAll('\n',''))) return { error:'Remove control characters before sharing.' }
  const draft = literal(normalized.trim().replace(/\s+/g,' '))
  const limit = budget(target)
  const lines: string[] = []
  const overflow = { draft, warning:'Too long to send as individual messages. Share a link instead.' }
  if (limit < 6) return overflow
  for (let rest of normalized.split('\n')) {
    rest = rest.trimEnd()
    while (rest) {
      // Reserve space for quoting slash-leading parts, including wrapped lines.
      let length = 0, used = 0
      for (const c of rest) {
        used += bytes(c)
        if (used > limit - 2) break
        length += c.length
      }
      const line = rest.slice(0,length)
      if (line.trim()) lines.push(literal(line))
      if (lines.length > 200) return overflow
      rest = rest.slice(length)
    }
  }
  return { draft, lines }
}

export const expiries = {
  Jirafeau: { hour:'1 hour', day:'1 day', week:'1 week', month:'1 month' },
  Litterbox: { '1h':'1 hour', '12h':'12 hours', '24h':'1 day', '72h':'3 days' },
  PrivateBin: { '5min':'5 minutes', '10min':'10 minutes', '1hour':'1 hour', '1day':'1 day', '1week':'1 week', '1month':'1 month' }
}
export type Service = keyof typeof expiries
export type Target = { Network:number; Buffer:number; Target:number }
