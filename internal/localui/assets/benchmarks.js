(() => {
  'use strict';

  const $ = (id) => document.getElementById(id);
  const bridge = () => window.__kotelLocalAPI || null;

  function ruPlural(n, one, few, many) {
    const abs = Math.abs(n) % 100;
    const d = abs % 10;
    if (abs > 10 && abs < 20) return `${n} ${many}`;
    if (d === 1) return `${n} ${one}`;
    if (d >= 2 && d <= 4) return `${n} ${few}`;
    return `${n} ${many}`;
  }

  function el(tag, cls, text) {
    const node = document.createElement(tag);
    if (cls) node.className = cls;
    if (text !== undefined) node.textContent = text;
    return node;
  }

  const PALETTE = ['#4c8bf5', '#34b38a', '#d68c54', '#9b7be8', '#e06c75', '#56b6c2', '#e5c07b'];

  const PERF_METRICS = [
    { id: 'gen_tok_s', name: 'Скорость генерации', desc: 'Если агент не передал скорость, она оценена по времени выполнения', unit: 'tok/s', higherBetter: true },
    { id: 'ttft_ms', name: 'Время до первого токена (TTFT)', desc: 'Отзывчивость модели на старте шага', unit: 'мс', higherBetter: false },
    { id: 'prompt_tok_s', name: 'Скорость обработки контекста', desc: 'Число входных токенов в секунду', unit: 'tok/s', higherBetter: true },
    { id: 'max_ctx_k', name: 'Максимальный контекст', desc: 'Доступное окно контекста', unit: 'K', higherBetter: true },
    { id: 'avg_sec', name: 'Среднее время решения задачи', desc: 'От запуска до ответа, включая работу инструментов', unit: 'с', higherBetter: false },
    { id: 'tokens_per_task_k', name: 'Средний расход токенов', desc: 'Вход + выход на одну задачу', unit: 'K', higherBetter: false },
    { id: 'cost_per_task_usd', name: 'Средняя стоимость задачи', desc: 'Для облачных моделей стоимость может быть расчётной', unit: '$', higherBetter: false },
  ];

  const state = {
    mode: 'bars', // bars | perf | history | profiles
    category: 'all',
    categories: [],
    catalog: [],
    participants: [],
    profiles: [],
    runs: [],
    active: null,
    selectedRunId: '',
    compareRunId: '',
    hiddenParticipants: new Set(),
    pollTimer: null,
    loaded: false,
  };

  function formatDate(iso) {
    if (!iso) return '';
    const d = new Date(iso);
    if (Number.isNaN(d.getTime())) return iso;
    return d.toLocaleString('ru-RU', { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' });
  }

  function colorForIndex(idx) {
    return PALETTE[idx % PALETTE.length];
  }

  function displayLabel(label, model) {
    if (!model || !label?.endsWith(model) || !bridge()?.modelName) return label;
    return label.slice(0, -model.length) + bridge().modelName(model);
  }

  function currentRun() {
    if (!state.runs.length) return null;
    return state.runs.find((r) => r.id === state.selectedRunId) || state.runs[0];
  }

  function comparable(a, b) {
    return a && b && a.id !== b.id && a.status === 'completed' && b.status === 'completed'
      && (a.grader_version || 1) === (b.grader_version || 1)
      && a.benchmarks?.length > 0 && a.benchmarks.length === b.benchmarks?.length
      && a.benchmarks.every(id => b.benchmarks.includes(id));
  }

  function compareRun() {
    if (!state.compareRunId) return null;
    return state.runs.find((r) => r.id === state.compareRunId && comparable(currentRun(), r)) || null;
  }

  function participantColorMap(run) {
    const map = new Map();
    if (!run || !Array.isArray(run.participants)) return map;
    run.participants.forEach((p, idx) => map.set(p.id, colorForIndex(idx)));
    return map;
  }

  function visibleParticipants(run) {
    if (!run || !Array.isArray(run.participants)) return [];
    return run.participants.filter((p) => !state.hiddenParticipants.has(p.id));
  }

  function avgScore(run, pid, category) {
    if (!run || !run.scores) return null;
    let sum = 0;
    let cnt = 0;
    for (const bid of (run.benchmarks || [])) {
      const def = state.catalog.find((b) => b.id === bid);
      if (category && category !== 'all' && (!def || def.category !== category)) continue;
      const v = run.scores[bid]?.[pid];
      if (!Number.isFinite(v)) return null;
      sum += v;
      cnt++;
    }
    return cnt ? Math.round(sum / cnt) : null;
  }

  const statusLabels = { running: 'Выполняется', cancelled: 'Остановлен', interrupted: 'Прерван', partial: 'Неполные результаты', failed: 'Нет результатов' };

  function coverage(run, pid) {
    const ids = run.benchmarks || [];
    const scored = ids.filter(id => Number.isFinite(run.scores?.[id]?.[pid])).length;
    const errors = ids.filter(id => run.errors?.[id]?.[pid]).length;
    return 'оценено ' + scored + ' из ' + ids.length + (errors ? ', ошибок ' + errors : '');
  }

  function suiteDef(id) {
    return state.catalog.find((b) => b.id === id) || { id, name: id, desc: '', category: 'coding' };
  }

  function syncSelects() {
    const catSel = $('bench-cat-select');
    const runSel = $('bench-run-select');
    const cmpSel = $('bench-compare-select');
    if (catSel) {
      catSel.replaceChildren();
      for (const cat of state.categories) {
        const opt = el('option', '', cat.id === 'all' ? 'Все категории' : cat.label);
        opt.value = cat.id;
        if (cat.id === state.category) opt.selected = true;
        catSel.append(opt);
      }
    }
    if (!runSel || !cmpSel) return;
    runSel.replaceChildren();
    cmpSel.replaceChildren();
    const noneOpt = el('option', '', 'Без сравнения');
    noneOpt.value = '';
    cmpSel.append(noneOpt);
    if (!state.runs.length) {
      const emptyOpt = el('option', '', 'Нет замеров');
      emptyOpt.value = '';
      runSel.append(emptyOpt);
    } else {
      for (const r of state.runs) {
        const dt = formatDate(r.created_at);
        const ver = r.kotel_version ? ` (${r.kotel_version})` : '';
        const o1 = el('option', '', dt + ver + (r.grader_version >= 2 ? '' : ' (архив)'));
        o1.value = r.id;
        if (r.id === state.selectedRunId) o1.selected = true;
        runSel.append(o1);
        if (comparable(currentRun(), r)) {
          const o2 = el('option', '', `vs ${dt}`);
          o2.value = r.id;
          if (r.id === state.compareRunId) o2.selected = true;
          cmpSel.append(o2);
        }
      }
    }
    bridge()?.syncSelects?.();
  }

  function renderActiveBanner() {
    const banner = $('bench-live-banner');
    if (!banner) return;
    const act = state.active;
    banner.hidden = !act;
    if (!act) return;
    const title = $('bench-live-title');
    const prog = $('bench-live-progress');
    const fill = $('bench-live-fill');
    const detail = $('bench-live-detail');
    if (title) title.textContent = `Выполняется: ${act.profile_name || 'бенчмарк'}`;
    if (prog) prog.textContent = `${act.done_trials} / ${act.total_trials}`;
    const pct = act.total_trials > 0 ? Math.round((act.done_trials / act.total_trials) * 100) : 0;
    if (fill) fill.style.width = `${pct}%`;
    if (detail) {
      detail.textContent = act.current_label && act.current_suite
        ? `${act.current_label} — ${act.current_suite}`
        : 'Подготовка изолированной среды и запуск тестов…';
    }
  }

  function renderLegend() {
    const box = $('bench-legend');
    if (!box) return;
    box.replaceChildren();
    const run = currentRun();
    const show = (state.mode === 'bars' || state.mode === 'perf') && !!run && (run.participants || []).length > 0;
    box.hidden = !show;
    if (!show) return;
    const colors = participantColorMap(run);
    for (const p of run.participants) {
      const chip = el('button', 'am-bench-legend-chip');
      chip.type = 'button';
      const muted = state.hiddenParticipants.has(p.id);
      if (muted) chip.dataset.muted = 'true';
      chip.title = muted ? 'Показать модель на графиках' : 'Скрыть модель с графиков';
      const dot = el('span', 'am-bench-legend-dot');
      dot.style.background = colors.get(p.id) || PALETTE[0];
      chip.append(dot, el('span', '', p.label), el('span', 'am-muted', coverage(run, p.id)));
      chip.addEventListener('click', () => {
        if (state.hiddenParticipants.has(p.id)) state.hiddenParticipants.delete(p.id);
        else state.hiddenParticipants.add(p.id);
        render();
      });
      box.append(chip);
    }
  }

  function renderEmptyState(host, titleText, descText) {
    const card = el('div', 'am-card am-bench-chart-card am-bench-empty');
    card.append(el('div', 'am-bench-group-name', titleText), el('p', 'am-small am-muted', descText));
    host.append(card);
  }

  function renderBars() {
    const host = $('bench-panel-bars');
    if (!host) return;
    host.replaceChildren();
    const run = currentRun();
    if (!run) {
      renderEmptyState(host, 'Замеров пока нет', 'Нажмите «Запустить», чтобы провести первый бенчмарк и сравнить качество, скорость и стоимость моделей.');
      return;
    }
    const cmp = compareRun();
    const parts = visibleParticipants(run);
    const colors = participantColorMap(run);

    host.append(el('p', 'am-small am-muted', 'Встроенные задания Kotel. Проценты показывают результат проверки каждого задания.'));
    if (run.status !== 'completed') {
      const status = el('p', 'am-small am-bench-status', (statusLabels[run.status] || 'Нет данных') + '. Для рейтинга нужны оценки всех участников по всем заданиям.');
      bridge()?.inlineNotice?.(status, status.textContent, ({ running: 'working', failed: 'bad', cancelled: 'info' })[run.status] || 'warning');
      host.append(status);
    } else {
      renderSummary(host, run, parts);
    }

    const card = el('div', 'am-card am-bench-chart-card');
    // Groups show all participants, including unscored trials.
    const benchIds = (run.benchmarks || []).filter((bid) => {
      if (state.category === 'all') return true;
      return suiteDef(bid).category === state.category;
    });
    if (!benchIds.length) {
      card.append(el('p', 'am-small am-muted', 'В этом прогоне не были включены бенчмарки из выбранной категории.'));
    }
    for (const bid of benchIds) {
      const def = suiteDef(bid);
      const group = el('div', 'am-bench-group');
      const head = el('div', 'am-bench-group-head');
      head.append(el('span', 'am-bench-group-name', def.name), el('span', 'am-bench-group-desc', def.desc));
      group.append(head);

      const rows = el('div', 'am-bench-rows');
      for (const p of parts) {
        const val = run.scores?.[bid]?.[p.id];
        const row = el('div', 'am-bench-bar-row');
        const lbl = el('span', 'am-bench-bar-label', p.label);
        lbl.title = `${p.label} (${p.sub})`;
        if (!Number.isFinite(val)) {
          const error = run.errors?.[bid]?.[p.id];
          const missing = run.status === 'running' ? 'Ожидание результата' : 'Нет оценки';
          row.append(lbl, el('span', 'am-small am-bench-missing ' + (error ? 'am-status-bad' : 'am-muted'), error ? error : missing));
          rows.append(row);
          continue;
        }
        const track = el('div', 'am-bench-bar-track');
        const fill = el('span', 'am-bench-bar-fill');
        fill.style.width = `${Math.max(0, Math.min(100, val))}%`;
        fill.style.background = colors.get(p.id) || PALETTE[0];
        track.append(fill);

        const valCell = el('span', 'am-bench-bar-val', `${Math.round(val)}%`);
        if (cmp && cmp.scores?.[bid]?.[p.id] !== undefined) {
          const d = Math.round(val - cmp.scores[bid][p.id]);
          if (d !== 0) {
            valCell.append(el('span', d > 0 ? 'am-bench-delta-up' : 'am-bench-delta-down', d > 0 ? `+${d}` : `${d}`));
          }
        }
        row.append(lbl, track, valCell);
        rows.append(row);
      }
      if (!rows.childNodes.length) {
        rows.append(el('p', 'am-small am-muted', run.status === 'running' ? 'Замер выполняется…' : 'Нет завершённых результатов'));
      }
      group.append(rows);
      card.append(group);
    }
    host.append(card);
  }

  function renderSummary(host, run, parts) {
    const summaryStrip = el('div', 'am-bench-summary-strip');
    const addBest = (label, candidates, value, unit, empty = 'Нет данных') => {
      const values = candidates.map(value);
      const measured = values.length && values.every(Number.isFinite);
      const best = measured ? Math.max(...values) : null;
      const leaders = measured ? candidates.filter((_, i) => values[i] === best) : [];
      const sub = leaders.length > 1 ? tr('Одинаковый результат') : leaders[0]?.label || empty;
      const c = el('div', 'am-card am-bench-summary-card');
      const caption = el('span', 'am-bench-summary-sub', sub);
      if (leaders.length) caption.title = leaders.map(p => p.label).join(', ');
      c.append(el('span', 'am-bench-summary-label', label),
        el('span', 'am-bench-summary-val', measured ? String(best) + unit : '—'), caption);
      summaryStrip.append(c);
    };
    addBest('Средняя оценка', parts, p => avgScore(run, p.id, 'all'), '%');
    addBest('Программирование', parts, p => avgScore(run, p.id, 'coding'), '%');
    addBest('Harness Kotel', parts, p => avgScore(run, p.id, 'kotel'), '%');
    addBest('Скорость', parts, p => {
      const perf = run.perf?.[p.id];
      if (perf?.gen_samples !== undefined && perf.gen_samples !== run.benchmarks.length) return null;
      return perf?.gen_tok_s || null;
    }, ' tok/s');
    addBest('Локальная модель', parts.filter(p => p.local), p => avgScore(run, p.id, 'all'), '% ($0)', 'Нет локальных');
    host.append(summaryStrip);
  }

  function renderPerf() {
    const host = $('bench-panel-perf');
    if (!host) return;
    host.replaceChildren();
    const run = currentRun();
    if (!run) {
      renderEmptyState(host, 'Замеров пока нет', 'Нажмите «Запустить», чтобы увидеть скорость, TTFT, расход токенов и стоимость.');
      return;
    }
    const cmp = compareRun();
    const parts = visibleParticipants(run);
    const colors = participantColorMap(run);

    const card = el('div', 'am-card am-bench-chart-card');
    for (const metric of PERF_METRICS) {
      const group = el('div', 'am-bench-group');
      const head = el('div', 'am-bench-group-head');
      head.append(el('span', 'am-bench-group-name', metric.name), el('span', 'am-bench-group-desc', metric.desc));
      group.append(head);

      const vals = parts.map((p) => run.perf?.[p.id]?.[metric.id]).filter((v) => typeof v === 'number' && v > 0);
      const maxVal = vals.length ? Math.max(...vals) : 1;

      const rows = el('div', 'am-bench-rows');
      for (const p of parts) {
        const val = run.perf?.[p.id]?.[metric.id];
        const row = el('div', 'am-bench-bar-row');
        const lbl = el('span', 'am-bench-bar-label', p.label);
        lbl.title = `${p.label} (${p.sub})`;
        const track = el('div', 'am-bench-bar-track');
        const fill = el('span', 'am-bench-bar-fill');
        const hasVal = typeof val === 'number' && (val > 0 || (metric.id === 'cost_per_task_usd' && p.local));
        const pct = hasVal && maxVal > 0 ? Math.round((val / maxVal) * 100) : 0;
        fill.style.width = `${pct}%`;
        fill.style.background = colors.get(p.id) || PALETTE[0];
        track.append(fill);

        let text = '—';
        if (hasVal) {
          if (metric.id === 'cost_per_task_usd') text = val === 0 ? '$0' : `$${val.toFixed(3)}`;
          else text = `${val} ${metric.unit}`;
        }
        const valCell = el('span', 'am-bench-bar-val', text);
        if (hasVal && cmp && typeof cmp.perf?.[p.id]?.[metric.id] === 'number' && cmp.perf[p.id][metric.id] > 0) {
          const prev = cmp.perf[p.id][metric.id];
          const diffPct = Math.round(((val - prev) / prev) * 100);
          if (diffPct !== 0) {
            const good = metric.higherBetter ? diffPct > 0 : diffPct < 0;
            valCell.append(el('span', good ? 'am-bench-delta-up' : 'am-bench-delta-down', diffPct > 0 ? `+${diffPct}%` : `${diffPct}%`));
          }
        }
        row.append(lbl, track, valCell);
        rows.append(row);
      }
      group.append(rows);
      card.append(group);
    }
    host.append(card);
  }

  function renderHistory() {
    const host = $('bench-panel-history');
    if (!host) return;
    host.replaceChildren();
    if (!state.runs.length) {
      renderEmptyState(host, 'История пуста', 'Все завершённые прогоны бенчмарков будут храниться здесь по датам.');
      return;
    }
    const list = el('div', 'am-bench-list');
    for (const r of state.runs) {
      const card = el('article', 'am-card am-bench-run-row');
      const info = el('div', 'am-bench-run-info');
      const title = el('div', 'am-bench-run-title');
      title.append(
        el('span', '', r.profile_name || 'Замер'),
        el('span', 'am-bench-run-meta', formatDate(r.created_at)),
      );
      if (r.kotel_version) title.append(el('span', 'am-badge', r.kotel_version));
      title.append(el('span', 'am-badge', ruPlural((r.benchmarks || []).length, 'бенчмарк', 'бенчмарка', 'бенчмарков')));
      title.append(el('span', 'am-badge', r.grader_version >= 2 ? 'Правила ' + r.grader_version : 'Архивная оценка (правила 1)'));
      if (statusLabels[r.status]) title.append(el('span', 'am-badge', statusLabels[r.status]));

      info.append(title);
      if (r.note) info.append(el('div', 'am-bench-run-meta', r.note));
      for (const p of r.participants || []) {
        const row = el('div', 'am-bench-run-meta am-bench-controls');
        const score = avgScore(r, p.id, 'all');
        row.append(el('span', '', p.label), el('span', '', coverage(r, p.id)));
        if (score !== null) row.append(el('span', '', score + '%'));
        info.append(row);
      }

      const actions = el('div', 'am-actions');
      const openBtn = el('button', '', 'Открыть');
      openBtn.type = 'button';
      openBtn.addEventListener('click', () => {
        state.selectedRunId = r.id;
        state.hiddenParticipants.clear();
        setMode('bars');
      });
      const rerunBtn = el('button', '', 'Повторить');
      rerunBtn.type = 'button';
      rerunBtn.disabled = !!state.active;
      rerunBtn.addEventListener('click', () => {
        startRealRun({
          profile_id: r.profile_id || '',
          profile_name: r.profile_name,
          note: `Повтор от ${formatDate(r.created_at)}`,
          participant_ids: (r.participants || []).map((p) => p.id),
          benchmark_ids: r.benchmarks || [],
        });
      });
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
    if (!state.profiles.length) {
      renderEmptyState(host, 'Сохранённых профилей нет', 'При запуске нового бенчмарка отметьте «Сохранить как профиль для повторов» — и сможете запускать тот же набор в один клик.');
      return;
    }
    const list = el('div', 'am-bench-list');
    for (const p of state.profiles) {
      const card = el('article', 'am-card am-bench-run-row');
      const info = el('div', 'am-bench-run-info');
      const title = el('div', 'am-bench-run-title');
      title.append(
        el('span', '', p.name),
        el('span', 'am-badge', ruPlural((p.benchmarks || []).length, 'бенчмарк', 'бенчмарка', 'бенчмарков')),
        el('span', 'am-badge', ruPlural((p.participants || []).length, 'модель', 'модели', 'моделей')),
      );
      const names = (p.participants || [])
        .map((id) => state.participants.find((x) => x.id === id)?.label || id)
        .join(', ');
      const bNames = (p.benchmarks || []).map((id) => suiteDef(id).name).join(', ');
      info.append(title, el('div', 'am-bench-run-meta', names), el('div', 'am-bench-run-meta', bNames));
      const actions = el('div', 'am-actions');
      const runBtn = el('button', '', 'Повторить');
      runBtn.type = 'button';
      runBtn.disabled = !!state.active;
      runBtn.addEventListener('click', () => {
        startRealRun({
          profile_id: p.id,
          profile_name: p.name,
          note: 'Повтор профиля',
          participant_ids: p.participants || [],
          benchmark_ids: p.benchmarks || [],
        });
      });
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
    $('bench-toolbar').hidden = (next !== 'bars' && next !== 'perf') || !currentRun();
    const rerunBtn = $('bench-rerun-btn');
    if (rerunBtn) rerunBtn.hidden = (next !== 'bars' && next !== 'perf') || !currentRun();
    const catWrap = $('bench-cat-wrap');
    if (catWrap) catWrap.hidden = next !== 'bars';
    render();
  }

  function render() {
    if (!compareRun()) state.compareRunId = '';
    syncSelects();
    renderActiveBanner();
    renderLegend();
    const hasRun = !!currentRun();
    const toolbar = $('bench-toolbar');
    if (toolbar) toolbar.hidden = (state.mode !== 'bars' && state.mode !== 'perf') || !hasRun;
    const rerunBtn = $('bench-rerun-btn');
    if (rerunBtn) {
      rerunBtn.hidden = (state.mode !== 'bars' && state.mode !== 'perf') || !hasRun;
      rerunBtn.disabled = !!state.active;
    }
    const newBtn = $('bench-new-btn');
    if (newBtn) {
      newBtn.hidden = false;
      newBtn.disabled = !!state.active;
    }

    if (state.mode === 'bars') renderBars();
    else if (state.mode === 'perf') renderPerf();
    else if (state.mode === 'history') renderHistory();
    else renderProfiles();
  }

  function updateCreateSummary() {
    const mCount = document.querySelectorAll('#bench-create-participants input:checked').length;
    const bCount = document.querySelectorAll('#bench-create-suites input:checked').length;
    const sum = $('bench-create-summary');
    if (sum) sum.textContent = `${ruPlural(mCount, 'модель', 'модели', 'моделей')} × ${ruPlural(bCount, 'бенчмарк', 'бенчмарка', 'бенчмарков')}`;
    const btn = $('bench-create-start');
    if (btn) btn.disabled = mCount === 0 || bCount === 0;
  }

  function renderCreateModal() {
    const pHost = $('bench-create-participants');
    if (pHost) {
      pHost.replaceChildren();
      if (!state.participants.length) {
        pHost.append(el('p', 'am-small am-muted', 'Нет настроенных агентов или локальных моделей. Добавьте модель в Настройках → Агенты.'));
      } else {
        const byComp = new Map();
        for (const p of state.participants) {
          if (!byComp.has(p.computer)) byComp.set(p.computer, []);
          byComp.get(p.computer).push(p);
        }
        let defaultChecked = 0;
        for (const [comp, items] of byComp) {
          pHost.append(el('div', 'am-bench-group-title', comp));
          for (const p of items) {
            const lbl = el('label', 'am-bench-check-row');
            const cb = document.createElement('input');
            cb.type = 'checkbox';
            cb.className = 'am-checkbox';
            cb.value = p.id;
            cb.disabled = !p.available;
            if (p.available && !p.harness && defaultChecked < 2) {
              cb.checked = true;
              defaultChecked++;
            }
            cb.addEventListener('change', updateCreateSummary);
            lbl.append(cb, el('span', '', p.label), el('span', 'am-bench-check-sub', p.available ? (p.sub || '') : [p.sub, p.unavailable_reason || 'недоступен'].filter(Boolean).join(', ')));
            pHost.append(lbl);
          }
        }
      }
    }

    const sHost = $('bench-create-suites');
    if (sHost) {
      sHost.replaceChildren();
      for (const cat of state.categories.filter((c) => c.id !== 'all')) {
        const items = state.catalog.filter((b) => b.category === cat.id);
        if (!items.length) continue;
        sHost.append(el('div', 'am-bench-group-title', cat.label));
        for (const b of items) {
          const lbl = el('label', 'am-bench-check-row');
          const cb = document.createElement('input');
          cb.type = 'checkbox';
          cb.className = 'am-checkbox';
          cb.value = b.id;
          cb.dataset.cat = b.category;
          cb.checked = b.category === 'kotel';
          cb.addEventListener('change', updateCreateSummary);
          lbl.append(cb, el('span', '', b.name));
          sHost.append(lbl);
        }
      }
      if (!sHost.childElementCount) {
        sHost.append(el('p', 'am-small am-muted', 'Список бенчмарков не загружен.'));
      }
    }
    const noteInput = $('bench-create-note');
    if (noteInput) noteInput.value = '';
    updateCreateSummary();
  }

  function applyServerState(data) {
    if (!data) return;
    state.categories = Array.isArray(data.categories) ? data.categories : [];
    state.catalog = Array.isArray(data.catalog) ? data.catalog : [];
    state.participants = Array.isArray(data.participants) ? data.participants : [];
    state.profiles = Array.isArray(data.profiles) ? data.profiles : [];
    state.runs = Array.isArray(data.runs) ? data.runs : [];
    // Older snapshots embedded the harness separator in the display label.
    for (const run of [state, ...state.runs]) {
      for (const p of run.participants || []) {
        if (!p.local) p.label = displayLabel(p.label, p.model);
        if (p.harness) {
          p.label = p.label?.replace(/ \u00b7 /g, ' ');
          p.sub = p.sub?.replace(/ \u00b7 /g, ' ');
        }
      }
    }
    trackRun(data.active || null);
    state.loaded = true;

    if (!state.selectedRunId || !state.runs.some((r) => r.id === state.selectedRunId)) {
      state.selectedRunId = state.runs[0]?.id || '';
    }
    if ($('bench-dialog').open) render();
  }

  function openBenchmark(id) {
    const dlg = $('bench-dialog');
    if (!dlg.open) dlg.showModal();
    if (id) {
      state.selectedRunId = id;
      state.hiddenParticipants.clear();
      setMode('bars');
    } else render();
    showProgress();
    refreshState();
  }

  function showProgress(unavailable = false) {
    const a = state.active;
    const hidden = !a || $('bench-dialog').open;
    bridge()?.progressNotice?.(hidden ? null : {
      key: 'benchmark-progress-' + a.run_id,
      kind: 'working',
      title: tr('Идёт бенчмарк'),
      count: a.done_trials + ' / ' + a.total_trials,
      text: unavailable ? tr('Не удалось обновить прогресс')
        : [a.current_label || a.profile_name, a.current_suite].filter(Boolean).join('\n'),
      action: { label: tr('Открыть'), run: () => openBenchmark(a.run_id) },
    });
  }

  function showResult(id) {
    const run = state.runs.find(r => r.id === id);
    const [kind, title] = ({
      completed: ['good', tr('Бенчмарк завершён')],
      partial: ['warning', tr('Бенчмарк завершён частично')],
      cancelled: ['info', tr('Бенчмарк остановлен')],
      failed: ['bad', tr('Бенчмарк без результатов')],
      interrupted: ['warning', tr('Бенчмарк прерван')],
    })[run?.status] || ['warning', tr('Результат не подтверждён')];
    bridge()?.addNotice?.('benchmark-end-' + id, kind, title, run?.profile_name || '',
      run ? { label: tr('Открыть'), temporary: true, run: () => openBenchmark(id) } : null);
  }

  function trackRun(active) {
    const previous = state.active?.run_id;
    state.active = active;
    if (active) active.current_label = displayLabel(active.current_label, active.current_model);
    showProgress();
    if (previous && previous !== active?.run_id) showResult(previous);
    if (!active) {
      clearInterval(state.pollTimer);
      state.pollTimer = null;
    } else if (!state.pollTimer) {
      state.pollTimer = setInterval(() => {
        if (!refreshing) refreshState(true);
      }, 1500);
    }
  }

  let refreshSequence = 0, refreshing = false, starting = false;
  async function refreshState(progressOnly = false) {
    const b = bridge();
    if (!b?.api) return;
    const seq = ++refreshSequence;
    refreshing = true;
    try {
      if (progressOnly) {
        const snapshot = await b.api('/api/benchmarks?progress=1');
        if (seq !== refreshSequence || !snapshot?.result) return;
        const active = snapshot.result.active || null;
        // Refresh scores only when a visible window has a new trial to show.
        // Reload the final result even if the dialog was closed mid-run.
        const open = $('bench-dialog').open;
        if (!state.active || (active?.run_id === state.active.run_id &&
            (!open || active.done_trials === state.active.done_trials))) {
          trackRun(active);
          if (open) renderActiveBanner();
          return;
        }
      }
      const res = await b.api('/api/benchmarks');
      if (seq === refreshSequence && res?.result) applyServerState(res.result);
    } catch (err) {
      if (seq !== refreshSequence) return;
      if ($('bench-dialog').open) b.showError?.(err);
      else if (state.active) showProgress(true);
    } finally {
      if (seq === refreshSequence) refreshing = false;
    }
  }

  async function startRealRun(payload) {
    const b = bridge();
    if (!b?.postAPI || starting || state.active) return;
    starting = true;
    try {
      const res = await b.postAPI('/api/benchmarks/start', payload, 15000);
      const run = res?.result?.run;
      if (run) {
        state.selectedRunId = run.id;
        state.hiddenParticipants.clear();
        trackRun(res.result.active || {
          run_id: run.id, profile_name: run.profile_name, done_trials: 0,
          total_trials: payload.participant_ids.length * payload.benchmark_ids.length,
        });
        if ($('bench-dialog').open) setMode('bars');
      }
      await refreshState();
    } catch (err) {
      b.showError?.(err);
      // A lost reply can still mean the run started. Observe, never resubmit.
      await refreshState(true);
    } finally {
      starting = false;
    }
  }

  async function cancelRealRun() {
    const b = bridge();
    if (!b || !b.postAPI) return;
    try {
      await b.postAPI('/api/benchmarks/cancel', {}, 10000);
      b.showNotice?.('Остановка бенчмарка…');
      await refreshState();
    } catch (err) {
      b.showError?.(err);
    }
  }

  async function openCreateDialog() {
    const createDlg = $('bench-create-dialog');
    if (!state.loaded) await refreshState();
    renderCreateModal();
    if (createDlg && !createDlg.open) createDlg.showModal();
    bridge()?.placeNoticesLayer?.();
  }

  function init() {
    const openBtn = $('bench-open');
    const dlg = $('bench-dialog');
    const createDlg = $('bench-create-dialog');
    if (!openBtn || !dlg || location.pathname === '/task-pane') return;

    openBtn.addEventListener('click', () => openBenchmark());
    $('bench-close')?.addEventListener('click', () => dlg.close());
    dlg.addEventListener('close', () => showProgress());
    createDlg?.addEventListener('close', () => bridge()?.placeNoticesLayer?.());
    refreshState(true);

    document.querySelectorAll('[data-bench-mode]').forEach((btn) => {
      btn.addEventListener('click', () => setMode(btn.dataset.benchMode));
    });

    $('bench-cat-select')?.addEventListener('change', (e) => {
      state.category = e.target.value;
      render();
    });
    $('bench-run-select')?.addEventListener('change', (e) => {
      state.selectedRunId = e.target.value;
      state.hiddenParticipants.clear();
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
      startRealRun({
        profile_id: r.profile_id || '',
        profile_name: r.profile_name,
        note: `Повтор от ${formatDate(r.created_at)}`,
        participant_ids: (r.participants || []).map((p) => p.id),
        benchmark_ids: r.benchmarks || [],
      });
    });
    $('bench-cancel-btn')?.addEventListener('click', cancelRealRun);

    $('bench-new-btn')?.addEventListener('click', openCreateDialog);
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
      const profName = note || `${ruPlural(models.length, 'модель', 'модели', 'моделей')}, ${ruPlural(benches.length, 'бенчмарк', 'бенчмарка', 'бенчмарков')}`;
      const saveProfile = !!$('bench-create-save-profile')?.checked;
      createDlg?.close();
      startRealRun({
        profile_name: profName,
        note,
        save_profile: saveProfile,
        participant_ids: models,
        benchmark_ids: benches,
      });
    });
  }

  if (window.kotelWindowReady) window.kotelWindowReady.then(init);
  else if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', init);
  else init();
})();
