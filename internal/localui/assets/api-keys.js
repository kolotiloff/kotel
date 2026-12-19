'use strict';

// The review window never accepts secrets or sends a configuration request.
const apiKeyPreview=document.currentScript?.hasAttribute('data-preview')===true;
window.initAPIKeys=({$,root,el,tr,providerIcon,iconButton,askConfirm,postAPI,enhanceSelect,syncSelects,harnessLabels,show,refresh})=>{
  const preview=apiKeyPreview;
  if(preview)show('agents');
  const section=el('section',undefined,'am-agent-roster am-settings-roster');
  section.id='api-keys-preview';
  const title=el('h3',undefined,'am-settings-card-title am-local-roster-title');
  title.append(el('span',tr('API-ключи')));
  if(preview)title.append(el('span',tr('Предпросмотр'),'am-small am-muted'));
  const card=el('article',undefined,'am-card am-agent-card');
  const head=el('div',undefined,'am-agent-head');
  const details=el('div',undefined,'am-access-text');
  const heading=el('h4',undefined,'am-provider-heading');
  heading.append(providerIcon('codex'),el('span','OpenAI'));
  const status=el('p',undefined,'am-access-note am-agent-version');
  status.setAttribute('aria-live','polite');
  details.append(heading,status);
  const controls=el('div',undefined,'am-agent-roster-actions');
  const button=(text,fn,cls)=>{
    const b=el('button',text,cls);
    b.type='button';
    b.addEventListener('click',fn);
    return b;
  };
  const toggle=(label,checked,fn)=>{
    const b=button('',fn,'am-switch');
    b.setAttribute('role','switch');
    b.setAttribute('aria-label',label);
    b.setAttribute('aria-checked',String(checked));
    return b;
  };
  const power=toggle(tr('Использовать API OpenAI'),false,()=>{
    if(!saved){edit(true);return;}
    if(preview){enabled=!enabled;render();return;}
    update({action:'toggle',enabled:!enabled});
  });
  const gear=iconButton(tr('Настройки API OpenAI'),[],false,()=>edit(false));
  gear.setAttribute('aria-haspopup','dialog');
  gear.replaceChildren($('settings-open').querySelector('svg').cloneNode(true));
  controls.append(power,gear);
  head.append(details,controls);
  card.append(head);
  section.append(title,card);
  if(preview)$('agents').append(section);

  const dialog=el('dialog',undefined,'am-session-dialog');
  dialog.id='api-key-dialog';
  const header=el('div',undefined,'am-dialog-header');
  const name=el('h3',tr('API-ключ OpenAI'));
  name.id='api-key-title';
  name.tabIndex=-1;
  name.autofocus=true;
  dialog.setAttribute('aria-labelledby',name.id);
  const close=$('local-agent-close').cloneNode(true);
  close.removeAttribute('id');
  close.onclick=()=>dialog.close();
  header.append(name,close);
  const body=el('div',undefined,'am-dialog-body am-setup-body');
  const fields=el('div',undefined,'am-agent-settings-rows am-local-settings-rows');
  const row=(label,control,note)=>{
    const line=el('div',undefined,'am-setting-row');
    const text=el('div',undefined,'am-access-text');
    text.append(el('span',label));
    if(note)text.append(el('p',note,'am-access-note'));
    line.append(text,control);
    return line;
  };
  const key=el('div',undefined,'am-folder-pick');
  const savedMask='••••••••••••';
  const mask=el('input');
  mask.type=preview?'text':'password';
  mask.readOnly=preview;
  mask.autocomplete='off';
  mask.spellcheck=false;
  mask.maxLength=512;
  mask.addEventListener('input',()=>sync());
  dialog.addEventListener('close',()=>{mask.value='';});
  mask.placeholder=tr('Тестовый ключ');
  mask.setAttribute('aria-label',tr('API-ключ'));
  const example=button(tr('Подставить пример'),()=>{
    draft.example=draft.example===1?2:1;
    sync();
  });
  key.append(mask);
  if(preview)key.append(example);
  fields.append(row(tr('API-ключ'),key));
  const harness=el('select');
  harness.id='api-key-harness';
  harness.setAttribute('aria-label','Harness');
  fields.append(row('Harness',harness));
  const remoteLabel=tr('Использовать ключ для удалённых задач');
  const remote=toggle(remoteLabel,false,()=>{
    draft.remote=!draft.remote;
    sync();
  });
  const remoteRow=row(remoteLabel,remote,tr('Удалённые задачи используют этот API-ключ. Компьютер с ключом должен оставаться в сети. Если опция выключена, исполнитель использует свой ключ или подписку.'));
  remoteRow.classList.add('am-local-row-top');
  remoteRow.querySelector('p').id='api-remote-hint';
  remote.setAttribute('aria-describedby','api-remote-hint');
  fields.append(remoteRow);
  const warning=el('p',undefined,'am-access-note');
  const failure=el('p',undefined,'am-small am-bad');
  failure.setAttribute('role','alert');
  body.append(fields,warning,failure);
  if(preview)body.append(el('p',tr('Предпросмотр. Ключ тестовый, настройки сети не изменятся.'),'am-small am-muted'));
  const actions=el('div',undefined,'am-actions am-end-actions');
  const remove=button(tr('Удалить ключ'),()=>{
    askConfirm(tr('Удалить ключ OpenAI?'),tr('Задачи, запущенные с этим ключом, потеряют доступ к API.'),tr('Удалить'),()=>{
      if(!preview)return update({action:'delete'});
      saved=null;
      enabled=false;
      dialog.close();
      render();
    });
  },'am-danger');
  const save=button(tr('Сохранить'),()=>{
    if(!preview){
      update({action:'save',remote_tasks:draft.remote,key:mask.value.trim(),enabled:enabled||activate,harness:harness.value});
      return;
    }
    saved=draft;
    enabled=enabled||activate;
    dialog.close();
    render();
  },'am-primary');
  actions.append(remove,button(tr('Отмена'),()=>dialog.close()),save);
  dialog.append(header,body,actions);
  root.append(dialog);

  enhanceSelect(harness);
  harness.addEventListener('change',()=>{draft.harness=harness.value;sync();});
  let saved=null,enabled=false,draft,activate,revision='',pending=false,info={};
  function apply(result){
    info=result;
    revision=info.revision;
    enabled=info.enabled;
    saved=info.configured?{remote:!!info.remote_tasks,harness:info.harness||'kotel'}:null;
    render();
  }
  async function update(data){
    if(pending)return;
    pending=true;
    remote.disabled=power.disabled=gear.disabled=save.disabled=remove.disabled=true;
    failure.hidden=true;
    try{
      if(data.action==='save')save.textContent=tr('Проверка ключа…');
      const {result}=await postAPI('/api/openai-settings',{...data,revision},122000);
      if(dialog.open)dialog.close();
      apply(result);
      if(data.action!=='read')void refresh();
    }catch(error){
      const target=dialog.open?failure:status;
      target.hidden=false;
      target.textContent=error.message;
    }finally{
      pending=false;
      remove.disabled=false;
      gear.disabled=!preview&&info.revision===undefined;
      power.disabled=gear.disabled;
      if(dialog.open){
        save.textContent=activate?tr('Сохранить и включить'):tr('Сохранить');
        sync();
      }
    }
  }
  function render(){
    power.setAttribute('aria-checked',String(enabled));
    status.textContent=info.warning||(!saved?tr('Ключ не добавлен'):!enabled?tr('Ключ сохранён, API выключен'):
      harnessLabels.get(saved.harness)+', '+(saved.remote?tr('локальные и удалённые задачи'):tr('только локальные задачи')));
  }
  function sync(){
    remote.disabled=pending;
    remote.setAttribute('aria-checked',String(draft.remote));
    if(preview)mask.value=draft.example?savedMask+(draft.example===1?'1234':'5678'):'';
    example.textContent=draft.example?tr('Заменить'):tr('Подставить пример');
    const allowed=[...harnessLabels].filter(([id])=>id==='kotel'||preview||info.available?.local?.includes(id));
    if([...harness.options].map(o=>o.value).join()!==allowed.map(([id])=>id).join()){
      harness.replaceChildren(...allowed.map(([id,label])=>new Option(label,id)));
    }
    harness.value=draft.harness;
    syncSelects();
    const missing=!harness.value;
    warning.hidden=!missing&&harness.value==='kotel';
    warning.textContent=missing?tr('Выберите установленный Harness.'):
      tr('Стороннему Harness нужен полный доступ к проекту.');
    save.disabled=pending||missing||(preview?!draft.example:!saved&&!mask.value.trim());
  }
  function edit(turnOn){
    activate=turnOn;
    failure.hidden=true;
    mask.value='';
    if(!preview){
      mask.placeholder=saved?savedMask:'sk-…';
      mask.classList.toggle('am-key-saved',!!saved);
      if(saved)mask.setAttribute('aria-description',tr('Оставьте пустым, чтобы сохранить ключ'));
      else mask.removeAttribute('aria-description');
    }
    draft={harness:saved?.harness||'kotel',example:saved?.example||0,remote:!!saved?.remote};
    remove.hidden=!saved;
    save.textContent=activate?tr('Сохранить и включить'):tr('Сохранить');
    sync();
    dialog.showModal();
    body.scrollTop=0;
  }
  render();
  if(preview)requestAnimationFrame(()=>section.scrollIntoView({block:'nearest'}));
  else{
    power.disabled=gear.disabled=true;
    window.refreshAPIKeys=()=>{
      if(!$('agents').querySelector('[data-agent-group=local]'))return;
      if(!section.isConnected)$('agents').append(section);
      if(!dialog.open)update({action:'read'});
    };
  }
};
