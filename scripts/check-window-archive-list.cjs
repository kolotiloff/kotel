// T-395 archive paging with fictional tasks and delayed responses.
const {strict: assert} = require('node:assert');
const fs = require('node:fs/promises');
const path = require('node:path');
const playwright = require(process.env.PLAYWRIGHT_MODULE || 'playwright');
const assets = path.resolve(__dirname, '../internal/localui/assets');

(async () => {
  const engine = process.env.BROWSER_ENGINE || 'chromium';
  const browser = await playwright[engine].launch({headless: true});
  try {
    const page = await browser.newPage({viewport: {width: 1120, height: 540}, locale: 'ru'});
    page.setDefaultTimeout(5000);
    const errors = [];
    page.on('pageerror', error => errors.push(error.message));
    const task = n => {
      const at = new Date(Date.UTC(2026, 11, 2, 10, 0, 0) - n * 3600000).toISOString();
      return {id: 'task-' + n, project: 'Game', title: 'Архивная задача ' + n, agent: 'codex',
        state: 'done', archived: true, finished_at: at, created_at: at, updated_at: at};
    };
    const tasks = Array.from({length: 21}, (_, i) => task(i + 1));
    // Creation cursors can return tasks that finished after the visible tail.
    for (const t of tasks.slice(0, 10)) t.finished_at = t.finished_at.replace('12-02', '12-01');
    tasks[12].finished_at = tasks[11].finished_at;
    const at = tasks[0].created_at;
    const active = {id: 'active', project: 'Game', title: 'Текущая задача', agent: 'codex',
      state: 'running', created_at: at, updated_at: at};
    const requests = [], titles = [], reads = [], peers = [], shared = [];
    const remote = {peer: 'peer-b', name: 'ПК-2'};
    let unblock;
    const slowPeer = new Promise(resolve => { unblock = resolve; });
    let release, response = new Promise(resolve => { release = resolve; }), fail = false;
    await page.route('http://127.0.0.1:18735/**', async route => {
      const url = new URL(route.request().url());
      if (url.pathname === '/api/shared-task-history') {
        const q = Object.fromEntries(url.searchParams);
        titles.push(q);
        if (q.peer === 'peer-d') await slowPeer;
        const row = task(q.peer === 'peer-d' ? 25 : q.peer === 'peer-c' ? 24 : q.before ? 23 : 22);
        delete row.project;
        return route.fulfill({json: {state: 'ready', tasks: [row], next: q.before ? '' : row.id}});
      }
      if (url.pathname.startsWith('/api/shared-task-chat')) {
        reads.push({path: url.pathname, ...Object.fromEntries(url.searchParams)});
        if (url.pathname.endsWith('-cache')) return route.fulfill({json: {state: 'missing'}});
        return route.fulfill({json: {state: 'ready', start: 0, known: 'v1',
          parts: [{key: '1', message: 1, item: {kind: 'text', author: 'worker', at, text: 'Ответ из архива'}}]}});
      }
      if (url.pathname === '/api/task-history') {
        const before = url.searchParams.get('before');
        requests.push(before);
        await response;
        if (fail) return route.fulfill({status: 503});
        const start = before === 'page-1' ? 10 : 20;
        return route.fulfill({json: {tasks: tasks.slice(start, start + 10),
          ...(start === 10 ? {next: 'page-2'} : {})}});
      }
      const api = {
        '/api/window': {project: 'Game', projects: [{name: 'Game'}], folder: '/fictional/Game',
          tasks: [active, ...tasks.slice(0, 10)], agents: [], shared, tasks_enabled: true,
          computer_name: 'Fixture', history_paged: true, history_peers: peers, history_next: 'page-1', history_version: 'one'},
        '/api/task': {task: active, items: [{kind: 'task', author: 'owner', text: active.title, at}]},
        '/api/onboarding': {pending: false},
        '/api/client-info': {client: 'running', outdated: false},
        '/api/discovery': {agents: []},
      };
      if (url.pathname.startsWith('/api/')) return route.fulfill({json: api[url.pathname] || {ok: true}});
      if (url.pathname === '/') {
        const source = await fs.readFile(path.join(assets, 'index.html'), 'utf8');
        return route.fulfill({contentType: 'text/html',
          body: source.replace('id="am-concept"', 'id="am-concept" class="am-task-sidebar-preview"')});
      }
      if (url.pathname === '/app.js') {
        return route.fulfill({contentType: 'text/javascript', body: await fs.readFile(path.join(assets, 'app.js'))});
      }
      const filename = url.pathname.slice(1);
      if (filename.includes('/')) return route.fulfill({status: 404, body: ''});
      return route.fulfill({path: path.join(assets, filename)}).catch(() => route.fulfill({status: 404, body: ''}));
    });
    await page.goto('http://127.0.0.1:18735/#fixture');
    await page.locator('#thread').getByText(active.title, {exact: true}).waitFor();
    const panel = page.locator('#task-panel');
    const list = panel.locator('#task-list');
    const rows = list.locator(':scope > .am-archive-task');
    const more = panel.getByRole('button', {name: 'Показать ещё 10', exact: true});
    const loader = panel.getByRole('status', {name: 'Загружаем…', exact: true});
    if (!await panel.isVisible()) await page.locator('#list-toggle').click();
    await rows.nth(9).waitFor();
    const filtered = page.waitForResponse(response => {
      const url = new URL(response.url());
      return url.pathname === '/api/window' && url.searchParams.get('agent') === 'codex';
    });
    await page.locator('#agent-filter').evaluate(select => {
      select.value = 'codex';
      select.dispatchEvent(new Event('change'));
    });
    await filtered;
    await more.waitFor();
    await more.scrollIntoViewIfNeeded();
    const state = () => list.evaluate(node => ({
      top: node.scrollTop, last: node.querySelector('.am-task-section').getBoundingClientRect().top,
      height: node.querySelector('.am-task-section').getBoundingClientRect().height,
    }));
    const footerGaps = control => control.evaluate(node => {
      const list = node.closest('#task-list');
      const lastRow = list.querySelector('.am-archive-more').previousElementSibling;
      const rect = node.getBoundingClientRect();
      return [rect.top - lastRow.getBoundingClientRect().bottom,
        list.getBoundingClientRect().top + list.scrollHeight - list.scrollTop - rect.bottom];
    });
    const original = await rows.elementHandles();
    const kept = () => Promise.all(original.map((row, i) => row.evaluate((node, index) =>
      document.querySelectorAll('#task-list > .am-archive-task')[index] === node, i)));
    const before = await state();
    assert(before.top > 0, 'the initial list overflows');
    const [buttonAbove, buttonBelow] = await footerGaps(more);
    assert(Math.abs(buttonAbove - buttonBelow) <= 1, 'the button has equal space above and below');
    await more.click();
    assert((await kept()).every(Boolean), 'opening the loader keeps all existing rows mounted');
    await loader.waitFor();
    assert.deepEqual(await state(), before, 'the loader uses the existing paging slot');
    const mark = loader.locator('.am-activity-mark');
    assert.match(await mark.evaluate(node => getComputedStyle(node).maskImage), /activity-mark\.png/);
    assert.equal(await mark.evaluate(node => node.offsetHeight), 16);
    const [markAbove, markBelow] = await footerGaps(mark);
    assert(Math.abs(markAbove - markBelow) <= 1, 'the mark has equal space above and below');
    assert(Math.abs(markAbove - buttonAbove) <= 2, 'the mark has the same spacing as the button');
    assert(await loader.evaluate(node => {
      const chatMark = document.querySelector('.am-pane-loading .am-activity-mark');
      const archiveStyle = getComputedStyle(node.firstElementChild), chatStyle = getComputedStyle(chatMark);
      return ['maskImage', 'backgroundColor', 'inlineSize', 'blockSize', 'animationName']
        .every(property => archiveStyle[property] === chatStyle[property]);
    }), 'archive and chat use the same indicator styling');
    assert.equal(await loader.evaluate(node => node.parentElement === document.querySelector('#task-list').lastElementChild), true);
    assert.deepEqual(requests, ['page-1']);
    release();
    await rows.nth(19).waitFor();
    await loader.waitFor({state: 'detached'});
    assert((await kept()).every(Boolean), 'inserting a page keeps all existing rows mounted');
    assert(await rows.nth(10).evaluate(node => {
      const list = node.closest('#task-list').getBoundingClientRect();
      const row = node.getBoundingClientRect();
      return row.top >= list.top && row.bottom <= list.bottom + 1;
    }), 'the first appended row is visible after the request');
    assert((await state()).top - before.top < await rows.nth(10).evaluate(node => node.offsetHeight),
      'the archive stays near the old tail while revealing the first new row');
    assert.deepEqual(await rows.locator('.am-task-title').allTextContents(), tasks.slice(0, 20).map(t => 'Game, ' + t.title));
    assert.equal(await rows.nth(10).evaluate(node => {
      const gap = row => row.getBoundingClientRect().top - row.previousElementSibling.getBoundingClientRect().bottom;
      return gap(node) === gap(node.previousElementSibling);
    }), true, 'the new page has the same row spacing');

    fail = true;
    await more.click();
    await more.waitFor();
    assert.equal(await rows.count(), 20);
    assert((await kept()).every(Boolean));
    fail = false;
    await more.click();
    await rows.nth(20).waitFor();
    await more.waitFor({state: 'detached'});
    assert.deepEqual(requests, ['page-1', 'page-2', 'page-2']);
    peers.push(remote);
    await page.evaluate(() => window.messengerRefresh());
    await more.waitFor();
    assert.deepEqual(titles, [], 'publishing archive support fetches no rows');
    await list.evaluate(node => { node.scrollTop = node.scrollHeight; });
    await list.hover();
    await page.mouse.wheel(0, 120);
    await rows.nth(21).waitFor();
    assert.equal(titles.length, 1);
    assert.deepEqual(titles[0], {project: 'Game', agent: 'codex', computer: '', peer: 'peer-b'});
    await more.click();
    await rows.nth(22).waitFor();
    assert.equal(titles[1].before, 'task-22');
    assert.equal(await more.count(), 0);
    assert.deepEqual(reads, [], 'a page of titles never fetches messages');
    await rows.nth(22).click();
    await page.locator('#thread').getByText('Ответ из архива', {exact: true}).waitFor();
    assert.deepEqual(reads.map(q => q.task), ['task-23', 'task-23']);
    assert.equal(reads[0].path, '/api/shared-task-chat-cache');
    assert.equal(reads[1].path, '/api/shared-task-chat');
    shared.push({...remote, tasks: [{...task(23), title: 'Сохранённый чат', chat: true}], retained_tasks: {'task-23': false}});
    await page.evaluate(() => window.messengerRefresh());
    await list.getByText('Game, Сохранённый чат', {exact: true}).waitFor();
    assert.equal(await rows.count(), 23, 'promotion must not duplicate a row');
    shared.length = 0;
    await page.evaluate(() => window.messengerRefresh());
    await rows.nth(22).waitFor({state: 'detached'});
    assert.equal(await list.getByText('Game, Архивная задача 23').count(), 0, 'revocation wins over a paged title');
    await page.locator('#thread').getByText('Ответ из архива', {exact: true}).waitFor({state: 'detached'});
    peers.push({peer: 'peer-c', name: 'ПК-3'}, {peer: 'peer-d', name: 'ПК-4'});
    await page.evaluate(() => window.messengerRefresh());
    await panel.getByRole('button', {name: 'Показать ещё', exact: true}).click();
    await list.getByText('Game, Архивная задача 24', {exact: true}).waitFor();
    assert.equal(await loader.isVisible(), true, 'another source is still waiting');
    assert.equal(await list.getByText('Game, Архивная задача 25', {exact: true}).count(), 0);
    unblock();
    await list.getByText('Game, Архивная задача 25', {exact: true}).waitFor();
    await loader.waitFor({state: 'detached'});
    assert.deepEqual(titles.slice(2).map(q => q.peer).sort(), ['peer-c', 'peer-d']);
    assert.equal(reads.length, 2, 'multiple sources must not prefetch any transcript');
    assert.deepEqual(errors, []);
    console.log(`${engine}: archive paging keeps the rows, scroll position and footer geometry stable`);
  } finally {
    await browser.close();
  }
})().catch(error => { console.error(error); process.exitCode = 1; });
