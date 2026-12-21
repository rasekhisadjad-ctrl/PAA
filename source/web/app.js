const API='/api';
const $=s=>document.querySelector(s);const esc=s=>String(s??'').replace(/[&<>"']/g,m=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[m]));
function arr(v){return Array.isArray(v)?v:[]} function obj(v){return v&&typeof v==='object'&&!Array.isArray(v)?v:{}}
const faDigits=v=>paaAppearance.english?String(v??''):String(v??'').replace(/\d/g,d=>'۰۱۲۳۴۵۶۷۸۹'[d]).replace(/%/g,'٪');
function applyPersianNumerals(root=document){if(!root||paaAppearance.english)return;const skip=new Set(['SCRIPT','STYLE','TEXTAREA']);const walker=document.createTreeWalker(root,NodeFilter.SHOW_TEXT);let n;while((n=walker.nextNode())){const p=n.parentElement;if(!p||skip.has(p.tagName))continue;if(p.closest('code, pre, option, [dir=ltr]'))continue;const t=n.nodeValue;if(/\d/.test(t))n.nodeValue=faDigits(t);}root.querySelectorAll?.('[placeholder]').forEach(el=>{const p=el.getAttribute('placeholder');if(p&&/\d/.test(p))el.setAttribute('placeholder',faDigits(p))})}
function bidiError(value){return `<bdi dir="auto">${esc(value)}</bdi>`}
const icon=(name)=>`<span class="nav-icon">${({dash:'⌂',teams:'▦',settings:'⚙',spark:'✦',logout:'↪',plus:'＋',upload:'⇧',folder:'▰',file:'▤',check:'✓',history:'↻',search:'⌕',bell:'◌',play:'▶',ai:'✦',review:'!',doc:'▤',map:'↔',network:'⌘',alert:'!',eye:'◉',user:'●'}[name]||'•')}</span>`;
function token(){return localStorage.getItem('paa_token')||''}function user(){try{return JSON.parse(localStorage.getItem('paa_user')||'null')}catch{return null}}
function setSession(t,u){document.getElementById('paa-sw-neon-stack')?.remove();sessionStorage.removeItem('paa_workspace');localStorage.setItem('paa_token',t);localStorage.setItem('paa_user',JSON.stringify(u))}function clearSession(){paaResetProfilePhoto();const prefs=['paa.theme','paa.locale'].map(key=>[key,localStorage.getItem(key)]);localStorage.clear();for(const [key,value] of prefs)if(value!==null)localStorage.setItem(key,value);sessionStorage.removeItem('paa_workspace');document.getElementById('paa-sw-neon-stack')?.remove()}
let paaForegroundRequests=0,paaWaitTimer=null,paaWaitClock=null;
function paaBeginWait(message){
 const panel=document.getElementById('paa-request-wait');
 if(!panel)return ()=>{};
 const label=document.getElementById('paa-request-wait-label');
 if(label&&(message||paaForegroundRequests===0))label.textContent=paaT(message||'در حال پردازش درخواست');
 if(++paaForegroundRequests===1){
  const started=performance.now();
  paaWaitTimer=setTimeout(()=>{
   const line=document.createElement('progress'),elapsed=document.createElement('bdi');
   line.setAttribute('aria-label',label?.textContent||'');
   panel.append(line,elapsed);panel.hidden=false;
   const tick=()=>elapsed.textContent=faDigits(Math.floor((performance.now()-started)/1000))+paaLocalized(' ثانیه',' s');
   tick();paaWaitClock=setInterval(tick,1000);
  },140);
 }
 let done=false;
 return ()=>{
  if(done)return;done=true;
  if(--paaForegroundRequests===0){clearTimeout(paaWaitTimer);clearInterval(paaWaitClock);panel.querySelectorAll("progress,bdi").forEach(n=>n.remove());panel.hidden=true}
 };
}
async function request(path,opts={}){
 const {background=false,waitMessage,...fetchOptions}=opts;
 const end=background?()=>{}:paaBeginWait(waitMessage);
 try{
  const h={...(fetchOptions.headers||{})};
  if(!(fetchOptions.body instanceof FormData))h['Content-Type']='application/json';
  if(token()&&!['/auth/login','/auth/register','/auth/legacy-reset','/auth/local-recovery'].includes(path))h.Authorization=`Bearer ${token()}`;
  const transport=fetchOptions.body instanceof FormData&&typeof paaTransfers!=='undefined'?paaTransfers.transfer:fetch;
  const r=await transport(API+path,{signal:AbortSignal.timeout(120000),...fetchOptions,headers:h});
  const ct=r.headers.get('content-type')||'';
  const d=ct.includes('json')?await r.json().catch(error=>{if(r.ok)throw error;return null}):await r.text();
  if(!r.ok){
   const err=new Error(paaResponseMessage(ct.includes('json')?d:null,'خطا در پردازش درخواست. دوباره تلاش کنید.',r.status));
   err.status=r.status;err.data=d;
   throw err;
  }
  return d;
 }catch(e){
  if(e.name==='TimeoutError')throw new Error(paaT('مهلت پاسخ سامانه تمام شد. دوباره تلاش کنید.'));
  if(e instanceof TypeError)throw new Error(paaT('ارتباط با سامانه برقرار نشد. اتصال را بررسی و دوباره تلاش کنید.'));
  throw e;
 }finally{end()}
}
const get=(p,options={})=>request(p,{signal:AbortSignal.timeout(15000),...options}),post=(p,b,options={})=>request(p,{method:'POST',body:b===undefined?undefined:JSON.stringify(b),...options}),patch=(p,b)=>request(p,{method:'PATCH',body:JSON.stringify(b)}),del=p=>request(p,{method:'DELETE'});
async function upload(path,file,fields={}){const fd=new FormData();Object.entries(fields).forEach(([k,v])=>fd.append(k,v));fd.append('file',file);return request(path,{method:'POST',body:fd})}
function paaShowError(message){
 let dialog=$('#paa-error-dialog');
 if(!dialog){
  dialog=document.createElement('dialog');
  dialog.id='paa-error-dialog';
  dialog.className='modal paa-error-dialog';
  dialog.setAttribute('aria-labelledby','paa-error-title');
  dialog.setAttribute('aria-describedby','paa-error-message');
  dialog.innerHTML='<header class="modal-head"><h3 id="paa-error-title"></h3><form method="dialog"><button class="icon-btn" type="submit" autofocus>×</button></form></header><p id="paa-error-message"></p>';
  document.body.append(dialog);
 }
 dialog.dir=paaAppearance.english?'ltr':'rtl';
 dialog.querySelector('h3').textContent=paaLocalized('خطا','Error');
 dialog.querySelector('button').setAttribute('aria-label',paaLocalized('بستن پیام خطا','Close error message'));
 dialog.querySelector('p').textContent=faDigits(paaReadableError(message,'خطا در پردازش درخواست. دوباره تلاش کنید.',400));
 if(!dialog.open)dialog.showModal();
}
document.addEventListener('invalid', event=>{
 event.preventDefault();
 if($('#paa-error-dialog')?.open)return;
 const invalid=event.target.validity;
 const message=invalid?.valueMissing
  ? paaLocalized('فیلدهای الزامی را تکمیل کنید.','Complete the required fields.')
  : paaLocalized('مقدار واردشده با قالب مورد انتظار فیلد مطابقت ندارد.','An entered value does not match the expected format.');
 paaShowError(message);
},true);
function toast(msg,type='success'){if(type==='error'){paaShowError(msg);return}const id='t'+Date.now();$('#toasts').insertAdjacentHTML('beforeend',`<div id="${id}" class="toast ${type}"><span>${type==='success'?'✓':'!'}</span><span dir="auto">${faDigits(esc(paaT(msg)))}</span><button onclick="document.getElementById('${id}').remove()">×</button></div>`);setTimeout(()=>document.getElementById(id)?.remove(),3600)}
function go(path){if(location.pathname+location.search===path&&document.body.classList.contains('paa-route-pending'))return;document.body.classList.add('paa-route-pending');if(path==='/login'||path==='/workspaces'){if(typeof paaSwaggerResetBadge==='function')paaSwaggerResetBadge();document.getElementById('paa-sw-neon-stack')?.remove()}const here=location.pathname+location.search;if(here!==path)history.pushState({paaBack:here},'',path);return render()}window.addEventListener('popstate',render);document.addEventListener('click',e=>{const a=e.target.closest('a[data-nav]');if(a){e.preventDefault();go(a.getAttribute('href'))}})
function paaBackPage(){
 const previous=history.state?.paaBack;
 if(previous&&previous!=='/login'&&previous!=='/workspaces')history.back();
 else go('/');
}
function modal(title,body,wide=false){$('#overlay').innerHTML=`<div class="modal-backdrop"><div class="modal ${wide?'wide':''}"><div class="modal-head"><h3>${paaT(title)}</h3><button class="icon-btn" onclick="closeModal()">×</button></div><div class="modal-body">${body}</div></div></div>`;applyPersianNumerals($('#overlay'))}function closeModal(){$('#overlay').innerHTML=''}
function sidebarDestination(path) {
 const direct = ['/', '/meetings', '/teams', '/swagger-monitor', '/swagger-monitor/teams', '/swagger-compare', '/database', '/database/backups', '/workspaces', '/settings', '/users'];
 if (direct.includes(path)) return path;
 if (path === '/runs' || path === '/businesses' || /^\/analysis\/\d+$/.test(path)) return '/';
 if (/^\/(?:teams|business)\/\d+$/.test(path)) return '/teams';
 if (/^\/swagger-monitor\/\d+$/.test(path)) return '/swagger-monitor';
 return null;
}
function shell(content) {
 const u = user();
 const current = sidebarDestination(location.pathname);
 const link = (href, symbol, title) => `<a data-nav href="${href}"${current === href ? ' class="active" aria-current="page"' : ''}>${icon(symbol)}${paaT(title)}</a>`;
 const group = (prefix, symbol, title, links) => `<details class="nav-studio-group"${current === prefix || current?.startsWith(prefix + '/') || (prefix === '/swagger-monitor' && current === '/swagger-compare') ? ' open' : ''}><summary class="nav-studio-parent">${icon(symbol)}${paaT(title)}<span class="nav-studio-arrow">⌄</span></summary><div class="nav-studio-children">${links.join('')}</div></details>`;
 return `<div class="app-shell"><aside class="sidebar"><div class="brand"><div class="brand-mark paa-brand-mark">✦</div><div><b>${paaT("دستیار تحلیل محصول")}</b><small>Product Analysis Agent</small></div></div><nav>
 ${link('/', 'dash', 'داشبورد')}
 ${link('/teams', 'teams', 'تیم‌ها و بیزنس‌ها')}
 ${group('/swagger-monitor', 'file', 'مدیریت Swagger', [link('/swagger-monitor', 'history', 'پایش و تاریخچه'), link('/swagger-monitor/teams', 'teams', 'Swagger تیم‌ها'), link('/swagger-compare','file','مقایسه Swagger')])}
 ${link('/meetings','network','اتاق جلسات هوشمند')}
 ${link('/database', 'file', 'کاوشگر پایگاه داده')}
 ${link('/workspaces', 'user', 'تغییر فضای کاری')}
 ${link('/settings', 'settings', 'تنظیمات هوش مصنوعی')}
 ${u?.role === 'ADMIN' ? link('/users', 'teams', 'مدیریت کاربران') : ''}
 ${link('/database/backups', 'history', 'مرکز پشتیبان‌گیری')}
</nav><div class="sidebar-foot paa-account-footer"><div class="user-chip">${paaProfileControl(u)}<div><b title="${esc(u?.fullName||'')}">${esc(u?.fullName||'')}</b><small>${esc(u?.role||'')}</small></div></div><button type="button" class="logout paa-power" onclick="logout()" title="${esc(paaT('خروج'))}" aria-label="${esc(paaT('خروج'))}"><svg viewBox="0 0 24 24" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round"><path class="paa-power-neon-ring" d="M7 5.5a8 8 0 1 0 10 0"/><path class="paa-power-dotin-ring" d="M5.7 6.8A8 8 0 1 0 19.8 14M18.6 7.1a8 8 0 0 1 1.3 3.5"/><path class="paa-power-stem" d="M12 2.5v9"/></svg></button></div></aside><main class="main"><header class="topbar"><div class="crumb">${paaT("فضای کاری ‹ دستیار تحلیل")}</div><div class="top-actions"><button type="button" class="icon-btn" id="mt-daily" onclick="paaMeetings.daily(this)" title="${paaT('دیلی • گزارش دیروز همهٔ تیم‌های مجاز با مدل جلسه')}" aria-label="${paaT('شروع دیلی')}"><svg width="23" height="23" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><rect x="3" y="5" width="18" height="16" rx="4"/><path d="M7 3v4m10-4v4M3 10h18M7 16h1l2-3 3 5 2-3h2"/></svg></button><button type="button" class="icon-btn" id="mt-launch" title="${paaT('اتاق جلسات هوشمند')} (Ctrl+Alt+M)" aria-label="${paaT('اتاق جلسات هوشمند')}" aria-keyshortcuts="Control+Alt+M" onclick="paaMeetings.launch()">${typeof meetingTools==="undefined"?icon("network"):meetingTools.mark()}</button>${location.pathname==='/settings'&&typeof paaAssistant!=='undefined'&&paaAssistant.settingsReturn?("<button type=\"button\" class=\"icon-btn\" title=\"" + paaT("بازگشت به دستیار کاری") + "\" aria-label=\"" + paaT("بازگشت به دستیار کاری") + "\" onclick=\"asReturnFromSettings()\">×</button>"):location.pathname!=='/'?("<button type=\"button\" class=\"btn ghost\" onclick=\"paaBackPage()\">" + paaT("بازگشت") + "</button>"):''}<button type="button" class="search ux-search-btn" title="${paaT("جستجو (Ctrl+K)")}" onclick="openSystemSearch()">${icon('search')}<span>${paaT("جست‌وجو در سامانه")}</span><kbd>Ctrl K</kbd></button><button type="button" class="icon-btn paa-notification-button" title="${paaT("مرکز اعلان‌ها")}" aria-label="${paaT("مرکز اعلان‌ها")}" onclick="openNotifications()"><svg width="19" height="19" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" aria-hidden="true"><path d="M18 8a6 6 0 0 0-12 0c0 7-3 7-3 9h18c0-2-3-2-3-9M10 21h4" stroke-linecap="round" stroke-linejoin="round"/></svg><span class="paa-notification-count" hidden></span></button></div></header><div class="content">${content}</div></main></div>`}
function logout(){if(token())post('/auth/logout',{}).catch(()=>{});clearSession();go('/login')}
function pageHead(eyebrow,title,desc,action=''){return `<section class="page-head"><div><span class="eyebrow">${paaT(eyebrow)}</span><h1>${paaT(title)}</h1>${desc?`<p>${desc}</p>`:''}</div>${action}</section>`}
function renderAnalysisNotices(list,failed=false){
 const all=arr(list).filter(Boolean);if(!all.length)return'';
 const cards=new Map();for(const raw of all){const issue=paaIssueInfo(raw,'',!failed);const k=issue.code+'|'+issue.title;
  if(!cards.has(k))cards.set(k,{...issue,count:0,samples:[]});const c=cards.get(k);c.count++;c.samples.push(issue.technical)}
 const badge=failed?'analysis-issue-bad':'analysis-issue-warn';
 return `<details class="analysis-notices analysis-notices-collapse ${badge}" ${failed?'open':''}><summary class="analysis-notices-trigger"><span class="analysis-notices-trigger-main"><span class="analysis-notices-eyebrow">${paaT("گزارش وضعیت تحلیل")}</span><strong>${paaT(failed?'تحلیل ناموفق بود':'تحلیل با محدودیت شواهد تکمیل شده است')}</strong><small>${failed?esc(cards.values().next().value.title):paaT("جزئیات خطاها و راهکارهای بررسی با انتخاب این بخش نمایش داده می‌شوند.")}</small></span><span class="analysis-notices-trigger-end"><span class="analysis-notices-count">${all.length.toLocaleString(paaAppearance.english?'en-GB':'fa-IR')} ${paaT('رخداد')}</span><span class="analysis-notices-chevron" aria-hidden="true">⌄</span></span></summary>
 <div class="analysis-notices-content"><p class="analysis-notices-intro">${paaT("نتایج معتبرِ مراحل تکمیل‌شده حفظ می‌شوند. جزئیات فنی با بازکردن هر رخداد قابل مشاهده است.")}</p><div class="analysis-notices-grid">${[...cards.values()].map(c=>`<article class="analysis-notice-item"><div class="analysis-notice-head"><strong>${bidiError(c.title)}</strong><span class="analysis-notice-code" dir="ltr">${esc(c.code)}</span></div><p>${bidiError(c.detail)}</p><p class="analysis-notice-action">${bidiError(c.action)}</p>${c.count>1?`<small>${c.count.toLocaleString(paaAppearance.english?'en-GB':'fa-IR')} ${paaT('رخداد با علت مشترک')}</small>`:''}<details><summary>${paaT("مشاهده جزئیات فنی (")}${c.count.toLocaleString(paaAppearance.english?'en-GB':'fa-IR')})</summary><div class="analysis-notice-technical">${[...new Set(c.samples)].map(x=>`<p dir="ltr"><code>${esc(x)}</code></p>`).join('')}</div></details></article>`).join('')}</div></div></details>`
}
function paaAIDisplay(run, detailed=false){
 const history=arr(run.aiModelHistory),last=history.length?history[history.length-1]:null;
 const provider=run.aiProvider||last?.provider||'',model=run.aiModel||last?.model||'',label=run.aiLabel||last?.label||provider;
 const kind=paaT(run.aiMode==='ENTERPRISE_CHAT'||provider==='DOTIN_ENTERPRISE'?'سازمانی':'غیرسازمانی');
 const title=provider?`${kind} · ${paaProviderOption({provider,label})}`:paaT('ارائه‌دهنده ثبت نشده');
 const active=`<span class="paa-ai-tag" title="${esc(provider||'نامشخص')} · ${esc(model||paaT('بدون شناسه مدل'))}">${esc(title)} <span dir="ltr">${esc(model||paaT('مدل نامشخص'))}</span></span>`;
 if(!detailed)return active+(history.length>1?("<span class=\"paa-ai-mixed\">" + paaT("ترکیبی") + "</span>"):'');
 const lines=history.length?history.map((h,i)=>`<div class="paa-ai-model-row"><span>${(i+1).toLocaleString(paaAppearance.english?'en-GB':'fa-IR')}. ${esc(paaT(h.reason==='PROVIDER_SWITCH'?'تغییر ارائه‌دهنده':h.reason==='LEGACY_INFERRED'?'بازسازی از تنظیمات فعلی؛ مدل تاریخی قابل تأیید نیست':'اتصال تحلیل'))}</span><strong>${esc(paaProviderOption(h))} · <code dir="ltr">${esc(h.model||'نامشخص')}</code></strong><small>${h.at?new Date(h.at).toLocaleString(paaAppearance.english?'en-GB':'fa-IR'):''}</small></div>`).join(''):("<p class=\"paa-ai-legacy\">" + paaT("اطلاعات مدل برای این تحلیل قدیمی ثبت نشده و با قطعیت قابل بازیابی نیست.") + "</p>");
 return `<section class="panel paa-ai-provenance"><div class="panel-head"><div><h2>${paaT("مدل و ارائه‌دهنده هوش مصنوعی")}</h2><p>${paaT("مدل‌های به‌کاررفته در همین اجرا؛ تعویض AI به معنی ایجاد تحلیل مستقل نیست.")}</p></div>${active}</div>${lines}</section>`;
}
function labelStatus(s){return paaT(({QUEUED:'در صف',RUNNING:'در حال تحلیل',NEEDS_REVIEW:'نیازمند بررسی',COMPLETED:'تکمیل‌شده',FAILED:'ناموفق',NEEDS_AI:'نیازمند اتصال AI',PARTIAL:'تکمیل با محدودیت',AI_INTERRUPTED:'تحلیل AI ناتمام',SUPERSEDED:'ادامه‌یافته در اجرای دیگر',PAUSED:'متوقف‌شده',CANCELLED:'لغوشده'}[s]||s))}
function authPage(){return `<div class="auth-page">${paaAppearanceControls()}<div class="auth-visual"><div class="visual-orb one"></div><div class="visual-orb two"></div><div class="auth-copy minimal"><div class="auth-analysis-ambient" aria-hidden="true"><div class="auth-flow-ring"><span>API</span><span>AI</span><span>DOC</span><i class="auth-dotin-mark"></i></div><div class="auth-flow-track"><i></i></div></div><div class="brand big"><div class="brand-mark">✦</div><div><b>${paaT("دستیار تحلیل محصول")}</b><small>Product Analysis Assistant</small></div></div></div></div><div class="auth-form-wrap"><form class="auth-card" id="authForm"><div class="auth-head"><h2 id="authTitle">${paaT("ورود به سامانه")}</h2><p id="authSub">${paaT("برای ادامه وارد فضای کاری شوید.")}</p></div><div id="persianRegistrationNames" class="form-grid hidden"><label>${paaLocalized("نام","First name")}<input id="firstNameFa" dir="rtl" lang="fa" autocomplete="given-name"></label><label>${paaLocalized("نام خانوادگی","Last name")}<input id="lastNameFa" dir="rtl" lang="fa" autocomplete="family-name"></label></div><label>${paaT("ایمیل")}<input id="email" type="email" dir="ltr" placeholder="name@example.com" required></label><label>${paaT("رمز عبور")}<input id="password" type="password" placeholder="${paaT("حداقل ۸ کاراکتر")}" required></label><div id="authError"></div><button class="btn primary block" id="authSubmit">${paaT("ورود ←")}</button><button type="button" class="link-btn auth-recovery-link" onclick="openLocalRecovery()">${paaT("رمز عبور را فراموش کرده‌ام")}</button><div class="auth-switch"><span id="switchText">${paaT("حساب ندارید؟")}</span> <button type="button" id="switchMode">${paaT("ثبت‌نام")}</button></div></form></div></div>`}
let authMode='login';function bindAuth(){authMode='login';paaBindAppearanceControls();$('#switchMode').onclick=()=>{authMode=authMode==='login'?'register':'login';$('#persianRegistrationNames').classList.toggle('hidden',authMode==='login');$('#firstNameFa').required=authMode==='register';$('#lastNameFa').required=authMode==='register';$('#authTitle').textContent=authMode==='login'?paaT("ورود به سامانه"):paaT("ایجاد حساب کاربری");$('#authSub').textContent=authMode==='login'?paaT("برای ادامه وارد فضای کاری شوید."):'';$('#authSubmit').textContent=authMode==='login'?paaT("ورود ←"):paaT("ایجاد حساب ←");$('#switchText').textContent=authMode==='login'?paaT("حساب ندارید؟"):paaT("قبلاً حساب ساخته‌اید؟");$('#switchMode').textContent=authMode==='login'?paaT("ثبت‌نام"):paaT("ورود")};$('#authForm').onsubmit=async e=>{e.preventDefault();$('#authError').innerHTML='';clearSession();try{const body=authMode==='login'?{email:$('#email').value,password:$('#password').value,renewRecoveryCode:window.paaRenewRecoveryCode===true}:{email:$('#email').value,first_name_fa:$('#firstNameFa').value.trim(),last_name_fa:$('#lastNameFa').value.trim(),password:$('#password').value};const d=await post('/auth/'+authMode,body);setSession(d.token,d.user);window.paaRenewRecoveryCode=false;if(d.recoveryCode)showRecoveryCode(d.recoveryCode);else go('/workspaces')}catch(err){if(err.status===428&&err.data?.code==='LEGACY_PASSWORD_RESET_REQUIRED'){window._legacyEmail=$('#email').value;$('#authError').innerHTML=`<div class="error-box">${esc(err.message)}<button type="button" class="link-btn" onclick="openLegacyReset()">${paaT("بازنشانی رمز حساب قدیمی")}</button></div>`}else{paaShowError(err.message)}}}}

function showRecoveryCode(code) {
 modal(paaT("کد بازیابی حساب"),`<p>${paaT("این کد یک‌بارمصرف را در جای امن نگه دارید. اگر رمز را فراموش کنید، با این کد می‌توانید رمز جدید بگذارید.")}</p><label>${paaT("کد بازیابی")}<input id="paaRecoveryIssued" dir="ltr" readonly value="${esc(code)}"></label><div class="modal-actions"><button type="button" id="paaRecoveryCopy" class="btn ghost">${paaT("رونوشت کد")}</button><button id="paaRecoveryContinue" class="btn primary" type="button">${paaT("ادامه به فضای کاری")}</button></div><p id="paaRecoveryCopied" role="status"></p>`);
 const proceed=()=>{closeModal();go('/workspaces');};
 $('#paaRecoveryContinue').onclick=proceed;
 $('#overlay .modal-head button').onclick=proceed;
 $('#paaRecoveryCopy').onclick=async()=>{
  const field=$('#paaRecoveryIssued');
  try {await navigator.clipboard.writeText(field.value);$('#paaRecoveryCopied').textContent=paaT("کد رونوشت شد");}
  catch(_) {field.focus();field.select();}
 };
}
function openLegacyReset(){openLocalRecovery(window._legacyEmail||'');}
function submitLegacyReset(){return localRecover();}
function openLocalRecovery(value){
 const email=typeof value==='string'?value:($('#email')?.value||'');
 modal(paaT("بازیابی رمز عبور"),`<form id="passwordResetForm"><label>${paaT("ایمیل ثبت‌شده")}<input id="recoverEmail" type="email" dir="ltr" autocomplete="email" value="${esc(email)}" required></label><label>${paaT("کد بازیابی آفلاین")}<input id="recoverCode" type="password" maxlength="40" autocomplete="off" dir="ltr" required></label><label>${paaT("رمز عبور جدید")}<input id="recoverPassword" type="password" minlength="8" maxlength="256" autocomplete="new-password" required></label><label>${paaT("تکرار رمز جدید")}<input id="recoverRepeat" type="password" minlength="8" maxlength="256" autocomplete="new-password" required></label><p>${paaT("اگر به کد دسترسی ندارید، مدیر مجاز سامانه می‌تواند پس از احراز هویت رمز حساب را بازنشانی کند.")}</p><p id="recoverNotice" role="status"></p><div class="modal-actions"><button class="btn ghost" type="button" onclick="closeModal()">${paaT("بازگشت به ورود")}</button><button class="btn primary" type="submit" id="recoverSubmit">${paaT("ثبت رمز جدید")}</button></div><button class="link-btn" type="button" id="reissueRecoveryCode">${paaT("رمز فعلی را دارم و کد جدید می‌خواهم")}</button></form>`);
 $('#passwordResetForm').onsubmit=e=>{e.preventDefault();localRecover();};
 $('#reissueRecoveryCode').onclick=()=>{
  const address=$('#recoverEmail').value;
  window.paaRenewRecoveryCode=true;
  closeModal();$('#email').value=address;$('#password').focus();
  $('#authError').textContent=paaT("با رمز فعلی وارد شوید تا کد تازه صادر شود.");
 };
}
async function localRecover(){
 const form=$('#passwordResetForm');if(!form)return;
 const button=$('#recoverSubmit'),notice=$('#recoverNotice');
 if($('#recoverPassword').value!==$('#recoverRepeat').value){notice.textContent=paaT("دو رمز جدید یکسان نیستند");return;}
 button.disabled=true;
 try {
  await post('/auth/recovery-code',{email:$('#recoverEmail').value.trim(),code:$('#recoverCode').value,new_password:$('#recoverPassword').value});
  window.paaRenewRecoveryCode=false;
  clearSession();closeModal();toast(paaT("رمز تغییر کرد؛ با رمز جدید وارد شوید."));
 }catch(e){notice.textContent=e.message;}finally{button.disabled=false;}
}


async function dashboard(){const d=obj(await get('/dashboard?allRecent=1'));d.recentRuns=arr(d.recentRuns);const cards=[['تیم‌ها',d.teamCount,'teams','/teams'],['در حال اجرا',d.activeRuns,'play','/runs?filter=active'],['نیازمند بررسی',d.openReviews,'alert','/runs?filter=review'],['مدیریت Swagger','↻','file','/swagger-monitor']];return shell(pageHead(paaT("فضای کاری تحلیل"),paaT("داشبورد"),'',`<a data-nav class="btn primary" href="/teams">${paaT("مدیریت تیم‌ها ←")}</a>`)+`<div class="stats-grid paa-dashboard-stats">${cards.map(c=>`<a class="stat-card stat-card-link" data-nav href="${c[3]}" onclick="event.preventDefault();event.stopPropagation();go(this.getAttribute('href'))" aria-label="${paaT(c[0])}"><div class="stat-icon">${icon(c[2])}</div><div><span>${paaT(c[0])}</span><strong>${c[1]}</strong><small class="stat-link-hint">${paaT("مشاهده جزئیات ←")}</small></div></a>`).join('')}</div><section class="panel paa-dashboard-recent"><div class="panel-head"><div><h2>${paaT("تحلیل‌های اخیر")}</h2></div></div>${d.recentRuns.length?`<div class="table-wrap"><table><thead><tr><th>${paaT("بیزنس / سرویس")}</th><th>${paaT("مدل هوش مصنوعی")}</th><th>${paaT("وضعیت")}</th><th>${paaT("مرحله")}</th><th>${paaT("پیشرفت")}</th><th>${paaT("زمان پردازش")}</th><th>${paaT("زمان")}</th></tr></thead><tbody>${d.recentRuns.map(r=>`<tr data-paa-live-run="${Number(r.id)}"><td><a data-nav href="/analysis/${r.id}">${esc(r.title||paaT('تحلیل'))}</a></td><td>${paaAIDisplay(r)}</td><td data-paa-field="status"><span class="status ${r.status.toLowerCase()}">${labelStatus(r.status)}</span></td><td data-paa-field="stage" dir="ltr">${esc(stageEnglish(r.stage, r.status))}</td><td data-paa-field="progress"><div class="progress-cell"><div class="progress"><i style="width:${r.progress}%"></i></div><span>${r.progress}%</span></div></td><td>${paaProcessingClock("run-time-"+r.id,r)}</td><td>${new Date(r.createdAt).toLocaleString(paaAppearance.english?'en-GB':'fa-IR')}</td></tr>`).join('')}</tbody></table></div>`:`<div class="empty"><span>${icon('history')}</span><h3>${paaT("هنوز تحلیلی اجرا نشده است")}</h3><p>${paaT("از صفحه یک بیزنس، API Doc را اضافه و تحلیل را اجرا کنید.")}</p></div>`}</section>`,'dash')}
async function dashboardBusinessIndex(){
 const d=obj(await get('/dashboard/businesses'));const items=arr(d.businesses);
 return shell(pageHead(paaT("داشبورد ‹ بیزنس‌ها"),paaT("فهرست بیزنس‌ها"),paaT("برای ورود به هر منو، زیرمنو یا یوزکیس روی آن انتخاب کنید."),`<a data-nav href="/teams" class="btn ghost">${paaT("تیم‌ها")}</a>`)+
 (items.length?`<section class="panel"><div class="table-wrap"><table><thead><tr><th>${paaT("نام بیزنس")}</th><th>${paaT("تیم")}</th><th>${paaT("نوع")}</th><th>${paaT("عملیات")}</th></tr></thead><tbody>${items.map(b=>`<tr><td>${esc(paaDisplayName(b.name))}</td><td>${esc(b.teamName)}</td><td>${esc(b.nodeType)}</td><td><a data-nav href="/business/${Number(b.id)}" class="btn small ghost">${paaT("ورود به بیزنس ←")}</a></td></tr>`).join('')}</tbody></table></div></section>`:`<div class="empty big"><h3>${paaT("بیزنسی ثبت نشده است")}</h3><p>${paaT("از بخش تیم‌ها ساختار بیزنس را ایجاد کنید.")}</p></div>`),'dash')
}
function paaRunControlButtons(run){const id=Number(run.id);if(run.status==='PAUSED')return `<button class="btn small primary" onclick="paaControlRun(${id},'resume')">${paaT("▶ ادامه")}</button>`;if(!['QUEUED','RUNNING'].includes(run.status))return '';return `<button class="btn small ghost" onclick="paaControlRun(${id},'pause')" title="${paaT("توقف قابل ادامه")}">${paaT("Ⅱ توقف")}</button> <button class="btn small danger" onclick="paaControlRun(${id},'cancel')" title="${paaT("لغو قطعی این اجرا")}">${paaT("✕ لغو")}</button>`}
async function paaControlRun(id,action){if(action==='cancel'&&!confirm(paaT("این تحلیل لغو شود؟ داده‌های تحلیل قبلی حذف نخواهند شد.")))return;
 try{const r=await post(`/analysis/${id}/${action}`,{});toast(action==='pause'?'تحلیل متوقف شد':action==='cancel'?'تحلیل لغو شد':'ادامه تحلیل آغاز شد');
 if(typeof paaGlobalAnalysisTick==='function')await paaGlobalAnalysisTick();await render();}catch(e){toast(e.message,'error')}
}
async function paaDownloadTechnicalLog(id){return paaFileDownload(`/api/analysis/${Number(id)}/technical-log`)}
async function dashboardRunList(){
 const filter=new URLSearchParams(location.search).get('filter')==='review'?'review':'active';
 const d=obj(await get('/dashboard/runs?filter='+filter));const list=arr(d.runs);
 const title=filter==='review'?paaT('تحلیل‌های نیازمند بررسی'):paaT('تحلیل‌های در حال اجرا');
 return shell(pageHead(paaT("داشبورد ‹ تحلیل‌ها"),title,("<span class=\"paa-live-status\" aria-label=\"" + paaT("همگام‌سازی زنده") + "\">" + paaT("● همگام‌سازی زنده") + "</span> <span class=\"paa-info-tip\" tabindex=\"0\" title=\"" + paaT("انتخاب ردیف شما را به جزئیات و تصمیم‌های تحلیل هدایت می‌کند.") + "\">ⓘ</span>"),`<a data-nav href="/" class="btn ghost">${paaT("بازگشت به داشبورد")}</a>`)+
 (list.length?`<section class="panel"><div class="table-wrap"><table><thead><tr><th>${paaT("تحلیل")}</th><th>${paaT("مدل هوش مصنوعی")}</th><th>${paaT("وضعیت")}</th><th>${paaT("پیشرفت")}</th><th>${filter==='review'?paaT('تصمیم‌های باز'):paaT('مرحله جاری')}</th><th>${paaT("عملیات")}</th></tr></thead><tbody>${list.map(x=>`<tr data-paa-live-run="${Number(x.id)}"><td>${esc(x.title||'تحلیل')}</td><td>${paaAIDisplay(x)}</td><td data-paa-field="status"><span class="status ${esc(x.status.toLowerCase())}">${labelStatus(x.status)}</span></td><td data-paa-field="progress">${Number(x.progress||0).toLocaleString(paaAppearance.english?'en-GB':'fa-IR')}${paaT("٪")}</td><td data-paa-field="stage">${filter==='review'?Number(x.openReviews||0).toLocaleString(paaAppearance.english?'en-GB':'fa-IR')+' مورد':esc(paaT(x.stage))}</td><td class="paa-run-actions"><a data-nav href="/analysis/${Number(x.id)}${filter==='review'?'?tab=review':''}" class="btn small ghost">${filter==='review'?paaT('بازبینی موارد'):paaT('مشاهده تحلیل')} ←</a>${filter==='active'?paaRunControlButtons(x):''}</td></tr>`).join('')}</tbody></table></div></section>`:`<div class="empty big"><h3>${paaT("موردی در این وضعیت وجود ندارد")}</h3><p>${paaT("تحلیل‌های جدید از صفحه بیزنس آغاز می‌شوند.")}</p></div>`),'dash')
}
async function teamsPage(){const items=arr(await get('/teams'));return shell(pageHead(paaT("ساختار سازمانی"),paaT("تیم‌ها و بیزنس‌ها"),paaT("Swagger هر تیم در سطح تیم مدیریت و همه بیزنس‌ها از همان نسخه فعال استفاده می‌کنند."),`<button class="btn primary" onclick="openCreateTeam()">${paaT("＋ تیم جدید")}</button>`)+(items.length?`<div data-paa-paginate=".team-card" class="team-grid">${items.map(t=>`<a data-nav href="/teams/${t.id}" class="team-card"><div class="team-card-head"><div class="team-logo technical">${esc(t.name)}</div><span>↖</span></div><h3>${esc(paaTeamLabel(t))}</h3><p>${esc(t.name)}</p><div class="team-meta"><span>${icon('folder')}${paaFormat('{count} بیزنس',{count:faDigits(t.businessCount)})}</span><span>${icon('file')}${t.swagger?`Swagger v${t.swagger.versionNo}` :paaT('بدون Swagger')}</span></div>${t.swagger?`<div class="mini-line"><i></i><span>${paaFormat('{count} endpoint',{count:faDigits(t.swagger.endpointCount)})}</span></div>`:''}</a>`).join('')}</div>`:`<div class="empty big"><span>${icon('teams')}</span><h3>${paaT("هنوز تیمی تعریف نشده است")}</h3><p>${paaT("اولین تیم را ایجاد و Swagger آن را بارگذاری کنید.")}</p><button class="btn primary" onclick="openCreateTeam()">${paaT("ایجاد تیم")}</button></div>`),'teams')}
function openCreateTeam(){modal(paaT("ایجاد تیم جدید"),`<div class="form-grid"><label>${paaT("نام فنی تیم")}<input id="teamName" dir="ltr" placeholder="CMS Card"></label><label>${paaT("عنوان فارسی")}<input id="teamFa" placeholder="${paaT("کارت و CMS")}"></label></div><div class="modal-actions"><button class="btn ghost" onclick="closeModal()">${paaT("انصراف")}</button><button class="btn primary" onclick="createTeam()">${paaT("ایجاد تیم")}</button></div>`)}async function createTeam(){try{await post('/teams',{name:$('#teamName').value,title_fa:$('#teamFa').value||null,description:null});closeModal();toast(paaT("تیم ایجاد شد"));render()}catch(e){toast(e.message,'error')}}
function paaBusinessTree(team){
 const children=new Map();
 for(const item of team.businesses){
  const parent=item.parentId||0, siblings=children.get(parent)||[];
  siblings.push({...item,teamId:team.id});
  children.set(parent,siblings);
 }
 const roots=children.get(0)||[];
 return roots.length?roots.map(node=>treeNode(node,children)).join(''):
  `<div class="empty small">${icon('folder')}<span>${paaT("ساختار بیزنس هنوز خالی است.")}</span></div>`;
}
function treeNode(n,children){
 const ch=children.get(n.id)||[];const hasChildren=ch.length>0;
 return `<div class="tree-node tree-fold" data-node-id="${Number(n.id)}"><div class="tree-row">${hasChildren?`<button type="button" class="tree-toggle" aria-label="${esc(paaFormat('باز کردن زیرمنوهای {name}',{name:paaDisplayName(n.name)}))}" aria-controls="tree-children-${Number(n.id)}" aria-expanded="false" onclick="toggleBusinessTree(event,${Number(n.id)})"><span aria-hidden="true">⌄</span></button>`:'<span class="tree-leaf" aria-hidden="true">•</span>'}<a data-nav href="/business/${Number(n.id)}"><span class="tree-icon">${icon('folder')}</span><bdi><b>${esc(paaDisplayName(n.name))}</b></bdi><small>${esc(n.nodeType)}</small></a><div class="tree-actions"><button class="icon-btn mini" title="${paaT("افزودن زیرمجموعه")}" onclick="openBusiness(${Number(n.teamId)||0},${Number(n.id)})">＋</button><button class="icon-btn mini" title="${paaT("ویرایش")}" onclick="openEditBusiness(${Number(n.teamId)||0},${Number(n.id)},'${esc(n.name)}','${esc(n.nodeType)}')">✎</button><button class="icon-btn mini danger-soft" title="${paaT("حذف")}" onclick="deleteBusinessNode(${Number(n.teamId)||0},${Number(n.id)},'${esc(n.name)}')">×</button></div></div>${hasChildren?`<div class="tree-children-wrap" id="tree-children-${Number(n.id)}" inert><div class="tree-children"><div data-paa-paginate=".tree-node">${ch.map(c=>treeNode(c,children)).join('')}</div></div></div>`:''}</div>`;
}
function toggleBusinessTree(event,id){
 event.preventDefault();event.stopPropagation();const row=event.currentTarget?.closest('.tree-node');if(!row)return;
 const expanded=row.classList.toggle('tree-expanded');event.currentTarget.setAttribute('aria-expanded',String(expanded));
 event.currentTarget.setAttribute('aria-label',expanded?paaT('بستن زیرمنوها'):paaT('باز کردن زیرمنوها'));
 const panel=row.querySelector(':scope > .tree-children-wrap');if(panel)panel.inert=!expanded;
 try{const key='paa_tree_'+(window._team?.id||'unknown'),saved=JSON.parse(sessionStorage.getItem(key)||'[]');const ids=new Set(saved);if(expanded)ids.add(id);else ids.delete(id);sessionStorage.setItem(key,JSON.stringify([...ids]));}catch(_){}
}
function restoreBusinessTree(){
 try{const key='paa_tree_'+(window._team?.id||'unknown'),ids=new Set(JSON.parse(sessionStorage.getItem(key)||'[]'));
 document.querySelectorAll('.tree-fold[data-node-id]').forEach(row=>{if(!ids.has(Number(row.dataset.nodeId)))return;const btn=row.querySelector(':scope > .tree-row > .tree-toggle');if(!btn)return;row.classList.add('tree-expanded');btn.setAttribute('aria-expanded','true');btn.setAttribute('aria-label',paaT('بستن زیرمنوها'));const panel=row.querySelector(':scope > .tree-children-wrap');if(panel)panel.inert=false;});}catch(_){}
}
async function teamPage(id){const t=obj(await get(`/teams/${id}`));t.businesses=arr(t.businesses);t.swaggerVersions=arr(t.swaggerVersions);t.members=arr(t.members);const versions=t.swaggerVersions||[];const currentSwagger=versions.find(v=>v.isCurrent)||null;const previousVersions=versions.filter(v=>v!==currentSwagger);window._team=t;return shell(`<section class="page-head compact"><div><div class="breadcrumb"><a data-nav href="/teams">${paaT("تیم‌ها")}</a> ‹ <span>${esc(paaTeamLabel(t))}</span></div><h1>${esc(paaTeamLabel(t))}</h1><p>${esc(t.description||paaT('مدیریت ساختار بیزنس و Swagger تیم.'))}</p></div><div class="toolbar"><button class="btn" onclick="openEditTeam(${id},'${esc(t.name)}','${esc(t.titleFa||'')}','${esc(t.description||'')}')">${paaT("✎ ویرایش تیم")}</button><button class="btn danger" onclick="deleteTeam(${id},'${esc(paaTeamLabel(t))}')">${paaT("حذف تیم")}</button><button class="btn" onclick="document.getElementById('discoverFiles').click()">${paaT("✦ کشف خودکار بیزنس‌ها")}</button><button class="btn" onclick="openTeamSwaggerImpact(${id})">${paaT("↔ اثر تغییرات Swagger")}</button><a class="btn" data-nav href="/swagger-monitor/${id}">${paaT("✦ پایش خودکار Swagger")}</a><button class="btn primary" onclick="document.getElementById('swaggerFile').click()">${paaT("⇧ بروزرسانی Swagger")}</button></div><input id="swaggerFile" hidden type="file" accept=".json,.yaml,.yml,.txt,.pdf,.docx"><input id="discoverFiles" hidden multiple type="file" accept=".docx,.pdf,.rtf,.txt,.md,.html,.htm"></section><div class="split"><section class="panel"><div class="panel-head"><div><h2>${paaT("درخت بیزنس")}</h2><p>${paaT("منوها، زیرمنوها و Use Caseهای این تیم.")}</p></div><button class="btn small" onclick="openBusiness(${id},null)">${paaT("＋ افزودن")}</button></div><div data-paa-paginate=".tree-node" class="tree">${paaBusinessTree(t)}</div></section><section class="panel swagger-card"><div class="panel-head"><div><h2>${paaT("Swagger تیم")}</h2><p>${paaT("یک منبع مشترک برای تمام بیزنس‌های تیم.")}</p></div>${currentSwagger?("<span class=\"status completed\">" + paaT("✓ فعال") + "</span>"):("<span class=\"status failed\">" + paaT("بدون نسخه فعال") + "</span>")}</div>${versions.length?`${currentSwagger?`<div class="current-swagger"><div class="file-glyph">${icon('file')}</div><div><span>${paaT("نسخه فعال")}</span><h3>v${currentSwagger.versionNo} · ${esc(currentSwagger.filename)}</h3><p>${paaFormat('{count} endpoint',{count:faDigits(currentSwagger.endpointCount)})} · ${esc(currentSwagger.openapiVersion||'OpenAPI')}</p><button class="link-btn danger-text" onclick="deleteSwagger(${id},${currentSwagger.id})">${paaT("حذف")}</button></div></div>`:("<div class=\"source-empty warning\">" + paaT("نسخه Swagger در تاریخچه موجود است اما هیچ نسخه‌ای فعال نیست. یکی از نسخه‌ها را فعال کنید.") + "</div>")}${previousVersions.length?`<details class="paa-swagger-version-history"><summary>${paaT("↻ تاریخچه نسخه‌ها")} · ${faDigits(previousVersions.length)}</summary><div class="versions" data-paa-paginate=".version-row">${previousVersions.map(v=>`<div class="version-row"><div><b>v${v.versionNo}</b><span>${esc(v.filename)}</span></div><div><span>${paaShortDate(v.createdAt)}</span><button class="link-btn" onclick="activateSwagger(${id},${v.id})">${paaT("فعال‌سازی")}</button><button class="link-btn danger-text" onclick="deleteSwagger(${id},${v.id})">${paaT("حذف")}</button></div></div>`).join('')}</div></details>`:''}`:`<div class="empty small">${icon('file')}<h3>${paaT("Swagger تعریف نشده است")}</h3><p>${paaT("برای سوئگر، JSON/YAML یا PDF دارای متد و مسیر صریح بارگذاری کنید. API Doc بیزنس جداگانه ثبت می‌شود.")}</p></div>`}</section></div><section class="panel" style="margin-top:18px"><div class="panel-head"><div><h2>${paaT("اعضای تیم")}</h2><p>${paaT("کاربران دارای دسترسی به این تیم.")}</p></div>${icon('user')}</div><div class="member-form"><input id="memberEmail" placeholder="${paaT("ایمیل کاربر")}" dir="ltr"><select id="memberRole"><option>ANALYST</option><option>VIEWER</option><option>ADMIN</option></select><button class="btn small" onclick="addMember(${id})">${paaT("افزودن")}</button></div><div data-paa-paginate=".connection-row" class="connection-list">${(t.members||[]).map(m=>`<div class="connection-row"><div class="avatar">${esc(m.fullName?.slice(0,1)||'U')}</div><div class="connection-main"><b>${esc(m.fullName)}</b><span>${esc(m.email)}</span></div><span class="pill">${esc(m.role)}</span><button class="icon-btn danger-soft" onclick="removeMember(${id},${m.id})">×</button></div>`).join('')}</div></section>`,'teams')}
function openBusiness(teamId,parentId){modal(paaT("افزودن گره بیزنس"),`<div class="form-grid"><label>${paaT("عنوان")}<input id="bizName" placeholder="${paaT("اعلام تحویل کارت")}"></label><label>${paaT("نوع")}<select id="bizType"><option>MENU</option><option selected>SUBMENU</option><option>FEATURE</option><option>USE_CASE</option><option>DOMAIN</option></select></label></div><div class="modal-actions"><button class="btn ghost" onclick="closeModal()">${paaT("انصراف")}</button><button class="btn primary" onclick="createBusiness(${teamId},${parentId===null?'null':parentId})">${paaT("ثبت")}</button></div>`)}async function createBusiness(teamId,parentId){
 const overlay=$('#overlay'), dialog=overlay.querySelector('.modal'), button=dialog?.querySelector('.modal-actions .primary');
 if(!button||button.disabled)return;
 const payload={name:$('#bizName').value,node_type:$('#bizType').value,parent_id:parentId,description:null};
 const team=window._team;
 button.disabled=true;
 try{
  const node=await post(`/teams/${teamId}/businesses`,payload);
  if(dialog.isConnected)closeModal();
  const tree=$('.tree');
  if(tree&&team===window._team&&Number(team?.id)===Number(teamId)&&location.pathname===`/teams/${teamId}`){
   team.businesses.push(node);
   tree.innerHTML=paaBusinessTree(team);
   applyPersianNumerals(tree);
   restoreBusinessTree();
  }else if(location.pathname===`/teams/${teamId}`){
   await render();
  }
  toast(paaT('بیزنس ایجاد شد'));
 }catch(e){
  toast(e.message,'error');
 }finally{
  if(button.isConnected)button.disabled=false;
 }
}
async function deleteBusinessNode(teamId,id,name){if(!confirm(paaFormat('«{name}» حذف شود؟ زیرمجموعه‌های آن نیز از ساختار فعال آرشیو می‌شوند.',{name:paaDisplayName(name)})))return;try{await del(`/teams/${teamId}/businesses/${id}`);toast(paaT("گره بیزنس حذف شد"));render()}catch(e){toast(e.message,'error')}}function openEditBusiness(teamId,id,name,type){modal(paaT("ویرایش بیزنس"),`<div class="form-grid"><label>${paaT("عنوان")}<input id="editBizName" value="${esc(name)}"></label><label>${paaT("نوع")}<select id="editBizType">${['MENU','SUBMENU','FEATURE','USE_CASE','DOMAIN'].map(x=>`<option ${x===type?'selected':''}>${x}</option>`).join('')}</select></label></div><div class="modal-actions"><button class="btn ghost" onclick="closeModal()">${paaT("انصراف")}</button><button class="btn primary" onclick="submitEditBusiness(${teamId},${id})">${paaT("ذخیره")}</button></div>`)}async function submitEditBusiness(teamId,id){try{await patch(`/teams/${teamId}/businesses/${id}`,{name:$('#editBizName').value,node_type:$('#editBizType').value});closeModal();toast(paaT("بیزنس ویرایش شد"));render()}catch(e){toast(e.message,'error')}}async function activateSwagger(t,v){await post(`/teams/${t}/swagger/${v}/activate`);toast(paaT("نسخه فعال تغییر کرد"));render()}async function addMember(t){try{await post(`/teams/${t}/members`,{email:$('#memberEmail').value,role:$('#memberRole').value});toast(paaT("عضو تیم اضافه شد"));render()}catch(e){toast(e.message,'error')}}
function openEditTeam(id,name,title,desc){modal(paaT("ویرایش تیم"),`<label>${paaT("نام فنی")}<input id="editTeamName" dir="ltr" value="${esc(name)}"></label><label>${paaT("عنوان فارسی")}<input id="editTeamFa" value="${esc(title)}"></label><label>${paaT("توضیح")}<textarea id="editTeamDesc">${esc(desc)}</textarea></label><div class="modal-actions"><button class="btn ghost" onclick="closeModal()">${paaT("انصراف")}</button><button class="btn primary" onclick="submitEditTeam(${id})">${paaT("ذخیره")}</button></div>`)}async function submitEditTeam(id){try{await patch(`/teams/${id}`,{name:$('#editTeamName').value,title_fa:$('#editTeamFa').value,description:$('#editTeamDesc').value});closeModal();toast(paaT("تیم ویرایش شد"));render()}catch(e){toast(e.message,'error')}}async function deleteTeam(id,name){if(!confirm(paaFormat('تیم «{name}» و بیزنس‌های فعال آن آرشیو شوند؟',{name:paaDisplayName(name)})))return;try{await del(`/teams/${id}`);toast(paaT("تیم آرشیو شد"));go('/teams')}catch(e){toast(e.message,'error')}}async function deleteSwagger(team,id){if(!confirm(paaT("این نسخه Swagger حذف شود؟")))return;try{await del(`/teams/${team}/swagger/${id}`);toast(paaT("نسخه Swagger حذف شد"));render()}catch(e){toast(e.message,'error')}}async function removeMember(team,id){if(!confirm(paaT("دسترسی این عضو حذف شود؟")))return;try{await del(`/teams/${team}/members/${id}`);toast(paaT("عضو حذف شد"));render()}catch(e){toast(e.message,'error')}}async function deleteSource(bid,sid){if(!confirm(paaT("این منبع حذف شود؟ در صورت وجود نسخه قبلی، نسخه قبلی فعال می‌شود.")))return;try{await del(`/businesses/${bid}/sources/${sid}`);toast(paaT("منبع حذف شد"));render()}catch(e){toast(e.message,'error')}}
async function businessPage(id){const b=obj(await get(`/businesses/${id}`));window._paaBusinessSwagger=b.swaggerTargets;b.sources=arr(b.sources);b.runs=arr(b.runs);window._business=b;const api=b.sources.find(x=>x.sourceType==='API_DOC'&&x.isCurrent),ui=b.sources.filter(x=>x.sourceType==='UI_IMAGE'&&x.isCurrent).sort((a,b)=>b.versionNo-a.versionNo);return shell(`<section class="page-head compact"><div><div class="breadcrumb"><a data-nav href="/teams/${b.teamId}">${esc(b.teamName)}</a> ‹ <span>${esc(paaDisplayName(b.name))}</span></div><h1>${esc(paaDisplayName(b.name))}</h1><p>${paaT("منابع بیزنس، نسخه Swagger موروثی و اجرای تحلیل خودکار.")}</p></div><div class="paa-analysis-actions"><button class="icon-btn" aria-label="${paaLocalized("تنظیمات تحلیل","Analysis settings")}" data-paa-analysis-gear onclick="paaAnalysisOptions(${id})">⚙</button><button class="btn primary" ${(!api&&!b.swagger&&!b.sources.some(s=>s.sourceType==='BACKEND_CODE'&&s.isCurrent))?'disabled':''} onclick="startAnalysis(${id})">${paaT("✦ اجرای تحلیل")}</button></div></section><div class="source-grid">${paaCodeCard(id,b)}<div class="source-card"><div class="source-card-head"><div class="source-icon purple">${icon('doc')}</div><div><span>Business Source</span><h3>API Doc</h3></div></div>${api?`<div class="source-file"><b>${esc(api.filename)}</b><span>${paaT("نسخه")} ${api.versionNo} · ${paaShortDate(api.createdAt)}</span><button class="link-btn danger-text" onclick="deleteSource(${id},${api.id})">${paaT("حذف")}</button></div>`:("<div class=\"source-empty\">" + paaT("API Doc هنوز بارگذاری نشده است.") + "</div>")}<button class="btn block" onclick="document.getElementById('apiDoc').click()">⇧ ${paaT(api?'بارگذاری نسخه جدید':'بارگذاری API Doc')}</button><input id="apiDoc" hidden type="file" accept=".docx,.pdf,.rtf,.txt,.html,.htm"></div><div class="source-card"><div class="source-card-head"><div class="source-icon blue">${icon('file')}</div><div><span>Inherited Team Source</span><h3>Swagger</h3></div></div>${b.swagger?`<div class="source-file"><b>${esc(b.swagger.filename)}</b><span>${paaT("نسخه")} ${b.swagger.versionNo} · ${paaFormat('{count} endpoint',{count:faDigits(b.swagger.endpointCount)})}</span></div><div class="inherit-note">${paaT("✓ به‌صورت خودکار از Team Swagger استفاده می‌شود.")}</div>`:("<div class=\"source-empty warning\">" + paaT("Swagger تیم تعریف نشده است.") + "</div>")}<a data-nav class="btn block ghost" href="/teams/${b.teamId}">${paaT("مدیریت Swagger تیم")}</a></div><div class="source-card"><div class="source-card-head"><div class="source-icon purple">${icon('eye')}</div><div><span>Optional Evidence</span><h3>UI / UX Evidence</h3></div></div>${ui.length?`<div class="ui-evidence-list" data-paa-paginate=".source-file">${ui.map(image=>`<div class="source-file"><b><bdi>${esc(image.filename)}</bdi></b><button class="link-btn danger-text" onclick="deleteSource(${id},${image.id})">${paaT("حذف")}</button></div>`).join('')}</div>`:`<div class="source-empty">${paaT("اختیاری؛ می‌توانید چند تصویر UI/UX اضافه کنید.")}</div>`}<button class="btn block ghost" onclick="document.getElementById('uiEvidence').click()">⇧ ${paaT("افزودن تصاویر")}</button><input id="uiEvidence" hidden type="file" multiple accept=".png,.jpg,.jpeg,.webp"></div></div><section class="panel" id="preAnalysisScopePanel"><div class="panel-head"><div><h2>${paaT("سرویس‌های شناسایی‌شده در مستند مبدأ")}</h2><p>${paaT("این مرحله پیش از تحلیل و بدون مصرف توکن AI انجام می‌شود. هنگام اجرای تحلیل می‌توان کل بیزنس یا یک سرویس را انتخاب کرد.")}</p></div></div><div id="preAnalysisServices" data-paa-paginate="" class="source-preview-list">${paaT(api||b.swagger?'در حال استخراج ساختار سرویس‌ها…':'ابتدا Swagger یا API Doc را بارگذاری کنید.')}</div></section><section class="panel"><div class="panel-head"><div><h2>${paaT("تاریخچه تحلیل")}</h2><p>${paaT("هر Run به نسخه مشخص Swagger و API Doc متصل است.")}</p></div></div>${paaBusinessAnalysisHistory(b)}</section>`,'teams')}
function paaBusinessAnalysisHistory(b) {
 if(!b.runs.length)return `<div class="empty small">${paaT('تحلیلی برای این بیزنس اجرا نشده است.')}</div>`;
 const labels=['تحلیل','مدل هوش مصنوعی','مرحله','پیشرفت','زمان پردازش','وضعیت','عملیات'].map(paaT);
 const rows=b.runs.map(run=>{
  const id=Number(run.id), status=esc(String(run.status||'').toLowerCase());
  const percent=Math.min(100,Math.max(0,Number(run.progress)||0));
  const values=[
   `<a data-nav href="/analysis/${id}"><bdi><strong>${esc(paaDisplayName(run.title||b.name))}</strong></bdi></a>`,
   paaAIDisplay(run),`<span data-paa-history-stage>${esc(stageFa(run.stage,run.status))}</span>`,
   `<div class="progress-cell"><div class="progress" aria-hidden="true"><i style="width:${percent}%"></i></div><bdi dir="ltr" data-paa-history-progress>${faDigits(percent+'%')}</bdi></div>`,
   paaProcessingClock('history-time-'+id,run),
   `<span data-paa-history-status class="status ${status}">${esc(labelStatus(run.status||''))}</span>`,
   `<button type="button" class="btn tiny danger run-archive-btn" onclick="archiveRun(${id})" title="${paaT('آرشیو تحلیل بدون حذف فایل‌ها')}">${paaT('آرشیو')}</button>`,
  ];
  return `<div role="listitem" class="paa-history-record" data-paa-history-run="${id}"><dl class="paa-history-grid">${values.map((value,index)=>`<div class="paa-history-item"><dt>${esc(labels[index])}</dt><dd>${value}</dd></div>`).join('')}</dl></div>`;
 }).join('');
 return `<div class="paa-history-layout"><div aria-hidden="true" class="paa-history-grid paa-history-head">${labels.map(label=>`<span>${esc(label)}</span>`).join('')}</div><div role="list" data-paa-paginate=".paa-history-record">${rows}</div></div>`;
}

async function archiveRun(id){if(!confirm(paaT('تحلیل آرشیو شود؟ اطلاعات و مستندات برای قابلیت ردیابی نگهداری می‌شوند.')))return;try{await del(`/analysis/${id}`);toast(paaT("تحلیل آرشیو شد"));await render()}catch(e){toast(e.message,'error')}}
async function loadPreAnalysisServices(id){const box=document.getElementById('preAnalysisServices');if(!box)return;try{const d=obj(await get(`/businesses/${id}/service-preview`));window._sourcePreview={...d,businessId:Number(id)};const services=arr(d.services);box.innerHTML=services.length?services.map((s,i)=>`<div class="source-preview-row"><span class="http-method method-${String(s.method).toLowerCase()}">${esc(s.method)}</span><b>${esc(s.title)}</b><bdi dir="ltr">${esc(s.endpoint)}</bdi></div>`).join(''):("<p>" + paaT("سرویس دارای متد و Endpoint قابل استناد شناسایی نشد؛ تحلیل کامل بیزنس همچنان قابل اجراست.") + "</p>");if(typeof applyPersianNumerals==='function')applyPersianNumerals(box)}catch(e){box.textContent='پیش‌استخراج: '+e.message}}
async function startAnalysis(id){try{const preview=await get(`/businesses/${id}/service-preview`);window._sourcePreview={...preview,businessId:Number(id)};const services=arr(preview.services),sections=arr(preview.sections);if(preview.sourceKind==='SWAGGER'){paaSwaggerScopeModal(id,preview);return}modal(paaT("تعیین دامنه تحلیل"),`<p class="scope-help">${paaT("دامنه تحلیل را انتخاب کنید. سرویس‌ها قبل از مصرف توکن از مستند فعال شناسایی شده‌اند.")}</p><label class="scope-option"><input type="radio" name="analysisScope" ${preview.defaultSection?'':'checked'} value="all" onchange="scopeSelectorToggle()"> ${paaT("تحلیل کل بیزنس / یوزکیس")}</label>${sections.length?`<label class="scope-option"><input type="radio" name="analysisScope" value="section" ${preview.defaultSection?'checked':''} onchange="scopeSelectorToggle()"> ${paaT("تحلیل بخش مستند")}</label><div id="scopeSectionPicker" class="scope-service-picker" ${preview.defaultSection?'':'hidden'}><label>${paaT("بخش مستند")}<select id="analysisSectionKey">${sections.map(x=>`<option value="${esc(x.key)}" ${x.key===preview.defaultSection?'selected':''}>${esc(x.title)} (${x.count})</option>`).join('')}</select></label></div>`:''}<label class="scope-option"><input type="radio" name="analysisScope" value="single" ${services.length?'':'disabled'} onchange="scopeSelectorToggle()"> ${paaT("تحلیل یک سرویس مشخص")}</label><div id="scopeServicePicker" class="scope-service-picker" hidden><label>${paaT("سرویس انتخابی")}<select id="analysisServiceKey">${services.map(s=>`<option value="${esc(s.key)}">${esc(s.title)} (${esc(s.method)})</option>`).join('')}</select></label></div><div class="modal-actions"><button class="btn ghost" onclick="closeModal()">${paaT("انصراف")}</button><button class="btn primary" onclick="confirmStartAnalysis(${id})">${paaT("شروع تحلیل")}</button></div>`,true)}catch(e){toast(e.message,'error')}}
function paaSwaggerScopeOptions(preview) {
 const group=$('#analysisSectionKey');
 const service=$('#analysisServiceKey');
 if(!group||!service)return;
 const choices=arr(preview.services).filter(x=>arr(x.sections).includes(group.value));
 service.replaceChildren(new Option(choices.length?paaT('تمام سرویس‌های بخش'):paaLocalized('سرویسی در این بخش پیدا نشد','No services found in this section'), ''));
 service.disabled=!choices.length;
 $('#paa-swagger-scope-start').disabled=!choices.length;
 for(const choice of choices)service.add(new Option(choice.title+' · '+choice.method+' '+choice.endpoint,choice.key));
}
function paaSwaggerScopeModal(id,preview) {
 const sections=arr(preview.sections);
 if(!sections.length){toast(paaT('بخش قابل تحلیل در Swagger وجود ندارد.'),'error');return}
 modal(paaT('تعیین دامنه تحلیل'),`<p>${paaT('یک بخش Swagger را انتخاب کنید و تمام سرویس‌های آن یا یک سرویس را تحلیل کنید.')}</p>
 <label>${paaT('بخش Swagger')}<select id="analysisSectionKey">${sections.map(group=>`<option value="${esc(group.key)}">${esc(paaT(group.title))} (${group.count})</option>`).join('')}</select></label>
 <label>${paaT('سرویس انتخابی')}<select id="analysisServiceKey"></select></label>
 <div class="modal-actions"><button class="btn ghost" onclick="closeModal()">${paaT("انصراف")}</button><button class="btn primary" id="paa-swagger-scope-start" onclick="confirmStartAnalysis(${id}, true)">${paaT("شروع تحلیل")}</button></div>`,true);
 $('#analysisSectionKey').addEventListener('change',()=>paaSwaggerScopeOptions(preview));
 paaSwaggerScopeOptions(preview);
}
function scopeSelectorToggle(){const mode=document.querySelector('input[name=analysisScope]:checked')?.value;const x=document.getElementById('scopeServicePicker'),section=document.getElementById('scopeSectionPicker');if(x)x.hidden=mode!=='single';if(section)section.hidden=mode!=='section'}
async function confirmStartAnalysis(id, swagger=false){const mode=document.querySelector('input[name=analysisScope]:checked')?.value;const selectedServiceKey=swagger?($('#analysisServiceKey')?.value||$('#analysisSectionKey')?.value||''):(document.getElementById(mode==='section'?'analysisSectionKey':'analysisServiceKey')?.value||'');if(mode!=='all'&&!selectedServiceKey){toast(paaT("سرویس را انتخاب کنید"),'error');return}const end=paaBeginWait();try{const r=await post(`/analysis/business/${id}/run`,{...paaSettings(id),language:paaAppearance.english?'en':'fa',selectedServiceKey:mode==='all'?'':selectedServiceKey,fullDocument:mode==='all'});closeModal();if(r.reused){toast(r.requiresRecovery?'تحلیل قبلی نیمه‌تمام است؛ از همین اجرا برای تغییر AI یا تلاش مجدد استفاده کنید.':'تحلیل قبلی هنوز در حال اجراست؛ به همان صفحه منتقل شدید.')}window._analysisAutoStarted=r.id;window._analysisTab='overview';if(typeof paaRememberRun==='function')paaRememberRun(r.id);await go(`/analysis/${r.id}`)}catch(e){toast(e.message,'error')}finally{end()}}
async function settingsPage(){const [connections,config]=await Promise.all([get('/ai/connections'),get('/ai/enterprise/config')]);const cs=arr(connections),enterpriseConfig=obj(config);window._connections=cs;return shell(pageHead('AI Provider',paaT("تنظیمات هوش مصنوعی"),paaT("هر کاربر اتصال AI شخصی خود را برقرار می‌کند؛ Credentialها در خروجی تحلیل یا لاگ نمایش داده نمی‌شوند."))+paaEnterpriseSection(cs,enterpriseConfig)+`<div class="ai-connect-grid"><button class="connect-card chatgpt" onclick="connectChatGPT()"><div class="connect-logo">✦</div><div><b>Continue with ChatGPT</b><span>${paaT("استفاده از پلن واجد شرایط ChatGPT برای تحلیل")}</span></div><span>↗</span></button><button class="connect-card" onclick="openApiKey()"><div class="connect-logo key">⌁</div><div><b>OpenAI API Key</b><span>${paaT("اتصال مستقیم با API Key شخصی")}</span></div><span>↗</span></button></div><section class="ux-provider-catalog" dir="rtl"><div class="ux-provider-catalog-heading"><strong>${paaT("ارائه‌دهندگان دیگر هوش مصنوعی")}</strong><p>${paaT("اتصال با API سازگار با Chat Completions؛ برای تحلیل اسناد، متن استخراج‌شده ارسال می‌شود و پشتیبانی مستقیم از فایل در همه مدل‌ها تضمین نشده است.")}</p></div><div class="ux-provider-grid" data-paa-paginate>${[['DEEPSEEK','DeepSeek','◆'],['GROQ','Groq','⚡'],['OPENROUTER','OpenRouter','◎'],['TOGETHER','Together AI','✦'],['XAI','Grok (xAI)','𝕏'],['GEMINI','Gemini','✧']].map(x=>`<button type="button" class="ux-provider-option" onclick="openCompatibleAI('${x[0]}')"><span class="ux-provider-mark">${x[2]}</span><span>${x[1]}</span><small>${paaT("اتصال API")}</small></button>`).join('')}</div></section><div class="security-note"><span>✓</span><div><b>${paaT("امنیت Credential")}</b><p>${paaT("Token و API Key رمزنگاری می‌شوند و فقط در Backend محلی استفاده می‌شوند. هیچ Secretی وارد Analysis Model یا مستند خروجی نمی‌شود.")}</p></div></div><section class="panel"><div class="panel-head"><div><h2>${paaT("اتصال‌های فعال")}</h2><p>${paaT("مدل هر Run از اتصال پیش‌فرض کاربر انتخاب می‌شود.")}</p></div></div>${cs.filter(c=>c.provider!=='DOTIN_ENTERPRISE').length?`<div data-paa-paginate=".connection-row" class="connection-list">${cs.filter(c=>c.provider!=='DOTIN_ENTERPRISE').map(c=>`<div class="connection-row"><div class="provider-badge ${c.mode==='CHATGPT_OAUTH'?'chat':'api'}">${icon('ai')}</div><div class="connection-main"><div><b>${esc(paaProviderOption(c))}</b>${c.isDefault?("<span class=\"pill\">" + paaT("پیش‌فرض") + "</span>"):''}</div><span>${esc(c.accountEmail||c.mode)} · ${esc(c.status)}</span></div>${paaAvailabilityButtons(c)}<div class="model-select" id="model-${c.id}"><label>${paaT("مدل")}</label>${c.status==='CONNECTED'?`<button class="btn small" onclick="loadModels(${c.id},'${esc(c.model||'')}')">${paaT("↻ دریافت مدل‌ها")}</button>`:`<button class="btn small warning" onclick="reconnectAI(${c.id},'${esc(c.mode)}')">${paaT("↻ اتصال مجدد")}</button>`}</div><button class="icon-btn danger" title="${paaT("حذف اتصال")}" onclick="removeConnection(${c.id})">×</button></div>`).join('')}</div>`:`<div class="empty small">${icon('ai')}<span>${paaT("هنوز هیچ AI Provider متصل نشده است.")}</span></div>`}</section><section id="meeting-settings" class="meeting panel"></section>`,'settings')}
async function usersPage(){
 if(user()?.role!=='ADMIN')return shell(("<section class=\"panel\"><p>" + paaT("دسترسی مدیریت کاربران فقط برای مدیر سامانه مجاز است.") + "</p></section>"));
 const users=arr(await get('/admin/users'));window._adminUsersById=new Map(users.map(x=>[Number(x.id),x]));
 const rows=users.map(x=>`<div class="connection-row"><div class="avatar">${esc((x.fullName||x.email).slice(0,1))}</div><div class="connection-main"><b>${esc(x.fullName||x.email)}</b><span>${esc(x.email)} · ${esc(x.role)} · ${paaT(x.active?'فعال':'غیرفعال')}</span>${x.hasPersianName?'':`<span class="persian-identity-warning">${paaT("نام و نام خانوادگی فارسی ثبت نشده است")}</span>`}</div><button class="btn tiny ghost" onclick="openAdminUserEditById(${Number(x.id)})">${paaT("ویرایش")}</button><button class="btn tiny ghost" onclick="openAdminResetById(${Number(x.id)})">${paaT("رمز")}</button><button class="icon-btn danger-soft" onclick="deactivateUser(${Number(x.id)})">×</button></div>`).join('');
 return shell(pageHead(paaT("مدیریت دسترسی"),paaT("مدیریت کاربران"),paaT("ثبت و اصلاح نام و نام خانوادگی فارسی نگارندگان، نقش و دسترسی کاربران."))+`<section class="panel" style="margin-top:18px"><div class="panel-head"><div><h2>${paaT("کاربران سامانه")}</h2><p>${paaT("نام و نام خانوادگی فارسی برای کاربران جدید الزامی است؛ اطلاعات حساب‌های قبلی بدون حذف حفظ می‌شود.")}</p></div><button class="btn small" onclick="openAdminUserCreate()">${paaT("＋ ایجاد کاربر")}</button></div><div data-paa-paginate=".connection-row" class="connection-list">${rows||("<p class=\"empty\">" + paaT("کاربری ثبت نشده است.") + "</p>")}</div></section>`,'users')
}
function openAdminUserCreate(){modal(paaT("تعریف کاربر جدید"),`<p class="persian-identity-help">${paaT("نام و نام خانوادگی فارسی در مستندات تحلیل این کاربر به‌عنوان «نگارنده» درج می‌شود.")}</p><div class="form-grid"><label>${paaT("نام فارسی")} <span aria-hidden="true">*</span><input id="auFirstName" lang="fa" dir="rtl"></label><label>${paaT("نام خانوادگی فارسی")} <span aria-hidden="true">*</span><input id="auLastName" lang="fa" dir="rtl"></label></div><label>${paaT("ایمیل")}<input id="auEmail" dir="ltr" type="email"></label><label>${paaT("نقش")}<select id="auRole"><option>ANALYST</option><option>VIEWER</option><option>ADMIN</option></select></label><label>${paaT("رمز اولیه")}<input id="auPass" type="password"></label><div class="modal-actions"><button class="btn ghost" onclick="closeModal()">${paaT("انصراف")}</button><button class="btn primary" onclick="adminCreateUser()">${paaT("ایجاد")}</button></div>`,true)}
async function adminCreateUser(){try{const d=await post('/admin/users',{first_name_fa:$('#auFirstName').value.trim(),last_name_fa:$('#auLastName').value.trim(),email:$('#auEmail').value.trim(),role:$('#auRole').value,password:$('#auPass').value});closeModal();toast(paaT("کاربر با نام فارسی ثبت شد"));render()}catch(e){toast(e.message,'error')}}
function openAdminUserEditById(id){const x=window._adminUsersById?.get(Number(id));if(!x)return toast(paaT("اطلاعات کاربر در دسترس نیست"),'error');modal(paaT("ویرایش اطلاعات کاربر"),`<p class="persian-identity-help">${paaT("در صورت نبود نام فارسی در حساب قبلی، هر دو قسمت را تکمیل کنید. نام نگارنده در مستندات این کاربر به‌روزرسانی می‌شود.")}</p><div class="form-grid"><label>${paaT("نام فارسی")}<input id="aeFirstName" lang="fa" dir="rtl" value="${esc(x.firstNameFa||'')}"></label><label>${paaT("نام خانوادگی فارسی")}<input id="aeLastName" lang="fa" dir="rtl" value="${esc(x.lastNameFa||'')}"></label></div><label>${paaT("ایمیل (شناسه ورود، فقط خواندنی)")}<input dir="ltr" readonly value="${esc(x.email||'')}"></label><label>${paaT("نقش")}<select id="aeRole">${['ANALYST','VIEWER','ADMIN'].map(r=>`<option ${r===x.role?'selected':''}>${r}</option>`).join('')}</select></label><label class="mini-check"><input id="aeActive" type="checkbox" ${x.active?'checked':''}> ${paaT("فعال")}</label><div class="modal-actions"><button class="btn ghost" onclick="closeModal()">${paaT("انصراف")}</button><button class="btn primary" onclick="adminEditUser(${Number(x.id)})">${paaT("ذخیره اطلاعات")}</button></div>`,true)}
async function adminEditUser(id){try{const d=await patch(`/admin/users/${id}`,{first_name_fa:$('#aeFirstName').value.trim(),last_name_fa:$('#aeLastName').value.trim(),role:$('#aeRole').value,active:$('#aeActive').checked});if(Number(user()?.id)===Number(id)){setSession(token(),{...user(),fullName:d.fullName,firstNameFa:d.firstNameFa,lastNameFa:d.lastNameFa})}closeModal();toast(paaT("اطلاعات فارسی کاربر به‌روزرسانی شد"));render()}catch(e){toast(e.message,'error')}}
function openAdminResetById(id){
 const x=window._adminUsersById?.get(Number(id));
 if(!x)return;
 const ownAccount=Number(user()?.id)===Number(id);
 modal(paaT("بازنشانی رمز"),`<p>${esc(x.email)}</p>${ownAccount?("<p>" + paaT("پس از ذخیره، با رمز جدید دوباره وارد سامانه شوید.") + "</p>"):''}<form id="adminResetForm"><label>${paaT("رمز جدید")}<input id="arPass" type="password" autocomplete="new-password" required minlength="8" placeholder="${paaT("حداقل ۸ کاراکتر")}"></label><div class="modal-actions"><button type="button" class="btn ghost" onclick="closeModal()">${paaT("انصراف")}</button><button id="arSubmit" type="submit" class="btn primary">${paaT("بازنشانی")}</button></div></form>`);
 $('#adminResetForm').onsubmit=event=>{event.preventDefault();adminResetPass(id)};
}
async function adminResetPass(id){
 const input=$('#arPass'),button=$('#arSubmit');
 if(!input||!button||button.disabled)return;
 button.disabled=true;
 try{
  const result=await post(`/admin/users/${id}/reset-password`,{password:input.value});
  closeModal();
  if(result.requiresLogin){
   clearSession();
   toast(paaT("رمز تغییر کرد. با رمز جدید وارد شوید."));
   await go('/login');
   return;
  }
  toast(paaT("رمز بازنشانی شد"));
 }catch(e){
  toast(e.message,'error');
 }finally{
  button.disabled=false;
 }
}
async function deactivateUser(id){if(!confirm(paaT("این کاربر غیرفعال شود؟")))return;try{await del(`/admin/users/${id}`);toast(paaT("کاربر غیرفعال شد"));render()}catch(e){toast(e.message,'error')}}
function openCompatibleAI(provider='DEEPSEEK'){const options=[['DEEPSEEK','DeepSeek'],['GROQ','Groq'],['OPENROUTER','OpenRouter'],['TOGETHER','Together AI'],['XAI','Grok (xAI)'],['GEMINI','Gemini']];modal(paaT("اتصال ارائه‌دهنده هوش مصنوعی"),`<div class="ux-help"><strong>${paaT("اتصال مستقل از OpenAI")}</strong><p>${paaT("برای این اتصال به API Key و شناسه دقیق مدل نیاز است. این اتصال از رابط متنی سازگار استفاده می‌کند و مسیر قبلی ChatGPT/OpenAI تغییر نمی‌کند.")}</p></div><label>${paaT("ارائه‌دهنده")}<select id="compatibleProvider">${options.map(x=>`<option value="${x[0]}" ${x[0]===provider?'selected':''}>${x[1]}</option>`).join('')}</select></label><label>${paaT("عنوان اتصال")}<input id="compatibleLabel" placeholder="${paaT("مثلاً DeepSeek – تحلیل مستندات")}"></label><label>${paaT("شناسه مدل")}<input id="compatibleModel" dir="ltr" placeholder="${paaT("شناسه کامل مدل مطابق حساب API")}" required></label><label>API Key<input id="compatibleKey" dir="ltr" type="password" autocomplete="off" required></label><div class="modal-actions"><button class="btn ghost" onclick="closeModal()">${paaT("انصراف")}</button><button class="btn primary" onclick="saveCompatibleAI()">${paaT("بررسی و اتصال")}</button></div>`,true)}
async function saveCompatibleAI(){const provider=$('#compatibleProvider').value,model=$('#compatibleModel').value.trim(),key=$('#compatibleKey').value.trim();if(!model||!key){toast(paaT("شناسه مدل و کلید API الزامی است"),'error');return}try{await post('/ai/compatible',{provider,model,api_key:key,label:$('#compatibleLabel').value});closeModal();toast('اتصال '+provider+' ثبت شد؛ مدل انتخابی برای تحلیل بعدی استفاده می‌شود');await render()}catch(e){toast(e.message,'error')}}
function openApiKey(replaceId=0){window._replaceAI=replaceId||0;modal(replaceId?'اتصال مجدد OpenAI API Key':'اتصال با OpenAI API Key',`<label>${paaT("عنوان اتصال")}<input id="apiLabel" value="OpenAI API"></label><label>API Key<input id="apiKey" dir="ltr" type="password" placeholder="sk-..."></label><div class="info-box">${paaT("کلید فقط در Backend محلی و به‌صورت رمزنگاری‌شده ذخیره می‌شود.")}</div><div class="modal-actions"><button class="btn ghost" onclick="closeModal()">${paaT("انصراف")}</button><button class="btn primary" onclick="saveApiKey()">${paaT("تست و اتصال")}</button></div>`)}async function saveApiKey(){try{await post('/ai/api-key',{api_key:$('#apiKey').value,label:$('#apiLabel').value,model:null,replace_id:window._replaceAI||0});window._replaceAI=0;closeModal();toast(paaT("اتصال OpenAI برقرار شد"));render()}catch(e){toast(e.message,'error')}}async function connectChatGPT(replaceId=0){try{const r=await post('/ai/chatgpt/start',{replace_id:replaceId||0});const w=window.open(r.authUrl,'chatgpt-oauth','width=760,height=800');const t=setInterval(()=>{if(w?.closed){clearInterval(t);toast(paaT("وضعیت اتصال ChatGPT بروزرسانی شد"));render()}},1000)}catch(e){toast(e.message,'error')}}function reconnectAI(id,mode){if(mode==='CHATGPT_OAUTH')connectChatGPT(id);else if(mode==='COMPATIBLE_API')openCompatibleAI();else openApiKey(id)}async function loadModels(id,current){try{const m=arr(await get(`/ai/${id}/models`));if(!m.length)throw new Error(paaT('هیچ مدل قابل استفاده‌ای برای این اتصال دریافت نشد. اتصال AI را دوباره برقرار کنید.'));const box=$(`#model-${id}`);box.innerHTML=`<label>${paaT("مدل")}</label><select onchange="selectModel(${id},this.value)">${m.map(x=>`<option value="${esc(x.id)}" ${x.id===current?'selected':''}>${esc(x.name||x.id)}</option>`).join('')}</select>`;if(!current||!m.some(x=>x.id===current)){await selectModel(id,m[0].id)}}catch(e){toast(e.message,'error')}}async function selectModel(id,m){if(m){await post(`/ai/${id}/model`,{model:m});toast(paaT("مدل پیش‌فرض ذخیره شد"))}}async function removeConnection(id){await del(`/ai/${id}`);toast(paaT("اتصال حذف شد"));render()}
function paaInterruptedAnalysisPanel(r,connections=[]){
 const details=arr(r.analysis?.aiRecovery?.issues), diag=obj(r.analysis?.aiChunkDiagnostics);
 const legacy=r.status==='NEEDS_REVIEW'&&r.analysis?.evidenceStatus==='PARTIAL_AI';
 if(r.status!=='AI_INTERRUPTED'&&!legacy)return '';
 const connected=arr(connections).filter(c=>c.status==='CONNECTED'&&c.model);
 const others=connected.filter(c=>Number(c.id)!==Number(r.aiConnectionId));
 const hasMultiple=others.length>0;
 const options=connected.map(c=>`<option value="${Number(c.id)}" ${Number(c.id)===Number(r.aiConnectionId)?'selected':''}>${esc(paaProviderOption(c))} · ${esc(c.model)}</option>`).join('');
 const current=`<button type="button" class="btn primary" onclick="paaRetryAI(${Number(r.id)})">${paaT("↻ ادامه بخش‌های ناتمام با هوش مصنوعی فعلی")}</button>`;
 const selection=hasMultiple?`<div class="paa-recovery-options"><label for="paaAlternativeAI">${paaT("انتخاب اتصال برای ادامه تحلیل:")}</label><select id="paaAlternativeAI">${options}</select><button type="button" class="btn primary" onclick="paaRetryAlternativeAI(${Number(r.id)})">${paaT("ادامه با اتصال انتخاب‌شده")}</button></div>`:current;
 const entries=Object.entries(diag);

 return `<section id="paaRecoveryPanel" class="panel paa-recovery-panel" role="alert"><div class="paa-recovery-heading"><span class="paa-recovery-icon">!</span><div><h2>${paaT("بخشی از تحلیل تکمیل نشده است")}</h2><span class="paa-info-tip" tabindex="0" title="${paaT("بخش‌های موفق و تصمیم‌های قبلی حفظ می‌شوند؛ ادامه تحلیل همان رکورد را تکمیل می‌کند")}">ⓘ</span></div></div><div class="paa-recovery-actions"><button type="button" class="btn ghost" onclick="paaDownloadTechnicalLog(${Number(r.id)})">${paaT("⇩ دریافت گزارش فنی")}</button>${selection}</div>${entries.length?`<details class="paa-recovery-issues"><summary>${paaT("علت توقف و جزئیات (")}${entries.length.toLocaleString(paaAppearance.english?'en-GB':'fa-IR')} ${paaT("مورد")})</summary><ul>${entries.map(([key,val])=>`<li><b dir="ltr">${esc(key)}</b> — ${esc(paaIssueInfo(val?.category+' '+val?.summary).title)}</li>`).join('')}</ul></details>`:details.length?`<details class="paa-recovery-issues"><summary>${paaT("جزئیات بخش‌های ناتمام")}</summary><ul>${[...new Set(details.map(x=>paaIssueInfo(x).title))].map(title=>`<li>${esc(title)}</li>`).join('')}</ul></details>`:''}</section>`;
}

async function paaRetryAI(id,connectionId=0){
 try{await post(`/analysis/${Number(id)}/retry-ai`,connectionId?{connection_id:Number(connectionId)}:{});if(typeof paaRememberRun==='function')paaRememberRun(Number(id));if(typeof paaGlobalAnalysisTick==='function')await paaGlobalAnalysisTick();toast(paaT("درخواست ادامه تحلیل ثبت شد؛ بخش‌های موفق حفظ می‌شوند."));window._analysisTab='overview';await render();}
 catch(e){toast(e.message,'error')}
}
function paaRetryAlternativeAI(id){const chosen=Number(document.getElementById('paaAlternativeAI')?.value||0);if(!chosen){toast(paaT("اتصال جایگزین انتخاب نشده است"),'error');return}paaRetryAI(id,chosen)}
function paaDevelopmentShareButton(run) {
 if (!run.developmentShareAvailable && !run.developmentShared) return '';
 const label = run.developmentShared
  ? (paaAppearance.english ? 'Revoke development access' : 'لغو اشتراک با ایجنت توسعه')
  : (paaAppearance.english ? 'Share with development agent' : 'اشتراک با ایجنت توسعه');
 return `<button type="button" class="btn ghost" onclick="paaSetDevelopmentShare(${Number(run.id)}, ${!run.developmentShared}, this)">${esc(label)}</button>`;
}
async function paaSetDevelopmentShare(id, shared, button) {
 const message = shared
  ? (paaAppearance.english ? 'Allow the configured development agent to download Markdown for this analysis?' : 'ایجنت توسعه به فایل‌های Markdown همین نسخه از تحلیل دسترسی پیدا می‌کند. ادامه می‌دهید؟')
  : (paaAppearance.english ? 'Remove development agent access to this analysis?' : 'دسترسی ایجنت توسعه به این تحلیل لغو شود؟');
 if (!confirm(message)) return;
 button.disabled = true;
 try {
  await request(`/analysis/${id}/development-share`, {method:'PUT', body:JSON.stringify({shared})});
  await render();
 } catch (error) {
  toast(error.message,'error');
 } finally {
  button.disabled = false;
 }
}
async function analysisPage(id){const tab=new URLSearchParams(location.search).get('tab');if(tab==='review')window._analysisTab='review';const r=obj(await get(`/analysis/${id}`));const aiLinked=arr(window._connections);if(r.status==='AI_INTERRUPTED'||r.status==='NEEDS_REVIEW'){get('/ai/connections',{background:true}).then(list=>{window._connections=arr(list);if(location.pathname===`/analysis/${id}`){const panel=document.getElementById('paaRecoveryPanel');if(panel){const holder=document.createElement('div');holder.innerHTML=paaInterruptedAnalysisPanel(r,arr(list));if(holder.firstElementChild)panel.replaceWith(holder.firstElementChild)}}}).catch(()=>{});}r.reviewItems=arr(r.reviewItems);r.status=r.status||'FAILED';r.stage=r.stage||'';window._run=r;if(['QUEUED','RUNNING'].includes(r.status)){window._activeAnalysisId=Number(id)}else if(window._activeAnalysisId===Number(id)){window._activeAnalysisId=null}const a=r.analysis;let body=`<section class="page-head compact"><div><div class="breadcrumb"><span>${esc(r.documentTitle||'نتیجه تحلیل')}</span> ‹ <span>${labelStatus(r.status)}</span></div><h1>${paaT("نتیجه تحلیل")} <span class="ux-analysis-title">${esc(r.documentTitle||r.analysis?.documentTitle||'مستند بدون عنوان')}</span></h1><span class="paa-info-tip" title="${esc(stageFa(r.stage,r.status))}" tabindex="0" aria-label="${paaT("جزئیات مرحله جاری")}">ⓘ</span></div><div class="paa-detail-run-actions">${r.analysis?'<a class="btn ghost" data-nav href="/meetings?analysis='+Number(id)+'">'+paaLocalized('برگزاری جلسه','Start meeting')+'</a>':''}${r.status!=='RUNNING'&&r.status!=='QUEUED'?paaProcessingClock("analysis-completed-time",r):''}<span class="status big ${r.status.toLowerCase()}">${labelStatus(r.status)}</span>${paaRunControlButtons(r)}${paaDevelopmentShareButton(r)}</div></section>`;body+=paaAIDisplay(r,true);if(['QUEUED','RUNNING'].includes(r.status))body+=progressExperience(r);if(r.status==='FAILED'||r.status==='NEEDS_AI')body+=renderAnalysisNotices([r.error||r.stage],true)+`<section class="panel paa-technical-log"><h2>${paaT("جزئیات بخش ناموفق")}</h2><button type="button" class="btn ghost" onclick="paaDownloadTechnicalLog(${Number(r.id)})">${paaT("⇩ دانلود لاگ کامل فنی خطا")}</button></section>`;body+=paaInterruptedAnalysisPanel(r,aiLinked);body+=usageBadge(r.aiUsage,r.aiUsageOperations)+paaV170AnalysisReviewPanel(r,aiLinked);if(a){const warnings=arr(a.analysisWarnings).filter(w=>!String(w).includes('تحلیل سناریوها و قوانین در بخش')&&!String(w).includes('تحلیل ارتباطات سرویس‌ها در گروه')&&!String(w).includes('هیچ بخش تحلیل معنایی از سرویس هوش مصنوعی'));if(warnings.length)body+=renderAnalysisNotices(warnings,false);body+=`<div class="analysis-tabs">${[['overview','نمای کلی'],['services','سرویس‌ها'],['ui',paaT('UI و Ruleها')],['mapping',paaT('Mapping و Dependency')],['swaggerImpact','تغییرات Swagger'],['conflicts','مغایرت‌ها'],['enums','Enums'],['configs','Configs'],['aggregate','Aggregate'],['review',`Review ${r.reviewItems.filter(x=>x.status==='OPEN').length||''}`],['docs','مستندات'],['verification',paaLocalized('آزمون و ردیابی','Test and traceability')]].map(x=>`<button data-tab="${x[0]}" class="${window._analysisTab===x[0]||(!window._analysisTab&&x[0]==='overview')?'active':''}" onclick="setAnalysisTab('${x[0]}')">${x[1]}</button>`).join('')}</div><div id="analysisBody">${analysisTabHTML(r,window._analysisTab||'overview')}</div>`}return shell(body,'')}
function setAnalysisTab(t){window._analysisTab=t;$('#analysisBody').innerHTML=analysisTabHTML(window._run,t);applyPersianNumerals($('#analysisBody'));document.querySelectorAll('.analysis-tabs button').forEach(b=>b.classList.toggle('active',b.dataset.tab===t));if(t==='docs')loadDocs(window._run.id);if(t==='verification')paaMountVerification();if(t==='swaggerImpact')loadSwaggerImpact(window._run.id)}
function analysisTabHTML(r,t){const a=obj(r.analysis);if(!r.analysis)return'';a.services=arr(a.services);a.scenarios=arr(a.scenarios);a.uiFields=arr(a.uiFields);a.businessRules=arr(a.businessRules);a.fieldMappings=arr(a.fieldMappings);a.dependencies=arr(a.dependencies);a.conflicts=arr(a.conflicts);const s=obj(a.analysisSummary);if(t==='overview'){const cards=[[s.servicesDetected,'سرویس'],[s.scenariosDetected,paaT('سناریو')],[s.semanticMappings,'Mapping'],[s.dependencies,'Dependency'],[s.autoResolvedConflicts,paaT('حل خودکار')],[s.humanDecisionsRequired,paaT('تصمیم انسانی')]];return `<div class="stats-grid six">${cards.map(x=>`<div class="stat-card"><div class="stat-icon">✦</div><div><span>${x[1]}</span><strong>${x[0]}</strong></div></div>`).join('')}</div><section class="panel"><div class="panel-head"><h2>${paaT("سناریوهای شناسایی‌شده")}</h2></div><div class="scenario-grid">${a.scenarios.length?a.scenarios.map(x=>`<div class="scenario-card"><b>${esc(x.name)}</b><p>${esc(x.description)}</p>${(x.constraints||[]).map(c=>`<span class="constraint">${esc(c.type)}: ${esc((c.fieldRefs||[]).join(' / '))}</span>`).join('')}</div>`).join(''):("<div class=\"scenario-empty\">" + paaT("سناریوی قابل استناد از فایل مستند استخراج نشده است. وضعیت شواهد و پیام‌های تحلیل را بررسی کنید؛ از روی Swagger به‌تنهایی سناریوی کسب‌وکار ساخته نمی‌شود.") + "</div>")}</div></section>`}if(t==='services')return a.services.map(s=>`<section class="panel service-panel" style="margin-bottom:14px"><div class="panel-head"><div><span class="eyebrow">${esc(s.usageType)}</span><h2>${esc(s.businessName||s.technicalName)}</h2><code>${esc(s.effectiveContract?.method)} ${esc(s.effectiveContract?.endpoint)}</code></div></div><div class="field-split">${fieldTable('ورودی',s.requestFields)}${fieldTable('خروجی',s.responseFields)}</div></section>`).join('');if(t==='ui')return `<div class="split equal"><section class="panel"><div class="panel-head"><h2>${paaT("فیلدهای رابط کاربری")}</h2></div><div class="ui-field-list">${a.uiFields.map(f=>`<div class="ui-field"><div><b>${esc(f.businessLabel||f.technicalName)}</b><code>${esc(f.technicalName)}</code></div><div><span>${esc(f.controlType)}</span><span>${f.editable?'Editable':'Read only'}</span><strong>${Math.round((f.confidence||0)*100)}%</strong></div></div>`).join('')}</div></section><section class="panel"><div class="panel-head"><h2>Business / UI Rules</h2></div><div class="rule-list">${a.businessRules.map(x=>`<div class="rule-card"><span>${esc(x.ruleType)}</span><p>${esc(x.statement)}</p><small>Confidence ${Math.round((x.confidence||0)*100)}%</small></div>`).join('')}</div></section></div>`;if(t==='mapping')return `<div class="split equal"><section class="panel"><div class="panel-head"><h2>Field Mapping</h2></div><div class="mapping-list">${a.fieldMappings.map(m=>mapRow(m,'mapping')).join('')}</div></section><section class="panel"><div class="panel-head"><h2>Dependency Graph</h2></div><div class="mapping-list">${a.dependencies.map(m=>mapRow(m,'dependency')).join('')}</div></section></div>`;if(t==='conflicts')return `<section class="panel"><div class="panel-head"><div><h2>${paaT("مغایرت‌های Contract")}</h2><p>${paaT("اختلاف‌های فنی طبق Rulebook حل می‌شوند و فقط موارد بحرانی به Review می‌روند.")}</p></div></div><div class="conflict-list">${a.conflicts.map(c=>`<div class="conflict-row"><div class="severity ${String(c.severity).toLowerCase()}">${esc(c.severity)}</div><div><b>${esc(c.category)}</b><code>${esc(c.targetRef)}</code><p>${esc(c.comment)}</p></div><span class="resolution">${esc(c.resolution)}</span></div>`).join('')}</div></section>`;if(t==='review'){const open=r.reviewItems.filter(x=>x.status==='OPEN');return open.length?`<div class="review-list">${open.map(x=>`<div class="review-card"><div class="review-top"><div class="review-icon">✦</div><div><span>${esc(x.category)}</span><h2>${esc(x.title)}</h2></div><strong>${paaT("نیازمند تصمیم")}</strong></div><p class="review-question">${esc(x.question)}</p><textarea id="comment-${x.id}" placeholder="${paaT("توضیح اختیاری")}"></textarea><div class="review-actions">${x.options.map(o=>`<button class="btn ${o==='APPROVE'?'primary':o==='REJECT'?'danger':'ghost'}" onclick="reviewDecision(${r.id},${x.id},'${o}')">${o==='APPROVE'?'تأیید':o==='REJECT'?'رد':'ویرایش'}</button>`).join('')}</div></div>`).join('')}</div>`:`<div class="empty big">✓<h3>${paaT("مورد باز برای Review وجود ندارد")}</h3><p>${paaT("تمام تصمیم‌های انسانی تعیین تکلیف شده‌اند.")}</p></div>`}if(t==='docs')return `<div id="docsArea" class="empty big">↻<h3>${paaT("در حال بارگذاری مستندات")}</h3></div>`;return''}
function paaUIFieldLabel(f,serviceRef){const a=window._run?.analysis||{};const direct=f.uiImageLabel||f.uiEvidenceLabel||f.uiLabel;if(direct)return direct;const matches=(a.uiFields||[]).filter(u=>u.technicalName===f.technicalName&&u.businessLabel&&(!serviceRef||!u.serviceRef||u.serviceRef===serviceRef)&&(u.serviceRef||u.uiImageLabel||u.uiEvidenceLabel||u.evidence));if(matches.length===1)return matches[0].uiImageLabel||matches[0].uiEvidenceLabel||matches[0].businessLabel;return f.documentContract?.uiLabel||f.documentContract?.sourceLabel||f.businessLabel||''}
function fieldTable(title,items,serviceRef,resultService){return `<div><h3 class="table-title">${esc(title)}</h3><div class="table-wrap compact-table"><table><thead><tr><th>${paaT("فیلد فنی")}</th><th>${paaT("نوع")}</th><th>${paaT("الزامی")}</th><th>${paaT("منبع و اعتبار")}</th><th>${paaT("اینم و توضیحات")}</th></tr></thead><tbody>${items.map(f=>{const docOnly=f.evidenceSource==='API_DOC_ONLY';const type=docOnly?(f.documentContract?.dataType||f.documentContract?.sourceType||'نامشخص'):(f.effectiveContract?.dataType||'نامشخص');const fromDoc=!f.reviewedRequired&&!!f.documentContract?.requiredKnown, swaggerRequired=f.effectiveContract?.required, required=fromDoc?f.documentContract.required:swaggerRequired;const req=required==null?'نامشخص':required?paaT('اجباری'):paaT('اختیاری');const requiredNote=fromDoc&&!docOnly&&swaggerRequired!=null&&required!==swaggerRequired?'در Swagger '+(swaggerRequired?paaT('اجباری'):paaT('اختیاری'))+' است.':'';return `<tr><td><code>${esc(f.analysisFieldName||f.technicalName)}</code><small>${esc(paaUIFieldLabel(f,serviceRef))}</small></td><td><code>${esc(type)}</code></td><td>${esc(req)}</td><td>${docOnly?("<span class=\"doc-only-tag\">" + paaT(f.sourceValidationStatus==='USER_CONFIRMED_API_DOC'?'بر اساس API Doc':'فقط API Doc ـ در انتظار تأیید') + "</span>"):'<span class="swagger-tag">Swagger</span>'}</td><td><bdi>${esc(f.documentContract?.enumName||f.effectiveContract?.enumName||'')}</bdi><div>${esc(f.documentContract?.description||'')}</div><div>${esc(requiredNote)}</div></td></tr>`}).join('')}${resultService?.documentedSearch?`<tr><td>${paaT("عملیات")}</td><td colspan="4" style="white-space:pre-line">${esc(resultService.documentedGridActions?.join('\n')||paaT('عملیاتی برای این گرید در مستند ذکر نشده است.'))}</td></tr>`:''}</tbody></table></div></div>`}
function mapRow(m,type){return `<div class="map-row"><code>${esc((type==='mapping'?m.source:m.from)?.fieldRef)}</code><span>→</span><code>${esc((type==='mapping'?m.target:m.to)?.fieldRef)}</code><span>${esc(type==='mapping'?m.mappingType:m.type)}</span><strong>${Math.round((m.confidence||0)*100)}%</strong></div>`}
function editableContractRows(items=[],kind='request'){return (items||[]).map((f,i)=>`<div class="contract-edit-row" data-kind="${kind}"><input data-k="technicalName" dir="ltr" value="${esc(f.technicalName||'')}" placeholder="fieldName"><input data-k="businessLabel" value="${esc(f.businessLabel||'')}" placeholder="${paaT("عنوان")}"><select data-k="dataType"><option ${f.effectiveContract?.dataType==='string'?'selected':''}>string</option><option ${f.effectiveContract?.dataType==='integer'?'selected':''}>integer</option><option ${f.effectiveContract?.dataType==='number'?'selected':''}>number</option><option ${f.effectiveContract?.dataType==='boolean'?'selected':''}>boolean</option><option ${f.effectiveContract?.dataType==='array'?'selected':''}>array</option><option ${f.effectiveContract?.dataType==='object'?'selected':''}>object</option></select><label class="mini-check"><input data-k="required" type="checkbox" ${f.effectiveContract?.required?'checked':''}> ${paaT("الزامی")}</label><button class="icon-btn danger-soft" type="button" onclick="this.closest('.contract-edit-row').remove()">×</button></div>`).join('')}
function constraintRows(items=[]){return (items||[]).map(c=>`<div class="constraint-edit-row"><select data-k="type"><option ${c.type==='AT_LEAST_ONE'?'selected':''}>AT_LEAST_ONE</option><option ${c.type==='EXACTLY_ONE'?'selected':''}>EXACTLY_ONE</option><option ${c.type==='ALL_REQUIRED'?'selected':''}>ALL_REQUIRED</option><option ${c.type==='CONDITIONAL_REQUIRED'?'selected':''}>CONDITIONAL_REQUIRED</option><option ${c.type==='MUTUALLY_EXCLUSIVE'?'selected':''}>MUTUALLY_EXCLUSIVE</option></select><input data-k="fields" dir="ltr" value="${esc((c.fieldRefs||[]).join(', '))}" placeholder="nationalId, customerNumber"><button class="icon-btn danger-soft" type="button" onclick="this.closest('.constraint-edit-row').remove()">×</button></div>`).join('')}
function addContractRow(kind){const box=$(`#edit-${kind}-rows`);box.insertAdjacentHTML('beforeend',editableContractRows([{technicalName:'',businessLabel:'',effectiveContract:{dataType:'string',required:false}}],kind))}
function addConstraintRow(){const box=$('#edit-constraints');box.insertAdjacentHTML('beforeend',constraintRows([{type:'AT_LEAST_ONE',fieldRefs:[]}]))}
function openAggregateEditor(run,id){const item=(window._run?.reviewItems||[]).find(x=>x.id===id);const target=item?.context?.target;if(!target){toast(paaT("جزئیات Aggregate برای ویرایش در دسترس نیست. تحلیل دوباره اجرا شود."),'error');return}window._editingReview={run,id};modal(paaT("ویرایش Aggregate پیشنهادی"),`<div class="editor-intro"><span class="review-icon">✦</span><div><b>${paaT("Contract پیشنهادی قبل از تأیید قابل اصلاح است.")}</b><p>${paaT("نام، سرویس‌های مبنا، فیلدهای ورودی/خروجی و Validationها قابل ویرایش هستند.")}</p></div></div><label>${paaT("نام Aggregate")}<input id="edit-agg-name" dir="ltr" value="${esc(target.name||'')}"></label><label>${paaT("سرویس‌های مبنا")}<input id="edit-services" dir="ltr" value="${esc((target.serviceRefs||[]).join(', '))}" placeholder="SRV-A, SRV-B"></label><div class="editor-section"><div class="editor-section-head"><h4>${paaT("Contract ورودی")}</h4><button class="btn tiny ghost" type="button" onclick="addContractRow('request')">${paaT("＋ فیلد")}</button></div><div id="edit-request-rows">${editableContractRows(target.request||[],'request')}</div></div><div class="editor-section"><div class="editor-section-head"><h4>Validation</h4><button class="btn tiny ghost" type="button" onclick="addConstraintRow()">＋ Rule</button></div><div id="edit-constraints">${constraintRows(target.constraints||[])}</div></div><div class="editor-section"><div class="editor-section-head"><h4>${paaT("Contract خروجی")}</h4><button class="btn tiny ghost" type="button" onclick="addContractRow('response')">${paaT("＋ فیلد")}</button></div><div id="edit-response-rows">${editableContractRows(target.response||[],'response')}</div></div><label>${paaT("توضیح تصمیم")}<textarea id="edit-comment" placeholder="${paaT("توضیح اختیاری")}">${esc($(`#comment-${id}`)?.value||'')}</textarea></label><div class="modal-actions"><button class="btn ghost" onclick="closeModal()">${paaT("انصراف")}</button><button class="btn primary" onclick="submitAggregateEdit()">${paaT("ثبت اصلاح و تأیید")}</button></div>`,true)}
function collectContract(kind){return [...document.querySelectorAll(`#edit-${kind}-rows .contract-edit-row`)].map((row,i)=>{const technicalName=row.querySelector('[data-k=technicalName]').value.trim();const businessLabel=row.querySelector('[data-k=businessLabel]').value.trim();const dataType=row.querySelector('[data-k=dataType]').value;const required=row.querySelector('[data-k=required]').checked;return {fieldId:`EDIT-${kind.toUpperCase()}-${i+1}`,technicalName,businessLabel,roles:[kind==='request'?'REQUEST_FIELD':'RESPONSE_FIELD'],effectiveContract:{dataType,required},requestBehavior:kind==='request'?{send:true,parameterLocation:'BODY'}:undefined}}).filter(x=>x.technicalName).map(x=>{if(!x.requestBehavior)delete x.requestBehavior;return x})}
function collectConstraints(){return [...document.querySelectorAll('#edit-constraints .constraint-edit-row')].map(row=>({type:row.querySelector('[data-k=type]').value,fieldRefs:row.querySelector('[data-k=fields]').value.split(',').map(x=>x.trim()).filter(Boolean)})).filter(x=>x.fieldRefs.length)}
async function submitAggregateEdit(){const e=window._editingReview;if(!e)return;const edited={name:$('#edit-agg-name').value.trim(),serviceRefs:$('#edit-services').value.split(',').map(x=>x.trim()).filter(Boolean),request:collectContract('request'),constraints:collectConstraints(),response:collectContract('response'),reason:$('#edit-agg-reason')?.value.trim()||'',noInputReason:$('#edit-agg-no-input')?.value.trim()||''};try{await post(`/analysis/${e.run}/review/${e.id}`,{selected_option:'EDIT',comment:$('#edit-comment').value||null,edited_aggregate:edited});closeModal();toast(paaT("اصلاح Aggregate ثبت و تأیید شد"));render()}catch(err){toast(err.message,'error')}}
async function reviewDecision(run,id,opt){if(opt==='EDIT'){openAggregateEditor(run,id);return}try{await post(`/analysis/${run}/review/${id}`,{selected_option:opt,comment:$(`#comment-${id}`)?.value||null,edited_aggregate:null});toast(paaT("تصمیم ثبت شد"));render()}catch(e){toast(e.message,'error')}}async function loadDocs(run){try{const d=await get(`/analysis/${run}/documentation`);const area=$('#docsArea');if(!area)return;const ex=d.exports||[];const exportButtons=`<div class="panel" style="margin-bottom:16px"><div class="panel-head"><div><h2>${paaT("ذخیره خروجی تحلیل")}</h2><p>${paaT("فرمت موردنظر برای ذخیره گزارش جامع تحلیل انتخاب شود.")}</p></div></div><div class="toolbar">${['pdf','docx','html'].map(f=>{const e=ex.find(x=>x.format===f)||{url:`/api/analysis/${run}/export/${f}`};const label=f==='pdf'?'PDF':f==='docx'?'Word':'HTML';return `<a class="btn ${f==='pdf'?'primary':''}" href="${API}${e.url.replace('/api','')}?token=${encodeURIComponent(token())}" target="_blank">⇩ ${label}</a>`}).join('')}</div></div>`;const quality=paaTestExports(run,window._run);d.pages=arr(d.pages);if(!d.pages.length){area.className='';area.innerHTML=exportButtons+quality+("<div class=\"empty big\"><h3>" + paaT("صفحات تفصیلی هنوز آماده نیستند") + "</h3></div>");return}area.className='';area.innerHTML=exportButtons+quality+`<div class="doc-grid">${d.pages.map(p=>`<a class="doc-card" target="_blank" href="${API}${p.url.replace('/api','')}?token=${encodeURIComponent(token())}"><div class="doc-icon">▤</div><div><b>${esc(p.title)}</b><span>${esc(p.name)}</span></div><span>◉</span></a>`).join('')}</div>`}catch(e){toast(e.message,'error')}}
let paaRenderSequence=0,paaRenderFailureCount=0;async function render(){
 const end=paaBeginWait(/^\/analysis\/\d+$/.test(location.pathname)?'در حال بازکردن تحلیل':undefined);
 try{return await paaRenderPage()}finally{paaProcessingBind();end()}
}
async function paaRenderPage(){paaMeetings.leave();const sequence=++paaRenderSequence;const path=location.pathname;if(!token()&&path!='/login'){go('/login');return}if(token()&&path==='/login'){go('/workspaces');return}if(token()&&!paaWorkspace()&&path!=='/workspaces'){go('/workspaces');return}if(/^\/analysis\/\d+$/.test(path))registerAnalysisInteraction();try{let html;if(path==='/login'){html=authPage();$('#app').innerHTML=html;bindAuth();applyPersianNumerals($('#app'));document.body.classList.remove('paa-route-pending');return}else if(path==='/workspaces')html=await paaWorkspaceSelector();else if(path==='/database')html=await paaDatabasePage();else if(path==='/database/backups')html=await paaBackupPage();else if(path==='/')html=await dashboard();else if(path==='/businesses')html=await dashboardBusinessIndex();else if(path==='/runs')html=await dashboardRunList();else if(path==='/teams')html=await teamsPage();else if(path==='/swagger-compare')html=await paaSwaggerComparePage();else if(path==='/swagger-monitor/teams')html=await paaSwaggerTeamsPage();else if(path==='/swagger-monitor')html=await swaggerMonitorPage(0);else if(/^\/swagger-monitor\/\d+$/.test(path))html=await swaggerMonitorPage(Number(path.split('/')[2]));else if(/^\/teams\/\d+$/.test(path))html=await teamPage(path.split('/')[2]);else if(/^\/business\/\d+$/.test(path))html=await businessPage(path.split('/')[2]);else if(path==='/settings/email'){go('/settings');return;}else if(path==='/meetings')html=shell('<div class="meeting" id="meeting-room" aria-live="polite"></div>');else if(path==='/settings')html=await settingsPage();else if(path==='/users')html=await usersPage();else if(/^\/analysis\/\d+$/.test(path))html=await analysisPage(path.split('/')[2]);else{go('/');return}if(sequence!==paaRenderSequence||path!==location.pathname)return;paaRenderFailureCount=0;$('#app').innerHTML=html;document.body.classList.remove('paa-route-pending');applyPersianNumerals($('#app'));bindPageEvents(path);paaMeetings.bind(path);void paaLoadProfilePhoto();void paaLoadSwaggerMonitorTabs(document.getElementById('paa-sw-events'));if(typeof paaRefreshFloating==='function')paaRefreshFloating();if(typeof paaSwaggerUpdateBadge==='function')paaSwaggerUpdateBadge();if(/^\/teams\/\d+$/.test(path))restoreBusinessTree();if(/^\/business\/\d+$/.test(path))loadPreAnalysisServices(Number(path.split('/')[2]));if(/^\/analysis\/\d+$/.test(path)){paaCondenseAnalysisHints();if(window._analysisTab==='docs')loadDocs(path.split('/')[2]);if(window._analysisTab==='verification')paaMountVerification();}if(/^\/analysis\/\d+$/.test(path)&&window._analysisTab==='swaggerImpact')loadSwaggerImpact(path.split('/')[2]);if(/^\/analysis\/\d+$/.test(path)&&['QUEUED','RUNNING'].includes(window._run?.status))startAnalysisPolling(Number(path.split('/')[2]));else stopAnalysisPolling()}catch(e){if(sequence!==paaRenderSequence||path!==location.pathname)return;document.body.classList.remove('paa-route-pending');const attempt=++paaRenderFailureCount;const recoverable=!e.status||e.status>=500||e.status===408||e.status===429;const body=`<section class="panel paa-panel-inset" role="alert"><h3>${paaT("دریافت اطلاعات صفحه کامل نشد")}</h3><p>${paaT("اطلاعات و تحلیل جاری حذف نشده‌اند. می‌توانید دریافت صفحه را دوباره انجام دهید.")}</p><p dir="auto">${esc(e.message)}</p><button class="btn primary" onclick="render()">${paaT("دریافت مجدد صفحه")}</button>${e.status?`<small dir="ltr">HTTP ${Number(e.status)}</small>`:''}</section>`;$('#app').innerHTML=shell(body);applyPersianNumerals($('#app'));if(recoverable&&attempt<=2){setTimeout(()=>{if(location.pathname===path&&sequence===paaRenderSequence)render()},attempt*1500);} }}
function bindPageEvents(path){if(path==='/swagger-compare')paaBindSwaggerCompare();if(/^\/teams\/\d+$/.test(path)){const id=path.split('/')[2];$('#swaggerFile').onchange=async e=>{if(!e.target.files[0])return;try{const r=await upload(`/teams/${id}/swagger`,e.target.files[0]);toast(r.warning || (r.sanitized?paaFormat('Swagger ثبت شد و {count} بایت اضافی حذف شد.',{count:faDigits(r.discardedBytes)}):(r.status==='UNCHANGED'?'این نسخه قبلاً ثبت شده است':paaFormat('نسخهٔ {version} سوئگر ثبت شد.',{version:faDigits(r.version.versionNo)}))));render()}catch(x){toast(x.message,'error')}};$('#discoverFiles').onchange=async e=>{if(!e.target.files.length)return;const fd=new FormData();[...e.target.files].forEach(f=>fd.append('files',f));try{toast(paaT("در حال تحلیل اسناد برای پیشنهاد ساختار..."));const r=await request(`/teams/${id}/discover-businesses`,{method:'POST',body:fd});window._discovery=r.nodes;window._discoveryFiles=[...e.target.files];modal(paaT("ساختار پیشنهادی بیزنس‌ها"),`<p style="color:#8fa0ba;font-size:12px;line-height:1.8">${paaT("ساختار زیر از روی API Docهای انتخاب‌شده پیشنهاد شده است.")}</p><div class="rule-list" data-paa-paginate=".rule-card">${r.nodes.map(n=>`<div class="rule-card"><span>${esc(n.nodeType)} · ${Math.round((n.confidence||0)*100)}%</span><p style="font-size:13px;font-weight:700">${esc(n.name)}</p><small>${esc((n.sourceFiles||[]).join('، '))}</small></div>`).join('')}</div><div class="modal-actions"><button class="btn ghost" onclick="closeModal()">${paaT("انصراف")}</button><button class="btn primary" onclick="applyDiscovery(${id})">${paaT("اعمال ساختار")}</button></div>`,true)}catch(x){toast(x.message,'error')}}}if(/^\/business\/\d+$/.test(path)){const id=path.split('/')[2];$('#apiDoc').onchange=async e=>{if(e.target.files[0])try{await upload(`/businesses/${id}/sources`,e.target.files[0],{source_type:'API_DOC'});toast(paaT("API Doc ثبت شد"));render()}catch(x){toast(x.message,'error')}};$('#uiEvidence').onchange=e=>uploadUIEvidence(id,e.target);}}
async function uploadUIEvidence(id,input){
 const files=Array.from(input.files);
 input.value='';
 if(!files.length)return;
 const body=new FormData();
 body.append('source_type','UI_IMAGE');
 for(const file of files)body.append('file',file);
 input.disabled=true;
 try{
  const result=await request(`/businesses/${id}/sources`,{method:'POST',body});
  toast(paaT(result.status==='UNCHANGED'?'این تصاویر قبلاً ثبت شده‌اند.':'تصاویر UI/UX ثبت شدند.'));
  if(location.pathname===`/business/${id}`)render();
 }catch(error){toast(error.message,'error')}
 finally{input.disabled=false}
}
async function applyDiscovery(id){try{const f=new FormData();(window._discoveryFiles||[]).forEach(x=>f.append('files',x));const r=await request(`/teams/${id}/apply-discovery`,{method:'POST',body:f});closeModal();toast(paaFormat('{businesses} بیزنس و {documents} سند API Doc ثبت شد',{businesses:faDigits(r.created),documents:faDigits(r.registeredDocuments)}));window._discoveryFiles=[];render()}catch(e){toast(e.message,'error')}}

// Background polling updates only fields whose values changed: expanded cards,
// user notes, scroll position and current tab remain untouched.
let analysisPollingTimer=null,analysisPollingId=null,analysisPollingInFlight=false;
function stopAnalysisPolling(){if(analysisPollingTimer!==null)clearTimeout(analysisPollingTimer);analysisPollingTimer=null;analysisPollingId=null;analysisPollingInFlight=false;hideIdleAnalysisOrbit()}
function startAnalysisPolling(id){
 if(analysisPollingId===id&&analysisPollingTimer!==null)return;
 stopAnalysisPolling();analysisPollingId=id;analysisPollingTimer=setTimeout(()=>pollAnalysisOnce(id),2200);
}
async function pollAnalysisOnce(id){
 analysisPollingTimer=null;
 if(location.pathname!==`/analysis/${id}`||analysisPollingId!==id){stopAnalysisPolling();return}
 if(analysisPollingInFlight)return;
 analysisPollingInFlight=true;
 try{
  const state=obj(await get(`/analysis/${id}?view=progress`,{background:true}));
  if(location.pathname!==`/analysis/${id}`||analysisPollingId!==id)return;
  const prior=window._run?.status;window._run={...window._run,...state};paaProcessingSync("analysis-processing",state);
  if(!['QUEUED','RUNNING'].includes(state.status)){
   stopAnalysisPolling();await render();return;
  }
  const pct=Math.max(0,Math.min(100,Number(state.progress)||0));
  const name=document.getElementById('liveStageName');if(name)name.textContent=stageFa(state.stage);
  const percent=document.getElementById('liveProgressPercent');if(percent)percent.innerHTML=pct.toLocaleString(paaAppearance.english?'en-GB':'fa-IR')+("<small>" + paaT("٪") + "</small>");
  const fill=document.getElementById('liveProgressFill');if(fill)fill.style.width=pct+'%';
  const bar=document.querySelector('#liveProgress [role=progressbar]');if(bar)bar.setAttribute('aria-valuenow',String(pct));
  const h=document.getElementById('liveHistoryHeader');if(h)h.textContent=paaFormat('مشاهده اقدامات انجام‌شده تا این لحظه ({count}) ▾',{count:faDigits(arr(state.stageHistory).length)});
  const li=document.getElementById('liveStageList');if(li)li.innerHTML=analysisStageHistoryHTML(state.stageHistory);
  const usage=document.getElementById('liveTokenUsage');if(usage){const holder=document.createElement('div');holder.innerHTML=usageBadge(state.aiUsage,state.aiUsageOperations);const fresh=holder.firstElementChild;if(fresh){const opened=usage.querySelector('.token-operations-details')?.open;usage.replaceWith(fresh);if(opened){const d=fresh.querySelector('.token-operations-details');if(d)d.open=true}}}
  updateIdleAnalysisOrbit(pct,state.stage);applyPersianNumerals(document.getElementById('liveProgress'));
 }catch(e){/* transient network problems do not reset the UI */}
 finally{
  analysisPollingInFlight=false;
  if(analysisPollingId===id&&location.pathname===`/analysis/${id}`&&analysisPollingTimer===null)analysisPollingTimer=setTimeout(()=>pollAnalysisOnce(id),2400)
 }
}
// Idle-only ambient visualization: it displays real server progress, not fake time progress.
let lastAnalysisInteraction=Date.now(),idleAnalysisOrbit=null;
function hideIdleAnalysisOrbit(){if(idleAnalysisOrbit){idleAnalysisOrbit.remove();idleAnalysisOrbit=null}}
function registerAnalysisInteraction(){lastAnalysisInteraction=Date.now();hideIdleAnalysisOrbit()}
['pointermove','pointerdown','keydown','wheel','touchstart','focusin'].forEach(ev=>document.addEventListener(ev,registerAnalysisInteraction,{passive:true}));
function updateIdleAnalysisOrbit(pct,stage){
 if(!analysisPollingId||location.pathname!==`/analysis/${analysisPollingId}`){hideIdleAnalysisOrbit();return}
 if(Date.now()-lastAnalysisInteraction<60000){hideIdleAnalysisOrbit();return}
 if(!idleAnalysisOrbit){
  idleAnalysisOrbit=document.createElement('div');idleAnalysisOrbit.id='idleAnalysisOrbit';idleAnalysisOrbit.className='idle-analysis-orbit';
  idleAnalysisOrbit.setAttribute('role','status');idleAnalysisOrbit.innerHTML=`<div class="idle-orbit-glow"><div id="idleOrbitRing" class="idle-orbit-ring" style="--progress:0"><div class="idle-orbit-core"><strong id="idleOrbitPct">${paaT("۰٪")}</strong><small>${paaT("تحلیل در حال اجرا")}</small></div></div></div><p id="idleOrbitStage"></p><span>${paaT("با حرکت موس یا فشار یک کلید به صفحه بازگردید")}</span>`;
  idleAnalysisOrbit.addEventListener('pointermove',registerAnalysisInteraction);
  document.body.appendChild(idleAnalysisOrbit);
 }
 const v=document.getElementById('idleOrbitPct');if(v)v.textContent=pct.toLocaleString(paaAppearance.english?'en-GB':'fa-IR')+paaT('٪');
 const ring=document.getElementById('idleOrbitRing');if(ring)ring.style.setProperty('--progress',String(Math.max(0,Math.min(100,pct))));
 const s=document.getElementById('idleOrbitStage');if(s)s.textContent=stageFa(stage);
 if(typeof applyPersianNumerals==='function')applyPersianNumerals(idleAnalysisOrbit);
}

// Check idle threshold independently of the network response cadence.
setInterval(()=>{if(analysisPollingId&&window._run&&['QUEUED','RUNNING'].includes(window._run.status))updateIdleAnalysisOrbit(Number(window._run.progress)||0,window._run.stage);else hideIdleAnalysisOrbit()},1500);


// v1.7.2 compatibility label: تلاش مجدد و ادامه تحلیل

// Convert supplementary explanatory paragraphs into accessible hover/focus help;
// business facts, evidence, error details and actual analysis content are untouched.
function paaCondenseAnalysisHints(){
 if(!/^\/analysis\/\d+$/.test(location.pathname))return;
 for(const p of document.querySelectorAll('.page-head > div > p, .panel-head > div > p, .neon-progress-head > div > p')){
  const message=p.textContent.trim();if(!message || p.querySelector('button,a,input,select'))continue;
  const info=document.createElement('button');info.type='button';info.className='paa-info-tip';info.textContent='ⓘ';info.title=message;info.setAttribute('aria-label',message);info.setAttribute('data-paa-help','1');p.replaceWith(info);
 }
}

async function paaSDDDownloadAnalysis(id){return paaFileDownload(`/api/analysis/${Number(id)}/sdd/download`,undefined,true)}

// Initial navigation waits for server authorization; do not trust a stale browser token.
async function paaBootAuthAndRender(){
 const existing=token();
 const end=paaBeginWait();
 try{
 if(existing){
  try{const response=await fetch('/api/auth/me',{cache:'no-store',signal:AbortSignal.timeout(5000),headers:{Authorization:`Bearer ${existing}`}});
   if(!response.ok){clearSession();history.replaceState({},'', '/login');}
  }catch(_){clearSession();history.replaceState({},'', '/login');}
 }else if(location.pathname!=='/login'){history.replaceState({},'', '/login');}
 render();
 }finally{end()}
}

function paaLocalized(fa,en){return document.documentElement.lang.startsWith('en')?en:fa}
function paaInlineHelp(message){return `<button type="button" class="paa-info-tip" data-paa-caption="${esc(message)}" aria-label="${esc(message)}">ⓘ</button>`}
const paaCaptionTarget='.paa-info-tip[data-paa-caption],.paa-info-tip[title],[data-paa-analysis-gear]';
let paaCaptionOwner, paaCaptionAuto;
function paaHideCaption(){document.querySelector('.paa-caption')?.remove();paaCaptionOwner=null}
function paaCaption(owner, message){
 if(!owner?.isConnected || !message)return;
 paaHideCaption();paaCaptionOwner=owner;
 const bubble=document.createElement('div');bubble.className='paa-caption';bubble.setAttribute('role','tooltip');
 bubble.textContent=message;document.body.append(bubble);
 const r=owner.getBoundingClientRect(),width=bubble.offsetWidth,height=bubble.offsetHeight;
 bubble.style.left=Math.max(10,Math.min(innerWidth-width-10,r.left+(r.width-width)/2))+'px';
 bubble.style.top=(r.bottom+height+15<innerHeight?r.bottom+8:Math.max(8,r.top-height-8))+'px';
}
function paaCaptionText(owner){return owner.dataset.paaCaption||owner.dataset.paaNativeTip||owner.title||paaLocalized('قبل از انجام تحلیل می‌توانید تنظیمات تحلیل را تغییر دهید.','You can change analysis settings before starting the analysis.')}
function paaCaptionEnter(event){
 const owner=event.target.closest?.(paaCaptionTarget);if(!owner||owner===paaCaptionOwner)return;
 clearTimeout(paaCaptionAuto);
 if(owner.title){owner.dataset.paaNativeTip=owner.title;owner.removeAttribute('title');owner.dataset.paaCaption=owner.dataset.paaNativeTip}
 paaCaption(owner,paaCaptionText(owner));
}
document.addEventListener('pointerover',paaCaptionEnter);
document.addEventListener('focusin',paaCaptionEnter);
document.addEventListener('pointerout',e=>{if(paaCaptionOwner?.contains(e.target)&&!paaCaptionOwner.contains(e.relatedTarget))paaHideCaption()});
document.addEventListener('focusout',e=>{if(paaCaptionOwner?.contains(e.target))paaHideCaption()});
document.addEventListener('keydown',e=>{if(e.key==='Escape')paaHideCaption()});
document.addEventListener('scroll',paaHideCaption,true);
let paaGearSeen, paaGearNext=0;
setInterval(()=>{
 const gear=document.querySelector('[data-paa-analysis-gear]');
 if(gear!==paaGearSeen){paaGearSeen=gear;paaGearNext=Date.now()+3500}
 if(!gear||document.hidden||Date.now()<paaGearNext||paaCaptionOwner||matchMedia('(prefers-reduced-motion: reduce)').matches)return;
 const rect=gear.getBoundingClientRect();if(rect.bottom<0||rect.top>innerHeight)return;
 paaCaption(gear,paaCaptionText(gear));paaGearNext=Date.now()+24000;
 paaCaptionAuto=setTimeout(()=>{if(paaCaptionOwner===gear)paaHideCaption()},4000);
},500);
function paaChangeChoiceHelp(select){
 const tip=select.nextElementSibling,message=select.selectedOptions[0].dataset.help;
 tip.dataset.paaCaption=message;tip.setAttribute('aria-label',message);
 if(paaCaptionOwner===tip)paaCaption(tip,message);
}

function paaAvailabilityButtons(c){
 const enabled=!c.disabled;
 const label=enabled?paaLocalized('غیرفعال کردن','Disable'):paaLocalized('فعال کردن','Enable');
 const help=enabled?paaLocalized('با غیرفعال کردن، اطلاعات اتصال حفظ می‌شود و این حساب برای تحلیل بعدی انتخاب نمی‌شود.','Disable to keep credentials and exclude this account from new analyses.'):paaLocalized('با فعال کردن، این حساب دوباره برای تحلیل قابل انتخاب می‌شود.','Enable to make the account eligible for analysis again.');
 const makeDefault=enabled&&!c.isDefault&&c.status==="CONNECTED"&&c.mode!=="ENTERPRISE_CHAT"?`<button class="btn small" onclick="paaSetDefault(${Number(c.id)})">${paaLocalized("انتخاب برای تحلیل","Use for analysis")}</button>`:"";
 return `${makeDefault}<button class="btn small" onclick="paaChangeAvailability(${Number(c.id)},${!enabled})">${label}</button>${paaInlineHelp(help)}`;
}
async function paaSetDefault(id){try{await post("/ai/"+id+"/default",{});await render()}catch(e){toast(e.message,"error")}}
async function paaChangeAvailability(id,enabled){try{await post('/ai/'+id+'/availability',{enabled});await render()}catch(error){toast(error.message,'error')}}
const codeUI=paaLocalized;
function paaSettings(id){try{return JSON.parse(sessionStorage.getItem('paa-analysis-options-'+id))||{goal:'compare',priority:'auto'}}catch{return {goal:'compare',priority:'auto'}}}
function paaChoice(key,rows,selected){
 const current=rows.find(x=>x[0]===selected)||rows[0];
 return `<select id="${key}" onchange="paaChangeChoiceHelp(this)">${rows.map(([v,label,help])=>`<option value="${v}" data-help="${esc(help)}" ${v===current[0]?'selected':''}>${esc(label)}</option>`).join('')}</select>${paaInlineHelp(current[2])}`;
}
function paaAnalysisOptions(id){
 const s=paaSettings(id),t=codeUI,src=window._business.sources;
 const goals=[['compare',t('تطبیق منابع','Compare sources'),t('قرارداد منتشرشده، نیازمندی و رفتار کد را کنار هم بررسی می‌کند. اختلاف‌ها برای بررسی تحلیل‌گر ثبت می‌شوند.','Compare the published contract, documented requirements, and implementation. Disagreements are recorded for review.')],['target',t('رفتار هدف','Target behavior'),t('مستند را بر رفتار مورد انتظار متمرکز می‌کند و مواردی را که پیاده‌سازی فعلی پوشش نمی‌دهد مشخص می‌کند.','Document the intended behavior and flag requirements the current implementation does not cover.')],['current',t('وضعیت فعلی','Current behavior'),t('رفتار فعلی سرویس را با تکیه بر شواهد پیاده‌سازی ثبت می‌کند. موارد فاقد شاهد برای بررسی باقی می‌مانند.','Describe current service behavior using implementation evidence and flag claims that lack evidence.')]];
 const prefs=[['auto',t('پیشنهاد سامانه','Automatic'),t('برای هر موضوع، مرجع مناسب بر اساس نوع شاهد انتخاب می‌شود. مغایرت‌ها برای بررسی باقی می‌مانند.','Choose evidence by the type of claim. Keep conflicting evidence available for analyst review.')]];
 if(window._business.swagger)prefs.push(['swagger','Swagger',t('هنگام اختلاف دربارهٔ مسیر، ورودی یا پاسخ سرویس، قرارداد Swagger مبنای ترجیحی است.','Prefer Swagger when sources disagree about a route, request, or response.')]);
 if(src.some(x=>x.isCurrent&&x.sourceType==='API_DOC'))prefs.push(['doc','API Doc',t('هنگام اختلاف دربارهٔ قواعد و نیازمندی کسب‌وکار، تعریف API Doc در اولویت است.','Prefer the API Doc for disagreements about documented business requirements.')]);
 prefs.push(['code',t('کد بک‌اند','Backend code'),t('هنگام اختلاف دربارهٔ رفتار فعلی، شواهد استخراج‌شده از کد در اولویت‌اند. ابتدا یک منبع کد ثبت کنید.','Prefer extracted code evidence for current behavior when sources disagree. Register a code source first.')]);
 modal(t('تنظیمات تحلیل','Analysis settings'),`<div class="paa-analysis-fields"><label>${t('هدف مستند','Document goal')}<span class="paa-choice-row">${paaChoice('paaGoal',goals,s.goal)}</span></label><label>${t('اولویت مرجع','Preferred source')}<span class="paa-choice-row">${paaChoice('paaPriority',prefs,s.priority)}</span></label><button class="btn primary" onclick="sessionStorage.setItem('paa-analysis-options-${id}',JSON.stringify({goal:document.querySelector('#paaGoal').value,priority:document.querySelector('#paaPriority').value}));closeModal()">${t('ذخیره','Save')}</button></div>`);
}
const paaCodeTabs=['zip','folder','host','github','hint'];
function paaCodeCard(id,b){
 const t=codeUI,code=b.sources.find(s=>s.isCurrent&&s.sourceType==='BACKEND_CODE'),hint=b.sources.find(s=>s.isCurrent&&s.sourceType==='ANALYSIS_HINT');
 const names=[t('فایل‌های کد','Source files'),t('پوشهٔ پروژه','Project folder'),t('مسیر و Git میزبان','Host path and Git'), 'GitHub',t('سرنخ تحلیل','Analysis hint')];
 const active=paaCodeTabs.includes(window._paaCodeTab?.[id])?window._paaCodeTab[id]:'zip';
 const button=(key,i)=>`<button type="button" id="paa-tab-${key}" aria-controls="paa-pane-${key}" role="tab" class="btn small" aria-selected="${key===active}" tabindex="${key===active?0:-1}" onclick="paaSelectCodeTab(this,${id})">${names[i]}</button>`;
 const pane=(key,contents)=>`<div class="paa-code-pane" id="paa-pane-${key}" role="tabpanel" aria-labelledby="paa-tab-${key}" ${key===active?'':'hidden'}>${contents}</div>`;
 const current=(row,label)=>row?`<div class="paa-source-current"><span>${label} · <bdi>${esc(row.filename)}</bdi></span><button type="button" class="link-btn danger-text" onclick="deleteSource(${id},${row.id})">${t('حذف','Remove')}</button></div>`:'';
 const picker=(label,help,input)=>`<p>${help}</p><label class="paa-picker"><strong>${label}</strong>${input}</label>`;
 return `<section class="source-card paa-code-card"><div class="source-card-head"><div class="source-icon purple">${icon('doc')}</div><div class="paa-code-header"><h3>${t('کد بک‌اند','Backend code')}</h3>${paaInlineHelp(t('برای هر بیزنس یک منبع کد فعال است. پس از ورود موفق منبع تازه، نسخهٔ فعال عوض می‌شود. سرنخ جداگانه ذخیره می‌شود و می‌تواند همراه هر روش استفاده شود.','Each business has one active code source. A successful import replaces the active source. Analysis hints are saved separately and can accompany any source.'))}</div></div>
 ${current(code,t('منبع فعال','Active source'))}
 <div role="tablist" aria-label="${t('روش ورود کد و سرنخ','Code and hint input')}" class="paa-code-tabs" onkeydown="paaCodeTabKey(event,${id})">${paaCodeTabs.map(button).join('')}</div>
 ${pane('zip',picker(t('انتخاب فایل‌های کد','Choose source files'),t('یک یا چند فایل سورس یا بستهٔ فشردهٔ پشتیبانی‌شده را انتخاب کنید. برای ارسال ساختار پوشه‌ها، از تب پوشهٔ پروژه استفاده کنید.','Select source files or a supported archive. Use the Project folder tab to retain folder structure.'),`<input type="file" multiple onchange="paaImportSelection(this,()=>paaUploadCode(${id},this.files))">`))}
 ${pane('folder',`<p>${t('پوشهٔ اصلی یا ماژول موردنظر را بکشید و اینجا رها کنید. فقط فایل‌های کد برای تحلیل فرستاده می‌شوند.','Drop the project folder or module here. Only source files are sent for analysis.')}</p>
 <div class="paa-picker paa-folder-drop" ondragover="event.preventDefault()" ondrop="paaDropFolder(event,${id})">
 <strong>${t('رهاکردن پوشهٔ پروژه','Drop project folder')}</strong>
 <button type="button" class="btn secondary" onclick="paaPickFolder(this,${id})">${t('انتخاب پوشه','Choose folder')}</button>
 <input type="file" webkitdirectory multiple hidden onchange="paaReadFolder(${id},this).finally(()=>{this.value=''})">
 </div>`)}
 ${pane('host',`<p>${t('مخزن محلی یا سازمانی‌ای را انتخاب کنید که مدیر سامانه برای حساب شما ثبت کرده است. این مسیر روی میزبان سامانه خوانده می‌شود.','Choose a local or internal repository registered for your account. Paths are read on the application host.')}</p><button class="btn secondary" onclick="paaRepoForm(${id})">${t('انتخاب مخزن ثبت‌شده','Choose registered repository')}</button>`)}
 ${pane('github',`<form onsubmit="paaImportGitHub(event,${id})">
  <label>${t('لینک مخزن، شاخه، پوشه یا فایل کد','Repository, branch, folder or source file URL')}<input name="name" dir="ltr" required placeholder="owner/repository"></label>
  <p>${t('لینک GitHub را وارد کنید. سامانه شواهد کد را در مسیر انتخابی جست‌وجو می‌کند.','Enter a GitHub URL. The application locates source evidence within the selected path.')}</p>
  <label>${t('شاخه (اختیاری)','Branch (optional)')}<input name="branch" dir="ltr" placeholder="${t('شاخهٔ پیش‌فرض یا شاخهٔ داخل لینک','Default branch or ref from link')}"></label>
  <label>${t('توکن خواندن مخزن خصوصی','Read token for private repository')}<input name="token" type="password" autocomplete="off"></label>
  <div class="paa-hint-buttons"><a class="btn secondary" href="https://github.com/login" target="_blank" rel="noopener noreferrer">${t('ورود به GitHub','Sign in to GitHub')}</a><button type="submit" class="btn primary">${t('خواندن از GitHub','Read from GitHub')}</button>${paaInlineHelp(t('برای شاخه‌ای که در نامش اسلش دارد، نام کامل شاخه را وارد کنید. مخزن عمومی به توکن نیاز ندارد. در مخزن خصوصی از توکن با مجوز خواندن استفاده کنید.','Enter the full branch name if it contains a slash. Public repositories need no token. For private repositories, use a token with read permission.'))}</div>
 </form>`)}
 ${pane('hint',`<p>${t('نام ماژول، کلاس، مسیر سرویس یا قاعده‌ای را که تحلیل باید بررسی کند بنویسید. سرنخ به پیدا کردن شاهد کمک می‌کند و خودش مرجع قرارداد نیست.','Enter a module, class, route, or rule to investigate. The hint guides evidence discovery and does not determine the contract.')}</p>${current(hint,t('سرنخ فعال','Saved hint'))}<form onsubmit="paaSaveHint(event,${id})"><textarea class="paa-hint-text" name="hint" rows="4" maxlength="8000" aria-label="${t('متن سرنخ','Hint text')}"></textarea><div class="paa-hint-buttons"><button class="btn primary" type="submit">${t('ذخیرهٔ سرنخ','Save hint')}</button><label class="btn secondary paa-file-label">${t('افزودن پیوست‌ها','Add attachments')}<input type="file" aria-label="${t('افزودن پیوست‌ها','Add attachments')}" multiple name="attachments" onchange="paaHintSelection(this)"></label></div><p>${t('تا ۸ پیوست، هرکدام تا ۸ مگابایت و متن تا ۸٬۰۰۰ نویسه','Up to 8 attachments of 8 MB each and 8,000 characters of text')} · DOCX · TXT · MD · PDF · RTF · HTML · JSON · YAML · XML</p><ul class="paa-hint-attachments" aria-live="polite"></ul></form>`)}
 </section>`;
}
function paaSelectCodeTab(tab,id){
 const group=tab.closest('[role=tablist]');for(const button of group.querySelectorAll('[role=tab]')){
  button.setAttribute('aria-selected',button===tab);button.tabIndex=button===tab?0:-1;
  document.getElementById(button.getAttribute('aria-controls')).hidden=button!==tab;
 }
 (window._paaCodeTab ||= {})[id]=tab.id.slice(8);tab.focus();
}
function paaCodeTabKey(event,id){
 const buttons=[...event.currentTarget.querySelectorAll('[role=tab]')],i=buttons.indexOf(event.target);
 const dir=getComputedStyle(event.currentTarget).direction==='rtl'?-1:1;
 const next={Home:0,End:buttons.length-1,ArrowRight:(i+dir+buttons.length)%buttons.length,ArrowLeft:(i-dir+buttons.length)%buttons.length}[event.key];
 if(next===undefined||i<0)return;event.preventDefault();paaSelectCodeTab(buttons[next],id);
}
async function paaImportSelection(input,action){
 if(!input.files.length)return;
 const card=input.closest('.paa-code-card');
 if(card.inert){input.value='';return}
 card.inert=true;try{await action()}catch(e){toast(e.message,'error')}finally{card.inert=false;input.value=''}
}
async function paaImportGitHub(event,id){
 event.preventDefault();const form=event.currentTarget,fields=new FormData(form);
 const card=form.closest('.paa-code-card');card.inert=true;
 try{await post('/businesses/'+id+'/code-repository',{github:true,name:fields.get('name').trim(),branch:fields.get('branch').trim(),token:fields.get('token').trim()},paaCodeRequestOptions(codeUI('در حال دریافت و بررسی کد GitHub','Downloading and checking GitHub source')));await render()}catch(e){toast(e.message,'error')}finally{card.inert=false;form.elements.token.value=''}
}
function paaHintSelection(input){
 const list=input.form.querySelector('.paa-hint-attachments');
 list.replaceChildren(...Array.from(input.files,file=>{
  const item=document.createElement('li');item.textContent=file.name;item.dir='auto';return item;
 }));
}
async function paaSaveHint(event,id){
 event.preventDefault();
 const form=event.currentTarget,card=form.closest('.paa-code-card');
 const text=form.elements.hint.value.trim(),files=Array.from(form.elements.attachments.files);
 if(!text&&!files.length){toast(codeUI('متن سرنخ را بنویسید یا پیوستی انتخاب کنید.','Enter hint text or select an attachment.'),'error');return}
 if(files.length>8||files.some(file=>file.size>8*1024*1024)){toast(codeUI('حداکثر ۸ پیوست و برای هر پیوست حداکثر ۸ مگابایت مجاز است.','Select up to 8 attachments of 8 MB each.'),'error');return}
 const data=new FormData();
 data.append('hint',text);
 data.append('hint_language',codeUI('fa','en'));
 for(const file of files)data.append('file',file);
 card.inert=true;
 try{
  await request('/businesses/'+id+'/analysis-hint',{method:'POST',body:data});
  toast(codeUI('سرنخ تحلیل ذخیره شد.','Analysis hint saved.'));
  await render();
 }catch(e){toast(e.message,'error')}finally{card.inert=false}
}
async function paaUploadCode(id,files){
 if(!files.length)return;
 if(files.length>128||Array.from(files).reduce((total,file)=>total+file.size,0)>512*1024*1024)throw Error(codeUI('تعداد یا حجم فایل‌ها بیش از ظرفیت پردازش است. فقط فایل‌های ماژول مرتبط را انتخاب کنید.','The file count or size exceeds the processing limit. Select the relevant module only.'));
 const form=new FormData();
 for(const file of files)form.append('file',file);
 await paaTransferCode('/businesses/'+id+'/code-files',form);
 await render();
}
async function paaRepoForm(id){const t=codeUI;try{const repos=await get('/code/repositories');if(!repos.length){modal(t('دسترسی به مخزن','Repository access'),t('برای دسترسی، پوشهٔ Git یا مخزن مجاز باید برای حساب شما در میزبان سامانه ثبت شود. می‌توانید فایل‌های کد را هم مستقیماً بارگذاری کنید.','Register an accessible Git folder or repository for this account on the application host, or upload source files directly.'));return}
 modal(t('انتخاب مخزن','Select repository'),`<label>${t('مخزن','Repository')}<select id="paaRepo">${repos.map((r,i)=>`<option value="${i}">${esc(r.name)}</option>`).join('')}</select></label><div id="paaAccess"></div><label>${t('توکن دسترسی اختیاری','Optional access token')} ${paaInlineHelp(t('برای مخزن HTTPS خصوصی، توکن با مجوز خواندن را وارد کنید. فقط در همین درخواست استفاده می‌شود.','For a private HTTPS repository, supply a read token for this request.'))}<input type="password" id="paaRepoToken" autocomplete="off"></label><label>${t('شاخه','Branch')} ${paaInlineHelp(t('خالی بگذارید تا شاخهٔ فعلی خوانده شود.','Leave blank to read the current branch.'))}<input id="paaBranch" dir="ltr"></label><button class="btn primary" id="paaReadRepo">${t('خواندن کد','Read source')}</button>`);
 const select=document.querySelector('#paaRepo');select.onchange=()=>{const r=repos[select.value];const token=document.querySelector('#paaRepoToken');token.value='';token.parentElement.hidden=r.kind!=='https';document.querySelector('#paaAccess').innerHTML=paaInlineHelp(r.kind==='local'?t('شاخه از مخزن ثبت‌شده روی میزبان خوانده می‌شود.','Read a branch from this registered host folder.'):t('دسترسی فقط‌خواندنی مخزن انتخابی لازم است.','Read access to the selected repository is required.'))+(r.login?`<a class="btn" href="${esc(r.login)}" target="_blank" rel="noopener noreferrer">${t('ورود به سرویس Git','Sign in to Git service')}</a>`:'')};select.onchange();
 document.querySelector('#paaReadRepo').onclick=async function(){this.disabled=true;try{await post('/businesses/'+id+'/code-repository',{name:repos[select.value].name,branch:document.querySelector('#paaBranch').value.trim(),token:document.querySelector('#paaRepoToken').value},paaCodeRequestOptions(t('در حال خواندن و بررسی کد مخزن','Reading and checking repository source')));closeModal();await render()}catch(e){toast(e.message,'error')}finally{this.disabled=false}};
 }catch(e){toast(e.message,'error')}}
function paaCodeRequestOptions(waitMessage){
 return {waitMessage,signal:AbortSignal.timeout(10*60*1000)};
}
function paaTransferCode(path,form){
 const end=paaBeginWait(codeUI('در حال بارگذاری کد','Uploading source'));
 const label=$('#paa-request-wait-label');
 const update=text=>{if(label)label.textContent=text};
 return new Promise((resolve,reject)=>{
  const xhr=new XMLHttpRequest();
  xhr.open('POST',API+path);
  xhr.timeout=15*60*1000;
  if(token())xhr.setRequestHeader('Authorization','Bearer '+token());
  let percent=-1;
  xhr.upload.onprogress=event=>{
   if(!event.lengthComputable)return;
   const next=Math.floor(event.loaded/event.total*100);
   if(next!==percent){percent=next;update(codeUI('در حال بارگذاری کد','Uploading source')+' · '+faDigits(next+'%'))}
  };
  xhr.upload.onload=()=>update(codeUI('بارگذاری کامل شد. در حال استخراج شواهد کد','Upload complete. Extracting code evidence'));
  xhr.onload=()=>{
   let data;
   try{data=JSON.parse(xhr.responseText)}catch{}
   if(xhr.status>=200&&xhr.status<300&&data?.ok)resolve();
   else reject(Error(paaResponseMessage(data,'خطا در پردازش درخواست. دوباره تلاش کنید.',xhr.status)));
  };
  xhr.onerror=()=>reject(Error(codeUI('ارتباط هنگام بارگذاری قطع شد. فایل هنوز ثبت نشده است.','The connection was interrupted during upload. The file was not registered.')));
  xhr.ontimeout=()=>reject(Error(codeUI('مهلت بارگذاری یا پردازش تمام شد. وضعیت منبع فعال را بررسی کنید.','Upload or processing timed out. Check the active source status.')));
  xhr.send(form);
 }).finally(end);
}
const paaExcludedCodeFolders=/^(?:node_modules|vendor|target|build|bin|obj|dist|\.git|\.idea|\.gradle|\.next|coverage|__pycache__|generated|generated-sources)$/i;
const paaCodeExtension=/\.(?:java|kt|kts|cs|ts|tsx|js|jsx|mjs|go|py|rb|php|rs|scala|groovy|swift|c|h|cpp|hpp|sql|vue|svelte|fs|vb)$/i;
async function paaFolderImport(id,card,iterate){
 if(card.inert)return;
 card.inert=true;
 const end=paaBeginWait(codeUI('در حال پیدا کردن فایل‌های کد','Finding source files'));
 const form=new FormData();
 let count=0,total=0;
 try{
  await iterate((path,file)=>{
   if(file.size>2*1024*1024)return;
   total+=file.size;
   if(++count>150000||total>512*1024*1024)throw Error(codeUI('حجم فایل‌های کد از ظرفیت پردازش بیشتر است. فقط ماژول مرتبط را انتخاب کنید.','The project exceeds the source-processing limit. Select the relevant module only.'));
   form.append('file',file,encodeURIComponent(path));
  });
  if(!count)throw Error(codeUI('در پوشهٔ انتخابی فایل کد قابل پردازش پیدا نشد.','No supported source files were found in this folder.'));
  end();
  await paaTransferCode('/businesses/'+id+'/code-folder',form);
  await render();
 }catch(e){toast(e.message,'error')}finally{end();card.inert=false}
}
function paaReadFolder(id,input){
 const files=Array.from(input.files);
 return paaFolderImport(id,input.closest('.paa-code-card'),async append=>{
  for(const file of files){
   const path=file.webkitRelativePath;
   if(paaCodeExtension.test(file.name)&&!path.split('/').slice(0,-1).some(part=>paaExcludedCodeFolders.test(part)))append(path,file);
  }
 });
}
async function paaPickFolder(button,id){
 if(!window.showDirectoryPicker){
  button.parentElement.querySelector('input').click();
  return;
 }
 try{
  const root=await window.showDirectoryPicker({mode:'read'});
  const walk=async (directory,path,append)=>{
   for await (const entry of directory.values()){
    const name=path+'/'+entry.name;
    if(entry.kind==='directory'){
     if(!paaExcludedCodeFolders.test(entry.name))await walk(entry,name,append);
    }else if(paaCodeExtension.test(entry.name))append(name,await entry.getFile());
   }
  };
  await paaFolderImport(id,button.closest('.paa-code-card'),append=>walk(root,root.name,append));
 }catch(e){if(e.name!=='AbortError')toast(codeUI('دسترسی به پوشه برقرار نشد. پوشه را در کادر رها کنید یا فایل‌های کد را انتخاب کنید.','The folder could not be opened. Drop it in the upload area or select source files.'),'error')}
}
async function paaDropFolder(event,id){
 event.preventDefault();
 const card=event.currentTarget.closest('.paa-code-card');
 const items=Array.from(event.dataTransfer.items).filter(item=>item.kind==='file');
 const root=items.length===1?items[0].webkitGetAsEntry?.():null;
 if(!root?.isDirectory){toast(codeUI('یک پوشهٔ پروژه را در این کادر رها کنید.','Drop one project folder in this area.'),'error');return}
 const walk=async (entry,path,append)=>{
  if(entry.isFile){
   if(paaCodeExtension.test(entry.name))append(path,await new Promise((ok,fail)=>entry.file(ok,fail)));
   return;
  }
  if(paaExcludedCodeFolders.test(entry.name))return;
  const reader=entry.createReader();
  for(;;){
   const entries=await new Promise((ok,fail)=>reader.readEntries(ok,fail));
   if(!entries.length)return;
   for(const child of entries)await walk(child,path+'/'+child.name,append);
  }
 };
 await paaFolderImport(id,card,append=>walk(root,root.name,append));
}

function paaTestExports(run, result) {
 const services=arr(result?.analysis?.services);
 if(!services.length)return '';
 const t=paaLocalized;
 const option=(value,caption)=>`<option value="${value}">${esc(caption)}</option>`;
 return `<section class="panel paa-test-exports"><div class="panel-head"><div><h2>${t('خروجی‌های تست و پذیرش','Test and acceptance exports')}</h2><p>${t('برای یک سرویس یا همهٔ سرویس‌های این تحلیل، فایل مبتنی بر مستندات را دریافت کنید.','Download an evidence-based document for one service or all services in this analysis.')}</p></div></div>
 <form onsubmit="paaDownloadTestExport(event,${Number(run)})">
 <label>${t('نوع خروجی','Document type')}<select name="kind">${option('scenarios',t('سناریوهای تست','Test scenarios'))}${option('plan',t('تست‌پلن','Test plan'))}${option('acceptance',t('معیارهای پذیرش','Acceptance criteria'))}</select></label>
 <label>${t('دامنه','Scope')}<select name="service">${option('all',t('همهٔ سرویس‌های این یوزکیس','All services in this use case'))}${services.map((service,i)=>option(i+1,service.businessName||service.technicalName||service.effectiveContract?.endpoint||t('سرویس','Service')+' '+(i+1))).join('')}</select></label>
 <label>${t('فرمت فایل','File format')}<select name="format">${option('html','HTML')}${option('md','Markdown')}</select></label>
 <button type="submit" class="btn primary">⇩ ${t('ایجاد و دانلود','Generate and download')}</button></form></section>`;
}
async function paaDownloadTestExport(event,run){
 event.preventDefault();
 const form=event.currentTarget,button=form.querySelector('button[type=submit]');
 const query=new URLSearchParams(new FormData(form));
 query.set('lang',paaLocalized('fa','en'));
 button.disabled=true;
 try{await paaFileDownload('/api/analysis/'+run+'/test-documents?'+query)}finally{button.disabled=false}
}
