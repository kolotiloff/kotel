'use strict';

// The main window owns the profile. Embedded task panes can read it without
// saving transient choices over the owner's settings.
window.createWindowPreferences=function({paneLocation,postAPI,showError}){
  const nativePreferences=new Set(['kotel-task-panes','kotel-active-pane','kotel-pane-layout','kotel-limits-computer','messenger-notice-dismissal','kotel-conversation-audio']);
  const profileKeys=new Set([...nativePreferences,'kotel-chat-badge','kotel-chat-alerts','kotel-chat-preview','kotel-chat-coordinators','kotel-chat-sound','kotel-task-sounds','kotel-task-notices','messenger-theme','messenger-chat-font','messenger-lang',
    'kotel-sidebar-group','messenger-stats-sort','messenger-stats-agent','messenger-stats-period',
    'messenger-width-nav','messenger-width-nav-split','messenger-width-queue','voice-mode','voice-language',
    'voice-silence','messenger-project','messenger-second-project','messenger-welcome-done']);
  for(const group of ['general','admins','coordinators','workers']){
    for(const option of ['badge','alerts','sound'])profileKeys.add('kotel-chat-'+group+'-'+option);
  }
  profileKeys.add('kotel-chat-direct');
  profileKeys.add('kotel-chat-position');
  let preferenceWrite=Promise.resolve(),batch=null;
  // Combine synchronous changes such as the initial import. A newer write
  // cannot overtake a previous request, even if the network response is slow.
  function save(key,value){
    if(!batch){
      batch={};
      preferenceWrite=preferenceWrite.then(async()=>{
        const changes=batch;
        batch=null;
        try{
          const keepalive=new Blob([JSON.stringify(changes)]).size<30000;
          await postAPI('/api/window-preferences',changes,4500,keepalive);
        }catch(_){
          for(const [name,saved] of Object.entries(changes)){
            if(window.kotelSettings[name]===saved)delete window.kotelSettings[name];
          }
          showError(Error(tr('Не удалось сохранить настройки окна')));
        }
      });
    }
    batch[key]=value;
  }
  function remember(key,value){
    try{localStorage.setItem(key,value);}catch(_){}
    if(nativePreferences.has(key)&&window.messengerPreferences&&window.messengerPreferences[key]!==value){
      window.messengerPreferences[key]=value;
      window.webkit?.messageHandlers?.windowPreference?.postMessage({key,value});
    }
    if(!paneLocation&&window.kotelSettings&&profileKeys.has(key)&&window.kotelSettings[key]!==value){
      window.kotelSettings[key]=value;
      save(key,value);
    }
    return preferenceWrite;
  }
  function recall(key){if(window.kotelSettings?.[key]!=null)return window.kotelSettings[key];if(nativePreferences.has(key)&&window.messengerPreferences?.[key]!=null)return window.messengerPreferences[key];try{return localStorage.getItem(key)||'';}catch(_){return '';}}
  // A damaged legacy value must not invalidate unrelated choices in the
  // initial batch. Keep the original browser/native entry intact.
  function canImport(key,value){
    if(!value||typeof value!=='string')return false;
    const large=key==='kotel-task-panes'||key==='kotel-pane-layout';
    if(new Blob([value]).size>(large?262144:8192))return false;
    if(key==='kotel-pane-layout'&&['grid','columns','stack'].includes(value))return true;
    if(large||key==='kotel-conversation-audio'||key==='kotel-chat-position'){
      try{JSON.parse(value);}catch(_){return false;}
    }
    const select={'messenger-theme':'theme-select','messenger-chat-font':'chat-font-select','messenger-lang':'lang-select'}[key];
    return !select||Array.from(document.getElementById(select).options).some(option=>option.value===value);
  }
  function importPreferences(){
    if(window.kotelSettingsUnavailable){
      showError(Error(tr('Не удалось прочитать настройки окна')));
      // The server merges edits and refuses malformed profiles. Allow later
      // changes without importing browser defaults over unread fields.
      if(!paneLocation)window.kotelSettings={};
      return;
    }
    if(window.kotelSettings&&!paneLocation){
      // Import only existing choices. Never save a system/default value on startup.
      for(const key of profileKeys){
        if(Object.hasOwn(window.kotelSettings,key))continue;
        const value=(key==='messenger-theme'?window.messengerInitialTheme:key==='messenger-chat-font'?window.messengerInitialChatFont:'')||recall(key);
        if(canImport(key,value))remember(key,value);
      }
    }
  }
  async function flushPreferences(){
    // A second batch can be queued while the first request is in flight.
    let pending;
    do{
      pending=preferenceWrite;
      await pending;
    }while(pending!==preferenceWrite);
  }
  return {remember,recall,importPreferences,flushPreferences};
};

// Reply data stays in the owning window. A late response belongs to its
// task even if the same textarea has since been reused by another chat.
window.createReplyState=function(){
  const drafts=new Map(),sending=new Set(),attempts=new Map(),errors=new Map();
  function save(task,input,attachments){
    if(!input.value&&!attachments.length){drafts.delete(task);return;}
    // Keep plain data only. An array from a removed frame can retain it.
    const files=attachments.length?JSON.parse(JSON.stringify(attachments)):[];
    drafts.set(task,{text:input.value,attachments:files,start:input.selectionStart,
      end:input.selectionEnd,direction:input.selectionDirection});
  }
  function restore(task,input){
    const draft=drafts.get(task);
    drafts.delete(task);
    input.value=draft?.text||'';
    if(draft)input.setSelectionRange(draft.start,draft.end,draft.direction);
    return draft?.attachments||[];
  }
  function attachmentOperation(payload){
    const identity=JSON.stringify(payload);
    let attempt=attempts.get(payload.task);
    if(attempt?.identity!==identity){
      attempt={identity,op:'window-'+crypto.randomUUID()};
      attempts.set(payload.task,attempt);
    }
    return attempt.op;
  }
  function accepted(task){
    drafts.delete(task);
    errors.delete(task);
    attempts.delete(task);
  }
  return {save,restore,attachmentOperation,accepted,sending,errors};
};

// A saved workspace contains chat tabs and their split geometry. File
// previews and displaced documents have no persistent identity here.
window.createPaneWorkspace=function({recall,remember}){
  function trimPaneTree(tree,ids){
    if(typeof tree==='string')return ids.delete(tree)?tree:null;
    if(!tree||!['x','y'].includes(tree.axis)||!Array.isArray(tree.children))return null;
    return paneGroup(tree.axis,tree.children.map(child=>trimPaneTree(child,ids)).filter(Boolean));
  }
  function paneGroup(axis,children){
    return children.length>1?{axis,children}:children[0]||null;
  }
  function mapPaneTree(tree,target,replacement){
    if(typeof tree==='string')return tree===target?replacement:tree;
    return paneGroup(tree.axis,tree.children.map(child=>mapPaneTree(child,target,replacement)));
  }
  function readTabs(){
    let saved;
    try{saved=JSON.parse(recall('kotel-task-panes')||'[]');}catch(_){return [];}
    if(!Array.isArray(saved))return [];
    const ids=new Set();
    return saved.filter(pane=>{
      if(![pane?.id,pane?.project,pane?.title].every(value=>typeof value==='string'&&value.trim())||ids.has(pane.id))return false;
      ids.add(pane.id);
      return true;
    });
  }
  function save(tabs,active,tree){
    const entries=tabs.map(({id,project,title,placement})=>({id,project,title,placement}));
    const layout=trimPaneTree(tree,new Set(entries.map(item=>item.id)));
    remember('kotel-task-panes',JSON.stringify(entries));
    remember('kotel-active-pane',active?.id||'');
    remember('kotel-pane-layout',JSON.stringify(layout));
  }
  function geometry(tree){
    const positions=[];
    function place(node,left,top,right,bottom){
      if(typeof node==='string'){positions.push({node,left,top,right,bottom});return;}
      const {axis,children}=node;
      const cuts=Array.from({length:children.length+1},(_,i)=>
        axis==='x'?left+(right-left)*i/children.length:top+(bottom-top)*i/children.length);
      children.forEach((child,i)=>{
        if(axis==='x')place(child,cuts[i],top,cuts[i+1],bottom);
        else place(child,left,cuts[i],right,cuts[i+1]);
      });
    }
    place(tree,0,0,1,1);
    const edges=(start,end)=>[...new Set(positions.flatMap(position=>[position[start],position[end]]))].sort((a,b)=>a-b);
    const xs=edges('left','right'),ys=edges('top','bottom');
    const tracks=stops=>stops.slice(1).map((stop,i)=>`minmax(0,${stop-stops[i]}fr)`).join(' ');
    return {positions,xs,ys,columns:tracks(xs),rows:tracks(ys)};
  }
  return {readTabs,save,geometry,trimPaneTree,paneGroup,mapPaneTree};
};

// Shared window notifications. Chat-local messages use the same glyphs
// and dismissal policy without joining the global stack.
window.createWindowNotices=function({$,el,remember,paneHost,activityMark,updateProgressIcon,
  noticeDuration,getTab,getMode,closeIcon}){
  // Keep global notifications strictly in the upper-right floating layer (#notices),
  // never relocating or duplicating them into .am-chat-footer.
  function placeNoticesLayer(){
    const box=$('notices');if(!box)return;
    const layer=['bench-create-dialog','bench-dialog','window-setup-dialog','settings-dialog','stats-dialog'].map($).find(dialog=>dialog?.open)||noticeHome;
    if(box.parentNode!==layer){
      layer.prepend(box);
      protectDialogClose();
    }
  }
  // Preserve horizontal alignment and every card already above the close button.
  // Move only the colliding card and those below it past the control.
  function protectDialogClose(){
    const box=$('notices');
    const cards=box?.querySelectorAll('.am-notice,.am-toast');
    if(!cards?.length)return;
    const close=box.parentNode.querySelector(':scope > .am-dialog-header .am-close-x')?.getBoundingClientRect();
    const gap=parseFloat(getComputedStyle(box).rowGap)||0;
    let offset=0;
    const offsets=Array.from(cards,card=>{
      if(!close)return 0;
      const rect=card.getBoundingClientRect();
      const top=rect.top-(parseFloat(card.style.top)||0);
      if(!offset&&rect.left<close.right&&rect.right>close.left&&top<close.bottom&&top+rect.height>close.top)
        offset=Math.ceil(close.bottom+gap-top);
      return offset;
    });
    cards.forEach((card,i)=>{card.style.top=offsets[i]?offsets[i]+'px':'';});
  }
  const notices=[],noticeSince=Date.now(),noticeHome=$('notices').parentNode;
  // The classic layout places a wrapping navigation row below the title bar.
  const navigation=document.querySelector('#am-concept .am-tabs');
  const frame=navigation?.closest('#am-concept');
  const chromeObserver=new ResizeObserver(alignNotices);
  function alignNotices(){
    if(!frame)return;
    const toolbar=frame.querySelector('.am-task-toolbar');
    if(toolbar)chromeObserver.observe(toolbar);
    const topBar=toolbar?.getBoundingClientRect(), tabs=navigation.getBoundingClientRect();
    const bottom=topBar?.height&&topBar.top<innerHeight/3?topBar.bottom:
      tabs.height&&tabs.top<innerHeight/3?tabs.bottom:0;
    const style=$('notices').style;
    style.setProperty('--am-frame-end',Math.max(0,innerWidth-frame.getBoundingClientRect().right)+'px');
    style.setProperty('--am-navigation-bottom',bottom+'px');
  }
  if(frame){
    chromeObserver.observe(frame);
    chromeObserver.observe(navigation);
    window.addEventListener('resize',alignNotices);
  }
  new ResizeObserver(()=>{protectDialogClose();updateNoticeTooltips();}).observe($('notices'));
  window.addEventListener('resize',protectDialogClose);
  function closedNotices(){try{return JSON.parse(localStorage.getItem('messenger-notices-closed')||'{}')||{};}catch(_){return {};}}
  // T-181: no scroll of their own; at most noticeLimit are shown and a new
  // one pushes out the oldest, which then counts as closed.
  const noticeLimit=3;
  const expiries=new Map();
  let nextTick;
  function stopCountdown(item){
    expiries.delete(item);
    if(!expiries.size)clearTimeout(nextTick);
  }
  function startCountdown(item,selector,dismiss){
    stopCountdown(item);
    const now=performance.now();
    expiries.set(item,{selector,dismiss,remaining:noticeDuration,until:now+noticeDuration});
    tickCountdowns();
  }
  function appendDismiss(card,item,close){
    card.append(close);
    const expiry=expiries.get(item);
    if(!expiry)return;
    const edge=el('span',undefined,'am-notice-expiry');
    edge.setAttribute('aria-hidden','true');
    card.append(edge);
    expiry.animation=edge.animate([{clipPath:'inset(0 100% 0 0)'},{clipPath:'inset(0 0% 0 0)'}],{
      duration:noticeDuration,fill:'both',easing:matchMedia('(prefers-reduced-motion: reduce)').matches?'steps(8)':'linear',
    });
    const remaining=expiry.until===null?expiry.remaining:expiry.until-performance.now();
    if(expiry.until===null)expiry.animation.pause();
    expiry.animation.currentTime=noticeDuration-Math.max(0,remaining);
  }
  function tickCountdowns(){
    clearTimeout(nextTick);
    const now=performance.now();
    let delay=Infinity;
    const due=[];
    for(const [item,expiry] of expiries){
      const card=$('notices').querySelector(expiry.selector);
      const paused=card?.matches(':hover,:focus-within');
      if(expiry.until!==null)expiry.remaining=Math.max(0,expiry.until-now);
      if(paused&&expiry.until!==null){
        expiry.until=null;
        if(expiry.animation){
          expiry.animation.pause();
          expiry.animation.currentTime=noticeDuration-expiry.remaining;
        }
      }else if(!paused&&expiry.until===null){
        expiry.until=now+expiry.remaining;
        expiry.animation?.play();
      }
      if(!paused&&expiry.remaining<=0){
        expiries.delete(item);
        due.push(expiry.dismiss);
        continue;
      }
      if(!paused)delay=Math.min(delay,expiry.remaining);
    }
    if(Number.isFinite(delay))nextTick=setTimeout(tickCountdowns,Math.max(1,Math.ceil(delay)));
    due.forEach(dismiss=>dismiss());
  }
  for(const name of ['pointerover','pointerout','focusin','focusout']){
    $('notices').addEventListener(name,()=>{if(expiries.size)queueMicrotask(tickCountdowns);});
  }
  function closeNotice(key){
    const i=notices.findIndex(n=>n.key===key);
    if(i>=0){stopCountdown(notices[i]);notices.splice(i,1);}
    const closed=closedNotices(),cut=Date.now()-2*24*3600*1000;closed[key]=Date.now();
    for(const k of Object.keys(closed))if(closed[k]<cut)delete closed[k];
    remember('messenger-notices-closed',JSON.stringify(closed));
    const cards=$('notice-cards');
    cards.querySelector('[data-key="'+CSS.escape(key)+'"]')?.remove();
    cards.hidden=!cards.childElementCount;
    protectDialogClose();
  }
  function scheduleNoticeClose(notice){
    stopCountdown(notice);
    if(getMode()!=='automatic'||notice.kind==='working'||notice.kind==='updating'||(notice.action&&!notice.action.temporary))return;
    startCountdown(notice,'[data-key="'+CSS.escape(notice.key)+'"]',()=>closeNotice(notice.key));
  }
  function addNotice(key,kind,title,text,action=null,group=''){
    const previous=group&&notices.find(n=>n.group===group);
    if(previous&&(!action?.openBody||previous.key===key)&&previous.kind===kind&&previous.title===title&&previous.text===text){
      return;
    }
    if(notices.some(n=>n.key===key)||closedNotices()[key])return;
    if(previous){
      stopCountdown(previous);
      notices.splice(notices.indexOf(previous),1);
    }
    const notice={key,kind,title,text:text||'',action,group};
    notices.push(notice);scheduleNoticeClose(notice);
    while(notices.length>noticeLimit)closeNotice(notices[0].key);
    renderNotices();
  }
  // A live job stays visible across dialog transitions without displacing
  // a saved notice or resetting focus on each progress update.
  let liveNotice=null;
  function progressNotice(next){
    if(!next&&!liveNotice&&!notices.some(n=>n.key.startsWith('benchmark-end-'))){placeNoticesLayer();return;}
    if(next&&next.key===liveNotice?.key){
      liveNotice.text=next.text;
      liveNotice.count=next.count;
      const count=$('notice-cards').querySelector('.am-notice-count');
      if(count&&count.textContent!==next.count)count.textContent=next.count;
      const text=$('notice-cards').querySelector('[data-key="'+CSS.escape(next.key)+'"] .am-notice-text');
      if(text&&text.textContent!==next.text){text.textContent=next.text;updateNoticeTooltips();}
      return;
    }
    liveNotice=next;
    renderNotices();
  }
  function updateNotice(kind,title,text='',action=null){
    const key='manual-update-check';
    const index=notices.findIndex(n=>n.key===key);
    if(index>=0){stopCountdown(notices[index]);notices.splice(index,1);}
    if(title){
      const notice={key,kind,title,text,action:action&&{label:tr('Обновить'),run:action}};
      notices.push(notice);
      if(kind!=='updating'&&!action)scheduleNoticeClose(notice);
      if(notices.length>noticeLimit)closeNotice(notices[0].key);
    }
    renderNotices();
  }
  const noticeIcons={warning:'<path d="M12 9v4m0 3h.01M10.4 4a1.85 1.85 0 0 1 3.2 0l8 14A1.85 1.85 0 0 1 20 21H4a1.85 1.85 0 0 1-1.6-3z"/>',good:'<path d="M8 12.5l2.7 2.7L16 9.8"/>',info:'<path d="M12 11v5M12 8h.01"/>',bad:'<path d="M12 7.5v5.5M12 16.5h.01"/>'};
  function noticeIcon(kind){
    if(kind==='working')return activityMark();
    const icon=kind==='updating'?updateProgressIcon():document.createElementNS('http://www.w3.org/2000/svg','svg');
    icon.setAttribute('viewBox','0 0 24 24');
    icon.setAttribute('aria-hidden','true');
    icon.classList.add('am-notice-icon');
    if(kind==='warning')icon.innerHTML=noticeIcons.warning;
    else if(kind!=='updating')icon.innerHTML='<circle cx="12" cy="12" r="9"/>'+noticeIcons[kind];
    return icon;
  }
  function updateNoticeTooltips(){
    for(const text of $('notices').querySelectorAll('.am-notice-text')){
      if(text.clientHeight&&text.scrollHeight>text.clientHeight)text.title=text.textContent;
      else text.removeAttribute('title');
    }
  }
  function renderNotices(){
    const box=$('notices');if(!box)return;
    // Keep notice controls interactive above the modal backdrop. CSS anchors
    // them to the application viewport in either layer.
    placeNoticesLayer();
    alignNotices();
    const visible=notices.filter(n=>n.key.startsWith('benchmark-end-')?
      getMode()!=='off'&&!$('bench-dialog')?.open:
      getMode()!=='off'||n.key==='manual-update-check'||n.key.startsWith('window-setup-test-'));
    if(liveNotice&&getMode()!=='off'&&!closedNotices()[liveNotice.key]){
      if(visible.length>=noticeLimit)visible.shift();
      visible.push(liveNotice);
    }
    const cards=$('notice-cards');
    cards.replaceChildren();cards.hidden=!visible.length;
    for(const n of visible){
      const card=el('div',undefined,'am-notice am-notice-'+n.kind);card.dataset.key=n.key;
      card.setAttribute('role',n.kind==='bad'?'alert':'status');
      const icon=noticeIcon(n.kind);
      const body=el('div',undefined,'am-notice-body');
      const title=el('span',n.title,'am-notice-title');
      if(n.count)title.append(el('span',n.count,'am-small am-muted am-notice-count'));
      body.append(title);
      if(n.action?.meta){
        body.classList.add('am-task-notice');
        title.title=n.title;
        body.append(n.action.meta);
      }
      if(n.text)body.append(el('span',n.text,'am-small am-muted am-notice-text'));
      const close=el('button',undefined,'am-icon-btn am-close-x');close.type='button';
      close.setAttribute('aria-label',tr('Закрыть'));
      close.append(closeIcon());
      // A pointer dismissal should not move focus to a viewport overlay outside the dialog.
      close.addEventListener('mousedown',event=>{if(event.button===0)event.preventDefault();});
      close.addEventListener('click',()=>{
        if(document.activeElement===close){
          const adjacent=card.nextElementSibling||card.previousElementSibling;
          const check=getTab()==='server'?$('network-update-check'):close.closest('dialog[open]')?null:$('settings-open');
          const target=n.key==='manual-update-check'&&check?.offsetWidth&&!check.disabled?check:
            adjacent?.querySelector('.am-close-x')||card.closest('dialog[open]');
          target?.focus({preventScroll:true});
        }
        closeNotice(n.key);
        if(liveNotice===n)renderNotices();
      });
      if(n.action?.openBody){
        card.classList.add('am-notice-openable');
        body.tabIndex=0;
        body.setAttribute('role','button');
        const open=()=>{closeNotice(n.key);n.action.run();};
        card.addEventListener('click',event=>{
          if(!event.target.closest('button'))open();
        });
        body.addEventListener('keydown',e=>{if(e.key==='Enter'||e.key===' '){e.preventDefault();open();}});
      }
      card.append(icon,body);
      if(n.action?.label){
        const button=el('button',n.action.label,'am-notice-action');
        button.type='button';button.onclick=event=>{if(n.action.temporary)closeNotice(n.key);return n.action.run(event);};card.append(button);
      }
      appendDismiss(card,n,close);
      cards.append(card);
    }
    protectDialogClose();
    updateNoticeTooltips();
    if(expiries.size)tickCountdowns();
  }
  let windowNoticeKey='',windowNoticeState='',windowNoticeSequence=0;
  function setWindowNotice(title='',kind='info',detail='',action=null){
    if(paneHost)return;
    const state=JSON.stringify([title,kind,detail]);
    if(state===windowNoticeState)return;
    const old=notices.findIndex(n=>n.key===windowNoticeKey);
    if(old>=0){stopCountdown(notices[old]);notices.splice(old,1);}
    windowNoticeState=state;
    if(title){
      windowNoticeKey='window-'+noticeSince+'-'+(++windowNoticeSequence);
      addNotice(windowNoticeKey,kind,title,detail,action);
    }else if(old>=0)renderNotices();
  }
  function rescheduleNotices(){
    notices.forEach(scheduleNoticeClose);
    renderNotices();
  }
  return {addNotice,closeNotice,progressNotice,updateNotice,placeNoticesLayer,protectDialogClose,noticeIcon,renderNotices,
    updateNoticeTooltips,setWindowNotice,rescheduleNotices,startCountdown,stopCountdown,appendDismiss,tickCountdowns};
};

// One view per pane. Local and shared conversations use the same menu and
// the same distinction between completed usage and a window measurement.
window.createTaskTelemetry=function({$,el,positionPopover,taskModelLabel,tokensText,tokensFull}){
  let composerTelemetryTab='overview';
  function setComposerTelemetryTab(name){
    const tabs=$('answer-telemetry-tabs');
    const buttons=[...tabs.querySelectorAll('[data-telemetry-tab]')];
    const target=buttons.find(b=>b.dataset.telemetryTab===name&&!b.hidden)?name:'overview';
    composerTelemetryTab=target;
    for(const btn of buttons){
      const active=btn.dataset.telemetryTab===target;
      btn.setAttribute('aria-selected',String(active));
      btn.tabIndex=active?0:-1;
      const panel=$('answer-telemetry-'+btn.dataset.telemetryTab);
      panel.hidden=btn.hidden;
      panel.toggleAttribute('inert',!active);
    }
  }
  let activeTokenTrigger=null,sharedTokenTask=null;
  function setupComposerTokens(){
    const trigger=$('answer-tokens'),sharedTrigger=$('shared-tokens'),menu=$('answer-token-menu'),tabs=$('answer-telemetry-tabs');
    const toggleFor=(btn)=>{
      if(menu.matches(':popover-open')&&activeTokenTrigger===btn){menu.hidePopover();return;}
      activeTokenTrigger=btn;
      if(btn===sharedTrigger&&sharedTokenTask){
        renderComposerTokens(sharedTokenTask,taskModelLabel(sharedTokenTask),true,true);
      }
      menu.showPopover({source:btn});
      positionPopover(menu,btn,null,true);
      menu.focus({preventScroll:true});
    };
    trigger.addEventListener('click',()=>toggleFor(trigger));
    sharedTrigger?.addEventListener('click',()=>toggleFor(sharedTrigger));
    tabs.addEventListener('click',event=>{
      const btn=event.target.closest('button[data-telemetry-tab]');
      if(!btn||btn.hidden)return;
      setComposerTelemetryTab(btn.dataset.telemetryTab);
    });
    menu.addEventListener('toggle',()=>{
      const open=menu.matches(':popover-open');
      trigger.setAttribute('aria-expanded',String(open&&activeTokenTrigger===trigger));
      sharedTrigger?.setAttribute('aria-expanded',String(open&&activeTokenTrigger===sharedTrigger));
    });
    menu.addEventListener('keydown',event=>{
      if(event.key!=='Escape')return;
      event.preventDefault();event.stopPropagation();menu.hidePopover();(activeTokenTrigger||trigger).focus();
    });
    window.addEventListener('resize',()=>menu.hidePopover());
  }
  function formatTTFT(ms){
    if(!(ms>0))return '—';
    return ms>=1000?(ms/1000).toFixed(2)+tr(' с'):Math.round(ms)+tr(' мс');
  }
  function formatTokRate(v){
    if(!(v>0))return '—';
    return (v>=100?Math.round(v):v.toFixed(1))+' tok/s';
  }
  function usageParts(input,cached,output){
    return [
      {label:tr('Новый ввод'),value:input-cached,color:'var(--am-data-amber)'},
      {label:tr('Чтение кэша'),value:cached,color:'var(--am-data-blue)'},
      {label:tr('Вывод'),value:output,color:'var(--am-data-teal)'}
    ];
  }
  function renderTelemetryBar(container,parts){
    const total=parts.reduce((sum,p)=>sum+(p.value>0?p.value:0),0);
    if(!(total>0)){container.replaceChildren();container.hidden=true;return;}
    container.hidden=false;
    container.replaceChildren(...parts.filter(p=>p.value>0).map(p=>{
      const seg=el('span',undefined,'am-telemetry-seg');
      seg.style.flexGrow=String(p.value);
      seg.style.background=p.color;
      seg.title=p.label+': '+tokensText(p.value);
      return seg;
    }));
  }
  function renderTokenRows(box,items){
    box.hidden=!items.length;
    box.replaceChildren(...items.map(({label,value,color})=>{
      const row=el('div',undefined,'am-telemetry-row');
      const left=el('span',undefined,'am-telemetry-row-label');
      const dot=el('span',undefined,'am-telemetry-dot');
      dot.style.background=color;
      left.append(dot,el('span',label));
      row.append(left,el('strong',tokensText(value)));
      return row;
    }));
  }
  function tokenKpi(id,value,unit=''){
    const node=$(id);
    node.parentElement.hidden=!value;
    node.textContent=value||'';
    if(value&&unit)node.append(' ',el('span',unit,'am-small am-muted'));
  }
  function stepActionLabel(value){
    if(!value)return '—';
    const [,name,suffix]=/^(.*?)( \(\+\d+\))?$/s.exec(value);
    let label;
    switch(name){
      case 'read': case 'read_file': label=tr('Чтение файла');break;
      case 'edit': case 'edit_file': label=tr('Изменение файла');break;
      case 'write': case 'write_file': label=tr('Запись файла');break;
      case 'list': case 'list_files': label=tr('Просмотр папки');break;
      case 'bash': case 'run_command': label=tr('Выполнение команды');break;
      case 'grep': label=tr('Поиск по содержимому');break;
      case 'glob': label=tr('Поиск файлов');break;
      case 'tool': label=tr('Вызов инструмента');break;
      case 'script': label=tr('Выполнение кода');break;
      case 'lookup': label=tr('Найти инструмент');break;
      case 'skill': label=tr('Загрузить навык');break;
      default: label=tr(name);
    }
    return label+(suffix||'');
  }
  function renderTokenSteps(steps,cloud,split){
    const cache=steps.some(s=>s.prompt_tokens>0);
    const columns=split?['№',tr('Действие'),tr('Агент'),tr('Всего')]:cloud?[tr('Ход'),tr('ток/с')]:['№',tr('Действие'),tr('ток/с'),tr('1-й токен')];
    if(cache)columns.push(tr('Кэш'));
    $('answer-steps-head').replaceChildren(...columns.map(label=>el('th',label)));
    $('answer-steps-body').replaceChildren(...steps.map(step=>{
      const row=el('tr');
      const rate=step.tokens_per_sec>0?step.tokens_per_sec.toLocaleString(amLocale,{maximumFractionDigits:1}):'—';
      if(split){
        const action=el('td',stepActionLabel(step.action));
        action.title=action.textContent;
        row.append(el('td',String(step.step)),action,el('td',formatTTFT(step.agent_ms)),el('td',formatTTFT(step.round_trip_ms)));
      }else if(cloud)row.append(el('td',tr('Ход {count}').replace('{count}',step.step)),el('td',rate));
      else{
        const action=el('td',stepActionLabel(step.action));
        action.title=action.textContent;
        row.append(el('td',String(step.step)),action,el('td',rate),el('td',formatTTFT(step.ttft_ms)));
      }
      if(cache)row.append(el('td',step.prompt_tokens>0?Math.round(step.cache_hit_percent||0)+'%':'—'));
      return row;
    }));
    $('answer-telemetry-steps').classList.toggle('is-cloud',cloud&&!split);
  }
  function renderComposerTokens(task,model,available,menuOnly=false){
    const trigger=$('answer-tokens'),menu=$('answer-token-menu'),speedEl=$('answer-token-speed');
    const current=task.state==='running'?task.quiet?.live_tokens:null;
    const tel=task.telemetry??null;
    const {used_tokens:used,capacity_tokens:capacity}=task.context_window??{};
    const hasContext=Number.isSafeInteger(used)&&used>=0&&Number.isSafeInteger(capacity)&&capacity>0;
    const liveSpeed=tel?(tel.tokens_per_sec||tel.avg_tokens_per_sec||0):0;
    const hasSpeed=liveSpeed>0;
    const hasSteps=Array.isArray(tel?.steps)&&tel.steps.length>0;
    const cloud=Boolean(task.agent&&task.agent!=='local');
    // A reported zero belongs to this sample. Never splice in a counter from another snapshot.
    const measuredUsage=tel?.prompt_tokens>0||tel?.output_tokens>0;
    const usageIn=(measuredUsage?tel.prompt_tokens:task.usage?.input_tokens)||0;
    const usageOut=(measuredUsage?tel.output_tokens:task.usage?.output_tokens)||0;
    const usageCache=Math.min(usageIn,(measuredUsage?tel.cached_tokens:task.usage?.cached_tokens??task.usage?.cache_read_tokens)||0);
    const hasUsage=(usageIn+usageOut)>0;
    const hasRich=Boolean(tel||hasUsage);
    const hidden=!available||(!model&&!hasContext&&current==null&&!task.usage&&!tel);
    if(!menuOnly){
      if(trigger.dataset.task!==task.id||hidden){
        menu.hidePopover();
        composerTelemetryTab='overview';
      }
      trigger.dataset.task=task.id;
      trigger.hidden=hidden;
      trigger.toggleAttribute('data-context-known',hasContext);
      trigger.classList.toggle('has-speed',hasSpeed);
      speedEl.hidden=!hasSpeed;
      speedEl.textContent=hasSpeed?formatTokRate(liveSpeed):'';
    }

    const tabs=$('answer-telemetry-tabs');
    tabs.hidden=!hasUsage&&!hasSteps;
    const usageTabBtn=tabs.querySelector('[data-telemetry-tab="usage"]');
    const stepsTabBtn=tabs.querySelector('[data-telemetry-tab="steps"]');
    if(usageTabBtn)usageTabBtn.hidden=!hasUsage;
    if(stepsTabBtn)stepsTabBtn.hidden=!hasSteps;
    setComposerTelemetryTab(hasRich?composerTelemetryTab:'overview');

    const progress=$('answer-context-progress');
    progress.toggleAttribute('hidden',!hasContext);
    const fraction=hasContext?Math.min(used/capacity,1):0;
    const free=hasContext?Math.max(capacity-used,0):0;
    progress.setAttribute('stroke-dasharray',fraction*100+' 100');
    $('answer-context-summary').textContent=hasContext?tr('Контекстное окно'):
      task.agent==='cursor'?tr('Grok Build не передал замер контекстного окна.'):
      task.agent==='antigravity'?tr('Antigravity не передал замер контекстного окна.'):tr('Контекстное окно')+' '+tr('нет данных');
    $('answer-context-percent').textContent=hasContext?fraction.toLocaleString(amLocale,{style:'percent'}):'';
    $('answer-context-usage').hidden=!hasContext;
    $('answer-context-free').hidden=!hasContext;
    $('answer-context-count').textContent=hasContext?tr('{used} из {capacity}').replace('{used}',tokensText(used)).replace('{capacity}',tokensText(capacity)):'';
    $('answer-free-count').textContent=hasContext?tokensText(free):'';
    const limit=tel?.step_limit??0,steps=tel?.run_steps;
    const hasBudget=!cloud&&Number.isSafeInteger(steps)&&steps>0&&Number.isSafeInteger(limit)&&(limit===0||steps<=limit);
    $('answer-step-budget').hidden=!hasBudget;
    $('answer-step-count').textContent=!hasBudget?'':limit===0?
      tr('{n} без лимита').replace('{n}',steps.toLocaleString(amLocale)):
      tr('{used} из {capacity}').replace('{used}',steps.toLocaleString(amLocale)).replace('{capacity}',limit.toLocaleString(amLocale));
    const spent=$('answer-task-total');
    const live=!hasContext&&current!=null;
    spent.hidden=!live&&(hasUsage||!(task.tokens>0));
    spent.textContent=live?tr('{tokens} за текущий ход').replace('{tokens}',tokensFull(current)):
      spent.hidden?'':tr('{tokens} по задаче').replace('{tokens}',tokensFull(task.tokens));

    const cachePct=usageIn>0?(usageCache/usageIn).toLocaleString(amLocale,{style:'percent',maximumFractionDigits:1}):'';
    const unavailable=task.agent==='local'&&hasRich?tr('нет данных'):'';
    const kpis=$('answer-telemetry-kpis');
    $('answer-speed-label').textContent=task.openai_api?tr('Скорость за запрос'):cloud?tr('Скорость за ход'):tr('Генерация');
    $('answer-latency-label').textContent=cloud?tr('Завершено ходов'):tr('Первый токен');
    const rate=value=>value>0?value.toLocaleString(amLocale,{minimumFractionDigits:value<100?1:0,maximumFractionDigits:1}):'';
    tokenKpi('answer-kpi-speed',rate(tel?.tokens_per_sec)||unavailable,tel?.tokens_per_sec>0?tr('ток/с'):'');
    tokenKpi('answer-kpi-avg',rate(tel?.avg_tokens_per_sec),tr('ток/с'));
    tokenKpi('answer-kpi-ttft',cloud?(hasSteps?String(tel.steps.at(-1).step):''):tel?.ttft_ms>0?formatTTFT(tel.ttft_ms):unavailable);
    tokenKpi('answer-kpi-cache',tel?cachePct:'');
    kpis.hidden=!kpis.querySelector(':scope > :not([hidden])');

    const bd=tel?.breakdown;
    const items=bd?[
      {label:tr('Инструменты'),value:bd.tools,color:'#2ea07b'},
      {label:tr('Ответы модели'),value:bd.assistant,color:'#4c8bf5'},
      {label:tr('Навыки'),value:bd.skills,color:'#34a853'},
      {label:tr('Промпт'),value:bd.system,color:'#8e8ea0'},
      {label:tr('Задача'),value:bd.user,color:'#9b6df0'}
    ].filter(i=>i.value>0):[];
    // Breakdown estimates describe occupied space, not the entire window.
    const sum=items.reduce((n,item)=>n+item.value,0);
    const parts=sum?items.map(item=>({...item,value:hasContext?item.value*used/sum:item.value})):
      hasContext?[{label:tr('Занято'),value:used,color:'var(--am-check)'}]:[];
    if(free)parts.push({label:tr('Свободно'),value:free,color:'transparent'});
    renderTelemetryBar($('answer-context-bar'),parts);
    renderTokenRows($('answer-context-breakdown'),items);

    if(hasUsage){
      tokenKpi('answer-usage-total',tokensText(usageIn+usageOut));
      tokenKpi('answer-usage-cache-pct',cachePct);
      const uParts=usageParts(usageIn,usageCache,usageOut);
      renderTelemetryBar($('answer-usage-bar'),uParts);
      renderTokenRows($('answer-usage-rows'),uParts);
    }
    const timing=$('answer-harness-timing');
    timing.textContent=hasSteps&&!cloud?task.harnessTiming||'':'';
    timing.hidden=!timing.textContent;
    renderTokenSteps(hasSteps?tel.steps:[],cloud,!!task.agent_computer);
    if(menu.matches(':popover-open'))positionPopover(menu,activeTokenTrigger||trigger,null,true);
  }
  function renderSharedTokens(t,textLabel){
    const tokBtn=$('shared-tokens'),tokCount=$('shared-token-count');
    const hasSharedStats=Boolean(t.tokens>0||t.usage||t.telemetry||t.context_window||textLabel);
    if(hasSharedStats){
      sharedTokenTask=t;
      const speed=t.telemetry?.tokens_per_sec||t.telemetry?.avg_tokens_per_sec||0;
      if(speed>0){
        tokCount.textContent=formatTokRate(speed);
        tokCount.hidden=false;
        tokBtn.classList.add('has-speed');
        tokBtn.title=tr('Контекстное окно и статистика');
      }else if(t.tokens>0){
        tokCount.textContent=tokensText(t.tokens)+tr(' т.');
        tokCount.hidden=false;
        tokBtn.classList.add('has-speed');
        tokBtn.title=tokensText(t.tokens)+tr(' токенов');
      }else{
        tokCount.textContent='';
        tokCount.hidden=true;
        tokBtn.classList.remove('has-speed');
        tokBtn.title=tr('Контекстное окно и статистика');
      }
      tokBtn.hidden=false;
      if(activeTokenTrigger===tokBtn&&$('answer-token-menu').matches(':popover-open')){
        renderComposerTokens(sharedTokenTask,taskModelLabel(sharedTokenTask),true,true);
      }
    }else{
      sharedTokenTask=null;
      tokBtn.hidden=true;
    }
  }
  function clearSharedTokens(){sharedTokenTask=null;}
  function sharedTokensActive(){return activeTokenTrigger===$('shared-tokens');}
  return {setupComposerTokens,renderComposerTokens,renderSharedTokens,clearSharedTokens,
    sharedTokensActive,usageParts,renderTelemetryBar};
};
