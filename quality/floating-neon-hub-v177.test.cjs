'use strict';
const fs=require('node:fs'),vm=require('node:vm'),assert=require('node:assert/strict');
const js=fs.readFileSync(__dirname+'/../source/web/analysis_floating.js','utf8');
const css=fs.readFileSync(__dirname+'/../source/web/styles.css','utf8');
let active=[];const session=new Map(),storage=new Map();
const floating={innerHTML:'',querySelector:(s)=>null};
const doc={activeElement:null,addEventListener:()=>{},body:{appendChild:()=>{}},getElementById:()=>floating,
 querySelectorAll:()=>[],createElement:()=>floating};
const scope={document:doc,window:{},sessionStorage:{getItem:k=>session.get(k)||null,setItem:(k,v)=>session.set(k,v)},
 localStorage:{getItem:k=>storage.get(k)||null,setItem:(k,v)=>storage.set(k,v)},
 location:{pathname:'/runs',search:''},innerWidth:1440,innerHeight:900,
 setInterval:()=>1,setTimeout:()=>1,token:()=> 'fake',user:()=>({id:2}),applyPersianNumerals:()=>{},
 get:async path=>path.includes('dashboard/runs')?{runs:active}:{},
 arr:x=>Array.isArray(x)?x:[],obj:x=>x||{},esc:s=>String(s??''),stageFa:s=>String(s||''),labelStatus:s=>s,console};
scope.paaAppearance={english:false};
vm.createContext(scope);
vm.runInContext(fs.readFileSync(__dirname+'/../source/web/messages.js','utf8'),scope);
vm.runInContext(js,scope);
const run=(id,progress=40)=>({id,status:'RUNNING',progress,title:'سرویس '+id,stage:'استخراج',businessId:id,teamId:1,selectedServiceKey:'GET/'+id});
const view=()=>vm.runInContext('paaFloatingMarkup()',scope);
(async()=>{
 assert.equal(view(),'','zero entries renders nothing');
 active=[run(1,33)];await vm.runInContext('paaGlobalAnalysisTick()',scope);
 assert.equal((view().match(/paa-mini-active/g)||[]).length,1,'one run => one expanded card');
 assert.doesNotMatch(view(),/paa-mini-hub-head/);
 active=[run(1),run(2)];await vm.runInContext('paaGlobalAnalysisTick()',scope);
 assert.equal((view().match(/class="paa-mini-active/g)||[]).length,2,'two runs => two cards');
 assert.doesNotMatch(view(),/paa-mini-hub-head/);
 active=[run(1),run(2),run(3,73)];await vm.runInContext('paaGlobalAnalysisTick()',scope);
 assert.match(view(),/paa-mini-hub-head/,'three run => drawer');
 assert.match(view(),/aria-expanded="false"/,'initially collapsed');
 assert.doesNotMatch(view(),/class="paa-mini-active/,'collapsed drawer renders no full cards');
 assert.match(view(),/۳ تحلیل/,'counter localized');
 assert.match(view(),/paa-mini-drag-handle/,'drag grip available');
 vm.runInContext('paaToggleAnalysisHub()',scope);
 assert.match(view(),/aria-expanded="true"/,'toggle opens');
 assert.equal((view().match(/class="paa-mini-active/g)||[]).length,3,'all items visible after open');
 assert.match(view(),/paa-mini-scroll/,'scroll list exists');
 active=[run(1),run(2),run(3,80)];await vm.runInContext('paaGlobalAnalysisTick()',scope);
 assert.match(view(),/۸۰٪/,'latest progress updates without collapsing');
 assert.match(view(),/aria-expanded="true"/,'drawer remains expanded after polling');
 vm.runInContext('paaToggleAnalysisHub()',scope);
 assert.match(view(),/aria-expanded="false"/,'toggle closes');
 active=Array.from({length:55},(_,i)=>run(i+1,60));await vm.runInContext('paaGlobalAnalysisTick()',scope);
 assert.match(view(),/۵۵ تحلیل/,'50+ active included in count');
 vm.runInContext('paaToggleAnalysisHub()',scope);
 assert.equal((view().match(/class="paa-mini-active/g)||[]).length,55,'all records supplied to the shared paginator');
 assert.match(view(),/data-paa-paginate data-paa-page-always/,'shared pagination keeps every record reachable (feature 041)');
 vm.runInContext('paaToggleAnalysisHub()',scope);
 active=[run(1)];await vm.runInContext('paaGlobalAnalysisTick()',scope);
 assert.doesNotMatch(view(),/paa-mini-hub-head/,'shrink reverts to direct cards');
 scope.location.pathname='/analysis/1';assert.equal(view(),'','hidden in detail');
 assert.match(css,/max-height:min\(53vh,460px\)/,'bounded scroll height');
 assert.match(css,/prefers-reduced-motion:reduce/,'reduced motion supported');
 console.log('PASS: 16 floating neon hub checks');
})().catch(e=>{console.error(e);process.exitCode=1});
