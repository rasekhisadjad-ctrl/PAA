'use strict';
const fs=require('node:fs'),vm=require('node:vm'),assert=require('node:assert/strict');
const js=fs.readFileSync(__dirname+'/../source/web/analysis_floating.js','utf8');
let currentActive=[],status='AI_INTERRUPTED';
const session=new Map();const storage=new Map();
const panel={innerHTML:'',querySelector:()=>null};
const wrapper={innerHTML:'',querySelector:()=>panel};
const document={
  addEventListener:()=>{},getElementById:()=>wrapper,querySelectorAll:()=>[],
  body:{appendChild:()=>{}},createElement:()=>wrapper,
};
const scope={
 document,window:{},sessionStorage:{getItem:k=>session.get(k)||null,setItem:(k,v)=>session.set(k,v)},
 localStorage:{getItem:k=>storage.get(k)||null,setItem:(k,v)=>storage.set(k,v)},
 location:{pathname:'/runs',search:''},innerWidth:1400,innerHeight:900,
 setInterval:()=>1,setTimeout:()=>1,token:()=> 'fake',user:()=>({id:2}),
 applyPersianNumerals:()=>{},
 get:async path=>path.includes('dashboard/runs')?{runs:currentActive}:{id:42,status,progress:87,documentTitle:'سرویس X',teamId:5,businessId:7,selectedServiceKey:'GET /x',apiDocSourceId:10,swaggerVersionId:20},
 arr:x=>Array.isArray(x)?x:[],obj:x=>x&&typeof x==='object'?x:{},esc:s=>String(s??''),stageFa:s=>String(s||''),labelStatus:s=>s,
 paaDragContext:null,console
};
scope.paaAppearance={english:false};
vm.createContext(scope);
vm.runInContext(fs.readFileSync(__dirname+'/../source/web/messages.js','utf8'),scope);
vm.runInContext(js,scope);
(async()=>{
  vm.runInContext('paaRememberRun(42)',scope);
  await vm.runInContext('paaGlobalAnalysisTick()',scope);
  assert.equal(vm.runInContext('paaGlobalAnalysis.finished.size',scope),1,'failed run should announce once');
  assert.match(vm.runInContext('paaFloatingMarkup()',scope),/تحلیل AI ناتمام/);
  // The SAME run moves from AI_INTERRUPTED -> QUEUED/RUNNING.
  vm.runInContext('paaRememberRun(42)',scope);
  assert.equal(vm.runInContext('paaGlobalAnalysis.finished.size',scope),0,'retry should discard obsolete failed popup synchronously');
  currentActive=[{id:42,status:'RUNNING',progress:87,title:'سرویس X',stage:'استخراج',teamId:5,businessId:7,selectedServiceKey:'GET /x',apiDocSourceId:10,swaggerVersionId:20}];
  await vm.runInContext('paaGlobalAnalysisTick()',scope);
  let html=vm.runInContext('paaFloatingMarkup()',scope);
  assert.equal(vm.runInContext('paaGlobalAnalysis.runs.size',scope),1);
  assert.equal(vm.runInContext('paaGlobalAnalysis.finished.size',scope),0);
  assert.equal((html.match(/paa-mini-active/g)||[]).length,1);
  assert.equal((html.match(/paa-mini-finished/g)||[]).length,0);
  assert.ok(!html.includes('<span>جابه‌جایی</span>'),'no visible drag label');
  assert.match(html,/paa-mini-drag-handle/,'drag grip must remain');
  // Historical stale notification from another run must not double the same scope.
  vm.runInContext("paaGlobalAnalysis.finished.set(41,{id:41,status:'AI_INTERRUPTED',title:'سرویس X',teamId:5,businessId:7,selectedServiceKey:'GET /x',apiDocSourceId:10,swaggerVersionId:20})",scope);
  await vm.runInContext('paaGlobalAnalysisTick()',scope);
  assert.equal(vm.runInContext('paaGlobalAnalysis.finished.has(41)',scope),false,'same source+scope old failure suppressed');
  // A DIFFERENT service within the business is allowed to have its own notice.
  vm.runInContext("paaGlobalAnalysis.finished.set(43,{id:43,status:'AI_INTERRUPTED',title:'سرویس Y',teamId:5,businessId:7,selectedServiceKey:'GET /y',apiDocSourceId:10,swaggerVersionId:20})",scope);
  await vm.runInContext('paaGlobalAnalysisTick()',scope);
  assert.equal(vm.runInContext('paaGlobalAnalysis.finished.has(43)',scope),true,'distinct service must not be suppressed');
  console.log('PASS 7 notification recovery checks');
})().catch(e=>{console.error(e);process.exit(1)});
