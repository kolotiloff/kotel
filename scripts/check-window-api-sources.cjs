// Exercise the shared catalog and independent API switches without sending credentials.
const assert=require('node:assert/strict');
const fs=require('node:fs/promises');
const path=require('node:path');
const playwright=require(process.env.PLAYWRIGHT_MODULE||'playwright');
const assets=path.resolve(__dirname,'../internal/localui/assets');
const engine=process.env.BROWSER_ENGINE||'chromium';

(async()=>{
  const browser=await playwright[engine].launch({headless:true});
  try {
    const page=await browser.newPage({viewport:{width:1180,height:850},colorScheme:'dark'});
    page.setDefaultTimeout(7500);
    const errors=[],apiCalls=[],contextWrites=[];
    const contextSettings={revision:'first',network:true,limits:{'gpt-6.2-sol':872000,'gpt-6.3-astra':872000},choices:{'gpt-6.2-sol':0,'gpt-6.3-astra':-1}};
    const catalogs=JSON.parse(await fs.readFile(path.join(assets,'../../modelcatalog/catalog.json'),'utf8'));
    page.on('pageerror',e=>errors.push(e.message));
    async function reloadFixture(){
      // In WebKit, navigation during the periodic snapshot fetch can report
      // an access-control error. Reload between polls, with errors still fatal.
      if(engine==='webkit'){
        const snapshot=await page.waitForResponse(r=>new URL(r.url()).pathname==='/api/window');
        assert.equal(snapshot.status(),200);
        assert.equal(await snapshot.finished(),null);
      }
      await page.reload();
    }
    const settings={available:{local:['kotel','pi']}};
    await page.route('**/*',async route=>{
      const req=route.request(),p=new URL(req.url()).pathname;
      const send=json=>route.fulfill({json});
      if(p==='/api/server-action'&&req.postDataJSON().action==='codex-context'){
        const data=req.postDataJSON();
        if(data.choices){
          contextWrites.push(data);
          Object.assign(contextSettings.choices,data.choices);
          assert.equal(data.revision,contextSettings.revision);
          contextSettings.revision=contextWrites.length===1?'second':'third';
        }
        return send({ok:true,result:contextSettings});
      }
      if(p==='/api/api-source-status')return send({ok:true,result:{...settings,configured:true,enabled:true,harness:'kotel'}});
      if(p==='/api/model-catalog'){
        const provider=new URL(req.url()).searchParams.get('provider');
        return send({models:catalogs[provider],limit:12});
      }
      if(p==='/api/server-action'||p==='/api/openai-settings'||p==='/api/agent-models')apiCalls.push(p);
      if(p.startsWith('/api/'))return send({
        '/api/window':{computer_name:'MacBook',project:'demo',folder:'/fixture',projects:[{name:'demo',folder:'/fixture'}],openai_models:{local:['gpt-6-luna[effort=high]','gpt-6.2-sol[effort=medium]']},agents:[{agent:'codex',cli:'/fixture/codex',models:['gpt-6-luna[effort=high]','gpt-6.2-sol[effort=medium]']},{agent:'antigravity',models:['Gemini 4 Neon']}],tasks:[],shared:[],tasks_enabled:true},
        '/api/discovery':{agents:[]},
        '/api/server':{host:{addresses:[],devices:[]},member:{device_id:'mac'},team_source_id:'ta-'+'b'.repeat(32),peers:[{id:'pc',name:'Desktop',age:0,ready:{accept:true,projects:['demo']}}]},
        '/api/sleep-mode':{mode:'off'},'/api/task-metadata-notices':{ok:true,result:[]}
      }[p]||{ok:true});
      if(p==='/'){
        const html=(await fs.readFile(path.join(assets,'index.html'),'utf8')).replace('id="am-concept"','id="am-concept" class="am-task-sidebar-preview"');
        return route.fulfill({contentType:'text/html; charset=utf-8',body:html.replace('<script src="/app.js"','<script src="/api-sources.js" defer></script><script src="/app.js"')});
      }
      if(!/^\/(fonts\/)?[a-zA-Z0-9_.-]+$/.test(p))return route.abort();
      return route.fulfill({path:path.join(assets,p)});
    });
    await page.goto('http://127.0.0.1:43283/#fixture');
    await page.locator('#boot-cover').waitFor({state:'hidden'});
    const screen=async name=>{if(process.env.SCREENSHOT_DIR)await page.screenshot({path:path.join(process.env.SCREENSHOT_DIR,engine+'-'+name+'.png')});};
    {
      await page.locator('[data-tab=agents]').click();
      const codex=page.locator('article[data-provider=codex]');
      await codex.getByRole('button',{name:'Настройки',exact:true}).click();
      const openContext=page.getByRole('button',{name:'Изменить контекст моделей'});
      await openContext.click();
      const dialog=page.locator('#agent-context-dialog'),closeContext=dialog.locator('#agent-context-close');
      const model=dialog.locator('#agent-context-model'),mode=dialog.locator('#agent-context-mode'),tokens=dialog.locator('#agent-context-tokens');
      await dialog.locator('#agent-context-fields').waitFor();
      assert.equal(await model.inputValue(),'gpt-6.3-astra');
      assert.equal(await mode.inputValue(),'max');
      assert.match(await dialog.innerText(),/872.000/);
      assert.match(await dialog.innerText(),/всех компьютерах сети/);
      assert.equal(await tokens.isVisible(),false);
      const capture=async name=>{
        if(!process.env.SCREENSHOT_DIR)return;
        await page.mouse.move(2,2);
        await dialog.screenshot({path:path.join(process.env.SCREENSHOT_DIR,engine+'-context-'+name+'.png')});
      };
      await capture('max');
      await dialog.locator('[popovertarget="agent-context-mode-menu"]').click();
      await page.locator('#agent-context-mode-menu [data-value="custom"]').click();
      await tokens.fill('872001');
      await tokens.blur();
      assert.equal(contextWrites.length,0);
      assert.match(await dialog.innerText(),/Проверьте размер/);
      await tokens.fill('400000');
      await capture('custom');
      const customWrite=page.waitForResponse(r=>r.url().endsWith('/api/server-action')&&r.request().postDataJSON().choices?.['gpt-6.3-astra']===400000);
      await tokens.blur();
      await customWrite;
      await model.selectOption('gpt-6.2-sol',{force:true});
      assert.equal(await mode.inputValue(),'auto');
      await model.selectOption('gpt-6.3-astra',{force:true});
      assert.equal(await tokens.inputValue(),'400000');
      await closeContext.click();
      await dialog.waitFor({state:'hidden'});
      assert.deepEqual(contextWrites,[{action:'codex-context',revision:'first',choices:{'gpt-6.3-astra':400000}}]);
      await openContext.click();
      await tokens.waitFor();
      assert.equal(await tokens.inputValue(),'400000');
      const autoWrite=page.waitForResponse(r=>r.url().endsWith('/api/server-action')&&r.request().postDataJSON().choices?.['gpt-6.3-astra']===0);
      await mode.selectOption('auto',{force:true});
      await autoWrite;
      await closeContext.click();
      assert.deepEqual(contextWrites.at(-1),{action:'codex-context',revision:'second',choices:{'gpt-6.3-astra':0}});
      await page.click('#agent-setup-close');
      await reloadFixture();
      await page.locator('#boot-cover').waitFor({state:'hidden'});
    }
    const keys=page.locator('#api-endpoints-roster');
    const openai=keys.getByRole('switch',{name:'OpenAI API'});
    await page.waitForSelector('#api-endpoints-roster [data-source=api-openai] [aria-checked=true]');
    assert.equal(await keys.getByRole('switch').count(),3);
    assert.equal(await page.locator('#api-models-section .am-settings-roster').count(),1);
    assert.equal(await page.locator('#models-api').innerText(),'API-ключи');
    assert.equal(await keys.locator('h3 span').innerText(),'API-ключи');
    assert.equal(await keys.locator('h3 #api-endpoint-add').count(),1);
    assert.equal(await page.locator(':is([data-screen=agents],.am-local-section) > .am-access-note').count(),0);
    await screen('sources');
    await keys.getByRole('button',{name:'Настройки OpenAI API'}).click();
    const dialog=page.locator('#api-key-dialog');
    const key=dialog.locator('input[type=password]');
    const clickOutside=async target=>{
      const rect=await target.boundingBox();
      await page.mouse.click(rect.x+rect.width+12,rect.y+rect.height/2);
      assert.equal(await target.isVisible(),false);
      assert.ok(await page.locator('#settings-dialog').isVisible());
    };
    async function checkDividers(){
      const rows=await dialog.locator('.am-setting-row:visible').evaluateAll(items=>items.map(item=>{
        const style=getComputedStyle(item);
        return [style.borderTopWidth,style.paddingTop];
      }));
      assert.deepEqual(rows[0],['0px','0px']);
      assert.ok(rows.length>1&&rows.slice(1).every(([width])=>width==='1px'));
    }
    await checkDividers();
    assert.equal(await key.inputValue(),'');
    assert.equal(await key.getAttribute('placeholder'),'••••••••••••');
    assert.doesNotMatch(await dialog.innerText(),/Предпросмотр|Тестовый ключ|Подставить пример|Удалить ключ/);
    await key.press('Backspace');
    assert.equal(await key.getAttribute('placeholder'),'Ключ помечен для удаления');
    await dialog.getByRole('button',{name:'Закрыть',exact:true}).click();
    await keys.getByRole('button',{name:'Настройки OpenAI API'}).click();
    assert.equal(await key.getAttribute('placeholder'),'••••••••••••');
    await key.fill('abc');
    await key.press('Backspace');
    assert.equal(await key.inputValue(),'ab');
    await key.clear();
    await dialog.locator('#api-models-open').click();
    const apps=page.locator('#agent-model-options [role=switch]');
    async function expectCatalog(expected){
      const ids=expected.map(option=>option.model).sort();
      await page.waitForFunction(n=>document.querySelectorAll('#agent-model-options [role=switch]').length===n,ids.length);
      assert.deepEqual((await apps.evaluateAll(rows=>rows.map(row=>row.dataset.model))).sort(),ids);
    }
    await expectCatalog(catalogs.codex);
    await screen('source-detail');
    const sol=page.locator('#agent-model-options [data-model="gpt-6.2-sol[effort=medium]"]');
    const astra=page.locator('#agent-model-options [data-model="gpt-6.3-astra[effort=max]"]');
    assert.equal(await astra.getAttribute('aria-checked'),'false');
    const ultra=page.locator('#agent-model-options [data-model="gpt-6.3-astra[effort=ultra]"]');
    assert.equal(await ultra.getAttribute('aria-checked'),'false');
    assert.match(await ultra.getAttribute('aria-label'),/Astra.*Ultra/);
    await ultra.click();
    assert.equal(await ultra.getAttribute('aria-checked'),'true');
    await sol.click();
    await page.click('#agent-model-close');
    await page.click('#api-models-open');
    await expectCatalog(catalogs.codex);
    assert.equal(await sol.getAttribute('aria-checked'),'false');
    assert.equal(await ultra.getAttribute('aria-checked'),'true');
    await ultra.click();
    await astra.click();
    await page.click('#agent-model-close');
    await screen('source-settings');
    await dialog.locator('#api-key-harness').selectOption('pi',{force:true});
    assert.equal(await dialog.getByRole('switch').count(),0);
    await dialog.getByRole('button',{name:'Закрыть',exact:true}).click();
    await openai.click();
    assert.equal(await openai.getAttribute('aria-checked'),'false');
    await openai.click();
    for(const [name,options] of [['Google',catalogs.antigravity.filter(m=>m.model.startsWith('gemini-'))],['Anthropic',catalogs.claude]]){
      await keys.getByRole('button',{name:'Настройки '+name+' API'}).click();
      await checkDividers();
      await page.click('#api-models-open');
      await expectCatalog(options);
      await clickOutside(page.locator('#agent-model-picker'));
      assert.ok(await dialog.isVisible());
      await key.fill('discard-me');
      const box=await dialog.boundingBox();
      await page.mouse.move(box.x+60,box.y+20);
      await page.mouse.down();
      await page.mouse.move(box.x+box.width+12,box.y+20);
      await page.mouse.up();
      assert.ok(await dialog.isVisible());
      await clickOutside(dialog);
      await keys.getByRole('button',{name:'Настройки '+name+' API'}).click();
      assert.equal(await key.inputValue(),'');
      await dialog.getByRole('button',{name:'Закрыть',exact:true}).click();
    }
    await page.click('#api-endpoint-add');
    await checkDividers();
    const name=dialog.getByLabel('Название',{exact:true});
    assert.equal(await name.getAttribute('placeholder'),'Например, OpenRouter');
    assert.equal(await name.inputValue(),'');
    assert.equal(await key.getAttribute('placeholder'),'Если сервис требует ключ');
    assert.equal(await dialog.getByRole('switch').count(),0);
    await screen('source-add');
    await name.fill('Studio');
    await dialog.getByLabel('Адрес API').fill('https://example.com/v1');
    await page.click('#api-models-open');
    await page.fill('#agent-model-search','model');
    await page.click('#agent-model-add');
    await page.click('#agent-model-close');
    await dialog.getByRole('button',{name:'Добавить',exact:true}).click();
    const studio=keys.getByRole('switch',{name:'Studio API'});
    await studio.waitFor();
    assert.equal(await studio.getAttribute('aria-checked'),'false');
    assert.equal(await page.evaluate(()=>window.apiSources.choices({id:''}).some(([id])=>id.endsWith(':model'))),false);
    await studio.click();
    assert.equal(await studio.getAttribute('aria-checked'),'true');
    assert.equal(await page.evaluate(()=>window.apiSources.choices({id:''}).some(([id])=>id.endsWith(':model'))),true);
    assert.equal(await keys.getByRole('switch').count(),4);
    const editStudio=keys.getByRole('button',{name:'Настройки Studio API'});
    await editStudio.click();
    await key.fill('example');
    await dialog.getByRole('button',{name:'Подключить',exact:true}).click();
    await dialog.getByRole('button',{name:'Закрыть',exact:true}).click();
    await editStudio.click();
    assert.equal(await key.getAttribute('placeholder'),'••••••••••••');
    await key.press('Backspace');
    await dialog.getByRole('button',{name:'Удалить ключ',exact:true}).click();
    await page.click('#confirm-go');
    await dialog.getByRole('button',{name:'Закрыть',exact:true}).click();
    await editStudio.click();
    assert.equal(await key.getAttribute('placeholder'),'Если сервис требует ключ');
    assert.equal(await dialog.getByLabel('Адрес API').inputValue(),'https://example.com/v1');
    await dialog.getByRole('button',{name:'Закрыть',exact:true}).click();
    assert.equal(await page.evaluate(()=>window.apiSources.choices({id:''}).some(([id])=>id.endsWith(':model'))),true);
    const google=keys.getByRole('switch',{name:'Google API'});
    await google.click();
    await key.fill('example');
    await dialog.getByRole('button',{name:'Подключить',exact:true}).click();
    await dialog.getByRole('button',{name:'Закрыть',exact:true}).click();
    await google.click();
    await keys.getByRole('button',{name:'Настройки Google API'}).click();
    await key.press('Backspace');
    await dialog.getByRole('button',{name:'Удалить ключ',exact:true}).click();
    await page.click('#confirm-go');
    await dialog.getByRole('button',{name:'Закрыть',exact:true}).click();
    assert.equal(await google.getAttribute('aria-checked'),'false');
    await google.click();
    assert.equal(await key.getAttribute('placeholder'),'Введите API-ключ');
    await dialog.getByRole('button',{name:'Закрыть',exact:true}).click();
    // Both built-in and custom services use the agent and model action order.
    const add=await keys.locator('#api-endpoint-add').boundingBox();
    const gears=keys.locator('[data-source] [role=switch] + .am-card-icon:last-child');
    assert.equal(await gears.count(),4);
    for(const gear of await gears.all()){
      const [toggle,button]=await gear.evaluate(node=>[node.previousElementSibling,node].map(el=>el.getBoundingClientRect().toJSON()));
      assert.ok(toggle.right<button.left);
      assert.ok(Math.abs(toggle.y+toggle.height/2-button.y-button.height/2)<=1);
      assert.ok(Math.abs(button.right-add.x-add.width)<=1);
    }
    await page.click('#models-local');
    assert.equal(await keys.isVisible(),false);
    await page.click('.am-settings-nav [data-tab=harness]');
    await screen('harness');
    await page.click('.am-settings-nav [data-tab=permissions]');
    assert.equal(await page.locator('#permissions-network').count(),0);
    assert.equal(await page.locator('#team-local-toggle').isDisabled(),true);
    assert.equal(await page.locator('#team-api-toggle').isDisabled(),true);
    assert.equal(await page.locator('#team-sharing-status').isVisible(),false);
    assert.match(await page.locator('#team-api-toggle').locator('..').getAttribute('title'),/Фоновый клиент/);
    assert.equal(await page.locator('#team-project-policy').inputValue(),'ask');
    assert.deepEqual(await page.locator('#team-project-policy option').allTextContents(),['Не разрешать','Спрашивать каждый раз','Всегда разрешать']);
    await screen('permissions');
    await page.click('#settings-close');
    await page.click('#task-new');
    const picker=page.locator('#task-draft-model');
    await page.waitForSelector('#task-draft-model option[value^="api-openai:"]',{state:'attached'});
    const values=await picker.locator('option').allTextContents();
    assert.equal(values.filter(name=>name.startsWith('Codex ')).length,2,values);
    assert.equal(new Set(values.filter(name=>name.startsWith('OpenAI API '))).size,2,values);
    assert.equal(await picker.locator('option[value="api-openai:gpt-6.3-astra[effort=max]"]').count(),1);
    assert.equal(await picker.locator('option[value="api-openai:gpt-6.2-sol[effort=medium]"]').count(),0);
    assert.equal(await picker.locator('option[value="codex:gpt-6.2-sol[effort=medium]"]').count(),1);
    await page.click('[popovertarget="task-draft-model-menu"]');
    await screen('picker');
    await page.locator('#task-draft-model-menu [data-value="api-openai:gpt-6.3-astra[effort=max]|h=pi"]').click();
    assert.equal(await picker.inputValue(),"api-openai:gpt-6.3-astra[effort=max]|h=pi");
    const notice=page.locator('#task-draft-status');
    assert(!(await notice.textContent()).includes('Обновите'));
    await page.fill('#task-draft-text','example');
    assert.match(await notice.textContent(),/Обновите Котёл.*OpenAI API/);
    assert.equal(await page.locator('#task-draft-send').isDisabled(),true);
    await page.locator('#task-draft-computer').selectOption('pc',{force:true,timeout:2000});
    await page.evaluate(()=>{
      const ep={mode:'managed',state:'unloaded',share_scope:'my_network',online:true};
      const host={...ep,computer:'pc1',computer_name:'PC-1'};
      window.__kotelLocalAPI.setLocalAgentNames([],[
        {...ep,id:'ep-mac',name:'Qwen 3',runtime_state:'unloaded'}
      ],[
        {...host,id:'ep-q4',name:'Qwen 4'},
        {...host,id:'ep-manual',name:'Manual',auto_load_blocked:true},
        {...host,id:'ep-private',name:'Private',share_scope:'local'},
        {...host,id:'ep-team',name:'Team',computer:'ta-'+'a'.repeat(32),share_scope:'all'}
      ],[{id:'kotel',version:'1'}]);
    });
    const missing=picker.locator('option[value^="unavailable:"]');
    assert.deepEqual(await missing.evaluateAll(rows=>rows.map(row=>[row.localRoute.title,row.disabled])),[['Qwen 3',true],['Qwen 4',true]]);
    await page.click('[popovertarget="task-draft-model-menu"]');
    assert.equal(await page.locator('#task-draft-model-source option[value="pc1"]').count(),1);
    const source=page.locator('#task-draft-model-source');
    for(const [host,name] of [['pc1','Qwen 4'],['mac','Qwen 3']]){
      await source.selectOption(host,{force:true,timeout:2000});
      const row=page.locator('#task-draft-model-menu [role=option]:visible').filter({hasText:name});
      assert.equal(await row.count(),1);
      assert.equal(await row.getAttribute('aria-disabled'),'true');
      assert.equal(await page.locator('#task-draft-model-menu .am-select-empty').isVisible(),false);
      await screen('source-'+host);
    }
    const apiRow=page.locator('#task-draft-model-menu [data-value="api-openai:gpt-6.3-astra[effort=max]"]');
    assert(await apiRow.isVisible());
    assert.equal(await apiRow.getAttribute('data-source'),'mac');
    assert.notEqual(await apiRow.getAttribute('aria-disabled'),'true');
    await screen('remote-api-on');
    await source.selectOption('@',{force:true});
    assert(!await apiRow.isVisible());
    await page.keyboard.press('Escape');
    const remote=picker.locator('option').filter({hasText:'Antigravity'}).first();
    await remote.waitFor({state:'attached'});
    await picker.selectOption(await remote.getAttribute('value'),{force:true,timeout:2000});
    assert.equal(await page.locator('#task-draft-send').isDisabled(),true);
    await page.keyboard.press('Enter');
    assert.equal(apiCalls.length,0);
    await reloadFixture();
    await page.waitForSelector('#api-endpoints-roster [data-source=api-openai] [aria-checked=true]');
    await page.click('#settings-close');
    await page.click('#task-new');
    await page.locator('#task-draft-computer').selectOption('pc',{force:true});
    await page.click('[popovertarget="task-draft-model-menu"]');
    await source.selectOption('mac',{force:true});
    const restoredAPI=page.locator('#task-draft-model-menu [data-value^="api-openai:"]:visible');
    assert.equal(await restoredAPI.count(),2);
    assert.notEqual(await restoredAPI.first().getAttribute('aria-disabled'),'true');
    assert.equal(await restoredAPI.first().getAttribute('data-source'),'mac');
    await screen('remote-api-restored');
    assert.equal(await page.evaluate(()=>window.apiSources.choices({id:'ta-'+'a'.repeat(32)},{id:'mac'}).length),0);
    assert.equal(apiCalls.length,0);
    assert.deepEqual(errors,[]);
    console.log(engine,'API source picker passed');
  } finally {await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
