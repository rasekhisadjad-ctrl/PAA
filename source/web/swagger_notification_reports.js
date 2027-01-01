// Both surfaces use the same categories and independent tab state.
const paaSwaggerNotificationKinds = [
 ['availability','اعلان‌های دسترسی سوئگر'],
 ['changes','اعلان‌های تغییرات سوئگر'],
];

function paaSwaggerNotificationTabs(surface, teamId=0) {
 const kinds=surface==="bell"?[...paaSwaggerNotificationKinds,["meeting",paaLocalized("پیام‌های جلسه","Meeting messages")]]:paaSwaggerNotificationKinds;
 const tabs = kinds.map(([kind,label],index) =>
  `<button type="button" class="btn ghost" role="tab" data-kind="${kind}" id="${surface}-${kind}-tab" aria-controls="${surface}-${kind}-panel" aria-selected="${index===0}" tabindex="${index===0?0:-1}">${paaT(label)}</button>`).join('');
 const panels = kinds.map(([kind],index) =>
  `<div role="tabpanel" id="${surface}-${kind}-panel" aria-labelledby="${surface}-${kind}-tab" ${index?'hidden':''}>
    ${surface==='monitor'? `<div class="paa-sw-report-actions"><button class="btn paa-sw-report-button" type="button" onclick="paaOpenSwaggerReport('${kind}',${teamId})">${paaT('گزارش‌گیری')}</button></div>`:''}
    ${surface==='bell'&&kind!=='meeting'?`<div class="paa-sw-bell-actions"><button class="btn small ghost" type="button" data-clear-swagger="${kind}" onclick="paaClearSwaggerBell(this)" disabled><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13M10 11v5m4-5v5"/></svg><span>${paaT(kind==='availability'?'پاک‌کردن اعلان‌های دسترسی':'پاک‌کردن اعلان‌های تغییرات')}</span></button></div>`:''}
    <div data-swagger-items="${kind}"><span class="paa-sw-muted">${paaT('در حال دریافت اعلان‌ها…')}</span></div>
   </div>`).join('');
 return `<div class="paa-sw-notification-tabs"><div role="tablist" aria-label="${paaT('اعلان‌های Swagger')}" onclick="paaSelectSwaggerNotificationTab(event)" onkeydown="paaSelectSwaggerNotificationTab(event)">${tabs}</div>${panels}</div>`;
}

function paaSelectSwaggerNotificationTab(event) {
 const tab = event.target.closest('[role="tab"]');
 if (!tab) return;
 const tabs = [...event.currentTarget.querySelectorAll('[role="tab"]')];
 let next = tab;
 if (event.type==='keydown') {
  const step = (event.key==='ArrowRight'?1:-1)*(paaAppearance.english?1:-1);
  if (event.key==='Home') next=tabs[0];
  else if (event.key==='End') next=tabs.at(-1);
  else if (['ArrowLeft','ArrowRight'].includes(event.key)) next=tabs[(tabs.indexOf(tab)+step+tabs.length)%tabs.length];
  else return;
  event.preventDefault();
 }
 for (const button of tabs) {
  const selected = button===next;
  button.setAttribute('aria-selected',String(selected));
  button.tabIndex = selected?0:-1;
  document.getElementById(button.getAttribute('aria-controls')).hidden = !selected;
 }
 if(next.dataset.kind==="meeting")void meetingStudio.inbox(document.getElementById(next.getAttribute("aria-controls")));
 next.focus();
}

const paaSwaggerTabEvents=new WeakMap();
function paaRenderSwaggerNotificationTabs(container,events,replace=false) {
 if(!container)return;
 const history=replace?new Map():paaSwaggerTabEvents.get(container)||new Map();
 for(const entry of events)history.set(Number(entry.id),entry);
 paaSwaggerTabEvents.set(container,history);
 const sorted=[...history.values()].sort((a,b)=>Number(b.id)-Number(a.id));
 for (const [kind] of paaSwaggerNotificationKinds) {
  const pane = container.querySelector(`[data-swagger-items="${kind}"]`);
  const clear = container.querySelector(`[data-clear-swagger="${kind}"]`);
  const items = sorted.filter(e=>paaSwaggerAvailability(e)===(kind==='availability')&&(!clear||!e.bellDismissed));
  if(clear)clear.disabled=!items.length||paaBellClearPending;
  const signature = items.map(e=>`${e.id}:${Number(!!e.read)}`).join(',');
  if(pane.dataset.events===signature) continue;
  const oldList=pane.querySelector('.paa-sw-history');
  const currentPage=oldList?paaListPagers.get(oldList)?.page||0:0;
  pane.innerHTML = paaSwaggerNotificationHTML(items);
  const list=pane.querySelector('.paa-sw-history');
  if(list)paaMountRecordList(list,currentPage);
  pane.dataset.events = signature;
 }
}

function paaSwaggerDateInput(date) {
 return [date.getFullYear(),String(date.getMonth()+1).padStart(2,'0'),String(date.getDate()).padStart(2,'0')].join('-');
}

function paaOpenSwaggerReport(kind,teamId) {
 const allTeams = arr(window._paaSwaggerTeamList);
 const teams = teamId?allTeams.filter(t=>Number(t.id)===teamId):allTeams;
 const end = new Date();
 const start = new Date(end.getFullYear(),end.getMonth(),end.getDate()-6);
 const [,title] = paaSwaggerNotificationKinds.find(item=>item[0]===kind);
 modal(paaT(title)+' · '+paaT('گزارش‌گیری'),`<form class="paa-sw-report-form" onsubmit="paaRunSwaggerReport(event,'${kind}')">
  <label>${paaT('تیم')}<select name="team" required onchange="paaUpdateSwaggerReportSources(this.form)"><option value="">${paaT('انتخاب تیم')}</option>${teams.map(t=>`<option value="${Number(t.id)}" ${Number(t.id)===teamId||teams.length===1?'selected':''}>${esc(paaTeamLabel(t))}</option>`).join('')}</select></label>
  <label>${paaT('منبع Swagger')}<select name="source"></select></label>
  <label>${paaT('از تاریخ')}<input type="date" name="from" value="${paaSwaggerDateInput(start)}" max="${paaSwaggerDateInput(end)}" required></label>
  <label>${paaT('تا تاریخ')}<input type="date" name="to" value="${paaSwaggerDateInput(end)}" max="${paaSwaggerDateInput(end)}" required></label>
  <button type="submit" class="btn paa-sw-report-button">${paaT('نمایش گزارش')}</button>
 </form><div id="paa-sw-report-result" aria-live="polite"></div>`,true);
 const form = document.querySelector('.paa-sw-report-form');
 paaUpdateSwaggerReportSources(form);
 form.elements.team.focus();
}

function paaUpdateSwaggerReportSources(form) {
 const teamId = Number(form.elements.team.value);
 const sources = paaSwaggerSources.filter(s=>Number(s.teamId)===teamId);
 form.elements.source.innerHTML = `<option value="">${paaT('همهٔ منابع تیم')}</option>`+
  sources.map(s=>`<option value="${Number(s.id)}">${esc(s.name)}</option>`).join('');
}

function paaSwaggerDuration(seconds) {
 const hours = Math.floor(seconds/3600);
 const minutes = Math.floor(seconds/60)%60;
 const remainder = seconds%60;
 return [hours,minutes,remainder].map(n=>String(n).padStart(2,'0')).join(':');
}

async function paaRunSwaggerReport(event,kind) {
 event.preventDefault();
 const form = event.currentTarget;
 const target = document.getElementById('paa-sw-report-result');
 const button = form.querySelector('[type="submit"]');
 const date = value=>new Date(value+'T00:00:00');
 const from = date(form.elements.from.value);
 const to = date(form.elements.to.value);
 to.setDate(to.getDate()+1);
 if (!(to>from)) {
  target.textContent = paaT('بازهٔ زمانی معتبر نیست.');
  return;
 }
 const query = new URLSearchParams({kind,teamId:form.elements.team.value,from:from.toISOString(),to:to.toISOString()});
 if (form.elements.source.value) query.set('sourceId',form.elements.source.value);
 button.disabled=true;
 target.textContent=paaT('در حال دریافت گزارش…');
 try {
  const report = await get('/swagger-monitor/reports?'+query);
  const availability = kind==='availability';
  const labels = availability?['قطعی‌های آغازشده','بازگشت‌های ثبت‌شده','مدت قطعی (ساعت:دقیقه:ثانیه)','وضعیت در پایان بازه']:['به‌روزرسانی‌های تأییدشده','مقایسه‌های نیازمند بررسی'];
  const rows = arr(report.sources).map(s=>`<tr><th scope="row"><bdi>${esc(s.name)}</bdi></th>${
    availability?`<td>${faDigits(s.outages)}</td><td>${faDigits(s.restorations)}</td><td><bdi dir="ltr">${faDigits(paaSwaggerDuration(s.seconds))}</bdi></td><td>${s.unresolved?paaT('بازگشت تا پایان بازه ثبت نشد'):'—'}</td>`:
    `<td>${faDigits(s.updates)}</td><td>${faDigits(s.limited)}</td>`
   }</tr>`).join('');
  target.innerHTML=`<p class="paa-sw-muted"><bdi>${paaDate(report.from)}</bdi> – <bdi>${paaDate(report.to)}</bdi></p>`+(rows?
   `<div class="table-wrap"><table><thead><tr><th>${paaT('منبع Swagger')}</th>${labels.map(l=>`<th scope="col">${paaT(l)}</th>`).join('')}</tr></thead><tbody>${rows}</tbody></table></div>
    <p class="paa-sw-muted">${paaT(availability?'مدت براساس زمان ثبت وضعیت در پایش محاسبه می‌شود. برای منابع متوقف یا حذف‌شده، مدت قطعیِ بدون بازگشت ثبت‌شده محاسبه نمی‌شود.':'دریافت اولیه و بررسی‌های بدون تغییر در تعداد به‌روزرسانی محاسبه نمی‌شوند.')}</p>`:
   `<p class="empty small">${paaT('منبعی برای گزارش وجود ندارد.')}</p>`);
 } catch (error) {
  target.textContent=error.message;
 } finally {
  button.disabled=false;
 }
}

let paaBellClearPending=false;
let paaBellRevision=0;
async function paaClearSwaggerBell(button) {
 const host=button.closest('#paa-sw-bell-events');
 const kind=button.dataset.clearSwagger;
 if(!host||paaBellClearPending)return;
 const events=[...(paaSwaggerTabEvents.get(host)?.values()||[])];
 const items=events.filter(e=>!e.bellDismissed&&paaSwaggerAvailability(e)===(kind==='availability'));
 const throughId=items.reduce((last,e)=>Math.max(last,Number(e.id)),0);
 if(!throughId)return;
 const workspace=sessionStorage.getItem('paa_workspace'), session=token();
 paaBellClearPending=true;
 paaBellRevision++;
 paaRenderSwaggerNotificationTabs(host,[]);
 try {
  const result=await post('/swagger-monitor/notifications/clear',{kind,throughId});
  if(token()!==session||sessionStorage.getItem('paa_workspace')!==workspace)return;
  const cleared=items.filter(e=>Number(e.id)<=Number(result.throughId));
  paaRenderSwaggerNotificationTabs(host,cleared.map(e=>({...e,bellDismissed:true})));
  const clearedIds=new Set(cleared.map(e=>Number(e.id)));
  for(const notice of document.querySelectorAll('#paa-sw-neon-stack [data-event-id]')){
   if(clearedIds.has(Number(notice.dataset.eventId)))notice.remove();
  }
  paaSwaggerUnread=Number(result.unread)||0;
  paaSwaggerUpdateBadge();
 }catch(error){toast(error.message,'error')}
 finally {
  paaBellClearPending=false;
  if(host.isConnected)paaRenderSwaggerNotificationTabs(host,[]);
  if(host.isConnected&&document.activeElement===document.body){
   host.querySelector('[aria-selected="true"]')?.focus();
  }
 }
}
