window.paaMeetingMedia = function media(root,input,status){
 const L=(fa,en)=>paaLocalized(fa,en);
 const bar=root.querySelector('[data-m=media]');
 const video=root.querySelector('video');
 let stream,rec,enabled=false,epoch=0;
 const synth=window.speechSynthesis;
 const button=(text,handler)=>{
  const b=document.createElement('button');
  b.type='button';b.className='btn ghost';b.textContent=text;
  b.setAttribute('aria-pressed','false');
  b.onclick=handler;bar.append(b);
  return b;
 };
 const camera=button(L('دوربین','Camera'),async()=>{
  if(stream){stopCamera();return}
  const turn=epoch;
  camera.disabled=true;
  try{
   const next=await navigator.mediaDevices.getUserMedia({video:{width:{ideal:320},height:{ideal:240}},audio:false});
   if(turn!==epoch||!root.isConnected){next.getTracks().forEach(t=>t.stop());return}
   stream=next;video.srcObject=stream;video.muted=true;video.hidden=false;
   stream.getVideoTracks()[0].onended=stopCamera;
   camera.setAttribute('aria-pressed','true');await video.play();
  }catch{stopCamera();status(L('دوربین در دسترس نیست. عکس پروفایل نمایش داده می‌شود.','Camera unavailable. Using profile image.'))}
  finally{camera.disabled=false}
 });
 function stopCamera(){
  stream?.getTracks().forEach(t=>t.stop());stream=null;
  video.srcObject=null;video.hidden=true;camera.setAttribute('aria-pressed','false');
 }
 const voices=()=>synth?.getVoices().filter(v=>v.localService&&v.lang.toLowerCase().startsWith(L('fa','en')))||[];
 const audio=button(L('خواندن پاسخ‌ها','Read replies'),()=>{
  if(!enabled&&!voices().length)return status(L('صدای محلی مناسب این زبان روی دستگاه موجود نیست.','No local voice for this language.'));
  enabled=!enabled;audio.setAttribute('aria-pressed',String(enabled));
  if(!enabled)silence();
 });
 const mic=button(L('دیکته محلی','Local dictation'),async()=>{
  if(rec){rec.stop();return}
  const R=window.SpeechRecognition;
  const lang=L('fa-IR','en-US'),turn=epoch;
  mic.disabled=true;
  try{
   if(!R||!('processLocally' in R.prototype)||!R.available||!navigator.mediaDevices)throw Error();
   // An exposed speech API alone does not mean a redirected microphone exists.
   const inputs=await navigator.mediaDevices.enumerateDevices();
   if(!inputs.some(d=>d.kind==='audioinput')||turn!==epoch)return status(L('میکروفون پیدا نشد. تایپ فعال است.','No microphone found. Typing remains available.'));
   if(await R.available({langs:[lang],processLocally:true})!=='available')throw Error();
   if(turn!==epoch||!root.isConnected)return;
   const r=new R();r.processLocally=true;
   if(!r.processLocally)throw Error();
   r.lang=lang;r.continuous=false;r.interimResults=false;
   r.onresult=e=>{
    if(turn!==epoch||!root.isConnected)return;
    input().value=(input().value+' '+e.results[0][0].transcript).trim().slice(0,4000);
    input().focus();
   };
   r.onerror=()=>status(L('دیکته متوقف شد. می‌توانید تایپ کنید.','Dictation stopped. You can type instead.'));
   r.onend=()=>{rec=null;mic.setAttribute('aria-pressed','false')};
   silence();r.start();rec=r;mic.setAttribute('aria-pressed','true');
  }catch{status(L('دیکته محلی در این مرورگر یا زبان در دسترس نیست.','Local dictation unavailable for this browser or language.'))}
  finally{mic.disabled=false}
 });
 function silence(){
  if(enabled||audio.dataset.queued==='yes')synth?.cancel();
  audio.dataset.queued='';
  root.querySelectorAll('.mt-voice').forEach(n=>n.classList.remove('mt-voice'));
 }
 function speak(msg,keys){
  if(!enabled||rec||!root.isConnected)return;
  const list=voices();if(!list.length)return;
  const idx=Math.max(0,keys.indexOf(msg.role));
  const utter=new SpeechSynthesisUtterance(msg.text);
  utter.voice=list[idx%list.length];utter.lang=utter.voice.lang;
  const tile=root.querySelector(`[data-role="${keys[idx]}"]`);
  utter.onstart=()=>tile?.classList.add('mt-voice');
  utter.onend=utter.onerror=()=>tile?.classList.remove('mt-voice');
  audio.dataset.queued='yes';synth.speak(utter);
 }
 const close=()=>{epoch++;rec?.abort();rec=null;mic.setAttribute('aria-pressed','false');stopCamera();silence();enabled=false;audio.setAttribute('aria-pressed','false')};
 const hide=()=>{if(document.hidden)close()};
 document.addEventListener('visibilitychange',hide);
 return {speak,silence,close(){document.removeEventListener('visibilitychange',hide);close()}};
};
