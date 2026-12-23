'use strict';
// Pass only mono input to the window. Leave all output channels silent.
class DictationProcessor extends AudioWorkletProcessor {
  constructor(){
    super();
    this.block=new Float32Array(1024);
    this.used=0;
  }
  process(inputs){
    const channel=inputs[0]?.[0];
    if(channel)for(const sample of channel){
      this.block[this.used++]=sample;
      if(this.used===this.block.length){
        this.port.postMessage(this.block);
        this.used=0;
      }
    }
    return true;
  }
}
registerProcessor('kotel-dictation',DictationProcessor);
