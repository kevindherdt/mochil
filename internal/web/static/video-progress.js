import { createProgressSync } from './progress-sync.js?v=3'
import { createPassiveProgressOwnership } from './passive-progress-ownership.js?v=3'

export function createVideoProgress({ requestJSON, getActive, getVideo, deviceID }) {
  const ownership = createPassiveProgressOwnership()
  let generation = 0, claimGeneration = 0, lastSaved = -1
  const endpoint = payload => `/api/video-progress/${encodeURIComponent(payload.libraryID)}/${encodeURIComponent(payload.itemID)}`
  const sync = createProgressSync({
    save: async ({ claimGeneration: _claim, libraryID, itemID, ...value }) =>
      (await requestJSON(endpoint({ libraryID, itemID }), {
        method: 'PUT', keepalive: true,
        headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(value),
      })).data,
    resolveConflict: async (payload, _error, isCurrent) => {
      try {
        const remote = (await requestJSON(endpoint(payload))).data
        if (!isCurrent()) return { handled: true }
        if (payload.claimGeneration !== claimGeneration) return { revision: remote?.revision, handled: true }
        const item = getActive()
        const playing = item?.library_id === payload.libraryID && item?.id === payload.itemID && !getVideo().paused
        const passiveRetry = ownership.resolve(remote, payload, playing)
        return { revision: remote?.revision, retry: payload.explicit_seek || passiveRetry, handled: true }
      } catch { return { handled: true } }
    },
  })

  function reset(item) {
    generation++
    ownership.reset()
    lastSaved = -1
    sync.reset(item?.progress?.revision)
  }

  function claim() {
    claimGeneration++
    ownership.claim()
    lastSaved = -1
  }

  async function save(force = false) {
    const item = getActive(), video = getVideo()
    if (!item || !Number.isFinite(video.duration) || video.duration <= 0 || !Number.isFinite(video.currentTime)) return false
    if (!ownership.canSave(video.currentTime) || (!force && Math.abs(video.currentTime - lastSaved) < 10)) return false
    const currentGeneration = generation, currentClaim = claimGeneration
    const explicitSeek = ownership.claimed()
    lastSaved = video.currentTime
    const knownDuration = Number(item.duration_seconds)
    try {
      const saved = await sync.submit({
        libraryID: item.library_id, itemID: item.id,
        position_seconds: video.currentTime,
        duration_seconds: Number.isFinite(knownDuration) && knownDuration > 0 ? knownDuration : video.duration,
        device_id: deviceID, finished: video.ended, explicit_seek: explicitSeek,
        claimGeneration: currentClaim,
      })
      if (generation !== currentGeneration) return false
      if (claimGeneration === currentClaim) {
        if (saved) ownership.releaseClaim()
        else if (explicitSeek) ownership.claim()
      }
      return saved
    } catch {
      if (generation === currentGeneration) {
        lastSaved = -1
        if (claimGeneration === currentClaim && explicitSeek) ownership.claim()
      }
      return false
    }
  }

  return { reset, claim, save, activate: ownership.activate }
}
