(() => {
  'use strict';

  const $ = (id) => document.getElementById(id);

  const CATEGORIES = [
    { id: 'all', label: 'Все' },
    { id: 'coding', label: 'Программирование' },
    { id: 'agents', label: 'Агенты и MCP' },
    { id: 'reasoning', label: 'Рассуждение' },
    { id: 'kotel', label: 'Свои (Kotel)' },
  ];

  // Catalog of selectable benchmarks (user can toggle any subset when launching a run)
  const BENCHMARKS = [
    // Программирование
    { id: 'swe-pro', name: 'SWE-bench Pro', desc: 'Сложные задачи в реальных репозиториях', category: 'coding' },
    { id: 'swe-verified', name: 'SWE-bench Verified', desc: 'Исправление ошибок в коде', category: 'coding' },
    { id: 'terminal-bench', name: 'Terminal-Bench', desc: 'Самостоятельная работа через терминал', category: 'coding' },
    { id: 'livecode', name: 'LiveCodeBench', desc: 'Написание кода и алгоритмов', category: 'coding' },
    // Агенты и MCP
    { id: 'tau2', name: 'τ²-Bench', desc: 'Агентная работа с инструментами', category: 'agents' },
    { id: 'mcp-atlas', name: 'MCP Atlas', desc: 'Использование MCP-инструментов', category: 'agents' },
    { id: 'mrcr-v2', name: 'MRCR v2', desc: 'Работа с длинным контекстом', category: 'agents' },
    { id: 'ifbench', name: 'IFBench', desc: 'Точное соблюдение инструкций', category: 'agents' },
    // Рассуждение
    { id: 'arc-agi-2', name: 'ARC-AGI-2', desc: 'Логика и нестандартное мышление', category: 'reasoning' },
    { id: 'gpqa', name: 'GPQA Diamond', desc: 'Сложные рассуждения и знания', category: 'reasoning' },
    // Свои бенчмарки Kotel
    { id: 'kotel-coding', name: 'Kotel Coding', desc: 'Написание и правка кода в нашем харнесе', category: 'kotel' },
    { id: 'kotel-debug', name: 'Kotel Debugging', desc: 'Поиск причин ошибок по логам и стеку', category: 'kotel' },
    { id: 'kotel-plan', name: 'Kotel Planning', desc: 'Декомпозиция сложных задач', category: 'kotel' },
    { id: 'kotel-coord', name: 'Kotel Coordination', desc: 'Управление исполнителями и сетью', category: 'kotel' },
    { id: 'kotel-review', name: 'Kotel Review', desc: 'Проверка чужой работы и диффов', category: 'kotel' },
    { id: 'kotel-autonomy', name: 'Kotel Autonomy', desc: 'Решение задач без участия человека', category: 'kotel' },
  ];

  // Distinct, readable bar colors for participants (work cleanly in both dark & light themes)
  const PALETTE = ['#4f8ef7', '#34c38f', '#e8a256', '#a77bf3', '#ef6c82'];

  const PARTICIPANTS = [
    { id: 'pc1-codex-high', computer: 'PC-1', label: 'Codex High', sub: 'PC-1 · Облако', color: PALETTE[0], local: false },
    { id: 'mac-claude-high', computer: 'MacBook', label: 'Claude Sonnet High', sub: 'MacBook · Облако', color: PALETTE[1], local: false },
    { id: 'pc1-qwen4-fast-high', computer: 'PC-1', label: 'Qwen4-35B High (qwen4_fast)', sub: 'PC-1 · 4090 · qwen4_fast', color: PALETTE[2], local: true },
    { id: 'pc1-qwen4-llama-med', computer: 'PC-1', label: 'Qwen4-35B Med (llama.cpp)', sub: 'PC-1 · 4090 · llama.cpp', color: PALETTE[3], local: true },
    { id: 'mac-qwen3-4b', computer: 'MacBook', label: 'Qwen3-4B (llama.cpp)', sub: 'MacBook · llama.cpp', color: PALETTE[4], local: true },
  ];

  const PERF_METRICS = [
    { id: 'genTokS', name: 'Скорость генерации', desc: 'Чем выше, тем быстрее ответы и итерации', unit: 'tok/s', higherBetter: true },
    { id: 'ttftMs', name: 'Время до первого токена (TTFT)', desc: 'Отзывчивость модели на старте шага', unit: 'мс', higherBetter: false },
    { id: 'promptTokS', name: 'Скорость обработки контекста', desc: 'Насколько быстро модель проглатывает файлы проекта', unit: 'tok/s', higherBetter: true },
    { id: 'maxCtxK', name: 'Рабочий контекст', desc: 'Реально настроенное окно контекста', unit: 'тыс. ток.', higherBetter: true },
    { id: 'avgSec', name: 'Среднее время решения задачи', desc: 'Полное время от старта до зелёных тестов', unit: 'сек', higherBetter: false },
    { id: 'tokensPerTaskK', name: 'Расход новых токенов на задачу', desc: 'Экономичность контекста и харнеса', unit: 'тыс. ток.', higherBetter: false },
    { id: 'costPerTask', name: 'Средняя стоимость задачи', desc: 'Облачные API vs 0 ₽ на своей видеокарте', unit: '$', higherBetter: false },
  ];

  const state = {
    mode: 'bars', // bars | perf | history | profiles
    category: 'all',
    selectedRunId: 'run-2026-12-11',
    compareRunId: 'run-2026-12-10',
    hiddenParticipants: new Set(),
    running: false,
    profiles: [
      {
        id: 'prof-4090-full',
        name: '4090 vs Облако (полный рабочий)',
        participants: ['pc1-codex-high', 'mac-claude-high', 'pc1-qwen4-fast-high', 'pc1-qwen4-llama-med'],
        benchmarks: ['swe-pro', 'terminal-bench', 'livecode', 'mcp-atlas', 'mrcr-v2', 'ifbench', 'arc-agi-2', 'kotel-coding', 'kotel-debug', 'kotel-plan', 'kotel-autonomy'],
        lastRun: '11 дек, 18:10',
      },
      {
        id: 'prof-kotel-fast',
        name: 'Быстрый тест харнеса (только Kotel)',
        participants: ['pc1-qwen4-fast-high', 'pc1-qwen4-llama-med', 'mac-qwen3-4b'],
        benchmarks: ['kotel-coding', 'kotel-debug', 'kotel-plan', 'kotel-review', 'kotel-autonomy'],
        lastRun: '10 дек, 21:40',
      },
    ],
    runs: [
      {
        id: 'run-2026-12-11',
        date: '11 дек, 18:10',
        kotelVersion: 'v1.0.37',
        profileName: '4090 vs Облако (полный рабочий)',
        note: 'После добавления retry-лимита и Q8 KV-cache',
        participants: ['pc1-codex-high', 'mac-claude-high', 'pc1-qwen4-fast-high', 'pc1-qwen4-llama-med', 'mac-qwen3-4b'],
        benchmarks: ['swe-pro', 'terminal-bench', 'livecode', 'mcp-atlas', 'mrcr-v2', 'ifbench', 'arc-agi-2', 'kotel-coding', 'kotel-debug', 'kotel-plan', 'kotel-autonomy'],
        scores: {
          'swe-pro': { 'pc1-codex-high': 84, 'mac-claude-high': 79, 'pc1-qwen4-fast-high': 68, 'pc1-qwen4-llama-med': 65, 'mac-qwen3-4b': 34 },
          'terminal-bench': { 'pc1-codex-high': 88, 'mac-claude-high': 81, 'pc1-qwen4-fast-high': 74, 'pc1-qwen4-llama-med': 71, 'mac-qwen3-4b': 42 },
          'livecode': { 'pc1-codex-high': 91, 'mac-claude-high': 85, 'pc1-qwen4-fast-high': 82, 'pc1-qwen4-llama-med': 79, 'mac-qwen3-4b': 55 },
          'mcp-atlas': { 'pc1-codex-high': 82, 'mac-claude-high': 86, 'pc1-qwen4-fast-high': 75, 'pc1-qwen4-llama-med': 72, 'mac-qwen3-4b': 46 },
          'mrcr-v2': { 'pc1-codex-high': 76, 'mac-claude-high': 88, 'pc1-qwen4-fast-high': 79, 'pc1-qwen4-llama-med': 70, 'mac-qwen3-4b': 48 },
          'ifbench': { 'pc1-codex-high': 86, 'mac-claude-high': 84, 'pc1-qwen4-fast-high': 80, 'pc1-qwen4-llama-med': 77, 'mac-qwen3-4b': 58 },
          'arc-agi-2': { 'pc1-codex-high': 74, 'mac-claude-high': 78, 'pc1-qwen4-fast-high': 52, 'pc1-qwen4-llama-med': 49, 'mac-qwen3-4b': 22 },
          'kotel-coding': { 'pc1-codex-high': 94, 'mac-claude-high': 90, 'pc1-qwen4-fast-high': 85, 'pc1-qwen4-llama-med': 82, 'mac-qwen3-4b': 52 },
          'kotel-debug': { 'pc1-codex-high': 92, 'mac-claude-high': 88, 'pc1-qwen4-fast-high': 83, 'pc1-qwen4-llama-med': 80, 'mac-qwen3-4b': 50 },
          'kotel-plan': { 'pc1-codex-high': 90, 'mac-claude-high': 93, 'pc1-qwen4-fast-high': 78, 'pc1-qwen4-llama-med': 74, 'mac-qwen3-4b': 45 },
          'kotel-autonomy': { 'pc1-codex-high': 89, 'mac-claude-high': 86, 'pc1-qwen4-fast-high': 81, 'pc1-qwen4-llama-med': 77, 'mac-qwen3-4b': 41 },
        },
        perf: {
          'pc1-codex-high': { genTokS: 68, ttftMs: 920, promptTokS: 4200, maxCtxK: 200, avgSec: 36, tokensPerTaskK: 8.7, costPerTask: 0.24 },
          'mac-claude-high': { genTokS: 54, ttftMs: 1180, promptTokS: 3800, maxCtxK: 200, avgSec: 41, tokensPerTaskK: 8.4, costPerTask: 0.28 },
          'pc1-qwen4-fast-high': { genTokS: 214, ttftMs: 240, promptTokS: 2850, maxCtxK: 256, avgSec: 19, tokensPerTaskK: 12.5, costPerTask: 0 },
          'pc1-qwen4-llama-med': { genTokS: 138, ttftMs: 310, promptTokS: 1920, maxCtxK: 65, avgSec: 27, tokensPerTaskK: 13.1, costPerTask: 0 },
          'mac-qwen3-4b': { genTokS: 70, ttftMs: 350, promptTokS: 1150, maxCtxK: 32, avgSec: 53, tokensPerTaskK: 16.0, costPerTask: 0 },
        },
      },
      {
        id: 'run-2026-12-10',
        date: '10 дек, 21:40',
        kotelVersion: 'v1.0.36',
        profileName: '4090 vs Облако (полный рабочий)',
        note: 'Базовый замер до правок харнеса',
        participants: ['pc1-codex-high', 'mac-claude-high', 'pc1-qwen4-fast-high', 'pc1-qwen4-llama-med', 'mac-qwen3-4b'],
        benchmarks: ['swe-pro', 'terminal-bench', 'livecode', 'mcp-atlas', 'mrcr-v2', 'ifbench', 'arc-agi-2', 'kotel-coding', 'kotel-debug', 'kotel-plan', 'kotel-autonomy'],
        scores: {
          'swe-pro': { 'pc1-codex-high': 83, 'mac-claude-high': 79, 'pc1-qwen4-fast-high': 60, 'pc1-qwen4-llama-med': 58, 'mac-qwen3-4b': 28 },
          'terminal-bench': { 'pc1-codex-high': 87, 'mac-claude-high': 80, 'pc1-qwen4-fast-high': 66, 'pc1-qwen4-llama-med': 64, 'mac-qwen3-4b': 36 },
          'livecode': { 'pc1-codex-high': 90, 'mac-claude-high': 85, 'pc1-qwen4-fast-high': 78, 'pc1-qwen4-llama-med': 76, 'mac-qwen3-4b': 50 },
          'mcp-atlas': { 'pc1-codex-high': 82, 'mac-claude-high': 85, 'pc1-qwen4-fast-high': 67, 'pc1-qwen4-llama-med': 65, 'mac-qwen3-4b': 40 },
          'mrcr-v2': { 'pc1-codex-high': 76, 'mac-claude-high': 88, 'pc1-qwen4-fast-high': 71, 'pc1-qwen4-llama-med': 66, 'mac-qwen3-4b': 44 },
          'ifbench': { 'pc1-codex-high': 86, 'mac-claude-high': 84, 'pc1-qwen4-fast-high': 74, 'pc1-qwen4-llama-med': 71, 'mac-qwen3-4b': 52 },
          'arc-agi-2': { 'pc1-codex-high': 74, 'mac-claude-high': 78, 'pc1-qwen4-fast-high': 50, 'pc1-qwen4-llama-med': 48, 'mac-qwen3-4b': 21 },
          'kotel-coding': { 'pc1-codex-high': 93, 'mac-claude-high': 89, 'pc1-qwen4-fast-high': 75, 'pc1-qwen4-llama-med': 73, 'mac-qwen3-4b': 44 },
          'kotel-debug': { 'pc1-codex-high': 91, 'mac-claude-high': 87, 'pc1-qwen4-fast-high': 72, 'pc1-qwen4-llama-med': 70, 'mac-qwen3-4b': 41 },
          'kotel-plan': { 'pc1-codex-high': 90, 'mac-claude-high': 93, 'pc1-qwen4-fast-high': 72, 'pc1-qwen4-llama-med': 69, 'mac-qwen3-4b': 40 },
          'kotel-autonomy': { 'pc1-codex-high': 88, 'mac-claude-high': 85, 'pc1-qwen4-fast-high': 70, 'pc1-qwen4-llama-med': 67, 'mac-qwen3-4b': 33 },
        },
        perf: {
          'pc1-codex-high': { genTokS: 66, ttftMs: 950, promptTokS: 4100, maxCtxK: 200, avgSec: 38, tokensPerTaskK: 9.1, costPerTask: 0.25 },
          'mac-claude-high': { genTokS: 52, ttftMs: 1210, promptTokS: 3750, maxCtxK: 200, avgSec: 43, tokensPerTaskK: 8.8, costPerTask: 0.29 },
          'pc1-qwen4-fast-high': { genTokS: 196, ttftMs: 280, promptTokS: 2600, maxCtxK: 256, avgSec: 26, tokensPerTaskK: 17.1, costPerTask: 0 },
          'pc1-qwen4-llama-med': { genTokS: 131, ttftMs: 340, promptTokS: 1850, maxCtxK: 65, avgSec: 35, tokensPerTaskK: 17.5, costPerTask: 0 },
          'mac-qwen3-4b': { genTokS: 68, ttftMs: 370, promptTokS: 1100, maxCtxK: 32, avgSec: 61, tokensPerTaskK: 19.1, costPerTask: 0 },
        },
      },
    ],
  };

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

  function participantMeta(id) {
    return PARTICIPANTS.find((p) => p.id === id) || { id, computer: 'PC', label: id, sub: '', color: PALETTE[0], local: true };
  }

  function visibleParticipants(run) {
    return run.participants.filter((id) => !state.hiddenParticipants.has(id));
  }

  function renderCategoryPills() {
    const box = $('bench-cat-pills');
    if (!box) return;
    box.replaceChildren();
    if (state.mode !== 'bars') return;
    for (const cat of CATEGORIES) {
      const btn = el('button', 'am-bench-pill-btn', cat.label);
      btn.type = 'button';
      btn.setAttribute('role', 'tab');
      btn.setAttribute('aria-selected', String(state.category === cat.id));
      btn.addEventListener('click', () => {
        state.category = cat.id;
        render();
      });
      box.append(btn);
    }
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
      const o1 = el('option', '', `${r.date} · ${r.kotelVersion} · ${r.profileName}`);
      o1.value = r.id;
      if (r.id === state.selectedRunId) o1.selected = true;
      runSel.append(o1);
      if (r.id !== state.selectedRunId) {
        const o2 = el('option', '', `Сравнить: ${r.date} (${r.kotelVersion})`);
        o2.value = r.id;
        if (r.id === state.compareRunId) o2.selected = true;
        cmpSel.append(o2);
      }
    }
  }

  function renderLegend() {
    const box = $('bench-legend');
    if (!box) return;
    box.replaceChildren();
    const show = state.mode === 'bars' || state.mode === 'perf';
    box.hidden = !show;
    if (!show) return;
    const run = currentRun();
    if (!run) return;
    for (const pid of run.participants) {
      const p = participantMeta(pid);
      const chip = el('button', 'am-bench-legend-chip');
      chip.type = 'button';
      const muted = state.hiddenParticipants.has(pid);
      if (muted) chip.dataset.muted = 'true';
      chip.title = muted ? 'Показать модель на графиках' : 'Скрыть модель с графиков';
      const dot = el('span', 'am-bench-legend-dot');
      dot.style.background = p.color;
      chip.append(dot, el('span', '', p.label));
      chip.addEventListener('click', () => {
        if (state.hiddenParticipants.has(pid)) state.hiddenParticipants.delete(pid);
        else if (visibleParticipants(run).length > 1) state.hiddenParticipants.add(pid);
        render();
      });
      box.append(chip);
    }
  }

  function avgScore(run, pid, category) {
    const list = run.benchmarks.filter((bid) => {
      const b = BENCHMARKS.find((x) => x.id === bid);
      return b && (!category || b.category === category) && run.scores[bid] && run.scores[bid][pid] !== undefined;
    });
    if (!list.length) return 0;
    return Math.round(list.reduce((acc, bid) => acc + run.scores[bid][pid], 0) / list.length);
  }

  function renderBars() {
    const host = $('bench-panel-bars');
    if (!host) return;
    host.replaceChildren();
    const run = currentRun();
    if (!run) return;
    const prev = compareRun();
    const pids = visibleParticipants(run);

    // 5 summary ratings strip (like the ChatGPT concept: интеллект, программирование, агенты, скорость, экономичность)
    const strip = el('div', 'am-bench-summary-strip');
    const leaderFor = (fn) => {
      let best = null;
      let bestVal = -Infinity;
      for (const pid of pids) {
        const v = fn(pid);
        if (v > bestVal) { bestVal = v; best = pid; }
      }
      return { p: best ? participantMeta(best) : null, val: bestVal };
    };
    const addSum = (label, val, sub) => {
      const c = el('div', 'am-card am-bench-summary-card');
      c.append(el('span', 'am-bench-summary-label', label), el('span', 'am-bench-summary-val', val), el('span', 'am-bench-summary-sub', sub));
      strip.append(c);
    };
    const lInt = leaderFor((pid) => avgScore(run, pid, null));
    const lCode = leaderFor((pid) => avgScore(run, pid, 'coding'));
    const lKotel = leaderFor((pid) => avgScore(run, pid, 'kotel'));
    const lSpeed = leaderFor((pid) => (run.perf[pid] ? run.perf[pid].genTokS : 0));
    const bestLocal = pids.filter((id) => participantMeta(id).local).sort((a, b) => avgScore(run, b, null) - avgScore(run, a, null))[0];
    addSum('Общий интеллект', `${lInt.val}%`, lInt.p ? lInt.p.label : '—');
    addSum('Программирование', `${lCode.val}%`, lCode.p ? lCode.p.label : '—');
    addSum('Свои (Kotel)', `${lKotel.val}%`, lKotel.p ? lKotel.p.label : '—');
    addSum('Скорость', `${lSpeed.val} tok/s`, lSpeed.p ? lSpeed.p.label : '—');
    addSum('Экономичность', bestLocal ? `${avgScore(run, bestLocal, null)}% · 0 ₽` : '—', bestLocal ? participantMeta(bestLocal).label : 'Нет локальных');
    host.append(strip);

    // Color horizontal bar chart card
    const card = el('div', 'am-card am-bench-chart-card');
    const shownBenchmarks = run.benchmarks
      .map((bid) => BENCHMARKS.find((b) => b.id === bid))
      .filter((b) => b && (state.category === 'all' || b.category === state.category));

    if (!shownBenchmarks.length) {
      card.append(el('p', 'am-small am-muted', 'В этом прогоне не были включены бенчмарки из выбранной категории.'));
    } else {
      for (const b of shownBenchmarks) {
        const grp = el('div', 'am-bench-group');
        const head = el('div', 'am-bench-group-head');
        head.append(el('span', 'am-bench-group-name', b.name), el('span', 'am-bench-group-desc', b.desc));
        grp.append(head);

        const rows = el('div', 'am-bench-rows');
        for (const pid of pids) {
          const val = run.scores[b.id]?.[pid];
          if (val === undefined) continue;
          const p = participantMeta(pid);
          const row = el('div', 'am-bench-bar-row');
          row.append(el('span', 'am-bench-bar-label', p.label));

          const track = el('div', 'am-bench-bar-track');
          const fill = el('span', 'am-bench-bar-fill');
          fill.style.width = `${Math.max(2, Math.min(100, val))}%`;
          fill.style.background = p.color;
          track.append(fill);

          const valEl = el('span', 'am-bench-bar-val', `${val}%`);
          const prevVal = prev?.scores?.[b.id]?.[pid];
          if (prevVal !== undefined && prevVal !== val) {
            const d = val - prevVal;
            valEl.append(el('span', d > 0 ? 'am-bench-delta-up' : 'am-bench-delta-down', `${d > 0 ? '+' : ''}${d}%`));
          }

          row.append(track, valEl);
          rows.append(row);
        }
        grp.append(rows);
        card.append(grp);
      }
    }
    host.append(card);
  }

  function renderPerf() {
    const host = $('bench-panel-perf');
    if (!host) return;
    host.replaceChildren();
    const run = currentRun();
    if (!run) return;
    const prev = compareRun();
    const pids = visibleParticipants(run);

    const card = el('div', 'am-card am-bench-chart-card');
    for (const m of PERF_METRICS) {
      const grp = el('div', 'am-bench-group');
      const head = el('div', 'am-bench-group-head');
      head.append(el('span', 'am-bench-group-name', m.name), el('span', 'am-bench-group-desc', m.desc));
      grp.append(head);

      const vals = pids.map((pid) => run.perf[pid]?.[m.id] ?? 0);
      const maxVal = Math.max(1, ...vals);

      const rows = el('div', 'am-bench-rows');
      for (const pid of pids) {
        const v = run.perf[pid]?.[m.id];
        if (v === undefined) continue;
        const p = participantMeta(pid);
        const row = el('div', 'am-bench-bar-row');
        row.append(el('span', 'am-bench-bar-label', p.label));

        const track = el('div', 'am-bench-bar-track');
        const fill = el('span', 'am-bench-bar-fill');
        const widthPct = v === 0 ? 3 : Math.max(6, Math.round((v / maxVal) * 100));
        fill.style.width = `${widthPct}%`;
        fill.style.background = p.color;
        track.append(fill);

        let formatted = '';
        if (m.id === 'costPerTask') formatted = v === 0 ? '0 ₽' : `$${v.toFixed(2)}`;
        else if (m.id === 'tokensPerTaskK') formatted = `${v.toFixed(1).replace('.', ',')} ${m.unit}`;
        else formatted = `${new Intl.NumberFormat('ru-RU').format(v)} ${m.unit}`;

        const valEl = el('span', 'am-bench-bar-val', formatted);
        const prevV = prev?.perf?.[pid]?.[m.id];
        if (prevV !== undefined && prevV > 0 && v !== prevV) {
          const pctDiff = Math.round(((v - prevV) / prevV) * 100);
          if (pctDiff !== 0) {
            const good = m.higherBetter ? pctDiff > 0 : pctDiff < 0;
            valEl.append(el('span', good ? 'am-bench-delta-up' : 'am-bench-delta-down', `${pctDiff > 0 ? '+' : ''}${pctDiff}%`));
          }
        }
        row.append(track, valEl);
        rows.append(row);
      }
      grp.append(rows);
      card.append(grp);
    }
    host.append(card);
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
      title.append(el('span', '', `${r.date} · ${r.profileName}`), el('span', 'am-badge', r.kotelVersion), el('span', 'am-badge', `${r.benchmarks.length} бенч.`));
      const summary = r.participants.map((pid) => `${participantMeta(pid).label}: ${avgScore(r, pid, null)}%`).join(' · ');
      info.append(title, el('div', 'am-bench-run-meta', r.note || ''), el('div', 'am-bench-run-meta', summary));
      const actions = el('div', 'am-actions');
      const openBtn = el('button', '', 'Открыть');
      openBtn.type = 'button';
      openBtn.addEventListener('click', () => {
        state.selectedRunId = r.id;
        setMode('bars');
      });
      const rerunBtn = el('button', '', 'Повторить');
      rerunBtn.type = 'button';
      rerunBtn.addEventListener('click', () => simulateRun(r.profileName, r.participants, r.benchmarks, 'Повтор: ' + r.date));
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
      const card = el('article', 'am-card am-bench-run-row');
      const info = el('div', 'am-bench-run-info');
      const title = el('div', 'am-bench-run-title');
      title.append(el('span', '', p.name), el('span', 'am-badge', `${p.benchmarks.length} бенчмарков`), el('span', 'am-badge', `${p.participants.length} моделей`));
      const names = p.participants.map((id) => participantMeta(id).label).join(' · ');
      const bNames = p.benchmarks.map((id) => BENCHMARKS.find((b) => b.id === id)?.name || id).join(', ');
      info.append(title, el('div', 'am-bench-run-meta', names), el('div', 'am-bench-run-meta', bNames));
      const actions = el('div', 'am-actions');
      const runBtn = el('button', 'am-primary', 'Запустить снова');
      runBtn.type = 'button';
      runBtn.addEventListener('click', () => simulateRun(p.name, p.participants, p.benchmarks, 'Повтор профиля'));
      actions.append(runBtn);
      card.append(info, actions);
      list.append(card);
    }
    host.append(list);
  }

  function setMode(next) {
    state.mode = next;
    const order = ['bars', 'perf', 'history', 'profiles'];
    const idx = Math.max(0, order.indexOf(next));
    const tablist = document.querySelector('.am-bench-mode-tabs');
    if (tablist) tablist.style.setProperty('--am-selected-segment', String(idx));
    document.querySelectorAll('[data-bench-mode]').forEach((btn) => {
      const active = btn.dataset.benchMode === next;
      btn.setAttribute('aria-selected', String(active));
      btn.tabIndex = active ? 0 : -1;
    });
    $('bench-panel-bars').hidden = next !== 'bars';
    $('bench-panel-perf').hidden = next !== 'perf';
    $('bench-panel-history').hidden = next !== 'history';
    $('bench-panel-profiles').hidden = next !== 'profiles';
    $('bench-toolbar').hidden = next !== 'bars';
    $('bench-run-controls').hidden = next !== 'bars' && next !== 'perf';
    render();
  }

  function render() {
    renderCategoryPills();
    syncSelects();
    renderLegend();
    if (state.mode === 'bars') renderBars();
    else if (state.mode === 'perf') renderPerf();
    else if (state.mode === 'history') renderHistory();
    else renderProfiles();
  }

  function updateCreateSummary() {
    const mCount = document.querySelectorAll('#bench-create-participants input:checked').length;
    const bCount = document.querySelectorAll('#bench-create-suites input:checked').length;
    const mc = $('bench-create-models-count');
    const sum = $('bench-create-summary');
    const startBtn = $('bench-create-start');
    if (mc) mc.textContent = `Выбрано: ${mCount}`;
    if (sum) sum.textContent = `${mCount} моделей × ${bCount} бенчмарков`;
    if (startBtn) startBtn.disabled = mCount === 0 || bCount === 0;
  }

  function renderCreateModal() {
    const pBox = $('bench-create-participants');
    const sBox = $('bench-create-suites');
    if (!pBox || !sBox) return;
    pBox.replaceChildren();
    sBox.replaceChildren();

    const byComp = new Map();
    for (const p of PARTICIPANTS) {
      if (!byComp.has(p.computer)) byComp.set(p.computer, []);
      byComp.get(p.computer).push(p);
    }
    for (const [comp, items] of byComp) {
      pBox.append(el('div', 'am-bench-group-title', comp));
      for (const item of items) {
        const label = el('label', 'am-bench-check-row');
        const cb = document.createElement('input');
        cb.type = 'checkbox';
        cb.className = 'am-checkbox';
        cb.value = item.id;
        cb.checked = item.id !== 'mac-qwen3-4b';
        cb.addEventListener('change', updateCreateSummary);
        const dot = el('span', 'am-bench-legend-dot');
        dot.style.background = item.color;
        label.append(cb, dot, el('span', '', item.label));
        pBox.append(label);
      }
    }

    for (const cat of CATEGORIES.filter((c) => c.id !== 'all')) {
      sBox.append(el('div', 'am-bench-group-title', cat.label));
      for (const b of BENCHMARKS.filter((x) => x.category === cat.id)) {
        const label = el('label', 'am-bench-check-row');
        const cb = document.createElement('input');
        cb.type = 'checkbox';
        cb.className = 'am-checkbox';
        cb.value = b.id;
        cb.dataset.cat = b.category;
        cb.checked = b.category === 'coding' || b.category === 'kotel';
        cb.addEventListener('change', updateCreateSummary);
        label.append(cb, el('span', '', b.name));
        sBox.append(label);
      }
    }
    updateCreateSummary();
  }

  function simulateRun(profileName, participantIds, benchmarkIds, note) {
    if (state.running) return;
    state.running = true;
    setMode('bars');
    const banner = $('bench-live-banner');
    const title = $('bench-live-title');
    const prog = $('bench-live-progress');
    const fill = $('bench-live-fill');
    const detail = $('bench-live-detail');
    const total = participantIds.length * benchmarkIds.length;
    if (banner) banner.hidden = false;
    if (title) title.textContent = `Запущен бенчмарк: ${profileName}`;
    let step = 0;
    const tick = () => {
      step += Math.max(1, Math.ceil(total / 6));
      if (step > total) step = total;
      if (prog) prog.textContent = `${step} / ${total}`;
      if (fill) fill.style.width = `${Math.round((step / total) * 100)}%`;
      if (detail) detail.textContent = step < total
        ? 'Изолированный прогон на выбранных компьютерах + проверка скрытых автотестов…'
        : 'Готово! Результаты сохранены в benchmarks.sqlite';
      if (step < total) {
        setTimeout(tick, 300);
      } else {
        setTimeout(() => {
          state.running = false;
          if (banner) banner.hidden = true;
          const base = state.runs[0];
          const scores = {};
          for (const bid of benchmarkIds) {
            scores[bid] = {};
            for (const pid of participantIds) {
              const prevScore = base.scores[bid]?.[pid];
              scores[bid][pid] = prevScore !== undefined ? Math.min(99, prevScore + (participantMeta(pid).local ? 2 : 0)) : 74;
            }
          }
          const perf = {};
          for (const pid of participantIds) {
            perf[pid] = { ...(base.perf[pid] || { genTokS: 150, ttftMs: 300, promptTokS: 2000, maxCtxK: 65, avgSec: 25, tokensPerTaskK: 12, costPerTask: 0 }) };
          }
          const newId = 'run-' + Date.now();
          state.runs.unshift({
            id: newId,
            date: 'Только что',
            kotelVersion: 'v1.0.37',
            profileName,
            note: note || 'Новый замер',
            participants: [...participantIds],
            benchmarks: [...benchmarkIds],
            scores,
            perf,
          });
          state.compareRunId = state.selectedRunId;
          state.selectedRunId = newId;
          render();
        }, 420);
      }
    };
    tick();
  }

  function init() {
    const openBtn = $('bench-open');
    const dlg = $('bench-dialog');
    const createDlg = $('bench-create-dialog');
    if (!openBtn || !dlg) return;

    openBtn.addEventListener('click', () => {
      render();
      if (!dlg.open) dlg.showModal();
    });
    $('bench-close')?.addEventListener('click', () => dlg.close());

    document.querySelectorAll('[data-bench-mode]').forEach((btn) => {
      btn.addEventListener('click', () => setMode(btn.dataset.benchMode));
    });

    $('bench-run-select')?.addEventListener('change', (e) => {
      state.selectedRunId = e.target.value;
      if (state.compareRunId === state.selectedRunId) state.compareRunId = '';
      render();
    });
    $('bench-compare-select')?.addEventListener('change', (e) => {
      state.compareRunId = e.target.value;
      render();
    });
    $('bench-rerun-btn')?.addEventListener('click', () => {
      const r = currentRun();
      if (!r) return;
      simulateRun(r.profileName, r.participants, r.benchmarks, 'Повтор: ' + r.date);
    });

    $('bench-new-btn')?.addEventListener('click', () => {
      renderCreateModal();
      if (createDlg && !createDlg.open) createDlg.showModal();
    });
    $('bench-create-close')?.addEventListener('click', () => createDlg?.close());
    $('bench-create-cancel')?.addEventListener('click', () => createDlg?.close());

    document.querySelectorAll('[data-bench-preset]').forEach((btn) => {
      btn.addEventListener('click', () => {
        const preset = btn.dataset.benchPreset;
        document.querySelectorAll('#bench-create-suites input[type="checkbox"]').forEach((cb) => {
          if (preset === 'all') cb.checked = true;
          else if (preset === 'coding') cb.checked = cb.dataset.cat === 'coding';
          else if (preset === 'kotel') cb.checked = cb.dataset.cat === 'kotel';
        });
        updateCreateSummary();
      });
    });

    $('bench-create-start')?.addEventListener('click', () => {
      const note = $('bench-create-note')?.value.trim() || '';
      const models = Array.from(document.querySelectorAll('#bench-create-participants input:checked')).map((i) => i.value);
      const benches = Array.from(document.querySelectorAll('#bench-create-suites input:checked')).map((i) => i.value);
      if (!models.length || !benches.length) return;
      const profName = note || `${models.length} моделей · ${benches.length} бенчмарков`;
      if ($('bench-create-save-profile')?.checked) {
        state.profiles.unshift({ id: 'prof-' + Date.now(), name: profName, participants: models, benchmarks: benches, lastRun: 'Только что' });
      }
      createDlg?.close();
      simulateRun(profName, models, benches, note);
    });
  }

  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', init);
  else init();
})();
