// Simulate one recovery tick without waiting for the wall clock.
const assert=require('node:assert/strict');
const fs=require('node:fs/promises');
const path=require('node:path');
const {projects,reply}=require('./check-window-project-split.cjs');
const playwright=require(process.env.PLAYWRIGHT_MODULE||'playwright');
const engine=process.env.BROWSER_ENGINE||'chromium';
const assets=path.resolve(__dirname,'../internal/localui/assets');
(async()=>{
  const browser=await playwright[engine].launch();
  const reads=[],feeds=[],errors=[],waiting=new Map();
  let blockBoard;
  const tasks=['game-1','game-2','game-4','tools-1'];
  const panes=tasks.map(id=>({id,title:id,project:id.split('-')[0],placement:'alongside'}));
  try{
    const page=await browser.newPage({viewport:{width:1640,height:940}});
    page.setDefaultTimeout(6000);
    page.on('pageerror',e=>errors.push(e.message));
    await page.addInitScript(panes=>{
      const now=Date.now;
      Date.now=()=>now()+(window.top.advance||0);
      if(window!==window.top)return;
      localStorage.setItem('kotel-task-panes',JSON.stringify(panes));
      localStorage.setItem('messenger-project','game');
      localStorage.setItem('kotel-pane-layout','grid');
      const every=window.setInterval;
      window.setInterval=(fn,ms,...args)=>{
        if(fn.name==='pollWindowViews'){window.tick=fn;return 0;}
        return every(fn,ms,...args);
      };
    },panes);
    await page.route('http://127.0.0.1:18736/**',async route=>{
      const url=new URL(route.request().url()),q=url.searchParams,p=url.pathname;
      const project=q.get('project')||'game';
      if(p==='/api/window-changes'){
        const task=q.get('task');
        if(q.has('window')){
          waiting.set(task,route);
          return;
        }
        return route.fulfill({json:{window:'one',feed:'first'}});
      }
      if(p==='/api/window'){reads.push(project);if(blockBoard)await blockBoard;}
      if(p==='/api/task')feeds.push(q.get('id'));
      if(p.startsWith('/api/')){
        const json=reply(url,project,projects);
        if(p==='/api/window')json.change_watch=true;
        return route.fulfill({json});
      }
      if(p==='/'||p==='/task-pane'){
        const body=(await fs.readFile(path.join(assets,'index.html'),'utf8'))
          .replace('id="am-concept"','id="am-concept" class="am-task-sidebar-preview"');
        return route.fulfill({contentType:'text/html; charset=utf-8',body});
      }
      if(!/^\/(fonts\/)?[a-zA-Z0-9_.-]+$/.test(p))return route.abort();
      return route.fulfill({path:path.join(assets,p.slice(1))});
    });
    await page.goto('http://127.0.0.1:18736/#fixture');
    await page.locator('.am-pane-cell iframe[data-ready][data-chat-presented]:visible').first().waitFor();
    const ready=async()=>{
      for(let i=0;i<200;i++){
        if(tasks.every(id=>waiting.has(id)))return;
        await page.waitForTimeout(10);
      }
      assert.fail('Missing task watch '+tasks.filter(id=>!waiting.has(id)).join(','));
    };
    await ready();
    reads.length=0;feeds.length=0;
    const updated=project=>page.waitForResponse(r=>{
      const url=new URL(r.url());
      return url.pathname==='/api/window'&&url.searchParams.get('project')===project;
    });
    await Promise.all([updated('game'),updated('tools'),page.evaluate(()=>{window.advance=16000;window.tick();})]);
    // An individual task change must not have to wait for the next snapshot.
    const watch=waiting.get('game-2');
    waiting.delete('game-2');
    await watch.fulfill({json:{window:'one',feed:'second'}});
    await ready();
    assert.deepEqual(reads.sort(),['game','tools']);
    assert.deepEqual(feeds,['game-2']);
    // Three independent watches can report the same board revision.
    // Hold its response until all three have had a chance to request it.
    reads.length=feeds.length=0;
    let release;
    blockBoard=new Promise(resolve=>{release=resolve;});
    const board=updated('game');
    await Promise.all(['game-1','game-2','game-4'].map(id=>{
      const route=waiting.get(id);
      waiting.delete(id);
      return route.fulfill({json:{window:'two',feed:id==='game-2'?'second':'first'}});
    }));
    await page.waitForTimeout(200);
    release();blockBoard=null;
    await board;await ready();
    assert.deepEqual(reads,['game']);
    assert.deepEqual(feeds,[]);
    assert.deepEqual(errors,[]);
    console.log(engine+': one snapshot per project revision, four independent task watches');
  }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
