import { test } from 'node:test'
import assert from 'node:assert/strict'
import { P2PSession } from '../p2p.mjs'

test('WebRTC data channel carries authenticated encrypted RPC', async () => {
  const psk = '42'.repeat(32)
  const a = new P2PSession({initiator: true, psk, stun: false, dispatch: async (method, params) => ({side: 'a', method, params})})
  const b = new P2PSession({initiator: false, psk, stun: false, dispatch: async (method, params) => ({side: 'b', method, params})})
  try {
    const offer = await a.createOffer()
    const answer = await b.acceptOffer(offer)
    await a.setAnswer(answer)
    await Promise.all([a.waitUntilReady(15_000), b.waitUntilReady(15_000)])
    assert.equal(await b.rpc('adb', {args: ['version']}, 5_000).then(v => v.side), 'a')
    assert.equal(await a.rpc('agent', {prompt: 'x'}, 5_000).then(v => v.side), 'b')
  } finally {
    a.close()
    b.close()
  }
})
