// Embedded desktop assets with an isolated HTTP fixture and fictional messages.
const assert=require('node:assert/strict');
const fs=require('node:fs/promises');
const path=require('node:path');
const playwright=require(process.env.PLAYWRIGHT_MODULE||'playwright');
const assets=path.resolve(__dirname,'../internal/localui/assets');
const engine=process.env.BROWSER_ENGINE||'chromium';
(async()=>{
  const browser=await playwright[engine].launch({headless:true});
  try {
    const errors=[],sent=[],pages=[];
    let cursor=500,releasePage;
    let entry,opened,selected,delayHistory;
    const actions=[];
    let accepted,projects=[],extra=[],readers=0,read=0,latest={seq:1,name:'Анна',author:'b',text:'Проверьте сборку перед встречей, пожалуйста.',room:'studio',at:1700000000};
    const fixture=async route=>{
      const req=route.request(),p=new URL(req.url()).pathname;
      if(req.url().startsWith('blob:'))return route.continue();
      const send=json=>route.fulfill({json});
      if(p==='/api/team-chat'){
        const data=req.postDataJSON();
        if(data.action==='history'&&data.room===delayHistory?.room){
          const pause=delayHistory;delayHistory=null;
          pause.start();await pause.wait;
        }
        if(entry){
          actions.push(data.action);
          const remote=entry==='paired'||entry==='archive',local=entry==='empty'||entry==='solo'||remote,team=local?'':'Студия',scope=entry,networkName='Алексей';
          if(data.action==='open')opened=true;
          if(!opened)return send({ok:true,result:{state:local?'standalone':'join',team,scope,networkName}});
          if(entry==='linked'){
            if(data.action==='request_link')selected=true;
            if(data.action==='cancel_link')selected=false;
            return send({ok:true,result:{scope,networkName,team,device:selected?'1234567890':undefined,state:selected?'pending':data.action==='open'?'link':'join'}});
          }
          if(data.action==='open_project')selected=true;
          if(data.action==='send'){sent.push(data);return send({ok:true,result:{queued:true}});}
          const rooms=[{id:'all',people:['a'],unread:0,audience:'general'}];
          if(selected||remote)rooms.push({id:'work',name:'Котёл',people:['a'],unread:0,projectKey:remote?undefined:'key',
            board:{id:'c:work',name:'Котёл',people:['a','c:a'],bound:entry!=='archive',unread:0,audience:'personal'}});
          return send({ok:true,result:{state:'active',self:'a',scope,team,networkName,local,device:'a1',rooms,
            people:[{id:'a',name:networkName}],room:data.action==='open_project'?'work':data.room,
            projects:entry==='solo'&&!selected?[{name:'Котёл',key:'key'},{name:'Радио',key:'key2'}]:[],
            posts:data.room==='c:work'?[{author:'c:a',text:'Сборка готова.',seq:1,at:1700000000}]:[]}});
        }
        if(data.action==='accept'){
          accepted=data;
          Object.assign(extra.at(-1),{invited:false,people:['a','b'],mapped:true,audience:'joined'});
          projects=[];
        }
        if(accepted&&(data.room==='invite'||data.action==='state')){
          if(data.action==='read')cursor=Math.max(cursor,data.read);
          let batch=[],start=0,firstUnread=0;
          if(data.action==='history'){
            pages.push(data);
            firstUnread=data.fromUnread&&cursor<10000?cursor+1:0;
            start=data.before?Math.max(1,data.before-40):data.after?data.after+1:
              data.seq||firstUnread?Math.max(1,(data.seq||firstUnread)-8):9961;
            batch=Array.from({length:Math.min(40,10001-start)},(_,i)=>({
              seq:start+i,author:'b',name:'Анна',text:'Сообщение '+(start+i),at:1700000000,
              ...(start+i===501?{replyTo:10,quote:{author:'b',name:'Анна',text:'Цитата'}}:{})
            }));
            if(data.before&&pages.length===2)await new Promise(resolve=>{releasePage=resolve;});
          }
          return send({ok:true,result:{state:'active',self:'a',scope:'team1',team:'Студия',device:'device-a',
            people:[{id:'a',name:'Алексей'},{id:'b',name:'Анна'}],room:data.room,
            rooms:[{id:'all',people:['a','b'],audience:'everyone',unread:0},
              {...extra.at(-1),read:cursor,unread:10000-cursor}],
            posts:batch,firstUnread,more:start>1,newer:start+39<10000}});
        }
        if(data.action==='read')read=Math.max(data.read,read);
        if(data.action==='send'||data.action==='send_linked'){sent.push(data);return send({ok:true,result:{queued:true}});}
        const unread=latest.seq>read;
        return send({ok:true,result:{state:'active',self:'a',scope:'team1',team:'Студия',device:'device-a',people:[{id:'a',name:'Алексей'},{id:'b',name:'Анна'}],
          projects,rooms:[{id:'all',unread:0,people:['a','b'],audience:'everyone'},
            {id:'studio',name:'Работа',unread:unread?latest.seq-read:0,latest:unread?latest:null,people:['a','b'],audience:'project',
             board:{id:'c:studio',name:'Работа',offline:['c:b'],changedAt:{'c:b':1700000000},people:['a','b','c:b'],unread:0,audience:'board'}},...extra],
          room:data.room,outbox:sent.filter(q=>q.room===data.room).map(request=>({request})),posts:data.room==='c:studio'?[{author:'b',text:'Как идёт сборка?',seq:7,at:1700000000},{author:'c:b',text:'Займусь настройками',replyTo:7,quote:{author:'b',name:'Анна',text:'Как идёт сборка?'},seq:8,at:1700000000},{author:'system:coordinator_changed',name:'Анна',seq:9,at:1700000001}]:data.room==='studio'?(latest.seq===2?[{...latest,seq:1,author:'a',text:'Ок',readBy:readers},latest]:[latest]):[]}});
      }
      if(p.startsWith('/api/'))return send({
        '/api/window':{project:'',projects:[],agents:[],tasks:[],shared:[],tasks_enabled:true},
        '/api/discovery':{agents:[]},'/api/server':{host:{addresses:[],devices:[]},member:{},peers:[]},
        '/api/sleep-mode':{mode:'off'},'/api/task-metadata-notices':{ok:true,result:[]}
      }[p]||{ok:true});
      if(p==='/'){
        const html=(await fs.readFile(path.join(assets,'index.html'),'utf8')).replace('id="am-concept"','id="am-concept" class="am-task-sidebar-preview"');
        return route.fulfill({contentType:'text/html; charset=utf-8',body:html.replace('<script src="/app.js"','<link rel="stylesheet" href="/team-chat.css"><script src="/team-chat.js" defer></script><script src="/app.js"')});
      }
      if(!/^\/(fonts\/)?[a-zA-Z0-9_.-]+$/.test(p))return route.abort();
      return route.fulfill({path:path.join(assets,p)});
    };
    async function openFixture(){
      const page=await browser.newPage({viewport:{width:1260,height:770}});
      page.setDefaultTimeout(13500);
      page.on('pageerror',e=>{errors.push(e.message);console.error(e.message);});
      await page.route('**/*',fixture);
      await page.goto('http://127.0.0.1:43283/#fixture');
      await page.locator('#boot-cover').waitFor({state:'hidden'});
      return page;
    }
    const page=await openFixture();
    const badge=page.locator('.am-team-badge'),notice=page.locator('[data-key^="team-chat-"] .am-notice-body');
    await badge.waitFor();
    assert.equal(await badge.innerText(),'+1');
    assert.equal(await badge.evaluate(b=>b.parentElement.id),'team-chat-open');
    assert(await badge.evaluate(b=>{
      const r=b.getBoundingClientRect(),icon=b.parentElement.getBoundingClientRect();
      return r.left>=icon.left&&r.top>=0&&r.right<=window.innerWidth&&r.bottom>icon.top;
    }));
    assert.match(await notice.innerText(),/Проверьте сборку/);
    if(process.env.CHAT_CAPTURE)await page.screenshot({path:process.env.CHAT_CAPTURE.replace('.png','-notice.png')});
    latest={...latest,text:'<img src=x>'};
    await notice.click();
    const chat=page.locator('#team-chat'),input=chat.locator('textarea');
    await chat.locator('[data-seq="1"].highlight').waitFor();
    assert.equal(await page.locator('#team-chat-open').isVisible(),false);
    assert.equal(await chat.locator('img').count(),0);
    assert.match(await chat.locator('[data-seq="1"]').innerText(),/<img src=x>/);
    await page.waitForFunction(()=>document.querySelector('.am-team-badge').hidden);
    assert.equal(read,1);
    latest={...latest,text:'Проверьте сборку перед встречей, пожалуйста.'};
    assert.equal(await chat.locator('header h3').innerText(),'Проект «Работа»');
    assert.doesNotMatch(await chat.innerText(),/[·•]/);
    assert.equal(await chat.locator('summary').count(),0);
    const members=chat.getByRole('button',{name:'Участники (2)'});
    const roster=chat.locator('#team-chat-roster');
    const slowTab=async(room,name)=>{
      let release,start;
      const wait=new Promise(resolve=>{release=resolve;});
      const requested=new Promise(resolve=>{start=resolve;});
      delayHistory={room,wait,start};
      const tab=chat.getByRole('tab',{name,exact:true});
      await tab.click();
      await Promise.race([requested,page.waitForTimeout(2000).then(()=>{throw Error('Missing history request');})]);
      assert.equal(await tab.getAttribute('aria-selected'),'true');
      assert.equal(await input.isVisible(),true);
      assert.equal(await chat.locator('header h3').innerText(),'Проект «Работа»');
      return release;
    };
    await input.fill('Проверю и напишу сюда.');
    // A hidden drawer keeps unread notifications current without polling
    // the conversation or advancing the read receipt.
    const visibility=hidden=>page.evaluate(hidden=>{
      Object.defineProperty(document,'hidden',{value:hidden,configurable:true});
      document.dispatchEvent(new Event('visibilitychange'));
    },hidden);
    const nextChat=()=>page.waitForRequest(r=>new URL(r.url()).pathname==='/api/team-chat');
    const hiddenPoll=nextChat();
    await visibility(true);
    assert.equal((await hiddenPoll).postDataJSON().action,'state');
    const resumed=nextChat();
    await visibility(false);
    assert.equal((await resumed).postDataJSON().action,'history');
    assert.equal(await input.inputValue(),'Проверю и напишу сюда.');
    const firstBoard=await slowTab('c:studio','Координаторы');
    assert.equal(await input.inputValue(),'');
    assert.equal(await chat.locator('[data-seq="1"]').count(),0);
    firstBoard();
    await chat.locator('.am-coordinator-post').getByText('Координатор сети «Анна»').waitFor();
    assert.equal(await chat.getByText('Подключить координатора').count(),0);
    await chat.locator('.am-team-feed .am-meta-author').filter({hasText:'Администратор сети «Анна»'}).waitFor();
    const noticeChange=chat.getByRole('note').filter({hasText:'У сети «Анна» сменился координатор'});
    await noticeChange.locator('time').waitFor();
    assert.equal(await noticeChange.count(),1);
    assert.equal(await noticeChange.locator('button,.am-team-receipt').count(),0);
    assert.equal(await noticeChange.evaluate(n=>n.previousElementSibling.dataset.seq),'8');
    await chat.locator('#team-chat-members').click();
    await roster.getByText('Администратор сети «Алексей»',{exact:true}).waitFor();
    await roster.getByText('Координатор сети «Анна»',{exact:true}).waitFor();
    assert.match(await roster.getByText('Координатор сети «Анна»',{exact:true}).getAttribute('title'),/Смена координатора/);
    const checkRows=async()=>{
      const rows=await roster.locator('.am-team-person').evaluateAll(nodes=>nodes.map(row=>{
        const rect=row.getBoundingClientRect(),label=row.querySelector('.am-team-person-name').getBoundingClientRect();
        const badge=row.querySelector('.am-team-self')?.getBoundingClientRect();
        return {height:rect.height,fits:row.scrollWidth<=row.clientWidth&&row.scrollHeight<=row.clientHeight,
          sameLine:!badge||badge.left>=label.right&&Math.abs(badge.top+badge.bottom-label.top-label.bottom)<2};
      }));
      assert.ok(rows.length>=2&&rows.every(r=>r.height===rows[0].height&&r.fits&&r.sameLine),JSON.stringify(rows));
      assert.equal(await roster.locator('.am-team-self').innerText(),'Вы');
    };
    await checkRows();
    const selfName=roster.locator('.am-team-person:has(.am-team-self) .am-team-person-name');
    await selfName.evaluate(node=>{node.textContent+=' очень длинное название сети'.repeat(8);});
    await checkRows();
    await selfName.evaluate(node=>{node.textContent=node.title;});
    await roster.getByText('Не в сети',{exact:true}).waitFor();
    assert.equal(await roster.getByRole('button',{name:/ключить координатора/}).count(),0);
    await page.keyboard.press('Escape');
    assert.equal(await input.inputValue(),'');
    await input.fill('Кто берёт меню?');
    const discussionReady=await slowTab('studio','Обсуждение');
    await page.waitForTimeout(250);
    assert.equal(await chat.locator('.am-team-feed .am-archive-loading').count(),0);
    assert.equal(await chat.locator('[data-seq="1"]').isVisible(),true);
    assert.equal(await input.inputValue(),'Проверю и напишу сюда.');
    const boardReady=await slowTab('c:studio','Координаторы');
    assert.equal(await chat.locator('.am-coordinator-post').isVisible(),true);
    assert.equal(await input.inputValue(),'Кто берёт меню?');
    discussionReady();
    boardReady();
    await chat.getByRole('tab',{name:'Обсуждение',exact:true}).click();
    await chat.locator('[data-seq="1"]').waitFor();
    assert.equal(await input.inputValue(),'Проверю и напишу сюда.');
    assert.equal(await chat.locator('.am-coordinator-post').count(),0);
    await members.click();
    await roster.getByText('Проект «Работа»').waitFor();
    assert.equal(await roster.locator('.am-team-person').count(),2);
    await checkRows();
    assert.equal(await chat.locator('.am-team-change').count(),0);
    assert.doesNotMatch(await roster.innerText(),/Администратор/);
    assert.equal(await roster.locator('form,input').count(),0);
    assert.doesNotMatch(await roster.innerText(),/Создать чат проекта/);
    assert.equal(await input.isVisible(),false);
    latest={...latest,seq:2,text:'Новое сообщение во время просмотра участников'};
    await page.waitForFunction(()=>!document.querySelector('.am-team-badge').hidden);
    assert.equal(await badge.isVisible(),false);
    assert.equal(read,1);
    await page.keyboard.press('Escape');
    await page.waitForFunction(()=>document.querySelector('.am-team-badge').hidden);
    assert.equal(read,2);
    assert.equal(await input.inputValue(),'Проверю и напишу сюда.');
    const bubbles=await chat.locator('article[data-seq]').evaluateAll(nodes=>nodes.map(n=>{
      const stamp=n.querySelector('time'),rect=n.getBoundingClientRect();
      return {x:rect.left,border:parseFloat(getComputedStyle(n).borderLeftWidth),
        bottom:rect.bottom-stamp.getBoundingClientRect().bottom,
        right:rect.right-stamp.parentElement.getBoundingClientRect().right,
        insets:['Top','Right','Bottom','Left'].map(edge=>getComputedStyle(n)['padding'+edge])};
    }));
    assert.equal(bubbles.length,2);
    assert(bubbles[0].x>bubbles[1].x);
    assert(bubbles.every(b=>b.border>0&&b.bottom>=12&&b.bottom<19&&Math.abs(b.right-13)<1&&b.insets.every(v=>v==='12px')));
    const arrow=chat.getByRole('button',{name:'Отправить',exact:true});
    await arrow.locator('svg').waitFor();
    assert.equal(await arrow.locator('path').getAttribute('d'),await page.locator('#shared-note-send path').getAttribute('d'));
    assert.equal(await chat.locator('.am-team-day').count(),1);
    assert.equal(await chat.locator('article:not(.mine) .am-team-receipt').count(),0);
    await chat.locator('.mine [data-status="sent"]').waitFor();
    readers=1;
    await chat.locator('.mine [data-status="read"]').waitFor();
    assert.equal(await chat.locator('.mine .am-team-receipt').getAttribute('aria-label'),'Прочитали — 1');
    await members.click();
    await chat.getByRole('button',{name:'Назад'}).click();
    assert.equal(await input.inputValue(),'Проверю и напишу сюда.');
    await chat.getByRole('tab',{name:'Команда',exact:true}).click();
    await page.waitForFunction(()=>document.querySelector('#team-chat textarea').value==='');
    await input.waitFor();
    const line=await input.evaluate(n=>n.clientHeight);
    assert.equal(line,32);
    assert.equal(await arrow.evaluate(n=>n.offsetHeight),line);
    await input.fill('Первая строка\nВторая строка\nТретья строка');
    assert(await input.evaluate(n=>n.clientHeight)>line);
    await input.fill('Обсудим сборку');
    assert.equal(await input.evaluate(n=>n.clientHeight),line);
    await arrow.click();
    await page.waitForFunction(()=>document.querySelector('#team-chat textarea').value==='');
    await chat.locator('.mine [data-status="sending"]').waitFor();
    assert.equal(sent.length,1);assert.equal(sent[0].room,'all');assert.equal(sent[0].audience,'everyone');
    assert.equal(await chat.locator('.am-team-composer .am-small').isVisible(),false);
    const teamTab=chat.getByRole('tab',{name:'Команда'});
    await teamTab.press('ArrowRight');
    await chat.locator('.am-segmented-tabs [aria-selected=true]').filter({hasText:'Проекты'}).waitFor();
    await chat.getByRole('button',{name:/Работа/}).click();
    await page.waitForFunction(()=>document.querySelector('#team-chat textarea').value==='Проверю и напишу сюда.');
    await chat.locator('header h3',{hasText:'Проект «Работа»'}).waitFor();
    assert.doesNotMatch(await chat.locator('.am-team-composer').innerText(),/Работа|Общий чат/);
    if(process.env.CHAT_CAPTURE)await page.screenshot({path:process.env.CHAT_CAPTURE});
    await chat.getByRole('button',{name:'Настройки чата'}).click();
    const preferences=page.locator('[data-screen="teamchat"] .am-card').first();
    assert.equal(await preferences.getByRole('heading').count(),0);
    assert.deepEqual(await preferences.locator('label').allTextContents(),[
      'Показывать число непрочитанных сообщений','Показывать уведомления вверху окна',
      'Уведомления чата координаторов','Показывать текст сообщений'
    ]);
    assert.equal(await preferences.getByRole('switch').count(),4);
    assert.equal(await page.locator('#team-chat-preview').getAttribute('aria-checked'),'true');
    if(process.env.CHAT_CAPTURE)await page.screenshot({path:process.env.CHAT_CAPTURE.replace('.png','-settings.png')});
    await page.locator('#team-chat-preview').click();
    assert.equal(await page.locator('#team-chat-preview').getAttribute('aria-checked'),'false');
    await page.locator('#settings-close').click();
    await chat.getByRole('button',{name:'Закрыть',exact:true}).click();
    assert.equal(await page.locator('#team-chat-open').isVisible(),true);
    latest={...latest,seq:4,text:'Скрытый текст'};
    await page.waitForFunction(()=>document.querySelector('.am-team-badge').textContent==='+2');
    assert.doesNotMatch(await notice.innerText(),/Скрытый/);
    await page.setViewportSize({width:700,height:600});
    await page.evaluate(()=>document.documentElement.dataset.theme='dark');
    await notice.click();
    await chat.locator('[data-seq="4"]').waitFor();
    assert.ok(await chat.evaluate(n=>n.scrollWidth===n.clientWidth));
    await page.waitForFunction(()=>document.querySelector('.am-team-badge').hidden);
    await chat.getByRole('button',{name:'Настройки чата'}).click();
    await page.locator('#team-chat-alerts').click();
    await page.locator('#settings-close').click();
    await chat.getByRole('tab',{name:'Команда',exact:true}).click();
    await chat.locator('[data-room="all"][aria-selected="true"]').waitFor();
    await chat.getByRole('button',{name:'Закрыть',exact:true}).click();
    latest={...latest,seq:5};
    await badge.waitFor();
    assert.equal(await notice.count(),0);
    await page.locator('#team-chat-open').click();
    await chat.locator('[data-seq="5"].highlight').waitFor();
    await page.waitForFunction(()=>document.querySelector('.am-team-badge').hidden);
    assert.equal(read,5);
    await chat.getByRole('button',{name:'Настройки чата'}).click();
    await page.locator('#team-chat-badge').click();
    await page.locator('#settings-close').click();
    await chat.getByRole('button',{name:'Закрыть',exact:true}).click();
    latest={...latest,seq:6};
    await page.waitForFunction(()=>document.querySelector('.am-team-badge').textContent==='+1');
    assert.equal(await badge.isVisible(),false);
    assert.equal(await notice.count(),0);
    await page.locator('#team-chat-open').click();
    await chat.locator('[data-seq="6"]').waitFor();
    await chat.getByRole('button',{name:'Все проекты'}).click();
    extra=[{id:'one',name:'Котёл',people:['a','b'],unread:2},
      {id:'two',name:'Радио с очень длинным названием для проверки переноса',people:['a','b'],unread:4}];
    latest={...latest,seq:7};
    const picker=chat.locator('.am-team-picker');
    await picker.getByText('+4',{exact:true}).waitFor();
    assert.equal(read,6);
    assert.equal(await input.isVisible(),false);
    const icons=await picker.locator('.am-team-avatar').evaluateAll(nodes=>nodes.map(el=>el.getBoundingClientRect().left));
    assert(icons.every(x=>x===icons[0]));
    const rects=await picker.locator('.am-team-unread').evaluateAll(nodes=>nodes.map(el=>{
      const r=el.getBoundingClientRect(),row=el.parentElement.getBoundingClientRect();
      return {right:r.right,offset:Math.abs(r.top+r.bottom-row.top-row.bottom)/2};
    }));
    assert.equal(rects.length,3);
    assert(rects.every(r=>r.right===rects[0].right&&r.offset<1));
    assert.equal(await picker.locator('svg').count(),0);
    await picker.locator('input').fill('радио');
    assert.equal(await picker.locator('button').count(),1);
    await page.keyboard.press('Escape');
    await input.waitFor();
    await page.waitForFunction(()=>document.querySelector('.am-team-badge').textContent==='+6');
    assert.equal(read,7);
    // A picture stays in the room where it was selected. File-only messages
    // use the same keyboard shortcut, pending bubble and viewer as captions.
    const picture=await page.evaluate(()=>{
      const c=document.createElement('canvas');c.width=2400;c.height=1200;
      const ctx=c.getContext('2d');ctx.fillStyle='#267';ctx.fillRect(0,0,c.width,c.height);
      return c.toDataURL('image/png').split(',')[1];
    });
    const data={name:'fixture.png',mimeType:'image/png',buffer:Buffer.from(picture,'base64')};
    const pick=page.waitForEvent('filechooser');
    await chat.getByRole('button',{name:'Прикрепить картинки'}).click();
    await (await pick).setFiles(data);
    const previews=chat.locator('.am-attachment-preview');
    await previews.first().waitFor();
    assert.ok(await chat.locator('.am-compose-field').evaluate(n=>n.scrollWidth===n.clientWidth));
    await chat.getByRole('tab',{name:'Координаторы',exact:true}).click();
    await chat.locator('.am-coordinator-post').waitFor();
    assert.equal(await previews.count(),0);
    await chat.getByRole('tab',{name:'Обсуждение',exact:true}).click();
    await previews.first().waitFor();
    await input.fill('');
    for(const type of ['paste','drop']){
      await input.evaluate((node,{type,picture})=>{
        const dt=new DataTransfer();
        dt.items.add(new File([Uint8Array.from(atob(picture),c=>c.charCodeAt(0))],'shot.png',{type:'image/png'}));
        const e=new Event(type,{bubbles:true,cancelable:true});
        Object.defineProperty(e,type==='drop'?'dataTransfer':'clipboardData',{value:dt});
        node.dispatchEvent(e);
        if(!e.defaultPrevented)throw Error('Unhandled '+type);
      },{type,picture});
      await previews.nth(type==='paste'?1:2).waitFor();
    }
    await chat.locator('.am-attachment-remove').first().click();
    assert.equal(await previews.count(),2);
    await input.press('Enter');
    const thumbs=chat.locator('.mine .am-picture');
    await thumbs.nth(1).waitFor();
    assert.equal(sent.at(-1).images.length,2);
    assert.equal(sent.at(-1).text,'');
    assert.equal(sent.at(-1).room,'studio');
    assert.ok(sent.at(-1).images.reduce((n,p)=>n+Buffer.from(p.data,'base64').length,0)<=112*1024);
    await thumbs.first().click();
    await page.locator('#picture-dialog').waitFor();
    await page.waitForFunction(()=>document.querySelector('#picture-image').naturalWidth===2048);
    await page.keyboard.press('Escape');
    await page.locator('#picture-dialog').waitFor({state:'hidden'});
    assert.ok(await chat.evaluate(n=>n.scrollWidth===n.clientWidth));
    const replyTo=async selector=>{
      await chat.locator(selector).click({button:'right'});
      await page.getByRole('menuitem',{name:'Ответить',exact:true}).click();
      await chat.locator('.am-team-links .am-team-quote').waitFor();
    };
    await replyTo('article[data-seq="7"]');
    await input.fill('Спасибо');await input.press('Enter');
    await chat.locator('article.mine .am-team-quote').waitFor();
    assert.equal(sent.at(-1).replyTo,7);
    assert.equal(sent.at(-1).mention,undefined);
    await chat.locator('article.mine .am-team-quote').click();
    await chat.locator('article[data-seq="7"].highlight').waitFor();
    await chat.getByRole('tab',{name:'Координаторы',exact:true}).click();
    await chat.locator('.am-coordinator-post').waitFor();
    await input.fill('@Ан');
    const choices=chat.locator('#team-chat-mentions');
    await choices.getByRole('option',{name:/Координатор сети «Анна».*Не в сети/}).waitFor();
    await input.press('Enter');
    const recipient=chat.locator('.am-team-links .am-team-tag');
    assert.equal(await recipient.innerText(),'@Анна');
    assert.equal(await input.inputValue(),'');
    await input.fill('Проверьте сборку');
    await chat.getByRole('tab',{name:'Обсуждение',exact:true}).click();
    await chat.locator('article[data-seq="7"]').waitFor();
    assert.equal(await recipient.count(),0);
    await chat.getByRole('tab',{name:'Координаторы',exact:true}).click();
    await recipient.waitFor();
    await input.press('Enter');
    await chat.locator('article.mine .am-team-tag').waitFor();
    assert.equal(sent.at(-1).mention,'c:b');
    assert.equal(sent.at(-1).text,'Проверьте сборку');
    await input.fill('@');
    await input.press('Escape');
    assert.equal(await input.inputValue(),'');
    await replyTo('article[data-seq="8"]');
    assert.equal(await recipient.innerText(),'@Анна');
    await chat.getByRole('button',{name:'Отменить ответ'}).click();
    assert.equal(await recipient.count(),0);
    await chat.getByRole('button',{name:'Выберите координатора'}).click();
    await choices.getByRole('option').first().click();
    await recipient.waitFor();
    await chat.getByRole('button',{name:'Убрать адресата'}).click();
    await replyTo('article[data-seq="8"]');
    await input.fill('Спасибо за ответ');await input.press('Enter');
    await chat.locator('article.mine .am-team-quote').waitFor();
    assert.equal(sent.at(-1).replyTo,8);
    assert.equal(sent.at(-1).mention,'c:b');
    projects=[{name:'Локальная копия',key:'local'}];
    extra.push({id:'invite',name:'Игра',invited:true});
    await chat.getByRole('button',{name:'Все проекты'}).click();
    await picker.getByText('Игра',{exact:true}).click();
    await page.getByRole('menuitem',{name:'Вступить без проекта'}).waitFor();
    const joining=page.waitForResponse(resp=>resp.url().endsWith('/api/team-chat')&&resp.request().postDataJSON()?.action==='accept');
    await page.getByRole('menuitem',{name:'Локальная копия'}).click();
    await joining;
    assert.equal(accepted?.op,'local');
    assert.equal(accepted?.room,'invite');
    const feed=chat.locator('.am-team-feed');
    await feed.getByText('Новые сообщения',{exact:true}).waitFor();
    await feed.locator('[data-seq="501"]').waitFor();
    assert.equal(pages.length,1);
    assert.equal(pages[0].fromUnread,true);
    assert.equal(await feed.locator('article').count(),40);
    assert.ok(cursor<532);
    const edge=async down=>feed.evaluate((n,down)=>{
      n.scrollTop=down?n.scrollHeight:0;
      n.dispatchEvent(new WheelEvent('wheel',{deltaY:down?80:-80}));
    },down);
    await edge(false);
    await feed.locator('.am-archive-loading .am-activity-mark').waitFor();
    assert.equal(pages.length,2);
    const anchor=feed.locator('[data-seq="493"]');
    const before=(await anchor.boundingBox()).y;
    releasePage();
    await feed.locator('[data-seq="453"]').waitFor();
    assert.ok(Math.abs((await anchor.boundingBox()).y-before)<2);
    for(const seq of [572,612,652]){
      await edge(true);
      await feed.locator('[data-seq="'+seq+'"]').waitFor();
      assert.ok(await feed.locator('article').count()<=120);
    }
    assert.equal(pages.length,5);
    assert.ok(cursor<653);
    await edge(false);
    await feed.locator('[data-seq="501"] .am-team-quote').click();
    await feed.locator('[data-seq="10"].highlight').waitFor();
    assert.equal(pages.at(-1).seq,10);
    await chat.getByRole('button',{name:'К последним сообщениям'}).click();
    await feed.locator('[data-seq="10000"]').waitFor();
    assert.equal(await feed.locator('article').count(),40);
    // A reload can interrupt a pending chat poll in WebKit. Close the old
    // context before changing the fixture, keeping every page error fatal.
    await page.close();
    for(entry of ['team','empty','solo','paired','archive','linked']){
      opened=selected=false;actions.length=0;
      const page=await openFixture();
      const chat=page.locator('#team-chat'),input=chat.locator('textarea');
      const capture=async name=>{
        if(process.env.CHAT_ENTRY_CAPTURE)await chat.screenshot({path:process.env.CHAT_ENTRY_CAPTURE+'-'+name+'.png'});
        assert(await chat.evaluate(n=>n.scrollWidth===n.clientWidth));
      };
      if(engine==='webkit')await page.evaluate(()=>document.documentElement.dataset.theme='dark');
      assert(!actions.includes('open'));
      await page.locator('#team-chat-open').click();
      await page.mouse.move(10,300);
      if(entry==='linked'){
        await chat.getByText('Переписка уже есть на другом компьютере.').waitFor();
        assert(!actions.includes('request_link'));
        await chat.locator('header').getByRole('button',{name:'Настройки чата'}).click();
        const dialog=page.locator('#settings-dialog');
        await dialog.getByRole('button',{name:'Запросить доступ'}).click();
        await dialog.getByText('12345678',{exact:true}).waitFor();
        assert.equal(actions.filter(a=>a==='request_link').length,1);
        if(process.env.CHAT_ENTRY_CAPTURE)await dialog.screenshot({path:process.env.CHAT_ENTRY_CAPTURE+'-devices.png'});
        await dialog.getByRole('button',{name:'Отменить запрос'}).click();
        await dialog.getByRole('button',{name:'Запросить доступ'}).waitFor();
        await page.locator('#settings-close').click();
        await page.close();
        continue;
      }
      if(entry==='team'){
        await input.waitFor();
        assert.equal(await chat.locator('header h3').innerText(),'Команда «Студия»');
        assert.equal(await chat.getByRole('tab').count(),2);
        assert.doesNotMatch(await chat.innerText(),/Войти в чат|устройство|названием вашей сети/);
        await capture('team');
      }else{
        await chat.getByText('Сеть «Алексей»',{exact:true}).waitFor();
        assert.equal(await chat.locator('header h3').innerText(),'Сеть «Алексей»');
        assert.equal(await chat.getByRole('tab').count(),0);
        assert(await input.isHidden());
        if(entry==='empty'){
          await chat.getByText('Пока нет координаторов').waitFor();
          await capture('empty');
        }else{
          await chat.getByRole('heading',{name:'Проекты',exact:true}).waitFor();
          const row=chat.getByRole('button',{name:/Котёл/});
          await row.waitFor();
          await capture(entry);
          await row.click();
          await chat.getByText('Сборка готова.').waitFor();
          assert.equal(await chat.locator('header h3').innerText(),'Проект «Котёл»');
          assert.equal(await chat.getByRole('tab').count(),0);
          assert.equal(await chat.locator('.am-meta-author').innerText(),'Координатор');
          if(entry!=='solo')assert(!actions.includes('open_project'));
          if(entry==='archive'){
            assert(await input.isHidden());
            await capture('archive-thread');
            await page.close();
            continue;
          }
          await capture('coordinator');
          await input.fill('Спасибо!');
          await input.press('Enter');
          await page.waitForFunction(()=>document.querySelector('#team-chat textarea').value==='');
          assert.equal(sent.at(-1).room,'c:work');
          await chat.getByRole('button',{name:'Все проекты'}).click();
          await row.waitFor();
        }
      }
      assert.equal(actions.filter(a=>a==='open').length,1);
      assert(!actions.includes('request_link'));
      await page.close();
    }
    assert.deepEqual(errors,[]);
    console.log(engine,'team chat OK');
  }finally{await browser.close();}
})().catch(err=>{console.error(err);process.exitCode=1;});
