import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import {chromium} from 'playwright';

const browser = await chromium.launch({executablePath:process.env.CHROMIUM_PATH || '/usr/bin/chromium',headless:true});
try {
  for (const width of [1440,390]) {
    const page = await browser.newPage({viewport:{width,height:900}, hasTouch:width===390});
    const errors=[]; page.on('pageerror', error=>errors.push(error.message));
    await page.route('http://video.test/**', async route => {
      const path=new URL(route.request().url()).pathname;
      if (/^\/static\/[\w-]+\.(js|css)$/.test(path)) await route.fulfill({contentType:path.endsWith('.css')?'text/css':'text/javascript',body:await readFile(new URL(`../internal/web${path}`,import.meta.url),'utf8')});
      else if(path==='/') await route.fulfill({contentType:'text/html',body:'<!doctype html><link rel="stylesheet" href="/static/app.css"><link rel="stylesheet" href="/static/video-polish.css"><select id="video-layout"><option value="covers">covers</option><option value="list">list</option></select><details id="view-menu"></details><div id="status"></div><div id="collection-index"></div>'});
      else await route.abort();
    });
    await page.goto('http://video.test/');
    await page.evaluate(async()=>{
      const {createVideoLibrary}=await import('/static/video-library.js');
      window.calls=[];
      const episodes={1:[{id:'one',title:'First',episode_title:'A first episode with a long title',season:1,episode:1,overview:'A long readable description. '.repeat(25)+'End of description.',stream_url:'/one'}, {id:'two',title:'Second',season:1,episode:2,overview:'',stream_url:'/two'}],2:[{id:'three',title:'Third',season:2,episode:1,overview:'Season two description',stream_url:'/three'}]};
      const requestJSON=async (url,options={})=>{window.calls.push({url,method:options.method||'GET'});if(url.startsWith('/api/video-shows')) return {data:[{name:'Show',source_name:'Show',count:3,seasons:[{number:1,count:2},{number:2,count:1}]}]}; if(url.startsWith('/api/videos?')) return {data:episodes[new URL(url,location.href).searchParams.get('season')]};return {data:{effective:{}}};};
      const controller=createVideoLibrary({document,$:s=>document.querySelector(s),escapeHTML:s=>String(s).replaceAll('&','&amp;').replaceAll('<','&lt;').replaceAll('"','&quot;'),requestJSON});
      document.querySelector('#video-index').hidden=false;
      await controller.load('fixture','',true,'tv');
    });
    await page.locator('.video-show>summary').click();
    await page.locator('.video-season>summary').first().click();
    const first=page.locator('.video-season').first();
    await first.locator('[data-episode-index="1"]').waitFor();
    const cards=first.locator('.video-episode-card');
    const boxes=await cards.evaluateAll(es=>es.map(e=>{const r=e.getBoundingClientRect();return {x:r.x,y:r.y,bottom:r.bottom,right:r.right}}));
    if(width===390){
      assert.ok(boxes[1].y>=boxes[0].bottom, 'mobile episode rows stack vertically');
      assert.ok(boxes.every(r=>r.x>=0&&r.right<=width), 'mobile rows fit viewport');
      assert.equal(await cards.first().locator('.video-episode-synopsis').isVisible(),true);
      assert.match(await cards.first().locator('.video-episode-synopsis').textContent(),/long readable/);
      assert.match(await cards.first().locator('.video-episode-synopsis').textContent(),/End of description/);
      assert.equal(await cards.first().locator('.video-episode-synopsis').evaluate(e=>e.clientHeight===e.scrollHeight && getComputedStyle(e).webkitLineClamp==='none'),true);
      assert.equal(await cards.first().locator('.video-episode-select').evaluate(e=>getComputedStyle(e).flexDirection),'row');
      assert.equal(await first.locator('.video-episode-overview').isVisible(),false);
    }else{
      assert.equal(await first.locator('.video-episode-overview').isVisible(),true);
      assert.equal(await cards.first().locator('.video-episode-synopsis').isVisible(),false);
    }
    assert.match(await first.locator('[data-episode-description]').textContent(),/long readable/);
    assert.equal(await first.locator('[data-episode-announcement]').textContent(),'');
    if(width===390) await first.locator('[data-episode-index="1"]').tap(); else await first.locator('[data-episode-index="1"]').hover();
    assert.match(await first.locator('[data-episode-description]').textContent(),/No description available/);
    if(width===1440) {
      assert.equal(await first.locator('[data-episode-index="1"]').getAttribute('aria-pressed'),'false');
      assert.equal(await first.locator('[data-episode-announcement]').textContent(),'');
      await first.locator('[data-episode-index="1"]').click();
    }
    assert.match(await first.locator('[data-episode-announcement]').textContent(),/Second.*No description available/);
    await first.locator('[data-episode-index="0"]').focus();
    assert.match(await first.locator('[data-episode-description]').textContent(),/long readable/);
    assert.equal(await first.locator('[data-episode-index="1"]').getAttribute('aria-pressed'),'true');
    await first.locator('.video-episode-play').nth(1).focus();
    assert.match(await first.locator('[data-episode-description]').textContent(),/No description available/);
    await first.locator('[data-episode-index="0"]').focus();
    await page.keyboard.press('Enter');
    assert.equal(await page.locator('#video-player').evaluate(e=>e.open),false);
    await page.locator('.video-season>summary').nth(1).click();
    const second=page.locator('.video-season').nth(1);
    await second.locator('[data-episode-index]').waitFor();
    assert.match(await second.locator('[data-episode-description]').textContent(),/Season two/);
    assert.equal(await first.locator('[data-episode-index="0"]').getAttribute('aria-pressed'),'true');
    await page.selectOption('#video-layout','list');
    await second.locator('[data-episode-index]').click();
    assert.equal(await page.locator('#video-player').evaluate(e=>e.open),false);
    assert.equal(await page.evaluate(()=>window.calls.some(c=>c.method!=='GET')),false);
    await second.locator('.video-episode-play').click();
    assert.equal(await page.locator('#video-player').evaluate(e=>e.open),true);
    assert.deepEqual(errors,[]);
    console.log(`Episode selection, seasons, empty description and list layout passed at ${width}px`);
    await page.close();
  }
} finally {await browser.close()}
