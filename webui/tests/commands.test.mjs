import test from 'node:test'
import assert from 'node:assert/strict'
import { parseCommand, searchBuffers } from '../src/commands.ts'

test('commands preserve message spacing and separate peers from content', () => {
  assert.deepEqual(parseCommand('  artwork  '), {kind:'text',body:'  artwork  '})
  assert.deepEqual(parseCommand(' /ME waves  twice '), {kind:'me',body:'waves  twice '})
  assert.deepEqual(parseCommand('/msg Ann hi  there'), {kind:'msg',name:'Ann',body:'hi  there'})
  for (const kind of ['whois','query','nick']) {
    assert.deepEqual(parseCommand('/'+kind+' Ann'), {kind,name:'Ann'})
  }
  assert.deepEqual(parseCommand('/join #chat'), {kind:'join',name:'#chat'})
  assert.deepEqual(parseCommand('/part'), {kind:'part',name:''})
  assert.deepEqual(parseCommand('/part &chat'), {kind:'part',name:'&chat'})
})

test('unsupported and malformed actions never become messages', () => {
  for (const input of [' /raw QUIT','//quit','/me','/me /quit','/msg ann /join #x','/msg ann',
    '/join #a,#b','/join #a key','/part all','/whois a b','/whois a;b','/nick -server','/query a\n/quit']) {
    assert.equal(parseCommand(input).kind,'error',input)
  }
})

test('switcher distinguishes duplicate labels and ranks exact names first', () => {
  const items = ['#generalist','#general','#general','@Ann'].map((label,buffer) =>
    ({label,buffer,server:buffer===2?'WeeChat / OFTC':'Libera'}))
  const ids = q => searchBuffers(items,q).map(x=>x.buffer)
  assert.deepEqual(ids('general'),[1,2,0])
  assert.deepEqual(ids('oftc GNRL'),[2])
  assert.deepEqual(ids('ann'),[3])
  assert.deepEqual(ids('absent'),[])
  assert.deepEqual(ids(''),[0,1,2,3])
})
