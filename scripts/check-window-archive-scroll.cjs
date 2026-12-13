// T-413: exercise local archive scrolling with fictional transcripts.
const {strict: assert} = require('node:assert');
const fs = require('node:fs/promises');
const path = require('node:path');
const playwright = require(process.env.PLAYWRIGHT_MODULE || 'playwright');
const assets = path.resolve(__dirname, '../internal/localui/assets');

(async () => {
  const engine = process.env.BROWSER_ENGINE || 'chromium';
  const browser = await playwright[engine].launch({headless: true});
  try {
    const page = await browser.newPage({viewport: {width: 1100, height: 760}, locale: 'en'});
    page.setDefaultTimeout(5000);
    const errors = [];
    page.on('pageerror', error => errors.push(error.message));
    const at = '2026-12-02T10:00:00Z';
    const task = {id: 'archive', project: 'Game', title: 'Archived task', agent: 'codex',
      state: 'done', archived: true, finished_at: at, created_at: at, updated_at: at};
    const active = {...task, id: 'active', title: 'Active task', state: 'running', archived: false, finished_at: undefined};
    const measured = {...active, context_window: {used_tokens: 223, capacity_tokens: 475},
      telemetry: {tokens_per_sec: 10, avg_tokens_per_sec: 10, prompt_tokens: 200, cached_tokens: 120,
        cache_hit_percent: 60, output_tokens: 40, steps: [{step: 1, action: 'Answer', tokens_per_sec: 10}]}};
    const item = (kind, text, title) => ({kind, text, title, at, run: 1, author: 'worker', verified: true});
    const transcript = {
      '': {history_before: 'plan', items: [item('report', 'Latest reply.')]},
      plan: {history_before: 'hidden', items: [item('tool', 'Saved plan', 'work_plan')]},
      hidden: {history_before: 'earlier', items: [{...item('text', 'Post-report output'), description: 'after_report'}]},
      earlier: {history_before: 'start', items: [
        item('text', 'Earlier visible reply.\n\n'.repeat(70)), {...item('answer', 'A follow-up.'), author: 'owner'},
      ]},
      start: {items: [{...item('task', 'Opening message.'), author: 'owner'}]},
    };
    const reads = [];
    let releasePlan, releaseStart;
    const pendingStart = new Promise(resolve => { releaseStart = resolve; });
    const pendingPlan = new Promise(resolve => { releasePlan = resolve; });
    await page.route('http://127.0.0.1:18735/**', async route => {
      const url = new URL(route.request().url());
      if (url.pathname === '/api/task') {
        if (url.searchParams.get('id') === active.id) {
          return route.fulfill({json: {task: measured, items: [{...item('task', active.title), author: 'owner'}]}});
        }
        const before = url.searchParams.get('before') || '';
        reads.push(before);
        assert.equal(url.searchParams.get('history'), '1');
        if (before) assert.equal(url.searchParams.get('version'), 'v1');
        if (before === 'start') await pendingStart;
        if (before === 'plan') {
          await pendingPlan;
          if (reads.length === 2) return route.fulfill({status: 503});
        }
        assert(Object.hasOwn(transcript, before), 'unexpected archive cursor');
        const archived = {...task, context_window: {used_tokens: 120000, capacity_tokens: 475000},
          usage: {input_tokens: 9600000, cached_tokens: 9500000, output_tokens: 20000}};
        return route.fulfill({json: {task: archived, history_version: 'v1', owner_thread: true, ...transcript[before]}});
      }
      const api = {
        '/api/window': {project: 'Game', projects: [{name: 'Game'}], folder: '/fictional/Game',
          tasks: [active, task], agents: [], shared: [], tasks_enabled: true, computer_name: 'Fixture'},
        '/api/onboarding': {pending: false},
        '/api/client-info': {client: 'running', outdated: false},
        '/api/discovery': {agents: []},
      };
      if (url.pathname.startsWith('/api/')) return route.fulfill({json: api[url.pathname] || {ok: true}});
      const filename = ['/', '/task-pane'].includes(url.pathname) ? 'index.html' : url.pathname.slice(1);
      const types = {'.html': 'text/html', '.css': 'text/css', '.js': 'text/javascript', '.png': 'image/png'};
      const contentType = types[path.extname(filename)];
      if (!contentType || filename.includes('/')) return route.fulfill({status: 404, body: ''});
      let body = await fs.readFile(path.join(assets, filename)).catch(() => null);
      if (!body) return route.fulfill({status: 404, body: ''});
      if (filename === 'index.html') {
        body = body.toString().replace('id="am-concept"', 'id="am-concept" class="am-task-sidebar-preview"');
      }
      return route.fulfill({body, contentType});
    });
    await page.goto('http://127.0.0.1:18735/#fixture');
    await page.locator('#thread').getByText(active.title, {exact: true}).waitFor();
    await page.locator('#answer-tokens').click();
    const menu = page.locator('#answer-token-menu');
    await menu.waitFor();
    assert.equal(await menu.locator('#answer-speed-label').textContent(), 'Скорость за ход');
    assert.equal(await menu.locator('#answer-kpi-speed').innerText(), '10,0 ток/с');
    assert.equal(await menu.locator('#answer-kpi-ttft').innerText(),'1');
    assert.equal(await menu.locator('#answer-free-count').innerText(),'252');
    assert.equal(await menu.locator('[role=tab]:visible').count(), 3);
    assert.equal(await menu.evaluate(node=>{
      const tabs=node.querySelector('.am-telemetry-tabs').getBoundingClientRect();
      const first=node.querySelector('.am-telemetry-kpi').getBoundingClientRect();
      return Math.round(first.top-tabs.bottom);
    }),16);
    const panelRect=await menu.boundingBox(),tabs=menu.locator('#answer-telemetry-tabs'),tabsRect=await tabs.boundingBox();
    const stableMenu=async()=>{
      assert.deepEqual(await menu.boundingBox(),panelRect);
      assert.deepEqual(await tabs.boundingBox(),tabsRect);
      assert.equal(await menu.locator('[role=tabpanel]:visible').count(),1);
    };
    await menu.locator('[data-telemetry-tab=overview]').press('ArrowRight');
    await stableMenu();
    assert.equal(await menu.locator('[data-telemetry-tab=usage]').getAttribute('aria-selected'),'true');
    assert.equal(await menu.locator('#answer-usage-total').innerText(), '240');
    assert.equal(await menu.locator('.am-telemetry-title').evaluate(n=>getComputedStyle(n).fontWeight),'400');
    assert.equal(await menu.locator('#answer-usage-total').evaluate(n=>getComputedStyle(n).fontWeight),'600');
    await menu.locator('[data-telemetry-tab=steps]').click();
    await stableMenu();
    assert.equal(await menu.locator('#answer-steps-body tr').count(), 1);
    assert.deepEqual(await menu.locator('#answer-steps-body td').allTextContents(),['Ход 1','10']);
    await page.keyboard.press('Escape');
    const row = page.locator('#task-list .am-task').filter({hasText: task.title});
    if (!await row.isVisible()) await page.locator('#list-toggle').click();
    await row.click();
    const thread = page.locator('#thread');
    const latest = thread.getByText('Latest reply.', {exact: true});
    await latest.waitFor();
    // With no speed or steps, usage sets the natural height. Check the actual
    // edges too, as two equally stretched panels would pass a stability check.
    await page.locator('#answer-tokens').click();
    await menu.waitFor();
    assert.equal(await menu.locator('[role=tab]:visible').count(), 2);
    const compact = await menu.boundingBox();
    const compactTabs = await tabs.boundingBox();
    const overview = await menu.locator('.am-telemetry-context-head').boundingBox();
    assert.equal(Math.round(overview.y - compactTabs.y - compactTabs.height), 16);
    await menu.locator('[data-telemetry-tab=usage]').click();
    assert.deepEqual(await menu.boundingBox(), compact);
    assert.deepEqual(await tabs.boundingBox(), compactTabs);
    const rows = await menu.locator('#answer-usage-rows').boundingBox();
    assert.equal(Math.round(compact.y + compact.height - rows.y - rows.height), 17);
    await menu.locator('[data-telemetry-tab=overview]').click();
    assert.deepEqual(await menu.boundingBox(), compact);
    await page.keyboard.press('Escape');
    const loader = page.locator('.am-history-loader-top');
    const top = () => thread.evaluate(node => node.scrollTop);
    assert.equal(await thread.evaluate(node => node.scrollHeight - node.clientHeight), 0);
    assert.deepEqual(reads, [''], 'opening reads only the newest page');
    const bottomGap = () => thread.evaluate(node =>
      node.getBoundingClientRect().bottom - parseFloat(getComputedStyle(node).paddingBottom) -
      node.lastElementChild.getBoundingClientRect().bottom);
    assert.ok(Math.abs(await bottomGap()) <= 2, 'a short archive ends at the composer');
    const y = (await latest.boundingBox()).y;

    await thread.hover();
    await page.mouse.wheel(0, -64);
    await loader.waitFor();
    assert.equal((await latest.boundingBox()).y, y);
    releasePlan();
    await thread.getByText('Earlier visible reply.', {exact: true}).first().waitFor();
    await loader.waitFor({state: 'detached'});
    assert.deepEqual(reads, ['', 'plan', 'plan', 'hidden', 'earlier'], 'the gesture advances to the first scrollable page');
    assert.ok(Math.abs((await latest.boundingBox()).y - y) <= 2, 'prepending keeps the latest reply in place');
    const afterPrepend = await top();
    assert(afterPrepend > 120);
    await page.mouse.wheel(0, -128);
    await thread.evaluate((node, previous) => new Promise(resolve => {
      if (node.scrollTop < previous) resolve();
      else node.addEventListener('scroll', resolve, {once: true, signal: AbortSignal.timeout(1000)});
      setTimeout(resolve, 1000);
    }), afterPrepend);
    assert(await top() < afterPrepend, 'wheel input scrolls through the restored history');
    await thread.evaluate(node => { node.scrollTop = 16; });
    await thread.dispatchEvent('wheel', {deltaY: -1});
    await loader.locator('.am-activity-mark').waitFor();
    assert.equal(await top(), 16, 'loading is visible before reaching the edge without shifting the thread');
    const anchor = thread.getByText('Earlier visible reply.', {exact: true}).first();
    const mark = await loader.locator('.am-activity-mark').boundingBox();
    assert.ok(mark.y + mark.height <= await thread.evaluate(n => n.firstElementChild.getBoundingClientRect().top),
      'the prefetch mark sits above the loaded transcript');
    const beforeStart = (await anchor.boundingBox()).y;
    releaseStart();
    await thread.getByText('Opening message.', {exact: true}).waitFor();
    await loader.waitFor({state: 'detached'});
    assert.ok(Math.abs((await anchor.boundingBox()).y - beforeStart) <= 2, 'inserting the opening date preserves the reading position');
    await thread.evaluate(node => { node.scrollTop = 0; });
    assert.ok((await thread.getByText('Opening message.', {exact: true}).boundingBox()).y >= (await thread.boundingBox()).y);
    assert.deepEqual(reads, ['', 'plan', 'plan', 'hidden', 'earlier', 'start']);
    assert.deepEqual(errors, []);
    console.log(`${engine}: archive scroll continues through invisible pages and preserves the reading position`);
  } finally {
    await browser.close();
  }
})().catch(error => { console.error(error); process.exitCode = 1; });
