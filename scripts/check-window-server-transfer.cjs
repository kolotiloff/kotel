const assert = require('node:assert/strict');
const path = require('node:path');
const fs = require('node:fs/promises');
const playwright = require(process.env.PLAYWRIGHT_MODULE || 'playwright');
const engine = process.env.BROWSER_ENGINE || 'chromium';
const assets = path.resolve(__dirname, '../internal/localui/assets');

(async () => {
  const browser = await playwright[engine].launch();
  try {
    const page = await browser.newPage({locale:'ru', viewport:{width:1100,height:760}});
    const errors = [];
    page.on('pageerror', error => errors.push(error.message));
    await page.addInitScript(()=>{
      window.copies=[];
      Object.defineProperty(navigator,'clipboard',{value:{async writeText(text){
        if(window.blockCopy)throw new Error('clipboard denied');
        window.copies.push(text);
      }}});
    });
    const local = {connected:true, reachable:true, broker_id:'network', device_id:'local-peer'};
    const remote = {id:'other-peer', name:'PC-1', age:0};
    let transfer, sent, finishStart, rejectStart=false;
    const pending = new Promise(resolve => { finishStart = resolve; });
    const status = () => ({host:{addresses:[],devices:[]}, member:local, peers:[remote], transfer});
    await page.route('**/*', async route => {
      const {pathname} = new URL(route.request().url());
      if (pathname === '/') {
        const html = await fs.readFile(path.join(assets,'index.html'),'utf8');
        return route.fulfill({contentType:'text/html; charset=utf-8',body:html.replace('id="am-concept"','id="am-concept" class="am-task-sidebar-preview"')});
      }
      if (pathname === '/api/server') return route.fulfill({json:status()});
      if (pathname === '/api/server-action') {
        sent = route.request().postDataJSON();
        if(rejectStart)return route.fulfill({status:400,json:{error:'соединение отклонено: private-message'}});
        await pending;
        return route.fulfill({json:{ok:true,result:status()}});
      }
      if (pathname.startsWith('/api/')) {
        const json = {
          '/api/window':{computer_name:'MacBook',project:'',projects:[],agents:[],tasks:[],shared:[],tasks_enabled:true},
          '/api/agent-setup-status':[],
          '/api/discovery':{agents:[]}
        }[pathname] || {ok:true};
        return route.fulfill({json});
      }
      if (!/^\/(fonts\/)?[a-zA-Z0-9_.-]+$/.test(pathname)) return route.abort();
      return route.fulfill({path:path.join(assets,pathname)});
    });
    await page.goto('http://127.0.0.1:18744/#fixture');
    await page.locator('#boot-cover').waitFor({state:'hidden'});
    await page.click('#settings-open');
    await page.click('.am-settings-nav [data-tab=server]');
    const row = device => page.locator('#team-local-roster [data-device="'+device+'"]');
    const move = page.getByRole('menuitem',{name:'Перенести сервер сюда',exact:true});
    const message = page.locator('#network-transfer-text');
    const copy = page.locator('#network-transfer-copy');
    const dialog = page.locator('#network-transfer-dialog');
    const details = page.locator('#network-transfer-open');
    const close = page.locator('#network-transfer-close');
    const timer = page.locator('#network-transfer-time');
    await row('local').click({button:'right'});
    assert(await move.isEnabled());
    await move.click();
    const startRequest=page.waitForRequest(request=>request.url().endsWith('/api/server-action'));
    await page.click('#confirm-go');
    await startRequest;
    await message.getByText('Запускаем перенос сервера…').waitFor({state:'attached'});
    assert(await dialog.isVisible());
    assert(await timer.isVisible());
    assert.equal(await close.textContent(),'Свернуть');
    assert.deepEqual(sent,{action:'server-transfer',device:'local-peer'});
    transfer = {id:'xfr-0123456789abcdef',target:'local-peer',target_name:'MacBook',state:'preparing',
      created_at:'2026-12-23T12:15:00Z',address:'192.0.2.1:47100',fingerprint:'private-fingerprint'};
    finishStart();
    await message.getByText(/Подготовка переноса/).waitFor();
    assert(await copy.isHidden());
    assert(await page.locator('#network-transfer-box + table').isVisible());
    await close.click();
    assert(await dialog.isHidden());
    await row('other-peer').click({button:'right'});
    assert(await move.isDisabled());
    await page.keyboard.press('Escape');
    transfer = {...transfer,state:'copying'};
    await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')));
    await page.locator('#network-transfer-summary').getByText(/Передача данных/).waitFor();
    assert(await dialog.isHidden());
    await details.click();
    await message.getByText(/Передача данных/).waitFor({timeout:10000});
    assert(await page.locator('#network-transfer-cancel').isHidden());
    assert(await copy.isHidden());
    transfer = {...transfer,state:'uncertain',error:'VPS не подтвердил связь с новым сервером, проверка связи не удалась: ожидание ответа (15001 мс): сервер 192.0.2.1:47100 не ответил вовремя. sk-test-only'};
    await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')));
    await message.getByText(/VPS не подтвердил связь с новым сервером/).waitFor({timeout:10000});
    assert.equal(await close.textContent(),'Закрыть');
    assert.equal(await copy.textContent(),'Скопировать диагностику');
    await copy.click();
    await copy.getByText('Скопировано',{exact:true}).waitFor();
    assert.deepEqual(await page.evaluate(()=>window.copies),[
      'Результат переноса не подтверждён\nПопытка — xfr-0123456789abcdef\nНачало переноса — 2026-12-23T12:15:00Z\nЭтап переноса — Проверка связи с новым сервером\nСеть — ожидание ответа (15001 мс)\nПричина сбоя — Истекло время ожидания ответа'
    ]);
    await page.keyboard.press('Escape');
    await row('other-peer').click({button:'right'});
    assert(await move.isDisabled());
    await page.keyboard.press('Escape');
    await details.click();
    transfer = {...transfer,state:'failed',id:'invalid-invite',created_at:'private-data',error:'VPS не видит новый адрес. private-error'};
    await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')));
    await message.getByText(/VPS не видит новый адрес/).waitFor({timeout:10000});
    await copy.click();
    assert.equal(await page.evaluate(()=>window.copies[1]),'Перенос сервера не выполнен\nПричина сбоя — Причина не определена');
    await page.evaluate(()=>{window.blockCopy=true;});
    await copy.click();
    await copy.getByText('Не удалось скопировать',{exact:true}).waitFor();
    await page.mouse.click(10,10);
    await dialog.waitFor({state:'hidden'});
    await row('local').click({button:'right'});
    assert(await move.isEnabled());
    await page.keyboard.press('Escape');
    await details.click();
    transfer = {...transfer,state:'completed',created_at:'2026-12-23T12:15:00Z',updated_at:'2026-12-23T12:15:35Z',error:''};
    await page.evaluate(()=>document.dispatchEvent(new Event('visibilitychange')));
    await message.getByText(/Сервер сети перенесён/).waitFor({timeout:10000});
    assert(await copy.isHidden());
    assert.equal(await page.evaluate(()=>window.copies.length),2);
    assert.match(await timer.textContent(),/35с$/);
    await close.click();
    // A rejected command has no new transfer ID and must not reuse the previous one.
    rejectStart=true;
    await page.evaluate(()=>{window.blockCopy=false;});
    await row('local').click({button:'right'});
    await move.click();
    await page.click('#confirm-go');
    await message.getByText(/соединение отклонено/).waitFor();
    await copy.click();
    assert.match(await page.evaluate(()=>window.copies[2]),/^Ошибка команды переноса сервера\nВремя события — [\dT:.-]+Z\nПричина сбоя — Сервер отклонил соединение$/);
    assert.deepEqual(errors,[]);
    console.log(engine+': transfer progress, minimize and reopen, action locks and safe diagnostics passed');
  } finally { await browser.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
