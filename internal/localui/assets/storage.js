// The same page manages a standalone computer, the gateway and paired members.
window.createStoragePage=function({el,tr,postAPI,askConfirm,enhanceSelect,syncSelects,connectionProblem,settingsFailure}){
  const list=document.getElementById('storage-overview'),details=document.getElementById('storage-details');
  const status=document.getElementById('storage-status'),refresh=document.getElementById('storage-refresh');
  const scope=document.getElementById('storage-scope');
  const language=document.documentElement.lang||'ru';
  const amounts=new Intl.NumberFormat(window.amLocale,{maximumFractionDigits:2});
  const size=bytes=>bytes>=1e9?amounts.format(bytes/1e9)+' '+tr('ГБ'):window.formatMegabyteNumber(bytes)+' '+tr('МБ');
  function storageError(error,passive=false){
    if(passive&&connectionProblem(error.message))return;
    status.textContent=settingsFailure(error.message)?'':tr(error.message);
  }
  // Network policies use whole MiB, including policies saved by older clients.
  const bytesPerMiB=1048576;
  const megabytes=mib=>mib*bytesPerMiB/1e6;
  const roundedMB=mb=>Number(mb.toFixed(2));
  function displayNumber(input,key,value){
    if(!key.endsWith('_mib')){input.value=value;return;}
    const mb=megabytes(value),shown=roundedMB(mb);
    input.value=shown;input.title=shown===mb?'':window.formatMegabytes(value*bytesPerMiB,true);
  }
  let view,selected='',generation=0,pendingTimer,picker;
  let saving=Promise.resolve();
  async function selectScope(id){
    await saving;
    selected=id;render();document.getElementById('storage-page').scrollTop=0;
  }
  scope.onchange=()=>selectScope(scope.value);
  let sendingRefresh=false,unconfirmedRefresh=false,readFailed=false,missedReads=0;
  const refreshPending=()=>view?.devices.some(d=>d.refresh?.status==='pending');
  function updateRefreshButton(){
    const busy=sendingRefresh||unconfirmedRefresh||refreshPending();
    refresh.disabled=!!busy&&!readFailed;
    refresh.textContent=readFailed?tr('Повторить'):busy?tr('Обновление замеров'):tr('Проверить место');
  }
  function acceptMeasurements(next){
    if(next.network!==view.network)throw Error(tr('Данные изменились. Обновите хранилище.'));
    // Missing or failed reports must keep the last successful measurement.
    const previous=new Map(view.devices.map(d=>[d.id,d.report]));
    view.devices=next.devices.map(device=>({
      ...device,report:device.report||previous.get(device.id),
    }));
    render(true);
  }
  function watchStorage(delay){
    clearTimeout(pendingTimer);
    const expectsRefresh=unconfirmedRefresh||refreshPending();
    if(!expectsRefresh&&!view.devices.some(d=>d.pending))return;
    pendingTimer=setTimeout(async()=>{
      if(document.getElementById('storage-page').hidden||!details.getClientRects().length)return;
      const ticket=generation;
      let retryDelay;
      try{
        const data=await postAPI('/api/server-action',{action:'storage-status',storage:{network:view.network}},28000);
        if(ticket!==generation)return;
        acceptMeasurements(data.result);
        missedReads=0;readFailed=false;
        // If the original acknowledgement was lost, its outcome is still uncertain.
        if(!unconfirmedRefresh)status.textContent='';
        unconfirmedRefresh=false;updateRefreshButton();
      }catch(error){
        if(ticket!==generation)return;
        readFailed=++missedReads>=2;retryDelay=readFailed?5000:1200;updateRefreshButton();
      }
      watchStorage(retryDelay);
    },delay??(expectsRefresh?1200:5000));
  }
  function button(label,click){
    const b=el('button',label);b.type='button';b.onclick=click;return b;
  }
  async function request(action,device,fields={}){
    const ticket=++generation;
    sendingRefresh=false;unconfirmedRefresh=false;readFailed=false;missedReads=0;clearTimeout(pendingTimer);
    status.textContent='';
    try{
      const data=await postAPI('/api/server-action',{action,device,storage:{network:view?.network||'',revision:view?.revision||'',...fields}},28000);
      if(ticket!==generation)return;
      view=data.result;status.textContent='';render();watchStorage();
    }catch(error){
      if(ticket===generation){storageError(error,action==='storage-list');if(view){updateRefreshButton();watchStorage();}}
      throw error;
    }
  }
  async function load(){
    await saving;
    if(!picker)picker=enhanceSelect(scope);
    try{await request('storage-list','');}catch(_){}
  }
  refresh.onclick=async()=>{
    if(readFailed){missedReads=0;readFailed=false;updateRefreshButton();watchStorage(0);return;}
    if(!view){await load();return;}
    if(sendingRefresh||unconfirmedRefresh||refreshPending())return;
    sendingRefresh=true;updateRefreshButton();
    const ticket=++generation,network=view.network;
    clearTimeout(pendingTimer);status.textContent='';
    try{
      await saving;
      if(ticket!==generation)return;
      const data=await postAPI('/api/server-action',{action:'storage-refresh',storage:{network}},28000);
      if(ticket!==generation)return;
      acceptMeasurements(data.result);
    }catch(error){
      if(ticket!==generation)return;
      storageError(error);
      unconfirmedRefresh=error.state==='unconfirmed';
    }finally{
      if(ticket===generation){sendingRefresh=false;updateRefreshButton();watchStorage();}
    }
  };
  function row(parent,name,control){
    const line=el('div',undefined,'am-setting-row');
    const label=el('label',name,'am-access-text');
    label.htmlFor=control.id;line.append(label,control);parent.append(line);
  }
  function toggle(parent,key,name,on){
    const control=el('button');control.type='button';
    control.id='storage-'+key;control.className='am-switch';control.setAttribute('role','switch');
    control.setAttribute('aria-checked',String(on));row(parent,name,control);return control;
  }
  function rules(device){
    const local=!!device, id=device?.id||'', override=view.rules.overrides[id];
    const current=override||view.rules.default;
    const network=view.network;
    const box=el('section',undefined,'am-card am-storage-rules');
    box.append(el('h3',local?tr('Правила компьютера'):tr('Правила сети'),'am-settings-card-title'));
    const rows=el('div',undefined,'am-local-settings-rows');box.append(rows);
    const reset=button(tr('Использовать правила сети'),()=>{
      const revision=view.revision;
      const apply=()=>request('storage-rules',id,{network,revision});
      if(risk(values(),view.rules.default))confirmRetention(apply);
      else apply().catch(()=>{});
    });
    const values=()=>view.rules.overrides[id]||view.rules.default;
    function risk(from,to){
      return to.auto&&to.trim_pictures&&(!from.auto||!from.trim_pictures||to.keep<from.keep||to.limit_mib<from.limit_mib||to.reserve_mib>from.reserve_mib);
    }
    function confirmRetention(apply){
      askConfirm(tr('Изменить автоочистку?'),tr('При достижении лимита старые изображения будут удалены, в том числе единственные копии. Тексты отчётов сохранятся.'),tr('Применить'),apply);
    }
    function edit(control,key,value){
      const before=values()[key];
      const display=v=>{
        if(control.type==='number')displayNumber(control,key,v);
        else control.setAttribute('aria-checked',String(v));
      };
      if(value===before){display(before);return;}
      const confirmed=risk(values(),{...values(),[key]:value});
      const apply=()=>{
        const run=async()=>{
          if(view.network!==network||values()[key]!==before)throw Error(tr('Данные изменились. Обновите хранилище.'));
          const revision=view.revision,policy={...values(),[key]:value};
          if(!confirmed&&risk(values(),policy))throw Error(tr('Данные изменились. Обновите хранилище.'));
          const res=await postAPI('/api/server-action',{action:'storage-rules',device:id,storage:{network,revision,policy}},28000);
          if(view.network===network){
            view=res.result;reset.hidden=!view.rules.overrides[id];display(value);status.textContent='';
          }
        };
        const operation=saving.then(run);
        control.disabled=true;
        saving=operation.catch(error=>{display(before);storageError(error);}).finally(()=>{control.disabled=false;});
        return operation;
      };
      if(confirmed){display(before);confirmRetention(apply);}
      else{display(value);apply();}
    }
    for(const [key,name] of [['auto',tr('Автоочистка при нехватке места')],['trim_pictures',tr('Разрешить удалять старые изображения задач')]]){
      const control=toggle(rows,key,name,current[key]);
      control.onclick=()=>edit(control,key,control.getAttribute('aria-checked')!=='true');
    }
    const fields=[['limit_mib',tr('Лимит Котла, MB'),128,1048576],['reserve_mib',tr('Оставлять свободно, MB'),128,1048576],['keep',tr('Защищать вложения последних задач'),1,10000]];
    if(!local||id===view.host)fields.push(['chat_mib',tr('Лимит вложений общего чата, MB'),1,512]);
    for(const [key,name,min,max] of fields){
      const capacity=key.endsWith('_mib');
      const input=el('input');input.type='number';input.required=true;
      input.inputMode=capacity?'decimal':'numeric';input.step=capacity?'any':'1';
      // Both an exact boundary and its displayed, rounded value can be entered.
      input.min=capacity?Math.min(megabytes(min),roundedMB(megabytes(min))):min;
      input.max=capacity?Math.max(megabytes(max),roundedMB(megabytes(max))):max;
      input.id='storage-'+key;displayNumber(input,key,current[key]);row(rows,name,input);
      input.onchange=()=>{
        if(!input.reportValidity())return;
        const value=input.valueAsNumber;
        edit(input,key,capacity?Math.round(value*1e6/bytesPerMiB):value);
      };
      input.onkeydown=e=>{if(e.key==='Enter'){e.preventDefault();if(input.reportValidity())input.blur();}};
    }
    if(local){
      reset.hidden=!override;
      const actions=el('div',undefined,'am-actions');actions.append(reset);box.append(actions);
    }
    return box;
  }
  function cleanup(device,kind){
    const r=device.report,cache=kind==='cache';
    const chat=kind==='chat-pictures';
    const action=cache?tr('Очистить кэш'):chat?tr('Очистить вложения общего чата'):tr('Удалить старые изображения');
    const text=cache?tr('Устаревшие пакеты обновлений')+' — '+size(r.cache)+'. '+tr('Текущая версия, задачи и переписка сохранятся.'):chat?tr('Прочитанные старые изображения исчезнут из общего чата у команды. Сообщения сохранятся.')+' '+size(r.old_chat_bytes):
      tr('Изображения будут удалены с этого компьютера. Текст отчётов сохранится.')+' '+r.count+' ('+size(r.old_images)+').';
    askConfirm(action,device.name+'. '+text,action,()=>request('storage-clean',device.id,{kind,preview:r.preview}));
  }
  const refreshLabels=new Map([
    ['pending',tr('Идёт замер')],
    ['fresh',tr('Обновлено')],
    ['error',tr('Ошибка замера')],
    ['offline',tr('Не в сети')],
    ['timeout',tr('Время ожидания истекло')],
    ['unsupported',tr('Требуется обновление Котла')],
  ]);
  function appendRefreshStatus(container,d){
    const label=refreshLabels.get(d.refresh?.status);
    if(!label)return;
    const detail=connectionProblem(d.refresh.detail)?'':d.refresh.detail;
    const message=detail&&d.refresh.status==='error'?label+'. '+detail:label;
    const state=el('div',message,'am-small am-muted');
    if(detail)state.title=detail;
    container.append(state);
  }
  function render(preserveRules=false){
    const keepRules=preserveRules&&(!selected||view.devices.some(d=>d.id===selected));
    const rulesBox=keepRules?details.querySelector('.am-storage-rules'):null;
    list.replaceChildren();
    if(rulesBox)details.querySelector(':scope > section:not(.am-storage-rules)')?.remove();
    else details.replaceChildren();
    updateRefreshButton();
    if(selected==='local')selected=view.self;
    const roster=document.getElementById('storage-roster');
    if(!view.network)selected=view.self;
    const d=view.devices.find(device=>device.id===selected);
    document.getElementById('storage-scope-row').hidden=!view.network;
    const sameOptions=preserveRules&&scope.options.length===view.devices.length+1&&view.devices.every((device,i)=>{
      const option=scope.options[i+1];return option.value===device.id&&option.text===device.name;
    });
    if(!sameOptions){
      scope.replaceChildren(new Option(tr('Моя сеть'),''));
      for(const device of view.devices)scope.add(new Option(device.name,device.id));
      scope.disabled=false;scope.value=d?.id||'';syncSelects();
    }
    roster.hidden=!!d;
    for(const d of view.devices){
      const entry=el('tr',undefined,'am-stats-task am-storage-device');
      const open=async()=>{await selectScope(d.id);picker.focus({preventScroll:true});};
      const name=button(d.name,open);name.className='am-storage-name';
      const first=el('td');first.append(name);
      entry.append(first);entry.onclick=event=>{if(!event.target.closest('button'))open();};
      const measure=el('td',undefined,'am-muted');
      if(d.report){
        entry.append(el('td',size(d.report.total)),el('td',size(d.report.free)));
        const date=new Date(d.report.measured),today=new Date();
        const format=date.toDateString()===today.toDateString()?{timeStyle:'short'}:{dateStyle:'short',timeStyle:'short'};
        const time=el('time',date.toLocaleString(language,format));
        time.dateTime=d.report.measured;time.title=date.toLocaleString(language);measure.append(time);
      }else{
        entry.append(el('td','—'),el('td','—'));
        if(!refreshLabels.has(d.refresh?.status))measure.append(tr('Нет замера'));
      }
      appendRefreshStatus(measure,d);
      entry.append(measure);list.append(entry);
    }
    if(!d){selected='';if(!rulesBox)details.append(rules());return;}
    const summary=el('section',undefined,'am-card');
    const head=el('div',undefined,'am-card-head');
    head.append(el('h3',tr('Последний замер'),'am-settings-card-title'));
    summary.append(head);details.insertBefore(summary,rulesBox);
    appendRefreshStatus(summary,d);
    if(d.report){
      const r=d.report;
      const measured=new Date(r.measured);
      const stamp=el('time',measured.toLocaleString(language,{dateStyle:'short',timeStyle:'short'}),'am-small am-muted');
      stamp.dateTime=r.measured;stamp.title=measured.toLocaleString(language);head.append(stamp);
      const p=view.rules.overrides[d.id]||view.rules.default;
      if(r.free<p.reserve_mib*bytesPerMiB||r.total>p.limit_mib*bytesPerMiB)summary.append(el('p',tr('Достигнут лимит хранения или резерв свободного места.'),'am-warn-text'));
      for(const [label,n] of [[tr('Занято Котлом'),r.total],[tr('Свободно на диске'),r.free],[tr('Базы данных'),r.databases],[tr('Из них база шлюза'),r.gateway_bytes],[tr('Изображения задач в базах'),r.images],[tr('Изображения общего чата на шлюзе'),r.chat_bytes],[tr('Пакеты обновлений'),r.packages]]){
        if(label===tr('Изображения общего чата на шлюзе')&&d.id!==view.host)continue;
        const line=el('div',undefined,'am-card-head');line.append(el('span',label),el('span',size(n)));summary.append(line);
      }
      for(const [kind,label,n] of [['cache',tr('Очистить кэш'),r.cache],['pictures',tr('Удалить старые изображения'),r.old_images],['chat-pictures',tr('Очистить вложения общего чата'),r.old_chat_bytes]]){
        if(kind==='chat-pictures'&&d.id!==view.host)continue;
        if(!n)continue;
        const b=button(label+' ('+size(n)+')',()=>cleanup(d,kind));b.disabled=!!d.pending;
        const actions=el('div',undefined,'am-actions');actions.append(b);summary.append(actions);
      }
    }else summary.append(el('p',tr('Нет замера'),'am-small am-muted'));
    if(d.pending||d.result&&!connectionProblem(d.result))summary.append(el('p',d.pending?tr('Очистка ожидает подтверждения компьютера'):d.result,'am-small'));
    if(!rulesBox)details.append(rules(d));
  }
  return load;
};
