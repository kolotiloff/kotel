'use strict';

// The review window never accepts secrets or sends a configuration request.
const apiKeyPreview=document.currentScript?.hasAttribute('data-preview')===true;
window.initAPIKeys=({$,root,el,tr,providerIcon,iconButton,computerOptions,askConfirm,postAPI,enhanceSelect,syncSelects,harnessLabels,show,refresh})=>{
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
  const source=el('span');
  fields.append(row(tr('API-ключ'),key),row(tr('Ключ хранится на'),source));
  const harness=el('select');
  harness.id='api-key-harness';
  harness.setAttribute('aria-label','Harness');
  fields.append(row('Harness',harness));
  const machines=el('div',undefined,'am-agent-settings-rows am-local-settings-rows');
  const note=el('p',undefined,'am-access-note');
  const warning=el('p',undefined,'am-access-note');
  const failure=el('p',undefined,'am-small am-bad');
  failure.setAttribute('role','alert');
  body.append(fields,note,warning,machines,failure);
  body.append(el('p',preview?tr('Предпросмотр. Ключ тестовый, настройки сети не изменятся.'):tr('В списке только компьютеры с поддержкой API. По сети передаются запросы, ключ остаётся здесь.'),'am-small am-muted'));
  const actions=el('div',undefined,'am-actions am-end-actions');
  const remove=button(tr('Удалить ключ'),()=>{
    askConfirm(tr('Удалить ключ OpenAI?'),tr('Доступ по этому ключу отключится на всех выбранных компьютерах.'),tr('Удалить'),()=>{
      if(!preview)return update({action:'delete'});
      saved=null;
      enabled=false;
      dialog.close();
      render();
    });
  },'am-danger');
  const save=button(tr('Сохранить'),()=>{
    if(!preview){
      update({action:'save',devices:[...draft.ids],key:mask.value.trim(),enabled:enabled||activate,harness:harness.value});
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
    saved=info.configured?{ids:new Set(info.devices),harness:info.harness||'kotel'}:null;
    render();
  }
  async function update(data){
    if(pending)return;
    pending=true;
    power.disabled=gear.disabled=save.disabled=remove.disabled=true;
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
      power.disabled=gear.disabled||!!info.source&&!saved;
      if(dialog.open){
        save.textContent=activate?tr('Сохранить и включить'):tr('Сохранить');
        sync();
      }
    }
  }
  const switches=new Map();
  function render(){
    power.setAttribute('aria-checked',String(enabled||!!info.source&&!saved));
    if(info.warning){status.textContent=info.warning;return;}
    if(info.source&&!enabled){status.textContent=tr('Ключ хранится на')+' '+info.source+', '+harnessLabels.get(info.source_harness);return;}
    const names=computerOptions().filter(([id])=>saved?.ids.has(id)).map(([,name])=>name);
    status.textContent=!saved?tr('Ключ не добавлен'):!enabled?tr('Ключ сохранён, API выключен'):
      harnessLabels.get(saved.harness)+', '+(names.length&&names.length<=2?names.join(', '):tr('Компьютеры')+' ('+saved.ids.size+')');
    if(info.model_count)status.textContent+=', '+tr('моделей API')+' '+info.model_count;
  }
  const all=toggle(tr('Все компьютеры'),false,()=>{
    draft.ids=draft.ids.size===switches.size?new Set():new Set(switches.keys());
    sync();
  });
  function sync(){
    if(preview)mask.value=draft.example?'••••••••••••'+(draft.example===1?'1234':'5678'):'';
    example.textContent=draft.example?tr('Заменить'):tr('Подставить пример');
    for(const [id,sw] of switches)sw.setAttribute('aria-checked',String(draft.ids.has(id)));
    all.setAttribute('aria-checked',String(draft.ids.size===switches.size));
    const allowed=[...harnessLabels].filter(([id])=>id==='kotel'||draft.ids.size&&[...draft.ids].every(device=>
      preview||(info.available?.[device]||[]).includes(id)));
    if([...harness.options].map(o=>o.value).join()!==allowed.map(([id])=>id).join()){
      harness.replaceChildren(...allowed.map(([id,label])=>new Option(label,id)));
    }
    harness.value=draft.harness;
    syncSelects();
    const missing=!harness.value;
    warning.hidden=!missing&&harness.value==='kotel';
    warning.textContent=missing?tr('Выберите Harness, доступный на всех выбранных компьютерах.'):
      tr('Стороннему Harness нужен полный доступ к проекту.');
    note.textContent=tr('Для задач отсюда выбранные компьютеры используют этот ключ. При ручном запуске на них сначала используется свой включённый ключ, если его нет — этот.');
    save.disabled=pending||missing||!draft.ids.size||(preview?!draft.example:!saved&&!mask.value.trim());
  }
  function edit(turnOn){
    activate=turnOn;
    const devices=computerOptions().filter(([id])=>preview||id==='local'||info.available?.[id]?.includes('kotel')||saved?.ids.has(id));
    source.textContent=devices[0][1];
    failure.hidden=true;
    mask.value='';
    if(!preview)mask.placeholder=saved?tr('Оставьте пустым, чтобы сохранить ключ'):'sk-…';
    draft={harness:saved?.harness||'kotel',example:saved?.example||0,ids:new Set(devices.filter(([id])=>saved?saved.ids.has(id):id==='local').map(([id])=>id))};
    switches.clear();
    machines.replaceChildren(row(tr('Все компьютеры'),all));
    for(const [id,label] of devices){
      const sw=toggle(label,false,()=>{
        if(draft.ids.has(id))draft.ids.delete(id);
        else draft.ids.add(id);
        sync();
      });
      switches.set(id,sw);
      machines.append(row(label,sw));
    }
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
