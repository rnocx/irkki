export type Entry = { text: string }
export type History = { sent: Entry[]; index: number; pending?: Entry }

export function remember(history: History, entry: Entry) {
  const last = history.sent.at(-1)
  if (last?.text !== entry.text) {
    history.sent.push({ text: entry.text })
    if (history.sent.length > 50) history.sent.shift()
  }
  const pending = history.pending
  resetHistory(history)
  return pending
}

function resetHistory(history: History) {
  history.index = history.sent.length
  history.pending = undefined
}

// Save the unfinished line once. Recalled messages are copied by the caller
// so editing them can never change the stored text.
export function recall(history: History, current: Entry, direction: -1 | 1 | 'restore') {
  if (direction === -1 && history.index > 0) {
    history.pending ??= { text: current.text }
    history.index--
    return history.sent[history.index]
  }
  if (!history.pending || direction === -1) return
  if (direction === 1 && ++history.index < history.sent.length) return history.sent[history.index]
  const original = history.pending
  resetHistory(history)
  return original
}

export function suggestions(text: string, caret: number, members: { Nick: string }[], explicit: boolean) {
  const word = text.slice(0, caret).match(/\S+$/u)?.[0]
  if (!word) return
  const mention = word.startsWith('@')
  if (!mention && !explicit) return
  const prefix = word.slice(mention ? 1 : 0).toLowerCase()
  const before = text.slice(0, caret - word.length)
  const after = text.slice(caret).replace(/^\S+/u, '')
  const suffix = (!before && !mention ? ':' : '') + (after ? '' : ' ')
  const seen = new Set<string>()
  const names: string[] = []
  for (const { Nick } of members) {
    const key = Nick.toLowerCase()
    if (!key.startsWith(prefix) || seen.has(key) || !Nick || /[\s\p{Cc}]/u.test(Nick)) continue
    if (before.length + Number(mention) + Nick.length + suffix.length + after.length > 4096) continue
    seen.add(key)
    names.push(Nick)
  }
  if (!names.length) return
  names.sort((a,b) => a.localeCompare(b, undefined, { sensitivity: 'base' }))
  return { text, caret, names, before: before + (mention ? '@' : ''), suffix, after }
}

export type Completion = NonNullable<ReturnType<typeof suggestions>>

export function complete(match: Completion, index: number) {
  const head = match.before + match.names[index] + match.suffix
  return { text: head + match.after, caret: head.length }
}
