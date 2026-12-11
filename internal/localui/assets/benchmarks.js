(() => {
  'use strict';

  const $ = (id) => document.getElementById(id);

  const SUITES = {
    'coding-core-v1': {
      id: 'coding-core-v1',
      name: 'Базовый кодинг v1',
      tasks: [
        { id: 'SWE-1', title: 'Исправление гонки данных (race condition)', kind: 'SWE' },
        { id: 'SWE-2', title: 'Многофайловая фича (4 файла + тесты)', kind: 'SWE' },
        { id: 'SWE-3', title: 'Рефакторинг парсера без регрессий', kind: 'SWE' },
        { id: 'TERM-1', title: 'Отладка сборки по логу компилятора', kind: 'Terminal' },
        { id: 'TERM-2', title: 'Миграция SQLite без потери данных', kind: 'Terminal' },
        { id: 'POLY-1', title: 'Оптимизация алгоритма и аллокаций', kind: 'Polyglot' },
      ],
    },
    'swe-lite-v1': {
      id: 'swe-lite-v1',
      name: 'SWE-Lite v1',
      tasks: [
        { id: 'SWE-1', title: 'Исправление гонки данных', kind: 'SWE' },
        { id: 'SWE-2', title: 'Многофайловая фича', kind: 'SWE' },
        { id: 'SWE-3', title: 'Рефакторинг парсера', kind: 'SWE' },
      ],
    },
    'terminal-mini-v1': {
      id: 'terminal-mini-v1',
      name: 'Terminal-Bench Mini v1',
      tasks: [
        { id: 'TERM-1', title: 'Отладка сборки по логу', kind: 'Terminal' },
        { id: 'TERM-2', title: 'Миграция SQLite', kind: 'Terminal' },
        { id: 'TERM-3', title: 'Починка CI-скрипта и зависимостей', kind: 'Terminal' },
      ],
    },
  };

  const AVAILABLE_PARTICIPANTS = [
    { id: 'pc1-qwen4-fast', computer: 'PC-1', name: 'Qwen4-35B-A3B', engine: 'qwen4_fast · VRAM+RAM', local: true },
    { id: 'pc1-qwen4-llama', computer: 'PC-1', name: 'Qwen4-35B-A3B', engine: 'llama.cpp · Q4_K_M', local: true },
    { id: 'pc1-codex', computer: 'PC-1', name: 'Codex High', engine: 'Облако · OpenAI', local: false },
    { id: 'mac-qwen3-4b', computer: 'MacBook', name: 'Qwen3-4B', engine: 'llama.cpp · Q4_K_M', local: true },
    { id: 'mac-claude', computer: 'MacBook', name: 'Claude Sonnet', engine: 'Облако · Anthropic', local: false },
  ];

  const state = {
    tab: 'overview',
    selectedRunId: 'run-2026-12-11',
    compareRunId: 'run-2026-12-10',
    running: false,
    profiles: [
      {
        id: 'prof-4090-vs-cloud',
        name: '4090 vs Облако · Кодинг',
        suiteId: 'coding-core-v1',
        participants: ['pc1-qwen4-fast', 'pc1-qwen4-llama', 'pc1-codex', 'mac-claude', 'mac-qwen3-4b'],
        lastRun: '11 дек, 18:10',
      },
      {
        id: 'prof-engines-pc1',
        name: 'Сравнение движков на PC-1',
        suiteId: 'terminal-mini-v1',
        participants: ['pc1-qwen4-fast', 'pc1-qwen4-llama'],
        lastRun: '10 дек, 21:40',
      },
    ],
    runs: [
      {
        id: 'run-2026-12-11',
        date: '11 дек, 18:10',
        kotelVersion: 'v1.0.37',
        suiteId: 'coding-core-v1',
        profileName: '4090 vs Облако · Кодинг',
        note: 'После добавления retry-лимита и Q8 KV-cache',
        results: [
          {
            participantId: 'pc1-codex',
            computer: 'PC-1',
            name: 'Codex High',
            engine: 'Облако',
            local: false,
            passed: 6,
            total: 6,
            inputTok: 42800,
            cacheTok: 184000,
            outputTok: 9400,
            durationSec: 218,
            tokPerSec: 68,
            avgSteps: 6.2,
            costUsd: 1.42,
            tasks: { 'SWE-1': true, 'SWE-2': true, 'SWE-3': true, 'TERM-1': true, 'TERM-2': true, 'POLY-1': true },
          },
          {
            participantId: 'mac-claude',
            computer: 'MacBook',
            name: 'Claude Sonnet',
            engine: 'Облако',
            local: false,
            passed: 5,
            total: 6,
            inputTok: 39100,
            cacheTok: 210500,
            outputTok: 11200,
            durationSec: 245,
            tokPerSec: 54,
            avgSteps: 7.0,
            costUsd: 1.68,
            tasks: { 'SWE-1': true, 'SWE-2': true, 'SWE-3': true, 'TERM-1': true, 'TERM-2': true, 'POLY-1': false },
          },
          {
            participantId: 'pc1-qwen4-fast',
            computer: 'PC-1',
            name: 'Qwen4-35B-A3B',
            engine: 'qwen4_fast',
            local: true,
            passed: 5,
            total: 6,
            inputTok: 58400,
            cacheTok: 245000,
            outputTok: 16800,
            durationSec: 112,
            tokPerSec: 214,
            avgSteps: 8.5,
            costUsd: 0,
            tasks: { 'SWE-1': true, 'SWE-2': true, 'SWE-3': false, 'TERM-1': true, 'TERM-2': true, 'POLY-1': true },
          },
          {
            participantId: 'pc1-qwen4-llama',
            computer: 'PC-1',
            name: 'Qwen4-35B-A3B',
            engine: 'llama.cpp',
            local: true,
            passed: 5,
            total: 6,
            inputTok: 61200,
            cacheTok: 238000,
            outputTok: 17400,
            durationSec: 164,
            tokPerSec: 138,
            avgSteps: 8.8,
            costUsd: 0,
            tasks: { 'SWE-1': true, 'SWE-2': true, 'SWE-3': false, 'TERM-1': true, 'TERM-2': true, 'POLY-1': true },
          },
          {
            participantId: 'mac-qwen3-4b',
            computer: 'MacBook',
            name: 'Qwen3-4B',
            engine: 'llama.cpp',
            local: true,
            passed: 3,
            total: 6,
            inputTok: 74000,
            cacheTok: 192000,
            outputTok: 22100,
            durationSec: 320,
            tokPerSec: 70,
            avgSteps: 11.4,
            costUsd: 0,
            tasks: { 'SWE-1': true, 'SWE-2': false, 'SWE-3': false, 'TERM-1': true, 'TERM-2': false, 'POLY-1': true },
          },
        ],
      },
      {
        id: 'run-2026-12-10',
        date: '10 дек, 21:40',
        kotelVersion: 'v1.0.36',
        suiteId: 'coding-core-v1',
        profileName: '4090 vs Облако · Кодинг',
        note: 'Базовый замер до правок харнеса',
        results: [
          {
            participantId: 'pc1-codex',
            computer: 'PC-1',
            name: 'Codex High',
            engine: 'Облако',
            local: false,
            passed: 6,
            total: 6,
            inputTok: 44100,
            cacheTok: 176000,
            outputTok: 9800,
            durationSec: 224,
            tokPerSec: 66,
            avgSteps: 6.5,
            costUsd: 1.48,
            tasks: { 'SWE-1': true, 'SWE-2': true, 'SWE-3': true, 'TERM-1': true, 'TERM-2': true, 'POLY-1': true },
          },
          {
            participantId: 'mac-claude',
            computer: 'MacBook',
            name: 'Claude Sonnet',
            engine: 'Облако',
            local: false,
            passed: 5,
            total: 6,
            inputTok: 41200,
            cacheTok: 198000,
            outputTok: 11900,
            durationSec: 251,
            tokPerSec: 52,
            avgSteps: 7.3,
            costUsd: 1.74,
            tasks: { 'SWE-1': true, 'SWE-2': true, 'SWE-3': true, 'TERM-1': true, 'TERM-2': true, 'POLY-1': false },
          },
          {
            participantId: 'pc1-qwen4-fast',
            computer: 'PC-1',
            name: 'Qwen4-35B-A3B',
            engine: 'qwen4_fast',
            local: true,
            passed: 4,
            total: 6,
            inputTok: 79200,
            cacheTok: 212000,
            outputTok: 23400,
            durationSec: 158,
            tokPerSec: 196,
            avgSteps: 11.2,
            costUsd: 0,
            tasks: { 'SWE-1': true, 'SWE-2': false, 'SWE-3': false, 'TERM-1': true, 'TERM-2': true, 'POLY-1': true },
          },
          {
            participantId: 'pc1-qwen4-llama',
            computer: 'PC-1',
            name: 'Qwen4-35B-A3B',
            engine: 'llama.cpp',
            local: true,
            passed: 4,
            total: 6,
            inputTok: 81000,
            cacheTok: 205000,
            outputTok: 24100,
            durationSec: 215,
            tokPerSec: 131,
            avgSteps: 11.5,
            costUsd: 0,
            tasks: { 'SWE-1': true, 'SWE-2': false, 'SWE-3': false, 'TERM-1': true, 'TERM-2': true, 'POLY-1': true },
          },
          {
            participantId: 'mac-qwen3-4b',
            computer: 'MacBook',
            name: 'Qwen3-4B',
            engine: 'llama.cpp',
            local: true,
            passed: 2,
            total: 6,
            inputTok: 88000,
            cacheTok: 165000,
            outputTok: 26500,
            durationSec: 365,
            tokPerSec: 68,
            avgSteps: 13.0,
            costUsd: 0,
            tasks: { 'SWE-1': true, 'SWE-2': false, 'SWE-3': false, 'TERM-1': true, 'TERM-2': false, 'POLY-1': false },
          },
        ],
      },
    ],
  };

  const fmtNum = (n) => new Intl.NumberFormat('ru-RU').format(Math.round(n));
  const fmtTok = (n) => (n >= 1000 ? (n / 1000).toFixed(1).replace('.', ',') + ' тыс.' : String(n));
  const fmtDur = (s) => {
    const m = Math.floor(s / 60);
    const sec = s % 60;
    return m > 0 ? `${m}м ${sec}с` : `${sec}с`;
  };
  const pct = (p, t) => (t ? Math.round((p / t) * 100) : 0);

  function el(tag, cls, text) {
    const node = document.createElement(tag);
    if (cls) node.className = cls;
    if (text !== undefined) node.textContent = text;
    return node;
  }

  function currentRun() {
    return state.runs.find((r) => r.id === state.selectedRunId) || state.runs[0];
  }

  function compareRun() {
    if (!state.compareRunId) return null;
    return state.runs.find((r) => r.id === state.compareRunId) || null;
  }

  function syncSelects() {
    const runSel = $('bench-run-select');
    const cmpSel = $('bench-compare-select');
    if (!runSel || !cmpSel) return;
    runSel.replaceChildren();
    cmpSel.replaceChildren();
    const noneOpt = el('option', '', 'Без сравнения');
    noneOpt.value = '';
    cmpSel.append(noneOpt);
    for (const r of state.runs) {
      const label = `${r.date} · ${r.kotelVersion} · ${r.profileName}`;
      const o1 = el('option', '', label);
      o1.value = r.id;
      if (r.id === state.selectedRunId) o1.selected = true;
      runSel.append(o1);
      if (r.id !== state.selectedRunId) {
        const o2 = el('option', '', 'Сравнить с: ' + r.date + ' (' + r.kotelVersion + ')');
        o2.value = r.id;
        if (r.id === state.compareRunId) o2.selected = true;
        cmpSel.append(o2);
      }
    }
  }

  function renderOverview() {
    const host = $('bench-panel-overview');
    if (!host) return;
    host.replaceChildren();
    const run = currentRun();
    if (!run) return;
    const prev = compareRun();
    const suite = SUITES[run.suiteId] || SUITES['coding-core-v1'];

    const sorted = [...run.results].sort((a, b) => pct(b.passed, b.total) - pct(a.passed, a.total) || a.durationSec - b.durationSec);
    const bestOverall = sorted[0];
    const bestLocal = sorted.find((r) => r.local);
    const bestCloud = sorted.find((r) => !r.local);

    // KPI strip
    const kpis = el('div', 'am-bench-kpis');
    const addKpi = (label, val, sub) => {
      const c = el('div', 'am-card am-bench-kpi');
      c.append(el('span', 'am-bench-kpi-label', label), el('span', 'am-bench-kpi-val', val), el('span', 'am-bench-kpi-sub', sub));
      kpis.append(c);
    };
    addKpi('Лидер по уму', bestOverall ? `${pct(bestOverall.passed, bestOverall.total)}% (${bestOverall.passed}/${bestOverall.total})` : '—', bestOverall ? `${bestOverall.name} · ${bestOverall.computer}` : '');
    addKpi('Лучший локальный', bestLocal ? `${pct(bestLocal.passed, bestLocal.total)}% (${bestLocal.passed}/${bestLocal.total})` : '—', bestLocal ? `${bestLocal.name} · ${bestLocal.engine} · 0 ₽` : 'Нет локальных');
    addKpi('Скорость локального', bestLocal ? `${bestLocal.tokPerSec} tok/s` : '—', bestLocal ? `Прогон за ${fmtDur(bestLocal.durationSec)}` : '');
    addKpi('Цена прогона', bestCloud ? `$${bestCloud.costUsd.toFixed(2)} vs 0 ₽` : '0 ₽', run.note || `${suite.name} · ${run.kotelVersion}`);
    host.append(kpis);

    // Main comparison table
    const tableCard = el('div', 'am-card am-bench-table-card');
    const head = el('div', 'am-bench-card-head');
    head.append(
      el('h4', '', `Сравнение участников · ${suite.name}`),
      el('span', 'am-small am-muted', `${run.date} · ${run.kotelVersion}${run.note ? ' · ' + run.note : ''}`)
    );
    tableCard.append(head);

    const table = el('table', 'am-bench-table');
    const thead = el('thead');
    const hr = el('tr');
    for (const h of ['Участник', 'Ум (pass@1)', 'Токены (вход / кэш / выход)', 'Время и скорость', 'Шаги', 'Цена']) {
      hr.append(el('th', '', h));
    }
    thead.append(hr);
    table.append(thead);

    const tbody = el('tbody');
    for (const row of sorted) {
      const tr = el('tr');
      const prevRow = prev ? prev.results.find((p) => p.participantId === row.participantId) : null;
      const curPct = pct(row.passed, row.total);
      const prevPct = prevRow ? pct(prevRow.passed, prevRow.total) : null;

      // Agent cell
      const tdAgent = el('td');
      const ac = el('div', 'am-bench-agent-cell');
      ac.append(el('span', 'am-bench-agent-name', `${row.name}`), el('span', 'am-bench-agent-meta', `${row.computer} · ${row.engine}`));
      tdAgent.append(ac);

      // Score cell
      const tdScore = el('td');
      const sw = el('div', 'am-bench-score-wrap');
      const track = el('div', 'am-bench-bar-track');
      const fill = el('span', 'am-bench-bar-fill');
      fill.style.width = curPct + '%';
      track.append(fill);
      const label = el('span', '', `${curPct}% (${row.passed}/${row.total})`);
      sw.append(track, label);
      if (prevPct !== null && curPct !== prevPct) {
        const diff = curPct - prevPct;
        sw.append(el('span', diff > 0 ? 'am-bench-delta-up' : 'am-bench-delta-down', `${diff > 0 ? '+' : ''}${diff}%`));
      }
      tdScore.append(sw);

      // Tokens cell
      const tdTok = el('td');
      const tokWrap = el('div', 'am-bench-agent-cell');
      const totalNew = row.inputTok + row.outputTok;
      const tokMain = el('span', '', `${fmtTok(row.inputTok)} / ${fmtTok(row.cacheTok)} / ${fmtTok(row.outputTok)}`);
      tokWrap.append(tokMain);
      if (prevRow) {
        const prevNew = prevRow.inputTok + prevRow.outputTok;
        const pctDiff = Math.round(((totalNew - prevNew) / Math.max(1, prevNew)) * 100);
        if (pctDiff !== 0) {
          tokWrap.append(el('span', pctDiff < 0 ? 'am-bench-delta-up' : 'am-bench-delta-down', `${pctDiff > 0 ? '+' : ''}${pctDiff}% новых токенов`));
        }
      }
      tdTok.append(tokWrap);

      // Speed cell
      const tdSpeed = el('td');
      const spWrap = el('div', 'am-bench-agent-cell');
      spWrap.append(el('span', '', fmtDur(row.durationSec)), el('span', 'am-bench-agent-meta', `${fmtNum(row.tokPerSec)} tok/s`));
      tdSpeed.append(spWrap);

      // Steps
      const tdSteps = el('td', '', row.avgSteps.toFixed(1));

      // Cost
      const tdCost = el('td', '', row.local ? '0 ₽' : `$${row.costUsd.toFixed(2)}`);

      tr.append(tdAgent, tdScore, tdTok, tdSpeed, tdSteps, tdCost);
      tbody.append(tr);
    }
    table.append(tbody);
    const wrap1 = el('div', 'am-bench-table-wrap');
    wrap1.append(table);
    tableCard.append(wrap1);
    host.append(tableCard);

    // Per-task matrix
    const matCard = el('div', 'am-card am-bench-table-card');
    const matHead = el('div', 'am-bench-card-head');
    matHead.append(el('h4', '', 'Матрица задач (скрытые автотесты)'), el('span', 'am-small am-muted', 'PASS = пройдены FAIL_TO_PASS + PASS_TO_PASS'));
    matCard.append(matHead);

    const mTable = el('table', 'am-bench-table am-bench-matrix');
    const mHead = el('thead');
    const mhr = el('tr');
    mhr.append(el('th', '', 'Задача'));
    for (const r of sorted) {
      const shortCol = el('th');
      const cw = el('div', 'am-bench-agent-cell');
      cw.append(el('span', 'am-bench-agent-name', r.name), el('span', 'am-bench-agent-meta', r.engine));
      shortCol.append(cw);
      mhr.append(shortCol);
    }
    mHead.append(mhr);
    mTable.append(mHead);

    const mBody = el('tbody');
    for (const t of suite.tasks) {
      const tr = el('tr');
      const tdName = el('td');
      const nw = el('div', 'am-bench-agent-cell');
      nw.append(el('span', 'am-bench-agent-name', `${t.id} · ${t.title}`), el('span', 'am-bench-agent-meta', t.kind));
      tdName.append(nw);
      tr.append(tdName);
      for (const r of sorted) {
        const ok = !!r.tasks[t.id];
        const td = el('td');
        td.append(el('span', ok ? 'am-bench-pill am-bench-pill-pass' : 'am-bench-pill am-bench-pill-fail', ok ? 'PASS' : 'FAIL'));
        tr.append(td);
      }
      mBody.append(tr);
    }
    mTable.append(mBody);
    const wrap2 = el('div', 'am-bench-table-wrap');
    wrap2.append(mTable);
    matCard.append(wrap2);
    host.append(matCard);
  }

  function renderHistory() {
    const host = $('bench-panel-history');
    if (!host) return;
    host.replaceChildren();
    const list = el('div', 'am-bench-list');
    for (const r of state.runs) {
      const card = el('article', 'am-card am-bench-run-row');
      const info = el('div', 'am-bench-run-info');
      const title = el('div', 'am-bench-run-title');
      title.append(el('span', '', `${r.date} · ${r.profileName}`), el('span', 'am-badge', r.kotelVersion));
      const summary = r.results.map((x) => `${x.name} (${x.engine}): ${pct(x.passed, x.total)}%`).join(' · ');
      info.append(title, el('div', 'am-bench-run-meta', r.note || ''), el('div', 'am-bench-run-meta', summary));
      const actions = el('div', 'am-actions');
      const openBtn = el('button', '', 'Открыть');
      openBtn.type = 'button';
      openBtn.addEventListener('click', () => {
        state.selectedRunId = r.id;
        setTab('overview');
      });
      const rerunBtn = el('button', '', 'Повторить');
      rerunBtn.type = 'button';
      rerunBtn.addEventListener('click', () => simulateRun(r.suiteId, r.profileName, r.results.map((x) => x.participantId), 'Повтор прогона от ' + r.date));
      actions.append(openBtn, rerunBtn);
      card.append(info, actions);
      list.append(card);
    }
    host.append(list);
  }

  function renderProfiles() {
    const host = $('bench-panel-profiles');
    if (!host) return;
    host.replaceChildren();
    const list = el('div', 'am-bench-list');
    for (const p of state.profiles) {
      const suite = SUITES[p.suiteId] || SUITES['coding-core-v1'];
      const card = el('article', 'am-card am-bench-run-row');
      const info = el('div', 'am-bench-run-info');
      const title = el('div', 'am-bench-run-title');
      title.append(el('span', '', p.name), el('span', 'am-badge', suite.name));
      const names = p.participants.map((id) => {
        const a = AVAILABLE_PARTICIPANTS.find((x) => x.id === id);
        return a ? `${a.computer}: ${a.name} (${a.engine})` : id;
      }).join(' · ');
      info.append(title, el('div', 'am-bench-run-meta', names), el('div', 'am-bench-run-meta', `Последний запуск: ${p.lastRun}`));
      const actions = el('div', 'am-actions');
      const runBtn = el('button', 'am-primary', 'Запустить снова');
      runBtn.type = 'button';
      runBtn.addEventListener('click', () => simulateRun(p.suiteId, p.name, p.participants, 'Повтор профиля «' + p.name + '»'));
      actions.append(runBtn);
      card.append(info, actions);
      list.append(card);
    }
    host.append(list);
  }

  function setTab(next) {
    state.tab = next;
    const tabs = document.querySelectorAll('[data-bench-tab]');
    const idx = next === 'overview' ? 0 : next === 'history' ? 1 : 2;
    const tablist = document.querySelector('.am-bench-tabs');
    if (tablist) tablist.style.setProperty('--am-selected-segment', String(idx));
    tabs.forEach((btn) => {
      const active = btn.dataset.benchTab === next;
      btn.setAttribute('aria-selected', String(active));
      btn.tabIndex = active ? 0 : -1;
    });
    const ov = $('bench-panel-overview');
    const hi = $('bench-panel-history');
    const pr = $('bench-panel-profiles');
    const ctrl = $('bench-overview-controls');
    if (ov) ov.hidden = next !== 'overview';
    if (hi) hi.hidden = next !== 'history';
    if (pr) pr.hidden = next !== 'profiles';
    if (ctrl) ctrl.hidden = next !== 'overview';
    render();
  }

  function render() {
    syncSelects();
    if (state.tab === 'overview') renderOverview();
    else if (state.tab === 'history') renderHistory();
    else renderProfiles();
  }

  function renderCreateParticipants() {
    const box = $('bench-create-participants');
    if (!box) return;
    box.replaceChildren();
    const byComp = new Map();
    for (const p of AVAILABLE_PARTICIPANTS) {
      if (!byComp.has(p.computer)) byComp.set(p.computer, []);
      byComp.get(p.computer).push(p);
    }
    for (const [comp, items] of byComp) {
      box.append(el('div', 'am-bench-group-title', comp));
      for (const item of items) {
        const label = el('label', 'am-bench-check-row');
        const cb = document.createElement('input');
        cb.type = 'checkbox';
        cb.className = 'am-checkbox';
        cb.value = item.id;
        cb.checked = item.id !== 'mac-qwen3-4b';
        label.append(cb, el('span', '', `${item.name} · ${item.engine}`));
        box.append(label);
      }
    }
  }

  function simulateRun(suiteId, profileName, participantIds, note) {
    if (state.running) return;
    state.running = true;
    setTab('overview');
    const banner = $('bench-live-banner');
    const title = $('bench-live-title');
    const prog = $('bench-live-progress');
    const fill = $('bench-live-fill');
    const detail = $('bench-live-detail');
    const suite = SUITES[suiteId] || SUITES['coding-core-v1'];
    const totalTrials = suite.tasks.length * participantIds.length;
    if (banner) banner.hidden = false;
    if (title) title.textContent = `Идёт измерение: ${profileName}`;
    let step = 0;
    const tick = () => {
      step += Math.max(1, Math.ceil(totalTrials / 6));
      if (step > totalTrials) step = totalTrials;
      if (prog) prog.textContent = `${step} / ${totalTrials}`;
      if (fill) fill.style.width = `${Math.round((step / totalTrials) * 100)}%`;
      if (detail) detail.textContent = step < totalTrials
        ? 'Изолированный прогон на выбранных компьютерах + проверка скрытых автотестов…'
        : 'Готово! Результаты сохранены в benchmarks.sqlite';
      if (step < totalTrials) {
        setTimeout(tick, 320);
      } else {
        setTimeout(() => {
          state.running = false;
          if (banner) banner.hidden = true;
          const nowStr = 'Только что';
          const prev = state.runs[0];
          const newId = 'run-' + Date.now();
          const newResults = participantIds.map((pid) => {
            const base = prev.results.find((r) => r.participantId === pid);
            const meta = AVAILABLE_PARTICIPANTS.find((a) => a.id === pid);
            if (base) return { ...base, tasks: { ...base.tasks } };
            return {
              participantId: pid,
              computer: meta ? meta.computer : 'PC-1',
              name: meta ? meta.name : pid,
              engine: meta ? meta.engine : '',
              local: meta ? meta.local : true,
              passed: suite.tasks.length - 1,
              total: suite.tasks.length,
              inputTok: 48000,
              cacheTok: 180000,
              outputTok: 14000,
              durationSec: 130,
              tokPerSec: 180,
              avgSteps: 7.5,
              costUsd: 0,
              tasks: Object.fromEntries(suite.tasks.map((t, i) => [t.id, i !== 2])),
            };
          });
          state.runs.unshift({
            id: newId,
            date: nowStr,
            kotelVersion: 'v1.0.37',
            suiteId,
            profileName,
            note: note || 'Новый прогон',
            results: newResults,
          });
          state.compareRunId = state.selectedRunId;
          state.selectedRunId = newId;
          render();
        }, 450);
      }
    };
    tick();
  }

  function init() {
    const openBtn = $('bench-open');
    const dlg = $('bench-dialog');
    const closeBtn = $('bench-close');
    const newBtn = $('bench-new-btn');
    const createDlg = $('bench-create-dialog');
    if (!openBtn || !dlg) return;

    openBtn.addEventListener('click', () => {
      render();
      if (!dlg.open) dlg.showModal();
    });
    closeBtn?.addEventListener('click', () => dlg.close());

    document.querySelectorAll('[data-bench-tab]').forEach((btn) => {
      btn.addEventListener('click', () => setTab(btn.dataset.benchTab));
    });

    $('bench-run-select')?.addEventListener('change', (e) => {
      state.selectedRunId = e.target.value;
      if (state.compareRunId === state.selectedRunId) state.compareRunId = '';
      render();
    });
    $('bench-compare-select')?.addEventListener('change', (e) => {
      state.compareRunId = e.target.value;
      renderOverview();
    });
    $('bench-rerun-btn')?.addEventListener('click', () => {
      const r = currentRun();
      if (!r) return;
      simulateRun(r.suiteId, r.profileName, r.results.map((x) => x.participantId), 'Повтор: ' + (r.note || r.profileName));
    });

    newBtn?.addEventListener('click', () => {
      renderCreateParticipants();
      if (createDlg && !createDlg.open) createDlg.showModal();
    });
    $('bench-create-close')?.addEventListener('click', () => createDlg?.close());
    $('bench-create-cancel')?.addEventListener('click', () => createDlg?.close());
    $('bench-create-start')?.addEventListener('click', () => {
      const suiteId = $('bench-create-suite')?.value || 'coding-core-v1';
      const note = $('bench-create-note')?.value.trim() || '';
      const chosen = Array.from(document.querySelectorAll('#bench-create-participants input:checked')).map((el) => el.value);
      if (!chosen.length) return;
      const saveProf = $('bench-create-save-profile')?.checked;
      const profName = note || (SUITES[suiteId]?.name || 'Свой набор');
      if (saveProf) {
        state.profiles.unshift({ id: 'prof-' + Date.now(), name: profName, suiteId, participants: chosen, lastRun: 'Только что' });
      }
      createDlg?.close();
      simulateRun(suiteId, profName, chosen, note);
    });
  }

  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', init);
  else init();
})();
