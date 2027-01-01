'use strict';

// The desktop owns this panel. Chat text is never interpreted as task markup.
window.initTeamChat=function({chatAgentLabel,taskSidebarPreview,narrowSidebar,openTaskNotification,syncDictation,finishDictation,activityLoader,popMenu,composerAttachmentCard,composerAttachmentBytes,$,root,el,tr,actionCount,sizeComposer,iconButton,sections,views,show,recall,remember,postAPI,addNotice,closeNotice,askConfirm}){
  const paths=['M5 4h14a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2h-9l-5 3v-3a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2Z','M7 9h10M7 13h6'];
  const button=(label,fn,cls)=>{
    const b=el('button',label,cls);
    b.type='button';b.addEventListener('click',fn);return b;
  };
  const hint=text=>el('p',text,'am-small am-muted');
  const label=tr('Чат');
  const trigger=iconButton(label,paths,false,()=>{
    // The total includes private session threads and rooms outside the open project.
    const target=pref('badge')&&unreadRoom(view?.rooms||[]);
    if(!target&&!drawer.hidden){close();return;}
    open(target?.id||room);
  });
  trigger.id='team-chat-open';
  trigger.setAttribute('aria-controls','team-chat');
  trigger.setAttribute('aria-expanded','false');
  const triggerLabel=el('span',label);trigger.append(triggerLabel);
  const badge=el('span',undefined,'am-team-badge');
  badge.hidden=true;trigger.append(badge);
  const drawer=el('aside',undefined,'am-team-chat');
  drawer.id='team-chat';drawer.hidden=true;drawer.setAttribute('aria-label',label);
  // Move one control so the badge, focus target and unread-room choice
  // stay consistent when the sidebar disappears or the window narrows.
  function placeTrigger(){
    const side=taskSidebarPreview&&!narrowSidebar.matches&&!root.classList.contains('am-nav-collapsed');
    trigger.classList.toggle('am-chat-side-entry',side);
    trigger.classList.toggle('am-quiet-button',side);
    trigger.classList.toggle('am-icon-btn',!side);
    trigger.classList.toggle('am-chrome-icon',!side);
    triggerLabel.hidden=!side;
    trigger.hidden=!side&&!drawer.hidden;
    if(side)$('task-new').after(trigger);
    else $('list-toggle').before(trigger);
  }
  placeTrigger();
  narrowSidebar.addEventListener('change',placeTrigger);
  const head=el('header'),title=el('h3',label),subtitle=el('span',undefined,'am-small am-muted');
  const caption=el('div',undefined,'am-team-caption'),railTitle=el('span',tr('Чаты'),'am-team-rail-title');
  caption.append(title,subtitle);subtitle.hidden=railTitle.hidden=true;
  let listing=false,wide=false;
  const settings=iconButton(tr('Настройки чата'),[],false,()=>show('teamchat'));
  settings.replaceChildren($('settings-open').querySelector('svg').cloneNode(true));
  const dismiss=iconButton(tr('Закрыть'),['M6 6l12 12M18 6 6 18'],false,close);
  const members=iconButton(tr('Участники'),['M15 20v-1a5 5 0 0 0-5-5H7a5 5 0 0 0-5 5v1','M12 7a3.5 3.5 0 1 1-7 0 3.5 3.5 0 1 1 7 0','M16 4a3.5 3.5 0 0 1 0 6.5M18 14a5 5 0 0 1 4 5v1'],false,()=>showMembers(true));
  members.id='team-chat-members';members.hidden=true;
  const count=el('span'),requests=el('span',undefined,'am-team-pending');
  members.append(count,requests);members.setAttribute('aria-controls','team-chat-roster');
  const back=iconButton(tr('Назад'),['M20 12H4M11 5l-7 7 7 7'],false,()=>{
    if(!roster.hidden)showMembers(false);
    else if(current()?.session)choose(current().sessionParent);
    else showProjects(!listing);
  });
  back.hidden=true;
  const otherUnread=el('span',undefined,'am-team-unread');
  otherUnread.hidden=true;
  head.tabIndex=0;
  head.setAttribute('role','group');
  head.setAttribute('aria-label',tr('Перемещать чат стрелками'));
  head.append(railTitle,back,otherUnread,caption,members,settings,dismiss);
  function showClippedName({currentTarget:label}){
    if(label.scrollWidth>label.clientWidth)label.title=label.textContent;
    else label.removeAttribute('title');
  }
  title.addEventListener('pointerenter',showClippedName);
  const status=el('p',undefined,'am-small am-muted');
  status.setAttribute('role','status');status.hidden=true;
  const thread=el('div',undefined,'am-team-conversation');
  const picker=el('section',undefined,'am-team-picker');
  picker.hidden=true;picker.id='team-chat-list';picker.setAttribute('aria-label',tr('Список чатов'));
  const search=el('input'),list=el('div',undefined,'am-team-projects');
  search.type='search';search.placeholder=tr('Поиск по названию');search.setAttribute('aria-label',search.placeholder);
  search.oninput=renderProjects;
  const pickerTitle=el('h3',tr('Проекты'));
  picker.append(pickerTitle,search,list);
  const body=el('div',undefined,'am-team-body');
  const roster=el('section',undefined,'am-team-roster');
  roster.id='team-chat-roster';roster.hidden=true;roster.setAttribute('aria-label',tr('Участники'));
  const feed=el('div',undefined,'am-team-feed');
  feed.setAttribute('role','region');feed.setAttribute('aria-label',tr('Сообщения команды'));feed.tabIndex=0;
  const composer=el('form',undefined,'am-team-composer am-compose');
  const field=el('div',undefined,'am-compose-field');
  const entry=el('div',undefined,'am-compose-entry'),input=el('textarea');
  entry.append(input);
  let dictating=false;
  input.rows=1;input.placeholder=tr('Написать сообщение…');input.setAttribute('aria-label',input.placeholder);
  const send=button('',submit,'am-send-icon');
  const arrow=$('shared-note-send').querySelector('svg').cloneNode(true);
  send.append(arrow);
  const warning=hint(tr('Состав чата изменился. Проверьте участников.'));
  warning.hidden=true;
  const attach=button('',choosePictures,'am-send-icon am-quiet-button');
  attach.id='team-chat-add';attach.title=tr('Прикрепить файлы');attach.setAttribute('aria-label',attach.title);
  attach.append($('task-draft-add').querySelector('svg').cloneNode(true));
  const bar=el('div',undefined,'am-composer-attachments');
  bar.hidden=true;bar.setAttribute('role','group');bar.setAttribute('aria-label',tr('Вложения'));
  field.append(bar,attach,entry,send);composer.append(field,warning);composer.hidden=true;
  function separator(name,cls,horizontal=false){
    const grip=el('div',undefined,'am-team-resize '+cls);
    grip.tabIndex=0;
    grip.setAttribute('role','separator');
    grip.setAttribute('aria-orientation',horizontal?'horizontal':'vertical');
    grip.setAttribute('aria-label',name);
    return grip;
  }
  const handle=separator(tr('Ширина чата'),'am-team-left');
  const bottomEdge=separator(tr('Высота чата'),'am-team-bottom',true);
  const divider=separator(tr('Ширина списка чатов'),'am-team-divider');
  const rightEdge=el('div',undefined,'am-team-resize am-team-right');
  const corner=el('div',undefined,'am-team-resize am-team-corner');
  const jump=button('',()=>{
    if(newer)pageHistory('latest');
    else feed.scrollTo({top:feed.scrollHeight,behavior:'smooth'});
  },'am-to-bottom am-team-jump');
  jump.title=tr('К последним сообщениям');
  jump.setAttribute('aria-label',jump.title);
  jump.append($('to-bottom').querySelector('svg').cloneNode(true));
  jump.hidden=true;
  const typing=el('div',undefined,'am-team-typing am-small am-muted');
  typing.setAttribute('role','status');typing.hidden=true;
  const connection=el('span',tr('Нет связи'),'am-team-connection am-small am-muted');
  connection.hidden=true;
  connection.setAttribute('role','status');
  connection.title=tr('Нет связи с чатом. Сообщения будут ждать подключения.');
  thread.append(connection,feed,jump,typing,composer);
  body.append(picker,thread,roster);
  list.addEventListener('keydown',e=>{
    const rows=[...list.querySelectorAll('button')],i=rows.indexOf(e.target);
    if(i<0)return;
    const target={ArrowUp:i-1,ArrowDown:i+1,Home:0,End:rows.length-1}[e.key];
    if(target==null)return;
    e.preventDefault();rows[Math.max(0,Math.min(rows.length-1,target))].focus();
  });
  drawer.append(head,status,body,handle,rightEdge,bottomEdge,corner,divider);
  const workspace=root.querySelector('.am-window');
  workspace.append(drawer);
  // Keep the same room, draft, scroll position and single notification loop.
  const positionKey='kotel-chat-position';
  let origin,left=0,down=0,drag;
  const minListWidth=152;
  let floatWidth,floatHeight,listWidth=184;
  function place(x=origin?.x,y=origin?.y){
    if(drawer.hidden)return;
    const maxX=Math.max(0,workspace.clientWidth-drawer.offsetWidth);
    const maxY=Math.max(0,workspace.clientHeight-drawer.offsetHeight);
    left=Math.max(0,Math.min(x??maxX/2,maxX));
    down=Math.max(0,Math.min(y??maxY/2,maxY));
    drawer.style.transform='translate('+left+'px,'+down+'px)';
  }
  function moveTo(x,y){
    place(x,y);
    origin={x:left,y:down};
  }
  function savePosition(){
    if(origin)remember(positionKey,JSON.stringify({x:left,y:down}));
    drawer.dispatchEvent(new Event('chatmove'));
  }
  head.onpointerdown=e=>{
    if(e.button!==0||!e.isPrimary||e.target.closest('button'))return;
    drag={x:e.clientX-left,y:e.clientY-down};
    head.setPointerCapture(e.pointerId);
    head.classList.add('am-dragging');
    e.preventDefault();
  };
  head.onpointermove=e=>{
    if(!drag||!head.hasPointerCapture(e.pointerId))return;
    moveTo(e.clientX-drag.x,e.clientY-drag.y);
  };
  head.onlostpointercapture=()=>{drag=null;head.classList.remove('am-dragging');savePosition();};
  head.onkeydown=e=>{
    if(e.target!==head)return;
    const delta={ArrowLeft:[-16,0],ArrowRight:[16,0],ArrowUp:[0,-16],ArrowDown:[0,16]}[e.key];
    if(delta){
      e.preventDefault();
      moveTo(left+delta[0],down+delta[1]);
      savePosition();
    }
  };
  function range(grip,value,min,max){
    const actual=Math.min(max,Math.max(min,value));
    grip.setAttribute('aria-valuemin',Math.min(min,max));
    grip.setAttribute('aria-valuemax',max);
    grip.setAttribute('aria-valuenow',actual);
    return actual;
  }
  function size(){
    const max=workspace.clientWidth;
    const defaultWidth=view?.team?Math.min(640,Math.max(360,max-48)):360;
    const w=range(handle,floatWidth??defaultWidth,300,max);
    drawer.style.width=w+'px';
    if(!drawer.hidden){
      const available=workspace.clientHeight;
      const height=range(bottomEdge,floatHeight??Math.min(600,available-48),320,available);
      drawer.style.setProperty('--am-chat-height',height+'px');
    }
    const rail=range(divider,listWidth,minListWidth,Math.max(minListWidth,w-340));
    drawer.style.setProperty('--am-chat-list-width',rail+'px');
    if(wide!==(w>=560)){
      wide=w>=560;
      if(!drawer.hidden&&view?.state==='active'){
        showMembers(!roster.hidden,false);
        if(!picker.hidden)renderProjects();
      }
    }
    place();
    if(!composer.hidden)updateSend();
  }
  window.addEventListener('resize',size);
  // Anchor the opposite edge for the entire drag, including at the limits.
  function resizeFrom(grip){
    const width=drawer.offsetWidth,height=drawer.offsetHeight;
    const rail=Number(divider.getAttribute('aria-valuenow'));
    const x=left,y=down;
    return (dx,dy)=>{
      const bottom=atBottom();
      if(grip===divider){
        listWidth=Math.max(minListWidth,Math.min(width-340,rail+dx));
      }else{
        origin={x,y};
        if(grip===handle){
          floatWidth=Math.max(300,Math.min(x+width,width-dx));
          origin.x=x+width-floatWidth;
        }
        if(grip===rightEdge||grip===corner){
          floatWidth=Math.max(300,Math.min(workspace.clientWidth-x,width+dx));
        }
        if(grip===bottomEdge||grip===corner){
          floatHeight=Math.max(320,Math.min(workspace.clientHeight-y,height+dy));
        }
      }
      size();
      if(bottom)feed.scrollTop=feed.scrollHeight;
    };
  }
  for(const grip of [handle,rightEdge,bottomEdge,corner,divider]){
    grip.onpointerdown=e=>{
      if(e.button!==0||!e.isPrimary)return;
      const resize=resizeFrom(grip);
      grip.setPointerCapture(e.pointerId);
      grip.onpointermove=move=>{
        if(move.pointerId===e.pointerId)resize(move.clientX-e.clientX,move.clientY-e.clientY);
      };
      grip.onlostpointercapture=()=>{grip.onpointermove=null;savePosition();};
      e.preventDefault();
    };
    grip.onkeydown=e=>{
      const dx=e.key==='ArrowRight'?16:e.key==='ArrowLeft'?-16:0;
      const dy=e.key==='ArrowDown'?16:e.key==='ArrowUp'?-16:0;
      if(!(grip===bottomEdge?dy:dx))return;
      e.preventDefault();
      resizeFrom(grip)(dx,dy);savePosition();
    };
  }
  const nav=button(label,()=>show('teamchat'),'am-tab');
  nav.dataset.tab='teamchat';nav.setAttribute('aria-pressed','false');
  nav.prepend(trigger.querySelector('svg').cloneNode(true));sections.append(nav);
  const page=el('section',undefined,'am-screen');
  page.dataset.screen='teamchat';page.hidden=true;
  const panel=el('div',undefined,'am-settings'),card=el('div',undefined,'am-card');
  const profile=el('div',undefined,'am-card');
  const nameRow=el('label',undefined,'am-field am-inline-setting');
  const adminName=el('input');
  adminName.id='team-chat-admin-name';adminName.type='text';adminName.maxLength=64;
  adminName.autocomplete='off';adminName.disabled=true;nameRow.htmlFor=adminName.id;
  nameRow.append(el('span',tr('Имя администратора в чате'),'am-access-title'),adminName);
  const nameError=el('p',undefined,'am-small am-form-status am-bad');
  nameError.setAttribute('role','status');nameError.hidden=true;
  profile.append(nameRow,nameError);
  const devices=el('div',undefined,'am-card');devices.hidden=true;
  const mcpCard=el('div',undefined,'am-card');mcpCard.hidden=true;
  const mcpRow=el('div',undefined,'am-setting-row');
  const mcpStatus=el('span',undefined,'am-small am-muted');
  mcpStatus.setAttribute('role','status');
  const copyMCP=button(tr('Скопировать настройки MCP'),async()=>{
    const r=current();
    if(!r?.parent||r.session)return;
    try{
      const data=await request({action:'session_config',room:r.parent});
      await navigator.clipboard.writeText(JSON.stringify(data,null,2));
      mcpStatus.textContent=tr('Скопировано');
    }catch{mcpStatus.textContent=tr('Не удалось скопировать');}
  });
  copyMCP.title=tr('Добавьте сервер MCP в настройки агента. Сессия появится в списке автоматически.');
  mcpRow.append(mcpStatus,copyMCP);mcpCard.append(mcpRow);
  const channels=el('div',undefined,'am-card am-chat-channels');
  panel.append(el('h2',label),profile,card,channels,devices,mcpCard);page.append(panel);views.append(page);
  function pref(key){
    const value=recall('kotel-chat-'+key);
    if(value)return value!=='off';
    if(key==='workers-alerts'||key==='workers-sound')return false;
    if(key==='coordinators-alerts'||key==='coordinators-sound')return pref('coordinators');
    return true;
  }
  const teamBoard='team-coordinators';
  const roomType=r=>r.id===teamBoard?'coordinators':r.workerRoom||r.sessionParent?.startsWith('w:')?'workers':r.parent?'coordinators':r.id==='all'?'general':'admins';
  const enabled=(r,key)=>pref(roomType(r)+'-'+key);
  const unreadCount=r=>r&&enabled(r,'badge')?r.unread||0:0;
  function unreadRoom(rooms){
    let target;
    for(const r of rooms){
      if(r.invited||!unreadCount(r))continue;
      if(!target||(r.latest?.seq||r.latestSeq||0)>(target.latest?.seq||target.latestSeq||0))target=r;
    }
    return target;
  }
  const noticeKeys=new Map(),seen=new Map(),drafts=new Map();
  let view=null,room='all',timer,generation=0,signature='',listSignature='',scrollSignature='',busy=false,focusSeq=0;
  size();
  const windowLimit=120;
  let posts=[],more=false,newer=false,lastRead=0,offline=false,firstUnread=0,paging=null;
  let intent=0,until=0,touchY=0,readTimer,showLatest=false;
  function clearNotice(id){
    if(noticeKeys.has(id))closeNotice(noticeKeys.get(id));
    noticeKeys.delete(id);
  }
  function chatSwitch(key,text){
    const toggle=button('',()=>{
      const next=!pref(key);
      remember('kotel-chat-'+key,next?'on':'off');
      toggle.setAttribute('aria-checked',String(next));
      if(!key.endsWith('badge')&&!key.endsWith('sound'))for(const id of noticeKeys.keys())clearNotice(id);
      counts();
      if(key.endsWith('-badge')&&view?.state==='active'){
        listSignature='';
        if(!drawer.hidden){renderProjects();showMembers(!roster.hidden,false);}
      }
    },'am-switch');
    toggle.id='team-chat-'+key;
    toggle.setAttribute('role','switch');toggle.setAttribute('aria-label',text);
    toggle.setAttribute('aria-checked',String(pref(key)));
    return toggle;
  }
  for(const [key,text] of [['badge',tr('Показывать число непрочитанных сообщений')],['alerts',tr('Показывать уведомления вверху окна')],['preview',tr('Показывать текст сообщений')],['sound',tr('Звук новых сообщений')]]){
    const row=el('div',undefined,'am-setting-row');
    const toggle=chatSwitch(key,text);
    const caption=el('label',text,'am-access-text');caption.htmlFor=toggle.id;
    row.append(caption);
    if(key==='sound')row.append(iconButton(tr('Прослушать звук сообщения'),['M4 9h4l5-4v14l-5-4H4z','M16 8a6 6 0 0 1 0 8M19 5a10 10 0 0 1 0 14'],false,playChatSound));
    row.append(toggle);card.append(row);
  }
  const columns=[['badge',tr('Счётчик')],['alerts',tr('Баннер')],['sound',tr('Звук')]];
  const headings=el('div',undefined,'am-chat-options am-small am-muted');
  headings.append(el('span',tr('Чат')),...columns.map(([,text])=>el('span',text)));
  channels.append(headings);
  for(const [key,name] of [['general',tr('Администраторы команды')],['admins',tr('Администраторы')],['coordinators',tr('Координаторы')],['workers',tr('Воркеры')]]){
    const row=el('div',undefined,'am-chat-options');
    row.append(el('span',name),...columns.map(([option,text])=>chatSwitch(key+'-'+option,name+', '+text)));
    channels.append(row);
  }
  const exception=tr('Сообщать об упоминаниях и ответах мне даже в тихих чатах');
  const personal=el('div',undefined,'am-chat-direct'),directLabel=el('label',exception,'am-access-text');
  directLabel.htmlFor='team-chat-direct';
  personal.append(directLabel,chatSwitch('direct',exception));channels.append(personal);
  let lastMenuCount,soundScope,soundReadyAt=0,player;
  async function playChatSound(){
    const native=window.webkit?.messageHandlers?.chatSound;
    if(native){native.postMessage('play');return;}
    try{
      // Keep one small, local clip for the lifetime of the desktop page.
      player??=fetch('/chat-notice.wav').then(async response=>{
        if(!response.ok)throw Error();
        return new Audio(URL.createObjectURL(await response.blob()));
      }).catch(()=>{player=undefined;});
      const sound=await player;
      if(sound?.paused){sound.currentTime=0;await sound.play();}
    }catch{ /* A platform playback restriction must not suppress the banner. */ }
  }
  function counts(){
    let total=0,ring=false;
    const scope=view?.state==='active'?view.scope+'/'+view.self:null;
    for(const id of noticeKeys.keys())if(!view?.rooms?.some(r=>r.id===id&&r.unread))clearNotice(id);
    for(const r of view?.rooms||[]){
      total+=unreadCount(r);
      const prior=seen.get(r.id)||0;
      if(!r.latest||r.latest.seq<=prior)continue;
      seen.set(r.id,r.latest.seq);
      if(!drawer.hidden&&r.id===room&&visible()&&atBottom())continue;
      const direct=r.direct?.seq>prior&&pref('direct');
      const p=direct?r.direct:r.latest;
      if(scope&&scope===soundScope&&p.author!==view.self&&(direct||enabled(r,'sound')))ring=true;
      if(!pref('alerts')||(!direct&&!enabled(r,'alerts')))continue;
      const key='team-chat-'+view.scope+'-'+p.seq;
      clearNotice(r.id);noticeKeys.set(r.id,key);
      const context=view.scope,self=view.self;
      addNotice(key,'info',sender(p.author,r,p.name)+' ('+roomName(r)+(r.workerRoom?', '+tr('Воркеры'):r.parent&&!view.local?', '+tr('Координаторы'):'')+')',pref('preview')?(p.text||tr('Вложение')).slice(0,160):tr('Новое сообщение'),
        {label:tr('Открыть'),temporary:true,openBody:true,run:()=>{
          if(view?.scope===context&&view?.self===self){
            const unread=view.rooms.find(item=>item.id===r.id)?.unread;
            open(r.id,!direct&&unread>1?0:p.seq);
          }
        }},'chat-'+r.id);
    }
    // The first snapshot establishes a baseline, including after reconnects.
    // Several new rooms in the same poll produce one short notification.
    soundScope=scope;
    if(ring&&pref('sound')&&Date.now()>=soundReadyAt){
      soundReadyAt=Date.now()+1500;
      void playChatSound();
    }
    badge.hidden=!total||!pref('badge');badge.textContent='+'+Math.min(total,99)+(total>99?'…':'');
    const menuCount=badge.hidden?0:total;
    if(menuCount!==lastMenuCount){
      window.webkit?.messageHandlers?.chatUnread?.postMessage(menuCount);
      lastMenuCount=menuCount;
    }
    const caption=badge.hidden?label:label+', '+tr('Непрочитанных — {n}').replace('{n}',total);
    if(trigger.title!==caption){trigger.title=caption;trigger.setAttribute('aria-label',caption);}
  }
  function roomName(r){
    if(r.id==='all')return tr('Администраторы');
    if(r.id===teamBoard)return tr('Координаторы');
    if(r.parent)return roomName(view.rooms.find(x=>x.id===r.parent));
    return r.name+(view.rooms.some(x=>!x.parent&&x.id!==r.id&&x.name===r.name)?' ('+r.id.slice(0,6)+')':'');
  }
  function visible(){return !thread.inert&&!drawer.hidden&&!document.hidden&&document.hasFocus()&&!root.querySelector('dialog[open]');}
  function atBottom(){return !newer&&feed.scrollTop+feed.clientHeight>=feed.scrollHeight-8;}
  function updateJump(){
    jump.hidden=!newer&&(!feed.clientHeight||atBottom());
  }
  const offlineSessionPageSize=20,archiveLimits=new Map();
  async function request(q){
    if(['open','state','history','read'].includes(q.action)){
      const selected=current(),project=selected?.parent||selected?.id;
      const extra=drawer.hidden?0:archiveLimits.get(project)||0;
      q={...q,target:'session-archive-v1:'+extra+':'+(project||'')+':'+(selected?.session?selected.id:'')};
    }
    return (await postAPI('/api/team-chat',q,10000)).result;
  }
  let savingAdminName=false;
  function renderAdminName(){
    const editable=typeof view?.adminName==='string'&&!!view.scope;
    adminName.disabled=!editable||savingAdminName;
    if(!savingAdminName&&document.activeElement!==adminName)adminName.value=editable?view.adminName:'';
  }
  adminName.addEventListener('keydown',e=>{
    if(e.key==='Enter'&&!e.isComposing){e.preventDefault();adminName.blur();}
  });
  adminName.addEventListener('change',async()=>{
    const name=adminName.value.trim(),owner=identity();
    if(adminName.disabled||name===view?.adminName)return;
    savingAdminName=true;adminName.disabled=true;nameError.hidden=true;
    try{
      const saved=await request({...owner,action:'set_admin_name',name});
      if(saved?.scope!==owner.scope||typeof saved.adminName!=='string')throw Error();
      if(view?.scope===owner.scope&&view?.self===owner.self)view.adminName=saved.adminName;
    }catch{
      nameError.textContent=tr('Не удалось сохранить имя администратора');
      nameError.hidden=false;
    }finally{
      savingAdminName=false;renderAdminName();
      schedule(0);
    }
  });
  const current=()=>view?.rooms?.find(r=>r.id===room&&!r.invited);
  let typingUntil=0,typingReset;
  function showTyping(id){
    clearTimeout(typingReset);
    const r=current();
    const name=id&&id!==view?.self&&r?.people.includes(id)&&sender(id,r,'');
    const text=name?tr('{name} набирает сообщение…').replace('{name}',()=>name):'';
    if(typing.textContent!==text){
      const bottom=atBottom();
      typing.textContent=text;typing.hidden=!text;
      if(bottom)feed.scrollTop=feed.scrollHeight;
    }
    if(text)typingReset=setTimeout(()=>showTyping(),6000);
  }
  function message(text=''){status.hidden=!text;status.textContent=text;}
  function identity(){return {scope:view?.scope,self:view?.self};}
  // Re-encode pictures before sending to remove camera metadata.
  const formats=['image/png','image/jpeg','image/webp'];
  const maxPictureBytes=16*1024*1024;
  const pictureError=tr('Выберите PNG, JPEG или WebP до {size} и 32 мегапикселей').replace('{size}',formatMegabytes(maxPictureBytes,true));
  const attachmentError=tr('Общий размер вложений до {size}').replace('{size}',formatMegabytes(composerAttachmentBytes,true));
  let pictures=[],preparation=null;
  function encodeAttachment(blob){
    return new Promise((resolve,reject)=>{
      const reader=new FileReader();
      reader.onload=()=>resolve(reader.result.split(',')[1]);reader.onerror=reject;
      reader.readAsDataURL(blob);
    });
  }
  function pictureBlob(p){
    if(!formats.includes(p.mimeType))throw Error(pictureError);
    return new Blob([Uint8Array.from(atob(p.data),c=>c.charCodeAt(0))],{type:p.mimeType});
  }
  async function preparePicture(file,budget){
    if(!formats.includes(file.type)||file.size>maxPictureBytes)throw Error(pictureError);
    const img=new Image(),url=URL.createObjectURL(file);
    try{img.src=url;await img.decode();}
    finally{URL.revokeObjectURL(url);}
    const w=img.naturalWidth,h=img.naturalHeight;
    if(!w||!h||w*h>32000000)throw Error(pictureError);
    const canvas=el('canvas'),ctx=canvas.getContext('2d');
    const encode=(type,quality)=>new Promise(resolve=>canvas.toBlob(resolve,type,quality));
    for(let scale=Math.min(1,2048/Math.max(w,h));;scale*=0.75){
      canvas.width=Math.max(1,Math.round(w*scale));canvas.height=Math.max(1,Math.round(h*scale));
      ctx.imageSmoothingQuality='high';
      ctx.drawImage(img,0,0,canvas.width,canvas.height);
      let blob=file.type==='image/jpeg'?null:await encode('image/png');
      if(!blob||blob.size>budget){
        ctx.globalCompositeOperation='destination-over';
        ctx.fillStyle='#fff';ctx.fillRect(0,0,canvas.width,canvas.height);
        blob=await encode('image/jpeg',0.9);
        if(blob?.size>budget)blob=await encode('image/jpeg',0.72);
      }
      if(blob?.size&&blob.size<=budget){
        return {mimeType:blob.type,data:await encodeAttachment(blob)};
      }
      if(Math.max(canvas.width,canvas.height)<=32)throw Error(pictureError);
    }
  }
  function showDraft(list){
    pictures=list;
    bar.hidden=!list.length;
    bar.replaceChildren(...list.map((p,i)=>{
      const name=p.name||tr('Картинка')+' '+(i+1)+(p.mimeType==='image/png'?'.png':'.jpg');
      const card=composerAttachmentCard(input,{name,files:[{data:p.data}]},()=>{
        if(busy)return;
        preparation=null;
        showDraft(list.filter((_,index)=>index!==i));
        saveDraft();updateSend();input.focus();
      });
      const preview=card.querySelector('img');
      if(preview&&!p.name)preview.onclick=()=>{
        const photos=list.filter(item=>!item.name);
        window.messengerOpenPicture(photos.map(item=>({blob:pictureBlob(item)})),photos.indexOf(p));
      };
      return card;
    }));
  }
  async function addPictures(files){
    if(!files.length||preparation||busy||composer.hidden||drawer.hidden||!current()||current().session)return;
    const count=pictures.length+files.length;
    if(count>4){message(tr('До четырёх вложений в сообщении'));return;}
    const token=preparation={},audience=current().audience;
    updateSend();message();
    try{
      const fresh=files.map(file=>({file,isPicture:formats.includes(file.type)}));
      const savedFiles=pictures.filter(p=>p.name);
      const fileBytes=savedFiles.reduce((sum,p)=>sum+atob(p.data).length,0)
        +fresh.reduce((sum,p)=>sum+(p.isPicture?0:p.file.size),0);
      if(fileBytes>composerAttachmentBytes)throw Error(attachmentError);
      const photoCount=pictures.length-savedFiles.length+fresh.filter(p=>p.isPicture).length;
      const budget=Math.floor((composerAttachmentBytes-fileBytes)/Math.max(1,photoCount)),list=[];
      for(const p of pictures){
        if(p.name){list.push(p);continue;}
        const blob=pictureBlob(p);
        list.push(blob.size<=budget?p:await preparePicture(blob,budget));
      }
      for(const {file,isPicture} of fresh){
        if(token!==preparation)return;
        if(isPicture){list.push(await preparePicture(file,budget));continue;}
        if(!file.name.trim()||file.name!==file.name.trim()||[...file.name].length>64
          ||/[\p{Cc}\/\\:]/u.test(file.name)||file.name==='.'||file.name==='..')throw Error(tr('Недопустимое имя файла'));
        list.push({mimeType:'application/octet-stream',name:file.name,data:await encodeAttachment(file)});
      }
      if(token!==preparation)return;
      const bottom=atBottom(),hadDraft=pictures.length||input.value;
      showDraft(list);saveDraft();
      if(!hadDraft)drafts.get(room).audience=audience;
      if(bottom)feed.scrollTop=feed.scrollHeight;
      if(!thread.inert)input.focus();
    }catch(error){if(token===preparation)message(error.message||pictureError);}
    finally{if(token===preparation){preparation=null;updateSend();}}
  }
  function choosePictures(){
    const file=el('input'),context=pictures;
    file.type='file';file.multiple=true;file.hidden=true;
    composer.querySelector('input[type=file]')?.remove();
    composer.append(file);file.oncancel=()=>file.remove();
    file.onchange=()=>{if(context===pictures)addPictures([...file.files]);file.remove();};
    file.click();
  }
  input.addEventListener('paste',e=>{
    if(!e.clipboardData?.files.length)return;
    e.preventDefault();addPictures([...e.clipboardData.files]);
  });
  for(const event of ['dragover','drop'])drawer.addEventListener(event,e=>{
    if(!e.dataTransfer?.types.includes('Files'))return;
    e.preventDefault();e.stopPropagation();
    if(event==='drop'&&!thread.inert&&!picker.contains(e.target))addPictures([...e.dataTransfer.files]);
  });
  // History and notifications carry only counts. Fetch media near the viewport.
  const pictureCache=new Map();
  const watch=new IntersectionObserver(entries=>{
    for(const entry of entries){
      if(!entry.isIntersecting||!entry.target.isConnected)continue;
      watch.unobserve(entry.target);
      loadPictures(entry.target);
    }
  },{root:feed,rootMargin:'180px'});
  function appendPictures(article,seq,images){
    const group=el('div',undefined,'am-pictures');
    group.dataset.pictureSeq=seq;article.append(group);
    if(images)loadPictures(group,images);
    else watch.observe(group);
  }
  async function loadPictures(group,images){
    const seq=Number(group.dataset.pictureSeq);
    try{
      if(!images){
        if(!pictureCache.has(seq)){
          if(pictureCache.size>=64)pictureCache.delete(pictureCache.keys().next().value);
          pictureCache.set(seq,request({...identity(),action:'images',room,seq}).then(r=>r.images));
        }
        // Touch even on a hit so a switch retains the pictures just viewed.
        const loaded=pictureCache.get(seq);
        pictureCache.delete(seq);pictureCache.set(seq,loaded);
        images=await loaded;
        if(!group.isConnected)return;
      }
      if(!images?.length)throw Error();
      const photos=images.filter(p=>!p.name);
      const list=photos.map(p=>({blob:pictureBlob(p)}));
      const bottom=atBottom();
      group.replaceChildren(...images.map(attachment=>{
        if(attachment.name){
          const file=button(attachment.name,()=>window.taskFiles.saveAttachment(attachment.name,attachment.data,message));
          file.title=attachment.name;
          return file;
        }
        const i=photos.indexOf(attachment),p=list[i];
        const thumb=button('',()=>window.messengerOpenPicture(list,i),'am-quiet-button');
        const img=el('img',undefined,'am-picture'),url=URL.createObjectURL(p.blob);
        img.alt=tr('Картинка')+' '+(i+1);
        img.onload=img.onerror=()=>URL.revokeObjectURL(url);
        img.src=url;thumb.append(img);return thumb;
      }));
      if(bottom)feed.scrollTop=feed.scrollHeight;
    }catch{
      if(!group.isConnected)return;
      pictureCache.delete(seq);
      group.replaceChildren(button(tr('Загрузить вложения'),()=>loadPictures(group)));
    }
  }
  // One stable coordinator address per draft. The selected text is display only.
  let mention='',inlineMention=null,reply=null,options=[],active=0,match=null,preview=null;
  const links=el('div',undefined,'am-team-links');
  const address=el('div',undefined,'am-team-address');
  links.hidden=address.hidden=true;
  composer.prepend(links);
  entry.prepend(address);
  input.setAttribute('aria-autocomplete','inline');
  function mentionToken(){
    const r=current();
    if((!r?.parent&&r?.id!==teamBoard)||r.session||input.selectionStart!==input.selectionEnd)return null;
    const end=input.selectionStart,part=input.value.slice(0,end).match(/(?:^|\s)@([^\s@]*)$/u);
    if(!part)return null;
    const start=end-part[1].length-1;
    if(inlineMention?.start===start)return null;
    return {start,end,query:part[1]};
  }
  function draftText(){
    if(!preview)return input.value;
    return input.value.slice(0,preview.start)+preview.original+input.value.slice(preview.end);
  }
  function restorePreview(){
    if(!preview)return;
    const {start,end,original,selectionStart}=preview;
    let {selectionStart:from,selectionEnd:to}=input;
    const position=offset=>{
      if(offset<=start)return offset;
      if(offset>=end)return offset-(end-start-original.length);
      return start+Math.min(offset-start,original.length);
    };
    if(from===selectionStart&&to===end)from=to=end;
    preview=null;
    input.setRangeText(original,start,end);
    input.setSelectionRange(position(from),position(to));
  }
  function hideSuggestions(){
    restorePreview();match=null;options=[];
  }
  function complete(index){
    restorePreview();
    active=(index+options.length)%options.length;
    const name=recipient(options[active]);
    const query=match.query;
    const prefix=name.toLowerCase().startsWith(query.toLowerCase())?query.length:0;
    const start=match.start+1;
    preview={start,end:start+name.length,original:query,selectionStart:start+prefix};
    input.setRangeText(name,start,match.end,'end');
    input.setSelectionRange(start+prefix,preview.end);
  }
  function suggest(previous){
    hideSuggestions();
    match=mentionToken();
    const r=current(),workers=r?.workerRoom;
    if(!match||busy||dictating||(view.local&&!workers))return;
    const query=match.query.toLowerCase();
    options=r.people.filter(id=>id!==view.self&&(workers||id.startsWith('c:'))&&
      person(id)&&recipient(id).toLowerCase().includes(query));
    if(workers)options.sort((a,b)=>Number(b.startsWith('w:'))-Number(a.startsWith('w:')));
    if(options.length)complete(Math.max(0,options.indexOf(previous)));
  }
  function withoutAddress(text){
    if(!inlineMention)return text;
    const {start,label}=inlineMention;
    const end=start+label.length;
    const joinSpace=text[start-1]===' '&&text[end]===' '?1:0;
    return text.slice(0,start)+text.slice(end+joinSpace);
  }
  function removeInlineAddress(){
    if(!inlineMention)return;
    const {start,label}=inlineMention;
    input.setRangeText('',start,start+label.length,'preserve');
    inlineMention=null;
  }
  function trackAddress(before){
    if(!inlineMention||before===input.value)return;
    const after=input.value;
    let start=0,oldEnd=before.length,newEnd=after.length;
    while(start<oldEnd&&start<newEnd&&before[start]===after[start])start++;
    while(oldEnd>start&&newEnd>start&&before[oldEnd-1]===after[newEnd-1]){oldEnd--;newEnd--;}
    if(oldEnd<=inlineMention.start)inlineMention.start+=newEnd-oldEnd;
    else if(start<inlineMention.start+inlineMention.label.length){inlineMention=null;mention='';}
  }
  function pickRecipient(id){
    if(!match||!current()?.people.includes(id))return;
    restorePreview();
    const {start,end}=match;
    hideSuggestions();
    insertRecipient(id,start,end);
  }
  function insertRecipient(id,start,end){
    if(inlineMention){
      if(inlineMention.start<start){
        start-=inlineMention.label.length;
        end-=inlineMention.label.length;
      }
      removeInlineAddress();
    }
    const label='@'+recipient(id);
    const addSpace=!/\s/.test(input.value[end]||'');
    input.setRangeText(label+(addSpace?' ':''),start,end,'end');
    inlineMention={start,label};mention=id;
    changeLinks();
  }
  function changeLinks(){
    saveDraft();renderLinks();updateSend();input.focus();
  }
  function mentionKey(e){
    if(!match||e.isComposing)return false;
    if(options.length&&(e.key==='ArrowDown'||e.key==='ArrowUp')){
      complete(active+(e.key==='ArrowDown'?1:-1));sizeComposer(input);
    }else if(options.length&&!e.shiftKey&&!e.ctrlKey&&!e.metaKey&&!e.altKey&&
       ['Enter','Tab','ArrowRight',' '].includes(e.key)){
      pickRecipient(options[active]);
    }else if(e.key==='Escape'){
      restorePreview();
      input.setRangeText('',match.start,match.end,'end');
      hideSuggestions();saveDraft();updateSend();
    }else{
      if(['ArrowLeft','Home','End'].includes(e.key))hideSuggestions();
      return false;
    }
    e.preventDefault();e.stopPropagation();return true;
  }
  input.addEventListener('compositionstart',hideSuggestions);
  input.addEventListener('paste',hideSuggestions);
  input.addEventListener('beforeinput',e=>{
    if(!preview)return;
    const insert=e.inputType==='insertText'&&e.data!=null;
    const backwards=e.inputType==='deleteContentBackward';
    const forwards=e.inputType==='deleteContentForward';
    const previous=options[active];
    restorePreview();
    if(!insert&&!backwards&&!forwards)return;
    e.preventDefault();
    let {selectionStart:start,selectionEnd:end}=input;
    if(start===end){
      if(backwards)start-=Array.from(input.value.slice(0,start)).at(-1)?.length||0;
      if(forwards)end+=Array.from(input.value.slice(end))[0]?.length||0;
    }
    input.setRangeText(insert?e.data:'',start,end,'end');
    updateDraft(e,previous);
  });
  input.addEventListener('pointerdown',hideSuggestions);
  input.addEventListener('blur',()=>{hideSuggestions();sizeComposer(input);});
  function teamProjectName(id,r){
    const entry=view.people?.find(p=>p.id===id);
    if(!entry)return '';
    const duplicate=view.people.some(p=>p.id!==id&&p.project===entry.project&&r.people.includes(p.id));
    return entry.project&&!duplicate?entry.project:person(id);
  }
  const recipient=id=>{
    const r=current();
    if(!r?.people.includes(id))return '';
    if(r.id===teamBoard&&id.startsWith('c:'))return teamProjectName(id,r);
    return sender(id,r,'');
  };
  const disconnected=()=>current()?.workerRoom?tr('Участник больше не подключён'):tr('Координатор больше не подключён');
  function quoteButton(p,seq){
    const quote=button('',()=>{
      if(posts.some(post=>post.seq===seq)){focusSeq=seq;paint();}
      else pageHistory('target',seq);
    },'am-team-quote');
    quote.title=tr('Перейти к сообщению');
    const name=sender(p.author,current(),p.name);
    const source=el('strong',name);
    quote.append(source,el('span',p.text||tr('Вложение')));
    quote.setAttribute('aria-label',[tr('Цитата')+' '+name,quote.lastChild.textContent,quote.title].join(', '));
    participantColor(quote,p.author,name);
    return quote;
  }
  function renderLinks(){
    links.hidden=!reply;links.replaceChildren();
    const showAddress=mention&&(!inlineMention||!current()?.people.includes(mention));
    address.hidden=!showAddress;address.replaceChildren();
    function row(container,content,label,remove){
      const line=el('div',undefined,'am-team-row');
      line.append(content,iconButton(label,['M6 6l12 12M18 6 6 18'],false,()=>{
        if(busy)return;
        remove();changeLinks();
      }));
      container.append(line);
    }
    if(reply)row(links,quoteButton(reply,reply.seq),tr('Отменить ответ'),()=>{
      if(reply.author===mention&&!inlineMention)mention='';
      reply=null;
    });
    if(showAddress){
      const valid=current()?.people.includes(mention);
      const tag=el('strong',valid?'@'+recipient(mention):disconnected(),'am-team-tag');
      if(valid)participantColor(tag,mention,sender(mention,current(),''));
      tag.title=current()?.workerRoom?tr('Видят все, отвечает адресат'):tr('Видят все, отвечает выбранный координатор');
      row(address,tag,tr('Убрать адресата'),()=>{removeInlineAddress();mention='';});
    }
  }
  function postLinks(article,p){
    const quote=p.replyTo&&(p.quote||posts.find(x=>x.seq===p.replyTo));
    if(p.author!==view.self&&(p.mention||quote?.author)===view.self)article.classList.add('am-team-to-me');
    if(p.mention&&p.mention!==quote?.author){
      const name=current()?.id===teamBoard&&p.mention.startsWith('c:')?
        sender(p.mention,current(),p.mentionName):recipient(p.mention)||(p.mention.startsWith('w:')&&p.mentionName?workerName(p.mention,current(),p.mentionName):p.mentionName)||disconnected();
      const to=el('div',name,'am-team-tag am-team-addressee');
      to.setAttribute('role','note');
      to.setAttribute('aria-label',tr('Кому')+' '+name);
      participantColor(to,p.mention,name);
      article.append(to);
    }
    if(p.replyTo){
      article.append(quote?quoteButton(quote,p.replyTo):hint(tr('Исходное сообщение недоступно')));
    }
  }
  function replyMenu(e,p,article){
    // WebKit can select the word under a secondary click before contextmenu.
    // Preserve the native copy menu only for an existing selection.
    const selection=window.getSelection();
    if(article.keepSelection&&!selection?.isCollapsed)return;
    if(selection?.containsNode(article,true))selection.removeAllRanges();
    e.preventDefault();e.stopPropagation();
    const id=room,box=article.getBoundingClientRect();
    popMenu(e.clientX||box.left,e.clientY||box.top,[{text:tr('Ответить'),pick:()=>{
      if(busy||id!==room||!posts.some(x=>x.seq===p.seq)||drawer.hidden)return;
      hideSuggestions();removeInlineAddress();reply=p;
      const target=current().workerRoom?p.author!==view.self&&current().people.includes(p.author):
        !view.local&&p.author.startsWith('c:');
      mention=target?p.author:'';
      changeLinks();
    }}],null,'',article);
  }
  function saveDraft(){
    if(!view?.self||composer.hidden)return;
    const old=drafts.get(room);
    const hadContent=old?.text||old?.pictures?.length||old?.mention||old?.reply;
    drafts.set(room,{text:draftText(),pictures,mention,inlineMention,reply,audience:hadContent?old.audience:current()?.audience});
  }
  // Retain at most four recently viewed pages in this window.
  // Never reuse one across a membership change or advance receipts from it.
  const previews=new Map();
  let historyVersion='';
  function rememberRoom(){
    const r=current();
    if(view?.state!=='active'||!r?.audience||!scrollSignature)return;
    if(view.room!==room&&previews.get(room)?.posts!==posts)return;
    previews.delete(room);
    if(previews.size>=4)previews.delete(previews.keys().next().value);
    // Keep rendered text pages, but never pin image blobs or a paging loader.
    const nodes=!paging&&!view.outbox?.length&&!feed.querySelector('.am-pictures')?[...feed.children]:null;
    // Keep at most eight compressed responses per room, never decoded images.
    const images=[...pictureCache].slice(-8);
    previews.set(room,{audience:r.audience,posts,more,newer,firstUnread,historyVersion,nodes,scrollSignature,images,
      outbox:view.outbox,top:atBottom()?null:feed.scrollTop});
  }
  function prunePreviews(next){
    for(const [id,page] of previews){
      if(next.state!=='active'||!next.rooms?.some(r=>r.id===id&&!r.invited&&r.audience===page.audience))previews.delete(id);
    }
  }
  function reset(keepPreviews=false){
    signature=listSignature=scrollSignature=historyVersion='';posts=[];more=newer=false;firstUnread=lastRead=intent=0;
    clearTimeout(readTimer);paging?.remove();paging=null;jump.hidden=true;jump.disabled=false;showLatest=false;
    feed.replaceChildren();roster.replaceChildren();roster.hidden=true;
    listing=false;thread.inert=false;picker.hidden=true;
    if(!wide||!keepPreviews){list.replaceChildren();search.value='';}
    if(!keepPreviews){
      previews.clear();
      showMembers(false,false);back.hidden=members.hidden=picker.hidden=otherUnread.hidden=true;
    }
    pictureCache.clear();
    typingUntil=nextTyping=0;showTyping();
    hideSuggestions();composer.hidden=true;syncDictation(input);input.value='';
    mention='';inlineMention=null;reply=null;renderLinks();
    preparation=null;showDraft([]);watch.disconnect();
    composer.querySelector('input[type=file]')?.remove();
  }
  function switchRoom(id){
    saveDraft();room=id;reset();message();focusSeq=0;
  }
  function open(id=room,seq=0){
    show('tasks');
    if(origin===undefined){
      let saved;
      try{saved=JSON.parse(recall(positionKey)||'null');}catch(_){}
      origin=Number.isFinite(saved?.x)&&Number.isFinite(saved?.y)?saved:null;
    }
    drawer.hidden=false;
    trigger.hidden=triggerLabel.hidden;trigger.setAttribute('aria-expanded','true');
    size();
    enterRoom(id,seq,true);
    dismiss.focus({preventScroll:true});
  }
  let workerAddress=null,workerRequest=0;
  async function openWorker(project,task){
    const attempt=++workerRequest;
    const target=await request({action:'worker_address',name:project,target:task});
    if(attempt!==workerRequest)return;
    if(!target?.scope||!target.room||!target.target)throw Error(tr('Воркер задачи сейчас недоступен в чате'));
    workerAddress=target;
    open(view?.scope===target.scope&&view?.self===target.self?target.room:'all');
  }
  function close(){
    workerAddress=null;workerRequest++;
    rememberRoom();saveDraft();drawer.hidden=true;trigger.hidden=false;trigger.setAttribute('aria-expanded','false');trigger.focus();
    for(const page of previews.values())page.images=[];
    reset(true);focusSeq=0;refresh();
  }
  drawer.addEventListener('keydown',e=>{if(e.key==='Escape'){e.stopPropagation();if(listing)showProjects(false);else if(!roster.hidden)showMembers(false);else close();}});
  let due=0,subscription=null,nextTyping=0,reconnectUntil=0;
  function stopSync(){
    clearTimeout(timer);due=0;
    subscription?.abort();subscription=null;
  }
  function schedule(delay){
    stopSync();
    due=Date.now()+delay;
    timer=setTimeout(refresh,delay);
  }
  // A watch covers the person, including badges in other rooms. A hint
  // carries no content. Always reconcile through the current authorized view.
  async function waitForChanges(){
    // A restart during an outage has no view yet. Recover the first
    // snapshot promptly even when only the badge is visible.
    if(offline&&(!view||view.state==='active')){
      if(!reconnectUntil)reconnectUntil=Date.now()+60000;
      if(Date.now()<reconnectUntil){schedule(700+Math.random()*200);return;}
    }
    if(offline||!view?.eventCursor||view.state!=='active'){
      schedule(drawer.hidden||document.hidden?(view?.state==='active'?8000:45000):3000);
      return;
    }
    if(subscription)return;
    schedule(21000); // watchdog for a stalled connection
    const controller=subscription=new AbortController();
    try{
      const q={action:'watch',...identity(),op:view.eventCursor};
      const {result}=await postAPI('/api/team-chat',q,21000,false,controller.signal);
      if(controller!==subscription)return;
      // The bounded wait also renews presence and repairs missed changes.
      if(result?.state==='changed'||result?.state==='timeout')refresh();
      else schedule(result?.state==='busy'?3000:1000);
    }catch{
      if(controller===subscription)schedule(1000);
    }
  }
  // The existing native background tick can service an overdue timer when
  // WebKit throttles a hidden page. It never advances the polling deadline.
  window.kotelCheckChatBadge=()=>{
    if(document.hidden&&due&&Date.now()>=due&&pref('badge'))refresh();
  };
  async function refresh(enter=false){
    if(busy||paging)return;
    stopSync();
    const token=++generation;
    const loader=setTimeout(()=>{
      if(token===generation&&!drawer.hidden&&!document.hidden&&!offline&&!feed.childElementCount)
        feed.append(activityLoader('am-archive-loading',tr('Загружаем…')));
    },150);
    try{
      const history=!drawer.hidden&&!document.hidden&&view?.state==='active';
      // A paused history window only needs counters and membership updates.
      const paused=history&&newer;
      // Piggyback on the normal history read. Never send text or keystrokes.
      const writing=history&&!paused&&!view.local&&Date.now()>=nextTyping&&typingUntil>Date.now()&&visible()&&input===document.activeElement&&
        current()?.audience&&drafts.get(room)?.audience===current().audience;
      if(writing)nextTyping=Date.now()+3000;
      const next=await request(history&&!paused?{action:'history',...identity(),room,
        ...(writing?{op:'typing-v1',audience:current().audience}:{op:'history-v1:'+(showLatest?'':historyVersion)}),
        seq:focusSeq||undefined,fromUnread:!showLatest&&!historyVersion&&!posts.length&&!focusSeq||undefined}:{action:enter&&!drawer.hidden?'open':'state'});
      if(next.state==='join'&&view?.state==='link'&&next.scope===view.scope)next.state='link';
      if(token!==generation)return;
      if(enter&&!history&&['rejected','standalone','join'].includes(next.state))next.state='upgrade';
      if(!enter&&!drawer.hidden&&['join','standalone'].includes(next.state)){
        if(view?.state==='upgrade')next.state='upgrade';
        else{view=null;reset();drafts.clear();seen.clear();counts();refresh(true);return;}
      }
      if(next.state==='rejected'){
        workerAddress=null;
        switchRoom('all');view=null;drafts.clear();seen.clear();counts();message(tr('Состав чата изменился. Проверьте участников.'));schedule(250);return;
      }
      if(next.scope!==view?.scope||next.self!==view?.self){
        reset();drafts.clear();seen.clear();archiveLimits.clear();room='all';focusSeq=0;
        for(const id of noticeKeys.keys())clearNotice(id);
      }
      if(next.rooms)next.rooms=next.rooms.flatMap(r=>{
        if(!r.board)return r.teamCoordinators?[r,r.teamCoordinators]:[r];
        r.board.parent=r.id;
        const workers=r.workers?{...r.workers,workerRoom:true,parent:r.id,bound:true}:null;
        const sessionParent=workers||r.board;
        const sessions=(r.board.sessions||[]).map(s=>({...s,session:true,sessionParent:sessionParent.id,parent:r.id,people:[],bound:true}));
        if(workers){
          workers.sessions=r.board.sessions;
          workers.hiddenOfflineSessions=r.board.hiddenOfflineSessions;
          r.board.sessions=[];
          delete r.board.hiddenOfflineSessions;
        }
        return [r,r.board,...sessions,...(workers?[workers]:[])];
      });
      prunePreviews(next);
      const previous=current();
      const updated=next.rooms?.find(r=>r.id===room&&!r.invited);
      if(previous&&(next.state!=='active'||!updated||updated.audience!==previous.audience)){
        const keepRoster=!roster.hidden&&updated&&next.state==='active';
        saveDraft();
        reset(true);
        if(keepRoster)roster.hidden=false;
        if(!updated)drafts.delete(room);
        if(paused&&updated){view=next;schedule(0);return;}
      }
      if(paused&&next.state==='active'&&next.scope===view?.scope&&next.self===view?.self){
        if(!next.rooms?.some(r=>r.id===room&&!r.invited)){switchRoom('all');drafts.clear();schedule(0);return;}
        next.projects=view.projects;
        next.workerTitles=view.workerTitles;
        next.room=room;
        next.paused=true;
      }
      if(history&&!paused)historyVersion=next.historyVersion||'';
      const teamChanged=!!next.team!==!!view?.team;
      view=next;
      if(teamChanged)size();
      renderAdminName();
      renderDevices();
      if(workerAddress&&view.state==='active'){
        const target=workerAddress;
        if(view.scope!==target.scope||view.self!==target.self)workerAddress=null;
        else if(!view.rooms?.some(r=>r.id===target.room&&!r.invited)){
          workerAddress=null;message(tr('Воркер задачи сейчас недоступен в чате'));
        }else if(room!==target.room){enterRoom(target.room,0,true);return;}
      }
      if(next.state==='active'&&room!=='all'&&!current()){
        drafts.delete(room);room='all';reset();focusSeq=0;schedule(0);return;
      }
      if(offline){offline=false;reconnectUntil=0;connection.hidden=true;}
      counts();
      if(!drawer.hidden&&!document.hidden){
        if(next.local&&next.state==='active'&&room==='all'&&!history){schedule(0);return;}
        render();
        if(workerAddress&&history&&next.room===workerAddress.room){
          const target=workerAddress.target;
          workerAddress=null;
          if(current()?.workerRoom&&current().people.includes(target)&&!composer.hidden){
            showMembers(false,false);hideSuggestions();insertRecipient(target,0,0);
          }else message(tr('Воркер задачи сейчас недоступен в чате'));
        }
        if(next.state==='active'&&!history){schedule(0);return;}
        if(history)markRead();
      }
    }catch{
      if(token!==generation)return;
      offline=true;
      if(wide&&current()&&!members.hidden)updateParticipants(current(),true);
      connection.hidden=false;
    }finally{
      clearTimeout(loader);
      if(token===generation)feed.querySelector(':scope > .am-archive-loading')?.remove();
    }
    if(token===generation)waitForChanges();
  }
  async function act(q){
    if(busy)return;
    busy=true;generation++;stopSync();message();
    try{
      const r=await request({...identity(),...q});
      if(r.problem)message(tr('Состав чата изменился. Проверьте участников.'));
      else if(q.action==='open_project'&&r.room)switchRoom(r.local?'c:'+r.room:r.room);
      else if(q.action==='accept')switchRoom(q.room);
    }catch(e){message(e.message);}
    finally{busy=false;refresh(q.action==='cancel_link');}
  }
  function person(id){
    if(id.startsWith('c:')&&!view.people.some(p=>p.id===id)){
      if(view.local)return tr('Координатор');
      const name=person(id.slice(2));
      return name?tr('Координатор сети «{name}»').replace('{name}',()=>name):'';
    }
    const p=view.people.find(v=>v.id===id);
    return p?p.name+(view.people.some(v=>v.id!==id&&v.name===p.name)?' ('+id.slice(0,6)+')':''):'';
  }
  function workerIdentity(id,r,fallback){
    const raw=view.people.find(p=>p.id===id)?.name||fallback;
    const name=raw.replace(/ #[\da-f]{6}(?= |$)/iu,'');
    const info=r?.presence?.[id];
    // Older posts keep the computer in the author text after a worker leaves.
    const label=name.replace(/^(?:Воркер|Worker) /u,'').replace(/ \(«.*»\)$/u,'');
    const legacy=label.match(/^(.+?) (?:на|on) (.+)$/u);
    const computer=info?.computer||legacy?.[2];
    const provider=legacy?.[1]||label;
    return chatAgentLabel(computer,provider,info?.model);
  }
  function workerName(id,r,fallback=''){
    return workerIdentity(id,r,fallback).join(' ');
  }
  function fitWorkerLabel(node,id,r,fallback=''){
    const [base,model]=workerIdentity(id,r,fallback);
    // Keep any task title or ordinal that distinguishes otherwise identical senders.
    if(!model||node.textContent!==base+' '+model)return;
    const line=el('span',undefined,'am-team-worker-label');
    line.append(el('span',base),el('span',' '+model));
    node.replaceChildren(line);
  }
  const agentSignature=r=>r?.people?.map(id=>[r.presence?.[id]?.computer,r.presence?.[id]?.model]);
  function projectTitle(r){
    return r?.parent?view.rooms.find(room=>room.id===r.parent)?.name||r.name:'';
  }
  function sender(id,r,fallback){
    if(id.startsWith('c:')){
      const project=r?.id===teamBoard?teamProjectName(id,r)||fallback:projectTitle(r);
      const name=project?tr('Координатор {project}').replace('{project}',()=>project):tr('Координатор');
      if(!view.local&&r?.id!==teamBoard&&r?.people.some(other=>other!==id&&other.startsWith('c:'))){
        const network=person(id.slice(2));
        if(network)return name+' («'+network+'»)';
      }
      return name;
    }
    if(id.startsWith('w:')){
      const name=workerName(id,r,fallback);
      const same=r?.people.filter(other=>other.startsWith('w:')&&workerName(other,r)===name)||[];
      if(same.length<2||!same.includes(id))return name;
      const title=view.workerTitles?.[id];
      if(title&&same.filter(other=>view.workerTitles?.[other]===title).length===1)return name+', '+title;
      return name+' '+(same.indexOf(id)+1);
    }
    if(id.startsWith('s:'))return person(id)||fallback;
    const entry=view.people?.find(p=>p.id===id);
    if(entry){
      const network=person(id);
      if(view.local)return entry.adminName||network;
      if(entry.adminName)return entry.adminName===network?network:entry.adminName+' ('+network+')';
      return tr('Администратор сети «{name}»').replace('{name}',()=>network);
    }
    return fallback;
  }
  function roomLabel(r){
    return r.id==='all'||r.id===teamBoard?roomName(r):tr('Проект «{name}»').replace('{name}',roomName(r));
  }
  const participants=n=>actionCount(n,[tr('участник'),tr('участника'),tr('участников')]);
  function updateParticipants(r,split){
    const totalPeople=r.people.length+(r.sessions||[]).filter(s=>!r.people.includes(s.worker)).length+(r.hiddenOfflineSessions||0);
    const pending=view.devices?.filter(d=>!d.person).length||0;
    const key=[split,totalPeople,pending].join('/');
    if(count.dataset.summary===key)return;
    count.dataset.summary=key;
    count.textContent=split?participants(totalPeople):String(totalPeople);
    requests.hidden=!pending;requests.textContent='+'+pending;
    members.title=tr('Участники')+' ('+totalPeople+')'+(pending?' +'+pending:'');
    if(split)members.removeAttribute('aria-label');
    else members.setAttribute('aria-label',members.title);
  }
  function showMembers(on,focus=true){
    roster.hidden=!on;
    const active=view?.state==='active',split=wide&&active&&!view.local;
    if(!active||split)listing=false;
    else if(view.local)listing=room==='all';
    drawer.classList.toggle('am-team-split',split);
    railTitle.hidden=!split;
    picker.hidden=!active||(!listing&&!split);
    thread.inert=listing||on;
    syncDictation(input);
    const project=!on&&!listing&&room!=='all'&&current();
    back.hidden=!on&&!current()?.session&&(!active||split||(view.local&&listing));
    back.title=on||listing||current()?.session?tr('Назад'):view?.local?tr('Все проекты'):tr('Список чатов');
    back.setAttribute('aria-label',back.title);
    const r=current();
    members.hidden=thread.inert||!r||r.session||view.local&&!r.parent;
    caption.hidden=split&&!members.hidden;
    if(!members.hidden)updateParticipants(r,split);
    const team=view?.team||tr('Чаты');
    if(split&&railTitle.textContent!==team)railTitle.textContent=team;
    const home=view?.local?tr('Сеть «{name}»').replace('{name}',()=>view.networkName):
      view?.team?tr('Команда «{name}»').replace('{name}',()=>view.team):label;
    const heading=on?tr('Участники'):project?.id===teamBoard?home:project?roomLabel(project):listing&&!view?.local?team:home;
    if(title.textContent!==heading){title.textContent=heading;title.removeAttribute('title');}
    const topic=project?.id===teamBoard?tr('Координаторы'):room==='all'&&!view?.local&&!listing&&!on&&r?tr('Администраторы'):project?.session?project.name:project?.workerRoom?tr('Воркеры'):project&&!view.local?(project.parent?tr('Координаторы'):tr('Администраторы')):'';
    if(subtitle.textContent!==topic){subtitle.textContent=topic;subtitle.hidden=!topic;}
    const context=topic?heading+', '+topic:heading;
    if(feed.getAttribute('aria-label')!==context)feed.setAttribute('aria-label',context);
    const n=(view?.rooms||[]).reduce((n,r)=>n+(r.id===room?0:unreadCount(r)),0);
    otherUnread.hidden=!n||back.hidden||on||listing;
    if(!otherUnread.hidden)otherUnread.textContent=n>99?'99+':'+'+n;
    if(on&&focus)renderRoster();
    if(focus){
      (on?back:members).focus();
      if(on)roster.scrollTop=0;
      else markRead();
    }
  }
  function participantIdentity(r,id,name){
    if(id.startsWith('c:')){
      name=(r?.id===teamBoard?view.people.find(p=>p.id===id)?.project:projectTitle(r))||name;
    }else if(id.startsWith('w:'))name=workerName(id,r,name);
    else if(!id.includes(':')){
      const admin=view.people.find(p=>p.id===id);
      name=admin?.adminName||admin?.name||name;
    }
    const label=(name||'').trim().normalize();
    let hash=0;
    for(const c of label.toLowerCase())hash=(Math.imul(hash,31)+c.codePointAt(0))>>>0;
    return {tone:hash%8,initial:Array.from(label)[0]?.toUpperCase()||'?'};
  }
  // Resolve collisions once per room snapshot, independently of message order.
  // Assign workers after admins and coordinators so new tasks cannot shift their colors.
  const roomIdentities=new WeakMap();
  function participantColor(node,id,name){
    const r=current();
    if(r&&!roomIdentities.has(r)){
      const identities=new Map(),used=new Set();
      const rank=id=>id.startsWith('w:')?2:id.startsWith('c:')?1:0;
      const ids=[...r.people].sort((a,b)=>rank(a)-rank(b)||(a<b?-1:a>b?1:0));
      const labels=new Map(ids.map(key=>[key,key.startsWith('w:')?'':sender(key,r,'')]));
      for(const session of r.sessions||[])labels.set(session.id,session.name);
      for(const [key,label] of labels){
        const identity=participantIdentity(r,key,label);
        let tone=identity.tone;
        // Step across the palette instead of picking an adjacent shade.
        while(used.size<8&&used.has(tone))tone=(tone+5)%8;
        if(used.size>=8)tone=used.size;
        used.add(tone);
        identities.set(key,{...identity,tone});
      }
      roomIdentities.set(r,identities);
    }
    const {initial,tone}=roomIdentities.get(r)?.get(id)||participantIdentity(r,id,name);
    if(tone<8)node.dataset.tone=tone;
    else{
      // Space extra hues around the color wheel by the golden angle.
      node.dataset.tone='extra';
      node.style.setProperty('--am-person-hue',String((tone-8)*137.508%360));
    }
    return initial;
  }
  function avatar(owner,id,name){
    const a=el('span',undefined,'am-team-avatar');
    a.textContent=participantColor(owner,id,name);
    a.setAttribute('aria-hidden','true');
    return a;
  }
  let deviceSignature='';
  function renderDevices(){
    const key=JSON.stringify([view.scope,view.self,view.state,view.device,view.devices,view.people]);
    if(key===deviceSignature)return;
    deviceSignature=key;
    devices.hidden=true;devices.replaceChildren();
    if(view.local||(!view.devices?.length&&!['link','pending'].includes(view.state)))return;
    devices.hidden=false;
    // Keep an outstanding request above the notification preferences on short screens.
    if(view.state!=='active'||view.devices?.some(d=>!d.person))card.before(devices);
    else card.after(devices);
    devices.append(el('h3',tr('Мои устройства'),'am-settings-card-title'));
    if(view.state==='link'){
      devices.append(hint(tr('Чтобы открыть переписку на этом компьютере, подтвердите доступ на другом.')),
        button(tr('Запросить доступ'),()=>act({action:'request_link'})));
    }else if(view.state==='pending'){
      devices.append(hint(tr('Сверьте код в настройках чата на другом компьютере.')),
        el('strong',view.device.slice(0,8)),button(tr('Отменить запрос'),()=>act({action:'cancel_link'})));
    }
    for(const d of view.devices||[]){
      const row=el('div',undefined,'am-team-device');
      const code=d.id.slice(0,8);
      const device=el('div');
      device.append(el('span',d.person?person(d.person):d.name),hint(code));
      row.append(device);
      if(!d.person){
        row.append(button(tr('Принять'),()=>{
          askConfirm(tr('Подключить устройство?'),d.name+' ('+code+')\n'+tr('Сверьте код на втором устройстве. После подключения ему будет доступна ваша переписка.'),tr('Принять'),()=>act({action:'approve',target:d.id,link:view.self}));
        }));
      }
      if(d.id!==view.device)row.append(button(d.person?tr('Отключить'):tr('Отклонить'),()=>confirmRemove({action:'remove',target:d.id},d.name+' ('+code+')')));
      devices.append(row);
    }
  }
  function rosterPresence(r,id){
    if(id===view.self)return 'online';
    const online=r.presence?.[id]?.online;
    if(online===true)return 'online';
    if(online===false||r.offline?.includes(id))return 'offline';
    return 'unknown';
  }
  function rosterSessions(r){
    const sessions=r.sessions||[];
    if(typeof r.hiddenOfflineSessions==='number')return {sessions,more:r.hiddenOfflineSessions>0};
    // Older gateways send the entire directory. Keep their unread rows visible.
    const active=sessions.filter(session=>session.online!==false);
    const activity=session=>Math.max(session.seenAt||0,session.latest?.at||0);
    const offline=sessions.filter(session=>session.online===false)
      .sort((a,b)=>activity(b)-activity(a)||(b.latestSeq||0)-(a.latestSeq||0));
    let remaining=archiveLimits.get(r.parent)||0;
    const visible=offline.filter((session,index)=>{
      if(index<offlineSessionPageSize||session.unread>0)return true;
      if(!remaining)return false;
      remaining--;return true;
    });
    return {sessions:[...active,...visible],more:visible.length<offline.length};
  }
  async function showMoreSessions(r,control){
    if(busy||paging||!r?.parent||control.getAttribute('aria-disabled')==='true')return;
    const extra=archiveLimits.get(r.parent)||0;
    archiveLimits.set(r.parent,extra+offlineSessionPageSize);
    if(typeof r.hiddenOfflineSessions!=='number'){renderRoster();return;}
    control.setAttribute('aria-disabled','true');
    control.textContent=tr('Загружаем…');
    await refresh();
    if(control.isConnected){
      control.removeAttribute('aria-disabled');
      control.textContent=tr('Показать ещё');
      if(offline)archiveLimits.set(r.parent,extra);
    }
  }
  function renderRoster(){
    const r=current();
    if(!r){showMembers(false,false);roster.replaceChildren();return;}
    const focused=roster.contains(document.activeElement)?document.activeElement.dataset.rosterPerson:null;
    const scrollTop=roster.scrollTop;
    const groups=new Map(Object.entries({
      online:tr('Онлайн'),offline:tr('Офлайн'),unknown:tr('Статус неизвестен')
    }).map(([status,name])=>{
      const section=el('section',undefined,'am-team-roster-group');
      section.setAttribute('aria-label',name);
      section.append(el('h4',name,'am-team-roster-heading'));
      return [status,section];
    }));
    roster.replaceChildren(hint(roomLabel(r)));
    for(const id of r.people){
      if(r.sessions?.some(session=>session.worker===id))continue;
      const canAddress=r.workerRoom&&id!==view.self;
      const row=canAddress?button('',()=>{
        if(busy||current()?.id!==r.id||!current().people.includes(id))return;
        showMembers(false,false);
        hideSuggestions();
        insertRecipient(id,0,0);
      },'am-team-row am-team-person am-team-recipient'):el('div',undefined,'am-team-row am-team-person');
      const worker=id.startsWith('w:'),computer=r.presence?.[id]?.computer;
      const task=worker&&view.workerTitles?.[id];
      const name=worker?workerName(id,r):sender(id,r);
      const role=worker?tr('Воркер'):!id.includes(':')&&(view.local||view.people.find(p=>p.id===id)?.adminName)?tr('Администратор'):'';
      const info=el('span',undefined,'am-team-person-info'),heading=el('span',undefined,'am-team-person-heading');
      const label=el('span',name,'am-team-person-name');
      if(worker)fitWorkerLabel(label,id,r);
      if(!task)label.title=name;
      if(id.startsWith('c:')&&computer)label.title+='\n'+computer;
      if(r.changedAt?.[id]){
        const when=new Date(r.changedAt[id]*1000).toLocaleString(document.documentElement.lang||undefined,{day:'numeric',month:'short',hour:'2-digit',minute:'2-digit'});
        label.title+='\n'+tr('Смена координатора {time}').replace('{time}',when);
      }
      heading.append(label);
      if(role)heading.append(el('span',role,'am-team-person-role'));
      info.append(heading);
      if(task){
        info.append(el('span',task,'am-team-task-title'));
        row.dataset.tooltip=task;
        row.setAttribute('aria-description',task);
      }
      row.append(avatar(row,id,name),info);
      if(!canAddress&&r.invitedByMe?.includes(id))row.append(button(tr('Исключить'),()=>confirmRemove({action:'exclude',room,target:id},name)));
      if(canAddress)row.dataset.rosterPerson=id;
      groups.get(rosterPresence(r,id)).append(row);
    }
    const project=r.parent?view.rooms.find(p=>p.id===r.parent):r;
    if(r.parent&&!r.session){
      const {sessions,more}=rosterSessions(r);
      for(const session of sessions){
        const row=el('div',undefined,'am-team-row am-team-person am-team-session');
        const info=el('div'), label=el('span',session.name,'am-team-person-name');
        label.title=session.name;
        const details=tr('Независимая сессия')+', '+session.client;
        const detail=el('span',details,'am-small am-muted');detail.title=details;
        info.append(label,detail);
        const status=session.online===true?'online':session.online===false?'offline':'unknown';
        const action=status==='offline'?tr('История'):tr('Переписка');
        const openThread=button(action,()=>choose(session.id));
        openThread.dataset.rosterPerson=session.id;
        openThread.title=tr('Видят только эта сессия, координатор и администратор проекта');
        openThread.setAttribute('aria-label',action+' '+session.name);
        row.append(avatar(row,session.id,session.name),info);
        const unread=unreadCount(view.rooms.find(thread=>thread.id===session.id));
        if(unread)row.append(unreadBadge(unread));
        row.append(openThread);groups.get(status).append(row);
      }
      if(more){
        const moreSessions=button(tr('Показать ещё'),()=>showMoreSessions(current(),moreSessions),'am-quiet-button am-team-roster-more');
        moreSessions.dataset.rosterPerson='more-offline';
        groups.get('offline').append(moreSessions);
      }
    }
    for(const section of groups.values()){
      if(section.childElementCount>1)roster.append(section);
    }
    roster.scrollTop=scrollTop;
    if(focused)roster.querySelector('[data-roster-person="'+CSS.escape(focused)+'"]')?.focus({preventScroll:true});
    if(project&&project.id!=='all'&&project.id!==teamBoard&&!project.mapped&&!project.projectKey&&view.projects?.length){
      const select=button(tr('Выбрать локальный проект'),()=>chooseLocalProject(project,select));
      roster.append(select);
    }
    if(view.devices?.some(d=>!d.person))roster.append(button(tr('Мои устройства'),()=>show('teamchat')));
    if(r.parent||r.id==='all'||r.id===teamBoard)return;
    for(const id of r.invitedByMe||[]){
      if(r.people.includes(id))continue;
      const row=el('div',undefined,'am-team-row');
      const name=sender(id,r,person(id));
      row.append(el('span',name),button(tr('Отозвать приглашение'),()=>confirmRemove({action:'exclude',room,target:id},name)));
      roster.append(row);
    }
    const available=view.people.filter(p=>!p.id.includes(':')&&!r.people.includes(p.id)&&!r.invitedByMe?.includes(p.id));
    if(!available.length)return;
    const invite=button(tr('Пригласить участника'),()=>{
      invite.hidden=true;
      for(const p of available){
        const row=el('div',undefined,'am-team-row');
        row.append(el('span',sender(p.id,r,p.name)),button(tr('Пригласить'),()=>act({action:'invite',room,target:p.id})));
        roster.append(row);
      }
    });
    roster.append(invite);
  }
  function confirmRemove(q,name){
    askConfirm(tr('Закрыть доступ к чату?'),name,tr('Подтвердить'),()=>act(q));
  }
  function render(){
    const selected=current();
    const configRoom=selected?.parent&&!selected.session?selected.parent:'';
    if(configRoom!==mcpCard.dataset.room){mcpStatus.textContent='';mcpCard.dataset.room=configRoom;}
    mcpCard.hidden=!configRoom;
    showMembers(!roster.hidden&&view.state==='active',false);
    const rosterStates=selected?.people?.map(id=>[id,rosterPresence(selected,id)]);
    const next=JSON.stringify([view.state,view.networkName,view.device,view.self,view.people,view.workerTitles,agentSignature(selected),rosterStates,view.devices,view.projects,view.rooms?.map(r=>[r.id,r.name,r.audience,r.invited,r.invitedByMe,r.mapped,r.projectKey,r.bound,r.offline,r.changedAt,r.sessions,r.hiddenOfflineSessions]),room]);
    if(signature!==next){
      signature=next;
      if(view.state!=='active'){
        composer.hidden=roster.hidden=picker.hidden=true;thread.inert=false;
        feed.replaceChildren();
        if(view.state==='pending'||view.state==='link'){
          feed.append(hint(view.state==='pending'?tr('Ожидаем подтверждения на другом компьютере.'):tr('Переписка уже есть на другом компьютере.')),
            button(tr('Настройки чата'),()=>show('teamchat')));
        }else if(view.state==='upgrade')feed.append(hint(tr('Обновите сервер сети и шлюз команды.')));
        else feed.append(hint(tr('Нет связи с чатом команды')));
        return;
      }
      if(view.local){
        if(listing||!current()?.bound)composer.hidden=true;
      }
      if(!roster.hidden)renderRoster();
      attach.hidden=!!current()?.session;
      if(composer.hidden&&(!view.local||!listing&&current()?.bound)){
        const draft=drafts.get(room);
        input.value=draft?.text||'';showDraft(draft?.pictures||[]);
        mention=draft?.mention||'';inlineMention=draft?.inlineMention||null;reply=draft?.reply||null;composer.hidden=false;
        syncDictation(input);
      }
      renderLinks();
      if(preview)suggest(options[active]);
      updateSend();
    }
    if(view.state!=='active')return;
    const listKey=JSON.stringify([room,view.team,view.projects,view.rooms.map(r=>[r.id,r.name,r.invited,r.unread,r.bound,r.people?.length])]);
    if(listSignature!==listKey){
      listSignature=listKey;
      if(!picker.hidden)renderProjects();
    }
    if(view.room!==room||(view.local&&room==='all'))return;
    showTyping(view.typing);
    if(!view.paused&&!view.unchanged){
      const latest=view.posts||[];
      if(!posts.length||!latest.length||latest[0].seq>posts.at(-1).seq){
        if(posts.length&&view.more&&!atBottom()){
          newer=true;
        }else{
          posts=latest;more=!!view.more;newer=!!view.newer;showLatest=false;
          firstUnread=view.firstUnread||0;
          if(firstUnread)focusSeq=firstUnread;
        }
      }else{
        const merged=[...posts.filter(p=>p.seq<latest[0].seq),...latest.filter(p=>p.seq>=posts[0].seq)];
        if(merged.length>windowLimit&&!atBottom())newer=true;
        else{
          if(merged.length>windowLimit)more=true;
          posts=merged.slice(-windowLimit);
        }
      }
    }
    paint();
  }
  function choose(id){
    if(workerAddress&&id!==workerAddress.room)workerAddress=null;
    if(room===id&&!current()?.unread){showMembers(false,false);showProjects(false);return;}
    enterRoom(id);
  }
  function enterRoom(id,seq=0,opening=false){
    const target=view?.rooms?.find(r=>r.id===id&&!r.invited);
    if(view?.state!=='active'||!target){
      switchRoom(id);focusSeq=seq;refresh(opening);return;
    }
    rememberRoom();
    saveDraft();room=id;message();reset(true);
    focusSeq=0;
    const page=previews.get(id);
    const cached=page?.audience===target.audience?page:null;
    // Leave view.room unset until the history response confirms access.
    // Preview rendering alone must never advance a read receipt.
    // A cached scrollback page can be older than every unread message.
    const seeking=seq||target.unread;
    view={...view,room:undefined,posts:undefined,outbox:seeking?undefined:cached?.outbox,paused:false};
    render();
    if(seq&&target.latest?.seq===seq&&target.latest.text&&!cached?.posts.some(p=>p.seq===seq)){
      // The notification carries text only. Fetch quotes, pictures and context.
      paint([target.latest]);
    }else if(cached&&!seeking){
      for(const [seq,loaded] of cached.images)pictureCache.set(seq,loaded);
      ({posts,more,newer,firstUnread,historyVersion}=cached);
      if(cached.nodes){
        feed.replaceChildren(...cached.nodes);
        scrollSignature=cached.scrollSignature;
      }
      paint();
      feed.scrollTop=cached.top??feed.scrollHeight;
      updateJump();
      if(!opening&&!offline&&!cached.outbox?.length){
        // Supersede any previous room response without pushing back the
        // periodic sync deadline on each switch.
        generation++;
        if(!due)waitForChanges();
        return;
      }
    }
    focusSeq=seq;
    refresh(opening);
  }
  function showProjects(on){
    if(view.local){
      if(!on){close();return;}
      enterRoom('all');return;
    }
    listing=on&&!wide;
    showMembers(false,false);
    if(on){
      search.value='';renderProjects();
      const selected=list.querySelector('[aria-current=true]')||list.querySelector('button');
      if(!search.hidden)search.focus();
      else if(selected){selected.focus();selected.scrollIntoView({block:'nearest'});}
    }else{
      (back.hidden?input:back).focus();
      markRead();
    }
  }
  function unreadBadge(n){
    const b=el('span',n>99?'99+':'+'+n,'am-team-unread');
    b.title=tr('Непрочитанных — {n}').replace('{n}',n);return b;
  }
  function chooseLocalProject(r,trigger){
    const projects=view.projects||[];
    const action=r.invited?'accept':'map_project';
    const join=()=>act({action,room:r.id});
    if(!projects.length){if(r.invited)join();return;}
    const entries=projects.map(p=>({
      text:projects.some(other=>other.key!==p.key&&other.name===p.name)?p.name+' ('+p.key.slice(0,6)+')':p.name,
      detail:tr('Координатор этого проекта появится в чате автоматически.'),
      pick:()=>act({action,room:r.id,op:p.key})
    }));
    if(r.invited)entries.push({separator:true},{text:tr('Вступить без проекта'),pick:join});
    const box=trigger.getBoundingClientRect();
    popMenu(box.left,box.top,entries,null,'',trigger);
  }
  function renderProjects(){
    pickerTitle.hidden=!view.local;
    const query=search.value.trim().toLocaleLowerCase();
    const focused=list.contains(document.activeElement)?document.activeElement.dataset.room:null;
    const offset=list.scrollTop,first=!list.childElementCount;
    list.replaceChildren();
    const local=(view.projects||[]).map(p=>({id:p.key,name:p.name,local:true}));
    const projects=[...view.rooms,...local].filter(r=>!r.parent&&r.id!=='all'&&r.id!==teamBoard&&(!view.local||r.local||r.board));
    search.hidden=projects.length<(view.local?6:3);
    if(search.hidden)search.value='';
    const roomThreads=id=>view.rooms.filter(thread=>thread.sessionParent===id);
    function channel(r,name,project=''){
      const threads=[r,...roomThreads(r.id)];
      const target=unreadRoom(threads);
      const row=button('',()=>choose(target?.id||r.id),'am-team-project-row am-team-channel');
      row.dataset.room=r.id;
      if(r.id===room||current()?.sessionParent===r.id)row.setAttribute('aria-current','true');
      const count=threads.reduce((n,thread)=>n+unreadCount(thread),0);
      if(project)row.setAttribute('aria-label',project+', '+name+(count?', +'+count:''));
      const label=el('span',name);
      label.addEventListener('pointerenter',showClippedName);
      row.append(label);
      if(count)row.append(unreadBadge(count));
      list.append(row);
      if(focused===r.id)row.focus({preventScroll:true});
    }
    const team=tr('Команда','team');
    const channels=view.rooms.filter(r=>r.id==='all'||r.id===teamBoard).filter(r=>
      search.hidden||!query||[team,view.team,roomName(r)].some(s=>s?.toLocaleLowerCase().includes(query)));
    if(!view.local&&channels.length){
      list.append(el('h4',team,'am-team-project-name'));
      for(const r of channels)channel(r,roomName(r),team);
    }
    for(const r of projects){
      if(!search.hidden&&!roomName(r).toLocaleLowerCase().includes(query))continue;
      const name=roomName(r);
      if(r.board&&!r.invited&&(!view.local||r.workers)){
        list.append(el('h4',name,'am-team-project-name'));
        if(!view.local)channel(r,tr('Администраторы'),name);
        channel(r.board,tr('Координаторы'),name);
        const workers=view.rooms.find(item=>item.workerRoom&&item.parent===r.id);
        if(workers)channel(workers,tr('Воркеры'),name);
        continue;
      }
      const chats=r.board?[r.board,...roomThreads(r.board.id)]:[];
      const row=button('',()=>{
        if(r.local)act({action:'open_project',op:r.id});
        else if(r.invited)chooseLocalProject(r,row);
        else if(view.local)choose(unreadRoom(chats)?.id||r.board.id);
        else choose(r.id);
      },'am-team-project-row');
      row.dataset.room=r.id;
      const info=el('span',undefined,'am-team-project-info');
      info.append(el('strong',name));
      if(!view.local)info.append(el('span',r.local?tr('На этом компьютере'):r.invited?tr('Вступить'):participants(r.people?.length||0),'am-small am-muted'));
      row.append(info);
      const unread=chats.reduce((n,thread)=>n+unreadCount(thread),unreadCount(r));
      if(unread)row.append(unreadBadge(unread));
      list.append(row);
      if(focused===r.id)row.focus({preventScroll:true});
    }
    if(!list.childElementCount)list.append(hint(query&&!search.hidden?tr('Проекты не найдены'):view.local?tr('Пока нет координаторов'):tr('Пока нет чатов проектов')));
    list.scrollTop=offset;
    if(first&&wide)list.querySelector('[aria-current=true]')?.scrollIntoView({block:'nearest'});
  }
  function receipt(readBy,pending=false){
    const status=pending?'sending':readBy?'read':'sent';
    const text=pending?tr('Отправляется'):readBy?tr('Прочитали — {n}').replace('{n}',readBy):tr('Отправлено');
    const mark=el('span',undefined,'am-team-receipt');
    mark.dataset.status=status;mark.title=text;
    mark.setAttribute('role','img');mark.setAttribute('aria-label',text);
    const svg=document.createElementNS('http://www.w3.org/2000/svg','svg');
    svg.setAttribute('viewBox','0 0 20 14');svg.setAttribute('aria-hidden','true');
    const path=document.createElementNS(svg.namespaceURI,'path');
    path.setAttribute('d',pending?'M16 7a6 6 0 1 1-12 0 6 6 0 0 1 12 0M10 3.5V7l2 1.5':
      readBy?'M1 7l4 4 9-9M8.5 9.5l1.5 1.5 9-9':'M4 7l4 4 9-9');
    svg.append(path);mark.append(svg);return mark;
  }
  function appendPost(article,stamp,readBy,problem){
    const group=el('div',undefined,'am-message-group am-team-post');
    const footer=el('footer',undefined,'am-team-stamp am-message-time');
    if(stamp)footer.append(stamp);
    if(problem){
      footer.append(el('span',problem.text),button(tr('Убрать'),()=>act({action:'dismiss',op:problem.op})));
    }else if(article.classList.contains('mine')){
      footer.append(receipt(readBy,!stamp));
    }
    group.append(article,footer);
    feed.append(group);
  }
  function paint(items=posts){
    const out=(newer?[]:view.outbox||[]).filter(x=>!items.some(p=>p.op===x.request.op&&p.author===view.self));
    const key=JSON.stringify([current()?.people,projectTitle(current()),agentSignature(current()),view.people,view.workerTitles,items[0]?.seq,items.at(-1)?.seq,out,more,newer,firstUnread,items.map(p=>p.readBy||0),new Date().toDateString()]);
    if(key===scrollSignature&&!focusSeq)return;
    const bottom=!scrollSignature||atBottom();scrollSignature=items===posts?key:'';
    watch.disconnect();feed.replaceChildren();
    if(more)feed.append(pageButton('older',tr('Ранее')));
    if(!items.length&&!out.length){
      const alone=!view.local&&current()?.people?.length===1;
      feed.append(hint(alone&&room!=='all'&&room!==teamBoard?tr('Пока здесь только вы. Пригласить коллег можно в списке участников.'):tr('Здесь пока нет сообщений')));
    }
    let day='';
    for(const p of items){
      const time=new Date(p.at*1000),date=time.toDateString(),now=new Date();
      if(date!==day){
        day=date;
        const options={day:'numeric',month:'long'};
        if(time.getFullYear()!==now.getFullYear())options.year='numeric';
        const text=date===now.toDateString()?tr('Сегодня'):time.toLocaleDateString(document.documentElement.lang||undefined,options);
        feed.append(el('div',text,'am-team-day am-small am-muted'));
      }
      const stamp=el('time',time.toLocaleTimeString([],{hour:'2-digit',minute:'2-digit',hourCycle:'h23'}));
      stamp.dateTime=time.toISOString();stamp.title=time.toLocaleString();
      if(p.author==='system:coordinator_changed'){
        const notice=el('div',tr('У сети «{name}» сменился координатор').replace('{name}',()=>p.name),'am-team-change am-small am-muted');
        notice.dataset.seq=p.seq;notice.setAttribute('role','note');
        notice.append(stamp);feed.append(notice);
        continue;
      }
      if(p.seq===firstUnread)feed.append(el('div',tr('Новые сообщения'),'am-team-day am-team-first-unread am-small am-muted'));
      const mine=p.author===view.self,article=el('article');
      article.dataset.seq=p.seq;article.classList.toggle('mine',mine);
      if(p.author.startsWith('c:'))article.classList.add('am-coordinator-post');
      if(!mine){
        const name=sender(p.author,current(),p.name);
        article.append(avatar(article,p.author,name));
        if(current()?.workerRoom&&p.author.startsWith('w:')){
          const id=room,owner=identity();
          const active=()=>!drawer.hidden&&room===id&&view?.scope===owner.scope&&view?.self===owner.self&&article.isConnected;
          const unavailable=tr('Задача недоступна на этом компьютере.');
          let lookup;
          const resolveTask=()=>lookup??=request({...owner,action:'worker_task',room:id,target:p.author}).then(task=>{
            if(!task?.id||!task.project)throw Error();
            return task;
          }).finally(()=>{lookup=null;});
          const link=button(name,async()=>{
            link.disabled=true;
            try{
              const task=await resolveTask();
              if(active()){close();openTaskNotification(task.project,task.id,task.title);}
            }catch{
              if(active())message(unavailable);
            }finally{link.disabled=false;}
          },'am-meta-author am-worker-link');
          fitWorkerLabel(link,p.author,current(),p.name);
          link.dataset.tooltip=tr('Открыть задачу');
          const describeTask=async()=>{
            if(!active())return;
            let description;
            try{
              const task=await resolveTask();
              description=task.title||tr('Открыть задачу');
            }catch{description=unavailable;}
            if(!active())return;
            link.dataset.tooltip=description;
            link.setAttribute('aria-description',description);
          };
          link.addEventListener('pointerenter',event=>{
            if(event.pointerType==='mouse')void describeTask();
          });
          link.addEventListener('focus',()=>{
            if(link.matches(':focus-visible'))void describeTask();
          });
          article.append(link);
        }else article.append(el('div',name,'am-meta-author'));
      }
      article.tabIndex=0;
      article.onpointerdown=()=>{
        const selection=window.getSelection();
        article.keepSelection=!selection?.isCollapsed&&selection?.containsNode(article,true);
      };
      article.oncontextmenu=e=>replyMenu(e,p,article);
      article.onkeydown=e=>{
        if(e.key==='ContextMenu'||(e.shiftKey&&e.key==='F10'))replyMenu(e,p,article);
      };
      postLinks(article,p);
      if(p.imageCount)appendPictures(article,p.seq);
      if(p.text)article.append(el('p',p.text,'am-message-content'));
      appendPost(article,stamp,p.readBy);
    }
    if(newer)feed.append(pageButton('newer',tr('Далее')));
    for(const x of out){
      const item=el('article',undefined,'mine');
      postLinks(item,x.request);
      if(x.request.images?.length)appendPictures(item,0,x.request.images);
      if(x.request.text)item.append(el('p',x.request.text,'am-message-content'));
      const problem=x.problem&&{op:x.request.op,text:x.problem==='upgrade'?tr('Обновите сервер сети и шлюз команды.'):x.problem==='images_full'?tr('В чате закончилось место для картинок'):tr('Не отправлено. Проверьте участников.')};
      appendPost(item,null,0,problem);
    }
    if(focusSeq){
      const target=feed.querySelector('[data-seq="'+focusSeq+'"]');
      if(target){
        const boundary=focusSeq===firstUnread&&feed.querySelector('.am-team-first-unread');
        (boundary||target).scrollIntoView({block:boundary?'start':'center'});
        focusSeq=0;target.classList.add('highlight');
        setTimeout(()=>target.classList.remove('highlight'),2400);
      }else focusSeq=0;
    }else if(bottom)feed.scrollTop=feed.scrollHeight;
    updateJump();
  }
  function pageButton(direction,label){
    const row=el('div',undefined,'am-team-page');
    row.dataset.direction=direction;
    row.append(button(label,()=>pageHistory(direction),'am-quiet-button'));
    return row;
  }
  async function pageHistory(direction,seq=0){
    if(busy||paging||!posts.length||drawer.hidden)return;
    const older=direction==='older',later=direction==='newer';
    const cursor=older?{before:posts[0].seq}:later?{after:posts.at(-1).seq}:seq?{seq}:{};
    const token=++generation;
    stopSync();intent=0;
    const row=feed.querySelector('[data-direction="'+direction+'"]');
    const loader=activityLoader(row?'am-archive-loading':'am-history-loader-top',tr('Загружаем…'));
    paging=loader;
    if(row){row.querySelector('button').disabled=true;row.append(loader);}
    else{jump.disabled=true;feed.after(loader);}
    try{
      const r=await request({...identity(),action:'history',room,...cursor});
      if(token!==generation||paging!==loader)return;
      if(r.state!=='active'||r.room!==room||r.self!==view.self||r.scope!==view.scope){
        saveDraft();reset();schedule(0);return;
      }
      historyVersion='';
      const batch=r.posts||[];
      const top=feed.getBoundingClientRect().top;
      const anchor=[...feed.querySelectorAll('[data-seq]')].find(n=>n.getBoundingClientRect().bottom>top);
      const y=anchor?.getBoundingClientRect().top;
      if(older){
        more=!!r.more;
        posts=[...batch,...posts];
        if(posts.length>windowLimit){posts.length=windowLimit;newer=true;}
      }else if(later){
        newer=!!r.newer;
        posts=[...posts,...batch];
        if(posts.length>windowLimit){posts=posts.slice(-windowLimit);more=true;}
      }else{
        posts=batch;more=!!r.more;newer=!!r.newer;
        focusSeq=seq;scrollSignature='';
      }
      view.outbox=r.outbox;
      paint();
      if((older||later)&&anchor){
        const same=feed.querySelector('[data-seq="'+anchor.dataset.seq+'"]');
        if(same)feed.scrollTop+=same.getBoundingClientRect().top-y;
      }
    }catch{
      if(token===generation)message(tr('Не удалось загрузить чат.'));
    }finally{
      loader.remove();
      if(row)row.querySelector('button').disabled=false;
      if(paging===loader){
        jump.disabled=false;paging=null;
        if(token===generation){markRead();if(posts.length)waitForChanges();else schedule(0);}
        else if(!busy)schedule(0);
      }
    }
  }
  // Match archive paging. A render, scroll restoration or image resize must
  // never walk additional pages without another user gesture.
  function checkEdge(){
    if(!intent||performance.now()>until||paging||busy)return;
    if(intent<0&&more&&feed.scrollTop<=64)pageHistory('older');
    else if(intent>0&&newer&&feed.scrollHeight-feed.scrollTop-feed.clientHeight<=64)pageHistory('newer');
  }
  function pull(delta){
    intent=Math.sign(delta);until=performance.now()+1000;
    requestAnimationFrame(checkEdge);
  }
  feed.addEventListener('wheel',e=>{if(!e.ctrlKey)pull(e.deltaY);},{passive:true});
  feed.addEventListener('keydown',e=>{
    if(['ArrowUp','PageUp','Home'].includes(e.key))pull(-1);
    if(['ArrowDown','PageDown','End'].includes(e.key))pull(1);
  });
  feed.addEventListener('touchstart',e=>{touchY=e.touches[0].clientY;},{passive:true});
  feed.addEventListener('touchmove',e=>{
    const y=e.touches[0].clientY;pull(touchY-y);touchY=y;
  },{passive:true});
  function markRead(){
    if(view?.room!==room||!visible()||!current()?.unread||focusSeq||paging||busy)return;
    let seq=posts.at(-1)?.seq;
    if(!atBottom()){
      const bounds=feed.getBoundingClientRect();
      const last=[...feed.querySelectorAll('article[data-seq]')].reverse().find(n=>{
        const box=n.getBoundingClientRect();
        return box.bottom<=bounds.bottom&&box.bottom>bounds.top;
      });
      seq=Number(last?.dataset.seq);
    }
    if(!seq||seq<=Math.max(lastRead,current().read||0))return;
    lastRead=seq;
    const owner=identity(),id=room,audience=current().audience;
    const sameRoom=()=>id===room&&owner.scope===view?.scope&&owner.self===view.self&&audience===current()?.audience;
    const release=()=>{if(sameRoom()&&lastRead===seq)lastRead=0;};
    request({...owner,action:'read',room,read:seq}).then(r=>{
      if(r.self!==owner.self||r.state!=='active'){release();return;}
      if(sameRoom()){
        const active=current();
        if(active?.latest&&active.latest.seq<=seq){
          active.unread=0;active.read=seq;active.latest=null;
          counts();
          if(!picker.hidden)renderProjects();
        }else schedule(0);
      }
    }).catch(release);
  }
  feed.addEventListener('scroll',()=>{
    updateJump();checkEdge();clearTimeout(readTimer);readTimer=setTimeout(markRead,200);
  },{passive:true});
  window.addEventListener('focus',markRead);
  document.addEventListener('visibilitychange',()=>{
    // Retain the scroll position while hidden. Reconcile history and
    // membership before advancing the read receipt on return.
    if(!document.hidden&&!drawer.hidden)refresh();
  });
  function updateSend(){
    const r=current();if(!r)return;
    sizeComposer(input);
    const stale=(draftText()||pictures.length||mention||reply)&&drafts.get(room)?.audience!==r.audience;
    warning.hidden=!stale;
    const label=stale?tr('Проверить'):tr('Отправить');
    send.title=label;send.setAttribute('aria-label',label);
    if(!!stale!==send.classList.contains('am-primary')){
      send.className=stale?'am-primary':'am-send-icon';
      send.replaceChildren(stale?label:arrow);
    }
    attach.disabled=busy||!!preparation||pictures.length>=4;
    send.disabled=dictating||(!!view.local&&!r.bound)||busy||!!preparation||(!withoutAddress(draftText()).trim()&&!pictures.length)||!!(mention&&!r.people.includes(mention))||!!unresolved();
  }
  function unresolved(){const r=current();return (r?.parent||r?.id===teamBoard)&&(!view.local||r.workerRoom)&&!r.session&&/(?:^|\s)@/u.test(withoutAddress(draftText()));}
  function updateDraft(e,previous){
    preview=null;
    trackAddress(drafts.get(room)?.text||'');
    typingUntil=input.value.trim()?Date.now()+4500:0;
    saveDraft();if(!e.isComposing)suggest(previous);updateSend();
    if(subscription&&typingUntil&&!view.local&&!newer&&Date.now()>=nextTyping)schedule(150);
  }
  input.oninput=updateDraft;
  input.addEventListener('blur',()=>{typingUntil=0;});
  input.onkeydown=e=>{if(mentionKey(e))return;if(e.key==='Enter'&&!e.shiftKey&&!e.isComposing){e.preventDefault();submit();}};
  composer.onsubmit=e=>{e.preventDefault();submit();};
  async function submit(){
    if(dictating){finishDictation(input);return;}
    const r=current(),text=withoutAddress(draftText()).trim();
    if(!r||(!text&&!pictures.length)||busy||preparation||unresolved()||(mention&&!r.people.includes(mention)))return;
    const maxMessageBytes=4096;
    if(new TextEncoder().encode(text).length>maxMessageBytes){message(tr('Сообщение превышает {size}').replace('{size}',formatMegabytes(maxMessageBytes)));return;}
    if(view.local&&!r.bound)return;
    if(drafts.get(room)?.audience!==r.audience){
      if(!view.local)showMembers(true);
      drafts.set(room,{text:draftText(),pictures,mention,inlineMention,reply,audience:r.audience});updateSend();return;
    }
    const op=crypto.randomUUID().replaceAll('-','');
    const id=room;
    typingUntil=0;busy=true;generation++;stopSync();input.disabled=true;syncDictation(input);updateSend();
    try{
      const images=pictures.length?pictures.slice():undefined;
      const action=mention||reply?'send_linked':'send';
      const answer=await request({...identity(),room,op,text,images,action,audience:r.audience,mention:mention||undefined,replyTo:reply?.seq});
      if(answer.queued){
        drafts.delete(id);
        if(room===id){hideSuggestions();input.value='';showDraft([]);mention='';inlineMention=null;reply=null;renderLinks();}
        if(room===id&&newer){newer=false;scrollSignature='';posts=[];focusSeq=0;showLatest=true;}
        message();
      }
    }catch(e){message(e.message);}
    finally{
      busy=false;input.disabled=false;syncDictation(input);updateSend();
      if(!drawer.hidden&&room===id&&!thread.inert)input.focus();
      refresh();
    }
  }
  refresh();
  return {
    input,placeTrigger,openWorker,
    dictationKey(){
      const r=current();
      if(view?.state!=='active'||!r?.audience||(view.local&&!r.bound))return '';
      return JSON.stringify(['chat',view.scope,view.self,room,r.audience]);
    },
    setDictating(active){
      if(dictating===active)return;
      dictating=active;
      if(active){typingUntil=0;hideSuggestions();}
      updateSend();
    }
  };
};
