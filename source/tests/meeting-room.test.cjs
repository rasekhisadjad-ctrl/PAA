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
