// Feed a tone through Web Audio and the desktop bridge, without a microphone or a model.
const assert=require('node:assert/strict');
const fs=require('node:fs/promises');
const path=require('node:path');
const {projects,reply}=require('./check-window-project-split.cjs');
const assets=path.resolve(__dirname,'../internal/localui/assets');

(async()=>{
  const playwright=require(process.env.PLAYWRIGHT_MODULE||'playwright');
  const browser=await playwright[process.env.BROWSER_ENGINE||'chromium'].launch();
  // Worklet fetches may bypass Playwright interception.
  const processor=await fs.readFile(path.join(assets,'dictation-processor.js'));
  const server=require('node:http').createServer((req,res)=>{
    if(req.url!=='/dictation-processor.js'){res.writeHead(404);res.end();return;}
    res.writeHead(200,{'Content-Type':'text/javascript'});
    res.end(processor);
  });
  await new Promise(resolve=>server.listen(0,'127.0.0.1',resolve));
  const origin='http://127.0.0.1:'+server.address().port;
  try{
    const page=await browser.newPage({viewport:{width:1200,height:800}});
    page.setDefaultTimeout(9000);
    const errors=[],writes=[],recordings=[];
    page.on('pageerror',e=>errors.push(e.message));
    await page.addInitScript(()=>{
      window.amDesktop='linux';
      window.tracks=[];
      window.sources=[];
      Object.defineProperty(navigator,'mediaDevices',{value:{async getUserMedia({audio,video}){
        if(!audio||video)throw Error('wrong device');
        if(window.fail)throw new DOMException('fixture',window.fail);
        const context=new AudioContext(),tone=context.createOscillator(),dest=context.createMediaStreamDestination();
        tone.connect(dest);
        tone.start();
        window.sources.push({context,tone,dest});
        const track=dest.stream.getAudioTracks()[0];
        window.tracks.push(track);
        if(window.delay)await new Promise(resolve=>window.releaseMic=resolve);
        return dest.stream;
      }}});
    });
    const model={id:'whisper-tiny',name:'Whisper Tiny',size:77691713,state:'installed'};
    await page.route(origin+'/**',async route=>{
      const req=route.request(),url=new URL(req.url());
      if(url.pathname==='/api/dictation'){
        assert.equal(req.headers().authorization,'Bearer preview-only');
        return route.fulfill({json:{enabled:true,ready:true,supported:true,selected:model.id,models:[model]}});
      }
      if(url.pathname==='/api/dictation/transcribe'){
        assert.equal(req.headers().authorization,'Bearer preview-only');
        assert.equal(req.headers()['content-type'],'application/octet-stream');
        const pcm=req.postDataBuffer();
        assert(pcm.length>0&&pcm.length<=1920000&&pcm.length%2===0&&pcm.some(x=>x!==0));
        recordings.push(pcm.length);
        if(recordings.length===2)return route.fulfill({status:422,body:'recognition failed'});
        return route.fulfill({json:{text:'  Привет мир  '}});
      }
      if(url.pathname.startsWith('/api/')){
        if(url.pathname==='/api/task-metadata-notices')return route.fulfill({json:{ok:true,result:[]}});
        if(req.method()==='POST')writes.push(url.pathname);
        return route.fulfill({json:reply(url,url.searchParams.get('project')||'game',projects)});
      }
      if(url.pathname==='/'){
        const body=(await fs.readFile(path.join(assets,'index.html'),'utf8'))
          .replace('id="am-concept"','id="am-concept" class="am-task-sidebar-preview"')
          .replace('<script src="/app.js"','<script src="/desktop-dictation.js" defer></script><script src="/app.js"');
        return route.fulfill({contentType:'text/html; charset=utf-8',body});
      }
      return route.fulfill({path:path.join(assets,url.pathname.slice(1))});
    });
    await page.goto(origin+'/#preview-only');
    await page.getByText('Сообщение из game').waitFor();
    const mic=page.locator('#compose .am-dictation-button'),input=page.locator('#answer-text');
    await input.fill('до заменить после');
    await input.evaluate(el=>el.setSelectionRange(3,11));
    await mic.click();
    await page.waitForFunction(()=>[...document.querySelectorAll('#compose .am-dictation-meter > *')].some(b=>Number(b.style.getPropertyValue('--am-dictation-level'))>0));
    await mic.click();
    await page.waitForFunction(()=>document.querySelector('#answer-text').value==='до Привет мир после');
    await input.focus();
    await page.keyboard.press('Control+Shift+d');
    await page.locator('#compose .am-dictation-meter:visible').waitFor();
    await page.keyboard.press('Escape');
    await page.evaluate(()=>window.delay=true);
    await mic.click();
    await page.waitForFunction(()=>window.releaseMic);
    await page.keyboard.press('Escape');
    await page.evaluate(()=>{window.releaseMic();window.delay=false;});
    await page.waitForFunction(()=>tracks.length===3&&tracks.every(t=>t.readyState==='ended'));
    for(const [code,label] of [['NotAllowedError','Разрешите Котлу доступ к микрофону'],['NotFoundError','Микрофон недоступен.']]){
      await page.evaluate(v=>window.fail=v,code);
      await mic.click();
      await page.getByText(label).waitFor();
    }
    await page.evaluate(()=>window.fail='');
    await mic.click();
    await page.waitForFunction(()=>[...document.querySelectorAll('#compose .am-dictation-meter > *')].some(b=>Number(b.style.getPropertyValue('--am-dictation-level'))>0));
    await mic.click();
    await page.getByText('Не удалось распознать речь',{exact:true}).waitFor();
    assert.equal(await input.inputValue(),'до Привет мир после');
    assert.equal(recordings.length,2);
    assert(await page.evaluate(()=>tracks.every(t=>t.readyState==='ended')));
    assert.deepEqual(writes,[]);
    assert.deepEqual(errors,[]);
    console.log('Desktop dictation passed');
  }finally{await browser.close();server.close();}
})().catch(err=>{console.error(err);process.exitCode=1;});
