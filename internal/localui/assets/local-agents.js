(() => {
  'use strict';

  const $ = (id) => document.getElementById(id);
  const state = { endpoints: [], agents: [], loaded: false };

  function bridge() {
    return window.__kotelLocalAPI || null;
  }

  function setStatus(el, text, isErr) {
    if (!el) return;
    el.textContent = text || '';
    el.classList.toggle('am-bad', Boolean(isErr));
    el.classList.toggle('am-muted', !isErr);
  }

  function makeID(prefix) {
    const rand = Math.random().toString(36).slice(2, 10);
    return prefix + '-' + Date.now().toString(36) + '-' + rand;
  }

  function engineLabel(engine) {
    switch (engine) {
      case 'llama.cpp': return 'llama.cpp';
      case 'qwen4_fast': return 'qwen4_fast';
      case 'strata': return 'Strata';
      case 'ollama': return 'Ollama';
      default: return 'OpenAI API';
    }
  }

  function effortLabel(effort) {
    switch (effort) {
      case 'low': return 'Low';
      case 'high': return 'High';
      default: return 'Medium';
    }
  }

  function makeIconBtn(label, sourceId, onClick) {
    const btn = document.createElement('button');
    btn.type = 'button';
    btn.className = 'am-icon-btn am-card-icon';
    btn.setAttribute('aria-label', label);
    btn.title = label;
    const srcSvg = $(sourceId)?.querySelector('svg');
    if (srcSvg) {
      btn.append(srcSvg.cloneNode(true));
    } else {
      btn.textContent = label;
    }
    btn.addEventListener('click', onClick);
    return btn;
  }

  function clearRosterCards(roster) {
    for (const old of Array.from(roster.querySelectorAll(':scope > .am-agent-card'))) {
      old.remove();
    }
  }

  function render() {
    const epList = $('local-endpoints-roster');
    const agList = $('local-agents-roster');
    if (!epList || !agList) return;

    clearRosterCards(epList);
    if (!state.endpoints.length) {
      const card = document.createElement('article');
      card.className = 'am-card am-agent-card';
      const head = document.createElement('div');
      head.className = 'am-agent-head';
      const details = document.createElement('div');
      details.className = 'am-access-text';
      const note = document.createElement('p');
      note.className = 'am-access-note';
      note.textContent = 'Подключений пока нет. Нажмите «Подключить сервер», чтобы добавить локальную или удалённую модель.';
      details.append(note);
      head.append(details);
      card.append(head);
      epList.append(card);
    } else {
      for (const ep of state.endpoints) {
        const card = document.createElement('article');
        card.className = 'am-card am-agent-card';
        const head = document.createElement('div');
        head.className = 'am-agent-head';

        const details = document.createElement('div');
        details.className = 'am-access-text';
        const heading = document.createElement('h4');
        heading.className = 'am-provider-heading';
        const titleSpan = document.createElement('span');
        titleSpan.textContent = ep.name || ep.base_url;
        heading.append(titleSpan);
        const note = document.createElement('p');
        note.className = 'am-access-note';
        note.textContent = [engineLabel(ep.engine), ep.model || 'Модель не указана', ep.base_url].join(', ');
        details.append(heading, note);

        const controls = document.createElement('div');
        controls.className = 'am-agent-roster-actions';
        const delBtn = makeIconBtn('Удалить', 'archive-clear', () => deleteEndpoint(ep));
        const gearBtn = makeIconBtn('Настройки', 'settings-open', () => openEndpointDialog(ep));
        gearBtn.setAttribute('aria-haspopup', 'dialog');
        controls.append(delBtn, gearBtn);

        head.append(details, controls);
        card.append(head);
        epList.append(card);
      }
    }

    clearRosterCards(agList);
    const epByID = new Map(state.endpoints.map((e) => [e.id, e]));
    if (!state.agents.length) {
      const card = document.createElement('article');
      card.className = 'am-card am-agent-card';
      const head = document.createElement('div');
      head.className = 'am-agent-head';
      const details = document.createElement('div');
      details.className = 'am-access-text';
      const note = document.createElement('p');
      note.className = 'am-access-note';
      note.textContent = 'Локальных агентов пока нет. Добавьте агента, чтобы выбирать его при создании задачи.';
      details.append(note);
      head.append(details);
      card.append(head);
      agList.append(card);
    } else {
      for (const ag of state.agents) {
        const enabled = ag.enabled !== false;
        const card = document.createElement('article');
        card.className = 'am-card am-agent-card' + (enabled ? '' : ' am-agent-off');
        const head = document.createElement('div');
        head.className = 'am-agent-head';

        const details = document.createElement('div');
        details.className = 'am-access-text';
        const heading = document.createElement('h4');
        heading.className = 'am-provider-heading';
        const titleSpan = document.createElement('span');
        titleSpan.textContent = ag.name || ag.id;
        heading.append(titleSpan);
        const ep = epByID.get(ag.endpoint_id);
        const note = document.createElement('p');
        note.className = 'am-access-note';
        note.textContent = [
          ep ? (ep.name || ep.base_url) : 'Сервер не найден',
          effortLabel(ag.effort),
          ag.read_only ? 'Только чтение' : 'Разработка',
        ].join(', ');
        details.append(heading, note);

        const controls = document.createElement('div');
        controls.className = 'am-agent-roster-actions';
        const delBtn = makeIconBtn('Удалить', 'archive-clear', () => deleteAgent(ag));
        const sw = document.createElement('button');
        sw.type = 'button';
        sw.className = 'am-switch';
        sw.setAttribute('role', 'switch');
        sw.setAttribute('aria-checked', String(enabled));
        sw.setAttribute('aria-label', (ag.name || ag.id) + ': включён');
        sw.title = enabled ? 'Агент включён' : 'Агент выключен';
        sw.addEventListener('click', () => {
          ag.enabled = !enabled;
          render();
        });
        const gearBtn = makeIconBtn('Настройки', 'settings-open', () => openAgentDialog(ag));
        gearBtn.setAttribute('aria-haspopup', 'dialog');
        controls.append(delBtn, sw, gearBtn);

        head.append(details, controls);
        card.append(head);
        agList.append(card);
      }
    }

    const addAgentBtn = $('local-agent-add');
    if (addAgentBtn) {
      addAgentBtn.disabled = state.endpoints.length === 0;
      addAgentBtn.title = state.endpoints.length === 0 ? 'Сначала подключите хотя бы один сервер модели' : '';
    }
  }

  async function refresh() {
    const b = bridge();
    if (!b) return;
    try {
      const res = await b.api('/api/local-agents', 5000);
      if (res && res.ok && res.result) {
        state.endpoints = Array.isArray(res.result.endpoints) ? res.result.endpoints : [];
        state.agents = Array.isArray(res.result.agents) ? res.result.agents : [];
        state.loaded = true;
        render();
      }
    } catch (_) {
      // Older background client or unavailable supervisor; keep quiet until explicit action.
    }
  }

  function readEndpointForm() {
    const id = ($('local-ep-id').value || '').trim() || makeID('ep');
    return {
      id,
      name: ($('local-ep-name').value || '').trim(),
      engine: $('local-ep-engine').value || 'llama.cpp',
      base_url: ($('local-ep-url').value || '').trim(),
      api_key: ($('local-ep-key').value || '').trim(),
      model: ($('local-ep-model').value || '').trim(),
      context_window: parseInt($('local-ep-ctx').value, 10) || 32768,
      memory_mode: $('local-ep-mem').value || 'vram',
      allow_text_tool_calls: Boolean($('local-ep-text-tools').checked),
    };
  }

  function openEndpointDialog(ep) {
    const dlg = $('local-endpoint-dialog');
    if (!dlg) return;
    $('local-endpoint-title').textContent = ep ? 'Настроить сервер модели' : 'Подключить сервер модели';
    $('local-ep-id').value = ep ? ep.id : '';
    $('local-ep-name').value = ep ? (ep.name || '') : '';
    $('local-ep-engine').value = ep ? (ep.engine || 'llama.cpp') : 'llama.cpp';
    $('local-ep-url').value = ep ? (ep.base_url || '') : 'http://127.0.0.1:8080';
    $('local-ep-key').value = '';
    $('local-ep-key').placeholder = ep && ep.has_api_key ? 'Ключ сохранён (введите новый для замены)' : 'Оставьте пустым для локального сервера';
    $('local-ep-model').value = ep ? (ep.model || '') : '';
    $('local-ep-ctx').value = ep && ep.context_window ? String(ep.context_window) : '32768';
    $('local-ep-mem').value = ep && ep.memory_mode ? ep.memory_mode : 'vram';
    $('local-ep-text-tools').checked = Boolean(ep && ep.allow_text_tool_calls);
    setStatus($('local-ep-status'), '', false);
    dlg.showModal();
  }

  async function probeEndpoint() {
    const b = bridge();
    if (!b) return;
    const status = $('local-ep-status');
    const ep = readEndpointForm();
    if (!ep.base_url) {
      setStatus(status, 'Укажите адрес API.', true);
      return;
    }
    setStatus(status, 'Проверяем связь и вызов инструментов…', false);
    try {
      const res = await b.postAPI('/api/local-endpoint-probe', ep, 22000);
      const r = res.result || {};
      if (r.selected_model && !$('local-ep-model').value.trim()) {
        $('local-ep-model').value = r.selected_model;
      }
      if (r.ok) {
        const parts = ['Подключение и инструменты работают'];
        if (r.ttft_ms) parts.push('TTFT ' + r.ttft_ms + ' мс');
        if (r.tokens_per_sec) parts.push(r.tokens_per_sec.toFixed(1) + ' tok/s');
        setStatus(status, parts.join(', '), false);
      } else {
        setStatus(status, r.error || 'Проверка не пройдена', true);
      }
    } catch (err) {
      setStatus(status, err.message || 'Ошибка проверки', true);
    }
  }

  async function benchmarkEndpoint() {
    const b = bridge();
    if (!b) return;
    const status = $('local-ep-status');
    const ep = readEndpointForm();
    if (!ep.base_url) {
      setStatus(status, 'Укажите адрес API.', true);
      return;
    }
    setStatus(status, 'Выполняем замер скорости и мини-задачу с инструментами…', false);
    try {
      const res = await b.postAPI('/api/local-endpoint-benchmark', ep, 95000);
      const r = res.result || {};
      if (r.model && !$('local-ep-model').value.trim()) {
        $('local-ep-model').value = r.model;
      }
      if (r.ok) {
        const parts = ['Мини-задача пройдена'];
        if (r.tokens_per_sec) parts.push(r.tokens_per_sec.toFixed(1) + ' tok/s');
        if (r.ttft_ms) {
          parts.push(r.warm_ttft_ms ? ('TTFT ' + r.ttft_ms + ' -> ' + r.warm_ttft_ms + ' мс') : ('TTFT ' + r.ttft_ms + ' мс'));
        }
        if (r.cache_hit_percent) parts.push('KV-кэш ' + Math.round(r.cache_hit_percent) + '%');
        if (r.task_duration_ms) parts.push((r.task_duration_ms / 1000).toFixed(1) + ' с');
        setStatus(status, parts.join(', '), false);
      } else {
        setStatus(status, r.error || 'Замер не пройден', true);
      }
    } catch (err) {
      setStatus(status, err.message || 'Ошибка замера', true);
    }
  }

  async function saveEndpoint() {
    const b = bridge();
    if (!b) return;
    const status = $('local-ep-status');
    const ep = readEndpointForm();
    if (!ep.name) ep.name = ep.model || ep.base_url;
    if (!ep.base_url) {
      setStatus(status, 'Укажите адрес API.', true);
      return;
    }
    setStatus(status, 'Сохраняем…', false);
    try {
      const res = await b.postAPI('/api/local-endpoint-save', ep, 6000);
      if (res && res.result) {
        state.endpoints = res.result.endpoints || [];
        state.agents = res.result.agents || [];
        render();
      }
      $('local-endpoint-dialog').close();
      setStatus($('local-agents-status'), 'Подключение сохранено.', false);
    } catch (err) {
      setStatus(status, err.message || 'Не удалось сохранить подключение', true);
    }
  }

  async function deleteEndpoint(ep) {
    const b = bridge();
    if (!b) return;
    try {
      const res = await b.postAPI('/api/local-endpoint-delete', { id: ep.id }, 6000);
      if (res && res.result) {
        state.endpoints = res.result.endpoints || [];
        state.agents = res.result.agents || [];
        render();
      }
      setStatus($('local-agents-status'), 'Подключение удалено.', false);
    } catch (err) {
      setStatus($('local-agents-status'), err.message || 'Не удалось удалить подключение', true);
    }
  }

  function openAgentDialog(ag) {
    const dlg = $('local-agent-dialog');
    if (!dlg) return;
    const select = $('local-ag-ep');
    select.textContent = '';
    for (const ep of state.endpoints) {
      const opt = document.createElement('option');
      opt.value = ep.id;
      opt.textContent = ep.name || ep.base_url;
      select.append(opt);
    }
    $('local-agent-title').textContent = ag ? 'Настроить локального агента' : 'Новый локальный агент';
    $('local-ag-id').value = ag ? ag.id : '';
    $('local-ag-name').value = ag ? (ag.name || '') : '';
    if (ag && ag.endpoint_id) select.value = ag.endpoint_id;
    $('local-ag-effort').value = ag && ag.effort ? ag.effort : 'medium';
    $('local-ag-mode').value = ag && ag.read_only ? 'ro' : 'rw';
    $('local-ag-instructions').value = ag ? (ag.instructions || '') : '';
    setStatus($('local-ag-status'), '', false);
    dlg.showModal();
  }

  async function saveAgent() {
    const b = bridge();
    if (!b) return;
    const status = $('local-ag-status');
    const name = ($('local-ag-name').value || '').trim();
    const endpointID = $('local-ag-ep').value || '';
    if (!name) {
      setStatus(status, 'Укажите имя агента.', true);
      return;
    }
    if (!endpointID) {
      setStatus(status, 'Выберите подключение к модели.', true);
      return;
    }
    const payload = {
      id: ($('local-ag-id').value || '').trim() || makeID('la'),
      name,
      endpoint_id: endpointID,
      effort: $('local-ag-effort').value || 'medium',
      read_only: $('local-ag-mode').value === 'ro',
      instructions: ($('local-ag-instructions').value || '').trim(),
    };
    setStatus(status, 'Сохраняем…', false);
    try {
      const res = await b.postAPI('/api/local-agent-save', payload, 6000);
      if (res && res.result) {
        state.endpoints = res.result.endpoints || [];
        state.agents = res.result.agents || [];
        render();
      }
      $('local-agent-dialog').close();
      setStatus($('local-agents-status'), 'Локальный агент сохранён.', false);
    } catch (err) {
      setStatus(status, err.message || 'Не удалось сохранить агента', true);
    }
  }

  async function deleteAgent(ag) {
    const b = bridge();
    if (!b) return;
    try {
      const res = await b.postAPI('/api/local-agent-delete', { id: ag.id }, 6000);
      if (res && res.result) {
        state.endpoints = res.result.endpoints || [];
        state.agents = res.result.agents || [];
        render();
      }
      setStatus($('local-agents-status'), 'Локальный агент удалён.', false);
    } catch (err) {
      setStatus($('local-agents-status'), err.message || 'Не удалось удалить агента', true);
    }
  }

  function init() {
    if (!$('local-agents-section')) return;
    $('local-endpoint-add')?.addEventListener('click', () => openEndpointDialog(null));
    $('local-endpoint-close')?.addEventListener('click', () => $('local-endpoint-dialog')?.close());
    $('local-ep-probe')?.addEventListener('click', probeEndpoint);
    $('local-ep-bench')?.addEventListener('click', benchmarkEndpoint);
    $('local-ep-save')?.addEventListener('click', saveEndpoint);

    $('local-agent-add')?.addEventListener('click', () => openAgentDialog(null));
    $('local-agent-close')?.addEventListener('click', () => $('local-agent-dialog')?.close());
    $('local-ag-cancel')?.addEventListener('click', () => $('local-agent-dialog')?.close());
    $('local-ag-save')?.addEventListener('click', saveAgent);

    // Refresh whenever the user switches to the Agents settings tab.
    document.addEventListener('click', (ev) => {
      const tab = ev.target && ev.target.closest && ev.target.closest('[data-tab="agents"]');
      if (tab) refresh();
    });
    setTimeout(refresh, 400);
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', init);
  } else {
    init();
  }
})();
