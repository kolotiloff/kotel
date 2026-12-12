// Exercise the actual embedded scripts and stylesheet against synthetic trials.
// A second port emulates the next desktop start with empty browser storage.
const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const path = require('node:path');
const playwright = require(process.env.PLAYWRIGHT_MODULE || 'playwright');
const assets = path.resolve(__dirname, '../internal/localui/assets');
const engine = process.env.BROWSER_ENGINE || 'chromium';
const participants = [{id:'a',label:'Local High',available:true,local:true},{id:'b',label:'Cloud High',available:false,unavailable_reason:'Нет CLI'}];
const run = {id:'mixed',status:'partial',participants,benchmarks:['first','second'],scores:{first:{a:100},second:{a:0}},
  errors:{first:{b:'Нет CLI'},second:{b:'Нет CLI'}},created_at:'2026-12-12T09:00:00Z'};
const preferences = {};
const errors = [];

(async()=>{
  const browser=await playwright[engine].launch({headless:true});
  try {
    const context=await browser.newContext({colorScheme:'light', viewport:{width:1080,height:820}});
    const page=await context.newPage();
    page.setDefaultTimeout(6000);
    page.on('pageerror',e=>errors.push(e.message));
    await page.addInitScript(()=>{
      window.messengerInitialTheme='light';
      window.webkit={messageHandlers:{appearance:{postMessage:t=>window.appliedTheme=t}}};
    });
    let downloading=false;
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
      if(p==='/api/benchmarks')return route.fulfill({json:{ok:true,result:{categories:[{id:'all'}],catalog:run.benchmarks.map(id=>({id,name:id})),participants,runs:[run]}}});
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
    assert.match(await page.innerText('#bench-legend'),/оценено 0 из 2 · ошибок 2/);
    assert.equal(await page.locator('.am-bench-bar-fill').last().evaluate(n=>n.style.width),'0%');
    if(process.env.SCREENSHOT_DIR)await page.locator('#bench-dialog').screenshot({path:path.join(process.env.SCREENSHOT_DIR,engine+'-bench.png')});
    await page.click('[data-bench-mode=history]');
    assert.match(await page.innerText('#bench-panel-history'),/Неполные результаты/);
    await page.click('#bench-new-btn');
    assert.equal(await page.locator('#bench-create-participants input:disabled').count(),1);
    await page.click('#bench-create-close');
    await page.click('#bench-close');
    await page.evaluate(()=>{window.__kotelLocalAPI.showError(Error('Ошибка'));window.__kotelLocalAPI.showNotice('Готово','good');});
    assert.equal(await page.locator('#toasts .am-notice-icon').count(),2);
    await page.mouse.move(1,1);
    await page.locator('#toasts').waitFor({state:'hidden',timeout:11000});
    assert.deepEqual(errors,[]);
    console.log(engine+': benchmark, harness, profile restart and notice checks passed');
  } catch(e) {console.error(errors); throw e;}
  finally {await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
