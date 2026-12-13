// Exercise the pre-quit handshake with deliberately delayed local writes.
const assert=require('node:assert/strict');
const fs=require('node:fs/promises');
const path=require('node:path');
const {projects,reply}=require('./check-window-project-split.cjs');
const playwright=require(process.env.PLAYWRIGHT_MODULE||'playwright');
const engine=process.env.BROWSER_ENGINE||'chromium';
const assets=path.resolve(__dirname,'../internal/localui/assets');
function gate(){
  let open;
  const waiting=new Promise(resolve=>{open=resolve;});
  return {waiting,open};
}

(async()=>{
  const browser=await playwright[engine].launch();
  const profile=gate(),sleep=gate(),rules=gate();
  let failRead=false,sleepReads=0,otherMode="off";
  const saved={},modes=[],edits=[],errors=[],updates=[];
  try{
    const page=await browser.newPage({colorScheme:'light'});
    page.setDefaultTimeout(6000);
    await page.addInitScript(()=>{
      const every=window.setInterval;
      window.setInterval=(fn,ms,...args)=>{
        if(fn.name==='pollSleepSetting'){window.sleepTick=fn;return 0;}
        return every(fn,ms,...args);
      };
    });
    page.on('pageerror',e=>errors.push(e.message));
    await page.route('**/*',async route=>{
      const req=route.request(),url=new URL(req.url());
      if(url.hostname!=='127.0.0.1')return route.abort();
      const p=url.pathname;
      if(p==='/api/window-preferences'){
        if(req.method()==='GET')return failRead?route.fulfill({status:503}):route.fulfill({json:saved});
        const changes=req.postDataJSON();
        if(changes['messenger-theme']==='dark')await profile.waiting;
        Object.assign(saved,changes);
        return route.fulfill({json:{ok:true}});
      }
      if(p==='/api/self-update'){
        if(req.method()==='POST')updates.push(req.postDataJSON());
        return route.fulfill({json:{state:updates.length?'downloading':'available',version:'1.0.2'}});
      }
      if(p==='/api/sleep-mode'){
        if(req.method()==='POST'){
          const {mode}=req.postDataJSON();
          modes.push(mode);
          await sleep.waiting;
          return route.fulfill({json:{mode}});
        }
        sleepReads++;
        return route.fulfill({json:{mode:modes.at(-1)||otherMode}});
      }
      if(p==='/api/project-rules'){
        edits.push(req.postDataJSON());
        await rules.waiting;
        return route.fulfill({json:{ok:true}});
      }
      if(p==='/api/server'){
        const server=reply(url,'game',projects);
        if(url.port==='17838')server.peers=[];
        if(url.port==='17839')server.peers[0].name='Другой Mac';
        return route.fulfill({json:server});
      }
      if(p.startsWith('/api/'))return route.fulfill({json:reply(url,'game',projects)});
      if(p==='/'){
        const body=(await fs.readFile(path.join(assets,'index.html'),'utf8'))
          .replace('<html ','<html data-profile-settings="true" ')
          .replace('id="am-concept"','id="am-concept" class="am-task-sidebar-preview"');
        return route.fulfill({contentType:'text/html; charset=utf-8',body});
      }
      if(!/^\/(fonts\/)?[a-zA-Z0-9_.-]+$/.test(p))return route.abort();
      return route.fulfill({path:path.join(assets,p.slice(1))});
    });
    await page.goto('http://127.0.0.1:17836/#fixture');
    await page.locator('#boot-cover').waitFor({state:'hidden'});
    await page.waitForFunction(()=>!document.querySelector('#sleep-setting').parentElement.hidden);
    await page.evaluate(()=>window.sleepTick());
    await page.click('#limits-open');
    await page.locator('#limits-computer option[value=pc1]').waitFor({state:'attached'});
    assert.equal(await page.inputValue('#limits-computer'),'local');
    await page.selectOption('#limits-computer','pc1',{force:true});
    await page.evaluate(()=>window.messengerFlushPreferences());
    assert.equal(saved['kotel-limits-computer'],'pc1');
    await page.keyboard.press('Escape');
    assert.equal(sleepReads,1,'the closed dialog needs no periodic reads');
    otherMode='always';
    await page.click('#settings-open');
    await page.waitForFunction(()=>document.getElementById('sleep-setting').value==='always');
    assert.equal(sleepReads,2,'opening General picks up a change made elsewhere');
    otherMode='off';
    await page.evaluate(()=>Promise.all([window.sleepTick(),window.sleepTick()]));
    assert.equal(sleepReads,3,'the picker shares a pending read');
    assert.equal(await page.inputValue('#sleep-setting'),'off');
    const dark=page.waitForRequest(r=>r.url().endsWith('/api/window-preferences')&&r.method()==='POST'&&r.postDataJSON()['messenger-theme']==='dark');
    await page.selectOption('#theme-select','dark',{force:true});
    await dark;
    await page.selectOption('#chat-font-select','source-sans',{force:true});
    await page.selectOption('#notice-dismissal','automatic',{force:true});
    await page.selectOption('#sleep-setting','working',{force:true});
    await page.selectOption('#sleep-setting','always',{force:true});
    await page.click('.am-settings-nav [data-tab=project]');
    await page.evaluate(()=>window.sleepTick());
    assert.equal(sleepReads,3);
    const field=page.locator('#project-page-rules');
    await field.fill('Keep this change');
    await page.evaluate(()=>{
      // Two requests while settings are pending must launch one update.
      const button=document.getElementById('app-update-button');
      button.click();button.click();
      window.closeReady=false;
      window.messengerFlushPreferences().then(()=>{window.closeReady=true;});
    });
    const pending=()=>page.evaluate(()=>!window.closeReady);
    assert(await pending(),'a pending profile write must hold the window');
    const second=page.waitForResponse(r=>r.url().endsWith('/api/window-preferences')&&r.request().method()==='POST'&&r.request().postDataJSON()?.['messenger-notice-dismissal']==='automatic');
    profile.open();
    await second;
    assert(await pending(),'the project and sleep writes are still pending');
    const last=page.waitForResponse(r=>r.url().endsWith('/api/sleep-mode')&&r.request().method()==='POST'&&r.request().postDataJSON()?.mode==='always');
    sleep.open();
    await last;
    assert(await pending(),'project rules must be acknowledged before close');
    assert.deepEqual(updates,[]);
    const started=page.waitForResponse(r=>r.url().endsWith('/api/self-update')&&r.request().method()==='POST');
    rules.open();
    await started;
    assert.deepEqual(updates,[{action:'update'}]);
    await page.waitForFunction(()=>window.closeReady);
    assert.deepEqual(modes,['working','always']);
    assert.deepEqual(edits,[{name:'game',rules:'Keep this change'}]);
    assert.equal(saved['messenger-theme'],'dark');
    assert.equal(saved['messenger-chat-font'],'source-sans');
    assert.equal(saved['messenger-notice-dismissal'],'automatic');
    // An unavailable profile is different from a new empty one. A stale
    // browser choice must not be imported over an unread server field.
    failRead=true;
    saved['messenger-theme']='light';
    saved['voice-language']='en';
    await page.addInitScript(()=>localStorage.setItem('voice-language','ru'));
    await page.goto('http://127.0.0.1:17837/#fixture');
    await page.locator('#boot-cover').waitFor({state:'hidden'});
    await page.click('#settings-open');
    await page.selectOption('#theme-select','dark',{force:true});
    await page.evaluate(()=>window.messengerFlushPreferences());
    assert.equal(saved['messenger-theme'],'dark','lost explicit edit after failed profile read');
    assert.equal(saved['voice-language'],'en','imported stale data over unread profile');
    failRead=false;
    await page.goto('http://127.0.0.1:17838/#fixture');
    await page.locator('#boot-cover').waitFor({state:'hidden'});
    assert.equal(await page.locator('#theme-select').inputValue(),'dark');
    assert.equal(await page.locator('#chat-font-select').inputValue(),'source-sans');
    await page.click('#limits-open');
    assert.equal(await page.inputValue('#limits-computer'),'pc1','an offline peer must remain selected');
    await page.goto('http://127.0.0.1:17839/#fixture');
    await page.locator('#boot-cover').waitFor({state:'hidden'});
    await page.click('#limits-open');
    await page.waitForFunction(()=>document.querySelector('#limits-computer option:checked')?.textContent==='Другой Mac');
    assert.equal(await page.inputValue('#limits-computer'),'pc1');
    assert.deepEqual(errors,[]);
    console.log(engine+': pending profile, sleep and project writes drained before update and quit');
  }finally{
    profile.open();sleep.open();rules.open();
    await browser.close();
  }
})().catch(e=>{console.error(e);process.exitCode=1;});
