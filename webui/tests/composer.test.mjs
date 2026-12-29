import test from 'node:test'
import assert from 'node:assert/strict'
import { suggestions, complete, recall, remember } from '../src/composer.ts'

const people = ['Annette','ann','ANN','bad name','bob'].map(Nick => ({Nick}))

test('Tab addresses a nick, replacing the whole word under the caret', () => {
  const match = suggestions('ANold hello',2,people,true)
  assert.deepEqual(match.names,['ann','Annette'])
  assert.deepEqual(complete(match,0),{text:'ann: hello',caret:4})
  assert.deepEqual(complete(suggestions('hi 🙂 an',8,people,true),1),{text:'hi 🙂 Annette ',caret:14})
  assert.equal(suggestions('no',2,people,true),undefined)
  assert.equal(suggestions('',0,people,true),undefined)
})

test('touch suggestions follow @ and preserve the surrounding text', () => {
  assert.equal(suggestions('an',2,people,false),undefined)
  assert.equal(suggestions('mail@an',7,people,false),undefined)
  assert.deepEqual(complete(suggestions('hey @an',7,people,false),0),{text:'hey @ann ',caret:9})
  assert.deepEqual(suggestions('@',1,people,false).names,['ann','Annette','bob'])
  assert.equal(suggestions(' '.repeat(4095)+'@',4096,people,false),undefined)
})

test('history restores unfinished drafts, skips repeats and bounds retained entries', () => {
  const h = {sent:[],index:0}
  const draft = {text:'still typing'}
  for (let i=0;i<60;i++) remember(h,{text:String(i)})
  remember(h,{text:'59'})
  assert.equal(h.sent.length,50)
  assert.equal(h.sent[0].text,'10')
  assert.deepEqual(recall(h,draft,-1),{text:'59'})
  assert.equal(recall(h,h.sent[49],-1).text,'58')
  assert.equal(recall(h,h.sent[48],1).text,'59')
  assert.deepEqual(recall(h,h.sent[49],1),draft)
  assert.equal(recall(h,draft,1),undefined)
  recall(h,draft,-1)
  assert.deepEqual(recall(h,h.sent[49],'restore'),draft)
  assert.equal(recall({sent:[],index:0},draft,-1),undefined)
})

test('sending a recalled line returns the saved draft', () => {
  const h = {sent:[],index:0}
  const draft = {text:'still writing'}
  remember(h,{text:'prior'})
  const recalled = recall(h,draft,-1)
  assert.deepEqual(remember(h,{...recalled,text:'edited'}),draft)
  assert.equal(h.sent[0].text,'prior')
  assert.equal(h.sent[1].text,'edited')
  assert.equal(h.pending,undefined)
})
