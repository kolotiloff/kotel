(() => {
  'use strict';

  const $ = (id) => document.getElementById(id);
  const state = { engines: [], endpoints: [], network_models: [], saved_bindings: [], agents: [], loaded: false, unavailable: false };
  let harnesses=[], harnessBusy='';
  const busyEndpoints = new Map();
  const confirmedModels = new Map();
  const checkingEndpoints = new Set();
  const busyEngines = new Set();
  let enginePollTimer = null;
  let pendingVersionSync = false;
  let refreshGeneration=0, polling=false;
  const activeRows=new Map();
  let dialogMode = 'managed';

  function syncDownloadPoll() {
    const active = busyEngines.size || (harnessBusy && harnessBusy !== 'check') ||
      [...state.engines,...harnesses].some(item=>item.state==='downloading');
    if (active && !enginePollTimer) {
      enginePollTimer = setInterval(async () => {
        if (polling) return;
        polling=true;
        try { await refresh(true); } finally { polling=false; }
      }, 500);
    } else if (!active && enginePollTimer) {
      clearInterval(enginePollTimer);
      enginePollTimer = null;
    }
  }

  function downloadTitle(item, isHarness) {
    return (isHarness ? 'Harness' : tr('Движок'))+' '+(item.name || item.id);
  }

  function paintDownload(item, note, button) {
    const b=bridge(), name=item.name || item.id;
    const phase=item.download_phase || (item.state==='downloading'?'downloading':'preparing');
    b.downloadNote(note,true,item.downloaded_bytes,item.total_bytes,tr('Загрузка')+' '+name,'',phase);
    note.title=note.textContent;
    const canCancel=item.download_id && !['cancelling','publishing'].includes(phase);
    b.downloadActionIcon(button,canCancel?'cancel':'wait',canCancel?tr('Отменить загрузку'):note.textContent,name);
    button.disabled=!canCancel;
    button.onclick=canCancel?async()=>{
      button.disabled=true;
      try { await b.postAPI('/api/component-cancel',{id:item.id,download_id:item.download_id}); }
      catch (err) { b.showError(err); }
      await refresh(true);
    }:null;
  }

  function downloadButton(item,isHarness,note) {
    const button=document.createElement('button');
    button.type='button';
    button.className='am-icon-btn am-card-icon';
    activeRows.set(item.id,{isHarness,note,button,item});
    paintDownload(item,note,button);
    return button;
  }

  // A full roster can arrive between progress ticks. Keep a focused cancel
  // action mounted only while its row still represents the same transfer.
  function retainDownloads(list,items,isHarness) {
    const retained=new Set();
    for (const [id,entry] of activeRows) {
      if (entry.isHarness!==isHarness) continue;
      const index=items.findIndex(item=>item.id===id);
      const item=items[index], old=entry.item;
      if (item?.state==='downloading' && item.download_id && item.download_id===old.download_id &&
          item.name===old.name && item.description===old.description && list.children[index]?.contains(entry.button)) {
        retained.add(list.children[index]);
        entry.item=item;
        paintDownload(item,entry.note,entry.button);
      } else {
        activeRows.delete(id);
      }
    }
    for (const row of Array.from(list.children)) if (!retained.has(row)) row.remove();
  }

  // Keep the arrow and cancel target mounted while byte counts advance.
  function paintProgress(result) {
    const rows = result.downloads
      ? Object.entries(result.downloads).map(([id,progress])=>({id,state:'downloading',...progress}))
      : [...(result.engines||[]),...(result.harnesses||[])].filter(i=>i.state==='downloading');
    if (!rows.length || rows.length!==activeRows.size || rows.some(i=>!activeRows.has(i.id))) return false;
    for (const item of rows) {
      const {isHarness,note,button}=activeRows.get(item.id);
      const prior=(isHarness?harnesses:state.engines).find(i=>i.id===item.id);
      if (!prior || (prior.download_id && prior.download_id!==item.download_id)) return false;
      // A compact snapshot omits zero counts. Never keep the previous phase's bytes.
      const next={...prior,downloaded_bytes:0,total_bytes:0,...item};
      paintDownload(next,note,button);
      Object.assign(prior,next);
    }
    return true;
  }

  async function installComponent(item,isHarness) {
    const b=bridge(), id=item.id, title=downloadTitle(item,isHarness);
    if (!b || busyEngines.has(id) || (isHarness && harnessBusy)) return;
    if (isHarness) harnessBusy=id;
    else busyEngines.add(id);
    ++refreshGeneration;
    syncDownloadPoll();
    render();
    try {
      const {result}=await b.postAPI(isHarness?'/api/harness-install':'/api/local-engine-install',{id},isHarness?370000:1200000);
      if (isHarness) harnesses=result;
      else if (result) applyState(result);
      const installed=(isHarness?harnesses:state.engines).find(i=>i.id===id);
      if (installed?.state==='installed') b.downloadNotice(id,title,'',installed.version);
      else b.showError(Error(tr('Ответ не получен, результат неизвестен. Проверьте состояние, прежде чем повторять.')));
    } catch (err) {
      if (err.message!=='Загрузка отменена') b.downloadNotice(id,title,tr(err.message));
    } finally {
      ++refreshGeneration;
      if (isHarness) harnessBusy='';
      else busyEngines.delete(id);
      const current=(isHarness?harnesses:state.engines).find(i=>i.id===id);
      if (current?.state==='downloading') {
        current.state=current.version?'installed':'not_installed';
        delete current.download_id;
        delete current.download_phase;
      }
      render();
      syncDownloadPoll();
      await refresh();
    }
  }

  function bridge() {
    return window.__kotelLocalAPI || null;
  }

  function markInvalid(el) {
    if (!el) return;
    const target = (el.tagName === 'SELECT' && el.nextElementSibling && el.nextElementSibling.classList.contains('am-select-trigger'))
      ? el.nextElementSibling
      : el;
    target.classList.add('am-field-invalid');
    target.focus();
    const clear = () => target.classList.remove('am-field-invalid');
    el.addEventListener('input', clear, { once: true });
    el.addEventListener('change', clear, { once: true });
    if (target !== el) target.addEventListener('click', clear, { once: true });
  }

  function clearInvalid(container) {
    if (!container) return;
    container.querySelectorAll('.am-field-invalid').forEach((n) => n.classList.remove('am-field-invalid'));
  }

  function makeID(prefix) {
    const rand = Math.random().toString(36).slice(2, 10);
    return prefix + '-' + Date.now().toString(36) + '-' + rand;
  }

  const networkID = nm => 'net:' + nm.computer + ':' + nm.id;
  const networkName = nm => (nm.name || nm.model || nm.id) + ' (' + (nm.computer_name || nm.computer) + ')';
  const sharedModel = nm => bridge().sharedModel(nm);
  function agentEndpoint(id) {
    const network = state.network_models.find(nm => networkID(nm) === id && sharedModel(nm));
    if (network) return {name: networkName(network), reasoning_levels: network.reasoning_levels};
    return state.endpoints.find(item => item.id === id) || state.saved_bindings.find(item => item.id === id);
  }

  function syncAgentOptions() {
    const builtin = $('local-ag-harness').value === 'kotel';
    $('local-harness-note').hidden = builtin;
    for (const row of $('local-agent-dialog').querySelectorAll('[data-kotel-harness]')) row.hidden = !builtin;
    const select = $('local-ag-level');
    const selected = $('local-ag-ep').value;
    const ep = agentEndpoint(selected);
    const levels = (ep?.reasoning_levels || '').split(',').map(s => s.trim()).filter(Boolean);
    const previous = select.dataset.endpoint === selected ? select.value : '';
    select.dataset.endpoint = selected;
    select.replaceChildren(new Option(tr('По умолчанию сервера'), ''));
    for (const id of levels) select.append(new Option(id === 'xhigh' ? 'Extra High' : id.charAt(0).toUpperCase() + id.slice(1), id));
    if (levels.includes(previous)) select.value = previous;
    $('local-ag-level-row').hidden = !builtin || !levels.length;
    bridge()?.syncSelects?.();
  }

  const fileBaseName = path => bridge().fileBaseName(path);

  function makeSVG(paths) {
    const ns = 'http://www.w3.org/2000/svg';
    const svg = document.createElementNS(ns, 'svg');
    svg.setAttribute('viewBox', '0 0 24 24');
    svg.setAttribute('aria-hidden', 'true');
    for (const d of paths) {
      const p = document.createElementNS(ns, 'path');
      p.setAttribute('d', d);
      svg.append(p);
    }
    return svg;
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
    for (const old of Array.from(roster.querySelectorAll(':scope > .am-agent-card, :scope > .am-local-group-title'))) {
      old.remove();
    }
  }

  // The command reply can arrive before the broker's next presence report.
  // Bridge only that gap. Never retry the command or keep an offline model online.
  function forgetConfirmation(key) {
    clearTimeout(confirmedModels.get(key)?.timer);
    confirmedModels.delete(key);
  }

  function reconcileNetworkModels(models) {
    for (const [key, confirmed] of confirmedModels) {
      const model = models.find(item => networkID(item) === key);
      if (!model?.online || model.mode !== 'managed' || model.state === confirmed.state || model.state === 'error') {
        forgetConfirmation(key);
      } else {
        model.state = confirmed.state;
        model.auto_load_blocked = confirmed.state === 'unloaded';
      }
    }
    return models;
  }

  function applyState(result) {
    if (!result) return;
    if (Array.isArray(result.harnesses)) harnesses = result.harnesses.map(item => {
      const prior = item.state!=='downloading' && harnesses.find(h => h.id === item.id && h.version === item.version && h.state!=='downloading');
      return prior || item;
    });
    if (Array.isArray(result.engines)) state.engines = result.engines;
    if (Array.isArray(result.endpoints)) state.endpoints = result.endpoints;
    state.network_models = reconcileNetworkModels(result.network_models || []);
    state.saved_bindings = result.saved_bindings || [];
    if (Array.isArray(result.agents)) state.agents = result.agents;
    state.loaded = true;
    state.unavailable = false;
    bridge()?.setLocalAgentNames?.(state.agents, state.endpoints, state.network_models);
    syncDownloadPoll();
    render();
  }

  function renderEngines() {
    const list = $('local-engines-list');
    if (!list) return;
    const engines = state.engines || [];
    retainDownloads(list,engines,false);
    if (!engines.length) {
      const row = document.createElement('div');
      row.className = 'am-setting-row';
      const details = document.createElement('div');
      details.className = 'am-access-text';
      const note = document.createElement('p');
      note.className = 'am-access-note';
      note.textContent = state.unavailable
        ? 'Фоновый клиент ещё старой версии — обновите и перезапустите Котёл, чтобы появились движки.'
        : 'Проверяем доступные движки…';
      details.append(note);
      row.append(details);
      list.append(row);
      return;
    }

    for (const [index,eng] of engines.entries()) {
      if (activeRows.has(eng.id)) continue;
      const row = document.createElement('div');
      row.className = 'am-setting-row';

      const details = document.createElement('div');
      details.className = 'am-access-text am-voice-model-details';
      const title = document.createElement('p');
      title.className = 'am-access-title';
      title.textContent = eng.name || eng.id;
      if (eng.description) {
        const desc = document.createElement('span');
        desc.className = 'am-muted';
        desc.textContent = ' — ' + eng.description;
        title.append(desc);
      }
      const note = document.createElement('p');
      note.className = 'am-access-note';
      const downloading = eng.state === 'downloading' || busyEngines.has(eng.id);
      if (downloading) {
        note.textContent = tr('Подготовка…');
      } else if (eng.state === 'installed') {
        if (eng.update_available && eng.latest_version) {
          note.textContent = 'Доступно обновление: ' + eng.latest_version + (eng.version ? ' (сейчас ' + eng.version + ')' : '');
        } else {
          const base = eng.managed ? 'Установлен' : 'Найден на компьютере';
          note.textContent = eng.version ? (base + ', ' + eng.version) : base;
          if (eng.update_state === 'current') note.textContent += ', последняя версия';
          if (eng.update_state === 'newer') note.textContent += ', установленная версия новее';
          if (eng.update_state === 'unknown') note.textContent += eng.latest_version ? ', доступная версия ' + eng.latest_version : ', не удалось проверить обновления';
        }
      } else {
        note.textContent = 'Не установлен';
      }
      details.append(title, note);

      const actions = document.createElement('div');
      actions.className = 'am-agent-roster-actions';
      if (downloading) {
        actions.append(downloadButton(eng,false,note));
      } else if (eng.state === 'installed' && eng.managed) {
        if (eng.can_install && eng.update_available) {
          const updBtn = document.createElement('button');
          updBtn.type = 'button';
          updBtn.className = 'am-icon-btn am-card-icon';
          updBtn.setAttribute('aria-label', 'Обновить ' + (eng.name || eng.id));
          updBtn.title = eng.latest_version ? ('Обновить до ' + eng.latest_version) : 'Обновить';
          updBtn.append(makeSVG(['M12 3v12m-5-5 5 5 5-5M3 15v4a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-4']));
          updBtn.addEventListener('click', () => installComponent(eng,false));
          actions.append(updBtn);
        }
        const delBtn = document.createElement('button');
        delBtn.type = 'button';
        delBtn.className = 'am-icon-btn am-card-icon';
        delBtn.setAttribute('aria-label', 'Удалить ' + (eng.name || eng.id));
        delBtn.title = 'Удалить';
        const trashSvg = $('archive-clear')?.querySelector('svg');
        if (trashSvg) delBtn.append(trashSvg.cloneNode(true));
        delBtn.addEventListener('click', () => uninstallEngine(eng));
        actions.append(delBtn);
      } else if (eng.state === 'installed') {
        const okBtn = document.createElement('button');
        okBtn.type = 'button';
        okBtn.className = 'am-icon-btn am-card-icon';
        okBtn.disabled = true;
        okBtn.setAttribute('aria-label', 'Установлен на компьютере');
        okBtn.title = eng.path || 'Найден на компьютере';
        okBtn.append(makeSVG(['M5 12.5l4.5 4.5L19 7.5']));
        actions.append(okBtn);
      } else if (eng.can_install) {
        const dlBtn = document.createElement('button');
        dlBtn.type = 'button';
        dlBtn.className = 'am-icon-btn am-card-icon';
        dlBtn.setAttribute('aria-label', 'Загрузить ' + (eng.name || eng.id));
        dlBtn.title = 'Загрузить';
        dlBtn.append(makeSVG(['M12 3v12m-5-5 5 5 5-5M3 15v4a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-4']));
        dlBtn.addEventListener('click', () => installComponent(eng,false));
        actions.append(dlBtn);
      } else {
        const linkBtn = document.createElement('button');
        linkBtn.type = 'button';
        linkBtn.className = 'am-icon-btn am-card-icon';
        linkBtn.setAttribute('aria-label', 'Открыть страницу загрузки ' + (eng.name || eng.id));
        linkBtn.title = 'Открыть страницу загрузки';
        linkBtn.append(makeSVG(['M14 4h6v6', 'M10 14 20 4', 'M18 13v5a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h5']));
        linkBtn.addEventListener('click', () => {
          if (eng.download_url) window.open(eng.download_url, '_blank', 'noopener');
        });
        actions.append(linkBtn);
      }

      row.append(details, actions);
      list.insertBefore(row,list.children[index] || null);
    }
  }

  function modelSwitchTitle(busy, checked, computer) {
    if (busy) return checked ? 'Идёт загрузка модели…' : 'Идёт выгрузка модели…';
    if (computer) return (checked ? tr('Выгрузить модель на ') : tr('Загрузить модель на ')) + computer;
    return checked ? tr('Выгрузить модель') : tr('Загрузить модель в память');
  }

  async function checkHarnessUpdates() {
    if (harnessBusy) return;
    harnessBusy='check';
    renderHarnesses();
    try {
      const response=await bridge().postAPI('/api/harness-check-updates',{},20000);
      harnesses=response.result;
    } catch (err) { bridge()?.showError?.(err); }
    finally { harnessBusy=''; renderHarnesses(); syncDownloadPoll(); }
  }

  function renderHarnesses() {
    const list = $('local-harness-list');
    if (!list) return;
    retainDownloads(list,harnesses,true);
    $('local-harness-roster').hidden = !harnesses.length;
    const busy = Boolean(harnessBusy) || harnesses.some(item=>item.state==='downloading');
    $('local-harness-check-updates').disabled = busy;
    for (const [index,h] of harnesses.entries()) {
      if (activeRows.has(h.id)) continue;
      const row = document.createElement('div');
      row.className = 'am-setting-row';
      const details = document.createElement('div');
      details.className = 'am-access-text am-voice-model-details';
      const title = document.createElement('p');
      title.className = 'am-access-title';
      title.textContent = h.name;
      const note = document.createElement('p');
      note.className = 'am-access-note';
      const text = {builtin:'Обновляется вместе с Котлом', installed:'Установлен', not_installed:'При необходимости Котёл установит Node.js и npm для себя',
        current:'Последняя версия', newer:'Установленная версия новее', unknown:'Не удалось проверить обновления', available:'Доступно обновление'};
      note.textContent = (harnessBusy === 'check' && h.version && h.id !== 'kotel') ? tr('Проверяем обновления…') :
        tr(text[h.state] || '') + (h.version && h.state !== 'builtin' ? ' ' + h.version : '') + (h.state === 'available' ? ' → ' + h.latest_version : '');
      note.title = note.textContent;
      details.append(title,note);
      const actions = document.createElement('div');
      actions.className = 'am-agent-roster-actions';
      row.append(details,actions);
      if (harnessBusy===h.id || h.state==='downloading') {
        actions.append(downloadButton(h,true,note));
      } else if (h.state === 'available' || h.state === 'not_installed') {
        const button = document.createElement('button');
        button.type = 'button';
        button.className = 'am-icon-btn am-card-icon';
        button.title = (h.version ? tr('Обновить') : tr('Установить')) + ' ' + h.name;
        button.setAttribute('aria-label',button.title);
        button.disabled = busy;
        button.append(makeSVG(['M12 3v12m-5-5 5 5 5-5M3 15v4a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-4']));
        button.addEventListener('click',()=>installComponent(h,true));
        actions.append(button);
      }
      if (h.id !== 'kotel' && h.version && h.state !== 'downloading') {
        const button = makeIconBtn(tr('Удалить') + ' ' + h.name, 'archive-clear', () => {
          const b = bridge();
          b.askConfirm(tr('Удалить') + ' ' + h.name + '?',
            tr('Настройки агентов сохранятся. Для новых задач понадобится повторная установка.'), tr('Удалить'), async () => {
              if (harnessBusy) throw Error(tr('Дождитесь окончания операции'));
              harnessBusy = 'remove';
              ++refreshGeneration;
              try {
                const {result} = await b.postAPI('/api/harness-uninstall', {id:h.id}, 20000);
                if (!Array.isArray(result)) throw Error(tr('Ответ не получен, результат неизвестен. Проверьте состояние, прежде чем повторять.'));
                harnesses = result;
              } finally {
                harnessBusy = '';
                ++refreshGeneration;
                render();
              }
            });
        });
        button.disabled = busy;
        actions.append(button);
      }
      list.insertBefore(row,list.children[index] || null);
    }
  }

  function appendModelDetails(container, heading, ep, details, local = false) {
    const note = document.createElement('p');
    note.className = 'am-access-note am-local-model-note';
    const engine = bridge().engineLabel(ep.engine);
    // Start prose in parentheses in lowercase, keeping RAM and VRAM intact.
    const placement = bridge().placementLabel(ep, local).replace(/^\p{Lu}(?=\p{Ll})/u, ch => ch.toLowerCase());
    const runtime = placement ? engine + ' (' + placement + ')' : engine;
    note.textContent = [runtime, ...details].join(', ');
    const model = ep.model || fileBaseName(ep.model_path) || ep.name;
    const lines = [note.textContent, bridge().contextLabel(ep)];
    if (model && !/^https?:\/\//i.test(model)) lines.unshift(tr('Модель') + ' — ' + model);
    container.dataset.tooltip = lines.join('\n');
    container.append(heading, note);
  }

  function render() {
    renderEngines();
    renderHarnesses();

    const epList = $('local-endpoints-roster');
    const agList = $('local-agents-roster');
    if (!epList || !agList) return;

    clearRosterCards(epList);
    if (!state.endpoints.length && !state.network_models.length) {
      const card = document.createElement('article');
      card.className = 'am-card am-agent-card';
      const head = document.createElement('div');
      head.className = 'am-agent-head';
      const details = document.createElement('div');
      details.className = 'am-access-text';
      const note = document.createElement('p');
      note.className = 'am-access-note';
      note.textContent = 'Моделей пока нет. Нажмите +, чтобы выбрать файл модели на этом компьютере или подключить внешний сервер.';
      details.append(note);
      head.append(details);
      card.append(head);
      epList.append(card);
    } else {
      for (const ep of state.endpoints) {
        const isManaged = ep.mode === 'managed';
        const isBusy = busyEndpoints.has(ep.id) || ep.runtime_state === 'loading' || ep.runtime_state === 'unloading';
        const isLoaded = ep.runtime_state === 'loaded';
        const switchChecked = busyEndpoints.has(ep.id)
          ? busyEndpoints.get(ep.id)
          : (isLoaded || ep.runtime_state === 'loading');

        const card = document.createElement('article');
        card.className = 'am-card am-agent-card';
        const head = document.createElement('div');
        head.className = 'am-agent-head';

        const details = document.createElement('div');
        details.className = 'am-access-text';
        const heading = document.createElement('h4');
        heading.className = 'am-provider-heading';
        const titleSpan = document.createElement('span');
        titleSpan.textContent = ep.name || fileBaseName(ep.model_path) || ep.model || ep.base_url;
        heading.append(titleSpan);

        const parts = [];
        if (isManaged) {
          if (ep.share_scope === 'all') parts.push(tr('Сеть и команда'));
          else if (ep.share_scope === 'team') parts.push(tr('Команда'));
          else if (ep.share_scope === 'my_network' || ep.shared_with_network) parts.push(tr('Моя сеть'));
        } else if (ep.base_url && ep.base_url !== titleSpan.textContent) {
          parts.push(ep.base_url);
        }
        appendModelDetails(details, heading, ep, parts, true);

        const controls = document.createElement('div');
        controls.className = 'am-agent-roster-actions';
        if (!isManaged || isLoaded) {
          const checking = checkingEndpoints.has(ep.id);
          const checkBtn = document.createElement('button');
          checkBtn.type = 'button';
          checkBtn.className = checking ? 'am-icon-btn am-card-icon am-local-check-spin' : 'am-icon-btn am-card-icon';
          const checkLabel = checking ? 'Проверяем модель…' : 'Проверить скорость и инструменты';
          checkBtn.setAttribute('aria-label', checkLabel);
          checkBtn.title = checkLabel;
          checkBtn.disabled = checking || isBusy;
          checkBtn.append(checking
            ? makeSVG(['M12 2a10 10 0 0 1 10 10'])
            : makeSVG(['M22 12h-4l-3 9L9 3l-3 9H2']));
          checkBtn.addEventListener('click', () => checkEndpoint(ep));
          controls.append(checkBtn);
        }
        const delBtn = makeIconBtn('Удалить', 'archive-clear', () => deleteEndpoint(ep));
        controls.append(delBtn);

        if (isManaged) {
          const sw = document.createElement('button');
          sw.type = 'button';
          sw.className = 'am-switch';
          sw.setAttribute('role', 'switch');
          sw.setAttribute('aria-checked', String(switchChecked));
          sw.setAttribute('aria-label', (ep.name || 'Модель') + ': загружена в память');
          sw.title = modelSwitchTitle(isBusy, switchChecked);
          if (isBusy) sw.disabled = true;
          sw.addEventListener('click', () => toggleManagedModel(ep, !isLoaded));
          controls.append(sw);
        }

        const gearBtn = makeIconBtn('Настройки', 'settings-open', () => openEndpointDialog(ep));
        gearBtn.setAttribute('aria-haspopup', 'dialog');
        controls.append(gearBtn);

        head.append(details, controls);
        card.append(head);
        epList.append(card);
      }
      const byComputer = new Map();
      for (const nm of state.network_models) {
        const compLabel = nm.computer_name || nm.computer || 'Другой ПК';
        if (!byComputer.has(compLabel)) byComputer.set(compLabel, []);
        byComputer.get(compLabel).push(nm);
      }
      for (const [compLabel, items] of byComputer) {
        for (const nm of items) {
          const key = networkID(nm);
          const isBusy = busyEndpoints.has(key) || nm.state === 'loading' || nm.state === 'unloading';
          const isLoaded = nm.state === 'loaded';
          const switchChecked = busyEndpoints.has(key)
            ? busyEndpoints.get(key)
            : (isLoaded || nm.state === 'loading');
          const isManaged = nm.mode === 'managed';

          const card = document.createElement('article');
          card.className = 'am-card am-agent-card';
          const head = document.createElement('div');
          head.className = 'am-agent-head';

          const details = document.createElement('div');
          details.className = 'am-access-text';
          const heading = document.createElement('h4');
          heading.className = 'am-provider-heading';
          const compSpan = document.createElement('span');
          compSpan.className = 'am-muted';
          compSpan.textContent = compLabel + ',';
          const titleSpan = document.createElement('span');
          titleSpan.textContent = nm.name || nm.model || nm.id;
          heading.append(compSpan, titleSpan);

        const parts = [];
        if (!nm.online) parts.push('Не в сети');
        if (nm.active_tasks > 0) parts.push('Активных задач: ' + nm.active_tasks);
        if (nm.busy_queue > 0) parts.push('В очереди: ' + nm.busy_queue);
        appendModelDetails(details, heading, nm, parts);

        const controls = document.createElement('div');
        controls.className = 'am-agent-roster-actions';
        if (isManaged) {
          const sw = document.createElement('button');
          sw.type = 'button';
          sw.className = 'am-switch';
          sw.setAttribute('role', 'switch');
          sw.setAttribute('aria-checked', String(switchChecked));
          sw.setAttribute('aria-label', (nm.name || nm.id) + ' на ' + (nm.computer_name || nm.computer) + ': загружена в память');
          sw.title = modelSwitchTitle(isBusy, switchChecked, nm.computer_name || nm.computer);
          if (isBusy || !nm.online) sw.disabled = true;
          sw.addEventListener('click', () => toggleRemoteNetworkModel(nm, !isLoaded));
          controls.append(sw);
        }
          head.append(details, controls);
          card.append(head);
          epList.append(card);
        }
      }
    }

    clearRosterCards(agList);
    if (!state.agents.length) {
      const card = document.createElement('article');
      card.className = 'am-card am-agent-card';
      const head = document.createElement('div');
      head.className = 'am-agent-head';
      const details = document.createElement('div');
      details.className = 'am-access-text';
      const note = document.createElement('p');
      note.className = 'am-access-note';
      note.textContent = 'Агентов пока нет. Нажмите +, чтобы добавить агента и выбирать его при создании задачи.';
      details.append(note);
      head.append(details);
      card.append(head);
      agList.append(card);
    } else {
      for (const ag of state.agents) {
        const enabled = !ag.disabled;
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
        const ep = agentEndpoint(ag.endpoint_id);
        const note = document.createElement('p');
        note.className = 'am-access-note';
        const model = ag.model || ep?.name || fileBaseName(ep?.model_path) || ep?.model || tr('Модель не найдена');
        note.textContent = [model, bridge().harnessLabel(ag.harness || 'kotel')].join(', ');
        note.title = note.textContent;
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
        sw.addEventListener('click', async () => {
          sw.disabled = true;
          try {
            const res = await bridge().postAPI('/api/local-agent-save', {id: ag.id, disabled: enabled}, 6000);
            if (res?.result) applyState(res.result);
          } catch (err) {
            bridge()?.showError?.(err);
          } finally {
            sw.disabled = false;
          }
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
      const hasSharedNet = state.network_models.some(sharedModel);
      const canAdd = state.endpoints.length > 0 || hasSharedNet;
      addAgentBtn.disabled = !canAdd;
      addAgentBtn.title = !canAdd ? 'Сначала добавьте хотя бы одну модель' : 'Добавить агента';
    }
  }

  async function refresh(progressOnly=false) {
    const generation=progressOnly?refreshGeneration:++refreshGeneration;
    const b = bridge();
    if (!b) return;
    try {
      const res = await b.api(progressOnly?'/api/local-agents?progress=1':'/api/local-agents', 5000);
      if (generation!==refreshGeneration) return;
      if (res && res.ok && res.result) {
        if (progressOnly) {
          if (paintProgress(res.result)) return;
          // A changed set of transfers needs fresh versions and install actions.
          // Older clients already returned the complete roster in this response.
          if (res.result.downloads) return refresh();
        }
        applyState(res.result);
      } else {
        state.unavailable = true;
        render();
      }
    } catch (_) {
      if (generation!==refreshGeneration || progressOnly) return;
      state.unavailable = true;
      render();
    }
  }

  async function checkEngineUpdates() {
    const b = bridge();
    if (!b) return;
    const btn = $('local-engines-check-updates');
    if (btn) btn.disabled = true;
    try {
      const res = await b.postAPI('/api/local-engine-check-updates', {}, 20000);
      if (res && res.result) applyState(res.result);
      if (b.showError) b.showError(null);
    } catch (err) {
      if (b.showError) b.showError(err);
    } finally {
      if (btn) btn.disabled = false;
    }
  }

  async function uninstallEngine(eng) {
    const b = bridge();
    if (!b) return;
    try {
      const res = await b.postAPI('/api/local-engine-uninstall', { id: eng.id }, 10000);
      if (res && res.result) applyState(res.result);
      if (b.showError) b.showError(null);
    } catch (err) {
      if (b.showError) b.showError(err);
      else {
        eng.error = err.message || 'Не удалось удалить движок';
        render();
      }
    }
  }

  async function toggleRemoteNetworkModel(nm, wantLoad) {
    const b = bridge();
    if (!b) return;
    const key = networkID(nm);
    const label = nm.name || nm.model || nm.id;
    busyEndpoints.set(key, wantLoad);
    b.showError?.(null);
    b.showNotice?.((wantLoad ? 'Загрузка модели ' : 'Выгрузка модели ') + label + '…', 'updating');
    render();
    try {
      const route = wantLoad ? '/api/local-model-remote-load' : '/api/local-model-remote-unload';
      const timeout = wantLoad ? 200000 : 55000;
      const {result} = await b.postAPI(route, { computer: nm.computer, model_id: nm.id, force: false }, timeout);
      if (!result?.ok || result.computer !== nm.computer || result.endpoint_id !== nm.id ||
          !(wantLoad ? result.loaded && !result.unloaded : result.unloaded && !result.loaded)) {
        throw Error(tr('Ответ не получен, результат неизвестен. Проверьте состояние, прежде чем повторять.'));
      }
      busyEndpoints.delete(key);
      forgetConfirmation(key);
      const nextState = wantLoad ? 'loaded' : 'unloaded';
      confirmedModels.set(key, {state: nextState, timer: setTimeout(() => {
        confirmedModels.delete(key);
        refresh();
      }, 20000)});
      const model = state.network_models.find(item => networkID(item) === key);
      if (model) {
        model.state = nextState;
        model.auto_load_blocked = !!result.auto_load_blocked;
      }
      b.setLocalAgentNames?.(state.agents, state.endpoints, state.network_models);
      render();
      b.showNotice?.(wantLoad ? ('Модель ' + label + ' загружена') : ('Модель ' + label + ' выгружена, автозагрузка приостановлена'), 'good');
      await refresh();
    } catch (err) {
      busyEndpoints.delete(key);
      b.showNotice?.(null);
      if (b.showError) b.showError(err);
      render();
      refresh();
    } finally {
      if (pendingVersionSync && busyEndpoints.size === 0) {
        pendingVersionSync = false;
        refresh();
      }
    }
  }

  async function toggleManagedModel(ep, wantLoad) {
    const b = bridge();
    if (!b) return;
    const label = ep.name || fileBaseName(ep.model_path) || ep.id;
    busyEndpoints.set(ep.id, wantLoad);
    ep.runtime_error = '';
    b.showError?.(null);
    b.showNotice?.((wantLoad ? 'Загрузка модели ' : 'Выгрузка модели ') + label + '…', 'updating');
    render();
    try {
      const route = wantLoad ? '/api/local-model-load' : '/api/local-model-unload';
      const timeout = wantLoad ? 195000 : 15000;
      const res = await b.postAPI(route, { id: ep.id }, timeout);
      busyEndpoints.delete(ep.id);
      if (res && res.result) applyState(res.result);
      b.showNotice?.(wantLoad ? ('Модель ' + label + ' загружена') : ('Модель ' + label + ' выгружена, автозагрузка приостановлена'), 'good');
    } catch (err) {
      busyEndpoints.delete(ep.id);
      const cur = state.endpoints.find((e) => e.id === ep.id) || ep;
      cur.runtime_state = 'error';
      cur.runtime_error = err.message || 'Не удалось изменить состояние модели';
      b.showNotice?.(null);
      if (b.showError) b.showError(err);
      render();
      refresh();
    } finally {
      if (pendingVersionSync && busyEndpoints.size === 0) {
        pendingVersionSync = false;
        refresh();
      }
    }
  }

  function syncLoadPolicy() {
    const managed = dialogMode === 'managed';
    const policy = $('local-ep-load').value;
    $('local-ep-load-row').hidden = !managed;
    $('local-ep-idle-row').hidden = !managed || policy !== 'on_demand_idle';
    const saved = state.endpoints.find(ep => ep.id === $('local-ep-id').value);
    $('local-ep-load-note').hidden = !managed || policy === 'manual' || !saved?.auto_load_blocked || saved.runtime_state === 'loaded';
  }

  function setDialogMode(mode) {
    dialogMode = mode === 'remote' ? 'remote' : 'managed';
    const isManaged = dialogMode === 'managed';
    suggestName(isManaged ? fileBaseName($('local-ep-model-path').value.trim()) : $('local-ep-model').value.trim());
    syncLoadPolicy();
    const tabManaged = $('local-ep-tab-managed');
    const tabRemote = $('local-ep-tab-remote');
    if (tabManaged) {
      tabManaged.setAttribute('aria-selected', String(isManaged));
      tabManaged.tabIndex = isManaged ? 0 : -1;
    }
    if (tabRemote) {
      tabRemote.setAttribute('aria-selected', String(!isManaged));
      tabRemote.tabIndex = isManaged ? -1 : 0;
    }
    const managedFields = $('local-ep-managed-fields');
    const remoteFields = $('local-ep-remote-fields');
    if (managedFields) managedFields.hidden = !isManaged;
    if (remoteFields) remoteFields.hidden = isManaged;
    if ($('local-ep-engine-row')) $('local-ep-engine-row').hidden = !isManaged;
    if ($('local-ep-mem-row')) $('local-ep-mem-row').hidden = !isManaged;
    const ctxNote = $('local-ep-ctx-note');
    if (ctxNote && !ctxNote.textContent.startsWith('Максимум модели:')) {
      ctxNote.textContent = isManaged
        ? 'Подставится после выбора файла модели'
        : 'Оставьте пустым для контекста сервера';
    }
  }

  function syncEngineOptions() {
    const select = $('local-ep-engine');
    if (!select) return;
    const installed = new Set((state.engines || []).filter((e) => e.state === 'installed').map((e) => e.id));
    for (const opt of Array.from(select.options)) {
      const base = bridge().engineLabel(opt.value);
      opt.textContent = installed.has(opt.value) ? (base + ' (установлен)') : base;
    }
  }

  function readEndpointForm() {
    const id = ($('local-ep-id').value || '').trim() || makeID('ep');
    const modelPath = ($('local-ep-model-path').value || '').trim();
    const saved = state.endpoints.find(ep=>ep.id===id && ep.mode===dialogMode);
    const ep = {
      id,
      name: ($('local-ep-name').value || '').trim(),
      mode: dialogMode,
      engine: dialogMode === 'managed' ? ($('local-ep-engine').value || saved?.engine || 'llama.cpp') : (saved?.engine || 'custom'),
      model_path: dialogMode === 'managed' ? modelPath : '',
      base_url: dialogMode === 'remote' ? ($('local-ep-url').value || '').trim() : '',
      api_key: dialogMode === 'remote' ? ($('local-ep-key').value || '').trim() : '',
      model: dialogMode === 'managed' ? (saved?.model || '') : $('local-ep-model').value.trim(),
      context_window: parseInt($('local-ep-ctx').value, 10) || 0,
      memory_mode: $('local-ep-mem').value || 'vram',
      extra_args: dialogMode === 'managed' ? ($('local-ep-extra-args')?.value || '').trim() : '',
      reasoning_levels: $('local-ep-levels').value.trim(),
      share_scope: $('local-ep-share')?.value || 'local',
      shared_with_network: ($('local-ep-share')?.value || 'local') !== 'local',
      allow_text_tool_calls: $('local-ep-text-tools')?.getAttribute('aria-checked') === 'true',
    };
    if (dialogMode === 'managed') {
      ep.load_policy = $('local-ep-load').value;
      ep.idle_minutes = Number($('local-ep-idle').value);
    }
    // Avoid reusing the previous model's capabilities on a replacement.
    if (saved && ep.reasoning_levels.replace(/\s/g, '') === saved.reasoning_levels &&
        (ep.engine !== saved.engine || (dialogMode === 'managed' ? ep.model_path !== saved.model_path :
          ep.model !== saved.model || ep.base_url !== saved.base_url))) ep.reasoning_levels = '';
    if (ep.mode === 'managed' && ep.model_path && (!ep.model || ep.model === fileBaseName(saved?.model_path))) {
      ep.model = fileBaseName(ep.model_path);
    }
    return ep;
  }

  let suggestedName = '';
  function suggestName(value) {
    const input = $('local-ep-name');
    if (input.value.trim() && input.value.trim() !== suggestedName) return;
    suggestedName = Array.from(value).slice(0, input.maxLength).join('');
    input.value = suggestedName;
  }

  function openEndpointDialog(ep) {
    const dlg = $('local-endpoint-dialog');
    if (!dlg) return;
    syncEngineOptions();
    $('local-endpoint-title').textContent = ep ? 'Настроить модель' : 'Добавить модель';
    $('local-ep-id').value = ep ? ep.id : '';
    suggestedName = fileBaseName(ep?.model_path) || ep?.model || '';
    $('local-ep-name').value = ep?.name || suggestedName;
    $('local-ep-engine').value = ep ? (ep.engine || 'llama.cpp') : 'llama.cpp';
    $('local-ep-model-path').value = ep ? (ep.model_path || '') : '';
    $('local-ep-url').value = ep ? (ep.base_url || '') : '';
    $('local-ep-key').value = '';
    $('local-ep-key').placeholder = ep && ep.has_api_key ? 'Ключ сохранён (введите новый для замены)' : 'Оставьте пустым для локального сервера';
    $('local-ep-model').value = ep ? (ep.model || '') : '';
    $('local-ep-ctx').value = ep && ep.context_window ? String(ep.context_window) : '';
    const ctxNote = $('local-ep-ctx-note');
    if (ctxNote) {
      ctxNote.textContent = (ep && ep.mode === 'remote')
        ? 'Оставьте пустым, чтобы использовать контекст сервера'
        : 'Подставится после выбора файла модели';
    }
    $('local-ep-load').value = ep?.load_policy || 'on_demand';
    $('local-ep-idle').value = String(ep?.idle_minutes || 5);
    $('local-ep-mem').value = ep && ep.memory_mode ? ep.memory_mode : 'vram';
    if ($('local-ep-extra-args')) $('local-ep-extra-args').value = ep ? (ep.extra_args || '') : '';
    $('local-ep-levels').value = (ep?.reasoning_levels || '').split(',').join(', ');
    const shareSel = $('local-ep-share');
    if (shareSel) {
      shareSel.value = ep ? (ep.share_scope || (ep.shared_with_network ? 'my_network' : 'local')) : 'my_network';
    }
    $('local-ep-text-tools')?.setAttribute('aria-checked', String(Boolean(ep && ep.allow_text_tool_calls)));
    setDialogMode(ep ? (ep.mode || (ep.model_path ? 'managed' : 'remote')) : 'managed');
    clearInvalid(dlg);
    bridge()?.syncSelects?.();
    dlg.showModal();
    if (ep && ep.mode === 'managed' && ep.model_path) {
      inspectModelFile(ep.model_path, false);
    }
  }

  let inspectionSequence=0;
  async function inspectModelFile(path, applyValues) {
    const seq=++inspectionSequence;
    const b = bridge();
    const clean = String(path || '').trim();
    const ctxNote = $('local-ep-ctx-note');
    if (applyValues) suggestName(fileBaseName(clean));
    if (!b || !clean) return;
    try {
      const res = await b.postAPI('/api/local-model-inspect', { path: clean }, 5000);
      const info = res && res.result;
      if (!info || seq!==inspectionSequence || dialogMode!=='managed' ||
          $('local-ep-model-path').value.trim()!==clean) return;
      if (info.context_length > 0) {
        const defaultMaxCtx = 65536;
        const suggested = Math.min(info.context_length, defaultMaxCtx);
        if (applyValues) {
          $('local-ep-ctx').value = String(suggested);
        }
        if (ctxNote) {
          if (applyValues && info.context_length > defaultMaxCtx) {
            ctxNote.textContent = 'Максимум модели: ' + info.context_length + ' (подставлено ' + suggested + ' для экономии VRAM)';
          } else {
            ctxNote.textContent = 'Максимум модели: ' + info.context_length;
          }
        }
      }
    } catch (_) {
      // Keep quiet if file cannot be inspected yet (e.g. path still being typed).
    }
  }

  async function pickModelFile() {
    const b = bridge();
    if (!b) return;
    const input = $('local-ep-model-path');
    try {
      const res = await b.postAPI('/api/pick', { kind: 'model', current: (input.value || '').trim() }, 600000);
      if (res && res.ok && res.path) {
        input.value = res.path;
        input.classList.remove('am-field-invalid');
        inspectModelFile(res.path, true);
      } else if (res && res.detail) {
        b.showError(Error(res.detail));
      }
    } catch (err) {
      if (b.showError) b.showError(err);
    }
  }

  async function checkEndpoint(ep) {
    const b = bridge();
    if (!b || !ep || checkingEndpoints.has(ep.id)) return;
    checkingEndpoints.add(ep.id);
    render();
    const key = 'probe-' + ep.id;
    const notify = (kind, text) => b.addNotice(key + '-' + Date.now(), kind, ep.name || tr('Проверка модели'), text, null, key);
    try {
      const res = await b.postAPI('/api/local-endpoint-probe', ep, 30000);
      const r = res.result || {};
      if (!r.ok) {
        notify('bad', r.error || tr('Не удалось проверить модель'));
        return;
      }
      const parts = [r.tool_calling_ok ? tr('Подключение и инструменты работают') : tr('Модель отвечает, но работа инструментов не подтверждена')];
      if (r.ttft_ms) parts.push(tr('Первый токен') + ' ' + (r.ttft_ms / 1000).toLocaleString(window.amLocale, {maximumFractionDigits: 2}) + ' ' + tr('с'));
      if (r.tokens_per_sec) parts.push(r.tokens_per_sec.toLocaleString(window.amLocale, {maximumFractionDigits: 1}) + ' ' + tr('ток/с'));
      notify(r.tool_calling_ok ? 'good' : 'warning', parts.join(', '));
    } catch (err) {
      if (err.command || err.hint) b.showError(err);
      else notify('bad', err.message);
    } finally {
      checkingEndpoints.delete(ep.id);
      render();
    }
  }

  async function saveEndpoint() {
    const b = bridge();
    if (!b) return;
    const ep = readEndpointForm();
    if (ep.mode === 'managed') {
      if (!ep.model_path) {
        markInvalid($('local-ep-model-path'));
        return;
      }
      if (!ep.name) ep.name = fileBaseName(ep.model_path);
    } else {
      if (!ep.base_url) {
        markInvalid($('local-ep-url'));
        return;
      }
      if (!ep.name) ep.name = ep.model || ep.base_url;
    }
    const btn = $('local-ep-save');
    if (btn) btn.disabled = true;
    try {
      const res = await b.postAPI('/api/local-endpoint-save', ep, 6000);
      if (res && res.result) applyState(res.result);
      $('local-endpoint-dialog').close();
    } catch (err) {
      if (b.showError) b.showError(err);
    } finally {
      if (btn) btn.disabled = false;
    }
  }

  async function deleteEndpoint(ep) {
    const b = bridge();
    if (!b) return;
    try {
      const res = await b.postAPI('/api/local-endpoint-delete', { id: ep.id }, 6000);
      if (res && res.result) applyState(res.result);
      if (b.showError) b.showError(null);
    } catch (err) {
      if (b.showError) b.showError(err);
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
      opt.textContent = ep.name || fileBaseName(ep.model_path) || ep.base_url;
      select.append(opt);
    }
    for (const nm of state.network_models) {
      if (sharedModel(nm)) select.append(new Option(networkName(nm), networkID(nm)));
    }
    $('local-agent-title').textContent = ag ? 'Настроить агента' : 'Добавить агента';
    $('local-ag-id').value = ag ? ag.id : '';
    $('local-ag-name').value = ag ? (ag.name || '') : '';
    if (ag?.endpoint_id) {
      const saved = state.saved_bindings.find(item => item.id === ag.endpoint_id);
      if (saved && !Array.from(select.options).some(option => option.value === saved.id)) {
        select.append(new Option(saved.name + ' (' + tr('Не в сети') + ')', saved.id));
      }
      select.value = ag.endpoint_id;
    }
    const harness = $('local-ag-harness');
    harness.replaceChildren(new Option('Kotel Harness','kotel'));
    for (const h of harnesses) {
      if (h.id !== 'kotel' && h.version) harness.append(new Option(h.name+' '+h.version,h.id));
    }
    harness.value = ag?.harness || 'kotel';
    if (!harness.value && ag?.harness) {
      const missing = new Option(ag.harness+' (не установлен)',ag.harness);
      missing.disabled = true;
      harness.append(missing);
      harness.value = ag.harness;
    }
    // Older stores keep the original presets on the endpoint. Use them
    // only to initialize this agent, never to infer native model levels.
    const ep = state.endpoints.find(item => item.id === select.value);
    const profile = ep?.effort_presets?.find(p => p.id === (ag?.effort || 'medium'));
    $('local-ag-steps').value = ag?.max_steps || profile?.max_steps || 50;
    $('local-ag-timeout').value = ag?.step_timeout_s || profile?.step_timeout_s || 120;
    $('local-ag-checks').value = ag?.checks || (profile?.require_diff_review
      ? (profile.require_tests ? 'both' : 'diff') : (profile && !profile.require_tests ? 'none' : 'tests'));
    harness.onchange = select.onchange = syncAgentOptions;
    syncAgentOptions();
    $('local-ag-level').value = ag?.reasoning_effort || '';
    if ($('local-ag-level').selectedIndex < 0) $('local-ag-level').value = '';
    $('local-ag-instructions').value = ag ? (ag.instructions || '') : '';
    clearInvalid(dlg);
    bridge()?.syncSelects?.();
    dlg.showModal();
  }

  async function saveAgent() {
    const b = bridge();
    if (!b) return;
    const name = ($('local-ag-name').value || '').trim();
    const endpointID = $('local-ag-ep').value || '';
    if (!name) {
      markInvalid($('local-ag-name'));
      return;
    }
    if (!endpointID) {
      markInvalid($('local-ag-ep'));
      return;
    }
    const payload = {
      id: ($('local-ag-id').value || '').trim() || makeID('la'),
      name,
      endpoint_id: endpointID,
      harness: $('local-ag-harness').value,
      read_only: Boolean(state.agents.find(a => a.id === $('local-ag-id').value)?.read_only),
      instructions: ($('local-ag-instructions').value || '').trim(),
    };
    if (payload.harness === 'kotel') {
      const steps = $('local-ag-steps'), timeout = $('local-ag-timeout');
      for (const field of [steps, timeout]) {
        if (!field.checkValidity() || !Number.isSafeInteger(field.valueAsNumber)) return markInvalid(field);
      }
      payload.max_steps = steps.valueAsNumber;
      payload.step_timeout_s = timeout.valueAsNumber;
      payload.checks = $('local-ag-checks').value;
      payload.reasoning_effort = $('local-ag-level').value;
    }
    const btn = $('local-ag-save');
    if (btn) btn.disabled = true;
    try {
      const res = await b.postAPI('/api/local-agent-save', payload, 6000);
      if (res && res.result) applyState(res.result);
      $('local-agent-dialog').close();
    } catch (err) {
      if (b.showError) b.showError(err);
    } finally {
      if (btn) btn.disabled = false;
    }
  }

  async function deleteAgent(ag) {
    const b = bridge();
    if (!b) return;
    try {
      const res = await b.postAPI('/api/local-agent-delete', { id: ag.id }, 6000);
      if (res && res.result) applyState(res.result);
      if (b.showError) b.showError(null);
    } catch (err) {
      if (b.showError) b.showError(err);
    }
  }

  function setAgentsTab(tab) {
    const isLocal = tab === 'local';
    const cloudTab = $('agents-tab-cloud');
    const localTab = $('agents-tab-local');
    const cloudPanel = $('agents-cloud-panel');
    const localPanel = $('local-agents-section');
    if (cloudTab) {
      cloudTab.setAttribute('aria-selected', String(!isLocal));
      cloudTab.tabIndex = isLocal ? -1 : 0;
    }
    if (localTab) {
      localTab.setAttribute('aria-selected', String(isLocal));
      localTab.tabIndex = isLocal ? 0 : -1;
    }
    if (cloudPanel) cloudPanel.hidden = isLocal;
    if (localPanel) localPanel.hidden = !isLocal;
    if (isLocal) refresh();
  }

  function init() {
    if (!$('local-agents-section')) return;
    $('agents-tab-cloud')?.addEventListener('click', () => setAgentsTab('cloud'));
    $('agents-tab-local')?.addEventListener('click', () => setAgentsTab('local'));
    $('local-harness-check-updates')?.addEventListener('click', checkHarnessUpdates);
    $('local-engines-check-updates')?.addEventListener('click', checkEngineUpdates);
    $('local-endpoint-add')?.addEventListener('click', () => openEndpointDialog(null));
    $('local-endpoint-close')?.addEventListener('click', () => $('local-endpoint-dialog')?.close());
    $('local-ep-tab-managed')?.addEventListener('click', () => setDialogMode('managed'));
    $('local-ep-tab-remote')?.addEventListener('click', () => setDialogMode('remote'));
    $('local-ep-load')?.addEventListener('change', syncLoadPolicy);
    $('local-ep-model-pick')?.addEventListener('click', pickModelFile);
    $('local-ep-model')?.addEventListener('input', (ev) => suggestName(ev.target.value.trim()));
    $('local-ep-model-path')?.addEventListener('change', (ev) => inspectModelFile(ev.target.value, true));
    $('local-ep-shared')?.addEventListener('click', () => {
      const btn = $('local-ep-shared');
      if (!btn) return;
      btn.setAttribute('aria-checked', String(btn.getAttribute('aria-checked') !== 'true'));
    });
    $('local-ep-text-tools')?.addEventListener('click', () => {
      const btn = $('local-ep-text-tools');
      if (!btn) return;
      btn.setAttribute('aria-checked', String(btn.getAttribute('aria-checked') !== 'true'));
    });
    $('local-ep-save')?.addEventListener('click', saveEndpoint);

    $('local-agent-add')?.addEventListener('click', () => openAgentDialog(null));
    $('local-agent-close')?.addEventListener('click', () => $('local-agent-dialog')?.close());
    $('local-ag-cancel')?.addEventListener('click', () => $('local-agent-dialog')?.close());
    $('local-ag-save')?.addEventListener('click', saveAgent);

    document.addEventListener('click', (ev) => {
      const tab = ev.target && ev.target.closest && ev.target.closest('[data-tab="agents"]');
      if (tab && !$('local-agents-section').hidden) refresh();
    });
    bridge()?.setLocalModelsVersionHandler?.(() => {
      // Draft availability also follows runtime changes while Settings is closed.
      if (busyEndpoints.size > 0) {
        pendingVersionSync = true;
        return;
      }
      refresh();
    });
    refresh();
  }

  if (window.kotelWindowReady) window.kotelWindowReady.then(init);
  else if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', init);
  } else {
    init();
  }
})();
