const swaggerCompareText = (fa,en) => paaAppearance.english ? en : fa;

async function paaSwaggerComparePage() {
 const t=swaggerCompareText;
 const teams=arr(await get('/teams'));
 const options=teams.map(team=>`<option value="${Number(team.id)}">${esc(paaTeamLabel(team))}</option>`).join('');
 const card=(side,title)=>`<fieldset class="swagger-compare-card panel" data-side="${side}">
  <legend>${title}</legend>
  <div class="swagger-compare-modes">
   <label><input type="radio" name="${side}-mode" value="version" checked><span>${t('نسخهٔ سامانه','Saved version')}</span></label>
   <label><input type="radio" name="${side}-mode" value="file"><span>${t('فایل ورودی','Upload file')}</span></label>
  </div>
  <div data-versions>
   <label>${t('تیم','Team')}<select data-team><option value="">${t('انتخاب تیم','Select team')}</option>${options}</select></label>
   <label>${t('نسخه','Version')}<select data-version disabled><option value="">${t('ابتدا تیم را انتخاب کنید','Select a team first')}</option></select></label>
  </div>
  <div data-upload hidden>
   <input data-file type="file" accept=".json,application/json" hidden>
   <button class="swagger-dropzone" type="button" data-pick><span aria-hidden="true">↑</span><strong>${t('انتخاب فایل JSON','Choose JSON file')}</strong><small>${t('یا فایل را اینجا رها کنید','or drop it here')}</small></button>
   <div data-selected class="swagger-file-chip" hidden>
    <div><bdi data-filename></bdi><small data-metadata></small></div>
    <button class="btn ghost small" data-remove type="button" title="${t('حذف فایل','Remove file')}" aria-label="${t('حذف فایل','Remove file')}">×</button>
   </div>
  </div>
  <output data-source-status aria-live="polite"></output>
 </fieldset>`;
 const swap=t('جابه‌جایی منابع','Swap sources');
 return shell(pageHead('Swagger',t('مقایسه Swagger','Compare Swagger'),'')+`
  <section id="swagger-compare" class="swagger-compare">
   <form>
    <div class="swagger-compare-grid">${card('base',t('نسخهٔ مبنا','Baseline'))}
     <button class="swagger-compare-swap" type="button" data-swap hidden title="${swap}"><span aria-hidden="true">⇄</span><small>${swap}</small></button>
     ${card('next',t('نسخهٔ مقایسه','Comparison version'))}
    </div>
    <div class="toolbar swagger-compare-actions">
     <button class="btn primary" type="submit" disabled>${t('تحلیل تغییرات','Compare changes')}</button>
     <button class="btn ghost" type="button" data-stop hidden>${t('توقف','Stop')}</button>
     <span data-form-status role="status"></span>
    </div>
   </form>
   <section data-live hidden class="panel swagger-compare-live" aria-label="${t('پیشرفت مقایسه','Comparison progress')}">
    <div class="swagger-compare-paths"><bdi data-live-base>—</bdi><bdi data-live-next>—</bdi></div>
    <progress max="100" aria-label="${t('پیشرفت مقایسه','Comparison progress')}"></progress><p data-live-status aria-live="polite"></p>
   </section>
   <section data-result hidden class="panel swagger-compare-result" aria-label="${t('دانلود گزارش','Download report')}">
    <div class="swagger-compare-ready" role="status"><span aria-hidden="true">✓</span> ${t('گزارش آماده است','Report ready')}</div>
    <div class="toolbar">
     <select data-format aria-label="${t('فرمت گزارش','Report format')}"><option>HTML</option><option>CSV</option><option>JSON</option><option value="MD">Markdown</option></select>
     <button class="btn primary" data-download type="button">${t('دانلود گزارش','Download report')}</button>
    </div>
   </section>
  </section>`);
}

function paaBindSwaggerCompare() {
 const page=document.querySelector('#swagger-compare');
 if(!page) return;
 const t=swaggerCompareText;
 const find=(selector,root=page)=>root.querySelector(selector);
 const form=find('form'), result=find('[data-result]'), live=find('[data-live]');
 const message=find('[data-form-status]'), start=find('[type=submit]'), stop=find('[data-stop]'), swap=find('[data-swap]');
 const duplicateMessage=t('دو نسخهٔ متفاوت انتخاب کنید.','Select two different versions.');
 const number=new Intl.NumberFormat(paaAppearance.english?'en':'fa-IR');
 const sides=['base','next'].map(key=>{
  const node=find(`[data-side=${key}]`);
  return {key,node,team:find('[data-team]',node),version:find('[data-version]',node),file:find('[data-file]',node),versions:[],selectedFile:null,summary:null,upload:null,versionRequest:0};
 });
 const teamRequests=new Map();
 let running=null, compared=null;
 const mode=side=>find('input:checked',side.node).value;
 const ready=side=>mode(side)==='file'?!!side.summary:!!side.version.value&&!side.version.disabled;
 function updateReady(){
  const both=sides.every(ready);
  const duplicate=both&&sides.every(side=>mode(side)==='version')&&sides[0].version.value===sides[1].version.value;
  swap.hidden=!both;
  swap.disabled=!!running;
  start.disabled=!!running||!both||duplicate;
  if(duplicate) message.textContent=duplicateMessage;
  else if(message.textContent===duplicateMessage) message.textContent='';
 }
 function invalidate(){
  compared=null;
  result.hidden=true;
  message.textContent='';
  updateReady();
 }
 function setMode(side){
  const isFile=mode(side)==='file';
  find('[data-versions]',side.node).hidden=isFile;
  find('[data-upload]',side.node).hidden=!isFile;
  setStatus(side,'');
  updateReady();
 }
 function setStatus(side,text,error=false){
  const status=find('[data-source-status]',side.node);
  status.textContent=text;
  status.classList.toggle('swagger-compare-error',error);
 }
 function showFile(side){
  find('[data-pick]',side.node).hidden=!!side.selectedFile;
  find('[data-selected]',side.node).hidden=!side.selectedFile;
  find('[data-filename]',side.node).textContent=side.selectedFile?.name||'';
  find('[data-metadata]',side.node).textContent=side.summary?
   [side.summary.title, side.summary.standard, `${number.format(side.summary.count)} ${t('عملیات','operations')}`].filter(Boolean).join(' · '):
   side.selectedFile?t('در حال بررسی فایل…','Validating file…'):'';
 }
 function renderVersions(side,selected){
  const prompt=side.team.value?t('انتخاب نسخه','Select version'):t('ابتدا تیم را انتخاب کنید','Select a team first');
  side.version.replaceChildren(new Option(prompt,''));
  const fragment=document.createDocumentFragment();
  for(const version of side.versions){
   const date=new Date(version.createdAt);
   const time=Number.isNaN(date.valueOf())?'—':date.toLocaleString(paaAppearance.english?'en':'fa-IR',{dateStyle:'short',timeStyle:'short'});
   fragment.append(new Option(`v${number.format(version.versionNo)} · ${time} · ${version.filename || '—'}${version.isCurrent?' · '+t('فعال','Active'):''}`,String(version.id)));
  }
  side.version.append(fragment);
  side.version.value=selected||'';
  side.version.disabled=!side.versions.length;
 }
 async function loadVersions(side,selected){
  const current=++side.versionRequest, team=Number(side.team.value);
  side.versions=[];
  renderVersions(side,'');
  updateReady();
  if(!team) return;
  setStatus(side,t('در حال دریافت نسخه‌ها…','Loading versions…'));
  try{
   if(!teamRequests.has(team)) teamRequests.set(team,get(`/teams/${team}`,{background:true}).catch(error=>{teamRequests.delete(team);throw error}));
   const data=await teamRequests.get(team);
   if(current!==side.versionRequest) return;
   side.versions=arr(data.swaggerVersions);
   const preferred=side.key==='base'?(side.versions.find(version=>!version.isCurrent)||side.versions[0]):side.versions[0];
   renderVersions(side,selected||(preferred?String(preferred.id):''));
   if(!side.version.value&&preferred) side.version.value=String(preferred.id);
   if(mode(side)==='version') setStatus(side,side.versions.length?'':t('برای این تیم نسخه‌ای ثبت نشده است.','This team has no saved versions.'));
  }catch{
   if(current===side.versionRequest&&mode(side)==='version') setStatus(side,t('دریافت نسخه‌ها ممکن نشد.','Could not load versions.'),true);
  }
  updateReady();
 }
 function payload(inputs){
  const data=new FormData();
  for(const [i,key] of ['base','next'].entries()){
   const value=inputs[i];
   data.append(key+(value instanceof File?'File':'Version'),value);
  }
  return data;
 }
 async function request(query,data,signal){
  const response=await (query&&typeof paaTransfers!=='undefined'?paaTransfers.transfer:fetch)('/api/swagger-compare'+query,{method:'POST',headers:{Authorization:`Bearer ${token()}`},body:data,signal});
  if(!response.ok){
   const error=await response.json().catch(()=>null);
   const detail=paaResponseMessage(error,'مقایسه Swagger انجام نشد.',response.status);
   if(!paaAppearance.english) throw new Error(detail);
   const serverText=error?.detail||error?.error||error?.message||detail;
   const english=[
    [/پسوند/,'Choose a .json file.'],[/اندازه|مگابایت/,'The file exceeds the 20 MB limit.'],
    [/قابل خواندن/,'The JSON file could not be read.'],[/paths/,'The Swagger document needs a valid paths object.'],
    [/پاسخ‌های عملیات|مسیرهای Swagger/,'An operation or path is invalid.'],
    [/OpenAPI 3/,'Choose Swagger 2.0 or OpenAPI 3.x JSON.'],
    [/تیم مجاز|در دسترس نیست/,'The selected version is unavailable.'],
   ].find(([pattern])=>pattern.test(serverText));
   throw new Error(english?.[1]||'Swagger comparison could not be completed.');
  }
  return response;
 }
 async function chooseFile(side,file){
  side.upload?.abort();
  side.upload=null;
  side.file.value='';
  side.selectedFile=file||null;
  side.summary=null;
  invalidate();
  setStatus(side,'');
  showFile(side);
  if(!file) return;
  const controller=new AbortController();
  side.upload=controller;
  try{
   if(!/\.json$/i.test(file.name)) throw new Error(t('فایل با پسوند JSON انتخاب کنید.','Choose a .json file.'));
   if(file.size>20*1024*1024) throw new Error(t('حداکثر اندازهٔ فایل ۲۰ مگابایت است.','The file exceeds the 20 MB limit.'));
   const data=new FormData();
   data.append('baseFile',file);
   const summary=await (await request('?validate=1',data,controller.signal)).json();
   if(side.upload!==controller) return;
   side.summary=summary;
  }catch(error){
   if(side.upload!==controller) return;
   side.selectedFile=null;
   setStatus(side,error.message,true);
  }finally{
   if(side.upload===controller){side.upload=null;showFile(side);updateReady();}
  }
 }
 for(const side of sides){
  side.node.querySelectorAll('input[type=radio]').forEach(input=>input.onchange=()=>{invalidate();setMode(side)});
  side.version.onchange=invalidate;
  side.team.onchange=()=>{
   invalidate();
   loadVersions(side);
   const other=sides.find(candidate=>candidate!==side);
   if(!other.team.value&&side.team.value&&mode(other)==='version'){
    other.team.value=side.team.value;
    loadVersions(other);
   }
  };
  const pick=find('[data-pick]',side.node);
  pick.onclick=()=>side.file.click();
  side.file.onchange=()=>chooseFile(side,side.file.files[0]);
  find('[data-remove]',side.node).onclick=()=>{chooseFile(side,null);pick.focus()};
  pick.ondragover=event=>{event.preventDefault();pick.classList.add('is-dragging')};
  pick.ondragleave=()=>pick.classList.remove('is-dragging');
  pick.ondrop=event=>{
   event.preventDefault();
   pick.classList.remove('is-dragging');
   if(event.dataTransfer.files.length!==1){
    setStatus(side,t('هر بار یک فایل انتخاب کنید.','Choose one file at a time.'),true);
    return;
   }
   chooseFile(side,event.dataTransfer.files[0]);
  };
 }
 swap.onclick=()=>{
  const values=sides.map(side=>({mode:mode(side),team:side.team.value,version:side.version.value,versions:side.versions,file:side.selectedFile,summary:side.summary}));
  for(const [i,side] of sides.entries()){
   const value=values[1-i];
   side.upload?.abort();
   side.upload=null;
   side.versionRequest++;
   find(`input[value=${value.mode}]`,side.node).checked=true;
   side.team.value=value.team;
   side.versions=value.versions;
   side.selectedFile=value.file;
   side.summary=value.summary;
   renderVersions(side,value.version);
   showFile(side);
   setMode(side);
  }
  invalidate();
 };
 const query=new URLSearchParams(location.search);
 if(query.get('team')) for(const side of sides){
  side.team.value=query.get('team');
  if(side.team.value) loadVersions(side,side.key==='next'?query.get('version'):'');
 }
 stop.onclick=()=>running?.abort();
 form.onsubmit=async event=>{
  event.preventDefault();
  if(start.disabled) return;
  const inputs=sides.map(side=>mode(side)==='file'?side.selectedFile:side.version.value);
  invalidate();
  const controller=new AbortController();
  running=controller;
  const progress=find('progress',live), status=find('[data-live-status]',live);
  live.hidden=false;
  stop.hidden=false;
  sides.forEach(side=>side.node.disabled=true);
  progress.removeAttribute('value');
  status.textContent=t('در حال آماده‌سازی سوئگرها…','Preparing specifications…');
  for(const key of ['base','next']) find(`[data-live-${key}]`,live).textContent='—';
  updateReady();
  let final=false;
  try{
   const response=await request('',payload(inputs),controller.signal);
   const reader=response.body.getReader(), decoder=new TextDecoder();
   let remainder='';
   for(;;){
    const chunk=await reader.read();
    const lines=(remainder+decoder.decode(chunk.value,{stream:!chunk.done})).split('\n');
    remainder=lines.pop();
    for(const line of lines){
     if(!line) continue;
     const update=JSON.parse(line);
     if(update.type==='result'){final=true;continue;}
     if(update.type!=='progress') continue;
     progress.value=update.total?100*update.done/update.total:0;
     find('[data-live-base]',live).textContent=update.base||'—';
     find('[data-live-next]',live).textContent=update.next||'—';
     const fraction=`${number.format(update.done)} / ${number.format(update.total)}`;
     status.textContent=`${fraction} ${t('عملیات','operations')} · ${number.format(update.changes)} ${t('تغییر','changes')}`;
    }
    if(chunk.done) break;
   }
   if(!final) throw new Error(t('نتیجهٔ مقایسه کامل دریافت نشد.','Comparison did not finish.'));
   compared=inputs;
   result.hidden=false;
  }catch(error){
   message.textContent=error.name==='AbortError'?t('مقایسه متوقف شد.','Comparison stopped.'):error.message;
  }finally{
   running=null;
   live.hidden=true;
   stop.hidden=true;
   sides.forEach(side=>side.node.disabled=false);
   updateReady();
  }
 };
 const download=find('[data-download]');
 download.onclick=async()=>{
  if(!compared) return;
  const format=find('[data-format]').value.toLowerCase();
  download.disabled=true;
  try{
   const response=await request(`?format=${format}&exportStyle=${paaExportStyle()}`,payload(compared));
   const href=URL.createObjectURL(await response.blob());
   const link=document.createElement('a');
   link.href=href;
   link.download=`swagger-comparison.${format}`;
   document.body.append(link);
   link.click();
   link.remove();
   setTimeout(()=>URL.revokeObjectURL(href),120000);
  }catch(error){toast(error.message,'error')}
  finally{download.disabled=false}
 };
}
