// Exercises compact chat work with a fictional worker feed.
const {strict: assert} = require('node:assert');
const fs = require('node:fs/promises');
const path = require('node:path');
const playwright = require(process.env.PLAYWRIGHT_MODULE || 'playwright');
const assets = path.resolve(__dirname, '../internal/localui/assets');

(async () => {
  const browser = await playwright[process.env.BROWSER_ENGINE || 'chromium'].launch();
  try {
    const context = await browser.newContext({viewport:{width:1060,height:760}});
    const page = await context.newPage();
    page.setDefaultTimeout(8000);
    const browserErrors = [];
    page.on('pageerror', error => browserErrors.push(error.message));
    const now = Date.now(), at = seconds => new Date(now - 30000 + seconds * 1000).toISOString();
    const task = {id:'chat-work', project:'Fixture', title:'Check chat work', agent:'codex',
      state:'running', created_at:at(0), started_at:at(1), updated_at:at(1)};
    const other = {...task,id:'other-work',title:'Second chat',state:'done',finished_at:at(2),updated_at:at(2)};
    const item = (kind, seconds, fields) => ({kind, at:at(seconds), run:1, ...fields});
    const report = item('report',2,{text:'Earlier result.',verified:true});
    const items = [item('task',0,{author:'owner',text:'Check the commands.'})];
    let chatFeed = {task,items};
    const openCommand = (title, text, description) => item('command_start',5,{title,text,description});
    const finish = (title, text, seconds) => item('command_end',seconds,{title,text});
    const plan = (status, seconds) => item('tool',seconds,{title:'work_plan',
      text:JSON.stringify([{text:'Проверить два шага',status}])});
    const preferenceWrites = [];
    await page.exposeFunction('saveWorkPreference', value => { preferenceWrites.push(value); });
    await page.addInitScript(() => {
      window.messengerPreferences = {'kotel-chat-work-display':'stages'};
      localStorage.setItem('kotel-chat-work-display','detailed');
      window.webkit = {messageHandlers:{windowPreference:{postMessage:message=>window.saveWorkPreference(message)}}};
    });
    const remoteWorker={id:'fixture-worker',name:'Fixture Mac'};
    await context.route('**/*', async route => {
      const url = new URL(route.request().url());
      if (['/api/window','/api/project-activity'].includes(url.pathname)) return route.fulfill({json:{
        projects:[{name:'Fixture',folder:'/fictional'}], project:'Fixture', folder:'/fictional',
        agents:[{agent:'codex'},{agent:'local',models:['la-one','la-two']}], computer_name:'Fixture Mac', tasks_enabled:true, tasks:[chatFeed.task,other], shared:[],
      }});
      if (url.pathname==='/api/task') return route.fulfill({json:url.searchParams.get('id')===task.id
        ? chatFeed : {task:other,items:[item('task',0,{author:'owner',text:other.title}),item('tool',1,{title:'Read',text:'README.md'}),report]}});
      if (url.pathname==='/api/client-info') return route.fulfill({json:{client:'running'}});
      if (url.pathname==='/api/server') return route.fulfill({json:{host:{running:false},member:{connected:true,device_id:'fixture-self'},peers:[remoteWorker],updates:[]}});
      if (url.pathname.startsWith('/api/')) return route.fulfill({json:{ok:true}});
      const filename = ['/','/task-pane'].includes(url.pathname) ? 'index.html' : url.pathname.slice(1);
      if (!['index.html','window-state.js','model-catalog.js','local-activity.js','app.js','app.css','i18n.js','file-viewer.js','file-viewer.css'].includes(filename))
        return route.fulfill({status:404,body:''});
      let body = await fs.readFile(path.join(assets,filename),'utf8');
      if (filename==='index.html') body=body.replace('id="am-concept"','id="am-concept" class="am-task-sidebar-preview"');
      return route.fulfill({body,contentType:filename.endsWith('.js')?'text/javascript':filename.endsWith('.css')?'text/css':'text/html'});
    });
    // Each desktop boot reads update progress once. Let the fixture finish
    // that request before another navigation can abort it under WebKit.
    async function loadFixture(reload) {
      const reading = page.waitForResponse(r => r.url() === 'https://messenger.test/api/update-progress');
      const [response] = await Promise.all([reading, reload ? page.reload() : page.goto('https://messenger.test/#fixture')]);
      assert.equal(response.status(), 200);
      assert.equal(await response.finished(), null);
    }
    const thread = page.locator('#thread');
    // A counter sample with an unchanged cursor should not reconstruct
    // paragraphs from a long live transcript.
    const historyRows=Array.from({length:80},(_,i)=>item('text',2,{author:'worker',text:'Row '+i+' with `code`.'}));
    const longRows=[items[0],...historyRows];
    chatFeed={task,items:longRows,cursor:'long'};
    await loadFixture(false);
    await thread.getByText('Row 79',{exact:false}).last().waitFor();
    await page.evaluate(()=>{
      const create=document.createElement.bind(document);
      window.paragraphs=[];
      document.createElement=(tag,...args)=>{
        const node=create(tag,...args);
        if(tag==='p')window.paragraphs.push(node);
        return node;
      };
    });
    chatFeed={task:{...task,telemetry:{tokens_per_sec:35}},items:[],append_from:longRows.length,cursor:'long'};
    await page.evaluate(()=>window.messengerRefresh());
    await page.locator('#answer-token-speed').filter({hasText:'35.0 tok/s'}).waitFor();
    assert.equal(await page.evaluate(()=>window.paragraphs.filter(p=>p.textContent.includes('Row ')).length),0);
    assert.ok(await thread.getByText('Row 79',{exact:false}).last().isVisible());
    const questionText = 'Which file should I update?';
    const otherQuestion = 'Which file should I read?';
    const progress = 'I checked the project folder.';
    const oldReply = 'The folder is ready.';
    const questionItem = (kind, seconds, fields) => item(kind,seconds,{author:'worker',...fields});
    const questionItems = [
      items[0],
      questionItem('text',2,{title:'commentary',text:questionText}),
      questionItem('report',3,{text:oldReply,verified:true}),
      item('answer',4,{run:2,author:'owner',text:'Check the config.'}),
      questionItem('text_delta',5,{run:2,text:otherQuestion}),
      questionItem('question',6,{run:2,text:'Which folder should I read?',verified:true,audience:'owner'}),
      item('answer',7,{run:3,author:'owner',text:'Use the project folder.'}),
      questionItem('text_delta',8,{run:3,text:'Which file '}),
      questionItem('text_delta',9,{run:3,text:'should I update?'}),
    ];
    chatFeed = {task:{...task,keep_open:true,updated_at:at(9)},items:questionItems};
    await loadFixture(false);
    const questionCopies = thread.getByText(questionText,{exact:true});
    await questionCopies.last().waitFor();
    assert.equal(await questionCopies.count(),2,'the public text and the earlier run are both visible');
    questionItems.push(
      questionItem('text',10,{run:3,title:'final_answer',text:questionText}),
      questionItem('text',11,{run:3,title:'commentary',text:progress}),
      questionItem('question',12,{run:3,text:questionText,verified:false,state:'running',audience:'owner'}),
    );
    chatFeed.task = {...chatFeed.task,updated_at:at(12)};
    await page.evaluate(()=>window.messengerRefresh());
    await thread.locator('.am-disposition').getByText(questionText,{exact:true}).waitFor();
    const failedPublication = thread.getByText('Не опубликовано: запуск не прошёл проверку',{exact:true});
    assert.equal(await failedPublication.count(),0,'a recorded question may still be verified on normal exit');
    questionItems[questionItems.length-1]={...questionItems.at(-1),verified:true,state:'finished'};
    chatFeed.task = {...chatFeed.task,state:'waiting_owner',updated_at:at(12),waiting_since:at(12),
      owner_question:{id:'fixture-question',text:questionText}};
    const verifyQuestion = async () => {
      await thread.getByText('Ожидает ответа',{exact:true}).waitFor();
      // The state badge and the refreshed conversation arrive in separate responses.
      await questionCopies.nth(2).waitFor({state:'hidden'});
      assert.equal(await questionCopies.count(),2,'only the public copy from the same run is merged');
      for (const text of [otherQuestion,'Which folder should I read?',progress]) {
        assert.equal(await thread.getByText(text,{exact:true}).count(),1);
      }
      await page.locator('#answer-text').waitFor();
    };
    await page.evaluate(()=>window.messengerRefresh());
    await verifyQuestion();
    await loadFixture(true);
    await verifyQuestion();
    const waitingCaption = thread.getByText('Ожидает ответа',{exact:true});
    const questionCaption = thread.getByText('Вопрос вам',{exact:true});
    const color = locator => locator.evaluate(node=>getComputedStyle(node).color);
    for (const colorScheme of ['light','dark']) {
      await page.emulateMedia({colorScheme});
      const sidebarWait = page.locator('#machines .am-sidebar-task').filter({hasText:task.title});
      const waitingColor = await color(sidebarWait.getByText('Ждёт вас',{exact:true}));
      const waitTime = sidebarWait.locator('[data-elapsed-from]');
      assert.equal(await waitTime.getAttribute('data-elapsed-from'),at(12));
      assert.equal(await color(waitTime),waitingColor);
      assert.equal(await color(waitingCaption),waitingColor);
      assert.notEqual(await color(questionCaption.first()),waitingColor);
    }
    await page.emulateMedia({colorScheme:'light'});
    await page.locator('#answer-text').fill('Update config.json.');
    const answerRequest = page.waitForRequest(request=>new URL(request.url()).pathname==='/api/task-answer');
    await page.locator('#answer-send').click();
    const answer = (await answerRequest).postDataJSON();
    assert.equal(answer.question,'fixture-question');
    assert.equal(answer.text,'Update config.json.');
    questionItems.push(item('answer',13,{run:4,author:'owner',text:answer.text}));
    chatFeed.task = {...chatFeed.task,state:'running',updated_at:at(13),waiting_since:undefined,owner_question:undefined};
    await page.evaluate(()=>window.messengerRefresh());
    await thread.getByText(answer.text,{exact:true}).waitFor();
    assert.equal(await waitingCaption.count(),0);
    assert.equal(await questionCaption.count(),2);
    assert.equal(await color(questionCaption.last()),await color(questionCaption.first()));
    questionItems.push(questionItem('question',14,{run:4,text:'Failed publication fixture',verified:false,state:'failed',audience:'owner'}));
    chatFeed.task = {...chatFeed.task,state:'failed',updated_at:at(14)};
    await page.evaluate(()=>window.messengerRefresh());
    await failedPublication.waitFor();
    console.log('Owner question passed pending verification, confirmed publication and actual failure');

    // A normal reply to the owner can arrive over the network after a
    // clipped, unlabelled preview. Reuse that bubble and keep the composer.
    const clarification = 'Что именно проверить? ' + 'Подробности запроса. '.repeat(60).trim();
    const clipped = Array.from(clarification).slice(0,999).join('') + '…';
    const remoteChat = {...task,state:'done',keep_open:true,can_continue:true,remote:{name:'Ноутбук'},finished_at:at(17),updated_at:at(17)};
    const remoteItems = [
      {...items[0]},
      {...item('text',16,{author:'worker',text:clipped}),run:0},
      {...item('report',17,{author:'worker',text:clarification,verified:true}),run:0},
    ];
    chatFeed = {task:remoteChat,items:remoteItems};
    await loadFixture(true);
    await thread.getByText(clarification,{exact:true}).waitFor();
    assert.equal(await thread.getByText(clipped,{exact:true}).count(),0);
    assert.equal(await thread.getByText(clarification,{exact:true}).count(),1);
    assert.equal(await thread.locator('.am-status-outcome').count(),0);
    await page.locator('#answer-text').waitFor();

    const noReport = 'the worker ended without sending its report or a question through Messenger';
    remoteItems.splice(1,remoteItems.length,item('outcome',18,{state:'failed',text:noReport}));
    Object.assign(remoteChat,{state:'failed',updated_at:at(18),finished_at:at(18)});
    await page.evaluate(()=>window.messengerRefresh());
    await thread.getByText('Агент завершил ход, но Kotel не смог подтвердить ответ.',{exact:true}).waitFor();
    assert.equal(await thread.getByText(/Координатор может попросить/).count(),0);
    remoteItems[0].author='coordinator';
    remoteChat.updated_at=at(19);
    await page.evaluate(()=>window.messengerRefresh());
    await thread.getByText(/Координатор может попросить/).waitFor();
    chatFeed = {task,items};
    await loadFixture(true);
    console.log('Direct replies and coordinator failures passed');
    const history = thread.locator('.am-work-history');
    const openSettings = async () => {
      await page.locator('#settings-open').click();
    };
    await thread.getByText('Check the commands.',{exact:true}).waitFor();
    assert.equal(await thread.locator('.am-outgoing .am-meta').count(),0);
    await openSettings();
    await page.locator('#settings-dialog').waitFor();
    assert.equal(await page.locator('#settings-dialog').getByText('Ход работы в чате',{exact:true}).count(),0);
    await page.locator('#settings-close').click();
    items.push(plan('in_progress',2),
      openCommand('list','ls docs','list:docs'),finish('list','',6),
      openCommand('search','rg --files'),finish('search','',6),
      openCommand('read','head -20 README.md','read:README.md'),finish('read','',6),
      item('text',7,{title:'commentary',text:'Found the instructions.'}),
      openCommand('first','sleep 4'),openCommand('second','go test ./internal/localui','Проверка локального окна'),
      item('thinking_start',7,{title:'wait-thought'}),
      item('thinking_end',9,{title:'wait-thought'}));
    await thread.getByText('Выполняются 2 команды',{exact:true}).waitFor();
    assert.equal(await thread.locator('.am-message:not(.am-outgoing) .am-meta').count(),0);
    assert.equal(await thread.locator('.am-message:not(.am-outgoing) .am-message-body').evaluateAll(
      bodies=>bodies.every(body=>body.firstElementChild.matches('.am-message-content'))),true);
    const activeCaption=thread.locator('.am-activity-caption[role=status]');
    assert.equal(await activeCaption.count(),1);
    await page.emulateMedia({reducedMotion:'no-preference'});
    assert.deepEqual(await activeCaption.evaluate(label=>{
      const style=getComputedStyle(label);
      const oneTextNode=label.childNodes.length===1&&label.firstChild.nodeType===Node.TEXT_NODE;
      const noGeneratedText=['::before','::after'].every(pseudo=>
        ['none','normal'].includes(getComputedStyle(label,pseudo).content));
      return [oneTextNode,noGeneratedText,
        style.animationName,style.backgroundClip,label.getAnimations({subtree:true}).length,
        label.scrollWidth===label.clientWidth];
    }),[true,true,'am-activity-sweep','text',1,true]);
    assert.deepEqual(await activeCaption.evaluate(label=>{
      const [animation]=label.getAnimations();
      animation.pause();
      animation.currentTime=0;
      const start=getComputedStyle(label).backgroundPosition;
      animation.currentTime=1100;
      const passing=getComputedStyle(label).backgroundPosition;
      animation.currentTime=2400;
      const resting=getComputedStyle(label).backgroundPosition;
      animation.currentTime=3600;
      const restContinues=getComputedStyle(label).backgroundPosition===resting;
      animation.play();
      return [passing!==start,resting!==passing,restContinues];
    }),[true,true,true],'the highlight crosses the same label and rests between passes');
    assert.equal(await thread.getByText('Проверить два шага',{exact:true}).count(),0);
    await page.emulateMedia({reducedMotion:'reduce'});
    assert.deepEqual(await activeCaption.evaluate(label=>{
      const style=getComputedStyle(label);
      return [style.animationName,style.backgroundImage,style.webkitTextFillColor===style.color,
        label.getAnimations({subtree:true}).length];
    }),['none','none',true,0]);
    await page.emulateMedia({reducedMotion:'no-preference'});
    items.push(item('tool',9,{title:'kotel.wait'}),item('tool',9,{title:'kotel.wait'}));
    const waitHeading=thread.locator('.am-tool-group > summary').filter({hasText:/^Ожидание события$/});
    await waitHeading.waitFor();
    const waitGroup=waitHeading.locator('..');
    assert.equal(await waitGroup.evaluate(group=>group.open),false);

    const summary=history.locator(':scope > summary');
    const groups=thread.locator('.am-tool-group');
    const commandGroup=groups.nth(1);
    await waitHeading.click();
    await commandGroup.getByText('Выполнить команду sleep',{exact:true}).first().waitFor();
    const commandLabel=commandGroup.getByText('Выполнить команду sleep',{exact:true}).first().locator('..');
    const stroke=label=>label.locator('.am-activity-glyph').evaluate(icon=>getComputedStyle(icon).stroke);
    const groupLabel=commandGroup.locator(':scope > summary');
    const restingCommandStroke=await stroke(commandLabel);
    const restingGroupStroke=await stroke(groupLabel);
    await commandLabel.hover();
    assert.equal(await stroke(commandLabel),restingCommandStroke);
    await groupLabel.hover();
    assert.equal(await stroke(groupLabel),restingGroupStroke);
    const terminal='M6.6 5h10.8a3.1 3.1 0 0 1 3.1 3.1v7.8a3.1 3.1 0 0 1 -3.1 3.1h-10.8a3.1 3.1 0 0 1 -3.1 -3.1v-7.8a3.1 3.1 0 0 1 3.1 -3.1Z M3.8 9h16.4 M7.8 12.5l2 1.9-2 1.9m5.4 0h3.1';
    const icons=group=>group.locator('summary .am-activity-glyph path:first-child').evaluateAll(paths=>paths.map(path=>path.getAttribute('d')));
    const testIcon='M9 3.8h6m-4.6 0v6.1l-4.8 7.4c-.8 1.3.1 2.9 1.7 2.9h9.4c1.6 0 2.5-1.6 1.7-2.9l-4.8-7.4V3.8';
    const readIcon='M12 6c-1.5-1.4-4.3-2-7.3-1.3-.7.2-1.2.8-1.2 1.5v10.4c0 .9.8 1.6 1.7 1.4 2.9-.5 5.1.2 6.8 1.6 1.7-1.4 3.9-2.1 6.8-1.6.9.2 1.7-.5 1.7-1.4V6.2c0-.7-.5-1.3-1.2-1.5-3-.7-5.8-.1-7.3 1.3Zm0 0v13 M6.7 8.5h2.2';
    const [waitIcon,...commandIcons]=await icons(commandGroup);
    assert.deepEqual(commandIcons,[terminal,testIcon]);
    const folderIcon=await thread.evaluate(node=>Array.from(node.ownerDocument.getElementById('closed-folder-icon').content.querySelectorAll('path'),p=>p.getAttribute('d')).join(' '));
    assert.deepEqual(await icons(groups.first()),[readIcon,folderIcon,
      'M4.4 10.2a5.9 5.9 0 1 0 11.8 0a5.9 5.9 0 1 0 -11.8 0Z M14.8 14.5l4.6 4.4',
      readIcon]);
    await commandGroup.getByText('Думал 2с',{exact:true}).waitFor();
    assert.equal(await commandGroup.locator('.am-tool-group-steps').getByText('Ожидание события',{exact:true}).count(),2);
    await commandGroup.locator(':scope > summary').click();
    assert.equal(await thread.getByText('Думал 2с',{exact:true}).isVisible(),false);
    items.push(finish('first','',10),finish('second','failed',11),plan('completed',12),
      item('text',12,{title:'commentary',text:'Checking the remaining tools.'}),
      ...[
        ['Write','notes.md'],['Bash','python3 check.py'],['Поиск в интернете','build notes'],
        ['WebFetch','https://example.org/'],['Agent','Review the results'],['TodoWrite','[]'],
        ['notes.read_note',''],['CustomTool',''],['kotel.list_agents',''],['mcp__messenger__start_task',''],
      ].map(([title,text])=>item('tool',12,{title,text})),
      item('tool',12,{title:'context_compaction'}),
      item('text',13,{title:'final_answer',text:'Both commands finished.'}));
    await thread.getByText('Both commands finished.',{exact:true}).waitFor();
    assert.equal(await history.count(),1);
    assert.equal(await summary.innerText(),'Ход работы');
    assert.equal(await history.evaluate(details=>details.open),false);
    await summary.click();
    await history.getByText('Контекст сжат',{exact:true}).waitFor();
    const failedGroupSummary=commandGroup.locator(':scope > summary');
    assert.equal(await failedGroupSummary.textContent(),'1 команда, запуск тестов, ожидание события, 1 ошибка');
    await commandGroup.locator(':scope > summary').click();
    await history.getByText('Ошибка команды',{exact:true}).waitFor();
    await checkDisclosure(commandGroup.locator('summary.am-action-label').filter({hasText:'Ошибка команды'}));
    const otherTools=groups.nth(2);
    const iconLayout=icon=>{
      const {x,y,width,height}=icon.getBoundingClientRect();
      const caption=icon.nextElementSibling;
      const {left,top}=caption.getBoundingClientRect();
      const lineHeight=parseFloat(getComputedStyle(caption).lineHeight);
      return [width,height,left-x-width,Math.abs(y+height/2-top-lineHeight/2)<=1,getComputedStyle(icon).strokeWidth];
    };
    const compactIcon=[16,16,8,true,'1.75px'];
    const groupIcon=otherTools.locator(':scope > summary .am-activity-glyph');
    assert.deepEqual(await groupIcon.evaluate(iconLayout),compactIcon);
    await otherTools.locator(':scope > summary').click();
    await otherTools.getByText('Открыть страницу https://example.org/',{exact:true}).waitFor();
    const toolIcons=otherTools.locator('.am-tool .am-activity-glyph');
    assert.equal(await toolIcons.count(),10);
    for(const icon of await toolIcons.all())assert.deepEqual(await icon.evaluate(iconLayout),compactIcon);
    assert.deepEqual(await otherTools.locator('.am-tool-group-steps').evaluate(steps=>({
      guide:getComputedStyle(steps).borderInlineStartWidth,
      rowGuides:[...steps.children].filter(row=>getComputedStyle(row).borderInlineStartWidth!=='0px').length,
      captionGap:steps.querySelector('.am-activity-caption').getBoundingClientRect().left-
        steps.querySelector('.am-activity-glyph').getBoundingClientRect().right,
    })),{guide:'1px',rowGuides:0,captionGap:8});
    assert.equal(await otherTools.getByText('Список агентов',{exact:true}).locator('..').getAttribute('data-tooltip'),'kotel.list_agents');
    await otherTools.getByText('Запустить задачу',{exact:true}).waitFor();
    const scriptIcon=otherTools.getByText('Запустить скрипт Python check.py',{exact:true}).locator('..').locator('.am-activity-glyph path:first-child');
    assert.equal(await scriptIcon.getAttribute('d'),terminal);
    const allActionIcons=await history.locator('.am-tool .am-activity-glyph path:first-child').evaluateAll(paths=>paths.map(path=>path.getAttribute('d')));
    const unknownToolIcon=otherTools.getByText('CustomTool',{exact:true}).locator('..').locator('.am-activity-glyph path:first-child');
    assert.equal(await unknownToolIcon.getAttribute('d'),terminal);
    assert.equal(new Set(allActionIcons).size,12);
    const integrationIcon=otherTools.getByText('Read note',{exact:true}).locator('..').locator('.am-activity-glyph path:first-child');
    assert.equal(await integrationIcon.getAttribute('d'),waitIcon);
    assert.equal(await integrationIcon.getAttribute('d'),'M15.2 6h-3.5v12H15.2m-3.5-6h-3.1 M19.35 3.5h-2.7a1.15 1.15 0 0 0 -1.15 1.15v2.7a1.15 1.15 0 0 0 1.15 1.15h2.7a1.15 1.15 0 0 0 1.15 -1.15v-2.7a1.15 1.15 0 0 0 -1.15 -1.15Z M19.35 15.5h-2.7a1.15 1.15 0 0 0 -1.15 1.15v2.7a1.15 1.15 0 0 0 1.15 1.15h2.7a1.15 1.15 0 0 0 1.15 -1.15v-2.7a1.15 1.15 0 0 0 -1.15 -1.15Z M7.35 9.5h-2.7a1.15 1.15 0 0 0 -1.15 1.15v2.7a1.15 1.15 0 0 0 1.15 1.15h2.7a1.15 1.15 0 0 0 1.15 -1.15v-2.7a1.15 1.15 0 0 0 -1.15 -1.15Z');
    await summary.click();
    items.push(item('report',14,{text:'Both commands finished.',verified:true,run_duration_ms:14000}));
    items.push(item('text',15,{text:'Both commands finished.',description:'after_report'}));
    Object.assign(task,{state:'done',updated_at:at(14),finished_at:at(14)});
    await page.evaluate(()=>window.messengerRefresh());
    await thread.locator('.am-disposition').waitFor();
    assert.equal(await thread.getByText('Both commands finished.',{exact:true}).count(),1);
    assert.equal(await history.evaluate(details=>details.open),false);
    assert.equal(await failedGroupSummary.textContent(),'1 команда, запуск тестов, ожидание события, 1 ошибка');
    await loadFixture(true);
    await thread.getByText('Both commands finished.',{exact:true}).waitFor();
    assert.match(await summary.innerText(),/^Ход работы \d+с$/);
    assert.equal(await history.evaluate(details=>details.open),false);
    assert.equal(await history.getByText('Проверить два шага',{exact:true}).count(),0);
    assert.equal(preferenceWrites.some(entry=>entry.key==='kotel-chat-work-display'),false);
    const model = 'gpt-6.2-sol[effort=high]';
    items.push(item('note',16,{author:'coordinator',sender_agent:'codex',sender_model:model,state:'delivered',text:'Coordinator note.'}));
    items.push(item('note',16,{author:'coordinator',sender_agent:'codex',state:'delivered',text:'Earlier coordinator message.'}));
    task.updated_at=at(16);
    await page.evaluate(()=>window.messengerRefresh());
    const coordinator=thread.locator('.am-outgoing').filter({hasText:'Coordinator note.'}).locator('.am-meta-author');
    await coordinator.getByText('координатор с Fixture Mac',{exact:false}).waitFor();
    assert.equal(await coordinator.textContent(),'Codex Sol 6.2 High, координатор с Fixture Mac');
    assert.equal(await coordinator.getByText('Sol 6.2 High',{exact:true}).getAttribute('title'),model);
    const earlier = thread.locator('.am-outgoing').filter({hasText:'Earlier coordinator message.'}).locator('.am-meta-author');
    assert.equal(await earlier.textContent(),'Codex, координатор с Fixture Mac');
    task.remote={from:true,id:'fixture-origin',name:'ПК-2'};
    task.updated_at=at(17);
    await page.evaluate(()=>window.messengerRefresh());
    await coordinator.getByText('координатор с ПК-2',{exact:false}).waitFor();
    assert.equal(await coordinator.textContent(),'Codex Sol 6.2 High, координатор с ПК-2');
    chatFeed={...chatFeed,task:{...task,remote:undefined,state:'running',finished_at:undefined,openai_api:true,openai_computer:'local',
      model:'gpt-6-luna[effort=high]',ran_model:'gpt-6-luna',active_started_at:at(-160),updated_at:at(18)}};
    await page.evaluate(()=>window.messengerRefresh());
    const apiRow=page.locator('.am-sidebar-task-meta').filter({hasText:'OpenAI API Luna 6 High'});
    try{await apiRow.waitFor({state:'attached'});}catch(error){
      throw new Error('Sidebar labels: '+JSON.stringify(await page.locator('.am-sidebar-task-meta').allTextContents()),{cause:error});
    }
    const identityOrder=row=>row.evaluate(node=>Array.from(node.children,child=>
      child.classList.contains('am-provider-icon')?'icon':child.textContent.trim()));
    assert.equal((await identityOrder(apiRow))[0],'icon');
    // Local key on the remote executor, then a different key host. The
    // remote machine deliberately has the same display name as this one.
    chatFeed.task={...chatFeed.task,remote:remoteWorker,openai_computer:remoteWorker.id,
      model:'gpt-6.3-astra[effort=medium]',updated_at:at(18.1)};
    await page.evaluate(()=>window.messengerRefresh());
    const remoteAPI=page.locator('.am-sidebar-task-meta').filter({hasText:'OpenAI API Astra 6.3 Med'});
    try{await remoteAPI.waitFor({state:'attached'});}catch(error){
      throw new Error('Sidebar labels: '+JSON.stringify(await page.locator('.am-sidebar-task-meta').allTextContents()),{cause:error});
    }
    assert.equal((await identityOrder(remoteAPI))[0],'icon');
    await remoteAPI.evaluate(async node=>{
      const paint=()=>new Promise(done=>requestAnimationFrame(()=>requestAnimationFrame(done)));
      node.style.width='600px';
      await paint();
      const elapsed=node.querySelector('[data-elapsed-from]')||node.querySelector('.am-sidebar-model');
      node.style.width=(elapsed.getBoundingClientRect().right-node.getBoundingClientRect().left-6)+'px';
      await paint();
    });
    const apiLabel=remoteAPI.locator('.am-sidebar-provider');
    assert.equal(await apiLabel.evaluate(el=>el.hasAttribute('data-compact')&&getComputedStyle(el,'::after').content.includes('OpenAI ')),true);
    await remoteAPI.evaluate(node=>node.style.removeProperty('width'));
    chatFeed.task={...chatFeed.task,openai_computer:'local',updated_at:at(18.2)};
    await page.evaluate(()=>window.messengerRefresh());
    await remoteAPI.filter({hasText:'Fixture Mac,'}).waitFor({state:'attached'});
    assert.deepEqual((await identityOrder(remoteAPI)).slice(0,2),['Fixture Mac,','icon']);
    chatFeed.task={...chatFeed.task,remote:{...remoteWorker,from:true},updated_at:at(18.3)};
    await page.evaluate(()=>window.messengerRefresh());
    await remoteAPI.filter({hasText:'Fixture Mac,'}).waitFor({state:'detached'});
    assert.equal((await identityOrder(remoteAPI))[0],'icon');
    // A network device ID can also denote this Mac. Compare the source and
    // executor in the same namespace for local models and CLI agents.
    chatFeed.task={...task,remote:undefined,agent:'local',model:'la-one',state:'running',finished_at:undefined,
      model_source:{peer:'fixture-self',name:'Old Mac',model:'Local check'},updated_at:at(18.4)};
    await page.evaluate(()=>window.messengerRefresh());
    const localModel=page.locator('.am-sidebar-task-meta').filter({hasText:'Local check'});
    assert.equal((await identityOrder(localModel))[0],'icon');
    chatFeed.task={...chatFeed.task,model_source:{peer:remoteWorker.id,model:'Remote check'},updated_at:at(18.5)};
    await page.evaluate(()=>window.messengerRefresh());
    const remoteModel=page.locator('.am-sidebar-task-meta').filter({hasText:'Remote check'});
    assert.deepEqual((await identityOrder(remoteModel)).slice(0,2),['Fixture Mac,','icon']);
    chatFeed.task={...task,agent:'antigravity',remote:remoteWorker,agent_computer:remoteWorker.id,
      state:'running',finished_at:undefined,model:'gemini-helium-high',updated_at:at(18.6)};
    await page.evaluate(()=>window.messengerRefresh());
    const cliMeta=page.locator('.am-sidebar-task-meta').filter({has:page.locator('[data-provider=antigravity]')});
    assert.equal((await identityOrder(cliMeta))[0],'icon');
    chatFeed.task={...task,agent:'antigravity',remote:remoteWorker,agent_computer:'local',state:'running',finished_at:undefined,active_started_at:at(-615),
      model:'gemini-helium-high',ran_model:'gemini-helium-high',updated_at:at(19)};
    await page.evaluate(()=>window.messengerRefresh());
    const cloudRow=cliMeta.filter({hasText:'Fixture Mac,'});
    const [host,icon,agent]=await identityOrder(cloudRow);
    assert.deepEqual([host,icon],['Fixture Mac,','icon']);
    assert.match(agent,/^Google Antigravity/);
    // Measure real glyphs so the same boundaries work with different system fonts.
    const fitIdentity=width=>cloudRow.evaluate(async(node,width)=>{
      node.style.width=width+'px';
      await new Promise(done=>requestAnimationFrame(()=>requestAnimationFrame(done)));
      const rect=el=>el.getBoundingClientRect();
      const identity=node.querySelector('.am-sidebar-identity');
      const provider=identity.firstElementChild,model=identity.querySelector('.am-sidebar-model');
      const time=node.querySelector('[data-elapsed-from]');
      const end=rect(node).right;
      const color=el=>getComputedStyle(el).color;
      const range=document.createRange();
      range.selectNodeContents(model);
      const textEnd=Math.min(rect(model).right,range.getBoundingClientRect().right);
      return {
        fullWidth:Math.ceil(rect(time).right-rect(node).left),
        providerWidth:Math.floor(rect(provider).width),
        short:provider.hasAttribute('data-compact')?getComputedStyle(provider,'::after').content:'',
        mutedSource:color(node.firstElementChild)===color(time)&&color(time)===color(node)&&color(model)!==color(time),
        adjacent:Math.abs(rect(time).left-textEnd)<1.5,
        providerVisible:rect(provider).top<rect(identity).bottom-1,
        modelVisible:rect(model).top===rect(identity).top&&rect(model).width>0,
        modelClipped:model.scrollWidth>model.clientWidth,
        timeVisible:rect(time).right<=end+1&&rect(time).left>=rect(model).right-1&&time.scrollWidth<=time.clientWidth,
      };
    },width);
    const wide=await fitIdentity(600);
    assert(wide.mutedSource&&wide.adjacent);
    assert(wide.providerVisible&&wide.modelVisible&&wide.timeVisible);
    assert.equal(wide.short,'');
    const short=await fitIdentity(wide.fullWidth-8);
    assert(short.providerVisible&&short.modelVisible&&!short.modelClipped&&short.timeVisible&&short.adjacent);
    assert.match(short.short,/Antigravity/);
    const compact=await fitIdentity(wide.fullWidth-wide.providerWidth+5);
    assert(compact.mutedSource&&compact.adjacent);
    assert(!compact.providerVisible&&compact.modelVisible&&!compact.modelClipped&&compact.timeVisible);
    const tiny=await fitIdentity(wide.fullWidth-wide.providerWidth-30);
    assert(tiny.mutedSource&&tiny.adjacent);
    assert(!tiny.providerVisible&&tiny.modelVisible&&tiny.modelClipped&&tiny.timeVisible);
    await cloudRow.hover();
    await page.locator('.am-button-tooltip:popover-open').filter({hasText:'Google Antigravity Gemini'}).waitFor();
    await page.mouse.move(1,1);
    const expanded=await fitIdentity(600);
    assert(expanded.providerVisible&&!expanded.short);
    await cloudRow.evaluate(node=>node.style.removeProperty('width'));
    chatFeed.task={...chatFeed.task,state:'done',keep_open:true,active_started_at:undefined,active_duration_ms:4260000,finished_at:at(20)};
    await page.evaluate(()=>window.messengerRefresh());
    const finishedTime=cloudRow.locator('.am-sidebar-duration > :last-child');
    await finishedTime.waitFor();
    assert.equal(await finishedTime.textContent(),'1 ч 11 мин');
    assert(await finishedTime.evaluate(time=>{
      const row=time.closest('.am-sidebar-task-meta');
      row.style.width='210px';
      const r=time.getBoundingClientRect(),box=row.getBoundingClientRect();
      return r.right<=box.right+1&&r.top>=box.top-1&&r.bottom<=box.bottom+1;
    }));
    const fileQuery='/fixture/repository/'+ 'feature/worker-events/'.repeat(8)+'Handler.cs';
    const command='node scripts/check.js --project '+fileQuery;
    chatFeed={task:{...task,remote:undefined,state:'running',finished_at:undefined,updated_at:at(20)},items:[
      items[0],
      item('tool',2,{title:'Grep',text:fileQuery}),
      item('text',3,{text:'Проверяю найденный файл.'}),
      openCommand('long-command',command),
    ]};
    await loadFixture(true);
    const searchRow=thread.locator('summary.am-action-label').filter({hasText:fileQuery}).first();
    const runningRow=thread.locator('summary.am-tool-group-label').filter({hasText:'Выполняется'});
    const tooltip=page.locator('.am-button-tooltip:popover-open');
    async function checkDisclosure(row){
      const layout=await row.evaluate(async node=>{
        const icon=node.querySelector('.am-activity-chevron');
        await Promise.all(icon.getAnimations().map(animation=>animation.finished));
        const gap=parseFloat(getComputedStyle(node).getPropertyValue('--am-space-1'));
        const bounds=selector=>node.querySelector(selector)?.getBoundingClientRect();
        const label=bounds('.am-activity-caption'),timer=bounds('.am-tool-timer');
        const arrow=bounds('.am-activity-chevron'),glyph=bounds('.am-activity-glyph');
        const center=box=>box.top+box.height/2;
        return {
          centered:[glyph,arrow,timer].filter(Boolean).every(box=>Math.abs(center(box)-center(label))<1),
          iconHeight:arrow.height===glyph.height,
          timerGap:!timer||Math.abs(timer.left-label.right-gap)<1,
          arrowGap:Math.abs(arrow.left-(timer||label).right-gap)<1,
        };
      });
      assert.deepEqual(layout,{centered:true,iconHeight:true,timerGap:true,arrowGap:true});
    }
    for(const width of [1100,600]){
      await page.setViewportSize({width,height:760});
      for(const [row,full] of [[searchRow,'Поиск по запросу '+fileQuery],[runningRow,'Выполняется '+command]]){
        await row.waitFor();
        const label=row.locator('.am-activity-caption');
        assert.equal(await label.textContent(),full);
        assert.deepEqual(await row.evaluate(node=>{
          const label=node.querySelector('.am-activity-caption');
          const chevron=node.querySelector('.am-activity-chevron');
          const style=getComputedStyle(label);
          const {height,right}=node.getBoundingClientRect();
          return [style.whiteSpace,style.textOverflow,label.scrollWidth>label.clientWidth,
            height<=Math.ceil(parseFloat(style.lineHeight)),getComputedStyle(chevron).flexShrink,
            right<=node.closest('#thread').getBoundingClientRect().right];
        }),['nowrap','ellipsis',true,true,'0',true]);
        await checkDisclosure(row);
        await label.hover();
        await tooltip.getByText(full,{exact:true}).waitFor();
      }
    }
    await runningRow.locator('.am-tool-timer').waitFor();
    await searchRow.press('Enter');
    await checkDisclosure(searchRow);
    assert.equal(await searchRow.locator('..').locator('pre').textContent(),fileQuery);
    await searchRow.press('Enter');
    await runningRow.press('Enter');
    await checkDisclosure(runningRow);
    const expandedCommand=runningRow.locator('..').locator('.am-tool > summary');
    await expandedCommand.press('Enter');
    assert.equal(await expandedCommand.locator('..').locator('pre').textContent(),command);
    assert.match(await runningRow.locator('.am-tool-timer').innerText(),/^\s*(?:\d+мин )?\d+с$/);
    // An earlier command can outlive several commands after a progress message.
    chatFeed.items.push(item('text',8,{title:'commentary',text:'Continuing the audit.'}),
      item('command_start',10,{title:'quick',text:'go version'}));
    chatFeed.task.updated_at=at(10);
    await page.evaluate(()=>window.messengerRefresh());
    const earlierRun=thread.getByText('Выполняется '+command,{exact:true});
    await earlierRun.waitFor();
    const timer=thread.locator('.am-tool-timer');
    await thread.getByText('Выполняется go version',{exact:true}).waitFor();
    assert.equal(await timer.count(),1);
    assert.equal(await timer.getAttribute('data-command-start'),String(Date.parse(at(10))));
    chatFeed.items.push(finish('quick','',11));
    chatFeed.task.updated_at=at(11);
    await page.evaluate(()=>window.messengerRefresh());
    await thread.getByText('Выполнено go version',{exact:true}).waitFor();
    await earlierRun.waitFor();
    assert.equal(await timer.getAttribute('data-command-start'),String(Date.parse(at(5))));
    chatFeed.items.push(finish('long-command','',12));
    chatFeed.task.updated_at=at(12);
    await page.evaluate(()=>window.messengerRefresh());
    await timer.waitFor({state:'detached'});
    assert.equal(await earlierRun.count(),0);

    // A burst of short shell checks leaves no counters in the history.
    const checks=Array.from({length:17},(_,i)=>[
      openCommand('check'+i,'echo '+i,''),finish('check'+i,'',6),
    ]).flat();
    const tick=await page.evaluate(()=>Date.now());
    chatFeed={task:{...task,agent:'cursor',remote:undefined,state:'running',finished_at:undefined,updated_at:at(13)},items:[
      items[0],...checks,item('text',8,{title:'commentary',text:'Checking again.'}),
      {...openCommand('last','git status',''),at:new Date(tick).toISOString()},
    ]};
    const doneRow=thread.locator('summary.am-tool-group-label').filter({hasText:'Выполнено 17 команд'});
    await page.evaluate(start=>{window.originalNow=Date.now;Date.now=()=>start+4999;},tick);
    try{
      await page.evaluate(()=>window.messengerRefresh());
      await doneRow.waitFor();
      await checkDisclosure(doneRow);
      await thread.getByText('Выполняется git status',{exact:true}).waitFor();
      assert.equal(await timer.count(),1);
      assert.equal(await timer.isVisible(),false);
      for(const [seconds,label] of [[5,'5с'],[20,'20с'],[80,'1мин 20с']]){
        await page.evaluate(now=>{Date.now=()=>now;},tick+seconds*1000);
        await timer.filter({hasText:label}).waitFor();
        assert.equal((await timer.innerText()).trim(),label);
        await checkDisclosure(thread.locator('summary.am-tool-group-label:has(.am-tool-timer)'));
      }
    }finally{
      await page.evaluate(()=>{Date.now=window.originalNow;delete window.originalNow;});
    }
    chatFeed.items.push(finish('last','',14));
    chatFeed.task.updated_at=at(14);
    await page.evaluate(()=>window.messengerRefresh());
    await timer.waitFor({state:'detached'});
    await doneRow.waitFor();

    // A remote built-in search updates the original row. No file bodies, raw
    // tool names or working-directory dots are needed for its disclosure.
    await page.setViewportSize({width:1060,height:760});
    const localEnd=(title,text,description)=>({...finish(title,text,6),description});
    chatFeed={task:{...task,agent:'local',state:'running',finished_at:undefined,remote:undefined,updated_at:at(14)},items:[
      item('task',0,{author:'owner',text:'Найди упоминания в проекте'}),
      openCommand('folder','list_files .','list:.'),
      localEnd('folder','list_files .','local:list:24:8:false'),
      openCommand('read','read_file AGENTS.md','read:AGENTS.md'),
      localEnd('read','read_file AGENTS.md','local:read:1:26:26'),
      openCommand('search','grep comet|комет|Comet .','search:comet|комет|Comet .'),
      item('command_progress',8,{title:'search',text:'grep comet|комет|Comet .',description:'local:scan:134:1'}),
    ]};
    await page.evaluate(()=>window.messengerRefresh());
    const group=thread.locator('.am-tool-group').filter({hasText:'AGENTS.md'});
    const localGroupLabel=group.locator('.am-tool-group-label');
    await localGroupLabel.getByText('Ищет comet|комет|Comet',{exact:true}).waitFor();
    await localGroupLabel.click();
    const steps=group.locator('.am-tool');
    assert.equal(await steps.count(),3);
    const names=group.locator('.am-tool-name');
    const expected=['Посмотреть файлы в папке','Прочитать файл AGENTS.md','Поиск по запросу comet|комет|Comet'];
    assert.deepEqual(await names.allTextContents(),expected);
    assert.match(await steps.nth(0).locator('pre').textContent(),/24 файла, 8 папок/);
    assert.match(await steps.nth(1).locator('pre').textContent(),/26 строк/);
    assert.match(await steps.last().locator('pre').textContent(),/Проверено файлов — 134/);
    assert.doesNotMatch(await group.textContent(),/list_files|read_file|grep |Comet \./);
    await steps.last().locator('summary').click();
    chatFeed.items.push(localEnd('search','grep comet|комет|Comet .','local:grep:12:4:175:false'));
    chatFeed.task.updated_at=at(15);
    await page.evaluate(()=>window.messengerRefresh());
    await steps.last().locator('pre').filter({hasText:'Проверено файлов — 175'}).waitFor();
    assert.match(await steps.last().locator('pre').textContent(),/12 совпадений в 4 файлах/);
    assert.deepEqual(await names.allTextContents(),expected);
    assert.equal(await steps.count(),3);
    if(process.env.SCREENSHOT_DIR)await group.screenshot({path:path.join(process.env.SCREENSHOT_DIR,'local-chat.png')});
    chatFeed.items.push(openCommand('late','grep test .','search:test .'),localEnd('late','failed','local:timeout:30'));
    chatFeed.task.updated_at=at(16);
    await page.evaluate(()=>window.messengerRefresh());
    await steps.last().locator('summary').getByText('Истекло время поиска').waitFor();
    chatFeed.items.push(openCommand('slow','run_command python check.py',''),localEnd('slow','failed','local:command_timeout:120'));
    chatFeed.task.updated_at=at(16.25);
    await page.evaluate(()=>window.messengerRefresh());
    await steps.last().locator('summary').getByText('Истекло время выполнения команды (120 с)').waitFor();
    const harnessStep=description=>item('command_progress',17,{title:'runner',text:'OpenCode 1.19.6',description});
    chatFeed.items.push(openCommand('runner','OpenCode 1.19.6',''));
    chatFeed.task.updated_at=at(16.5);
    await page.evaluate(()=>window.messengerRefresh());
    await localGroupLabel.getByText('Запуск агента',{exact:true}).waitFor();
    chatFeed.items.push(harnessStep('local:harness:1:start'),harnessStep('local:harness:1:read_pending:500:docs/check.txt'),harnessStep('local:harness:1:read'),harnessStep('local:harness:1:grep_error'),harnessStep('local:harness:1:hidden'),harnessStep('local:harness:2:start'));
    chatFeed.task.updated_at=at(17);
    await page.evaluate(()=>window.messengerRefresh());
    await localGroupLabel.getByText('Запрос к модели',{exact:true}).waitFor();
    const harnessRead=steps.filter({has:page.getByText('Прочитать файл check.txt',{exact:true})});
    assert.equal(await harnessRead.locator('summary').textContent(),'Прочитать файл check.txt');
    assert.doesNotMatch((await names.allTextContents()).join(' '),/OpenCode|Шаг| · /);
    assert.match(await steps.last().locator('.am-action-label').textContent(),/Поиск по содержимому.*Ошибка/);
    assert.doesNotMatch(await group.textContent(),/hidden/);
    await harnessRead.locator('summary').click();
    await harnessRead.locator('pre').waitFor();
    assert.equal(await group.getByText('Запрос к модели',{exact:true}).count(),1);
    assert.equal(await harnessRead.locator('pre').textContent(),'docs/check.txt');
    assert.equal(await localGroupLabel.getAttribute('data-tooltip'),'Шаг 2');
    assert.equal(await group.getByText('Шаг 2',{exact:true}).count(),0);
    chatFeed.items.push(finish('runner','failed',18),item('outcome',18,{state:'failed',
      text:'stopped with an error (exit code 1); harness_error: OpenCode 1.19.6 — Сервер модели вернул ошибку HTTP 400; CLI error output'}));
    Object.assign(chatFeed.task,{state:'failed',updated_at:at(18),finished_at:at(18)});
    await page.evaluate(()=>window.messengerRefresh());
    await thread.getByText('OpenCode 1.19.6 — Сервер модели вернул ошибку HTTP 400',{exact:true}).waitFor();
    assert.equal(await harnessRead.locator('pre').textContent(),'docs/check.txt');
    assert.equal(await steps.last().locator('pre').textContent(),'Шаг 2');
    chatFeed.items.at(-1).text='stopped with an error (exit code 1); harness_error: OpenCode 1.19.6 не вернул подтверждённый ответ. Проверьте совместимость модели и harness';
    chatFeed.task.updated_at=at(19);
    await page.evaluate(()=>window.messengerRefresh());
    await thread.getByText(/Подробности ошибки не сохранились/).waitFor();
    for(const [time,detail,notice] of [
      [19.01,'provider_error: Не удалось получить список моделей. Не удалось получить ответ по сети Котла (HTTP 502); CLI error output',/^Не удалось получить список моделей\. Не удалось получить ответ по сети Котла \(HTTP 502\)$/],
      [19.02,'provider_error: Сервер в сети Котла вернул ошибку HTTP 502',/^Сервер в сети Котла вернул ошибку HTTP 502$/],
      [19.03,'provider_error: Соединение с удалённой моделью прервано (HTTP 502); private',/^Соединение с удалённой моделью прервано \(HTTP 502\)$/],
      [19.04,'provider_error: Не удалось получить список моделей. Истекло время ожидания удалённой модели (HTTP 502)',/^Не удалось получить список моделей\. Истекло время ожидания удалённой модели \(HTTP 502\)$/],
      [19.05,'provider_error: Запрос к удалённой модели отменён (HTTP 502)',/^Запрос к удалённой модели отменён \(HTTP 502\)$/],
      [19.06,'provider_error: Сеть Котла изменилась (HTTP 502)',/^Сеть Котла изменилась \(HTTP 502\)$/],
      [19.07,'provider_error: Не удалось подтвердить подлинность сервера (HTTP 502)',/^Не удалось подтвердить подлинность сервера \(HTTP 502\)$/],
      [19.08,'Antigravity exited successfully without a recorded kotel_task.read_task for this run. Check task MCP discovery before requesting another run.',/^Antigravity завершился без чтения задания/],
      [19.081,'agent_error: [mcp_initialized] private',/^Агент подключился к MCP. Отправка списка инструментов не подтверждена.$/],
      [19.082,'agent_error: [mcp_unconfirmed] private',/^Задание не прочитано. Котёл не зафиксировал подключение к MCP этой задачи.$/],
      [19.09,'stopped with an error (exit code 1); agent_error: [mcp_tools_listed] Задание не получено через kotel_task.read_task. Котёл отправил список инструментов с read_task. Успешного чтения нет.; private',/^Котёл отправил список инструментов с read_task. Агент не прочитал задание.$/],
      [19.1,'the worker stopped after repeated tool calls before submitting a report; loop_detected: stopped after 3 identical tool errors (run_command)',/Инструмент несколько раз вернул одну и ту же ошибку/],
      [19.2,'the worker stopped after repeated tool calls before submitting a report',/Исполнитель повторял одинаковые вызовы/],
      [19.3,'the worker stopped after repeated tool errors before submitting a report',/Инструмент несколько раз вернул одну и ту же ошибку/]
    ]){
      chatFeed.items.at(-1).text=detail;
      chatFeed.task.updated_at=at(time);
      await page.evaluate(()=>window.messengerRefresh());
      await thread.getByText(notice).waitFor();
    }
    // Completed runner calls stay individually readable without a shell row.
    chatFeed.items.splice(-2,2,finish('runner','completed',18),item('report',19,{text:'Готово'}));
    Object.assign(chatFeed.task,{state:'done',updated_at:at(20),finished_at:at(20)});
    await page.evaluate(()=>window.messengerRefresh());
    await names.filter({hasText:'Запрос к модели'}).waitFor({state:'detached'});
    await harnessRead.locator('pre').waitFor();
    assert.equal(await names.filter({hasText:/OpenCode/}).count(),0);
    assert.match(await steps.last().locator('.am-action-label').textContent(),/Поиск по содержимому.*Ошибка/);
    if(process.env.SCREENSHOT_DIR)await group.screenshot({path:path.join(process.env.SCREENSHOT_DIR,'harness-chat.png')});
    // Compare provider tool events and local command pairs through the live renderer.
    const labels=thread.locator('.am-tool .am-action-label');
    const measured=text=>labels.evaluateAll((nodes,text)=>nodes.map(n=>n.dataset.tooltip).filter(t=>t.includes(text)),text);
    const rendered=()=>labels.evaluateAll(nodes=>nodes.map(n=>[n.textContent,n.querySelector('svg')?.outerHTML]));
    const pairs=[
      ['Bash','ls .','list_files .'],['read','AGENTS.md','read_file AGENTS.md'],
      ['grep','error','grep error .'],['Write','file.txt','write_file file.txt'],
      ['Bash','git status','run_command git status'],['Bash','go test ./...','run_command go test ./...']
    ];
    chatFeed={task:{...task,agent:'codex',updated_at:at(22)},items:[
      items[0],...pairs.map(([title,text])=>item('tool',21,{title,text}))]};
    await page.evaluate(()=>window.messengerRefresh());
    await labels.filter({hasText:'Изменить файл file.txt'}).waitFor({state:'attached'});
    const reference=await rendered();
    assert.deepEqual(reference.map(row=>row[0]),['Посмотреть файлы в папке','Прочитать файл AGENTS.md','Поиск по запросу error','Изменить файл file.txt','Выполнить команду git','Запустить тесты']);
    chatFeed={task:{...task,agent:'local',updated_at:at(24)},items:[
      items[0],...pairs.flatMap(([,,text],i)=>[openCommand('op'+i,text,''),finish('op'+i,text,23)]),
      openCommand('idle','Qwen Code 0.29.10',''),finish('idle','Qwen Code 0.29.10',23)]};
    await page.evaluate(()=>window.messengerRefresh());
    await thread.locator('.am-tool pre').filter({hasText:/^Папка проекта$/}).waitFor({state:'attached'});
    assert.deepEqual(await rendered(),reference);
    const matchingSteps=thread.locator('.am-tool-group').last();
    if(!await matchingSteps.evaluate(n=>n.open))await matchingSteps.locator(':scope > summary').click();
    for(const row of await matchingSteps.locator('summary.am-action-label').all())await checkDisclosure(row);
    if(process.env.SCREENSHOT_DIR)await matchingSteps.screenshot({path:path.join(process.env.SCREENSHOT_DIR,'matching-steps.png')});
    // A standalone confirmed read has one disclosure, like a cloud tool.
    chatFeed={task:{...task,agent:'local',state:'done',updated_at:at(25)},items:[
      items[0],openCommand('runner','OpenCode 1.19.6',''),harnessStep('local:harness:1:read'),
      harnessStep('local:harness:2:start'),finish('runner','OpenCode 1.19.6',22),item('report',23,{text:'Готово'})]};
    await page.evaluate(()=>window.messengerRefresh());
    await labels.getByText('Прочитать файл',{exact:true}).waitFor({state:'attached'});
    assert.equal(await thread.locator('.am-tool-group').count(),0);
    assert.equal(await thread.getByText('Прочитать файл',{exact:true}).count(),1);
    // Some feeds send the tool row after command_end. Match only the same
    // command, retaining another real execution and standalone historical rows.
    chatFeed={task:{...task,agent:'antigravity',state:'done',updated_at:at(26)},items:[
      items[0],...['agy-1','agy-2'].flatMap(id=>[
        openCommand(id,'rg needle .',''),finish(id,'',23),
        item('tool',23,{title:'command_execution',text:'rg needle .'})]),
      item('tool',24,{title:'command_execution',text:'go test ./...'}),
      item('tool',25,{title:'list',text:'.'})]};
    await page.evaluate(()=>window.messengerRefresh());
    await labels.filter({hasText:'Найти упоминания needle'}).first().waitFor({state:'attached'});
    assert.deepEqual((await rendered()).map(row=>row[0]),['Найти упоминания needle','Найти упоминания needle','Запустить тесты','Посмотреть файлы в папке']);
    const localTask={...task,agent:'local',model:'la-one',state:'running',remote:undefined,finished_at:undefined};
    const currentPhase=thread.locator('.am-tool-group-label [role=status]');
    const qwen='Qwen Code 0.29.10';
    chatFeed={task:{...localTask,updated_at:at(26.5)},items:[
      items[0],openCommand('runner',qwen,''),item('command_progress',17,
        {title:'runner',text:qwen,description:'local:harness:1:start:1378'})]};
    await page.evaluate(()=>window.messengerRefresh());
    await currentPhase.filter({hasText:'Запрос к модели'}).waitFor();
    const requestGroup=thread.locator('.am-tool-group:has([role=status])');
    assert.equal(await requestGroup.locator('.am-tool-timer[data-command-start]').count(),1);
    assert.equal(await requestGroup.locator('summary').count(),1);
    await requestGroup.locator('summary').click();
    const requestDetail=requestGroup.locator('pre');
    await requestDetail.waitFor();
    assert.match(await requestDetail.textContent(),/^Шаг 1\nДо первого запроса 1\s378 мс$/);
    if(process.env.SCREENSHOT_DIR)await requestGroup.screenshot({path:path.join(process.env.SCREENSHOT_DIR,process.env.BROWSER_ENGINE+'-request.png')});
    await page.evaluate(()=>window.messengerRefresh());
    await requestDetail.waitFor();
    await requestGroup.locator('summary').click();
    chatFeed={task:{...localTask,updated_at:at(27)},items:[
      items[0],openCommand('runner','OpenCode 1.19.6',''),harnessStep('local:harness:1:start:813'),
      harnessStep('local:harness:1:read_pending:1200:docs/test.txt')]};
    await page.evaluate(()=>window.messengerRefresh());
    await currentPhase.filter({hasText:/Ожидание инструмента.*test.txt/}).waitFor({state:'attached'});
    const runtime=state=>page.evaluate(state=>window.__kotelLocalAPI.setLocalAgentNames(
      [{id:'la-two',endpoint_id:'ep'}],[{id:'ep',mode:'managed',load_policy:'manual',runtime_state:state}]),state);
    const option=page.locator('#answer-model option[value="local:la-two"]');
    await runtime('unloaded');
    assert.match(await option.textContent(),/не загружена/);
    assert.equal(await option.isDisabled(),false);
    await runtime('loaded');
    assert.doesNotMatch(await option.textContent(),/не загружена/);
    chatFeed.items.push(harnessStep('local:harness:1:read:320'));
    chatFeed.task.updated_at=at(27.5);
    await page.evaluate(()=>window.messengerRefresh());
    await currentPhase.filter({hasText:'Ожидание следующего шага'}).waitFor();
    assert.equal(await requestGroup.locator('.am-tool-timer[data-command-start]').count(),1);
    assert.equal(await requestGroup.locator('.am-tool-group-label').getAttribute('data-tooltip'),'Шаг 1');
    assert.deepEqual(await requestGroup.locator('pre').allTextContents(),['docs/test.txt']);
    chatFeed.items.push(harnessStep('local:harness:2:start'));
    chatFeed.task.updated_at=at(28);
    await page.evaluate(()=>window.messengerRefresh());
    await labels.filter({hasText:'test.txt'}).waitFor({state:'attached'});
    assert.equal(await labels.filter({hasText:'test.txt'}).count(),1);
    assert.deepEqual(await measured('До первого запроса'),['Шаг 1\nДо первого запроса 813 мс\nЗапрос к модели 1,2 с\nВыполнение инструмента 320 мс']);
    assert.equal(await thread.locator('.am-tool pre').first().textContent(),'docs/test.txt');
    // A fast read can be confirmed before the proxy sees the final model frame.
    chatFeed.items.splice(-3,3,harnessStep('local:harness:1:read:5'),
      harnessStep('local:harness:1:read_pending:16772:alpha.txt'),harnessStep('local:harness:2:start'));
    chatFeed.task.updated_at=at(28.05);
    await page.evaluate(()=>window.messengerRefresh());
    await labels.filter({hasText:'alpha.txt'}).waitFor({state:'attached'});
    assert.match((await measured('Запрос к модели 16,77 с'))[0],/Выполнение инструмента 5 мс/);
    assert.equal(await labels.filter({hasText:'alpha.txt'}).count(),1);
    assert.equal(await labels.filter({hasText:/Ожидание инструмента|Результат не подтверждён/}).count(),0);
    // A delayed CLI result must not move the live indicator back a step.
    chatFeed.items.splice(-3,3,harnessStep('local:harness:1:read_pending:1200:docs/test.txt'),
      harnessStep('local:harness:2:start'),harnessStep('local:harness:1:read:320'));
    chatFeed.task.updated_at=at(28.1);
    await page.evaluate(()=>window.messengerRefresh());
    await currentPhase.filter({hasText:'Запрос к модели'}).waitFor({state:'attached'});
    assert.equal(await labels.filter({hasText:'Ожидание следующего шага'}).count(),0);
    // A stopped worker may have sent only the requested action. Never
    // present a file mutation as completed or leave a running indicator.
    chatFeed.items.push(harnessStep('local:harness:2:write_pending:1340:answer.json'),finish('runner','failed',28.2));
    chatFeed.task={...localTask,state:'failed',updated_at:at(28.3),finished_at:at(28.3)};
    await page.evaluate(()=>window.messengerRefresh());
    await labels.filter({hasText:/Результат не подтверждён.*answer.json/}).waitFor({state:'attached'});
    assert.equal(await labels.filter({hasText:/Ожидание инструмента|Ожидание следующего шага/}).count(),0);
    await loadFixture(true);
    await labels.filter({hasText:/Результат не подтверждён.*answer.json/}).waitFor({state:'attached'});
    assert.equal(await labels.filter({hasText:'answer.json'}).count(),1);

    // Code mode reports the wrapping call separately from its commands.
    chatFeed={task:{...localTask,state:'running',updated_at:at(28.31)},items:[
      items[0],openCommand('runner','Codex CLI 0.177.4',''),
      harnessStep('local:harness:1:tool_pending:500:'),harnessStep('local:harness:2:start'),
      harnessStep('local:harness:1:bash:123'),harnessStep('local:harness:2:script:720')]};
    await page.evaluate(()=>window.messengerRefresh());
    await currentPhase.filter({hasText:'Шаг 2 · Выполнение кода'}).waitFor();
    await labels.filter({hasText:'Шаг 1 · Команда выполнена'}).waitFor({state:'attached'});
    chatFeed.items.push(harnessStep('local:harness:2:bash_error:23'),
      harnessStep('local:harness:2:edit:31'),harnessStep('local:harness:3:start'));
    chatFeed.task.updated_at=at(28.32);
    await page.evaluate(()=>window.messengerRefresh());
    await currentPhase.filter({hasText:'Шаг 3 · Запрос к модели'}).waitFor();
    await labels.filter({hasText:'Шаг 2 · Файлы изменены'}).waitFor({state:'attached'});
    assert.equal(await labels.filter({hasText:/Результат не подтверждён|Ожидание инструмента/}).count(),0);
    assert.equal(await thread.locator('.am-tool .am-bad-text').filter({hasText:'Ошибка'}).count(),1);
    if(process.env.SCREENSHOT_DIR){
      await requestGroup.locator('summary').click();
      await requestGroup.screenshot({path:path.join(process.env.SCREENSHOT_DIR,process.env.BROWSER_ENGINE+'-codex-steps.png')});
    }

    // Parallel reads can complete in reverse order. Charge model time once.
    chatFeed={task:{...localTask,state:'done',updated_at:at(28.4),finished_at:at(28.4)},items:[
      items[0],openCommand('runner','Qwen Code',''),harnessStep('local:harness:160:read_pending:2400:a.txt'),
      harnessStep('local:harness:160:read_pending:2400:b.txt'),harnessStep('local:harness:160:read_error:12:slot=1'),
      harnessStep('local:harness:160:read:56'),finish('runner','',28.4)]};
    await page.evaluate(()=>window.messengerRefresh());
    for(let replay=0;replay<2;replay++){
      if(replay)await loadFixture(true);
      await labels.filter({hasText:'b.txt'}).waitFor({state:'attached'});
      assert.equal((await measured('Запрос к модели 2,4 с')).length,1);
      assert.match(await labels.filter({hasText:'b.txt'}).getAttribute('data-tooltip'),/Шаг 160.*12 мс/s);
      assert.match(await labels.filter({hasText:'a.txt'}).getAttribute('data-tooltip'),/56 мс/);
      assert.equal(await thread.locator('.am-tool').filter({hasText:/b\.txt.*Ошибка/s}).count(),1);
      assert.deepEqual(await thread.locator('.am-tool pre').allTextContents(),['a.txt','b.txt']);
    }

    // A partial replay can deliver slot 1 before either request. Its failure
    // belongs to the second file, including when a stale snapshot repeats it.
    chatFeed={task:{...chatFeed.task,updated_at:at(28.42)},items:[
      items[0],openCommand('runner','Pi 1.0',''),harnessStep('local:harness:161:read_error:19:slot=1'),
      harnessStep('local:harness:161:read_pending:300:first.txt'),harnessStep('local:harness:161:read_pending:300:second.txt'),
      harnessStep('local:harness:161:read:24'),harnessStep('local:harness:161:read_error:19:slot=1'),
      finish('runner','',28.42)]};
    await page.evaluate(()=>window.messengerRefresh());
    await labels.filter({hasText:'second.txt'}).waitFor({state:'attached'});
    assert.match(await labels.filter({hasText:'first.txt'}).getAttribute('data-tooltip'),/24 мс/);
    assert.match(await labels.filter({hasText:'second.txt'}).getAttribute('data-tooltip'),/19 мс/);
    assert.equal(await thread.locator('.am-tool').filter({hasText:/second\.txt.*Ошибка/s}).count(),1);
    assert.deepEqual(await thread.locator('.am-tool pre').allTextContents(),['first.txt','second.txt']);

    // A coordinator feed carries only a verb or result. Do not invent a
    // command panel. Keep independent errors and elapsed time on the row.
    chatFeed={task:{...localTask,state:'done',updated_at:at(28.44),finished_at:at(28.44)},items:[
      items[0],openCommand('runner','Pi 1.0',''),harnessStep('local:harness:1:bash_pending:500:Get-Command'),
      harnessStep('local:harness:1:bash:105'),harnessStep('local:harness:2:bash_pending:170:'),
      harnessStep('local:harness:2:bash_error:710'),finish('runner','',28.44)]};
    await page.evaluate(()=>window.messengerRefresh());
    const verb=labels.filter({hasText:'Get-Command'});
    await verb.waitFor({state:'attached'});
    assert.match(await verb.getAttribute('data-tooltip'),/105 мс.*только название команды/s);
    assert.match(await labels.filter({hasText:'КомандаОшибка'}).getAttribute('data-tooltip'),/710 мс.*только статус команды/s);
    assert.equal(await thread.locator('details.am-tool').count(),0);

    // Windows feeds can have three same-kind operations with no displayable
    // target and a rejected shell request. Do not merge them or charge the
    // generation time to every file.
    chatFeed={task:{...localTask,state:'done',updated_at:at(28.45),finished_at:at(28.45)},items:[
      items[0],openCommand('runner','Qwen Code',''),
      ...Array.from({length:3},()=>harnessStep('local:harness:2:write_pending:3454:')),
      harnessStep('local:harness:2:write:30'),harnessStep('local:harness:2:write:30:slot=1'),
      harnessStep('local:harness:2:write:30:slot=2'),harnessStep('local:harness:3:bash_pending:729:python'),
      harnessStep('local:harness:3:bash_error:0'),finish('runner','',28.45)]};
    await page.evaluate(()=>window.messengerRefresh());
    for(let replay=0;replay<2;replay++){
      if(replay)await loadFixture(true);
      await labels.filter({hasText:'Запустить скрипт Python'}).waitFor({state:'attached'});
      assert.equal((await measured('Выполнение инструмента 30 мс')).filter(t=>t.includes('Шаг 2')).length,3);
      assert.equal((await measured('Запрос к модели 3,45 с')).length,1);
      assert.match((await measured('Шаг 3'))[0],/Выполнение инструмента <1 мс/);
      assert.equal(await thread.locator('div.am-tool').filter({hasText:/Запустить скрипт PythonОшибка/}).count(),1);
      assert.match(await labels.filter({hasText:'Запустить скрипт Python'}).getAttribute('data-tooltip'),/только название команды/);
      assert.equal(await labels.filter({hasText:/Ожидание инструмента|Результат не подтверждён/}).count(),0);
    }

    // Commands use the same labels and syntax highlighting as cloud tools.
    // Two Python launches in one turn must retain different commands on replay.
    const commands=['python tools/solve.py --seed 7','python -c "print(2 < 3)"'];
    chatFeed={task:{...localTask,state:'done',updated_at:at(28.46),finished_at:at(28.46)},items:[
      items[0],openCommand('runner',qwen,''),
      ...commands.map(command=>({...harnessStep('local:harness:1:bash_pending:98895:python'),text:'run_command '+command})),
      harnessStep('local:harness:1:bash_error:432:slot=1'),harnessStep('local:harness:1:bash:432'),
      finish('runner','',28.46)]};
    await page.evaluate(()=>window.messengerRefresh());
    for(let replay=0;replay<2;replay++){
      if(replay)await loadFixture(true);
      const actions=thread.locator('.am-tool-group').filter({hasText:'solve.py'});
      await actions.waitFor();
      if(!await actions.evaluate(e=>e.open))await actions.locator('summary.am-tool-group-label').click();
      assert.deepEqual(await labels.allTextContents(),['Запустить скрипт Python solve.py','Выполнить код PythonОшибка']);
      for(const row of await labels.all()){
        if(!await row.evaluate(e=>e.parentElement.open))await row.click();
      }
      await actions.locator('pre .am-syntax-name').first().waitFor();
      assert.deepEqual(await actions.locator('pre').allTextContents(),commands);
      assert.equal((await measured('Запрос к модели 98,9 с')).length,1);
      assert.doesNotMatch(await actions.textContent(),/Qwen Code|Шаг |Выполнение инструмента/);
      if(process.env.SCREENSHOT_DIR)await actions.screenshot({animations:'disabled',path:path.join(process.env.SCREENSHOT_DIR,process.env.BROWSER_ENGINE+'-commands.png')});
    }

    // Redacted previews keep the operation, without treating a marker as shell text.
    chatFeed={task:{...localTask,state:'done',updated_at:at(28.462),finished_at:at(28.462)},items:[
      items[0],openCommand('runner',qwen,''),
      {...harnessStep('local:harness:1:bash_pending:230:python -c'),text:'command_hidden'},
      harnessStep('local:harness:1:bash:42'),
      {...harnessStep('local:harness:2:bash_pending:250:python -c'),text:'run_command python -I -B -S -c "print(7)"'},
      harnessStep('local:harness:2:bash:40'),finish('runner','',28.462)]};
    await page.evaluate(()=>window.messengerRefresh());
    for(let replay=0;replay<2;replay++){
      if(replay)await loadFixture(true);
      const hidden=thread.locator('.am-tool pre').filter({hasText:'Команда скрыта для защиты данных'});
      await hidden.waitFor({state:'attached'});
      assert.equal(await hidden.textContent(),'python -c\nКоманда скрыта для защиты данных');
      assert.deepEqual(await labels.allTextContents(),['Выполнить код Python','Выполнить код Python']);
      assert.doesNotMatch(await thread.textContent(),/command_hidden/);
    }

    // A reply followed by a CLI failure must not blame a successful command.
    const series=Array.from({length:5},(_,i)=>'python check.py '+i);
    const pipeFailure='Codex CLI 1.0 — Программа завершилась, но потоки вывода не закрылись вовремя (stderr). Дочерний процесс ещё работает';
    chatFeed={task:{...localTask,state:'failed',updated_at:at(28.465),finished_at:at(28.465)},items:[
      items[0],openCommand('runner','Codex CLI 1.0',''),
      ...series.flatMap((command,i)=>[
        {...harnessStep('local:harness:'+(i+1)+':bash_pending:240:python'),text:'run_command '+command},
        harnessStep('local:harness:'+(i+1)+':bash:70')]),
      harnessStep('local:harness:6:reply:130'),finish('runner','failed',28.465),
      item('outcome',28.465,{state:'failed',text:'harness_error: '+pipeFailure+'; CLI error output'})]};
    await page.evaluate(()=>window.messengerRefresh());
    for(let replay=0;replay<2;replay++){
      if(replay)await loadFixture(true);
      const group=thread.locator('.am-tool-group').filter({hasText:'check.py'});
      await group.waitFor({state:'attached'});
      assert.deepEqual(await group.locator('pre').allTextContents(),series);
      assert.equal(await group.locator('.am-tool-group-title').textContent(),'5 команд, 1 ошибка');
      assert.equal(await group.getByText('Ошибка команды',{exact:true}).count(),0);
      assert.deepEqual(await group.locator('.am-tool .am-bad-text').allTextContents(),['Ответ не подтверждён']);
      await thread.getByText(pipeFailure,{exact:true}).waitFor();
      assert.match(await labels.filter({hasText:'Завершение ответа'}).getAttribute('data-tooltip'),/Шаг 6.*0,13 с/s);
    }

    // Keep a declined command distinct from a nonzero exit in the same turn.
    chatFeed={task:{...localTask,state:'done',updated_at:at(28.47),finished_at:at(28.47)},items:[
      items[0],openCommand('runner','Codex CLI',''),
      harnessStep('local:harness:1:bash_pending:240:node'),
      harnessStep('local:harness:1:bash_pending:240:python'),
      harnessStep('local:harness:2:stdin:175'),
      harnessStep('local:harness:1:bash_error::slot=1:declined'),
      {...harnessStep('local:harness:1:bash_error:32'),text:'command_exit:7'},
      harnessStep('local:harness:1:workspace::notConfigured'),finish('runner','',28.47)]};
    await page.evaluate(()=>window.messengerRefresh());
    for(let replay=0;replay<2;replay++){
      if(replay)await loadFixture(true);
      const refused=thread.locator('div.am-tool').filter({hasText:/Запустить скрипт PythonКоманда отклонена/});
      await refused.waitFor({state:'attached'});
      assert.equal(await refused.count(),1);
      assert.match(await refused.locator('.am-action-label').getAttribute('data-tooltip'),/только название команды/);
      assert.equal(await thread.locator('.am-tool').filter({hasText:/Ошибкаnode/}).count(),1);
      assert.equal(await thread.locator('.am-tool pre').filter({hasText:/node.*Изолированная среда Codex CLI в Windows не настроена.*Код выхода — 7/s}).count(),1);
      assert.equal(await refused.getByText('Код выхода', {exact:false}).count(),0);
      assert.equal(await thread.locator('.am-tool pre').filter({hasText:/python.*Изолированная среда/s}).count(),0);
      assert.equal(await thread.locator('.am-tool').filter({hasText:'Запрос к запущенной команде'}).count(),1);
    }

    // A continuation has its own step budget. A final summary or
    // compaction counts as a request but cannot consume a tool step.
    chatFeed={task:{...localTask,state:'done',updated_at:at(28.45),finished_at:at(28.45),
      telemetry:{calls:51,run_steps:50,step_limit:50,steps:[{step:51,action:'Итог без инструментов'}]}},items:[items[0],report]};
    await page.evaluate(()=>window.messengerRefresh());
    await page.locator('#answer-tokens').click();
    await page.locator('[data-telemetry-tab=overview]').click();
    await page.locator('#answer-step-budget').filter({hasText:'50 из 50'}).waitFor();
    await page.keyboard.press('Escape');

    chatFeed.task.telemetry={calls:53,run_steps:53,steps:[{step:53,action:'read_file'}]};
    chatFeed.task.updated_at=at(28.48);
    await page.evaluate(()=>window.messengerRefresh());
    await page.locator('#answer-tokens').click();
    await page.locator('#answer-step-budget').filter({hasText:'53 без лимита'}).waitFor();
    await page.keyboard.press('Escape');
    // A text-only reply has no tool disclosure. Keep measured phases in
    // the steps panel without turning an answer into a completed action.
    chatFeed={task:{...localTask,state:'done',updated_at:at(28.5),finished_at:at(28.5),
      telemetry:{steps:[{step:1,action:'Ответ модели',ttft_ms:414}]}},items:[items[0],
      openCommand('runner','OpenCode 1.19.6',''),harnessStep('local:harness:1:start:813'),
      harnessStep('local:harness:1:reply:1200'),finish('runner','OpenCode 1.19.6',28.4),report]};
    await page.evaluate(()=>window.messengerRefresh());
    const phase=page.locator('#answer-harness-timing');
    await phase.filter({hasText:/До первого запроса 813 мс.*Запрос к модели 1,2 с/s}).waitFor({state:'attached'});
    assert.equal(await labels.count(),0);
    assert.equal(await page.locator('#answer-step-budget').getAttribute('hidden'),'');
    await loadFixture(true);
    await phase.filter({hasText:'813 мс'}).waitFor({state:'attached'});
    await page.locator('#answer-tokens').click();
    await page.locator('[data-telemetry-tab=steps]').click();
    await phase.waitFor({state:'visible'});
    assert.equal(await page.locator('#answer-steps-body td').last().textContent(),'414 мс');
    await page.keyboard.press('Escape');
    // The next invocation has no measurements. Never reuse previous timings.
    chatFeed.items.push(openCommand('idle','Qwen Code 0.29.10',''),finish('idle','Qwen Code 0.29.10',28.6));
    chatFeed.task.updated_at=at(28.7);
    await page.evaluate(()=>window.messengerRefresh());
    await phase.filter({hasText:'813 мс'}).waitFor({state:'detached'});
    assert.ok(await phase.isHidden());

    chatFeed={task:{...task,agent:'codex',agent_computer:'pc1',state:'done',updated_at:at(28.9),finished_at:at(28.9),
      telemetry:{steps:[{step:1,action:'run_command',agent_ms:700,round_trip_ms:879},
        {step:2,action:'script',agent_ms:500,round_trip_ms:650}]}},items:[items[0],report]};
    await page.evaluate(()=>window.messengerRefresh());
    await page.locator('#answer-tokens').click();
    await page.locator('[data-telemetry-tab=steps]').click();
    await page.locator('#answer-steps-body td').filter({hasText:'879 мс'}).waitFor();
    assert.deepEqual(await page.locator('#answer-steps-body td').allTextContents(),['1','Выполнение команды','700 мс','879 мс',
      '2','Выполнение кода','500 мс','650 мс']);
    await page.keyboard.press('Escape');

    chatFeed={task:{...localTask,updated_at:at(29)},items:[items[0],
      item('command_start',-125,{title:'vcs',text:'run_command cm find changeset'})]};
    await page.evaluate(()=>window.messengerRefresh());
    await labels.filter({hasText:/команду cm/}).waitFor({state:'attached'});
    chatFeed.items.push(finish('vcs','run_command cm find changeset',29));
    chatFeed.task.updated_at=at(30);
    await page.evaluate(()=>window.messengerRefresh());
    await thread.locator('.am-turn-phase').filter({hasText:'Ожидаем ответ'}).waitFor();
    const list=Array.from({length:10},(_,i)=>'fixture-change-'+(100+i)).join('\n');
    chatFeed.items.push(item('text_delta',30,{author:'worker',text:list}),item('report',31,{text:'Done',verified:true}));
    chatFeed.task={...chatFeed.task,state:'done',updated_at:at(31),finished_at:at(31)};
    await page.evaluate(()=>window.messengerRefresh());
    await thread.getByText(/fixture-change-109/).waitFor({state:'attached'});
    await loadFixture(true);
    await thread.getByText(/fixture-change-109/).waitFor({state:'attached'});
    chatFeed.items.at(-1).text=list;
    chatFeed.task.updated_at=at(32);
    await page.evaluate(()=>window.messengerRefresh());
    await thread.getByText(/fixture-change-109/).waitFor({state:'attached'});
    assert.equal((await thread.textContent()).match(/fixture-change-1\d\d/g).length,10);
    assert.deepEqual(browserErrors,[]);
    console.log('Compact chat work, disclosures, single reply, and ignored legacy preferences passed');
  } finally {
    await browser.close();
  }
})().catch(error=>{console.error(error);process.exitCode=1;});
