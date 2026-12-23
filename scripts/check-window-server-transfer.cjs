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
    const local = {connected:true, reachable:true, broker_id:'network', device_id:'local-peer'};
    const remote = {id:'other-peer', name:'PC-1', age:0};
    let transfer, sent, finishStart;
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
    await row('local').click({button:'right'});
    assert(await move.isEnabled());
    await move.click();
    await page.click('#confirm-go');
    await message.getByText('Запускаем перенос сервера…').waitFor({state:'attached'});
    assert.deepEqual(sent,{action:'server-transfer',device:'local-peer'});
    transfer = {id:'transfer', target:'local-peer', target_name:'MacBook', state:'preparing'};
    finishStart();
    await message.getByText(/Подготовка переноса/).waitFor();
    assert(await page.locator('#network-transfer-box + table').isVisible());
    await row('other-peer').click({button:'right'});
    assert(await move.isDisabled());
    await page.keyboard.press('Escape');
    transfer = {...transfer,state:'copying'};
    await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')));
    await message.getByText(/Передача данных/).waitFor({timeout:10000});
    assert(await page.locator('#network-transfer-cancel').isHidden());
    transfer = {...transfer,state:'uncertain',error:'VPS не подтвердил связь с новым сервером'};
    await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')));
    await message.getByText(/VPS не подтвердил связь с новым сервером/).waitFor({timeout:10000});
    await row('other-peer').click({button:'right'});
    assert(await move.isDisabled());
    await page.keyboard.press('Escape');
    transfer = {...transfer,state:'failed',error:'VPS не видит новый адрес'};
    await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')));
    await message.getByText(/VPS не видит новый адрес/).waitFor({timeout:10000});
    await row('local').click({button:'right'});
    assert(await move.isEnabled());
    assert.deepEqual(errors,[]);
    console.log(engine+': local transfer action locks while active and shows the failure above the roster');
  } finally { await browser.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
