'use strict';

// One microphone for all panes. Only mono 16 kHz PCM goes to the local recognizer.
window.createDesktopDictation=function(token){
  const rate=16000;
  const auth={Authorization:'Bearer '+token};
  let active=null,closed=false,models=null,refresh,actions=Promise.resolve();
  const publish=state=>window.messengerDictationModels?.(state);
  const emit=(job,event,text='')=>window.messengerDictationEvent?.({id:job.id,event,text});
  function release(job){
    clearTimeout(job.timer);
    job.stream?.getTracks().forEach(track=>track.stop());
    job.node?.disconnect();
    job.source?.disconnect();
    if(job.context)void job.context.close().catch(()=>{});
    job.context=job.source=job.node=job.stream=null;
  }
  function finish(job,event,text){
    if(active!==job)return;
    active=null;
    job.controller.abort();
    release(job);
    emit(job,event,text);
  }
  function update(message){
    clearTimeout(refresh);
    actions=actions.then(async()=>{
      if(closed)return;
      const {action,model,enabled}=message;
      if(active&&(action==='select'||action==='remove-model'&&model===models?.selected)){
        publish({...models,models:models.models.map(row=>row.id===model&&action==='remove-model'?
          {...row,removalError:'recording'}:row)});
        return;
      }
      const options=action==='models'?{}:{method:'POST',body:JSON.stringify({action,model,enabled})};
      const response=await fetch('/api/dictation',{...options,headers:{...auth,'Content-Type':'application/json'},signal:AbortSignal.timeout(8000)});
      if(!response.ok)throw Error();
      const state=await response.json();
      if(closed)return;
      models=state;
      publish(state);
      clearTimeout(refresh);
      if(state.models.some(row=>['downloading','installing'].includes(row.state)))
        refresh=setTimeout(()=>update({action:'models'}),400);
    }).catch(()=>{
      if(!closed)publish({supported:false,enabled:false,ready:false,models:[]});
    });
  }
  function testWave(samples){
    const wave=new Uint8Array(44+samples.byteLength),header=new DataView(wave.buffer);
    for(const [index,name] of [[0,'RIFF'],[8,'WAVEfmt '],[36,'data']])
      wave.set(new TextEncoder().encode(name),index);
    for(const [offset,value] of [[4,wave.length-8],[16,16],[24,rate],[28,rate*2],[40,samples.byteLength]])
      header.setUint32(offset,value,true);
    for(const [offset,value] of [[20,1],[22,1],[32,2],[34,16]])header.setUint16(offset,value,true);
    wave.set(new Uint8Array(samples.buffer,0,samples.byteLength),44);
    let data='';
    for(let i=0;i<wave.length;i+=8192)data+=String.fromCharCode(...wave.subarray(i,i+8192));
    return btoa(data);
  }
  async function stop(job){
    if(active!==job||job.processing)return;
    job.processing=true;
    release(job);
    const pcm=job.samples.subarray(0,job.length);
    if(!pcm.length)return finish(job,'empty');
    emit(job,'processing');
    if(job.test){
      emit(job,'microphone-audio',testWave(pcm));
      if(!models?.ready)return finish(job,'microphone-ready');
    }
    if(!job.audible)return finish(job,'empty');
    job.timer=setTimeout(()=>finish(job,'failed'),190000);
    try{
      const response=await fetch('/api/dictation/transcribe?language='+encodeURIComponent(job.language),{
        method:'POST',headers:{...auth,'Content-Type':'application/octet-stream'},body:pcm,signal:job.controller.signal
      });
      if(!response.ok)return finish(job,response.status===409?'model-not-ready':'failed');
      const text=(await response.json()).text.trim();
      finish(job,text?'text':'empty',text);
    }catch(_){finish(job,'failed');}
  }
  // Integrate over each output sample interval. Carry fractional input across
  // callbacks so 44.1 kHz and 48 kHz devices produce the same recording length.
  function append(job,block){
    if(active!==job||job.processing||!block.length)return;
    const sourceRate=job.context.sampleRate;
    let power=0;
    for(const value of block){
      power+=value*value;
      let left=rate;
      while(left>0){
        const part=Math.min(left,sourceRate-job.phase);
        job.sum+=value*part;
        job.phase+=part;
        left-=part;
        if(job.phase===sourceRate){
          job.samples[job.length++]=Math.max(-32768,Math.min(32767,Math.round(job.sum*32768/sourceRate)));
          job.phase=job.sum=0;
          if(job.length===job.samples.length)break;
        }
      }
      if(job.length===job.samples.length)break;
    }
    if(power/block.length>0.0000063){job.last=job.length;job.audible=true;}
    if(!job.test)emit(job,'level',String(Math.min(100,Math.sqrt(power/block.length)*700)));
    if(job.length===job.samples.length||job.silence&&job.length-job.last>=job.silence*rate)void stop(job);
  }
  async function start(message){
    if(active)finish(active,'cancelled');
    const test=message.action==='test-microphone',seconds=test?10:60;
    const job=active={id:message.id,test,language:message.language,silence:test?0:message.silence,
      samples:new Int16Array(seconds*rate),length:0,phase:0,sum:0,last:0,controller:new AbortController()};
    try{
      if(!navigator.mediaDevices?.getUserMedia)return finish(job,'microphone-unavailable');
      const ctx=job.context=new AudioContext();
      const resumed=ctx.resume();
      resumed.catch(()=>{});
      const stream=await navigator.mediaDevices.getUserMedia({audio:true});
      if(active!==job){stream.getTracks().forEach(track=>track.stop());return;}
      job.stream=stream;
      // Do not keep a granted track live if audio setup stalls.
      job.timer=setTimeout(()=>finish(job,'microphone-unavailable'),10000);
      const track=stream.getAudioTracks()[0];
      if(!track||track.readyState==='ended')return finish(job,'microphone-unavailable');
      track.onended=()=>{if(!job.processing)finish(job,'microphone-unavailable');};
      await resumed;
      if(active!==job)return;
      job.source=ctx.createMediaStreamSource(stream);
      if(ctx.audioWorklet){
        await ctx.audioWorklet.addModule('/dictation-processor.js');
        if(active!==job)return;
        job.node=new AudioWorkletNode(ctx,'kotel-dictation',{channelCount:1,channelCountMode:'explicit'});
        job.node.port.onmessage=e=>append(job,e.data);
        job.node.onprocessorerror=()=>{if(!job.processing)finish(job,'microphone-unavailable');};
      }else{
        // Older system WebKit builds have no AudioWorklet.
        job.node=ctx.createScriptProcessor(1024,1,1);
        job.node.onaudioprocess=e=>append(job,e.inputBuffer.getChannelData(0));
      }
      job.source.connect(job.node);
      job.node.connect(ctx.destination);
      clearTimeout(job.timer);
      job.timer=setTimeout(()=>void stop(job),seconds*1000);
      emit(job,'recording',test?'10':'');
    }catch(e){
      finish(job,['NotAllowedError','SecurityError'].includes(e.name)?'microphone-denied':'microphone-unavailable');
    }
  }
  window.addEventListener('pagehide',()=>{
    closed=true;
    clearTimeout(refresh);
    if(active)finish(active,'cancelled');
  });
  return {postMessage(message){
    if(closed)return;
    switch(message.action){
      case 'start':case 'test-microphone':void start(message);break;
      case 'stop':if(active&&active.id===message.id)void stop(active);break;
      case 'cancel':if(active&&active.id===message.id)finish(active,'cancelled');break;
      default:update(message);
    }
  }};
};
