import test from 'node:test'
import assert from 'node:assert/strict'
import { effectivePlaybackQuality, loadPlaybackQualityPolicy, qualityHLSURL } from '../static/playback-quality.js'

const storage = values => ({ getItem: key => values[key] ?? null })

test('playback quality selects the configured network profile', () => {
  const values = storage({'bobobooks-playback-wifi-quality':'maximum','bobobooks-playback-mobile-quality':'low'})
  assert.equal(effectivePlaybackQuality({connection:{type:'wifi'}}, values), 'maximum')
  assert.equal(effectivePlaybackQuality({connection:{type:'cellular'}}, values), 'low')
  assert.equal(effectivePlaybackQuality({connection:{saveData:true}}, values), 'low')
})

test('quality HLS URLs retain encoded identities and query strings', () => {
  assert.equal(qualityHLSURL('/api/audio-hls/music/item/index.m3u8?v=one', 'medium'), '/api/audio-hls/music/item/medium/index.m3u8?v=one')
  assert.equal(qualityHLSURL('/ordinary/file.mp3', 'low'), '/ordinary/file.mp3')
})

test('server policy primes both browser network profiles', async () => {
  const values = new Map()
  await loadPlaybackQualityPolicy(async () => ({data:{wifi_quality:'high',mobile_quality:'medium'}}), {setItem:(key,value)=>values.set(key,value)})
  assert.equal(values.get('bobobooks-playback-wifi-quality'), 'high')
  assert.equal(values.get('bobobooks-playback-mobile-quality'), 'medium')
})
