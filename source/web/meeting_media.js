window.paaMeetingMedia = function media(root,input,status){
 const L=(fa,en)=>paaLocalized(fa,en);
 const bar=root.querySelector('[data-m=media]');
 const video=root.querySelector('video');
 let stream,rec,enabled=false,epoch=0,sequence=0;
 const q=k=>root.querySelector('[data-m="'+k+'"]');
 const chosen=new Map();
 let pulse;
 function refresh(){
  const target=q('voice'),id=q('voiceRole').value;
  if(!target?.replaceChildren||!id)return;
  target.replaceChildren(new Option(L('صدای خودکار','Automatic voice'),''));
  for(const v of voices())target.add(new Option(v.name,v.voiceURI));
  target.value=chosen.get(id)||'';
 }
 function unlink(){synth?.removeEventListener?.('voiceschanged',refresh)}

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
   if(turn!==epoch||document.hidden||!root.isConnected){next.getTracks().forEach(t=>t.stop());return}
   stream=next;
   for(const track of next.getVideoTracks())track.onended=()=>{if(stream===next)stopCamera()};
   video.srcObject=stream;video.muted=true;video.hidden=false;

   camera.setAttribute('aria-pressed','true');await video.play();
  }catch{stopCamera();status(L('دوربین در دسترس نیست. عکس پروفایل نمایش داده می‌شود.','Camera unavailable. Using profile image.'))}
  finally{camera.disabled=false}
 });
 function stopCamera(){
  stream?.getTracks().forEach(t=>t.stop());stream=null;
  video.srcObject=null;video.hidden=true;camera.setAttribute('aria-pressed','false');
 }
 const voices=()=>synth?.getVoices().filter(v=>v.localService&&v.lang.toLowerCase().startsWith(L('fa','en')))||[];
 if(q('voiceRole')&&q('voice')&&q('voiceRole').addEventListener){
  q('voiceRole').onchange=refresh;
  q('voice').onchange=()=>chosen.set(q('voiceRole').value,q('voice').value);
  synth?.addEventListener?.('voiceschanged',refresh);
 }
 let output,queue=Promise.resolve(),warn=status,unavailable=false;
 function label(){
  audio.setAttribute('aria-pressed',String(enabled));
  audio.textContent=enabled?L('قطع صدا','Mute'):L('پخش صدا','Play replies');
 }
 function enable(notify=status){warn=notify;enabled=true;unavailable=false;label()}
 const audio=button(L('پخش صدا','Play replies'),()=>{
  if(enabled){enabled=false;silence();label();return}
  if(!voices().length&&!root.isConnected)return status(L('صدای محلی موجود نیست.','No local voice.'));
  enable(warn);warn('');
  if(!voices().length)warn(L('پخش به صدای فارسی محلی نیاز دارد.','Local voice required for speech.'));
 });
 async function piper(msg,keys,stamp){
  if(unavailable||!enabled||stamp!==sequence||document.hidden||!root.isConnected)return;
  let url,tile;
  try{
   const res=await fetch('/api/meetings/voice',{method:'POST',headers:{Authorization:'Bearer '+token(),'Content-Type':'application/json'},body:JSON.stringify({role:msg.role,text:msg.text.slice(0,4000),locale:L('fa','en')})});
   if(!res.ok){if(res.status===503)unavailable=true;throw Error()}
   const blob=await res.blob();
   if(stamp!==sequence||!enabled||document.hidden||!root.isConnected)return;
   url=URL.createObjectURL(blob);
   const sound=output=new Audio(url);
   sound.volume=Number(q('volume')?.value??1);sound.playbackRate=Number(q('rate')?.value)||1;
   tile=keys.includes(msg.role)?root.querySelector('[data-role="'+msg.role+'"]'):null;
   await new Promise((resolve,reject)=>{
    sound.onpause=sound.onended=resolve;sound.onerror=reject;
    sound.onplaying=()=>{tile?.classList.add('mt-voice','mt-articulate');if(q('cc')?.checked)q('captions').textContent=msg.text.slice(0,180)};
    sound.play().catch(reject);
   });
  }catch{if(stamp===sequence){warn(L('صدای محلی فارسی در دسترس نیست. از تنظیمات صدا را بررسی کنید.','Local voice unavailable. Check your voice settings.'));enabled=false;label()}}
  finally{if(url)URL.revokeObjectURL(url);tile?.classList.remove('mt-voice','mt-articulate');if(stamp===sequence)q('captions').textContent=''}
 }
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
   if(turn!==epoch||document.hidden||!root.isConnected)return;
   const r=new R();r.processLocally=true;
   if(!r.processLocally)throw Error();
   r.lang=lang;r.continuous=false;r.interimResults=true;
   const committed=new Set();
   r.onresult=e=>{
    if(rec!==r||turn!==epoch||document.hidden||!root.isConnected)return;
    const final=[],interim=[];
    for(let i=0;i<e.results.length;i++){
     const segment=e.results[i],text=segment[0]?.transcript?.trim();
     if(!text)continue;
     if(!segment.isFinal){interim.push(text);continue}
     if(committed.has(i))continue;
     committed.add(i);final.push(text);
    }
    q('captions').textContent=q('cc')?.checked?interim.join(' '):'';
    if(!final.length)return;
    const draft=input();
    const combined=[draft.value,...final].join(' ').trim();
    if(combined.length>4000)status(L('متن از حد مجاز گذشت. پایان دیکته را بررسی کنید.','Text limit reached. Check the end of the dictation.'));
    draft.value=combined.slice(0,4000);
    draft.oninput?.();
    draft.focus();
   };
   r.onerror=()=>{if(rec===r&&turn===epoch)status(L('دیکته متوقف شد. می‌توانید تایپ کنید.','Dictation stopped. You can type instead.'))};
   r.onend=()=>{if(rec!==r)return;rec=null;root.querySelector('.mt-host')?.classList.remove('mt-voice');q('captions').textContent='';mic.setAttribute('aria-pressed','false')};
   silence();r.start();rec=r;root.querySelector('.mt-host')?.classList.add('mt-voice');mic.setAttribute('aria-pressed','true');
  }catch{status(L('دیکته محلی در این مرورگر یا زبان در دسترس نیست.','Local dictation unavailable for this browser or language.'))}
  finally{mic.disabled=false}
 });
 function silence(){
  sequence++;output?.pause();output=null;queue=Promise.resolve();
  if(pulse)clearTimeout(pulse);
  if(q('captions'))q('captions').textContent='';
  if(enabled||audio.dataset.queued==='yes')synth?.cancel();
  audio.dataset.queued='';
  root.querySelectorAll('.mt-voice').forEach(n=>n.classList.remove('mt-voice','mt-articulate'));
 }
 function speak(msg,keys){
  if(!enabled||rec||document.hidden||!root.isConnected)return;
  const list=voices();if(!list.length){const stamp=sequence;queue=queue.then(()=>piper(msg,keys,stamp));return}
  const idx=Math.max(0,keys.indexOf(msg.role));
  const utter=new SpeechSynthesisUtterance(msg.text);
  utter.voice=list[idx%list.length];utter.lang=utter.voice.lang;
  const tile=keys.includes(msg.role)?root.querySelector('[data-role="'+msg.role+'"]'):null;
  const stamp=sequence;
  utter.voice=list.find(v=>v.voiceURI===chosen.get(msg.role))||utter.voice;
  utter.lang=utter.voice.lang;utter.rate=Number(q('rate')?.value)||1;
  utter.volume=Number(q('volume')?.value??1);
  function beat(index){
   if(stamp!==sequence||!root.isConnected||document.hidden)return;
   if(q('cc')?.checked)q('captions').textContent=msg.text.slice(Math.max(0,index-24),index+95);
   if(pulse)clearTimeout(pulse);
   tile?.classList.add('mt-articulate');
   pulse=setTimeout(()=>tile?.classList.remove('mt-articulate'),380);
  }
  utter.onstart=()=>{if(stamp===sequence){tile?.classList.add('mt-voice');beat(0)}};
  utter.onboundary=e=>beat(e.charIndex||0);
  utter.onpause=()=>tile?.classList.remove('mt-voice','mt-articulate');
  utter.onresume=utter.onstart;
  utter.onend=()=>{if(stamp===sequence){tile?.classList.remove('mt-voice','mt-articulate');q('captions').textContent=''}};
  utter.onerror=()=>{utter.onend();if(stamp===sequence)warn(L('پخش صدا متوقف شد. تنظیمات صدا را بررسی کنید.','Playback interrupted. Check voice settings.'))};
  audio.dataset.queued='yes';synth.speak(utter);
 }
 const close=()=>{epoch++;rec?.abort();rec=null;mic.setAttribute('aria-pressed','false');stopCamera();silence();enabled=false;label()};
 const hide=()=>{if(document.hidden)close()};
 document.addEventListener('visibilitychange',hide);
 return {speak,silence,enable,voices:refresh,close(){unlink();document.removeEventListener('visibilitychange',hide);close()}};
};
