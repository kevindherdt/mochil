import assert from 'node:assert/strict'
import test from 'node:test'
import { createAudioPlaybackSession } from '../static/audio-playback-session.js'

test('a newly opened source keeps autoplay intent through asynchronous preparation', async () => {
  const item = { id: 'next' }
  let plays = 0
  const audio = {
    autoplay: false,
    readyState: 1,
    duration: 180,
    currentTime: 0,
    play: async () => { plays++ },
  }
  const session = createAudioPlaybackSession({
    setStatus() {},
    isActive: value => value === item,
    updateTimeline() {},
    resumeGain() {},
  })

  session.open({ identity: 'music:next', item, audio })
  await Promise.resolve()

  assert.equal(audio.autoplay, true)
  assert.equal(plays, 1)
  session.close()
  assert.equal(audio.autoplay, false)
})
