import test from 'node:test'
import assert from 'node:assert/strict'
import { activitySummary } from '../src/activity.ts'

const rows = (props={}) => [{ID:1,Name:'Libera',Connected:true,Buffers:[
  {ID:2,Target:3,Private:false,Muted:false,Name:'#go',Highlights:0,Unread:2,...props}
]}]
test('baseline, reconnects and reads never create desktop alerts',()=>{
  const hot = rows({Highlights:1})
  for (const prior of [[],hot,rows({Target:5}),rows({Highlights:2}),[{...rows()[0],Connected:false}]]) {
    assert.equal(activitySummary(hot,prior).alerts.length,0)
  }
  assert.equal(activitySummary(rows({Unread:3}),rows()).alerts.length,0)
})
test('new highlights and private messages alert once, muted counts follow the sidebar',()=>{
  const state = activitySummary(rows({Muted:true,Highlights:1}),rows({Muted:true}))
  assert.equal(state.total,1)
  assert.equal(state.hot,true)
  assert.equal(state.alerts[0].label,'Libera / #go')
  const pm = activitySummary(rows({Private:true,Unread:3}),rows({Private:true}))
  assert.equal(pm.total,3)
  assert.equal(pm.alerts[0].private,true)
})
