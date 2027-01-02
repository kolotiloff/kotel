// Exercise the real agent cards against isolated terminal and discovery replies.
const assert=require('node:assert/strict');
const fs=require('node:fs/promises');
const path=require('node:path');
const playwright=require(process.env.PLAYWRIGHT_MODULE||'playwright');
const assets=path.resolve(__dirname,'../internal/localui/assets');
const engine=process.env.BROWSER_ENGINE||'chromium';

(async()=>{
  const browser=await playwright[engine].launch({headless:true});
  try {
    const page=await browser.newPage({viewport:{width:950,height:760}});
    page.setDefaultTimeout(7500);
    const errors=[],uninstalls=[],installs=[],finishes=[];
    page.on('pageerror',e=>errors.push(e.message));
    const original='/fixture/old/codex',replacement='/fixture/new/codex';
    let cli=original,missing=false,reads=0,agent={provider:'codex',action:'install',id:'initial',state:'connected',cli};
    let removal=null;
    const apiCalls=[],endpointSaves=[];
    let copy='cancel-copy',login='';
    const loginActions=[];
    const endpoint={id:'fixture',name:'Fixture',mode:'remote',base_url:'https://example.org/v1',has_api_key:true};
    const settings={revision:'',configured:false,enabled:false,available:{local:['kotel','pi'],pc:['kotel']}};

    await page.addInitScript(()=>{
      window.approvalSignals=[];
      window.webkit={messageHandlers:{conversationAudio:{postMessage:message=>{
        if(message.action==='approval-attention')window.approvalSignals.push(message);
      }}}};
    });
    await page.route('**/*',async route=>{
      const req=route.request(),p=new URL(req.url()).pathname;
      const send=json=>route.fulfill({json});
      if(p==='/api/local-agents')return send({ok:true,result:{endpoints:[endpoint]}});
      if(p==='/api/local-endpoint-save'){
        const payload=req.postDataJSON();
        endpointSaves.push(payload);
        if(payload.clear_api_key)endpoint.has_api_key=false;
        if(payload.base_url)endpoint.base_url=payload.base_url.replace(/\/+$/,'');
        return send({ok:true,result:{endpoints:[endpoint]}});
      }
      if(p==='/api/cli-sign-in'){
        const data=req.postDataJSON();
        loginActions.push(data.action);
        if(data.action==='view')return send({ok:true,result:{computer:'Remote PC',peer:'test',provider:'Antigravity',paste:true,token:'test-only'}});
        if(data.action==='submit'){
          assert.equal(data.code,'example-code');
          login='';
        }
        return send({ok:true});
      }
      if(p==='/api/openai-settings'){
        const payload=req.postDataJSON();
        apiCalls.push(payload);
        if(payload.action==='copy-pending')return send({ok:true,result:{token:'one-'+copy,name:'Test PC',peer:'id-1'}});
        if(payload.action==='copy-decision')copy=payload.approve?'':'allow-copy';
        if(payload.action==='save')Object.assign(settings,{revision:'one',configured:true,enabled:payload.enabled,harness:payload.harness});
        if(payload.action==='delete')Object.assign(settings,{configured:false,enabled:false});
        if(payload.action==='toggle')settings.enabled=payload.enabled;
        if(payload.action==='harness')settings.harness=payload.harness;
        return send({ok:true,result:settings});
      }
      if(p==='/api/agent-uninstall'){
        uninstalls.push(req.postDataJSON());
        removal={ok:true,id:'attempt-'+uninstalls.length,action:'uninstall',provider:'codex',state:'unknown'};
        return send(removal);
      }
      if(p==='/api/agent-setup-status'){
        reads++;
        return send(removal?[agent,removal]:[agent]);
      }
      if(p==='/api/agent-install'){
        installs.push(req.postDataJSON());
        agent={ok:true,id:'next',provider:'codex',action:'install',state:'unknown'};
        return send(agent);
      }
      if(p==='/api/agent-setup-finish'){
        finishes.push(req.postDataJSON());
        agent.state='connected';
        cli=agent.cli;missing=false;
        return send(agent);
      }
      if(p==='/api/cli-sign-in-request'){
        assert.deepEqual(req.postDataJSON(),{Agent:'antigravity',Computer:'pc'});return send({ok:true,result:{request_id:'fixture-existing',state:'ready'}});
      }
      if(p==='/api/check-cli'){
        if(req.postDataJSON().provider==='antigravity')return send({ok:true,check:{version:{state:'reported',value:'1.6.7'},authentication:{state:'authenticated'},model_access:{state:'unavailable',reason:'location_unsupported'}}});
        const old=req.postDataJSON().cli===original;
        return send({ok:true,check:{version:{state:'reported',value:old?'1.0.0':'2.0.0'},authentication:{state:old?'authenticated':'not_authenticated'}}});
      }
      if(p.startsWith('/api/'))return send({
        '/api/window':{cli_approval:login,openai_copy:copy,project:'',projects:[],agents:[{agent:'codex',cli,cli_missing:missing,paused:true},{agent:'antigravity',cli:'/fixture/agy'}],tasks:[],shared:[],tasks_enabled:true},
        '/api/discovery':{agents:[missing?{provider:'codex',state:'not_found'}:{provider:'codex',state:'candidate_found',cli}]},
        '/api/server':{host:{addresses:[],devices:[]},member:{},peers:[{id:'pc',name:'Desktop',age:1}]},
        '/api/sleep-mode':{mode:'off'},'/api/task-metadata-notices':{ok:true,result:[]}
      }[p]||{ok:true});
      if(p==='/'){
        const html=(await fs.readFile(path.join(assets,'index.html'),'utf8')).replace('id="am-concept"','id="am-concept" class="am-task-sidebar-preview"');
        return route.fulfill({contentType:'text/html; charset=utf-8',body:html.replace('<script src="/app.js"','<script src="/api-keys.js" defer></script><script src="/app.js"')});
      }
      if(!/^\/(fonts\/)?[a-zA-Z0-9_.-]+$/.test(p))return route.abort();
      return route.fulfill({path:path.join(assets,p)});
    });
    await page.goto('http://127.0.0.1:43283/#fixture');
    await page.locator('#boot-cover').waitFor({state:'hidden'});
    const approval=page.locator('#openai-copy-dialog');
    await approval.waitFor();
    assert.match(await approval.innerText(),/Test PC/);
    assert.match(await approval.innerText(),/оплачиваться/);
    const decision=()=>page.waitForResponse(r=>r.url().endsWith('/api/openai-settings')&&r.request().postDataJSON().action==='copy-decision');
    await Promise.all([decision(),page.keyboard.press('Escape')]);
    await approval.waitFor();
    await Promise.all([decision(),approval.getByRole('button',{name:'Скопировать и включить'}).click()]);
    await approval.waitFor({state:'hidden'});
    assert.deepEqual(await page.evaluate(()=>window.approvalSignals),[
      {action:'approval-attention'},{action:'approval-attention'}
    ]);
    login='fixture-login';
    const loginBox=page.locator('#cli-sign-in-dialog');
    await loginBox.waitFor();
    assert.match(await loginBox.innerText(),/Remote PC/);
    await loginBox.getByRole('button',{name:'Открыть браузер'}).click();
    await loginBox.locator('input').fill('example-code');
    await loginBox.getByRole('button',{name:'Подтвердить вход'}).click();
    await loginBox.waitFor({state:'hidden'});
    assert.deepEqual(loginActions,['view','open','submit']);
    assert.deepEqual(apiCalls.filter(a=>a.action==='copy-decision'),[
      {action:'copy-decision',id:'cancel-copy',token:'one-cancel-copy',approve:false},
      {action:'copy-decision',id:'allow-copy',token:'one-allow-copy',approve:true}
    ]);
    await page.click('#settings-open');
    await page.click('.am-settings-nav [data-tab=agents]');
    const agy=page.locator('.am-agent-card[data-provider="antigravity"]');
    await agy.getByText('Вход выполнен',{exact:true}).waitFor();
    await agy.getByText('Модели недоступны. Google: Antigravity недоступен в этом регионе').waitFor();
    await agy.getByRole('button',{name:'Войти на другом компьютере'}).click();
    const remote=page.getByRole('dialog',{name:'Войти на другом компьютере'});
    await remote.getByRole('button',{name:'Продолжить'}).click();
    await remote.getByText('Вход выполнен',{exact:true}).waitFor();
    await remote.getByRole('button',{name:'Закрыть'}).click();
    assert.equal(await page.locator('#api-endpoints-roster').isVisible(),false);
    await page.click('.am-settings-nav [data-tab=models]');
    await page.click('#models-api');
    const keys=page.locator('#api-endpoints-roster'),modal=page.locator('#api-key-dialog');
    await keys.getByRole('switch').click();
    const field=modal.locator('input');
    assert.equal(await field.getAttribute('type'),'password');
    assert.equal(await field.getAttribute('placeholder'),'sk-…');
    await field.fill('sk-example');
    const options=modal.locator('select option');
    assert.deepEqual(await options.allTextContents(),['Kotel Harness','Pi']);
    assert.equal(await modal.getByRole('switch').count(),0);
    assert.deepEqual(await options.allTextContents(),['Kotel Harness','Pi']);
    await modal.getByRole('button',{name:'Подключить',exact:true}).click();
    await modal.waitFor({state:'hidden'});
    assert.deepEqual(apiCalls.at(-1),{action:'save',key:'sk-example',enabled:false,harness:'kotel',revision:''});
    await keys.getByText('Ключ сохранён, API выключен').waitFor();
    assert.equal(await keys.getByRole('switch').getAttribute('aria-checked'),'false');
    await keys.getByRole('switch').click();
    await keys.getByText('По умолчанию — Kotel Harness',{exact:true}).waitFor();
    const captions=await keys.locator('.am-access-text:has(#openai-hint) > p').evaluateAll(notes=>notes.map(note=>{
      const text=document.createRange();
      text.selectNodeContents(note);
      return [text.getBoundingClientRect().left,getComputedStyle(note).color];
    }));
    assert.equal(captions.length,2);
    assert.deepEqual(captions[1],captions[0],'the status and API hint should align and use the same muted color');
    if(process.env.API_CARD_SCREENSHOT)await keys.screenshot({path:process.env.API_CARD_SCREENSHOT});
    await keys.getByRole('button',{name:'Настройки API OpenAI'}).click();
    assert.equal(await field.getAttribute('placeholder'),'••••••••••••');
    assert.equal(await field.inputValue(),'');
    await field.fill('sk-replacement');
    assert.equal(await field.inputValue(),'sk-replacement');
    await field.clear();
    assert.equal(await field.evaluate(input=>input.matches(':placeholder-shown')),true);
    assert.equal(await modal.getByRole('switch').count(),0);
    const harnessWrite=page.waitForResponse(r=>r.url().endsWith('/api/openai-settings')&&r.request().postDataJSON().action==='harness');
    await modal.locator('select').selectOption('pi',{force:true});
    await harnessWrite;
    assert.deepEqual(apiCalls.at(-1),{action:'harness',harness:'pi',revision:'one'});
    assert(await modal.isVisible());
    await modal.getByRole('button',{name:'Закрыть',exact:true}).click();
    await keys.getByText('По умолчанию — Pi',{exact:true}).waitFor();
    await keys.getByRole('switch').click();
    await keys.locator('[aria-checked=false]').waitFor();
    assert.deepEqual(apiCalls.at(-1),{action:'toggle',enabled:false,revision:'one'});
    await keys.getByRole('button',{name:'Настройки API OpenAI'}).click();
    assert.equal(await field.inputValue(),'');
    assert.equal(await field.getAttribute('placeholder'),'••••••••••••');
    assert.equal(await modal.getByText('Удалить ключ',{exact:true}).count(),0);
    const beforeErase=apiCalls.length;
    await field.press('Backspace');
    assert.equal(await field.getAttribute('placeholder'),'Ключ помечен для удаления');
    await modal.getByRole('button',{name:'Закрыть',exact:true}).click();
    await keys.getByRole('button',{name:'Настройки API OpenAI'}).click();
    assert.equal(await field.getAttribute('placeholder'),'••••••••••••');
    assert.equal(apiCalls.length,beforeErase);
    await field.press('Backspace');
    await field.fill('sk-new');
    await field.press('Backspace');
    await modal.getByRole('button',{name:'Заменить ключ',exact:true}).click();
    await modal.waitFor({state:'hidden'});
    assert.equal(apiCalls.at(-1).action,'save');
    assert.equal(apiCalls.at(-1).key,'sk-ne');
    await keys.getByRole('button',{name:'Настройки API OpenAI'}).click();
    await field.press('Backspace');
    await modal.getByRole('button',{name:'Удалить ключ',exact:true}).click();
    await page.locator('#confirm-go').waitFor();
    assert.equal(apiCalls.at(-1).action,'save');
    await page.click('#confirm-go');
    await keys.getByText('Ключ не добавлен').waitFor();
    assert.deepEqual(apiCalls.at(-1),{action:'delete',revision:'one'});
    const editEndpoint=keys.locator('article').filter({hasText:'Fixture'}).getByRole('button',{name:'Настройки',exact:true});
    await editEndpoint.click();
    const endpointField=page.locator('#local-ep-key');
    assert.equal(await endpointField.getAttribute('placeholder'),'••••••••••••');
    await endpointField.press('Backspace');
    await page.fill('#local-ep-url',endpoint.base_url+'/');
    assert.equal(await endpointField.getAttribute('placeholder'),'Ключ помечен для удаления');
    await page.locator('#local-ep-url').blur();
    await page.click('#local-ep-key-action');
    await page.locator('#confirm-title').getByText('Удалить ключ?',{exact:true}).waitFor();
    await Promise.all([
      page.waitForResponse(r=>r.url().endsWith('/api/local-endpoint-save')&&r.request().postDataJSON().clear_api_key),
      page.click('#confirm-go')
    ]);
    assert.equal(endpointSaves.at(-1).clear_api_key,true);
    assert.equal(endpointSaves.at(-1).api_key,'');
    assert(endpointSaves.slice(0,-1).every(payload=>!payload.clear_api_key&&!payload.api_key));
    assert.equal(await endpointField.getAttribute('placeholder'),'Если сервис требует ключ');
    await page.click('#local-endpoint-close');
    await page.click('.am-settings-nav [data-tab=agents]');
    const card=page.locator('#agents article[data-provider=codex]');
    const action=name=>card.getByRole('button',{name,exact:true});
    const notices=page.locator('#notice-cards');
    const focus=()=>page.evaluate(()=>window.dispatchEvent(new Event('focus')));
    const remove=async()=>{
      await action('Удалить').click();
      await page.click('#confirm-go');
      await card.getByText('Терминал удаления открыт').waitFor();
      assert.deepEqual(uninstalls.at(-1),{provider:'codex',cli:original});
      assert.equal(await notices.getByText('CLI удалён').count(),0);
    };
    await card.getByText('Установлена версия 1.0.0').waitFor();
    await action('Выйти').waitFor();
    for(const [state,message] of [
      ['cancelled','Удаление отменено'],
      ['changed','Путь к CLI изменился. Ничего не удалено.'],
      ['failed','Не удалось подтвердить удаление CLI. Проверьте терминал.']
    ]){
      await remove();
      removal.state=state;
      await focus();
      const notice=notices.locator('.am-notice').filter({hasText:message});
      await notice.getByText(message).waitFor();
      await notice.getByRole('button',{name:'Закрыть',exact:true}).click();
      await notice.waitFor({state:'detached'});
      await action('Удалить').waitFor();
      await action('Выйти').waitFor();
      assert.equal(installs.length,0);
    }
    await remove();
    missing=true;agent.state='removed';delete agent.cli;
    removal.state='removed';
    // The terminal can finish without the window regaining focus.
    await notices.getByText('CLI удалён').waitFor();
    await card.getByText('Не установлен',{exact:true}).waitFor();
    await action('Установить').click();
    await card.getByText(/Дождитесь окончания установки/).waitFor();
    agent.state='found';agent.cli=replacement;
    await focus();
    await card.getByText('Установлена версия 2.0.0').waitFor();
    await action('Войти').waitFor();
    assert.equal(await action('Выйти').count(),0);
    assert.equal(await card.getByRole('switch').getAttribute('aria-checked'),'false');
    assert.equal(uninstalls.length,4);
    assert.deepEqual(installs,[{provider:'codex',action:'install'}]);
    assert.deepEqual(finishes,[{provider:'codex',action:'install',id:'next'}]);
    const [lastRead]=await Promise.all([
      page.waitForResponse(response=>response.url().endsWith('/api/agent-setup-status')),
      focus()
    ]);
    await lastRead.finished();
    await page.evaluate(()=>new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve))));
    assert.equal(await notices.getByText('CLI удалён').count(),1);
    assert.equal(finishes.length,1);
    assert.equal(errors.length,0,errors.join('\n'));
    console.log(engine+': removal, cancellation, changed launcher, failed cleanup and reinstallation passed ('+reads+' setup reads)');
  } finally {await browser.close();}
})().catch(err=>{console.error(err);process.exitCode=1;});
