const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const path = require('node:path');
const {projects, reply} = require('./check-window-project-split.cjs');
const playwright = require(process.env.PLAYWRIGHT_MODULE || 'playwright');
const assets = path.resolve(__dirname, '../internal/localui/assets');

async function run(browser, native) {
  const context = await browser.newContext({locale:'ru-RU',colorScheme:'dark'});
  const page = await context.newPage();
  page.setDefaultTimeout(12000);
  const origin = 'http://127.0.0.1:17840';
  const errors = [], reads = [], history = [{seq:5,kind:'report'}], preferences = {};
  const shortReport=Boolean(native);
  const olderReads=[];
  let unavailable = false, releasePictures, releaseHistory;
  const historyGate=new Promise(resolve=>{releaseHistory=resolve;});
  const pictureGate=new Promise(resolve=>{releasePictures=resolve;});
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
    if(p==='/api/task-image'){
      await pictureGate;
      return route.fulfill({contentType:'image/svg+xml',body:'<svg xmlns="http://www.w3.org/2000/svg" width="3840" height="2160"><rect width="100%" height="100%" fill="gray"/></svg>'});
    }
    if (p.startsWith('/api/')) {
      const value = reply(url, url.searchParams.get('project') || 'game', projects);
      if (p === '/api/window') {
        value.task_sounds = true;
        value.tasks = value.tasks.filter(t => t.id !== 'game-3');
      }
      if (p === '/api/task' && value.task.id === 'game-3') {
        value.task = {...value.task, archived:native!=='windows',keep_open:native==='windows'};
        value.history_version="archive-page";value.owner_thread=false;
        const before=url.searchParams.get('before');
        if(!before&&url.searchParams.get('version')===value.history_version){
          value.history_state='unchanged';
          delete value.items;
        }else if(shortReport&&before){
          olderReads.push(before);
          await historyGate;
          value.history_before=before==='older'?'notes':before==='notes'?'oldest':'';
          value.items=before==='older'?[{kind:'tool',title:'work_plan',text:'План работы',author:'worker',run:1,at:value.task.finished_at}]:
            Array.from({length:24},(_,i)=>({kind:'note',author:'owner',text:'Предыдущая запись '+i,at:value.task.created_at}));
        }else{
          if(shortReport){value.items=[];value.history_before='older';}
          else for(let i=0;i<60;i++)value.items.push({kind:'note',author:'owner',text:'Подробности шага '+i,at:value.task.finished_at});
          value.items.push({kind:'report',author:'worker',verified:true,at:value.task.finished_at,text:'Архивный отчёт воркера',images:[1,2,3].map(i=>({id:'screenshot-'+i,name:'Снимок '+i}))});
        }
      }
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

    const report={kind:'report',task_id:'game-3',state:'done',title:'Звуки меню',agent:'codex',
      remote_peer:'pc2',remote_name:'ПК-2',ran_model:'gpt-6.2-sol[effort=high]',active_duration_ms:125000};
    const longTitle='Подготовка сборки и проверка совместимости с предыдущей версией приложения';
    history.push({...report,seq:6},
      {seq:7,kind:'failed',task_id:'game-4',agent:'claude',state:'failed',title:longTitle},
      {seq:8,kind:'question',task_id:'game-2',agent:'codex',title:'Проверка навигации',remote_peer:'pc1'});
    unavailable = true;
    await poll();
    unavailable = false;
    await poll();
    await page.waitForFunction(() => window.played.length === 3);
    assert.deepEqual(reads,[undefined,5,5],'an unavailable response preserves the cursor');
    assert.deepEqual(await played(),['success','error','question']);
    await poll();
    assert.deepEqual(await played(),['success','error','question'],'refresh does not replay a cue');

    const cards=page.locator('.am-task-notice');
    assert.equal(await cards.count(),3);
    const success=page.locator('[data-key="task-event-game-3-6"] .am-task-notice');
    for(const text of ['Игра, Звуки меню','ПК-2','Codex Sol 6.2 High','Завершено за 2 мин 5 с']){
      assert.ok((await success.innerText()).includes(text),await success.innerText());
    }
    assert.ok((await cards.nth(1).innerText()).includes('Задача не выполнена'));
    assert.ok((await cards.nth(2).innerText()).includes('Ждёт моего ответа'));
    if(native==='mac'&&process.env.NOTICE_CAPTURE)await page.locator('#notice-cards').screenshot({path:process.env.NOTICE_CAPTURE});
    const colors=await cards.evaluateAll(items=>items.map(item=>{
      const style=getComputedStyle(item.parentElement);
      return {outline:style.borderTopColor,background:style.backgroundColor};
    }));
    assert.equal(new Set(colors.map(color=>color.outline)).size,1);
    assert.equal(new Set(colors.map(color=>color.background)).size,1);
    if(native==='mac'&&process.env.NOTICE_CAPTURE){
      await page.screenshot({path:process.env.NOTICE_CAPTURE.replace('.png','-window.png')});
    }
    await page.evaluate(()=>window.__kotelLocalAPI.showNotice('Готово'));
    const viewport=page.viewportSize();
    for(const width of [viewport.width,390]){
      await page.setViewportSize({...viewport,width});
      await page.waitForFunction(()=>Math.abs(document.querySelector('#am-concept').getBoundingClientRect().right-document.querySelector('#notices').getBoundingClientRect().right-24)<1);
      const boxes=await page.locator('.am-notices :is(.am-notice,.am-toast):visible').evaluateAll(nodes=>nodes.map(node=>{
        const {left,right,width}=node.getBoundingClientRect();
        const icon=node.querySelector('.am-notice-icon');
        const before=icon.getBoundingClientRect().left-left-node.clientLeft;
        const after=icon.nextElementSibling.getBoundingClientRect().left-icon.getBoundingClientRect().right;
        if(!icon.getClientRects().length)throw Error('missing status icon');
        return {left,right,width,before,after,overflow:node.scrollWidth>node.clientWidth};
      }));
      assert.equal(boxes.length,4);
      assert.ok(boxes.every(b=>b.left>0&&b.right<width&&b.width===boxes[0].width&&!b.overflow),JSON.stringify(boxes));
      assert.ok(boxes.every(b=>b.before>0&&b.before===b.after),JSON.stringify(boxes));
      const expectedWidth=await page.locator('#notices').evaluate(n=>{
        const style=getComputedStyle(n);
        return Math.min(24*parseFloat(style.fontSize),innerWidth-2*parseFloat(style.insetInlineEnd));
      });
      assert.equal(boxes[0].width,expectedWidth);
      const frame=await page.locator('#am-concept').boundingBox();
      assert.equal(frame.x+frame.width-boxes[0].right,24);
      const spacing=await page.locator('#notice-cards .am-notice').first().evaluate(n=>{
        const row=document.querySelector('.am-sidebar-task');
        const style=getComputedStyle(n), expected=getComputedStyle(row);
        return [style.paddingInlineStart,style.paddingInlineEnd,expected.paddingInlineStart];
      });
      assert.deepEqual(spacing,[spacing[2],spacing[2],spacing[2]]);
      const bar=page.locator('.am-task-toolbar:visible').first();
      if(width===viewport.width && await bar.count()){
        const toolbar=await bar.boundingBox(), notice=await page.locator('#notices').boundingBox();
        assert.ok(Math.abs(notice.y-toolbar.y-toolbar.height-24)<=1,JSON.stringify({toolbar,notice}));
      }
      const title=cards.nth(1).locator('.am-notice-title');
      assert.equal(await title.getAttribute('title'),'Игра, '+longTitle);
      assert.ok(await title.evaluate(n=>n.scrollWidth>n.clientWidth&&n.clientWidth===n.parentElement.clientWidth&&
        getComputedStyle(n).textOverflow==='ellipsis'&&n.scrollHeight===n.clientHeight),'long titles use the full row');
      assert.equal((await title.boundingBox()).height,(await success.locator('.am-notice-title').boundingBox()).height);
    }
    await page.setViewportSize(viewport);
    const card=success.locator('..'), info=page.locator('#notices .am-toast').first();
    const surface=n=>n.evaluate(node=>getComputedStyle(node).backgroundColor);
    await page.mouse.move(1,1);
    const idle=await surface(card), infoIdle=await surface(info);
    await success.hover();
    assert.notEqual(await surface(card),idle,'an actionable card responds to hover');
    if(native==='mac'&&process.env.NOTICE_CAPTURE)await page.screenshot({path:process.env.NOTICE_CAPTURE.replace('.png','-hover.png')});
    await info.hover();
    assert.equal(await surface(card),idle);
    assert.equal(await surface(info),infoIdle,'informational cards keep their surface');
    await page.evaluate(()=>window.__kotelLocalAPI.showNotice(null));
    const opening=page.waitForRequest(r=>new URL(r.url()).pathname==='/api/task'&&new URL(r.url()).searchParams.get('id')==='game-3');
    await success.click();
    await opening;
    await page.getByText('Архивный отчёт воркера',{exact:true}).first().waitFor();
    const thread=page.locator('#thread');
    const atEnd=()=>page.waitForFunction(()=>{
      const n=document.querySelector('#thread');
      return n.scrollHeight>n.clientHeight && Math.abs(n.scrollHeight-n.clientHeight-n.scrollTop)<2;
    });
    if(!shortReport)await atEnd();
    const status=thread.getByText('Отчёт отправлен координатору',{exact:true}).last();
    await status.waitFor();
    if(shortReport){
      // A completion notice should fill spare space even when a page adds only folded work.
      releaseHistory();
      await thread.getByText('Предыдущая запись 23',{exact:true}).waitFor({state:'attached'});
      await atEnd();
      assert.deepEqual(olderReads,['older','notes'],'stop paging after the visible area is filled');
    }
    if(!native){
      await thread.evaluate(n=>{n.scrollTop=100;});
      await page.locator('#to-bottom').waitFor();
    }
    releasePictures();
    await page.waitForFunction(()=>[...document.querySelectorAll('#thread .am-picture')].filter(n=>n.naturalWidth===3840).length===3);
    await page.evaluate(()=>new Promise(r=>requestAnimationFrame(()=>requestAnimationFrame(r))));
    if(!native){
      assert.equal(await thread.evaluate(n=>n.scrollTop),100,'late screenshots preserve the reading position');
      await page.evaluate(()=>window.kotelOpenNotification('game','game-3'));
      await atEnd();
    }
    const statusBottom=await status.evaluate(n=>n.getBoundingClientRect().bottom);
    const inputTop=await page.locator('#compose .am-compose-field').evaluate(n=>n.getBoundingClientRect().top);
    assert.ok(inputTop-statusBottom>=0&&inputTop-statusBottom<80,JSON.stringify({inputTop,statusBottom}));
    await atEnd();
    if(shortReport&&process.env.NOTICE_CAPTURE){
      console.log('Completed report gap: '+(inputTop-statusBottom)+' CSS pixels');
      await page.screenshot({path:process.env.NOTICE_CAPTURE.replace('.png','-opened-report.png')});
    }
    await thread.evaluate(n=>{n.scrollTop=100;});
    await page.evaluate(()=>window.kotelOpenNotification('game','game-3'));
    await atEnd();
    if(shortReport)assert.deepEqual(olderReads,['older','notes'],'reopening a filled thread reuses loaded pages');
    assert.equal(await success.count(),0);
    await page.locator('#settings-open').click();
    await page.locator('#settings-dialog .am-settings-nav [data-tab=notifications]').click();
    const notices=page.getByRole('switch',{name:'Уведомления о задачах'});
    assert.equal(await notices.getAttribute('aria-checked'),'true');
    await notices.click();
    assert.equal(await cards.count(),0);
    const toggle = page.getByRole('switch',{name:'Звуки задач'});
    assert.equal(await toggle.getAttribute('aria-checked'),'true');
    await toggle.click();
    await page.evaluate(() => window.messengerFlushPreferences());
    assert.equal(preferences['kotel-task-sounds'],'off');
    assert.equal(preferences['kotel-task-notices'],'off');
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
    assert.equal(await cards.count(),0);
    await notices.click();
    await toggle.click();
    history.push({...report,seq:11});
    await poll();
    await cards.first().waitFor();
    assert.equal(await cards.count(),1);
    assert.deepEqual(await played(),['success','error','question','question'],'card without a sound');
    await poll();
    assert.equal(await cards.count(),1);
    history.push({...report,seq:12,title:'Новая попытка',active_duration_ms:12000});
    await poll();
    await cards.getByText('Завершено за 12 с').waitFor();
    assert.equal(await cards.count(),1,'one card per task');
    history.push({...report,seq:13,task_id:'game-1',state:'running'});
    await poll();
    assert.equal(await cards.count(),1,'no stale completion for a resumed task');
    await page.locator('[data-key="task-event-game-3-12"] .am-close-x').click();
    assert.equal(await cards.count(),0);
    assert.ok(await notices.isVisible(),'dismissal must not open the task');
    await toggle.click();
    const mode=page.locator('#notice-dismissal');
    await mode.selectOption('off',{force:true});
    assert.ok(await notices.isDisabled());
    assert.equal(await toggle.getAttribute('aria-checked'),'true');
    await mode.selectOption('automatic',{force:true});
    assert.equal(await notices.getAttribute('aria-checked'),'true');
    if(native==='mac'&&process.env.NOTICE_CAPTURE){
      await notices.locator('xpath=../..').screenshot({path:process.env.NOTICE_CAPTURE.replace('.png','-settings.png')});
    }
    if(native==='mac'){
      const expiry=page.locator('#toasts [data-toast="notice"] .am-notice-expiry');
      await page.mouse.move(1,1);
      await page.clock.install();
      await page.clock.pauseAt(new Date(Date.now()+5000));
      await page.evaluate(()=>window.__kotelLocalAPI.showNotice('Проверка таймера'));
      assert.equal(await expiry.textContent(),'');
      assert.deepEqual(await expiry.evaluate(edge=>[getComputedStyle(edge,'::after').height,
        getComputedStyle(edge,'::after').borderRadius,getComputedStyle(edge).overflow]),['2px','0px','hidden']);
      await page.clock.runFor(2000);
      const toast=page.locator('#toasts [data-toast="notice"]');
      await toast.locator('.am-close-x').hover();
      const elapsed=()=>expiry.evaluate(edge=>edge.getAnimations()[0].currentTime);
      assert.equal(await elapsed(),2000);
      await page.clock.runFor(9000);
      assert.equal(await elapsed(),2000,'hover pauses the edge and dismissal together');
      if(process.env.NOTICE_CAPTURE)await toast.screenshot({path:process.env.NOTICE_CAPTURE.replace('.png','-edge.png')});
      const leftToast=toast.evaluate(card=>new Promise(resolve=>{
        card.addEventListener('pointerleave',()=>resolve(true),{once:true});
      }));
      await Promise.all([leftToast,page.mouse.move(1,1)]);
      await page.clock.runFor(6100);
      assert.equal(await expiry.count(),0);
      await mode.selectOption('manual',{force:true});
      await page.evaluate(()=>window.__kotelLocalAPI.showNotice('Вручную'));
      await page.clock.runFor(10000);
      assert.equal(await expiry.count(),0);
      assert.equal(await page.locator('#toasts [data-toast="notice"]').count(),1);
    }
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
