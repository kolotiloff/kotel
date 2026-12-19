// Real composer and picker with fictional HTTP responses. No client or model.
const assert = require('node:assert/strict');
const path = require('node:path');
const fs = require('node:fs/promises');
const {projects, reply} = require('./check-window-project-split.cjs');
const {installNavigationGuard} = require('./window-test-navigation.cjs');
const playwright = require(process.env.PLAYWRIGHT_MODULE || 'playwright');
const assets = path.resolve(__dirname, '../internal/localui/assets');

(async () => {
  const browser = await playwright[process.env.BROWSER_ENGINE || 'chromium'].launch();
  try {
    const page = await browser.newPage({viewport:{width:1200,height:800},locale:'ru-RU'});
    page.setDefaultTimeout(5000);
    const navigate = await installNavigationGuard(page);
    const reloadComposer = () => navigate(() => page.reload());
    const medium = 'gpt-6.2-sol[effort=medium]', high = 'gpt-6.2-sol[effort=high]';
    const textAttachment = '# Plan\n\n  Keep the indentation.';
    const attachment = {path:'plan.md',data:Buffer.from(textAttachment).toString('base64')};
    const teamID="ta-"+"a".repeat(32);
    let personalCloudEnabled=true,teamCloudEnabled=false, onlyTeam=false, shareTeam=false, shareMore = false, incompatible = false, delayNext, delayUsage, pickerStarted, usage = 0;
    let apiEnabled=false,teamProject=false,projectRequest;
    const projectDecisions=[];
    const probes = [], taskStarts = [], bindings = [], errors = [];
    page.on('pageerror', error => errors.push(error.message));
    await page.addInitScript(() => { window.amDesktop = 'mac'; });
    await page.route('https://messenger-preview.test/**', async route => {
      const url = new URL(route.request().url());
      const endpoint = url.pathname;
      if (endpoint === '/api/task-metadata-notices') return route.fulfill({json:{ok:true,result:[]}});
      if (endpoint === '/api/codex-composer-commands') {
        const payload = route.request().postDataJSON();
        probes.push(payload);
        const delay = delayNext;
        delayNext = undefined;
        if (delay) await delay;
        if (incompatible) return route.fulfill({status:502,json:{ok:false,state:'client_outdated'}});
        return route.fulfill({json:{ok:true,result:{usage:true,reasoning:[medium, high].includes(payload.model) ? [medium,high] : []}}});
      }
      if (endpoint === '/api/codex-account-limits') {
        usage++;
        if (delayUsage) await delayUsage;
        return route.fulfill({json:{ok:true}});
      }
      if (endpoint === '/api/local-agent-save') {
        const binding=route.request().postDataJSON();
        bindings.push(binding);
        return route.fulfill({json:{ok:true,result:{agents:[binding],endpoints:[]}}});
      }
      if (endpoint === '/api/task-start') {
        taskStarts.push(route.request().postDataJSON());
        return route.fulfill({json:{ok:true,result:'fixture-new-task'}});
      }
      if(endpoint==='/api/task'&&url.searchParams.get('id')==='fixture-new-task'){
        const task={...taskStarts.at(-1),id:'fixture-new-task',title:'Fixture task',state:'running',created_at:new Date().toISOString()};
        return route.fulfill({json:{task,items:[{kind:'task',author:'owner',at:task.created_at,text:task.text}]}});
      }
      if (endpoint === '/api/pick') {
        const {kind}=route.request().postDataJSON();
        await new Promise(resolve=>pickerStarted(resolve));
        return route.fulfill({json:{ok:true,attachments:kind==='attach-file'?[attachment]:[]}});
      }
      if(endpoint==='/api/server-action'&&projectRequest){
        projectDecisions.push(route.request().postDataJSON());
        projectRequest=undefined;
        return route.fulfill({json:{ok:true,result:reply(new URL('/api/server',url),'game',projects)}});
      }
      if (endpoint.startsWith('/api/')) {
        const fixture = reply(url,url.searchParams.get('project') || 'game',projects);
        if (endpoint === '/api/server') {
          fixture.host.running=true;
          fixture.team_cloud_enabled=teamCloudEnabled;
          if(shareTeam)fixture.team_sources=[{id:teamID,name:'Студия',agents:[{agent:'codex',models:[high]}]}];
          const peer=fixture.peers.find(p=>p.id==='pc1');
          peer.ready.accept=true;
          if(apiEnabled)peer.ready.api_harnesses=["kotel","pi","billing-v2"];
          peer.ready.workspace_tools=true;
          peer.ready.native_tools=true;
          fixture.accept=true;
          fixture.personal_cloud_enabled=personalCloudEnabled;
          fixture.shared_workspace_agents={codex:true,cursor:false,claude:false};
          fixture.own_workspace_agents={codex:true};
          if(projectRequest){
            fixture.team_source_id=teamID;
            fixture.team_project_policy='ask';
            fixture.team_project_request=projectRequest;
          }
          if(teamProject)fixture.team_projects=[{id:teamID,name:'Студия',projects:projects.map(p=>p.name)}];
          peer.agents=peer.agents.map(a=>a.agent==='codex'?{...a,authenticated:true,split_workspace:true}:a);
          if(shareMore){
            peer.agents.push({agent:'antigravity',models:['gemini-4-hydrogen-medium']});
            peer.agents=peer.agents.map(a=>({...a,authenticated:true,split_workspace:true}));
          }
          peer.agents.push({agent:'local',models:['la-fixture','la-api','la-legacy']});
          peer.local_agents=[{id:'la-fixture',name:'Ревью',harness:'opencode'},
            {id:'la-run-extra',name:'Pi',harness:'pi'},
            {id:'la-api',name:'Сервер',harness:'qwen-code',model:'api-model'},
            {id:'la-legacy',name:'Старая версия'},
            // As on a paired worker, these task-only IDs are outside the
            // bounded model list. The model host has no saved profile here.
            ...['kotel','opencode','qwen-code','pi','codex-cli'].map(harness=>({
              id:'la-run-net-'+harness,name:'Другая машина',network_endpoint:'net:host:ep',harness
            }))];
          peer.local_models=[
            {id:'qwen',name:'Qwen3',model:'Qwen3-4B-Q4_K_M',engine:'llama.cpp',mode:'managed',memory_mode:'vram+kv-ram',context_window:65536,agent_ids:['la-fixture','la-run-extra']},
            {name:'API',engine:'custom',mode:'remote',memory_mode:'vram',agent_ids:['la-api']},
            {name:'Legacy',engine:'llama.cpp',mode:'managed',agent_ids:['la-legacy']}];
        }
        if (endpoint === '/api/window') {
          fixture.explicit_billing=true;
          if(apiEnabled)fixture.openai_harnesses={local:'pi',pc1:'kotel'};
          if(apiEnabled)fixture.openai_models={pc1:[high],local:[medium,'gpt-6-luna[effort=high]','gpt-4.1-mini','gpt-6-luna']};
          fixture.agents[0].cli = '/fictional/codex';
          if(fixture.project==='game'){
            const row={...fixture.tasks[0],agent:'local',state:'done',keep_open:true,model:'Qwen3',ran_model:'Qwen3'};
            fixture.tasks=[...fixture.tasks,{...row,id:'same-host',title:'Same host'},
              {...row,id:'network-host',title:'Shared model',model:'Old alias',
                model_source:{peer:'pc1',name:'Old PC name',model:'Qwen4',harness:'opencode'}}];
          }
          fixture.agents=[...fixture.agents,{agent:'local',models:['la-fixture',...Array.from({length:24},(_,i)=>'la-list-'+i)]}];
        }
        if(onlyTeam&&endpoint==='/api/window')fixture.agents=[];
        if(onlyTeam&&endpoint==='/api/server')fixture.peers=[];
        return route.fulfill({json:fixture});
      }
      if (endpoint === '/') {
        const body = await fs.readFile(path.join(assets,'index.html'),'utf8');
        return route.fulfill({contentType:'text/html; charset=utf-8',
          body:body.replace('id="am-concept"','id="am-concept" class="am-task-sidebar-preview"')});
      }
      const name = endpoint.slice(1);
      return route.fulfill({path:path.join(assets,name)}).catch(()=>route.abort());
    });
    await page.goto('https://messenger-preview.test/#preview-only');
    await page.locator('#thread').getByText('Сообщение из game',{exact:true}).waitFor();
    const sidebarDetails=title=>page.locator('.am-sidebar-task').filter({hasText:title}).locator('.am-sidebar-task-meta');
    await sidebarDetails('Shared model').getByText(/^ПК-1, Kotel Qwen4 \(OpenCode\),/).first().waitFor();
    assert.match(await sidebarDetails('Same host').textContent(),/^Kotel Qwen3,/);
    await page.locator('#task-new').click();
    const input = page.locator('#task-draft-text');
    const picker = page.locator('#composer-commands');
    const visible = command => picker.getByRole('option',{name:new RegExp('^'+command)});
    const model = page.locator('#task-draft-model');
    const computer = page.locator('#task-draft-computer');
    const modelOption = id => page.locator('#task-draft-model-menu [role=option]').filter({hasText:id});
    const sourceButton=page.locator('[aria-controls="task-draft-model-source-menu"]');
    const chooseSource=async label=>{
      await sourceButton.click();
      await page.locator('#task-draft-model-source-menu').getByRole('option',{name:label,exact:true}).click();
      assert.equal(await page.locator('#task-draft-model-menu').isVisible(),true);
    };
    assert.deepEqual(await page.locator('#task-draft .am-composer-route [aria-controls]').evaluateAll(items=>items.map(x=>x.getAttribute('aria-controls'))),
      ['task-draft-computer-menu','task-draft-project-menu']);
    // A periodic inventory refresh must not dismiss the new-task picker,
    // lose a filter, move the scroll position or allow a stale choice.
    const updateRuntime=(state,memory='ram',policy='manual')=>page.evaluate(([state,memory,policy])=>window.__kotelLocalAPI.setLocalAgentNames(
      [{id:'la-fixture',name:'Fixture',endpoint_id:'ep'}],
      [{id:'ep',mode:'managed',engine:'llama.cpp',model_path:'/private/Qwen3.gguf',memory_mode:memory,effective_context_window:32768,
        runtime_state:state,load_policy:policy,share_scope:'my_network'}]),[state,memory,policy]);
    await updateRuntime('unloaded');
    const modelMenu=page.locator('#task-draft-model-menu');
    const draftSearch=modelMenu.locator('input');
    const draftList=modelMenu.getByRole('listbox',{name:'Модель',exact:true});
    await page.locator('[aria-controls="task-draft-model-menu"]').click();
    const tooltip=page.locator('.am-button-tooltip:visible');
    const fixtureOption=modelMenu.getByRole('option',{name:/Qwen3/});
    await fixtureOption.hover();
    assert.equal(await fixtureOption.innerText(),'Qwen3');
    assert.equal(await fixtureOption.getAttribute('aria-disabled'),'true');
    assert.equal(await tooltip.innerText(),'Компьютер модели — Мак\nМодель — Qwen3\nДвижок — llama.cpp\nХарнесс — Kotel Harness\nРазмещение — Только RAM\nКонтекстное окно — 32\u00a0768 токенов\nСтатус — Не загружена\nЗагрузка модели — Только вручную');
    for(const [policy,caption] of [['on_demand','По запросу'],['on_demand_idle','По запросу с выгрузкой']]){
      await updateRuntime('unloaded','ram',policy);
      assert.equal(await fixtureOption.innerText(),'Qwen3');
      assert.equal(await fixtureOption.isDisabled(),false);
      assert((await fixtureOption.getAttribute('aria-description')).endsWith('Статус — Не загружена\nЗагрузка модели — '+caption));
    }
    for(const [mode,expected] of [['vram','Только VRAM'],['vram+ram','VRAM и RAM']]){
      await updateRuntime('unloaded',mode);
      assert((await fixtureOption.getAttribute('aria-description')).includes('Размещение — '+expected+'\n'));
    }
    await page.evaluate(()=>window.__kotelLocalAPI.setLocalAgentNames(
      [{id:'la-fixture',name:'Fixture',endpoint_id:'net:pc1:shared',harness:'opencode'}],[],
      [{id:'shared',computer:'pc1',computer_name:'ПК-1',name:'Qwen3',mode:'managed',engine:'llama.cpp',memory_mode:'ram',shared:false}]));
    await chooseSource('ПК-1');
    assert.equal(await fixtureOption.count(),0,'private remote model offered');
    await updateRuntime('unloaded');
    // The remote computer is still present through its cloud inventory.
    assert.equal(await sourceButton.innerText(),'ПК-1');
    await chooseSource('Мак');
    await draftSearch.fill('Kotel');
    const scrolled=await draftList.evaluate(list=>{list.scrollTop=120;return list.scrollTop;});
    assert(scrolled>0);
    for(const state of ['unloaded','unloaded','loaded','unloaded']){
      await updateRuntime(state);
      assert(await modelMenu.isVisible(),'model picker closed during background update');
      assert.equal(await draftSearch.inputValue(),'Kotel');
      assert(await draftSearch.evaluate(node=>document.activeElement===node));
      assert.equal(await draftList.evaluate(list=>list.scrollTop),scrolled);
      assert.equal(await modelMenu.getByRole('option',{name:/Qwen3/}).isDisabled(),state!=='loaded');
    }
    await draftSearch.press('ArrowDown');
    await updateRuntime('loaded');
    assert.match(await page.locator(':focus').textContent(),/Qwen3/);
    await page.keyboard.press('Enter');
    assert.equal(await model.inputValue(),'local:la-fixture');
    assert.equal(await modelMenu.isVisible(),false);

    const trigger=page.locator('[aria-controls="task-draft-model-menu"]');
    assert.match(await trigger.getAttribute('aria-description'),/Только RAM/);
    // A custom display name must not hide a specialized generation protocol.
    await page.evaluate(()=>window.__kotelLocalAPI.setLocalAgentNames(
      [{id:'la-fixture',name:'Custom',endpoint_id:'net:pc1:shared',harness:'kotel'}],[],
      [{id:'shared',computer:'pc1',computer_name:'PC-1',name:'CAD',model:'dust-research-v1-9b.BF16',
        mode:'managed',engine:'llama.cpp',reasoning_levels:'low,high',shared:true,state:'loaded'}],
      [{id:'kotel',version:'1.0.0'},{id:'pi',version:'1.0.0'}]));
    assert.equal(await model.inputValue(),'local:la-fixture');
    assert.deepEqual(await model.evaluate(sel=>Array.from(sel.options).filter(o=>o.localRoute?.title==='CAD').map(o=>o.localRoute.harness)),['kotel']);
    assert.match(await trigger.getAttribute('aria-description'),/Sand3D/);
    assert.match(await input.getAttribute('placeholder'),/до 4 фото/);
    const photoAdd=page.locator('#task-draft-add');
    const photos=page.locator('#task-draft .am-composer-attachments .am-attachment');
    const photoStatus=page.locator('#task-draft-status');
    const photoSend=page.locator('#task-draft-send');
    const choosePhotos=async files=>{
      const opened=page.waitForEvent('filechooser');
      await photoAdd.click();
      const picker=await opened;
      assert(picker.isMultiple());
      await picker.setFiles(files);
    };
    const noise=await page.evaluate(()=>{
      const c=document.createElement('canvas');
      c.width=780;c.height=520;
      const g=c.getContext('2d'),pixels=g.createImageData(c.width,c.height);
      for(let i=0;i<pixels.data.length;i+=65536)crypto.getRandomValues(pixels.data.subarray(i,i+65536));
      g.putImageData(pixels,0,0);
      return c.toDataURL().split(',')[1];
    });
    const shot={name:'camera.png',mimeType:'image/png',buffer:Buffer.from(noise,'base64')};
    assert(shot.buffer.length>112*1024);
    await choosePhotos([shot]);
    await photos.first().waitFor();
    await choosePhotos([shot,shot,shot]);
    await photos.nth(3).waitFor();
    assert(await photoSend.isEnabled());
    await choosePhotos([shot]);
    await page.waitForFunction(()=>document.getElementById('task-draft-status').textContent.includes('четырёх'));
    assert.equal(await photos.count(),4);
    const pictures=await photos.locator('img').evaluateAll(async imgs=>Promise.all(imgs.map(async im=>{
      await im.decode();
      return [im.naturalWidth,im.naturalHeight];
    })));
    assert.equal(pictures.length,4);
    assert(pictures.every(([w,h])=>w%32===0&&h%32===0&&w*h<=512*512));
    // Capture the actual request without leaving the draft or starting work.
    let photoRequest;
    await page.route('**/api/task-start',route=>{
      photoRequest=route.request().postDataJSON();
      return route.fulfill({status:400,json:{ok:false,detail:'Photo fixture'}});
    },{times:1});
    await photoSend.click();
    await page.waitForFunction(()=>!document.getElementById('task-draft-text').readOnly);
    assert.deepEqual(photoRequest.attachments.map(f=>f.path),['dust-1.jpg','dust-2.jpg','dust-3.jpg','dust-4.jpg']);
    assert(photoRequest.attachments.reduce((n,f)=>n+Buffer.from(f.data,'base64').length,0)<=112*1024);
    await input.fill('Caption');
    assert(await photoSend.isDisabled());
    assert.match(await photoStatus.innerText(),/отдельно/);
    await input.fill('');
    assert(await photoSend.isEnabled());
    for(let i=0;i<4;i++)await photos.first().locator('button').click();
    for(const type of ['paste','drop']){
      await input.evaluate((target,{type,noise})=>{
        const data=new DataTransfer();
        data.items.add(new File([Uint8Array.from(atob(noise),c=>c.charCodeAt(0))],'camera.png',{type:'image/png'}));
        const event=new Event(type,{bubbles:true,cancelable:true});
        Object.defineProperty(event,type==='paste'?'clipboardData':'dataTransfer',{value:data});
        target.dispatchEvent(event);
      },{type,noise});
      await photos.first().waitFor();
      assert(await photoSend.isEnabled());
      await photos.first().locator('button').click();
    }
    await choosePhotos([{name:'bogus.jpg',mimeType:'image/jpeg',buffer:Buffer.from('invalid')}]);
    await page.waitForFunction(()=>document.getElementById('task-draft-status').textContent.includes('JPEG'));
    assert.equal(await photos.count(),0);
    // The composer must show a single model even if it has several saved routes.
    const routes=()=>page.evaluate(()=>window.__kotelLocalAPI.setLocalAgentNames(
      [{id:'la-fixture',name:'Legacy alias',endpoint_id:'ep'},
       {id:'la-list-0',name:'Former model',endpoint_id:'removed'}],
      [{id:'ep',name:'Qwen3-4B-Q4_K_M',mode:'managed',engine:'llama.cpp',memory_mode:'ram',runtime_state:'loaded'}],
      [{id:'shared',name:'Qwen4-35B-A3B',computer:'pc1',computer_name:'PC-1',engine:'qwen4_fast',mode:'managed',shared:true,state:'loaded'}],
      ['kotel','opencode','qwen-code','pi','codex-cli'].map(id=>({id,version:'1.0.0'}))));
    await routes();
    assert.equal(await page.locator('#task-draft-text').getAttribute('placeholder'),'Опишите задачу…');
    await page.locator('#task-new').click();
    await trigger.click();
    // The worker may still list deleted bindings after a settings refresh.
    // Only pairs in the current local inventory can be launched.
    assert.equal(await model.locator('option[value^="local:la-list-"]').count(),0);
    assert.equal(await model.locator('option[value^="local:"]').count(),10);
    assert.equal(await sourceButton.innerText(),'Все компьютеры');
    assert.deepEqual(await page.locator('#task-draft-model-source option').allTextContents(),['Все компьютеры','Мак','PC-1','ПК-2']);
    const sections=draftList.locator('.am-model-computer:visible');
    assert.deepEqual(await sections.locator('h3').allTextContents(),['Мак','PC-1','ПК-2']);
    assert.deepEqual(await sections.nth(0).locator('.am-model-group-title').allTextContents(),['Kotel','Claude Code','Codex']);
    assert.deepEqual(await sections.nth(1).locator('.am-model-group-title').allTextContents(),['Kotel','Claude Code','Codex','Grok Build']);
    assert.deepEqual(await sections.nth(2).locator('.am-model-group-title').allTextContents(),['Claude Code','Codex']);
    // A used network binding must not pull the loaded model ahead of the
    // earlier, manually unloaded models. Reordering survives a status refresh.
    const peerModels=sections.nth(1).locator('.am-model-group').first().getByRole('option');
    for (const [order,status] of [[['weak','medium','shared'],'loaded'],[['medium','weak','shared'],'unloaded']]) {
      await page.evaluate(({order,status})=>window.__kotelLocalAPI.setLocalAgentNames(
        [{id:'la-fixture',name:'Used first',endpoint_id:'net:pc1:shared',harness:'kotel'}],[],
        order.map(id=>({id,name:id,computer:'pc1',computer_name:'PC-1',engine:'llama.cpp',mode:'managed',
          shared:true,state:id==='shared'?status:'unloaded',auto_load_blocked:true})),
        [{id:'kotel',version:'1.0.0'},{id:'opencode',version:'1.0.0'}]),{order,status});
      assert.deepEqual(await peerModels.allTextContents(),order);
      assert(await peerModels.first().isDisabled());
    }
    await routes();
    await draftSearch.fill('Grok Build');
    assert.deepEqual(await sections.locator('h3').allTextContents(),['PC-1']);
    const unsupported=draftList.getByRole('option');
    assert(await unsupported.isDisabled());
    await unsupported.click({force:true});
    assert.equal(await computer.inputValue(),'');
    assert(await modelMenu.isVisible());
    await draftSearch.fill('');
    assert(await modelOption('Qwen4').isVisible());
    await draftSearch.press('Escape');
    const newOn=async name=>{
      const plus=page.getByRole('button',{name:'Новая задача, '+name,exact:true});
      await plus.locator('..').hover();
      await plus.click();
    };
    await newOn('Мак');
    await trigger.click();
    assert.equal(await sourceButton.innerText(),'Мак');
    assert.equal(await draftList.locator('.am-model-group:visible').first().locator('.am-model-group-title').innerText(),'Kotel');
    assert.equal(await draftList.evaluate(list=>list.scrollTop),0);
    assert.equal(await modelOption('Qwen4').isVisible(),false);
    await draftSearch.fill('Qwen');
    await chooseSource('Все компьютеры');
    if(process.env.SCREENSHOT_DIR)await page.screenshot({path:path.join(process.env.SCREENSHOT_DIR,process.env.BROWSER_ENGINE+'-all-sources.png')});
    assert.equal(await draftSearch.inputValue(),'Qwen');
    assert.equal(await modelOption('Qwen4').innerText(),'Qwen4-35B-A3B');
    assert(await modelOption('Qwen3-4B-Q4_K_M').isVisible());
    await chooseSource('PC-1');
    assert.equal(await modelOption('Qwen3-4B-Q4_K_M').isVisible(),false);
    assert.equal(await computer.inputValue(),'');
    // Previewing another computer's model shows its default without changing the draft.
    const beforePreview=await model.inputValue();
    await modelOption('Qwen4').locator('.am-harness-arrow').click();
    const firstMenu=modelMenu.locator(':scope > .am-harness-menu');
    assert.deepEqual(await firstMenu.getByRole('menuitemradio',{checked:true}).allTextContents(),['Kotel Harness']);
    assert.equal(await firstMenu.locator('.am-select-check svg').count(),1);
    assert.equal(await model.inputValue(),beforePreview);
    await page.keyboard.press('ArrowLeft');
    await chooseSource('Мак');
    await draftSearch.fill('');
    const qwen=modelOption('Qwen3-4B-Q4_K_M');
    assert.equal(await qwen.count(),1);
    assert.equal(await trigger.textContent(),'Kotel Qwen3-4B-Q4_K_M');
    const submenu=modelMenu.locator(':scope > .am-harness-menu');
    await qwen.hover();
    await submenu.waitFor();
    assert.deepEqual(await submenu.getByRole('menuitemradio').allTextContents(),['Kotel Harness','OpenCode','Qwen Code','Pi','Codex CLI']);
    assert.equal(await submenu.locator('.am-harness-arrow').count(),0);
    await tooltip.filter({hasText:'Kotel Harness'}).waitFor();
    assert.match(await tooltip.innerText(),/Статус — Загружена/);
    assert.equal(await submenu.locator('[data-tooltip]').count(),0);
    const scrollBox=modelMenu.locator('.am-draft-model-options');
    const [mainCheck,subCheck,arrow]=await Promise.all([
      qwen.locator('.am-select-check svg'),submenu.locator('.am-select-check svg'),qwen.locator('.am-harness-arrow svg')
    ].map(icon=>icon.evaluate(node=>[node.getBoundingClientRect().height,node.outerHTML])));
    assert.deepEqual(mainCheck,subCheck);
    assert.equal(mainCheck[0],arrow[0]);
    const parentBounds=await modelMenu.boundingBox(),subBounds=await submenu.boundingBox();
    const scroller=await scrollBox.boundingBox();
    assert.ok(Math.abs(parentBounds.x+parentBounds.width-scroller.x-scroller.width-1)<1,'scrollbar reaches the inside edge of the menu');
    assert.ok(await qwen.evaluate(row=>row.closest('.am-draft-model-options').clientWidth-row.clientWidth>=8),'leave room between the arrow and the scrollbar');
    const gap=Math.max(parentBounds.x-subBounds.x-subBounds.width,subBounds.x-parentBounds.x-parentBounds.width);
    assert.ok(gap>=0&&gap<=5,'the harness menu should be immediately next to the model menu');
    const hintBounds=await tooltip.boundingBox();
    assert.ok(hintBounds.x+hintBounds.width<=subBounds.x||hintBounds.x>=subBounds.x+subBounds.width||
      hintBounds.y+hintBounds.height<=subBounds.y||hintBounds.y>=subBounds.y+subBounds.height);
    const external=submenu.getByRole('menuitemradio',{name:'OpenCode'});
    await external.hover();
    await tooltip.waitFor({state:'hidden'});
    await external.click();
    assert.equal(await trigger.textContent(),'Kotel Qwen3-4B-Q4_K_M (OpenCode)');
    assert.equal(await modelMenu.isVisible(),false);
    await trigger.click();
    await draftSearch.fill('Qwen3');
    await qwen.hover();
    await submenu.waitFor();
    await tooltip.filter({hasText:'Харнесс — OpenCode'}).waitFor();
    await draftSearch.press('ArrowDown');
    await page.keyboard.press('ArrowRight');
    await submenu.waitFor();
    assert.equal(await submenu.locator('[aria-checked=true]').innerText(),'OpenCode');
    if(process.env.SCREENSHOT_DIR)await page.screenshot({path:path.join(process.env.SCREENSHOT_DIR,process.env.BROWSER_ENGINE+'-nested.png')});
    await page.keyboard.press('ArrowLeft');
    await page.keyboard.press('Enter');
    assert.equal(await model.inputValue(),'local:la-fixture');
    await page.evaluate(()=>window.__kotelLocalAPI.setLocalAgentNames([],[
      {id:'effort',name:'Qwen4-35B-A3B',engine:'llama.cpp',reasoning_levels:'low,high,xhigh'}],[],[{id:'kotel',version:'1'},{id:'opencode',version:'1'}]));
    await trigger.click();
    await draftSearch.fill('Qwen4');
    await modelOption('Qwen4').locator('.am-harness-arrow').click();
    const builtIn=submenu.getByRole('menuitemradio',{name:'Kotel Harness',exact:true});
    const levels=submenu.locator('.am-effort-menu');
    assert.equal(await submenu.locator('.am-segmented-tabs').count(),0);
    assert.equal(await submenu.locator('.am-harness-arrow').count(),1);
    assert.equal(await builtIn.getAttribute('aria-haspopup'),'menu');
    await builtIn.hover();
    await levels.waitFor();
    assert.deepEqual(await levels.getByRole('menuitemradio').allTextContents(),['Авто','Low','High','Extra High']);
    const hb=await submenu.boundingBox(),lb=await levels.boundingBox();
    const distance=Math.max(hb.x-lb.x-lb.width,lb.x-hb.x-hb.width);
    assert(distance>=0&&distance<=5);
    if(process.env.SCREENSHOT_DIR)await page.screenshot({path:path.join(process.env.SCREENSHOT_DIR,process.env.BROWSER_ENGINE+'-effort.png')});
    await levels.getByRole('menuitemradio',{name:'High',exact:true}).click();
    assert.match(await model.inputValue(),/\[effort=high\]$/);
    assert.equal(await trigger.textContent(),'Kotel Qwen4-35B-A3B');
    await trigger.click();
    await draftSearch.fill('Qwen4');
    await draftSearch.press('ArrowDown');
    await page.keyboard.press('ArrowRight');
    await page.keyboard.press('ArrowRight');
    await levels.waitFor();
    assert.equal(await levels.locator('[aria-checked=true]').innerText(),'High');
    await page.keyboard.press('ArrowLeft');
    assert.equal(await levels.isVisible(),false);
    assert.equal(await builtIn.evaluate(el=>el===document.activeElement),true);
    await page.keyboard.press('Escape');
    await page.keyboard.press('Escape');
    await page.setViewportSize({width:390,height:720});
    await trigger.click();
    await draftSearch.fill('Qwen4');
    await modelOption('Qwen4').locator('.am-harness-arrow').click();
    await builtIn.locator('.am-harness-arrow').click();
    await levels.locator('.am-harness-back').click();
    assert.equal(await builtIn.isVisible(),true);
    await builtIn.locator('.am-harness-arrow').click();
    await levels.getByRole('menuitemradio',{name:'Авто'}).click();
    assert.doesNotMatch(await model.inputValue(),/effort=/);
    await routes();
    await trigger.click();
    await chooseSource('PC-1');
    if(process.env.SCREENSHOT_DIR)await page.screenshot({path:path.join(process.env.SCREENSHOT_DIR,process.env.BROWSER_ENGINE+'-source-390.png')});
    await draftSearch.fill('Qwen4');
    await modelOption('Qwen4').locator('.am-harness-arrow').click();
    await submenu.locator('.am-harness-back').waitFor();
    assert(await submenu.evaluate(node=>{const r=node.getBoundingClientRect();return r.x>=0&&r.y>=0&&r.right<=innerWidth&&r.bottom<=innerHeight;}));
    await submenu.getByRole('menuitemradio',{name:'Pi'}).click();
    assert.equal(await trigger.textContent(),'PC-1, Kotel Qwen4-35B-A3B (Pi)');
    assert.match(await trigger.getAttribute('aria-description'),/^Компьютер модели — PC-1\nМодель — Qwen4.*Харнесс — Pi.*Компьютер проекта — Мак/s);
    await trigger.click();
    assert.equal(await sourceButton.innerText(),'PC-1');
    await draftSearch.press('Escape');
    await page.setViewportSize({width:1200,height:800});
    await updateRuntime('loaded');
    await model.selectOption('local:la-fixture',{force:true});
    await newOn('ПК-1');
    assert.equal(await computer.inputValue(),'pc1');
    await trigger.click();
    assert.equal(await sourceButton.innerText(),'ПК-1');
    await draftSearch.fill('Kotel');
    const peerRow=draftList.getByRole('option',{name:/Qwen3/});
    await peerRow.hover();
    const peerHint='Компьютер модели — ПК-1\nМодель — Qwen3-4B-Q4_K_M\nДвижок — llama.cpp\nХарнесс — OpenCode\nРазмещение — Модель в VRAM, контекст в RAM\nКонтекстное окно — 65\u00a0536 токенов';
    await page.locator('.am-button-tooltip:visible').filter({hasText:'OpenCode'}).waitFor();
    assert.equal(await tooltip.innerText(),peerHint);
    if(process.env.SCREENSHOT_DIR)await page.screenshot({animations:'disabled',path:path.join(process.env.SCREENSHOT_DIR,process.env.BROWSER_ENGINE+'-model.png')});
    await chooseSource('Мак');
    assert.match(await draftList.getByRole('option',{name:/Qwen3/}).getAttribute('aria-description'),/^Компьютер модели — Мак\nМодель — Qwen3[^\n]*\nДвижок — llama\.cpp\nХарнесс — .*Только RAM.*Компьютер проекта — ПК-1/s);
    await chooseSource('ПК-1');
    const apiHint=await modelOption('API').getAttribute('aria-description');
    assert.match(apiHint,/api-model.*OpenAI API.*Qwen Code.*Нет данных/s);
    assert.doesNotMatch(apiHint,/VRAM/);
    assert.match(await modelOption('Старая версия').getAttribute('aria-description'),/Харнесс — Нет данных.*Размещение — Нет данных.*Контекстное окно — Нет данных/s);
    await peerRow.click();
    assert.equal(await trigger.getAttribute('aria-description'),peerHint);
    await trigger.click();
    await peerRow.locator('.am-harness-arrow').click();
    await submenu.getByRole('menuitemradio',{name:'Pi'}).click();
    assert.equal(await model.inputValue(),'local:la-run-extra');
    assert.match(await trigger.getAttribute('aria-description'),/Харнесс — Pi/);
    await trigger.click();
    await peerRow.locator('.am-harness-arrow').click();
    await submenu.getByRole('menuitemradio',{name:'OpenCode'}).click();
    assert.equal(await trigger.getAttribute('aria-description'),peerHint);
    assert.equal(await computer.inputValue(),'pc1');
    await computer.selectOption('',{force:true});
    assert.match(await trigger.getAttribute('aria-description'),/Kotel Harness/);

    const checkRoute = async (selection, target, confirmed) => {
      await input.fill('');
      await computer.selectOption(target,{force:true});
      await model.selectOption(selection,{force:true});
      const before = probes.length;
      const answer = selection.startsWith('codex:') && !target ?
        page.waitForResponse(response=>response.url().endsWith('/api/codex-composer-commands')) : null;
      await input.fill('/');
      if (answer) {
        await answer;
        assert.equal(probes.length,before+1);
      }
      await visible('/model').waitFor();
      if (confirmed) await visible('/reasoning').waitFor();
      else if (answer && !incompatible) await visible('/usage').waitFor();
      assert.equal(await visible('/reasoning').isVisible(),confirmed);
      assert.equal(await visible('/shell').count(),0);
      if (!answer) {
        assert.equal(probes.length,before);
        assert.equal(await visible('/usage').count(),0);
      }
    };
    await checkRoute('codex:'+medium,'',true);
    assert.deepEqual(probes.at(-1),{project:'game',model:medium});
    await input.fill('/reasoning');
    await input.press('Enter');
    await modelMenu.waitFor();
    assert.deepEqual(await modelMenu.getByRole('option').allTextContents(),['Sol 6.2 Medium','Sol 6.2 High']);
    await modelOption('Sol 6.2 High').click();
    assert.equal(await model.inputValue(),'codex:'+high);
    assert.equal(await input.inputValue(),'');
    assert.deepEqual(taskStarts,[]);
    await checkRoute('codex:gpt-6-luna[effort=high]','',false);
    await checkRoute('claude:claude-opus-4-8','',false);
    await checkRoute('codex:'+medium,'pc1',false);
    await checkRoute('cursor:composer-2.5[effort=medium]','pc1',false);
    incompatible=true;
    await checkRoute('codex:'+medium,'',false);
    assert.equal(await visible('/usage').count(),0);

    incompatible=false;
    await input.fill('');
    let completeProbe;
    delayNext = new Promise(resolve => { completeProbe=resolve; });
    const delayed = page.waitForRequest(request=>request.url().endsWith('/api/codex-composer-commands'));
    await input.fill('/');
    await delayed;
    await model.selectOption('claude:claude-opus-4-8',{force:true});
    completeProbe();
    await visible('/model').waitFor();
    assert.equal(await visible('/reasoning').count(),0);
    assert.equal(await visible('/usage').count(),0);

    await checkRoute('codex:'+medium,'',true);
    await input.fill('/usage');
    const limits = page.waitForResponse(response=>response.url().endsWith('/api/codex-account-limits'));
    await input.press('Enter');
    await limits;
    const limitsPanel = page.locator('#agent-limits:popover-open');
    await limitsPanel.waitFor();
    await page.keyboard.press('Escape');
    await limitsPanel.waitFor({state:'hidden'});
    assert.equal(usage,1);
    assert.deepEqual(taskStarts,[]);

    let completeUsage;
    delayUsage = new Promise(resolve => { completeUsage=resolve; });
    await input.fill('/usage');
    await visible('/usage').waitFor();
    const usageRequest = page.waitForRequest(request=>request.url().endsWith('/api/codex-account-limits'));
    await input.press('Enter');
    await usageRequest;
    await input.fill('/reasoning');
    await visible('/reasoning').waitFor();
    const refreshed = page.waitForResponse(response=>new URL(response.url()).pathname==='/api/window');
    completeUsage();
    await refreshed;
    await input.evaluate(async () => {
      await new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve)));
    });
    assert.equal(usage,2);
    assert.equal(await limitsPanel.isVisible(),false,'an older usage result cannot take over a new command');
    assert(await visible('/reasoning').isVisible());
    await input.press('Enter');
    await modelOption('Sol 6.2 High').click();
    await input.fill('/attach');
    await visible('/attach').waitFor();
    await input.press('Enter');
    const attachMenu=page.locator('#task-draft-add-menu:popover-open');
    const filePicker=attachMenu.getByRole('button',{name:'Добавить файл…',exact:true});
    const folderPicker=attachMenu.getByRole('button',{name:'Добавить папку…',exact:true});
    const pathPicker=attachMenu.getByRole('button',{name:'Указать путь…',exact:true});
    const rows=await Promise.all([filePicker,folderPicker,pathPicker].map(button=>button.boundingBox()));
    assert.deepEqual(rows.slice(1).map((row,index)=>row.y-rows[index].y-rows[index].height),[4,4]);
    for(const [button,kind] of [[folderPicker,'attach-folder'],[filePicker,'attach-file']]){
      const pickerReady=new Promise(resolve=>{pickerStarted=resolve;});
      const request=page.waitForRequest(candidate=>candidate.url().endsWith('/api/pick'));
      await button.click();
      assert.equal((await request).postDataJSON().kind,kind);
      const releasePicker=await pickerReady;
      await attachMenu.locator('#task-draft-file:disabled').waitFor();
      const fills=await attachMenu.locator('button.am-select-option:disabled').evaluateAll(options=>
        options.map(option=>getComputedStyle(option).backgroundColor));
      assert.deepEqual(fills,['rgba(0, 0, 0, 0)','rgba(0, 0, 0, 0)']);
      releasePicker();
      if(kind==='attach-folder')await attachMenu.locator('#task-draft-folder:enabled').waitFor();
    }
    const attachments = page.locator('#task-draft .am-compose-field > .am-composer-attachments');
    const filePreview = attachments.locator('pre');
    await filePreview.waitFor();
    assert.equal(await filePreview.textContent(),textAttachment);
    await input.fill('/');
    await visible('/model').waitFor();
    const menuBox=await picker.boundingBox(), attachmentsBox=await attachments.boundingBox();
    assert(menuBox.y+menuBox.height<=attachmentsBox.y,'slash commands open above attached files');
    await input.fill('Fixture prompt');
    const sent = page.waitForRequest(request=>request.url().endsWith('/api/task-start'));
    await input.press('Enter');
    const payload = (await sent).postDataJSON();
    assert.equal(payload.model,high);
    assert.equal(payload.agent,'codex');
    assert.equal(payload.computer,'');
    assert.equal(payload.text,'Fixture prompt');
    assert.deepEqual(payload.attachments,[attachment]);
    assert.deepEqual(bindings,[],'picking or searching must not save anything');
    // Let the first assignment load its conversation before leaving the page.
    await page.locator('#task-draft').waitFor({state:'hidden'});
    await page.locator('#compose[data-task="fixture-new-task"]:not([inert]) #answer-text').waitFor();
    await reloadComposer();
    await page.locator('#task-new').click();
    await routes();
    await trigger.click();
    await chooseSource('PC-1');
    await draftSearch.fill('Qwen4');
    await modelOption('Qwen4').locator('.am-harness-arrow').click();
    await submenu.getByRole('menuitemradio',{name:'Pi'}).click();
    const start=page.waitForRequest(request=>request.url().endsWith('/api/task-start'));
    await input.fill('Run locally with a shared model');
    await input.press('Enter');
    const local=(await start).postDataJSON();
    assert.equal(bindings.length,1);
    assert.match(bindings[0].id,/^[a-z0-9-]{1,32}$/);
    assert.equal(bindings[0].harness,'pi');
    assert.equal(bindings[0].endpoint_id,'net:pc1:shared');
    assert.equal(local.agent,'local');
    assert.equal(local.computer,'');
    assert.equal(local.model,bindings[0].id);
    await page.locator('#task-draft').waitFor({state:'hidden'});
    await page.locator('#compose[data-task="fixture-new-task"]:not([inert]) #answer-text').waitFor();
    await page.locator('#task-new').click();
    await trigger.click();
    await chooseSource('Все компьютеры');
    await draftSearch.fill('Sol 6.2 High');
    const copies=draftList.getByRole('option',{name:'Codex Sol 6.2 High'});
    assert.equal(await copies.count(),3);
    assert(await copies.nth(2).isDisabled());
    await copies.nth(1).click();
    assert.equal(await computer.inputValue(),'');
    assert.equal(await trigger.innerText(),'ПК-1, Codex Sol 6.2 High');
    await input.fill('Use the agent on PC-1 for this Mac project');
    const sendSplit=page.waitForRequest(request=>request.url().endsWith('/api/task-start'));
    await input.press('Enter');
    const split=(await sendSplit).postDataJSON();
    assert.deepEqual([split.project,split.computer,split.agent_computer,split.agent,split.model],['game','','pc1','codex',high]);
    await page.locator('#task-draft').waitFor({state:'hidden'});
    await page.locator('#compose[data-task="fixture-new-task"]:not([inert]) #answer-text').waitFor();
    await newOn('ПК-1');
    await trigger.click();
    await chooseSource('Мак');
    await draftSearch.fill('Sol 6.2 High');
    await copies.click();
    assert.equal(await computer.inputValue(),'pc1');
    assert.equal(await trigger.innerText(),'Мак, Codex Sol 6.2 High');
    await input.fill('Use the Mac agent on the PC project');
    const sendReverse=page.waitForRequest(request=>request.url().endsWith('/api/task-start'));
    await input.press('Enter');
    const reverse=(await sendReverse).postDataJSON();
    assert.deepEqual([reverse.project,reverse.computer,reverse.agent_computer,reverse.agent,reverse.model],['game','pc1','host','codex',high]);
    await page.locator('#task-draft').waitFor({state:'hidden'});
    await page.locator('#compose[data-task="fixture-new-task"]:not([inert]) #answer-text').waitFor();
    shareMore=true;
    await reloadComposer();
    await page.locator('#thread').getByText('Сообщение из game',{exact:true}).waitFor();
    for(const [label,agent,selector] of [
      ['Grok Build','cursor','composer-2.5[effort=medium]'],
    ]){
      await page.locator('#task-new').click();
      await trigger.click();
      await chooseSource('Все компьютеры');
      await chooseSource('ПК-1');
      await draftSearch.fill('Google Antigravity');
      assert.equal(await draftList.getByRole('option').count(),0);
      await draftSearch.fill(label);
      await draftList.getByRole('option').first().click();
      assert.equal(await computer.inputValue(),'');
      const send=page.waitForRequest(request=>request.url().endsWith('/api/task-start'));
      await input.fill('Check paired '+label);
      await input.press('Enter');
      const route=(await send).postDataJSON();
      assert.deepEqual([route.computer,route.agent_computer,route.agent,route.model],['','pc1',agent,selector]);
      await page.locator('#task-draft').waitFor({state:'hidden'});
      await page.locator('#compose[data-task="fixture-new-task"]:not([inert]) #answer-text').waitFor();
    }
    // An old host still reports cloud grants. Only the independent worker's
    // direct CLIs and usable inference sources are eligible in this build.
    personalCloudEnabled=false;
    shareTeam=true;
    await reloadComposer();
    await page.locator('#thread').getByText('Сообщение из game',{exact:true}).waitFor();
    await page.locator('#task-new').click();
    await routes();
    await trigger.click();
    const sourceNames=()=>page.locator('#task-draft-model-source option').allTextContents();
    assert.deepEqual(await sourceNames(),['Все компьютеры','Мак','PC-1']);
    await chooseSource('PC-1');
    assert.deepEqual(await draftList.locator('.am-model-group-title:visible').allTextContents(),['Kotel']);
    await draftSearch.press('Escape');
    await updateRuntime('loaded');
    await newOn('ПК-1');
    await trigger.click();
    assert.deepEqual(await sourceNames(),['Все компьютеры','ПК-1','Мак']);
    await chooseSource('Мак');
    assert.deepEqual(await draftList.locator('.am-model-group-title:visible').allTextContents(),['Kotel']);
    const macModel=draftList.getByRole('option',{name:'Qwen3',exact:true});
    await macModel.hover();
    await builtIn.waitFor();
    assert.deepEqual(await submenu.getByRole('menuitemradio').allTextContents(),['Kotel Harness','OpenCode','Qwen Code','Pi','Codex CLI']);
    await builtIn.click();
    assert.equal(await computer.inputValue(),'pc1');
    assert.equal(await model.inputValue(),'local:la-run-net-kotel');
    await input.fill('Check the reverse inference path');
    await updateRuntime('unloaded');
    assert(await page.locator('#task-draft-send').isDisabled());
    await trigger.click();
    assert.deepEqual(await sourceNames(),['Все компьютеры','ПК-1']);
    await updateRuntime('unloaded','ram','on_demand');
    assert.deepEqual(await sourceNames(),['Все компьютеры','ПК-1','Мак']);
    await draftSearch.press('Escape');
    const sentLocal=page.waitForRequest(request=>request.url().endsWith('/api/task-start'));
    await input.press('Enter');
    const localRequest=(await sentLocal).postDataJSON();
    assert.deepEqual([localRequest.computer,localRequest.agent_computer,localRequest.agent,localRequest.model],['pc1',undefined,'local','la-run-net-kotel']);
    await page.locator('#task-draft').waitFor({state:'hidden'});
    await page.locator('#compose[data-task="fixture-new-task"]:not([inert]) #answer-text').waitFor();
    await reloadComposer();
    await page.locator('#thread').getByText('Сообщение из game',{exact:true}).waitFor();
    for(const cloud of [false,true]){
      if(cloud){
        teamCloudEnabled=true;
        await reloadComposer();
        await page.locator('#thread').getByText('Сообщение из game',{exact:true}).waitFor();
      }
      await page.locator('#task-new').click();
      await page.evaluate(id=>window.__kotelLocalAPI.setLocalAgentNames([],[],[
        {id:'team-model',name:'Team Qwen',computer:id,computer_name:'Студия',share_scope:'team',mode:'managed',state:'loaded',online:true}
      ],[{id:'kotel',version:'1.0.0'}]),teamID);
      await trigger.click();
      await chooseSource('Команда, Студия');
      assert.deepEqual(await draftList.locator('.am-model-group-title:visible').allTextContents(),cloud?['Kotel','Codex']:['Kotel']);
      if(cloud)await copies.click();
      else await modelOption('Team Qwen').click();
      const sent=page.waitForRequest(request=>request.url().endsWith('/api/task-start'));
      await input.fill('Team on local workspace');
      await input.press('Enter');
      const task=(await sent).postDataJSON();
      assert.equal(task.computer,'');
      if(cloud)assert.deepEqual([task.agent,task.agent_computer,task.model],['codex',teamID,high]);
      else{
        assert.equal(task.agent,'local');
        assert.equal(bindings.at(-1).endpoint_id,'net:'+teamID+':team-model');
      }
      await page.locator('#task-draft').waitFor({state:'hidden'});
      await page.locator('#compose[data-task="fixture-new-task"]:not([inert]) #answer-text').waitFor();
    }
    apiEnabled=true;
    await reloadComposer();
    await page.locator('#thread').getByText('Сообщение из game',{exact:true}).waitFor();
    await page.locator('#task-new').click();
    await trigger.click();
    await chooseSource('Мак');
    const apiGroup=modelMenu.locator('.am-model-group:visible').filter({hasText:'OpenAI API'});
    assert.equal(await apiGroup.locator('.am-model-group-title').textContent(),'OpenAI API');
    const subscription=modelMenu.locator('.am-model-group:visible').filter({hasText:'Codex'});
    assert.deepEqual(await subscription.locator('[role=option]').allTextContents(),
      ['Luna 6 High','Terra 6.1 Medium','Sol 6.2 Medium','Sol 6.2 High','Astra 6.2 Medium','Astra 6.2 High']);
    assert.equal(await apiGroup.locator('[role=option]').count(),4);
    assert.equal(await apiGroup.getByText('Terra 6.1 Medium').count(),0);
    assert.notEqual(await modelOption('Terra 6.1 Medium').getAttribute('aria-disabled'),'true');
    await apiGroup.getByText('Luna 6 High',{exact:true}).click();
    assert.equal(await model.inputValue(),'api-openai:gpt-6-luna[effort=high]');
    const paidStart=page.waitForRequest(request=>request.url().endsWith('/api/task-start'),{timeout:5000});
    await input.fill('API fixture');
    await input.press('Enter');
    const paid=(await paidStart).postDataJSON();
    assert.deepEqual([paid.computer,paid.agent,paid.agent_computer,paid.model],['','openai','local','gpt-6-luna[effort=high]']);
    await page.locator('#task-draft').waitFor({state:'hidden'});
    for(const [projectLabel,target,keyLabel,keyHost,label,selector] of [
      ['ПК-1','pc1','Мак','local','Luna 6 High','gpt-6-luna[effort=high]'],
      ['Мак','','ПК-1','pc1','Sol 6.2 High',high],
      ['ПК-1','pc1','ПК-1','pc1','Sol 6.2 High',high]
    ]){
      await page.locator('#compose[data-task="fixture-new-task"]:not([inert]) #answer-text').waitFor();
      await newOn(projectLabel);
      assert(!(await model.inputValue()).startsWith('api-openai:'));
      await trigger.click();
      await chooseSource(keyLabel);
      const apiModel=apiGroup.getByText(label,{exact:true});
      await apiModel.scrollIntoViewIfNeeded();
      await page.evaluate(()=>new Promise(done=>requestAnimationFrame(()=>requestAnimationFrame(done))));
      if(target && keyHost==='local'){
        await apiModel.locator('..').locator('.am-harness-arrow').click();
        const submenu=page.locator('.am-harness-menu:visible');
        await submenu.getByText('Pi',{exact:true}).waitFor();
        assert.equal(await submenu.locator('[aria-checked=true]').innerText(),'Pi');
        await submenu.getByText('Kotel Harness',{exact:true}).click();
      }else if(target){
        await apiModel.locator('..').locator('.am-harness-arrow').click();
        await page.locator('.am-harness-menu:visible').getByText('Pi',{exact:true}).click();
      }else await apiModel.click();
      const request=page.waitForRequest(request=>request.url().endsWith('/api/task-start'),{timeout:5000});
      await input.fill('Explicit API fixture');
      await input.press('Enter');
      const sent=(await request).postDataJSON();
      assert.equal(sent.harness,target&&keyHost==='pc1'?'pi':'kotel');
      assert.deepEqual([sent.computer,sent.agent,sent.agent_computer,sent.model],[target,'openai',keyHost,selector]);
      await page.locator('#task-draft').waitFor({state:'hidden'});
    }
    apiEnabled=false;
    onlyTeam=true;
    await reloadComposer();
    await page.locator('#thread').getByText('Сообщение из game',{exact:true}).waitFor();
    await page.locator('#task-new').click();
    await input.fill('Wait for an explicit choice');
    assert.equal(await model.inputValue(),'');
    assert.equal(await page.locator('#task-draft-send').isDisabled(),true);
    await trigger.click();
    await chooseSource('Команда, Студия');
    await copies.click();
    assert.equal(await page.locator('#task-draft-send').isDisabled(),false);
    assert.deepEqual(errors,[]);
    onlyTeam=false;teamProject=true;shareTeam=false;teamCloudEnabled=false;
    await reloadComposer();
    await page.locator('#task-new').click();
    await computer.selectOption(teamID,{force:true});
    assert.equal(await page.locator('#task-draft-access').evaluate(node=>node.value),'standard');
    assert(await page.locator('#task-draft-access').isDisabled());
    assert(await page.locator('#task-draft-add').isDisabled());
    assert.deepEqual(await model.locator('option').evaluateAll(os=>[...new Set(os.map(o=>o.value.split(':')[0]))]),['codex']);
    await model.selectOption('codex:'+high,{force:true});
    const submitted=page.waitForRequest(r=>r.url().endsWith('/api/task-start'),{timeout:5000});
    await input.fill('Team project fixture');
    await input.press('Enter');
    const request=(await submitted).postDataJSON();
    assert.deepEqual([request.computer,request.agent_computer,request.agent,request.model,request.access],[teamID,'local','codex',high,'standard']);
    assert.deepEqual(errors,[]);
    for(const allow of [false,true]){
      const id=allow?'second':'first';
      projectRequest={id,source:'Other network',project:'game',text:'File request '+id};
      await reloadComposer();
      const dialog=page.locator('#team-request');
      await dialog.waitFor();
      assert.equal(await dialog.locator('#team-request-text').innerText(),'File request '+id);
      assert.match(await dialog.locator('#team-request-source').innerText(),/Other network.*game/);
      const posted=page.waitForResponse(r=>r.url().endsWith('/api/server-action'),{timeout:5000});
      await dialog.locator(allow?'button[value=allow]':'button[value=deny]').click();
      await posted;
      await dialog.waitFor({state:'hidden'});
      assert.deepEqual(projectDecisions.at(-1),{action:'team-project-decide',revision:teamID,request_id:id,on:allow});
    }
    assert.equal(projectDecisions.length,2);
    assert.deepEqual(errors,[]);
    console.log('Composer commands passed');
  } finally {
    await browser.close();
  }
})().catch(error => { console.error(error); process.exitCode=1; });
