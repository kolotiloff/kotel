// Display a storage report through the normal Settings UI. All data is synthetic.
const assert=require('node:assert/strict');
const fs=require('node:fs/promises');
const path=require('node:path');
const {projects,reply}=require('./check-window-project-split.cjs');
const pw=require(process.env.PLAYWRIGHT_MODULE||'playwright');
const assets=path.resolve(__dirname,'../internal/localui/assets');
async function run(){
 const browser=await pw[process.env.BROWSER_ENGINE||'webkit'].launch();
 try{
  const origin='http://127.0.0.1:17840';
  const page=await browser.newPage({locale:'ru-RU',colorScheme:'dark',viewport:{width:1250,height:900}});
  const prefs={auto:true,trim_pictures:false,limit_mib:4096,reserve_mib:1024,keep:100,chat_mib:512};
  const report={measured:new Date().toISOString(),total:1610612736,free:4294967296,databases:800000000,gateway_bytes:102400,images:104857600,packages:209715200,cache:20971520,count:20,old_images:10000000,chat_bytes:32768,old_chat_bytes:0,preview:'b'.repeat(64)};
  const snapshot=process.env.KOTEL_STORAGE_FIXTURE?JSON.parse(await fs.readFile(process.env.KOTEL_STORAGE_FIXTURE,'utf8')):{
   network:'fixture',self:'mac',host:'host',revision:'a'.repeat(64),rules:{default:prefs,overrides:{}},
   devices:[{id:'host',name:'VPS',report},{id:'mac',name:'MacBook',report}]};
  const host=snapshot.devices.find(d=>d.id===snapshot.host);
  const errors=[],commands=[];
  let refreshMode='unsupported',pendingCleanup=false,pollAttempt=0,releaseResults;
  const resultsGate=new Promise(resolve=>{releaseResults=resolve;});
  const unsupported='Для обновления замеров хранилища обновите Котёл на шлюзе.';
  const refreshedTime=new Date(Date.now()+300000).toISOString();
  function refreshView(complete){
   const next=structuredClone(snapshot);
   for(const d of next.devices){
    const measured=d.id===host.id;
    d.refresh={id:'fixture-round',status:complete?(measured?'fresh':'offline'):'pending'};
    if(complete&&measured)d.report={...d.report,measured:refreshedTime,total:123456789};
    if(complete&&!measured)delete d.report;
   }
   if(complete)for(const [status,name] of [['timeout','PC-1'],['unsupported','Mac mini'],['error','Laptop-2']]){
    next.devices.push({id:status,name,refresh:{id:'fixture-round',status,detail:'fixture '+status}});
   }
   return next;
  }
  page.on('pageerror',e=>errors.push(String(e)));
  await page.route(origin+'/**',async route=>{
   const url=new URL(route.request().url()),p=url.pathname;
   if(p==='/api/server-action'&&route.request().method()==='POST'){
    const q=route.request().postDataJSON();
    if(q.action.startsWith('storage-')){
     commands.push(q);
     if(q.action==='storage-list'&&refreshMode==='reset')return route.fulfill({status:503,json:{error:'сервер test недоступен: read: connection reset by peer'}});
     if(q.action==='storage-clean'){
      pendingCleanup=true;
      const next=structuredClone(snapshot);
      next.devices.find(d=>d.id===q.device).pending={kind:'cache'};
      return route.fulfill({json:{ok:true,result:next}});
     }
     if(q.action==='storage-refresh'){
      assert.equal(q.storage.network,snapshot.network);
      assert.ok(!q.device,'one request covers the network');
      if(refreshMode==='unsupported')return route.fulfill({status:400,json:{error:unsupported}});
      if(refreshMode==='lost')return route.abort('failed');
      return route.fulfill({json:{ok:true,result:refreshView(false)}});
     }
     if(q.action==='storage-status'){
      assert.equal(q.storage.network,snapshot.network);
      if(pendingCleanup){pendingCleanup=false;return route.fulfill({json:{ok:true,result:snapshot}});}
      if(refreshMode==='success'){
       if(pollAttempt++<2)return route.fulfill({status:503,json:{error:'сервер test недоступен: read: connection reset by peer'}});
       await resultsGate;
       return route.fulfill({json:{ok:true,result:refreshView(true)}});
      }
     }
     if(q.action==='storage-rules'){
       if(q.device)snapshot.rules.overrides[q.device]=q.storage.policy;
       else snapshot.rules.default=q.storage.policy;
       snapshot.revision=String(commands.length).padStart(64,'0');
     }
     return route.fulfill({json:{ok:true,result:snapshot}});
    }
   }
   if(p.startsWith('/api/'))return route.fulfill({json:reply(url,url.searchParams.get('project')||'game',projects)});
   if(p==='/')return route.fulfill({contentType:'text/html; charset=utf-8',body:(await fs.readFile(path.join(assets,'index.html'),'utf8')).replace('id="am-concept"','id="am-concept" class="am-task-sidebar-preview"')});
   if(!/^\/(fonts\/)?[\w.-]+$/.test(p))return route.abort();
   return route.fulfill({path:path.join(assets,p.slice(1))});
  });
  await page.goto(origin+'/#fixture');
  await page.evaluate(()=>{
   window.storageNotices=[];
   new MutationObserver(()=>window.storageNotices.push(document.querySelector('#storage-status').textContent))
    .observe(document.querySelector('#storage-status'),{childList:true,subtree:true});
  });
  await page.locator('#settings-open').click();
  await page.locator('.am-settings-nav [data-tab=storage]').click();
  const device=page.locator('.am-storage-device').filter({hasText:host.name}).first();
  await device.waitFor();
  assert.deepEqual(await page.evaluate(()=>window.storageNotices.filter(Boolean)),[]);
  const scopeRow=page.locator('#storage-scope-row');
  assert.equal(await scopeRow.evaluate(row=>row.closest('.am-card')===null),true);
  const capture=async name=>{
   if(process.env.SCREENSHOT_DIR){
    await page.mouse.move(1,1);
    await page.screenshot({animations:'disabled',path:path.join(process.env.SCREENSHOT_DIR,name+'.png')});
   }
  };
  const table=page.getByRole('table',{name:'Компьютеры моей сети'});
  assert.equal(await table.getByRole('columnheader').count(),4);
  const initialPolicy={...snapshot.rules.default};
  const megabytes=mib=>mib*1048576/1e6;
  const shownMB=mib=>Number(megabytes(mib).toFixed(2));
  const used=await device.locator('td').nth(1).innerText();
  const formatted=bytes=>new Intl.NumberFormat('ru-RU',{maximumFractionDigits:bytes<1e6?6:2}).format(bytes/(bytes>=1e9?1e9:1e6))+(bytes>=1e9?' ГБ':' МБ');
  assert.equal(used,formatted(host.report.total));
  assert.equal(await device.locator('td').nth(2).innerText(),formatted(host.report.free));
  const limit=page.getByRole('spinbutton',{name:'Лимит Котла, MB',exact:true});
  const chat=page.getByRole('spinbutton',{name:'Лимит вложений общего чата, MB',exact:true});
  assert.equal(await limit.evaluate(n=>getComputedStyle(n).textAlign),'end');
  assert.equal(Number(await limit.inputValue()),shownMB(initialPolicy.limit_mib));
  const exactRussian=new Intl.NumberFormat('ru',{maximumFractionDigits:6});
  if(shownMB(initialPolicy.limit_mib)!==megabytes(initialPolicy.limit_mib))assert.equal(await limit.getAttribute('title'),exactRussian.format(megabytes(initialPolicy.limit_mib))+' MB');
  assert.equal(Number(await chat.getAttribute('min')),megabytes(1));
  assert.equal(Number(await chat.getAttribute('max')),megabytes(512));
  const automatic=page.getByRole('switch',{name:'Автоочистка при нехватке места'});
  assert.equal(await automatic.getAttribute('aria-checked'),'true');
  await automatic.click();assert.equal(await automatic.getAttribute('aria-checked'),'false');
  await automatic.click();
  async function setNumber(field,value,key='Tab'){
   await field.fill(String(value));await field.press(key);
   await page.waitForFunction(()=>!document.querySelector('.am-storage-rules :disabled'));
  }
  await setNumber(limit,5000,'Enter');
  assert.deepEqual(snapshot.rules.default,{...initialPolicy,limit_mib:4768});
  assert.equal(Number(await limit.inputValue()),shownMB(4768));
  // The maximum rounds upward and the minimum rounds upward too. Accept both
  // the exact and displayed bounds without changing an equivalent policy.
  await setNumber(limit,shownMB(1048576));
  assert.equal(snapshot.rules.default.limit_mib,1048576);
  assert.equal(await limit.evaluate(n=>{
   const style=getComputedStyle(n),ctx=document.createElement('canvas').getContext('2d');
   ctx.font=style.font;
   return ctx.measureText(n.value).width+parseFloat(style.paddingLeft)+parseFloat(style.paddingRight)+16<=n.clientWidth;
  }),true,'maximum quota fits alongside the number control');
  const upperWrites=commands.length;
  await setNumber(limit,megabytes(1048576));
  assert.equal(Number(await limit.inputValue()),shownMB(1048576));
  assert.equal(commands.length,upperWrites);
  await setNumber(limit,megabytes(128));
  assert.equal(snapshot.rules.default.limit_mib,128);
  const lowerWrites=commands.length;
  await setNumber(limit,shownMB(128));
  assert.equal(commands.length,lowerWrites);
  await setNumber(limit,megabytes(initialPolicy.limit_mib));
  await setNumber(chat,megabytes(1));
  assert.deepEqual(snapshot.rules.default,{...initialPolicy,chat_mib:1});
  const writes=commands.length;
  await setNumber(chat,1.05);
  assert.equal(Number(await chat.inputValue()),shownMB(1));
  assert.equal(commands.length,writes,'equivalent limits must not write policy');
  await setNumber(chat,megabytes(initialPolicy.chat_mib));
  assert.deepEqual(snapshot.rules.default,initialPolicy);
  assert.equal(await page.locator('#storage-details').getByRole('button',{name:'Сохранить',exact:true}).count(),0);
  await capture('storage-network');
  await device.click();
  assert.equal(await page.locator('#storage-scope').inputValue(),host.id);
  assert.equal(await page.locator('#storage-scope option:checked').innerText(),host.name);
  const lastMeasure=page.locator('#storage-details .am-card-head').first();
  assert.equal(await lastMeasure.getByRole('heading').evaluate(h=>getComputedStyle(h).fontWeight),'600');
  assert.equal(await lastMeasure.getByRole('heading').innerText(),'Последний замер');
  assert.equal(await lastMeasure.locator('time').getAttribute('datetime'),host.report.measured);
  const settings=page.locator('#storage-details .am-storage-rules');
  assert.equal(await settings.evaluate(card=>card.children[1].getBoundingClientRect().top-card.firstElementChild.getBoundingClientRect().bottom),16);
  await capture('storage-usage');
  await settings.scrollIntoViewIfNeeded();
  await capture('storage-device');
  await page.getByRole('button',{name:/Очистить кэш/}).click();
  await page.locator('#confirm-dialog[open]').waitFor();
  assert.ok((await page.locator('#confirm-text').textContent()).includes(host.name));
  await capture('storage-confirm');
  await page.locator('#confirm-go').click();
  await page.waitForFunction(()=>!document.getElementById('confirm-dialog').open);
  assert.equal(commands.at(-1).action,'storage-clean');assert.equal(commands.at(-1).device,host.id);
  assert.equal(commands.at(-1).storage.preview,host.report.preview);
  await page.getByText('Очистка ожидает подтверждения компьютера').waitFor({state:'hidden'});
  assert.equal(commands.at(-1).action,'storage-status');
  assert.equal(commands.filter(q=>q.action==='storage-refresh').length,0,'opening and cleanup do not request new measurements');
  await page.getByRole('button',{name:'Область настроек'}).click();
  await page.getByRole('option',{name:'Моя сеть',exact:true}).click();
  await table.waitFor();
  const refresh=page.locator('#storage-refresh'),notice=page.locator('#storage-status');
  assert.equal(await refresh.innerText(),'Проверить место');
  const actionCount=name=>commands.filter(cmd=>cmd.action===name).length;
  await refresh.click();
  await notice.getByText(unsupported).waitFor();
  assert.equal(await device.locator('td').nth(1).innerText(),used,'an old gateway keeps the known measurement');
  refreshMode='lost';
  await refresh.click();
  const readsAfterLoss=await page.waitForRequest(req=>req.url().endsWith('/api/server-action')&&req.postDataJSON().action==='storage-status');
  await (await readsAfterLoss.response()).finished();
  assert.equal(actionCount('storage-refresh'),2,'uncertain delivery only checks the read-only status');
  assert.equal(await device.locator('td').nth(1).innerText(),used);
  refreshMode='success';
  await refresh.click();
  await device.getByText('Идёт замер').waitFor();
  assert.equal(await refresh.isDisabled(),true);
  await page.getByRole('button',{name:'Повторить',exact:true}).waitFor();
  assert.equal(pollAttempt,2,'a single missed report must not flash Retry');
  assert.equal(await notice.textContent(),'');
  await page.getByRole('button',{name:'Повторить',exact:true}).click();
  await device.click();
  await limit.fill('4321.12');
  releaseResults();
  const measured=page.locator('#storage-details .am-card-head time');
  await page.waitForFunction(time=>document.querySelector('#storage-details time')?.dateTime===time,refreshedTime);
  assert.equal(await measured.getAttribute('datetime'),refreshedTime);
  assert.equal(await limit.inputValue(),'4321.12','arriving reports preserve the current draft');
  assert.equal(await limit.evaluate(n=>document.activeElement===n),true,'polling keeps the editing cursor in place');
  assert.equal(actionCount('storage-refresh'),3,'retrying a status read does not restart measurements');
  await setNumber(limit,shownMB(initialPolicy.limit_mib));
  await page.getByRole('button',{name:'Область настроек'}).click();
  await page.getByRole('option',{name:'Моя сеть',exact:true}).click();
  const offline=page.locator('.am-storage-device').filter({hasText:'Не в сети'}).first();
  assert.equal(await offline.locator('td').nth(1).innerText()==='—',false,'the offline device keeps its previous report');
  assert.equal(await device.locator('td').nth(1).innerText(),'123,46 МБ');
  assert.equal(await device.getByText('Обновлено',{exact:true}).count(),1);
  for(const [state,label] of [['error','Ошибка замера'],['timeout','Время ожидания истекло'],['unsupported','Требуется обновление Котла']]){
   const visible=state==='error'?label+'. fixture error':label;
   assert.equal(await table.getByText(visible,{exact:true}).getAttribute('title'),'fixture '+state);
  }
  await capture('storage-refresh-results');
  refreshMode='reset';
  await page.locator('.am-settings-nav [data-tab=server]').click();
  const failedList=page.waitForResponse(r=>r.url().endsWith('/api/server-action')&&r.request().postDataJSON().action==='storage-list');
  await page.locator('.am-settings-nav [data-tab=storage]').click();
  await (await failedList).finished();
  assert.equal(await notice.textContent(),'');
  assert.equal(await device.locator('td').nth(1).innerText(),'123,46 МБ');
  assert.deepEqual(await page.evaluate(()=>window.storageNotices.filter(t=>/Загрузка|reset by peer/.test(t))),[]);
  refreshMode='success';
  host.report={...host.report,total:999000000,free:1000000000};
  await page.evaluate(()=>localStorage.setItem('messenger-lang','en'));
  await page.reload();
  await page.locator('#settings-open').click();
  await page.locator('.am-settings-nav [data-tab=storage]').click();
  await page.getByRole('spinbutton',{name:'Kotel limit, MB',exact:true}).waitFor();
  assert.equal(await page.getByRole('spinbutton',{name:'Keep free, MB',exact:true}).inputValue(),String(shownMB(initialPolicy.reserve_mib)));
  assert.equal(await page.getByRole('spinbutton',{name:'Gateway chat media limit, MB',exact:true}).inputValue(),String(shownMB(initialPolicy.chat_mib)));
  assert.equal(await device.locator('td').nth(1).innerText(),'999 MB');
  assert.equal(await device.locator('td').nth(2).innerText(),'1 GB');
  assert.equal(await refresh.innerText(),'Check disk space');
  const englishChat=page.getByRole('spinbutton',{name:'Gateway chat media limit, MB',exact:true});
  refreshMode='unsupported';
  await refresh.click();
  await notice.getByText('Update Kotel on the gateway to refresh storage measurements.').waitFor();
  const beforeInvalid=commands.length;
  await setNumber(englishChat,1,'Enter');
  assert.equal(await englishChat.evaluate(n=>n.validity.rangeUnderflow),true);
  assert.equal(commands.length,beforeInvalid,'out-of-range values must not write policy');
  assert.deepEqual(errors,[]);
  console.log('Network settings, selected gateway and confirmed remote cleanup passed.');
 }finally{await browser.close();}
}
run().catch(e=>{console.error(e);process.exitCode=1;});
