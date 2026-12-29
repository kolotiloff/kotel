// The same page manages a standalone computer, the gateway and paired members.
window.createStoragePage=function({el,tr,postAPI,askConfirm}){
  const list=document.getElementById('storage-overview'),details=document.getElementById('storage-details');
  const status=document.getElementById('storage-status'),refresh=document.getElementById('storage-refresh');
  const language=document.documentElement.lang||'ru';
  const unit=new Intl.NumberFormat(language,{maximumFractionDigits:1});
  const size=n=>n>=1e9?unit.format(n/1e9)+' '+tr('ГБ'):unit.format(n/1e6)+' '+tr('МБ');
  let view,selected='',generation=0,pendingTimer;
  function watchCleanup(){
    clearTimeout(pendingTimer);
    if(!view.devices.some(d=>d.pending))return;
    pendingTimer=setTimeout(async()=>{
      if(document.getElementById('storage-page').hidden||!details.getClientRects().length)return;
      const ticket=generation;
      try{
        const data=await postAPI('/api/server-action',{action:'storage-list'},28000);
        if(ticket!==generation||data.result.network!==view.network)return;
        const previous=view.devices.find(d=>d.id===selected),next=data.result.devices.find(d=>d.id===selected);
        view=data.result;
        if(previous?.pending&&!next?.pending){
          const currentRules=details.querySelector('fieldset');
          render();
          if(currentRules&&next)details.querySelector('fieldset')?.replaceWith(currentRules);
        }
      }catch(error){if(ticket===generation)status.textContent=error.message;}
      if(ticket===generation)watchCleanup();
    },5000);
  }
  function button(label,click){
    const b=el('button',label);b.type='button';b.onclick=click;return b;
  }
  async function request(action,device,fields={}){
    const ticket=++generation;
    status.textContent=tr('Загрузка…');
    try{
      const data=await postAPI('/api/server-action',{action,device,storage:{network:view?.network||'',revision:view?.revision||'',...fields}},28000);
      if(ticket!==generation)return;
      view=data.result;status.textContent='';render();watchCleanup();
    }catch(error){if(ticket===generation)status.textContent=error.message;throw error;}
  }
  async function load(target){
    if(target==='local')selected='local';
    if(target==='network')selected='';
    try{await request('storage-list','');}catch(_){}
  }
  refresh.onclick=load;
  function row(parent,name,control){
    const label=el('label',undefined,'am-field am-inline-setting');label.append(el('span',name),control);parent.append(label);
  }
  function rules(device){
    const local=!!device, id=device?.id||'', override=view.rules.overrides[id];
    const current=override||view.rules.default;
    const revision=view.revision,network=view.network;
    const box=el('fieldset',undefined,'am-storage-rules');
    box.append(el('legend',local?tr('Правила компьютера')+' — '+device.name:tr('Правила сети')));
    const automatic=el('input');automatic.type='checkbox';automatic.checked=current.auto;
    row(box,tr('Автоочистка при нехватке места'),automatic);
    const trim=el('input');trim.type='checkbox';trim.checked=!!current.trim_pictures;
    row(box,tr('Разрешить удалять старые изображения задач'),trim);
    const limits={};
    for(const [key,name,min,max] of [['limit_mib',tr('Лимит Котла, МиБ'),128,1048576],['reserve_mib',tr('Оставлять свободно, МиБ'),128,1048576],['keep',tr('Сохранять последние завершённые задачи'),1,10000]]){
      const n=el('input');n.type='number';n.required=true;n.min=min;n.max=max;n.value=current[key];limits[key]=n;row(box,name,n);
    }
    if(!local||id===view.host){
      const n=el('input');n.type='number';n.required=true;n.min=1;n.max=512;n.value=current.chat_mib;limits.chat_mib=n;
      row(box,tr('Лимит вложений общего чата, МиБ'),n);
    }
    const save=button(tr('Сохранить'),async()=>{
      const policy={...current,auto:automatic.checked,trim_pictures:trim.checked};
      for(const [key,n] of Object.entries(limits)){if(!n.reportValidity())return;policy[key]=n.valueAsNumber;}
      const apply=()=>request('storage-rules',id,{policy,revision,network});
      if(policy.auto&&policy.trim_pictures&&(!current.trim_pictures||!current.auto||policy.keep<current.keep||policy.limit_mib<current.limit_mib||policy.reserve_mib>current.reserve_mib)){
        askConfirm(tr('Изменить автоочистку?'),tr('При достижении лимита старые изображения будут удалены, в том числе единственные копии. Тексты отчётов сохранятся.'),tr('Сохранить'),apply);
      }else try{await apply();}catch(_){}
    });
    box.append(save);
    if(local&&override)box.append(button(tr('Использовать правила сети'),()=>request('storage-rules',id,{revision,network}).catch(()=>{})));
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
  function render(){
    list.replaceChildren();details.replaceChildren();
    if(selected==='local')selected=view.self;
    const network=button(tr('Правила сети'),()=>{selected='';render();});
    network.setAttribute('aria-pressed',String(!selected));
    list.append(network);
    const header=el('div',undefined,'am-storage-columns am-small am-muted');
    for(const text of [tr('Компьютер'),tr('Занято Котлом'),tr('Свободно на диске'),tr('Последний замер')])header.append(el('span',text));
    list.append(header);
    for(const d of view.devices){
      const b=button('',()=>{selected=d.id;render();});b.className='am-storage-device am-storage-columns';
      b.setAttribute('aria-pressed',String(d.id===selected));
      b.append(el('strong',d.name+(view.network&&d.id===view.host?' ('+tr('Шлюз')+')':'')));
      if(d.report){
        b.append(el('span',size(d.report.total)),el('span',size(d.report.free)));
        b.append(el('small',new Date(d.report.measured).toLocaleTimeString(language,{hour:'2-digit',minute:'2-digit'}),'am-muted'));
        b.title=new Date(d.report.measured).toLocaleString(language);
      }else b.append(el('span',tr('Нет замера'),'am-muted'));
      list.append(b);
    }
    const d=view.devices.find(d=>d.id===selected);
    if(!d){selected='';details.append(rules());return;}
    details.append(el('h3',d.name));
    if(d.report){
      const r=d.report;
      details.append(el('p',tr('Последний замер')+' '+new Date(r.measured).toLocaleString(language),'am-small am-muted'));
      const p=view.rules.overrides[d.id]||view.rules.default;
      if(r.free<p.reserve_mib*1048576||r.total>p.limit_mib*1048576)details.append(el('p',tr('Достигнут лимит хранения или резерв свободного места.'),'am-warn-text'));
      for(const [label,n] of [[tr('Занято Котлом'),r.total],[tr('Свободно на диске'),r.free],[tr('Базы данных'),r.databases],[tr('Из них база шлюза'),r.gateway_bytes],[tr('Изображения задач в базах'),r.images],[tr('Изображения общего чата на шлюзе'),r.chat_bytes],[tr('Пакеты обновлений'),r.packages]]){
        if(label===tr('Изображения общего чата на шлюзе')&&d.id!==view.host)continue;
        const line=el('div',undefined,'am-theme-setting');line.append(el('span',label),el('span',size(n)));details.append(line);
      }
      for(const [kind,label,n] of [['cache',tr('Очистить кэш'),r.cache],['pictures',tr('Удалить старые изображения'),r.old_images],['chat-pictures',tr('Очистить вложения общего чата'),r.old_chat_bytes]]){
        if(kind==='chat-pictures'&&d.id!==view.host)continue;
        const b=button(label+' ('+size(n)+')',()=>cleanup(d,kind));b.disabled=!!d.pending||!n;details.append(b);
      }
    }
    if(d.pending||d.result)details.append(el('p',d.pending?tr('Очистка ожидает подтверждения компьютера'):d.result,'am-small'));
    details.append(rules(d));
  }
  return load;
};
