// Switch conversations using the real window and an isolated, delayed client.
const assert=require('node:assert/strict');
const fs=require('node:fs/promises');
const path=require('node:path');
const {projects,reply}=require('./check-window-project-split.cjs');
const playwright=require(process.env.PLAYWRIGHT_MODULE||'playwright');
const engine=process.env.BROWSER_ENGINE||'chromium';
const assets=path.resolve(__dirname,'../internal/localui/assets');
const base='http://127.0.0.1:18736/';
(async()=>{
  const browser=await playwright[engine].launch();
  const profile={},writes=[],errors=[],notes=[];
  try{
    const page=await browser.newPage({viewport:{width:1440,height:900}});
    page.setDefaultTimeout(6000);
    page.on('pageerror',error=>errors.push(error.message));
    const feeds=[],reads=[];
    await page.addInitScript(()=>{
      if(window===window.top)window.webkit={messageHandlers:{conversationAudio:{
        postMessage:message=>{window.lastAudio=message;}
      }}};
      const every=window.setInterval;
      window.checkTicks={};
      window.setInterval=(fn,ms,...args)=>{
        if(['pollWindowViews','pollActiveFeed'].includes(fn.name)){
          window.checkTicks[fn.name]=fn;return 0;
        }
        return every(fn,ms,...args);
      };
    });
    let delayed,loading,watching=false;
    const watches=[];
    await page.route(base+'**',async route=>{
      const request=route.request(),url=new URL(request.url()),p=url.pathname;
      if(p==='/task-pane'&&loading){loading(route);loading=null;return;}
      if(p==='/api/window-changes'){
        watches.push(url.searchParams.get('task'));
        if(url.searchParams.has('window'))return;
        return route.fulfill({json:{window:'one',feed:'first'}});
      }
      if(p==='/api/window'){
        const project=url.searchParams.get('project')||'game';
        reads.push(project);
        const json=reply(url,project,projects);
        if(watching)json.change_watch=true;
        return route.fulfill({json});
      }
      if(p==='/api/task')feeds.push(url.searchParams.get('id'));
      if(p==='/api/window-preferences'){
        if(request.method()==='GET')return route.fulfill({json:profile});
        const patch=request.postDataJSON();
        writes.push(patch);Object.assign(profile,patch);
        return route.fulfill({json:{ok:true}});
      }
      if(p==='/api/pick')return route.fulfill({json:{ok:true,attachments:[{path:'memo.txt',data:'YWJj'}]}});
      if(p==='/api/task-note'){
        notes.push(request.postDataJSON());
        if(delayed){delayed(route);delayed=null;return;}
        return route.fulfill({json:{ok:true}});
      }
      if(p.startsWith('/api/'))return route.fulfill({json:reply(url,url.searchParams.get('project')||'game',projects)});
      if(p==='/'||p==='/task-pane'){
        const body=(await fs.readFile(path.join(assets,'index.html'),'utf8'))
          .replace('data-window-setup="off"','data-window-setup="on"')
          .replace('<html ','<html data-profile-settings="true" ')
          .replace('id="am-concept"','id="am-concept" class="am-task-sidebar-preview"');
        return route.fulfill({contentType:'text/html; charset=utf-8',body});
      }
      if(!/^\/(fonts\/)?[a-zA-Z0-9_.-]+$/.test(p))return route.abort();
      return route.fulfill({path:path.join(assets,p.slice(1))});
    });
    const row=id=>page.locator('#machines .am-sidebar-task[data-sidebar-focus*="'+id+'"]');
    const box=page.locator('#answer-text');
    const send=page.locator('#answer-send');
    const open=async id=>{
      await row(id).click();
      await page.locator('#compose[data-task="'+id+'"]:not([inert]) #answer-text').waitFor();
    };
    const cell=id=>page.locator('[data-task-pane="'+id+'"]');
    const flush=()=>page.evaluate(()=>window.messengerFlushPreferences());
    const load=async()=>{
      await page.goto(base+'#fixture');
      await page.locator('#boot-cover').waitFor({state:'hidden'});
      await row('game-4').waitFor();
    };
    await load();
    await open('game-4');
    await box.fill('Сохранить мой текст');
    await page.locator('#answer-add').click();
    await page.locator('#task-draft-file').click();
    const attachment=page.locator('#compose .am-attachment');
    await attachment.waitFor();
    await box.evaluate(el=>el.setSelectionRange(3,7));
    await open('site-1');
    assert.equal(await box.inputValue(),'');
    assert.equal(await attachment.count(),0);
    await box.fill('Только для сайта');
    await open('game-4');
    assert.equal(await box.inputValue(),'Сохранить мой текст');
    assert.equal(await attachment.count(),1);
    assert.deepEqual(await box.evaluate(el=>[el.selectionStart,el.selectionEnd]),[3,7]);
    const pending=new Promise(resolve=>{delayed=resolve;});
    await send.click();
    const held=await pending;
    await open('site-1');
    assert.equal(await box.inputValue(),'Только для сайта');
    assert.equal(await send.isEnabled(),true,'another task is still waiting for a response');
    await send.click();
    await page.locator('#answer-send').waitFor({state:'hidden'});
    assert.equal(notes[1].task,'site-1');
    assert.equal(notes[1].attachments,undefined);
    await box.fill('Следующая реплика');
    await held.fulfill({status:503,json:{ok:false,state:'unconfirmed'}});
    await open('game-4');
    await page.locator('#answer-status').filter({hasText:/\S/}).waitFor();
    const failureNotice=await page.locator('#answer-status').boundingBox();
    assert.ok(failureNotice.y+failureNotice.height<=(await box.boundingBox()).y);
    assert.equal(await box.inputValue(),'Сохранить мой текст');
    assert.equal(await attachment.count(),1);
    assert.equal(notes.length,2);
    await send.click();
    await send.waitFor({state:'hidden'});
    assert.deepEqual(notes[2],notes[0],'manual retry must keep the original attachment and operation ID');
    await open('site-1');
    assert.equal(await box.inputValue(),'Следующая реплика');
    await open('game-4');
    assert.equal(await box.inputValue(),'');
    assert.equal(await attachment.count(),0);
    const accepted=new Promise(resolve=>{delayed=resolve;});
    await box.fill('Подтверждение задержалось');
    await send.click();
    const slow=await accepted;
    await open('site-1');
    await box.fill('Не стирать этот текст');
    await slow.fulfill({json:{ok:true}});
    await page.waitForFunction(()=>!window.messengerReplies.sending.has('game-4'));
    assert.equal(await box.inputValue(),'Не стирать этот текст');
    await open('game-4');
    assert.equal(await box.inputValue(),'','the acknowledged message must not reappear');
    await flush();
    assert.doesNotMatch(JSON.stringify(writes),/Только для сайта|Сохранить мой текст|memo\.txt|Следующая реплика/);
    console.log(engine+' switched drafts and retried one unconfirmed request');

    // Place a previously unopened chat below the current one.
    const start=await row('game-1').locator('.am-sidebar-task-title').boundingBox();
    const target=await page.locator('#task-layout > .am-chat').boundingBox();
    const x=start.x+start.width/2,y=start.y+start.height/2;
    await page.mouse.move(x,y);await page.mouse.down();
    await page.mouse.move(x+16,y,{steps:5});
    await page.mouse.move(target.x+target.width/2,target.y+target.height-12,{steps:8});
    await page.mouse.move(target.x+target.width/2+1,target.y+target.height-12);
    await page.locator('.am-pane-preview').waitFor();
    await page.mouse.up();
    const vertical=async()=>{
      await cell('game-1').frameLocator('iframe').locator('#answer-text').waitFor();
      const top=await cell('game-4').boundingBox(),bottom=await cell('game-1').boundingBox();
      assert(bottom.y>=top.y+top.height-1&&bottom.width===top.width,'expected a vertical split');
    };
    await vertical();
    await flush();
    assert.deepEqual(JSON.parse(profile['kotel-pane-layout']),{axis:'y',children:['game-4','game-1']});
    // A duplicate or malformed tab cannot activate a half-built workspace.
    const tabs=JSON.parse(profile['kotel-task-panes']);
    profile['kotel-task-panes']=JSON.stringify([...tabs,tabs[0],{...tabs[0],id:867,title:{}}]);
    await page.reload();
    await vertical();
    assert.equal(await page.locator('.am-pane-cell').count(),2);
    await row('game-2').click();
    await cell('game-2').frameLocator('iframe').locator('#answer-text').waitFor();
    await flush();
    assert.deepEqual(JSON.parse(profile['kotel-pane-layout']),{axis:'y',children:['game-4','game-2']});
    assert.equal(profile['kotel-active-pane'],'game-2');
    assert.equal(await cell('game-1').count(),0,'clean displaced document was retained');
    await cell('game-2').frameLocator('iframe').locator('#answer-text').fill('Оставить в панели');
    await row('game-1').click();
    await vertical();
    await row('game-2').click();
    assert.equal(await cell('game-2').frameLocator('iframe').locator('#answer-text').inputValue(),'Оставить в панели');

    // Replace the top slot with a different task, hiding the main document.
    await row('game-4').click();
    await row('game-1').click();
    await cell('game-1').frameLocator('iframe').locator('#answer-text').waitFor();
    await flush();
    feeds.length=0;reads.length=0;
    const refresh=page.waitForResponse(r=>new URL(r.url()).pathname==='/api/task'&&new URL(r.url()).searchParams.get('id')==='game-1');
    await page.evaluate(()=>window.checkTicks.pollWindowViews());
    await refresh;
    assert.equal(feeds.includes('game-4'),false,'hidden conversation was polled');
    assert.equal(reads.length,1,'identical fallback reads share a single response');
    const frame=id=>cell(id).frameLocator('iframe');
    await frame('game-1').locator('[data-read-message]').first().evaluate(button=>button.click());
    await page.evaluate(()=>{
      window.kotelConversationAudio({playing:window.lastAudio.id});
      window.kotelConversationAudio({playback_error:true});
    });
    assert.equal(await frame('game-1').locator('#answer-status[data-kind=bad] .am-notice-icon').count(),1);
    assert.equal(await frame('game-2').locator('#answer-status').textContent(),'','unrelated pane received a playback error');
    assert.equal(await page.locator('#answer-status').textContent(),'','hidden primary received a playback error');
    await page.evaluate(()=>{
      window.kotelConversationAudio({playing:'sample'});
      window.kotelConversationAudio({playback_error:true});
    });
    assert.equal(await frame('game-2').locator('#answer-status').textContent(),'','voice preview leaked into chat');
    for(const [result,kind] of Object.entries({sent:'good',denied:'warning','alerts-off':'warning',error:'bad'})){
      await page.evaluate(result=>window.kotelNotificationResult(result),result);
      for(const id of ['notification-test-status','window-setup-notification-status']){
        assert.equal(await page.locator('#'+id+'[data-kind='+kind+'] .am-notice-icon').count(),1);
      }
    }
    const pendingClose=new Promise(resolve=>{delayed=resolve;});
    await frame('game-1').locator('#answer-text').fill('Ответ после закрытия вкладки');
    await frame('game-1').locator('#answer-send').click();
    const inFlight=await pendingClose;
    await cell('game-1').locator('.am-pane-tab .am-close-x').click();
    await row('game-1').click();
    const returned=frame('game-1').locator('#answer-text');
    await returned.waitFor();
    assert.equal(await returned.inputValue(),'Ответ после закрытия вкладки');
    await inFlight.fulfill({status:503,json:{ok:false,state:'unconfirmed'}});
    await frame('game-1').locator('#answer-status[data-kind=bad] .am-notice-icon').waitFor();
    assert.equal(await returned.isEditable(),true);
    assert.equal(notes.length,5,'the closed pane must never retry on its own');
    await frame('game-1').locator('#answer-send').click();
    await frame('game-1').locator('#answer-send').waitFor({state:'hidden'});
    assert.deepEqual(notes[5],notes[4]);
    await row('game-2').click();
    assert.equal(await frame('game-2').locator('#answer-text').inputValue(),'Оставить в панели');
    const opening=new Promise(resolve=>{loading=resolve;});
    await row('site-1').click();
    const slowFrame=await opening;
    await row('game-1').click();
    await frame('game-1').locator('#answer-text').waitFor();
    await slowFrame.abort();
    assert.equal(await cell('site-1').count(),0,'a displaced loading document was retained');
    console.log(engine+' restored a new vertical split and replaced its focused chat');

    // The last visible tab also owns a hidden sibling with a draft.
    await frame('game-1').locator('#answer-text').fill('Закрываю весь набор вкладок');
    await frame('game-1').locator('#answer-add').click();
    await frame('game-1').locator('#task-draft-file').click();
    await frame('game-1').locator('#compose .am-attachment').waitFor();
    await page.locator('.am-pane-tab .am-close-x:visible').first().click();
    await page.locator('.am-pane-board').waitFor({state:'detached'});
    await open('game-1');
    assert.equal(await box.inputValue(),'Закрываю весь набор вкладок');
    assert.equal(await attachment.count(),1);
    await open('game-2');
    assert.equal(await box.inputValue(),'Оставить в панели');
    await flush();
    assert.doesNotMatch(JSON.stringify(writes),/Закрываю весь набор вкладок|Оставить в панели|memo\.txt/);

    // Closing a new-task form by choosing another conversation must not
    // restart the old chat's watch, even briefly.
    assert.deepEqual(JSON.parse(profile['kotel-task-panes']),[]);
    profile['messenger-project']='game';
    watching=true;
    const watchFor=id=>page.waitForRequest(r=>{
      const url=new URL(r.url());
      return url.pathname==='/api/window-changes'&&url.searchParams.get('task')===id&&url.searchParams.has('window');
    });
    await Promise.all([watchFor('game-4'),page.reload()]);
    await Promise.all([watchFor(''),page.locator('#task-new').click()]);
    watches.length=0;
    await Promise.all([watchFor('site-1'),open('site-1')]);
    assert.equal(watches.includes('game-4'),false,'restarted a hidden chat watch');
    assert.deepEqual(errors,[]);
  }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
