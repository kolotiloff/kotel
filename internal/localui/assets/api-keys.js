'use strict';

// The review window never accepts secrets or sends a configuration request.
const apiKeyPreview=document.currentScript?.hasAttribute('data-preview')===true;
window.initAPIKeys=({$,root,savedKeyField,el,tr,providerIcon,iconButton,askConfirm,postAPI,enhanceSelect,syncSelects,harnessLabels,show,refresh})=>{
  const preview=apiKeyPreview;
  const section=$('api-endpoints-roster');
  const card=el('article',undefined,'am-card am-agent-card');
  const head=el('div',undefined,'am-agent-head');
  const details=el('div',undefined,'am-access-text');
  const heading=el('h4',undefined,'am-provider-heading');
  heading.append(providerIcon('codex'),el('span','OpenAI'));
  const status=el('p',undefined,'am-access-note');
  status.setAttribute('aria-live','polite');
  const hint=el('p',tr('Выберите OpenAI API при создании задачи. Компьютер с ключом должен оставаться в сети.'),'am-access-note');
  hint.id='openai-hint';
  details.append(heading,hint,status);
  const controls=el('div',undefined,'am-agent-roster-actions');
  const button=(text,fn,cls)=>{
    const b=el('button',text,cls);
    b.type='button';
    b.addEventListener('click',fn);
    return b;
  };
  // Only the main desktop loads this module. No new polling or secrets
  // in the shared window snapshot. A stale prompt cannot approve a later copy.
  if(!preview){
    window.startAgentSignIn=(peers)=>{
      const box=el('dialog',undefined,'am-alert'),title=el('h3',tr('Войти на другом компьютере'));
      box.setAttribute('aria-label',title.textContent);
      const target=el('select');target.setAttribute('aria-label',tr('Компьютер'));
      for(const peer of peers){const opt=el('option',peer.name);opt.value=peer.id;target.append(opt);}
      const note=el('p',tr('Kotel проверит установку Antigravity и при необходимости установит CLI.'));
      note.setAttribute('role','status');
      let timer;
      const start=button(tr('Продолжить'),async()=>{
        target.disabled=true;start.disabled=true;
        const request=async(payload)=>{
          try{
            const {result}=await postAPI('/api/cli-sign-in-request',payload);
            if(!box.open)return;
            const labels={installing:tr('Проверяем установку'),checking_login:tr('Проверяем вход'),waiting_for_owner:tr('Ожидаем подтверждения входа'),verifying:tr('Проверяем вход'),ready:tr('Вход выполнен'),expired:tr('Время ожидания истекло'),cancelled:tr('Вход отменён'),busy:tr('Агент занят'),unsupported:tr('Удалённый вход не поддерживается'),failed:tr('Вход не выполнен'),unknown:tr('Не удалось подтвердить вход'),unconfirmed:tr('Компьютер не подтвердил запрос входа')};
            note.textContent=labels[result.state]||tr('Не удалось подтвердить вход');
            if(['installing','checking_login','waiting_for_owner','verifying'].includes(result.state)){
              timer=setTimeout(()=>request({RequestID:result.request_id}),2000);
            }
          }catch(error){note.textContent=error.message;}
        };
        await request({Agent:'antigravity',Computer:target.value});
      },'am-primary');
      const actions=el('div',undefined,'am-actions');
      actions.append(button(tr('Закрыть'),()=>box.close()),start);
      box.append(title,target,note,actions);root.append(box);
      box.addEventListener('close',()=>{clearTimeout(timer);box.remove();},{once:true});
      box.showModal();
    };
    let loginID='',loginDialog;
    window.showAgentSignIn=async(id='')=>{
      if(id===loginID)return;
      loginID=id;
      loginDialog?.close();
      if(!id)return;
      const request=(action,data={})=>postAPI('/api/cli-sign-in',{id,action,...data});
      let prompt;
      try{
        ({result:prompt}=await request('view'));
      }catch{if(loginID===id)loginID='';return;}
      if(id!==loginID||!prompt?.token)return;
      const box=el('dialog',undefined,'am-alert');
      loginDialog=box;
      box.id='cli-sign-in-dialog';
      const title=el('h3',tr('Вход в {agent}').replace('{agent}',()=>prompt.provider));
      title.id='cli-sign-in-title';
      box.setAttribute('aria-labelledby',title.id);
      const target=el('p',tr('Аккаунт будет подключён на компьютере {computer}.').replace('{computer}',()=>prompt.computer+' ('+prompt.peer+')'));
      box.append(title,target);
      if(prompt.device)box.append(el('p',tr('Введите этот код в браузере')),el('code',prompt.device));
      const code=el('input');
      code.type='password';
      code.autocomplete='off';
      code.placeholder=tr('Одноразовый код из браузера');
      code.setAttribute('aria-label',code.placeholder);
      if(prompt.paste)box.append(code);
      const actions=el('div',undefined,'am-actions am-alert-actions');
      const cancel=button(tr('Отмена'),()=>box.close());
      const send=async(action)=>{
        try{
          await request(action,{token:prompt.token,...(action==='submit'?{code:code.value.trim()}:{})});
          if(action==='submit')box.close('submitted');
        }catch(error){show(error.message,'bad');}
      };
      const open=button(tr('Открыть браузер'),()=>send('open'),'am-primary');
      actions.append(cancel,open);
      if(prompt.paste){
        const submit=button(tr('Подтвердить вход'),()=>send('submit'),'am-primary');
        submit.disabled=true;
        code.addEventListener('input',()=>{submit.disabled=!code.value.trim();});
        actions.append(submit);
      }
      box.append(actions);
      box.addEventListener('close',()=>{
        code.value='';
        box.remove();
        if(loginDialog===box)loginDialog=null;
        if(loginID===id&&box.returnValue!=='submitted')send('cancel');
      },{once:true});
      root.append(box);
      box.showModal();
      window.webkit?.messageHandlers?.conversationAudio?.postMessage({action:'approval-attention'});
    };
    let pending='',active;
    window.showOpenAICopy=async(id='')=>{
      if(id===pending)return;
      pending=id;
      active?.close();
      if(!id)return;
      let prompt;
      try{
        ({result:prompt}=await postAPI('/api/openai-settings',{action:'copy-pending',id}));
      }catch{if(id===pending)pending='';return;}
      if(id!==pending||!prompt?.token)return;
      const box=el('dialog',undefined,'am-alert');
      active=box;
      box.id='openai-copy-dialog';
      box.setAttribute('role','alertdialog');
      box.setAttribute('aria-labelledby','openai-copy-title');
      const title=el('h3',tr('Скопировать и включить API-ключ OpenAI?'));
      title.id='openai-copy-title';
      const target=el('p',tr('Получатель')+' — '+prompt.name+' ('+prompt.peer+')');
      const note=el('p',tr('Ключ останется на этом компьютере и сохранится у получателя. Новые задачи Codex на нём будут оплачиваться через этот ключ, даже когда вы не в сети.'),'am-muted');
      const actions=el('div',undefined,'am-actions am-alert-actions');
      const cancel=button(tr('Отмена'),()=>box.close());
      cancel.autofocus=true;
      const approve=button(tr('Скопировать и включить'),()=>box.close('approve'),'am-primary');
      actions.append(cancel,approve);
      box.append(title,target,note,actions);
      root.append(box);
      box.addEventListener('close',async()=>{
        box.remove();
        if(active===box)active=null;
        if(pending!==id)return;
        try{
          await postAPI('/api/openai-settings',{action:'copy-decision',id,token:prompt.token,approve:box.returnValue==='approve'});
        }catch(error){show(error.message,'bad');}
      },{once:true});
      box.showModal();
      // Ask the desktop for attention only after validating this prompt.
      // Keep the approval token, request ID and destination inside the dialog.
      window.webkit?.messageHandlers?.conversationAudio?.postMessage({action:'approval-attention'});
    };
  }
  const toggle=(label,checked,fn)=>{
    const b=button('',fn,'am-switch');
    b.setAttribute('role','switch');
    b.setAttribute('aria-label',label);
    b.setAttribute('aria-checked',String(checked));
    return b;
  };
  const power=toggle(tr('Использовать API OpenAI'),false,()=>{
    if(!saved){edit();return;}
    if(preview){enabled=!enabled;render();return;}
    update({action:'toggle',enabled:!enabled});
  });
  const gear=iconButton(tr('Настройки API OpenAI'),[],false,edit);
  gear.setAttribute('aria-haspopup','dialog');
  gear.replaceChildren($('settings-open').querySelector('svg').cloneNode(true));
  power.setAttribute('aria-describedby',hint.id);
  controls.append(power,gear);
  head.append(details,controls);
  card.append(head);
  card.dataset.source='api-openai';
  $('api-endpoints-title').after(card);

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
  const keyState=savedKeyField(mask,sync);
  mask.addEventListener('input',sync);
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
  harness.setAttribute('aria-label',tr('Harness по умолчанию'));
  fields.append(row(tr('Harness по умолчанию'),harness));
  const warning=el('p',undefined,'am-access-note');
  const failure=el('p',undefined,'am-small am-bad');
  failure.setAttribute('role','alert');
  body.append(fields,warning,failure);
  if(preview)body.append(el('p',tr('Предпросмотр. Ключ тестовый, настройки сети не изменятся.'),'am-small am-muted'));
  const actions=el('div',undefined,'am-actions am-end-actions');
  const keyAction=button('',()=>{
    if(keyState.removing){
      askConfirm(tr('Удалить ключ OpenAI?'),tr('Задачи, запущенные с этим ключом, потеряют доступ к API.'),tr('Удалить'),()=>update({action:'delete'}));
      return;
    }
    if(!preview){
      update({action:'save',key:mask.value.trim(),enabled,harness:harness.value});
      return;
    }
    saved=draft;
    dialog.close();
    render();
  },'am-primary');
  actions.append(keyAction);
  dialog.append(header,body,actions);
  root.append(dialog);

  enhanceSelect(harness);
  harness.addEventListener('change',()=>{
    draft.harness=harness.value;
    if(preview&&saved){saved.harness=draft.harness;render();}
    else if(!preview&&saved&&draft.harness!==saved.harness){void update({action:'harness',harness:draft.harness});}
    sync();
  });
  let saved=null,enabled=false,draft,revision='',pending=false,info={};
  function apply(result){
    info=result;
    revision=info.revision;
    enabled=info.enabled;
    saved=info.configured?{harness:info.harness||'kotel'}:null;
    render();
  }
  async function update(data){
    if(pending)return;
    pending=true;
    power.disabled=gear.disabled=keyAction.disabled=harness.disabled=true;
    syncSelects();
    failure.hidden=true;
    try{
      if(data.action==='save')keyAction.textContent=tr('Проверка ключа…');
      const {result}=await postAPI('/api/openai-settings',{...data,revision},122000);
      if(dialog.open&&(data.action==='save'||data.action==='delete'))dialog.close();
      apply(result);
      if(data.action!=='read')void refresh();
    }catch(error){
      const target=dialog.open?failure:status;
      target.hidden=false;
      target.textContent=error.message;
      if(data.action==='harness')draft.harness=saved?.harness||'kotel';
    }finally{
      pending=false;harness.disabled=false;
      gear.disabled=!preview&&info.revision===undefined;
      power.disabled=gear.disabled;
      if(dialog.open)sync();
    }
  }
  function render(){
    power.setAttribute('aria-checked',String(enabled));
    status.textContent=info.warning||(!saved?tr('Ключ не добавлен'):!enabled?tr('Ключ сохранён, API выключен'):
      tr('По умолчанию')+' — '+(harnessLabels.get(saved.harness)||harnessLabels.get('kotel')));
  }
  function sync(){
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
    const removing=keyState.removing;
    keyAction.textContent=pending&&mask.value.trim()?tr('Проверка ключа…'):
      removing?tr('Удалить ключ'):saved?tr('Заменить ключ'):tr('Подключить');
    keyAction.hidden=!removing&&!(preview?draft.example:mask.value.trim());
    actions.hidden=keyAction.hidden;
    keyAction.disabled=pending||(!removing&&missing);
  }
  function edit(){
    failure.hidden=true;
    if(!preview)keyState.reset(saved,'sk-…');
    draft={harness:saved?.harness||'kotel',example:saved?.example||0};
    sync();
    dialog.showModal();
    body.scrollTop=0;
  }
  render();
  if(preview)requestAnimationFrame(()=>section.scrollIntoView({block:'nearest'}));
  else{
    power.disabled=gear.disabled=true;
    window.refreshAPIKeys=()=>{
      if(!dialog.open)update({action:'read'});
    };
  }
};
