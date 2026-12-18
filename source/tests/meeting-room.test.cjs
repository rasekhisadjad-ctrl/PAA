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
