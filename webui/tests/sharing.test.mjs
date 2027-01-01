import test from 'node:test'
import assert from 'node:assert/strict'
import { needsReview, review, literal, bytes } from '../src/sharing.ts'

test('reviews command fragments, controls, line separators and combined byte length', () => {
  for (const text of [' /part', 'x\r\n/quit', 'x\u2028y', 'x\0', '🙂'.repeat(301)]) {
    assert.ok(needsReview(text,text,'#chat'))
  }
  assert.ok(needsReview('art','/part','#chat'))
  assert.ok(needsReview('a','a'.repeat(1201),'#chat'))
  assert.equal(needsReview('a','word '.repeat(60),'#chat'),false)
  assert.equal(needsReview('hi','hey hi','#chat'),false)
})

test('literal review normalizes lines and preserves indentation', () => {
  const result = review(' /part\r\n\r  hi\tthere\u2029/quit','#chat')
  assert.deepEqual(result.lines,['>  /part','  hi there','> /quit'])
  assert.equal(result.draft,'> /part hi there /quit')
  assert.equal(literal('/msg nick hello'),'> /msg nick hello')
})

test('wraps on code points and quotes wrapped slash commands', () => {
  const text = '🙂'.repeat(35) + '/nick foo'
  const { lines } = review(text,'#chat')
  assert.deepEqual(lines,['🙂'.repeat(35),'> /nick foo'])
  assert.ok(lines.every(line => bytes(line)<=142))
})

test('never silently truncates a large paste or posts invalid text', () => {
  assert.equal(review('a\n'.repeat(200),'#chat').lines.length,200)
  assert.ok(review('a\n'.repeat(201),'#chat').warning)
  for (const text of [' \r\n','\x01ACTION','a'.repeat(1048577)]) assert.ok(review(text,'#chat').error)
})
