// Check actual corner pixels. A dialog backdrop and a hovered close button
// paint outside the main window's rounded overflow clip.
const assert=require('node:assert/strict');
const fs=require('node:fs/promises');
const path=require('node:path');
const {projects,reply}=require('./check-window-project-split.cjs');
const playwright=require(process.env.PLAYWRIGHT_MODULE||'playwright');
const engine=process.env.BROWSER_ENGINE||'chromium';
const assets=path.resolve(__dirname,'../internal/localui/assets');

async function checkCorners(page,state,expected){
  const png=await page.screenshot({omitBackground:true});
  const pixels=await page.evaluate(async data=>{
    const img=new Image();
    img.src='data:image/png;base64,'+data;
    await img.decode();
    const canvas=document.createElement('canvas');
    canvas.width=img.width;
    canvas.height=img.height;
    const ctx=canvas.getContext('2d');
    ctx.drawImage(img,0,0);
    const alpha=(x,y)=>ctx.getImageData(x,y,1,1).data[3];
    const w=img.width-1,h=img.height-1;
    return [alpha(0,0),alpha(w,0),alpha(0,h),alpha(w,h),alpha(w/2,h/2)];
  },png.toString('base64'));
  assert.deepEqual(pixels,[expected,expected,expected,expected,255],state);
}

(async()=>{
  const browser=await playwright[engine].launch();
  try{
    for(const colorScheme of ['light','dark']){
      const page=await browser.newPage({viewport:{width:960,height:720},colorScheme});
      page.setDefaultTimeout(6000);
      await page.addInitScript(()=>{
        window.amDesktop='linux';
        window.amFrameless=true;
        window.amTransparentWindow=true;
        window.amWindow=()=>{};
      });
      await page.route('**/*',async route=>{
        const url=new URL(route.request().url()),p=url.pathname;
        if(url.hostname!=='fixture.test')return route.abort();
        if(p.startsWith('/api/'))return route.fulfill({json:reply(url,'game',projects)});
        if(p==='/'){
          const html=await fs.readFile(path.join(assets,'index.html'),'utf8');
          return route.fulfill({contentType:'text/html; charset=utf-8',
            body:html.replace('id="am-concept"','id="am-concept" class="am-task-sidebar-preview"')});
        }
        if(!/^\/(fonts\/)?[a-zA-Z0-9_.-]+$/.test(p))return route.abort();
        return route.fulfill({path:path.join(assets,p.slice(1))});
      });
      await page.goto('https://fixture.test/#test');
      await page.locator('#boot-cover').waitFor({state:'hidden'});
      await checkCorners(page,colorScheme+' window',0);
      await page.locator('.am-window-close').hover();
      await checkCorners(page,colorScheme+' hover',0);
      await page.click('#settings-open');
      await page.locator('#settings-dialog[open]').waitFor();
      await checkCorners(page,colorScheme+' settings',0);
      await page.evaluate(()=>document.getElementById('restart-dialog').showModal());
      await checkCorners(page,colorScheme+' nested alert',0);
      await page.evaluate(()=>document.documentElement.classList.add('am-window-maximized'));
      await checkCorners(page,colorScheme+' maximized',255);
      await page.evaluate(()=>document.documentElement.classList.remove('am-window-maximized'));
      await checkCorners(page,colorScheme+' restored',0);
      await page.close();
    }
    console.log(engine,'transparent frame passed');
  }finally{await browser.close();}
})().catch(error=>{console.error(error);process.exitCode=1;});
