// Embedded desktop assets with an isolated HTTP fixture and fictional messages.
const assert=require('node:assert/strict');
const fs=require('node:fs/promises');
const path=require('node:path');
const playwright=require(process.env.PLAYWRIGHT_MODULE||'playwright');
const assets=path.resolve(__dirname,'../internal/localui/assets');
const engine=process.env.BROWSER_ENGINE||'chromium';
const legacyArchive=process.env.CHAT_ARCHIVE_LEGACY==='1';
(async()=>{
  const browser=await playwright[engine].launch({headless:true});
  try {
    const errors=[],sent=[],pages=[];
    let cursor=500,releasePage,workerImages=0;
    let entry,opened,selected,delayHistory,typing,typingSignal,changedHistory;
    let adminName='Алексей Колотилов';
    const actions=[];
    const archiveRequests=[];
    let oldUnread=2;
    const oldSessions=Array.from({length:23},(_,i)=>({
      id:'s:old-'+i,name:'Сессия '+(i+1),client:'Codex',online:false,seenAt:1699999900-i,
      unread:i===22?2:0,audience:'old-session-'+i
    }));
    const workerTaskTitle='Проверить сборку редактора и обновить настройки импорта ресурсов для всех платформ';
    let events;

    let accepted,projects=[],extra=[],readers=0,read=0,latest={seq:1,name:'Анна',author:'b',text:'Проверьте сборку перед встречей, пожалуйста.',room:'studio',at:1700000000};
    const fixture=async route=>{
      const req=route.request(),p=new URL(req.url()).pathname;
      if(req.url().startsWith('blob:'))return route.continue();
      const send=json=>route.fulfill({json});
      if(p==='/api/team-chat'){
        const data=req.postDataJSON();
        if(events)return events(data,send);
        if(data.action==='images'&&data.room==='w:studio'){
          workerImages++;
          return send({ok:true,result:{images:[{mimeType:'image/png',data:'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII='}]}});
        }
        if(data.op==='typing-v1')typingSignal=data;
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
          if(data.action==='worker_task')return send({ok:true,result:{project:'Mock',id:'worker-task',title:workerTaskTitle}});
          if(data.action==='worker_address'){
            assert.equal(data.name,'Mock');
            assert.equal(data.target,'worker-task');
            return send({ok:true,result:{scope,self:'a',room:'w:work',target:'w:editor'}});
          }
          if(data.action==='send'||data.action==='send_linked'){sent.push(data);return send({ok:true,result:{queued:true}});}
          if(data.action==='session_config')return send({ok:true,result:{mcpServers:{kotel_project:{command:'kotel',args:['administrator-session','--room','work']}}}});
          const archiveTarget=data.target?.match(/^session-archive-v1:(\d+):work:(.*)$/);
          if(archiveTarget)archiveRequests.push(Number(archiveTarget[1]));
          const offlineLimit=19+(Number(archiveTarget?.[1])||0);
          const archived=oldSessions.map(session=>session.unread?{...session,unread:oldUnread}:session)
            .filter((session,index)=>legacyArchive||index<offlineLimit||session.unread);
          const rooms=[{id:'all',people:['a'],unread:0,audience:'general'}];
          if(selected||remote)rooms.push({id:'work',name:'Котёл',people:['a'],unread:0,projectKey:remote?undefined:'key',
            board:{id:'c:work',name:'Котёл',people:['a','c:a'],bound:entry!=='archive',unread:0,audience:'personal',
              hiddenOfflineSessions:entry==='solo'&&!legacyArchive?oldSessions.length-archived.length:undefined,
              sessions:entry==='solo'?[
                {id:'s:archived',name:'Проверка ассетов',client:'Codex',online:false,seenAt:1700000000,unread:0,audience:'archived-session'},
                {id:'s:session',name:'Импорт ассетов',client:'Codex',online:true,unread:0,audience:'session'},
                ...archived
              ]:[]},
            ...(entry==='solo'?{workers:{id:'w:work',name:'Котёл',people:['a','c:a','w:editor'],unread:0,audience:'workers',presence:{'w:editor':{online:true,computer:'MacBook',model:'gpt-6.2-sol[effort=medium]'}}}}:{})});
          const posts=data.room==='c:work'?[{author:'c:a',text:'Сборка готова.',seq:1,at:1700000000}]:
            data.room==='s:session'?[{author:'s:editor',name:'Импорт ассетов',text:'Кто сегодня меняет импорт?',seq:2,at:1700000000}]:
            data.room==='s:archived'?[{author:'s:archived',name:'Проверка ассетов',text:'Проверка завершена.',seq:5,at:1700000000}]:
            data.room==='s:old-22'?[{author:'s:old-22',name:'Сессия 23',text:'Непрочитанное в старой сессии.',seq:6,at:1699999878}]:
            data.room==='w:work'?[
              {author:'w:old',name:'Воркер Codex #123abc на ПК-3 («Север»)',text:'Ранее завершено.',seq:2,at:1699999999},
              {author:'w:editor',name:'Воркер Codex #a12b34',text:'Проверяю сборку.',seq:3,at:1700000000,mention:'c:a'},
              {author:'c:a',text:'Пожалуйста, проверьте настройки.',seq:4,at:1700000001,mention:'w:editor',replyTo:3}
            ]:[];
          return send({ok:true,result:{state:'active',self:'a',scope,team,networkName,local,device:'a1',rooms,workerTitles:data.room==='w:work'?{'w:editor':workerTaskTitle}:undefined,
            people:[{id:'a',name:networkName},...(entry==='solo'?[{id:'w:editor',name:'Воркер Codex #a12b34'}]:[])],room:data.action==='open_project'?'work':data.room,
            projects:entry==='solo'&&!selected?[{name:'Котёл',key:'key'},{name:'Радио',key:'key2'}]:[],
            posts}});
        }
        if(data.action==='accept'){
          accepted=data;
          Object.assign(extra.at(-1),{invited:false,people:['a','b'],mapped:true,audience:'joined'});
          projects=[];
        }
        if(accepted&&(data.room==='invite'||data.action==='state')){
          if(data.action==='read')cursor=Math.max(cursor,data.read);
          // Keep the new audience's entire history unavailable, even if a
          // pending read acknowledgement causes a second refresh.
          if(data.action==='history'&&changedHistory)await changedHistory;
          const end=changedHistory?10001:10000;
          let batch=[],start=0,firstUnread=0;
          if(data.action==='history'){
            pages.push(data);
            firstUnread=data.fromUnread&&cursor<end?cursor+1:0;
            start=data.before?Math.max(1,data.before-40):data.after?data.after+1:
              data.seq||firstUnread?Math.max(1,(data.seq||firstUnread)-8):end-39;
            batch=Array.from({length:Math.min(40,end+1-start)},(_,i)=>({
              seq:start+i,author:'b',name:'Анна',text:'Сообщение '+(start+i),at:1700000000,
              ...(start+i===501?{replyTo:10,quote:{author:'b',name:'Анна',text:'Цитата'}}:{})
            }));
            if(data.before&&pages.length===2)await new Promise(resolve=>{releasePage=resolve;});
          }
          return send({ok:true,result:{state:'active',self:'a',scope:'team1',team:'Студия',device:'device-a',
            people:[{id:'a',name:'Алексей'},{id:'b',name:'Анна'}],room:data.room,
            rooms:[{id:'all',people:['a','b'],audience:'everyone',unread:0},
              {...extra.at(-1),read:cursor,unread:end-cursor}],
            posts:batch,firstUnread,more:start>1,newer:start+39<end}});
        }
        if(data.action==='read')read=Math.max(data.read,read);
        if(data.action==='set_admin_name'){
          assert.equal(data.scope,'team1');
          assert.equal(data.self,'a');
          adminName=data.name;
          return send({ok:true,result:{scope:'team1',self:'a',adminName}});
        }
        if(data.action==='send'||data.action==='send_linked'){sent.push(data);return send({ok:true,result:{queued:true}});}
        const unread=latest.seq>read;
        const teamBoard={id:'team-coordinators',people:['a','b','c:team-studio','c:team-radio'],unread:0,audience:'team-board'};
        const teamPosts=[{author:'c:team-radio',name:'Радио',mention:'c:team-studio',text:'Согласуем общий коммит?',seq:12,at:1700000000}];
        const workers=data.room==='w:studio'&&data.action==='history';
        const unchanged=workers&&data.op==='history-v1:worker-page';
        return send({ok:true,result:{state:'active',self:'a',scope:'team1',team:'Студия',device:'device-a',adminName,
          people:[{id:'a',name:'Алексей',adminName},{id:'b',name:'Север',adminName:'Анна'},{id:'c:team-studio',name:'Работа («Алексей»)',project:'Работа'},{id:'c:team-radio',name:'Радио («Север»)',project:'Радио'}],
          typing:data.op==='typing-v1'?typing:undefined,projects,rooms:[{id:'all',unread:0,people:['a','b'],audience:'everyone',teamCoordinators:teamBoard},
            {id:'studio',name:'Работа',online:2,unread:unread?latest.seq-read:0,latest:unread?latest:null,people:['a','b'],audience:'project',
             workers:{id:'w:studio',name:'Работа',online:unchanged?2:1,people:['a','b','c:b'],unread:0,audience:'workers'},
             board:{id:'c:studio',name:'Работа',online:2,offline:['c:b'],changedAt:{'c:b':1700000000},presence:{a:{online:true},b:{online:false},'c:b':{online:false,seenAt:1700000000}},people:['a','b','c:b'],unread:0,audience:'board'}},...extra],
          historyVersion:workers?'worker-page':undefined,unchanged,
          firstUnread:data.room==='studio'&&data.fromUnread&&unread?latest.seq:undefined,
          room:data.room,outbox:sent.filter(q=>q.room===data.room).map(request=>({request})),posts:data.room==='team-coordinators'?teamPosts:workers?(unchanged?undefined:[{author:'b',text:'Worker room',imageCount:1,seq:10,at:1700000000}]):data.room==='c:studio'?[{author:'b',text:'Как идёт сборка?',seq:7,at:1700000000},{author:'c:b',text:'Займусь настройками',replyTo:7,quote:{author:'b',name:'Анна',text:'Как идёт сборка?'},seq:8,at:1700000000},{author:'system:coordinator_changed',name:'Анна',seq:9,at:1700000001}]:data.room==='studio'?(latest.seq===2?[{...latest,seq:1,author:'a',text:'Ок',readBy:readers},latest]:[latest]):[]}});
      }
      if(p.startsWith('/api/'))return send({
        '/api/window':{project:'Mock',projects:[{name:'Mock',folder:'/demo'}],agents:[],
          tasks:entry==='solo'?[{id:'worker-task',title:workerTaskTitle,state:'running',project:'Mock',provider:'codex',started_at:1700000000}]:[],shared:[],tasks_enabled:true},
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
      const page=await browser.newPage({viewport:{width:1260,height:770},timezoneId:engine==='webkit'?'America/Los_Angeles':'Asia/Tokyo'});
      page.setDefaultTimeout(13500);
      page.on('pageerror',e=>{errors.push(e.message);console.error(e.message);});
      if(!entry)await page.addInitScript(()=>{
        window.amMacTitlebar=true;window.amDesktop='mac';
        window.menuCounts=[];window.chatSounds=[];window.dictationCommands=[];
        window.webkit={messageHandlers:{titlebar:{postMessage:data=>{window.geometry=data;}},chatSound:{postMessage:action=>window.chatSounds.push(action)},
          composerDictation:{postMessage:msg=>window.dictationCommands.push(msg)},
          chatUnread:{postMessage:count=>window.menuCounts.push(count)}}};
      });
      await page.route('**/*',fixture);
      await page.goto('http://127.0.0.1:43283/#fixture');
      await page.locator('#boot-cover').waitFor({state:'hidden'});
      return page;
    }
    async function checkAvatarAlignment(chat){
      const offsets=await chat.locator('.am-team-feed article:not(.mine)').evaluateAll(rows=>rows.map(row=>{
        const avatar=row.querySelector('.am-team-avatar').getBoundingClientRect();
        const author=row.querySelector('.am-meta-author');
        const center=author.getBoundingClientRect().top+parseFloat(getComputedStyle(author).lineHeight)/2;
        return Math.abs(avatar.top+avatar.height/2-center);
      }));
      assert(offsets.length&&offsets.every(px=>px<=1),'avatar and first author line centers differ by '+offsets+' px');
    }
    async function checkReplySpacing(chat){
      const gaps=await chat.locator('.am-team-feed article > :is(.am-team-addressee,.am-team-quote)').evaluateAll(nodes=>nodes.map(header=>{
        const bubble=header.parentElement,body=header.nextElementSibling;
        const inset=parseFloat(getComputedStyle(bubble).paddingBottom);
        const gap=body.getBoundingClientRect().top-header.getBoundingClientRect().bottom;
        return {gap,inset,grouped:body.matches('.am-team-quote')};
      }));
      assert(gaps.length&&gaps.every(({gap,inset,grouped})=>grouped?gap<inset:Math.abs(gap-inset)<=1),JSON.stringify(gaps));
    }
    async function checkWorkerLabel(label){
      const result=await label.evaluate(node=>{
        const line=node.querySelector('.am-team-worker-label');
        const [agent,model]=line.children;
        const fits=()=>model.getBoundingClientRect().bottom<=line.getBoundingClientRect().bottom+1;
        const wide=fits(),color=getComputedStyle(node).color;
        node.style.maxInlineSize=Math.ceil(agent.getBoundingClientRect().width+8)+'px';
        const narrow=!fits()&&agent.scrollWidth<=agent.clientWidth&&model.getBoundingClientRect().top>=line.getBoundingClientRect().bottom-1;
        node.style.removeProperty('max-inline-size');
        return wide&&narrow&&fits()&&[agent,model].every(n=>getComputedStyle(n).color===color);
      });
      assert(result,'only the model drops out of a narrow worker label and returns on resize');
    }
    {
      let joined=false;
      events=(q,send)=>{
        const people=[{id:'a',name:'Север'},...(joined?[{id:'b',name:'Юг'}]:[])];
        return send({ok:true,result:{state:'active',self:'a',scope:'onboarding',team:'Студия',adminName:'',
          people,room:q.room,posts:[],
          rooms:[{id:'all',people:people.map(p=>p.id),audience:joined?'both':'first',unread:0}]}});
      };
      const page=await openFixture();
      await page.locator('#team-chat-open').click();
      const roster=page.locator('#team-chat-roster');
      await page.locator('.am-team-feed').getByText('Здесь пока нет сообщений').waitFor();
      await page.locator('#team-chat-members').click();
      await roster.getByText('Администратор сети «Север»',{exact:true}).waitFor();
      assert.equal(await roster.locator('.am-team-person').count(),1);
      const capture=async name=>{
        if(process.env.CHAT_ROSTER_CAPTURE_DIR)await page.locator('#team-chat').screenshot({path:path.join(process.env.CHAT_ROSTER_CAPTURE_DIR,name+'.png')});
      };
      await capture('one-admin');
      joined=true;
      assert(await roster.isVisible(),'keep Participants open as another administrator joins');
      await roster.getByText('Администратор сети «Юг»',{exact:true}).waitFor();
      assert.equal(await roster.locator('.am-team-person').count(),2);
      await capture('both-admins');
      await page.close();
      events=null;
    }
    if(process.env.CHAT_ROSTER_CAPTURE_DIR){
      const now=Math.floor(Date.now()/1000),online={online:true};
      const verified={a:online,b:{online:false},'c:team-fpv':{...online,computer:'MacBook'},'c:team-radio':{computer:'PC-2',online:false,seenAt:now-1200},
        'c:a':{...online,computer:'MacBook'},'w:editor':{...online,computer:'Mac mini',model:'gpt-6.2-sol[effort=medium]'},'w:assets':{computer:'PC-1',model:'gpt-6.3-astra[effort=medium]',online:false,seenAt:now-3300}};
      const extraWorkers=[];
      const room=(id,people)=>({id,people,audience:id,unread:0,presence:verified});
      const rooms=[
        {...room('all',['a','b']),teamCoordinators:room('team-coordinators',['a','b','c:team-fpv','c:team-radio'])},
        {...room('fpv',['a']),name:'FPVKD',board:room('c:fpv',['a','c:a']),workers:room('w:fpv',['a','c:a','w:editor','w:assets'])},
        {...room('radio',['b']),name:'Радио',board:room('c:radio',['b','c:team-radio'])},
      ];
      const teamMessages=[
        {seq:1,at:now-180,author:'c:team-fpv',mention:'c:team-radio',text:'Когда освободится Mac mini для сборки?'},
        {seq:2,at:now-60,author:'c:team-radio',mention:'c:team-fpv',replyTo:1,text:'Сборка закончилась. Можете запускать свою.'},
      ];
      const workerMessages=[
        {seq:3,at:now-210,author:'a',readBy:1,text:'Удалось проверить сборку?'},
        {seq:4,at:now-120,author:'w:editor',mention:'a',replyTo:3,text:'Да, всё работает. Загрузить отчёт?'},
        {seq:5,at:now-30,author:'a',mention:'w:editor',replyTo:4,text:'Да, спасибо!'},
      ];
      events=(q,send)=>send({ok:true,result:{state:'active',self:'a',scope:'fixture',team:'HFM Games',adminName:'Алексей Колотилов',
        people:[{id:'a',name:'Алексей',adminName:'Алексей Колотилов'},{id:'b',name:'Север',adminName:'Анна'},
          {id:'c:team-fpv',name:'FPVKD («Алексей»)',project:'FPVKD'},{id:'c:team-radio',name:'Радио («Север»)',project:'Радио'},
          {id:'w:editor',name:'Воркер Codex #a12b34'},{id:'w:assets',name:'Воркер Codex #b23c45'},...extraWorkers],
        workerTitles:{'w:editor':workerTaskTitle,'w:assets':'Расставить авиацию на аэродроме'},room:q.room,rooms,posts:q.room==='team-coordinators'?teamMessages:q.room==='w:fpv'?workerMessages:[]}});
      const page=await openFixture();
      await page.evaluate(theme=>document.documentElement.dataset.theme=theme,process.env.CHAT_ROSTER_THEME||'dark');
      await page.locator('#team-chat-open').click();
      const chat=page.locator('#team-chat'),list=chat.locator('#team-chat-list'),roster=chat.locator('#team-chat-roster');
      await list.waitFor();
      const views=[
        ['all','team-admins',['Алексей Колотилов (Алексей)','Анна (Север)']],
        ['team-coordinators','team-coordinators',['Алексей Колотилов (Алексей)','Анна (Север)','Координатор FPVKD','Координатор Радио']],
        ['fpv','project-admins',['Алексей Колотилов (Алексей)']],
        ['c:fpv','project-coordinators',['Алексей Колотилов (Алексей)','Координатор FPVKD']],
        ['w:fpv','project-workers',['Алексей Колотилов (Алексей)','Координатор FPVKD','Mac mini, Codex Sol 6.2 Med','PC-1, Codex Astra 6.3 Med']],
      ];
      for(const [id,file,names] of views){
        await list.locator(`[data-room="${id}"]`).click();
        if(id==='team-coordinators'){
          await chat.locator('article[data-seq="2"]',{hasText:teamMessages[1].text}).waitFor();
          assert.deepEqual(await chat.locator('article .am-meta-author').allTextContents(),names.slice(2));
          assert.deepEqual(await chat.locator('article .am-team-avatar').allTextContents(),['F','Р']);
          assert.deepEqual(await chat.locator('article .am-team-addressee').allTextContents(),[names[3]]);
          assert.equal(await chat.locator('article .am-team-quote strong').innerText(),names[2]);
          assert.equal(await chat.locator('article .am-team-quote span').innerText(),teamMessages[0].text);
          const colors=async selector=>chat.locator(selector).evaluateAll(nodes=>nodes.map(n=>getComputedStyle(n).color));
          const authors=await colors('article .am-meta-author');
          assert.notEqual(authors[0],authors[1]);
          assert.deepEqual(await colors('article .am-team-avatar'),authors);
          assert.deepEqual(await colors('article .am-team-addressee,article .am-team-quote strong'),authors.slice().reverse());
          assert.deepEqual(await chat.locator('article .am-team-addressee,article .am-team-quote').evaluateAll(nodes=>
            nodes.map(n=>getComputedStyle(n,'::before').backgroundColor)),authors.slice().reverse());
          await page.mouse.move(8,365);
          await checkAvatarAlignment(chat);
          await checkReplySpacing(chat);
          await chat.screenshot({path:path.join(process.env.CHAT_ROSTER_CAPTURE_DIR,'team-messages.png')});
        }
        if(id==='w:fpv'){
          await chat.locator('article[data-seq="5"]',{hasText:workerMessages[2].text}).waitFor();
          assert.deepEqual(await chat.locator('article.am-team-to-me').evaluateAll(nodes=>nodes.map(n=>n.dataset.seq)),['4']);
          assert.equal(await chat.locator('article .am-team-addressee').count(),0);
          assert.deepEqual(await chat.locator('article .am-team-quote strong').allTextContents(),[names[0],names[2]]);
          await page.mouse.move(8,365);
          await checkAvatarAlignment(chat);
          await checkReplySpacing(chat);
          await checkWorkerLabel(chat.locator('article .am-worker-link'));
          await chat.screenshot({path:path.join(process.env.CHAT_ROSTER_CAPTURE_DIR,'worker-messages.png')});
        }
        await chat.locator('#team-chat-members').click();
        await roster.waitFor();
        assert.deepEqual(await roster.locator('.am-team-person-name').allTextContents(),names);
        assert.equal(await roster.getByText('Вы',{exact:true}).count(),0);
        const tones=await roster.locator('.am-team-person-name').evaluateAll(nodes=>nodes.map(n=>getComputedStyle(n).color));
        assert.equal(new Set(tones).size,names.length,'participants have distinct colors');
        if(id==='w:fpv'){
          for(const selector of ['.am-worker-link','article .am-team-avatar','article[data-seq="5"] .am-team-quote strong']){
            assert.equal(await chat.locator(selector).evaluate(node=>getComputedStyle(node).color),tones[2]);
          }
        }
        for(const row of await roster.locator('.am-team-person').all()){
          assert(await row.evaluate(node=>{
            const icon=node.querySelector('.am-team-avatar');
            const name=node.querySelector('.am-team-person-name');
            const a=icon.getBoundingClientRect(),b=name.getBoundingClientRect();
            return Math.abs(a.top+a.height/2-b.top-b.height/2)<=1&&
              icon.offsetWidth===icon.offsetHeight&&getComputedStyle(icon).color===getComputedStyle(name).color;
          }));
        }
        for(const name of names.filter(n=>n.startsWith('Координатор '))){
          const heading=roster.locator('.am-team-person-heading').filter({hasText:name});
          assert.equal(await heading.innerText(),name);
          assert.equal(await heading.locator('.am-team-person-role').count(),0);
        }
        await page.mouse.move(8,365);
        await chat.screenshot({path:path.join(process.env.CHAT_ROSTER_CAPTURE_DIR,file+'.png')});
        if(file==='project-workers'){
          const worker=roster.locator('.am-team-recipient').last();
          await checkWorkerLabel(worker.locator('.am-team-person-name'));
          assert.deepEqual(await worker.locator('.am-team-person-info > *').allTextContents(),
            ['PC-1, Codex Astra 6.3 MedВоркер','Расставить авиацию на аэродроме']);
          const row=roster.locator('.am-team-person').filter({hasText:workerTaskTitle});
          const style=()=>row.evaluate(node=>{
            const css=getComputedStyle(node);
            return [css.backgroundColor,css.borderWidth,css.outlineWidth,css.boxShadow];
          });
          const idle=await style();
          await row.locator('.am-team-task-title').hover();
          assert.deepEqual(await style(),idle,'pointer hover keeps the participant row transparent');
          await page.locator('.am-button-tooltip:popover-open').getByText(workerTaskTitle,{exact:true}).waitFor();
          await page.locator('.am-button-tooltip:popover-open').evaluate(tip=>Promise.all(tip.getAnimations().map(anim=>anim.finished)));
          await chat.screenshot({path:path.join(process.env.CHAT_ROSTER_CAPTURE_DIR,'worker-title.png')});
        }
        await chat.getByRole('button',{name:'Назад',exact:true}).click();
      }
      await chat.locator('#team-chat-members').click();
      await roster.locator('.am-team-task-title').last().click();
      const draft=chat.locator('textarea');
      assert.equal(await draft.inputValue(),'@PC-1, Codex Astra 6.3 Med ');
      await draft.fill('');
      // Two tasks on the same host and model still have independent addresses.
      verified['w:assets'].computer='Mac mini';
      verified['w:assets'].model=verified['w:editor'].model;
      await list.locator('[data-room="c:fpv"]').click();
      await list.locator('[data-room="w:fpv"]').click();
      await chat.locator('#team-chat-members').click();
      await page.waitForFunction(()=>document.querySelectorAll('#team-chat-roster .am-team-person-name').length===4&&
        document.querySelectorAll('#team-chat-roster .am-team-person-name')[3].textContent==='Mac mini, Codex Sol 6.2 Med');
      await roster.locator('.am-team-task-title').last().click();
      assert.equal(await draft.inputValue(),'@Mac mini, Codex Sol 6.2 Med, Расставить авиацию на аэродроме ');
      const sentToWorker=page.waitForRequest(req=>req.url().endsWith('/api/team-chat')&&req.postDataJSON().action==='send_linked');
      await draft.pressSequentially('Проверьте сцену');
      await draft.press('Enter');
      const payload=(await sentToWorker).postDataJSON();
      assert.equal(payload.mention,'w:assets');
      assert.equal(payload.text,'Проверьте сцену');
      // Identical labels still need distinct colors past the eight base tones.
      for(let i=0;i<6;i++){
        const id='w:extra'+i;
        extraWorkers.push({id,name:'Воркер Codex'});
        verified[id]=verified['w:editor'];
        rooms[1].workers.people.push(id);
      }
      await list.locator('[data-room="c:fpv"]').click();
      await list.locator('[data-room="w:fpv"]').click();
      await chat.locator('#team-chat-members').click();
      const names=roster.locator('.am-team-person-name');
      await names.nth(9).waitFor();
      const colors=await names.evaluateAll(nodes=>nodes.map(n=>getComputedStyle(n).color));
      assert.equal(new Set(colors).size,10);
      assert.deepEqual(errors,[]);
      console.log(engine,'captured five participant lists');
      return;
    }
    const page=await openFixture();
    const badge=page.locator('.am-team-badge'),notice=page.locator('[data-key^="team-chat-"] .am-notice-body');
    await badge.waitFor();
    const menuCount=()=>page.evaluate(()=>window.menuCounts.at(-1));
    const sounds=()=>page.evaluate(()=>window.chatSounds.length);
    assert.equal(await sounds(),0,'existing unread history starts silent');
    assert.equal(await badge.innerText(),'+1');
    assert.equal(await menuCount(),1);
    assert.equal(await badge.evaluate(b=>b.parentElement.id),'team-chat-open');
    const entryButton=page.locator('#team-chat-open');
    const checkSidebar=async()=>{
      assert.equal(await entryButton.count(),1);
      const positions=await entryButton.evaluate(b=>{
        const plus=document.querySelector('#task-new'),rect=n=>n.getBoundingClientRect();
        const item=rect(b),task=rect(plus),title=rect(b.querySelector('span'));
        const project=document.querySelector('.am-project'),divider=rect(project);
        const style=getComputedStyle(project);
        const gap=parseFloat(style.getPropertyValue('--am-gap-control'));
        return {after:plus.nextElementSibling===b,under:item.top>=task.bottom,
          aligned:item.height===task.height&&item.width===task.width&&title.left===rect(plus.querySelector('span')).left,
          separated:parseFloat(style.borderTopWidth)>0&&parseFloat(style.paddingTop)===gap&&
            Math.abs(divider.top-item.bottom-gap)<1};
      });
      assert.deepEqual(positions,{after:true,under:true,aligned:true,separated:true});
      assert.equal(await entryButton.locator('span').first().innerText(),'Чат');
    };
    const checkToolbar=async()=>{
      const spacing=await badge.evaluate(b=>{
        const chat=b.parentElement.getBoundingClientRect(),archive=document.querySelector('#list-toggle').getBoundingClientRect();
        const gap=parseFloat(getComputedStyle(document.querySelector('.am-project')).columnGap);
        return {gap,actual:archive.left-chat.right,aligned:chat.top===archive.top&&chat.height===archive.height,
          clear:b.hidden||b.getBoundingClientRect().right<=archive.left};
      });
      assert.equal(spacing.actual,spacing.gap);
      assert(spacing.aligned&&spacing.clear);
    };
    await checkSidebar();
    const toggleSidebar=page.locator('#computer-sidebar-toggle');
    const originalRow=await entryButton.boundingBox();
    assert(await badge.evaluate(b=>{
      const r=b.getBoundingClientRect(),row=b.parentElement.getBoundingClientRect();
      const title=b.previousElementSibling.getBoundingClientRect();
      const gap=parseFloat(getComputedStyle(b).getPropertyValue('--am-space-1'));
      return Math.abs(r.left-title.right-gap)<1&&r.right<=row.right&&Math.abs(r.top+r.bottom-row.top-row.bottom)<=1;
    }));
    await toggleSidebar.click();
    await checkToolbar();
    assert(await badge.evaluate(b=>{
      const r=b.getBoundingClientRect(),icon=b.parentElement.getBoundingClientRect();
      return r.left>=icon.left&&r.top>=0&&r.right<=window.innerWidth&&r.bottom>icon.top;
    }));
    await toggleSidebar.click();
    await checkSidebar();
    assert.equal(await badge.innerText(),'+1');
    assert.match(await notice.innerText(),/Проверьте сборку/);
    if(process.env.CHAT_CAPTURE)await page.screenshot({path:process.env.CHAT_CAPTURE.replace('.png','-notice.png')});
    latest={...latest,text:'<img src=x>'};
    let releaseFirst;
    delayHistory={room:'studio',start(){},wait:new Promise(resolve=>{releaseFirst=resolve;})};
    await notice.click();
    const chat=page.locator('#team-chat'),input=chat.locator('textarea');
    assert(await chat.locator('[data-seq="1"]').isVisible());
    assert.equal(read,0,'preview alone must not advance read receipts');
    const rail=chat.getByRole('separator',{name:'Ширина списка чатов'});
    const checkRoomBadge=async width=>{
      assert.equal(await rail.getAttribute('aria-valuenow'),String(width));
      const row=chat.locator('#team-chat-list [data-room="studio"]');
      const name=row.locator('span').first();
      const starts=await chat.locator('.am-team-rail-title, .am-team-project-name, .am-team-channel > :first-child').evaluateAll(nodes=>
        nodes.filter(n=>n.getClientRects().length).map(n=>{
          const range=document.createRange();
          range.selectNodeContents(n);
          return range.getBoundingClientRect().left;
        }));
      assert.ok(starts.length>=5&&Math.max(...starts)-Math.min(...starts)<1,'align team, project and channel text: '+starts);
      await name.hover();
      assert.equal(await name.getAttribute('title'),'Администраторы');
      assert.equal(await row.locator('.am-team-unread').innerText(),'+1');
      assert.ok(await row.evaluate(r=>{
        const label=r.firstElementChild,badge=r.lastElementChild;
        const text=label.getBoundingClientRect(),pill=badge.getBoundingClientRect();
        return label.scrollWidth>label.clientWidth&&getComputedStyle(label).textOverflow==='ellipsis'&&
          text.right<=pill.left&&pill.right<=r.getBoundingClientRect().right&&badge.scrollWidth<=badge.clientWidth;
      }),'the name must yield space to the entire unread count');
    };
    await checkRoomBadge(184);
    if(process.env.CHAT_CAPTURE)await chat.screenshot({path:process.env.CHAT_CAPTURE.replace('.png','-rail.png')});
    await rail.press('ArrowLeft');await rail.press('ArrowLeft');
    await checkRoomBadge(152);
    await rail.press('ArrowRight');await rail.press('ArrowRight');
    releaseFirst();
    await chat.locator('[data-seq="1"].highlight').waitFor();
    assert.equal(await entryButton.getAttribute('aria-expanded'),'true');
    assert.deepEqual(await entryButton.boundingBox(),originalRow);
    await toggleSidebar.click();
    assert.equal(await entryButton.isVisible(),false);
    await toggleSidebar.click();
    await checkSidebar();
    const header=chat.getByRole('group',{name:'Перемещать чат стрелками'});
    const shellWidth=()=>page.locator('.am-window > .am-shell').evaluate(n=>n.offsetWidth);
    const fullWidth=await shellWidth();
    assert.equal(await header.locator('button:visible').count(),3);
    const beforeMove=await chat.boundingBox();
    const bounds=await chat.evaluate(n=>{
      const w=n.offsetParent,r=w.getBoundingClientRect();
      return {x:r.x+w.clientLeft,y:r.y+w.clientTop,width:w.clientWidth,height:w.clientHeight};
    });
    assert.ok(Math.abs(beforeMove.x-bounds.x-(bounds.width-beforeMove.width)/2)<1);
    assert.ok(Math.abs(beforeMove.y-bounds.y-(bounds.height-beforeMove.height)/2)<1);
    assert.ok(await chat.evaluate(n=>{
      const feed=n.querySelector('.am-team-feed'),r=feed.getBoundingClientRect();
      const right=n.getBoundingClientRect().right-parseFloat(getComputedStyle(n).borderRightWidth);
      return Math.abs(r.right-right)<1 && document.elementFromPoint(right-2,r.y+r.height/2)===feed;
    }),'the scroll track reaches the inner right edge and is directly draggable');
    if(process.env.CHAT_CAPTURE)await page.screenshot({path:process.env.CHAT_CAPTURE.replace('.png','-centered.png')});
    await header.press('ArrowLeft');
    assert.equal((await chat.boundingBox()).x,beforeMove.x-16);
    await header.press('ArrowRight');
    assert.deepEqual(await chat.boundingBox(),beforeMove);
    const resize=async (target,dx,dy)=>{
      const box=await target.boundingBox();
      const x=box.x+box.width/2,y=box.y+box.height/2;
      await page.mouse.move(x,y);
      await page.mouse.down();
      await page.mouse.move(x+dx,y+dy,{steps:4});
      await page.mouse.up();
    };
    const railWidth=()=>chat.locator('.am-team-picker').evaluate(n=>n.offsetWidth);
    const initial=await chat.boundingBox(),initialRail=await railWidth();
    await rail.hover();
    assert.equal(await rail.evaluate(n=>getComputedStyle(n).backgroundColor),'rgba(0, 0, 0, 0)');
    await resize(rail,32,0);
    assert.deepEqual(await chat.boundingBox(),initial);
    assert.equal(await railWidth(),initialRail+32);
    await resize(chat.locator('.am-team-corner'),-50,-80);
    const smaller=await chat.boundingBox();
    assert.equal(smaller.width,initial.width-50);
    assert.equal(smaller.height,initial.height-80);
    assert.equal(smaller.x,initial.x);
    assert.equal(smaller.y,initial.y);
    await resize(chat.locator('.am-team-rail-title'),-120,30);
    const movedPanel=await chat.boundingBox(),savedRail=await railWidth();
    assert.equal(movedPanel.x,smaller.x-120);
    assert.equal(movedPanel.y,smaller.y+30);
    await page.waitForFunction(()=>document.querySelector('.am-team-badge').hidden);
    await input.fill('Черновик перед закрытием');
    await chat.getByRole('button',{name:'Закрыть',exact:true}).click();
    let releaseReopen;
    const pending=page.waitForRequest(r=>r.url().endsWith('/api/team-chat')&&
      r.postDataJSON().action==='history'&&r.postDataJSON().room==='studio');
    delayHistory={room:'studio',start(){},wait:new Promise(done=>{releaseReopen=done;})};
    await page.locator('#team-chat-open').click();
    await pending;
    assert.deepEqual(await chat.boundingBox(),movedPanel);
    assert.equal(await railWidth(),savedRail);
    const heightGrip=chat.getByRole('separator',{name:'Высота чата'});
    await heightGrip.press('ArrowUp');
    assert.equal((await chat.boundingBox()).height,movedPanel.height-16);
    await heightGrip.press('ArrowDown');
    assert.equal(await input.inputValue(),'Черновик перед закрытием');
    assert(await chat.locator('[data-seq="1"]').isVisible());
    assert.equal(await chat.locator('.am-archive-loading').count(),0);
    releaseReopen();
    await input.fill('');
    await resize(rail,-32,0);
    assert.equal(await shellWidth(),fullWidth);
    const centers=await page.evaluate(()=>['#team-chat .am-team-rail-title','#team-chat-members','#team-chat > header button:last-child'].map(selector=>{
      const r=document.querySelector(selector).getBoundingClientRect();
      return r.top+r.height/2;
    }));
    assert.ok(centers[0]>0&&Math.max(...centers)-Math.min(...centers)<1,'floating chat controls share a caption row');
    assert.equal(await chat.locator('img').count(),0);
    assert.match(await chat.locator('[data-seq="1"]').innerText(),/<img src=x>/);
    await page.waitForFunction(()=>document.querySelector('.am-team-badge').hidden);
    assert.equal(read,1);
    assert.equal(await menuCount(),0);
    latest={...latest,text:'Проверьте сборку перед встречей, пожалуйста.'};
    assert.equal(await chat.locator('header h3').innerText(),'Проект «Работа»');
    assert.doesNotMatch(await chat.innerText(),/[·•]/);
    assert.equal(await chat.locator('summary').count(),0);
    const members=chat.getByRole('button',{name:'Участники (2)'});
    const roster=chat.locator('#team-chat-roster');
    const channel=id=>chat.locator('.am-team-picker button[data-room="'+id+'"]');
    const openList=async()=>{
      if(await chat.locator('.am-team-picker').isHidden())await chat.getByRole('button',{name:'Список чатов'}).click();
      await chat.locator('.am-team-picker').waitFor();
    };
    const switchChannel=async id=>{await openList();await channel(id).click();};
    const divider=chat.getByRole('separator',{name:'Ширина чата',exact:true});
    // Roomy windows start split. Explicit sizing survives a window resize.
    await page.setViewportSize({width:1480,height:770});
    await channel('studio').waitFor();
    assert.equal(await chat.locator('.am-team-caption').isVisible(),false);
    await page.setViewportSize({width:520,height:600});
    await page.locator('.am-task-toolbar #team-chat-open[hidden]').waitFor({state:'attached'});
    await chat.locator('.am-team-picker').waitFor({state:'hidden'});
    await page.setViewportSize({width:1260,height:770});
    await channel('studio').waitFor();
    await page.locator('.am-sidebar #team-chat-open').waitFor();
    await checkSidebar();
    assert.equal((await chat.boundingBox()).width,smaller.width);
    await resize(divider,230,0);
    await chat.locator('.am-team-picker').waitFor({state:'hidden'});
    await divider.evaluate(el=>{for(let i=0;i<15;i++)el.dispatchEvent(new KeyboardEvent('keydown',{key:'ArrowLeft'}));});
    await channel('studio').waitFor();
    assert.equal(await channel('studio').getAttribute('aria-current'),'true');
    assert.deepEqual(await chat.locator('.am-team-project-name').allTextContents(),['Команда','Работа']);
    assert.equal(await chat.locator('.am-team-caption').isVisible(),false);
    assert.equal(await chat.locator('#team-chat-members').innerText(),'2 участника');
    await channel('c:studio').click();
    await chat.locator('.am-coordinator-post').waitFor();
    assert.equal(await chat.locator('#team-chat-members').innerText(),'3 участника');
    await channel('w:studio').click();
    const workerPicture=chat.locator('[data-seq="10"] img');
    await workerPicture.waitFor();
    assert.equal(workerImages,1);
    // In one event turn a scheduled poll cannot be mistaken for a click request.
    const warm=await page.evaluate(()=>{
      const fetch=window.fetch,requests=[],seen=[];
      window.fetch=(url,options)=>{
        if(url==='/api/team-chat')requests.push(JSON.parse(options.body).action);
        return fetch(url,options);
      };
      try{
        for(const id of ['studio','c:studio','w:studio','studio','c:studio','w:studio']){
          document.querySelector('.am-team-picker button[data-room="'+id+'"]').click();
          seen.push(document.querySelector('.am-team-feed article[data-seq]')?.dataset.seq);
        }
      }finally{window.fetch=fetch;}
      return {requests,seen};
    });
    assert.deepEqual(warm,{requests:[],seen:['1','7','10','1','7','10']});
    // A real background poll must still run and refresh presence without a page.
    const validation=await page.waitForRequest(r=>r.url().endsWith('/api/team-chat')&&r.postDataJSON().op==='history-v1:worker-page');
    assert.equal(validation.postDataJSON().room,'w:studio');
    await chat.locator('#team-chat-members').getByText('3 участника').waitFor();
    assert.equal(await chat.locator('[data-seq="10"]').isVisible(),true);
    await workerPicture.waitFor();
    assert.equal(workerImages,1,'returning to a room redownloaded the picture');
    await channel('c:studio').click();
    await chat.locator('#team-chat-members').click();
    await roster.waitFor();
    await channel('all').click();
    await chat.getByText('Здесь пока нет сообщений').waitFor();
    assert.equal(await chat.locator('#team-chat-members').innerText(),'2 участника');
    await channel('studio').click();
    await chat.locator('[data-seq="1"]').waitFor();
    assert.equal(await input.isVisible(),true);
    assert.ok(await chat.evaluate(n=>{
      const list=n.querySelector('.am-team-picker').getBoundingClientRect();
      const thread=n.querySelector('.am-team-conversation').getBoundingClientRect();
      return list.right<thread.left&&thread.width>=300;
    }));
    await divider.evaluate(el=>{for(let i=0;i<15;i++)el.dispatchEvent(new KeyboardEvent('keydown',{key:'ArrowRight'}));});
    assert.equal(await chat.locator('.am-team-picker').isVisible(),false);
    assert.equal(await chat.locator('.am-team-caption').isVisible(),true);
    assert.equal(await members.innerText(),'2');
    await page.setViewportSize({width:1480,height:770});
    assert.equal(await chat.locator('.am-team-picker').isVisible(),false);
    await page.setViewportSize({width:1260,height:770});
    assert.equal(await input.isVisible(),true);
    const slowRoom=async(room,name)=>{
      let release,start;
      const wait=new Promise(resolve=>{release=resolve;});
      const requested=new Promise(resolve=>{start=resolve;});
      delayHistory={room,wait,start};
      await openList();
      const tab=channel(room);
      await tab.click();
      // Trigger background validation explicitly if the room was cached.
      if(await chat.locator('.am-team-feed article[data-seq]').count())
        await page.evaluate(()=>document.dispatchEvent(new Event('visibilitychange')));
      await Promise.race([requested,page.waitForTimeout(2000).then(()=>{throw Error('Missing history request');})]);
      assert.equal(await chat.locator('.am-team-caption span').innerText(),name);
      assert.equal(await input.isVisible(),true);
      assert.equal(await chat.locator('header h3').innerText(),'Проект «Работа»');
      return release;
    };
    const mic=chat.locator('.am-dictation-button');
    const command=()=>page.evaluate(()=>window.dictationCommands.at(-1));
    const speech=(id,event,text)=>page.evaluate(data=>window.messengerDictationEvent(data),{id,event,text});
    assert(await mic.isDisabled());
    await page.evaluate(()=>window.messengerDictationModels({enabled:true,ready:true,supported:true,selected:null,models:[]}));
    assert(await mic.isEnabled());
    await input.fill('Проверю позже');
    await input.evaluate(n=>n.setSelectionRange(8,n.value.length));
    const sentBeforeSpeech=sent.length;
    const add=chat.locator('#team-chat-add'),cancel=chat.locator('.am-dictation-cancel');
    const attachSlot=await add.boundingBox();
    assert(attachSlot);
    await mic.click();
    const recording=await command();
    assert.equal(recording.action,'start');
    await speech(recording.id,'recording');
    assert(await chat.locator('.am-dictation-meter').isVisible());
    assert(await add.isHidden());
    assert.deepEqual(await cancel.boundingBox(),attachSlot);
    assert(await chat.getByRole('button',{name:'Отправить',exact:true}).isDisabled());
    await mic.click();
    assert.equal((await command()).action,'stop');
    assert(await mic.isDisabled());
    assert.deepEqual(await cancel.boundingBox(),attachSlot);
    await speech(recording.id,'text','сборку утром');
    assert.deepEqual(await add.boundingBox(),attachSlot);
    assert.equal(await input.inputValue(),'Проверю сборку утром');
    assert.equal(sent.length,sentBeforeSpeech);
    await input.fill('Проверю и напишу сюда.');
    const grip=await chat.locator('.am-team-caption').boundingBox();
    const start=await chat.boundingBox();
    const chatCursor=()=>header.evaluate(n=>getComputedStyle(n).cursor);
    assert.equal(await chatCursor(),'grab');
    await page.mouse.move(grip.x+12,grip.y+10);
    await page.mouse.down();
    assert.equal(await chatCursor(),'grabbing');
    await page.mouse.move(grip.x-230,grip.y+80,{steps:4});
    await page.mouse.up();
    assert.equal(await chatCursor(),'grab');
    const moved=await chat.boundingBox();
    assert.equal(moved.x,Math.max(bounds.x,start.x-242));
    assert.equal(moved.y,Math.min(bounds.y+bounds.height-start.height,start.y+70));
    await page.waitForFunction(left=>window.geometry?.chatArea?.some(([x])=>Math.abs(x-left)<2),moved.x);
    assert(await page.evaluate(()=>window.geometry.holes.some(([x,y,w,h])=>h>200&&w>=300)));
    await resize(chat.locator('.am-team-caption'),0,-bounds.height);
    assert.equal((await chat.boundingBox()).y,bounds.y,'drag reaches the top of the window');
    await page.setViewportSize({width:780,height:600});
    await page.waitForFunction(()=>{
      const r=document.querySelector('#team-chat').getBoundingClientRect();
      return r.left>=0&&r.right<=window.innerWidth&&r.top>=0&&r.bottom<=window.innerHeight;
    });
    await page.setViewportSize({width:1260,height:770});
    await page.waitForFunction(width=>document.querySelector('.am-window > .am-shell').offsetWidth===width,fullWidth);
    assert.equal(await input.inputValue(),'Проверю и напишу сюда.');
    assert.equal(await chat.locator('[data-seq="1"]').count(),1);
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
    assert.deepEqual(await page.evaluate(()=>window.menuCounts),[1,0]);
    const resumed=nextChat();
    await visibility(false);
    assert.equal((await resumed).postDataJSON().action,'history');
    assert.equal(await input.inputValue(),'Проверю и напишу сюда.');
    await mic.click();
    const interrupted=await command();
    assert.equal(interrupted.action,'start');
    await speech(interrupted.id,'recording');
    const firstBoard=await slowRoom('c:studio','Координаторы');
    assert.equal((await command()).action,'cancel');
    assert.equal((await command()).id,interrupted.id);
    await speech(interrupted.id,'text','Поздний результат');
    assert.equal(await input.inputValue(),'');
    assert.equal(await chat.locator('[data-seq="1"]').count(),0);
    firstBoard();
    await chat.locator('.am-coordinator-post .am-meta-author').filter({hasText:/^Координатор Работа$/}).waitFor();
    assert.equal(await chat.getByText('Подключить координатора').count(),0);
    await chat.locator('.am-team-feed .am-meta-author').filter({hasText:/^Анна \(Север\)$/}).waitFor();
    const noticeChange=chat.getByRole('note').filter({hasText:'У сети «Анна» сменился координатор'});
    await noticeChange.locator('time').waitFor();
    assert.equal(await noticeChange.count(),1);
    assert.equal(await noticeChange.locator('button,.am-team-receipt').count(),0);
    assert.equal(await noticeChange.evaluate(n=>n.previousElementSibling.querySelector('article').dataset.seq),'8');
    await chat.locator('#team-chat-members').click();
    await roster.getByRole('region',{name:'Онлайн',exact:true}).getByText('Алексей Колотилов (Алексей)',{exact:true}).waitFor();
    await roster.getByRole('region',{name:'Офлайн',exact:true}).getByText('Координатор Работа',{exact:true}).waitFor();
    const coordinatorName=roster.locator('.am-team-person-name').filter({hasText:/^Координатор Работа$/});
    assert.match(await coordinatorName.getAttribute('title'),/Смена координатора/);
    const adminRow=roster.locator('.am-team-person').filter({hasText:'Алексей Колотилов'});
    assert.equal(await adminRow.locator('.am-team-person-heading .am-team-person-role').innerText(),'Администратор');
    assert.equal(await adminRow.locator('.am-team-person-info > *').count(),1);
    assert.deepEqual(await adminRow.locator('.am-team-person-heading > span').allTextContents(),['Алексей Колотилов (Алексей)','Администратор']);
    if(process.env.CHAT_CAPTURE)await chat.screenshot({path:process.env.CHAT_CAPTURE.replace('.png','-names.png')});
    const checkRows=async()=>{
      const rows=await roster.locator('.am-team-person').evaluateAll(nodes=>nodes.map(row=>{
        const rect=row.getBoundingClientRect(),label=row.querySelector('.am-team-person-name').getBoundingClientRect();
        const badge=row.querySelector('.am-team-person-role')?.getBoundingClientRect();
        return {height:rect.height,fits:row.scrollWidth<=row.clientWidth&&row.scrollHeight<=row.clientHeight,
          sameLine:!badge||badge.left>=label.right&&Math.abs(badge.top+badge.bottom-label.top-label.bottom)<2};
      }));
      assert.ok(rows.length>=2&&rows.every(r=>r.fits&&r.sameLine),JSON.stringify(rows));
      assert.equal(await roster.getByText('Вы',{exact:true}).count(),0);
      return rows.map(row=>row.height);
    };
    const rosterHeights=await checkRows();
    const selfName=adminRow.locator('.am-team-person-name');
    await selfName.evaluate(node=>{node.textContent+=' очень длинное название сети'.repeat(8);});
    assert.deepEqual(await checkRows(),rosterHeights,'a long name stays on one line');
    await selfName.evaluate(node=>{node.textContent=node.title;});
    assert.doesNotMatch(await roster.innerText(),/В сети|Не в сети|Был .* в \d{1,2}:\d{2}/);
    assert.equal(await roster.getByRole('button',{name:/ключить координатора/}).count(),0);
    await page.keyboard.press('Escape');
    assert.equal(await input.inputValue(),'');
    await input.fill('Кто берёт меню?');
    const discussionReady=await slowRoom('studio','Администраторы');
    await page.waitForTimeout(250);
    assert.equal(await chat.locator('.am-team-feed .am-archive-loading').count(),0);
    assert.equal(await chat.locator('[data-seq="1"]').isVisible(),true);
    assert.equal(await input.inputValue(),'Проверю и напишу сюда.');
    const boardReady=await slowRoom('c:studio','Координаторы');
    assert.equal(await chat.locator('.am-coordinator-post').isVisible(),true);
    assert.equal(await input.inputValue(),'Кто берёт меню?');
    discussionReady();
    boardReady();
    await switchChannel('studio');
    await chat.locator('[data-seq="1"]').waitFor();
    assert.equal(await input.inputValue(),'Проверю и напишу сюда.');
    assert.equal(await chat.locator('.am-coordinator-post').count(),0);
    await members.click();
    await roster.getByText('Проект «Работа»').waitFor();
    assert.equal(await roster.locator('.am-team-person').count(),2);
    await checkRows();
    assert.equal(await chat.locator('.am-team-change').count(),0);
    assert.deepEqual(await roster.locator('.am-team-person-name').allTextContents(),['Алексей Колотилов (Алексей)','Анна (Север)']);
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
    const localStamp=chat.locator('time[datetime="2023-11-14T22:13:20.000Z"]').first();
    assert.equal(await localStamp.textContent(),engine==='webkit'?'14:13':'07:13');
    const bubbles=await chat.locator('article[data-seq]').evaluateAll(nodes=>nodes.map(n=>{
      const footer=n.nextElementSibling,rect=n.getBoundingClientRect();
      const stamp=footer.querySelector('time').getBoundingClientRect();
      const edge=footer.lastElementChild.getBoundingClientRect().right;
      return {x:rect.left,border:parseFloat(getComputedStyle(n).borderLeftWidth),
        below:stamp.top-rect.bottom,aligned:n.classList.contains('mine')?rect.right-edge:rect.left-stamp.left,
        insets:['Top','Right','Bottom','Left'].map(edge=>getComputedStyle(n)['padding'+edge])};
    }));
    assert.equal(bubbles.length,2);
    assert(bubbles[0].x>bubbles[1].x);
    assert(bubbles.every(b=>b.border>0&&Math.abs(b.below-8)<1&&Math.abs(b.aligned)<1&&b.insets.every(v=>v==='12px')),JSON.stringify(bubbles));
    const arrow=chat.getByRole('button',{name:'Отправить',exact:true});
    await arrow.locator('svg').waitFor();
    assert.equal(await arrow.locator('path').getAttribute('d'),await page.locator('#shared-note-send path').getAttribute('d'));
    assert.equal(await chat.locator('.am-team-day').count(),1);
    assert.equal(await chat.locator('article:not(.mine) + footer .am-team-receipt').count(),0);
    const checkReceipt=async(state,label)=>{
      const mark=chat.locator('.mine + footer .am-team-receipt[data-status="'+state+'"]').first();
      await mark.locator('svg').waitFor();
      assert.equal(await mark.textContent(),'');
      assert.equal(await mark.getAttribute('aria-label'),label);
      assert.equal(await mark.getAttribute('title'),label);
      return mark.locator('svg path').getAttribute('d');
    };
    const sentIcon=await checkReceipt('sent','Отправлено');
    readers=1;
    const readIcon=await checkReceipt('read','Прочитали — 1');
    assert.notEqual(readIcon,sentIcon);
    await members.click();
    await chat.getByRole('button',{name:'Назад'}).click();
    assert.equal(await input.inputValue(),'Проверю и напишу сюда.');
    assert.equal(await chat.getByRole('tablist').count(),0);
    await openList();
    assert.equal(await chat.getByRole('tablist').count(),0);
    assert.equal(await chat.locator('.am-team-picker input').isVisible(),false);
    await channel('all').click();
    await page.waitForFunction(()=>document.querySelector('#team-chat textarea').value==='');
    await input.waitFor();
    const line=await input.evaluate(n=>n.clientHeight);
    assert.equal(line,32);
    assert.equal(await arrow.evaluate(n=>n.offsetHeight),line);
    await input.fill('Первая строка\nВторая строка\nТретья строка');
    assert(await input.evaluate(n=>n.clientHeight)>line);
    typing='b';typingSignal=null;
    await input.fill('Обсудим сборку');
    await chat.getByText('Анна (Север) набирает сообщение…',{exact:true}).waitFor();
    assert.equal(typingSignal?.room,'all');
    assert.equal(typingSignal.audience,'everyone');
    assert.equal(typingSignal.text,undefined);
    typing=undefined;
    assert.equal(await input.evaluate(n=>n.clientHeight),line);
    await arrow.click();
    await page.waitForFunction(()=>document.querySelector('#team-chat textarea').value==='');
    const clockIcon=await checkReceipt('sending','Отправляется');
    assert.equal(new Set([clockIcon,sentIcon,readIcon]).size,3);
    assert.equal(sent.length,1);assert.equal(sent[0].room,'all');assert.equal(sent[0].audience,'everyone');
    assert.equal(await chat.locator('.am-team-composer .am-small:visible').count(),0);
    await openList();
    const teamTab=channel('all');
    assert.equal(await teamTab.getAttribute('aria-current'),'true');
    await teamTab.press('ArrowDown');
    const teamCoordinatorsTab=channel('team-coordinators');
    assert.equal(await teamCoordinatorsTab.evaluate(n=>n===document.activeElement),true);
    await teamCoordinatorsTab.press('ArrowDown');
    assert.equal(await channel('studio').evaluate(n=>n===document.activeElement),true);
    await channel('studio').click();
    await page.waitForFunction(()=>document.querySelector('#team-chat textarea').value==='Проверю и напишу сюда.');
    await chat.locator('header h3',{hasText:'Проект «Работа»'}).waitFor();
    assert.doesNotMatch(await chat.locator('.am-team-composer').innerText(),/Работа|Общий чат/);
    if(process.env.CHAT_CAPTURE)await page.screenshot({path:process.env.CHAT_CAPTURE});
    // A cached team room stays visible during a slow refresh.
    await openList();
    let releaseTeam;
    delayHistory={room:'all',start(){},wait:new Promise(resolve=>{releaseTeam=resolve;})};
    const teamRequest=page.waitForRequest(r=>r.url().endsWith('/api/team-chat')&&r.postDataJSON().room==='all'&&r.postDataJSON().action==='history');
    await teamTab.click();
    await teamRequest;
    await page.waitForTimeout(250);
    assert.equal(await chat.locator('.am-archive-loading').count(),0);
    assert.equal(await chat.getByText('Обсудим сборку',{exact:false}).isVisible(),true);
    assert.equal(await chat.getByRole('tablist').count(),0);
    releaseTeam();
    await openList();
    await channel('studio').click();
    await chat.locator('header h3',{hasText:'Проект «Работа»'}).waitFor();
    await chat.getByRole('button',{name:'Настройки чата'}).click();
    const administrator=page.getByRole('textbox',{name:'Имя администратора в чате'});
    assert.equal(await administrator.inputValue(),'Алексей Колотилов');
    await administrator.fill('Алексей К.');
    await administrator.press('Enter');
    await page.waitForFunction(()=>!document.querySelector('#team-chat-admin-name').disabled);
    assert.equal(adminName,'Алексей К.');
    await administrator.fill('Алексей Колотилов');
    await administrator.blur();
    await page.waitForFunction(()=>!document.querySelector('#team-chat-admin-name').disabled);
    assert.equal(adminName,'Алексей Колотилов');
    const preferences=page.locator('[data-screen="teamchat"] .am-card').filter({has:page.locator('#team-chat-badge')});
    assert.equal(await preferences.getByRole('heading').count(),0);
    assert.deepEqual(await preferences.locator('label').allTextContents(),[
      'Показывать число непрочитанных сообщений','Показывать уведомления вверху окна',
      'Показывать текст сообщений','Звук новых сообщений'
    ]);
    assert.equal(await preferences.getByRole('switch').count(),4);
    for(const group of ['general','admins','coordinators','workers']){
      for(const option of ['badge','alerts','sound']){
        const field=page.locator('#team-chat-'+group+'-'+option);
        const initial=group!=='workers'||option==='badge';
        assert.equal(await field.getAttribute('aria-checked'),String(initial));
        await field.click();
        assert.equal(await field.getAttribute('aria-checked'),String(!initial));
        await field.click();
      }
    }
    assert.equal(await page.locator('#team-chat-direct').getAttribute('aria-checked'),'true');
    const alignment=await page.evaluate(()=>{
      const right=id=>document.getElementById('team-chat-'+id).getBoundingClientRect().right;
      const line=getComputedStyle(document.querySelector('.am-chat-direct'));
      return {delta:Math.abs(right('workers-sound')-right('direct')),divider:parseFloat(line.borderTopWidth),gap:parseFloat(line.paddingTop)};
    });
    assert.ok(alignment.delta<1&&alignment.divider>0&&alignment.gap>0,JSON.stringify(alignment));
    const prior=await sounds();
    await preferences.getByRole('button',{name:'Прослушать звук сообщения'}).click();
    assert.equal(await sounds(),prior+1);
    assert.equal(await page.locator('#team-chat-preview').getAttribute('aria-checked'),'true');
    if(process.env.CHAT_CAPTURE)await page.screenshot({path:process.env.CHAT_CAPTURE.replace('.png','-settings.png')});
    await page.locator('#team-chat-preview').click();
    assert.equal(await page.locator('#team-chat-preview').getAttribute('aria-checked'),'false');
    await page.locator('#settings-close').click();
    await chat.getByRole('button',{name:'Закрыть',exact:true}).click();
    assert.equal(await page.locator('#team-chat-open').isVisible(),true);
    await checkSidebar();
    assert.equal(await entryButton.getAttribute('aria-expanded'),'false');
    const beforeBatch=await sounds();
    latest={...latest,seq:4,text:'Скрытый текст'};
    await page.waitForFunction(()=>document.querySelector('.am-team-badge').textContent==='+2');
    assert.equal(await menuCount(),2);
    assert.equal(await sounds(),beforeBatch+1);
    assert.doesNotMatch(await notice.innerText(),/Скрытый/);
    await page.setViewportSize({width:700,height:600});
    await page.evaluate(()=>document.documentElement.dataset.theme='dark');
    await notice.click();
    await chat.locator('[data-seq="4"]').waitFor();
    assert.ok(await chat.evaluate(n=>n.scrollWidth===n.clientWidth));
    await page.waitForFunction(()=>document.querySelector('.am-team-badge').hidden);
    await chat.getByRole('button',{name:'Настройки чата'}).click();
    await page.locator('#team-chat-alerts').click();
    await page.locator('#team-chat-sound').click();
    assert.equal(await page.locator('#team-chat-sound').getAttribute('aria-checked'),'false');
    await page.locator('#settings-close').click();
    assert.equal(await chat.getByRole('tablist').count(),0);
    await openList();
    assert.equal(await chat.getByRole('tablist').count(),0);
    assert.equal(await chat.locator('.am-team-picker input').isVisible(),false);
    await channel('all').click();
    await chat.locator('header h3',{hasText:'Команда «Студия»'}).waitFor();
    await switchChannel('team-coordinators');
    await chat.locator('article[data-seq="12"]',{hasText:'Согласуем общий коммит?'}).waitFor();
    assert.equal(await chat.locator('article[data-seq="12"] .am-meta-author').innerText(),'Координатор Радио');
    assert.equal(await chat.locator('article[data-seq="12"] .am-team-addressee').innerText(),'Координатор Работа');
    await input.pressSequentially('@');
    assert.equal(await input.inputValue(),'@Работа');
    assert.equal(await input.evaluate(node=>node.value.slice(node.selectionStart,node.selectionEnd)),'Работа');
    assert.equal(await chat.locator('.am-team-composer [role=listbox]').count(),0);
    await input.press('ArrowDown');
    assert.equal(await input.inputValue(),'@Радио');
    await input.pressSequentially('Ра');
    assert.equal(await input.inputValue(),'@Радио');
    assert.equal(await input.evaluate(node=>node.value.slice(node.selectionStart,node.selectionEnd)),'дио');
    await input.press('Tab');
    assert.equal(await input.inputValue(),'@Радио ');
    await input.pressSequentially('Готов к проверке.');
    await input.press('Enter');
    await page.waitForFunction(()=>document.querySelector('#team-chat textarea').value==='');
    assert.equal(sent.at(-1).room,'team-coordinators');
    assert.equal(sent.at(-1).mention,'c:team-radio');
    await switchChannel('all');
    await chat.getByRole('button',{name:'Закрыть',exact:true}).click();
    const muted=await sounds();
    latest={...latest,seq:5};
    await badge.waitFor();
    assert.equal(await sounds(),muted);
    assert.equal(await menuCount(),1);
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
    assert.equal(await menuCount(),0);
    assert.equal(await notice.count(),0);
    await page.locator('#team-chat-open').click();
    await chat.locator('[data-seq="6"]').waitFor();
    await openList();
    extra=[{id:'one',name:'Котёл',people:['a','b'],unread:2},
      {id:'two',name:'Радио с очень длинным названием для проверки переноса',people:['a','b'],unread:4}];
    latest={...latest,seq:7};
    const picker=chat.locator('.am-team-picker');
    await picker.getByText('+4',{exact:true}).waitFor();
    assert.equal(read,6);
    assert.equal(await input.isVisible(),false);
    assert.equal(await picker.locator('.am-team-avatar,.am-team-symbol,button svg').count(),0);
    const labels=picker.locator('.am-team-channel > :first-child');
    assert.deepEqual(await labels.allTextContents(),['Администраторы','Координаторы','Администраторы','Координаторы','Воркеры']);
    const positions=await picker.locator('.am-team-project-name,.am-team-project-row > :first-child').evaluateAll(nodes=>nodes.map(node=>{
      const range=document.createRange();
      range.selectNodeContents(node);
      return range.getBoundingClientRect().left;
    }));
    assert(positions.every(x=>Math.abs(x-positions[0])<1),JSON.stringify(positions));
    const rects=await picker.locator('.am-team-unread').evaluateAll(nodes=>nodes.map(el=>{
      const r=el.getBoundingClientRect(),row=el.parentElement.getBoundingClientRect();
      return {right:r.right,offset:Math.abs(r.top+r.bottom-row.top-row.bottom)/2};
    }));
    assert.equal(rects.length,3);
    assert(rects.every(r=>r.right===rects[0].right&&r.offset<1));
    assert.equal(await picker.locator('.am-activity-chevron').count(),0);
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
    await chat.getByRole('button',{name:'Прикрепить файлы'}).click();
    await (await pick).setFiles(data);
    const previews=chat.locator('.am-attachment-preview');
    await previews.first().waitFor();
    assert.ok(await chat.locator('.am-compose-field').evaluate(n=>n.scrollWidth===n.clientWidth));
    await switchChannel('c:studio');
    await chat.locator('.am-coordinator-post').waitFor();
    assert.equal(await previews.count(),0);
    await switchChannel('studio');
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
    const chooseFile=page.waitForEvent('filechooser');
    await chat.getByRole('button',{name:'Прикрепить файлы'}).click();
    await (await chooseFile).setFiles({name:'handoff.txt',mimeType:'text/plain',buffer:Buffer.from('fixture notes')});
    await chat.locator('.am-attachment').getByText('handoff.txt',{exact:true}).waitFor();
    await input.press('Enter');
    const attachment=chat.locator('.mine .am-pictures').getByRole('button',{name:'handoff.txt'});
    await attachment.waitFor();
    assert.equal(sent.at(-1).images[0].name,'handoff.txt');
    assert.equal(Buffer.from(sent.at(-1).images[0].data,'base64').toString(),'fixture notes');
    const download=page.waitForEvent('download');
    await attachment.click();
    assert.equal((await download).suggestedFilename(),'handoff.txt');
    const replyTo=async selector=>{
      await chat.locator(selector).click({button:'right'});
      await page.getByRole('menuitem',{name:'Ответить',exact:true}).click();
      await chat.locator('.am-team-links .am-team-quote').waitFor();
    };
    const checkQuote=async quote=>{
      assert.deepEqual(await quote.evaluate(node=>{
        const s=getComputedStyle(node),line=getComputedStyle(node,'::before');
        return [s.overflow,parseFloat(line.borderRadius)>0,line.backgroundColor===getComputedStyle(node.querySelector('strong')).color,parseFloat(line.width)>0];
      }),['hidden',true,true,true]);
    };
    await replyTo('article[data-seq="7"]');
    await checkQuote(chat.locator('.am-team-links .am-team-quote'));
    await input.fill('Спасибо');await input.press('Enter');
    await chat.locator('article.mine .am-team-quote').waitFor();
    await checkQuote(chat.locator('article.mine .am-team-quote'));
    assert.equal(sent.at(-1).replyTo,7);
    assert.equal(sent.at(-1).mention,undefined);
    await chat.locator('article.mine .am-team-quote').click();
    await chat.locator('article[data-seq="7"].highlight').waitFor();
    await switchChannel('c:studio');
    await chat.locator('.am-coordinator-post').waitFor();
    const controls=await chat.locator('.am-compose-field > button svg,.am-compose-field textarea').evaluateAll(nodes=>nodes.map(node=>{
      const r=node.getBoundingClientRect();return r.top+r.height/2;
    }));
    assert.equal(controls.length,4);
    assert.equal(await input.evaluate(n=>getComputedStyle(n).paddingLeft),'0px');
    assert.ok(Math.max(...controls)-Math.min(...controls)<1,'attachment, one-line input, microphone and send share their center');
    await input.fill('');
    await input.pressSequentially('@Коо');
    assert.equal(await input.inputValue(),'@Координатор Работа');
    await input.press('Enter');
    assert.equal(await input.inputValue(),'@Координатор Работа ');
    await input.pressSequentially('Проверьте сборку');
    await switchChannel('studio');
    await chat.locator('article[data-seq="7"]').waitFor();
    assert.doesNotMatch(await input.inputValue(),/@Координатор/);
    await switchChannel('c:studio');
    assert.equal(await input.inputValue(),'@Координатор Работа Проверьте сборку');
    await input.press('Enter');
    await chat.locator('article.mine .am-team-tag').waitFor();
    assert.equal(sent.at(-1).mention,'c:b');
    assert.equal(sent.at(-1).text,'Проверьте сборку');
    await input.pressSequentially('@');
    await input.press('Escape');
    assert.equal(await input.inputValue(),'');
    await replyTo('article[data-seq="8"]');
    const recipient=chat.locator('.am-team-address .am-team-tag');
    assert.equal(await recipient.innerText(),'@Координатор Работа');
    await chat.getByRole('button',{name:'Отменить ответ'}).click();
    assert.equal(await recipient.count(),0);
    await input.pressSequentially('@');
    await input.press('ArrowRight');
    assert.equal(await input.inputValue(),'@Координатор Работа ');
    await input.press('ControlOrMeta+a');
    await input.press('Backspace');
    assert.equal(await input.inputValue(),'');
    await replyTo('article[data-seq="8"]');
    await input.fill('Спасибо за ответ');await input.press('Enter');
    await chat.locator('article.mine .am-team-quote').waitFor();
    assert.equal(sent.at(-1).replyTo,8);
    assert.equal(sent.at(-1).mention,'c:b');
    projects=[{name:'Локальная копия',key:'local'}];
    extra.push({id:'invite',name:'Игра',invited:true});
    await openList();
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
    assert.ok(await feed.evaluate(n=>{
      const r=n.getBoundingClientRect(),panel=n.closest('.am-team-chat');
      return n.scrollHeight>n.clientHeight &&
        Math.abs(r.right-panel.getBoundingClientRect().right+panel.clientLeft)<1 &&
        document.elementFromPoint(r.right-2,r.y+r.height/2)===n;
    }),'long history exposes its scrollbar at the panel edge');
    const latestButton=chat.getByRole('button',{name:'К последним сообщениям'});
    assert.ok(await latestButton.evaluate(b=>{
      const rect=b.getBoundingClientRect(),thread=b.parentElement;
      return b.querySelector('svg').outerHTML===document.querySelector('#to-bottom svg').outerHTML &&
        rect.width===rect.height && rect.top>=thread.querySelector('.am-team-feed').getBoundingClientRect().bottom &&
        rect.bottom<=thread.querySelector('.am-team-composer').getBoundingClientRect().top;
    }),'the compact task arrow sits between the conversation and composer');
    if(process.env.CHAT_CAPTURE)await chat.screenshot({path:process.env.CHAT_CAPTURE.replace('.png','-scrollbar.png')});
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
    const previousCursor=cursor;
    await chat.getByRole('button',{name:'Закрыть',exact:true}).click();
    await page.waitForFunction(()=>document.querySelector('.am-team-badge').textContent==='+99…');
    await page.locator('#team-chat-open').click();
    await feed.locator('[data-seq="'+(previousCursor+1)+'"].highlight').waitFor();
    assert.equal(pages.at(-1).fromUnread,true,'reopening paused scrollback fetches the first unread page');
    await chat.getByRole('button',{name:'К последним сообщениям'}).click();
    await feed.locator('[data-seq="10000"]').waitFor();
    assert.equal(await feed.locator('article').count(),40);
    // After the hidden badge poll observes a different audience, the old
    // history must stay unavailable until the new page arrives.
    await page.waitForFunction(()=>document.querySelector('.am-team-badge').textContent==='+0');
    assert.equal(cursor,10000);
    await latestButton.waitFor({state:'hidden'});
    const fetchedPages=pages.length;
    await feed.evaluate(n=>{n.scrollTop-=180;});
    await latestButton.click();
    await latestButton.waitFor({state:'hidden'});
    assert.equal(pages.length,fetchedPages,'returning to loaded messages requires no fetch');
    extra.at(-1).audience='changed';
    let releaseChanged;
    changedHistory=new Promise(resolve=>{releaseChanged=resolve;});
    await chat.getByRole('button',{name:'Закрыть',exact:true}).click();
    // Only the changed audience carries one unread post. Wait for the UI
    // to apply that snapshot, not just for WebKit to receive its bytes.
    await page.waitForFunction(()=>document.querySelector('.am-team-badge').textContent==='+1');
    await page.locator('#team-chat-open').click();
    await feed.locator('.am-archive-loading').waitFor();
    assert.equal(await feed.locator('article').count(),0);
    releaseChanged();
    await feed.locator('[data-seq="10001"]').waitFor();
    // A reload can interrupt a pending chat poll in WebKit. Close the old
    // context before changing the fixture, keeping every page error fatal.
    await page.close();
    // A watch must work for badges and for an open conversation. Keep the
    // old fixture above unversioned to exercise fallback with older peers.
    {
      let revision=0,through=0,interrupt=true,offline=false,releaseEmpty;
      const emptyHistory=new Promise(resolve=>{releaseEmpty=resolve;});
      const calls=[],waiters=[];
      events=async(q,send)=>{
        calls.push(q.action);
        if(q.action==='watch'){
          assert.equal(q.op,'cursor-'+revision);
          assert.equal(q.room,undefined);
          const state=await new Promise(resolve=>waiters.push(resolve));
          return send({ok:true,result:{state}});
        }
        // Start offline with the panel closed and no previous directory.
        if(calls.length===1&&q.action==='state')return send({ok:false,error:'offline'});
        // Lose the first directory response after a hidden watch wakes.
        if(interrupt&&revision===1&&q.action==='state'){
          interrupt=false;
          return send({ok:false,error:'offline'});
        }
        if(offline&&q.action==='history'){
          if(q.room==='empty')await emptyHistory;
          return send({ok:false,error:'offline'});
        }
        if(q.action==='read')through=q.read;
        const posts=Array.from({length:revision},(_,i)=>({room:'all',seq:i+1,text:'Event '+(i+1),name:'Анна',author:'b',at:1700000000+i}));
        const unread=revision-through;
        return send({ok:true,result:{state:'active',self:'a',scope:'fixture',team:'Студия',device:'device-a',
          people:[{id:'a',name:'Алексей'},{id:'b',name:'Анна'}],eventCursor:'cursor-'+revision,
          rooms:[{id:'all',people:['a','b'],audience:'everyone',read:through,unread,latest:unread?posts.at(-1):undefined},
            {id:'empty',name:'Проект',people:['a','b'],audience:'project',unread:0}],
          room:q.room,posts:q.action==='history'?posts:undefined}});
      };
      const live=await openFixture();
      const push=async()=>{
        for(let i=0;i<100&&!waiters.length;i++)await live.waitForTimeout(20);
        assert.equal(waiters.length,1,'expected one active chat watch');
        revision++;
        waiters.shift()('changed');
      };
      await push();
      assert.deepEqual(calls.slice(0,3),['state','state','watch']);
      await live.locator('.am-team-badge').waitFor({timeout:2000});
      assert.equal(interrupt,false,'missed the offline state');
      assert.equal(through,0);
      assert.equal(calls.includes('history'),false);
      // The hidden watch is superseded by opening the drawer.
      await live.locator('#team-chat-open').click();
      await live.locator('.am-team-feed [data-seq="1"]').waitFor();
      await live.waitForTimeout(3250);
      assert.equal(calls.filter(a=>a==='history').length,1,'idle chat fetched history on a timer');
      assert.equal(waiters.length,2);
      waiters.shift()('timeout');
      const started=Date.now();
      await push();
      await live.locator('.am-team-feed [data-seq="2"]').waitFor({timeout:2000});
      console.log(engine,'chat event to visible post',Date.now()-started,'ms');
      await push();
      await live.locator('.am-team-feed [data-seq="3"]').waitFor({timeout:2000});
      assert.equal(await live.locator('.am-team-feed article').count(),3);
      offline=true;
      await push();
      const connection=live.locator('.am-team-connection');
      await connection.waitFor();
      assert.equal(await connection.innerText(),'Нет связи');
      const rail=await live.locator('#team-chat-list').boundingBox();
      const notice=await connection.boundingBox();
      assert.ok(rail.width>0&&notice.x>=rail.x+rail.width,'offline status crossed the list');
      assert.ok(await live.locator('.am-team-feed [data-seq="3"]').isVisible());
      // A retry without cached messages must not add a spinner over the status.
      await live.locator('#team-chat-list [data-room="empty"]').click();
      await live.waitForTimeout(300);
      assert.ok(await connection.isVisible());
      assert.equal(await live.locator('.am-team-feed').evaluate(e=>e.childElementCount),0);
      releaseEmpty();
      await live.locator('#team-chat-list [data-room="all"]').click();
      await live.setViewportSize({width:480,height:550});
      await live.locator('#team-chat-list').waitFor({state:'hidden'});
      assert.ok(await connection.isVisible());
      assert.equal(await live.locator('.am-team-feed .am-archive-loading').count(),0);
      offline=false;
      await live.locator('.am-team-feed [data-seq="4"]').waitFor({timeout:2500});
      assert.ok(await connection.isHidden());
      await live.close();
      for(const finish of waiters)finish('timeout');
      events=null;
    }
    // A worker broadcast only updates the counter. A direct reply in a
    // batch gets the banner and sound even if another post follows it.
    {
      let revision=0,wake;
      const workerPost=seq=>({room:'w:work',seq,text:'Worker '+seq,author:'w:editor',name:'Codex',at:1700000000});
      events=async(q,send)=>{
        if(q.action==='watch'){
          const state=await new Promise(resolve=>{wake=resolve;});
          return send({ok:true,result:{state}});
        }
        const workers={id:'w:work',people:['a','w:editor'],audience:'workers',unread:revision,
          latest:revision?workerPost(revision):undefined,direct:revision>=3?workerPost(2):undefined};
        return send({ok:true,result:{state:'active',self:'a',scope:'fixture',team:'Студия',device:'device-a',
          people:[{id:'a',name:'Алексей'},{id:'w:editor',name:'Codex'}],eventCursor:'cursor-'+revision,
          rooms:[{id:'all',people:['a'],unread:0},{id:'work',name:'Проект',people:['a'],unread:0,
            board:{id:'c:work',people:['a'],unread:0},workers}]}});
      };
      const live=await openFixture();
      const push=async n=>{
        for(let i=0;i<100&&!wake;i++)await live.waitForTimeout(20);
        assert.ok(wake);revision=n;wake('changed');wake=null;
        await live.waitForFunction(count=>window.menuCounts.at(-1)===count,n);
      };
      await push(1);
      const banner=live.locator('[data-key^="team-chat-"] .am-notice-body');
      assert.equal(await banner.count(),0);
      assert.equal(await live.evaluate(()=>window.chatSounds.length),0);
      await push(3);
      await banner.waitFor();
      assert.match(await banner.innerText(),/Worker 2/);
      assert.equal(await live.evaluate(()=>window.chatSounds.length),1);
      await push(4);
      assert.equal(await live.evaluate(()=>window.chatSounds.length),1);
      await live.close();wake?.('timeout');events=null;
    }
    for(entry of ['team','empty','solo','paired','archive','linked']){
      opened=selected=false;actions.length=0;
      const page=await openFixture();
      const chat=page.locator('#team-chat'),input=chat.locator('textarea');
      assert.equal(await chat.locator('.am-dictation-button').count(),0);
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
        assert.equal(await chat.getByRole('tab').count(),0);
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
          assert.equal(await chat.locator('.am-meta-author').innerText(),'Координатор Котёл');
          if(entry!=='solo')assert(!actions.includes('open_project'));
          if(entry==='archive'){
            assert(await input.isHidden());
            await capture('archive-thread');
            await page.close();
            continue;
          }
          if(entry==='solo'){
            await chat.getByRole('button',{name:'Все проекты'}).click();
            await chat.locator('[data-room="w:work"]').click();
            await chat.getByText('Непрочитанное в старой сессии.',{exact:true}).waitFor();
            await chat.locator('header').getByRole('button',{name:'Назад',exact:true}).click();
            await chat.locator('#team-chat-members').click();
            const online=chat.getByRole('region',{name:'Онлайн',exact:true});
            const offline=chat.getByRole('region',{name:'Офлайн',exact:true});
            const history=offline.getByRole('button',{name:'История Проверка ассетов'});
            await history.waitFor();
            assert.deepEqual(await chat.locator('.am-team-roster-heading').allTextContents(),['Онлайн','Офлайн','Статус неизвестен']);
            assert.match(await online.getByRole('button',{name:'Переписка Импорт ассетов'}).getAttribute('title'),/только эта сессия/);
            assert.equal(await offline.locator('.am-team-session').count(),21);
            assert.equal(await offline.getByText('Сессия 20',{exact:true}).count(),0);
            const oldest=offline.locator('.am-team-session').filter({hasText:'Сессия 23'});
            assert.equal(await oldest.locator('.am-team-unread').innerText(),'+2');
            assert(await chat.locator('.am-team-roster').evaluate(n=>n.scrollHeight>n.clientHeight));
            if(process.env.CHAT_ENTRY_CAPTURE)await capture('presence-roster');
            const showMore=offline.getByRole('button',{name:'Показать ещё',exact:true});
            await showMore.click();
            await offline.getByText('Сессия 22',{exact:true}).waitFor();
            assert.equal(await offline.locator('.am-team-session').count(),24);
            assert.deepEqual(archiveRequests.filter(n=>n>0),legacyArchive?[]:[20]);
            assert.equal(await showMore.count(),0);
            oldUnread=0;
            await history.click();
            await chat.getByText('Проверка завершена.',{exact:true}).waitFor();
            await chat.locator('header').getByRole('button',{name:'Назад',exact:true}).click();
            await chat.locator('article[data-seq="3"]').waitFor();
            await chat.locator('#team-chat-members').click();
            assert.equal(await chat.getByRole('button',{name:'Скопировать настройки MCP'}).count(),0);
            await chat.locator('header').getByRole('button',{name:'Настройки чата'}).click();
            const settings=page.locator('#settings-dialog');
            await Promise.all([
              page.waitForResponse(r=>r.url().endsWith('/api/team-chat')&&r.request().postDataJSON().action==='session_config'),
              settings.getByRole('button',{name:'Скопировать настройки MCP'}).click(),
            ]);
            assert(actions.includes('session_config'));
            await settings.locator('#settings-close').click();
            await chat.getByRole('button',{name:'Переписка Импорт ассетов'}).click();
            await chat.getByText('Кто сегодня меняет импорт?').waitFor();
            await input.fill('Можно менять импорт.');
            await input.press('Enter');
            await page.waitForFunction(()=>document.querySelector('#team-chat textarea').value==='');
            assert.equal(sent.at(-1).room,'s:session');
            await capture('administrator-session');
            await chat.locator('header').getByRole('button',{name:'Назад',exact:true}).click();
            await chat.locator('article[data-seq="3"]').waitFor();
            await chat.getByRole('button',{name:'Все проекты'}).click();
            await chat.locator('[data-room="c:work"]').click();
            await chat.getByText('Сборка готова.').waitFor();
          }
          await capture('coordinator');
          await input.fill('Спасибо!');
          await input.press('Enter');
          await page.waitForFunction(()=>document.querySelector('#team-chat textarea').value==='');
          assert.equal(sent.at(-1).room,'c:work');
          await chat.getByRole('button',{name:'Все проекты'}).click();
          if(entry==='solo'){
            await chat.locator('[data-room="w:work"]').click();
            const fromWorker=chat.locator('article[data-seq="3"]');
            await fromWorker.locator('.am-message-content',{hasText:'Проверяю сборку.'}).waitFor();
            assert.equal(await chat.locator('article[data-seq="2"] .am-meta-author').innerText(),'ПК-3, Codex');
            const fromCoordinator=chat.locator('article[data-seq="4"]');
            assert.equal(await fromWorker.locator('.am-meta-author').innerText(),'MacBook, Codex Sol 6.2 Med');
            assert.equal(await fromCoordinator.locator('.am-meta-author').innerText(),'Координатор Котёл');
            assert.equal(await fromWorker.locator('.am-team-addressee').innerText(),'Координатор Котёл');
            assert.equal(await fromCoordinator.locator('.am-team-addressee').count(),0);
            assert.equal(await fromCoordinator.locator('.am-team-quote strong').innerText(),'MacBook, Codex Sol 6.2 Med');
            assert.equal(await fromCoordinator.locator('.am-team-quote span').innerText(),'Проверяю сборку.');
            const authorStyles=await chat.locator('.am-team-feed article .am-meta-author').evaluateAll(nodes=>
              nodes.map(node=>{const style=getComputedStyle(node);return [style.color,style.fontWeight];}));
            await checkAvatarAlignment(chat);
            await checkReplySpacing(chat);
            assert.equal(authorStyles.length,3);
            assert.notEqual(authorStyles[1][0],authorStyles[2][0]);
            assert.equal(new Set(authorStyles.map(([,weight])=>weight)).size,1);
            await input.pressSequentially('@Cod');
            assert.equal(await input.inputValue(),'@MacBook, Codex Sol 6.2 Med');
            await input.press('Space');
            await input.pressSequentially('Кто меняет настройки сборки?');
            await input.press('Enter');
            await page.waitForFunction(()=>document.querySelector('#team-chat textarea').value==='');
            assert.equal(sent.at(-1).room,'w:work');
            assert.equal(sent.at(-1).mention,'w:editor');
            await chat.locator('#team-chat-members').click();
            const workerRow=chat.getByRole('button',{name:/MacBook, Codex Sol 6.2 Med.*Воркер/});
            assert.equal(await workerRow.locator('.am-team-task-title').textContent(),workerTaskTitle);
            assert.equal(await workerRow.getAttribute('data-tooltip'),workerTaskTitle);
            await workerRow.click();
            assert.equal(await input.inputValue(),'@MacBook, Codex Sol 6.2 Med ');
            assert.equal(await input.evaluate(node=>document.activeElement===node),true);
            await input.pressSequentially('Проверьте импортер.');
            await input.press('Enter');
            await page.waitForFunction(()=>document.querySelector('#team-chat textarea').value==='');
            assert.equal(sent.at(-1).room,'w:work');
            assert.equal(sent.at(-1).mention,'w:editor');
            assert.equal(sent.at(-1).text,'Проверьте импортер.');
            await capture('workers');
            const workerLink=fromWorker.getByRole('button',{name:'MacBook, Codex Sol 6.2 Med'});
            const tooltip=page.locator('.am-button-tooltip:popover-open');
            assert(!actions.includes('worker_task'),'rendering chat does not make per-worker task requests');
            await workerLink.hover();
            await tooltip.getByText(workerTaskTitle,{exact:true}).waitFor();
            assert.equal(await workerLink.getAttribute('aria-description'),workerTaskTitle);
            assert(await chat.isVisible(),'hover keeps the conversation open');
            if(process.env.CHAT_ENTRY_CAPTURE)await page.screenshot({path:process.env.CHAT_ENTRY_CAPTURE+'-worker-tooltip.png'});
            await page.mouse.move(10,300);
            await tooltip.waitFor({state:'hidden'});
            await fromWorker.focus();
            await page.keyboard.press(engine==='webkit'?'Alt+Tab':'Tab');
            assert(await workerLink.evaluate(link=>document.activeElement===link));
            await tooltip.getByText(workerTaskTitle,{exact:true}).waitFor();
            const clicked=page.waitForRequest(r=>r.url().endsWith('/api/team-chat')&&r.postDataJSON().action==='worker_task');
            await workerLink.click();
            const link=(await clicked).postDataJSON();
            assert.equal(link.room,'w:work');assert.equal(link.target,'w:editor');
            await chat.waitFor({state:'hidden'});
            const taskRow=page.locator('#machines .am-sidebar-task').filter({hasText:'Проверить сборку редактора'});
            await taskRow.click({button:'right'});
            const menu=page.locator('#device-menu');
            assert.equal(await menu.getByRole('menuitem').first().innerText(),'Написать в чат');
            if(process.env.CHAT_ENTRY_CAPTURE)await menu.screenshot({path:process.env.CHAT_ENTRY_CAPTURE+'-task-menu.png'});
            await menu.getByRole('menuitem',{name:'Написать в чат'}).click();
            await page.waitForFunction(()=>document.querySelector('#team-chat textarea').value==='@MacBook, Codex Sol 6.2 Med ');
            assert.equal(await input.evaluate(node=>document.activeElement===node),true);
            await capture('addressed-worker');
          }else{
            await row.waitFor();
          }
        }
      }
      assert.equal(actions.filter(a=>a==='open').length,1);
      assert(!actions.includes('request_link'));
      await page.close();
    }
    entry=undefined;
    {
      let through=0;
      const session='s:review';
      const messages=Array.from({length:3},(_,i)=>({
        seq:i+1,author:session,name:'MacBook, Codex',at:1700000000,
        text:('Результат проверки '+(i+1)+'\n').repeat(12).trimEnd()
      }));
      events=(q,send)=>{
        const history=q.action==='history'&&q.room===session;
        if(q.action==='read'){
          assert.equal(q.room,session);
          through=Math.max(through,q.read);
        }
        return send({ok:true,result:{state:'active',self:'a',scope:'review',team:'Студия',room:q.room,
          people:[{id:'a',name:'Алексей'}],rooms:[
            {id:'all',people:['a'],audience:'team',unread:0},
            {id:'review',name:'Проверка',people:['a'],audience:'project',unread:0,
              board:{id:'c:review',people:['a'],audience:'board',unread:0,
                sessions:[{id:session,name:'Сборка',audience:session,unread:3-through,latestSeq:3}]},
              workers:{id:'w:review',people:['a'],audience:'workers',unread:0}}
          ],posts:history?messages:[],firstUnread:history&&q.fromUnread&&through<3?through+1:undefined}});
      };
      const page=await openFixture();
      const entry=page.locator('#team-chat-open');
      await entry.getByText('+3').waitFor();
      await entry.click();
      const chat=page.locator('#team-chat'),feed=chat.locator('.am-team-feed');
      await feed.getByText('Новые сообщения',{exact:true}).waitFor();
      await feed.locator('article[data-seq="1"].highlight').waitFor();
      const layout=await feed.evaluate(node=>{
        const [first,second]=node.querySelectorAll('.am-team-post');
        const boundary=node.querySelector('.am-team-first-unread');
        return {boundary:boundary.getBoundingClientRect().top,node:node.getBoundingClientRect().top,
          gap:second.getBoundingClientRect().top-first.querySelector('footer').getBoundingClientRect().bottom};
      });
      assert.ok(Math.abs(layout.boundary-layout.node)<=1,'the unread boundary is visible at the top');
      assert.ok(Math.abs(layout.gap-24)<=1,'the next message is 24 px below the timestamp');
      await entry.getByText('+2').waitFor({state:'attached'});
      assert.equal(through,1,'only the first visible message is acknowledged');
      await chat.getByRole('button',{name:'К последним сообщениям'}).click();
      await page.waitForFunction(()=>document.querySelector('.am-team-badge').hidden);
      assert.equal(through,3);
      await page.close();
    }
    assert.deepEqual(errors,[]);
    console.log(engine,'team chat OK');
  }finally{await browser.close();}
})().catch(err=>{console.error(err);process.exitCode=1;});
