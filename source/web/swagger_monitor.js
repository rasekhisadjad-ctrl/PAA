// PAA v1.7.11 — team-scoped Swagger monitoring; no remote credentials in localStorage.
let paaSwaggerSources=[];
const paaIntervalOptions=[[30,'۳۰ ثانیه'],[60,'۱ دقیقه'],[120,'۲ دقیقه'],[300,'۵ دقیقه'],[600,'۱۰ دقیقه'],[900,'۱۵ دقیقه'],[1800,'۳۰ دقیقه'],[3600,'۱ ساعت'],[21600,'۶ ساعت'],[86400,'۲۴ ساعت']];
let paaSwaggerEditing=0;
const paaDate=v=>v?new Date(v).toLocaleString(paaAppearance.english?'en-GB':'fa-IR'):'—';
const paaTLSBadge=(s,url)=>url?.toLowerCase().startsWith('http:')?("<span class=\"paa-sw-alert\">" + paaT("HTTP · بدون TLS") + "</span>"):s==='UNVERIFIED'?("<span class=\"paa-sw-alert\">" + paaT("گواهی تأییدنشده") + "</span>"):s==='CUSTOM_CA'?("<span class=\"paa-sw-ok\">" + paaT("CA اختصاصی") + "</span>"):("<span class=\"paa-sw-ok\">" + paaT("TLS معتبر") + "</span>");
async function paaSwaggerTeamsPage(){
 const teams=arr(await get('/teams'));
 const cards=teams.map(t=>`<a data-nav class="btn ghost" href="/swagger-monitor/${Number(t.id)}">${esc(paaTeamLabel(t))}</a>`).join('');
 return shell(pageHead(paaT("مدیریت Swagger"),paaT("Swagger تیم‌ها"),'', '')+
  `<section class="panel paa-panel-inset"><div data-paa-paginate="a" class="paa-sw-team-list">${cards||("<p>" + paaT("تیمی در این فضا در دسترس نیست.") + "</p>")}</div></section>`,'swagger');
}
async function swaggerMonitorPage(teamID){
 const [teams,sources,history]=await Promise.all([get('/teams'),get('/swagger-monitor'),teamID?get(`/teams/${teamID}/swagger-monitor/history?full=1`):Promise.resolve(null)]);
 const teamList=arr(teams),items=arr(sources).filter(s=>!teamID||Number(s.teamId)===Number(teamID));paaSwaggerSources=items;window._paaSwaggerTeamList=teamList;
 const currentTeam=teamList.find(t=>Number(t.id)===Number(teamID));
 const body=`<section class="page-head compact"><div><div class="breadcrumb"><a data-nav href="/teams">${paaT("تیم‌ها")}</a> ${paaT("‹ مدیریت Swagger")}</div><h1>${paaT("مدیریت و پایش هوشمند Swagger")}</h1><p>${paaT("دریافت خودکار، تاریخچه تغییرات و ردیابی تحلیل‌های متأثر")}</p></div><div class="toolbar"><button class="btn primary" onclick="paaSwaggerSourceEditor(${Number(teamID)||0})">${paaT("＋ افزودن منبع Swagger")}</button></div></section>
 <section class="panel paa-sw-panel"><div class="panel-head"><h2>${paaT("منابع Swagger")} ${currentTeam?'· '+esc(paaTeamLabel(currentTeam)):''}</h2><span class="pill">${faDigits(items.length)} ${paaT('منبع')}</span></div>
 ${items.length?`<div data-paa-paginate=".paa-sw-source" class="paa-sw-grid">${items.map(s=>`<article class="paa-sw-source"><div class="paa-sw-source-top"><strong><bdi>${esc(s.name)}</bdi></strong>${s.enabled?("<span class=\"paa-sw-ok\">" + paaT("پایش فعال") + "</span>"):("<span class=\"paa-sw-muted\">" + paaT("متوقف") + "</span>")}</div><code dir="ltr" class="paa-sw-url">${esc(s.url)}</code><div class="paa-sw-meta">${paaTLSBadge(s.tlsMode,s.url)}<span>${paaT("هر")} ${faDigits(s.intervalSeconds)} ${paaT('ثانیه')}</span><span>${esc(s.authMode)}</span></div><div class="paa-sw-times"><span>${paaT("آخرین بررسی:")} ${paaDate(s.lastChecked)}</span><span>${paaT("تغییر:")} ${paaDate(s.lastChanged)}</span></div>${s.lastError?`<details class="paa-sw-source-error"><summary><span class="paa-sw-error-dot" aria-hidden="true"></span>${paaT("خطا در دریافت Swagger")}</summary><p>${esc(paaReadableError(s.lastError,'خطا در دریافت Swagger'))}</p></details>`:''}<div class="toolbar"><button class="btn small" onclick="paaSwaggerCheck(${s.teamId},${s.id})">${paaT("↻ بررسی اکنون")}</button><button class="btn small ghost" onclick="paaSwaggerSourceEditor(${s.teamId},${s.id})">${paaT("⚙ تنظیمات")}</button><a class="btn small ghost" data-nav href="/swagger-monitor/${s.teamId}">${paaT("تاریخچه")}</a><button class="btn small ghost" onclick="paaSwaggerDiscover(${s.teamId},${s.id})">${paaT("کشف گروه‌ها")}</button><button class="btn small ghost" onclick="paaSwaggerDownload('/teams/${s.teamId}/swagger-monitor/${s.id}/snapshot','source-${s.id}.json')">${paaT("⇩ دریافت JSON")}</button>${s.canDelete?`<button type="button" class="btn small danger paa-sw-delete" onclick="paaSwaggerRemove(${Number(s.teamId)},${Number(s.id)})">${paaT("حذف اتصال")}</button>`:''}</div></article>`).join('')}</div>`:("<div class=\"empty small\"><p>" + paaT("منبعی ثبت نشده است. آدرس JSON یا صفحه Swagger UI را وارد کن. برای Swagger UI چندگروهی، گزینه کشف گروه‌ها را بزن.") + "</p></div>")}</section>
 ${teamID?`<section class="panel paa-sw-panel"><div class="panel-head"><h2>${paaT("تاریخچه و تغییرات تیم")}</h2><span>${faDigits(arr(history?.events).length)} ${paaT('گزارش تغییر')}</span></div>${paaSwaggerEventTable(arr(history?.events))}<h3>${paaT("تاریخچه دریافت و بررسی خودکار")}</h3><div class="table-wrap paa-sw-check-history"><table><thead><tr><th>${paaT("زمان")}</th><th>${paaT("منبع")}</th><th>${paaT("نتیجه")}</th><th>HTTP</th><th>${paaT("تغییرات")}</th><th>${paaT("جزئیات")}</th></tr></thead><tbody>${arr(history?.checks).map(h=>`<tr><td>${paaDate(h.at)}</td><td>${faDigits(h.sourceId)}</td><td>${esc(h.status)}</td><td>${h.httpStatus||'—'}</td><td>${faDigits(h.changes)}</td><td>${esc(h.detail?paaReadableError(h.detail,'خطا در دریافت Swagger'):'—')}</td></tr>`).join('')||("<tr><td colspan=\"6\">" + paaT("هنوز بررسی ثبت نشده است") + "</td></tr>")}</tbody></table></div><h3>${paaT("نسخه‌های ثبت‌شده")}</h3><div data-paa-paginate=".swagger-version-tools" class="paa-sw-versions">${arr(history?.versions).map(v=>`<div class="toolbar swagger-version-tools"><button class="btn small ghost" onclick="paaSwaggerDownload('/teams/${Number(teamID)}/swagger-monitor/versions/${v.id}/download','swagger-v${v.versionNo}.json')">⇩ v${faDigits(v.versionNo)} · ${esc(v.filename)} · ${paaDate(v.createdAt)}</button><a data-nav class="btn small ghost" href="/swagger-compare?team=${Number(teamID)}&amp;version=${Number(v.id)}">${paaT("مقایسه این نسخه")}</a></div>`).join('')||paaT('بدون نسخه')}</div></section>`:`<section class="panel paa-panel-inset"><h2>${paaT("تیم‌ها")}</h2><div data-paa-paginate="a" class="paa-sw-team-list">${teamList.map(t=>`<a data-nav class="btn ghost" href="/swagger-monitor/${t.id}">${esc(paaTeamLabel(t))} · ${paaT('مدیریت منبع و تاریخچه')}</a>`).join('')}</div></section>`}
 <section class="panel paa-panel-inset"><h2>${paaT("اعلان‌های جدید Swagger")}</h2><div id="paa-sw-events" data-team-id="${Number(teamID)||0}">${paaSwaggerNotificationTabs('monitor',Number(teamID)||0)}</div></section>`;
 return shell(body,'swagger');
}
function paaSwaggerEventCount(e){
 if(e.comparisonStatus==="LEGACY_UNVERIFIED")return paaT("گزارش قدیمی");
 if(e.comparisonStatus==="LIMITED")return paaT("مقایسهٔ ناقص");
 return paaFormat('{count} مورد تغییر',{count:faDigits(e.changesCount)});
}
function paaSwaggerEventTable(events){return !events.length?("<div class=\"empty small\">" + paaT("تغییری ثبت نشده است. اولین دریافت فقط نسخه مبنا می‌سازد.") + "</div>"):`<div class="table-wrap paa-sw-event-table"><table><thead><tr><th>${paaT("منبع Swagger")}</th><th>${paaT("موارد تغییر فیلد/عملیات")}</th><th>${paaT("مستندات نیازمند بازبینی")}</th><th>${paaT("تاریخ")}</th><th>${paaT("جزئیات")}</th></tr></thead><tbody>${events.map(e=>`<tr><td>${esc(e.sourceName)}</td><td>${faDigits(e.changesCount??arr(e.changes).length)}</td><td>${faDigits(e.affectedRunsCount??arr(e.affectedRuns).length)}</td><td>${paaDate(e.createdAt)}</td><td><button type="button" class="btn small ghost" onclick="paaSwaggerEventDetail(${Number(e.id)})">${paaT("مشاهده تغییرات")}</button></td></tr>`).join('')}</tbody></table></div>`}
function paaSwaggerSourceEditor(teamID,sourceID=0){
 paaSwaggerEditing=sourceID;const s=paaSwaggerSources.find(x=>x.id===sourceID)||{name:'',url:'',authMode:'NONE',tlsMode:'SYSTEM',enabled:true,intervalSeconds:30,username:''};
 const teams=arr(window._paaSwaggerTeamList||[]);const teamSelector=teamID?'':`<label>${paaT("تیم")}<select id="swTeam">${teams.map(t=>`<option value="${t.id}">${esc(paaTeamLabel(t))}</option>`).join('')}</select></label>`;
 modal(sourceID?'ویرایش منبع Swagger':'افزودن منبع Swagger',`<div class="paa-sw-editor">${teamSelector}<label>${paaT("نام مسیر / گروه Swagger")}<input id="swName" value="${esc(s.name)}" placeholder="${paaT("CMS/CCMS · سوئگر اصلی")}"></label><label>${paaT("آدرس Swagger UI یا OpenAPI JSON (HTTP / HTTPS)")}<input id="swURL" dir="ltr" value="${esc(s.url)}" placeholder="http://host:port/v3/api-docs" oninput="paaSwaggerTLSForm()"></label><div class="paa-sw-two"><label>${paaT("احراز هویت")}<select id="swAuth" onchange="paaSwaggerAuthForm()"><option value="NONE" ${s.authMode==='NONE'?'selected':''}>${paaT("بدون ورود")}</option><option value="BASIC" ${s.authMode==='BASIC'?'selected':''}>${paaT("نام کاربری / رمز (Basic)")}</option><option value="BEARER" ${s.authMode==='BEARER'?'selected':''}>${paaT("توکن Bearer / SSO")}</option></select></label><label>${paaT("بازه بررسی")}<select id="swInterval">${paaIntervalOptions.map(x=>`<option value="${x[0]}" ${s.intervalSeconds===x[0]?'selected':''}>${x[1]}</option>`).join('')}</select></label></div><div id="swAuthFields"></div><label>${paaT("اعتبار گواهی SSL")}<select id="swTLS" onchange="paaSwaggerTLSForm()"><option value="SYSTEM" ${s.tlsMode==='SYSTEM'?'selected':''}>${paaT("تأیید با گواهی‌های سیستم (ایمن)")}</option><option value="CUSTOM_CA" ${s.tlsMode==='CUSTOM_CA'?'selected':''}>${paaT("گواهی CA سازمانی (ایمن)")}</option><option value="UNVERIFIED" ${s.tlsMode==='UNVERIFIED'?'selected':''}>${paaT("استثنا: گواهی تأییدنشده (فقط بدون ورود)")}</option></select></label><div id="swTLSFields"></div><div id="swHTTPFields"></div><label class="paa-sw-checkbox"><input id="swEnabled" type="checkbox" ${s.enabled?'checked':''}> ${paaT("پایش خودکار فعال باشد")}</label><div class="modal-actions"><button class="btn ghost" onclick="closeModal()">${paaT("انصراف")}</button><button class="btn primary" onclick="paaSwaggerSave(${Number(teamID)||0},${sourceID})">${paaT("ذخیره اتصال")}</button></div></div>`,true);
 paaSwaggerAuthForm();paaSwaggerTLSForm();
}
function paaSwaggerAuthForm(){const v=document.getElementById('swAuth')?.value||'NONE';const area=document.getElementById('swAuthFields');if(!area)return;const existing=paaSwaggerSources.find(x=>x.id===paaSwaggerEditing);area.innerHTML=v==='BASIC'?`<div class="paa-sw-two"><label>${paaT("نام کاربری")}<input id="swUsername" autocomplete="off" dir="ltr" value="${esc(existing?.username||'')}"></label><label>${paaT("رمز عبور")}<input id="swPassword" type="password" autocomplete="new-password" placeholder="${paaT("در صورت عدم تغییر خالی بگذارید")}"></label></div>`:v==='BEARER'?("<label>" + paaT("توکن مجاز سازمانی") + ("<input id=\"swToken\" type=\"password\" autocomplete=\"new-password\" placeholder=\"" + paaT("توکن معتبر؛ برای تمدید لازم است سرویس هویت پشتیبانی شود") + "\"></label><small>" + paaT("اگر SSO نیازمند ورود مرورگری است، باید از درگاه رسمی، توکن مجاز دریافت شود؛ SSL آن را دور نمی‌زند.") + "</small>")):''}
function paaSwaggerTLSForm(){const httpURL=(document.getElementById('swURL')?.value||'').trim().toLowerCase().startsWith('http:');const tlsSelect=document.getElementById('swTLS');if(tlsSelect){if(httpURL)tlsSelect.value='SYSTEM';tlsSelect.disabled=httpURL}const v=tlsSelect?.value||'SYSTEM';const area=document.getElementById('swTLSFields');if(!area)return;const httpArea=document.getElementById('swHTTPFields');const existing=paaSwaggerSources.find(x=>x.id===paaSwaggerEditing);if(httpArea)httpArea.innerHTML=httpURL?`<small class="paa-sw-muted">${paaT("HTTP بدون رمزگذاری است؛ برای این نوع اتصال، نام کاربری و توکن ارسال نمی‌شود و تنظیم SSL کاربرد ندارد.")}</small>`:'';area.innerHTML=v==='CUSTOM_CA'?("<label>" + paaT("گواهی CA موردتأیید سازمان، PEM") + "<textarea id=\"swCA\" dir=\"ltr\" rows=\"3\" placeholder=\"-----BEGIN CERTIFICATE-----\"></textarea></label>"):v==='UNVERIFIED'?`<div class="paa-sw-warning">${paaT("⚠️ با این استثنا، هویت سرور تأیید نمی‌شود. فقط برای منبع بدون نام کاربری یا توکن و با پذیرش صریح ریسک قابل استفاده است. این تنظیم روی سایر اتصال‌های برنامه اثر ندارد.")}</div><label class="paa-sw-checkbox"><input id="swInsecureAck" type="checkbox" ${paaSwaggerSources.find(x=>x.id===paaSwaggerEditing)?.tlsMode==='UNVERIFIED'?'checked':''}> ${paaT("ریسک گواهی تأییدنشده را برای این منبع می‌پذیرم")}</label>`:''}
async function paaSwaggerSave(teamID,sourceID){const val=id=>document.getElementById(id)?.value||'';const team=teamID||Number(val('swTeam'));if(!team){toast(paaT("تیم را انتخاب کنید"),'error');return}const input={name:val('swName'),url:val('swURL'),authMode:val('swAuth'),username:val('swUsername'),password:val('swPassword'),token:val('swToken'),tlsMode:val('swTLS'),customCA:val('swCA'),acknowledgeUnverifiedCertificate:!!document.getElementById('swInsecureAck')?.checked,enabled:!!document.getElementById('swEnabled')?.checked,intervalSeconds:Number(val('swInterval'))};try{const target=`/teams/${team}/swagger-monitor${sourceID?`/${sourceID}`:''}`;await request(target,{method:sourceID?'PATCH':'POST',body:JSON.stringify(input)});closeModal();toast(paaT("تنظیمات پایش ذخیره شد"));go(`/swagger-monitor/${team}`)}catch(e){toast(e.message,'error')}}
async function paaSwaggerCheck(team,id){try{const r=await post(`/teams/${team}/swagger-monitor/${id}/check`,{});toast(r.status==='UNCHANGED'?'تغییری در Swagger وجود ندارد':paaFormat('نسخه جدید ذخیره شد · {count} تغییر',{count:faDigits(r.changes)}));go(`/swagger-monitor/${team}`)}catch(e){toast(e.message,'error');go(`/swagger-monitor/${team}`)}}
function paaSwaggerRemove(team,id){
 const source=paaSwaggerSources.find(s=>Number(s.teamId)===team&&Number(s.id)===id);
 if(!source?.canDelete)return;
 modal(paaT("حذف اتصال Swagger"),`<p class="paa-sw-delete-copy">${paaT("پایش «")}${esc(source.name)}» متوقف می‌شود. نسخه‌های دریافت‌شده و تاریخچه در تیم باقی می‌مانند.</p><p id="paaSwDeleteError" class="paa-sw-delete-error" role="alert" hidden></p><div class="modal-actions"><button id="paaSwDeleteConfirm" type="button" class="btn danger" onclick="paaSwaggerConfirmRemove(${team},${id})">${paaT("حذف اتصال")}</button></div>`);
}
async function paaSwaggerConfirmRemove(team,id){
 const button=document.getElementById('paaSwDeleteConfirm');
 const message=document.getElementById('paaSwDeleteError');
 if(!button||button.disabled)return;
 const path=location.pathname;
 button.disabled=true;
 message.hidden=true;
 const end=paaBeginWait();
 try{
  await del(`/teams/${team}/swagger-monitor/${id}`);
  if(button.isConnected)closeModal();
  toast(paaT("اتصال Swagger حذف شد."));
  if(location.pathname===path)await render();
 }catch(error){
  if(message.isConnected){message.textContent=error.message;message.hidden=false}
 }finally{end();button.disabled=false}
}
// v1.9.1: large Swagger diffs are never expanded into thousands of DOM rows.
let paaSwaggerCurrentEvent=null,paaSwaggerDetailSequence=0;
let paaSwaggerPage=0;
const paaSwaggerKindLabel={SOURCE_DEFINITION_CHANGED:'تغییر تعریف منبع',OPERATION_ADDED:'سرویس جدید',OPERATION_REMOVED:'سرویس حذف‌شده',FIELD_ADDED:'فیلد اضافه‌شده',FIELD_REMOVED:'فیلد حذف‌شده',FIELD_CHANGED:'مشخصات فیلد تغییرکرده',PARAMETER_LOCATION_CHANGED:'محل ارسال پارامتر تغییرکرده',QUERY_SERIALIZATION_CHANGED:'قالب ارسال پارامتر Query تغییرکرده'};
function paaSwaggerOperationCaption(operation){
 if(operation.verifiedTotal==null)return paaT('تعداد تأیید نشده');
 const state=paaT(operation.added?'جدید':operation.removed?'حذف‌شده':'تغییرکرده');
 return state+' · '+paaFormat('{count} تغییر مستقل',{count:faDigits(operation.verifiedTotal)});
}
async function paaSwaggerEventDetail(id,includeNested=false,keepFilters=false){
 const previousFilters=keepFilters?paaSwaggerFilters():null;
 const sequence=++paaSwaggerDetailSequence;
 try{
  const e=await get(`/swagger-monitor/events/${id}?summary=1${includeNested?"&includeNested=1":""}`);
  if(sequence!==paaSwaggerDetailSequence)return;
  paaSwaggerCurrentEvent=e;paaSwaggerPage=0;
  void paaSwaggerMarkRead(id);
  document.querySelectorAll(`.paa-sw-neon-toast[data-event-id="${id}"]`).forEach(n=>n.remove());

  const impacted=arr(e.affectedRuns).map(r=>`<a data-nav class="paa-sw-impact-link" href="/analysis/${Number(r.runId)}">◉ ${esc(paaDisplayName(r.title||paaT('مستند تحلیل بدون عنوان')))} <small dir="ltr">${esc(r.service)}</small></a>`).join('')||("<p class=\"paa-sw-muted\">" + paaT("هیچ تحلیل دارای وابستگی مستقیم و قابل انتساب یافت نشد. این به معنی تأیید خودکار سایر تحلیل‌ها نیست.") + "</p>");
  const n=x=>faDigits(Number(x)||0);
  const verified=e.comparisonStatus==="VERIFIED";
  const totalText=verified?n(e.verifiedTotal):"—";
  modal(`${paaT('گزارش تغییرات Swagger')} · ${esc(e.sourceName)}`,`<div class="paa-sw-detail">
   <div class="paa-sw-summary paa-sw-kpis"><span><b>${n(e.operationCount)}</b> ${paaT("سرویس دارای تغییر")}</span><span><b>${n(e.addedOperations)}</b> ${paaT("جدید")}</span><span><b>${n(e.modifiedOperations)}</b> ${paaT("تغییرکرده")}</span><span><b>${n(e.removedOperations)}</b> ${paaT("حذف‌شده")}</span><span title="${paaT("شمارش کل رویداد در نمای خلاصه")}"><b>${totalText}</b> ${paaT("تغییر مستقلِ تأییدشده ⓘ")}</span></div>
   <div class="paa-sw-explain">${paaT("در نمای خلاصه، افزودن یا حذف یک آبجکت یا آرایه همراه با زیرشاخه‌هایش یک‌بار شمرده می‌شود. فیلدهای هم‌نام در مسیرهای مستقل جدا می‌مانند.")}</div>
   ${e.comparisonNote?`<p role="status" class="paa-sw-explain">${esc(e.comparisonNote)}</p>`:''}
   ${includeNested||!verified?`<p class="paa-sw-explain">${n(e.totalChanges)} ${paaT("ردیف در نمای فعلی، پیش از اعمال فیلترها")}</p>`:''}
   <div class="toolbar paa-sw-downloads"><button class="btn small ghost" onclick="paaSwaggerDownload('/swagger-monitor/events/${id}/download?format=json','swagger-change-${id}.json')">⇩ JSON</button><button class="btn small ghost" onclick="paaSwaggerDownload('/swagger-monitor/events/${id}/download?format=csv','swagger-change-${id}.csv')">⇩ CSV</button><button class="btn small ghost" onclick="paaSwaggerDownload('/swagger-monitor/events/${id}/download?format=html','swagger-change-${id}.html')">⇩ HTML</button><button class="btn small ghost" onclick="paaSwaggerDownload('/swagger-monitor/events/${id}/download?format=md','swagger-change-${id}.md')">⇩ Markdown</button></div>
   <h3>${paaT("سرویس‌های اضافه‌شده، حذف‌شده یا تغییرکرده")}</h3>
   <div class="paa-sw-service-filters"><div class="paa-sw-service-picker"><span id="paaSwOpLabel">${paaT("سرویس / متد")}</span><input id="paaSwOpFilter" type="hidden" value=""><details id="paaSwOpPicker" class="paa-sw-op-picker"><summary aria-labelledby="paaSwOpLabel paaSwOpSelection"><span id="paaSwOpSelection">${paaT("همه سرویس‌ها")}</span></summary><div class="paa-sw-op-menu" aria-labelledby="paaSwOpLabel"><button type="button" class="paa-sw-op-choice" onclick="paaSwaggerPickIndex(${Number(id)},-1)">${paaT("همه سرویس‌ها")}</button><ul id="paaSwOpTree" dir="ltr"></ul></div></details></div><label>${paaT("نوع تغییر")}<select id="paaSwKindFilter" onchange="paaSwaggerLoadChangePage(${id},0)"><option value="">${paaT("همه انواع")}</option>${Object.entries(paaSwaggerKindLabel).map(([key,val])=>`<option value="${key}">${val}</option>`).join('')}</select></label><label>${paaT("جست‌وجوی فیلد")}<input id="paaSwTextFilter" placeholder="${paaT("مثلاً accountTitle یا /request")}" oninput="paaSwaggerFilterLater(${id})"></label></div>
   <div data-paa-paginate=".paa-sw-op-card" class="paa-sw-operation-brief" id="paaSwOpBrief">${arr(e.operations).map((o,i)=>`<button class="paa-sw-op-card" type="button" onclick="paaSwaggerSelectOperation(${id},paaSwaggerCurrentEvent.operations[${i}].operation)"><code dir="ltr">${esc(o.operation)}</code><span>${paaSwaggerOperationCaption(o)}</span></button>`).join('')}${arr(e.operations).length>48?`<small>${paaT("برای مشاهده سایر سرویس‌ها از فیلتر سرویس استفاده شود (")}${n(e.operationCount)} ${paaT("سرویس")})</small>`:''}</div>
   <h3>${paaT("جزئیات فیلدها و متدها")}</h3>${includeNested||Number(e.rawChanges)>Number(e.totalChanges)?`<label><input id="paaSwNested" type="checkbox" ${includeNested?"checked":""} onchange="paaSwaggerEventDetail(${Number(id)},this.checked,true)"> ${paaT("نمایش تغییرات زیرشاخه‌ها")}</label>`:""}<div id="paaSwRows" class="paa-sw-rows">${paaT("در حال دریافت جزئیات…")}</div><div id="paaSwPaging" class="paa-sw-paging"></div>
   <h3>${paaT("مستندات تحلیلی نیازمند بازبینی")} <span class="pill">${n(arr(e.affectedRuns).length)}</span></h3><div class="paa-sw-explain">${paaT("این مستندات قبلاً ایجاد شده‌اند و سرویس استفاده‌شده در آن‌ها با تغییرات جدید تطبیق داده شده است؛ محتوای تحلیل‌ها به‌صورت خودکار تغییر نکرده است.")}</div><div class="paa-sw-impact" data-paa-paginate=".paa-sw-impact-link">${impacted}</div>
  </div>`,true);
  paaSwaggerAttachTree(id,arr(e.operations));
  if(previousFilters){
   document.getElementById('paaSwKindFilter').value=previousFilters.get('kind')||'';
   document.getElementById('paaSwTextFilter').value=previousFilters.get('q')||'';
   const operation=previousFilters.get('operation');
   document.getElementById('paaSwNested')?.focus();
   if(operation&&arr(e.operations).some(o=>o.operation===operation)){
    paaSwaggerSelectOperation(id,operation,false);
    return;
   }
  }
  await paaSwaggerLoadChangePage(id,0);
 }catch(err){
  const toggle=document.getElementById('paaSwNested');
  if(keepFilters&&toggle&&sequence===paaSwaggerDetailSequence)toggle.checked=!includeNested;
  toast(err.message,'error')
 }
}
let paaSwaggerFilterTimer;
function paaSwaggerFilterLater(id){clearTimeout(paaSwaggerFilterTimer);paaSwaggerFilterTimer=setTimeout(()=>paaSwaggerLoadChangePage(id,0),240)}
function paaSwaggerPathTree(operations){
 const branch=()=>({children:new Map(),leaves:[]});
 const tree=branch();
 operations.forEach((item,index)=>{
  const operation=String(item.operation||'');
  const match=/^(\S+)\s+(.+)$/.exec(operation);
  const method=match?.[1]||'';
  const path=match?.[2]||operation;
  const segments=path.split('/').filter(Boolean);
  if(!segments.length)segments.push('/');
  let node=tree;
  for(const segment of segments){
   if(!node.children.has(segment))node.children.set(segment,branch());
   node=node.children.get(segment);
  }
  node.leaves.push({index,method,operation,total:item.total});
 });
 return tree;
}
function paaSwaggerAttachTree(id,operations){
 const picker=document.getElementById('paaSwOpPicker');
 const root=document.getElementById('paaSwOpTree');
 if(!picker||!root)return;
 const tree=paaSwaggerPathTree(operations);
 const branches=new WeakMap();
 const collator=new Intl.Collator('en',{numeric:true});
 function fill(parent,node){
  for(const leaf of node.leaves){
   const row=document.createElement('li');
   const button=document.createElement('button');
   button.type='button';
   button.className='paa-sw-op-leaf';
   button.title=leaf.operation;
   button.dataset.operation=leaf.operation;
   button.setAttribute('aria-label',leaf.operation);
   const method=document.createElement('b');
   method.textContent=leaf.method||leaf.operation;
   method.dataset.method=leaf.method;
   const count=document.createElement('small');
   count.textContent=faDigits(leaf.total||0);
   button.append(method,count);
   button.addEventListener('click',()=>paaSwaggerPickIndex(id,leaf.index));
   row.append(button);
   parent.append(row);
  }
  for(const [label,child] of [...node.children].sort(([a],[b])=>collator.compare(a,b))){
   const row=document.createElement('li');
   const detail=document.createElement('details');
   const summary=document.createElement('summary');
   const list=document.createElement('ul');
   summary.textContent=label;
   detail.append(summary,list);
   branches.set(detail,{node:child,list});
   row.append(detail);
   parent.append(row);
  }
 }
 picker.addEventListener('toggle',event=>{
  const detail=event.target;
  if(!detail.open)return;
  if(detail===picker){
   if(!root.childElementCount)fill(root,tree);
   return;
  }
  const entry=branches.get(detail);
  if(entry&&!entry.list.childElementCount)fill(entry.list,entry.node);
 },true);
}
function paaSwaggerPickIndex(id,index){
 const operation=arr(paaSwaggerCurrentEvent?.operations)[index]?.operation||'';
 paaSwaggerSelectOperation(id,operation,false);
}
function paaSwaggerSelectOperation(id,operation,scroll=true){
 const el=document.getElementById('paaSwOpFilter');if(!el)return;
 el.value=operation;
 const selection=document.getElementById('paaSwOpSelection');
 if(selection){
  selection.textContent=operation||paaT('همه سرویس‌ها');
  selection.dir=operation?'ltr':'rtl';
 }
 const picker=document.getElementById('paaSwOpPicker');
 if(picker){
  picker.open=false;
  if(!scroll)picker.querySelector('summary')?.focus();
 }
 paaSwaggerLoadChangePage(id,0);
 if(scroll)document.getElementById('paaSwRows')?.scrollIntoView({behavior:'smooth',block:'nearest'});
}
function paaSwaggerFilters(){
 return new URLSearchParams({includeNested:document.getElementById('paaSwNested')?.checked?'1':'',operation:document.getElementById('paaSwOpFilter')?.value||'',kind:document.getElementById('paaSwKindFilter')?.value||'',q:document.getElementById('paaSwTextFilter')?.value?.trim()||''});
}
function paaSwaggerRenderOperations(id){
 const root=document.getElementById('paaSwOpBrief');if(!root)return;
 const operation=paaSwaggerFilters().get('operation');
 const all=arr(paaSwaggerCurrentEvent?.operations).map((o,i)=>({o,i})).filter(({o})=>!operation||o.operation===operation);
 root.innerHTML=all.map(({o,i})=>`<button class="paa-sw-op-card" type="button" onclick="paaSwaggerSelectOperation(${id},paaSwaggerCurrentEvent.operations[${i}].operation)"><code dir="ltr">${esc(o.operation)}</code><span>${paaSwaggerOperationCaption(o)}</span></button>`).join('');
}
let paaSwaggerRowsRequest=null;
async function paaSwaggerLoadChangePage(id,page=0){
 const root=document.getElementById('paaSwRows');if(!root)return;
 const pageSize=paaListPageSize;
 const filters=paaSwaggerFilters();filters.set('offset',String(Math.max(0,page)*pageSize));filters.set('limit',String(pageSize));
 paaSwaggerRenderOperations(id);
 paaSwaggerRowsRequest?.abort();
 const controller=new AbortController();
 paaSwaggerRowsRequest=controller;
 root.setAttribute('aria-busy','true');
 const pager=document.getElementById('paaSwPaging');if(pager)pager.replaceChildren();
 root.innerHTML=("<p class=\"paa-sw-muted\">" + paaT("در حال دریافت تغییرات فیلترشده…") + "</p>");
 try{
  const signal=AbortSignal.any([controller.signal,AbortSignal.timeout(15000)]);
  const d=await get(`/swagger-monitor/events/${id}/changes?${filters}`,{signal});
  if(paaSwaggerRowsRequest!==controller||!root.isConnected)return;
  paaSwaggerPage=page;
  const code=(x,isOp)=>`<code dir="ltr">${isOp?paaSwaggerLinkHTML(x,paaSwaggerCurrentEvent?.swaggerTargets):esc(x||'—')}</code>`;
  const displayCell=(key,value)=>key==='previousLabel'||key==='currentLabel'?paaSwaggerValueCell(value):esc(paaT(value||'—'));
  const columns=arr(d.columns),technical=new Set(['operation','fieldName','field']);
  const rows=arr(d.rows).map(row=>`<tr>${columns.map(col=>`<td data-key="${esc(col.key)}">${technical.has(col.key)?code(row[col.key],col.key==='operation'):displayCell(col.key,row[col.key])}</td>`).join('')}</tr>`).join('');
  root.innerHTML=`<div class="table-wrap paa-sw-report-scroll" tabindex="0" role="region" aria-label="${paaT("جدول تغییرات Swagger")}"><table class="paa-sw-readable" data-paa-table-enhanced="server"><thead><tr>${columns.map(col=>`<th scope="col">${esc(paaT(col.label))}</th>`).join('')}</tr></thead><tbody>${rows||`<tr><td colspan="${columns.length||1}">${paaT("موردی با این فیلتر وجود ندارد.")}</td></tr>`}</tbody></table></div>`;
  const total=Number(d.total)||0;
  const last=Math.max(0,Math.ceil(total/pageSize)-1);
  if(page>last) {void paaSwaggerLoadChangePage(id,last);return;}
  if(pager)pager.replaceChildren(paaPagerButtons(total,page,next=>paaSwaggerLoadChangePage(id,next)).nav);
 }catch(e){
  if(!controller.signal.aborted&&paaSwaggerRowsRequest===controller&&root.isConnected)root.innerHTML=`<p role="alert">${esc(e.message)}</p><button class="btn small ghost" onclick="paaSwaggerLoadChangePage(${id},${page})">${paaT("تلاش مجدد")}</button>`;
 }finally{if(paaSwaggerRowsRequest===controller)root.removeAttribute('aria-busy')}
}
const paaSwaggerIsOutage=e=>e.kind==='SWAGGER_UNAVAILABLE';
const paaSwaggerTeamLabel=e=>(paaAppearance.english?e.teamCode||e.teamName:e.teamName)||`${paaT('تیم')} ${faDigits(e.teamId)}`;
const paaSwaggerIsLatinOnly=value=>!/[^\x00-\x7F]/.test(value);
function paaSwaggerStatusTitle(e){
 const restored=paaSwaggerRecovered(e);
 const team=!paaAppearance.english&&e.teamName&&e.teamName!==e.teamCode&&!paaSwaggerIsLatinOnly(e.teamName)?e.teamName:'';
 const status=restored?paaLocalized('اکنون در دسترس است','is back online'):paaLocalized('در دسترس نیست','is unavailable');
 const label=paaLocalized('سوئگر','Swagger')+(team?' ('+team+')':'');
 return `<span class="paa-sw-notice-label" title="${esc(label)}">${esc(label)}</span><span class="paa-sw-notice-status">${esc(status)}</span>`;
}
const paaSwaggerRecovered=e=>e.kind==='SWAGGER_RECOVERED';
const paaSwaggerAvailability=e=>paaSwaggerIsOutage(e)||paaSwaggerRecovered(e);
const paaSwaggerGreenLight='<i class="paa-sw-outage-light paa-sw-recovered-light" aria-hidden="true"></i>';
const paaSwaggerRedLight='<i class="paa-sw-outage-light" aria-hidden="true"></i>';
function paaSwaggerValueCell(value){
 const full=String(value||'—'),lines=full.split('\n');
 if(lines.length<=3&&full.length<=145)return esc(full);
 const heading=lines[0].length<=68&&lines.length>1?lines[0]:paaLocalized('نمایش جزئیات','Show details');
 return `<details class="paa-sw-value"><summary>${esc(heading)}</summary><div>${esc(full)}</div></details>`;
}
function paaSwaggerTeamMeta(event){
 const team=event.teamCode||paaSwaggerTeamLabel(event);
 return `<span class="paa-sw-event-meta"><bdi class="paa-sw-team-badge" title="${esc(event.sourceName||team)}">${esc(team)}</bdi><time>${paaDate(event.createdAt)}</time></span>`;
}
function paaSwaggerNotificationHTML(events){
 return !events.length?("<div class=\"empty small\">" + paaT("اعلان جدیدی وجود ندارد") + "</div>"):`<div data-paa-paginate=".paa-sw-event-row" data-paa-page-always class="paa-sw-history">${events.map(e=>{
  const outage=paaSwaggerIsOutage(e),recovered=paaSwaggerRecovered(e),availability=paaSwaggerAvailability(e);
  const action=availability?`paaSwaggerOpenOutage(${Number(e.id)},${Number(e.teamId)})`:`paaSwaggerEventDetail(${Number(e.id)})`;
  const title=outage?paaSwaggerRedLight+paaSwaggerStatusTitle(e):recovered?paaSwaggerGreenLight+paaSwaggerStatusTitle(e):`✦ ${paaT("تغییر Swagger")}${arr(e.sharedTeamIds).length>1?(' '+paaT('(منبع مشترک)')):''}`;
  const details=availability?'':`${paaSwaggerEventCount(e)} · ${faDigits(e.affectedRuns)} ${paaT('تحلیل نیازمند بازبینی')}`;
  return `<button class="paa-sw-event-row ${e.read?'':'paa-sw-unread'} ${outage?'paa-sw-outage':recovered?'paa-sw-recovered':''}" onclick="${action}"><b class="paa-sw-notice-title">${title}</b>${details?`<span>${details}</span>`:""}${paaSwaggerTeamMeta(e)}</button>`;
 }).join('')}</div>`;
}
async function paaLoadSwaggerMonitorTabs(container) {
 if(!container)return;
 const teamId=Number(container.dataset.teamId)||0;
 try {
  const events=await get('/swagger-monitor/events?grouped=1&full=1'+(teamId?'&teamId='+teamId:''),{background:true});
  if(container.isConnected)paaRenderSwaggerNotificationTabs(container,arr(events),true);
 } catch(error) {
  if(container.isConnected)for(const pane of container.querySelectorAll('[data-swagger-items]')) {
   if(pane.dataset.events===undefined)pane.textContent=error.message;
  }
 }
}
function paaSwaggerOpenOutage(id,teamId){
 document.querySelectorAll(`.paa-sw-neon-toast[data-event-id="${Number(id)}"]`).forEach(n=>n.remove());
 void paaSwaggerMarkRead(id);
 closeModal();
 void go(`/swagger-monitor/${Number(teamId)}`);
}
let paaSwaggerPolling=false,paaSwaggerUnread=0;
function paaSwaggerResetBadge(){paaSwaggerUnread=0;paaSwaggerUpdateBadge()}
function paaSwaggerUpdateBadge(){
 const badge=document.querySelector('.paa-notification-count');
 if(badge){badge.textContent=faDigits(paaSwaggerUnread);badge.hidden=paaSwaggerUnread===0}
}
async function paaSwaggerMarkRead(id){
 try{
  await post(`/swagger-monitor/events/${Number(id)}/read`,{},{background:true});
  for(const host of document.querySelectorAll('#paa-sw-events,#paa-sw-bell-events')) {
   const entry=paaSwaggerTabEvents.get(host)?.get(Number(id));
   if(entry)paaRenderSwaggerNotificationTabs(host,[{...entry,read:true}]);
  }
  await paaSwaggerPollNotifications();
 }catch(_){/* notification remains available in the history */}
}
async function paaSwaggerPollNotifications(){
 // The workspace gateway is deliberately quiet. Nothing is shown or marked
 // as seen until the user explicitly selects Personal or Team space.
 const ws=typeof paaWorkspace==='function'?paaWorkspace():null;
 if(!token()||!ws||location.pathname==='/workspaces'||location.pathname==='/login'||paaSwaggerPolling||paaBellClearPending)return;
 paaSwaggerPolling=true;
 const sessionToken=token(),workspaceKey=sessionStorage.getItem('paa_workspace'),bellRevision=paaBellRevision;
 try{
  const container=document.getElementById('paa-sw-events');
  const bell=document.getElementById('paa-sw-bell-events');
  const teamId=Number(container?.dataset.teamId)||0;
  const [liveEvents,history,teamEvents]=await Promise.all([
   get('/swagger-monitor/events?grouped=1&live=1',{background:true}),
   get('/swagger-monitor/events?grouped=1&bell=1'+(bell?'&full=1':'&unread=1'),{background:true}).catch(()=>null),
   container?get('/swagger-monitor/events?grouped=1'+(teamId?'&teamId='+teamId:''),{background:true}).catch(()=>null):null,
  ]);
  if(token()!==sessionToken||sessionStorage.getItem('paa_workspace')!==workspaceKey||bellRevision!==paaBellRevision)return;
  const visible=arr(liveEvents);
  if(history!==null){
   paaSwaggerUnread=bell?arr(history).filter(e=>!e.read&&!e.bellDismissed).length:Number(history.unread)||0;
   paaSwaggerUpdateBadge();
   if(bell?.isConnected)paaRenderSwaggerNotificationTabs(bell,arr(history),true);
  }
  if(container?.isConnected&&teamEvents)paaRenderSwaggerNotificationTabs(container,arr(teamEvents));
  const news=visible.filter(e=>!e.read&&!e.bellDismissed);
  const shownKey=`paa_swagger_toasts:${user()?.id||''}`;
  const shown=new Set(JSON.parse(sessionStorage.getItem(shownKey)||'[]'));
  // Resolve the current status before filtering read or previously shown events.
  const latestStatus=new Map();
  for(const event of visible){
   if(!paaSwaggerAvailability(event))continue;
   const team=Number(event.sourceId)||Number(event.teamId), id=Number(event.id);
   if(id>(latestStatus.get(team)||0))latestStatus.set(team,id);
  }
  for(const toast of document.querySelectorAll('#paa-sw-neon-stack [data-status-team]')){
   const team=Number(toast.dataset.statusTeam);
   if((ws.mode==='team'&&team!==Number(ws.teamId)) ||
      latestStatus.get(Number(toast.dataset.statusSource)||team)!==Number(toast.dataset.eventId))toast.remove();
  }
  const next=news.filter(e=>!shown.has(Number(e.id)) &&
   (!paaSwaggerAvailability(e)||latestStatus.get(Number(e.sourceId)||Number(e.teamId))===Number(e.id)))
   .sort((a,b)=>Number(paaSwaggerIsOutage(b))-Number(paaSwaggerIsOutage(a)));
  next.slice(0,4).forEach(e=>{
   const id=Number(e.id);
   const outage=paaSwaggerIsOutage(e),recovered=paaSwaggerRecovered(e),availability=paaSwaggerAvailability(e);
   const node=document.createElement('div');
   node.className='paa-sw-neon-toast'+(outage?' paa-sw-outage':recovered?' paa-sw-recovered':'');
   node.dataset.eventId=String(id);
   if(availability){node.dataset.statusTeam=String(e.teamId);node.dataset.statusSource=String(e.sourceId)}
   node.setAttribute('role',outage?'alert':'status');
   const title=outage?paaSwaggerRedLight+paaSwaggerStatusTitle(e):recovered?paaSwaggerGreenLight+paaSwaggerStatusTitle(e):`✦ ${paaT("تغییر Swagger")}`;
   const details=availability?'':`${paaSwaggerEventCount(e)} · ${faDigits(e.affectedRuns)} ${paaT('تحلیل نیازمند بازبینی')}`;
   const action=availability?`paaSwaggerOpenOutage(${id},${Number(e.teamId)})`:`paaSwaggerEventDetail(${id})`;
   node.innerHTML=`<div class="paa-sw-toast-copy"><strong class="paa-sw-notice-title">${title}</strong>${details?`<span>${details}</span>`:""}${paaSwaggerTeamMeta(e)}</div><div class="paa-sw-toast-actions"><button type="button" class="btn small primary" onclick="${action}">${paaT(availability?'پایش تیم':'جزئیات')}</button><button type="button" class="icon-btn" title="${paaT("بستن اعلان")}" aria-label="${paaT("بستن اعلان")}" onclick="paaSwaggerDismissNotification(${id})">×</button></div>`;
   let stack=document.getElementById('paa-sw-neon-stack');
   if(!stack){stack=document.createElement('div');stack.id='paa-sw-neon-stack';document.body.appendChild(stack)}
   stack.appendChild(node);
   shown.add(id);
   // Expiry only hides the toast; the bell keeps the event and its unread state.
   setTimeout(()=>node.remove(),outage?20000:15000);
  });
  if(next.length)sessionStorage.setItem(shownKey,JSON.stringify([...shown].slice(-150)));
 }catch(e){/* preserve page on intermittent network failures */}
 finally{paaSwaggerPolling=false}
}
async function paaSwaggerDismissNotification(id){
 document.querySelectorAll(`.paa-sw-neon-toast[data-event-id="${Number(id)}"]`).forEach(n=>n.remove());
 await paaSwaggerMarkRead(id)
}
setInterval(()=>{if(!document.hidden)paaSwaggerPollNotifications()},12000);
setTimeout(paaSwaggerPollNotifications,1100);
document.addEventListener('visibilitychange',()=>{if(!document.hidden)paaSwaggerPollNotifications()});
window.addEventListener('online',()=>paaSwaggerPollNotifications());

// Download using the authenticated fetch header, never embedding the access
// token in a link/query parameter or storing a server credential in the DOM.
async function paaSwaggerDownload(path,filename){
 const url=new URL(API+path,location.origin);
 if(path.includes('/swagger-monitor/events/')&&document.getElementById('paaSwOpFilter')){
  for(const [key,val] of paaSwaggerFilters())if(val)url.searchParams.set(key,val);
 }
 await paaFileDownload(url,filename);
}
async function paaSwaggerDiscover(team,id){try{
 const response=await get(`/teams/${team}/swagger-monitor/${id}/discover`),groups=arr(response.groups);
 if(!groups.length){toast(paaT("گروه دیگری پیدا نشد؛ بررسی کن این آدرس واقعاً به Swagger UI یا OpenAPI مربوط باشد"),'error');return}
 modal(paaT("گروه‌های شناخته‌شده Swagger UI"),`<p>${paaT("از مسیر")} ${esc(response.discoveryURL)} · ${paaT("با انتخاب هر گروه، همان اتصال و تنظیمات TLS برای منبع جدید استفاده می‌شود.")}</p><div data-paa-paginate=".paa-sw-event-row" data-paa-page-always class="paa-sw-history">${groups.map((g,i)=>`<div class="paa-sw-event-row"><strong>${esc(g.name)}</strong><code dir="ltr">${esc(g.url)}</code><button class="btn small primary" onclick="paaSwaggerClone(${team},${id},${i})">${paaT("＋ افزودن این گروه")}</button></div>`).join('')}</div>`,true);
 window._paaSwaggerDiscovered=groups;
}catch(e){toast(paaT('کشف خودکار امکان‌پذیر نبود:')+' '+e.message,'error')}}
async function paaSwaggerClone(team,id,index){const entry=window._paaSwaggerDiscovered?.[index];if(!entry)return;try{
 await post(`/teams/${team}/swagger-monitor/${id}/clone`,{name:entry.name,url:entry.url});closeModal();toast(paaT("گروه جدید به منابع تیم اضافه شد"));go(`/swagger-monitor/${team}`);
}catch(e){toast(e.message,'error')}}

// Server-sent change notifications. Bearer token travels in a request header,
// never in query parameters. Six-second polling remains as recovery fallback.
let paaSwaggerStreamStarted=false;
async function paaSwaggerListenStream(){
 if(paaSwaggerStreamStarted||!token()||!paaWorkspace()||location.pathname==='/workspaces')return;
 paaSwaggerStreamStarted=true;
 try{
  const resp=await fetch('/api/swagger-monitor/stream',{headers:{Authorization:`Bearer ${token()}`}});
  if(!resp.ok||!resp.body)throw new Error('stream not available');
  const reader=resp.body.getReader(),decoder=new TextDecoder();let buffer='';
  while(token()){
   const {done,value}=await reader.read();if(done)break;
   buffer+=decoder.decode(value,{stream:true});const parts=buffer.split('\n\n');buffer=parts.pop()||'';
   for(const part of parts){if(part.includes('event: swagger'))await paaSwaggerPollNotifications()}
  }
 }catch(_){/* polling is the fallback */}
 finally{paaSwaggerStreamStarted=false}
}
// SSE is disabled in stability mode to avoid idle HTTP connections and redundant work.
// Notifications use one bounded poll per active tab.
