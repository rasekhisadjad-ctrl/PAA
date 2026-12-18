const paaMeetings=(()=>{

 const L=(fa,en)=>paaLocalized(fa,en);
 const suggestions={
  team:'chair ba review',
  swagger:'api arch qa',
  models:'arch data qa',
  daily:'chair ba api qa review'
 };
 function suggest(scope,topic,fallback){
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
 const name=k=>roles[k]?L(...roles[k]):({host:L('شما','You'),decision:L('تصمیم میزبان','Host decision'),minutes:L('پیش‌نویس صورت‌جلسه','Draft minutes')})[k]||'';
 const job=k=>L(...roles[k].slice(2));
 const btn=(key,text,cl='ghost')=>`<button type="button" class="btn ${cl}" data-do="${key}">${text}</button>`;
 const opt=(key,label,yes=false)=>`<option value="${esc(key)}" ${yes?'selected':''}>${esc(label)}</option>`;
 const label=c=>[c.label,c.provider].filter(Boolean).join(' · ');
 const q=(root,id)=>root.querySelector('[data-m="'+id+'"]');
 const status=(root,s)=>{if(q(root,'note'))q(root,'note').textContent=s};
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
   <div class="mt-bar">${btn('save',L('ذخیره تنظیمات جلسه','Save meeting settings'),'primary')}${btn('reset',L('پاک‌کردن انتخاب','Clear selection'))}${btn('join',L('ورود به جلسات','Open meetings'))}</div><div role="status" data-m="note"></div>`;
   const read=bindPicker(root,p,cs);
   root.onclick=async e=>{
    let action=e.target.closest('button')?.dataset.do;
    if(action==='join')return go('/meetings');
    if(!['save','reset'].includes(action))return;
    try{
     const val=action==='save'?read():{connectionId:0,model:''};
     await request('/meetings/settings',{method:'PUT',body:JSON.stringify({...val,jobTitle:q(root,'job').value.trim()})});
     if(action==='reset'){q(root,'provider').value='';q(root,'provider').onchange()}
     status(root,L('تنظیمات جلسه ذخیره شد.','Meeting settings saved.'));
    }catch(err){status(root,err.message)}
   };
  }catch{root.textContent=L('تنظیمات جلسه در دسترس نیست.','Meeting settings unavailable.')}
 }
 function portrait(k){
  const i=keys.indexOf(k),long=[0,2,4,6,8,11].includes(i),color=roles[k][4];
  const skin=['#cd8567','#e8af83','#b46d52','#efb592'][i%4];
  const hair=['#342333','#512f2d','#291f2a','#352524','#58312c','#283143','#483240','#241d26','#63392c','#252130','#627080','#492831'][i];
  return `<svg class="mt-avatar" viewBox="0 0 128 126" aria-hidden="true">
   <circle cx="64" cy="61" r="52" fill="${color}" opacity=".13"/>
   <g class="mt-face">${long?`<path fill="${hair}" d="M25 92Q31 75 29 49C29 -3 100 -4 99 51L104 94Q63 108 25 92"/>`:''}
   <path fill="${skin}" d="M53 74h22v25H53z"/>
   <ellipse cx="64" cy="53" rx="29" ry="35" fill="${skin}"/>
   <path fill="${hair}" d="${long?'M34 62C20 7 78 -5 92 27Q99 41 93 66L88 49Q77 46 69 27Q56 43 40 44Z':'M35 61L30 33Q26 9 58 13Q85 4 96 24Q101 31 92 61L86 37Q64 41 47 33L40 40Z'}"/>
   ${[1,5,7,10].includes(i)?`<path fill="${hair}" opacity=".79" d="M36 58Q48 81 63 71Q82 80 92 57Q88 91 64 91Q40 91 36 58"/>`:''}
   <g fill="#282236"><circle cx="52" cy="54" r="2.6"/><circle cx="76" cy="54" r="2.6"/></g>
   <path d="M45 47q7 -3 13 0M70 47q6 -3 13 0" fill="none" stroke="${hair}" stroke-width="2.2" stroke-linecap="round"/>
   ${[0,3,5,10].includes(i)?'<g fill="none" stroke="#262535" stroke-width="2"><circle cx="51" cy="55" r="10"/><circle cx="77" cy="55" r="10"/><path d="M61 54h6"/></g>':''}
   <path d="M63 56l-2 8 5 1" stroke="#9e5343" fill="none"/>
   <path class="mt-lips" d="M56 71q8 6 16 0q-8 9 -16 0" fill="#792f35" stroke="#792f35"/></g>
   <path d="M9 126Q13 98 50 91L64 98 78 91Q115 95 120 126" fill="${color}"/>
   <path fill="#142335" d="M48 91L64 98 80 91 67 126H60Z"/></svg>`;
 }
 function host(p){
  let u=user()||{},full=[u.firstNameFa,u.lastNameFa].filter(Boolean).join(' ')||u.fullName||L('شما','You');
  return `<article class="mt-seat mt-host"><small>${L('شما • میزبان','You • Host')}</small><div class="mt-portrait"><span>${esc(full[0])}</span><img hidden alt="" class="paa-profile-image"><video muted playsinline hidden></video></div><b>${esc(full)}</b><span>${esc([p.jobTitle,paaWorkspaceLabel()].filter(Boolean).join(' · '))}</span></article>`;
 }
 function seats(p,rs){
  return `<div class="mt-seats">${host(p)}${rs.map(k=>`<article class="mt-seat" data-role="${k}" style="--mc:${roles[k][4]}"><small>AI</small>${portrait(k)}<b>${name(k)}</b><span>${job(k)}</span></article>`).join('')}</div>`;
 }
 let current=null;
 function leave(){
  if(!current)return;
  current.stop=true;current.abort?.abort();current.media?.close();current=null;
 }
 async function mount(root){
  leave();
  const state=current={root,stop:false};
  const query=new URLSearchParams(location.search);
  const id=query.get('room');
  try{
   if(id){
    const [m,p]=await Promise.all([get('/meetings/'+encodeURIComponent(id)),get('/meetings/settings')]);
    if(state===current&&root.isConnected)room(state,m,p);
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
  window.scrollTo(0,0);
  const preset=query.get('analysis')||'';
  const topics={
   '':L('موضوع آزاد یا یک تحلیل','Open topic or analysis'),
   team:L('وضعیت و تحلیل‌های تیم','Team status and analyses'),
   swagger:L('تغییرات سوئگر تیم','Team Swagger changes'),
   models:L('عملکرد مدل‌های هوش مصنوعی','AI model performance'),
   daily:L('دیلی تیم','Team stand-up')
  };
  const initial=Object.hasOwn(suggestions,query.get('scope'))?query.get('scope'):'';
  const presetTeam=Number(query.get('team')||paaWorkspace()?.teamId||(teams.length===1?teams[0].id:0));
  const templates=[
   [L('تحلیل نیازمندی','Requirements'),'chair ba scenario qa'],[L('بررسی API','API review'),'chair api arch qa dev'],
   [L('نقد چالشی','Challenge'),'ba qa review dev'],[L('معماری','Architecture'),'arch data security dev'],
   [L('کنترل کیفیت','Quality gate'),'chair qa review'],[L('برنامه‌ریزی توسعه','Development planning'),'arch dev ba'],
   [L('تحلیل خطا','Bug investigation'),'qa api dev'],[L('تحلیل اثر تغییر','Impact analysis'),'api arch data scenario'],
   [L('ایده‌پردازی','Brainstorming'),'chair ba ux'],[L('دیلی تیم','Team stand-up'),'chair ba api qa review'],
   [L('جلسه خصوصی','Private meeting'),'api'],[L('موضوع آزاد','Open discussion'),'chair']
  ];
  root.innerHTML=`<div class="mt-bar"><h1>${L('اتاق جلسات هوشمند','AI meeting room')}</h1>${btn('settings',L('تنظیمات هوش مصنوعی','AI settings'))}</div>
   <div class="mt-split"><section class="mt-panel"><h2>${L('جلسه جدید','New meeting')}</h2>
   <div class="mt-grid">${field(L('موضوع جلسه و منبع اطلاعات','Meeting scope'),`<select data-m="scope">${Object.entries(topics).map(([v,t])=>opt(v,t,v===initial)).join('')}</select>`)}
   ${field(L('تیم','Team'),`<select data-m="team">${opt('',L('انتخاب تیم','Select team'))}${teams.map(t=>opt(t.id,t.titleFa||t.name,t.id===presetTeam)).join('')}</select>`)}</div>
   <small data-m="hint"></small>
   ${field(L('موضوع یا هدف','Topic or goal'),`<input data-m="title" maxlength="180" value="${esc(refs.find(r=>r.id===preset)?.title||'')}" placeholder="${L('مثلاً بررسی آمادگی تحلیل برای توسعه','What needs a decision?')}">`)}
   <div class="mt-grid">${field(L('قالب جلسه','Meeting template'),`<select data-m="type">${templates.map(([t],i)=>opt(i,t)).join('')}</select>`)}
   ${field(L('تحلیل پیوست','Attached analysis'),`<select data-m="source">${opt('',L('بدون پیوست','No attachment'))}${refs.map(r=>opt(r.id,r.title,r.id===preset)).join('')}</select>`)}</div>
   <div class="mt-bar"><h3>${L('اعضای جلسه','Participants')}</h3>${btn('auto',L('انتخاب دوباره بر اساس موضوع','Suggest again'))}</div>
   <small>${L('اعضا براساس موضوع انتخاب می‌شوند. برای دعوت یا حذف، انتخاب را تغییر دهید.','Members follow the topic. Check or uncheck to override.')}</small><div class="mt-roster">${keys.map(k=>`<label title="${job(k)}"><input type="checkbox" value="${k}"><span><b>${name(k)}</b><small>${job(k)}</small></span></label>`).join('')}</div>
   <p>${L('سینا فقط مشاور فنی این جلسه است و با ایجنت توسعه ارتباط ندارد.','Sina is a simulated advisor with no connection to the development agent.')}</p>
   ${picker(p,cs)}
   ${field(L('بودجهٔ تقریبی کل جلسه (توکن)','Estimated meeting budget (tokens)'),`<select data-m="budget">${[4000,12000,24000,48000,100000].map(n=>opt(n,n,n===24000)).join('')}</select>`)}
   <small data-m="cost"></small>
   <label class="mt-check"><input type="checkbox" data-m="consent">${L('برای ارسال موضوع، گفتگو و خلاصهٔ داده‌های انتخابی به مدل بالا مجوز دارم و موافقم.','I am authorized and consent to sending this topic, discussion and selected evidence summary to the model above.')}</label>
   <div class="mt-bar">${btn('start',L('شروع جلسه','Start meeting'),'primary')}<span role="status" data-m="note"></span></div></section>
   <aside><div data-m="preview"></div><section class="mt-panel"><h2>${L('جلسه‌های قبلی','Recent meetings')}</h2><input data-m="search" aria-label="${L('جستجو','Search')}" placeholder="${L('جستجو بر اساس موضوع','Search by topic')}"><div data-m="history"></div></section></aside></div>`;
  const read=bindPicker(root,p,cs);
  const checks=Array.from(root.querySelectorAll('.mt-roster input'));
  const picked=()=>checks.filter(i=>i.checked).map(i=>i.value);
  let lastPreview;
  const preview=()=>{const list=picked();if(lastPreview===list.join())return;lastPreview=list.join();q(root,'preview').innerHTML=seats(p,list);paaShowProfilePhoto()};
  const type=q(root,'type'),scope=q(root,'scope'),team=q(root,'team'),source=q(root,'source'),title=q(root,'title');
  let defaultTitle=title.value,manual=new Map();
  const hints={
   '':L('پیوست اختیاری است. می‌توانید درباره هر موضوعی گفتگو کنید.','An analysis is optional. Discuss any topic.'),
   team:L('وضعیت تحلیل‌ها و موارد بازبینی باز در فضای فعلی','Analysis status and open reviews in this workspace'),
   swagger:L('چهار رویداد اخیر، نمونه تغییرات و وضعیت اعتبار مقایسه','Four recent events, examples and verification status'),
   models:L('مصرف، موفقیت و زمان پردازش تحلیل‌های قابل مشاهدهٔ تیم. دقت مدل اندازه‌گیری نشده است.','Usage, completion and processing time of visible team analyses. Accuracy is unmeasured.'),
   daily:L('فعالیت دیروز به وقت تهران، موانع باز، تصمیم‌های ثبت‌شده و پیشنهاد گام بعد','Yesterday in Tehran, open blockers, recorded decisions and proposed next steps')
  };
  function refresh(){
   const selected=suggest(scope.value,((scope.value||type.value!=='0')&&title.value===defaultTitle)?'':title.value,templates[type.value][1]);
   checks.forEach(i=>i.checked=manual.get(i.value)??(type.value==='10'?i.value==='api':selected.includes(i.value)));
   q(root,'cost').textContent=L('هر دور کامل تا '+picked().length+' فراخوانی دارد. برای مصرف کمتر، سؤال را از یک نفر بپرسید.','Up to '+picked().length+' calls per round. Address one person to save tokens.');
   preview();
  }
  function applyScope(){
   const mode=scope.value;
   team.parentElement.hidden=!mode;source.parentElement.hidden=!!mode;
   type.parentElement.hidden=!!mode;
   q(root,'hint').textContent=mode&&!teams.length?L('تیم مجاز در دسترس نیست.','No team available.'):hints[mode];
   const next=mode?[topics[mode],team.value?team.selectedOptions[0].text:''].filter(Boolean).join(' · '):(source.value?source.selectedOptions[0].text:'');
   if(!title.value||title.value===defaultTitle)title.value=next.slice(0,180);
   defaultTitle=next.slice(0,180);
   refresh();
  }
  type.onchange=()=>{manual.clear();if(type.value==='9')scope.value='daily';applyScope()};
  scope.onchange=()=>{manual.clear();if(type.value==='9'||scope.value)type.value='0';applyScope()};
  team.onchange=source.onchange=applyScope;
  title.oninput=()=>{q(root,'consent').checked=false;refresh()};
  checks.forEach(i=>i.onchange=()=>{manual.set(i.value,i.checked);refresh()});
  applyScope();
  if(preset&&!q(root,'source').value)status(root,L('تحلیل مورد نظر در فهرست مجاز یافت نشد.','Requested analysis unavailable.'));
  const history=()=>{
   const filtered=rows.filter(m=>m.title.toLowerCase().includes(q(root,'search').value.toLowerCase()));
   q(root,'history').innerHTML=filtered.map(m=>`<button class="mt-history" data-id="${esc(m.id)}"><b>${esc(m.title)}</b><small>${m.archived?L('آرشیو','Archived'):m.ended?L('پایان‌یافته','Ended'):L('ادامه جلسه','Resume')} · ${esc(new Date(m.updated).toLocaleDateString(L('fa-IR','en')))}</small></button>`).join('')||`<p>${L('جلسه‌ای پیدا نشد.','No meetings found.')}</p>`;
  };
  q(root,'search').oninput=history;history();
  root.onchange=ev=>{if(ev.target!==q(root,'consent'))q(root,'consent').checked=false};
  root.onclick=async e=>{
   const b=e.target.closest('button');if(!b)return;
   if(b.dataset.id)return go('/meetings?room='+b.dataset.id);
   if(b.dataset.do==='settings')return go('/settings');
   if(b.dataset.do==='auto'){manual.clear();q(root,'consent').checked=false;refresh();return}
   if(b.dataset.do!=='start')return;
   if(scope.value&&!team.value)return status(root,L('ابتدا تیم را انتخاب کنید.','Choose a team first.'));
   const body={...read(),analysisId:scope.value?0:Number(source.value),scope:scope.value,teamId:scope.value?Number(team.value):0,budget:Number(q(root,'budget').value),consent:q(root,'consent').checked,title:q(root,'title').value.trim(),roles:picked()};
   if(!body.title||!body.roles.length||!body.consent||!body.connectionId)return status(root,L('موضوع، اعضا، مدل و مجوز ارسال را بررسی کنید.','Check topic, members, connection and consent.'));
   try{
    b.disabled=true;
    const m=await post('/meetings',body);
    if(state===current)go('/meetings?room='+m.id);
   }catch(err){status(root,err.message)}finally{b.disabled=false}
  };
 }

 function room(state,m,p){
  const root=state.root;
  root.innerHTML=`<div class="mt-bar">${btn('back',L('جلسه‌ها','Meetings'))}<h1>${esc(m.title)}</h1>${btn('theme',L('تغییر قالب','Theme'))}${btn('download',L('دریافت متن','Transcript'))}</div>
   <div class="mt-bar"><bdi>${esc([m.label,m.provider,m.model].filter(Boolean).join(' · '))}</bdi>
   ${m.analysisId&&m.source?`<a data-nav href="/analysis/${Number(m.analysisId)}">${esc(m.source)}</a>`:esc(m.source||'')}
   ${btn('refresh',L('بررسی مدل‌ها','Refresh models'))}</div>
   <div class="mt-bar mt-usage"><span data-m="usage"></span>${btn('budget',L('تغییر بودجه','Adjust budget'))}</div>
   ${m.day?`<p>${L('دیلی • گزارش روز قبل به وقت تهران','Stand-up • previous day in Tehran')} <bdi>${esc(m.day)}</bdi> · ${L('کار انجام‌شده، مانع، راه‌حل و گام بعد','Work, blockers, resolutions and next steps')}</p>`:''}
   <div class="mt-split mt-live"><section>${seats(p,m.roles)}
   <div class="mt-panel mt-compose">
    <div class="mt-bar" data-m="controls"></div><div class="mt-bar" data-m="media"></div>
    <div role="status" data-m="note"></div>
    <div data-m="entry">
     <div class="mt-bar mt-invite" data-m="inviteBar"><select aria-label="${L('کارشناس جدید','New participant')}" data-m="invite"></select>${btn('invite',L('دعوت کارشناس','Invite participant'))}</div>
     ${m.day?btn('standup',L('شروع دور دیلی','Start stand-up round'),'primary'):''}
     <select data-m="who" aria-label="${L('مخاطب','Address')}">${opt('',L('همه اعضا','All members'))}${m.roles.map(k=>opt(k,name(k)+' · '+job(k))).join('')}</select>
     <textarea data-m="input" rows="3" maxlength="4000" aria-label="${L('پیام میزبان','Host message')}" placeholder="${L('سؤال یا تصمیم خود را بنویسید…','Ask a question or write a decision…')}"></textarea>
     <div class="mt-bar">${btn('ask',L('ارسال به اعضا','Ask participants'),'primary')}${btn('decision',L('ثبت تصمیم من','Record decision'))}${btn('minutes',L('جمع‌بندی','Draft minutes'))}</div>
    </div>
   </div></section><aside class="mt-panel"><h2>${L('گفتگو و تصمیم‌ها','Discussion and decisions')}</h2><div class="mt-log" role="log" data-m="log"></div></aside></div>
   <div class="mt-bar" data-m="actions"></div>`;
  paaShowProfilePhoto();
  const input=q(root,'input');
  let busy=false;
  state.media=window.paaMeetingMedia?.(root,()=>input,s=>status(root,s));
  const live=()=>state===current&&root.isConnected;
  const renderLog=()=>{
   const dest=q(root,'log');
   dest.innerHTML=arr(m.messages).map(turn=>`<div class="mt-msg mt-${esc(turn.role)}"><b>${name(turn.role)}</b><time>${esc(new Date(turn.at).toLocaleTimeString(L('fa-IR','en'),{hour:'2-digit',minute:'2-digit'}))}</time><div dir="auto">${esc(turn.text)}</div></div>`).join('')||`<p>${L('اولین سؤال را برای یک عضو یا همه بفرستید.','Ask one participant or the room a question.')}</p>`;
   dest.scrollTop=dest.scrollHeight;
  };
  function updateMembers(){
   const seatsNode=root.querySelector('.mt-seats');
   const temp=document.createElement('div');temp.innerHTML=seats(p,m.roles);
   for(const node of temp.querySelectorAll('[data-role]'))if(!seatsNode.querySelector('[data-role="'+node.dataset.role+'"]'))seatsNode.append(node);
   const other=keys.filter(k=>!m.roles.includes(k)),who=q(root,'who'),old=who.value;
   who.innerHTML=opt('',L('همه اعضا','All members'))+m.roles.map(k=>opt(k,name(k)+' · '+job(k),k===old)).join('');
   q(root,'inviteBar').hidden=!other.length;
   q(root,'invite').innerHTML=other.map(k=>opt(k,name(k)+' · '+job(k))).join('');
  }
  const paint=(speaker='')=>{
   const pending=m.pending?.length,closed=m.ended||m.archived;
   root.querySelectorAll('.mt-seat[data-role]').forEach(x=>x.classList.toggle('mt-active',x.dataset.role===speaker));
   q(root,'controls').innerHTML=busy?btn('pause',L('توقف','Pause')):pending&&!closed?btn('resume',L('ادامه از نوبت ناتمام','Resume pending turn'),'primary')+btn('skip',L('لغو نوبت‌های باقی‌مانده','Skip remaining turns')):'';
   q(root,'entry').hidden=closed;
   const spend=m.usage?.totalTokens||0,estimated=m.estimatedTokens||0;
   const reported=m.usage?.measuredRequests?spend:L('نامشخص','unknown');
   q(root,'usage').textContent=L('توکن گزارش‌شده ','Reported tokens ')+reported+(estimated?L(' • مصرف برآوردیِ سایر درخواست‌ها ',' • other usage estimate ')+estimated:'')+L(' • ماندهٔ تقریبی ',' • estimated remaining ')+Math.max(0,m.budget-spend-estimated)+L(' از ',' of ')+m.budget;
   const budget=root.querySelector('[data-do="budget"]');
   budget.hidden=closed;budget.disabled=busy;
   if(!busy&&!pending)input.placeholder=L('سؤال یا تصمیم خود را بنویسید…','Ask a question or write a decision…');
   q(root,'entry').querySelectorAll('button,select').forEach(b=>b.disabled=busy||!!pending);
   q(root,'media').hidden=closed;
   if(closed)state.media?.close();
   q(root,'actions').innerHTML=busy?'':`${!closed?btn('finish',L('پایان جلسه','End meeting')):''}${m.archived?btn('restore',L('بازگردانی','Restore')):btn('archive',L('آرشیو','Archive'))+btn('rename',L('تغییر نام','Rename'))}${btn('delete',L('حذف جلسه','Delete meeting'))}`;
   status(root,speaker?name(speaker)+L(' در حال پاسخ است…',' is responding…'):closed?(m.archived?L('آرشیو شده','Archived'):L('جلسه پایان یافت','Meeting ended')):pending?L('نوبت بعدی','Next participant')+' · '+name(m.pending[0]):'');
  };
  async function send(action,more={}){
   const abort=state.abort=new AbortController();
   const timer=setTimeout(()=>abort.abort(),155000);
   try{
    const next=await post('/meetings/'+m.id,{action,revision:m.revision,locale:L('fa','en'),...more},{background:true,signal:abort.signal});
    if(!live())return;
    if(action==='delete')return go('/meetings');
    m=next;if(action==='invite')updateMembers();renderLog();
    if(['next','minutes'].includes(action))state.media?.speak(m.messages.at(-1),keys);
   }finally{clearTimeout(timer)}
  }
  async function act(key){
   if(key==='back')return go('/meetings');
   if(key==='theme')return paaAppearance.toggleTheme();
   if(key==='pause'){state.stop=true;state.abort?.abort();state.media?.silence();return}
   if(key==='download'){
    const body=[m.title,[m.label,m.model,m.source].filter(Boolean).join(' · '),...arr(m.messages).map(t=>`${name(t.role)}  ${t.at}\n${t.text}`)].join('\n\n');
    const a=document.createElement('a');a.href=URL.createObjectURL(new Blob(['\ufeff',body],{type:'text/plain;charset=utf-8'}));a.download='meeting.txt';a.click();setTimeout(()=>URL.revokeObjectURL(a.href),3000);return;
   }
   if(key==='refresh'){
    try{const rows=arr(await get(`/ai/${m.connectionId}/models`));status(root,rows.some(v=>v.id===m.model)?L('مدل موجود است.','Model available.'):L('مدل در فهرست نیست.','Model missing.'))}catch(err){status(root,err.message)}
    return;
   }
   if(busy||!key)return;
   let budget,round=key==='standup';
   if(round)key='ask';
   if(key==='budget'){
    const value=prompt(L('بودجه کل جلسه از ۴۰۰۰ تا ۱۰۰۰۰۰ توکن','Total budget from 4,000 to 100,000 tokens'),m.budget);
    if(value===null)return;
    budget=Number(value.replace(/[۰-۹]/g,c=>c.charCodeAt(0)-1776));
    if(!Number.isInteger(budget)||budget<4000||budget>100000)return status(root,L('بودجه نامعتبر است.','Invalid budget.'));
   }
   if(['delete','finish','skip'].includes(key)&&!confirm(({delete:L('جلسه و تاریخچه حذف شوند؟','Delete this meeting and transcript?'),finish:L('جلسه پایان یابد؟','End the meeting?'),skip:L('نوبت‌های باقی‌مانده لغو شوند؟','Skip remaining turns?')})[key]))return;
   if(!round&&['ask','decision'].includes(key)&&!input.value.trim()){input.focus();return}
   const title=key==='rename'?prompt(L('موضوع','Title'),m.title):'';
   if(key==='rename'&&!title?.trim())return;
   busy=true;state.stop=false;
   let problem='';
   try{
    paint(key==='minutes'?'minutes':'');
    if(key!=='resume'){
     const text=round?L('هر بخش به‌ترتیب از کارهای ثبت‌شده دیروز، مشکلات، راه‌حل‌های ثبت‌شده و گام بعد گزارش کوتاه بدهد.','Each area, report yesterday’s recorded work, blockers, documented fixes and next steps.'):input.value.trim();
     await send(key,{title,text:['ask','decision'].includes(key)?text:'',budget,target:round?'':q(root,key==='invite'?'invite':'who').value});
     if(['ask','decision'].includes(key)&&text===input.value.trim())input.value='';
    }
    while(live()&&!state.stop&&['ask','resume'].includes(key)&&m.pending?.length){
     paint(m.pending[0]);await send('next');
    }
   }catch(err){
    problem=state.stop?L('متوقف شد. وضعیت ذخیره‌شده را بررسی کنید.','Paused. Check saved progress.'):L('جلسه مکث کرد. ','Paused. ')+(paaAppearance.english?(err.message?.includes('بودجه')?'Adjust the token budget or skip remaining turns.':'Check connection, access and source version.'):err.message);
    if(live()){
     try{const latest=await get('/meetings/'+m.id,{background:true});if(live()){m=latest;updateMembers();renderLog()}}
     catch(syncError){if([401,403,404,409].includes(syncError.status)&&live())return go('/meetings')}
    }
   }finally{
    busy=false;
    if(live()){paint();if(problem)status(root,problem)}
   }
  }
  root.onclick=e=>{const key=e.target.closest('button[data-do]')?.dataset.do;if(key)void act(key)};
  input.onkeydown=e=>{if(e.key==='Enter'&&(e.ctrlKey||e.metaKey)&&!m.pending?.length){e.preventDefault();void act('ask')}};
  updateMembers();renderLog();paint();
 }
 function bind(path){
  const root=document.getElementById('meeting-room');
  if(path==='/meetings'&&root)void mount(root);
  if(path==='/settings'){
   const settingsRoot=document.getElementById('meeting-settings');
   if(settingsRoot)void settings(settingsRoot);
  }
 }
 window.addEventListener('pagehide',leave);
 window.addEventListener('storage',e=>{if(current&&(e.key==='paa_token'||!e.key)){leave();location.reload()}});
 window.addEventListener('keydown',e=>{
  if(!e.repeat&&e.ctrlKey&&e.altKey&&e.code==='KeyM'&&document.getElementById('mt-launch')){
   e.preventDefault();launch();
  }
 });
 return {bind,leave,launch,suggest};

})();
