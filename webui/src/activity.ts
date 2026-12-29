type BufferInfo = {
  ID:number; Target:number; Name:string; Private:boolean; Muted:boolean; Unread:number; Highlights:number
}
type Row = { ID:number; Name:string; Connected:boolean; Buffers:BufferInfo[] | null }

export function activitySummary(rows: Row[], previous: Row[]) {
  const prior = new Map(previous.filter(n => n.Connected).flatMap(n => (n.Buffers ?? []).map(b => [b.ID,b] as const)))
  const alerts: { network:number; buffer:number; label:string; private:boolean }[] = []
  let total = 0, hot = false
  for (const n of rows) for (const b of n.Buffers ?? []) {
    total += b.Muted ? b.Highlights : b.Unread
    const count = b.Private && !b.Muted ? b.Unread : b.Highlights
    if (count) hot = true
    const old = prior.get(b.ID)
    if (!old || !n.Connected || old.Target !== b.Target || old.Muted !== b.Muted || old.Private !== b.Private) continue
    if (count > (old.Private && !old.Muted ? old.Unread : old.Highlights)) {
      alerts.push({network:n.ID, buffer:b.ID, label:n.Name + ' / ' + b.Name, private:b.Private})
    }
  }
  return { total, hot, alerts }
}

export type Theme = Record<string,string>
const tokens = ['base','ink','accent','selection','selected','muted','pink','green','amber','blue','purple','cyan','mode']
export function applyTheme(theme: Theme) {
  const style = document.documentElement.style
  for (const name of tokens) {
    if (/^#[0-9a-f]{6}$/i.test(theme[name])) style.setProperty('--' + name,theme[name])
  }
  const [r,g,b] = [1,3,5].map(i => parseInt(theme.base.slice(i,i+2),16))
  const light = r * .2126 + g * .7152 + b * .0722 > 128
  style.colorScheme = light ? 'light' : 'dark'
  style.setProperty('--shade',light ? '96%' : '87%')
}

export function updateTab(total:number, hot:boolean, theme:Theme) {
  document.title = (total ? '(' + total + (hot ? '!' : '') + ') ' : '') + 'Irkki'
  let icon = document.querySelector<HTMLLinkElement>('link[rel=icon]')
  if (!icon) {
    icon = document.createElement('link')
    icon.rel = 'icon'
    document.head.append(icon)
  }
  const dot = total ? '<circle cx="24" cy="8" r="7" stroke="'+theme.base+'" stroke-width="2" fill="'+(hot?theme.pink:theme.amber)+'"/>' : ''
  const svg = '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32"><rect width="32" height="32" rx="7" fill="'+theme.base+'"/><path d="M6 9l7 7-7 7m10 0h9" fill="none" stroke="'+theme.accent+'" stroke-width="3"/>'+dot+'</svg>'
  const url = 'data:image/svg+xml,' + encodeURIComponent(svg)
  if (icon.href !== url) icon.href = url
}
