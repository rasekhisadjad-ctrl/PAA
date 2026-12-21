// The AudioContext resamples the microphone to 16 kHz. Send batches off the render thread.
class MeetingPCM extends AudioWorkletProcessor {
 constructor(){
  super();
  this.block=new Int16Array(2048);this.used=0;
  this.port.onmessage=()=>{this.flush();this.port.postMessage(null)};
 }
 flush(){
  if(!this.used)return;
  const pcm=this.block.slice(0,this.used);
  this.port.postMessage(pcm,[pcm.buffer]);this.used=0;
 }
 process(inputs){
  const samples=inputs[0]?.[0];
  if(samples)for(const sample of samples){
   this.block[this.used++]=Math.round(Math.max(-1,Math.min(1,sample))*32767);
   if(this.used===this.block.length)this.flush();
  }
  return true;
 }
}
registerProcessor('meeting-pcm',MeetingPCM);
