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
 let synthesisRequest,output,queue=Promise.resolve(),warn=status,unavailable=false;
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
  let url,tile,sound;
  const controller=synthesisRequest=new AbortController();
  const animated=q('playback')?.value==='video'&&root.dataset.motion!=='eco';
  try{
   const res=await fetch('/api/meetings/voice',{signal:controller.signal,method:'POST',headers:{Authorization:'Bearer '+token(),'Content-Type':'application/json'},body:JSON.stringify({animated,role:msg.role,text:msg.text.slice(0,4000),locale:L('fa','en')})});
   if(!res.ok){if(res.status===503)unavailable=true;throw Error()}
   const blob=await res.blob();
   if(stamp!==sequence||!enabled||document.hidden||!root.isConnected)return;
   url=URL.createObjectURL(blob);
   tile=keys.includes(msg.role)?root.querySelector('[data-role="'+msg.role+'"]'):null;
   if(animated&&tile&&blob.type.startsWith('video/webm')){
    sound=document.createElement('video');sound.playsInline=true;sound.className='mt-speaker-video';sound.src=url;tile.append(sound);
   }else{
    if(animated)warn(L('ویدیو آماده نشد. پاسخ صوتی پخش می‌شود.','Video unavailable. Playing audio.'));
    sound=new Audio(url);
   }
   output=sound;
   sound.volume=Number(q('volume')?.value??1);sound.playbackRate=Number(q('rate')?.value)||1;
   tile=keys.includes(msg.role)?root.querySelector('[data-role="'+msg.role+'"]'):null;
   await new Promise((resolve,reject)=>{
    sound.onpause=sound.onended=resolve;sound.onerror=reject;
    sound.onplaying=()=>{tile?.classList.add('mt-voice','mt-articulate');if(q('cc')?.checked)q('captions').textContent=msg.text.slice(0,180)};
    sound.ontimeupdate=()=>{
     if(stamp!==sequence||!sound.duration||!q('cc')?.checked)return;
     const words=msg.text.split(/\s+/);
     const offset=8*Math.floor(sound.currentTime/sound.duration*words.length/8);
     q('captions').textContent=words.slice(Math.min(offset,words.length-1),offset+8).join(' ');
    };
    sound.play().catch(reject);
   });
  }catch{if(stamp===sequence){warn(L('صدای محلی فارسی در دسترس نیست. از تنظیمات صدا را بررسی کنید.','Local voice unavailable. Check your voice settings.'));enabled=false;label()}}
  finally{if(synthesisRequest===controller)synthesisRequest=null;if(output===sound)output=null;if(sound?.tagName==='VIDEO')sound.remove();if(url)URL.revokeObjectURL(url);tile?.classList.remove('mt-voice','mt-articulate');if(stamp===sequence)q('captions').textContent=''}
 }
 let transcription;
 async function recordLocal(turn){
  const capture=await navigator.mediaDevices.getUserMedia({audio:{channelCount:1,echoCancellation:true,noiseSuppression:true},video:false});
  let context,node,timer,stopping=false,frames=0;
  const chunks=[],limit=45*16000,active=()=>turn===epoch&&root.isConnected&&!document.hidden;
  function release(){
   clearTimeout(timer);
   capture.getTracks().forEach(t=>{t.onended=null;t.stop()});
   if(node){node.port.onmessage=null;node.disconnect()}
   if(context&&context.state!=='closed')void context.close().catch(()=>{});
   if(rec===session)rec=null;
   root.querySelector('.mt-host')?.classList.remove('mt-voice');
   mic.setAttribute('aria-pressed','false');
   mic.textContent=L('دیکته محلی','Local dictation');
  }
  async function finish(){
   release();
   if(!active()||frames<3200){if(active())status(L('صدا خیلی کوتاه است.','Recording too short.'));return}
   const controller=transcription=new AbortController();
   mic.disabled=true;status(L('در حال تبدیل گفتار…','Transcribing…'));
   try{
    const response=await fetch('/api/meetings/transcribe?lang='+L('fa','en'),{method:'POST',headers:{Authorization:'Bearer '+token(),'Content-Type':'application/octet-stream'},body:new Blob(chunks),signal:controller.signal});
    if(!response.ok)throw Error();
    const data=await response.json();
    if(!active())return;
    const draft=input(),text=[draft.value,data.text].join(' ').trim();
    draft.value=text.slice(0,4000);draft.oninput?.();draft.focus();
    status(text.length>4000?L('بخشی از متن از حد مجاز گذشت.','Transcript clipped.'):L('متن را بررسی کنید.','Review the transcript.'));
   }catch{if(active())status(L('تبدیل نشد. نصب Whisper روی سرور را بررسی کنید.','Check the Whisper installation on your PAA server.'))}
   finally{transcription=null;mic.disabled=false}
  }
  const session={abort:release,stop(){
   if(stopping)return;
   stopping=true;clearTimeout(timer);node.port.postMessage('flush');
   timer=setTimeout(()=>{release();if(active())status(L('ضبط قطع شد.','Recording interrupted.'))},1500);
  }};
  try{
   if(!active())return release();
   context=new AudioContext({sampleRate:16000});
   await context.audioWorklet.addModule('/meeting_pcm.js');
   await context.resume();
   if(!active())return release();
   node=new AudioWorkletNode(context,'meeting-pcm');
   node.port.onmessage=({data})=>{
    if(!active())return release();
    if(data===null){void finish();return}
    const part=data.subarray(0,limit-frames);
    if(part.length){chunks.push(part);frames+=part.length}
    if(frames>=limit)session.stop();
   };
   silence();rec=session;
   context.createMediaStreamSource(capture).connect(node).connect(context.destination);
   capture.getTracks().forEach(t=>t.onended=release);
   mic.textContent=L('توقف و تبدیل','Stop and transcribe');mic.setAttribute('aria-pressed','true');
   root.querySelector('.mt-host')?.classList.add('mt-voice');
   timer=setTimeout(session.stop,45000);
  }catch(e){release();throw e}
 }
 const mic=button(L('دیکته محلی','Local dictation'),async()=>{
  if(rec){rec.stop();return}
  const R=window.SpeechRecognition;
  const lang=L('fa-IR','en-US'),turn=epoch;
  mic.disabled=true;
  try{
   if(q('recognizer')?.value==='whisper')return await recordLocal(turn);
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
  sequence++;synthesisRequest?.abort();output?.pause();output=null;queue=Promise.resolve();
  if(pulse)clearTimeout(pulse);
  if(q('captions'))q('captions').textContent='';
  if(enabled||audio.dataset.queued==='yes')synth?.cancel();
  audio.dataset.queued='';
  root.querySelectorAll('.mt-voice').forEach(n=>n.classList.remove('mt-voice','mt-articulate'));
 }
 function speak(msg,keys){
  if(!enabled||rec||document.hidden||!root.isConnected)return;
  const list=voices();if(!list.length||['server','video'].includes(q('playback')?.value)){const stamp=sequence;queue=queue.then(()=>piper(msg,keys,stamp));return}
  const idx=Math.max(0,keys.indexOf(msg.role));
  const utter=new SpeechSynthesisUtterance(msg.text);
  utter.voice=list[idx%list.length];utter.lang=utter.voice.lang;
  const tile=keys.includes(msg.role)?root.querySelector('[data-role="'+msg.role+'"]'):null;
  const stamp=sequence;
  utter.voice=list.find(v=>v.voiceURI===chosen.get(msg.role))||utter.voice;
  utter.lang=utter.voice.lang;utter.pitch=[1.05,0.96,1.1,0.91,1.02,0.98,0.94,1.07,1.03,0.92,0.95,1.08][idx%12];utter.rate=Number(q('rate')?.value)||1;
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
 if(q('playback'))q('playback').onchange=()=>{silence();enable(warn);warn('')};
 const close=()=>{epoch++;transcription?.abort();rec?.abort();rec=null;mic.setAttribute('aria-pressed','false');stopCamera();silence();enabled=false;label()};
 const hide=()=>{if(document.hidden)close()};
 document.addEventListener('visibilitychange',hide);
 return {speak,silence,enable,voices:refresh,close(){unlink();document.removeEventListener('visibilitychange',hide);close()}};
};
