// Exercise the actual embedded scripts and stylesheet against synthetic trials.
// A second port emulates the next desktop start with empty browser storage.
const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const path = require('node:path');
const playwright = require(process.env.PLAYWRIGHT_MODULE || 'playwright');
const assets = path.resolve(__dirname, '../internal/localui/assets');
const engine = process.env.BROWSER_ENGINE || 'chromium';
const participants = [{id:'a',label:'Codex gpt-6-luna[effort=high]',model:'gpt-6-luna[effort=high]',available:true},{id:'b',label:'Cloud High',available:false,unavailable_reason:'Нет CLI'}];
const run = {id:'mixed',status:'partial',participants,benchmarks:['first','second'],scores:{first:{a:100},second:{a:0}},
  errors:{first:{b:'Нет CLI'},second:{b:'Нет CLI'}},created_at:'2026-12-12T09:00:00Z'};
const preferences = {};
const errors = [];

(async()=>{
  const browser=await playwright[engine].launch({headless:true});
  try {
    const context=await browser.newContext({colorScheme:'light', viewport:{width:1080,height:820}});
    const newWindow=async()=>{
      const page=await context.newPage();
      page.setDefaultTimeout(6000);
      page.on('pageerror',e=>errors.push(e.message));
      return page;
    };
    let page=await newWindow();
    await context.addInitScript(()=>{
      window.messengerInitialTheme='light';
      window.messengerPreferences={'kotel-pane-layout':'grid','kotel-conversation-audio':'{damaged'};
      window.webkit={messageHandlers:{appearance:{postMessage:t=>window.appliedTheme=t}}};
    });
    let downloading=false,active=null,started=0,cancelled=0,historyReads=0;
    const completed={...run,id:'old',status:'completed',participants:participants.slice(0,1),errors:{}};
    const runs=[run,completed,{...completed,id:'modern',grader_version:2}];
    await context.route('**/*',async route=>{
      const req=route.request(),p=new URL(req.url()).pathname;
      if(p==='/api/window-preferences'){
        assert.equal(req.headers().authorization,'Bearer fixture');
        if(req.method()==='POST'){
          Object.assign(preferences,req.postDataJSON());
          return route.fulfill({json:{ok:true}});
        }
        return route.fulfill({json:preferences});
      }
      if(p==='/api/benchmarks/start'){
        const payload=req.postDataJSON();
        assert.deepEqual(payload.participant_ids,['a']);
        assert.deepEqual(payload.benchmark_ids,run.benchmarks);
        const id='live-'+(++started);
        const launched={...completed,grader_version:2,id,status:'running',scores:{},profile_name:payload.profile_name};
        runs.unshift(launched);
        active={run_id:id,profile_name:payload.profile_name,current_label:'Codex gpt-6-luna[effort=high]',current_model:'gpt-6-luna[effort=high]',current_suite:'Формат документа',done_trials:0,total_trials:2};
        return route.fulfill({json:{ok:true,result:{run:launched,active}}});
      }
      if(p==='/api/benchmarks/cancel'){
        cancelled++;
        active=null;
        runs[0].status='cancelled';
        return route.fulfill({json:{ok:true}});
      }
      if(p==='/api/benchmarks'){
        if(new URL(req.url()).searchParams.has('progress'))return route.fulfill({json:{ok:true,result:{active}}});
        historyReads++;
        return route.fulfill({json:{ok:true,result:{active,categories:[{id:'all'},{id:'kotel',label:'Kotel'}],
          catalog:run.benchmarks.map(id=>({id,name:id,category:'kotel'})),participants,runs}}});
      }
      if(p==='/api/local-agents')return route.fulfill({json:{ok:true,result:{
        engines:[{id:'llama',state:'not_installed',name:'Engine'}],endpoints:[],agents:[],
        harnesses:[{id:'kotel',name:'Kotel Harness',state:'builtin',version:'1.0.0'},
          {id:'opencode',name:'OpenCode',state:downloading?'downloading':'not_installed',download_id:'fixture',downloaded_bytes:51200,total_bytes:102400}]
      }}});
      if(p.startsWith('/api/')){
        const json={
          '/api/window':{project:'',projects:[],agents:[{agent:'codex',cli:'/missing',cli_missing:true}],tasks:[],shared:[],tasks_enabled:true},
          '/api/server':{host:{addresses:[],devices:[]},member:{},peers:[]},
          '/api/agent-setup-status':[], '/api/discovery':{agents:[{provider:'codex',state:'not_found'}]},
          '/api/sleep-mode':{mode:'off'},'/api/task-metadata-notices':{ok:true,result:[]}
        }[p]||{ok:true};
        return route.fulfill({json});
      }
      if(p==='/'){
        const html=(await fs.readFile(path.join(assets,'index.html'),'utf8')).replace('<html ','<html data-profile-settings="true" ')
          .replace('id="am-concept"','id="am-concept" class="am-task-sidebar-preview"');
        return route.fulfill({contentType:'text/html; charset=utf-8',body:html});
      }
      if(!/^\/(fonts\/)?[a-zA-Z0-9_.-]+$/.test(p))return route.abort();
      return route.fulfill({path:path.join(assets,p)});
    });
    const open=async port=>{
      await page.goto('http://127.0.0.1:'+port+'/#fixture');
      await page.locator('#boot-cover').waitFor({state:'hidden'});
      await page.click('#settings-open');
    };
    const local=async()=>{
      await page.click('.am-settings-nav [data-tab=agents]');
      await page.locator('.am-agent-card[data-provider=codex]').getByText('Не установлен',{exact:true}).first().waitFor();
      await page.click('#agents-tab-local');
      await page.locator('#local-harness-list button').first().waitFor();
      const rows=await page.evaluate(()=>['local-engines-list','local-harness-list'].map(id=>{
        const list=document.getElementById(id),row=list.lastElementChild;
        const rect=row.getBoundingClientRect(),title=row.querySelector('.am-access-title').getBoundingClientRect();
        const button=row.querySelector('button')?.getBoundingClientRect();
        return {left:Math.round(title.x-rect.x),right:button?Math.round(rect.right-button.right):null,overflow:row.scrollWidth>row.clientWidth+1};
      }));
      assert.equal(rows[1].overflow,false);
      assert.equal(rows[1].left,rows[0].left);
      if(rows[0].right!==null)assert.equal(rows[1].right,rows[0].right);
      if(process.env.SCREENSHOT_DIR)await page.locator('#local-harness-roster').screenshot({path:path.join(process.env.SCREENSHOT_DIR,engine+'-harness-'+downloading+'.png')});
    };
    await open(42351);
    await page.selectOption('#theme-select','dark',{force:true});
    await page.selectOption('#notice-dismissal','automatic',{force:true});
    await local();
    assert.equal(preferences['messenger-theme'],'dark');
    assert.equal(preferences['kotel-pane-layout'],'grid');
    assert.equal(Object.hasOwn(preferences,'kotel-conversation-audio'),false);
    assert.equal(preferences['messenger-notice-dismissal'],'automatic');
    downloading=true;
    await page.setViewportSize({width:760,height:720});
    await open(42352);
    assert.equal(await page.locator('html').getAttribute('data-theme'),'dark');
    assert.equal(await page.evaluate(()=>window.appliedTheme),'dark');
    assert.equal(await page.inputValue('#notice-dismissal'),'automatic');
    await local();
    await page.locator('#local-harness-list button[aria-label*="Отменить"]').waitFor();
    await page.click('#settings-close');
    await page.click('#bench-open');
    await page.locator('.am-bench-missing').first().waitFor();
    assert.equal(await page.locator('.am-bench-missing').count(),2);
    assert.equal(await page.locator('.am-bench-status[data-kind=warning] .am-notice-icon').count(),1);
    assert.equal(await page.locator('.am-bench-summary-card').count(),0);
    assert.match(await page.innerText('#bench-legend'),/оценено 0 из 2, ошибок 2/);
    assert.equal(await page.locator('.am-bench-bar-fill').last().evaluate(n=>n.style.width),'0%');
    if(process.env.SCREENSHOT_DIR)await page.locator('#bench-dialog').screenshot({path:path.join(process.env.SCREENSHOT_DIR,engine+'-bench.png')});
    await page.click('[data-bench-mode=history]');
    assert.match(await page.innerText('#bench-panel-history'),/Неполные результаты/);
    await page.click('#bench-new-btn');
    assert.equal(await page.locator('#bench-create-participants input:disabled').count(),1);
    await page.click('#bench-create-start');
    await page.locator('#bench-live-banner').waitFor();
    await page.locator('#bench-panel-bars .am-bench-status .am-activity-mark').waitFor();
    await page.click('#bench-close');
    let progress=page.locator('#notice-cards .am-notice-working');
    await progress.getByText('Идёт бенчмарк').waitFor();
    assert.match(await progress.innerText(),/0 \/ 2/);
    assert.match(await progress.innerText(),/Codex Luna 6 High/);
    const mark=progress.locator('.am-activity-mark');
    await mark.waitFor();
    assert.equal(await progress.locator('.am-update-progress-glyph').count(),0);
    assert.equal(await mark.evaluate(n=>getComputedStyle(n).animationName),'am-spin');
    await page.emulateMedia({reducedMotion:'reduce'});
    await page.waitForFunction(()=>getComputedStyle(document.querySelector('#notice-cards .am-activity-mark')).animationName==='none');
    await page.emulateMedia({reducedMotion:'no-preference'});
    await page.click('#settings-open');
    await page.click('#settings-close');
    const reads=historyReads;
    active.done_trials=1;
    await progress.getByText(/1 \/ 2/).waitFor();
    assert.equal(historyReads,reads);
    for(const selector of ['#bench-dialog','#local-harness-list','#notice-cards']){
      assert.doesNotMatch(await page.locator(selector).textContent(),/[·•]/);
    }
    assert.equal(cancelled,0);
    assert.equal(started,1);
    if(process.env.SCREENSHOT_DIR)await page.screenshot({path:path.join(process.env.SCREENSHOT_DIR,engine+'-progress.png')});
    await progress.getByText('Открыть').click();
    assert.equal(await progress.count(),0);
    await page.locator('#bench-live-progress').getByText('1 / 2').waitFor();
    await page.keyboard.press('Escape');
    await progress.waitFor();
    // Replace the entire WebView. An in-flight measurement belongs to the
    // supervisor, including when the old page and its timers no longer exist.
    await page.close();
    page=await newWindow();
    await page.setViewportSize({width:760,height:720});
    await page.goto('http://127.0.0.1:42352/#fixture');
    await page.locator('#boot-cover').waitFor({state:'hidden'});
    progress=page.locator('#notice-cards .am-notice-working');
    await progress.getByText('Идёт бенчмарк').waitFor();
    runs[0].status='partial';
    active=null;
    await page.locator('#notice-cards .am-notice-warning').getByText('Бенчмарк завершён частично').waitFor();
    assert.equal(await progress.count(),0);
    await page.click('#notice-cards .am-notice-action');
    await page.locator('#bench-rerun-btn').click();
    await page.locator('#bench-live-banner').waitFor();
    await page.click('#bench-close');
    await progress.waitFor();
    await progress.locator('.am-close-x').click();
    assert.equal(cancelled,0);
    active=null;
    Object.assign(runs[0],{status:'completed',scores:run.scores});
    const done=page.locator('#notice-cards .am-notice-good');
    await done.getByText('Бенчмарк завершён').waitFor();
    await done.getByText('Открыть').click();
    await page.waitForFunction(()=>document.querySelector('#bench-compare-select').options.length===2);
    assert.deepEqual(await page.locator('#bench-compare-select option').evaluateAll(opts=>opts.map(o=>o.value)),['','modern']);
    await page.click('#bench-rerun-btn');
    await page.click('#bench-cancel-btn');
    await page.click('#bench-close');
    await page.locator('#notice-cards').getByText('Бенчмарк остановлен').waitFor();
    assert.equal(cancelled,1);
    assert.equal(started,3);
    await page.evaluate(()=>{window.__kotelLocalAPI.showError(Error('Ошибка'));window.__kotelLocalAPI.showNotice('Готово','good');});
    assert.equal(await page.locator('#toasts .am-notice-icon').count(),2);
    await page.mouse.move(1,1);
    await page.locator('#toasts').waitFor({state:'hidden',timeout:11000});
    assert.deepEqual(errors,[]);
    console.log(engine+': benchmark, harness, profile restart and notice checks passed');
  } catch(e) {console.error(errors); throw e;}
  finally {await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
