const meetingStudio=(()=>{
 const L=(fa,en)=>paaLocalized(fa,en);
 function link(v){
  return '/meetings?room='+encodeURIComponent(v.room)+'&receipt='+encodeURIComponent(v.id);
 }
 async function inbox(node){
  const session=token(),scope=sessionStorage.getItem('paa_workspace');
  node.textContent=L('در حال دریافت…','Loading…');
  try{
   const rows=arr(await get('/meetings/receipts',{background:true}));
   if(!node.isConnected||session!==token()||scope!==sessionStorage.getItem('paa_workspace'))return;
   node.innerHTML=rows.map(v=>`<article class="mt-inbox"><b>${esc(v.name)}</b> · ${esc(result(v.kind))}<p dir="auto">${esc(v.title)}</p><a data-nav href="${link(v)}">${L('مشاهدهٔ کار و پیام خصوصی','Open work and private message')}</a></article>`).join('')||L('هنوز کاری تأیید نشده است.','No approved work yet.');
  }catch{node.textContent=L('دریافت پیام‌ها ممکن نشد.','Messages unavailable.')}
 }
 function attach({state,root,read,q,keys,name,job,btn,perform,live,act,leave,enterRoom}){
  const el=k=>q(root,k),find=s=>root.querySelector(s),button=k=>find('[data-do="'+k+'"]');
  const top=find('.mt-head .mt-buttons'),floor=find('.mt-floor'),thread=find('.mt-thread');
  const drawers={};
  function drawer(key,title){
   const node=document.createElement('section');node.className='mt-drawer';node.hidden=true;
   node.innerHTML=`<header><strong>${title}</strong>${btn('dismiss',L('بستن','Close'))}</header>`;
   root.append(node);drawers[key]=node;return node;
  }
  const settings=drawer('gear',L('تنظیمات جلسه','Meeting settings')),work=drawer('work',L('نتیجه و پیگیری','Outcomes and follow-up')),more=drawer('more',L('ابزارهای جلسه','Meeting tools'));
  const opts=el('entry').querySelectorAll('.mt-buttons'),actions=el('actions').parentElement;
  settings.append(find('.mt-overview'));
  const people=document.createElement('details');
  people.innerHTML='<summary>'+L('مدیریت اعضا','Manage participants')+'</summary>';
  people.append(el('inviteBar'),el('removeBar'));
  settings.append(people);
  const rename=document.createElement('div');rename.className='mt-bar';
  rename.innerHTML=`<select data-m="advisor" aria-label="${L('عضو','Member')}"></select><input data-m="alias" maxlength="45" aria-label="${L('نام جدید','New name')}">${btn('alias',L('تغییر نام عضو','Rename member'))}`;
  people.append(rename);
  const permissions=document.createElement('details');permissions.className='mt-delegation';people.append(permissions);
  permissions.innerHTML='<summary>'+L('اختیار دعوت هماهنگ‌کننده','Facilitator permissions')+'</summary><p>'+L('هر مجوز فقط برای همین جلسه، یک بار ورود و یک پاسخ با مصرف توکن است. برای بقیهٔ اعضا تأیید شما لازم است.','Each grant allows one invitation and one metered reply in this room. All other invitations require approval.')+'</p><div></div>';
  const grants=permissions.querySelector('div');
  let grantsKey='';
  const followUp=document.createElement('div');followUp.className='mt-bar';
  followUp.innerHTML=btn('follow-up',L('ساخت جلسهٔ پیگیری','Start follow-up'));
  work.append(followUp,el('desk'));
  more.append(opts[1],button('decision'),el('background').parentElement,button('refresh'),button('plain'),actions);
  const toolbar=document.createElement('div');toolbar.className='mt-dock';root.append(toolbar);
  toolbar.append(button('files'),button('minutes'));
  toolbar.insertAdjacentHTML('beforeend',btn('more',L('بیشتر','More'))+btn('endRoom',L('پایان','End'),'mt-end'));
  top.innerHTML=btn('gear',L('تنظیمات','Settings'))+ (root.requestFullscreen?btn('fullscreen',L('تمام‌صفحه','Full screen')):'')+btn('mini',L('کوچک‌سازی','Minimize'))+btn('exitRoom',L('بستن پنجره جلسه','Close meeting window'));
  const showNote=msg=>meetingNotice(root,msg);
  const inviteNote=document.createElement('div');inviteNote.className='mt-bar';thread.insertBefore(inviteNote,el('entry'));
  const briefBox=document.createElement('details');briefBox.className='mt-brief';briefBox.hidden=true;floor.append(briefBox);
  const log=document.createElement('details');log.className='mt-invite-log';people.append(log);
  const receiptBox=document.createElement('div');work.prepend(receiptBox);
  const receipts=()=>arr(read().receipts);
  let currentPanel='',openingFollowUp=false;
  function panel(key){
   currentPanel=key;
   for(const [k,d] of Object.entries(drawers))d.hidden=k!==key;
   if(key==='work')work.scrollTop=0;
   if(key==='gear'){
    const m=read();el('advisor').innerHTML=m.roles.map(k=>`<option value="${k}">${esc(name(k))}</option>`).join('');
    el('advisor').onchange=()=>{el('alias').value=name(el('advisor').value)};
    el('advisor').onchange();
   }
   if(drawers[key])drawers[key].querySelector('button').focus();
  }
  function receipt(v){
   if(!v)return;
   panel('work');
   const d=arr(read().documentHistory).find(d=>d.id===v.id&&d.state==='approved');if(!d)return;
   const note=v.name+' · '+result(v.kind)+' — '+v.title;
   receiptBox.className='mt-item';
   receiptBox.innerHTML=`<small>${L('پیام خصوصی','Private message')}</small><p>${esc(note)}</p><div dir="auto">${esc(d.text)}</div>${btn('privateCall',L('پذیرش تماس خصوصی','Accept private call'),'primary')}${v.analysisId&&['rule','review','reviewEdit'].includes(v.kind)?`<a data-nav href="/analysis/${Number(v.analysisId)}${v.kind==='rule'?'':'?tab=review'}">${L('مشاهدهٔ تحلیل','View analysis')}</a>`:''}`;
   const call=receiptBox.querySelector('[data-do=privateCall]');
   call.onclick=async e=>{
    e.stopPropagation();
    const m=read();
    if(call.disabled||!live()||!call.isConnected)return;
    const excerpt=Array.from(d.text).slice(0,3200).join('');
    const ask=L('این کار تأیید و ثبت شده. خودمونی توضیح بده چی عوض شده و قدم بعدی چیه. فقط بر اساس همین گزیده جواب بده.', 'This work was approved and saved. Explain what changed and what to do next using only this excerpt.');
    const disclosure=L('برای گفت‌وگوی خصوصی، گزیدهٔ کار و منبع جلسه با این مدل به اشتراک گذاشته می‌شود.','The work excerpt and meeting source will be shared with this model for the private conversation.');
    if(!confirm(disclosure+' '+m.model+' · '+v.name))return;
    call.disabled=true;
    try{
     const profile={...m.profiles?.[v.advisor],name:v.name,face:m.profiles?.[v.advisor]?.face??keys.indexOf(v.advisor)};
     const room=await post('/meetings',{title:Array.from(v.name+' · '+v.title).slice(0,176).join(''),roles:[v.advisor],profiles:{[v.advisor]:profile},private:true,swaggerVersionId:m.swaggerVersionId,picks:m.picks,connectionId:m.connectionId,model:m.model,locale:L('fa','en'),consent:true,budget:m.budget,analysisId:m.analysisId||0,scope:m.analysisId?'':(m.scope||m.reportScope||''),teamId:m.teamId||(!m.analysisId&&m.reportTeam)||0});
     if(!live())return;
     const text=ask+' '+result(v.kind)+'\n'+excerpt;
     await post('/meetings/'+room.id,{action:'ask',revision:room.revision,locale:L('fa','en'),target:v.advisor,text});
     if(live())enterRoom(room.id);
    }catch{if(live())alert(L('تماس برقرار نشد. دسترسی منبع و مدل را بررسی کنید.','Call unavailable. Check source and model access.'))}
    finally{call.disabled=false}
   };
  }
  function sync(busy){
   const m=read();
   inviteNote.hidden=!!(!m.suggestion||busy||m.working||m.pending?.length||m.questionTo||m.ended||m.archived);
   if(!inviteNote.hidden){
    const reason=m.messages?.[m.proposalTurn-1]?.text||m.title;
    const label=name(m.suggestedBy)+' · '+name(m.suggestion)+' ('+job(m.suggestion)+')';
    inviteNote.innerHTML='<div class="mt-invite-context"><b>'+esc(label)+'</b><p dir="auto">'+esc(reason.slice(0,320))+'</p></div>'+
     btn('acceptInvite',L('دعوت و دریافت یک پاسخ','Invite and request one reply'))+btn('declineInvite',L('رد','Dismiss'));
   }
   permissions.hidden=!!(m.private||m.ended||m.archived||!m.roles.includes('chair'));
   const absent=keys.filter(k=>k!=='chair'&&!m.roles.includes(k));
   const signature=JSON.stringify([absent,m.delegated,m.suggestion]);
   if(signature!==grantsKey){
    grantsKey=signature;
    grants.innerHTML=absent.map(k=>'<div class="mt-bar"><span>'+esc(name(k)+' · '+job(k))+'</span>'+btn('permit-'+k,m.delegated?.[k]?L('لغو مجوز','Revoke'):L('مجوز یک‌بار','Allow once'))+'</div>').join('')||L('همهٔ اعضا حاضرند.','Everyone is present.');
   }
   for(const node of grants.querySelectorAll('button')){
    const k=node.dataset.do.slice(7);
    node.disabled=!!(busy||m.working||m.pending?.length||m.questionTo||m.suggestion===k);
   }
   const history=arr(m.invitations);
   log.hidden=!history.length;
   if(history.length)log.innerHTML='<summary>'+L('تاریخچهٔ دعوت‌ها','Invitation history')+'</summary>'+history.slice().reverse().map(v=>{
    const outcome=v.outcome==='delegated'?L('دعوت با مجوز قبلی','Invited by permission'):v.outcome==='dismissed'?L('رد شد','Dismissed'):v.outcome==='requested'?L('دعوت و درخواست پاسخ','Invited for a reply'):L('وارد شد','Joined');
    return '<article><b>'+esc([name(v.requester),name(v.target),job(v.target),outcome].join(' · '))+'</b><p dir="auto">'+esc(v.reason)+'</p><small>'+esc((v.turn?L('نوبت ','Turn ')+v.turn+' · ':'')+new Date(v.at).toLocaleString(L('fa-IR','en')))+'</small></article>';
   }).join('');
   const arrivals=Object.entries(m.arrivals||{});
   briefBox.hidden=!arrivals.length;
   if(arrivals.length)briefBox.innerHTML='<summary>'+L('خلاصهٔ ورود اعضا','Arrival briefs')+'</summary>'+arrivals.map(([k,b])=>'<b>'+esc(name(k))+'</b>'+[b.topic,...(b.request?[b.request]:[]),...arr(b.decisions),...arr(b.open),...arr(b.recent)].map(v=>'<p dir="auto">'+esc(v)+'</p>').join('')).join('');
   followUp.hidden=m.private||user()?.role==='VIEWER';
   button('follow-up').disabled=!!(busy||m.working||openingFollowUp);
   button('endRoom').hidden=m.ended||m.archived;
   button('endRoom').disabled=!!(busy||m.working);
   const end=button('finish');if(end)end.hidden=true;
   for(const k of ['decision','vote','minutes','challenge','alias'])button(k).disabled=!!(busy||m.working||m.ended||m.archived||m.pending?.length||m.questionTo==='host');
   if(m.roles.length>0){
    root.style.setProperty('--members',m.roles.length+1);
    root.dataset.size=m.roles.length<2?'duo':m.roles.length<4?'small':m.roles.length<9?'medium':'large';
   }
   root.querySelectorAll('.mt-seat[data-role]').forEach(x=>{x.querySelector('b').textContent=name(x.dataset.role)});
  }
  function minimize(){
   if(!state.pinned){
    state.pinned=true;document.body.appendChild(root);
    root.id='floating-meeting';
    go('/');
   }
   const small=root.classList.toggle('mt-mini');panel('');
   if(small)toolbar.append(el('controls'));else thread.insertBefore(el('controls'),inviteNote);
   document.body.classList.toggle('in-meeting',!small);
   button(small?'mini':'expand').outerHTML=small?btn('expand',L('بزرگ‌نمایی جلسه','Restore room')):btn('mini',L('کوچک‌سازی','Minimize'));
   button(small?'expand':'mini').focus({preventScroll:true});
   if(!small){root.style.removeProperty('left');root.style.removeProperty('top')}
  }
  const drag=find('.mt-name');
  drag.onpointerdown=e=>{
   if(!root.classList.contains('mt-mini'))return;
   const r=root.getBoundingClientRect(),x=e.clientX-r.left,y=e.clientY-r.top;
   drag.setPointerCapture(e.pointerId);
   drag.onpointermove=p=>{root.style.left=Math.max(0,Math.min(innerWidth-r.width,p.clientX-x))+'px';root.style.top=Math.max(0,Math.min(innerHeight-r.height,p.clientY-y))+'px'};
   drag.onlostpointercapture=()=>drag.onpointermove=null;
  };
  root.addEventListener('keydown',e=>{if(e.key==='Escape'&&currentPanel){const key=currentPanel==='work'?'files':currentPanel;panel('');button(key).focus()}});
  function handle(key){
   if(key?.startsWith('permit-')){
    const k=key.slice(7);
    if(keys.includes(k))void perform(read().delegated?.[k]?'revokeInvite':'delegateInvite',{target:k});
    return true
   }
   if(key==='declineInvite'){void perform('dismissInvite',{});return true}
   if(key==='acceptInvite'){
    const m=read(),target=m.suggestion;
    const text=L('به پیشنهاد '+name(m.suggestedBy)+'، '+name(target)+' رو برای بررسی موضوع از دید '+job(target)+' دعوت کردم.',name(m.suggestedBy)+' suggested inviting '+name(target)+' for '+job(target)+'.');
    const reason=m.messages?.[m.proposalTurn-1]?.text||m.title;
    const detail=target==='api'&&/گروهی|دسته‌ای|batch|bulk/i.test(reason)?
     L('آیا قرارداد برای هر ردیف نتیجهٔ جداگانه دارد؟','Does the contract report a separate result for each row?'):reason.slice(0,260);
    void perform('invite',{target,text:text+' '+detail,answerNow:true}).then(ok=>{
     if(ok&&live()&&read().invitedSpeaker===target&&read().pending?.[0]===target)void act('resume');
    });return true
   }
   if(key==='fullscreen'){
    panel('');(document.fullscreenElement?document.exitFullscreen():root.requestFullscreen()).catch(()=>showNote(L('مرورگر اجازه نداد.','Fullscreen blocked.')));return true
   }
   if(key==='mini'||key==='expand'){if(document.fullscreenElement)void document.exitFullscreen().catch(()=>{});minimize();return true}
   if(key==='exitRoom'){
    leave(true);
    if(location.pathname==='/meetings')go('/meetings');
    return true
   }
   if(key==='dismiss'||key==='gear'||key==='more'){panel(key==='dismiss'||currentPanel===key?'':key);return true}
   if(key==='endRoom'){panel('');void act('finish');return true}
   if(key==='follow-up'){
    const m=read();
    if(openingFollowUp||m.private||m.working||!confirm(L('جلسهٔ پیگیری با همین منابع مجاز و کارهای ثبت‌شده ساخته شود؟','Create a follow-up with the same authorized sources and recorded actions?')))return true;
    openingFollowUp=true;button(key).disabled=true;
    void post('/meetings',{followUp:m.id,consent:true,locale:L('fa','en')})
     .then(next=>{if(live())enterRoom(next.id,false)})
     .catch(err=>{if(live())showNote(err.message)})
     .finally(()=>{openingFollowUp=false;const control=button(key);if(control)control.disabled=false});
    return true
   }
   if(key==='alias'){void perform('renameAdvisor',{target:el('advisor').value,text:el('alias').value.trim()}).then(ok=>{if(ok)panel('gear')});return true}
   if(['decision','minutes','vote','challenge','standup'].includes(key))panel('');
   return false;
  }
  function start(){
   const m=read(),id=new URLSearchParams(location.search).get('receipt');
   if(id){receipt(receipts().find(v=>v.id===id));return}
   if(!state.fresh||m.ended||m.archived||m.autonomous)return;
   if(m.private&&m.pending?.length){void act('resume');return}
   if(!m.messages?.length&&!m.pending?.length)void act('openDiscussion');
  }
  async function prepare(text,target){
   const m=read();
   let joined=false;
   if(!m.private&&!target){
    const normalized=' '+text.toLowerCase().replace(/[^\p{L}\p{N}]+/gu,' ')+' ';
    for(const k of keys){
     if(m.roles.includes(k)||!normalized.includes(' '+name(k).toLowerCase()+' '))continue;
     if(!/دعوت|اضافه|اصافه|افزود|بیار|بپرس|نظر|invite|add|bring|ask|opinion/i.test(text)||/دعوت\s+نکن|اضافه\s+نکن|do not (?:invite|add)/i.test(text))continue;
     const why=L(name(k)+' رو دعوت می‌کنم تا از دید '+job(k)+' به این بحث کمک کنه.','I’ll bring in '+name(k)+' for '+job(k)+'.');
     if(!m.delegated?.[k]&&!confirm(why))return false;
     if(!await perform('invite',{target:k,text:why}))return false;
     joined=true;
    }
   }
   if(joined&&/دعوت|اضافه|اصافه|افزود|بیار|invite|add|bring/i.test(text)&&!/بپرس|نظر|توضیح|بررسی|بگو|[?؟]|ask|opinion|explain|check|brief/i.test(text))return 'joined';
   return true;
  }
  async function report(text){
   const m=read(),scope=/سو[ئاآ]?گر|سواگر|swagger|openapi/i.test(text)?'swagger':/دیروز|yesterday/i.test(text)?'daily':/عملکرد.*(مدل|هوش)|(?:مدل|هوش).*عملکرد|model performance|compare models/i.test(text)?'models':'';
   if(!scope||scope===(m.reportScope||m.scope)||m.workspaceWide)return {};
   const team=m.reportTeam||m.teamId||paaWorkspace()?.teamId;
   const teams=arr(await get('/teams')).filter(t=>!team||t.id===team);
   if(!teams.length){showNote(L('گزارش تیمی در دسترس نیست.','Team report unavailable.'));return {}}
   const label=L('خلاصهٔ مجاز '+(scope==='swagger'?'تغییرات و مسیرهای قرارداد فعال Swagger':scope==='daily'?'کارهای دیروز':'عملکرد مدل‌ها')+' برای مدل این جلسه ارسال شود؟','Share the authorized '+(scope==='swagger'?'Swagger changes and active paths':scope==='daily'?'daily':'model performance')+' summary with the selected model?');
   const title=t=>t.titleFa||t.name;
   const index=teams.length===1?(confirm(label+' '+title(teams[0]))?0:-1):Number(prompt(label+'\n'+teams.map((t,i)=>(i+1)+' · '+title(t)).join('\n')))-1;
   return teams[index]?{scope,teamId:teams[index].id}:null;
  }
  return {sync,panel,handle,start,receipt,prepare,report};
 }
 return {attach,inbox};
})();
