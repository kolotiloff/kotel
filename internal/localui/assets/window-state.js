'use strict';

// The main window owns the profile. Embedded task panes can read it without
// saving transient choices over the owner's settings.
window.createWindowPreferences=function({paneLocation,postAPI,showError}){
  const nativePreferences=new Set(['kotel-task-panes','kotel-active-pane','kotel-pane-layout','kotel-limits-computer','messenger-notice-dismissal','kotel-conversation-audio']);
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
  // Preserve the right edge and every card already above the close button.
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
  function addNotice(key,kind,title,text,action=null,group=''){
    const previous=group&&notices.find(n=>n.group===group);
    if(previous&&previous.kind===kind&&previous.title===title&&previous.text===text){
      scheduleNoticeClose(previous);
      return;
    }
    if(notices.some(n=>n.key===key)||closedNotices()[key])return;
    if(previous){
      clearTimeout(previous.timer);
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
  return {addNotice,progressNotice,updateNotice,placeNoticesLayer,protectDialogClose,noticeIcon,renderNotices,
    updateNoticeTooltips,setWindowNotice,rescheduleNotices};
};
