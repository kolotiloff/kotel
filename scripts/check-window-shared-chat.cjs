// T-156. Exercise shared chat reads and sends using the real window assets.
const {strict: assert} = require('node:assert');
const fs = require('node:fs/promises');
const path = require('node:path');
const playwright = require(process.env.PLAYWRIGHT_MODULE || 'playwright');
const assets = path.resolve(__dirname, '../internal/localui/assets');
const shots = process.env.SCREENSHOT_DIR;

(async () => {
  const engine = process.env.BROWSER_ENGINE || 'chromium';
  const browser = await playwright[engine].launch({headless: true});
  try {
    const context = await browser.newContext({viewport: {width: 1200, height: 760}, locale: 'ru',
      ...(shots ? {colorScheme:'dark',deviceScaleFactor:2} : {})});
    context.setDefaultTimeout(9000);
    const page = await context.newPage();
    const errors = [];
    page.on('pageerror', error => errors.push(error.message));
    const at = new Date().toISOString();
    const task = {id: 'shared', project: 'Game', title: 'Чат в сети', agent: 'codex', state: 'running',
      chat: true, chat_write: true, created_at: at};
    const legacy = {...task, id: 'legacy', tokens: 777, title: 'Старый клиент', chat: undefined, chat_write: undefined, report: 'Короткий отчёт'};
    const legacyEmpty = {...legacy, id: 'legacy-empty', title: 'Задача без отчёта', report: ''};
    const empty = {...task, id: 'empty', title: 'Пустая переписка'};
    const shortArchive = {...task, id: 'short-archive', title: 'Короткий общий архив', state: 'done', archived: true, finished_at: at};
    const longArchive = {...shortArchive, id: 'long-archive', title: 'Длинный общий архив'};
    const retained = {...task, id: 'retained', title: 'Сохранённая карточка', started_at: at};
    const retainedWorker = {...retained, id: 'retained-worker', title: 'Сохранённая карточка с исполнителем'};
    const retainedDone = {...retained, id: 'retained-done', title: 'Сохранённая после завершения', state: 'done', finished_at: at, active_duration_ms: 120000, keep_open: true};
    const peer = {peer: 'origin', name: 'ПК-2', age: 0,
      retained_tasks: {[retained.id]: false, [retainedWorker.id]: true, [retainedDone.id]: false},
      tasks: [task, legacy, legacyEmpty, empty, shortArchive, longArchive, retained, retainedWorker, retainedDone]};
    const lost = {...legacy, id: 'lost', title: 'Задача другого компьютера'};
    const offline = {peer: 'offline', name: 'ПК-3', age: -1, tasks: [lost]};
    const ownLost = {...lost, id: 'own-lost', title: 'Моя задача на другом компьютере',
      remote: {id: offline.peer, name: offline.name, lost: true, last_seen: new Date(Date.now() - 120000).toISOString()}};
    const part = (n, text = 'Сообщение ' + n) => ({key: String(n), message: n,
      item: {kind: 'text', author: 'worker', text, at}});
    const parts = (start, end) => Array.from({length: end - start}, (_, i) => part(start + i));
    let updated = false, failOlder = true, failInitial = true, sourceOffline = false;
    const requests = [], cacheRequests = [], submissions = [], hidden = [];
    let releaseInitial;
    const initial = new Promise(resolve => { releaseInitial = resolve; });
    let gap = false, missingBoundary = true, staleBoundary = true, archiveOffline = true;
    let releaseFresh, verifyCopy = false, revoke = false;
    let releaseConfirmation;
    const confirmArchive = new Promise(resolve => { releaseConfirmation = resolve; });
    const freshArchive = new Promise(resolve => { releaseFresh = resolve; });
    const delay = ms => new Promise(resolve => setTimeout(resolve, ms));
    let noteState = '';
    const noteText = 'Сообщение с третьего компьютера';
    const notePart = state => ({key: 'note-'+state, message: 30, item: {
      kind: 'note', author: 'owner', sender_computer: 'Наблюдатель', text: noteText, at, state,
    }});
    await context.route('http://127.0.0.1:18735/**', async route => {
      const url = new URL(route.request().url());
      const pathname = url.pathname;
      if (pathname === '/api/task-hide') {
        assert.equal(route.request().method(), 'POST');
        const data = route.request().postDataJSON();
        hidden.push(data);
        peer.tasks = peer.tasks.filter(task => task.id !== data.task);
        delete peer.retained_tasks[data.task];
        return route.fulfill({json: {ok: true}});
      }
      if (pathname === '/api/shared-task-note') {
        assert.equal(route.request().method(), 'POST');
        const note = route.request().postDataJSON();
        assert.equal(note.peer, peer.peer);
        assert.equal(note.task, task.id);
        assert.equal(note.text, noteText);
        submissions.push(note);
        if (submissions.length === 1) return route.fulfill({status: 503, json: {ok: false, state: 'unconfirmed'}});
        noteState = 'sent';
        return route.fulfill({json: {ok: true, result: {state: 'queued'}}});
      }
      if (pathname === '/api/shared-task-chat-cache') {
        const q = Object.fromEntries(url.searchParams);
        cacheRequests.push(q);
        if (q.task === shortArchive.id && !q.before) return route.fulfill({json: {
          state: 'ready', start: 12, known: 'short-cache', parts: [part(12, 'Короткий последний ответ')],
        }});
        if (q.task === longArchive.id && !q.before) return route.fulfill({json: {
          state: 'ready', start: 45, previous: '44', known: 'archive-cache', parts: [part(45, 'Последний ответ из копии')],
        }});
        if(sourceOffline && url.searchParams.get('task')===task.id) return route.fulfill({json:{
          state:'ready',start:29,known:'cached',parts:[part(29,'Сохранённый ответ с ПК-2')]}});
        return route.fulfill({json:{state:'missing'}});
      }
      if (pathname === '/api/shared-task-chat') {
        const q = Object.fromEntries(url.searchParams);
        requests.push(q);
        assert.equal(q.peer, peer.peer);
        if (q.task === empty.id) return route.fulfill({json: q.known
          ? {state: 'unchanged'} : {state: 'ready', start: 0, known: 'empty', parts: []}});
        if (q.task === shortArchive.id) {
          if (q.before) {
            assert.equal(q.before, staleBoundary ? '12.11' : '12.revised-11');
            await delay(350);
            if (staleBoundary) return route.fulfill({json: {state: 'changed'}});
            return route.fulfill({json: {state: 'ready', start: 0, parts: parts(0, 12)}});
          }
          if (missingBoundary) {
            assert.equal(q.known,undefined,'an incomplete cached tail requires a fresh boundary');
            return route.fulfill({json: {state: 'ready', start:12, known:'short-fresh',
              parts:[part(12,'Короткий последний ответ')]}});
          }
          return route.fulfill({json: {state: 'ready', start: 12, previous: staleBoundary ? '11' : 'revised-11', known: 'short-fresh',
            parts: [part(12, 'Короткий последний ответ')]}});
        }
        if (q.task === longArchive.id) {
          if (revoke) return route.fulfill({json: {state: 'unavailable'}});
          if (verifyCopy && !q.before) {
            assert.equal(q.known, 'archive-cache');
            await confirmArchive;
            return route.fulfill({json: {state: 'unchanged'}});
          }
          if (q.before) {
            if (q.before === '30.29') {
              await delay(350);
              if (archiveOffline) return route.fulfill({json: {state: 'offline'}});
              return route.fulfill({json: {state: 'ready', start: 15, before: '15.14', parts: parts(15, 30)}});
            }
            assert.equal(q.before, '15.14');
            return route.fulfill({json: {state: 'ready', start: 0, parts: parts(0, 15)}});
          }
          if (q.known === 'archive-fresh') return route.fulfill({json: {state: 'unchanged'}});
          await freshArchive;
          return route.fulfill({json: {state: 'ready', start: 30, before: '30.29', known: 'archive-fresh', watch:true,
            parts: [...parts(30, 46), part(46, 'Самое последнее сообщение')]}});
        }
        assert.equal(q.task, task.id);
        if (sourceOffline) return route.fulfill({json:{state:'offline'}});
        if (failInitial) {
          failInitial = false;
          await initial;
          return route.fulfill({json: {state: 'timeout'}});
        }
        if (gap) {
          if (q.before === '60.59') return route.fulfill({json: {state:'ready',start:45,before:'45.44',parts:parts(45,60)}});
          if (q.before === '45.44') return route.fulfill({json: {state:'ready',start:30,before:'30.updated',parts:[notePart('delivered'),...parts(31,45)]}});
          if (q.known === 'gap') return route.fulfill({json:{state:'unchanged'}});
          return route.fulfill({json:{state:'ready',start:60,previous:'59',before:'60.59',known:'gap',parts:parts(60,65)}});
        }
        if (q.before) {
          await new Promise(resolve => setTimeout(resolve, 300));
          if (failOlder) {
            failOlder = false;
            return route.fulfill({json: {state: 'timeout'}});
          }
          assert.equal(q.before, '10.9');
          return route.fulfill({json: {state: 'ready', start: 0, parts: parts(0, 10)}});
        }
        if (noteState && q.known) {
          const version = 'note-'+noteState;
          if (q.known === version) return route.fulfill({json: {state: 'unchanged'}});
          return route.fulfill({json: {state: 'ready', start: 30, previous: 'updated',
            known: version, after: '30.updated', parts: [notePart(noteState)]}});
        }
        if (q.known) {
          if (!updated || q.known === 'v2') return route.fulfill({json: {state: 'unchanged'}});
          assert.equal(q.after, '29.28');
          return route.fulfill({json: {state: 'ready', start: 29, previous: '28', before: '29.28',
            after: '29.28', known: 'v2', context_window: {used_tokens: 150, capacity_tokens: 800},
            telemetry: {tokens_per_sec: 95, prompt_tokens: 120}, parts: [{...part(29, 'Обновлённый ответ'), key: 'updated'}]}});
        }
        if (updated) return route.fulfill({json: {state: 'ready', start: 10, previous: '9', before: '10.9',
          after: '29.28', known: 'v2', parts: [...parts(10, 29), {...part(29, 'Обновлённый ответ'), key: 'updated'}]}});
        await new Promise(resolve => setTimeout(resolve, 500));
        if (failInitial) {
          failInitial = false;
          await new Promise(resolve => setTimeout(resolve, 300));
          return route.fulfill({json: {state: 'timeout'}});
        }
        return route.fulfill({json: {state: 'ready', start: 10, previous: '9', before: '10.9',
          after: '29.28', known: 'v1', context_window: {used_tokens: 120, capacity_tokens: 800},
          telemetry: {tokens_per_sec: 85, prompt_tokens: 100, cached_tokens: 50, cache_hit_percent: 50, breakdown: {tools: 60, user: 60}},
          parts: parts(10, 30)}});
      }
      const api = {
        '/api/window': {project: 'Game', projects: [{name: 'Game'}], folder: '/fictional/Game',
          tasks: [ownLost], agents: [], shared: [peer, offline], tasks_enabled: true, computer_name: 'Наблюдатель'},
        '/api/onboarding': {pending: false},
        '/api/client-info': {client: 'running', outdated: false},
        '/api/server': {host: {running: false}, member: {connected: true},
          peers: [peer, offline].map(({peer: id, name, age}) => ({id, name, age, agents: []})), updates: []},
        '/api/project-activity': {project: 'Game'},
        '/api/discovery': {agents: []},
        '/api/machine-order': {order: []},
      };
      if (pathname.startsWith('/api/')) return route.fulfill({json: api[pathname] || {ok: true}});
      const filename = pathname === '/' ? 'index.html' : pathname.slice(1);
      if (!['index.html', 'window-state.js', 'model-catalog.js', 'local-activity.js', 'app.js', 'app.css', 'i18n.js', 'file-viewer.js', 'file-viewer.css', 'activity-mark.png'].includes(filename)) {
        return route.fulfill({status: 404, body: ''});
      }
      if (filename.endsWith('.png')) return route.fulfill({body: await fs.readFile(path.join(assets, filename)), contentType: 'image/png'});
      let body = await fs.readFile(path.join(assets, filename), 'utf8');
      if (filename === 'index.html') body = body.replace('id="am-concept"', 'id="am-concept" class="am-task-sidebar-preview"');
      return route.fulfill({body, contentType: filename.endsWith('.js') ? 'text/javascript' : filename.endsWith('.css') ? 'text/css' : 'text/html'});
    });
    const fixtureURL = 'http://127.0.0.1:18735/#fixture';
    await page.goto(fixtureURL);
    const row = (title, windowPage = page) => windowPage.locator('.am-sidebar-task, #task-list .am-task').filter({hasText: title});
    const lostLabel = title => row(title).getByText('Связь потеряна', {exact: true});
    const tooltip = page.locator('.am-button-tooltip:popover-open');
    // Avoid scrolling the clipped status label, which dismisses its tooltip.
    const hoverLost = async title => {
      const box = await lostLabel(title).boundingBox();
      assert(box);
      await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
    };
    await hoverLost(ownLost.title);
    await tooltip.getByText(/^«ПК-3» не на связи с /).waitFor();
    await hoverLost(lost.title);
    await tooltip.getByText('«ПК-3» больше нет в сети', {exact: true}).waitFor();
    const retainedRow = row('Сохранённая карточка').filter({hasText: 'Статус не подтверждён'});
    await retainedRow.getByText('Статус не подтверждён', {exact: true}).waitFor();
    await row(retainedWorker.title).locator('.am-status-run').waitFor();
    await row(retainedDone.title).getByText('Работал 2 мин',{exact:true}).waitFor();
    for (const savedRow of [row(retainedDone.title), retainedRow]) {
      await savedRow.click({button: 'right'});
      assert.equal(await page.getByText('Скрыть на этом компьютере', {exact: true}).isVisible(), false);
    }
    assert.deepEqual(hidden, []);
    await row(task.title).click();
    const thread = page.locator('#thread');
    const message = text => thread.getByText(text, {exact: true});
    const composer = page.locator('#shared-compose');
    const retry = thread.getByRole('button', {name: 'Повторить'});
    const opening = page.locator('.am-chat-body > .am-pane-loading');
    const olderLoading = page.getByRole('status', {name: 'Загружаем предыдущие сообщения…'});
    const unavailable = message('Предыдущие сообщения пока недоступны');
    const pull = async () => {
      await thread.hover({position: {x: 30, y: 70}});
      await page.mouse.wheel(0, -64);
    };
    const openTop = () => thread.evaluate(node => { node.scrollTop = 0; });
    const atEnd = () => page.waitForFunction(() => {
      const n = document.querySelector('#thread');
      const last = n.querySelector('.am-shared-chat-messages article:last-child');
      return last && n.scrollHeight - n.clientHeight - n.scrollTop <= 1 &&
        last.getBoundingClientRect().bottom <= n.getBoundingClientRect().bottom;
    });
    const olderRequests = (task, before) => requests.filter(q => q.task === task && q.before && (!before || q.before === before));
    await opening.waitFor();
    assert.equal(await opening.textContent(),'');
    const mark = opening.locator('.am-activity-mark');
    assert.equal(await mark.isVisible(),true);
    assert.match(await mark.evaluate(node=>getComputedStyle(node).maskImage),/activity-mark\.png/);
    assert.equal(await mark.evaluate(node=>getComputedStyle(node).animationName),'am-spin');
    assert.equal(await mark.evaluate(node=>{
      const mark=node.getBoundingClientRect(),pane=node.closest('.am-chat-body').getBoundingClientRect();
      return Math.abs(mark.x+mark.width/2-pane.x-pane.width/2)<1&&Math.abs(mark.y+mark.height/2-pane.y-pane.height/2)<1;
    }),true,'the empty shared chat centers its loading mark');
    if (shots) await page.screenshot({path:path.join(shots,`chat-opening-${engine}.png`)});
    releaseInitial();
    assert.equal(await composer.isVisible(), false, 'hide the composer while opening the chat');
    await page.waitForFunction(() => document.querySelector('.am-pane-loading:not([hidden])'));
    await message('Сообщение 29').waitFor();
    assert.equal(await thread.locator('.am-shared-chat-messages article:last-child .am-meta-author').innerText(),'ПК-2, Codex');
    assert.equal(requests.filter(q=>q.task===task.id&&!q.known).length,2,'retry the opening timeout once');
    assert.equal(await retry.count(),0,'a transient timeout needs no manual retry');
    await opening.waitFor({state:'hidden'});
    await composer.waitFor();
    assert.equal(await page.locator('#shared-token-count').textContent(), '85.0 tok/s');
    await page.locator('#shared-tokens').click();
    await page.locator('#answer-token-menu').waitFor();
    assert.match(await page.locator('#answer-context-count').textContent(), /120 из 800/);
    assert.match(await page.locator('#answer-kpi-cache').textContent(), /^50\s?%$/);
    assert.equal(await page.locator('#answer-context-breakdown .am-telemetry-row').count(),2);
    assert.equal(await page.locator('#answer-context-bar > :last-child').evaluate(node=>node.style.flexGrow),'680');
    assert.equal(await page.locator('#answer-kpi-ttft').isVisible(),false);
    const tokenMenu=page.locator('#answer-token-menu');
    const menuRect=await tokenMenu.boundingBox();
    await tokenMenu.locator('[data-telemetry-tab=usage]').click();
    assert.deepEqual(await tokenMenu.boundingBox(),menuRect);
    await tokenMenu.locator('[data-telemetry-tab=overview]').click();
    assert.deepEqual(await tokenMenu.boundingBox(),menuRect);
    await page.keyboard.press('Escape');
    const composerStyles = id => page.locator(id + ' .am-compose-field').evaluate(field => {
      const {backgroundColor, borderTopWidth, borderTopLeftRadius, paddingLeft} = getComputedStyle(field);
      return {backgroundColor, borderTopWidth, borderTopLeftRadius, paddingLeft};
    });
    assert.deepEqual(await composerStyles('#shared-compose'), await composerStyles('#compose'));
    assert.notEqual((await composerStyles('#shared-compose')).paddingLeft, '0px');
    assert.equal(await message('Сообщение 0').count(), 0);
    assert.equal(await page.locator('#compose').isVisible(), false);
    assert.ok(await thread.evaluate(node => node.scrollHeight - node.clientHeight - node.scrollTop < 2));
    await openTop();
    await pull();
    await olderLoading.waitFor();
    assert.equal(await composer.isVisible(), true, 'reading an older page keeps the loaded chat writable');
    const anchor = message('Сообщение 10');
    const anchorY = (await anchor.boundingBox()).y;
    const anchorNode = await anchor.elementHandle();
    await message('Сообщение 0').waitFor();
    assert.equal(olderRequests(task.id,'10.9').length,2,'retry a transient page timeout automatically');
    assert.ok(Math.abs((await anchor.boundingBox()).y - anchorY) < 32, 'the reading position moved');
    assert.equal(await anchorNode.evaluate(node => node.isConnected), true);
    assert.equal(await retry.count(), 0);
    assert.equal(await thread.getByRole('button', {name: 'Загрузить предыдущие сообщения'}).count(), 0);
    updated = true;
    await message('Обновлённый ответ').waitFor();
    assert.equal(await page.locator('#shared-token-count').textContent(), '95.0 tok/s');
    assert.equal(await message('Сообщение 29').count(), 0);
    assert.equal(await message('Сообщение 0').count(), 1);
    assert.ok(await thread.evaluate(node => node.scrollHeight - node.clientHeight - node.scrollTop > 40));
    await page.locator('#to-bottom').click();
    await page.waitForFunction(() => { const n = document.querySelector('#thread'); return n.scrollHeight - n.clientHeight - n.scrollTop < 2; });
    const input = page.locator('#shared-note-text');
    const send = page.locator('#shared-note-send');
    const status = page.locator('#shared-note-status');
    await input.fill(noteText);
    await input.press('Enter');
    await status.getByText('Отправка не подтверждена. Можно повторить без дубликата', {exact: true}).waitFor();
    const noticeRect=await status.boundingBox();
    assert.ok(noticeRect.y+noticeRect.height<=(await input.boundingBox()).y);
    assert.equal(await input.inputValue(), noteText);
    assert.equal(submissions.length, 1);
    await row(legacy.title).click();
    assert.equal(await input.isVisible(), false);
    await row(task.title).click();
    await input.waitFor();
    assert.equal(await input.inputValue(), noteText);
    await message('Обновлённый ответ').waitFor();
    await send.click();
    await message(noteText).waitFor();
    assert.equal(await input.inputValue(), '');
    assert.equal(submissions.length, 2);
    assert.equal(submissions[0].op_id, submissions[1].op_id);
    const bubble = thread.locator('.am-message-group').filter({hasText: noteText});
    await bubble.getByText('Наблюдатель', {exact: true}).waitFor();
    await bubble.getByText('В очереди', {exact: true}).waitFor();
    noteState = 'delivered';
    await bubble.getByText('В очереди', {exact: true}).waitFor({state:'detached'});
    assert.equal(await bubble.getByText('Передано исполнителю', {exact: true}).count(),0);
    assert.equal(await message(noteText).count(), 1);
    gap = true;
    const savedNode = await message('Обновлённый ответ').elementHandle();
    await message('Сообщение 64').waitFor();
    const bridge = thread.getByRole('button', {name:'Загрузить пропущенные сообщения'});
    assert.equal(await message('Сообщение 45').count(), 0);
    await bridge.click();
    await message('Сообщение 45').waitFor();
    await bridge.click();
    await message('Сообщение 31').waitFor();
    assert.equal(await bridge.count(),0);
    assert.equal(await message(noteText).count(),1);
    assert.equal(await savedNode.evaluate(n=>n.isConnected),true);
    gap = false;
    await row(legacy.title).click();
    sourceOffline=true;
    await row(task.title).click();
    await message('Сохранённый ответ с ПК-2').waitFor();
    await message('Нет ответа от ПК-2').waitFor();
    assert.equal(await message('Сохранённый ответ с ПК-2').count(),1);
    assert.equal(await retry.count(),0,'a saved page reconnects automatically');
    assert.equal(await thread.locator('.am-inline-notice[data-kind=warning] .am-notice-icon').count(),1);
    sourceOffline=false;
    await row(empty.title).click();
    await message('Сообщений пока нет').waitFor();
    await composer.waitFor();
    await row(legacy.title).click();
    await message(legacy.report).waitFor();
    await page.locator('#shared-tokens').click();
    await page.locator('#answer-token-menu').waitFor();
    assert.equal(await page.locator('#answer-task-total').innerText(),'777 токенов по задаче');
    assert.equal(await page.locator('[data-telemetry-tab="usage"]').isVisible(),false,'a total cannot be treated as input');
    await page.keyboard.press('Escape');
    await thread.locator('.am-chat-status').getByText('Полная история задачи на ПК-2', {exact: true}).waitFor();
    await row(legacyEmpty.title).click();
    await thread.locator('.am-chat-status').getByText('Отчёта пока нет. Полная история задачи на ПК-2', {exact: true}).waitFor();
    if (!await row(shortArchive.title).isVisible()) await page.locator('#list-toggle').click();
    await row(shortArchive.title).click();
    await message('Короткий последний ответ').waitFor();
    await unavailable.waitFor();
    assert.equal(await thread.locator('.am-chat-date').count(), 0, 'an incomplete page is not the beginning');
    assert.equal(await thread.evaluate(n => n.scrollHeight - n.clientHeight), 0);
    assert.equal(olderRequests(shortArchive.id).length, 0, 'a missing boundary cannot be requested');
    missingBoundary = false;
    await retry.click();
    await unavailable.waitFor({state:'detached'});
    await olderLoading.waitFor({state:'hidden'});
    assert.equal(olderRequests(shortArchive.id).length,0,'getting a usable boundary does not fetch history');
    await pull();
    await olderLoading.waitFor();
    await unavailable.waitFor();
    assert.equal(olderRequests(shortArchive.id).length,1,'an upward gesture asks for an earlier page even when the chat fits');
    assert.equal(await message('Короткий последний ответ').count(), 1, 'a stale boundary preserves the reply');
    staleBoundary = false;
    await retry.click();
    await unavailable.waitFor({state:'detached'});
    await olderLoading.waitFor({state:'hidden'});
    const shortAnchor=message('Короткий последний ответ');
    const shortY=(await shortAnchor.boundingBox()).y;
    const shortGap=await thread.evaluate(node=>node.getBoundingClientRect().bottom-
      parseFloat(getComputedStyle(node).paddingBottom)-node.querySelector('.am-shared-chat-messages').getBoundingClientRect().bottom);
    assert.ok(Math.abs(shortGap)<=2,'a short shared archive ends at the composer');
    await pull();
    await message('Сообщение 0').waitFor();
    assert.ok(Math.abs((await shortAnchor.boundingBox()).y-shortY)<=2,'a shared short page retains its position');
    assert.deepEqual(olderRequests(shortArchive.id).map(q => q.before), ['12.11', '12.revised-11']);
    assert.equal(await unavailable.count(), 0);

    await row(longArchive.title).click();
    await message('Последний ответ из копии').waitFor();
    await opening.waitFor({state:'hidden'});
    assert.equal(cacheRequests.filter(q=>q.task===longArchive.id).length,1);
    const check=requests.find(q=>q.task===longArchive.id);
    assert.equal(check.known,'archive-cache','verify the saved copy without downloading it again');
    assert.equal(check.watch,undefined,'the first check must not wait for a change');
    const cachedReply=message('Последний ответ из копии');
    const cachedY=(await cachedReply.boundingBox()).y;
    await page.locator('#shared-note-status').getByText(/в архиве/).waitFor();
    await page.locator('#shared-context').waitFor();
    assert.ok(Math.abs((await cachedReply.boundingBox()).y-cachedY)<=2);
    releaseFresh();
    await message('Самое последнее сообщение').waitFor();
    await atEnd();
    await opening.waitFor({state:'hidden'});
    assert.equal(requests.filter(q=>q.task===longArchive.id&&!q.before).length,1);
    assert.equal(await thread.getByRole('status',{name:'Загружаем переписку с ПК-2…'}).count(),0);
    assert.equal(olderRequests(longArchive.id).length, 0, 'fresh tail did not load older pages');
    await openTop();
    await pull();
    const icon = olderLoading.locator('.am-activity-mark');
    await icon.waitFor();
    assert.match(await icon.evaluate(n => getComputedStyle(n).maskImage), /activity-mark\.png/);
    await unavailable.waitFor();
    assert.equal(await message('Самое последнее сообщение').count(), 1);
    assert.equal(olderRequests(longArchive.id, '30.29').length, 1);
    archiveOffline = false;
    const firstAnchor = message('Сообщение 30');
    const firstY = (await firstAnchor.boundingBox()).y;
    await pull();
    await olderLoading.waitFor();
    assert.equal((await firstAnchor.boundingBox()).y,firstY,'a pending retry leaves the transcript in place');
    await pull();
    await message('Сообщение 15').waitFor();
    assert.ok(Math.abs((await firstAnchor.boundingBox()).y - firstY) <= 2, 'first prepend moved the visible reply');
    assert.equal(olderRequests(longArchive.id, '30.29').length, 2, 'an in-flight request was duplicated');
    await openTop();
    const secondAnchor = message('Сообщение 15');
    const secondY = (await secondAnchor.boundingBox()).y;
    await pull();
    await message('Сообщение 0').waitFor();
    await olderLoading.waitFor({state:'detached'});
    // Check after painting as well. A native wheel animation may start after the prepend.
    const checkSecondAnchor = async () => assert.ok(Math.abs((await secondAnchor.boundingBox()).y - secondY) <= 2, 'second prepend moved the visible reply');
    await checkSecondAnchor();
    await page.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(() => resolve()))));
    await checkSecondAnchor();
    assert.deepEqual(olderRequests(longArchive.id).map(q => q.before), ['30.29', '30.29', '15.14']);
    assert.equal(await thread.locator('.am-chat-date').count(), 1, 'reached the confirmed beginning');
    await openTop();
    await pull();
    await delay(450);
    assert.equal(olderRequests(longArchive.id).length, 3, 'the confirmed beginning has no previous page');
    assert.equal(await olderLoading.count(), 0);
    assert.equal(await unavailable.count(), 0);
    await row(legacy.title).click();
    verifyCopy = true;
    const confirmed = page.waitForResponse(r => r.url().includes('shared-task-chat?') && r.url().includes('known=archive-cache'));
    await row(longArchive.title).click();
    await cachedReply.waitFor();
    const beforeConfirmation=(await cachedReply.boundingBox()).y;
    await page.locator('#shared-note-status').getByText(/в архиве/).waitFor();
    releaseConfirmation();
    await confirmed;
    await page.evaluate(()=>new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(()=>resolve()))));
    assert.ok(Math.abs((await cachedReply.boundingBox()).y-beforeConfirmation)<=2,'cache confirmation moved the reply');
    assert.equal(await message('Самое последнее сообщение').count(), 0);
    assert.equal(await retry.count(), 0);
    revoke = true;
    await page.evaluate(() => window.dispatchEvent(new Event('online')));
    await message('Переписка недоступна').waitFor();
    assert.equal(await message('Последний ответ из копии').count(), 0, 'a confirmed revocation clears a displayed copy');
    assert.equal(await retry.count(), 0);
    await row(legacy.title).click();
    const sent = requests.length;
    await page.waitForTimeout(4000);
    assert.equal(requests.length, sent);
    assert.equal(await input.isVisible(), false);
    await page.evaluate(() => localStorage.setItem('messenger-lang', 'en'));
    // Start a window in the saved language while the original window keeps polling.
    const english = await context.newPage();
    english.on('pageerror', error => errors.push(error.message));
    await english.goto(fixtureURL);
    for (const task of [ownLost, lost]) {
      await row(task.title, english).getByText('Contact lost', {exact: true}).waitFor();
    }
    assert.deepEqual(errors, []);
    console.log(engine + ': retained task status and hiding, shared archive opening, anchored pagination, boundary recovery, and retry');
  } finally {
    await browser.close();
  }
})().catch(error => { console.error(error); process.exitCode = 1; });
