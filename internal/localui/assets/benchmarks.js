(() => {
  'use strict';

  const $ = (id) => document.getElementById(id);
  const bridge = () => window.__kotelLocalAPI || null;
  const messages = window.benchmarkMessages;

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

  // Keep series colours stable when a participant is hidden or the theme changes.
  const PALETTE = [
    'var(--am-data-blue)', 'var(--am-data-teal)', 'var(--am-data-amber)',
    'light-dark(#7243ad,#bd9bff)', 'light-dark(#aa3350,#ff91a0)',
    'light-dark(#116d84,#62c4d8)', 'light-dark(#775c08,#e5c07b)',
  ];

  const PERF_METRICS = [
    { id: 'gen_tok_s', name: 'Скорость генерации', desc: 'Если агент не передал скорость, она оценена по времени выполнения', unit: 'ток/с' },
    { id: 'ttft_ms', name: 'Время до первого токена (TTFT)', desc: 'Отзывчивость модели на старте шага', unit: 'мс' },
    { id: 'prompt_tok_s', name: 'Скорость обработки контекста', desc: 'Число входных токенов в секунду', unit: 'ток/с' },
    { id: 'max_ctx_k', name: 'Максимальный контекст', desc: 'Доступное окно контекста', unit: 'K' },
    { id: 'avg_sec', name: 'Среднее время решения задачи', desc: 'От запуска до ответа, включая работу инструментов', unit: 'с' },
    { id: 'tokens_per_task_k', name: 'Средний расход токенов', desc: 'Вход + выход на одну задачу', unit: 'K' },
    { id: 'cost_per_task_usd', name: 'Средняя стоимость задачи', desc: 'Для облачных моделей стоимость может быть расчётной', unit: '$' },
  ];

  const state = {
    mode: 'bars', // bars | perf | history | profiles
    category: 'all',
    categories: [],
    catalog: [],
    participants: [],
    profiles: [],
    localRuns: [],
    sources: [],
    computers: [],
    source: '',
    localSelection: '',
    remoteRuns: [],
    next: '',
    loading: false,
    failed: false,
    get runs() { return this.source ? this.remoteRuns : this.localRuns; },
    active: null,
    stopping: '',
    selectedRunId: '',
    compareRunId: '',
    hiddenParticipants: new Set(),
    pollTimer: null,
    clockTimer: null,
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
    // Old progress events carry the generated engine suffix only.
    label = label?.replace(/ \(qwen4_fast(, \d+ шаг\.)?\)$/, ' (NInfer$1)');
    if (!model || !label?.endsWith(model) || !bridge()?.modelName) return label;
    return label.slice(0, -model.length) + bridge().modelName(model).replace(/\bXhigh(?= Fast$|$)/, 'Extra High');
  }

  function currentRun() {
    if (!state.runs.length) return null;
    return state.runs.find((r) => r.id === state.selectedRunId) || state.runs[0];
  }

  const hasDatasets = () => state.catalog.some(b => b.count);
  const compatible = r => !hasDatasets() || r?.benchmarks?.every(id => suiteDef(id).count);
  const english = () => window.amLocale === 'en-US';
  const tasksLabel = n => english() ? n + (n === 1 ? ' task' : ' tasks') : ruPlural(n, 'задание', 'задания', 'заданий');
  const totalTasks = r => (r.benchmarks || []).reduce((n, id) => n + (r.counts?.[id] || 1), 0);
  const repeatSettings = r => hasDatasets() ? {task_limit:r.task_limit || 20, repeats:r.repeats || 1, judge_id:r.judge_id, max_steps:r.max_steps, versions:r.versions} : {};
  const attempts = r => totalTasks(r) * (r.repeats || 1);

  function duration(ms, live = false) {
    if (!Number.isFinite(ms) || (!live && ms <= 0)) return '';
    if (!live && ms < 1000) return ms + (english() ? ' ms' : ' мс');
    const seconds = Math.max(0, Math.floor(ms / 1000));
    const hours = Math.floor(seconds / 3600);
    const minutes = Math.floor(seconds / 60) % 60;
    const rest = !live && ms < 60000 ? (ms / 1000).toLocaleString(window.amLocale, { maximumFractionDigits: 3 }) : seconds % 60;
    return [
      hours && hours + (english() ? ' h' : ' ч'),
      (hours || minutes) && minutes + (english() ? ' min' : ' мин'),
      rest + ' ' + tr('с'),
    ].filter(Boolean).join(' ');
  }

  function clock(startedAt) {
    const timer = el('span', 'am-bench-clock');
    timer.dataset.start = Date.parse(startedAt);
    return timer;
  }

  function tickClocks() {
    if (!$('bench-dialog').open || state.source) return;
    const now = Date.now();
    for (const timer of $('bench-dialog').querySelectorAll('.am-bench-clock')) {
      const value = duration(now - Number(timer.dataset.start), true);
      if (timer.textContent !== value) timer.textContent = value;
    }
  }

  function timingLine(run, bid) {
    const timing = run.suite_timings?.[bid];
    const all = !bid;
    const done = all ? Object.values(run.suite_timings || {}).reduce((n, t) => n + t.trials, 0) : timing?.trials;
    const total = (all ? attempts(run) : (run.counts?.[bid] || 1) * (run.repeats || 1)) * (run.participants?.length || 0);
    const ms = all ? run.elapsed_ms : timing?.elapsed_ms;
    const live = all && run.status === 'running' && state.active?.run_id === run.id && !state.source;
    if (!done && !ms && !live) return null;
    const line = el('div', 'am-small am-muted am-bench-timing');
    const label = all ? (english() ? 'Entire run' : 'Весь прогон') : (english() ? 'Attempts' : 'Попытки');
    line.append(label + ' — ' + (live ? state.active.done_trials : done) + ' / ' + total);
    if (live && state.active.started_at) line.append(english() ? ' in ' : ' за ', clock(state.active.started_at));
    else if (ms > 0) {
      const prefix = timing?.estimated ? (english() ? ' in about ' : ' примерно за ') : (english() ? ' in ' : ' за ');
      line.append(prefix + duration(ms));
    }
    if (!all) line.title = english() ? 'Recorded attempts including errors. Parallel time is counted once.' : 'Записанные попытки с учётом ошибок. Время параллельной работы учтено один раз.';
    return line;
  }

  function comparable(a, b) {
    return a && b && a.id !== b.id && a.status === 'completed' && b.status === 'completed'
      && (a.grader_version || 1) === (b.grader_version || 1)
      && a.benchmarks?.length > 0 && a.benchmarks.length === b.benchmarks?.length
      && (a.repeats || 1) === (b.repeats || 1)
      && (a.judge_id || '') === (b.judge_id || '') && (a.max_steps || 0) === (b.max_steps || 0)
      && a.benchmarks.every(id => a.versions?.[id] === b.versions?.[id])
      && a.benchmarks.every(id => b.benchmarks.includes(id) && a.counts?.[id] === b.counts?.[id]);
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
      // Give each benchmark equal weight, even for a full run.
      sum += v;
      cnt++;
    }
    return cnt ? (run.grader_version >= 4 ? sum / cnt : Math.round(sum / cnt)) : null;
  }

  const statusLabels = { running: 'Выполняется', cancelled: 'Остановлен', interrupted: 'Прерван', partial: 'Неполные результаты', failed: 'Нет результатов' };

  function coverage(run, pid) {
    if (run.status === 'unverified') return '';
    const ids = run.benchmarks || [];
    if (run.grader_version >= 4) {
      const result = ids.map(id => run.outcomes?.[id]?.[pid]);
      const sum = key => result.reduce((n, item) => n + (item?.[key] || 0), 0);
      const total = attempts(run);
      const complete = total === sum('scored');
      const n = sum(complete ? 'solved' : 'scored');
      const errors = sum('errors');
      const mean = complete && run.status === 'completed' ? avgScore(run, pid, 'all') : null;
      if (Number.isFinite(mean)) return 'pass@1 ' + scoreLabel(mean);
      if (english()) return (complete ? 'solved ' : 'scored ') + n + ' of ' + total + (errors ? ', errors ' + errors : '');
      return (complete ? 'решено ' : 'оценено ') + n + ' из ' + total + (errors ? ', ошибок ' + errors : '');
    }
    const scored = ids.filter(id => Number.isFinite(run.scores?.[id]?.[pid])).length;
    if (run.grader_version >= 3 && run.status === 'completed' && scored === ids.length) {
      // Partial credit affects the mean score, but only a full solution passes.
      const passed = ids.filter(id => run.scores[id][pid] === 100).length;
      return tr('пройдено {n} из {total}').replace('{n}', passed).replace('{total}', ids.length);
    }
    const errors = ids.filter(id => run.errors?.[id]?.[pid]).length;
    return 'оценено ' + scored + ' из ' + ids.length + (errors ? ', ошибок ' + errors : '');
  }

  function suiteDef(id) {
    const privateName = {'gpqa-diamond':'GPQA Diamond','hle-mc':'HLE (Text MC)','hle-text':'HLE (Text)','hle-choice':'HLE (MC)','hle-full':'HLE'}[id?.split('~')[0]];
    return state.catalog.find((b) => b.id === id) || { id, name: privateName || id, desc: '', category: privateName ? 'knowledge' : 'coding' };
  }

  function syncSelects() {
    const source = $('bench-source');
    const options = [{peer: '', name: bridge().computerName('local')}, ...state.sources];
    if (source.options.length !== options.length || options.some((p, i) =>
      source.options[i].value !== p.peer || source.options[i].text !== p.name)) {
      source.replaceChildren(...options.map(p => new Option(p.name, p.peer)));
    }
    source.value = state.source;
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
    const act = !state.source && state.active;
    banner.hidden = !act;
    if (!act) return;
    const title = $('bench-live-title');
    const prog = $('bench-live-progress');
    const fill = $('bench-live-fill');
    const detail = $('bench-live-detail');
    const stopping = state.stopping === act.run_id;
    $('bench-cancel-btn').disabled = stopping;
    const heading = stopping ? tr('Остановка бенчмарка…') : (english() ? 'Running: ' : 'Выполняется: ') + (act.profile_name || tr('Бенчмарк'));
    bridge().inlineNotice(title, heading, 'working');
    prog.replaceChildren(`${act.done_trials} / ${act.total_trials}`);
    if (act.started_at) prog.append(english() ? ' in ' : ' за ', clock(act.started_at));
    const pct = act.total_trials > 0 ? Math.round((act.done_trials / act.total_trials) * 100) : 0;
    if (fill) fill.style.width = `${pct}%`;
    detail.replaceChildren();
    if (act.current_trials?.length) {
      // Keep each computer on the same line when it starts the next task.
      const current = [...act.current_trials].sort((a, b) => (a.computer || '').localeCompare(b.computer || ''));
      for (const item of current) {
        const label = [item.computer, displayLabel(item.label, item.model)].filter(Boolean).join(', ');
        const line = el('span', '', label + ' — ' + item.suite);
        if (item.started_at) line.append(', ', clock(item.started_at));
        detail.append(line);
      }
    } else {
      detail.textContent = act.current_label && act.current_suite
        ? `${act.current_label} — ${act.current_suite}`
        : tr('Подготовка изолированной среды и запуск тестов…');
    }
    tickClocks();
  }

  function renderLegend() {
    const box = $('bench-legend');
    if (!box) return;
    const run = currentRun();
    const scrollTop = box.dataset.run === run?.id ? box.scrollTop : 0;
    box.replaceChildren();
    const show = (state.mode === 'bars' || state.mode === 'perf') && !!run && (run.participants || []).length > 0;
    box.hidden = !show;
    if (!show) return;
    const colors = participantColorMap(run);
    for (const p of run.participants) {
      const chip = el('button', 'am-bench-legend-chip');
      chip.type = 'button';
      const muted = state.hiddenParticipants.has(p.id);
      if (muted) chip.dataset.muted = 'true';
      chip.setAttribute('aria-pressed', String(!muted));
      chip.setAttribute('aria-description', tr(muted ? 'Показать модель на графиках' : 'Скрыть модель с графиков'));
      const dot = el('span', 'am-bench-legend-dot');
      dot.style.background = colors.get(p.id) || PALETTE[0];
      const label = participantLabel(p);
      const model = el('span', 'am-bench-model-name', label.name);
      chip.title = label.full;
      chip.append(dot, model, el('span', 'am-muted', coverage(run, p.id)));
      chip.addEventListener('click', () => {
        if (state.hiddenParticipants.has(p.id)) state.hiddenParticipants.delete(p.id);
        else state.hiddenParticipants.add(p.id);
        render();
      });
      box.append(chip);
    }
    box.dataset.run = run.id;
    box.scrollTop = scrollTop;
  }

  function renderEmptyState(host, titleText, descText) {
    const card = el('div', 'am-card am-bench-chart-card am-bench-empty');
    card.append(el('div', 'am-bench-group-name', titleText), el('p', 'am-small am-muted', descText));
    host.append(card);
  }

  let scorePercent, signedChange;
  function scoreLabel(value) {
    if (value >= 99.95 && value < 100) return '<' + scorePercent.format(1);
    if (value > 0 && value < 0.05) return '<' + scorePercent.format(0.001);
    return scorePercent.format(value / 100);
  }

  function appendChange(row, delta, unit) {
    if (Number.isFinite(delta) && Math.abs(delta) >= 0.05) {
      row.append(el('span', 'am-bench-delta', signedChange.format(delta) + unit));
    }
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

    const missing = run.participants?.some(p => run.benchmarks?.some(id => !Number.isFinite(run.scores?.[id]?.[p.id])));
    if (run.status !== 'running' && missing) {
      const status = el('p', 'am-small am-bench-status');
      bridge().inlineNotice(status, tr('Для рейтинга нужны оценки всех участников по всем заданиям.'), 'warning');
      host.append(status);
    } else if (run.status === 'completed') {
      renderSummary(host, run, parts, colors);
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
      const name = el('span', 'am-bench-group-name', def.name);
      if (def.desc) name.append(' ', el('span', 'am-muted', '(' + tr(def.desc) + ')'));
      head.append(name);
      if (run.counts?.[bid]) head.append(el('span', 'am-bench-task-count', tasksLabel(run.counts[bid])));
      group.append(head);

      const rows = el('div', 'am-bench-rows');
      for (const p of parts) {
        const val = run.scores?.[bid]?.[p.id];
        const row = el('div', 'am-bench-bar-row');
        const lbl = modelHeading(participantLabel(p));
        const outcome = run.outcomes?.[bid]?.[p.id];
        if (outcome?.elapsed_ms) row.title = duration(outcome.elapsed_ms);
        if (!Number.isFinite(val)) {
          const error = run.errors?.[bid]?.[p.id];
          const missing = run.status === 'running' ? 'Ожидание результата' : 'Нет оценки';
          const reason = error ? messages.cause(error, p) || tr('Не удалось выполнить задание') : '';
          // A missing final score can coexist with completed, graded attempts.
          const progress = [];
          if (outcome?.scored) progress.push((english() ? 'Solved ' : 'Решено ') + outcome.solved + '/' + outcome.scored);
          if (outcome?.errors) progress.push((english() ? 'Errors ' : 'Ошибок ') + outcome.errors);
          if (reason) progress.push(reason);
          const text = progress.join(', ') || tr(missing);
          row.append(lbl, el('span', 'am-bench-missing ' + (error || outcome?.errors ? 'am-status-bad' : 'am-muted'), text));
          rows.append(row);
          continue;
        }
        const track = el('div', 'am-bench-bar-track');
        const fill = el('span', 'am-bench-bar-fill');
        fill.style.width = `${Math.max(0, Math.min(100, val))}%`;
        fill.style.background = colors.get(p.id) || PALETTE[0];
        track.append(fill);

        const valCell = el('span', 'am-bench-bar-val', scoreLabel(val));
        if (outcome) {
          row.title = (row.title ? row.title + ', ' : '') + (english() ? 'Solved ' : 'Решено ') + outcome.solved + '/' + outcome.scored
            + (run.repeats > 1 && outcome.any_pass != null ? ', pass@' + run.repeats + ' ' + scoreLabel(100 * outcome.any_pass / run.counts[bid]) : '')
            + (Number.isFinite(outcome.mean_points) ? (english() ? ', mean points ' : ', средний балл ') + scoreLabel(outcome.mean_points) : '')
            + (outcome.timeouts ? (english() ? ', timed out ' : ', не успели ') + outcome.timeouts : '');
        }
        valCell.style.color = colors.get(p.id);
        row.append(lbl);
        const prev = cmp?.scores?.[bid]?.[p.id];
        if (Number.isFinite(prev)) appendChange(row, val - prev, ' ' + tr('п. п.'));
        const limit = run.timeouts?.[bid]?.[p.id];
        if ((!outcome || outcome.timeouts === outcome.scored) && val === 0 && Number.isInteger(limit) && limit > 0) {
          row.append(el('span', 'am-bench-timeout am-muted', messages.timeoutLabel(limit, true)), valCell);
        } else {
          row.append(track, valCell);
        }
        rows.append(row);
      }
      if (!rows.childNodes.length) {
        rows.append(el('p', 'am-small am-muted', run.status === 'running' ? 'Замер выполняется…' : 'Нет завершённых результатов'));
      }
      group.append(rows);
      const timing = timingLine(run, bid);
      if (timing) group.append(timing);
      card.append(group);
    }
    const total = timingLine(run);
    if (total) card.append(total);
    host.append(card);
    tickClocks();
  }

  function renderSummary(host, run, parts, colors) {
    const summaryStrip = el('div', 'am-bench-summary-strip');
    const addBest = (label, candidates, value, kind = 'score') => {
      const values = candidates.map(value);
      const measured = values.length && values.every(Number.isFinite);
      const best = measured ? Math.max(...values) : null;
      const leaders = measured ? candidates.filter((_, i) => values[i] === best) : [];
      const empty = kind === 'local' ? 'Нет локальных' : 'Нет данных';
      const sub = leaders.length > 1 ? tr('Одинаковый результат') : leaders.length === 1
        ? participantLabel(leaders[0]).name : empty;
      const c = el('div', 'am-card am-bench-summary-card');
      const caption = el('span', 'am-bench-summary-sub', sub);
      if (leaders.length) caption.title = leaders.map(p => participantLabel(p).full).join(', ');
      const number = el('span', 'am-bench-summary-val', '—');
      if (measured && kind === 'speed') number.textContent = best.toLocaleString(window.amLocale) + ' ' + tr('ток/с');
      else if (measured) number.textContent = scoreLabel(best) + (kind === 'local' ? ' ($0)' : '');
      if (leaders.length === 1) number.style.color = colors.get(leaders[0].id);
      c.append(el('span', 'am-bench-summary-label', label), number, caption);
      summaryStrip.append(c);
    };
    if (run.grader_version >= 4) {
      summaryStrip.classList.add('am-bench-dataset-summary');
      addBest(tr('Среднее по наборам') + ' (pass@1)', parts, p => avgScore(run, p.id, 'all'));
      if (run.repeats > 1) {
        const mean = (p, key) => run.benchmarks.reduce((n, id) =>
          n + 100 * run.outcomes?.[id]?.[p.id]?.[key] / run.counts?.[id], 0) / run.benchmarks.length;
        addBest('pass@' + run.repeats, parts, p => mean(p, 'any_pass'));
        addBest(tr('Все попытки успешны'), parts, p => mean(p, 'stable'));
      }
    } else {
      addBest('Средняя оценка', parts, p => avgScore(run, p.id, 'all'));
      addBest('Программирование', parts, p => avgScore(run, p.id, 'coding'));
      if (!hasDatasets()) addBest('Harness Kotel', parts, p => avgScore(run, p.id, 'kotel'));
    }
    addBest('Скорость', parts, p => {
      const perf = run.perf?.[p.id];
      if (perf?.gen_samples !== undefined && perf.gen_samples !== attempts(run)) return null;
      return perf?.gen_tok_s || null;
    }, 'speed');
    addBest('Локальная модель', parts.filter(p => p.local), p => avgScore(run, p.id, 'all'), 'local');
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

      // An older peer can still send a precomputed rate based on first-token latency.
      const reading = (report, p) => metric.id === 'prompt_tok_s' && !(report?.grader_version >= 2)
        ? undefined : report?.perf?.[p.id]?.[metric.id];
      const vals = parts.map(p => reading(run, p)).filter((v) => typeof v === 'number' && v > 0);
      const maxVal = vals.length ? Math.max(...vals) : 1;

      const rows = el('div', 'am-bench-rows');
      for (const p of parts) {
        const val = reading(run, p);
        const row = el('div', 'am-bench-bar-row');
        const lbl = modelHeading(participantLabel(p));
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
          else text = val.toLocaleString(window.amLocale) + ' ' + tr(metric.unit);
        }
        const valCell = el('span', 'am-bench-bar-val', text);
        if (hasVal) valCell.style.color = colors.get(p.id);
        row.append(lbl);
        const prev = reading(cmp, p);
        if (hasVal && Number.isFinite(prev) && prev > 0) appendChange(row, (val - prev) / prev * 100, '%');
        row.append(track, valCell);
        rows.append(row);
      }
      group.append(rows);
      card.append(group);
    }
    host.append(card);
  }

  function showTrials(run, host) {
    const details = el('div', 'am-bench-chart-card am-bench-trials');
    const content = el('div', 'am-bench-trial-list');
    const controls = el('div', 'am-actions');
    const previous = el('button', '', tr('Назад'));
    const next = el('button', '', tr('Далее'));
    const range = el('span', 'am-small am-muted');
    controls.append(range, previous, next);
    details.append(content, controls);
    host.append(details);
    async function read(offset) {
      previous.disabled = next.disabled = true;
      try {
        const url = '/api/benchmarks/run-report?id=' + encodeURIComponent(run.id) + '&offset=' + offset;
        const {result} = await bridge().api(url);
        if (!details.isConnected || result?.id !== run.id) return;
        const rows = result.trials || [];
        content.replaceChildren();
        for (const t of rows) {
          const row = el('details', 'am-bench-trial');
          const title = el('summary', 'am-small');
          const name = suiteDef(t.benchmark_id).name + (t.case_id ? ', ' + t.case_id : '');
          const model = run.participants.find(p => p.id === t.participant_id);
          const label = model ? participantLabel(model).full : t.participant_label;
          const time = duration(t.elapsed_ms || t.duration_ms);
          const timeout = t.status === 'failed' && t.error_text?.startsWith('benchmark trial time limit');
          const stateLabel = timeout ? tr('Время истекло') : tr(({passed:'Решено', failed:'Не решено', error:'Ошибка', cancelled:'Остановлено'})[t.status] || 'Нет данных');
          title.textContent = [name, label, run.repeats > 1 ? tr('Попытка') + ' ' + t.attempt : '', stateLabel, time].filter(Boolean).join(', ');
          const interrupted = timeout || t.status === 'cancelled' || t.status === 'error';
          const missingUsage = interrupted && !t.input_tokens && !t.output_tokens;
          const metrics = [tr('Шагов') + ' ' + (interrupted && !t.steps ? '—' : t.steps),
            tr('Ввод') + ' ' + (missingUsage ? '—' : t.input_tokens), tr('Вывод') + ' ' + (missingUsage ? '—' : t.output_tokens)];
          if (t.status === 'passed' || t.status === 'failed') metrics.unshift(tr('Баллы') + ' ' + scoreLabel(t.score));
          if (t.elapsed_ms && t.duration_ms && t.elapsed_ms !== t.duration_ms) {
            metrics.push((english() ? 'Worker time ' : 'Время исполнителя ') + duration(t.duration_ms));
          }
          if (t.cost_usd > 0) metrics.push('$' + t.cost_usd.toFixed(4));
          row.append(title, el('div', 'am-small am-muted', metrics.join(', ')));
          if (interrupted) row.append(el('div', 'am-small am-muted', tr('Статистика шагов и токенов может быть неполной.')));
          if (t.question) row.append(el('div', 'am-small am-bench-question', t.question));
          if (t.response) row.append(el('div', 'am-small am-bench-question', t.response));
          if (t.status === 'error') row.append(el('span', 'am-small am-status-bad', messages.cause(t.error_text, model || {}) || tr('Не удалось выполнить задание')));
          if (t.verifier_note && t.status === 'failed') row.append(el('span', 'am-small am-muted', verificationText(t.verifier_note, t.benchmark_id)));
          content.append(row);
        }
        range.textContent = rows.length ? (offset + 1) + '–' + (offset + rows.length) : tr('Нет данных');
        previous.disabled = !offset;
        next.disabled = !result.next_offset;
        previous.onclick = () => read(Math.max(0, offset - 50));
        next.onclick = () => read(result.next_offset);
        details.scrollIntoView({block:'start'});
      } catch (err) {
        details.remove();
        bridge().showError(err);
      }
    }
    read(0);
    return details;
  }

  function verificationText(note, benchmarkID) {
    if (benchmarkID === 'bfcl') {
      const partial = /^(\d+\/\d+) checks (structure|functions|arguments|mismatch)$/.exec(note);
      if (partial) {
        const reason = {structure:'Неверная структура вызова', functions:'Неверный набор функций', arguments:'Ошибка в аргументах функций', mismatch:'Вызовы не совпадают'}[partial[2]];
        return tr(reason) + '. ' + tr('Пройдено проверок') + ' ' + partial[1];
      }
      const calls = /^(\d+)\/(\d+) calls$/.exec(note);
      if (calls) return tr('Количество вызовов — {n} вместо {expected}').replace('{n}', calls[1]).replace('{expected}', calls[2]);
      if (note === 'malformed result json') return tr('В файле answer.json нарушен синтаксис JSON');
      if (note === 'empty result json') return tr('В файле answer.json нет данных');
      if (note === 'fenced result json') return tr('Файл answer.json начинается с разметки Markdown');
      if (note === 'incomplete result json') return tr('В файле answer.json записан неполный JSON');
      if (note === 'trailing result data') return tr('После JSON в answer.json есть лишние данные');
      const syntax = /^malformed result json at byte ([1-9]\d{0,5})$/.exec(note);
      if (syntax) return tr('Ошибка JSON в файле answer.json на байте {n}').replace('{n}', syntax[1]);
      if (note === 'invalid answer wrapper') return tr('В answer.json нужен объект с единственным полем «answer»');
      if (note === 'invalid call list') return tr('В поле «answer» нужен массив вызовов с именами функций и аргументами');
      // Earlier runs used one note for both structure and call count.
      if (note === 'invalid answer') return tr('Неверный формат ответа или количество вызовов');
    }
    const counts = /^(\d+\/\d+) checks$/.exec(note);
    if (counts) return tr('Пройдено проверок') + ' ' + counts[1];
    return tr(({'judge rejected':'Судья не засчитал ответ', 'invalid answer.json':'Неверный формат ответа', 'invalid answer':'Неверный формат ответа',
      'result file too large':'Файл ответа больше 256 КиБ', 'result file not regular':'Ожидался обычный файл ответа',
      'result file not UTF-8':'Файл ответа не в UTF-8', 'result file unreadable':'Не удалось прочитать файл ответа',
      'chat reply without result file':'Агент ответил в чате, но не создал файл answer.json',
      'timeout during model stream without result file':'К концу задания ответ модели пришёл не полностью. Файл answer.json не найден',
      'timeout without result file':'После остановки файл answer.json не найден',
      'timeout with result file':'После остановки найден файл answer.json. Ответ не проверялся',
      'timeout result unknown':'Не удалось проверить наличие answer.json после остановки',
      'required result file missing':'Файл ответа не найден'})[note] || 'Не решено');
  }

  function canDeleteRun(run) {
    return run && !state.source && run.status !== 'running' && state.active?.run_id !== run.id;
  }

  function confirmDeleteRun(run) {
    if (!canDeleteRun(run)) return;
    bridge().askConfirm(tr('Удалить результат бенчмарка?'),
      (run.profile_name || formatDate(run.created_at)) + '. ' + tr('Сводка и результаты всех заданий будут удалены. Профиль сохранится.'),
      tr('Удалить'), async () => {
        if (!canDeleteRun(run)) return;
        await bridge().postAPI('/api/benchmarks/run-delete', {id:run.id});
        await refreshState();
      });
  }

  function runIcon(button, label, paths) {
    button.type = 'button';
    button.classList.add('am-icon-btn', 'am-card-icon');
    button.title = tr(label);
    button.setAttribute('aria-label', button.title);
    button.replaceChildren(bridge().svgIcon(paths));
    return button;
  }
  const deletePaths = ['M3 6h18M9 6V4h6v2M5 6l1 14h12l1-14M10 10v6m4-6v6'];
  const repeatPaths = ['M20 4v6h-6m6 0a8 8 0 1 0 0 4'];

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
      title.append(el('span', 'am-badge', r.counts ? tasksLabel(totalTasks(r)) + (r.repeats > 1 ? ' × ' + r.repeats : '') : ruPlural((r.benchmarks || []).length, 'бенчмарк', 'бенчмарка', 'бенчмарков')));
      title.append(el('span', 'am-badge', r.grader_version >= 2 ? 'Правила ' + r.grader_version : 'Архивная оценка (правила 1)'));
      if (statusLabels[r.status] && r.status !== 'running') title.append(el('span', 'am-badge', statusLabels[r.status]));

      info.append(title);
      const total = timingLine(r);
      if (total) info.append(total);
      if (r.versions) {
        const details = el('details', 'am-small am-muted');
        details.append(el('summary','',tr('Версии наборов и параметры')));
        for (const [id, version] of Object.entries(r.versions)) {
          const line = el('div','',suiteDef(id).name + ', ' + version.slice(0, 8));
          line.title = version;
          details.append(line);
        }
        if (r.judge_label) details.append(el('div','',tr('Модель-судья') + ' — ' + r.judge_label));
        if (r.max_steps) details.append(el('div','',tr('Шагов Kotel Harness') + ' — ' + r.max_steps));
        info.append(details);
      }
      if (r.note && r.note.trim() !== r.profile_name?.trim()) info.append(el('div', 'am-bench-run-meta', r.note));
      const colors = participantColorMap(r);
      for (const p of r.participants || []) {
        const row = el('div', 'am-bench-run-meta am-bench-controls');
        const score = avgScore(r, p.id, 'all');
        const dot = el('span', 'am-bench-legend-dot');
        dot.style.background = colors.get(p.id);
        row.append(dot, el('span', '', p.label), el('span', '', coverage(r, p.id)));
        if (score !== null) {
          const number = el('span', '', scoreLabel(score));
          number.style.color = colors.get(p.id);
          row.append(number);
        }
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
      const rerunBtn = runIcon(el('button'), 'Повторить', repeatPaths);
      rerunBtn.type = 'button';
      rerunBtn.disabled = !!state.active;
      rerunBtn.addEventListener('click', () => {
        startRealRun({
          ...repeatSettings(r), profile_id: r.profile_id || '',
          profile_name: r.profile_name,
          note: `Повтор от ${formatDate(r.created_at)}`,
          participant_ids: (r.participants || []).map((p) => p.id),
          benchmark_ids: r.benchmarks || [],
        });
      });
      actions.append(openBtn);
      if (!state.source && r.grader_version >= 4 && r.status !== 'running') {
        const toggle = el('button', '', tr('Задания'));
        toggle.setAttribute('aria-expanded', 'false');
        let details;
        toggle.onclick = () => {
          if (details?.isConnected) details.remove();
          else details = showTrials(r, card);
          toggle.setAttribute('aria-expanded', String(details.isConnected));
        };
        actions.append(toggle);
      }
      if (!state.source && compatible(r)) actions.append(rerunBtn);
      if (canDeleteRun(r)) {
        const remove = runIcon(el('button'), 'Удалить', deletePaths);
        remove.onclick = () => confirmDeleteRun(r);
        actions.append(remove);
      }
      card.append(info, actions);
      list.append(card);
    }
    host.append(list);
    if (state.source && state.next && !state.loading && !state.failed) {
      const more = el('button', 'am-plain', tr('Показать ещё'));
      more.type = 'button';
      more.onclick = () => readSource(state.next);
      host.append(more);
    }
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
        el('span', 'am-badge', hasDatasets() ? tasksLabel(plannedTasks(p.benchmarks, p.task_limit || 20)) + (p.repeats > 1 ? ' × ' + p.repeats : '') : ruPlural((p.benchmarks || []).length, 'бенчмарк', 'бенчмарка', 'бенчмарков')),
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
      runBtn.disabled = !!state.active || !compatible(p);
      runBtn.addEventListener('click', () => {
        startRealRun({
          ...repeatSettings(p), profile_id: p.id,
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
    document.querySelectorAll('[data-bench-mode]').forEach((btn) => {
      const active = btn.dataset.benchMode === next;
      btn.setAttribute('aria-selected', String(active));
      btn.tabIndex = active ? 0 : -1;
    });
    $('bench-panel-bars').hidden = next !== 'bars';
    $('bench-panel-perf').hidden = next !== 'perf';
    $('bench-panel-history').hidden = next !== 'history';
    $('bench-panel-profiles').hidden = next !== 'profiles';
    if (next === 'profiles' && state.source) selectSource('');
    render();
  }

  function render() {
    if (!compareRun()) state.compareRunId = '';
    syncSelects();
    renderActiveBanner();
    renderLegend();
    const hasRun = !!currentRun();
    const controls = (state.mode === 'bars' || state.mode === 'perf') && hasRun;
    const showSource = state.mode !== 'profiles' && state.sources.length > 0;
    $('bench-toolbar').hidden = !controls && !showSource;
    $('bench-source-wrap').hidden = !showSource;
    $('bench-result-controls').hidden = !controls;
    $('bench-cat-wrap').hidden = state.mode !== 'bars' || !controls;
    $('bench-delete-btn').hidden = !controls || !canDeleteRun(currentRun());
    const rerunBtn = $('bench-rerun-btn');
    if (rerunBtn) {
      rerunBtn.hidden = !controls || !!state.source || !compatible(currentRun());
      rerunBtn.disabled = !!state.active;
    }
    const newBtn = $('bench-new-btn');
    if (newBtn) {
      newBtn.hidden = !!state.source;
      newBtn.disabled = !!state.active;
    }

    const host = $('bench-panel-' + state.mode);
    const report = controls && !state.source && currentRun()?.status === 'unverified' ? currentRun() : null;
    if (report) {
      host.replaceChildren();
      if (!report.reportFailed) verifyReport(report);
    } else if (state.source && !hasRun) {
      host.replaceChildren();
      if (!state.loading && !state.failed) renderEmptyState(host, tr('Замеров пока нет'), tr('На этом компьютере нет завершённых замеров.'));
    } else if (state.mode === 'bars') renderBars();
    else if (state.mode === 'perf') renderPerf();
    else if (state.mode === 'history') renderHistory();
    else renderProfiles();
    if (state.mode === 'history') tickClocks();
    if (report || (state.source && (state.loading || state.failed) && (!hasRun || state.mode === 'history'))) {
      const loading = report ? !report.reportFailed : state.loading;
      const row = el('div', 'am-bench-controls');
      const message = el('p', 'am-small am-muted');
      message.setAttribute('role', 'status');
      bridge().inlineNotice(message, loading ? tr('Загружаем…') : tr('Не удалось получить результаты бенчмарков'),
        loading ? 'working' : 'warning');
      row.append(message);
      if (!loading) {
        const retry = el('button', 'am-plain', tr('Повторить'));
        retry.type = 'button';
        retry.onclick = () => {
          if (!report) return readSource(state.next);
          report.reportFailed = false;
          render();
        };
        row.append(retry);
      }
      host.append(row);
    }
  }

  const isOn = control => control.getAttribute('aria-checked') === 'true';
  const setOn = (control, on) => control.setAttribute('aria-checked', String(on));
  const selectedControls = host => [...host.querySelectorAll('[role=switch][aria-checked=true]')];
  const selectedIDs = host => selectedControls(host).map(control => control.value);

  function suggestedName(models, tasks, preset) {
    if (!models.length || !tasks.length) return '';
    const labels = models.slice(0, 2).map(control => control.dataset.name);
    const more = models.length - labels.length;
    const modelsText = more > 0 ? labels.join(', ') + ' ' + tr('и ещё {n}').replace('{n}', more)
      : labels.join(' ' + tr('и') + ' ');
    let scope;
    if (hasDatasets()) {
      const count = plannedTasks(tasks.map(item => item.value), sizeLimit());
      scope = (tasks.length === 1 ? tasks[0].getAttribute('aria-label') + ', ' : '') + tasksLabel(count);
    } else if (tasks.length === 1) scope = tasks[0].getAttribute('aria-label');
    else if (preset && preset.value !== 'all') scope = preset.text;
    else scope = window.amLocale === 'en-US' ? tasks.length + ' tasks' : ruPlural(tasks.length, 'задание', 'задания', 'заданий');
    return modelsText + ' — ' + scope;
  }

  function createSummary(models, benchmarks) {
    const count = models.length;
    if (!count) return tr('Выберите модель');
    if (!benchmarks) return tr('Выберите хотя бы одно задание');
    const groups = new Set(models.map(control => control.dataset.modelGroup || control.value)).size;
    if (window.amLocale === 'en-US') {
      const subject = groups === count ? (count === 1 ? 'model' : 'models')
        : groups === 1 ? 'variants of one model' : 'model variants';
      return `Test ${count} ${subject} on ${benchmarks} ${benchmarks === 1 ? 'benchmark' : 'benchmarks'}`;
    }
    const subject = groups === count ? ruPlural(count, 'модель', 'модели', 'моделей')
      : ruPlural(count, 'вариант', 'варианта', 'вариантов') + (groups === 1 ? ' одной модели' : ' моделей');
    return 'Проверим ' + subject + ' на ' + ruPlural(benchmarks, 'бенчмарке', 'бенчмарках', 'бенчмарках');
  }

  function sizeLimit() {
    const value = $('bench-size').value;
    return value === 'custom' ? Number($('bench-count').value) : Number(value);
  }

  function plannedTasks(ids, limit) {
    return ids.reduce((n, id) => {
      const capacity = suiteDef(id).count || 1;
      return n + (limit === -1 ? capacity : Math.min(capacity, limit));
    }, 0);
  }

  function updateCreateSummary() {
    const models = selectedControls($('bench-create-participants'));
    const mCount = models.length;
    const suites = [...$('bench-create-suites').querySelectorAll('[role=switch]')];
    const selected = suites.filter(isOn);
    const bCount = selected.length;
    const preset = $('bench-create-preset');
    const match = [...preset.options].find(opt => opt.value && bCount &&
      suites.every(control => isOn(control) === (opt.value === 'all' || control.dataset.cat === opt.value)));
    const custom = preset.querySelector('option[value=""]');
    if (!match && !custom) {
      const label = new Option(tr('Свой набор'), '');
      label.disabled = true;
      preset.append(label);
    } else if (match) custom?.remove();
    preset.value = match?.value || '';
    preset.disabled = !suites.length;
    const note = $('bench-create-note');
    const suggestion = suggestedName(models, selected, match);
    // Programmatic assignments bypass the native maxlength constraint.
    note.dataset.suggestion = suggestion.length <= note.maxLength ? suggestion
      : suggestion.slice(0, note.maxLength - 1).replace(/[\uD800-\uDBFF]$/, '').trimEnd() + '…';
    if (!note.dataset.edited) note.value = note.dataset.suggestion;
    bridge().syncSelects();
    const sum = $('bench-create-summary');
    if (sum) sum.textContent = createSummary(models, bCount);
    const btn = $('bench-create-start');
    if (btn) btn.disabled = mCount === 0 || bCount === 0;
    if (!hasDatasets()) return;
    const ids = selected.map(n => n.value).sort();
    const hle = ids.map(suiteDef).find(isHLE);
    const people = models.map(c => state.participants.find(p => p.id === c.value)).filter(Boolean);
    const steps = people.some(p => p.work);
    $('bench-steps-field').hidden = !steps;
    $('bench-hle-field').hidden = !hle || $('bench-hle').options.length < 2;
    $('bench-judge-field').hidden = !hle?.judge;
    const judge = state.participants.find(p => p.id === state.judgeID && p.available && canJudge(p));
    const judgeLink = $('bench-judge');
    judgeLink.textContent = judge ? judgeLabel(judge) : state.judgeID ? tr('Недоступна') : tr('Выбрать');
    judgeLink.title = judge ? judgeLabel(judge) : state.judgeLabel || tr('Выберите модель-судью для HLE');
    const reason = $('bench-judge-note');
    reason.hidden = !hle?.judge && !hle?.images;
    reason.textContent = [hle?.images ? tr('Перед первым изображением Котёл проверит зрение локальной модели.') : '',
      hle?.judge ? tr('Судья получит вопросы и ответы. Его вызовы оплачиваются по тарифу выбранной модели.') : ''].filter(Boolean).join(' ');
    bridge().syncSelects();
    const quantity = $('bench-count');
    const limit = sizeLimit();
    const capacity = Math.max(1, ...ids.map(id => suiteDef(id).count));
    quantity.hidden = $('bench-size').value !== 'custom';
    quantity.min = 1;
    quantity.max = capacity;
    if (!quantity.hidden && bCount && (!quantity.value || !quantity.validity.valid)) {
      sum.textContent = (english() ? 'Choose a task count from ' : 'Укажите число заданий от ') + 1 + (english() ? ' to ' : ' до ') + capacity;
      btn.disabled = true;
      return;
    }
    const tasks = plannedTasks(ids, limit);
    const counts = new Map(ids.map(id => [id, plannedTasks([id], limit)]));
    for (const item of suites) {
      const badge = item.parentNode.querySelector('.am-muted');
      if (badge) badge.textContent = (counts.get(item.value) || 0) + ' / ' + suiteDef(item.value).count;
    }
    if (mCount && tasks) {
      const unsupported = hle?.images && people.find(p => !canJudge(p) || ['qwen4_fast','strata'].includes(p.engine));
      if (unsupported || (hle?.judge && !judge)) {
        sum.textContent = unsupported ? unsupported.label + ' — ' + tr('нет передачи изображений. Выберите текстовый режим HLE') : tr('Выберите модель-судью для HLE');
        btn.disabled = true;
        return;
      }
      const total = tasks * mCount * Number($('bench-repeats').value);
      sum.textContent = (english() ? 'Models selected: ' : 'Выбрано моделей — ') + mCount + (english() ? ', tasks each: ' : ', заданий на каждую — ') + tasks
        + (english() ? '. Total runs: ' : '. Всего запусков — ') + total.toLocaleString(window.amLocale);
    }
  }

  function createGroup(host, title) {
    const group = el('div', 'am-bench-choice-group');
    group.setAttribute('role', 'group');
    group.setAttribute('aria-label', title);
    host.append(group);
    return group;
  }

  function choiceSwitch(id, name, checked) {
    const control = el('button', 'am-switch');
    control.type = 'button';
    control.value = id;
    control.setAttribute('role', 'switch');
    control.setAttribute('aria-label', name);
    setOn(control, checked);
    control.addEventListener('click', () => {
      setOn(control, !isOn(control));
      updateCreateSummary();
    });
    return control;
  }

  // A saved run has no picker metadata. Preserve its recorded name and level,
  // moving only a known generated suffix into the details.
  function participantLabel(p, picking = false) {
    const api = bridge();
    const choice = p.choice;
    let name = p.label || p.model || p.id;
    let details = picking ? '' : p.sub || p.computer;
    if (!p.local && p.computer && details === p.computer + ', Облако') details = p.computer + ', ' + tr('Облако');
    if (choice?.name) {
      name = api.providerName(p.local ? 'local' : p.provider) + ' ' + (p.local ? choice.name : api.modelName(choice.name));
      const level = choice.level;
      if (level) name += ' ' + (level.toLowerCase() === 'xhigh' ? 'Extra High' : level.charAt(0).toUpperCase() + level.slice(1));
    }
    if (p.local) {
      const steps = p.work?.max_steps;
      let runner = choice?.runner || p.harness;
      if (!choice?.name) {
        const suffix = p.harness ? name.match(/ \(([^()]+)\)$/)?.[1] : [p.engine && api.engineLabel(p.engine), steps && steps + ' шаг.'].filter(Boolean).join(', ');
        if (suffix && name.endsWith(' (' + suffix + ')')) {
          name = name.slice(0, -suffix.length - 3);
          if (p.harness) runner = suffix;
        }
        const prefix = api.providerName('local') + ' ';
        if (!name.startsWith(prefix)) name = prefix + name;
      }
      if (runner || p.engine || steps || choice?.name) {
        const harness = runner ? [runner, p.harness_version].filter(Boolean).join(' ') : 'Kotel Harness';
        const budget = steps && (window.amLocale === 'en-US' ? steps + (steps === 1 ? ' step' : ' steps') : ruPlural(steps, 'шаг', 'шага', 'шагов'));
        details = [!picking && p.computer, p.engine && api.engineLabel(p.engine), harness, budget].filter(Boolean).join(', ');
      } else if (details) {
        // A text-only snapshot can repeat the same suffix in both strings.
        const tail = name.match(/ \(([^()]+)\)$/);
        if (tail && details.split(', ').includes(tail[1])) name = name.slice(0, tail.index);
      }
    }
    const suffix = details ? ' (' + details + ')' : '';
    return { name, suffix, full: name + suffix };
  }

  function modelHeading(label, className = 'am-bench-bar-label') {
    const heading = el('span', className, label.name);
    if (label.suffix) heading.append(el('span', 'am-muted', label.suffix));
    heading.title = label.full;
    return heading;
  }

  function createModelRow(group, p, selected) {
    const row = el('div', 'am-bench-choice-row');
    const label = participantLabel(p, true);
    const heading = modelHeading(label, 'am-bench-model-name');
    const control = choiceSwitch(p.id, label.full, selected);
    if (p.choice?.group) control.dataset.modelGroup = p.choice.group;
    control.dataset.name = label.name + (p.harness ? ' (' + (p.choice?.runner || p.harness) + ')' : '');
    control.disabled = !p.available;
    if (p.harness) control.title = tr('Kotel не задаёт уровень для этого запуска');
    else if (p.choice?.additional) control.title = heading.title + '\n' + tr('Дополнительный уровень для сравнения');
    row.append(heading, control);
    if (!p.available) {
      const note = el('span', 'am-bench-choice-warning');
      bridge().inlineNotice(note, messages.cause(p.unavailable_reason, p) || tr('Модель недоступна'), 'warning');
      row.append(note);
    }
    group.append(row);
  }

  function renderComputerPicker(preserve = false) {
    const picker = $('bench-create-computer');
    const host = $('bench-create-participants');
    const local = bridge().computerName('local');
    const groups = new Map([['', {name: local, items: []}]]);
    for (const {peer, name} of state.computers) {
      if (peer) groups.set(peer, {name: name || peer, items: []});
    }
    for (const p of state.participants) {
      // Older supervisors identified a network endpoint only in its ID.
      const peer = participantPeer(p);
      if (!groups.has(peer)) groups.set(peer, {name: p.computer || peer, items: []});
      const group = groups.get(peer);
      group.items.push(p);
    }
    const priorScope = picker.value;
    const scroll = host.scrollTop;
    const focused = host.contains(document.activeElement) ? document.activeElement.value : null;
    picker.replaceChildren(new Option(tr('Все'), '*'), new Option(local, ''));
    const names = new Map();
    for (const [peer, group] of groups) {
      const n = 1 + (names.get(group.name) || 0);
      names.set(group.name, n);
      if (n > 1) group.name += ' (' + n + ')';
      if (peer) picker.append(new Option(group.name, peer));
    }
    picker.value = preserve && groups.has(priorScope) ? priorScope : '*';
    const show = (initial, refreshing = false) => {
      const scope = picker.value;
      const keep = new Set(initial ? [] : selectedIDs(host));
      host.replaceChildren();
      const visible = scope === '*' ? [...groups.values()] : [groups.get(scope)];
      const selected = new Set();
      for (const {items} of visible) {
        for (const p of items) if (p.available && keep.has(p.id)) selected.add(p.id);
      }
      const defaults = !refreshing && (initial || (scope !== '*' && !selected.size));
      for (const {name, items} of visible) {
        if (!items.length) continue;
        const group = createGroup(host, name);
        const heading = el('div', 'am-bench-choice-group-title');
        heading.title = name;
        heading.append(bridge().computerIcon(), el('span', '', name));
        group.append(heading);
        const variants = new Map();
        for (const p of items) {
          const manual = p.harness || p.choice?.additional || /^(xhigh|max|ultra)$/i.test(p.choice?.level);
          if (defaults && p.available && !manual && selected.size < 2) selected.add(p.id);
          const key = p.choice?.level ? p.choice.group : p.id;
          if (!variants.has(key)) variants.set(key, []);
          variants.get(key).push(p);
        }
        for (const entries of variants.values()) {
          if (!entries[0].local && entries[0].choice?.level) {
            const rank = p => bridge().effortRank(p.choice.level);
            entries.sort((a, b) => rank(a) - rank(b));
          }
          for (const p of entries) createModelRow(group, p, selected.has(p.id));
        }
      }
      if (!host.childElementCount) {
        const message = scope && scope !== '*' ? 'Нет доступных по сети моделей на этом компьютере.'
          : 'Нет настроенных агентов или локальных моделей. Добавьте модель в Настройках → Агенты.';
        host.append(el('p', 'am-small am-muted', tr(message)));
      }
      host.scrollTop = 0;
    };
    picker.onchange = () => {
      show(false);
      updateCreateSummary();
    };
    show(!preserve, preserve);
    if (preserve) {
      host.scrollTop = scroll;
      if (focused) [...host.querySelectorAll('[role=switch]')].find(c => c.value === focused)?.focus({preventScroll:true});
      updateCreateSummary();
    }
  }

  const hleNames = {'hle-mc':'Текст с выбором', 'hle-text':'Только текст', 'hle-choice':'Выбор ответа', 'hle-full':'Весь набор'};
  const judgeLabel = p => p.label + (p.computer ? ' (' + p.computer + ')' : '');
  const participantPeer = p => p.choice?.peer || (p.id.startsWith('netlocal:') ? p.id.split(':')[1] : '');
  const isHLE = b => b.id.startsWith('hle-');
  const canJudge = p => p.provider === 'codex' || p.local && (!p.harness || p.harness === 'kotel');
  function renderCreateModal() {
    $('bench-steps').value = '0';
    for (const field of $('bench-extra-options').children) field.hidden = true;
    const hleOptions = state.catalog.filter(isHLE);
    $('bench-hle').replaceChildren(...hleOptions.map(b => new Option(tr(hleNames[b.id.split('~')[0]] || b.desc) + ' (' + b.count + ')', b.id)));
    $('bench-size-field').hidden = $('bench-repeats-field').hidden = !hasDatasets();
    $('bench-size').value = '20';
    $('bench-repeats').value = '1';
    $('bench-count').value = '100';
    $('bench-count').hidden = true;
    renderComputerPicker();
    const sHost = $('bench-create-suites');
    sHost.replaceChildren();
    const preset = $('bench-create-preset');
    preset.replaceChildren(new Option(tr('Все'), 'all'));
    for (const cat of state.categories.filter((c) => c.id !== 'all')) {
      const items = state.catalog.filter((b) => b.category === cat.id);
      if (!items.length) continue;
      const category = cat.id === 'kotel' ? 'Kotel' : tr(cat.label);
      preset.append(new Option(category, cat.id));
      const group = createGroup(sHost, category);
      for (const b of items) {
        if (isHLE(b) && b.id !== $('bench-hle').value) continue;
        const row = el('div', 'am-bench-choice-row');
        const name = isHLE(b) && hleOptions.length > 1 ? 'Humanity’s Last Exam' : b.name;
        const control = choiceSwitch(b.id, name, true);
        if (isHLE(b)) control.dataset.hle = '1';
        control.dataset.cat = b.category;
        const details = el('div', 'am-access-text');
        const title = el('span', 'am-access-title', name);
        if (b.count) {
          details.title = tr(b.desc);
          title.append(el('span', 'am-muted'));
        }
        details.append(title, el('span', 'am-access-note', category));
        row.append(details, control);
        group.append(row);
      }
    }
    if (hasDatasets()) {
      const sources = el('details', 'am-small am-muted');
      sources.append(el('summary', '', tr('Источники и лицензии')));
      sources.ontoggle = async () => {
        if (!sources.open || sources.childElementCount > 1) return;
        const body = el('div', 'am-bench-question', '…');
        sources.append(body);
        try {
          const res = await bridge().api('/api/benchmarks?licenses=1');
          body.textContent = res.result || res.error;
        } catch (err) {
          body.textContent = err.message;
        }
      };
      sHost.append(sources);
    }
    if (!sHost.childElementCount) {
      sHost.append(el('p', 'am-small am-muted', 'Список бенчмарков не загружен.'));
    }
    delete $('bench-create-note').dataset.edited;
    updateCreateSummary();
  }

  let sourceRequest;
  function selectSource(peer) {
    sourceRequest?.abort();
    if (!state.source) state.localSelection = state.selectedRunId;
    state.source = peer;
    state.selectedRunId = peer ? '' : state.localSelection;
    state.compareRunId = '';
    state.hiddenParticipants.clear();
    state.remoteRuns = [];
    state.next = '';
    state.loading = state.failed = false;
    if (peer) readSource('');
    showProgress();
  }

  async function readSource(before) {
    if (!state.source || state.loading) return;
    const request = sourceRequest = new AbortController();
    const params = new URLSearchParams({peer: state.source});
    if (before) params.set('before', before);
    state.loading = true;
    state.failed = false;
    render();
    const timeout = setTimeout(() => request.abort(), 18000);
    try {
      const res = await bridge().api('/api/benchmarks?' + params, 18000, request.signal);
      if (request !== sourceRequest || !state.source) return;
      if (!Array.isArray(res?.result?.runs)) throw Error('missing results');
      formatParticipants(res.result.runs);
      state.remoteRuns.push(...res.result.runs.filter(visibleRun));
      state.next = res.result.next || '';
      if (!state.selectedRunId) state.selectedRunId = state.remoteRuns[0]?.id || '';
    } catch (_) {
      if (request === sourceRequest && state.source) state.failed = true;
    } finally {
      clearTimeout(timeout);
      if (request === sourceRequest && state.source) {
        state.loading = false;
        render();
      }
    }
  }

  function formatParticipants(runs) {
    // Older snapshots embedded the harness separator in the display label.
    for (const run of runs) {
      for (const p of run.participants || []) {
        p.label = displayLabel(p.label, p.local ? null : p.model);
        if (p.harness) {
          p.label = p.label?.replace(/ \u00b7 /g, ' ');
          p.sub = p.sub?.replace(/ \u00b7 /g, ' ');
        }
      }
    }
  }

  // The old background client counts failed launches as scored zeroes.
  // Only ask for individual trials for the selected local report, never the archive.
  const visibleRun = r => !hasDatasets() || r.grader_version >= 4;

  function localHistory(runs) {
    const previous = new Map(state.localRuns.map(r => [r.id, r]));
    return runs.map(r => {
      if (r.grader_version != null) return r;
      const cached = previous.get(r.id);
      if (cached && r.finished_at && cached.finished_at === r.finished_at && !cached.reportFailed) return cached;
      return {...r, status:'unverified', scores:null, perf:null};
    });
  }

  function verifyReport(run) {
    if (run.request) return run.request;
    run.request = bridge().api('/api/benchmarks/run-report?summary=1&id=' + encodeURIComponent(run.id))
      .then(({result}) => {
        if (result?.id !== run.id || !result.grader_version || !result.scores) throw Error('invalid benchmark summary');
        formatParticipants([result]);
        Object.assign(run, result);
      })
      .catch(() => { run.reportFailed = true; })
      .finally(() => {
        delete run.request;
        if ($('bench-dialog').open && !state.source && currentRun() === run) render();
      });
    return run.request;
  }

  function applyServerState(data) {
    if (!data) return;
    const pickerOpen = $('bench-create-dialog')?.open;
    const prior = pickerOpen && JSON.stringify([state.computers, state.participants]);
    state.judgeID = data.judge_id || '';
    state.judgeLabel = data.judge_label || '';
    state.categories = Array.isArray(data.categories) ? data.categories : [];
    state.catalog = Array.isArray(data.catalog) ? data.catalog : [];
    state.participants = Array.isArray(data.participants) ? data.participants : [];
    state.profiles = Array.isArray(data.profiles) ? data.profiles.filter(compatible) : [];
    state.localRuns = Array.isArray(data.runs) ? localHistory(data.runs.filter(visibleRun)) : [];
    state.sources = Array.isArray(data.sources) ? data.sources : [];
    state.computers = Array.isArray(data.computers) ? data.computers : state.sources;
    if (state.source && !state.sources.some(p => p.peer === state.source)) selectSource('');
    formatParticipants([state, ...state.localRuns]);
    trackRun(data.active || null);
    state.loaded = true;
    if (pickerOpen) {
      if (prior !== JSON.stringify([state.computers, state.participants])) renderComputerPicker(true);
      else updateCreateSummary();
    }

    if (!state.selectedRunId || !state.runs.some((r) => r.id === state.selectedRunId)) {
      state.selectedRunId = state.runs[0]?.id || '';
    }
    if ($('bench-dialog').open) render();
  }

  function openBenchmark(id) {
    const dlg = $('bench-dialog');
    if (!dlg.open) dlg.showModal();
    if (id) {
      if (state.source) selectSource('');
      state.selectedRunId = id;
      state.hiddenParticipants.clear();
      setMode('bars');
    } else render();
    showProgress();
    refreshState();
  }

  function showProgress(unavailable = false) {
    const a = state.active;
    const hidden = !a || ($('bench-dialog').open && !state.source);
    bridge()?.progressNotice?.(hidden ? null : {
      key: 'benchmark-progress-' + a.run_id,
      kind: 'working',
      title: state.stopping === a.run_id ? tr('Остановка бенчмарка…') : tr('Идёт бенчмарк'),
      count: a.done_trials + ' / ' + a.total_trials,
      text: unavailable ? tr('Не удалось обновить прогресс')
        : [a.current_label || a.profile_name, a.current_suite].filter(Boolean).join('\n'),
      action: { label: tr('Открыть'), run: () => openBenchmark(a.run_id) },
    });
  }

  async function showResult(id) {
    const run = state.localRuns.find(r => r.id === id);
    if (run?.status === 'unverified') await verifyReport(run);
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
    if (state.stopping !== active?.run_id) state.stopping = '';
    if (active) active.current_label = displayLabel(active.current_label, active.current_model);
    showProgress();
    if (previous && previous !== active?.run_id) showResult(previous);
    if (!active) {
      clearInterval(state.pollTimer);
      clearInterval(state.clockTimer);
      state.clockTimer = null;
      state.pollTimer = null;
    } else if (!state.pollTimer) {
      state.clockTimer = setInterval(tickClocks, 1000);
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
      if ($('bench-dialog').open) {
        const offline = err.name === 'TimeoutError' || err.name === 'TypeError';
        b.showError?.(offline ? Error(tr('Не удалось обновить результаты бенчмарка')) : err);
      }
      else if (state.active) showProgress(true);
    } finally {
      if (seq === refreshSequence) refreshing = false;
    }
  }

  async function startRealRun(payload) {
    const b = bridge();
    if (!b?.postAPI || starting || state.active || state.source) return;
    starting = true;
    try {
      const res = await b.postAPI('/api/benchmarks/start', payload, 15000);
      const run = res?.result?.run;
      if (run) {
        state.selectedRunId = run.id;
        state.hiddenParticipants.clear();
        trackRun(res.result.active || {
          run_id: run.id, profile_name: run.profile_name, done_trials: 0,
          total_trials: payload.participant_ids.length * attempts(run),
        });
        if ($('bench-dialog').open) setMode('bars');
      }
      await refreshState();
    } catch (err) {
      b.showError?.(messages.actionError(err, 'Не удалось подтвердить запуск бенчмарка'));
      // A lost reply can still mean the run started. Observe, never resubmit.
      await refreshState(true);
    } finally {
      starting = false;
    }
  }

  async function cancelRealRun() {
    const b = bridge();
    const id = state.active?.run_id;
    if (!b?.postAPI || !id || state.stopping) return;
    state.stopping = id;
    renderActiveBanner();
    showProgress();
    try {
      const reply = await b.postAPI('/api/benchmarks/cancel', {}, 10000);
      if (reply?.result?.cancelled === false && state.stopping === id) state.stopping = '';
    } catch (err) {
      if (state.stopping === id) state.stopping = '';
      b.showError?.(messages.actionError(err, 'Не удалось подтвердить остановку бенчмарка'));
    }
    renderActiveBanner();
    showProgress();
    await refreshState();
  }

  async function openCreateDialog() {
    const createDlg = $('bench-create-dialog');
    if (!createDlg) return;
    if (!state.loaded) await refreshState();
    renderCreateModal();
    if (!createDlg.open) createDlg.showModal();
    for (const list of createDlg.querySelectorAll('.am-dialog-body, .am-bench-participants')) list.scrollTop = 0;
    bridge()?.placeNoticesLayer?.();
  }

  const packRoute = '/api/benchmarks/datasets';
  let packBusy = '', selectedPack, packRender = 0;

  async function changePack(item, op, body = {}) {
    if (packBusy) return;
    packBusy = item.key;
    const api = bridge();
    const path = packRoute + '?key=' + item.key + '&op=';
    let polling = false;
    async function poll() {
      if (polling) return;
      polling = true;
      try {
        const status = await api.api(packRoute + '?progress=1');
        const note = $('pack-' + item.key);
        if (note && status.key === item.key && packBusy === item.key) {
          api.downloadNote(note, true, status.bytes, item.size, item.name, '', status.bytes === item.size ? 'verifying' : 'downloading');
        }
      } catch (_) {
        // The installation request supplies the definitive outcome.
      } finally { polling = false; }
    }
    const timer = op === 'remove' ? null : setInterval(poll, 450);
    try {
      const pending = api.postAPI(path + op, body, 17 * 60000);
      if (op !== 'remove') window.showBenchmarkPacks();
      await pending;
      state.loaded = false;
      if (op === 'remove') api.showNotice(tr('Набор удалён'), 'good');
      else api.downloadNotice('pack-' + item.key, item.name, '', item.version.slice(0, 8));
    } catch (err) {
      if (err.message !== 'Загрузка отменена') api.showError(Error(tr(err.message)));
    } finally {
      clearInterval(timer);
      packBusy = '';
      await window.showBenchmarkPacks();
    }
  }

  function judgePicker(data) {
    const computer = $('dataset-computer');
    const judge = $('dataset-judge');
    const people = data.participants || [];
    formatParticipants([data]);
    const groups = new Map([['', bridge().computerName('local')]]);
    for (const c of data.computers || []) if (c.peer) groups.set(c.peer, c.name || c.peer);
    const current = people.find(p => p.id === data.judge_id);
    for (const p of people) {
      const peer = participantPeer(p);
      if (peer && !groups.has(peer)) groups.set(peer, p.computer || peer);
    }
    computer.replaceChildren(...Array.from(groups, ([id, name]) => new Option(name, id)));
    computer.value = current ? participantPeer(current) : '';
    function renderJudges(initial) {
      const options = [new Option(tr('Без судьи'), '')];
      for (const p of people.filter(p => participantPeer(p) === computer.value && canJudge(p))) {
        const label = p.available ? p.label : p.label + ' (' + tr(p.unavailable_reason || 'Недоступна') + ')';
        const opt = new Option(label, p.id);
        opt.dataset.groupProvider = p.local ? 'local' : p.provider;
        opt.disabled = !p.available;
        options.push(opt);
      }
      if (initial && data.judge_id && !options.some(o => o.value === data.judge_id)) {
        const stale = new Option((data.judge_label || data.judge_id) + ' (' + tr('Недоступна') + ')', data.judge_id);
        stale.disabled = true;
        options.push(stale);
      }
      judge.replaceChildren(...options);
      if (initial && data.judge_id) judge.value = data.judge_id;
      const hint = $('dataset-judge-hint');
      const available = options.some(o => o.value && !o.disabled);
      hint.textContent = (available ? '' : tr('На этом компьютере нет доступных моделей для проверки.') + ' ') +
        tr('Судья нужен только для заданий со свободным ответом. Ему передаются вопрос, эталон и ответ модели. Вызовы оплачиваются по тарифу судьи.');
      bridge().syncSelects();
    }
    computer.onchange = () => renderJudges(false);
    renderJudges(true);
  }

  async function openPack(item) {
    const hle = item.key === 'hle';
    const dialog = $('dataset-dialog');
    if (dialog.open || packBusy) return;
    let data;
    if (hle) {
      try { data = (await bridge().api('/api/benchmarks')).result; }
      catch (err) { bridge().showError(err); return; }
      if (dialog.open || packBusy || !data) return;
      judgePicker(data);
    }
    $('dataset-download-fields').hidden = item.installed;
    $('dataset-judge-fields').hidden = !hle;
    selectedJudge = data?.judge_id || '';
    $('dataset-download').textContent = item.installed ? tr('Сохранить') : tr('Скачать');
    selectedPack = item;
    $('dataset-token').value = '';
    $('dataset-download').disabled = !item.installed;
    $('dataset-name').textContent = item.name;
    $('dataset-access').href = item.source;
    $('dataset-file').value = '';
    $('dataset-file').accept = item.key === 'hle' ? '.parquet' : '.csv';
    $('dataset-file-hint').textContent = item.filename.split('/').pop() + ', ' + item.version.slice(0, 8);
    $('dataset-dialog').showModal();
  }

  window.showBenchmarkPacks = async () => {
    const render = ++packRender;
    const host = $('dataset-list');
    try {
      const {packs, included} = await bridge().api(packRoute);
      if (render !== packRender) return;
      const rows = document.createDocumentFragment();
      for (const item of [...packs, ...included]) {
        const row = el('div', 'am-setting-row');
        const details = el('div', 'am-access-text am-voice-model-details');
        const title = el('p', 'am-access-title', item.name);
        title.append(el('span', 'am-muted', ' — ' + tasksLabel(item.count)));
        const status = !item.key ? tr('Встроен') : item.installed ? tr('Установлен') :
          item.partial ? tr('Установлен только текст с выбором ответа') : tr('Не установлен');
        const note = el('p', 'am-access-note', status + ', ' + item.version.slice(0, 8));
        note.title = item.version;
        details.append(title, note);
        row.append(details);
        const actions = el('div', 'am-agent-roster-actions');
        if (item.key) {
          note.id = 'pack-' + item.key;
          const button = (icon, text, handler) => {
            const b = el('button', 'am-icon-btn am-card-icon');
            b.type = 'button';
            b.disabled = !!packBusy && icon !== 'cancel';
            bridge().downloadActionIcon(b, icon, text, item.name);
            b.onclick = handler;
            actions.append(b);
          };
          if (packBusy === item.key) {
            note.textContent = tr('Подготовка…');
            button('cancel', tr('Отменить загрузку'), async e => {
              e.currentTarget.disabled = true;
              try { await bridge().postAPI(packRoute + '?key=' + item.key + '&op=cancel', {}); }
              catch (err) { bridge().showError(err); }
            });
          } else {
            if (!item.installed) {
              const size = (item.size / 1e6).toLocaleString(window.amLocale, {maximumFractionDigits:1});
              note.textContent += ', ' + size + (english() ? ' MB' : ' МБ');
            }
            if (item.key === 'hle' || !item.installed) {
              const gear = el('button', 'am-icon-btn am-card-icon');
              gear.type = 'button';
              gear.disabled = !!packBusy;
              gear.dataset.action = 'settings';
              gear.dataset.tooltip = tr('Настройки');
              gear.setAttribute('aria-label', tr('Настройки') + ' ' + item.name);
              gear.append($('settings-open').querySelector('svg').cloneNode(true));
              gear.onclick = () => openPack(item);
              actions.append(gear);
            }
            if (item.installed || item.partial) {
              button('delete', tr('Удалить'), () => bridge().askConfirm(
                tr('Удалить набор заданий?'), item.name + '. ' + tr('История, профили и исходный файл сохранятся.'),
                tr('Удалить'), () => changePack(item, 'remove')));
            }
          }
          row.append(actions);
        }
        rows.append(row);
      }
      host.replaceChildren(rows);
    } catch (err) { if (render === packRender) host.replaceChildren(el('p','am-setting-row',err.message)); }
  };

  let selectedJudge = '';
  function initPackDialog() {
    const dialog = $('dataset-dialog');
    const token = $('dataset-token');
    const file = $('dataset-file');
    const save = $('dataset-download');
    const judge = $('dataset-judge');
    $('dataset-close').onclick = $('dataset-cancel').onclick = () => dialog.close();
    dialog.addEventListener('close', () => { token.value = ''; file.value = ''; });
    token.oninput = () => {
      save.disabled = !token.value.trim() && !file.files.length;
      if (token.value.trim()) {
        file.value = '';
        $('dataset-file-hint').textContent = selectedPack.filename.split('/').pop();
        save.textContent = tr('Скачать');
      }
    };
    $('dataset-choose').onclick = () => file.click();
    file.onchange = () => {
      if (!file.files.length) return;
      token.value = '';
      $('dataset-file-hint').textContent = file.files[0].name;
      save.textContent = tr('Установить');
      save.disabled = false;
    };
    save.onclick = async () => {
      const item = selectedPack;
      const id = judge.value;
      const input = file.files[0];
      const auth = {token:token.value.trim()};
      if (!item.installed && !input && !auth.token) return;
      save.disabled = true;
      try {
        if (item.key === 'hle' && id !== selectedJudge) {
          await bridge().postAPI('/api/benchmarks/judge', {id});
          state.judgeID = selectedJudge = id;
          state.judgeLabel = judge.selectedOptions[0]?.textContent || '';
        }
        if ($('bench-create-dialog').open) {
          await refreshState();
          updateCreateSummary();
        }
        dialog.close();
        if (!item.installed) await changePack(item, input ? 'import' : 'download', input || auth);
      } catch (err) { bridge().showError(err); }
      finally { save.disabled = false; }
    };
  }

  function init() {
    const openBtn = $('bench-open');
    const dlg = $('bench-dialog');
    const createDlg = $('bench-create-dialog');
    if (!openBtn || !dlg || location.pathname === '/task-pane') return;
    initPackDialog();

    // Profile settings (including the locale) finish loading before window initialization.
    scorePercent = new Intl.NumberFormat(window.amLocale, {style: 'percent', maximumFractionDigits: 1});
    signedChange = new Intl.NumberFormat(window.amLocale, {signDisplay: 'always', maximumFractionDigits: 1});
    openBtn.addEventListener('click', () => openBenchmark());
    $('bench-close')?.addEventListener('click', () => dlg.close());
    dlg.addEventListener('close', () => {
      if (state.source) selectSource('');
      else showProgress();
    });
    $('bench-source').addEventListener('change', event => {
      selectSource(event.target.value);
      if (!state.source) render();
    });
    window.addEventListener('kotel-local-models-changed', () => {
      if (createDlg?.open) refreshState();
      else state.loaded = false;
    });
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
    runIcon($('bench-delete-btn'), 'Удалить', deletePaths).onclick = () => confirmDeleteRun(currentRun());
    runIcon($('bench-new-btn'), 'Запустить', ['M7 4l13 8-13 8z']);
    runIcon($('bench-rerun-btn'), 'Повторить', repeatPaths).addEventListener('click', () => {
      const r = currentRun();
      if (!r) return;
      startRealRun({
        ...repeatSettings(r), profile_id: r.profile_id || '',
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

    const noteInput = $('bench-create-note');
    noteInput.addEventListener('input', () => {
      if (noteInput.value.trim()) noteInput.dataset.edited = 'true';
      else delete noteInput.dataset.edited;
    });
    const saveProfile = $('bench-create-save-profile');
    saveProfile.addEventListener('click', () => setOn(saveProfile, !isOn(saveProfile)));
    $('bench-hle').addEventListener('change', e => {
      const choice = $('bench-create-suites').querySelector('[data-hle]');
      if (choice) {
        choice.value = e.target.value;
        choice.previousElementSibling.title = tr(suiteDef(choice.value).desc);
        updateCreateSummary();
      }
    });
    $('bench-judge').onclick = async () => {
      try {
        const {packs} = await bridge().api(packRoute);
        const item = packs.find(p => p.key === 'hle');
        if (!item?.installed) throw Error(tr('Набор не установлен'));
        if (createDlg.open) await openPack(item);
      } catch (err) { bridge().showError(err); }
    };
    $('bench-size').addEventListener('change', updateCreateSummary);
    $('bench-count').addEventListener('input', updateCreateSummary);
    $('bench-repeats').addEventListener('change', updateCreateSummary);
    $('bench-create-preset').addEventListener('change', event => {
      const preset = event.target.value;
      if (!preset) return;
      const list = $('bench-create-suites');
      for (const control of list.querySelectorAll('[role=switch]')) {
        setOn(control, preset === 'all' || control.dataset.cat === preset);
      }
      const first = list.querySelector('[aria-checked=true]')?.closest('[role=group]');
      if (first && list.scrollHeight > list.clientHeight) {
        list.scrollTop += first.getBoundingClientRect().top - list.getBoundingClientRect().top - list.clientTop;
      }
      updateCreateSummary();
    });

    $('bench-create-start')?.addEventListener('click', () => {
      const note = noteInput.dataset.edited ? noteInput.value.trim() : '';
      const models = selectedIDs($('bench-create-participants'));
      // Grouping for display must not change execution order.
      const selected = new Set(selectedIDs($('bench-create-suites')));
      const benches = state.catalog.filter(b => selected.has(b.id)).map(b => b.id);
      if (!models.length || !benches.length) return;
      const profileName = note || noteInput.dataset.suggestion;
      createDlg?.close();
      startRealRun({
        profile_name: profileName,
        note,
        save_profile: isOn(saveProfile),
        participant_ids: models,
        benchmark_ids: benches,
        ...(!$('bench-judge-field').hidden ? {judge_id:state.judgeID} : {}),
        ...(!$('bench-steps-field').hidden ? {max_steps:Number($('bench-steps').value)} : {}),
        ...(hasDatasets() ? {task_limit:sizeLimit(), repeats:Number($('bench-repeats').value)} : {}),
      });
    });
  }

  if (window.kotelWindowReady) window.kotelWindowReady.then(init);
  else if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', init);
  else init();
})();
