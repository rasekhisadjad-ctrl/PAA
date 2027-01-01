const paaVerificationTypes = {
 plan: ['تست‌پلن','Test plan','دامنه، رویکرد، محیط و داده، مسئولیت‌ها و معیار شروع و پایان آزمون را مرور کنید.','Review scope, approach, environment, test data, responsibilities, and entry and exit criteria.'],
 scenarios: ['سناریوهای تست','Test scenarios','پیش‌شرط‌ها، مراحل اجرا و نتیجهٔ مورد انتظار را برای هر آزمون ببینید.','See each test’s preconditions, execution steps, expected result and evidence.'],
 acceptance: ['معیارهای پذیرش','Acceptance criteria','شرط‌های قابل بررسی برای پذیرش نیازمندی‌ها و شاهد لازم برای هر شرط را ببینید.','See verifiable conditions for acceptance and the evidence required for each condition.'],
 rtm: ['ماتریس ردیابی نیازمندی‌ها (RTM)','Requirements Traceability Matrix (RTM)','نیازمندی، منبع، سرویس، معیار و سناریو را بین خانه‌های ماتریس و جزئیات دنبال کنید و شکاف‌های پوشش را پیدا کنید.','Follow requirements, evidence, services, criteria and scenarios in both directions. Filter the matrix to see coverage gaps.'],
 impact: ['ارزیابی اثر تغییرات','Change impact assessment','مغایرت‌های ذخیره‌شده و تغییرات Swagger مرتبط با سرویس‌های تحلیل را برای بازبینی بررسی کنید.','Review saved discrepancies and Swagger changes linked to the analysis services.'],
 decision: ['جدول تصمیم قواعد کسب‌وکار','Business rule decision table','شرط‌ها، اقدامات و نتایج ثبت‌شدهٔ قواعد کسب‌وکار و ترکیب‌های نیازمند تکمیل را ببینید.','Inspect recorded conditions, actions, outcomes and unresolved rule combinations.'],
};
const paaVerificationState = new Map();

function paaVerificationHTML(run) {
 const t=paaLocalized;
 const services=arr(run.analysis?.services);
 if (!services.length) return `<section class="panel paa-verification"><p>${t('برای این تحلیل هنوز سرویسی ثبت نشده است.','This analysis has no saved services yet.')}</p></section>`;
 const state=paaVerificationState.get(run.id)||{kind:'plan',service:'all',gap:'',format:'html'};
 const options=services.map((service,i)=>{
  const fallback=t('سرویس','Service')+' '+(i+1);
  const title=service.businessName||service.technicalName||service.effectiveContract?.endpoint||fallback;
  return `<option value="${i+1}"${state.service===String(i+1)?' selected':''}>${esc(title)}</option>`;
 }).join('');
 const tabs=Object.entries(paaVerificationTypes).map(([key,copy])=>`<button type="button" class="btn small" role="tab" id="paa-verify-tab-${key}" aria-controls="paa-verify-body" aria-selected="${key===state.kind}" tabindex="${key===state.kind?0:-1}" data-kind="${key}">${esc(t(copy[0],copy[1]))}</button>`).join('');
 return `<section class="panel paa-verification" data-run="${Number(run.id)}">
  <div class="paa-verify-tabs" role="tablist" aria-label="${t('آزمون و ردیابی','Test and traceability')}">${tabs}</div>
  <div id="paa-verify-body" role="tabpanel" aria-labelledby="paa-verify-tab-${state.kind}">
   <div class="paa-verify-heading"><h2></h2><span class="paa-verify-help"></span></div>
   <p class="paa-verify-description"></p>
   <form class="paa-verify-controls">
    <label>${t('دامنهٔ سرویس','Service scope')}<select name="service"><option value="all">${t('همهٔ سرویس‌ها','All services')}</option>${options}</select></label>
    <label class="paa-verify-gap" hidden>${t('شکاف پوشش','Coverage gap')}<select name="gap">
     <option value="">${t('همهٔ ردیف‌ها','All rows')}</option>
     <option value="uncovered">${t('همهٔ شکاف‌های پوشش','All coverage gaps')}</option>
     <option value="missing-criterion">${t('نیازمندی بدون معیار پذیرش','Requirement without an acceptance criterion')}</option>
     <option value="missing-test">${t('معیار بدون سناریو','Criterion without a scenario')}</option>
     <option value="unlinked">${t('سناریو یا آزمون بدون نیازمندی','Scenario or test without a requirement')}</option>
    </select></label>
    <label>${t('فرمت فایل','File format')}<select name="format"><option value="docx">Word</option><option value="html">HTML</option><option value="pdf">PDF</option><option value="md">Markdown</option></select></label>
    <button class="btn primary" type="submit">${t('دانلود','Download')}</button>
    <button class="btn secondary paa-verify-matrix" type="button">${t('مشاهدهٔ RTM','Open RTM')}</button>
   </form>
   <p class="paa-verify-status" role="status" aria-live="polite"></p>
   <iframe class="paa-verify-preview" sandbox="allow-same-origin" hidden></iframe>
  </div>
 </section>`;
}

function paaMountVerification() {
 const panel=document.querySelector('.paa-verification[data-run]');
 if (!panel||panel.dataset.bound) return;
 panel.dataset.bound='true';
 const id=Number(panel.dataset.run);
 const t=paaLocalized;
 const state=paaVerificationState.get(id)||{kind:'plan',service:'all',gap:'',format:'html'};
 paaVerificationState.set(id,state);
 const tablist=panel.querySelector('[role=tablist]');
 const tabs=[...tablist.querySelectorAll('[role=tab]')];
 const body=panel.querySelector('[role=tabpanel]');
 const form=panel.querySelector('form');
 const frame=panel.querySelector('iframe');
 frame.addEventListener('load',()=>{
  const doc=frame.contentDocument;
  if(!doc||!doc.body)return;
  doc.addEventListener('click',event=>{
   const link=event.target.closest('a[href^="#"]');
   if(!link)return;
   const target=doc.getElementById(link.getAttribute('href').slice(1));
   if(!target)return;
   event.preventDefault();
   doc.querySelector('[data-trace-target]')?.removeAttribute('data-trace-target');
   target.setAttribute('data-trace-target','');
   target.tabIndex=-1;
   target.focus({preventScroll:true});
   target.scrollIntoView({block:'start',inline:'nearest'});
  });
 });
 const status=panel.querySelector('[role=status]');
 const button=form.querySelector('button[type=submit]');
 const matrix=form.querySelector('.paa-verify-matrix');
 const service=form.elements.service, gap=form.elements.gap, format=form.elements.format;
 const endpoint='/api/analysis/'+id+'/test-documents';
 let controller, url;
 let detached=false;
 // The preview uses a sandbox and local document anchors, including return-to-row links.
 const cleanup=new MutationObserver(()=>{
  if(panel.isConnected) return;
  detached=true;
  controller?.abort();
  if (url) URL.revokeObjectURL(url);
  cleanup.disconnect();
 });
 cleanup.observe(document.querySelector('#app'),{childList:true,subtree:true});

 const parameters=(type,preview=false)=>new URLSearchParams({
  layout:'structured',kind:state.kind,service:state.service,format:type,lang:t('fa','en'),
  exportStyle:paaExportStyle(),gap:state.kind==='rtm'?state.gap:'',
  ...(preview?{preview:'1'}:{}),
 });
 async function load() {
  controller?.abort();
  const request=new AbortController();
  controller=request;
  frame.hidden=true;
  status.textContent=t('در حال آماده‌سازی پیش‌نمایش…','Preparing preview…');
  try {
   const r=await (typeof paaTransfers==='undefined'?fetch:paaTransfers.transfer)(endpoint+'?'+parameters('html',true),{headers:{Authorization:'Bearer '+token()},signal:request.signal,cache:'no-store'});
   if (!r.ok) throw new Error(paaResponseMessage(await r.json().catch(()=>null),'پیش‌نمایش آماده نشد.',r.status));
   const blob=await r.blob();
   if(request.signal.aborted||detached)return;
   if(url)URL.revokeObjectURL(url);
   url=URL.createObjectURL(blob);
   frame.src=url;
   frame.hidden=false;
   status.textContent='';
  } catch(e) {
   if(!request.signal.aborted&&!detached)status.textContent=e.message;
  }
 }
 function select(kind,focus) {
  state.kind=kind;
  const copy=paaVerificationTypes[kind];
  const isMatrix=kind==='rtm';
  const imageOption=format.querySelector('[value=png]');
  if(isMatrix&&!imageOption)format.add(new Option(t('تصویر PNG (چند صفحه در ZIP)','PNG image (ZIP for multiple pages)'),'png'));
  if(!isMatrix&&imageOption)imageOption.remove();
  format.value=!isMatrix&&state.format==='png'?'html':state.format;
  service.value=state.service;
  if(!service.value)state.service=service.value='all';
  gap.value=state.gap;
  gap.closest('label').hidden=!isMatrix;
  matrix.hidden=isMatrix;
  body.setAttribute('aria-labelledby','paa-verify-tab-'+kind);
  body.querySelector('h2').textContent=t(copy[0],copy[1]);
  body.querySelector('.paa-verify-help').innerHTML=paaInlineHelp(t(copy[2],copy[3]));
  body.querySelector('.paa-verify-description').textContent=t(copy[2],copy[3]);
  frame.title=t(copy[0],copy[1]);
  for(const tab of tabs) {
   const active=tab.dataset.kind===kind;
   tab.setAttribute('aria-selected',active);
   tab.tabIndex=active?0:-1;
   if(active&&focus)tab.focus();
  }
  load();
 }
 tablist.addEventListener('click',event=>{
  const tab=event.target.closest('[data-kind]');
  if(tab)select(tab.dataset.kind,false);
 });
 tablist.addEventListener('keydown',event=>{
  const i=tabs.indexOf(event.target);
  if(i<0)return;
  const rtl=document.documentElement.dir==='rtl'?-1:1;
  const step={ArrowLeft:-rtl,ArrowRight:rtl}[event.key];
  const next=event.key==='Home'?0:event.key==='End'?tabs.length-1:step!==undefined?(i+step+tabs.length)%tabs.length:-1;
  if(next<0)return;
  event.preventDefault();
  select(tabs[next].dataset.kind,true);
 });
 service.addEventListener('change',()=>{state.service=service.value;load()});
 gap.addEventListener('change',()=>{state.gap=gap.value;load()});
 format.addEventListener('change',()=>{state.format=format.value});
 matrix.addEventListener('click',()=>select('rtm',true));
 form.addEventListener('submit',async event=>{
  event.preventDefault();
  button.disabled=true;
  try {await paaFileDownload(endpoint+'?'+parameters(format.value))}
  finally {button.disabled=false}
 });
 select(state.kind,false);
}
