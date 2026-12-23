// Use Chromium's virtual input. The actual capture, worklet, local handler
// and recognizer must run, including when a second recording is cancelled.
const assert=require('node:assert/strict');
const fs=require('node:fs');
const {projects,reply}=require('./check-window-project-split.cjs');
const {chromium}=require(process.env.PLAYWRIGHT_MODULE||'playwright');

(async()=>{
  const [origin,source]=process.argv.slice(2);
  const wav=fs.readFileSync(source);
  assert.equal(wav.toString('ascii',0,4),'RIFF');
  // The test synthesizer emits mono PCM16 with a 44-byte header. The
  // virtual device starts before the worklet. Allow time to click and
  // start speaking, just as a person would after seeing the meter.
  assert.equal(wav.toString('ascii',36,40),'data');
  assert.equal(wav.readUInt32LE(40),wav.length-44);
  const bytesPerSecond=wav.readUInt32LE(28);
  const duration=(wav.length-44)/bytesPerSecond;
  assert(duration>1&&duration<12);
  const capture=Buffer.concat([wav.subarray(0,44),Buffer.alloc(bytesPerSecond),wav.subarray(44)]);
  capture.writeUInt32LE(capture.length-8,4);
  capture.writeUInt32LE(capture.length-44,40);
  const inputPath=source+'.capture.wav';
  fs.writeFileSync(inputPath,capture,{flag:'wx',mode:0o600});
  const browser=await chromium.launch({
    channel:process.platform==='win32'?'msedge':undefined,
    args:['--use-fake-device-for-media-stream','--use-fake-ui-for-media-stream',
      '--use-file-for-fake-audio-capture='+inputPath+'%noloop']
  });
  try {
    const page=await browser.newPage({locale:'ru-RU',viewport:{width:1200,height:800}});
    const errors=[],writes=[];
    let requests=0;
    page.on('pageerror',error=>errors.push(error.message));
    await page.addInitScript(platform=>{
      window.amDesktop=platform;
      const media=navigator.mediaDevices;
      const get=media.getUserMedia.bind(media);
      window.tracks=[];
      media.getUserMedia=async constraints=>{
        const stream=await get(constraints);
        window.tracks.push(...stream.getTracks());
        return stream;
      };
    },process.platform==='win32'?'windows':'linux');
    await page.route(origin+'/api/**',route=>{
      const req=route.request(),url=new URL(req.url());
      if(url.pathname==='/api/dictation/transcribe')requests++;
      if(url.pathname.startsWith('/api/dictation'))return route.continue();
      if(url.pathname==='/api/task-metadata-notices'&&req.postData()==='{}')
        return route.fulfill({json:{ok:true,result:[]}});
      if(req.method()!=='GET')writes.push(url.pathname);
      return route.fulfill({json:reply(url,url.searchParams.get('project')||'game',projects)});
    });
    await page.goto(origin+'/#dictation-fixture');
    await page.getByText('Сообщение из game').waitFor();
    const mic=page.locator('#compose .am-dictation-button'),input=page.locator('#answer-text');
    const recording=page.locator('#compose .am-dictation-meter:visible');
    await input.fill('до заменить после');
    await input.evaluate(el=>el.setSelectionRange(3,11));
    const result=page.waitForResponse(r=>r.url().startsWith(origin+'/api/dictation/transcribe'),{timeout:120000});
    await mic.click();
    await recording.waitFor();
    // Give the file-backed device time to play the sentence.
    await page.waitForTimeout(Math.ceil((duration+1)*1000)+400);
    if(await recording.isVisible())await mic.click();
    const response=await result;
    assert.equal(response.status(),200);
    const text=(await response.json()).text.trim();
    console.log('Recognized fixture:',text);
    assert.match(text,/проверк/iu);
    assert.match(text,/русск/iu);
    await page.waitForFunction(value=>document.querySelector('#answer-text').value===value,'до '+text+' после');
    await input.focus();
    await page.keyboard.press('Control+Shift+d');
    await recording.waitFor();
    await page.keyboard.press('Escape');
    await page.waitForFunction(()=>window.tracks.length===2&&window.tracks.every(t=>t.readyState==='ended'));
    assert.equal(await input.inputValue(),'до '+text+' после');
    assert.equal(requests,1);
    assert.deepEqual(errors,[]);
    assert.deepEqual(writes,[]);
  }finally{await browser.close();}
})().catch(err=>{console.error(err);process.exitCode=1;});
