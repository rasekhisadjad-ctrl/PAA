function meetingRolePitch(idx){return [1.05,0.96,1.1,0.91,1.02,0.98,0.94,1.07,1.03,0.92,0.95,1.08][idx%12]}
// Numeric onset times come from the same synthesis pass as the media.
function meetingWordClock(raw,count){
 if(!raw||raw.length>4800||!/^\d+(,\d+)*$/.test(raw))return null;
 const marks=raw.split(',').map(Number);
 if(marks.length!==count||marks.some((ms,i)=>ms>360000||(i&&ms<marks[i-1])))return null;
 return seconds=>{
  let low=0,high=marks.length;
  while(low<high){
   const mid=(low+high)>>>1;
   if(marks[mid]<=seconds*1000)low=mid+1;else high=mid;
  }
  return Math.max(0,low-1);
 };
}
function meetingRosterVoices(roster,voices,pins){
 const result=new Map(),used=new Set();
 if(!voices.length)return result;
 for(const role of roster){
  const pinned=voices.find(v=>v.voiceURI&&v.voiceURI===pins.get(role));
  if(pinned){result.set(role,pinned);used.add(pinned)}
 }
 let repeat=0;
 for(const role of roster){
  if(result.has(role))continue;
  const voice=voices.find(v=>!used.has(v))||voices[repeat++%voices.length];
  used.add(voice);result.set(role,voice);
 }
 return result;
}

window.paaMeetingMedia = function media(root,input,status,roomLanguage){
 const language=['fa','en'].includes(roomLanguage)?roomLanguage:paaLocalized('fa','en');
 const L=(fa,en)=>paaLocalized(fa,en);
 const bar=root.querySelector('[data-m=media]');
 const video=root.querySelector('video');
 let stream,rec,enabled=false,epoch=0,sequence=0;
 const q=k=>root.querySelector('[data-m="'+k+'"]');
 const chosen=new Map();
 const members=()=>Array.from(q('voiceRole')?.options||[],option=>option.value);
 let pulse;
 function refresh(){
  const target=q('voice'),id=q('voiceRole').value;
  if(!target?.replaceChildren||!id)return;
  const list=voices(),roster=members(),assigned=meetingRosterVoices(roster,list,chosen);
  const voice=assigned.get(id);
  const summary=voice?L('خودکار · ','Auto · ')+voice.name:L('صدای محلی موجود نیست','No local voice');
  target.replaceChildren(new Option(summary,''));
  for(const v of list)target.add(new Option(v.name,v.voiceURI));
  target.value=list.some(v=>v.voiceURI===chosen.get(id))?chosen.get(id):'';
  const note=q('voiceCoverage');
  if(note)note.textContent=list.length<roster.length?
   L('تعداد صداهای محلی این زبان کمتر از اعضاست. برای صداهای بیشتر، تنظیمات سرور را بررسی کنید.','Fewer local voices than members for this language. Check server voices for more options.'):'';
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
 camera.setAttribute('data-device','camera');
 const voices=()=>{
  const seen=new Set();
  return synth?.getVoices().filter(v=>{
   const key=v.voiceURI||v.name;
   if(!v.localService||v.lang.toLowerCase().split(/[-_]/)[0]!==language||seen.has(key))return false;
   seen.add(key);return true;
  })||[];
 };
 if(q('voiceRole')&&q('voice')&&q('voiceRole').addEventListener){
  q('voiceRole').onchange=refresh;
  q('voice').onchange=()=>{chosen.set(q('voiceRole').value,q('voice').value);refresh()};
  synth?.addEventListener?.('voiceschanged',refresh);
 }
 let synthesisRequest,output,warn=status;
 const unavailable=new Map();
 function label(){
  audio.setAttribute('aria-pressed',String(enabled));
  audio.textContent=enabled?L('قطع صدا','Mute'):L('پخش صدا','Play replies');
  audio.title=enabled?L('صدای اعضا را قطع کن','Mute spoken replies'):L('پاسخ‌های بعدی را با صدا بشنو','Listen to upcoming replies');
 }
 function enable(notify=status){warn=notify;enabled=true;unavailable.clear();label()}
 const audio=button(L('پخش صدا','Play replies'),()=>{
  if(enabled){enabled=false;silence();label();return}
  if(!voices().length&&!root.isConnected)return status(L('صدای محلی موجود نیست.','No local voice.'));
  enable(warn);warn('');
 });
 audio.setAttribute('data-device','speaker');label();
 async function piper(item,stamp){
  const {msg,keys}=item;
  const tile=keys.includes(msg.role)?root.querySelector('[data-role="'+msg.role+'"]'):null;
  const active=()=>playing===item&&stamp===sequence&&enabled&&!document.hidden&&root.isConnected;
  if(!active())return;
  const controller=synthesisRequest=new AbortController();
  const requestTimeout=setTimeout(()=>controller.abort(),46000);
  let url,sound;
  try{
   const res=await fetch('/api/meetings/voice',{signal:controller.signal,method:'POST',headers:{Authorization:'Bearer '+token(),'Content-Type':'application/json'},body:JSON.stringify({role:msg.role,text:msg.text.slice(0,4000),locale:language})});
   if(!res.ok){
    if(res.status===503&&active())unavailable.set(msg.role,Date.now()+30000);
    throw Object.assign(new Error('voice'),{status:res.status});
   }
   const blob=await res.blob();
   clearTimeout(requestTimeout);
   if(!active())return;
   url=URL.createObjectURL(blob);
   sound=new Audio(url);
   output=sound;
   sound.volume=Number(q('volume')?.value??1);sound.playbackRate=Number(q('rate')?.value)||1;
   const words=Array.from(msg.text.slice(0,4000).matchAll(/\S+/gu));
   const clock=meetingWordClock(res.headers?.get?.('X-PAA-Word-Ms'),words.length);
   // Use muxed caption timings when the renderer supplies a caption track.
   function timedCaption(){
    for(const track of Array.from(sound.textTracks||[])){
     if(!['captions','subtitles'].includes(track.kind))continue;
     if(track.mode!=='hidden')track.mode='hidden';
     const cue=track.activeCues?.[0];
     if(cue?.text&&cc?.checked){q('captions').textContent=cue.text.slice(0,300);return true}
    }
    return false;
   }
   await new Promise((resolve,reject)=>{
    let timer,finished=false,permission;
    function askToPlay(error){
     if(finished||!active())return;
     if(error?.name!=='NotAllowedError'||item.started||!document.body)return finish(error);
     clearTimeout(timer);
     // Keep the same locally rendered audio. A new fetch would lose user activation.
     permission=document.createElement('dialog');
     permission.className='mt-notice';
     const message=document.createElement('span'),play=document.createElement('button'),skip=document.createElement('button');
     message.textContent=L('مرورگر برای شروع پخش به یک کلیک نیاز دارد.','Your browser needs a click to start playback.');
     play.type=skip.type='button';
     play.className='btn primary';skip.className='btn ghost';
     play.textContent=L('▶ پخش صدا','▶ Play audio');skip.textContent=L('ادامه با متن','Text only');
     permission.setAttribute('aria-label',message.textContent);
     permission.append(message,play,skip);document.body.append(permission);
     const mute=()=>{enabled=false;label();finish()};
     skip.onclick=mute;
     permission.oncancel=e=>{e.preventDefault();mute()};
     play.onclick=()=>{
      if(!active()||finished)return;
      permission.close();watchdog();
      sound.play().catch(finish);
     };
     permission.showModal();play.focus();
    }
    const finish=error=>{
     if(finished)return;
     finished=true;clearTimeout(timer);permission?.remove();
     sound.onended=sound.onpause=sound.ontimeupdate=sound.onplaying=sound.onerror=null;
     if(error)reject(error);else resolve();
    };
    const watchdog=()=>{clearTimeout(timer);timer=setTimeout(()=>finish(new Error('stalled media')),15000)};
    item.cancel=()=>finish();
    sound.onpause=sound.onended=()=>finish();
    sound.onerror=()=>finish(new Error('media error'));
    sound.onplaying=()=>{if(active()){item.started=true;tile?.classList.add('mt-voice','mt-articulate');sound.ontimeupdate()}};
    sound.ontimeupdate=()=>{
     if(!active()||!Number.isFinite(sound.duration)||!sound.duration)return;
     watchdog();
     if(!timedCaption())caption(words,clock?clock(sound.currentTime):Math.floor(sound.currentTime/sound.duration*words.length));
    };
    watchdog();sound.play().catch(askToPlay);
   });
  }finally{
   clearTimeout(requestTimeout);
   if(synthesisRequest===controller)synthesisRequest=null;
   if(output===sound)output=null;
   sound?.pause();
   if(url)URL.revokeObjectURL(url);
   if(active()){tile?.classList.remove('mt-voice','mt-articulate');q('captions').textContent=''}
  }
 }
 let transcription,choice;
 function micLabel(active=false){
  mic.setAttribute('aria-pressed',String(active));
  mic.textContent=active?L('توقف','Stop'):L('میکروفون','Microphone');
  mic.title=active?L('توقف و مرور متن پیش از ارسال','Stop and review before sending'):L('صحبت کن، متن را بررسی کن و ارسال بزن','Dictate, review the text, then press Send');
 }
 function offerPack(){
  if(!document.body||!q('recognizer')||!navigator.mediaDevices?.getUserMedia)return status(L('دیکتهٔ محلی در دسترس نیست. ورودی صدا و دسترسی مرورگر را بررسی کن.','Local dictation unavailable. Check your microphone and browser permissions.'));
  if(choice)return;
  const dialog=choice=document.createElement('dialog');
  dialog.className='mt-notice mt-dictation';
  const info=document.createElement('p'),start=document.createElement('button'),cancel=document.createElement('button');
  info.textContent=L('مرورگر این زبان را آفلاین تشخیص نمی‌دهد. اگر بستهٔ میکروفون نصب است، تا ۴۵ ثانیه صحبت کن. پس از توقف، صدا فقط برای تبدیل به متن به سرور PAA می‌رود. متن را خودت ارسال می‌کنی.','Local browser recognition unavailable. With the microphone pack installed, record up to 45 seconds. On stop, audio goes only to your PAA server for transcription. Review before sending.');
  dialog.setAttribute('aria-label',L('تبدیل گفتار به متن','Speech to text'));
  start.type=cancel.type='button';start.className='btn primary';cancel.className='btn ghost';
  start.textContent=L('شروع با بستهٔ میکروفون','Start with microphone pack');
  cancel.textContent=L('انصراف','Cancel');
  dialog.append(info,start);
  if(window.paaTransfers?.voice){
   const setup=document.createElement('button'),turn=epoch;
   setup.type='button';setup.className='btn ghost';
   setup.textContent=L('دریافت یا ترمیم میکروفون','Set up microphone pack');
   setup.onclick=async()=>{
    dialog.close();
    if(await window.paaTransfers.voice(language,true)&&turn===epoch&&root.isConnected&&!document.hidden){
     q('recognizer').value='whisper';
     mic.focus();
    }
   };
   dialog.append(setup);
  }
  dialog.append(cancel);document.body.append(dialog);
  dialog.onclose=()=>{dialog.remove();if(choice===dialog)choice=null};
  cancel.onclick=()=>dialog.close();
  start.onclick=()=>{dialog.close();if(root.isConnected&&!document.hidden){q('recognizer').value='whisper';mic.click()}};
  dialog.showModal();cancel.focus();
 }
 async function recordLocal(turn){
  const sessionToken=token(),scope=sessionStorage.getItem('paa_workspace');
  const capture=await navigator.mediaDevices.getUserMedia({audio:{channelCount:1,echoCancellation:true,noiseSuppression:true},video:false});
  let context,node,timer,stopping=false,frames=0;
  const chunks=[],limit=45*16000,active=()=>turn===epoch&&root.isConnected&&!document.hidden&&sessionToken===token()&&scope===sessionStorage.getItem('paa_workspace');
  function release(){
   clearTimeout(timer);
   capture.getTracks().forEach(t=>{t.onended=null;t.stop()});
   if(node){node.port.onmessage=null;node.disconnect()}
   if(context&&context.state!=='closed')void context.close().catch(()=>{});
   if(rec===session)rec=null;
   root.querySelector('.mt-host')?.classList.remove('mt-voice');
   micLabel();
  }
  async function finish(){
   release();
   if(!active()||frames<3200){if(active())status(L('صدا خیلی کوتاه است.','Recording too short.'));return}
   const controller=transcription=new AbortController();
   mic.disabled=true;mic.setAttribute('aria-busy','true');mic.textContent=L('تبدیل گفتار…','Transcribing…');
   let timeout;
   const transcribe=async()=>{
    timeout=setTimeout(()=>controller.abort(),65000);
    return fetch('/api/meetings/transcribe?lang='+language,{method:'POST',headers:{Authorization:'Bearer '+sessionToken,'Content-Type':'application/octet-stream'},body:new Blob(chunks),signal:controller.signal});
   };
   try{
    let response=await transcribe();
    if(!active())return;
    if(response.status===503&&window.paaTransfers?.voice){
     clearTimeout(timeout);
     if(!await window.paaTransfers.voice(language,true)||!active()||controller.signal.aborted)return;
     response=await transcribe();
     if(!active())return;
    }
    if(response.status===503)return status(L('ورودی صدا آماده نیست. در تنظیمات جلسه «دریافت یا ترمیم میکروفون» را بزن.','Speech input unavailable. Use Set up microphone pack in meeting settings.'));
    if(!response.ok)throw Error();
    const data=await response.json();
    if(!active())return;
    if(!data.text?.trim())return status(L('گفتاری تشخیص داده نشد. دوباره صحبت کن.','No speech detected. Try again.'));
    const draft=input(),text=[draft.value,data.text].join(' ').trim();
    draft.value=text.slice(0,4000);draft.oninput?.();draft.focus();
    if(text.length>4000)status(L('بخشی از متن از حد مجاز گذشت.','Transcript clipped.'));
   }catch{if(active())status(L('تبدیل نشد. نصب Whisper روی سرور را بررسی کنید.','Check the Whisper installation on your PAA server.'))}
   finally{clearTimeout(timeout);transcription=null;mic.disabled=false;mic.removeAttribute('aria-busy');micLabel()}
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
   micLabel(true);
   root.querySelector('.mt-host')?.classList.add('mt-voice');
   timer=setTimeout(session.stop,45000);
  }catch(e){release();throw e}
 }
 const mic=button(L('میکروفون','Microphone'),async()=>{
  if(root.classList?.contains('mt-mini'))root.querySelector('[data-do=expand]')?.click();
  if(rec){rec.stop();return}
  const R=window.SpeechRecognition||window.webkitSpeechRecognition;
  const lang=language==='fa'?'fa-IR':'en-US',turn=epoch;
  mic.disabled=true;
  try{
   if(q('recognizer')?.value==='whisper')return await recordLocal(turn);
   if(!R||!('processLocally' in R.prototype)||!R.available||!navigator.mediaDevices)return offerPack();
   // An exposed speech API alone does not mean a redirected microphone exists.
   const inputs=await navigator.mediaDevices.enumerateDevices();
   if(!inputs.some(d=>d.kind==='audioinput')||turn!==epoch)return status(L('میکروفون پیدا نشد. تایپ فعال است.','No microphone found. Typing remains available.'));
   const ready=await R.available({langs:[lang],processLocally:true}).catch(()=>null);
   if(turn!==epoch||document.hidden||!root.isConnected)return;
   if(ready!=='available')return offerPack();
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
   r.onend=()=>{if(rec!==r)return;rec=null;root.querySelector('.mt-host')?.classList.remove('mt-voice');q('captions').textContent='';micLabel()};
   silence();r.start();rec=r;root.querySelector('.mt-host')?.classList.add('mt-voice');micLabel(true);
  }catch(e){if(turn===epoch)status(e?.name==='NotAllowedError'?L('اجازهٔ میکروفون را در مرورگر فعال کن.','Allow microphone access in your browser.'):L('میکروفون در دسترس نیست. ورودی صدا را بررسی کن.','Microphone unavailable. Check your audio input.'))}
  finally{mic.disabled=false}
 });
 mic.setAttribute('data-device','mic');micLabel();
 // A single owner controls sound, captions and the speaking badge, even if
 // browser voices become available during server playback.
 const waiting=[];
 let playing=null;
 const cc=q('cc');
 if(cc)cc.onchange=()=>{if(!cc.checked)q('captions').textContent=''};
 function caption(words,index){
  if(!cc?.checked||!words.length)return;
  const start=Math.floor(Math.min(words.length-1,Math.max(0,index))/8)*8;
  q('captions').textContent=words.slice(start,start+8).map(w=>w[0]).join(' ');
 }
 function nativeSpeech(item,list,stamp){
  const {msg,keys}=item;
  const idx=Math.max(0,keys.indexOf(msg.role));
  const utter=new SpeechSynthesisUtterance(msg.text);
  utter.voice=meetingRosterVoices(members(),list,chosen).get(msg.role)||list[idx%list.length];
  utter.lang=utter.voice.lang;
  utter.pitch=meetingRolePitch(idx);
  utter.rate=Number(q('rate')?.value)||1;
  utter.volume=Number(q('volume')?.value??1);
  const tile=keys.includes(msg.role)?root.querySelector('[data-role="'+msg.role+'"]'):null;
  const words=Array.from(msg.text.matchAll(/\S+/gu));
  return new Promise((resolve,reject)=>{
   let finished=false,index=0,timeout,stopMotion,until=0;
   const active=()=>!finished&&playing===item&&stamp===sequence&&root.isConnected&&!document.hidden;
   function done(error){
    if(finished)return;
    finished=true;clearTimeout(timeout);clearTimeout(pulse);
    stopMotion?.();
    tile?.classList.remove('mt-voice','mt-articulate');
    audio.dataset.queued='';
    if(stamp===sequence)q('captions').textContent='';
    if(error)reject(error);else resolve();
   }
   function beat(){
    if(!active())return;
    caption(words,index);clearTimeout(pulse);
    if(tile&&window.paaMeetingMotion){
     until=performance.now()+Math.min(390,(words[index]?.[0].length||1)*64)/utter.rate;
     stopMotion??=window.paaMeetingMotion.attach(root,tile,()=>{
      const left=until-performance.now();
      if(!active()||left<=0)return [0,0];
      return [.43*Math.sin(left*.017)**2,0];
     });
    }
    tile?.classList.add('mt-articulate');
    pulse=setTimeout(()=>tile?.classList.remove('mt-articulate'),380);
   }
   item.cancel=()=>done();
   utter.onstart=utter.onresume=()=>{if(active()){item.started=true;tile?.classList.add('mt-voice');beat()}};
   utter.onboundary=e=>{
    if(!active())return;
    while(index+1<words.length&&words[index+1].index<=e.charIndex)index++;
    beat();
   };
   utter.onpause=()=>{until=0;if(active())tile?.classList.remove('mt-voice','mt-articulate')};
   utter.onend=()=>done();
   utter.onerror=()=>done(new Error('speech interrupted'));
   audio.dataset.queued='yes';
   timeout=setTimeout(()=>{done(new Error('speech timed out'));synth.cancel()},Math.max(12000,msg.text.length*220/utter.rate));
   try{synth.speak(utter)}catch(error){done(error)}
  });
 }
 function silence(){
  sequence++;
  const active=playing;playing=null;
  active?.cancel?.();active?.resolve();
  for(const item of waiting.splice(0))item.resolve();
  synthesisRequest?.abort();output?.pause();output=null;
  if(pulse)clearTimeout(pulse);
  if(q('captions'))q('captions').textContent='';
  if(enabled||audio.dataset.queued==='yes')synth?.cancel();
  audio.dataset.queued='';
  root.querySelectorAll('.mt-voice').forEach(n=>n.classList.remove('mt-voice','mt-articulate'));
 }
 async function drain(){
  if(playing)return;
  while(waiting.length){
   const item=playing=waiting.shift(),stamp=sequence;
   try{
    if(enabled&&!rec&&!document.hidden&&root.isConnected){
     const list=voices();
     const canRetry=(unavailable.get(item.msg.role)||0)<=Date.now();
     const onServer=!list.length||q('playback')?.value==='server';
     const active=()=>stamp===sequence&&enabled&&!rec&&playing===item&&!document.hidden&&root.isConnected&&!item.started;
     if(onServer&&canRetry){
      try{await piper(item,stamp)}
      catch(error){
       if(!active())continue;
       const fallback=voices();
       if(fallback.length)await nativeSpeech(item,fallback,stamp);
       else if(error?.status===503&&window.paaTransfers?.voice){
        // Ask before fetching any files. Resume just this line after verification.
        const ready=await window.paaTransfers.voice(language);
        if(!active())continue;
        if(!ready){enabled=false;label();continue}
        unavailable.clear();
        await piper(item,stamp);
       }else throw error;
      }
     }else if(list.length){
      try{await nativeSpeech(item,list,stamp)}
      catch(error){if(active()&&canRetry)await piper(item,stamp);else throw error}
     }
    }
   }catch(error){
    if(stamp!==sequence)continue;
    if(error?.status===503||error?.name==='NotAllowedError'){enabled=false;label()}
    if(error?.name==='NotAllowedError')warn(L('مرورگر اجازهٔ پخش خودکار نداد. روی ▶ کنار پیام بزن.','Autoplay blocked. Press ▶ beside the message.'));
    else if(error?.status===500)warn(L('موتور محلی نتوانست فایل صدا بسازد. مجوز اجرای موتور و نوشتن در پوشهٔ موقت را بررسی کن.','Local synthesis failed. Check permission to run the engine and write temporary files.'));
    else if(error?.status===504||error?.name==='AbortError')warn(L('زمان تولید صدا تمام شد. با ▶ دوباره پخش کن.','Speech timed out. Use ▶ to retry.'));
    else if([401,403].includes(error?.status))warn(L('نشست کاربری یا دسترسی به جلسه تغییر کرده. دوباره وارد شو.','Session or room access changed. Sign in again.'));
    else if(error?.status===429)warn(L('موتور صدا مشغول است. با ▶ دوباره پخش کن.','Voice engine busy. Use ▶ to replay.'));
    else if(error?.status===503)warn(L('صدای این زبان نصب نیست. در تنظیمات جلسه «دریافت یا ترمیم صدای آفلاین» را بزن و با ▶ بازپخش کن.','Voice unavailable. In meeting settings, set up offline speech, then press ▶.'));
    else warn(L('پخش انجام نشد. در تنظیمات جلسه، «تنظیم صدا و زیرنویس» را باز و صدای آفلاین را دریافت یا ترمیم کنید.','Playback failed. In meeting settings, open Voice and captions and set up offline speech.'));
   }finally{
    item.resolve();
    if(playing!==item)return;
    playing=null;
   }
  }
 }
 function speak(msg,keys){
  if(!enabled||rec||document.hidden||!root.isConnected)return Promise.resolve();
  // Preserve the original transcript and links. Only the spoken copy is cleaned.
  const text=String(msg?.text||'').replace(/\[\[(?:ask|vote|invite):[^\]\n]+\]\]|\[[a-zA-Z]+:\d+\]/g,'').trim();
  if(!text)return Promise.resolve();
  const server=!voices().length||q('playback')?.value==='server';
  const fragments=[];
  let rest=text;
  const max=server?3900:230;
  while(rest.length>max){
   const head=rest.slice(0,max);
   let cut=Math.max(...['. ','؟ ','? ','! ','\n'].map(s=>head.lastIndexOf(s)))+1;
   if(cut<max/3)cut=head.lastIndexOf(' ');
   if(cut<1)cut=max-(/[\uD800-\uDBFF]$/.test(head)?1:0);
   fragments.push(rest.slice(0,cut).trim());rest=rest.slice(cut).trimStart();
  }
  if(rest)fragments.push(rest);
  const done=Promise.all(fragments.map(part=>new Promise(resolve=>waiting.push({msg:{role:msg.role,text:part},keys,resolve}))));
  void drain();
  return done;
 }
 if(q('playback'))q('playback').onchange=()=>{silence();enable(warn);warn('')};
 const stopCapture=()=>{epoch++;choice?.close();transcription?.abort();rec?.abort();rec=null;micLabel();stopCamera()};
 const close=()=>{stopCapture();silence();enabled=false;label()};
 const hide=()=>{if(document.hidden)close()};
 document.addEventListener('visibilitychange',hide);
 return {speak,silence,enable,stopCapture,voices:refresh,close(){unlink();document.removeEventListener('visibilitychange',hide);close()}};
};

// No room, transcript or analysis is required for these checks.
window.paaMeetingCheck=function(root,keys){
 const L=(fa,en)=>paaLocalized(fa,en);
 const q=k=>root.querySelector('[data-m="'+k+'"]');
 const panel=q('checkMedia'),meter=q('checkLevel'),video=q('checkVideo'),stop=q('checkStop');
 const note=text=>{q('checkStatus').textContent=text};
 const deviceFailure=message=>{
  reset();
  if(typeof meetingNotice==='function')meetingNotice(root,message);else note(message);
 };
 const synth=window.speechSynthesis;
 let epoch=0,closed=false,stream,context,timer,frame,controller,audio,url,utter;
 const active=id=>!closed&&epoch===id&&root.isConnected&&panel.open&&!document.hidden;
 function reset(message=''){
  epoch++;clearTimeout(timer);if(frame)cancelAnimationFrame(frame);frame=null;
  controller?.abort();controller=null;
  if(stream)for(const track of stream.getTracks()){track.onended=null;track.stop()}
  stream=null;
  if(context)void context.close().catch(()=>{});context=null;
  if(utter){utter=null;synth?.cancel()}
  if(audio){audio.onended=audio.onerror=null;audio.pause();audio=null}
  if(url){URL.revokeObjectURL(url);url=null}
  meter.hidden=video.hidden=stop.hidden=true;meter.value=0;video.srcObject=null;
  note(message);
 }
 function begin(){
  reset(L('در حال بررسی…','Checking…'));
  const id=epoch;
  stop.hidden=false;
  timer=setTimeout(()=>{if(epoch===id)deviceFailure(L('زمان بررسی تمام شد.','Check timed out.'))},20000);
  return id;
 }
 async function device(camera){
  if(!active(epoch))return;
  const id=begin();
  try{
   const next=await navigator.mediaDevices.getUserMedia(camera?{video:{width:{ideal:320},height:{ideal:240}},audio:false}:{video:false,audio:true});
   if(!active(id)){next.getTracks().forEach(t=>t.stop());return}
   stream=next;
   for(const track of stream.getTracks())track.onended=()=>{if(active(id))deviceFailure(L('اتصال دستگاه قطع شد.','Device disconnected.'))};
   if(camera){
    video.muted=true;video.srcObject=stream;video.hidden=false;
    await video.play();
    if(active(id))note(L('تصویر فقط روی همین دستگاه نمایش داده می‌شود.','Preview stays on this device.'));
    return;
   }
   context=new AudioContext();
   const analyser=context.createAnalyser();
   analyser.fftSize=1024;
   context.createMediaStreamSource(stream).connect(analyser);
   await context.resume();
   if(!active(id))return;
   const samples=new Float32Array(analyser.fftSize);
   let signal=false;
   meter.hidden=false;
   note(L('چند کلمه بگویید. صدا ذخیره یا ارسال نمی‌شود.','Speak briefly. Audio is neither saved nor sent.'));
   function sample(){
    if(!active(id))return;
    analyser.getFloatTimeDomainData(samples);
    let sum=0;for(const value of samples)sum+=value*value;
    const rms=Math.sqrt(sum/samples.length);
    meter.value=Math.min(1,rms*6);
    if(!signal&&rms>.008){signal=true;note(L('سیگنال میکروفون دریافت شد.','Microphone signal detected.'))}
    frame=requestAnimationFrame(sample);
   }
   sample();
   clearTimeout(timer);
   timer=setTimeout(()=>{if(active(id))(signal?reset:deviceFailure)(signal?L('سیگنال دریافت شد. میکروفون بسته شد.','Signal detected. Microphone stopped.'):L('سیگنال کافی نبود. ورودی صدا را بررسی کنید.','Low signal. Check your input device.'))},6000);
  }catch{if(active(id))deviceFailure(L('دستگاه یا مجوز در دسترس نیست. اتصال به دسکتاپ مجازی را بررسی کنید.','Device or permission unavailable. Check desktop redirection.'))}
 }
 async function preview(){
  if(!active(epoch))return;
  const id=begin(),locale=L('fa','en'),role=q('checkRole').value;
  const text=L('سلام، نتیجهٔ تراکنش شمارهٔ صد و بیست و سه را در سرویس پرداخت بررسی کردم.','Hello, I checked transaction number one hundred and twenty-three in the payment service.');
  const finish=()=>{if(active(id))reset(L('پخش پایان یافت. اگر صدا نشنیدید، خروجی صدا را بررسی کنید.','Playback ended. If you heard nothing, check your output.'))};
  let reason='';
  const fail=()=>{
   if(!active(id))return;
   const msg=reason||L('پخش انجام نشد. صدای آفلاین را دریافت و خروجی دستگاه را بررسی کنید.','Playback failed. Set up offline speech and check the output device.');
   deviceFailure(msg);
  };
  function localSample(){
   if(!active(id))return;
   const list=synth?.getVoices().filter(v=>v.localService&&v.lang.toLowerCase().split(/[-_]/)[0]===locale)||[];
   if(!list.length)return fail();
   try{
    utter=new SpeechSynthesisUtterance(text);
    const index=Math.max(0,keys.indexOf(role));
    utter.voice=list[index%list.length];utter.lang=utter.voice.lang;
    utter.pitch=meetingRolePitch(index);
    utter.onend=finish;utter.onerror=fail;
    note(L('پخش صدای محلی','Playing local voice'));synth.speak(utter);
   }catch{fail()}
  }
  if(q('checkEngine').value!=='server')return localSample();
  try{
   controller=new AbortController();
   const res=await fetch('/api/meetings/voice',{method:'POST',signal:controller.signal,headers:{Authorization:'Bearer '+token(),'Content-Type':'application/json'},body:JSON.stringify({locale,role,text})});
   if(!res.ok){
    if(res.status===500)reason=L('موتور محلی نتوانست فایل صدا بسازد. مجوز اجرا و پوشهٔ موقت را بررسی کن.','Local synthesis failed. Check permissions and temporary storage.');
    if(res.status===503)reason=L('مدل صدا پیدا نشد. پوشهٔ voices کنار برنامه را بررسی کن.','Voice missing. Check the voices folder next to the app.');
    throw Error();
   }
   const blob=await res.blob();
   if(!active(id))return;
   url=URL.createObjectURL(blob);audio=new Audio(url);
   audio.onended=finish;audio.onerror=fail;
   note(L('پخش نمونهٔ سرور','Playing server sample'));await audio.play();
  }catch{
   if(!active(id))return;
   if(audio){audio.onended=audio.onerror=null;audio.pause();audio=null}
   localSample();
  }
 }
 q('checkMic').onclick=()=>device(false);
 if(q('checkCamera'))q('checkCamera').onclick=()=>device(true);
 q('checkVoice').onclick=preview;
 stop.onclick=()=>reset(L('بررسی متوقف شد.','Check stopped.'));
 q('checkEngine').onchange=q('checkRole').onchange=()=>reset();
 const hide=()=>{if(document.hidden)reset()};
 const collapse=()=>{if(!panel.open||!panel.parentElement?.open)reset()};
 panel.addEventListener('toggle',collapse);panel.parentElement?.addEventListener('toggle',collapse);
 document.addEventListener('visibilitychange',hide);
 reset();
 return ()=>{closed=true;reset();document.removeEventListener('visibilitychange',hide);panel.removeEventListener?.('toggle',collapse);panel.parentElement?.removeEventListener('toggle',collapse)};
};
