// Exercise the actual embedded scripts and stylesheet against synthetic trials.
// A second port emulates the next desktop start with empty browser storage.
const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const path = require('node:path');
const playwright = require(process.env.PLAYWRIGHT_MODULE || 'playwright');
const assets = path.resolve(__dirname, '../internal/localui/assets');
const engine = process.env.BROWSER_ENGINE || 'chromium';
const participants = [{id:'a',label:'Codex gpt-6-luna[effort=high]',model:'gpt-6-luna[effort=high]',available:true},{id:'b',label:'Cloud High',available:false,unavailable_reason:'Нет CLI'}];
const run = {id:'mixed',grader_version:1,status:'partial',participants,benchmarks:['first','second'],scores:{first:{a:100},second:{a:0}},
  errors:{first:{b:'context deadline exceeded'},second:{b:'unknown error /private/diagnostics'}},created_at:'2026-12-12T09:00:00Z'};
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
    const sharedReads=[];
    let createFixture;
    let wrongModel=false,modelCommands=0;
    const network_models=[{id:'e',name:'Server',shared:true,engine:'llama.cpp',memory_mode:'ram',context_window:65536,active_tasks:2,mode:'managed',state:'loaded',online:true,computer:'pc',computer_name:'Peer'},
      {id:'private',name:'Other',shared:true,share_scope:'team',computer:'pc',computer_name:'Peer'}];
    const saved_bindings=[{id:'net:pc:e',name:'Server (Peer)',reasoning_levels:'low,deep_2'}];
    let savedAgent={id:'a-local',name:'Ревью',endpoint_id:'m',effort:'custom'};
    let probeResult={ok:true,tool_calling_ok:true,ttft_ms:5472,tokens_per_sec:67.4};
    let savedModel={id:'m',name:'Fixture',mode:'managed',engine:'llama.cpp',base_url:'http://127.0.0.1:45200',
      model_path:'/fixture/model.gguf',share_scope:'my_network',memory_mode:'vram+kv-ram',context_window:0,effective_context_window:32768,runtime_state:'loaded',auto_load_blocked:true,
      effort_presets:[{id:'custom',name:'Review',max_steps:37,step_timeout_s:77,require_diff_review:true}]};
    let releaseReport,networkFailure=false;
    const reportReady=new Promise(resolve=>{releaseReport=resolve;});
    let removals=0,downloading=false,active=null,started=0,cancelled=0,historyReads=0;
    let progressReads=0,rosterReads=0,downloadCancels=0;
    let cancelPack;
    const packCancelled=new Promise(resolve=>{cancelPack=resolve;});
    const completed={...run,id:'old',status:'completed',participants:participants.slice(0,1),errors:{}};
    const early={...completed,id:'legacy',kotel_version:'1.0.38',grader_version:undefined,finished_at:run.created_at,
      participants,scores:{first:{a:100,b:0},second:{a:0,b:0}}};
    const runs=[run,completed,{...completed,id:'modern',grader_version:2},early];
    const legacyReads=[];
    let allowSummary;
    const summaryReady=new Promise(resolve=>{allowSummary=resolve;});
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
      if(p==='/api/benchmarks/datasets'){
        const query=new URL(req.url()).searchParams;
        if(query.has('progress'))return route.fulfill({json:{key:'gpqa',bytes:686746}});
        if(query.get('op')==='download'){
          await packCancelled;
          return route.fulfill({json:{ok:false,error:'Загрузка отменена'}});
        }
        if(query.get('op')==='cancel'){
          cancelPack();
          return route.fulfill({json:{ok:true}});
        }
        return route.fulfill({json:{included:[{name:'BFCL v4 (Python)',count:1000,version:'6ea57973c7a6097f'}],packs:[
          {key:'hle',name:'Humanity’s Last Exam',count:2500,version:'5a81a4c7',installed:true,filename:'test.parquet',source:'https://huggingface.co/datasets/cais/hle'},
          {key:'gpqa',name:'GPQA Diamond',count:198,version:'12345678',installed:false,filename:'gpqa_diamond.csv',size:1373492,source:'https://huggingface.co/datasets/Idavidrein/gpqa'}
        ]}});
      }
      if(p==='/api/benchmarks/judge'){
        assert.equal(req.method(),'POST');
        createFixture.judge_id=req.postDataJSON().id;
        return route.fulfill({json:{ok:true}});
      }
      if(p==='/api/benchmarks/run-report'){
        const query=new URL(req.url()).searchParams;
        if (query.has('offset')) {
          const offset = Number(query.get('offset'));
          const trial = {benchmark_id:'crux',case_id:'case_'+offset,participant_id:'a',participant_label:'Sample',status:'passed',
            score:100,steps:3,input_tokens:100,output_tokens:10,duration_ms:2000,elapsed_ms:offset ? undefined : 3250,question:'f(5)\n'+'x'.repeat(500),response:'return '+ 'y'.repeat(500)};
          if (offset) Object.assign(trial, {status:'failed',score:0,response:'',verifier_note:'chat reply without result file'});
          const trials = [trial];
          if (offset) {
            const timedOut = {...trial,benchmark_id:'bfcl',steps:2,duration_ms:240001,error_text:'benchmark trial time limit (240 s)'};
            trials.push({...timedOut,case_id:'late_file',verifier_note:'timeout with result file'},
              {...timedOut,case_id:'live_stream',verifier_note:'timeout during model stream without result file'},
              {...timedOut,case_id:'no_file',verifier_note:'timeout without result file'},
              {...trial,case_id:'stopped',status:'cancelled',steps:0,input_tokens:0,output_tokens:0,verifier_note:''},
              {...trial,benchmark_id:'bfcl',case_id:'extra',verifier_note:'2/1 calls'},
              {...trial,benchmark_id:'bfcl',case_id:'syntax',verifier_note:'malformed result json'},
              {...trial,case_id:'lost_stream',status:'error',error_text:'connection lost',steps:0,input_tokens:0,output_tokens:0},
              {...trial,case_id:'partial_stream',status:'error',error_text:'connection lost'},
              {...trial,benchmark_id:'bfcl',case_id:'bad_offset',verifier_note:'malformed result json at byte 14'},
              {...trial,benchmark_id:'bfcl',case_id:'result_eof',verifier_note:'incomplete result json'},
              {...trial,benchmark_id:'bfcl',case_id:'two_values',verifier_note:'trailing result data'},
              {...trial,benchmark_id:'bfcl',case_id:'wrapper',verifier_note:'invalid answer wrapper'},
              {...trial,benchmark_id:'bfcl',case_id:'structure',verifier_note:'invalid call list'},
              {...trial,benchmark_id:'bfcl',case_id:'wrong_args',verifier_note:'1/3 checks arguments'},
              {...trial,benchmark_id:'bfcl',case_id:'wrong_names',verifier_note:'1/2 checks functions'},
              {...trial,benchmark_id:'bfcl',case_id:'legacy',verifier_note:'invalid answer'});
          }
          return route.fulfill({json:{ok:true,result:{id:'public',trials,next_offset:offset ? 0 : 50}}});
        }
        legacyReads.push(query.get('id'));
        assert.equal(query.get('summary'),'1');
        await summaryReady;
        const archived={...run,id:'legacy',finished_at:run.created_at,
          participants:[participants[0],{...participants[1],provider:'codex'}],
          errors:{first:{b:'stopped after 3 identical tool errors (edit_file)'},second:{b:'CLI не найден в PATH фонового клиента'}}};
        return route.fulfill({json:{ok:true,result:archived}});
      }
      if(p==='/api/benchmarks/start'){
        const payload=req.postDataJSON();
        if(createFixture)return route.fulfill({json:{ok:true,result:{}}});
        assert.deepEqual(payload.participant_ids,['a']);
        assert.deepEqual(payload.benchmark_ids,run.benchmarks);
        const id='live-'+(++started);
        const launched={...completed,grader_version:2,id,status:'running',scores:{},profile_name:payload.profile_name};
        runs.unshift(launched);
        active={run_id:id,started_at:new Date(Date.now()-65000).toISOString(),profile_name:payload.profile_name,current_label:'Codex gpt-6-luna[effort=high]',current_model:'gpt-6-luna[effort=high]',current_suite:'Формат документа',done_trials:0,total_trials:2};
        return route.fulfill({json:{ok:true,result:{run:launched,active}}});
      }
      if(p==='/api/benchmarks/cancel'){
        cancelled++;
        active=null;
        runs[0].status='cancelled';
        return route.fulfill({json:{ok:true}});
      }
      if(p==='/api/benchmarks'){
        if(new URL(req.url()).searchParams.has('licenses'))return route.fulfill({json:{ok:true,result:'CRUXEval-O license'}});
        if(new URL(req.url()).searchParams.has('progress'))return route.fulfill({json:{ok:true,result:{active}}});
        const query=new URL(req.url()).searchParams;
        if(query.has('peer')){
          assert.equal(query.get('peer'),'peer-2');
          sharedReads.push(query.get('before'));
          await reportReady;
          if(networkFailure)return route.fulfill({status:503});
          const next=query.has('before');
          const sample={...run,profile_name:next?'Второй замер':'Первый замер',id:next?'r2':'r1',
            elapsed_ms:80100,suite_timings:{first:{trials:2,elapsed_ms:38000,estimated:true},second:{trials:2,elapsed_ms:40000}},
            perf:{a:{gen_tok_s:42,prompt_tok_s:75375}},
            errors:{first:{b:'Ошибка выполнения'},second:{b:'Ошибка выполнения'}}};
          return route.fulfill({json:{ok:true,result:{runs:[sample],next:next?'':'r1'}}});
        }
        historyReads++;
        if(createFixture)return route.fulfill({json:{ok:true,result:createFixture}});
        return route.fulfill({json:{ok:true,result:{active,sources:[{peer:'peer-2',name:'Другой компьютер'}],categories:[{id:'all'},{id:'kotel',label:'Kotel'}],
          catalog:run.benchmarks.map(id=>({id,name:id,category:'kotel'})),participants,runs}}});
      }
      if(p==='/api/local-endpoint-probe')return route.fulfill({json:{ok:true,result:probeResult}});
      if(p==='/api/local-model-inspect')return route.fulfill({json:{ok:true,result:{context_length:131072}}});
      if(p==='/api/local-model-order'){
        const {computer,ids}=req.postDataJSON();
        assert.equal(computer,'pc');
        assert.deepEqual([...ids].sort(),['e','private']);
        network_models.splice(0,2,...ids.map(id=>network_models.find(item=>item.id===id)));
        return route.fulfill({json:{ok:true,result:{endpoints:[savedModel],network_models,saved_bindings}}});
      }
      if(p==='/api/local-endpoint-save'){
        const payload=req.postDataJSON();
        assert.equal(payload.context_window,0);
        assert.equal(payload.base_url,'');
        assert.equal(Object.hasOwn(payload,'effort_presets'),false);
        savedModel={...savedModel,...payload,reasoning_levels:payload.reasoning_levels.replace(/\s/g,'')};
        return route.fulfill({json:{ok:true,result:{endpoints:[savedModel],network_models}}});
      }
      if(p==='/api/local-model-remote-unload'||p==='/api/local-model-remote-load'){
        assert.deepEqual(req.postDataJSON(),{computer:'pc',model_id:'e',force:false});
        modelCommands++;
        const loaded=p.endsWith('-load');
        return route.fulfill({json:{ok:true,result:{ok:true,computer:'pc',endpoint_id:wrongModel?'other':'e',
          loaded,unloaded:!loaded,auto_load_blocked:!loaded}}});
      }
      if(p==='/api/local-agent-save'){
        savedAgent={...savedAgent,...req.postDataJSON()};
        return route.fulfill({json:{ok:true,result:{endpoints:[savedModel],agents:[savedAgent],network_models,saved_bindings,harnesses:[{id:'qwen-code',name:'External',version:'1'}]}}});
      }
      if(p==='/api/component-cancel'){
        assert.deepEqual(req.postDataJSON(),{id:'opencode',download_id:'fixture'});
        downloadCancels++;
        downloading=false;
        return route.fulfill({json:{ok:true,result:true}});
      }
      if(p==='/api/local-agents' && new URL(req.url()).searchParams.get('progress')==='1'){
        progressReads++;
        const downloads=downloading?{opencode:{download_id:'fixture',download_phase:'downloading',downloaded_bytes:76800,total_bytes:102400}}:{};
        return route.fulfill({json:{ok:true,result:{downloads}}});
      }
      if(p==='/api/harness-uninstall'){
        assert.equal(route.request().postDataJSON().id,'qwen-code');
        removals++;
        return route.fulfill({json:{ok:true,result:[{id:'kotel',name:'Kotel Harness',state:'builtin'},{id:'qwen-code',name:'External',state:'not_installed'}]}});
      }
      if(p==='/api/local-agents')rosterReads++;
      if(p==='/api/local-agents')return route.fulfill({json:{ok:true,result:{
        engines:[{id:'llama',state:'not_installed',name:'Engine'}],agents:[savedAgent],
        endpoints:[savedModel],network_models,saved_bindings,
        harnesses:[{id:'kotel',name:'Kotel Harness',state:'builtin',version:'1.0.0'},
          {id:'qwen-code',name:'External',state:'installed',version:'1.0.0'},
          {id:'opencode',name:'OpenCode',state:downloading?'downloading':'not_installed',download_id:'fixture',downloaded_bytes:51200,total_bytes:102400}]
      }}});
      if(p.startsWith('/api/')){
        const json={
          '/api/window':{computer_name:'Рабочая станция',project:'',projects:[],agents:[{agent:'codex',cli:'/missing',cli_missing:true}],tasks:[],shared:[],tasks_enabled:true},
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
      assert.equal(await page.locator('#local-agents-section').isVisible(),false);
      await page.locator('.am-settings-nav [data-tab=models]').press('Enter');
      assert.equal(await page.locator('#agents').isVisible(),false);
      assert.equal(await page.locator('[data-screen=agents] [role=tablist]').count(),0);
      if(process.env.SCREENSHOT_DIR)await page.locator('#settings-dialog').screenshot({path:path.join(process.env.SCREENSHOT_DIR,engine+'-models-page.png')});
      const rows=[],insets=[];
      for(const id of ['local-engines-list','local-harness-list']){
        if(id==='local-harness-list')await page.click('.am-settings-nav [data-tab=harness]');
        await page.locator('#'+id+' button').first().waitFor();
        rows.push(await page.evaluate(id=>{
          const list=document.getElementById(id),row=list.lastElementChild;
          const rect=row.getBoundingClientRect(),title=row.querySelector('.am-access-title').getBoundingClientRect();
          const button=row.querySelector('button')?.getBoundingClientRect();
          return {left:Math.round(title.x-rect.x),right:button?Math.round(rect.right-button.right):null,overflow:row.scrollWidth>row.clientWidth+1};
        },id));
        insets.push(...await page.locator('.am-local-roster-title:visible').evaluateAll(titles=>titles.flatMap(title=>{
          const right=title.getBoundingClientRect().right;
          const header=Array.from(title.querySelectorAll('button')).at(-1).getBoundingClientRect();
          return [...title.parentElement.querySelectorAll('.am-agent-roster-actions > :last-child')].filter(n=>n.offsetWidth).map(last=>{
            const rect=last.getBoundingClientRect();
            return {id:title.id,icon:last.classList.contains('am-card-icon'),x:rect.right,header:header.right,right,width:rect.width};
          });
        })));
      }
      assert.deepEqual([...new Set(insets.filter(item=>item.icon).map(item=>item.id))].sort(),['local-engines-title','local-harness-title','local-models-title']);
      for(const {id,icon,x,header,right,width} of insets){
        if(icon){
          assert.equal(width,28,id);
          assert.ok(Math.abs(x-header)<=1,id+' aligns the last button with the header');
        }else assert.ok(Math.abs(right-x-16)<=1,id+' keeps the switch inset');
      }
      const builtIn=page.locator('#local-harness-list .am-setting-row').filter({hasText:'Kotel Harness'});
      assert.equal(await builtIn.locator('.am-access-note').innerText(),'Установлен по умолчанию');
      assert.equal(rows[1].overflow,false);
      assert.equal(rows[1].left,rows[0].left);
      if(rows[0].right!==null)assert.equal(rows[1].right,rows[0].right);
      if(process.env.SCREENSHOT_DIR)await page.locator('#local-harness-roster').screenshot({path:path.join(process.env.SCREENSHOT_DIR,engine+'-harness-'+downloading+'.png')});
    };
    await open(42351);
    await page.selectOption('#theme-select','dark',{force:true});
    assert.equal(await page.inputValue('#notice-dismissal'),'automatic');
    await page.mouse.move(2,2);
    // WebKit restores focus to the dialog before the pointer reaches its header.
    await page.evaluate(()=>{
      window.shellOutlines=[];
      const shell=document.getElementById('settings-dialog');
      shell.addEventListener('focus',()=>window.shellOutlines.push(getComputedStyle(shell).outlineStyle));
    });
    await page.click('[aria-controls="lang-select-menu"]');
    await page.locator('#lang-select-menu').waitFor();
    await page.click('#settings-title');
    await page.locator('#lang-select-menu').waitFor({state:'hidden'});
    assert.ok(await page.evaluate(()=>window.shellOutlines.every(style=>style==='none')));
    const desktopSize=page.viewportSize();
    await page.setViewportSize({width:1512,height:874});
    await page.evaluate(()=>window.__kotelLocalAPI.downloadNotice('fixture','Harness OpenCode','Для установки нужен Node.js с npm'));
    const failedInstall=page.locator('#notice-cards [data-key^=download-fixture-]');
    await failedInstall.waitFor();
    assert.equal(await failedInstall.locator('.am-notice-icon').count(),1);
    const firstRect=await failedInstall.boundingBox();
    await page.evaluate(()=>{
      window.__kotelLocalAPI.downloadNotice('fixture','Harness OpenCode','Для установки нужен Node.js с npm');
      window.__kotelLocalAPI.downloadNotice('other','Harness Qwen Code','Для установки нужен Node.js с npm');
    });
    const otherInstall=page.locator('#notice-cards [data-key^=download-other-]');
    await otherInstall.waitFor();
    assert.equal(await page.locator('#notice-cards .am-notice').count(),2);
    assert.deepEqual(await failedInstall.boundingBox(),firstRect);
    const secondRect=await otherInstall.boundingBox(),cross=await page.locator('#settings-close').boundingBox();
    assert.ok(secondRect.y>=firstRect.y+firstRect.height+8);
    const frameRight=await page.locator('#am-concept').evaluate(n=>n.getBoundingClientRect().right);
    for(const r of [firstRect,secondRect]){
      assert.ok(Math.abs(r.x+r.width-(frameRight-24))<1);
      assert.ok(r.x>=cross.x+cross.width || r.y>=cross.y+cross.height || r.y+r.height<=cross.y);
    }
    if(process.env.SCREENSHOT_DIR)await page.screenshot({path:path.join(process.env.SCREENSHOT_DIR,engine+'-notice-stack.png')});
    await otherInstall.locator('.am-close-x').click();
    await page.mouse.move(2,2);
    await page.setViewportSize(desktopSize);
    assert.equal(await failedInstall.locator('.am-notice-icon').isVisible(),true);
    assert.ok(await failedInstall.locator('.am-close-x').isVisible());
    if(process.env.SCREENSHOT_DIR)await failedInstall.screenshot({path:path.join(process.env.SCREENSHOT_DIR,engine+'-notice.png')});
    await failedInstall.waitFor({state:'detached',timeout:10500});
    await page.selectOption('#notice-dismissal','manual',{force:true});
    await page.selectOption('#notice-dismissal','automatic',{force:true});
    await local();
    const removeHarness=page.locator('#local-harness-list button[aria-label="Удалить External"]');
    assert.equal(await page.locator('#local-harness-list button[aria-label^="Удалить"]').count(),1);
    assert.equal(await removeHarness.locator('svg').count(),1);
    await removeHarness.click();
    await page.click('#confirm-cancel');
    assert.equal(removals,0);
    await removeHarness.click();
    await page.click('#confirm-go');
    await page.locator('#confirm-dialog').waitFor({state:'hidden'});
    assert.equal(removals,1);
    await page.locator('#local-harness-list button[aria-label="Установить External"]').waitFor();
    await page.click('.am-settings-nav [data-tab=agents]');
    await page.click('.am-settings-nav [data-tab=models]');
    assert.equal(preferences['messenger-theme'],'dark');
    assert.equal(preferences['kotel-pane-layout'],'grid');
    assert.equal(Object.hasOwn(preferences,'kotel-conversation-audio'),false);
    assert.equal(preferences['messenger-notice-dismissal'],'automatic');
    const notes=page.locator('#local-endpoints-roster .am-local-model-note');
    await notes.first().waitFor();
    assert.equal(await page.locator('#local-ep-engine option[value="qwen4_fast"]').textContent(),'NInfer');
    assert.equal(await page.evaluate(()=>window.__kotelLocalAPI.engineLabel('qwen4_fast')),'NInfer');
    const orderedRows=page.locator('#local-endpoints-roster [data-endpoint]');
    const firstPeer=orderedRows.first().locator('[draggable=true]');
    // Refresh between focus and keydown, then deliver a second old snapshot after the save.
    await firstPeer.focus();
    await page.evaluate(async()=>{
      const bridge=window.__kotelLocalAPI, api=bridge.api;
      const models=document.querySelector('.am-settings-nav [data-tab=models]');
      const refreshWith=promise=>{
        bridge.api=()=>promise;
        try { models.click(); } finally { bridge.api=api; }
      };
      const snapshot=api('/api/local-agents',5000);
      refreshWith(snapshot);
      const roster=await snapshot;
      refreshWith(new Promise(resolve=>{window.releaseOldOrder=()=>resolve(roster);}));
    });
    const focusedModel=()=>page.evaluate(()=>document.activeElement.closest('[data-endpoint]')?.dataset.endpoint);
    assert.equal(await focusedModel(),'net:pc:e');
    await page.keyboard.press('Alt+ArrowDown');
    await page.waitForSelector('#local-endpoints-roster [data-endpoint="net:pc:private"] + [data-endpoint="net:pc:e"]');
    await page.evaluate(()=>{window.releaseOldOrder();delete window.releaseOldOrder;});
    assert.deepEqual(await orderedRows.evaluateAll(rows=>rows.map(row=>row.dataset.endpoint)),['net:pc:private','net:pc:e']);
    assert.equal(await focusedModel(),'net:pc:e');
    await firstPeer.dragTo(orderedRows.last(),{targetPosition:{x:12,y:52}});
    await page.waitForSelector('#local-endpoints-roster [data-endpoint="net:pc:e"] + [data-endpoint="net:pc:private"]');
    const placementNote='llama.cpp (модель в VRAM, контекст в RAM)';
    assert.equal(await notes.first().innerText(),placementNote);
    assert.equal(await notes.nth(1).innerText(),'llama.cpp (только RAM), Активных задач: 2');
    assert.equal(await page.locator('#local-agents-roster').count(),0);
    const assertRosterOrder=async()=>{
      const rows=await page.locator('#local-agents-section > section').evaluateAll(els=>els.map(el=>{
        const {top,bottom}=el.getBoundingClientRect();
        return {id:el.id,top,bottom};
      }));
      assert.deepEqual(rows.map(row=>row.id),['local-endpoints-roster','local-engines-roster']);
      assert.deepEqual(await page.locator('#local-agents-section > section > h3 > span:first-child').allTextContents(),['Модели','Движки']);
      assert.equal(await page.locator('[data-screen=harness] #local-harness-title').isVisible(),false);
      assert(rows.every((row,i)=>row.bottom>row.top&&(!i||row.top>=rows[i-1].bottom)));
    };
    await assertRosterOrder();
    if(process.env.SCREENSHOT_DIR)await page.locator('#local-agents-section').screenshot({path:path.join(process.env.SCREENSHOT_DIR,engine+'-settings.png')});
    await page.setViewportSize({width:490,height:690});
    await assertRosterOrder();
    assert(await notes.first().evaluate(note=>note.scrollWidth>note.clientWidth&&getComputedStyle(note).textOverflow==='ellipsis'));
    await notes.first().hover();
    const fullPlacement=page.locator('.am-button-tooltip:visible').filter({hasText:placementNote});
    await fullPlacement.waitFor();
    assert.equal((await fullPlacement.innerText()).replace(/\u00a0/g,' '),'Модель — model\n'+placementNote+'\nКонтекстное окно — 32 768 токенов');
    if(process.env.SCREENSHOT_DIR)await page.screenshot({animations:'disabled',path:path.join(process.env.SCREENSHOT_DIR,engine+'-narrow-placement.png')});
    await page.locator('#local-endpoints-roster .am-provider-heading').nth(1).hover();
    const remotePlacement=page.locator('.am-button-tooltip:visible').filter({hasText:'Модель — Server'});
    assert.match(await remotePlacement.innerText(),/Контекстное окно — 65\s536 токенов/);
    await page.setViewportSize(desktopSize);
    await page.click('#local-endpoint-add');
    const file=page.locator('#local-ep-model-path'),nameField=page.locator('#local-ep-name');
    assert.equal(await nameField.getAttribute('placeholder'),'Например, Qwen3 4B');
    for(const [fileName,title] of [['/fixture/first.gguf','first'],['C:\\Models\\second.gguf','second'],['/fixture/third.gguf','Edited']]){
      if(title==='Edited')await nameField.fill('Edited');
      await file.fill(fileName);
      await file.blur();
      assert.equal(await nameField.inputValue(),title);
    }
    await page.click('#local-endpoint-close');
    await page.click('#models-api');
    await page.click('#api-endpoint-add');
    assert.equal(await nameField.getAttribute('placeholder'),'Например, OpenRouter');
    assert.equal(await page.locator('#local-ep-load-row').isVisible(),false);
    assert.equal(await page.locator('#local-ep-idle-row').isVisible(),false);
    await page.fill('#local-ep-model','api-model');
    assert.equal(await nameField.inputValue(),'api-model');
    await nameField.fill('Review');
    await page.fill('#local-ep-model','another-model');
    assert.equal(await nameField.inputValue(),'Review');
    await page.click('#local-endpoint-close');
    await page.click('#models-local');
    const probe=page.locator('#local-endpoints-roster [aria-label="Проверить скорость и инструменты"]');
    const result=page.locator('#notice-cards [data-key^=probe-]');
    await probe.click();
    await page.locator('#notice-cards .am-notice-good').waitFor();
    assert.match(await result.innerText(),/Подключение и инструменты работают, Первый токен 5,47 с, 67,4 ток\/с/);
    assert.equal(await result.locator('.am-notice-icon').count(),1);
    if(process.env.SCREENSHOT_DIR)await result.screenshot({path:path.join(process.env.SCREENSHOT_DIR,engine+'-probe.png')});
    probeResult={ok:true,tool_calling_ok:false};
    await probe.click();
    await page.locator('#notice-cards .am-notice-warning').waitFor();
    assert.match(await result.innerText(),/не подтверждена/);
    probeResult={ok:true,selected_model:'dust-research-v1-9b.BF16',tool_calling_ok:false};
    await probe.click();
    await page.locator('#notice-cards .am-notice-good').waitFor();
    assert.match(await result.innerText(),/Dust ответила на запрос Sand3D/);
    probeResult={ok:false,error:'Нет подключения'};
    await probe.click();
    await page.locator('#notice-cards .am-notice-bad').waitFor();
    assert.match(await result.innerText(),/Нет подключения/);
    await result.locator('.am-close-x').click();
    const agentForm=page.locator('#local-agent-dialog');
    assert.equal(await page.locator('#local-harness-roster #local-launch-settings').count(),0);
    assert.deepEqual(await page.locator('#local-harness-list .am-access-title').allTextContents(),['External','Kotel Harness','OpenCode']);
    const editAgent=async()=>{
      if(!await page.locator('#local-endpoint-dialog').isVisible())await page.click('#local-endpoints-roster button[aria-label="Настройки"]');
      await page.click('#local-launch-settings');
      assert.equal(await agentForm.getAttribute('data-endpoint'),'m');
      assert.equal(await page.inputValue('#local-ag-harness'),'kotel');
      assert.equal(await page.innerText('#local-ag-model-name'),savedModel.name);
    };
    await editAgent();
    assert.equal(await agentForm.locator('select').count(),1);
    assert.equal(await agentForm.locator('textarea,input[type=number]').count(),0);
    assert.equal(await agentForm.locator('label[for=local-ag-harness]').innerText(),'Harness по умолчанию');
    await page.click('#local-agent-close');
    assert(await page.locator('#local-endpoint-dialog').isVisible());
    await page.locator('#local-ep-ctx-note').getByText(/Максимум модели/).waitFor();
    assert.equal(await page.innerText('#local-ep-ctx-note'),'Максимум модели: 131072');
    assert.equal(await page.inputValue('#local-ep-ctx'),'');
    assert.equal(await page.locator('#local-ep-mem-row').evaluate(mem=>
      mem.nextElementSibling.contains(document.getElementById('local-ep-ctx'))),true);
    const policyTrigger=page.locator('#local-ep-load + .am-select-trigger');
    const idleTrigger=page.locator('#local-ep-idle + .am-select-trigger');
    assert.equal(await policyTrigger.innerText(),'По запросу');
    assert.equal(await idleTrigger.isVisible(),false);
    await policyTrigger.click();
    if(process.env.SCREENSHOT_DIR)await page.locator('#local-endpoint-dialog').screenshot({path:path.join(process.env.SCREENSHOT_DIR,engine+'-loading.png')});
    await page.locator('#local-ep-load-menu').getByText('Только вручную',{exact:true}).click();
    assert.equal(await idleTrigger.isVisible(),false);
    await policyTrigger.click();
    await page.locator('#local-ep-load-menu').getByText('По запросу с выгрузкой',{exact:true}).click();
    assert.equal(await idleTrigger.innerText(),'5 минут простоя');
    assert.deepEqual(await page.locator('#local-ep-idle option').allTextContents(),['1 минуту простоя','5 минут простоя','15 минут простоя','30 минут простоя']);
    const rects=await page.locator('#local-endpoint-dialog .am-select-trigger').evaluateAll(nodes=>nodes.filter(n=>n.offsetWidth).map(n=>[n.offsetWidth,n.offsetHeight]));
    assert.ok(rects.length===4&&rects.every(([w,h])=>w===rects[0][0]&&h===rects[0][1]),JSON.stringify(rects));
    if(process.env.SCREENSHOT_DIR)await page.locator('#local-endpoint-dialog').screenshot({path:path.join(process.env.SCREENSHOT_DIR,engine+'-idle.png')});
    await idleTrigger.click();
    await page.locator('#local-ep-idle-menu').getByText('15 минут простоя',{exact:true}).click();
    assert.equal(await page.locator('#local-ep-tab-remote').count(),0);
    assert.equal(await page.locator('#local-ep-remote-fields').isVisible(),false);
    assert.equal(await idleTrigger.innerText(),'15 минут простоя');
    await page.setViewportSize({width:900,height:550});
    assert.equal(await page.locator('#local-ep-save').isVisible(),false);
    assert(await page.locator('#local-endpoint-dialog .am-dialog-body').evaluate(body=>body.scrollHeight>body.clientHeight));
    await page.setViewportSize({width:1080,height:820});
    for(const id of ['local-ep-ctx','local-ep-levels']){
      const metrics=await page.locator('#'+id).evaluate(input=>{
        const row=input.closest('.am-setting-row');
        const style=getComputedStyle(row);
        const center=n=>n.getBoundingClientRect().top+n.getBoundingClientRect().height/2;
        return [style.paddingTop,style.paddingBottom,Math.round(Math.abs(center(input)-center(row.querySelector('.am-access-text'))))];
      });
      assert.deepEqual(metrics,['12px','12px',0],id);
    }
    await page.fill('#local-ep-name','Updated');
    await page.fill('#local-ep-levels','low, medium, high, xhigh');
    if(process.env.SCREENSHOT_DIR)await page.locator('#local-endpoint-dialog').screenshot({path:path.join(process.env.SCREENSHOT_DIR,engine+'-reasoning.png')});
    await page.click('#local-endpoint-close');
    await page.locator('#local-endpoint-dialog').waitFor({state:'hidden'});
    assert.equal(savedModel.load_policy,'on_demand_idle');
    assert.equal(savedModel.idle_minutes,15);
    assert.equal(savedModel.name,'Updated');
    assert.equal(savedModel.reasoning_levels,'low,medium,high,xhigh');
    await page.click('#local-endpoints-roster button[aria-label="Настройки"]');
    assert.equal(await policyTrigger.innerText(),'По запросу с выгрузкой');
    assert.equal(await idleTrigger.innerText(),'15 минут простоя');
    await page.click('#local-endpoint-close');
    await editAgent();
    const harnessReady=()=>page.waitForFunction(()=>!document.getElementById('local-ag-harness').disabled);
    await page.selectOption('#local-ag-harness','qwen-code',{force:true});
    await harnessReady();
    assert.equal(await page.locator('#local-harness-note').isVisible(),true);
    if(process.env.SCREENSHOT_DIR)await agentForm.screenshot({path:path.join(process.env.SCREENSHOT_DIR,engine+'-agent.png')});
    await page.click('#local-agent-close');
    await agentForm.waitFor({state:'hidden'});
    assert.equal(savedAgent.harness,'qwen-code');
    assert.equal(savedAgent.default_harness,true);
    assert.equal(savedAgent.instructions,undefined);
    assert.equal(savedAgent.max_steps,undefined);
    await page.click('#local-launch-settings');
    assert.equal(await page.inputValue('#local-ag-harness'),'qwen-code');
    await page.selectOption('#local-ag-harness','kotel',{force:true});
    await harnessReady();
    assert.equal(await page.locator('#local-harness-note').isVisible(),false);
    const size=page.viewportSize();
    await page.setViewportSize({width:610,height:510});
    assert.equal(await agentForm.evaluate(el=>el.scrollWidth<=el.clientWidth+1 &&
      [...el.querySelectorAll('.am-setting-row')].every(row=>row.scrollWidth<=row.clientWidth+1)),true);
    await page.setViewportSize(size);
    await page.click('#local-agent-close');
    await page.click('#local-endpoint-close');
    const networkGear=()=>page.locator('#local-endpoints-roster button[data-launch-endpoint="net:pc:e"]');
    await networkGear().click();
    assert.equal(await page.inputValue('#local-ag-harness'),'kotel');
    assert.equal(await agentForm.locator('textarea,input[type=number]').count(),0);
    assert.equal(await page.locator('#local-endpoints-roster button[data-launch-endpoint="net:pc:private"]').count(),0);
    await page.selectOption('#local-ag-harness','qwen-code',{force:true});
    await harnessReady();
    await page.selectOption('#local-ag-harness','kotel',{force:true});
    await harnessReady();
    await page.click('#local-agent-close');
    await agentForm.waitFor({state:'hidden'});
    assert.equal(savedAgent.endpoint_id,'net:pc:e');
    assert.equal(savedAgent.default_harness,true);
    assert.equal(savedAgent.harness,'kotel');
    // The remote result is newer than the last two inventory reads.
    const remoteSwitch=page.locator('#local-endpoints-roster [role=switch][aria-label^="Server "]');
    const refreshModels=async()=>{
      const previous=await remoteSwitch.elementHandle();
      await page.evaluate(()=>document.querySelector('.am-settings-nav [data-tab=models]').click());
      await previous.waitForElementState('hidden');
    };
    const switchState=()=>remoteSwitch.evaluate(el=>[el.getAttribute('aria-checked'),el.disabled]);
    assert.deepEqual(await switchState(),['true',false]);
    for(const loaded of [false,true]){
      await remoteSwitch.click();
      await page.locator('#toasts .am-notice-good').filter({hasText:loaded?'Server загружена':'Server выгружена'}).waitFor();
      assert.deepEqual(await switchState(),[String(loaded),false]);
      await refreshModels();
      assert.deepEqual(await switchState(),[String(loaded),false]);
      network_models[0].state=loaded?'loaded':'unloaded';
      await refreshModels();
      assert.deepEqual(await switchState(),[String(loaded),false]);
    }
    network_models[0].state='unloaded';
    await refreshModels();
    assert.deepEqual(await switchState(),['false',false]);
    wrongModel=true;
    await remoteSwitch.click();
    await page.locator('#toasts .am-notice-bad').filter({hasText:'результат неизвестен'}).waitFor();
    await refreshModels();
    assert.deepEqual(await switchState(),['false',false]);
    assert.equal(modelCommands,3);
    await page.evaluate(()=>window.__kotelLocalAPI.showError(null));
    network_models.push({...network_models[0],computer:'ta-'+'b'.repeat(32),computer_name:'Studio',share_scope:'team',state:'loaded'});
    await refreshModels();
    const teamCard=page.locator('#local-endpoints-roster article').filter({hasText:'Команда, Studio'});
    assert.equal(await teamCard.count(),1);
    assert.match(await teamCard.innerText(),/Загружена/);
    assert.equal(await teamCard.locator('[role=switch]').count(),0);
    network_models.length=0;
    await refreshModels();
    await networkGear().click();
    assert.equal(await page.locator('#local-ag-enabled').isVisible(),false);
    assert.equal(await agentForm.getAttribute('data-endpoint'),'net:pc:e');
    assert.match(await page.locator('#local-ag-model-name').innerText(),/Server.*Не в сети/);
    savedAgent.disabled=true; // Older profile, preserved until explicitly re-enabled.
    await page.click('#local-agent-close');
    downloading=true;
    // Keep the existing notice check, then replace the WebView as on restart.
    // Navigating the old page cross-origin can interrupt an unrelated server poll.
    const notices=await page.waitForResponse('http://127.0.0.1:42351/api/task-metadata-notices');
    assert.equal(notices.request().method(),'POST');
    assert.equal(notices.status(),200);
    assert.deepEqual(await notices.json(),{ok:true,result:[]});
    await page.close();
    page=await newWindow();
    await page.setViewportSize({width:760,height:720});
    await open(42352);
    assert.equal(await page.locator('html').getAttribute('data-theme'),'dark');
    assert.equal(await page.evaluate(()=>window.appliedTheme),'dark');
    assert.equal(await page.inputValue('#notice-dismissal'),'automatic');
    await local();
    await page.click('.am-settings-nav [data-tab=models]');
    await networkGear().click();
    assert.equal(await page.getAttribute('#local-ag-enabled','aria-checked'),'false');
    await page.click('#local-ag-enabled');
    await harnessReady();
    await page.click('#local-agent-close');
    await page.locator('#local-agent-dialog').waitFor({state:'hidden'});
    assert.equal(savedAgent.disabled,false);
    await page.click('.am-settings-nav [data-tab=harness]');
    const stopTransfer=page.locator('#local-harness-list button[aria-label*="Отменить"]');
    await stopTransfer.waitFor();
    const checkDownload=async button=>{
      const icon=button.locator('.am-update-progress-glyph');
      assert.ok(await icon.isVisible());
      assert.deepEqual(await icon.locator('path').evaluateAll(paths=>paths.map(n=>getComputedStyle(n).animationName)),['am-update-arrow-drop','none']);
    };
    await checkDownload(stopTransfer);
    const transferArrow=stopTransfer.locator('svg').first(),transferCancel=stopTransfer.locator('svg').last();
    await page.emulateMedia({reducedMotion:'reduce'});
    assert.deepEqual(await transferArrow.locator('path').evaluateAll(paths=>paths.map(n=>getComputedStyle(n).animationName)),['none','none']);
    await page.emulateMedia({reducedMotion:'no-preference'});
    await stopTransfer.hover();
    assert.ok(await transferArrow.isHidden()&&await transferCancel.isVisible());
    await page.mouse.move(0,0);
    await checkDownload(stopTransfer);
    const original=await stopTransfer.elementHandle();
    // Refresh the full roster while the cancel button has keyboard focus.
    // Wait for the response to reach the page before checking the next progress tick.
    await original.focus();
    const [refreshed]=await Promise.all([
      page.waitForResponse(r=>new URL(r.url()).pathname==='/api/local-agents' && !new URL(r.url()).search),
      page.evaluate(()=>document.querySelector('.am-settings-nav [data-tab=harness]').click())
    ]);
    await refreshed.finished();
    const rosterAtStart=rosterReads;
    await page.locator('#local-harness-list [aria-valuenow="75"]').waitFor();
    assert.ok(await original.evaluate(el=>document.activeElement===el));
    assert.ok(progressReads>0);
    assert.equal(rosterReads,rosterAtStart);
    assert.ok(await original.evaluate(el=>el.isConnected && el.getAttribute('aria-label').includes('OpenCode')));
    await stopTransfer.click();
    const installHarness=page.locator('#local-harness-list button[aria-label*="Установить"]');
    await installHarness.waitFor();
    assert.equal(await installHarness.locator('path').first().evaluate(n=>getComputedStyle(n).animationName),'none');
    assert.equal(downloadCancels,1);
    assert.ok(rosterReads>rosterAtStart);
    await page.click('#settings-close');
    await page.click('#bench-open');
    await page.locator('.am-bench-missing').first().waitFor();
    const reasons=()=>page.locator('#bench-panel-bars .am-bench-missing');
    assert.equal(await reasons().count(),2);
    assert.deepEqual(await reasons().allTextContents(),['Время ожидания истекло','Не удалось выполнить задание']);
    assert.doesNotMatch(await page.innerHTML('#bench-panel-bars'),/deadline|private/);
    const diagnostics=[
      ['Модель загружена. Нет доступа через «Мою сеть»','Модель загружена. Нет доступа через «Мою сеть»'],
      ['Модель выгружена. Нет доступа через «Мою сеть»','Модель выгружена. Нет доступа через «Мою сеть»'],
      ['Загрузите модель на выбранном компьютере','Загрузите модель на выбранном компьютере'],
      ['benchmark trial time limit (240 s)','Превышен лимит на задание (4 мин)'],
      ['Нет данных от модели в течение 120 с','Нет данных от модели в течение 120 с'],
      ['context deadline exceeded (240 s)','Время ожидания истекло через 4 мин'],
      ['Get "http://private/v1/models": context deadline exceeded','Сервер не успел передать список моделей'],
      ['Не удалось получить оценку модели-судьи','Не удалось получить оценку модели-судьи'],
      ['Модель-судья не дала однозначного ответа','Модель-судья не дала однозначного ответа'],
      ['context deadline exceeded (8 s)','Время ожидания истекло через 8 с'],
      ['exec: "codex": executable file not found in $PATH','Котёл не нашёл Codex на этом компьютере'],
      ['stopped after 4 identical tool errors (run_command)','Не удалось выполнить команду после 4 попыток'],
      ['stopped after 11 identical tool errors (read_file)','Не удалось прочитать файл после 11 попыток'],
      ['stopped after 21 identical tool errors (private_action)','Не удалось выполнить действие после 21 попытки'],
      ['достигнут лимит шагов (37)','Агент исчерпал лимит шагов (37)'],
      ['reached step limit (90 steps)','Агент исчерпал лимит шагов (90)'],
      ['Context size has been exceeded.', 'Запрос не поместился в контекстное окно модели'],
      ['chat completions returned 502: удалённая модель недоступна: Post "https://private/v1/models/proxy/private": EOF','Соединение с удалённой моделью прервано'],
      ['chat completions returned 502: удалённая модель недоступна: connection reset by peer','Соединение с удалённой моделью прервано'],
      ['chat completions returned 502: Соединение с удалённой моделью прервано','Соединение с удалённой моделью прервано'],
      ['chat completions returned 502: context canceled','Выполнение отменено'],
      ['Post "https://private/v1/models/proxy/private": context deadline exceeded','Время ожидания истекло'],
      ['chat completions returned 429: /private','Сервер ограничил число запросов'],
      ['модель не вернула итоговый ответ','Модель не дала итогового ответа'],
      ['модель не подтвердила завершение ответа ("private")','Агент не подтвердил завершение задания'],
      ['поток ответа модели оборвался до завершения','Ответ оборвался до завершения'],
      ['ответ модели прерван из-за лимита токенов','Ответ оборвался из-за лимита токенов'],
      ['Post "http://localhost/": connection refused','Не удалось связаться с сервером модели'],
      ['codex не завершил задание (exit status 1)','Агент остановился, не завершив задание'],
      ['Проверка не поддерживает эту конструкцию Go','Котёл не смог проверить эту часть решения'],
    ];
    assert.deepEqual(await page.evaluate(rows=>rows.map(([m])=>window.benchmarkMessages.cause(m,{provider:'codex'})),diagnostics),diagnostics.map(([,text])=>text));
    assert.deepEqual(await page.evaluate(()=>{
      const {actionError}=window.benchmarkMessages;
      const pending=Object.assign(Error('unknown'),{state:'unconfirmed'});
      return [actionError(pending,'failed')===pending,actionError(Error('a benchmark run is already in progress'),'failed').message];
    }),[true,'Бенчмарк уже запущен']);
    assert.equal(await page.locator('.am-bench-status[data-kind=warning] .am-notice-icon').count(),1);
    assert.equal(await page.locator('.am-bench-summary-card').count(),0);
    assert.match(await page.innerText('#bench-legend'),/оценено 0 из 2, ошибок 2/);
    assert.equal(await page.locator('.am-bench-bar-fill').last().evaluate(n=>n.style.width),'0%');
    assert.deepEqual(legacyReads,[]);
    const seriesColors=()=>page.locator('#bench-legend .am-bench-legend-dot').evaluateAll(ns=>ns.map(n=>getComputedStyle(n).backgroundColor));
    const cardPadding=async selector=>assert.equal(await page.locator(selector).first().evaluate(n=>getComputedStyle(n).padding),'12px');
    const series=await seriesColors();
    assert.notEqual(series[0],series[1]);
    assert.deepEqual(await page.locator('#bench-panel-bars .am-bench-bar-val').evaluateAll(ns=>ns.map(n=>getComputedStyle(n).color)),[series[0],series[0]]);
    await cardPadding('#bench-panel-bars .am-bench-chart-card');
    await page.selectOption('#bench-run-select','legacy',{force:true});
    await page.locator('#bench-panel-bars [role=status] .am-activity-mark').waitFor();
    assert.equal(await page.locator('.am-bench-summary-card').count(),0);
    assert.doesNotMatch(await page.innerText('#bench-legend'),/оценено/);
    allowSummary();
    await reasons().first().waitFor();
    assert.deepEqual(await reasons().allTextContents(),['Не удалось изменить файл после 3 попыток','Котёл не нашёл Codex на этом компьютере']);
    assert.doesNotMatch(await page.innerHTML('#bench-panel-bars'),/edit_file|\bCLI\b|\bPATH\b|\bundefined\b|Встроенные задания/);
    assert.ok(await reasons().evaluateAll(nodes=>nodes.every(n=>{
      const row=n.closest('.am-bench-bar-row');
      return getComputedStyle(n).textAlign==='end' &&
        Math.abs(n.getBoundingClientRect().right-row.getBoundingClientRect().right)<1;
    })));
    assert.match(await page.innerText('#bench-legend'),/оценено 0 из 2, ошибок 2/);
    assert.equal(await page.locator('.am-bench-summary-card').count(),0);
    await page.selectOption('#bench-run-select','mixed',{force:true});
    await page.selectOption('#bench-run-select','legacy',{force:true});
    assert.deepEqual(legacyReads,['legacy']);
    await page.selectOption('#bench-run-select','mixed',{force:true});
    if(process.env.SCREENSHOT_DIR)await page.locator('#bench-dialog').screenshot({path:path.join(process.env.SCREENSHOT_DIR,engine+'-bench.png')});
    const benchTabs=page.locator('#bench-dialog .am-bench-mode-tabs');
    assert.equal(await benchTabs.locator('button:visible').count(),4);
    assert.ok(await benchTabs.locator('button').evaluateAll(buttons=>buttons.every(button=>{
      const text=document.createRange();
      text.selectNodeContents(button);
      const t=text.getBoundingClientRect(),b=button.getBoundingClientRect();
      return Math.abs(t.left-b.left-16)<1&&Math.abs(b.right-t.right-16)<1;
    })));
    const benchSize=page.viewportSize();
    await page.setViewportSize({width:390,height:700});
    assert.ok(await benchTabs.evaluate(tabs=>tabs.scrollWidth<=tabs.clientWidth && tabs.getBoundingClientRect().right<=innerWidth &&
      tabs.parentNode.scrollWidth<=tabs.parentNode.clientWidth));
    await page.setViewportSize(benchSize);
    await page.locator('[data-bench-mode=bars]').press('ArrowRight');
    assert.equal(await page.locator('[data-bench-mode=perf]').getAttribute('aria-selected'),'true');
    await page.locator('[data-bench-mode=perf]').press('ArrowRight');
    assert.match(await page.innerText('#bench-panel-history'),/Неполные результаты/);
    await cardPadding('.am-bench-run-row');
    assert.equal(await page.locator('.am-bench-run-row').first().locator('.am-bench-controls').first()
      .evaluate(row=>getComputedStyle(row.lastElementChild).color===getComputedStyle(row.firstElementChild).backgroundColor),true);
    await page.click('#bench-new-btn');
    assert.equal(await page.locator('#bench-create-participants [role=switch]:disabled').count(),1);
    const [autoRequest]=await Promise.all([
      page.waitForRequest(req=>new URL(req.url()).pathname==='/api/benchmarks/start'),
      page.click('#bench-create-start')
    ]);
    assert.equal(autoRequest.postDataJSON().profile_name,'Codex Luna 6 High — 2 задания');
    assert.equal(autoRequest.postDataJSON().note,'');
    await page.locator('#bench-live-banner').waitFor();
    await page.locator('#bench-live-title[data-kind=working] .am-activity-mark').waitFor();
    assert.equal(await page.locator('#bench-panel-bars .am-bench-status').count(),0);
    assert.match(await page.innerText('#bench-live-progress'),/0 \/ 2 за 1 мин/);
    const visibleReads=historyReads;
    active.current_suite='Проверка формата';
    await page.locator('#bench-live-detail').getByText(/Проверка формата/).waitFor();
    assert.equal(historyReads,visibleReads);
    active.current_trials=[{label:'Qwen 3',computer:'Peer',suite:'Second',started_at:new Date(Date.now()-12000).toISOString()},
      {label:'Qwen 3',computer:'Local',suite:'First',started_at:new Date(Date.now()-70000).toISOString().replace('Z','000000Z')}];
    const clocks=page.locator('#bench-live-detail .am-bench-clock');
    await clocks.nth(1).waitFor();
    assert.match(await page.innerText('#bench-live-detail'),/Local, Qwen 3 — First[\s\S]*Peer, Qwen 3 — Second/);
    assert.match(await clocks.first().innerText(),/1 мин/);
    assert.doesNotMatch(await clocks.last().innerText(),/мин/);
    const oldTime=await clocks.last().innerText();
    await page.waitForFunction(old=>document.querySelectorAll('#bench-live-detail .am-bench-clock')[1]?.textContent!==old,oldTime);
    assert.equal(historyReads,visibleReads);
    if(process.env.SCREENSHOT_DIR)await page.locator('#bench-dialog').screenshot({path:path.join(process.env.SCREENSHOT_DIR,engine+'-timers.png')});
    delete active.current_trials;
    active.current_suite='Формат документа';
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
    for(const [id,name] of [['delete','Удалить'],['new','Запустить'],['rerun','Повторить']]){
      const button=page.locator('#bench-'+id+'-btn');
      assert.equal(await button.getAttribute('title'),name);
      assert.equal(await button.getAttribute('aria-label'),name);
      assert.equal(await button.locator('svg').isVisible(),true);
    }
    const repeatIcon = page.locator('#bench-rerun-btn svg path');
    assert.equal(await repeatIcon.getAttribute('d'),'M20 4v6h-6m6 0a8 8 0 1 0 0 4','clockwise repeat with the arrowhead on the right');
    if(process.env.SCREENSHOT_DIR)await page.locator('.am-actions:has(#bench-rerun-btn)').screenshot({path:path.join(process.env.SCREENSHOT_DIR,engine+'-benchmark-actions.png')});
    await page.click('#bench-delete-btn');
    await page.locator('#confirm-title').getByText('Удалить результат бенчмарка?').waitFor();
    await page.click('#confirm-cancel');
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
    // Equal scores and a missing speed sample must not select the first row.
    const shared={first:{a:100,b:100},second:{a:0,b:0}};
    const tied={...completed,id:'tie',grader_version:2,participants,scores:shared,
      perf:{a:{gen_tok_s:18,gen_samples:2},b:{gen_tok_s:21,gen_samples:1}}};
    const longModel='Orion-LongContext-Large-Revision-2-Q4_K_M-Instruct-Long-Context-Extended';
    const labels=[
      'Kotel Orion High (MacBook, llama.cpp, Kotel Harness)',
      'Codex Luna 6 High (MacBook, Облако)',
      'Kotel '+longModel+' (MacBook, MLX, Kotel Harness, 50 шагов)',
      'Kotel Orion (MacBook, llama.cpp, OpenCode 1.2.3)'
    ];
    runs.push({...tied,id:'incomplete',status:'partial',grader_version:4,participants:[
      {id:'a',local:true,computer:'PC',label:'Sample (qwen4_fast, 50 шаг.)',engine:'qwen4_fast',work:{max_steps:50}}
    ],scores:{},outcomes:{first:{a:{solved:1,scored:3,errors:2}},second:{a:{solved:0,scored:4}}},
    errors:{first:{a:'context deadline exceeded'}}});
    runs.push({...tied,id:'text-only',participants:[
      {id:'a',local:true,label:'Orion High (llama.cpp)'},
      {id:'b',local:true,label:'Orion Medium (MLX)',sub:'MacBook, MLX'}
    ]});
    runs.push({...tied,id:'labels',participants:[
      {id:'a',local:true,computer:'MacBook',label:'Orion High (llama.cpp)',sub:'MacBook, llama.cpp',engine:'llama.cpp'},
      {...participants[0],id:'b',computer:'MacBook',sub:'MacBook, Облако'},
      {id:'c',local:true,computer:'MacBook',label:longModel+' (MLX, 50 шаг.)',engine:'MLX',work:{max_steps:50}},
      {id:'d',local:true,computer:'MacBook',label:'Orion (OpenCode)',engine:'llama.cpp',harness:'opencode',harness_version:'1.2.3'}
    ],scores:{first:{a:75,b:100,c:50,d:25},second:{a:100,b:50,c:25,d:0}},
    perf:{a:{gen_tok_s:38,gen_samples:2,ttft_ms:1750,prompt_tok_s:350},b:{gen_tok_s:19,gen_samples:2,ttft_ms:2230}}});
    runs.push({...completed,id:'budget',grader_version:3,timeouts:{second:{a:240}}});
    runs.push(tied,{...tied,id:'different-leaders',scores:{first:{a:0,b:30},second:{a:50,b:25}},
      perf:{a:{gen_tok_s:18,gen_samples:2},b:{gen_tok_s:12,gen_samples:2}}});
    await page.click('#bench-close');
    await page.click('#bench-open');
    await page.locator('#bench-run-select option[value="tie"]').waitFor({state:'attached'});
    await page.selectOption('#bench-run-select','budget',{force:true});
    const budget=page.locator('#bench-panel-bars .am-bench-bar-row').last();
    assert.equal(await budget.locator('.am-bench-timeout').innerText(),'Превышен лимит на задание (4 мин)');
    assert.match(await budget.locator('.am-bench-bar-val').innerText(),/^0\s*%$/);
    assert.match(await page.innerText('#bench-legend'),/пройдено 1 из 2/);
    assert.equal(await page.locator('#bench-panel-bars .am-bench-missing, #bench-panel-bars .am-bench-status').count(),0);
    assert.match(await page.locator('.am-bench-summary-card').first().innerText(),/50\s*%/);
    assert.equal(await page.locator('#bench-compare-select option').count(),1);
    await page.selectOption('#bench-run-select','incomplete',{force:true});
    assert.deepEqual(await reasons().allTextContents(),['Решено 1/3, Ошибок 2, Время ожидания истекло','Решено 0/4']);
    assert.equal(await page.locator('#bench-panel-bars .am-bench-bar-label').first().textContent(),'Kotel Sample (PC, NInfer, Kotel Harness, 50 шагов)');
    assert.equal(await page.locator('#bench-panel-bars .am-bench-bar-val').count(),0);
    await page.selectOption('#bench-run-select','text-only',{force:true});
    assert.deepEqual(await page.locator('#bench-panel-bars .am-bench-group').first().locator('.am-bench-bar-label').allTextContents(),
      ['Kotel Orion High (llama.cpp)','Kotel Orion Medium (MacBook, MLX)']);
    await page.selectOption('#bench-run-select','labels',{force:true});
    const promptGroup=page.locator('#bench-panel-perf .am-bench-group').filter({hasText:'Скорость обработки контекста'});
    for(const mode of ['bars','perf']){
      await page.click('[data-bench-mode='+mode+']');
      if(mode==='perf')assert.equal(await promptGroup.locator('.am-bench-bar-val').first().innerText(),'350 ток/с');
      const group=page.locator('#bench-panel-'+mode+' .am-bench-group').first();
      const names=group.locator('.am-bench-bar-label');
      assert.deepEqual(await names.allTextContents(),labels);
      assert.deepEqual(await names.evaluateAll(nodes=>nodes.map(n=>n.title)),labels);
      await page.setViewportSize({width:1120,height:800});
      // The app dismisses a tooltip on scroll, including automatic scrolling by the driver.
      await names.nth(2).scrollIntoViewIfNeeded();
      await names.nth(2).evaluate(()=>new Promise(done=>requestAnimationFrame(()=>requestAnimationFrame(()=>done()))));
      await names.nth(2).hover();
      assert.equal(await page.locator('.am-button-tooltip:popover-open').innerText(),labels[2]);
      await page.mouse.move(1,1);
      await group.evaluate(n=>n.closest('.am-bench-scroll').scrollTop=0);
      for(const width of [1120,640,390]){
        await page.setViewportSize({width,height:800});
        // Let the shared gutter observer update the panel after a viewport change.
        await page.waitForFunction(mode=>{
          const panel=document.getElementById('bench-panel-'+mode);
          return panel.style.getPropertyValue('--am-gutter')===(panel.offsetWidth-panel.clientWidth)+'px';
        },mode);
        const legend=page.locator('#bench-legend .am-bench-legend-chip');
        assert.ok(await legend.evaluateAll(chips=>{
          const first=chips[0].getBoundingClientRect();
          return chips.length===4 && chips.every(chip=>{
            const box=chip.getBoundingClientRect();
            const count=chip.querySelector('.am-muted').getBoundingClientRect();
            return Math.abs(box.width-first.width)<=1 && box.height===first.height &&
              chip.scrollWidth<=chip.clientWidth+1 && Math.abs(box.right-count.right-13)<=1;
          });
        }),'aligned legend at '+width);
        if(width===1120){
          const long=legend.nth(2);
          assert.ok(await long.locator('.am-bench-model-name').evaluate(n=>n.scrollWidth>n.clientWidth && getComputedStyle(n).textOverflow==='ellipsis'));
          await long.hover();
          assert.equal(await page.locator('.am-button-tooltip:popover-open').innerText(),labels[2]);
          await page.mouse.move(1,1);
        }
        assert.ok(await names.evaluateAll(nodes=>nodes.every(n=>{
          const row=n.parentNode, track=row.querySelector('.am-bench-bar-track');
          return n.offsetHeight<=20 && getComputedStyle(n).textOverflow==='ellipsis' &&
            track.clientWidth>0 && track.offsetWidth+row.querySelector('.am-bench-bar-val').offsetWidth>n.clientWidth && row.scrollWidth<=row.clientWidth+1;
        })),mode+' layout at '+width);
        assert.ok(await names.nth(2).evaluate(n=>n.scrollWidth>n.clientWidth));
        const tracks=group.locator('.am-bench-bar-track');
        assert.equal(await tracks.evaluateAll(nodes=>new Set(nodes.map(n=>n.offsetWidth)).size),1);
        const geometry=()=>tracks.evaluateAll(nodes=>nodes.map(n=>[n.offsetLeft,n.offsetWidth]));
        const before=await geometry();
        if(width===1120){
          assert.ok(await names.first().evaluate(n=>n.offsetWidth/n.parentNode.offsetWidth>0.30 && n.offsetWidth/n.parentNode.offsetWidth<0.34));
          assert.ok(before[0][1]>465 && before[0][1]<530);
          if(mode==='bars')assert.ok(await tracks.nth(1).evaluate(n=>n.clientWidth===n.firstElementChild.clientWidth));
        }
        await page.selectOption('#bench-compare-select','tie',{force:true});
        const deltas=group.locator('.am-bench-delta');
        assert.deepEqual(await deltas.allTextContents(),mode==='bars'?['-25 п. п.']:['+111,1%','-9,5%']);
        assert.deepEqual(await geometry(),before,'comparison keeps the same scale');
        assert.ok(await deltas.evaluateAll(nodes=>nodes.every(n=>n.parentNode.scrollWidth<=n.parentNode.clientWidth+1)));
        if(process.env.SCREENSHOT_DIR && width===1120)await page.locator('#bench-dialog').screenshot({path:path.join(process.env.SCREENSHOT_DIR,engine+'-'+mode+'-comparison.png')});
        await page.selectOption('#bench-compare-select','',{force:true});
        assert.deepEqual(await geometry(),before);
        if(process.env.SCREENSHOT_DIR)await page.locator('#bench-dialog').screenshot({path:path.join(process.env.SCREENSHOT_DIR,engine+'-'+mode+'-'+width+'.png')});
      }
      await page.setViewportSize(benchSize);
    }
    await page.click('[data-bench-mode=bars]');
    await page.selectOption('#bench-run-select','different-leaders',{force:true});
    const numberColors=()=>page.locator('.am-bench-summary-val').evaluateAll(ns=>ns.map(n=>getComputedStyle(n).color));
    const leaders=await seriesColors();
    assert.equal((await numberColors())[0],leaders[1]);
    assert.equal((await numberColors())[3],leaders[0]);
    await cardPadding('.am-bench-summary-card');
    assert.equal(await page.locator('.am-bench-summary-val').first().evaluate(n=>getComputedStyle(n).fontWeight),'600');
    await page.click('[data-bench-mode=perf]');
    await cardPadding('#bench-panel-perf .am-bench-chart-card');
    assert.deepEqual(await page.locator('#bench-panel-perf .am-bench-group').first().locator('.am-bench-bar-val')
      .evaluateAll(ns=>ns.map(n=>getComputedStyle(n).color)),leaders);
    await page.click('[data-bench-mode=bars]');
    await page.click('.am-bench-legend-chip:first-child');
    assert.equal(await page.locator('.am-bench-legend-chip').first().getAttribute('aria-pressed'),'false');
    assert.equal((await numberColors())[3],leaders[1]);
    await page.click('.am-bench-legend-chip:first-child');
    assert.equal(await page.locator('.am-bench-legend-chip').first().getAttribute('aria-pressed'),'true');
    await page.selectOption('#bench-run-select','tie',{force:true});
    const cards=page.locator('.am-bench-summary-card');
    assert.match(await cards.first().innerText(),/Одинаковый результат/);
    assert.match(await cards.nth(3).innerText(),/Нет данных/);
    const neutral=await numberColors();
    assert.ok(!leaders.includes(neutral[0]));
    assert.equal(neutral[0],neutral[3]);
    assert.deepEqual(legacyReads,['legacy']);
    await page.click('.am-bench-legend-chip:first-child');
    await page.selectOption('#bench-run-select',runs[0].id,{force:true});
    assert.equal(await page.locator('.am-bench-legend-chip[data-muted]').count(),0);
    await page.click('#bench-rerun-btn');
    await page.click('#bench-cancel-btn');
    await page.click('#bench-close');
    await page.locator('#notice-cards').getByText('Бенчмарк остановлен').waitFor();
    assert.doesNotMatch(await page.innerText('#notices'),/Остановка бенчмарка/);
    assert.equal(cancelled,1);
    assert.equal(started,3);
    await page.click('#bench-open');
    await page.click('[data-bench-mode=history]');
    const pick=peer=>page.selectOption('#bench-source',peer,{force:true});
    const reportList=page.locator('#bench-panel-history');
    const source=page.locator('#bench-source-wrap');
    assert.equal(await page.locator('#bench-source option[value=""]').textContent(),'Рабочая станция');
    await source.waitFor();
    assert.deepEqual(sharedReads,[],'the local history never requests other computers');
    await pick('peer-2');
    await reportList.locator('.am-activity-mark').waitFor();
    assert.equal(await page.locator('#bench-new-btn').isVisible(),false);
    assert.equal(await page.locator('#bench-delete-btn').isVisible(),false);
    releaseReport();
    await reportList.getByText('Первый замер',{exact:true}).waitFor();
    await reportList.getByRole('button',{name:'Показать ещё'}).click();
    await reportList.getByText('Второй замер',{exact:true}).waitFor();
    assert.deepEqual(sharedReads,[null,'r1']);
    assert.equal(await reportList.getByRole('button',{name:'Повторить'}).count(),0);
    assert.equal(await reportList.locator('.am-bench-run-row').count(),2);
    await reportList.getByRole('button',{name:'Открыть'}).first().click();
    await page.locator('#bench-panel-bars .am-bench-status[data-kind=warning] .am-notice-icon').waitFor();
    assert.match(await page.innerText('#bench-panel-bars'),/Попытки — 2 \/ 2 примерно за 38 с/);
    assert.match(await page.innerText('#bench-panel-bars'),/Весь прогон — 4 \/ 4 за 1 мин 20 с/);
    assert.equal(await page.locator('#bench-rerun-btn').isVisible(),false);
    assert.deepEqual(legacyReads,['legacy'],'shared summaries must never fetch local trials');
    assert.deepEqual(await reasons().allTextContents(),['Не удалось выполнить задание','Не удалось выполнить задание']);
    if(process.env.SCREENSHOT_DIR)await page.locator('#bench-dialog').screenshot({path:path.join(process.env.SCREENSHOT_DIR,engine+'-reports.png')});
    await page.click('[data-bench-mode=perf]');
    await page.locator('#bench-panel-perf').waitFor();
    assert.equal(await page.locator('#bench-panel-perf .am-bench-bar-val').first().innerText(),'42 ток/с');
    assert.deepEqual(await promptGroup.locator('.am-bench-bar-val').allTextContents(),['—','—']);
    assert.equal(await promptGroup.locator('.am-bench-bar-fill').first().evaluate(n=>n.style.width),'0%');
    await pick('');
    await page.locator('#bench-new-btn').waitFor();
    networkFailure=true;
    await pick('peer-2');
    await page.locator('#bench-panel-perf [data-kind=warning] .am-notice-icon').waitFor();
    networkFailure=false;
    await page.locator('#bench-panel-perf').getByRole('button',{name:'Повторить'}).click();
    await page.locator('#bench-run-select option[value=r1]').waitFor({state:'attached'});
    await page.click('#bench-close');
    const office='Рабочая станция';
    const laptop='Ноутбук отдела разработки и тестирования';
    const sampleModel='Qwen3-Next-80B-A3B-Instruct-LongContext-Q4_K_M';
    createFixture={
      runs:[{...completed,id:'create'}],
      computers:[{peer:'away',name:laptop},{peer:'studio',name:'Студия'},{peer:'empty',name:'Офис'}],
      participants:[
        ...['high','low','medium'].map(level=>({id:'luna-'+level,provider:'codex',computer:office,model:'gpt-6-luna[effort='+level+']',
          label:'Codex gpt-6-luna[effort='+level+']',available:true,choice:{group:'codex:luna',name:'gpt-6-luna',level,additional:level!=='high'}})),
        ...['Low','Medium','High'].map(effort=>({id:effort,computer:office,label:'Orion '+effort+' (llama.cpp)',
          provider:'local',choice:{group:'local:ep',name:'Orion',level:effort},work:{max_steps:50},sub:office+', llama.cpp',local:true,engine:'llama.cpp',available:true})),
        ...['high','low','medium','xhigh','max'].map(level=>({id:'sol-'+level,computer:office,model:'gpt-6.2-sol[effort='+level+']',
          label:'Codex gpt-6.2-sol[effort='+level+']',provider:'codex',available:true,choice:{group:'codex:sol',name:'gpt-6.2-sol',level,additional:level!=='high'}})),
        {id:'runner',computer:office,label:'Orion (OpenCode)',provider:'local',
          choice:{group:'local:ep',name:'Orion',runner:'OpenCode'},local:true,engine:'llama.cpp',harness:'opencode',harness_version:'1.2.3',available:true},
        {id:'plain',computer:office,label:'Qwen 3 (llama.cpp)',provider:'local',choice:{group:'local:plain',name:'Qwen 3'},
          local:true,engine:'llama.cpp',available:true},
        {id:'offline',computer:laptop,provider:'local',choice:{peer:'away',group:'netlocal:away:sample',level:'Medium',name:sampleModel},local:true,label:sampleModel+' Medium (MLX)',engine:'MLX',sub:laptop+', MLX',
          available:false,unavailable_reason:'компьютер не в сети'},
        {id:'netlocal:studio:ep:high',computer:'Студия',label:sampleModel+' High (MLX)',sub:'Студия, MLX',local:true,engine:'MLX',available:true}
      ],
      categories:[{id:'all'},{id:'coding',label:'Программирование'},{id:'agents',label:'Агенты и MCP'},
        {id:'reasoning',label:'Рассуждение'},{id:'kotel',label:'Свои (Kotel)'},{id:'empty',label:'Пусто'}],
      catalog:[
        ['coding','Исправление кода'],['coding','Проверка изменений в нескольких файлах проекта'],['coding','Разбор журналов'],['coding','Объединение интервалов'],
        ['agents','Возврат заказа'],['agents','План вызовов MCP'],['agents','Поиск в журнале'],['agents','Формат документа'],
        ['reasoning','Преобразование матрицы'],['reasoning','Размер контекста'],['reasoning','Расписание задач'],
        ['kotel','Очередь FIFO'],['kotel','Диагностика'],['kotel','План реализации'],['kotel','Ревью кода'],['kotel','Конфигурация']
      ].map(([category,name],i)=>({id:String(i),name,category}))
    };
    await page.click('#bench-open');
    await page.locator('#bench-new-btn').waitFor();
    assert.equal(await page.locator('#bench-source').inputValue(),'');
    assert.equal(await page.locator('#bench-run-select option[value=r1]').count(),0);
    assert.equal(started,3);
    assert.equal(cancelled,1);
    const create=page.locator('#bench-create-dialog');
    const choices=page.locator('#bench-create-participants');
    await page.locator('#bench-run-select option[value=create]').waitFor({state:'attached'});
    await page.click('#bench-new-btn');
    const note=create.locator('#bench-create-note');
    const summary=create.locator('#bench-create-summary');
    const autoTitle='Codex Luna 6 High и Kotel Orion Low — 16 заданий';
    assert.equal(await note.inputValue(),autoTitle);
    const computer=page.getByRole('button',{name:'Компьютер для бенчмарка'});
    const pickComputer=async name=>{
      await computer.click();
      await page.locator('#bench-create-computer-menu').getByRole('option',{name,exact:true}).click();
      assert.equal(await computer.innerText(),name);
    };
    assert.equal(await create.locator('.am-bench-field-head > span').first().innerText(),'Компьютеры');
    assert.equal(await computer.innerText(),'Все');
    assert.deepEqual(await page.locator('#bench-create-computer option').allTextContents(),['Все',office,laptop,'Студия','Офис']);
    assert.equal(await choices.locator('.am-bench-choice-group').count(),3);
    await pickComputer(office);
    assert.equal(await choices.locator('.am-bench-choice-group').count(),1);
    assert.equal(await choices.getByText(sampleModel,{exact:false}).count(),0);
    await computer.click();
    if(process.env.SCREENSHOT_DIR)await create.screenshot({path:path.join(process.env.SCREENSHOT_DIR,engine+'-computers.png')});
    await page.locator('#bench-create-computer-menu').getByRole('option',{name:'Все',exact:true}).click();
    assert.equal(await choices.locator('.am-bench-choice-group').count(),3);
    const remoteChoice=createFixture.participants.at(-1);
    const remoteToggle=choices.locator('button[value="netlocal:studio:ep:high"]');
    const modelsChanged=()=>page.evaluate(()=>window.dispatchEvent(new Event('kotel-local-models-changed')));
    await remoteToggle.click();
    remoteChoice.available=false;
    remoteChoice.unavailable_reason='Модель загружена. Нет доступа через «Мою сеть»';
    await modelsChanged();
    const accessHint=choices.getByText('Модель загружена. Включите доступ «Моя сеть» на Студия');
    await accessHint.waitFor();
    assert.ok(await remoteToggle.isDisabled());
    assert.equal(await remoteToggle.isChecked(),false);
    remoteChoice.available=true;
    await modelsChanged();
    await accessHint.waitFor({state:'detached'});
    assert.equal(await remoteToggle.isDisabled(),false);
    assert.equal(await remoteToggle.isChecked(),false);
    assert.equal(await note.inputValue(),autoTitle);
    const groupIcons=await choices.locator('.am-bench-choice-group-title > svg path').evaluateAll(paths=>paths.map(p=>p.getAttribute('d')));
    assert.ok(await choices.locator('.am-bench-choice-group-title > svg').evaluateAll(icons=>
      icons.every(icon=>icon.getBoundingClientRect().width===parseFloat(getComputedStyle(icon).getPropertyValue('--am-computer-icon-size')))));
    const machinePath=await page.evaluate(()=>window.__kotelLocalAPI.computerIcon().querySelector('path').getAttribute('d'));
    assert.deepEqual(groupIcons,Array(3).fill(machinePath));
    const variants=prefix=>choices.locator('.am-bench-model-name').filter({hasText:prefix}).allTextContents();
    assert.deepEqual(await variants('Codex Luna'),['Low','Medium','High'].map(level=>'Codex Luna 6 '+level));
    assert.deepEqual(await variants('Codex Sol'),['Low','Medium','High','Extra High','Max'].map(level=>'Codex Sol 6.2 '+level));
    const low=choices.getByRole('switch',{name:'Codex Luna 6 Low',exact:true});
    const extra=choices.getByRole('switch',{name:'Codex Sol 6.2 Extra High',exact:true});
    assert.equal(await choices.getByRole('switch',{name:'Codex Luna 6 High'}).isChecked(),true);
    assert.equal(await low.isChecked(),false);
    assert.match(await low.getAttribute('title'),/Дополнительный уровень/);
    const suite=page.locator('#bench-create-suites .am-bench-choice-row').first();
    const profile=create.locator('.am-bench-profile-option');
    assert.equal(await profile.getByRole('switch',{name:'Сохранить как профиль для повторного запуска'}).isChecked(),true);
    const modelRows=choices.locator('.am-bench-choice-row');
    for(const row of [suite,profile,modelRows.first(),modelRows.filter({hasText:'Kotel Qwen 3'})]){
      await page.mouse.move(2,2);
      const control=row.getByRole('switch');
      const colors=()=>row.evaluate(async n=>{
        const button=n.querySelector('button');
        await Promise.all(button.getAnimations().map(a=>a.finished));
        return [getComputedStyle(n).backgroundColor,getComputedStyle(button).backgroundColor];
      });
      const rest=await colors();
      await row.locator('span').first().hover();
      assert.deepEqual(await colors(),rest,'hovering a label leaves its switch unchanged');
      const box=await control.boundingBox();
      await page.mouse.move(box.x-4,box.y+10);
      assert.deepEqual(await colors(),rest,'the gap is outside the hover target');
      await control.hover();
      const hover=await colors();
      assert.equal(hover[0],rest[0],'hover leaves the row unchanged');
      assert.notEqual(hover[1],rest[1],'direct hover lights up the switch');
    }
    await low.click();
    assert.equal(await choices.locator('[value^="luna-"][aria-checked=true]').count(),2);
    await page.mouse.move(2,2);
    await low.press('Space');
    assert.equal(await low.isChecked(),false);
    // Shared switches brighten on keyboard focus, just as they do on direct hover.
    assert.ok(await low.evaluate(n=>n.matches(':focus-visible') && !n.matches(':hover')));
    const trackColor=()=>low.evaluate(async n=>{
      await Promise.all(n.getAnimations().map(a=>a.finished));
      return getComputedStyle(n).backgroundColor;
    });
    const focusedColor=await trackColor();
    await low.press('Tab');
    assert.equal(await low.evaluate(n=>n.matches(':focus-visible')),false);
    assert.notEqual(await trackColor(),focusedColor);
    assert.equal(await choices.locator('[value^="sol-"][aria-checked=true]').count(),0);
    const sections=['Программирование','Агенты и MCP','Рассуждение','Kotel'];
    assert.deepEqual(await page.locator('#bench-create-suites [role=group]').evaluateAll(groups=>groups.map(n=>n.getAttribute('aria-label'))),sections);
    assert.deepEqual(await page.locator('#bench-create-preset option').allTextContents(),['Все',...sections]);
    assert.equal(await summary.innerText(),'Проверим 2 модели на 16 бенчмарках');
    assert.equal((await choices.innerText()).split(office).length,2);
    assert.equal(await choices.locator('[role=switch][aria-checked=true]').count(),2);
    assert.equal(await choices.locator('button[value=runner]').isChecked(),false);
    const runnerOption=choices.getByRole('switch',{name:/Kotel Orion.*OpenCode/});
    assert.equal(await runnerOption.getAttribute('title'),'Kotel не задаёт уровень для этого запуска');
    assert.equal(await choices.locator('.am-provider-icon').count(),0);
    assert.deepEqual(await variants('Kotel Orion'),[
      ...['Low','Medium','High'].map(level=>'Kotel Orion '+level+' (llama.cpp, Kotel Harness, 50 шагов)'),
      'Kotel Orion (llama.cpp, OpenCode 1.2.3)']);
    assert.deepEqual(await variants('Kotel Qwen 3'),['Kotel Qwen 3 (llama.cpp, Kotel Harness)']);
    await choices.evaluate(n=>n.scrollTop=0);
    assert.equal(await choices.locator('button[value=offline]').isDisabled(),true);
    assert.equal(await choices.locator('[data-kind=warning] .am-notice-icon').count(),1);
    await page.mouse.move(1,1);
    for(const [width,height] of [[1120,800],[780,650],[640,670],[390,720]]){
      await page.setViewportSize({width,height});
      // The shared observer applies the measured scrollbar width on the next frame.
      await page.waitForFunction(()=>[...document.querySelectorAll('.am-bench-participants')].every(n=>{
        const style=getComputedStyle(n);
        const gutter=n.offsetWidth-n.clientWidth-parseFloat(style.borderLeftWidth)-parseFloat(style.borderRightWidth);
        return n.style.getPropertyValue('--am-gutter')===gutter+'px';
      }));
      const layout=await create.evaluate(dialog=>{
        const cards=[...dialog.querySelectorAll('.am-bench-participants')];
        const [left,right]=cards.map(n=>n.getBoundingClientRect());
        const start=dialog.querySelector('#bench-create-start').getBoundingClientRect();
        const rows=[...dialog.querySelectorAll('.am-bench-choice-row')];
        const button=n=>n.querySelector('[role=switch]').getBoundingClientRect();
        const profile=dialog.querySelector('.am-bench-profile-option');
        const label=profile.querySelector('span').getBoundingClientRect();
        const settings=profile.closest('.am-bench-options');
        const card=settings.getBoundingClientRect();
        const computers=cards[0].parentElement.getBoundingClientRect();
        const list=cards[1].parentElement.getBoundingClientRect();
        const input=dialog.querySelector('#bench-create-note').getBoundingClientRect();
        const title=dialog.querySelector('label[for=bench-create-note] span').getBoundingClientRect();
        const [computerFilter,suiteFilter]=[...dialog.querySelectorAll('.am-bench-field-head:has(#bench-create-computer,#bench-create-preset) .am-select-trigger')].map(n=>n.getBoundingClientRect());
        const firstModel=cards[0].querySelector('.am-bench-choice-row').getBoundingClientRect();
        return {
          compact:[...dialog.querySelectorAll('.am-bench-model-name')].every(n=>n.offsetHeight===20 &&
            (n.parentNode.querySelector(':disabled') || n.parentNode.offsetHeight===28)),
          headerSpacing:[computers.top-computerFilter.bottom,list.top-suiteFilter.bottom,computerFilter.top-input.bottom]
            .every(gap=>Math.abs(gap-12)<=1),
          noteInline:input.left>title.right && Math.abs(input.top+input.height/2-title.top-title.height/2)<=1 &&
            Math.abs(title.left-computers.left)<=1 && Math.abs(input.right-computers.right)<=1 && input.width>100 &&
            Math.abs(input.left-computerFilter.left)<=1 && Math.abs(input.width-computerFilter.width)<=1 &&
            Math.abs(suiteFilter.width-input.width)<=1 && Math.abs(suiteFilter.right-list.right)<=1 &&
            (computers.width<400 || Math.abs(input.width-224)<=1),
          profileAligned:settings.matches('.am-card') && Math.abs(card.right-computers.right)<=1 &&
            Math.abs(card.left-computers.left)<=1 && Math.abs(card.top-list.bottom-16)<=1 && label.left>=card.left+16 &&
            Math.abs(button(profile).right-button(rows[0]).right)<=1 &&
            Math.abs(label.left-firstModel.left)<=1 && button(profile).left-label.right>=7 && label.height<=40,
          rightAligned:rows.every(n=>{
            const box=button(n),heading=n.firstElementChild.getBoundingClientRect();
            return Math.abs(box.right-n.getBoundingClientRect().right)<=1 && box.left>heading.right &&
              Math.abs(box.top+box.height/2-heading.top-heading.height/2)<=1;
          }),
          scrollClear:cards.every(n=>{
            const edge=n.getBoundingClientRect(),border=n.parentElement.getBoundingClientRect();
            const radius=parseFloat(getComputedStyle(n.parentElement).borderTopRightRadius);
            return edge.top-border.top>=radius && border.bottom-edge.bottom>=radius;
          }),
          separate:rows.every(n=>n.querySelectorAll('[role=switch]').length===1),
          fits:[dialog,dialog.querySelector('.am-dialog-body'),profile,...cards,...rows].every(n=>n.scrollWidth<=n.clientWidth+1),
          insets:cards.every(n=>{
            const edge=n.getBoundingClientRect(),group=n.firstElementChild.getBoundingClientRect();
            return Math.abs((group.left-edge.left)-(edge.right-group.right))<=1;
          }),
          aligned:innerWidth>760?Math.abs(left.y-right.y)<1 && Math.abs(left.bottom-right.bottom)<1:right.top>left.bottom,
          visible:start.bottom<=innerHeight && start.right<=innerWidth,
          switches:!dialog.querySelector('input[type=checkbox],.am-checkbox') &&
            [...dialog.querySelectorAll('[role=switch]')].every(n=>n.matches('button.am-switch') && n.offsetWidth===36 && n.offsetHeight===20)
        };
      });
      assert.deepEqual(layout,{compact:true,headerSpacing:true,noteInline:true,profileAligned:true,rightAligned:true,scrollClear:true,separate:true,fits:true,insets:true,aligned:true,visible:true,switches:true},width+'px '+JSON.stringify(layout));
      if(process.env.SCREENSHOT_DIR)await create.screenshot({path:path.join(process.env.SCREENSHOT_DIR,engine+'-create-'+width+'.png')});
    }
    await choices.getByRole('group',{name:'Студия'}).getByRole('switch').click();
    const preset=page.getByRole('button',{name:'Набор бенчмарков'});
    const chooseSet=async name=>{
      await preset.click();
      const menu=await page.locator('#bench-create-preset-menu').boundingBox();
      const trigger=await preset.boundingBox();
      assert.ok(Math.abs(menu.x+menu.width-trigger.x-trigger.width)<=1);
      await page.locator('#bench-create-preset-menu').getByRole('option',{name,exact:true}).click();
      assert.equal(await preset.innerText(),name);
    };
    assert.equal(await preset.innerText(),'Все');
    await page.locator('#bench-create-suites [role=switch]').first().click();
    assert.equal(await preset.innerText(),'Свой набор');
    assert.equal(await summary.innerText(),'Проверим 3 модели на 15 бенчмарках');
    assert.equal(await note.inputValue(),'Codex Luna 6 High, Kotel Orion Low и ещё 1 — 15 заданий');
    await chooseSet('Все');
    assert.equal(await summary.innerText(),'Проверим 3 модели на 16 бенчмарках');
    for (const [index,name] of sections.entries()) {
      await chooseSet(name);
      assert.ok((await note.inputValue()).endsWith(' — '+name));
      const selected=await page.locator('#bench-create-suites [role=switch][aria-checked=true]').evaluateAll(rows=>rows.map(n=>n.dataset.cat));
      assert.deepEqual(selected,Array([4,4,3,5][index]).fill(['coding','agents','reasoning','kotel'][index]));
    }
    await note.fill('Моё название');
    await pickComputer('Студия');
    assert.equal(await note.inputValue(),'Моё название');
    await chooseSet('Рассуждение');
    assert.equal(await note.inputValue(),'Моё название');
    await note.fill('');
    const reasoning=create.locator('#bench-create-suites [role=switch][data-cat=reasoning]');
    await reasoning.nth(0).click();
    await reasoning.nth(1).click();
    assert.ok((await note.inputValue()).endsWith(' — Расписание задач'));
    assert.equal(await summary.innerText(),'Проверим 1 модель на 1 бенчмарке');
    await reasoning.nth(2).click();
    assert.equal(await summary.innerText(),'Выберите хотя бы одно задание');
    assert.equal(await page.locator('#bench-create-start').isDisabled(),true);
    await chooseSet('Kotel');
    assert.equal(await note.inputValue(),'Kotel '+sampleModel+' High — Kotel');
    const legacyRow=choices.locator('.am-bench-choice-row');
    const fullName='Kotel '+sampleModel+' High (MLX, Kotel Harness)';
    const legacyName=legacyRow.locator('.am-bench-model-name');
    assert.equal(await legacyName.getAttribute('title'),fullName);
    assert.ok(await legacyName.evaluate(n=>n.scrollWidth>n.clientWidth));
    await legacyName.hover();
    assert.equal(await page.locator('.am-button-tooltip:popover-open').innerText(),fullName);
    await page.mouse.move(1,1);
    assert.equal(await legacyRow.getByRole('switch').count(),1);
    assert.deepEqual(await choices.locator('[role=switch][aria-checked=true]').evaluateAll(rows=>rows.map(n=>n.value)),['netlocal:studio:ep:high']);
    assert.equal(await preset.innerText(),'Kotel');
    await pickComputer('Офис');
    assert.equal(await choices.getByRole('switch').count(),0);
    assert.equal(await summary.innerText(),'Выберите модель');
    assert.equal(await note.inputValue(),'');
    assert.equal(await page.locator('#bench-create-start').isDisabled(),true);
    await pickComputer(laptop);
    assert.equal(await choices.locator('[role=switch]:disabled').count(),1);
    assert.equal(await page.locator('#bench-create-start').isDisabled(),true);
    await page.evaluate(()=>window.__kotelLocalAPI.showNotice('Готово','good'));
    await page.waitForFunction(()=>{
      const close=document.querySelector('#bench-create-close'), r=close.getBoundingClientRect();
      return close.contains(document.elementFromPoint(r.x+r.width/2,r.y+r.height/2));
    });
    await page.click('#bench-create-cancel');
    assert.equal(started,3);
    // The upper-right toast can cover the New button in the underlying window.
    await page.locator('#toasts [data-toast="notice"] .am-close-x').click();
    await page.locator('#toasts [data-toast="notice"]').waitFor({state:'hidden'});
    await page.setViewportSize({width:1120,height:800});
    await page.click('#bench-new-btn');
    assert.equal(await preset.innerText(),'Все');
    assert.equal(await computer.innerText(),'Все');
    await pickComputer(office);
    await low.click();
    const orionLow=choices.locator('button[value=Low]');
    await orionLow.click();
    assert.equal(await summary.innerText(),'Проверим 2 варианта одной модели на 16 бенчмарках');
    await orionLow.click();
    await pickComputer('Все');
    await choices.getByRole('group',{name:'Студия'}).getByRole('switch').click();
    assert.equal(await choices.locator('[role=switch][aria-checked=true]').count(),4);
    await pickComputer(office);
    assert.equal(await choices.locator('[role=switch][aria-checked=true]').count(),3);
    await extra.click();
    assert.equal(await choices.getByText('Включить в замер').count(),0);
    await runnerOption.click();
    assert.equal(await runnerOption.isChecked(),true);
    assert.equal(await summary.innerText(),'Проверим 5 вариантов моделей на 16 бенчмарках');
    await runnerOption.click();
    assert.equal(await runnerOption.isChecked(),false);
    assert.equal(await summary.innerText(),'Проверим 4 варианта моделей на 16 бенчмарках');
    assert.equal(await note.inputValue(),'Codex Luna 6 Low, Codex Luna 6 High и ещё 2 — 16 заданий');
    await note.fill('Сравнение режимов');
    await profile.getByRole('switch').click();
    const [launch]=await Promise.all([
      page.waitForRequest(req=>new URL(req.url()).pathname==='/api/benchmarks/start'),
      page.click('#bench-create-start')
    ]);
    assert.equal(launch.postDataJSON().profile_name,'Сравнение режимов');
    assert.equal(launch.postDataJSON().note,'Сравнение режимов');
    assert.equal(launch.postDataJSON().save_profile,false);
    assert.deepEqual(launch.postDataJSON().participant_ids,['luna-low','luna-high','Low','sol-xhigh']);
    assert.deepEqual(launch.postDataJSON().benchmark_ids,createFixture.catalog.map(b=>b.id));
    await page.click('#bench-close');
    createFixture.categories = [{id:'all'}, {id:'crux',label:'Понимание кода'}, {id:'bfcl',label:'Вызов функций'},
      {id:'bbh',label:'Логика и язык'}, {id:'arc2',label:'Визуальные закономерности'}];
    createFixture.catalog = [['crux','CRUXEval-O',800],['bfcl','BFCL v4 (Python)',1000],['bbh','BIG-Bench Hard',6511],['arc2','ARC-AGI-2',120]]
      .map(([id,name,count])=>({id,category:id,name,count,desc:id==='crux'?'Предсказание результата Python':'Логика, язык и арифметика'}));
    createFixture.runs = [{...completed,id:'public',grader_version:4,benchmarks:['crux','bbh'],task_limit:-1,repeats:2,
      elapsed_ms:3784000,suite_timings:{crux:{elapsed_ms:63000,trials:1600},bbh:{elapsed_ms:3720000,trials:13022}},
      counts:{crux:800,bbh:6511},scores:{crux:{a:0},bbh:{a:100}},
      outcomes:{crux:{a:{scored:1600,solved:0,stable:0,any_pass:0}},bbh:{a:{scored:13022,solved:13022,stable:6511,any_pass:6511}}}}];
    await page.setViewportSize({width:1120,height:825});
    await page.click('#settings-open');
    await page.click('.am-settings-nav [data-tab=datasets]');
    const gear=page.locator('#dataset-list [data-action=settings]');
    await gear.first().waitFor();
    const datasets=page.locator('#dataset-list');
    assert.deepEqual(await page.locator('.am-settings-nav > [data-tab]').evaluateAll(tabs=>tabs.slice(-7).map(t=>t.dataset.tab)),
      ['project','server','agents','models','harness','permissions','datasets']);
    assert.doesNotMatch(await datasets.innerText(),/[·•]/);
    assert.equal(await datasets.locator('#pack-hle').innerText(),'Установлен, 5a81a4c7');
    assert.match(await datasets.locator('#pack-gpqa').innerText(),/^Не установлен, 12345678, /);
    assert.equal(await datasets.locator('.am-access-note').last().innerText(),'Встроен, 6ea57973');
    assert.equal(await datasets.locator('.am-access-note').last().getAttribute('title'),'6ea57973c7a6097f');
    const hintGap=await page.locator('#dataset-list .am-access-text').first().evaluate(details=>
      details.lastElementChild.getBoundingClientRect().top-details.firstElementChild.getBoundingClientRect().bottom);
    assert.equal(hintGap,4);
    if (process.env.BENCH_PREVIEW) await page.locator('#toasts').waitFor({state:'hidden',timeout:11000});
    if (process.env.BENCH_PREVIEW) await page.locator('#settings-dialog').screenshot({path:process.env.BENCH_PREVIEW+'.settings.png'});
    await gear.last().click();
    assert.ok(await page.locator('#dataset-judge-fields').isHidden());
    assert.equal(await page.locator('#dataset-file-hint').innerText(),'gpqa_diamond.csv, 12345678');
    await page.locator('#dataset-file').setInputFiles({name:'gpqa_diamond.csv',mimeType:'text/csv',buffer:Buffer.from('example')});
    assert.equal(await page.locator('#dataset-download').innerText(),'Установить');
    await page.click('#dataset-cancel');
    await gear.last().click();
    await page.fill('#dataset-token','fixture');
    await page.click('#dataset-download');
    const stopPack=datasets.locator('[data-action=cancel]');
    await datasets.locator('#pack-gpqa[aria-valuenow="50"]').waitFor();
    await checkDownload(stopPack);
    await stopPack.click();
    await stopPack.waitFor({state:'detached'});
    await gear.first().click();
    const dialog=page.locator('#dataset-dialog');
    await dialog.waitFor();
    assert.ok(await dialog.locator('#dataset-download-fields').isHidden());
    await dialog.locator('#dataset-judge-fields .am-select-trigger').last().click();
    await page.locator('.am-model-group-title:visible').filter({hasText:'Codex'}).first().waitFor();
    if (process.env.BENCH_PREVIEW) await page.screenshot({path:process.env.BENCH_PREVIEW+'.judge.png'});
    await page.keyboard.press('Escape');
    const rowGaps=container=>container.evaluate(host=>{
      const [one,two]=[...host.querySelectorAll(':scope > .am-setting-row')].filter(row=>row.offsetHeight);
      return [two.getBoundingClientRect().top-one.getBoundingClientRect().bottom,parseFloat(getComputedStyle(two).paddingTop)];
    });
    const settingsGaps=await rowGaps(dialog.locator('#dataset-judge-fields'));
    assert.deepEqual(settingsGaps,[12,12]);
    const pickJudgeComputer=async value=>page.locator('#dataset-computer').evaluate((n,v)=>{n.value=v;n.dispatchEvent(new Event('change'));},value);
    await pickJudgeComputer('away');
    assert.equal(await page.locator('#dataset-judge option[value=offline]').isDisabled(),true);
    await pickJudgeComputer('studio');
    await dialog.locator('#dataset-judge-fields .am-select-trigger').last().click();
    await page.locator('.am-select-option:visible').filter({hasText:'Qwen3-Next'}).first().click();
    await page.click('#dataset-download');
    await dialog.waitFor({state:'hidden'});
    assert.equal(createFixture.judge_id,'netlocal:studio:ep:high');
    await gear.first().click();
    await dialog.waitFor();
    assert.equal(await page.locator('#dataset-computer').inputValue(),'studio');
    assert.equal(await page.locator('#dataset-judge').inputValue(),createFixture.judge_id);
    await page.click('#dataset-cancel');
    await page.click('#settings-close');
    await page.click('#bench-open');
    await page.locator('#bench-run-select option[value=public]').waitFor({state:'attached'});
    await page.click('[data-bench-mode=bars]');
    assert.match(await page.locator('.am-bench-summary-val').first().innerText(),/50\s*%/);
    assert.equal(await page.locator('#bench-panel-bars .am-bench-status').count(),0);
    const heading=page.locator('#bench-panel-bars .am-bench-group-name').first();
    assert.equal(await heading.innerText(),'CRUXEval-O (Предсказание результата Python)');
    assert.equal(await page.locator('#bench-panel-bars .am-bench-task-count').first().innerText(),'800 заданий');
    for (const width of [760,1120]) {
      await page.setViewportSize({width,height:825});
      assert.ok(await heading.evaluate(node=>{
        const title=getComputedStyle(node), description=getComputedStyle(node.querySelector('.am-muted'));
        const count=node.nextElementSibling, row=node.parentElement;
        return ['fontFamily','fontSize','fontWeight','lineHeight'].every(key=>title[key]===description[key] && title[key]===getComputedStyle(count)[key])
          && Math.abs(count.getBoundingClientRect().right-row.getBoundingClientRect().right)<1
          && node.getBoundingClientRect().right<count.getBoundingClientRect().left
          && row.scrollWidth<=row.clientWidth+1;
      }));
    }
    assert.match(await page.innerText('#bench-panel-bars'),/Попытки — 1600 \/ 1600 за 1 мин 3 с/);
    assert.match(await page.innerText('#bench-panel-bars'),/Весь прогон — 14622 \/ 14622 за 1 ч 3 мин 4 с/);
    if(process.env.SCREENSHOT_DIR)await page.locator('#bench-dialog').screenshot({path:path.join(process.env.SCREENSHOT_DIR,engine+'-totals.png')});
    await page.click('[data-bench-mode=history]');
    assert.match(await page.innerText('#bench-panel-history'),/1 ч 3 мин 4 с/);
    await page.locator('#bench-panel-history').getByRole('button',{name:'Задания'}).click();
    await page.locator('.am-bench-trial summary').click();
    assert.match(await page.locator('.am-bench-trial summary').innerText(),/3[,.]25 с/);
    assert.match(await page.locator('.am-bench-trial').innerText(),/Время исполнителя 2 с/);
    assert.match(await page.locator('.am-bench-trial').innerText(),/f\(5\)/);
    const viewportBeforeTrial=page.viewportSize();
    for(const width of [760,1300]){
      await page.setViewportSize({...viewportBeforeTrial,width});
      const trial=page.locator('.am-bench-run-row .am-bench-trial[open]');
      assert.match(await trial.innerText(),/return y/);
      assert.ok(await trial.evaluate(node=>[node,...node.querySelectorAll('.am-bench-question'),node.closest('.am-bench-run-row')]
        .every(el=>el.scrollWidth<=el.clientWidth+1)));
    }
    await page.setViewportSize(viewportBeforeTrial);
    await page.locator('#bench-panel-history .am-bench-chart-card button').last().click();
    const failedTrials = page.locator('.am-bench-trial');
    const missingFile = failedTrials.filter({hasText:'case_50'});
    await missingFile.locator('summary').waitFor();
    assert.match(await missingFile.locator('summary').innerText(),/2 с/);
    await missingFile.locator('summary').click();
    assert.match(await missingFile.innerText(),/Агент ответил в чате, но не создал файл answer\.json/);
    assert.doesNotMatch(await missingFile.innerText(),/Статистика шагов/);
    const stopped = failedTrials.filter({hasText:'stopped'});
    await stopped.locator('summary').click();
    assert.match(await stopped.innerText(),/Шагов —, Ввод —, Вывод —/);
    assert.match(await stopped.innerText(),/Статистика шагов и токенов может быть неполной/);
    for (const [id,note] of [['live_stream','К концу задания ответ модели пришёл не полностью. Файл answer.json не найден'],['late_file','После остановки найден файл answer.json. Ответ не проверялся'],['no_file','После остановки файл answer.json не найден']]) {
      const row = failedTrials.filter({hasText:id});
      assert.match(await row.locator('summary').innerText(),/Время истекло/);
      await row.locator('summary').click();
      assert.match(await row.innerText(),/Шагов 2, Ввод 100, Вывод 10/);
      assert.match(await row.innerText(),/Статистика шагов и токенов может быть неполной/);
      assert.ok((await row.innerText()).includes(note));
    }
    const extraCall = failedTrials.filter({hasText:'extra'});
    await extraCall.locator('summary').click();
    assert.match(await extraCall.innerText(),/Количество вызовов — 2 вместо 1/);
    assert.doesNotMatch(await extraCall.innerText(),/Неверный формат/);
    for (const [id,counts] of [['lost_stream','Шагов —, Ввод —, Вывод —'],['partial_stream','Шагов 3, Ввод 100, Вывод 10']]) {
      const row = failedTrials.filter({hasText:id});
      await row.locator('summary').click();
      assert.ok((await row.innerText()).includes(counts));
      assert.match(await row.innerText(),/Статистика шагов и токенов может быть неполной/);
    }
    for (const [id,note] of [['bad_offset','на байте 14'],['result_eof','записан неполный JSON'],['two_values','лишние данные'],['syntax','нарушен синтаксис JSON'],['wrapper','единственным полем «answer»'],['structure','массив вызовов']]) {
      const row = failedTrials.filter({hasText:id});
      await row.locator('summary').click();
      assert.ok((await row.innerText()).includes(note));
    }
    for (const [id,note] of [['wrong_args','Ошибка в аргументах функций. Пройдено проверок 1/3'],['wrong_names','Неверный набор функций. Пройдено проверок 1/2']]) {
      const row = failedTrials.filter({hasText:id});
      await row.locator('summary').click();
      assert.ok((await row.innerText()).includes(note));
    }
    const legacyCall = failedTrials.filter({hasText:'legacy'});
    await legacyCall.locator('summary').click();
    assert.match(await legacyCall.innerText(),/Неверный формат ответа или количество вызовов/);
    await page.click('#bench-new-btn');
    const checkOptions=async ids=>{
      const layout=await create.evaluate(modal=>{
        const blocks=[...modal.querySelectorAll('.am-bench-options')].filter(n=>n.offsetHeight);
        const lists=modal.querySelectorAll('.am-bench-choice-card');
        return blocks.map((block,i)=>{
          const box=block.getBoundingClientRect(),list=lists[i].getBoundingClientRect();
          const rows=[...block.children].filter(row=>row.offsetHeight);
          return {
            fields:rows.map(row=>row.id || row.querySelector('button').id),
            aligned:Math.abs(box.left-list.left)<=1 && Math.abs(box.right-list.right)<=1 && Math.abs(box.top-list.bottom-16)<=1,
            gaps:rows.slice(1).map((row,j)=>Math.round(row.getBoundingClientRect().top-rows[j].getBoundingClientRect().bottom)),
            plain:rows.every(row=>getComputedStyle(row).borderTopWidth==='0px' && getComputedStyle(row).paddingTop==='0px'),
            fits:block.scrollWidth<=block.clientWidth+1
          };
        });
      });
      const expected=[['bench-size-field','bench-repeats-field','bench-create-save-profile']];
      if(ids.length)expected.push(ids);
      assert.deepEqual(layout,expected.map(fields=>({fields,aligned:true,gaps:Array(fields.length-1).fill(settingsGaps[0]),plain:true,fits:true})));
      assert.doesNotMatch(await create.textContent(),/[·•]/);
    };
    const builtin=choices.locator('button[value=Low]');
    await checkOptions(['bench-steps-field']);
    await builtin.click();
    await checkOptions([]);
    await builtin.click();
    const checkSuiteLabels=async ()=>{
      const suites=create.locator('#bench-create-suites');
      assert.equal(await suites.locator('.am-bench-choice-group-title').count(),0);
      assert.doesNotMatch(await suites.innerText(),/[·•]/);
      const rows=suites.locator('.am-bench-choice-row');
      assert.ok(await rows.evaluateAll((items,gap)=>items.length>0 && items.every(row=>{
        const title=row.querySelector('.am-access-title');
        const hint=row.querySelector('.am-access-note');
        const control=row.querySelector('[role=switch]');
        const first=title.getBoundingClientRect(),last=hint.getBoundingClientRect(),box=control.getBoundingClientRect();
        return title.firstChild.textContent===control.getAttribute('aria-label') &&
          hint.textContent===row.closest('[role=group]').getAttribute('aria-label') &&
          Math.abs(first.left-last.left)<=1 && Math.abs(last.top-first.bottom-gap)<=1 &&
          Math.abs(box.top+box.height/2-(first.top+last.bottom)/2)<=1;
      }),hintGap),'suite switches center on the title and category with the settings hint gap');
    };
    await checkSuiteLabels();
    const benchSizeSelect = create.locator('#bench-size');
    assert.equal(await benchSizeSelect.inputValue(),'20');
    const distribution = ()=>create.locator('#bench-create-suites .am-bench-choice-row .am-muted').allTextContents();
    assert.deepEqual(await distribution(),['20 / 800','20 / 1000','20 / 6511','20 / 120']);
    const chooseSize = async value => {
      await create.locator('#bench-size-field .am-select-trigger').click();
      const text = await benchSizeSelect.locator('option[value="'+value+'"]').innerText();
      await page.locator('#bench-size-menu').getByRole('option',{name:text,exact:true}).click();
    };
    await chooseSize('1');
    assert.deepEqual(await distribution(),['1 / 800','1 / 1000','1 / 6511','1 / 120']);
    await chooseSize('100');
    assert.match(await summary.innerText(),/400.*800/);
    await chooseSize('500');
    assert.deepEqual(await distribution(),['500 / 800','500 / 1000','500 / 6511','120 / 120']);
    await chooseSize('-1');
    assert.match((await summary.innerText()).replace(/\s/g,''),/8431.*16862/);
    await chooseSize('custom');
    await create.locator('#bench-count').fill('0');
    assert.ok(await create.locator('#bench-create-start').isDisabled());
    await create.locator('#bench-count').fill('73');
    await create.locator('#bench-repeats').selectOption('3',{force:true});
    assert.match(await summary.innerText().then(s=>s.replace(/\s/g,'')),/292.*1752/);
    assert.ok(await create.evaluate(d=>d.scrollWidth<=d.clientWidth+1));
    const notice = create.locator('#bench-create-suites details');
    await notice.locator('summary').click();
    await notice.getByText('CRUXEval-O license').waitFor();
    await notice.locator('summary').click();
    if (process.env.BENCH_PREVIEW) await create.screenshot({path:process.env.BENCH_PREVIEW});
    const [realSet]=await Promise.all([page.waitForRequest(r=>r.url().endsWith('/api/benchmarks/start')),page.click('#bench-create-start')]);
    assert.equal(realSet.postDataJSON().task_limit,73);
    assert.equal(realSet.postDataJSON().repeats,3);
    assert.deepEqual(realSet.postDataJSON().benchmark_ids,['crux','bfcl','bbh','arc2']);
    {
      await page.click('#bench-close');
      if (process.env.BENCH_CATALOG) Object.assign(createFixture,JSON.parse(await fs.readFile(process.env.BENCH_CATALOG,'utf8')));
      else createFixture.catalog.push(
        {id:'hle-mc~513~test',category:'crux',name:'HLE (Text MC)',count:513},
        {id:'hle-full~2500~test',category:'crux',name:'HLE',count:2500,judge:true,images:true}
      );
      await page.click('#bench-open');
      await page.locator('#bench-run-select option[value=public]').waitFor({state:'attached'});
      await page.click('#bench-new-btn');
      const entries = create.locator('#bench-create-suites [role=switch]');
      const displayed=createFixture.catalog.filter(s=>!s.id.startsWith('hle-')||s.id.startsWith('hle-mc'));
      await entries.nth(displayed.length - 1).waitFor({state:'attached'});
      assert.equal(await entries.count(),displayed.length);
      await checkSuiteLabels();
      if (process.env.BENCH_PREVIEW) {
        await page.locator('#toasts').waitFor({state:'hidden',timeout:11000});
        await create.screenshot({path:process.env.BENCH_PREVIEW});
      }
      await chooseSize('-1');
      const total = displayed.reduce((n, s)=>n+s.count,0);
      assert.ok((await summary.innerText()).replace(/\s/g,'').includes(String(total)));
      const full=createFixture.catalog.find(s=>s.id.startsWith('hle-full'));
      if(full){
        await create.locator('#bench-hle-field .am-select-trigger').click();
        await page.locator('.am-select-option:visible').filter({hasText:'Весь набор'}).click();
        await create.locator('#bench-judge').waitFor();
        assert.match(await create.locator('#bench-judge').innerText(),/Студия/);
        const clip=await create.locator('#bench-judge').evaluate(button=>({
          label:button.title,overflow:getComputedStyle(button).textOverflow,
          width:button.offsetWidth,above:document.querySelector('#bench-repeats-field .am-select-trigger').offsetWidth
        }));
        assert.match(clip.label,/Студия/);
        assert.equal(clip.overflow,'ellipsis');
        assert.equal(clip.width,clip.above);
        await checkOptions(['bench-steps-field','bench-hle-field','bench-judge-field','bench-judge-note']);
        assert.equal(await create.locator('#bench-hle-field .am-select-trigger').innerText(),'Весь набор ('+full.count+')');
        const hleSwitch=create.locator('[data-hle]');
        await hleSwitch.click();
        await checkOptions(['bench-steps-field']);
        await builtin.click();
        await checkOptions([]);
        await hleSwitch.click();
        await checkOptions(['bench-hle-field','bench-judge-field','bench-judge-note']);
        await builtin.click();
        await checkOptions(['bench-steps-field','bench-hle-field','bench-judge-field','bench-judge-note']);
        for(const width of [760,640,390]){
          await page.setViewportSize({width,height:720});
          await checkSuiteLabels();
          const stacked=await create.evaluate(modal=>{
            const fields=[...modal.querySelectorAll('.am-bench-options')];
            const [first,last]=fields.map(n=>n.getBoundingClientRect());
            const lists=[...modal.querySelectorAll('.am-bench-participants')];
            return {
              singleColumn:Math.abs(first.left-last.left)<=1 && Math.abs(last.top-first.bottom-16)<=1,
              fits:fields.every(n=>n.scrollWidth<=n.clientWidth+1),
              contained:lists.every(list=>list.scrollHeight<=list.clientHeight+1 &&
                list.lastElementChild.getBoundingClientRect().bottom<=list.getBoundingClientRect().bottom+1)
            };
          });
          assert.deepEqual(stacked,{singleColumn:true,fits:true,contained:true},width+'px '+JSON.stringify(stacked));
        }
        await page.setViewportSize({width:1120,height:825});
        await create.locator('#bench-judge').click();
        await dialog.waitFor();
        assert.equal(await dialog.locator('#dataset-judge').inputValue(),createFixture.judge_id);
        await page.click('#dataset-cancel');
        await dialog.waitFor({state:'hidden'});
        assert.ok(await create.locator('#bench-create-start').isEnabled());
        assert.equal(await entries.evaluateAll(nodes=>nodes.filter(n=>n.value.startsWith('hle-')).length),1);
        if (process.env.BENCH_PREVIEW) await create.screenshot({path:process.env.BENCH_PREVIEW+'.hle.png'});
        await create.locator('#bench-judge').click();
        await dialog.waitFor();
        await pickJudgeComputer('empty');
        await page.click('#dataset-download');
        await dialog.waitFor({state:'hidden'});
        assert.ok(await create.locator('#bench-create-start').isDisabled());
        await create.locator('#bench-hle-field .am-select-trigger').click();
        await page.locator('.am-select-option:visible').filter({hasText:'Текст с выбором'}).click();
        assert.ok(await create.locator('#bench-create-start').isEnabled());
        await checkOptions(['bench-steps-field','bench-hle-field']);
      }
      await page.keyboard.press('Escape');
    }
    await page.click('#bench-close');
    await page.evaluate(()=>{window.__kotelLocalAPI.showError(Error('Ошибка'));window.__kotelLocalAPI.showNotice('Готово','good');});
    assert.equal(await page.locator('#toasts .am-notice-icon').count(),2);
    await page.mouse.move(1,1);
    await page.locator('#toasts').waitFor({state:'hidden',timeout:11000});
    {
      // First project. A file can be configured before its engine, with no CLI
      // accounts or saved model/harness bindings. No worker should be created here.
      await page.close();
      page=await newWindow();
      const first={id:'first',name:'First',mode:'managed',model_path:'/fixture/first.gguf',
        engine:'llama.cpp',load_policy:'on_demand',runtime_state:'unloaded',engine_missing:true};
      const builtin=[{id:'kotel',name:'Kotel Harness',state:'builtin'}];
      const fresh={agents:[],endpoints:[first],engines:[{id:'llama.cpp',name:'llama.cpp',state:'not_installed'}],harnesses:builtin};
      await page.route('**/api/window*',route=>new URL(route.request().url()).pathname==='/api/window'
        ?route.fulfill({json:{project:'game',folder:'/fixture',projects:[{name:'game',folder:'/fixture'}],agents:[],tasks:[],shared:[],tasks_enabled:true}})
        :route.fallback());
      await page.route('**/api/local-agents*',route=>route.fulfill({json:{ok:true,result:fresh}}));
      await open(42353);
      await page.click('.am-settings-nav [data-tab=models]');
      const roster=page.locator('#local-endpoints-roster');
      await roster.getByText(/Движок не установлен/).waitFor();
      assert(await roster.getByRole('switch').isDisabled());
      await page.keyboard.press('Escape');
      await page.click('#task-new');
      const choices=page.locator('#task-draft-model');
      assert(await choices.isDisabled());
      const inventory=(ep,bindings=[])=>page.evaluate(([model,bindings,builtin])=>
        window.__kotelLocalAPI.setLocalAgentNames(bindings,[model],[],builtin),[ep,bindings,builtin]);
      await inventory({...first,engine_missing:false});
      assert.equal(await choices.isDisabled(),false);
      assert.match(await choices.innerText(),/First/);
      assert.equal(await choices.locator('option:enabled').count(),1);
      // Disabled settings must not be replaced by a new implicit binding.
      const binding={id:'la-first',endpoint_id:'first',name:'Saved',harness:'kotel'};
      await inventory({...first,engine_missing:false},[{...binding,disabled:true}]);
      assert.equal(await choices.locator('option:enabled').count(),0);
      await inventory({...first,engine_missing:false},[binding]);
      assert.equal(await choices.inputValue(),'local:la-first');
      await inventory(first,[binding]);
      assert.doesNotMatch(await choices.innerText(),/First|Saved/);
      await inventory({id:'external',mode:'remote',name:'External server',model:'api'});
      assert.match(await choices.innerText(),/External server/);
    }
    assert.deepEqual(errors,[]);
    console.log(engine+': benchmark, harness, profile restart and notice checks passed');
  } catch(e) {console.error(errors); throw e;}
  finally {await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
