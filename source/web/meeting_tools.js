// Meeting controls are loaded from embedded assets. Data never becomes executable markup.
const meetingTools=(()=>{
 const mark=()=>`<svg class="mt-mark" viewBox="0 0 48 48" fill="none" aria-hidden="true">
 <g stroke="currentColor" stroke-width="3.3" stroke-linecap="round">
 <path d="M9 34A18 18 0 0 1 17 7M26 6a18 18 0 0 1 16 15M41 29A18 18 0 0 1 16 40"/>
 <path class="mt-tone" d="M14 24v2m5-7v11m5-16v20m5-16v12m5-8v4"/></g>
 <g fill="currentColor"><circle cx="21" cy="6" r="3.6"/><circle cx="42" cy="25" r="3.6"/><circle cx="12" cy="37" r="3.6"/></g></svg>`;
 const meter=`<span class="mt-bars" aria-hidden="true"><i></i><i></i><i></i><i></i><i></i></span>`;
 const local=(fa,en)=>paaLocalized(fa,en);
 function tools({root,q,btn,opt,name,job,keys,field,prose,read,perform,note}){
  const el=k=>q(root,k),L=local;
  const panel=el('desk');
  const box=(label,v)=>`<div class="mt-item"><small>${label}</small><div dir="auto">${esc(v)}</div></div>`;
  const draftFromLog=()=>{
   const m=read(),turns=arr(m.messages),minutes=turns.filter(x=>x.role==='minutes').at(-1);
   const participants=m.roles.map(k=>name(k)+' / '+job(k)).join(' · ');
   const decisions=turns.filter(x=>x.role==='decision').map(x=>'– '+x.text);
   const tasks=arr(m.tasks).map(t=>[t.done?'✓':'○',t.text,t.owner,t.due,t.reviewDraft?L('پیش‌نویس بررسی (نه تأیید انجام)','Review draft (not confirmed completion)')+': '+t.reviewDraft:''].filter(Boolean).join(' · '));
   return [[m.started?.slice(0,10),user()?.fullName,m.provider,m.model,m.source].filter(Boolean).join(' · '),participants,minutes?prose(minutes):turns.slice(-6).map(t=>name(t.role)+' — '+prose(t)).join('\n'),decisions.length?L('تصمیم‌های میزبان','Host decisions')+'\n'+decisions.join('\n'):'',tasks.length?L('اقدامات','Actions')+'\n'+tasks.join('\n'):''].filter(Boolean).join('\n\n');
  };
  panel.innerHTML=`<section class="mt-outcome" data-m="outcome"></section>
  <details class="mt-report"><summary>${L('دریافت فایل جلسه','Download meeting')}</summary>
  <div class="mt-bar">${btn('report-html',L('نسخهٔ آفلاین با فونت سامانه','Offline with app font'),'primary')}${btn('report-docx','Word')}${btn('report-pdf','PDF')}</div></details>
  <details data-m="docs"><summary>${L('مستندات و تأیید تغییر','Documents and approval')}</summary>
   <div data-m="approved"></div>
   <div data-m="editor">
   ${field(L('مقصد','Destination'),'<select data-m="dest"></select>')}
   <div data-m="reviewBox" hidden>${field(L('پرسش باز جلسه','Open meeting question'),'<select data-m="reviewPick"></select>')}</div>
   ${field(L('عنوان','Title'),'<input maxlength="180" data-m="docTitle">')}
   ${field(L('متن قابل ویرایش','Editable content'),'<textarea data-m="docText" dir="auto" rows="8" maxlength="18000"></textarea>')}
   <div class="mt-bar">${btn('prefill',L('از گفتگو و جمع‌بندی','Use discussion and minutes'))}${btn('preview',L('پیش‌نمایش تغییر','Preview change'),'primary')}</div></div>
   <div data-m="diff"></div><div data-m="versions"></div></details>
   <details data-m="actionList" open><summary>${L('اقدامات و پیگیری','Actions and follow-up')}</summary>
   <div data-m="priorResults"></div>
   <div data-m="tasks"></div><div data-m="actionProgress" role="status" aria-live="polite" hidden></div>
   <div data-m="newTask">${field(L('اقدام','Action'),'<input data-m="taskText" maxlength="500">')}
   <div class="mt-grid">${field(L('مسئول','Owner'),'<input data-m="taskOwner" maxlength="80" list="mt-action-owners"><datalist id="mt-action-owners" data-m="actionOwners"></datalist>')}${field(L('موعد','Due'),'<input type="date" data-m="taskDue">')}</div>
   ${btn('task',L('ثبت اقدام','Add action'))}${btn('task-and-review',L('ثبت و بررسی با مسئول','Assign and review'))}</div></details>
   <div data-m="votes"></div>`;
  el('docTitle').value=read().title;
  let reviews=[];
  let reviewing=false;
  const actionRole=(m,t)=>t.ownerRole?(m.roles.includes(t.ownerRole)?t.ownerRole:''):(m.roles.find(k=>[k,name(k)].some(v=>String(v).trim().toLowerCase()===String(t.owner||'').trim().toLowerCase()))||'');
  el('reviewPick').onchange=()=>{
   const v=reviews.find(x=>x.ref===el('reviewPick').value);
   el('docTitle').value=v?.title||'';el('docText').value=v?.text||'';
  };
  el('dest').onchange=async()=>{
   const edit=el('dest').value==='reviewEdit';
   el('reviewBox').hidden=!edit;
   if(edit){
    reviews=[];el('reviewPick').replaceChildren();el('reviewPick').onchange();
    try{
     reviews=arr(await get('/meetings/'+read().id+'/reviews',{background:true}));
     if(el('dest').value!=='reviewEdit')return;
     el('reviewPick').innerHTML=opt('',L('انتخاب پرسش','Select a question'))+reviews.map(v=>opt(v.ref,v.title+' · '+v.text.slice(0,55))).join('');
     if(!reviews.length)note(L('پرسش باز جلسه پیدا نشد.','No open meeting questions.'));
    }catch{note(L('دسترسی و نسخهٔ تحلیل را بررسی کنید.','Check access and analysis version.'))}
    return;
   }
   const last=arr(read().documents).at(-1);
   if(el('dest').value==='update'&&last){el('docTitle').value=last.title;el('docText').value=last.text}
   else{el('docTitle').value=read().title;el('docText').value=''}
  };
  function render(){
   const m=read(),draft=m.draft,docs=arr(m.documents),latest=docs.at(-1),locked=m.archived||m.working;
   const targets={new:L('مستند جدید در جلسه','New room document'),update:L('نسخهٔ جدید آخرین مستند','Revise latest document'),rule:L('افزودن قاعده به تحلیل پیوست','Append rule to attached analysis'),review:L('ایجاد مورد باز در بازبینی تحلیل','Add open analysis review'),reviewEdit:L('ویرایش پرسش باز جلسه در بازبینی','Edit open meeting question in Review')};
   const prev=el('dest').value;
   el('dest').innerHTML=Object.entries(targets).filter(([k])=>k==='new'||(k==='update'?latest:m.analysisId)).map(([k,t])=>opt(k,t,k===prev)).join('');
   el('editor').hidden=!!draft||locked||user()?.role==='VIEWER';
   const style=el('style')?.value||(document.documentElement.dataset.theme==='dotin'?'dotin':'system');
   el('approved').innerHTML=latest?`<details><summary>${esc(latest.title)} · ${L('تأییدشده','Approved')}</summary>${box(latest.at,latest.text)}</details>
    <div class="mt-bar"><select data-m="style" aria-label="${L('قالب خروجی','Output theme')}">${opt('system',L('سامانه','System'),style==='system')}${opt('dotin',L('داتین','Dotin'),style==='dotin')}</select>
    ${['md','docx','pdf'].map(x=>btn('file-'+x,x.toUpperCase())).join('')}</div>`:'';
   el('diff').innerHTML=draft?box(L('کارشناس، مقصد و منبع','Advisor, destination and source'),[name(draft.advisor)||'',targets[draft.kind],m.source||m.title].join(' · '))+
    (draft.before?box(L('قبل','Before'),draft.before):'')+box(L('پیشنهاد','Proposed'),draft.title+'\n'+draft.text)+
    (locked?'':`<div class="mt-bar">${btn('approve',L('تأیید و اعمال','Approve and apply'),'primary')}${btn('revise',L('ویرایش','Edit'))}${btn('reject',L('رد','Reject'))}</div>`):'';
   el('versions').innerHTML=arr(m.documentHistory).slice().reverse().map(v=>`<details><summary>${esc(v.title)} · ${v.state==='approved'?L('اعمال شد','Applied'):L('رد شد','Rejected')}</summary>${box(esc(targets[v.kind]+' · '+v.at),v.text)}</details>`).join('');
   el('newTask').hidden=locked||m.ended||user()?.role==='VIEWER';
   const minutes=arr(m.messages).filter(turn=>turn.role==='minutes').at(-1);
   const decisions=arr(m.messages).filter(turn=>turn.role==='decision').slice(-5);
   const open=arr(m.tasks).filter(t=>!t.done).length;
   el('outcome').innerHTML='<h3>'+L('خروجی جلسه','Meeting outcome')+'</h3>'+
    (minutes?box(L('جمع‌بندی','Summary'),prose(minutes)):'<p>'+L('برای ثبت نتیجه و گام بعد، جمع‌بندی را بزنید.','Use Minutes to capture the outcome and next step.')+'</p>')+
    decisions.map(t=>box(L('تصمیم ثبت‌شده','Recorded decision'),t.text)).join('')+
    (m.tasks?.length?'<small>'+esc(L('اقدام باز ','Open actions ')+open+' · '+L('تأییدشده ','Confirmed ')+(m.tasks.length-open))+'</small>':'');
   el('priorResults').innerHTML=arr(m.priorResults).length?'<details><summary>'+L('نتایج تأییدشدهٔ قبلی','Prior confirmed results')+'</summary>'+
    arr(m.priorResults).map(t=>box(esc((actionRole(m,t)?name(actionRole(m,t)):t.owner)+' · '+t.text),t.evidence)).join('')+'</details>':'';
   el('actionOwners').innerHTML=m.roles.map(k=>'<option value="'+esc(name(k))+'"></option>').join('');
   el('tasks').innerHTML=arr(m.tasks).map((t,i)=>{
    const state=t.done?L('انجام شد','Done'):t.status==='in_progress'?L('در حال پیگیری','In progress'):L('باز','Open');
    const role=actionRole(m,t),owner=role?name(role)+' / '+job(role):t.owner;
    const label=[t.sourceRoom?L('پیگیری اقدام قبلی','Carried action'):'',state,owner,t.due].filter(Boolean).join(' · ');
    const canReview=!locked&&!reviewing&&!!role&&!t.done&&!t.reviewDraft&&!arr(m.pending).length&&!m.questionTo&&user()?.role!=='VIEWER';
    return box(esc(label),t.text)+(t.reviewDraft?box(L('پیش‌نویس بررسی هوش مصنوعی؛ نه تأیید انجام','AI review draft; not confirmed completion'),[t.reviewedAt,t.reviewDraft].filter(Boolean).join('\n')):'')+(t.evidence?box(L('گزارش میزبان','Host report'),t.evidence):'')+
     (locked||reviewing||user()?.role==='VIEWER'?'':(canReview?btn('execute-'+i,L('بررسی با مسئول','Review with assignee')):'')+(!t.done?btn('report-'+i,L('ثبت وضعیت','Report status')):'')+btn('toggle-'+i,t.done?L('بازگشایی','Reopen'):L('تأیید انجام','Confirm done'))+btn('remove-'+i,L('حذف','Delete')));
   }).join('');
   const vote={yes:L('موافق','Yes'),no:L('مخالف','No'),abstain:L('ممتنع','Abstain')};
   el('votes').innerHTML=m.votes?.length?`<details open><summary>${L('رأی‌های مشورتی • یک مدل مشترک','Advisory votes • one shared model')}</summary>${m.votes.map(v=>box(esc((v.turn?'#'+v.turn+' · '+(m.messages?.[v.turn-1]?.text||'').slice(0,100)+' · ':'')+name(v.role)+' · '+vote[v.choice]),v.reason)).join('')}</details>`:'';
  }
  const confirmReview=()=>confirm(L(
   'یک درخواست برای انجام بخش تحلیلی این کار با مدل و شواهد مجاز جلسه ارسال شود؟',
   'Send one request to the meeting model to do the analytical work with authorized evidence?'));
  async function reviewAction(t){
   reviewing=true;
   const progress=el('actionProgress');
   progress.hidden=false;
   const started=Date.now();
   const tick=()=>{progress.textContent=L('در حال بررسی اقدام · زمان سپری‌شده: ','Reviewing action · elapsed: ')+Math.floor((Date.now()-started)/1000)+L(' ثانیه',' s')};
   tick();
   const timer=setInterval(tick,1000);
   render();
   try{
    if(await perform('execute',{target:t.id,consent:true}))note(L('نتیجهٔ بررسی ذخیره شد و آمادهٔ تأیید است.','Review result saved for confirmation.'));
   }finally{
    clearInterval(timer);reviewing=false;progress.hidden=true;render();
   }
  }
  async function act(key){
   const m=read(),d=m.draft;
   if(key==='task'||key==='task-and-review'){
    if(reviewing)return;
    const text=el('taskText').value.trim(),owner=el('taskOwner').value.trim(),due=el('taskDue').value;
    if(!text)return el('taskText').focus();
    const run=key==='task-and-review';
    if(run){
     if(!actionRole(m,{owner})||m.pending?.length||m.questionTo)return note(L('یک مسئول حاضر را انتخاب کنید و منتظر پایان نوبت جاری بمانید.','Choose a present assignee and wait for the current turn to finish.'));
     if(!confirmReview())return;
    }
    if(!await perform('task',{text,owner,due}))return;
    for(const k of ['taskText','taskOwner','taskDue'])el(k).value='';
    const assigned=arr(read().tasks).at(-1);
    if(run&&assigned)await reviewAction(assigned);
   }else if(key.startsWith('execute-')){
    const t=m.tasks[Number(key.split('-')[1])];
    if(!t||reviewing||!confirmReview())return;
    await reviewAction(t);
   }else if(key.startsWith('toggle-')||key.startsWith('remove-')||key.startsWith('report-')){
    const t=m.tasks[Number(key.split('-')[1])],del=key.startsWith('remove-'),report=key.startsWith('report-');
    if(!t)return;
    if(del){if(confirm(L('اقدام حذف شود؟','Delete action?')))await perform('removeTask',{target:t.id});return}
    if(t.done){await perform('reopen',{target:t.id});return}
    const value=prompt(report?L('گزارش پیشرفت و مانع را وارد کنید:','Enter progress and blockers:'):L('شواهد واقعی انجام اقدام را وارد کنید:','Enter actual completion evidence:'),t.evidence||'');
    if(value===null)return;
    const text=value.trim();
    if(!text)return note(L('گزارش یا شواهد را وارد کنید.','Enter a report or evidence.'));
    await perform(report?'reportTask':'complete',{target:t.id,text:text.slice(0,800)});
   }else if(key==='prefill'){
    el('docText').value=draftFromLog().slice(0,18000);el('docText').focus();
   }else if(key==='preview'){
    const title=el('docTitle').value.trim(),text=el('docText').value.trim();
    if(!title||!text)return note(L('عنوان و متن را وارد کنید.','Enter a title and content.'));
    const reviewRef=el('reviewPick').value;
    if(el('dest').value==='reviewEdit'&&!reviewRef)return el('reviewPick').focus();
    await perform('propose',{target:el('dest').value,title,text,reviewRef});
   }else if(['approve','reject','revise'].includes(key)&&d){
    if(key==='approve'&&!confirm(L('همین تغییر روی مقصد نمایش‌داده‌شده اعمال شود؟','Apply this exact change to the displayed destination?')))return;
    if(await perform(key==='approve'?'approve':'reject',{target:d.id})){
     if(key==='revise'){el('dest').value=d.kind;if(d.kind==='reviewEdit'){await el('dest').onchange();el('reviewPick').value=d.reviewRef}el('docText').value=d.text;el('docTitle').value=d.title;el('docText').focus()}
     else{el('docText').value='';el('dest').value='new';el('dest').onchange();note(key==='approve'?L('تغییر ثبت شد.','Change applied.'):L('پیشنهاد رد شد.','Rejected.'))}
    }
   }else if(key.startsWith('file-')||key.startsWith('report-')){
    const report=key.startsWith('report-'),format=key.split('-')[1];
    const theme=report?(document.documentElement.dataset.theme==='dotin'?'dotin':'system'):el('style').value;
    try{
     const res=await (typeof paaTransfers==='undefined'?fetch:paaTransfers.transfer)('/api/meetings/'+m.id+'/export?format='+format+'&style='+theme+(report?'&scope=transcript':'')+'&lang='+L('fa','en'),{headers:{Authorization:'Bearer '+token()},cache:'no-store'});
     if(!res.ok)throw Error();
     const url=URL.createObjectURL(await res.blob()),a=document.createElement('a');
     a.href=url;a.download=(report?'meeting-transcript.':'meeting.')+format;a.click();setTimeout(()=>URL.revokeObjectURL(url),4000);
    }catch{note(L('خروجی آماده نشد. مجوز و مرورگر محلی PDF را بررسی کنید.','Export unavailable. Check access and local browser for PDF.'))}
   }
  }
  panel.onclick=e=>{const key=e.target.closest('button')?.dataset.do;if(key){e.stopPropagation();void act(key)}};
  return render;
 }
 return {mark,meter,tools};
})();
