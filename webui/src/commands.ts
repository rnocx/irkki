export type Command =
  | { kind: 'text' | 'me'; body: string }
  | { kind: 'msg'; name: string; body: string }
  | { kind: 'join' | 'part' | 'query' | 'nick' | 'whois'; name: string }
  | { kind: 'error'; error: string }

export function parseCommand(text: string): Command {
  if (/[\p{Cc}\u2028\u2029]/u.test(text)) return { kind:'error', error:'Send one line at a time.' }
  const input = text.trimStart()
  if (!input.startsWith('/')) return { kind:'text', body:text }
  const [,verb,args = ''] = /^\/(\S*)(?:\s+([\s\S]*))?$/.exec(input)!
  const kind = verb.toLowerCase()
  const name = args.trim()
  const nick = /^[a-zA-Z_\[\]{}^~|`\\][a-zA-Z0-9_\[\]{}^~|`\\-]{0,63}$/
  const channel = /^[#&][\p{L}\p{M}\p{N}._+~#/|`^!\[\]{}\-]{1,63}$/u
  switch (kind) {
    case 'join':
      if (channel.test(name)) return { kind,name }
      return { kind:'error', error:'Usage: /join #channel' }
    case 'part':
      if (!name || channel.test(name)) return { kind,name }
      return { kind:'error', error:'Usage: /part [#channel]' }
    case 'nick': case 'query': case 'whois':
      if (nick.test(name)) return { kind,name }
      return { kind:'error', error:'Usage: /' + kind + ' nickname' }
    case 'me':
      if (name && !name.startsWith('/')) return { kind, body:args }
      return { kind:'error', error:'Usage: /me action' }
    case 'msg': {
      const match = /^(\S+)\s+(.+)$/u.exec(args)
      if (match && nick.test(match[1]) && match[2].trim() && !match[2].trimStart().startsWith('/')) {
        return { kind, name:match[1], body:match[2] }
      }
      return { kind:'error', error:'Usage: /msg nickname message' }
    }
    default:
      return { kind:'error', error:'Available commands: /join, /part, /query, /me, /nick, /whois, /msg' }
  }
}

export type Destination = { network:number; buffer:number; label:string; server:string; unread:number; highlights:number }

// Prefer exact names, then prefixes, then nearby characters in order.
function score(name: string, word: string) {
  const value = name.toLowerCase()
  if (value === word || value.replace(/^[#&@]/,'') === word) return 0
  let next = 0, gaps = 0
  for (const c of word) {
    const index = value.indexOf(c,next)
    if (index < 0) return Infinity
    gaps += index - next
    next = index + c.length
  }
  return 1 + gaps
}

export function searchBuffers(items: Destination[], filter: string) {
  const terms = filter.trim().toLowerCase().split(/\s+/).filter(Boolean)
  if (!terms.length) return items
  return items.map(item => ({
    item, rank: terms.reduce((n,term) => n + Math.min(score(item.label,term), score(item.server,term)+5),0)
  })).filter(hit => Number.isFinite(hit.rank)).sort((a,b) => a.rank-b.rank).map(hit => hit.item)
}
