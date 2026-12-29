import test from 'node:test'
import assert from 'node:assert/strict'
import { cells, groupRows } from '../src/art.ts'
import { fragments } from '../src/links.ts'

function line(text, nick = 'leo', art = false) {
  return { At:'2026-03-01T10:00:00Z', Nick:nick, Text:'<' + nick + '> ' + text, Highlight:false, Art:art }
}

test('pictures include mixed lettering, borders and blank rows', () => {
  const block = line('█'.repeat(12), 'leo', true)
  const rows = [block, line('    Irkki   '), block, line(' '), line('╚══════════╝'), line('hello!')]
  const groups = groupRows(rows, false)
  assert.deepEqual(groups.map(g => [g.rows.length, g.art]), [[5,true],[1,false]])
  assert.equal(groupRows([block,line('title'),block],false).length,1)
  assert.equal(groupRows([line('/___\\'),line('|   |')],false).length,1)
})

test('grid boundaries respect authors, dates and searches', () => {
  const rows = [line('first'),line('second'),line('third','ann'),{...line('fourth','ann'),At:'2026-03-02T10:00:00Z'}]
  assert.equal(groupRows(rows,false).length,4)
  const art = rows.map(r => ({...r, Art:true}))
  assert.equal(groupRows(art,false).length,3)
  assert.equal(groupRows(art,true).length,4)
  assert.equal(groupRows([line('https://example.org/a'),line('https://example.org/b')],false).length,2)
})

test('block faces reach cell edges across changes of colour', () => {
  const row = {...line(''),Runs:[{Text:'\t██',FG:'#ff0000'},{Text:'\u200b▀▄▌▐░▒▓▙',BG:'#000000'}]}
  const spans = cells(row)
  assert.equal(spans.reduce((sum,c) => sum+c.width,0),14)
  assert.equal(spans[0].text,'    ')
  assert.equal(spans[1].width,2)
  assert.ok(spans.slice(1).every(c => c.painted && c.background.includes('gradient')))
  assert.equal(cells(line('A\u00a0B\ufeff'))[0].width,3)
})

test('link boundaries preserve surrounding styles and plain text', () => {
  const runs = [{Text:'See (htt',Bold:true},{Text:'ps://example.org/a?b=1). Or http://example.org/test_(2)!',Italic:true}]
  const text = runs.map(r=>r.Text).join('')
  const result = fragments(text,runs)
  assert.deepEqual(result.filter(r=>r.href).map(r=>r.Text),['https://example.org/a?b=1','http://example.org/test_(2)'])
  assert.equal(result.map(r=>r.Text).join(''),text)
  assert.ok(result[0].Bold && result.at(-1).Italic)
})

test('other schemes and disguised URLs stay plain', () => {
  const text = 'javascript:alert(1) file:///tmp/a data:text/html,x https://user:pass@example.org https://example.org/\u202eabc https://bad\\example.org'
  assert.ok(fragments(text).every(r=>!r.href))
})
