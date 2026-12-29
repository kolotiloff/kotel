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
  page.on('pageerror',e=>errors.push(String(e)));
  await page.route(origin+'/**',async route=>{
   const url=new URL(route.request().url()),p=url.pathname;
   if(p==='/api/server-action'&&route.request().method()==='POST'){
    const q=route.request().postDataJSON();
    if(q.action.startsWith('storage-')){
     commands.push(q);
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
  await page.locator('#settings-open').click();
  await page.locator('.am-settings-nav [data-tab=storage]').click();
  const device=page.locator('.am-storage-device').filter({hasText:host.name}).first();
  await device.waitFor();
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
  const automatic=page.getByRole('switch',{name:'Автоочистка при нехватке места'});
  assert.equal(await automatic.getAttribute('aria-checked'),'true');
  await automatic.click();assert.equal(await automatic.getAttribute('aria-checked'),'false');
  await automatic.click();
  const limit=page.locator('#storage-limit_mib');
  assert.equal(await limit.evaluate(n=>getComputedStyle(n).textAlign),'end');
  await limit.fill('5120');await limit.press('Enter');
  await page.waitForFunction(()=>!document.getElementById('storage-limit_mib').disabled);
  assert.equal(snapshot.rules.default.limit_mib,5120);
  await limit.fill('4096');await limit.press('Tab');
  await page.waitForFunction(()=>!document.getElementById('storage-limit_mib').disabled);
  assert.equal(snapshot.rules.default.limit_mib,4096);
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
  await page.getByRole('button',{name:'Область настроек'}).click();
  await page.getByRole('option',{name:'Моя сеть',exact:true}).click();
  await table.waitFor();
  assert.deepEqual(errors,[]);
  console.log('Network settings, selected gateway and confirmed remote cleanup passed.');
 }finally{await browser.close();}
}
run().catch(e=>{console.error(e);process.exitCode=1;});
