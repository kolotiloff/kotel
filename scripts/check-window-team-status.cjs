// An ordinary member poll can be in flight just as Team becomes visible.
const assert=require('node:assert/strict');
const path=require('node:path');
const fs=require('node:fs/promises');
const playwright=require(process.env.PLAYWRIGHT_MODULE||'playwright');
const engine=process.env.BROWSER_ENGINE||'chromium';
const assets=path.resolve(__dirname,'../internal/localui/assets');
(async()=>{
  const browser=await playwright[engine].launch();
  try{
    const page=await browser.newPage({locale:'ru',viewport:{width:1100,height:760}});
    page.setDefaultTimeout(4500);
    const errors=[];
    page.on('pageerror',error=>errors.push(error.message));
    let pending,teamReads=0,broker='first',interrupted=false;
    const status={network:'Fixture',name:'Studio',gateway:'Gateway',membership:'m',grant:{policy:'ask',revision:'r'}};
    await page.route('**/*',async route=>{
      const {pathname:p,searchParams:query}=new URL(route.request().url());
      if(p==='/'){
        const html=await fs.readFile(path.join(assets,'index.html'),'utf8');
        return route.fulfill({contentType:'text/html; charset=utf-8',body:html.replace('id="am-concept"','id="am-concept" class="am-task-sidebar-preview"')});
      }
      if(p==='/api/server'){
        const json={host:{addresses:[],devices:[]},peers:[],network_error:'Сообщения сети не получены: connection reset by peer',member:{connected:true,reachable:true,error:'Сервер доступен, обновление списка компьютеров не подтверждено',broker_id:broker,device_id:'paired'}};
        if(query.has('team')){
          teamReads++;
          json.paired_team=broker==='first'?(interrupted?{problem:'EOF',interrupted:true}:status):{};
        }
        if(pending)await pending;
        return route.fulfill({json});
      }
      if(p.startsWith('/api/')){
        const json={'/api/window':{computer_name:'Laptop',project:'',projects:[],agents:[],tasks:[],shared:[],tasks_enabled:true},
          '/api/agent-setup-status':[],'/api/discovery':{agents:[]},'/api/task-metadata-notices':{ok:true,result:[]}}[p]||{ok:true};
        return route.fulfill({json});
      }
      if(!/^\/(fonts\/)?[a-zA-Z0-9_.-]+$/.test(p))return route.abort();
      return route.fulfill({path:path.join(assets,p)});
    });
    // Count actual fetches, including requests coalesced around opening Settings.
    await page.addInitScript(()=>{
      const fetch=window.fetch;
      window.plainPolls=0;
      window.fetch=(input,...args)=>{
        if(input==='/api/server')window.plainPolls++;
        return fetch(input,...args);
      };
    });
    await page.goto('http://127.0.0.1:18744/#fixture');
    await page.locator('#boot-cover').waitFor({state:'hidden'});
    await page.click('#settings-open');
    await page.click('.am-settings-nav [data-tab=server]');
    await page.locator('#member-joined').waitFor();
    assert.equal(await page.getByRole('textbox',{name:'Название компьютера',exact:true}).inputValue(),'Laptop');
    assert.equal(await page.locator('#team-local').getByRole('button',{name:'Хранилище'}).count(),0);
    const poll=async()=>{
      const request=page.waitForRequest(req=>req.url().endsWith('/api/server'));
      // The startup poll may still be sending its response. Wait until a
      // visibility event starts a distinct read before opening the team tab.
      await page.waitForFunction(()=>{
        const before=window.plainPolls;
        document.dispatchEvent(new Event('visibilitychange'));
        return window.plainPolls>before;
      });
      await request;
    };
    let release;
    pending=new Promise(resolve=>{release=resolve;});
    await poll();
    await page.click('#team-tab-shared');
    assert.equal(await page.isVisible('#team-join-form'),false);
    pending=null;
    release();
    await page.locator('#team-link-status').getByText('Подключено',{exact:true}).waitFor({timeout:2000});
    assert.equal(teamReads,1);
    await page.locator('#team-roster-empty').getByText(/Обновите Котёл/).waitFor();
    status.roster={reachable:true,peers:[{network:'Design',name:'Studio Mac',version:'1.0.62',seen:Date.now()/1000}]};
    assert.equal(await page.getByRole('textbox',{name:'Название сети',exact:true}).inputValue(),'Fixture');
    await page.click('#team-tab-local');
    await poll();
    await page.waitForFunction(()=>document.querySelector('[data-team-open=leave]').disabled);
    assert.equal(await page.textContent('#team-link-status'),'Подключено');
    pending=new Promise(resolve=>{release=resolve;});
    await page.click('#team-tab-shared');
    await page.locator('#team-joined').waitFor();
    assert.equal(await page.textContent('[data-team-connected-name]'),'Studio');
    assert.equal(await page.isDisabled('#team-policy'),true);
    assert(await page.locator('label[for=team-policy]').isHidden());
    assert.equal(await page.isDisabled('[data-team-open=leave]'),true);
    pending=null;
    release();
    await page.locator('#team-link-status').getByText('Подключено',{exact:true}).waitFor();
    await page.locator('#team-roster').getByText('Studio Mac').waitFor();
    assert.equal(await page.locator('#team-roster tbody th').innerText(),'Design');
    assert.match(await page.locator('#team-roster tbody').innerText(),/В сети/);
    await page.evaluate(()=>{window.originalRoster=document.querySelector('#team-roster tbody');});
    interrupted=true;
    await page.evaluate(()=>document.dispatchEvent(new Event('visibilitychange')));
    await page.waitForFunction(()=>document.querySelector('[data-team-open=leave]').disabled);
    assert.equal(await page.textContent('#team-link-status'),'Подключено');
    assert(await page.locator('#team-roster').getByText('Studio Mac').isVisible());
    for(const id of ['member-status','accept-status','team-paired-status'])assert.equal((await page.textContent('#'+id)).trim(),'');
    assert.equal(await page.isVisible('#team-join-form'),false);
    assert(await page.isDisabled('[data-team-open=leave]'));
    assert.equal(await page.locator('#team-share').textContent(),'');
    assert(await page.evaluate(()=>window.originalRoster===document.querySelector('#team-roster tbody')),'a lost read must not redraw the roster');
    interrupted=false;
    await page.evaluate(()=>document.dispatchEvent(new Event('visibilitychange')));
    await page.locator('#team-link-status').getByText('Подключено',{exact:true}).waitFor();
    for(let i=0;i<5;i++){
      await page.click('#team-tab-local');
      await page.click('#team-tab-shared');
      assert.equal(await page.textContent('#team-link-status'),'Подключено');
      assert(await page.evaluate(()=>window.originalRoster===document.querySelector('#team-roster tbody')));
      assert.equal(await page.locator('#notices').getByText(/связи с сервером|восстановлена/i).count(),0);
    }
    await page.click('#team-tab-local');
    broker='second';
    await poll();
    await page.waitForFunction(()=>!document.querySelector('[data-team-connected-name]').textContent);
    await page.click('#team-tab-shared');
    await page.locator('#team-join-form').waitFor();
    assert.equal(await page.isVisible('#team-joined'),false);
    assert.equal(await page.locator('#team-roster tbody').count(),0);
    assert.deepEqual(errors,[]);
    console.log(engine+': team status follows the in-flight poll and clears data on network change');
  }finally{await browser.close();}
})().catch(error=>{console.error(error);process.exitCode=1;});
