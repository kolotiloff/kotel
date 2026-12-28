// Isolated window check for delayed and failed statistics period changes.
const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const path = require('node:path');
const playwright = require(process.env.PLAYWRIGHT_MODULE || 'playwright');
const assets = path.resolve(__dirname, '../internal/localui/assets');
const engine = process.env.BROWSER_ENGINE || 'chromium';

(async () => {
  const browser = await playwright[engine].launch({headless: true});
  try {
    const page = await browser.newPage({viewport: {width: 1260, height: 770}});
    page.setDefaultTimeout(5000);
    const requested = [];
    let failDay = true;
    let releaseMonth;
    const month = new Promise(resolve => { releaseMonth = resolve; });
    await page.route('**/*', async route => {
      const {pathname, searchParams} = new URL(route.request().url());
      const send = json => route.fulfill({json});
      if (pathname === '/api/usage-stats') {
        const period = searchParams.get('period');
        const project = searchParams.get('project');
        requested.push(period);
        if (period === 'day' && failDay) return route.fulfill({status: 503, body: 'fixture unavailable'});
        if (period === 'month') await month;
        const tasks = {day: 3, week: 12, month: 45}[period];
        const usage = {tasks, tokens: tasks * 100, input_tokens: tasks * 90, output_tokens: tasks * 10};
        return send({
          project, total: usage, agents: [{key: 'codex', ...usage}],
          computers: [], days: [], top: [], models: [],
          ...(period === 'week' ? {missing: ['Fixture peer']} : {}),
        });
      }
      if (pathname.startsWith('/api/')) return send({
        '/api/window': {project: 'Mock', projects: [{name: 'Mock', folder: '/demo'}], agents: [], tasks: [], shared: [], tasks_enabled: true},
        '/api/server': {host: {addresses: [], devices: []}, member: {}, peers: []},
        '/api/discovery': {agents: []},
      }[pathname] || {ok: true});
      if (pathname === '/') {
        const html = await fs.readFile(path.join(assets, 'index.html'), 'utf8');
        return route.fulfill({contentType: 'text/html; charset=utf-8', body: html.replace('id="am-concept"', 'id="am-concept" class="am-task-sidebar-preview"')});
      }
      if (!/^\/(fonts\/)?[a-zA-Z0-9_.-]+$/.test(pathname)) return route.abort();
      return route.fulfill({path: path.join(assets, pathname)});
    });
    await page.goto('http://127.0.0.1:43293/#fixture');
    await page.locator('#boot-cover').waitFor({state: 'hidden'});
    await page.getByRole('button', {name: 'Статистика', exact: true}).click();
    const region = page.locator('[data-screen="stats"]');
    const title = page.locator('#stats-total-title');
    const tasks = page.locator('#stats-total-note');
    const spend = page.locator('#stats-spend');
    const warning = page.locator('#stats-network-note');
    await tasks.getByText('12 задач', {exact: true}).waitFor();
    await warning.getByText(/Fixture peer/).waitFor();
    await spend.waitFor();
    const reports = page.locator('.am-stats-reports');
    const before = await reports.evaluate(node => node.scrollHeight);
    await page.locator('[data-period=month]').click();
    await title.getByText('Загрузка статистики…', {exact: true}).waitFor();
    assert.equal(await region.getAttribute('aria-busy'), 'true');
    assert.equal(await tasks.isVisible(), false);
    assert.equal(await page.locator('#stats-agents').isVisible(), false);
    assert.equal(await warning.isVisible(), false);
    assert.equal(await spend.isVisible(), false);
    assert.equal(await reports.evaluate(node => node.scrollHeight), before);
    releaseMonth();
    await tasks.getByText('45 задач', {exact: true}).waitFor();
    assert.equal(await region.getAttribute('aria-busy'), null);
    await page.locator('[data-period=day]').click();
    await title.getByText('Статистика недоступна', {exact: true}).waitFor();
    assert.doesNotMatch(await tasks.textContent(), /45 задач/);
    assert.equal(await spend.isVisible(), false);
    failDay = false;
    await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')));
    await tasks.getByText('3 задачи', {exact: true}).waitFor();
    assert.doesNotMatch(await title.textContent(), /Статистика недоступна/);
    await spend.waitFor();
    await page.locator('[data-period=week]').click();
    await tasks.getByText('12 задач', {exact: true}).waitFor();
    assert.deepEqual(requested, ['week', 'month', 'day', 'day', 'week']);
    console.log(engine, 'statistics period loading, failure and automatic recovery OK');
  } finally {
    await browser.close();
  }
})().catch(err => { console.error(err); process.exitCode = 1; });
