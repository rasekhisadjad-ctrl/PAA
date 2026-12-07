/* Floating cross-page analysis monitor. It never starts/stops server analysis jobs.
   Automatic development is owned by the independent backend dsScan worker. */
const paaGlobalAnalysis={runs:new Map(),tracked:new Set(),finished:new Map(),dismissed:new Set(),drawerOpen:false,timer:null,busy:false};
try{for(const id of JSON.parse(sessionStorage.getItem('paa_dismissed_runs')||'[]')){if(Number(id))paaGlobalAnalysis.dismissed.add(Number(id))}}catch{}
function paaDismissPopup(id){id=Number(id);if(!id)return;paaGlobalAnalysis.dismissed.add(id);paaGlobalAnalysis.finished.delete(id);try{sessionStorage.setItem('paa_dismissed_runs',JSON.stringify([...paaGlobalAnalysis.dismissed]))}catch{};paaRefreshFloating()}
function paaRememberRun(id){id=Number(id);if(!id)return;
 // A recovered analysis must never retain its old failed notification.
 paaGlobalAnalysis.finished.delete(id);
 paaGlobalAnalysis.dismissed.delete(id);
 try{sessionStorage.setItem('paa_dismissed_runs',JSON.stringify([...paaGlobalAnalysis.dismissed]))}catch{}
 paaGlobalAnalysis.tracked.add(id);try{sessionStorage.setItem('paa_active_runs',JSON.stringify([...paaGlobalAnalysis.tracked]))}catch{}}
function paaForgetRun(id){paaGlobalAnalysis.tracked.delete(Number(id));try{sessionStorage.setItem('paa_active_runs',JSON.stringify([...paaGlobalAnalysis.tracked]))}catch{}}
// Only merge notices for the same persisted source, scope and business.
// Two different services in the same business must remain independently visible.
function paaSameAnalysisScope(a,b){
 if(!a||!b||!Number(a.businessId)||Number(a.businessId)!==Number(b.businessId))return false;
 if(String(a.selectedServiceKey||'')!==String(b.selectedServiceKey||''))return false;
 if(Number(a.teamId||0)!==Number(b.teamId||0))return false;
 if(a.apiDocSourceId&&b.apiDocSourceId&&Number(a.apiDocSourceId)!==Number(b.apiDocSourceId))return false;
 if(a.swaggerVersionId&&b.swaggerVersionId&&Number(a.swaggerVersionId)!==Number(b.swaggerVersionId))return false;
 return true;
}
function paaDiscardObsoleteFinished(active){
 const activeIds=new Set(active.map(r=>Number(r.id)));
 for(const [id,finished] of paaGlobalAnalysis.finished){
  if(activeIds.has(Number(id))||active.some(r=>paaSameAnalysisScope(r,finished))){paaGlobalAnalysis.finished.delete(id)}
 }
}
function paaUpdateVisibleRunRows(active){
 const records=new Map(active.map(r=>[Number(r.id),r]));
 document.querySelectorAll('[data-paa-live-run]').forEach(tr=>{
   const id=Number(tr.dataset.paaLiveRun),r=records.get(id);
   if(!r){if(location.pathname==='/runs'&&new URLSearchParams(location.search).get('filter')!=='review')tr.remove();return}
   const pct=Math.max(0,Math.min(100,Number(r.progress)||0));
   const percent=tr.querySelector('[data-paa-field="progress"]');if(percent){const fill=percent.querySelector('.progress i');const value=percent.querySelector('.progress-cell span');if(fill)fill.style.width=pct+'%';if(value)value.textContent=pct.toLocaleString(paaAppearance.english?'en-GB':'fa-IR')+paaT('٪');if(!fill&&!value)percent.textContent=pct.toLocaleString(paaAppearance.english?'en-GB':'fa-IR')+paaT('٪');}
   const stage=tr.querySelector('[data-paa-field="stage"]');if(stage)stage.textContent=stageEnglish(r.stage, r.status);
   const status=tr.querySelector('[data-paa-field="status"]');if(status){const current=status.querySelector('.status')?.classList.contains(r.status.toLowerCase());if(!current){status.innerHTML=`<span class="status ${esc(r.status.toLowerCase())}">${labelStatus(r.status)}</span>`;const op=tr.querySelector('.paa-run-actions');if(op && typeof paaRunControlButtons==='function') {const link=op.querySelector('a');op.innerHTML=(link?link.outerHTML:'')+paaRunControlButtons(r);}}}

 });
 document.querySelectorAll('[data-paa-history-run]').forEach(row=>{const r=records.get(Number(row.dataset.paaHistoryRun));if(!r)return;
 const pct=Math.max(0,Math.min(100,Number(r.progress)||0));
 const fill=row.querySelector('.progress i');if(fill)fill.style.width=pct+'%';
 const progress=row.querySelector('[data-paa-history-progress]');if(progress)progress.textContent=faDigits(pct+'%');
 const st=row.querySelector('[data-paa-history-stage]');if(st)st.textContent=stageFa(r.stage,r.status);
 const badge=row.querySelector('[data-paa-history-status]');if(badge){badge.className='status '+r.status.toLowerCase();badge.textContent=labelStatus(r.status)};
 });
 // The dashboard history uses a second layout: update it from the same snapshot.
 document.querySelectorAll('[data-paa-progress-id]').forEach(el=>{
   const r=records.get(Number(el.dataset.paaProgressId));if(!r)return;
   const pct=Math.max(0,Math.min(100,Number(r.progress)||0));
   el.textContent=pct.toLocaleString(paaAppearance.english?'en-GB':'fa-IR')+paaT('٪');
 });
}
// v1.7.7: a bounded neon hub replaces the unbounded notification stack.
// Exactly one shortcut represents each run, even when a recovered run has a stale notice.
function paaMiniActiveCard(r, compact=false){
 const pct=Math.max(0,Math.min(100,Number(r.progress)||0));
 const title=esc(r.title||r.documentTitle||paaT('بیزنس'));
 const stage=typeof stageFa==='function'?esc(stageFa(r.stage,r.status)):esc(r.stage||paaT('در حال پردازش'));
 return `<div class="paa-mini-active${compact?' paa-mini-entry':''}" data-paa-entry="${Number(r.id)}"><button type="button" class="paa-mini-main" onclick="go('/analysis/${Number(r.id)}')" title="${paaT("ورود به تحلیل در حال اجرا")}"><span class="paa-mini-orbit" style="--mini-percent:${pct}"><span class="paa-mini-number">${pct.toLocaleString(paaAppearance.english?'en-GB':'fa-IR')}${paaT("٪")}</span></span><span class="paa-mini-caption"><strong>${paaT("تحلیل در حال اجرا ·")} ${title}</strong><small>${stage}</small></span><span class="paa-mini-arrow" aria-hidden="true">↖</span></button><button type="button" class="paa-mini-dismiss" aria-label="${paaT("بستن میانبر تحلیل")}" title="${paaT("بستن میانبر")}" onclick="paaDismissPopup(${Number(r.id)})">×</button></div>`;
}
function paaMiniFinishedCard(r, compact=false){
 const label=r.status==='AI_INTERRUPTED'?'تحلیل AI ناتمام':r.status==='FAILED'?paaT('تحلیل ناموفق'):r.status==='CANCELLED'?paaT('تحلیل لغو شد'):paaT('تحلیل پایان یافت');
 const note=r.status==='AI_INTERRUPTED'?paaT('بخش‌های موفق حفظ شده‌اند؛ برای تلاش مجدد وارد تحلیل شوید.'):r.status==='NEEDS_REVIEW'?paaT('مغایرت‌های مستند را بازبینی کنید.'):paaT('برای مشاهده جزئیات وارد تحلیل شوید.');
 return `<div class="paa-mini-finished${compact?' paa-mini-entry':''}" data-paa-entry="${Number(r.id)}"><div class="paa-mini-caption"><strong>${label} · ${esc(r.title||paaT('بیزنس'))}</strong><small>${note}</small></div><div class="paa-mini-actions"><button type="button" onclick="paaReviewRun(${Number(r.id)})">${r.status==='AI_INTERRUPTED'?paaT('ادامه تحلیل'):r.status==='NEEDS_REVIEW'?'بازبینی مغایرت‌ها':paaT('مشاهده تحلیل')}</button>${['COMPLETED','NEEDS_REVIEW'].includes(r.status)?`<button type="button" onclick="paaProceedDevelopment(${Number(r.id)})">${paaT("مشاهده توسعه")}</button>`:''}<button type="button" class="paa-mini-dismiss" aria-label="${paaT("بستن اعلان")}" onclick="paaDismissPopup(${Number(r.id)})">×</button></div></div>`;
}
function paaToggleAnalysisHub(){paaGlobalAnalysis.drawerOpen=!paaGlobalAnalysis.drawerOpen;paaRefreshFloating();}
function paaFloatingMarkup(){
 // Analysis detail has its own progress/recovery view: avoid duplicate UI.
 if(/^\/analysis\/\d+/.test(location.pathname))return '';
 const all=[...paaGlobalAnalysis.runs.values()].filter(r=>['QUEUED','RUNNING'].includes(r.status)&&!paaGlobalAnalysis.dismissed.has(Number(r.id))).sort((a,b)=>Number(b.id)-Number(a.id));
 const terminal=[...paaGlobalAnalysis.finished.values()].filter(r=>!paaGlobalAnalysis.dismissed.has(Number(r.id))&&!all.some(x=>Number(x.id)===Number(r.id)||paaSameAnalysisScope(x,r))).sort((a,b)=>Number(b.id)-Number(a.id));
 const total=all.length+terminal.length;
 if(!total)return '';
 const grip=("<div class=\"paa-mini-drag-handle\" title=\"" + paaT("برای جابه‌جایی با موس بکشید") + "\" aria-label=\"" + paaT("گرفتن و کشیدن میانبرها") + "\">⠿</div>");
 const shelf=total>2;
 if(!shelf){
  return `<aside class="paa-mini-panel" role="region" aria-label="${paaT("میانبرهای تحلیل")}">${grip}${all.map(r=>paaMiniActiveCard(r)).join('')}${terminal.map(r=>paaMiniFinishedCard(r)).join('')}</aside>`;
 }
 const opened=paaGlobalAnalysis.drawerOpen;
 const attention=terminal.filter(r=>['FAILED','AI_INTERRUPTED','NEEDS_AI'].includes(r.status)).length;
 const current=all[0];
 const pct=Math.max(0,Math.min(100,Number(current?.progress)||0));
 const countLabel=total.toLocaleString(paaAppearance.english?'en-GB':'fa-IR')+' تحلیل';
 const statusLabel=all.length.toLocaleString(paaAppearance.english?'en-GB':'fa-IR')+' فعال'+(attention?' · '+attention.toLocaleString(paaAppearance.english?'en-GB':'fa-IR')+' نیازمند توجه':'');
 const rows=[...all.map(r=>paaMiniActiveCard(r,true)),...terminal.map(r=>paaMiniFinishedCard(r,true))];

 return `<aside class="paa-mini-panel paa-mini-hub${opened?' is-open':''}${attention?' has-attention':''}" role="region" aria-label="${paaT("مرکز تحلیل شناور")}"><div class="paa-mini-hub-head">${grip}<button type="button" class="paa-mini-toggle" aria-expanded="${opened}" aria-controls="paa-mini-hub-list" aria-label="${opened?'بستن':paaT('باز کردن')} ${paaT("فهرست")} ${countLabel}" onclick="paaToggleAnalysisHub()"><span class="paa-mini-hub-ring" style="--mini-percent:${pct}">${current?pct.toLocaleString(paaAppearance.english?'en-GB':'fa-IR')+paaT('٪'):'✦'}</span><span class="paa-mini-hub-text"><strong>${paaT("✦ مرکز تحلیل ·")} ${countLabel}</strong><small>${statusLabel}</small></span><span class="paa-mini-chevron" aria-hidden="true">⌄</span></button></div>${opened?`<div class="paa-mini-scroll" id="paa-mini-hub-list" role="list" aria-label="${paaT("فهرست تحلیل‌ها")}"><div data-paa-paginate data-paa-page-always>${rows.join('')}</div></div>`:'<div id="paa-mini-hub-list" hidden></div>'}</aside>`;
}
function paaRefreshFloating(){
 if(paaDragContext)return;
 let el=document.getElementById('paa-floating-analysis');
 if(!el){el=document.createElement('div');el.id='paa-floating-analysis';document.body.appendChild(el)}
 const scroll=el.querySelector('.paa-mini-scroll');const scrollTop=scroll?scroll.scrollTop:0;
 const oldRecords=scroll?.querySelector('[data-paa-paginate]');
 const page=oldRecords?paaListPagers.get(oldRecords)?.page||0:0;
 const focusedToggle=document.activeElement?.classList?.contains('paa-mini-toggle');
 const next=token()?paaFloatingMarkup():'';
 if(el.paaFloatingMarkup!==next){
  el.innerHTML=next;
  el.paaFloatingMarkup=next;
  const records=el.querySelector('[data-paa-paginate]');
  if(records)paaMountRecordList(records,page);
 }
 const nextScroll=el.querySelector('.paa-mini-scroll');if(nextScroll)nextScroll.scrollTop=scrollTop;
 if(focusedToggle){const toggle=el.querySelector('.paa-mini-toggle');if(toggle)toggle.focus({preventScroll:true})}
 if(typeof applyPersianNumerals==='function')applyPersianNumerals(el);
 paaApplyShortcutPosition(el);
}
function paaDismissFinished(id){paaGlobalAnalysis.finished.delete(Number(id));paaForgetRun(id);paaRefreshFloating()}
function paaReviewRun(id){const r=paaGlobalAnalysis.finished.get(Number(id));paaDismissFinished(id);window._analysisTab=r?.status==='NEEDS_REVIEW'?'review':'overview';go('/analysis/'+Number(id)+(r?.status==='NEEDS_REVIEW'?'?tab=review':''))}
async function paaProceedDevelopment(id){
 try{let d=obj(await get('/studio/v2'));let j=arr(d.jobs).find(j=>Number(j.analysisId)===Number(id));
   if(!j){toast(paaT("درخواست توسعه هنوز آماده نیست؛ از استودیو وضعیت آن را بررسی کنید."),'error');go('/studio?analysis='+Number(id));return}
   if(j.status==='WAITING_REVIEW'){await post('/studio/v2/jobs/'+j.id+'/proceed',{});toast(paaT("توسعه با انتخاب شما شروع شد"))}
   paaDismissFinished(id);go('/studio/job/'+j.id);
 }catch(e){toast('انتقال به توسعه: '+e.message,'error')}
}
async function paaGlobalAnalysisTick(){
 if(!token()){paaGlobalAnalysis.runs.clear();paaRefreshFloating();return}
 if(paaGlobalAnalysis.busy)return;paaGlobalAnalysis.busy=true;
 try{
  const listing=obj(await get('/dashboard/runs?filter=active',{background:true}));
  const active=arr(listing.runs);const activeIds=new Set(active.map(r=>Number(r.id)));
  const prior=new Set(paaGlobalAnalysis.tracked);
  paaGlobalAnalysis.runs.clear();
  for(const r of active){const id=Number(r.id);if(id) paaGlobalAnalysis.runs.set(id,r)}
  paaDiscardObsoleteFinished(active);
  for(const id of prior){if(activeIds.has(id)||paaGlobalAnalysis.finished.has(id))continue;
   try{const run=obj(await get('/analysis/'+id+'?view=progress',{background:true}));if(['QUEUED','RUNNING','PAUSED'].includes(run.status)){paaGlobalAnalysis.runs.set(id,run);continue}
    if(['COMPLETED','NEEDS_REVIEW','FAILED','NEEDS_AI','AI_INTERRUPTED','CANCELLED'].includes(run.status)&&!paaGlobalAnalysis.dismissed.has(id)){
       paaGlobalAnalysis.finished.set(id,{id,status:run.status,progress:run.progress,title:run.documentTitle,
        teamId:run.teamId,businessId:run.businessId,selectedServiceKey:run.selectedServiceKey,
        apiDocSourceId:run.apiDocSourceId,swaggerVersionId:run.swaggerVersionId});paaForgetRun(id);
    }
   }catch(error){if(error.status===404||error.status===403)paaForgetRun(id)}
  }
  paaUpdateVisibleRunRows(active);
  paaRefreshFloating();
 }catch{/* transient API failure does not stop a running analysis */}
 finally{paaGlobalAnalysis.busy=false}
}
function paaInitAnalysisMonitor(){try{for(const id of JSON.parse(sessionStorage.getItem('paa_active_runs')||'[]'))if(Number(id))paaGlobalAnalysis.tracked.add(Number(id))}catch{}
 const tick=async()=>{try{if(token()&&!document.hidden)await paaGlobalAnalysisTick()}finally{
   const active=paaGlobalAnalysis.runs.size>0||paaGlobalAnalysis.tracked.size>0;
   paaGlobalAnalysis.timer=setTimeout(tick,document.hidden?30000:active?3500:9000);
  }};
  paaGlobalAnalysis.timer=setTimeout(tick,600);
  document.addEventListener('visibilitychange',()=>{if(!document.hidden&&token())paaGlobalAnalysisTick()});
}
paaInitAnalysisMonitor();

// Pointer-based drag: no clicking a shortcut can accidentally start dragging.
let paaDragContext=null;
function paaShortcutStorageKey(){return 'paa_floating_position_'+String(user()?.id||'anonymous')}
function paaApplyShortcutPosition(wrapper){const panel=wrapper.querySelector('.paa-mini-panel');if(!panel)return;
 try{const raw=JSON.parse(localStorage.getItem(paaShortcutStorageKey())||'null');if(raw&&Number.isFinite(raw.left)&&Number.isFinite(raw.top)){
 const left=Math.max(0,Math.min(raw.left,innerWidth-panel.offsetWidth));const top=Math.max(0,Math.min(raw.top,innerHeight-panel.offsetHeight));
 panel.style.left=left+'px';panel.style.top=top+'px';panel.style.bottom='auto';
 }}catch(_){}
}
document.addEventListener('pointerdown',e=>{
 const handle=e.target.closest('.paa-mini-drag-handle');if(!handle)return;
 const panel=handle.closest('.paa-mini-panel');if(!panel)return;
 const rect=panel.getBoundingClientRect();paaDragContext={pointerId:e.pointerId,panel,handle,offsetX:e.clientX-rect.left,offsetY:e.clientY-rect.top};
 handle.setPointerCapture(e.pointerId);e.preventDefault();
});
document.addEventListener('pointermove',e=>{
 const d=paaDragContext;if(!d||d.pointerId!==e.pointerId||!d.panel.isConnected)return;
 const left=Math.max(0,Math.min(e.clientX-d.offsetX,innerWidth-d.panel.offsetWidth));
 const top=Math.max(0,Math.min(e.clientY-d.offsetY,innerHeight-d.panel.offsetHeight));
 d.panel.style.left=left+'px';d.panel.style.top=top+'px';d.panel.style.bottom='auto';
});
function paaFinishShortcutDrag(e){const d=paaDragContext;if(!d||d.pointerId!==e.pointerId)return;
 if(d.panel.isConnected){const rect=d.panel.getBoundingClientRect();localStorage.setItem(paaShortcutStorageKey(),JSON.stringify({left:rect.left,top:rect.top}));}
 paaDragContext=null;paaRefreshFloating();
}
document.addEventListener('pointerup',paaFinishShortcutDrag);document.addEventListener('pointercancel',paaFinishShortcutDrag);
