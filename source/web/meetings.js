const paaMeetings=(()=>{

 const L=(fa,en)=>paaLocalized(fa,en);
 const suggestions={
  team:'chair ba review',
  swagger:'api arch qa',
  models:'arch data qa',
  daily:'chair ba api qa review'
 };
 function callLimit(n,action='ask'){
  if(!n||action==='vote')return n;
  return (action==='challenge'&&n>1?2*n:n)+2;
 }
 function suggest(scope,topic,fallback){
  if(scope==='daily')return keys.slice();
  const rules=[
   [/سو[ئآا]?گر|سواگر|swagger|openapi|قرارداد|\bapi\b/i,'api arch qa'],
   [/هوش مصنوعی|مدل|توکن|\bai\b|model|token/i,'arch data qa'],
   [/امنیت|مجوز|دسترسی|secur|permission/i,'security arch'],
   [/رابط کاربر|تجربه کاربر|\bux\b|\bui\b/i,'ux ba'],
   [/کیفیت|تست|آزمون|\bqa\b|test/i,'qa review'],
   [/دیتابیس|پایگاه داده|database|\bsql\b/i,'data arch'],
   [/سناریو|scenario/i,'scenario ba qa'],
   [/مستند|document/i,'docs ba'],
   [/توسعه|develop/i,'dev arch'],
   [/تیم|team|تحلیل|analysis/i,'ba review']
  ];
  const matched=rules.filter(([rx])=>rx.test(topic)).map(([,v])=>v);
  const base=suggestions[scope]||matched.shift()||fallback;
  return [...new Set([base,...matched].join(' ').split(' '))].slice(0,scope==='daily'?7:5);
 }
 function launch(){
  const path=location.pathname;
  const args=new URLSearchParams();
  if(/^\/analysis\/\d+$/.test(path))args.set('analysis',path.split('/')[2]);
  if(/^\/teams\/\d+$/.test(path)){args.set('scope','team');args.set('team',path.split('/')[2])}
  if(path.startsWith('/swagger')){
   args.set('scope','swagger');
   const tid=new URLSearchParams(location.search).get('teamId');
   if(tid&&/^\d+$/.test(tid))args.set('team',tid);
  }
  if(path==='/settings')args.set('scope','models');
  const url='/meetings'+(args.size?'?'+args:'');
  // New tab inherits the selected session workspace. Sever the opener before navigation.
  const tab=window.open('about:blank','_blank');
  if(tab){tab.opener=null;tab.location.replace(url)}
  else if(confirm(L('مرورگر تب جدید را مسدود کرد. جلسه در همین صفحه باز شود؟','New tab blocked. Open the meeting here?')))go(url);
 }
 const roles={
  chair:['سارا','Sara','هماهنگ‌کننده','Facilitator','#52deae'],
  ba:['آرش','Arash','تحلیل کسب‌وکار','Business analysis','#95a7ff'],
  api:['نیکا','Nika','قرارداد API','API contracts','#52c8ff'],
  arch:['کاوه','Kaveh','معماری','Architecture','#efa758'],
  scenario:['رها','Raha','سناریوها','Scenarios','#ff94bc'],
  data:['امیر','Amir','داده','Data','#77e4df'],
  qa:['مهسا','Mahsa','تضمین کیفیت','Quality assurance','#cb95f8'],
  security:['پارسا','Parsa','امنیت','Security','#e59482'],
  ux:['درسا','Dorsa','تجربه کاربری','User experience','#edacdc'],
  dev:['سینا','Sina','نماینده توسعه • مشورتی','Development advisor','#b6a4ff'],
  review:['فرهاد','Farhad','بازبین کیفیت','Quality gate','#e8c568'],
  docs:['یلدا','Yalda','مستندسازی','Documentation','#5fcbc3']
 };
 const keys=Object.keys(roles);
 let profiles={};
 const name=k=>roles[k]?(profiles[k]?.name||L(...roles[k])):({host:L('شما','You'),decision:L('تصمیم میزبان','Host decision'),minutes:L('پیش‌نویس صورت‌جلسه','Draft minutes')})[k]||'';
 const job=k=>profiles[k]?.skill||L(...roles[k].slice(2));
 const icons={download:'M12 3v12m-5-5 5 5 5-5M4 16v5h16v-5',mini:'M4 19h16',expand:'M4 9V4h5m6 0h5v5M4 15v5h5m6 0h5v-5',dismiss:'M6 6l12 12M6 18L18 6',exitRoom:'M6 6l12 12M6 18L18 6',gear:'M12 2v3m0 14v3M2 12h3m14 0h3M5 5l2 2m10 10 2 2M5 19l2-2M17 7l2-2M12 5a7 7 0 1 1 0 14 7 7 0 1 1 0-14M12 10a2 2 0 1 1 0 4 2 2 0 1 1 0-4',fullscreen:'M3 9V3h6m6 0h6v6M3 15v6h6m6 0h6v-6',more:'M5 12h.2M12 12h.2M19 12h.2',files:'M5 3h10l4 4v14H5zM9 11h6m-6 4h6',endRoom:'M3 15l3-1 1-3q5-2 10 0l1 3 3 1q2-9-9-9T3 15Z'};
 const btn=(key,text,cl='ghost')=>{
  const title=esc(text.replace(/^⚙\s*/,''));
  const svg=icons[key]?`<svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="${key==='more'?4:2}" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="${icons[key]}"/></svg>`:'';
  return `<button type="button" class="btn ${cl}${svg?' mt-icon':''}" data-do="${key}" aria-label="${title}" title="${title}">${svg||text}</button>`;
 };
 const opt=(key,label,yes=false)=>`<option value="${esc(key)}" ${yes?'selected':''}>${esc(label)}</option>`;
 const label=c=>[c.label,c.provider].filter(Boolean).join(' · ');
 const q=(root,id)=>root.querySelector('[data-m="'+id+'"]');
  const status=(root,s)=>{if(s)meetingNotice(root,s);else{const note=q(root,'note');if(note)note.textContent=''}};
  const readable=text=>String(text||'')
   .replace(/\[(?:openReviewSample|service\w*|services|review|conflicts|businessRules|scenarios)[:.]?\d*\]/gi,'')
   .replace(/\bNEEDS_REVIEW\b/g,L('نیازمند بررسی','Needs review'))
   .replace(/\bAI_INTERRUPTED\b/g,L('تحلیل ناتمام','Interrupted analysis'))
   .replace(/\bFIELDS_NOT_VERIFIED_IN_SWAGGER\b/g,L('فیلدهای تأییدنشده در سوئگر','Fields not verified in Swagger'))
   .replace(/\bFAILED\b/g,L('ناموفق','Failed'))
   .replace(/\bopenReviewSample\b|\bservice\d*\[\d*\]/gi,'')
   .replace(/[ \t]{2,}/g,' ').replace(/\n{3,}/g,'\n\n').trim();
  const prose=turn=>keys.includes(turn.role)||turn.role==='minutes'?readable(turn.text):String(turn.text||'');
 const micSetupLabel=()=>L('دریافت یا ترمیم میکروفون','Set up microphone pack');
 async function setupVoices(root,button,locale,dictation=false){
  if(button.disabled)return false;
  button.disabled=true;
  try{
   const ready=await window.paaTransfers.voice(locale||L('fa','en'),dictation);
   if(ready&&root.isConnected&&dictation&&q(root,'recognizer'))q(root,'recognizer').value='whisper';
   if(ready&&root.isConnected&&!dictation&&q(root,'checkEngine'))q(root,'checkEngine').value='server';
   return ready;
  }finally{button.disabled=false}
 }
 async function daily(button){
  if(button.disabled)return;
  if(current?.pinned)return meetingNotice(current.root,L('ابتدا پنجرهٔ جلسه را ببندید.','Close the current room first.'));
  button.disabled=true;
  const workspace=sessionStorage.getItem('paa_workspace'),session=token();
  try{
   const {p,cs}=await choices();
   if(!button.isConnected||session!==token()||workspace!==sessionStorage.getItem('paa_workspace'))return;
   const selected=cs.find(c=>c.id===p.connectionId);
   if(!selected||!p.model){go('/settings');meetingNotice(document.body,L('پایین تنظیمات، مدل جلسه را انتخاب و ذخیره کن.','Save a meeting model at the bottom of Settings.'));return}
   meetingStudio.ring();
   const m=await post('/meetings',{title:L('جلسهٔ روزانه','Daily stand-up'),roles:keys.slice(),profiles:p.profiles,scope:'daily',workspaceWide:true,teamId:0,locale:L('fa','en'),connectionId:p.connectionId,model:p.model,consent:true,budget:-1,autonomous:true});
   if(session!==token()||workspace!==sessionStorage.getItem('paa_workspace'))return;
   entry=m.id;go('/meetings?room='+m.id);
  }catch(err){meetingNotice(document.body,L(err.message,'Could not start the stand-up. Check workspace access and meeting settings.'))}
  finally{button.disabled=false}
 }
 const field=(title,body)=>`<label class="mt-field">${title}${body}</label>`;
 function picker(p,cs){
  return `<div class="mt-grid">${field(L('اتصال جلسه','Meeting connection'),`<select data-m="provider">${opt('',L('انتخاب اتصال','Choose a connection'))}${cs.map(c=>opt(c.id,label(c),c.id===p.connectionId)).join('')}</select>`)}${field(L('مدل','Model'),'<select data-m="model" dir="ltr"></select>')}</div>
  ${!cs.length?`<p>${L('اتصال فعال پیدا نشد. ابتدا یک اتصال را در تنظیمات فعال کنید.','Enable a connection in AI settings first.')}</p>`:''}`;
 }
 async function choices(){
  const [p,cs]=await Promise.all([get('/meetings/settings'),get('/assistant/providers')]);
  return {p,cs:arr(cs)};
 }
 function bindPicker(root,p,cs){
  const c=q(root,'provider'),m=q(root,'model');
  let seq=0;
  async function fill(saved){
   const n=++seq,cur=cs.find(x=>x.id===Number(c.value));
   m.replaceChildren();
   status(root,'');
   const block=key=>{const el=root.querySelector(`[data-do="${key}"]`);if(el)el.disabled=!cur};
   block('save');block('start');
   if(!cur){m.disabled=true;return}
   m.disabled=false;m.add(new Option(cur.model,cur.model));
   if(saved&&saved!==cur.model){m.add(new Option(saved,saved));m.value=saved}
   try{
    const rows=await get(`/ai/${cur.id}/models`,{background:true});
    if(seq!==n||!root.isConnected)return;
    for(const row of arr(rows))if(row.id&&![...m.options].some(o=>o.value===row.id))m.add(new Option(row.name||row.id,row.id));
    if(saved&&saved!==cur.model&&!rows.some(row=>row.id===saved))status(root,L('مدل ذخیره‌شده را دوباره بررسی کنید.','Check the saved model before continuing.'));
   }catch{if(seq===n)status(root,L('فهرست مدل‌ها به‌روز نشد. اعتبار مدل هنگام ارسال بررسی می‌شود.','Model list unavailable. The server will validate the selection.'))}
  }
  c.onchange=()=>fill('');
  fill(p.model);
  return ()=>({connectionId:Number(c.value),model:m.value});
 }
 async function settings(root){
  try{
   const {p,cs}=await choices();
   if(!root.isConnected)return;
   root.innerHTML=`<h2>${L('هوش مصنوعی جلسات','Meeting AI')}</h2><p>${L('این انتخاب فقط برای جلسه‌های جدید است. مدل تحلیل، دستیار کاری و Developer تغییر نمی‌کند.','Only new meetings use this choice. Analysis, assistant and Developer remain unchanged.')}</p>
   ${picker(p,cs)}${field(L('عنوان شغلی روی کارت شما (اختیاری)','Job title on your card (optional)'),`<input data-m="job" maxlength="90" value="${esc(p.jobTitle||'')}">`)}
   <label class="mt-check"><input type="checkbox" data-m="hostEnd" ${p.requireHostEnd?'checked':''}>${L('جلسه‌های جدید، حتی دیلی خودکار، فقط با تأیید میزبان تمام شوند','Require host approval to end new meetings, including scheduled stand-ups')}</label>
   <div class="mt-bar">${btn('voiceSetup',L('دریافت صدای آفلاین','Set up offline speech'))}${btn('micSetup',micSetupLabel())}${btn('save',L('ذخیره تنظیمات جلسه','Save meeting settings'),'primary')}${btn('reset',L('پاک‌کردن انتخاب','Clear selection'))}${btn('join',L('ورود به جلسات','Open meetings'))}</div><div role="status" data-m="note"></div>`;
   const read=bindPicker(root,p,cs);
   root.onclick=async e=>{
    let action=e.target.closest('button')?.dataset.do;
    if(action==='micSetup')return setupVoices(root,e.target.closest('button'),null,true);
    if(action==='voiceSetup')return setupVoices(root,e.target.closest('button'));
    if(action==='join')return go('/meetings');
    if(!['save','reset'].includes(action))return;
    try{
     const val=action==='save'?read():{connectionId:0,model:''};
     await request('/meetings/settings',{method:'PUT',body:JSON.stringify({...val,requireHostEnd:q(root,'hostEnd').checked,profiles:p.profiles,jobTitle:q(root,'job').value.trim()})});
     if(action==='reset'){q(root,'provider').value='';q(root,'provider').onchange()}
     status(root,L('تنظیمات جلسه ذخیره شد.','Meeting settings saved.'));
    }catch(err){status(root,err.message)}
   };
  }catch{status(root,L('تنظیمات جلسه در دسترس نیست.','Meeting settings unavailable.'))}
 }
 function portrait(k){
  const i=profiles[k]?.face??keys.indexOf(k);
  return `<div aria-hidden="true" class="mt-real" data-portrait="${i}" style="--px:${i%4*100/3}%;--py:${Math.floor(i/4)*50}%"></div>`;
 }
 function host(p){
  let u=user()||{},full=u.firstNameFa||u.first_name_fa||u.fullName?.trim().split(/\s+/)[0]||L('شما','You');
  return `<article class="mt-seat mt-host"><small>${L('شما','You')}</small><span class="mt-composing">${L('در حال نوشتن','Typing')}</span><div class="mt-portrait"><span>${esc(full[0])}</span><img hidden alt="" class="paa-profile-image"><video muted playsinline hidden></video></div><b>${esc(full)}</b><span>${esc(p.jobTitle||L('میزبان','Host'))}</span></article>`;
 }
 function seats(p,rs){
  return `<div class="mt-seats">${host(p)}${rs.map(k=>`<article class="mt-seat" data-role="${k}" style="--mc:${roles[k][4]}"><small class="mt-ai">AI</small><span class="mt-indicator">${meetingTools.meter}<span class="mt-typing">${L('در حال بررسی','Thinking')}</span><span class="mt-speaking">${L('در حال صحبت','Speaking')}</span></span><span class="mt-listening">${L('شنونده','Listening')}</span>${portrait(k)}<b>${esc(name(k))}</b><span>${esc(job(k))}</span></article>`).join('')}</div>`;
 }
 let current=null,entry='';
 function leave(force=false){
  if(current?.pinned&&force!==true&&token()===current.session&&current.workspace===sessionStorage.getItem('paa_workspace')&&!['/login','/workspaces','/meetings'].includes(location.pathname))return;
  if(current?.pinned)current.root.remove();
  document.body.classList.remove('in-meeting');
  clearTimeout(watcher);watchVersion++;
  if(!current)return;
  if(current.frame)cancelAnimationFrame(current.frame);clearInterval(current.ticker);clearTimeout(current.poll);current.stop=true;current.abort?.abort();current.media?.close();current.closeCheck?.();current=null;
 }
 async function mount(root){
  leave();
  const state=current={root,stop:false};
  const query=new URLSearchParams(location.search);
  const id=query.get('room');
  try{
   if(id){
    const [m,p]=await Promise.all([get('/meetings/'+encodeURIComponent(id)),get('/meetings/settings')]);
    if(state===current&&root.isConnected){state.fresh=entry===m.id;entry='';room(state,m,p)}
   }else{
    const [cfg,rows,resources,teams]=await Promise.all([choices(),get('/meetings'),get('/assistant/resources?kind=analysis').catch(()=>[]),get('/teams').catch(()=>[])]);
    if(state===current&&root.isConnected)lobby(state,cfg,arr(rows),arr(resources),query,arr(teams));
   }
  }catch(err){
   if(root.isConnected){root.innerHTML=`<p role="alert">${esc(err.message)}</p>${btn('back',L('بازگشت','Back'))}`;root.onclick=()=>go('/meetings')}
  }
 }
 function lobby(state,{p,cs},rows,refs,query,teams){
  const {root}=state;
  if(!document.getElementById('mt-faces')){const link=document.createElement('link');link.id='mt-faces';link.rel='stylesheet';link.href='/meeting_faces.css';document.head.append(link)}
  profiles={...p.profiles};window.scrollTo(0,0);
  const preset=query.get('analysis')||'';
  const topics={
   '':L('موضوع آزاد یا یک تحلیل','Open topic or analysis'),
   team:L('سوابق تحلیل‌ها','Analysis history'),
   daily:L('فعالیت دیروز','Yesterday’s activity'),
   swagger:L('تغییرات سوئگر تیم','Team Swagger changes'),
   models:L('عملکرد مدل‌های هوش مصنوعی','AI model performance')
  };
  const initial=Object.hasOwn(suggestions,query.get('scope'))?query.get('scope'):'';
  const presetTeam=Number(query.get('team')||paaWorkspace()?.teamId||(teams.length===1?teams[0].id:0));
  const templates=[
   [L('تحلیل نیازمندی','Requirements'),'chair ba scenario qa'],[L('بررسی API','API review'),'chair api arch qa dev'],
   [L('نقد چالشی','Challenge'),'ba qa review dev'],[L('معماری','Architecture'),'arch data security dev'],
   [L('کنترل کیفیت','Quality gate'),'chair qa review'],[L('برنامه‌ریزی توسعه','Development planning'),'arch dev ba'],
   [L('تحلیل خطا','Bug investigation'),'qa api dev'],[L('تحلیل اثر تغییر','Impact analysis'),'api arch data scenario'],
   [L('ایده‌پردازی','Brainstorming'),'chair ba ux'],[L('جلسه خصوصی','Private meeting'),'api'],[L('موضوع آزاد','Open discussion'),'chair']
  ];
  root.innerHTML=`<div class="mt-bar"><h1>${L('اتاق جلسات هوشمند','AI meeting room')}</h1>${btn('settings',L('تنظیمات هوش مصنوعی','AI settings'))}</div>
   <div class="mt-split"><section class="mt-panel"><h2>${L('جلسه جدید','New meeting')}</h2>
   <div class="mt-grid">${field(L('موضوع جلسه و منبع اطلاعات','Meeting scope'),`<select data-m="scope">${Object.entries(topics).map(([v,t])=>opt(v,t,v===initial)).join('')}</select>`)}
   ${field(L('دامنه اطلاعات','Information range'),`<select data-m="team">${opt('',L('انتخاب دامنه','Choose a range'))}${opt('all',L('همهٔ تیم‌های مجاز','All accessible teams'))}${teams.map(t=>opt(t.id,t.titleFa||t.name,t.id===presetTeam)).join('')}</select>`)}</div>
   <small data-m="hint"></small>
   ${field(L('موضوع یا هدف','Topic or goal'),`<input data-m="title" maxlength="180" value="${esc(refs.find(r=>r.id===preset)?.title||'')}" placeholder="${L('مثلاً بررسی آمادگی تحلیل برای توسعه','What needs a decision?')}">`)}
   <div class="mt-grid">${field(L('قالب جلسه','Meeting template'),`<select data-m="type">${templates.map(([t],i)=>opt(i,t)).join('')}</select>`)}
   ${field(L('تحلیل پیوست','Attached analysis'),`<select data-m="source">${opt('',L('بدون پیوست','No attachment'))}${refs.map(r=>opt(r.id,r.title,r.id===preset)).join('')}</select>`)}</div>
   <details data-m="parts" class="mt-gear" hidden><summary>${L('انتخاب بخش‌های مستند، سرویس، Swagger و بازبینی','Select sections, services, Swagger and reviews')}</summary>
    <button class="btn ghost" type="button" data-m="subsetMode" aria-pressed="false">${L('انتخاب موارد مشخص','Choose specific items')}</button>
    <div data-m="items" hidden></div></details>
   <details class="mt-gear"><summary>${L('تغییر ترکیب اعضا','Edit participants')}</summary><div class="mt-bar">${btn('auto',L('انتخاب دوباره بر اساس موضوع','Suggest again'))}</div>
   <small>${L('اعضا براساس موضوع انتخاب می‌شوند. برای دعوت یا حذف، انتخاب را تغییر دهید.','Members follow the topic. Check or uncheck to override.')}</small><div class="mt-roster">${keys.map(k=>`<label title="${esc(job(k))}"><input type="checkbox" value="${k}"><span><b>${esc(name(k))}</b><small>${esc(job(k))}</small></span></label>`).join('')}</div>
   <p>${L('سینا فقط مشاور فنی این جلسه است و با ایجنت توسعه ارتباط ندارد.','Sina is a simulated advisor with no connection to the development agent.')}</p></details>
   <details class="mt-gear"><summary>${L("⚙ تنظیمات جلسه","⚙ Meeting settings")}</summary><details class="mt-person"><summary>${L('ساخت شخصیت بر پایهٔ تخصص','Customize an advisor')}</summary>
   <div class="mt-grid">${field(L('نقش پایه','Base role'),`<select data-m="persona">${keys.map(k=>opt(k,L(...roles[k].slice(2)))).join('')}</select>`)}
   ${field(L('پرتره','Portrait'),`<select data-m="face">${keys.map((k,i)=>opt(i,L(...roles[k]))).join('')}</select>`)}
   ${field(L('نام نمایشی','Display name'),'<input data-m="nick" maxlength="45">')}
   ${field(L('تخصص','Specialty'),'<input data-m="specialty" maxlength="140">')}</div>
   ${field(L('لحن و راهنمای تخصصی','Tone and focus'),'<input maxlength="160" data-m="tone">')}
   <div class="mt-bar">${btn('custom',L('ثبت شخصیت','Save advisor'))}${btn('default',L('بازگردانی نقش پایه','Restore default'))}</div></details>
   ${field(L('عمق نقد','Review depth'),`<select data-m="level">${[L('معمولی','Standard'),L('تخصصی','Specialist'),L('سخت‌گیرانه','Strict'),L('بسیار سخت‌گیرانه','Very strict'),L('نقد مخالف','Red team')].map((t,i)=>opt(i,t)).join('')}</select>`)}
   ${picker(p,cs)}
   ${field(L('بودجهٔ تقریبی کل جلسه (توکن)','Estimated meeting budget (tokens)'),`<select data-m="budget">${[-1,4000,12000,24000,48000,100000].map(n=>opt(n,n<0?L('نامحدود در جلسه','No room limit'):n,n===-1)).join('')}</select>`)}
   <small data-m="cost"></small>
   <label class="mt-check"><input type="checkbox" data-m="delegateTopic">${L('ادارهٔ این جلسهٔ گروهی تا پایان، حتی خارج از صفحه · یک تماس اضافه برای جمع‌بندی','Run this group topic to completion, even off-page · one extra call for minutes')}</label>
   <details class="mt-person" data-m="schedule"><summary>${L('برنامهٔ دیلی و جلسهٔ فوری','Daily and incident schedule')}</summary>
    <p>${L('تیم انتخابی یا همهٔ تیم‌های مجاز. با سرور روشن و ورود معتبر، خلاصهٔ مجاز برای مدل و بودجهٔ انتخابی بالا ارسال می‌شود. هر جلسه می‌تواند هزینه داشته باشد. نتیجه در جلسه‌های قبلی است.','Selected team or all accessible teams. Requires a running server and signed-in session. Shares permitted summaries using the model and budget above. Each meeting may incur charges. See Recent meetings for results.')}</p>
    <div class="mt-grid">
    ${field(L('دامنهٔ برنامه','Schedule range'),`<select data-m="scheduleTeam">${opt('',L('انتخاب دامنه','Choose a range'))}${opt('all',L('همهٔ تیم‌های مجاز','All accessible teams'))}${teams.map(t=>opt(t.id,t.titleFa||t.name,t.id===presetTeam)).join('')}</select>`)}
    ${field(L('هر روز به وقت تهران','Daily time in Tehran'),'<input type="time" data-m="dailyTime" value="09:00">')}
    </div>
    <label class="mt-check"><input data-m="dailyAuto" type="checkbox">${L('دیلی فعالیت‌های دیروز','Stand-up on yesterday’s activity')}</label>
    <label class="mt-check"><input data-m="failureAuto" type="checkbox">${L('جلسهٔ فوری برای هر تحلیل ناموفق یا متوقف‌شدهٔ جدید','Discuss each new failed or AI-interrupted analysis')}</label>
    <button type="button" class="btn ghost" data-m="saveSchedule" disabled>${L('ذخیرهٔ برنامه با مدل انتخابی','Save schedule with selected model')}</button>
    <output role="status" data-m="scheduleNote"></output>
   </details>
   <details class="mt-device-check" data-m="checkMedia">
    <summary>${L('بررسی صدا و تصویر','Check audio and video')}</summary>
    <p>${L('این بررسی جلسه‌ای نمی‌سازد. میکروفون فقط روی این دستگاه بررسی می‌شود؛ نمونهٔ گفتار به سرور محلی PAA می‌رود.','No meeting is created. The microphone stays on this device; the sample phrase is sent only to your local PAA server.')}</p>
    <div class="mt-grid">
     ${field(L('صدای نمونه','Sample voice'),`<select data-m="checkRole">${keys.map(k=>opt(k,name(k))).join('')}</select>`)}
     ${field(L('موتور پخش نمونه','Sample engine'),`<select data-m="checkEngine">${opt('server',L('صدای آفلاین PAA','PAA offline speech'))}${opt('local',L('صدای نصب‌شدهٔ ویندوز','Installed Windows voice'))}</select>`)}
    </div>
    <div class="mt-bar">
     <button type="button" class="btn ghost" data-m="checkVoice">${L('پخش نمونه','Play sample')}</button>
     <button type="button" class="btn ghost" data-m="checkMic">${L('میکروفون · ۶ ثانیه','Microphone · 6 seconds')}</button>
     <button type="button" class="btn ghost" data-m="checkCamera">${L('بررسی دوربین','Check camera')}</button>
     <button type="button" class="btn ghost" data-m="voiceSetup">${L('دریافت صدای آفلاین','Set up offline speech')}</button>
     <button type="button" class="btn ghost" data-m="micSetup">${micSetupLabel()}</button>
     <button type="button" hidden class="btn ghost" data-m="checkStop">${L('توقف','Stop')}</button>
    </div>
    <output role="status" data-m="checkStatus"></output>
    <meter min="0" max="1" hidden data-m="checkLevel" aria-label="${L('سطح صدا','Input level')}"></meter>
    <video hidden muted playsinline data-m="checkVideo"></video>
   </details>
   </details><p class="mt-disclosure" data-m="destination"></p>
   <div class="mt-bar">${btn('start',L('شروع جلسه','Start meeting'),'primary')}<span role="status" data-m="note"></span></div></section>
   <aside><div data-m="preview"></div><section class="mt-panel"><h2>${L('جلسه‌های قبلی','Recent meetings')}</h2><input data-m="search" aria-label="${L('جستجو','Search')}" placeholder="${L('جستجو بر اساس موضوع','Search by topic')}"><div data-m="history"></div></section></aside></div>`;
  const read=bindPicker(root,p,cs);
  state.closeCheck=window.paaMeetingCheck(root,keys);
  q(root,'micSetup').onclick=()=>setupVoices(root,q(root,'micSetup'),null,true);
  q(root,'voiceSetup').onclick=()=>setupVoices(root,q(root,'voiceSetup'));
  const schedule=q(root,'schedule'),savePlan=q(root,'saveSchedule'),planNote=q(root,'scheduleNote');
  function showPlan(plan){
   q(root,'scheduleTeam').value=plan.workspaceWide?'all':plan.teamId?String(plan.teamId):'';
   q(root,'dailyTime').value=plan.at||'09:00';
   q(root,'dailyAuto').checked=!!plan.daily;
   q(root,'failureAuto').checked=!!plan.incidents;
   planNote.textContent=plan.daily||plan.incidents?L('برنامه فعال است · ','Schedule active · ')+plan.model:L('زمان‌بندی خاموش است','Scheduling off');
   savePlan.disabled=false;
  }
  schedule.ontoggle=async()=>{
   if(!schedule.open||schedule.dataset.loaded)return;
   schedule.dataset.loaded='1';
   try{showPlan(await get('/meetings/schedule'))}
   catch{delete schedule.dataset.loaded;status(root,L('برنامه دریافت نشد. دوباره باز کنید.','Schedule unavailable. Reopen to retry.'))}
  };
  savePlan.onclick=async()=>{
   const range=q(root,'scheduleTeam').value;
   const body={...read(),daily:q(root,'dailyAuto').checked,incidents:q(root,'failureAuto').checked,at:q(root,'dailyTime').value,teamId:range==='all'?0:Number(range),workspaceWide:range==='all',locale:L('fa','en'),budget:Number(q(root,'budget').value)};
   savePlan.disabled=true;
   try{showPlan(await request('/meetings/schedule',{method:'PUT',body:JSON.stringify(body)}))}
   catch(err){savePlan.disabled=false;status(root,err.status===409?L('جلسه در حال اجراست. پس از توقف یا پایان دوباره ذخیره کنید.','Stop the current meeting or wait until it ends, then save again.'):L('ذخیره نشد. تیم، ساعت و مدل را بررسی کنید.','Could not save. Check team, time and model.'))}
  };
  function destination(){const choice=read();q(root,'destination').textContent=L('با شروع، اعضا خودکار با این مدل گفتگو می‌کنند و منابع انتخابی ارسال می‌شوند • ','Starting opens an automatic discussion and shares selected sources with ')+(choice.model||L('مدل انتخاب نشده','Choose a model'))}
  destination();
  function editAdvisor(){
   const k=q(root,'persona').value,v=profiles[k];
   q(root,'nick').value=name(k);q(root,'face').value=v?.face??keys.indexOf(k);
   q(root,'specialty').value=job(k);q(root,'tone').value=v?.tone||'';
  }
  q(root,'persona').onchange=editAdvisor;editAdvisor();
  const checks=Array.from(root.querySelectorAll('.mt-roster input'));
  const picked=()=>checks.filter(i=>i.checked).map(i=>i.value);
  let lastPreview;
  const preview=()=>{const list=picked();if(lastPreview===list.join())return;lastPreview=list.join();q(root,'preview').innerHTML=seats(p,list);paaShowProfilePhoto()};
  const type=q(root,'type'),scope=q(root,'scope'),team=q(root,'team'),source=q(root,'source'),title=q(root,'title');
  let defaultTitle=title.value,manual=new Map();
  const hints={
   '':L('پیوست اختیاری است. می‌توانید درباره هر موضوعی گفتگو کنید.','An analysis is optional. Discuss any topic.'),
   team:L('وضعیت تحلیل‌ها و موارد بازبینی باز در فضای فعلی','Analysis status and open reviews in this workspace'),
   swagger:L('تغییرات اخیر و نمونهٔ مسیرهای قرارداد فعال تیم برای مدل، فایل نسخه برای اعضای مجاز','Recent changes and active route samples for the model, file for authorized users'),
   models:L('مصرف، موفقیت و زمان پردازش تحلیل‌های قابل مشاهدهٔ تیم. دقت مدل اندازه‌گیری نشده است.','Usage, completion and processing time of visible team analyses. Accuracy is unmeasured.'),
   daily:L('فعالیت دیروز به وقت تهران، موانع باز، تصمیم‌های ثبت‌شده و پیشنهاد گام بعد','Yesterday in Tehran, open blockers, recorded decisions and proposed next steps')
  };
  function refresh(){
   let selected=suggest(scope.value,((scope.value||type.value!=='0')&&title.value===defaultTitle)?'':title.value,templates[type.value][1]);
   if(type.value!=='9')selected=[...new Set(['chair',...selected])];
   checks.forEach(i=>i.checked=manual.get(i.value)??(type.value==='9'?i.value==='api':selected.includes(i.value)));
   const n=picked().length;
   q(root,'cost').textContent=L('سقف فراخوانی با پیگیری‌ها • گفتگو '+callLimit(n)+'، نقد '+callLimit(n,'challenge')+'، رأی '+n,'Maximum calls including follow-ups • discussion '+callLimit(n)+', debate '+callLimit(n,'challenge')+', poll '+n);
   preview();
  }
  const parts=q(root,'parts'),subsetMode=q(root,'subsetMode'),items=q(root,'items');
  let selectionKey='',loadSequence=0;
  const version=document.createElement('select'),filter=document.createElement('input');
  version.setAttribute('aria-label',L('نسخهٔ قرارداد','Contract version'));
  filter.type='search';filter.placeholder=L('جستجو در منابع','Search sources');
  filter.setAttribute('aria-label',filter.placeholder);
  version.hidden=filter.hidden=true;items.before(version,filter);
  filter.oninput=()=>{
   const value=filter.value.toLowerCase().trim();
   for(const node of items.querySelectorAll('label'))node.hidden=!node.textContent.toLowerCase().includes(value);
  };
  async function loadItems(seq){
   items.replaceChildren();filter.value='';filter.hidden=true;
   items.textContent=L('در حال بررسی منابع…','Reading sources…');
   try{
    const rows=arr(await get('/meetings/sources?'+(scope.value==='swagger'?'swaggerTeam='+Number(team.value)+'&version='+Number(version.value||0):'analysisId='+Number(source.value))));
    if(seq!==loadSequence||!root.isConnected)return;
    const kinds={swaggerChange:L('تغییر تأییدشده','Verified change'),swagger:'Swagger',businessRules:L('قاعده','Rule'),scenarios:L('سناریو','Scenario'),conflicts:L('تعارض','Conflict'),services:L('سرویس','Service'),review:L('بازبینی','Review')};
    items.innerHTML=rows.map(v=>`<label class="mt-check"><input type="checkbox" value="${esc(v.ref)}"><span>${esc(kinds[v.kind])} · ${Number(v.position)} — <bdi>${esc(v.label)}</bdi></span></label>`).join('')||L('موردی پیدا نشد.','No items available.');
    filter.hidden=rows.length<2;filter.oninput();
   }catch{if(seq===loadSequence)items.textContent=L('دریافت منابع ممکن نشد.','Sources unavailable.')}
  };

  version.onchange=()=>loadItems(++loadSequence);
  subsetMode.onclick=async()=>{
   const seq=++loadSequence;
   items.hidden=!items.hidden;
   subsetMode.setAttribute('aria-pressed',String(!items.hidden));
   subsetMode.textContent=items.hidden?L('انتخاب موارد مشخص','Choose specific items'):L('بازگشت به گزیدهٔ پیش‌فرض','Use default excerpt');
   items.replaceChildren();version.replaceChildren();version.hidden=filter.hidden=true;
   if(items.hidden)return;
   if(scope.value==='swagger'){
    items.textContent=L('در حال بررسی نسخه‌ها…','Checking versions…');
    try{
     const versions=arr(await get('/meetings/sources?swaggerTeam='+Number(team.value)+'&versions=1'));
     if(seq!==loadSequence||!root.isConnected)return;
     version.innerHTML=opt('0',L('نسخهٔ فعال','Active version'))+versions.map(v=>opt(v.id,L('نسخهٔ ','Version ')+v.version+' · '+String(v.createdAt||'').slice(0,10))).join('');
     version.hidden=false;
    }catch{if(seq===loadSequence)items.textContent=L('نسخه‌ها در دسترس نیستند.','Versions unavailable.');return}
   }
   await loadItems(seq);
  };
  function applyScope(){
   const mode=scope.value;
   team.querySelector('[value=all]').disabled=mode==='swagger';
   if(mode==='swagger'&&team.value==='all')team.value='';
   const key=mode==='swagger'&&team.value?'swagger-'+team.value:mode?'':source.value;
   parts.hidden=!key;
   if(selectionKey!==key){
    selectionKey=key;loadSequence++;items.replaceChildren();version.hidden=filter.hidden=true;version.replaceChildren();items.hidden=true;parts.open=false;
    subsetMode.setAttribute('aria-pressed','false');subsetMode.textContent=L('انتخاب موارد مشخص','Choose specific items');
   }
   team.parentElement.hidden=!mode;source.parentElement.hidden=!!mode;
   q(root,'delegateTopic').parentElement.hidden=type.value==='9';
   type.parentElement.hidden=!!mode;
   q(root,'hint').textContent=mode&&!teams.length?L('تیم مجاز در دسترس نیست.','No team available.'):hints[mode];
   const next=mode?[topics[mode],team.value?team.selectedOptions[0].text:''].filter(Boolean).join(' · '):(source.value?source.selectedOptions[0].text:'');
   if(!title.value||title.value===defaultTitle)title.value=next.slice(0,180);
   defaultTitle=next.slice(0,180);
   refresh();
  }
  type.onchange=()=>{manual.clear();applyScope()};
  scope.onchange=()=>{manual.clear();if(scope.value)type.value='0';applyScope()};
  team.onchange=source.onchange=applyScope;
  title.oninput=()=>{refresh()};
  checks.forEach(i=>i.onchange=()=>{
   if(type.value==='9'&&i.checked)checks.forEach(x=>manual.set(x.value,x===i));
   else manual.set(i.value,i.checked);
   refresh();
  });
  applyScope();
  if(preset&&!q(root,'source').value)status(root,L('تحلیل مورد نظر در فهرست مجاز یافت نشد.','Requested analysis unavailable.'));
  const history=()=>{
   const filtered=rows.filter(m=>m.title.toLowerCase().includes(q(root,'search').value.toLowerCase()));
   q(root,'history').innerHTML=filtered.map(m=>`<button class="mt-history" data-id="${esc(m.id)}"><b>${esc(m.title)}</b><small>${m.working?L('در حال پردازش','Processing'):m.archived?L('آرشیو','Archived'):m.ended?L('پایان‌یافته','Ended'):L('ادامه جلسه','Resume')} · ${esc(new Date(m.updated).toLocaleDateString(L('fa-IR','en')))}</small></button>`).join('')||`<p>${L('جلسه‌ای پیدا نشد.','No meetings found.')}</p>`;
  };
  q(root,'search').oninput=history;history();
  const running=rows.find(row=>row.working);
  if(running)sessionStorage.setItem('mt-running',running.id);
  watchBackground(0,(id,result)=>{
   if(current!==state||!root.isConnected)return;
   const row=rows.find(r=>r.id===id);
   if(row){row.working=result.working;history()}
  });
  root.addEventListener('change',destination);
  root.onclick=async e=>{
   const b=e.target.closest('button');if(!b)return;
   if(b.dataset.id)return go('/meetings?room='+b.dataset.id);
   if(b.dataset.do==='settings')return go('/settings');
   if(['custom','default'].includes(b.dataset.do)){
    const k=q(root,'persona').value,copy={...profiles};
    if(b.dataset.do==='custom'){
     const v={name:q(root,'nick').value.trim(),face:Number(q(root,'face').value),skill:q(root,'specialty').value.trim(),tone:q(root,'tone').value.trim()};
     if(!v.name)return q(root,'nick').focus();copy[k]=v;
    }else delete copy[k];
    try{
     await request('/meetings/settings',{method:'PUT',body:JSON.stringify({...p,profiles:copy})});
     profiles=copy;editAdvisor();lastPreview=undefined;
     q(root,'checkRole').options[keys.indexOf(k)].textContent=name(k);
     const row=checks.find(i=>i.value===k).parentElement;
     row.querySelector('b').textContent=name(k);row.querySelector('small').textContent=job(k);row.title=job(k);
     refresh();status(root,L('شخصیت ذخیره شد.','Advisor saved.'));
    }catch(err){status(root,err.message)}return;
   }
   if(b.dataset.do==='auto'){manual.clear();refresh();return}
   if(b.dataset.do!=='start')return;
   if(scope.value&&!team.value)return status(root,L('ابتدا دامنهٔ اطلاعات را انتخاب کنید.','Choose an information range first.'));
   if(scope.value==='swagger'&&team.value==='all')return status(root,L('برای سوئگر، یک تیم مشخص را انتخاب کنید.','Choose one team for Swagger.'));
   if(type.value==='9'&&picked().length!==1)return status(root,L('فقط یک نفر را برای جلسه خصوصی انتخاب کنید.','Select one advisor for a private meeting.'));
   const all=team.value==='all';
   const body={...read(),profiles,autonomous:type.value!=='9'&&q(root,'delegateTopic').checked,private:type.value==='9',level:Number(q(root,'level').value),locale:L('fa','en'),analysisId:scope.value?0:Number(source.value),scope:scope.value,teamId:scope.value&&!all?Number(team.value):0,workspaceWide:!!(scope.value&&all),budget:Number(q(root,'budget').value),consent:true,title:q(root,'title').value.trim(),roles:picked()};
   if(!parts.hidden&&!items.hidden){
    if(body.scope==='swagger')body.swaggerVersionId=Number(version.value||0);
    body.picks=[...items.querySelectorAll('input:checked')].map(x=>x.value);
    if(!body.picks.length||body.picks.length>20)return status(root,L('یک تا بیست مورد انتخاب کنید.','Select 1–20 items.'));
   }
   if(!body.title||!body.roles.length||!body.connectionId||!body.model)return status(root,L('موضوع، اعضا و مدل را بررسی کنید.','Check topic, members and model.'));
   try{
    b.disabled=true;
    q(root,'checkStop').click();q(root,'checkMedia').open=false;
    const m=await post('/meetings',body);
    if(state===current){entry=m.id;meetingStudio.ring();go('/meetings?room='+m.id)}
   }catch(err){status(root,err.message)}finally{b.disabled=false}
  };
 }

 function room(state,m,p){
  const root=state.root;
  profiles=m.profiles||{};
  if(!document.getElementById('mt-faces')){const link=document.createElement('link');link.id='mt-faces';link.rel='stylesheet';link.href='/meeting_faces.css';document.head.append(link)}
  document.body.classList.add('in-meeting');
  state.session=token();state.workspace=sessionStorage.getItem('paa_workspace');
  root.classList.add('mt-stage','mt-immersive');root.dataset.motion='eco';
  const Lbl=L('ابزارهای جلسه','Meeting controls');
  root.innerHTML=`<header class="mt-head">
   <div class="mt-brand">${meetingTools.mark()}</div>
   <div class="mt-name"><div class="mt-sub"><span data-m="state"></span><bdi data-m="timer"></bdi><bdi>${esc(m.model)}</bdi> · ${L('فارسی','English')}</div>
    <h1>${esc(m.title)}</h1></div>
   <div class="mt-buttons">${btn('back',L('جلسه‌ها','Meetings'))}${btn('files',L('مستندات','Documents'))}${btn('theme',L('تغییر قالب','Theme'))}</div></header>
   <div class="mt-overview"><div>
   ${m.analysisId&&m.source?`<a data-nav href="/analysis/${Number(m.analysisId)}">${esc(m.source)}</a>`:esc(m.source||m.label||m.provider)}
   ${m.day?` · ${L('دیلی به وقت تهران','Stand-up in Tehran')} <bdi>${esc(m.day)}</bdi>`:''}</div>
   <div class="mt-cost"><span data-m="usage"></span><meter min="0" max="1" value="0" data-m="meter"></meter>${btn('budget',L('بودجه','Budget'))}</div></div>
   <div class="mt-grid-live">
    <section class="mt-floor">
     <header><span data-m="count"></span></header>
     ${seats(p,m.roles)}
     <div class="mt-latest" data-m="latest" hidden></div>
     <small data-m="motionNote" role="status"></small>
     <div data-m="captions" class="mt-captions" aria-live="polite"></div>
     <div class="mt-console"><div class="mt-bar" data-m="media"></div>
      <details data-m="sound"><summary>${L('تنظیم صدا و زیرنویس','Voice and captions')}</summary>
       <div class="mt-grid">
       ${field(L('سرعت','Speed'),'<input type="range" min="0.6" max="1.6" value="1" step=".1" data-m="rate">')}
       ${field(L('بلندی صدا','Volume'),'<input type="range" min="0" max="1" value="1" step=".1" data-m="volume">')}
       <select data-m="voiceRole" aria-label="${L('گوینده','Speaker')}"></select>
       <select data-m="voice" aria-label="${L('صدای محلی','Local voice')}"></select></div>
       <small data-m="voiceCoverage" role="status"></small>
       ${field(L('پخش پاسخ‌ها','Reply playback'),`<select data-m="playback">${opt('server',L('صدای آفلاین PAA','PAA offline speech'))}${opt('auto',L('صدای نصب‌شدهٔ ویندوز','Installed Windows voice'))}</select>`)}
       ${btn('voiceSetup',L('دریافت یا ترمیم صدای آفلاین','Set up offline speech'))}
       ${field(L('تشخیص گفتار','Speech recognition'),`<select data-m="recognizer">${opt('browser',L('محلی مرورگر','Local browser'))}${opt('whisper',L('بستهٔ میکروفون PAA','PAA microphone pack'))}</select>`)}
       ${btn('micSetup',micSetupLabel())}
       <small>${L('با بستهٔ میکروفون حداکثر ۴۵ ثانیه صحبت کن. پس از توقف، صدا برای تبدیل به متن به سرور PAA می‌رود. متن را بررسی کن و ارسال بزن.','Whisper sends the recording to your PAA server after stop. Review the transcript before sending.')}</small>
       <label class="mt-check"><input type="checkbox" checked data-m="cc">${L('زیرنویس زنده','Live captions')}</label>
      </details></div>
     <div class="mt-invite" data-m="inviteBar"><select aria-label="${L('کارشناس جدید','New participant')}" data-m="invite"></select>${btn('invite',L('دعوت کارشناس','Invite participant'))}</div>
     <div class="mt-invite" data-m="removeBar"><select aria-label="${L('عضو برای حذف','Participant to remove')}" data-m="removeMember"></select>${btn('removeMember',L('حذف عضو','Remove participant'))}</div>
    </section>
    <aside class="mt-thread">
     <h2>${L('گفتگو و تصمیم‌ها','Discussion and decisions')} <small data-m="total"></small></h2>
     <div class="mt-log" role="log" data-m="log"></div>
     <div role="status" data-m="note"></div><div class="mt-bar" data-m="controls"></div>
     <div data-m="entry" class="mt-entry">
      ${m.day?btn('standup',L('شروع دور دیلی','Start stand-up round'),'primary'):''}
      <select data-m="who" aria-label="${L('مخاطب','Address')}"></select><div data-m="subset" hidden></div>
      <textarea data-m="input" rows="2" maxlength="4000" aria-label="${L('پیام میزبان','Host message')}" placeholder="${L('سؤال یا تصمیم خود را بنویسید…','Ask a question or write a decision…')}"></textarea>
      <div class="mt-buttons">${btn('ask',L('ارسال','Send'),'primary')}${btn('decision',L('ثبت تصمیم','Record decision'))}${btn('minutes',L('جمع‌بندی','Minutes'))}</div>
      <div class="mt-buttons">${btn('vote',L('رأی مشورتی','Poll'))}${btn('challenge',L('نقد مستقل و پاسخ','Debate'))}</div>
      <label class="mt-check"><input data-m="background" type="checkbox">${L('ادامه در پس‌زمینه • حداکثر ۵ دقیقه و ۱۲ نوبت','Continue in background • up to 5 min and 12 turns')}</label>
     </div>
    </aside>
   </div>
   <div data-m="desk" class="mt-desk"></div>
   <div class="mt-bar" aria-label="${Lbl}">${btn('refresh',L('بررسی مدل‌ها','Refresh models'))}${btn('download',L('دریافت فایل جلسه','Download meeting'))}${btn('plain',L('متن ساده','Plain text'))}<div class="mt-bar" data-m="actions"></div></div>`;
  paaShowProfilePhoto();
  const input=q(root,'input');
  let busy=false;
  const live=()=>state===current&&root.isConnected;
  q(root,'motionNote').textContent='';
  state.media=window.paaMeetingMedia?.(root,()=>input,s=>status(root,s),m.locale);
  const tick=()=>{
   if(!live())return;
   const secs=Math.max(0,Math.floor(((m.ended||m.archived?Date.parse(m.updated):Date.now())-Date.parse(m.started||m.messages?.[0]?.at||m.updated))/1000))||0;
   q(root,'timer').textContent=[Math.floor(secs/3600),Math.floor(secs/60)%60,secs%60].map(n=>String(n).padStart(2,'0')).join(':');
  };
  tick();state.ticker=setInterval(tick,1000);
  function messageBody(turn){
   const text=prose(turn);
   if(!keys.includes(turn.role))return esc(text);
   const blocks=text.split(/\n{2,}/).filter(Boolean);
   return blocks.map(block=>'<p class="mt-prose" dir="'+(/[؀-ۿ]/.test(block)?'rtl':'auto')+'">'+block.split(/(\x60[^\x60\n]+\x60|(?:GET|POST|DELETE|PUT|PATCH) +\/[^\s]+|[a-zA-Z][\w./:-]*)/g).map((part,i)=>i%2?'<bdi dir="ltr">'+esc(part)+'</bdi>':esc(part)).join('')+'</p>').join('');
  }
  function contractCard(turn){
   const card=m.shared?.[turn];
   if(!card)return '';
   return '<details class="mt-contract"><summary>'+esc(L('قرارداد انتخابی · نسخهٔ ','Selected contract · version ')+card.version)+'</summary>'+[...arr(card.operations),...arr(card.changeLabels)].map(op=>'<div dir="ltr">'+esc(op)+'</div>').join('')+btn('contract-'+turn,L('دریافت همین نسخه','Download this version'))+'</details>';
  }
  const renderLog=()=>{
   const dest=q(root,'log'),nearBottom=dest.scrollHeight-dest.scrollTop-dest.clientHeight<70,expanded=Array.from(dest.querySelectorAll('.mt-contract[open] button'),b=>b.dataset.do),latest=q(root,'latest'),last=arr(m.messages).at(-1);
   if(!state.presenting){latest.hidden=!last;if(last)latest.innerHTML='<b>'+esc(name(last.role))+'</b><div dir="auto">'+messageBody(last)+'</div>'}
   q(root,'total').textContent=arr(m.messages).length+' / 120';
   dest.innerHTML=arr(m.messages).map((turn,i)=>`<article class="mt-msg mt-${esc(turn.role)}" style="--mc:${roles[turn.role]?.[4]||'var(--mt-accent)'}">
    <header><b>${esc(name(turn.role))}</b><time>${esc(new Date(turn.at).toLocaleTimeString(L('fa-IR','en'),{hour:'2-digit',minute:'2-digit'}))}</time></header><div dir="auto">${messageBody(turn)}</div>${keys.includes(turn.role)||turn.role==='minutes'?'<button type="button" class="mt-replay" data-do="replay-'+i+'" aria-label="'+esc(L('بازپخش صدای ','Replay ')+name(turn.role))+'" title="'+esc(L('بازپخش صدا','Replay audio'))+'">▶</button>':''}${contractCard(i+1)}${m.turnSources?.[i+1]?btn('proof-'+(i+1),L('بررسی شواهد نوبت ','Inspect evidence for turn ')+(i+1))+'<div hidden class="mt-proof" role="status"></div>':''}</article>`).join('')||`<div class="mt-empty">${meetingTools.mark()}<p>${L('از یک نفر یا چند نفر سؤال کنید.','Ask one or more participants a question.')}</p></div>`;
   for(const id of expanded){const card=dest.querySelector('[data-do="'+id+'"]')?.closest('details');if(card)card.open=true}
   if(state.presenting&&state.reading>=0)dest.children[state.reading]?.classList.add('mt-current-turn');
   else if(nearBottom)dest.scrollTop=dest.scrollHeight;
  };
  function updateMembers(){
   const seatsNode=root.querySelector('.mt-seats'),temp=document.createElement('div');
   temp.innerHTML=seats(p,m.roles);
   for(const node of seatsNode.querySelectorAll('[data-role]'))if(!m.roles.includes(node.dataset.role))node.remove();
   q(root,'removeMember').innerHTML=m.roles.map(k=>opt(k,name(k)+' · '+job(k))).join('');
   for(const node of temp.querySelectorAll('[data-role]'))if(!seatsNode.querySelector('[data-role="'+node.dataset.role+'"]'))seatsNode.append(node);
   const other=keys.filter(k=>!m.roles.includes(k)),who=q(root,'who'),old=who.value;
   who.innerHTML=opt('',L('همه اعضا','All members'))+m.roles.map(k=>opt(k,name(k)+' · '+job(k),k===old)).join('')+(m.roles.length>1?opt('subset',L('انتخاب چند نفر','Select several'),old==='subset'):'');
   q(root,'subset').innerHTML=m.roles.map(k=>`<label class="mt-check"><input type="checkbox" value="${k}">${esc(name(k))}</label>`).join('');
   who.onchange=()=>q(root,'subset').hidden=who.value!=='subset';who.onchange();
   q(root,'voiceRole').innerHTML=m.roles.map(k=>opt(k,name(k))).join('');
   state.media?.voices?.();
   q(root,'invite').innerHTML=other.map(k=>opt(k,name(k)+' · '+job(k))).join('');
   q(root,'count').textContent=L('حاضرین','Participants')+' · '+(m.roles.length+1);
  }
  async function perform(action,opts){
   if(busy||m.working)return false;
   busy=true;paint();
   try{await send(action,opts);return true}
   catch(e){status(root,L(e.message,'Could not save. Check the preview, access and source version.'));return false}
   finally{busy=false;if(live())paint()}
  }
  const desk=meetingTools.tools({root,q,btn,opt,name,job,keys,field,prose,read:()=>m,perform,note:s=>status(root,s)});
  const studio=meetingStudio.attach({state,root,read:()=>m,q,keys,name,job,btn,perform,live,act,leave,enterPrivate:id=>{
   entry=id;meetingStudio.ring();go('/meetings?room='+id);
  }});
  function poll(){
   clearTimeout(state.poll);
   state.poll=setTimeout(async()=>{
    if(!live())return;
    try{
     const meta=await get('/meetings/'+m.id+'/status',{background:true});
     if(!live())return;
     if(meta.working&&meta.revision===m.revision){poll();return}
     const next=await get('/meetings/'+m.id,{background:true});
     if(!live())return;
     if(next.revision<m.revision)return;
     const added=arr(next.messages).slice(arr(m.messages).length);
     const joined=next.roles.length!==m.roles.length;
     const newDraft=next.draft&&next.draft.id!==m.draft?.id;
     const wasReview=m.working&&!arr(m.pending).length;
     const reviewSaved=wasReview&&arr(next.tasks).some(t=>t.reviewDraft&&!arr(m.tasks).some(old=>old.id===t.id&&old.reviewDraft===t.reviewDraft));
     m=next;if(joined)updateMembers();renderLog();desk();paint();
     if(newDraft&&!root.classList.contains('mt-mini'))studio.panel('work');
     if((!m.ended||m.autonomous)&&!m.archived&&!document.hidden){
      for(const row of added)if(keys.includes(row.role)||row.role==='minutes')playReply(row);
     }
     if(!m.working){
      sessionStorage.removeItem('mt-running');
      if(reviewSaved)status(root,L('پیش‌نویس بررسی ذخیره شد؛ اقدام هنوز باز است.','Review draft saved; the action remains open.'));
      else if(m.workerNote&&m.workerNote!=='done')status(root,workerMessage(m.workerNote));
      else if(wasReview&&!m.workerNote)status(root,L('پردازش پایان یافت؛ وضعیت اقدام را بررسی کنید.','Processing ended; check the action status.'));
      return;
     }
    }catch(e){if(live()&&[401,403,404,409].includes(e.status))return go('/meetings');if(live())poll()}
   },1600);
  }
  let presentation=Promise.resolve();
  function playReply(row){
   const index=arr(m.messages).indexOf(row);
   presentation=presentation.then(async()=>{
    if(!live()||document.hidden)return;
    const text=prose(row),latest=q(root,'latest');state.presenting=true;state.reading=index;
    const log=q(root,'log'),msg=log.children[index];
    log.querySelector('.mt-current-turn')?.classList.remove('mt-current-turn');
    if(msg){msg.classList.add('mt-current-turn');log.scrollTop+=msg.getBoundingClientRect().top-log.getBoundingClientRect().top-6}
    root.querySelectorAll('.mt-seat[data-role]').forEach(x=>x.classList.toggle('mt-active',x.dataset.role===row.role));
    latest.hidden=false;latest.innerHTML='<b>'+esc(name(row.role))+'</b><div dir="auto">'+messageBody({...row,text})+'</div>';
    const started=performance.now();await state.media?.speak({...row,text},keys);
    const dwell=Math.min(15500,Math.max(2350,text.length*54))-(performance.now()-started);
    if(dwell>0)await new Promise(resolve=>setTimeout(resolve,dwell));
    state.presenting=false;
    if(live()){
     log.children[index]?.classList.remove('mt-current-turn');
     root.querySelectorAll('.mt-seat.mt-active').forEach(x=>x.classList.remove('mt-active'));
    }
    if(m.autonomous&&m.ended&&!state.replay&&row.role==='minutes')state.media?.close();
   }).catch(()=>{state.presenting=false});
   return presentation
  }
  const paint=(speaker='')=>{
   const pending=m.pending?.length,closed=m.ended||m.archived,waiting=m.questionTo==='host',working=m.working;
   if(working){speaker=m.pending?.[0]||'';sessionStorage.setItem('mt-running',m.id);poll()}
   const awaitingEnd=m.requireHostEnd&&!working&&!pending&&arr(m.messages).at(-1)?.role==='minutes';
   q(root,'state').textContent=awaitingEnd&&!closed?L('منتظر پایان توسط میزبان','Awaiting host closure'):working?L('در حال پردازش','Processing'):closed?L('پایان‌یافته','Ended'):waiting?L('منتظر شما','Your turn'):L('جلسه زنده','Live meeting');
   q(root,'state').classList.toggle('mt-online',!closed);
   root.querySelectorAll('.mt-seat[data-role]').forEach(x=>x.classList.toggle('mt-active',x.dataset.role===(state.presenting?m.messages?.[state.reading]?.role:speaker)));
   q(root,'controls').innerHTML=working?btn('stop',L('توقف پردازش','Stop processing')):busy?btn('pause',L('قطع پاسخ','Interrupt'))+btn('pauseRound',L('مکث پس از نوبت','Pause after turn')):(pending||waiting)&&!closed?(!waiting?btn('resume',L('ادامه','Resume'),'primary')+btn('background',L('پس‌زمینه','Background')):'')+btn('skip',L('لغو ادامهٔ دور','Skip round')):'';
   q(root,'entry').hidden=closed;
   const spend=m.usage?.totalTokens||0,estimated=m.estimatedTokens||0;
   const reported=m.usage?.measuredRequests?spend:L('نامشخص','unknown');
   q(root,'usage').textContent=L('گزارش‌شده ','Reported ')+reported+(estimated?L(' · تخمینی ',' · estimated ')+estimated:'')+L(' · مانده ',' · left ')+Math.max(0,m.budget-spend-estimated)+' / '+m.budget;
   if(m.budget<0)q(root,'usage').textContent=L('بدون سقف داخلی • ','No room limit • ')+L('گزارش‌شده ','Reported ')+reported+L(' • برآوردی ',' • estimated ')+estimated;
   q(root,'meter').hidden=m.budget<0;q(root,'meter').value=m.budget<0?0:Math.min(1,(spend+estimated)/m.budget);
   const budget=root.querySelector('[data-do="budget"]');
   budget.hidden=closed;budget.disabled=busy||working;
   const ask=root.querySelector('[data-do="ask"]');
   ask.textContent=waiting?L('پاسخ به ','Reply to ')+name(m.askedBy):L('ارسال','Send');
   q(root,'entry').querySelectorAll('button,select').forEach(b=>b.disabled=busy||working||(waiting?b!==ask:!!pending));
   q(root,'removeBar').hidden=closed||m.private||m.roles.length<2;
   root.querySelector('[data-do="removeMember"]').disabled=busy||working||!!pending||waiting;
   q(root,'inviteBar').hidden=closed||m.private||m.roles.length>=keys.length;
   root.querySelector('[data-do="invite"]').disabled=busy||working||!!pending||waiting;
   q(root,'media').hidden=closed;q(root,'sound').hidden=false;
   if(closed){
    if(m.autonomous&&m.ended&&!m.archived)state.media?.stopCapture();
    else state.media?.close();
   }
   q(root,'actions').innerHTML=busy||working?'':`${!closed?btn('finish',L('پایان جلسه','End meeting'),'mt-end'):''}${m.archived?btn('restore',L('بازگردانی','Restore')):btn('archive',L('آرشیو','Archive'))+btn('rename',L('تغییر نام','Rename'))}${btn('delete',L('حذف جلسه','Delete meeting'))}`;
   studio.sync(busy);
   q(root,'note').textContent=speaker?name(speaker)+L(' در حال بررسی است…',' is thinking…'):closed?L('جلسه بسته است.','Meeting closed.'):waiting?name(m.askedBy)+L(' از شما سؤال دارد.',' has a question for you.'):pending&&m.workerNote?workerMessage(m.workerNote):pending?L('نوبت بعدی','Next participant')+' · '+name(m.pending[0]):'';
  };
  async function send(action,more={}){
   const abort=state.abort=new AbortController();
   const timer=setTimeout(()=>abort.abort(),m.provider==='DOTIN_ENTERPRISE'?305000:155000);
   try{
    const next=await post('/meetings/'+m.id,{action,revision:m.revision,locale:m.locale||L('fa','en'),...more},{background:true,signal:abort.signal});
    if(!live())return;
    if(action==='delete')return go('/meetings');
    const added=arr(next.messages).slice(arr(m.messages).length),joined=next.roles.length!==m.roles.length;
    const newDraft=next.draft&&next.draft.id!==m.draft?.id;
    m=next;profiles=m.profiles||{};
    if(joined||['invite','removeMember','renameAdvisor'].includes(action))updateMembers();renderLog();desk();
    if(newDraft&&['decision','next'].includes(action)&&!root.classList.contains('mt-mini'))studio.panel('work');
    if(action==='approve')studio.receipt(m.receipts?.at(-1));
    if(action==='invite'&&more.text)await playReply(m.messages.at(-1));
    if(['next','minutes'].includes(action))for(const row of added)await playReply(row);
   }finally{clearTimeout(timer)}
  }
  async function act(key){
   if(studio.handle(key))return;
   if(key==='micSetup')return setupVoices(root,root.querySelector('[data-do=micSetup]'),m.locale,true);
   if(key==='voiceSetup'){
    if(await setupVoices(root,root.querySelector('[data-do=voiceSetup]'),m.locale)&&live()){
     q(root,'playback').value='server';state.media?.enable?.(s=>status(root,s));
    }
    return
   }
   if(key.startsWith('replay-')){
    const i=Number(key.slice(7)),row=m.messages?.[i];
    if(!row||!state.media)return;
    const button=root.querySelector('[data-do="'+key+'"]');
    if(state.replay!=null){state.media.silence();return}
    if(state.presenting)return status(root,L('بعد از پایان این نوبت بازپخش کن.','Replay after this turn.'));
    state.replay=i;
    button.textContent='■';button.title=L('توقف پخش','Stop playback');button.setAttribute('aria-label',button.title);
    state.media.enable(s=>status(root,s));
    try{await state.media.speak({...row,text:prose(row)},keys)}
    finally{state.replay=null;if(live()){if(m.ended||m.archived)state.media.close();renderLog()}}
    return
   }
   if(key.startsWith('contract-')){
    const card=m.shared?.[Number(key.slice(9))];
    if(card)await paaFileDownload('/api/teams/'+Number(card.team)+'/swagger-monitor/versions/'+Number(card.id)+'/download');
    return
   }
   if(key.startsWith('proof-')){
    const turn=Number(key.slice(6)),panel=q(root,'log').children[turn-1]?.querySelector('.mt-proof');
    if(!panel)return;
    if(!panel.hidden){panel.hidden=true;panel.replaceChildren();return}
    panel.hidden=false;panel.textContent=L('در حال بررسی…','Checking…');
    try{
     const data=await get('/meetings/'+m.id+'/evidence?turn='+turn,{background:true});
     if(!live()||!panel.isConnected||panel.hidden)return;
     panel.replaceChildren();
     const refs=new Set(m.messages[turn-1].text.match(/\[[a-zA-Z]+:\d+\]/g)||[]);
     const add=(key,value)=>{
      const row=document.createElement('details'),head=document.createElement('summary'),body=document.createElement('pre');
      head.textContent=key;head.dir='ltr';body.dir='auto';body.textContent=typeof value==='string'?value:JSON.stringify(value,null,2);
      row.open=refs.has(key);row.append(head,body);panel.append(row);
     };
     if(data.excerpt)add(L('گزیدهٔ منبع','Excerpt'),data.excerpt);
     for(const [k,v] of Object.entries(data.evidence||{})){
      if(Array.isArray(v))v.forEach((item,i)=>add('['+k+':'+i+']',item));
      else add(k,v);
     }
    }catch{panel.textContent=L('نسخه یا دسترسی منبع تغییر کرد.','Source version or access changed.')}
    return;
   }
   if(key==='back'){leave(true);return go('/meetings')}
   if(key==='theme')return paaAppearance.toggleTheme();
   if(key==='stop'){
    try{await post('/meetings/'+m.id,{action:'stop'})}
    catch{if(live())status(root,L('توقف تأیید نشد. اتصال را بررسی کنید.','Stop was not confirmed. Check your connection.'))}
    return;
   }
   if(key==='pause'){state.stop=true;state.abort?.abort();state.media?.silence();return}
   if(key==='download'){studio.panel('report');return}
   if(key==='plain'){
    try{
     const fresh=await get('/meetings/'+m.id,{background:true});
     if(!live())return;
     if(fresh.revision!==m.revision)return status(root,L('جلسه تغییر کرده است. دوباره باز کنید.','Meeting changed. Reopen before downloading.'));
    }catch{return live()&&status(root,L('دسترسی جلسه تأیید نشد.','Meeting access could not be verified.'))}
    const docs=arr(m.documentHistory).filter(d=>d.state==='approved').map(d=>`${L('مستند تأییدشده','Approved document')} · ${d.title}\n${d.text}`);
    const body=[m.title,[m.label,m.model,m.source].filter(Boolean).join(' · '),...arr(m.messages).map(t=>`${name(t.role)}  ${t.at}\n${prose(t)}`),...docs].join('\n\n');
    const a=document.createElement('a');a.href=URL.createObjectURL(new Blob(['\ufeff',body],{type:'text/plain;charset=utf-8'}));a.download='meeting.txt';a.click();setTimeout(()=>URL.revokeObjectURL(a.href),3000);return;
   }
   if(key==='refresh'){
    try{const rows=arr(await get(`/ai/${m.connectionId}/models`));status(root,rows.some(v=>v.id===m.model)?L('مدل موجود است.','Model available.'):L('مدل در فهرست نیست.','Model missing.'))}catch(err){status(root,err.message)}
    return;
   }
   if(key==='files'){studio.panel('work');return}
   if(key==='pauseRound'){state.stop=true;return}
   if(busy||m.working||!key)return;
   let budget,round=key==='standup';
   if(round)key='ask';
   if(key==='budget'){
    const value=prompt(L('صفر برای نامحدود یا ۴۰۰۰ تا ۱۰۰۰۰۰ توکن','0 for no room limit or 4,000 to 100,000 tokens'),Math.max(0,m.budget));
    if(value===null)return;
    budget=Number(value.replace(/[۰-۹]/g,c=>c.charCodeAt(0)-1776));
    if(value.trim()==='')return;if(budget===0)budget=-1;else if(!Number.isInteger(budget)||budget<4000||budget>100000)return status(root,L('بودجه نامعتبر است.','Invalid budget.'));
   }
   if(key==='removeMember'&&!confirm(L('این عضو از دورهای بعدی حذف شود؟ گفتگوهای قبلی حفظ می‌شوند.','Remove this participant from future rounds? Past messages will remain.')))return;
   if(['delete','finish','skip'].includes(key)&&!confirm(({delete:L('جلسه و تاریخچه حذف شوند؟','Delete this meeting and transcript?'),finish:L('جلسه پایان یابد؟','End the meeting?'),skip:L('نوبت‌های باقی‌مانده لغو شوند؟','Skip remaining turns?')})[key]))return;
   if(key==='ask'&&m.questionTo==='host')key='answer';
   if(!round&&['ask','answer','vote','challenge','decision'].includes(key)&&!input.value.trim()){input.focus();return}
   const title=key==='rename'?prompt(L('موضوع','Title'),m.title):'';
   if(key==='rename'&&!title?.trim())return;
   let report={};
   if(key==='ask'&&!round){
    const original=input.value.trim();
    try{
     const prepared=await studio.prepare(original,q(root,'who').value);
     if(!prepared||!live()||input.value.trim()!==original)return;
     if(prepared==='joined'){input.value='';input.oninput();return}
     report=await studio.report(original);
     if(!report||input.value.trim()!==original)return;
    }catch{status(root,L('گزارش دریافت نشد.','Could not load report.'));return}
   }
   if(busy||!live())return;
   busy=true;state.stop=false;
   let problem='';
   try{
    paint(key==='minutes'?'minutes':'');
    if(key!=='resume'){
     const text=round?L('هر بخش به‌ترتیب از کارهای ثبت‌شده دیروز، مشکلات، راه‌حل‌های ثبت‌شده و گام بعد گزارش کوتاه بدهد.','Each area, report yesterday’s recorded work, blockers, documented fixes and next steps.'):input.value.trim();
     let target=round?'':q(root,['invite','removeMember'].includes(key)?key:'who').value;
     const subset=target==='subset'?[...q(root,'subset').querySelectorAll('input:checked')].map(i=>i.value):[];
     if(target==='subset'&&!subset.length&&['ask','vote','challenge'].includes(key)){problem=L('مخاطب را انتخاب کنید.','Choose participants.');return}
     const documentRequest=key==='ask'&&/(مستند|صورت[ ‌-]?جلسه|document|minutes)/i.test(text)&&/(تغییر|ویرایش|به[ ‌]?روز|پیوست|ایجاد|اصلاح|update|edit|attach|create)/i.test(text);
     if(documentRequest&&!target&&m.roles.includes('docs')&&!m.roles.some(k=>text.toLowerCase().includes(name(k).toLowerCase())))target='docs';
     if(documentRequest&&m.draft){studio.panel('work');return}
     await send(key,{...report,title,text:['ask','answer','vote','challenge','decision'].includes(key)?text:'',budget,target:target==='subset'?'':target,roles:subset,documentRequest});
     if(['ask','answer','vote','challenge','decision'].includes(key)&&text===input.value.trim()){input.value='';input.oninput()}
     if(m.pending?.length&&['ask','answer','vote','challenge'].includes(key)&&q(root,'background').checked&&!state.stop)await send('background');
    }
    while(live()&&!state.stop&&['ask','resume','vote','challenge','answer','openDiscussion'].includes(key)&&!m.working&&m.questionTo!=='host'&&m.pending?.length){
     paint(m.pending[0]);await send('next');
    }
   }catch(err){
    problem=state.stop?L('متوقف شد. وضعیت ذخیره‌شده را بررسی کنید.','Paused. Check saved progress.'):L('جلسه مکث کرد. ','Paused. ')+(paaAppearance.english?(err.message?.includes('بودجه')?'Adjust the token budget or skip remaining turns.':'Check connection, access and source version.'):err.message);
    if(live()){
     try{const latest=await get('/meetings/'+m.id,{background:true});if(live()){m=latest;updateMembers();renderLog();desk()}}
     catch(syncError){if([401,403,404,409].includes(syncError.status)&&live())return go('/meetings')}
    }
   }finally{
    busy=false;
    if(live()){paint();if(problem)status(root,problem)}
   }
  }
  root.onclick=e=>{const key=e.target.closest('button[data-do]')?.dataset.do;if(key)void act(key)};
  input.onkeydown=e=>{if(e.key==='Enter'&&(e.ctrlKey||e.metaKey)&&(!m.pending?.length||m.questionTo==='host')){e.preventDefault();void act('ask')}};
  input.oninput=()=>root.querySelector('.mt-host').classList.toggle('mt-writing',!!input.value.trim());
  updateMembers();renderLog();desk();paint();studio.start();
  if(state.fresh&&m.autonomous&&!document.hidden&&!m.archived){
   if(m.ended)state.media?.enable();
   for(const row of arr(m.messages))if(keys.includes(row.role)||row.role==='minutes')playReply(row);
  }
 }
 function workerMessage(note){
  switch(note){
   case 'permission':return L('اعتبار اتصال و مجوز مدل را بررسی کن. نوبت حفظ شد.','Check credentials and model permissions. Turn saved.');
   case 'length':return L('پاسخ مدل ناقص بود. سقف خروجی مدل را بررسی کن.','Incomplete response. Check the model output limit.');
   case 'empty':return L('مدل متن پاسخ نداد.','No text received from the model.');
   case 'request':return L('سرویس درخواست را نپذیرفت. تنظیمات مدل را بررسی کن.','The service rejected the request. Check model settings.');
   case '429':return L('محدودیت درخواست مدل (۴۲۹). کمی بعد ادامه دهید.','Model rate limit (429). Resume later.');
   case 'disconnect':return L('ارتباط با مدل قطع شد. برای تلاش دوباره ادامه دهید.','Model connection lost. Resume to retry.');
   case 'provider':return L('مدل پاسخ نداد. اتصال را بررسی کنید.','No model response. Check the connection.');
   case 'budget':return L('بودجه کافی نیست.','Adjust the token budget.');
   case 'question':return L('جلسه منتظر پاسخ شماست.','The meeting needs your reply.');
   case 'done':return L('دور جلسه تکمیل شد.','Meeting round complete.');
   default:return L('دور جلسه متوقف شد.','Meeting round paused.');
  }
 }
 let watcher,watchVersion=0;
 function watchBackground(attempt=0,onFinish){
  clearTimeout(watcher);
  const marker=sessionStorage.getItem('mt-running'),version=++watchVersion;
  if(!marker||!token()||!/^[a-f0-9]{32}$/.test(marker))return;
  const valid=()=>version===watchVersion&&marker===sessionStorage.getItem('mt-running')&&!!token();
  watcher=setTimeout(async()=>{
   if(!valid())return;
   try{
    const latest=await get('/meetings/'+marker+'/status',{background:true});
    if(!valid())return;
    if(latest.working)return watchBackground(0,onFinish);
    sessionStorage.removeItem('mt-running');
    onFinish?.(marker,latest);
    toast(workerMessage(latest.workerNote));
   }catch(e){
    if(!valid())return;
    if([401,403,404,409].includes(e.status))sessionStorage.removeItem('mt-running');
    else watchBackground(Math.min(3,attempt+1),onFinish);
   }
  },Math.min(30000,4500*2**attempt));
 }
 function bind(path){
  const root=document.getElementById('meeting-room');
  if(path==='/meetings'&&root)void mount(root);
  if(path!=='/meetings'&&path!=='/login'&&path!=='/workspaces')watchBackground();
  if(path==='/settings'){
   const settingsRoot=document.getElementById('meeting-settings');
   if(settingsRoot)void settings(settingsRoot);
  }
 }
 window.addEventListener('pagehide',()=>leave(true));
 window.addEventListener('storage',e=>{if(current&&(e.key==='paa_token'||!e.key)){leave(true);location.reload()}});
 window.addEventListener('keydown',e=>{
  if(!e.repeat&&e.ctrlKey&&e.altKey&&e.code==='KeyM'&&document.getElementById('mt-launch')){
   e.preventDefault();launch();
  }
 });
 return {bind,leave,launch,suggest,callLimit,daily};

})();

function meetingNotice(root,message){
 if(!message||!root?.isConnected)return;
 const active=document.querySelector('dialog.paa-transfer[open]');
 if(active){
  active.addEventListener('close',()=>meetingNotice(root,message),{once:true});
  return;
 }
 let box=document.querySelector('dialog.mt-notice');
 if(!box){
  box=document.createElement('dialog');box.className='mt-notice';box.setAttribute('role','alertdialog');
  const close=document.createElement('button');
  close.type='button';close.title=paaLocalized('بستن پیام','Dismiss message');close.setAttribute('aria-label',close.title);close.textContent='×';
  close.onclick=()=>box.close();
  box.onclose=()=>box.remove();
  box.append(document.createElement('span'),close);document.body.append(box);
 }
 box.firstChild.textContent=message;
 box.setAttribute('aria-label',message);
 if(!box.open)box.showModal();
}
