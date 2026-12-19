'use strict';

// Local desktop UI build only. Read public metadata from the running client.
// Keep unsaved presentation choices in this window and never retain credentials.
window.initAPIKeys=({$,root,savedKeyField,el,tr,providerIcon,iconButton,askConfirm,enhanceSelect,syncSelects,harnessLabels,show,api,modelName,orderedModels,editSourceModels,initialModels,redraw})=>{
  const sources=new Map();
  const service=(id,name,provider,accept)=>({id,name,provider,accept,harness:'kotel',enabled:false,remote:false,configured:false,selected:null});
  const openai=service('api-openai','OpenAI','codex');
  const google=service('api-google','Google','antigravity',id=>id.startsWith('gemini-'));
  const anthropic=service('api-anthropic','Anthropic','claude');
  for(const source of [openai,google,anthropic])sources.set(source.id,source);

  const button=(label,fn,cls)=>{
    const b=el('button',label,cls);
    b.type='button';
    b.addEventListener('click',fn);
    return b;
  };
  function toggle(label,checked,fn){
    const b=button('',fn,'am-switch');
    b.setAttribute('role','switch');
    b.setAttribute('aria-label',label);
    b.setAttribute('aria-checked',String(checked));
    return b;
  }
  function group(source){return source.name+' API';}
  function selection(source){
    // Seed once. Later changes to an agent must not change the API checkboxes.
    return source.selected??=initialModels(source.provider).filter(id=>!source.accept||source.accept(id));
  }
  const roster=$('api-endpoints-roster');
  let available=[],loaded=false,failed=false;
  function render(){
    roster.querySelectorAll(':scope > [data-source]').forEach(row=>row.remove());
    const rows=document.createDocumentFragment();
    for(const source of sources.values()){
      const card=el('article',undefined,'am-card am-agent-card');
      card.dataset.source=source.id;
      const head=el('div',undefined,'am-agent-head');
      const details=el('div',undefined,'am-access-text');
      const title=el('h4',undefined,'am-provider-heading');
      title.append(providerIcon(source.provider||'local'),el('span',source.name));
      details.append(title);
      const status=source===openai&&failed?tr('Не удалось прочитать настройки OpenAI'):source.note;
      if(status){
        const note=el('p',status,'am-access-note');
        note.id=source.id+'-note';
        details.append(note);
      }
      const actions=el('div',undefined,'am-agent-roster-actions');
      const gear=iconButton(tr('Настройки')+' '+group(source),[],false,()=>edit(source));
      gear.setAttribute('aria-haspopup','dialog');
      gear.replaceChildren($('settings-open').querySelector('svg').cloneNode(true));
      const power=toggle(group(source),source.enabled,()=>{
        if(!source.configured){edit(source);return;}
        source.enabled=!source.enabled;
        render();
        redraw();
        roster.querySelector('[data-source="'+source.id+'"] [role=switch]')?.focus();
      });
      if(status)power.setAttribute('aria-describedby',source.id+'-note');
      gear.disabled=power.disabled=!loaded||(source===openai&&failed);
      actions.append(power,gear);
      head.append(details,actions);
      card.append(head);
      rows.append(card);
    }
    $('api-endpoints-title').after(rows);
  }

  const dialog=el('dialog',undefined,'am-session-dialog');
  dialog.id='api-key-dialog';
  const header=el('div',undefined,'am-dialog-header');
  const title=el('h3');
  title.id='api-key-title';
  title.tabIndex=-1;
  title.autofocus=true;
  dialog.setAttribute('aria-labelledby',title.id);
  const close=$('local-agent-close').cloneNode(true);
  close.removeAttribute('id');
  close.onclick=()=>dialog.close();
  header.append(title,close);
  const body=el('div',undefined,'am-dialog-body am-setup-body');
  const fields=el('div',undefined,'am-agent-settings-rows am-local-settings-rows');
  const actions=el('div',undefined,'am-actions am-end-actions');
  function row(label,control,note){
    const line=el('div',undefined,'am-setting-row');
    const text=el('div',undefined,'am-access-text');
    text.append(el('span',label));
    control.setAttribute('aria-label',label);
    if(note)text.append(el('p',note,'am-access-note'));
    line.append(text,control);
    fields.append(line);
    return line;
  }
  function input(type,placeholder){
    const field=el('input');
    field.type=type;
    field.placeholder=placeholder;
    field.autocomplete='off';
    field.spellcheck=false;
    return field;
  }
  const label=input('text',tr('Например, OpenRouter')),url=input('url','https://example.com/v1'),key=input('password','');
  const keyState=savedKeyField(key);
  label.maxLength=64;
  const customFields=[row(tr('Название'),label),row(tr('Адрес API'),url)];
  row(tr('API-ключ'),key);
  const modelRow=$('agent-models-open').closest('.am-setting-row').cloneNode(true);
  const editModels=modelRow.querySelector('button');
  editModels.id='api-models-open';
  fields.append(modelRow);
  const harness=el('select');
  harness.id='api-key-harness';
  row('Harness',harness);
  const remoteTitle=s=>s.custom?tr('Использовать подключение для удалённых задач'):tr('Использовать ключ для удалённых задач');
  const remote=toggle('',false,()=>remote.setAttribute('aria-checked',String(remote.getAttribute('aria-checked')!=='true')));
  const remoteRow=row(tr('Использовать ключ для удалённых задач'),remote,
    tr('Только для задач, отправленных отсюда на свои компьютеры. Этот компьютер должен оставаться в сети.'));
  remoteRow.querySelector('p').id='api-remote-hint';
  remote.setAttribute('aria-describedby','api-remote-hint');
  const error=el('p',undefined,'am-access-note am-bad');
  error.setAttribute('role','alert');
  body.append(fields,error);
  dialog.append(header,body,actions);
  root.append(dialog);
  enhanceSelect(harness);
  dialog.addEventListener('close',()=>{key.value='';});
  function edit(source){
    const fresh=!sources.has(source.id);
    title.textContent=fresh?tr('Добавить подключение'):group(source);
    customFields.forEach(field=>field.hidden=!source.custom);
    label.value=source.name;
    url.value=source.url||'';

    keyState.reset(source.hasKey,source.custom?tr('Если сервис требует ключ'):tr('Введите API-ключ'));
    harness.replaceChildren(...[...harnessLabels].filter(([id])=>id==='kotel'||available.includes(id)).map(([id,name])=>new Option(name,id)));
    harness.value=source.harness;
    syncSelects();
    const remoteLabel=remoteTitle(source);
    remoteRow.querySelector('.am-access-text > span').textContent=remoteLabel;
    remote.setAttribute('aria-label',remoteLabel);
    remote.setAttribute('aria-checked',String(source.remote));
    let selected=selection(source);
    editModels.onclick=()=>{
      editSourceModels(source.provider,selected,chosen=>{selected=chosen;},source.accept);
    };
    error.hidden=true;
    const invalid=(field,message)=>{
      error.textContent=message;
      error.hidden=false;
      field.focus();
    };
    const save=button(tr('Сохранить'),()=>{
      if(source.custom){
        if(!label.value.trim())return invalid(label,tr('Введите название'));
        if(!url.checkValidity()||!/^https?:\/\//i.test(url.value))return invalid(url,tr('Проверьте адрес API'));
        source.name=label.value.trim();
        source.url=url.value;
        source.note=new URL(url.value).host;
      }else if(!source.configured&&!key.value.trim())return invalid(key,tr('Введите API-ключ'));
      const hasKey=!keyState.removing&&(!!key.value.trim()||!!source.hasKey);
      const configured=!!source.custom||hasKey;
      if(configured&&!harness.value)return invalid(harness,tr('Выберите установленный Harness.'));
      if(!configured)source.enabled=false;
      key.value='';
      Object.assign(source,{selected,configured,hasKey,remote:configured&&remote.getAttribute('aria-checked')==='true',harness:harness.value||'kotel'});
      sources.set(source.id,source);
      dialog.close();
      render();
      redraw();
    },'am-primary');
    actions.replaceChildren();
    if(source.custom&&source.configured){
      const remove=tr('Удалить подключение');
      actions.append(button(remove,()=>askConfirm(remove+'?',group(source),tr('Удалить'),()=>{
        sources.delete(source.id);
        dialog.close();
        render();
        redraw();
      }),'am-danger'));
    }
    actions.append(button(tr('Отмена'),()=>dialog.close()),save);
    dialog.showModal();
    body.scrollTop=0;
  }
  // An older running client cannot save native grants. Leave its network
  // untouched and let the owner inspect this computer in the source picker.
  window.apiSources={
    agentIDs:['antigravity','claude','codex','cursor'],
    name:id=>sources.has(id)?group(sources.get(id)):'',
    provider:id=>sources.get(id)?.provider,
    icon:id=>sources.get(id)?.custom?'local':sources.get(id)?.provider,
    add:()=>edit({...service('api-'+crypto.randomUUID(),''),custom:true}),
    choices:(computer,origin)=>{
      if(!computer||computer.network||computer.id?.startsWith('team-')||computer.id?.startsWith('ta-'))return [];
      return [...sources.values()].filter(s=>s.enabled).flatMap(s=>{
        const source=computer.id?origin:null;
        const remoteDisabled=!!computer.id&&!s.remote;
        const hint=remoteDisabled
          ?tr('В настройках {service} включите «{option}».').replace('{option}',()=>remoteTitle(s)).replace('{service}',()=>group(s))
          :harnessLabels.get(s.harness);
        return orderedModels(selection(s)).map(model=>[
          s.id+':'+model,group(s)+' '+modelName(model),remoteDisabled,hint,undefined,
          source?{source,agent:s.id,model,remoteDisabled}:undefined
        ]);
      });
    }
  };
  render();
  show('models');
  $('models-api').click();
  api('/api/api-source-status').then(({result})=>{
    if(!result||result.warning)throw Error();
    available=result.available?.local||[];
    Object.assign(openai,{configured:result.configured,hasKey:result.configured,enabled:result.enabled,harness:result.harness||'kotel',remote:!!result.remote_tasks});
  }).catch(()=>{failed=true;}).finally(()=>{loaded=true;render();redraw();});
};
