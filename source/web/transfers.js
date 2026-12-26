// Foreground transfers only. Never display request paths, server bodies or credentials.
window.paaTransfers=(()=>{
 const L=(fa,en)=>paaLocalized(fa,en);
 const number=(n,decimals=0)=>n.toLocaleString(L('fa-IR','en-US'),{maximumFractionDigits:decimals});
 const size=n=>n<1000?number(n)+L(' بایت',' B'):n<1e6?number(n/1000,1)+L(' کیلوبایت',' KB'):number(n/1e6,2)+L(' مگابایت',' MB');
 const duration=seconds=>{
  const n=Math.max(0,Math.ceil(seconds));
  return (n>=60?number(Math.floor(n/60))+L(' دقیقه و ',' min '):'')+number(n%60)+L(' ثانیه',' sec');
 };
 function panel(title){
  const box=document.createElement('dialog');
  box.className='paa-transfer';
  box.dir=L('rtl','ltr');
  box.setAttribute('aria-label',title);
  box.innerHTML='<header><strong></strong><bdi></bdi></header><p role="status"></p><small dir="ltr"></small><progress max="100"></progress><div class="pt-stats"></div><div class="pt-time"></div><div class="pt-help"></div><footer><button type="button" class="btn primary" hidden></button><button type="button" class="btn ghost"></button></footer>';
  const el=sel=>box.querySelector(sel),bar=el('progress'),cancel=el('.ghost'),retry=el('.primary');
  el('strong').textContent=title;bar.setAttribute('aria-label',title);
  document.body.append(box);
  let start,changed,sample,base,last,rate,total,phase,timer;
  const draw=()=>{
   const now=performance.now(),idle=(now-changed)/1000;
   const eta=rate>0&&idle<5&&total>last;
   el('.pt-stats').textContent=(last||total?size(last)+(total?L(' از ',' of ')+size(total):''):'')+
    (rate>0&&idle<5?'  ·  '+size(rate)+L(' در ثانیه','/s'):'');
   el('.pt-time').textContent=L('زمان سپری‌شده‌ ','Elapsed ')+duration(Math.floor((now-start)/1000))+
    (eta?L('  ·  حدود ','  ·  about ')+duration((total-last)/rate)+L(' تا پایان',' left'):
    idle>=6?L('  ·  بدون پیشرفت برای ','  ·  No progress for ')+duration(Math.floor(idle)):'');
  };
  function update(stage,description,bytes=0,all=0,file=''){
   const now=performance.now();
   if(stage!==phase||bytes<last||stage==='cached'){
    phase=stage;sample=changed=now;base=bytes;rate=0;
   }
   if(bytes!==last)changed=now;
   last=bytes;total=all;
   if(now-sample>=600&&bytes>base)rate=(bytes-base)*1000/(now-sample);
   if(all>0){
    const percent=stage==='ready'?100:Math.min(99,Math.floor(bytes/all*100));
    bar.value=percent;el('bdi').textContent=number(percent)+L('٪','%');
   }else{bar.removeAttribute('value');el('bdi').textContent=''}
   if(el('p').textContent!==description)el('p').textContent=description;
   el('small').textContent=file;draw();
  }
  function begin(message,stop){
   start=changed=sample=performance.now();last=base=rate=total=0;phase='';
   retry.hidden=true;box.dataset.state='running';el('.pt-help').textContent='';
   const action=stop||close;
   cancel.hidden=false;cancel.textContent=stop?L('لغو','Cancel'):L('پنهان کردن','Hide');cancel.onclick=action;
   box.oncancel=e=>{e.preventDefault();action()};
   update('waiting',message);clearInterval(timer);timer=setInterval(draw,1000);
   if(!box.open)box.showModal();
   if(stop)cancel.focus();
  }
  function close(){clearInterval(timer);box.close();box.remove()}
  function finish(state,message,help,again){
   clearInterval(timer);rate=0;draw();
   box.dataset.state=state;
   el('p').textContent=message;el('.pt-help').textContent=help;
   retry.hidden=!again;retry.textContent=L('تلاش دوباره','Retry');retry.onclick=again||null;
   cancel.hidden=false;cancel.textContent=L('بستن','Close');cancel.onclick=close;
   box.oncancel=e=>{e.preventDefault();close()};
   cancel.focus();
  }
  function confirm(message,run){
   box.dataset.state='confirm';el('p').textContent=message;
   retry.hidden=false;retry.textContent=L('شروع دریافت','Start download');retry.onclick=run;
   cancel.textContent=L('انصراف','Cancel');cancel.onclick=close;
   box.oncancel=e=>{e.preventDefault();close()};
   box.showModal();retry.focus();
  }
  function sources(files){
   if(!Array.isArray(files))return;
   const details=document.createElement('details'),summary=document.createElement('summary');
   summary.textContent=L('دریافت دستی فایل‌های اصلی','Download original files manually');
   details.append(summary);
   for(const url of files){
    if(!/^https:\/\/(github\.com\/(?:rhasspy\/piper|ggml-org\/whisper\.cpp)\/releases\/download|huggingface\.co\/(?:rhasspy\/piper-voices|ggerganov\/whisper\.cpp|armantee\/whisper-base-persian-ggml)\/resolve)\/[a-zA-Z0-9._/-]+$/.test(url))continue;
    const link=document.createElement('a');
    link.href=url;link.target='_blank';link.rel='noopener noreferrer';link.dir='ltr';
    link.textContent=url.split('/').pop();details.append(link);
   }
   if(details.childElementCount>1)el('.pt-help').append(details);
  }
  return {begin,update,finish,close,confirm,sources,onClose:fn=>box.addEventListener('close',fn,{once:true})};
 }

 async function voiceStream(response,report){
  if(!response.ok)throw {code:({401:'session',403:'local',409:'busy'})[response.status]||'service',status:response.status};
  if(!response.body||!response.headers.get('Content-Type')?.includes('application/x-ndjson'))throw {code:'version'};
  const reader=response.body.getReader(),decoder=new TextDecoder();
  let pending='';
  try{
   for(;;){
    const {value,done}=await reader.read();
    pending+=decoder.decode(value,{stream:!done});
    let i;
    while((i=pending.indexOf('\n'))!==-1){
     const event=JSON.parse(pending.slice(0,i));pending=pending.slice(i+1);
     if(event.stage==='error')throw event;
     report(event);
     if(event.stage==='ready'&&event.total>0&&event.bytes===event.total)return;
    }
    if(done||pending.length>8192)throw {code:'incomplete'};
   }
  }finally{await reader.cancel().catch(()=>{})}
 }
 function failure(e){
  const errors={
   http:L('منبع دانلود درخواست را رد کرد','Download source returned an error')+' (HTTP '+Number(e.status)+')',
   dns:L('نشانی سرور دانلود پیدا نشد.','Download host could not be resolved.'),
   network:L('ارتباط با منبع دانلود برقرار نشد یا قطع شد.','Download source unreachable or disconnected.'),
   certificate:L('گواهی امنیتی منبع دانلود تأیید نشد.','Download certificate verification failed.'),
   timeout:L('۷۵ ثانیه داده‌ای دریافت نشد.','No data received for 75 seconds.'),
   storage:L('ذخیرهٔ فایل در پوشهٔ کاربر ممکن نشد.','Cannot save the file in the user cache.'),
   disk:L('فضای دیسک کافی نیست.','Not enough disk space.'),
   permission:L('اجازهٔ دسترسی به فایل صدا وجود ندارد.','Access to the speech file was denied.'),
   integrity:L('اندازه یا اثر انگشت فایل معتبر نیست. فایل فعال نشد.','File size or checksum mismatch. File not activated.'),
   incomplete:L('انتقال پیش از تأیید نهایی قطع شد.','Transfer ended before verification.'),
   local:L('نصب صدا فقط با ورود معتبر روی خود ویندوز میزبان امکان‌پذیر است.','Use a signed-in session on the Windows host.'),
   session:L('دوباره وارد سامانه شوید.','Sign in again.'),
   busy:L('دریافت صدا در پنجرهٔ دیگری در جریان است.','Another window is setting up speech.'),
   service:L('برنامهٔ محلی پاسخ ناموفق داد','PAA returned an unsuccessful response')+' (HTTP '+Number(e.status)+')',
   version:L('نسخهٔ برنامه و صفحه هماهنگ نیست. برنامه را دوباره باز کنید.','Restart PAA and reload this page.')
  };
  return errors[e?.code]||L('ارتباط با برنامهٔ محلی قطع شد.','The connection to PAA was lost.');
 }
 function voice(locale,dictation=false){
  const folder=dictation?(locale==='fa'?'dictation/fa':'dictation'):'voices';
  const progress=panel(dictation?L('راه‌اندازی میکروفون جلسه','Meeting microphone setup'):L('راه‌اندازی صدای آفلاین','Offline speech setup'));
  const session=token(),scope=sessionStorage.getItem('paa_workspace');
  const current=()=>session===token()&&scope===sessionStorage.getItem('paa_workspace');
  return new Promise(resolve=>{
   let succeeded=false;
   progress.onClose(()=>resolve(succeeded&&current()));
   async function run(){
    if(!current()){progress.close();return}
    const controller=new AbortController();
    progress.begin(L('در حال اتصال به برنامه…','Connecting to PAA…'),()=>controller.abort());
    let file='',source='',timer,expired=false;
    const watch=()=>{
     clearTimeout(timer);
     timer=setTimeout(()=>{expired=true;controller.abort()},100000);
    };
    watch();
    const stages={
     check:L('بررسی فایل‌های موجود','Checking installed files'),
     cached:L('فایل سالم است','Verified cached file'),
     connect:L('اتصال به منبع دانلود','Connecting to source'),
     download:L('دریافت فایل','Downloading'),
     copy:L('کپی از پوشهٔ محلی','Copying local file'),
     verify:L('بررسی سلامت فایل','Verifying file'),
     ready:dictation?L('تبدیل گفتار به متن آماده است','Dictation is ready'):L('صدای آفلاین آماده است','Offline speech is ready')
    };
    try{
     const res=await fetch('/api/meetings/voice/setup',{method:'POST',signal:controller.signal,headers:{Authorization:'Bearer '+session,'Content-Type':'application/json',Accept:'application/x-ndjson'},body:JSON.stringify({install:true,locale,dictation})});
     await voiceStream(res,event=>{
      watch();
      if(!current()){controller.abort();throw {code:'session'}}
      if(event.stage==='heartbeat')return;
      const {stage,index,count,bytes,total}=event;
      file=event.file||'';
      source=index===1?'GitHub':'Hugging Face';
      const step=number(index)+L(' از ',' of ')+number(count);
      progress.update(stage,stages[stage]+' · '+step,bytes,total,file);
     });
     succeeded=true;
     progress.finish('ready',stages.ready,dictation?L('در جلسه با میکروفون صحبت کن، توقف را بزن و متن را پیش از ارسال بررسی کن.','In the room, use Microphone, then Stop. Review your words before sending.'):L('در جلسه بلندگو را روشن کن تا پاسخ اعضا را بشنوی.','Turn on the room speaker to hear replies.'));
    }catch(error){
     const stopped=controller.signal.aborted&&!expired;
     const offline=file&&['dns','network','certificate','http','timeout','incomplete','integrity'].includes(error?.code);
     const help=offline?source+L(' · در صورت محدودیت شبکه، فایل‌های اصلی را در پوشهٔ '+folder+' کنار برنامه بگذارید و دوباره تلاش کنید.',' · If access is restricted, put the original files in the '+folder+' folder beside PAA and retry.'):
      L('فایل‌های تأییدشده دوباره دانلود نمی‌شوند.','Verified files will be reused.');
     progress.finish(stopped?'cancelled':'error',expired?L('برنامهٔ محلی پاسخ نداد.','PAA stopped responding.'):stopped?L('دریافت لغو شد.','Download cancelled.'):failure(error),help,current()?run:null);
     if(offline)progress.sources(error.sources);
    }finally{clearTimeout(timer)}
   }
   if(dictation){
    progress.confirm(locale==='fa'?L('دریافت حدود ۸۶ مگابایت برای تشخیص گفتار فارسی روی این دستگاه','Download about 86 MB for Persian dictation on this device'):L('دریافت حدود ۶۴ مگابایت برای تشخیص گفتار انگلیسی روی این دستگاه','Download about 64 MB for English dictation on this device'),run);
   }else progress.confirm(locale==='fa'?L('دریافت و بررسی حدود ۱۵۰ مگابایت برای صدای فارسی روی این دستگاه','Download and verify about 150 MB for Persian speech on this device'):L('دریافت و بررسی حدود ۸۶ مگابایت برای صدای انگلیسی روی این دستگاه','Download and verify about 86 MB for English speech on this device'),run);
  });
 }

 // XHR exposes upload progress as well as downloaded bytes. Streaming chat
 // and background polling keep their existing fetch readers.
 function transfer(url,options={}){
  const dest=new URL(url,location.href);
  if(dest.origin!==location.origin)throw new TypeError('Unexpected transfer destination');
  const {body,signal}=options;
  const sending=body instanceof FormData;
  return new Promise((resolve,reject)=>{
   if(signal?.aborted)return reject(signal.reason);
   const xhr=new XMLHttpRequest();
   const progress=panel(sending?L('ارسال فایل','File upload'):L('دریافت فایل','File download'));
   const abort=()=>xhr.abort();
   const complete=()=>{signal?.removeEventListener('abort',abort);progress.close()};
   const report=(stage,title)=>e=>progress.update(stage,title,e.loaded,e.lengthComputable?e.total:0);
   try{
    xhr.open(options.method||'GET',dest.href);xhr.responseType='blob';
    if(!signal)xhr.timeout=600000;
    xhr.ontimeout=()=>{complete();reject(new DOMException(L('زمان انتقال تمام شد.','Transfer timed out.'),'TimeoutError'))};
    for(const [k,v] of new Headers(options.headers))xhr.setRequestHeader(k,v);
    if(sending){
     xhr.upload.onprogress=report('upload',L('در حال ارسال','Uploading'));
     xhr.upload.onload=()=>progress.update('processing',L('ارسال تمام شد، در حال پردازش…','Upload complete. Processing…'));
    }
    xhr.onprogress=report('download',sending?L('دریافت نتیجه','Receiving result'):L('در حال دریافت','Downloading'));
    xhr.onabort=()=>{complete();reject(signal?.reason||new DOMException('Aborted','AbortError'))};
    xhr.onerror=()=>{complete();reject(new TypeError(L('ارتباط قطع شد.','Connection lost.')))};
    xhr.onload=()=>{
     complete();
     try{
      const headers=new Headers();
      for(const name of ['Content-Type','Content-Disposition','Content-Length']){
       const value=xhr.getResponseHeader(name);if(value)headers.set(name,value);
      }
      resolve(new Response([204,205,304].includes(xhr.status)?null:xhr.response,{status:xhr.status,headers}));
     }catch(e){reject(e)}
    };
    signal?.addEventListener('abort',abort,{once:true});
    progress.begin(sending?L('آماده‌سازی ارسال…','Preparing upload…'):L('در انتظار آماده‌سازی فایل…','Waiting for the file…'),null);
    xhr.send(body);
   }catch(e){complete();reject(e)}
  });
 }
 return {voice,transfer};
})();
