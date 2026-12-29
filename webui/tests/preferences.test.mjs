import test from 'node:test'
import assert from 'node:assert/strict'
import { adjacent, defaults, normalize } from '../src/preferences.ts'
import { previewable } from '../src/links.ts'

test('compact defaults and stored layout bounds',()=>{
  assert.equal(defaults.density,'Compact')
  assert.equal(defaults.previews,false)
  assert.deepEqual(normalize({density:'bad',timestamps:'never',typing:'false',font:NaN}),defaults)
  const prefs=normalize({font:44,buffers:-60,members:990,density:'Relaxed',events:false})
  assert.deepEqual([prefs.font,prefs.buffers,prefs.members,prefs.density,prefs.events],[20,156,310,'Relaxed',false])
})
test('keyboard navigation wraps, skipping read buffers and the current buffer',()=>{
  const items = [0,0,1,0].map((unread,buffer)=>({buffer,unread,highlights:0}))
  assert.equal(adjacent(items,0,-1,false).buffer,3)
  assert.equal(adjacent(items,3,1,false).buffer,0)
  assert.equal(adjacent(items,3,1,true).buffer,2)
  assert.equal(adjacent(items,2,1,true),undefined)
  items[1].highlights=1
  assert.equal(adjacent(items,2,-1,true).buffer,1)
  assert.equal(adjacent([],1,-1,false),undefined)
})
test('preview buttons only appear for direct HTTPS image paths',()=>{
  assert.ok(previewable('https://example.org/a.JPEG?size=400'))
  for(const href of ['http://example.org/a.png','https://example.org/a.svg','https://example.org/?image=a.jpg','https://a:b@example.org/a.png','file:///a.png','javascript:void(0)']) {
    assert.equal(previewable(href),false)
  }
})
