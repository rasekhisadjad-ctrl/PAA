const test=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs');
const vm=require('node:vm');
const path=require('node:path');
const js=file=>fs.readFileSync(path.resolve(__dirname,'../web',file),'utf8');

test('meeting AI is isolated and does not change analysis or assistant defaults',()=>{
 const src=js('meetings.js');
 assert.match(src,/\/meetings\/settings/);
 assert.doesNotMatch(src,/\/default['"`]|localStorage\.setItem|\/studio|\/api\/integrations/);
 assert.match(src,/\.abort\(\)/);
 assert.match(js('app.js'),/id="meeting-settings"/);
 assert.match(js('app.js'),/\/meetings\?analysis=/);
});

test('available local voices cover the active roster before reuse and respect pins',()=>{
 const context={window:{}};
 vm.runInNewContext(js('meeting_media.js'),context);
 const voices=['a','b','c'].map(voiceURI=>({voiceURI}));
 const pins=new Map([['qa','b'],['chair','uninstalled']]);
 const assigned=context.meetingRosterVoices(['chair','qa','arch'],voices,pins);
 assert.equal(assigned.get('qa').voiceURI,'b');
 assert.equal(new Set(assigned.values()).size,3);
 assert.equal(context.meetingRosterVoices(['qa','api'],[],pins).size,0);
 const few=context.meetingRosterVoices(['chair','qa','arch'],voices.slice(0,2),pins);
 assert.equal(new Set(few.values()).size,2);
});

test('portrait articulation tracks PCM silence, backward seeks and labial closure',()=>{
 const context={window:{}};
 vm.runInNewContext(js('meeting_motion.js'),context);
 const {track}=context.window.paaMeetingMotion;
 const wav=Buffer.alloc(44+16000*2);
 wav.write('RIFF');wav.writeUInt32LE(wav.length-8,4);wav.write('WAVEfmt ',8);
 wav.writeUInt32LE(16,16);wav.writeUInt16LE(1,20);wav.writeUInt16LE(1,22);
 wav.writeUInt32LE(16000,24);wav.writeUInt16LE(16,34);wav.write('data',36);wav.writeUInt32LE(32000,40);
 for(let i=4000;i<12000;i++)wav.writeInt16LE(Math.round(6000*Math.sin(i/9)),44+i*2);
 const sample=track(wav.buffer,'2'.repeat(10)+'1'.repeat(5)+'3'.repeat(10));
 assert.equal(sample(.02)[0],0);
 assert.equal(sample(.47)[0],0);
 assert.ok(sample(.68)[0]>.2);
 assert.equal(sample(.95)[0],0);
 assert.ok(sample(.31)[0]>.2);
 assert.equal(track(wav.buffer.slice(0,40),''),null);
});

test('missing redirected devices keep text enabled without starting recognizer',async()=>{
 const controls=[], messages=[];
 let probes=0;
 function Recognition(){}
 Recognition.prototype.processLocally=false;
 Recognition.available=()=>{probes++;throw Error('must not probe')};
 const video={hidden:true};
 const root={querySelector:s=>s==='video'?video:{append:x=>controls.push(x)},querySelectorAll:()=>[]};
 const context={window:{SpeechRecognition:Recognition},navigator:{mediaDevices:{enumerateDevices:async()=>[]}},
  document:{createElement:()=>({dataset:{},setAttribute(){}}),addEventListener(){},removeEventListener(){}},
  paaLocalized:(fa,en)=>en};
 vm.runInNewContext(js('meeting_media.js'),context);
 const media=context.window.paaMeetingMedia(root,()=>({}),s=>messages.push(s));
 for(const b of controls) await b.onclick();
 assert.equal(probes,0);
 assert.equal(controls.length,3);
 assert.equal(messages.length,3);
 assert.equal(video.hidden,true);
 media.close();
});

test('meeting role suggestions are local, bounded and follow scope and typed topic',()=>{
 const context={window:{addEventListener(){}}};
 vm.runInNewContext(js('meetings.js')+';this.pick=paaMeetings.suggest',context);
 const pick=(topic,scope='')=>Array.from(context.pick(scope,topic,'chair'));
 assert.deepEqual(pick('تغییرات سوئگر'),['api','arch','qa']);
 assert.deepEqual(pick('عملکرد مدل'),['arch','data','qa']);
 assert.ok(pick('security','team').includes('security'));
 assert.ok(pick('مارکت','daily').includes('review'));
 assert.equal(new Set(pick('API model امنیت','swagger')).size,5);
 assert.deepEqual(pick(''),['chair']);
});

test('background status retries a dropped read without losing the room or replaying generation',async()=>{
 const marker='a'.repeat(32),calls=[],notices=[];
 let saved=marker,timer;
 const context={window:{addEventListener(){}},document:{getElementById:()=>null},
  token:()=> 'synthetic',paaLocalized:(fa,en)=>en,toast:v=>notices.push(v),
  sessionStorage:{getItem:()=>saved,removeItem:()=>{saved=null}},
  clearTimeout(){},setTimeout:f=>{timer=f},
  get:async path=>{calls.push(path);if(calls.length===1)throw Error('offline');return {working:false,workerNote:'429'}}};
 vm.runInNewContext(js('meetings.js')+';this.bind=paaMeetings.bind',context);
 context.bind('/teams');
 await timer();
 assert.equal(saved,marker);
 await timer();
 assert.deepEqual(calls,Array(2).fill('/meetings/'+marker+'/status'));
 assert.equal(saved,null);
 assert.equal(notices.length,1);
 assert.match(notices[0],/429/);
});

test('local speech keeps mixed banking terms editable and discards late events on hide',async()=>{
 const controls=[],utterances=[],captions={textContent:''},draft={value:'پرسش',focus(){}};
 let recognizer,hide,aborted=false;
 class Recognition {
  static async available(opts){assert.equal(opts.processLocally,true);return 'available'}
  start(){recognizer=this}
  abort(){aborted=true}
 }
 Recognition.prototype.processLocally=false;
 const voices=[{lang:'fa-IR',localService:false,voiceURI:'remote'},{lang:'en-US',localService:true,voiceURI:'other'},{lang:'fa-IR',localService:true,voiceURI:'local'}];
 const synth={getVoices:()=>voices,speak:u=>utterances.push(u),cancel:()=>{utterances.length=0}};
 const video={},bar={append:b=>controls.push(b)},tile={classList:{add(){},remove(){}}};
 const root={isConnected:true,querySelector:s=>({
  video,'[data-m=media]':bar,'[data-m="captions"]':captions,'[data-m="cc"]':{checked:true},
  '.mt-host':tile,'[data-role="qa"]':tile
 })[s],querySelectorAll:()=>[tile]};
 const document={hidden:false,createElement:()=>({dataset:{},setAttribute(){}}),addEventListener:(k,f)=>{hide=f},removeEventListener(){}};
 const context={window:{SpeechRecognition:Recognition,speechSynthesis:synth},SpeechSynthesisUtterance:class {},document,
  navigator:{mediaDevices:{enumerateDevices:async()=>[{kind:'audioinput'}]}},paaLocalized:fa=>fa,setTimeout,clearTimeout};
 vm.runInNewContext(js('meeting_media.js'),context);
 const media=context.window.paaMeetingMedia(root,()=>draft,()=>{});
 assert.equal(recognizer,undefined);
 await controls[1].onclick();
 media.speak({role:'qa',text:'پرسش'},['qa']);
 assert.equal(utterances[0].voice.voiceURI,'local');
 await controls[2].onclick();
 assert.equal(utterances.length,0);
 assert.equal(recognizer.lang,'fa-IR');
 assert.equal(recognizer.processLocally,true);
 const result=(text,final)=>({0:{transcript:text},isFinal:final});
 recognizer.onresult({resultIndex:0,results:[result('مانده',false)]});
 assert.equal(captions.textContent,'مانده');
 assert.equal(draft.value,'پرسش');
 const batch={resultIndex:0,results:[result('مانده حساب',true),result('getBalance ۱۲۳',true)]};
 recognizer.onresult(batch);recognizer.onresult(batch);
 assert.equal(draft.value,'پرسش مانده حساب getBalance ۱۲۳');
 document.hidden=true;hide();
 assert.ok(aborted);
 document.hidden=false;
 recognizer.onresult({resultIndex:0,results:[result('late',true)]});
 assert.equal(draft.value,'پرسش مانده حساب getBalance ۱۲۳');
 assert.equal(captions.textContent,'');
 media.close();
});

test('meeting call ceilings account for follow-ups, independent passes and votes',()=>{
 const context={window:{addEventListener(){}}};
 vm.runInNewContext(js('meetings.js')+';this.limit=paaMeetings.callLimit',context);
 assert.equal(context.limit(0),0);
 assert.equal(context.limit(1),3);
 assert.equal(context.limit(4,'vote'),4);
 assert.equal(context.limit(4,'challenge'),10);
 assert.equal(context.limit(1,'challenge'),3);
});

test('meeting PCM worklet batches signed mono samples and flushes once on stop',()=>{
 let Processor;
 const events=[];
 const ctx={AudioWorkletProcessor:class{constructor(){this.port={postMessage:s=>events.push(s)}}},
  registerProcessor(name,impl){assert.equal(name,'meeting-pcm');Processor=impl}};
 vm.runInNewContext(js('meeting_pcm.js'),ctx);
 const rec=new Processor();
 rec.process([[new Float32Array(2048)]]);
 rec.process([[[-2,0,1.5]]]);
 rec.port.onmessage();
 assert.equal(events[0].length,2048);
 assert.deepEqual(Array.from(events[1]),[-32767,0,32767]);
 assert.equal(events[2],null);
});

function playbackFixture(engine,transport,setup){
 const controls=[],utterances=[],captions={textContent:''},cc={checked:true},classes=new Set();
 const tile={classList:{add(...keys){keys.forEach(k=>classes.add(k))},remove(...keys){keys.forEach(k=>classes.delete(k))}}};
 const root={isConnected:true,querySelector:s=>({
  '[data-m=media]':{append:x=>controls.push(x)},'[data-m="playback"]':engine,'[data-m="captions"]':captions,'[data-m="cc"]':cc,
  '[data-role="qa"]':tile,'[data-role="api"]':tile,video:{}
 })[s],querySelectorAll:()=>[tile]};
 const document={hidden:false,createElement:()=>({dataset:{},setAttribute(){}}),addEventListener(){},removeEventListener(){}};
 const synth={getVoices:()=>setup?[]:[{lang:'fa-IR',localService:true}],speak:u=>utterances.push(u),cancel(){}};
 const context={window:{speechSynthesis:synth,paaTransfers:{voice:setup}},SpeechSynthesisUtterance:class{constructor(text){this.text=text}},
  document,paaLocalized:fa=>fa,setTimeout,clearTimeout,fetch:transport,AbortController,token:()=>''};
 vm.runInNewContext(js('meeting_media.js'),context);
 const media=context.window.paaMeetingMedia(root,()=>({}),()=>{});
 media.enable(()=>{});
 return {media,utterances,captions,classes,cc,controls};
}

test('speech is serialized across speakers and late events cannot interrupt a newer turn',async()=>{
 const {media,utterances,captions,classes,cc}=playbackFixture();
 const say=(role,text)=>media.speak({role,text},['qa','api']);
 const a=say('qa','بررسی GET /items [services:0]');const b=say('api','گام بعدی');
 assert.equal(utterances.length,1);
 const first=utterances[0];
 assert.equal(first.text,'بررسی GET /items');
 first.onstart();assert.ok(classes.has('mt-voice'));
 first.onend();await a;await new Promise(setImmediate);
 assert.equal(utterances.length,2);
 const second=utterances[1];second.onstart();first.onend();
 assert.equal(captions.textContent,'گام بعدی');
 cc.checked=false;cc.onchange();assert.equal(captions.textContent,'');
 second.onend();await b;media.close();
});

test('ending capture preserves the last speaker and queued draft minutes',async()=>{
 const {media,utterances}=playbackFixture();
 const reply=media.speak({role:'qa',text:'راه‌حل'},['qa']);
 media.stopCapture();
 const final=media.speak({role:'minutes',text:'جمع‌بندی'},['qa']);
 utterances[0].onend();await reply;await new Promise(setImmediate);
 assert.equal(utterances[1].text,'جمع‌بندی');
 utterances[1].onend();await final;media.close();
});

test('cancel drains waiting speech without replay and releases the active turn',async()=>{
 const {media,utterances,captions,classes}=playbackFixture();
 const one=media.speak({role:'qa',text:'یک'},['qa']);
 const two=media.speak({role:'qa',text:'دو'},['qa']);
 media.silence();await Promise.all([one,two]);
 utterances[0].onstart();
 assert.equal(utterances.length,1);assert.equal(captions.textContent,'');assert.equal(classes.size,0);
 media.close();
});

test('Persian subtitles advance on word offsets and failure releases subsequent speech',async()=>{
 const {media,utterances,captions}=playbackFixture();
 const text='یک دو سه چهار پنج شش هفت هشت نه ده یازده دوازده';
 const a=media.speak({role:'qa',text},['qa']);const b=media.speak({role:'qa',text:'دوباره'},['qa']);
 utterances[0].onstart();assert.ok(!captions.textContent.includes('دوازده'));
 utterances[0].onboundary({charIndex:text.indexOf('یازده')});assert.ok(captions.textContent.includes('یازده'));
 utterances[0].onerror();await a;await new Promise(setImmediate);
 assert.equal(utterances[1].text,'دوباره');utterances[1].onend();await b;media.close();
});

test('long Persian replies keep all phrases in sequence before the next speaker',async()=>{
 const {media,utterances}=playbackFixture();
 const text='ثبت شد. '.repeat(88).trim();
 const first=media.speak({role:'api',text},['qa','api']);
 const last=media.speak({role:'qa',text:'پایان'},['qa','api']);
 for(let i=0;i<utterances.length;i++){
  assert.ok(utterances[i].text.length<=230);
  utterances[i].onend();
  await new Promise(setImmediate);
 }
 await Promise.all([first,last]);
 assert.equal(utterances.at(-1).text,'پایان');
 assert.equal(utterances.slice(0,-1).map(u=>u.text).join(' '),text);
 media.close();
});

function preflightFixture(devices){
 const fields={};
 for(const k of ['checkMedia','checkMic','checkCamera','checkVoice','checkStatus','checkStop','checkLevel','checkVideo','checkEngine','checkRole'])fields[k]={open:true,hidden:false,value:'',setAttribute(){},addEventListener(){}};
 fields.checkRole.value='api';
 const handlers={},utterances=[],requests=[];
 const document={hidden:false,addEventListener:(k,v)=>handlers[k]=v,removeEventListener:k=>delete handlers[k]};
 const context={window:{speechSynthesis:{getVoices:()=>[{localService:false,lang:'fa'},{localService:true,lang:'fa-IR'}],speak:u=>utterances.push(u),cancel(){}}},
  SpeechSynthesisUtterance:class{constructor(text){this.text=text}},document,navigator:{mediaDevices:devices},paaLocalized:fa=>fa,
  token:()=>'',fetch:async(url,opts)=>{requests.push([url,JSON.parse(opts.body)]);return {ok:false}},AbortController,setTimeout,clearTimeout};
 vm.runInNewContext(js('meeting_media.js'),context);
 const root={isConnected:true,querySelector:s=>fields[s.split('"')[1]]};
 const close=context.window.paaMeetingCheck(root,['chair','api']);
 return {fields,handlers,close,utterances,requests,document};
}

test('device checks release a late microphone grant on navigation without sending audio',async()=>{
 let resolve,stops=0;
 const {fields,close,requests}=preflightFixture({getUserMedia:()=>new Promise(r=>resolve=r)});
 const grant=fields.checkMic.onclick();
 close();resolve({getTracks:()=>[{stop(){stops++}}]});await grant;
 assert.equal(stops,1);assert.deepEqual(requests,[]);
});

test('preview respects language, keeps hidden devices off and only sends a fixed server sample',async()=>{
 const {fields,handlers,close,utterances,requests,document}=preflightFixture({getUserMedia:async()=>{throw Error('denied')}});
 await fields.checkCamera.onclick();
 assert.equal(fields.checkVideo.hidden,true);
 fields.checkVoice.onclick();
 assert.equal(utterances[0].voice.localService,true);
 assert.match(utterances[0].text,/تراکنش/);
 document.hidden=true;handlers.visibilitychange();
 assert.equal(fields.checkStop.hidden,true);
 await fields.checkVoice.onclick();assert.equal(utterances.length,1);
 document.hidden=false;
 fields.checkEngine.value='server';
 await fields.checkVoice.onclick();
 assert.equal(requests.length,1);assert.equal(requests[0][0],'/api/meetings/voice');
 assert.deepEqual(requests[0][1],{locale:'fa',role:'api',text:utterances[0].text});
 close();
});

test('losing a redirected camera releases preview and restores a usable lobby',async()=>{
 const track={stop(){this.stopped=true}};
 const {fields,close,requests}=preflightFixture({getUserMedia:async()=>({getTracks:()=>[track]})});
 fields.checkVideo.play=async()=>{};
 await fields.checkCamera.onclick();
 assert.equal(fields.checkVideo.hidden,false);
 track.onended();
 assert.equal(track.stopped,true);
 assert.equal(fields.checkVideo.srcObject,null);
 assert.equal(fields.checkStop.hidden,true);
 assert.equal(requests.length,0);
 close();
});

test('word timing follows per-word offsets and ignores bad tracks',()=>{
 const context={window:{}};
 vm.runInNewContext(js('meeting_media.js'),context);
 const clock=context.meetingWordClock('0,220,900,1750',4);
 assert.equal(clock(0.7),1);
 assert.equal(clock(1.75),3);
 assert.equal(clock(0.02),0);
 for(const raw of ['','0,12,10','1,2,3','0,NaN','0,-2','0,99999999'])assert.equal(context.meetingWordClock(raw,2),null);
 assert.equal(context.meetingWordClock('0,12,10',3),null);
});

test('unavailable PAA speech uses one matched local voice without a retry loop',async()=>{
 let calls=0;
 const {media,utterances}=playbackFixture({value:'server'},async()=>{calls++;return {ok:false,status:502}});
 const done=media.speak({role:'api',text:'آزمایش'},['api']);
 await new Promise(setImmediate);
 assert.equal(utterances.length,1);
 assert.equal(utterances[0].lang,'fa-IR');
 utterances[0].onerror();await done;
 assert.equal(calls,1);media.close();
});

test('closing a pending request prevents a delayed fallback',async()=>{
 let finish;
 const {media,utterances}=playbackFixture({value:'server'},()=>new Promise(r=>finish=r));
 const done=media.speak({role:'api',text:'آزمایش'},['api']);
 media.close();finish({ok:false,status:503});await done;await new Promise(setImmediate);
 assert.equal(utterances.length,0);
});

test('sample falls back to installed matching speech only',async()=>{
 const {fields,utterances,close}=preflightFixture({});
 fields.checkEngine.value='server';await fields.checkVoice.onclick();
 assert.equal(utterances.length,1);
 assert.equal(utterances[0].voice.localService,true);
 assert.equal(utterances[0].lang,'fa-IR');
 close();
});

test('voice setup waits for verified completion across arbitrary stream chunks',async()=>{
 const context={window:{},TextDecoder};
 vm.runInNewContext(js('transfers.js').replace('return {voice,transfer};','return {voice,transfer,voiceStream};'),context);
 const read=context.window.paaTransfers.voiceStream;
 const response=rows=>new Response(new ReadableStream({start(controller){
  const bytes=new TextEncoder().encode(rows.map(row=>JSON.stringify(row)+'\n').join(''));
  for(let i=0;i<bytes.length;i+=7)controller.enqueue(bytes.slice(i,i+7));
  controller.close();
 }}),{headers:{'Content-Type':'application/x-ndjson'}});
 const events=[{stage:'download',bytes:5,total:10},{stage:'heartbeat'},{stage:'verify',bytes:10,total:10}];
 await assert.rejects(read(new Response(null,{status:503}),()=>{}),e=>e.code==='service'&&e.status===503);
 const seen=[];
 await assert.rejects(read(response(events),()=>{}),e=>e.code==='incomplete');
 await assert.rejects(read(response([...events,{stage:'error',code:'integrity'}]),()=>{}),e=>e.code==='integrity');
 await read(response([...events,{stage:'ready',bytes:10,total:10}]),e=>seen.push(e.stage));
 assert.deepEqual(seen,['download','heartbeat','verify','ready']);
});

test('absent voice offers setup once and honours a choice to stay in text',async()=>{
 let offers=0,calls=0;
 const {media}=playbackFixture({value:'server'},async()=>{calls++;return {ok:false,status:503}},async lang=>{assert.equal(lang,'fa');offers++;return false});
 await media.speak({role:'api',text:'سلام'},['api','qa']);
 await media.speak({role:'qa',text:'سلام'},['api','qa']);
 assert.equal(offers,1);assert.equal(calls,1);media.close();
});
test('successful setup retries only the interrupted utterance once',async()=>{
 const spoken=[];let offers=0;
 const {media}=playbackFixture({value:'server'},async(_,opts)=>{spoken.push(JSON.parse(opts.body).text);return {ok:false,status:503}},async()=>{offers++;return true});
 await media.speak({role:'api',text:'سلام'},['api']);
 assert.deepEqual(spoken,['سلام','سلام']);assert.equal(offers,1);media.close();
});

test('synthesis errors do not trigger downloads and remain distinct from missing assets',async()=>{
 let offers=0;const warnings=[];
 for(const status of [500,504,403]){
  const {media}=playbackFixture({value:'server'},async()=>({ok:false,status}),async()=>{offers++;return false});
  media.enable(text=>warnings.push(text));
  await media.speak({role:'api',text:'آزمایش'},['api']);
  media.close();
 }
 assert.equal(offers,0);
 assert.equal(new Set(warnings).size,3);
});

test('captioned speaker and microphone are independent and use room language',async()=>{
 const controls=[],draft={value:'',focus(){}};
 let lang,active;
 class Recognition{
  static async available(opts){lang=opts.langs[0];return 'available'}
  start(){active=this}
  stop(){this.onend()}
 }
 Recognition.prototype.processLocally=false;
 const root={isConnected:true,querySelector:s=>({'[data-m=media]':{append:b=>controls.push(b)},video:{},'[data-m="captions"]':{}})[s],querySelectorAll:()=>[]};
 const context={window:{SpeechRecognition:Recognition},navigator:{mediaDevices:{enumerateDevices:async()=>[{kind:'audioinput'}]}},
  document:{createElement:()=>({dataset:{},setAttribute(k,v){this[k]=v}}),addEventListener(){},removeEventListener(){}},paaLocalized:(fa,en)=>en};
 vm.runInNewContext(js('meeting_media.js'),context);
 const media=context.window.paaMeetingMedia(root,()=>draft,()=>{},'fa');
 const [,speaker,mic]=controls;
 assert.equal(speaker['data-device'],'speaker');assert.equal(mic['data-device'],'mic');
 assert.equal(mic.textContent,'Microphone');await speaker.onclick();assert.equal(speaker.textContent,'Mute');
 await mic.onclick();assert.equal(mic.textContent,'Stop');assert.equal(lang,'fa-IR');
 active.onresult({results:[{0:{transcript:'سلام'},isFinal:true}]});assert.equal(draft.value,'سلام');
 await mic.onclick();assert.equal(mic.textContent,'Microphone');assert.equal(speaker['aria-pressed'],'true');
 media.close();
});

test('microphone setup retries only a missing pack, within the same room and workspace',async()=>{
 for(const mode of ['ready','cancel','switch','still-missing','busy']){
  const controls=[],draft={value:'draft',focus(){}},notices=[],offers=[],recordings=[];
  let node,scope='first',stopped=false;
  class Context{
   constructor(){this.audioWorklet={addModule:async()=>{}}}
   async resume(){} async close(){} createMediaStreamSource(){return {connect:n=>n}}
  }
  class Worklet{
   constructor(){node=this;this.port={postMessage:()=>this.port.onmessage({data:null})}}
   connect(){} disconnect(){}
  }
  const track={stop(){stopped=true}};
  const root={isConnected:true,querySelector:s=>({'[data-m=media]':{append:b=>controls.push(b)},video:{},'[data-m="recognizer"]':{value:'whisper'},'[data-m="captions"]':{}})[s],querySelectorAll:()=>[]};
  const context={window:{paaTransfers:{voice:async(...args)=>{offers.push(args);if(mode==='switch')scope='second';return mode!=='cancel'}}},
   navigator:{mediaDevices:{getUserMedia:async()=>({getTracks:()=>[track]})}},AudioContext:Context,AudioWorkletNode:Worklet,
   AbortController,Blob,setTimeout,clearTimeout,sessionStorage:{getItem:()=>scope},token:()=>'session',
   document:{createElement:()=>({dataset:{},setAttribute(){},removeAttribute(){}}),addEventListener(){},removeEventListener(){}},
   paaLocalized:(fa,en)=>en,fetch:async(url,opt)=>{
    recordings.push([url,opt.body.size,stopped]);
    if(mode==='busy')return {status:429};
    if(recordings.length===1||mode==='still-missing')return {status:503};
    return {ok:true,json:async()=>({text:'سلام'})};
   }};
  vm.runInNewContext(js('meeting_media.js'),context);
  const media=context.window.paaMeetingMedia(root,()=>draft,msg=>notices.push(msg),'fa');
  const mic=controls[2];
  await mic.onclick();node.port.onmessage({data:new Int16Array(4000)});await mic.onclick();
  await new Promise(resolve=>setImmediate(resolve));
  assert.deepEqual(offers,mode==='busy'?[]:[['fa',true]]);
  assert.equal(recordings.length,['ready','still-missing'].includes(mode)?2:1);
  for(const item of recordings)assert.deepEqual(item,['/api/meetings/transcribe?lang=fa',8000,true]);
  assert.equal(draft.value,mode==='ready'?'draft سلام':'draft');
  assert.equal(mic.disabled,false);media.close();
 }
});

test('action review asks for consent and shows the returned draft without marking completion',async()=>{
 for(const lang of ['fa','en']){
  const nodes=new Map(),node=k=>{if(!nodes.has(k))nodes.set(k,{value:'',innerHTML:'',hidden:false});return nodes.get(k)};
  const calls=[],notes=[];let consent=false;
  const m={id:'fixture',title:'Daily',scope:'daily',roles:['qa'],tasks:[{id:'one',owner:'Mahsa',ownerRole:'qa',text:'Check recovery',status:'open'}],messages:[],documents:[]};
  const context={window:{},document:{documentElement:{dataset:{theme:'dotin'}}},
   paaLocalized:(fa,en)=>lang==='en'?en:fa,esc:v=>String(v??'').replace(/&/g,'&amp;').replace(/</g,'&lt;').replace(/"/g,'&quot;'),arr:v=>v||[],user:()=>({role:'ANALYST'}),
   confirm:()=>consent,setInterval:()=>1,clearInterval(){},Date};
  vm.runInNewContext(js('meeting_tools.js')+';this.mount=meetingTools.tools',context);
  const render=context.mount({root:{},q:(r,k)=>node(k),btn:(k,v)=>'<button data-do="'+k+'">'+v+'</button>',opt:()=>'',name:()=> 'Mahsa',job:()=> 'QA',keys:['qa'],field:()=>'',prose:()=>'',read:()=>m,note:v=>notes.push(v),
   perform:async(action,opts)=>{calls.push([action,opts.target,opts.consent]);m.tasks[0].reviewDraft='Review <draft>';m.tasks[0].status='in_progress';return true}});
  render();
  assert.match(node('tasks').innerHTML,/data-do="execute-0"/);
  const click=()=>node('desk').onclick({target:{closest:()=>({dataset:{do:'execute-0'}})},stopPropagation(){}});
  click();await Promise.resolve();assert.equal(calls.length,0);
  consent=true;click();await new Promise(resolve=>setImmediate(resolve));
  assert.deepEqual(calls,[['execute','one',true]]);
  assert.ok(!m.tasks[0].done);
  assert.match(node('tasks').innerHTML,/Review &lt;draft>/);
  assert.doesNotMatch(node('tasks').innerHTML,/data-do="execute-0"/);
  assert.equal(node('actionProgress').hidden,true);
 }
});
