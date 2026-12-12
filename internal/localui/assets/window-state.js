'use strict';

// The main window owns the profile. Embedded task panes can read it without
// saving transient choices over the owner's settings.
window.createWindowPreferences=function({paneLocation,postAPI,showError}){
  const nativePreferences=new Set(['kotel-task-panes','kotel-active-pane','kotel-pane-layout','messenger-notice-dismissal','kotel-conversation-audio']);
  const profileKeys=new Set([...nativePreferences,'messenger-theme','messenger-chat-font','messenger-lang',
    'kotel-sidebar-group','messenger-stats-sort','messenger-stats-agent','messenger-stats-period',
    'messenger-width-nav','messenger-width-nav-split','messenger-width-queue','voice-mode','voice-language',
    'voice-silence','messenger-project','messenger-second-project','messenger-welcome-done']);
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
    if(large||key==='kotel-conversation-audio'){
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

// Shared corner notifications. Chat-local messages use the same glyphs
// and dismissal policy without joining the global stack.
window.createWindowNotices=function({$,el,remember,paneHost,activityMark,updateProgressIcon,
  noticeDuration,getTab,getMode,closeIcon}){
  // Keep global notifications strictly in the top-right floating layer (#notices),
  // never relocating or duplicating them into .am-chat-footer.
  function placeNoticesLayer(){
    const box=$('notices');if(!box)return;
    const layer=['bench-create-dialog','bench-dialog','window-setup-dialog','settings-dialog','stats-dialog'].map($).find(dialog=>dialog?.open)||noticeHome;
    if(box.parentNode!==layer){
      layer.prepend(box);
      protectDialogClose();
    }
  }
  // Keep the corner anchor unless a card would cover the dialog close control.
  function protectDialogClose(){
    const box=$('notices');
    if(!box)return;
    const close=box.parentNode?.querySelector(':scope > .am-dialog-header .am-close-x');
    const card=box.querySelector('.am-notice-working');
    const rect=card?.getBoundingClientRect(),control=close?.getBoundingClientRect();
    if(control&&rect&&rect.top<control.bottom&&rect.bottom>control.top&&rect.width){
      box.style.setProperty('--notice-clearance',(innerWidth-control.left)+'px');
    }else box.style.removeProperty('--notice-clearance');
  }
  const notices=[],noticeSince=Date.now(),noticeHome=$('notices').parentNode;
  new ResizeObserver(()=>{protectDialogClose();updateNoticeTooltips();}).observe($('notices'));
  window.addEventListener('resize',protectDialogClose);
  function closedNotices(){try{return JSON.parse(localStorage.getItem('messenger-notices-closed')||'{}')||{};}catch(_){return {};}}
  // T-181: no scroll of their own; at most noticeLimit are shown and a new
  // one pushes out the oldest, which then counts as closed.
  const noticeLimit=3;
  function closeNotice(key){
    const i=notices.findIndex(n=>n.key===key);
    if(i>=0){clearTimeout(notices[i].timer);notices.splice(i,1);}
    const closed=closedNotices(),cut=Date.now()-2*24*3600*1000;closed[key]=Date.now();
    for(const k of Object.keys(closed))if(closed[k]<cut)delete closed[k];
    remember('messenger-notices-closed',JSON.stringify(closed));
    const cards=$('notice-cards');
    cards.querySelector('[data-key="'+CSS.escape(key)+'"]')?.remove();
    cards.hidden=!cards.childElementCount;
    protectDialogClose();
  }
  function scheduleNoticeClose(notice){
    clearTimeout(notice.timer);
    if(getMode()!=='automatic'||notice.kind==='working'||notice.kind==='updating'||(notice.action&&!notice.action.temporary))return;
    notice.timer=setTimeout(()=>{
      const card=$('notices').querySelector('[data-key="'+CSS.escape(notice.key)+'"]');
      if(card?.matches(':hover,:focus-within'))scheduleNoticeClose(notice);
      else closeNotice(notice.key);
    },noticeDuration);
  }
  function addNotice(key,kind,title,text,action=null){
    if(notices.some(n=>n.key===key)||closedNotices()[key])return;
    const notice={key,kind,title,text:text||'',action};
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
    if(index>=0){clearTimeout(notices[index].timer);notices.splice(index,1);}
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
      card.append(icon,body);
      if(n.action){
        const button=el('button',n.action.label,'am-notice-action');
        button.type='button';button.onclick=event=>{if(n.action.temporary)closeNotice(n.key);return n.action.run(event);};card.append(button);
      }
      card.append(close);
      cards.append(card);
    }
    protectDialogClose();
    updateNoticeTooltips();
  }
  let windowNoticeKey='',windowNoticeState='',windowNoticeSequence=0;
  function setWindowNotice(title='',kind='info',detail='',action=null){
    if(paneHost)return;
    const state=JSON.stringify([title,kind,detail]);
    if(state===windowNoticeState)return;
    const old=notices.findIndex(n=>n.key===windowNoticeKey);
    if(old>=0){clearTimeout(notices[old].timer);notices.splice(old,1);}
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
  return {addNotice,progressNotice,updateNotice,placeNoticesLayer,noticeIcon,renderNotices,
    updateNoticeTooltips,setWindowNotice,rescheduleNotices};
};
