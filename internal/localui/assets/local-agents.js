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
    if (network) return {name: networkName(network), model: network.model, reasoning_levels: network.reasoning_levels};
    return state.endpoints.find(item => item.id === id) || state.saved_bindings.find(item => item.id === id);
  }

  // An older desktop client cannot store a default. Keep review-window
  // changes in memory instead of saving a new binding on the live client.
  const reviewDefaults = new Map();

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
    for (const old of Array.from(roster.querySelectorAll(':scope > .am-agent-card:not([data-source]), :scope > .am-local-group-title'))) {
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

  const compareHarnessNames = (a, b) => a.name.localeCompare(b.name, undefined, {sensitivity:'base', numeric:true});

  function renderHarnesses() {
    const list = $('local-harness-list');
    if (!list) return;
    const ordered = [...harnesses].sort(compareHarnessNames);
    retainDownloads(list,ordered,true);
    $('local-harness-roster').hidden = !harnesses.length;
    const busy = Boolean(harnessBusy) || harnesses.some(item=>item.state==='downloading');
    $('local-harness-check-updates').disabled = busy;
    for (const [index,h] of ordered.entries()) {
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
      const text = {builtin:'Установлен по умолчанию', installed:'Установлен', not_installed:'При необходимости Котёл установит Node.js и npm для себя',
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
    const engine = ep.mode === 'remote' ? 'API' : bridge().engineLabel(ep.engine);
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

  let draggedModel, savingOrder = false;
  function enableModelOrder(card, handle, model, items, computer = '') {
    if (items.length < 2) return;
    card.dataset.endpoint = computer ? networkID(model) : model.id;
    handle.draggable = true;
    handle.tabIndex = 0;
    handle.setAttribute('aria-keyshortcuts', 'Alt+ArrowUp Alt+ArrowDown');
    handle.dataset.tooltip += '\n' + tr('Чтобы изменить порядок, перетащите модель или нажмите Alt и стрелку вверх или вниз.');
    async function move(from, after) {
      if (savingOrder || from === model.id) return;
      const ids = items.map(item => item.id).filter(id => id !== from);
      if (ids.length !== items.length - 1) return;
      ids.splice(ids.indexOf(model.id) + Number(after), 0, from);
      if (ids.every((id,i) => id === items[i].id)) return;
      savingOrder = true;
      const b = bridge();
      try {
        // The store orders the whole inventory. Keep the other source in place.
        let index = 0;
        const order = computer ? ids : state.endpoints.map(ep => ep.mode === model.mode ? ids[index++] : ep.id);
        const res = await b.postAPI('/api/local-model-order', {computer, ids:order}, 6000);
        // A roster read started before the save may still contain the old order.
        ++refreshGeneration;
        applyState(res.result);
      } catch (err) { b.showError(err); }
      finally { savingOrder = false; }
    }
    handle.addEventListener('keydown', event => {
      if (!event.altKey || !['ArrowUp','ArrowDown'].includes(event.key)) return;
      event.preventDefault();
      const index = items.indexOf(model);
      const next = items[index + (event.key === 'ArrowUp' ? -1 : 1)];
      if (next) move(next.id, event.key === 'ArrowUp');
    });
    handle.addEventListener('dragstart', event => {
      draggedModel = {computer, id:model.id, mode:model.mode};
      event.dataTransfer.effectAllowed = 'move';
      event.dataTransfer.setData('text/plain', model.name || model.id);
    });
    handle.addEventListener('dragend', () => {
      draggedModel = null;
      for (const row of document.querySelectorAll('[data-drop-edge]')) delete row.dataset.dropEdge;
    });
    card.addEventListener('dragover', event => {
      if (draggedModel?.computer !== computer || (!computer && draggedModel.mode !== model.mode) || draggedModel.id === model.id) return;
      event.preventDefault();
      event.dataTransfer.dropEffect = 'move';
      const rect = card.getBoundingClientRect();
      card.dataset.dropEdge = event.clientY >= rect.top + rect.height/2 ? 'after' : 'before';
    });
    card.addEventListener('dragleave', event => {
      if (!card.contains(event.relatedTarget)) delete card.dataset.dropEdge;
    });
    card.addEventListener('drop', event => {
      if (draggedModel?.computer !== computer || (!computer && draggedModel.mode !== model.mode)) return;
      event.preventDefault();
      const after = card.dataset.dropEdge === 'after';
      delete card.dataset.dropEdge;
      move(draggedModel.id, after);
      draggedModel = null;
    });
  }

  function render() {
    bridge()?.setLocalAgentNames?.(state.agents, state.endpoints, state.network_models, harnesses);
    renderEngines();
    renderHarnesses();

    const epList = $('local-endpoints-roster');
    if (!epList) return;

    const apiList = $('api-endpoints-roster');
    const managed = state.endpoints.filter(ep => ep.mode === 'managed');
    const external = state.endpoints.filter(ep => ep.mode !== 'managed');
    const activeList = $('api-models-section').hidden ? epList : apiList;
    const focusedModel = activeList.querySelector('[data-endpoint] [draggable=true]:focus')?.closest('[data-endpoint]').dataset.endpoint;
    clearRosterCards(epList);
    clearRosterCards(apiList);
    const offline = state.saved_bindings.filter(saved =>
      !state.network_models.some(nm => networkID(nm) === saved.id) && !state.endpoints.some(ep => ep.id === saved.id));
    if (!managed.length && !state.network_models.length && !offline.length) {
      const card = document.createElement('article');
      card.className = 'am-card am-agent-card';
      const head = document.createElement('div');
      head.className = 'am-agent-head';
      const details = document.createElement('div');
      details.className = 'am-access-text';
      const note = document.createElement('p');
      note.className = 'am-access-note';
      note.textContent = tr('Нажмите «+», чтобы выбрать файл модели.');
      details.append(note);
      head.append(details);
      card.append(head);
      epList.append(card);
    }
    {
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
          if (ep.engine_missing) parts.push(tr('Движок не установлен'));
        } else if (ep.base_url && ep.base_url !== titleSpan.textContent) {
          parts.push(ep.base_url);
        }
        appendModelDetails(details, heading, ep, parts, true);
        enableModelOrder(card, details, ep, isManaged ? managed : external);

        const controls = document.createElement('div');
        controls.className = 'am-agent-roster-actions';
        if (!isManaged || isLoaded) {
          const checking = checkingEndpoints.has(ep.id);
          const checkBtn = document.createElement('button');
          checkBtn.type = 'button';
          checkBtn.className = checking ? 'am-icon-btn am-card-icon am-local-check-spin' : 'am-icon-btn am-card-icon';
          const checkLabel = checking ? 'Проверяем модель…' :
            bridge()?.dustModel(null,ep) ? tr('Проверить генерацию Sand3D') : 'Проверить скорость и инструменты';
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
          const missing = ep.engine_missing && !isLoaded;
          sw.title = missing ? tr('Движок не установлен') : modelSwitchTitle(isBusy, switchChecked);
          sw.disabled = !!(isBusy || missing);
          sw.addEventListener('click', () => toggleManagedModel(ep, !isLoaded));
          controls.append(sw);
        }

        const gearBtn = makeIconBtn('Настройки', 'settings-open', () => openEndpointDialog(ep));
        gearBtn.setAttribute('aria-haspopup', 'dialog');
        controls.append(gearBtn);

        head.append(details, controls);
        card.append(head);
        (isManaged ? epList : apiList).append(card);
      }
      const byComputer = new Map();
      for (const nm of state.network_models) {
        if (!byComputer.has(nm.computer)) byComputer.set(nm.computer, []);
        byComputer.get(nm.computer).push(nm);
      }
      for (const [computer, items] of byComputer) {
        for (const nm of items) {
          const key = networkID(nm);
          const isBusy = busyEndpoints.has(key) || nm.state === 'loading' || nm.state === 'unloading';
          const isLoaded = nm.state === 'loaded';
          const switchChecked = busyEndpoints.has(key)
            ? busyEndpoints.get(key)
            : (isLoaded || nm.state === 'loading');
          const isTeam = bridge().teamSource(computer);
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
          const host = nm.computer_name || computer || 'Другой ПК';
          compSpan.textContent = (isTeam ? bridge().teamName(host) : host) + ',';
          const titleSpan = document.createElement('span');
          titleSpan.textContent = nm.name || nm.model || nm.id;
          heading.append(compSpan, titleSpan);

        const parts = [];
        if (!nm.online) parts.push(tr('Не в сети'));
        else if (isTeam && isManaged) {
          const label = {loaded:'Загружена',loading:'Загружается',unloaded:'Не загружена',unloading:'Выгружается',error:'Ошибка'}[nm.state];
          if (label) parts.push(tr(label));
        }
        if (nm.active_tasks > 0) parts.push('Активных задач: ' + nm.active_tasks);
        if (nm.busy_queue > 0) parts.push('В очереди: ' + nm.busy_queue);
        appendModelDetails(details, heading, nm, parts);
        enableModelOrder(card, details, nm, items, computer);

        const controls = document.createElement('div');
        controls.className = 'am-agent-roster-actions';
        if (isManaged && !isTeam) {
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
          if (sharedModel(nm)) controls.append(launchGear(key));
          head.append(details, controls);
          card.append(head);
          epList.append(card);
        }
      }
      // Saved network bindings remain editable when their host disconnects.
      for (const saved of offline) {
        const card = document.createElement('article');
        card.className = 'am-card am-agent-card';
        const head = document.createElement('div');
        head.className = 'am-agent-head';
        const details = document.createElement('div');
        details.className = 'am-access-text';
        const heading = document.createElement('h4');
        heading.className = 'am-provider-heading';
        heading.textContent = saved.name;
        const note = document.createElement('p');
        note.className = 'am-access-note';
        note.textContent = tr('Не в сети');
        details.append(heading, note);
        const controls = document.createElement('div');
        controls.className = 'am-agent-roster-actions';
        controls.append(launchGear(saved.id, true));
        head.append(details, controls);
        card.append(head);
        epList.append(card);
      }
    }

    if (focusedModel) activeList.querySelector(
      '[data-endpoint="' + CSS.escape(focusedModel) + '"] [draggable=true]')?.focus();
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

  function setAdvanced(expanded) {
    const api = dialogMode === 'remote';
    $('api-advanced').setAttribute('aria-expanded', String(expanded));
    $('api-advanced').textContent = expanded ? tr('Скрыть дополнительные параметры') : tr('Дополнительно');
    for (const id of ['local-ep-ctx','local-ep-levels','local-ep-share']) {
      $(id).closest('.am-setting-row').hidden = id === 'local-ep-share' ? !api || !expanded : api && !expanded;
    }
    $('api-tools').hidden = !api || !expanded;
  }

  function setDialogMode(mode) {
    dialogMode = mode === 'remote' ? 'remote' : 'managed';
    const isManaged = dialogMode === 'managed';
    suggestName(isManaged ? fileBaseName($('local-ep-model-path').value.trim()) : $('local-ep-model').value.trim());
    syncLoadPolicy();
    $('api-advanced').hidden = isManaged;
    setAdvanced(false);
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
      clear_api_key: dialogMode === 'remote' && endpointKey.removing,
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

  let endpointKey, endpointEdit, launchEdit;
  function syncKeyMask() {
    const saved = state.endpoints.find(ep => ep.id === $('local-ep-id').value);
    const same = saved?.has_api_key && saved.base_url === $('local-ep-url').value.trim().replace(/\/+$/, '');
    endpointKey.setAvailable(same);
    syncEndpointKeyAction();
  }

  function syncEndpointKeyAction() {
    const control = $('local-ep-key-action');
    const key = $('local-ep-key');
    control.hidden = !$('local-ep-id').value || !key.value.trim() && !endpointKey.removing;
    control.disabled = Boolean(endpointEdit?.keyWriting);
    control.textContent = endpointKey.removing ? tr('Удалить ключ') : key.classList.contains('am-key-saved') ? tr('Заменить ключ') : tr('Добавить ключ');
  }

  function openEndpointDialog(ep, mode = 'managed') {
    const dlg = $('local-endpoint-dialog');
    if (!dlg) return;
    syncEngineOptions();
    const api = ep ? ep.mode !== 'managed' : mode === 'remote';
    $('local-endpoint-title').textContent = api ? (ep ? tr('Настроить подключение') : tr('Добавить подключение')) :
      (ep ? tr('Настроить модель') : tr('Добавить модель'));
    $('local-ep-name').placeholder = api ? tr('Например, OpenRouter') : tr('Например, Qwen3 4B');
    $('local-ep-id').value = ep ? ep.id : '';
    $('local-ep-save').parentElement.hidden = Boolean(ep);
    $('local-ep-status').textContent = '';
    $('local-ep-launch-row').hidden = !ep?.id;
    suggestedName = fileBaseName(ep?.model_path) || ep?.model || '';
    $('local-ep-name').value = ep?.name || suggestedName;
    $('local-ep-engine').value = ep ? (ep.engine || 'llama.cpp') : 'llama.cpp';
    $('local-ep-model-path').value = ep ? (ep.model_path || '') : '';
    $('local-ep-url').value = ep ? (ep.base_url || '') : '';
    endpointKey.reset(false, tr('Если сервис требует ключ'));
    syncKeyMask();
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
      shareSel.value = !api ? 'my_network' : ep?.share_scope || (ep?.shared_with_network ? 'my_network' : 'local');
    }
    $('local-ep-text-tools')?.setAttribute('aria-checked', String(Boolean(ep && ep.allow_text_tool_calls)));
    setDialogMode(api ? 'remote' : 'managed');
    endpointEdit = {id:ep?.id, last:ep ? JSON.stringify(readEndpointForm()) : ''};
    syncEndpointKeyAction();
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
        changeModelFile(res.path);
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
      const sand3d = b.dustModel(null, {model:r.selected_model || ep.model});
      const parts = [sand3d ? tr('Dust ответила на запрос Sand3D') :
        r.tool_calling_ok ? tr('Подключение и инструменты работают') : tr('Модель отвечает, но работа инструментов не подтверждена')];
      if (r.ttft_ms) parts.push(tr('Первый токен') + ' ' + (r.ttft_ms / 1000).toLocaleString(window.amLocale, {maximumFractionDigits: 2}) + ' ' + tr('с'));
      if (r.tokens_per_sec) parts.push(r.tokens_per_sec.toLocaleString(window.amLocale, {maximumFractionDigits: 1}) + ' ' + tr('ток/с'));
      notify(sand3d || r.tool_calling_ok ? 'good' : 'warning', parts.join(', '));
    } catch (err) {
      if (err.command || err.hint) b.showError(err);
      else notify('bad', err.message);
    } finally {
      checkingEndpoints.delete(ep.id);
      render();
    }
  }

  function changeModelFile(path) {
    const edit = endpointEdit;
    const inspection = inspectModelFile(path, true);
    edit.inspection = inspection;
    void inspection.then(() => {
      if (edit !== endpointEdit || edit.inspection !== inspection) return;
      edit.inspection = null;
      void saveEndpoint();
    });
  }

  async function saveEndpoint(create = false, credential = false) {
    const edit = endpointEdit;
    if (!edit || !edit.id && !create) return;
    if (edit.inspection) await edit.inspection;
    if (edit !== endpointEdit || !$('local-endpoint-dialog').open) return;
    const b = bridge();
    const ep = readEndpointForm();
    if (!credential && !create) {
      ep.api_key = '';
      ep.clear_api_key = false;
    }
    const status = $('local-ep-status');
    const invalid = (id, message) => {
      status.textContent = tr(message);
      if (create) markInvalid($(id));
    };
    if (ep.mode === 'managed') {
      if (!ep.model_path) return invalid('local-ep-model-path', 'Выберите файл модели.');
      if (!ep.name) ep.name = fileBaseName(ep.model_path);
    } else {
      if (!ep.base_url || !$('local-ep-url').checkValidity() || !/^https?:\/\//i.test(ep.base_url)) {
        return invalid('local-ep-url', 'Проверьте адрес API');
      }
      if (!ep.name) ep.name = ep.model || ep.base_url;
    }
    const fingerprint = JSON.stringify({...ep, api_key:'', clear_api_key:false});
    if (!edit.writing && fingerprint === edit.last && !credential) return;
    edit.queued = {ep, fingerprint, credential, create};
    status.textContent = '';
    if (edit.writing) return edit.writing;
    const add = $('local-ep-save');
    edit.writing = Promise.resolve().then(async () => {
      add.disabled = true;
      syncEndpointKeyAction();
      try {
        while (edit.queued) {
          const change = edit.queued;
          edit.queued = null;
          if (change.fingerprint === edit.last && !change.credential) continue;
          const {result} = await b.postAPI('/api/local-endpoint-save', change.ep, 6000);
          applyState(result);
          edit.last = change.fingerprint;
          if (change.credential && $('local-ep-key').value.trim() === change.ep.api_key) {
            endpointKey.reset(false, tr('Если сервис требует ключ'));
          }
          syncKeyMask();
          if (change.create) $('local-endpoint-dialog').close();
        }
      } catch (error) {
        edit.queued = null;
        status.textContent = error.message;
      } finally {
        edit.writing = null;
        add.disabled = false;
        syncEndpointKeyAction();
      }
    });
    return edit.writing;
  }

  async function closeEndpoint() {
    const edit = endpointEdit;
    if (!edit || edit.closing) return;
    edit.closing = true;
    const dlg = $('local-endpoint-dialog');
    if (dlg.contains(document.activeElement)) document.activeElement.blur();
    await edit.inspection;
    const writing = edit.writing;
    await writing;
    edit.closing = false;
    if (endpointEdit === edit && (!writing || !$('local-ep-status').textContent)) dlg.close();
  }

  async function saveEndpointKey(edit) {
    if (edit !== endpointEdit || edit.keyWriting) return;
    edit.keyWriting = true;
    syncEndpointKeyAction();
    try {
      await edit.writing;
      if (edit === endpointEdit) await saveEndpoint(false, true);
    } finally {
      edit.keyWriting = false;
      syncEndpointKeyAction();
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

  function launchGear(endpointID, offline = false) {
    const button = makeIconBtn(tr('Параметры запуска'), 'settings-open', () => openLaunchSettings(endpointID, offline));
    button.dataset.launchEndpoint = endpointID;
    button.setAttribute('aria-haspopup', 'dialog');
    return button;
  }

  function openLaunchSettings(endpointID, offline = false) {
    const model = agentEndpoint(endpointID);
    if (!model) return;
    const dlg = $('local-agent-dialog');
    dlg.dataset.endpoint = endpointID;
    const name = model.name || fileBaseName(model.model_path) || model.model || endpointID;
    $('local-ag-model-name').textContent = name + (offline ? ' (' + tr('Не в сети') + ')' : '');
    const harness = $('local-ag-harness');
    const choices = [{id:'kotel', name:'Kotel Harness'}];
    if (!bridge().dustModel(null,model)) choices.push(...harnesses.filter(h => h.id !== 'kotel' && h.version));
    harness.replaceChildren(...choices.sort(compareHarnessNames).map(h => new Option(h.name + (h.version ? ' ' + h.version : ''), h.id)));
    const saved = state.agents.find(a => a.endpoint_id === endpointID && a.default_harness && !a.disabled);
    const preferred = reviewDefaults.get(endpointID) || saved?.harness || 'kotel';
    harness.value = choices.some(h => h.id === preferred) ? preferred : 'kotel';
    launchEdit = {harness:harness.value};
    $('local-ag-status').textContent = '';
    populateLaunchSettings();
    dlg.showModal();
  }

  function populateLaunchSettings() {
    const dlg = $('local-agent-dialog');
    const endpointID = dlg.dataset.endpoint;
    const harness = $('local-ag-harness');
    const ag = state.agents.find(a=>a.endpoint_id===endpointID && (a.harness||'kotel')===harness.value);
    $('local-ag-id').value = ag?.id || '';
    $('local-ag-enabled').setAttribute('aria-checked', String(!ag?.disabled));
    $('local-harness-note').hidden = harness.value === 'kotel';
    // Previously disabled bindings must be explicitly re-enabled.
    $('local-ag-enabled').closest('.am-setting-row').hidden = !ag?.disabled;
    bridge()?.syncSelects?.();
    clearInvalid(dlg);
    bridge()?.syncSelects?.();
  }

  async function saveAgent() {
    const b = bridge();
    if (!b) return;
    const endpointID = $('local-agent-dialog').dataset.endpoint;
    if (!endpointID) return;
    const existing = state.agents.find(a => a.id === $('local-ag-id').value);
    const name = existing?.name || Array.from(agentEndpoint(endpointID)?.name + ' (' + b.harnessLabel($('local-ag-harness').value) + ')').slice(0,64).join('');
    const payload = {
      id: ($('local-ag-id').value || '').trim() || makeID('la'),
      name,
      endpoint_id: endpointID,
      harness: $('local-ag-harness').value,
      read_only: Boolean(existing?.read_only),
      disabled: $('local-ag-enabled').getAttribute('aria-checked') !== 'true',
      default_harness: true,
    };
    if (payload.disabled) return markInvalid($('local-ag-enabled'));
    if (window.apiSources) {
      launchEdit.harness = payload.harness;
      reviewDefaults.set(endpointID, payload.harness);
      window.apiSources.localDefaults = reviewDefaults;
      populateLaunchSettings();
      b.setLocalAgentNames(state.agents,state.endpoints,state.network_models,harnesses);
      return;
    }
    const edit = launchEdit;
    if (!edit || edit.busy) return;
    const harness = $('local-ag-harness'), enabled = $('local-ag-enabled'), status = $('local-ag-status');
    edit.busy = harness.disabled = enabled.disabled = true;
    status.textContent = '';
    b.syncSelects();
    try {
      const {result} = await b.postAPI('/api/local-agent-save', payload, 6000);
      applyState(result);
      edit.harness = payload.harness;
    } catch (error) {
      harness.value = edit.harness;
      status.textContent = error.message;
    } finally {
      edit.busy = harness.disabled = enabled.disabled = false;
      populateLaunchSettings();
    }
  }

  function init() {
    if (!$('local-agents-section')) return;
    document.querySelector('[data-tab="models"]')?.addEventListener('click', () => refresh());
    $('local-harness-check-updates')?.addEventListener('click', checkHarnessUpdates);
    $('local-engines-check-updates')?.addEventListener('click', checkEngineUpdates);
    $('local-endpoint-add')?.addEventListener('click', () => openEndpointDialog(null));
    const endpointDialog = $('local-endpoint-dialog');
    $('local-endpoint-close')?.addEventListener('click', closeEndpoint);
    endpointDialog.addEventListener('cancel', event => { event.preventDefault(); void closeEndpoint(); });
    $('api-endpoint-add').addEventListener('click', () => window.apiSources ? window.apiSources.add() : openEndpointDialog(null, 'remote'));
    $('api-advanced').addEventListener('click', event => setAdvanced(event.currentTarget.getAttribute('aria-expanded') !== 'true'));
    $('local-endpoint-dialog').addEventListener('close', () => { $('local-ep-key').value = ''; });
    endpointKey = bridge().savedKeyField($('local-ep-key'), syncEndpointKeyAction);
    $('local-ep-key').addEventListener('input', syncEndpointKeyAction);
    $('local-ep-key-action').addEventListener('click', () => {
      const edit = endpointEdit;
      if (endpointKey.removing) bridge().askConfirm(tr('Удалить ключ?'), '', tr('Удалить'), () => saveEndpointKey(edit));
      else void saveEndpointKey(edit);
    });
    endpointDialog.addEventListener('change', ({target}) => {
      if (!target.matches('input:not([type=hidden]):not(#local-ep-key):not(#local-ep-model-path),select')) return;
      void saveEndpoint();
    });
    endpointDialog.addEventListener('keydown', event => {
      if (event.key === 'Enter' && event.target instanceof HTMLInputElement && event.target.id !== 'local-ep-key') event.target.blur();
    });
    $('local-ep-url').addEventListener('input', syncKeyMask);
    document.querySelector('[data-tab="harness"]').addEventListener('click', () => refresh());
    $('local-ep-load')?.addEventListener('change', syncLoadPolicy);
    $('local-ep-model-pick')?.addEventListener('click', pickModelFile);
    $('local-ep-model')?.addEventListener('input', (ev) => suggestName(ev.target.value.trim()));
    $('local-ep-model-path')?.addEventListener('change', (ev) => changeModelFile(ev.target.value));
    $('local-ep-shared')?.addEventListener('click', () => {
      const btn = $('local-ep-shared');
      if (!btn) return;
      btn.setAttribute('aria-checked', String(btn.getAttribute('aria-checked') !== 'true'));
      void saveEndpoint();
    });
    $('local-ep-text-tools')?.addEventListener('click', () => {
      const btn = $('local-ep-text-tools');
      if (!btn) return;
      btn.setAttribute('aria-checked', String(btn.getAttribute('aria-checked') !== 'true'));
      void saveEndpoint();
    });
    $('local-ep-save').addEventListener('click', async ({currentTarget: button}) => {
      button.disabled = true;
      try { await saveEndpoint(true); }
      finally { button.disabled = false; }
    });

    $('local-launch-settings')?.addEventListener('click', () => openLaunchSettings($('local-ep-id').value));
    $('local-ag-harness').addEventListener('change', () => {
      populateLaunchSettings();
      if ($('local-ag-enabled').getAttribute('aria-checked') === 'true' && $('local-ag-harness').value !== launchEdit.harness) void saveAgent();
    });
    $('local-ag-enabled').addEventListener('click', ({currentTarget: button}) => {
      button.setAttribute('aria-checked', 'true');
      void saveAgent();
    });
    $('local-agent-close').addEventListener('click', () => { if (!launchEdit.busy) $('local-agent-dialog').close(); });
    $('local-agent-dialog').addEventListener('cancel', event => { if (launchEdit.busy) event.preventDefault(); });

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
