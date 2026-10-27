import { createAudioCompatibility } from './audio-compatibility.js?v=1'
import { AudioRecoveryAction, createAudioPlaybackRecovery } from './audio-playback-recovery.js?v=1'

/** Owns source startup, bounded reconnects, and compatibility fallback for one audio item. */
export function createAudioPlaybackSession({ setStatus, isActive, updateTimeline, resumeGain, onMode = () => {} }) {
  const compatibility=createAudioCompatibility({setStatus})
  const recovery=createAudioPlaybackRecovery()
  let retryTimer=0,stallTimer=0,currentAudio
  const clearTimers=()=>{clearTimeout(retryTimer);clearTimeout(stallTimer);retryTimer=stallTimer=0}
  function close(){clearTimers();compatibility.reset();if(currentAudio){currentAudio.autoplay=false;currentAudio.onerror=currentAudio.onwaiting=currentAudio.onplaying=currentAudio.oncanplay=currentAudio.onloadedmetadata=null};currentAudio=null}
  function open({identity,item,audio,resumeAt=0,quality='maximum'}){
    close();currentAudio=audio;audio.autoplay=true;recovery.transition(identity)
    let started=false,usingCompatibility=false
    const active=()=>currentAudio===audio&&isActive(item)
    const begin=()=>{if(started||!active())return;started=true;if(resumeAt>0&&resumeAt<audio.duration-2)audio.currentTime=resumeAt;updateTimeline();resumeGain();audio.play().catch(()=>{})}
    const attachCompatibility=async()=>{if(!active())return;usingCompatibility=true;onMode('converted',quality);started=false;await compatibility.attach({item,audio,quality:quality==='maximum'?'high':quality,resumeAt,onReady:()=>{setStatus();begin()},onFatal:()=>recover(recovery.onError(Boolean(item.compatibility_url)))})}
    const recover=action=>{if(!active())return;clearTimers();resumeAt=Number.isFinite(audio.currentTime)&&audio.currentTime>0?audio.currentTime:resumeAt;if(action.type===AudioRecoveryAction.Terminal){setStatus('Playback lost its connection. Select this item to try again.');return};setStatus(action.type===AudioRecoveryAction.Fallback?'Preparing compatibility playback…':`Reconnecting… ${action.attempt} of 3`);retryTimer=setTimeout(async()=>{if(!active())return;started=false;if(action.type===AudioRecoveryAction.Fallback||usingCompatibility)await attachCompatibility();else audio.load()},action.type===AudioRecoveryAction.Fallback?0:Math.min(2400,action.attempt*600))}
    onMode('original',quality)
    audio.onloadedmetadata=begin
    audio.onerror=()=>recover(recovery.onError(Boolean(item.compatibility_url)))
    audio.onwaiting=()=>{if(!active()||audio.paused)return;clearTimeout(stallTimer);stallTimer=setTimeout(()=>recover(recovery.onStall(Boolean(item.compatibility_url))),12000)}
    audio.onplaying=()=>{clearTimers();recovery.ready();setStatus()}
    audio.oncanplay=()=>clearTimeout(stallTimer)
    if(quality!=='maximum'&&item.compatibility_url)attachCompatibility()
    else if(audio.readyState>=1)begin()
  }
  return {open,close}
}
