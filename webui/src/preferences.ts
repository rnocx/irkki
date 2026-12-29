export const defaults = {
  density:'Compact', font:14, timestamps:'Minutes', events:true, typing:true,
  previews:false, remember:true, buffers:184, members:150
}
export type Preferences = typeof defaults
export function clamp(value:number, min:number, max:number) {
  return Math.min(max,Math.max(min,Math.round(value)))
}
export function normalize(raw:Partial<Preferences>):Preferences {
  const p = {...defaults}
  for (const key of ['events','typing','previews','remember'] as const) {
    if (typeof raw[key] === 'boolean') p[key] = raw[key]
  }
  if (['Compact','Normal','Relaxed'].includes(raw.density ?? '')) p.density = raw.density!
  if (['Off','Minutes','Seconds'].includes(raw.timestamps ?? '')) p.timestamps = raw.timestamps!
  if (Number.isFinite(raw.font)) p.font = clamp(raw.font!,12,20)
  if (Number.isFinite(raw.buffers)) p.buffers = clamp(raw.buffers!,156,360)
  if (Number.isFinite(raw.members)) p.members = clamp(raw.members!,106,310)
  return p
}
export function preferences() {
  try { return normalize(JSON.parse(localStorage.getItem('irkki.display') ?? '{}')) }
  catch { return {...defaults} }
}

export function adjacent<T extends {buffer:number; unread:number; highlights:number}>(
  items:T[], current:number, direction:number, unread:boolean
) {
  const index = items.findIndex(x => x.buffer === current)
  const start = index < 0 && direction < 0 ? 0 : index
  for (let i=1;i<=items.length;i++) {
    const item = items[(start + direction*i + items.length) % items.length]
    if (item.buffer !== current && (!unread || item.unread || item.highlights)) return item
  }
}
