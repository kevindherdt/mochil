import test from 'node:test';
import assert from 'node:assert/strict';
import { bindEpisodeOverview } from '../static/video-episode-overview.js';

test('preview is silent, activation selects and announces once, and play focus previews its episode', () => {
  const listeners = {}, title = {textContent:''}, description = {textContent:''}, announcement = {textContent:''};
  const buttons = ['0','1'].map(episodeIndex => ({dataset:{episodeIndex}, setAttribute(k,v){this[k]=v}}));
  const root = {querySelector:s => ({'[data-episode-title]':title,'[data-episode-description]':description,'[data-episode-announcement]':announcement})[s], querySelectorAll:()=>buttons, addEventListener:(type,fn)=>listeners[type]=fn};
  bindEpisodeOverview(root,[{displayTitle:'First',overview:'A story'},{displayTitle:'Second',overview:'Another story'}]);
  const selectTarget = button => ({closest:s => s === '[data-episode-index]' ? button : null});
  listeners.focusin({target:selectTarget(buttons[1])});
  assert.equal(title.textContent,'Second');
  assert.equal(buttons[1]['aria-pressed'],'false');
  assert.equal(announcement.textContent,'');
  listeners.click({target:selectTarget(buttons[1])});
  assert.equal(buttons[1]['aria-pressed'],'true');
  assert.match(announcement.textContent,/Second.*Another story/);
  listeners.pointerover({target:selectTarget(buttons[0]),pointerType:'mouse'});
  assert.equal(title.textContent,'First');
  assert.equal(buttons[1]['aria-pressed'],'true');
  const playTarget = {closest:s => s === '.video-episode-card' ? {querySelector:()=>buttons[1]} : null};
  listeners.focusin({target:playTarget});
  assert.equal(title.textContent,'Second');
});
