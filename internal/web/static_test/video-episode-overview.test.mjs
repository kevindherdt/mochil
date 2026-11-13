import test from 'node:test';
import assert from 'node:assert/strict';
import { bindEpisodeOverview } from '../static/video-episode-overview.js';

test('preview changes collapse the description and toggle does not activate an episode', () => {
  const listeners = {}, title = {textContent:''}, description = {textContent:''};
  const toggle = {textContent:'', attrs:{}, setAttribute(k,v){this.attrs[k]=v}, getAttribute(k){return this.attrs[k]}, focus(){}};
  const overview = {classList:{toggle(){}}};
  const buttons = ['0','1'].map(episodeIndex => ({dataset:{episodeIndex}}));
  const root = {querySelector:s => ({'[data-episode-title]':title,'[data-episode-description]':description,'[data-episode-toggle]':toggle,'.video-episode-overview':overview})[s], querySelectorAll:()=>buttons, addEventListener:(type,fn)=>listeners[type]=fn};
  bindEpisodeOverview(root,[{displayTitle:'First',overview:'A story'},{displayTitle:'Second',overview:'Another story'}]);
  const target = button => ({closest:s => s === '[data-episode-index]' ? button : null});
  const toggleTarget = {closest:s => s === '[data-episode-toggle]' ? toggle : null};
  listeners.click({target:toggleTarget});
  assert.equal(toggle.getAttribute('aria-expanded'),'true');
  listeners.pointerover({target:target(buttons[1]),pointerType:'mouse'});
  assert.equal(title.textContent,'Second');
  assert.equal(description.textContent,'Another story');
  assert.equal(toggle.getAttribute('aria-expanded'),'false');
  listeners.focusin({target:target(buttons[0])});
  assert.equal(title.textContent,'First');
});
