const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const path = require('node:path');
const {projects, reply} = require('./check-window-project-split.cjs');
const playwright = require(process.env.PLAYWRIGHT_MODULE || 'playwright');
const assets = path.resolve(__dirname, '../internal/localui/assets');

async function run(browser, native) {
  const context = await browser.newContext({locale:'ru-RU'});
  const page = await context.newPage();
  page.setDefaultTimeout(12000);
  const origin = 'http://127.0.0.1:17840';
  const errors = [], reads = [], history = [{seq:5,kind:'report'}], preferences = {};
  let unavailable = false;
  page.on('pageerror', error => errors.push(error.message));
  await context.addInitScript(native => {
    window.played = [];
    let time = Date.now();
    Date.now = () => time;
    window.nextTaskSoundPoll = () => {
      time += 4500;
      window.kotelCheckBackgroundNotifications();
    };
    if (native === 'mac') {
      window.webkit = {messageHandlers:{taskSound:{postMessage:kind => window.played.push(kind)}}};
    } else if (native === 'windows') {
      window.amTaskSound = async kind => { window.played.push(kind); return true; };
    } else {
      let clip;
      const fetch = window.fetch;
      window.fetch = (url, options) => {
        if (url.startsWith('/task-') && url.endsWith('.wav')) clip = url.slice(6,-4);
        return fetch(url, options);
      };
      window.Audio = class {
        constructor() { this.kind = clip; this.paused = true; }
        async play() { window.played.push(this.kind); }
      };
    }
  }, native);
  await context.route(origin+'/**', async route => {
    const url = new URL(route.request().url());
    const p = url.pathname;
    if (p === '/api/task-sounds') {
      const after = JSON.parse(url.searchParams.get('after') || '{}').game;
      reads.push(after);
      if (unavailable) return route.fulfill({status:503, body:'Fixture unavailable'});
      return route.fulfill({json:{game:{
        through:history.at(-1).seq,
        events:after == null ? [] : history.filter(event => event.seq > after),
      }}});
    }
    if (p === '/api/window-preferences') {
      if (route.request().method() === 'GET') return route.fulfill({json:preferences});
      Object.assign(preferences,route.request().postDataJSON());
      return route.fulfill({json:{ok:true}});
    }
    if (p.startsWith('/api/')) {
      const value = reply(url, url.searchParams.get('project') || 'game', projects);
      if (p === '/api/window') value.task_sounds = true;
      return route.fulfill({json:value});
    }
    if (p === '/') {
      const body = (await fs.readFile(path.join(assets,'index.html'),'utf8'))
        .replace('<html ','<html data-profile-settings="true" ')
        .replace('id="am-concept"','id="am-concept" class="am-task-sidebar-preview"');
      return route.fulfill({body,contentType:'text/html; charset=utf-8'});
    }
    if (!/^\/(fonts\/)?[a-zA-Z0-9_.-]+$/.test(p)) return route.abort();
    return route.fulfill({path:path.join(assets,p.slice(1))});
  });
  const start = () => page.locator('#boot-cover').waitFor({state:'hidden'});
  const tick = () => page.evaluate(() => window.nextTaskSoundPoll());
  const played = () => page.evaluate(() => window.played);
  async function poll() {
    const response = page.waitForResponse(response => new URL(response.url()).pathname === '/api/task-sounds');
    await tick();
    await (await response).finished();
  }
  try {
    await page.goto(origin+'/#task-sounds');
    await start();
    await poll();
    assert.deepEqual(reads,[undefined]);
    assert.deepEqual(await played(),[],'old events must be silent');
    if (!native && await page.evaluate(() => !!navigator.locks)) {
      const second = await context.newPage();
      await second.goto(origin+'/#task-sounds');
      await second.locator('#boot-cover').waitFor({state:'hidden'});
      await second.evaluate(() => window.nextTaskSoundPoll());
      const leader = await second.evaluate(async () => (await navigator.locks.query()).held.length);
      assert.equal(leader,1,'browser tabs elect a single sound player');
      await second.close();
      assert.deepEqual(reads,[undefined]);
    }

    history.push({seq:6,kind:'report'},{seq:7,kind:'failed'},{seq:8,kind:'question'});
    unavailable = true;
    await poll();
    unavailable = false;
    await poll();
    await page.waitForFunction(() => window.played.length === 3);
    assert.deepEqual(reads,[undefined,5,5],'an unavailable response preserves the cursor');
    assert.deepEqual(await played(),['success','error','question']);
    await poll();
    assert.deepEqual(await played(),['success','error','question'],'refresh does not replay a cue');

    await page.locator('#settings-open').click();
    await page.locator('#settings-dialog .am-settings-nav [data-tab=notifications]').click();
    const toggle = page.getByRole('switch',{name:'Звуки задач'});
    assert.equal(await toggle.getAttribute('aria-checked'),'true');
    await toggle.click();
    await page.evaluate(() => window.messengerFlushPreferences());
    assert.equal(preferences['kotel-task-sounds'],'off');
    history.push({seq:9,kind:'failed'});
    await tick();
    assert.equal(reads.length,4,'disabled cues do not poll');
    const restarted = page.waitForResponse(response => new URL(response.url()).pathname === '/api/task-sounds');
    await toggle.click();
    await (await restarted).finished();
    assert.equal(reads.at(-1),undefined,'enabling sets a silent baseline');
    assert.equal(await toggle.getAttribute('aria-checked'),'true');
    assert.deepEqual(await played(),['success','error','question']);
    history.push({seq:10,kind:'question'});
    await poll();
    await page.waitForFunction(() => window.played.length === 4);
    assert.deepEqual(await played(),['success','error','question','question']);
    assert.deepEqual(errors,[]);
  } finally {
    await context.close();
  }
}

(async()=>{
  const engine = process.env.BROWSER_ENGINE || 'chromium';
  const browser = await playwright[engine].launch();
  try {
    await run(browser, 'mac');
    await run(browser, 'windows');
    await run(browser, '');
    console.log('Task sounds use silent baselines, distinct native cues, and the saved notification preference.');
  } finally {
    await browser.close();
  }
})().catch(error => {console.error(error);process.exitCode=1;});
