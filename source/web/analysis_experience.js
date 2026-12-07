// Additional insights are presentation-only. Existing analysis/rendering paths remain unchanged.
const originalAnalysisTabHTML=analysisTabHTML;
const journeyText=v=>typeof v==='string'?v:(v&&typeof v==='object'?(v.action||v.description||v.statement||''):'');
const journeyBox=(label,value,kind='')=>`<div class="journey-node ${kind}"><strong>${label}</strong><p>${value?esc(value):("<span class=\"journey-gap\">" + paaT("در شواهد مستند مشخص نشده؛ نیازمند بررسی تحلیلگر") + "</span>")}</p></div>`;
function scenarioJourney(a,x){
 const trigger=x.trigger||x.startEvent||x.startCondition||'', success=x.successEnd||x.endCondition||x.successOutcome||'',failed=x.failureEnd||x.failureOutcome||'';
 const steps=arr(x.steps).length?arr(x.steps):arr(x.mainFlow);let trace=arr(x.evidence);
 const stepNodes=steps.map((item,i)=>{
   const step=typeof item==='string'?{action:item}:obj(item); const name=journeyText(step),ref=step.serviceRef||'';
   return `<div class="journey-step"><span class="step-number">${i+1}</span><div><p>${esc(name||paaT('شرح گام در شواهد موجود نیست'))}</p>${step.actor?`<small>${paaT("نقش:")} ${esc(step.actor)}</small>`:''} ${ref?`<small>${paaT("سرویس:")} ${esc(svcName(a,ref))} — ${htmlTech(svcEndpoint(a,ref))}</small>`:''}${arr(step.fieldRefs).length?`<small>${paaT("فیلدها:")} ${arr(step.fieldRefs).map(v=>htmlTech(v)).join('، ')}</small>`:''}</div></div>`
 }).join('');
 const alts=arr(x.alternativePaths).length?arr(x.alternativePaths):arr(x.alternatives);
 const linked=arr(x.serviceRefs).map(ref=>`<span class="ux-pill">${esc(svcName(a,ref))} · ${htmlTech(svcEndpoint(a,ref))}</span>`).join('');
 const complete=Boolean(trigger&&success&&steps.length);
 return `<details class="ux-disclosure journey-card"><summary><span class="ux-index">↳</span><div class="review-summary-main"><b>${esc(x.name||'سناریوی فاقد عنوان')}</b><small>${complete?'مسیر آغاز تا پایان ثبت شده':paaT('مراحل آغاز / اجرا / پایان نیازمند تکمیل شواهد')}</small></div><span class="ux-more">${paaT("نمایش مسیر سناریو ▾")}</span></summary><div class="ux-disclosure-body"><p class="journey-description">${esc(x.description||paaT('شرح سناریو در مستند وارد نشده است.'))}</p>${x.actor?`<p>${paaT("بازیگر اصلی:")} ${esc(x.actor)}</p>`:''}<div class="journey-flow">${journeyBox(paaT('۱. رویداد آغازگر / Trigger'),trigger,'start')}${arr(x.preconditions).length?journeyBox(paaT('پیش‌شرط‌ها'),arr(x.preconditions).map(journeyText).join('؛ ')):''}<section class="journey-actions"><h4>${paaT("۲. جریان اصلی و ترتیب عملیات")}</h4>${stepNodes||("<div class=\"journey-gap\">" + paaT("گام‌های ترتیبی در منابع ثبت نشده‌اند؛ شرح کلی سناریو معادل فرآیند اجرایی تأییدشده نیست.") + "</div>")}</section>${journeyBox(paaT('۳. پایان موفق / نتیجه مورد انتظار'),success,'end')}${failed?journeyBox(paaT('پایان ناموفق / خطا'),failed,'fail'):''}${arr(x.postconditions).length?journeyBox(paaT('پس‌شرط‌ها'),arr(x.postconditions).map(journeyText).join('؛ ')):''}</div>${alts.length?`<details class="journey-alts"><summary>${paaT("شاخه‌ها و جریان‌های جایگزین (")}${alts.length})</summary>${alts.map(v=>{const m=obj(v);return `<div class="journey-alt"><strong>${esc(m.condition||m.name||paaT('شرط مشخص نشده'))}</strong><p>${esc(m.end||m.outcome||m.description||'')}</p>${arr(m.steps).map(p=>`<p>• ${esc(journeyText(p))}</p>`).join('')}</div>`}).join('')}</details>`:''}${linked?`<div class="ux-service-links">${linked}</div>`:''}<div class="journey-provenance">${trace.length?'شواهد ثبت‌شده: '+trace.length+' مورد':paaT('مرجع جزئیات مراحل در خروجی فعلی ثبت نشده است.')} ${!complete?' · وضعیت: نیازمند تکمیل بر اساس مستند یا Review':''}</div></div></details>`
}
function relationValue(x,k){let v=x?.[k];return typeof v==='string'?v:(v==null?'':JSON.stringify(v))}
function relationCards(a,items,kind){
 const dedup=new Set(),visible=[],unresolved=[];
 for(const rel of arr(items)){
  const m=obj(rel),f=obj(kind==='mapping'?m.source:m.from),t=obj(kind==='mapping'?m.target:m.to);
  const sf=String(f.fieldRef||f.path||''),tf=String(t.fieldRef||t.path||'');const sr=refFromField(f),tr=refFromField(t);
  const key=[sr,sf,tr,tf,m.mappingType||m.type||''].join('|');
  if(dedup.has(key))continue;dedup.add(key);
  const meaningful=Boolean(sr&&tr&&(sr!==tr||sf!==tf));
  (meaningful?visible:unresolved).push({m,f,t,sr,tr,sf,tf});
 }
 const rows=visible.map((item,i)=>{
  const {m,sr,tr,sf,tf}=item,why=relationValue(m,'purpose')||relationValue(m,'reason')||relationValue(m,'description'),outcome=relationValue(m,'result')||relationValue(m,'effect');
  return `<details class="ux-disclosure relation-card"><summary><span class="ux-index">${i+1}</span><div class="review-summary-main"><b>${kind==='mapping'?paaT('جریان انتقال داده'):paaT('وابستگی اجرایی')} · ${esc(m.mappingType||m.type||paaT('ثبت‌شده'))}</b><small>${esc(svcName(a,sr))} ← ${esc(svcName(a,tr))}</small></div><span class="ux-more">${paaT("هدف و جزئیات ▾")}</span></summary><div class="ux-disclosure-body"><div class="relation-columns"><div class="relation-side"><strong>${paaT("مبدأ")}</strong><b>${esc(svcName(a,sr))}</b><div>${htmlTech(svcEndpoint(a,sr))}</div>${sf?`<p>${paaT("فیلد:")} ${htmlTech(sf)}</p>`:''}</div><div class="relation-arrow">←</div><div class="relation-side"><strong>${paaT("مقصد")}</strong><b>${esc(svcName(a,tr))}</b><div>${htmlTech(svcEndpoint(a,tr))}</div>${tf?`<p>${paaT("فیلد:")} ${htmlTech(tf)}</p>`:''}</div></div><div class="relation-note"><b>${paaT("هدف:")}</b> ${why?esc(why):("<span class=\"journey-gap\">" + paaT("در داده‌های موجود علت این ارتباط توضیح داده نشده و باید بررسی شود.") + "</span>")}</div><div class="relation-note"><b>${paaT("نتیجه:")}</b> ${outcome?esc(outcome):("<span class=\"journey-gap\">" + paaT("خروجی مورد انتظار این ارتباط مستند نشده است.") + "</span>")}</div><small>${paaT("امتیاز اطمینان مبتنی بر شواهد:")} ${typeof m.confidence==='number'?Math.round(m.confidence*100)+paaT('٪'):'ثبت نشده'} (${paaT("ملاک تأیید نهایی نیست")})</small></div></details>`
 }).join('');
 return `${rows||("<div class=\"ux-empty\">" + paaT("رابطه بین دو سرویس یا فیلد با شواهد کافی یافت نشده است.") + "</div>")}${unresolved.length?`<details class="ux-disclosure relation-unresolved"><summary>${paaT("رکوردهای خودارجاع یا ناقص (")}${unresolved.length}) · ${paaT("برای جلوگیری از نمایش گمراه‌کننده کنار گذاشته شده‌اند")} ▾</summary><div class="ux-disclosure-body">${paaT("این ردیف‌ها مبدأ/مقصد یکسان یا نامشخص دارند و تا ارائه شواهد مستقل، نگاشت یا وابستگی تأییدشده محسوب نمی‌شوند.")}</div></details>`:''}`
}
function usageBadge(u,operations=[]){
 const m=obj(u),measured=Number(m.measuredRequests||0),missing=Number(m.unreportedRequests||0);
 const groups=new Map();for(const op of arr(operations)){const label=String(op.stage||'مرحله نامشخص');if(!groups.has(label))groups.set(label,{name:label,input:0,output:0,total:0,count:0,missing:0});const x=groups.get(label);if(op.measured){x.input+=Number(op.inputTokens||0);x.output+=Number(op.outputTokens||0);x.total+=Number(op.totalTokens||0);x.count++}else x.missing++}
 const measuredStages=[...groups.values()].filter(x=>x.count>0);const sorted=[...measuredStages].sort((a,b)=>b.total-a.total);const most=sorted[0],least=sorted[sorted.length-1];
 return `<section class="ai-usage-panel token-neon-panel" id="liveTokenUsage" aria-label="${paaT("مصرف توکن هوش مصنوعی")}"><div><strong>${paaT("مصرف توکن ثبت‌شده AI")}</strong><small>${measured?'طبق گزارش واقعی ارائه‌دهنده':'داده مصرف توکن از ارائه‌دهنده دریافت نشده است'}</small></div><div class="usage-kpis"><span>${paaT("ورودی:")} <b>${measured?Number(m.inputTokens||0).toLocaleString(paaAppearance.english?'en-GB':'fa-IR'):'نامشخص'}</b></span><span>${paaT("خروجی:")} <b>${measured?Number(m.outputTokens||0).toLocaleString(paaAppearance.english?'en-GB':'fa-IR'):'نامشخص'}</b></span><span>${paaT("جمع گزارش‌شده:")} <b>${measured?Number(m.totalTokens||0).toLocaleString(paaAppearance.english?'en-GB':'fa-IR'):'نامشخص'}</b></span></div>
 <details class="token-operations-details"><summary>${paaT("راهنمای توکن‌ها و ریزمصرف مراحل تحلیل")} <span class="token-chevron">⌄</span></summary><div class="token-breakdown-content"><p><strong>${paaT("توکن ورودی:")}</strong> ${paaT("حجم درخواست‌هایی است که برای مدل ارسال شده‌اند؛ مانند دستور تحلیل، متن مستند و سوئگر سرویس‌ها.")}</p><p><strong>${paaT("توکن خروجی:")}</strong> ${paaT("حجم پاسخی است که مدل تولید کرده، از جمله تحلیل سناریوها، قواعد و نگاشت‌ها.")}</p><p>${paaT("اعداد تنها هنگام دریافت Usage واقعی از ارائه‌دهنده ثبت می‌شوند؛ درخواست‌های فاقد آمار با برچسب نامشخص نمایش داده می‌شوند.")}</p>${most?`<div class="token-extremes"><p><b>${paaT("بیشترین مصرف ثبت‌شده:")}</b> ${esc(most.name)} — ${most.total.toLocaleString(paaAppearance.english?'en-GB':'fa-IR')} ${paaT("توکن")}</p><p><b>${paaT("کمترین مصرف ثبت‌شده:")}</b> ${esc(least.name)} — ${least.total.toLocaleString(paaAppearance.english?'en-GB':'fa-IR')} ${paaT("توکن")}</p></div>`:''}${groups.size?`<div class="table-wrap"><table class="token-operations-table"><thead><tr><th>${paaT("مرحله")}</th><th>${paaT("ورودی")}</th><th>${paaT("خروجی")}</th><th>${paaT("جمع")}</th><th>${paaT("درخواست‌ها")}</th></tr></thead><tbody>${[...groups.values()].map(x=>`<tr><td>${esc(x.name)}</td><td>${x.count?x.input.toLocaleString(paaAppearance.english?'en-GB':'fa-IR'):'نامشخص'}</td><td>${x.count?x.output.toLocaleString(paaAppearance.english?'en-GB':'fa-IR'):'نامشخص'}</td><td>${x.count?x.total.toLocaleString(paaAppearance.english?'en-GB':'fa-IR'):'نامشخص'}</td><td>${x.count.toLocaleString(paaAppearance.english?'en-GB':'fa-IR')}${x.missing?' · '+x.missing.toLocaleString(paaAppearance.english?'en-GB':'fa-IR')+' بدون Usage':''}</td></tr>`).join('')}</tbody></table></div>`:("<p>" + paaT("برای تحلیل‌های قدیمی، ریزمصرف مرحله‌ای ثبت نشده است؛ جمع مصرف موجود همچنان معتبر باقی می‌ماند.") + "</p>")}</div></details>${missing?`<small class="usage-warning">${Number(missing).toLocaleString(paaAppearance.english?'en-GB':'fa-IR')} ${paaT("پاسخ موفق، آمار مصرف برنگردانده؛ جمع بالا لزوماً کل هزینه تحلیل نیست.")}</small>`:''}<small>${paaT("توکن‌ها از داده Usage API استخراج می‌شوند و برآورد ساختگی نیستند.")}</small></section>`
}
const paaStageLabels = [
 ['Queued', 'در صف پردازش', 'در صف'],
 ['Reading sources', 'خواندن منابع', 'خواندن و آماده‌سازی مستند مبدا'],
 ['Reading team Swagger', 'خواندن سوئگر تیم', 'بارگذاری سوئگرهای Swagger'],
 ['Parsing API document', 'پردازش مستند API'],
 ['Preparing AI service discovery', 'آماده‌سازی شناسایی سرویس‌ها با هوش مصنوعی', 'آماده‌سازی اتصال هوش مصنوعی'],
 ['Identifying relevant services', 'جستجوی سرویس‌های مرتبط', 'شناسایی سرویس‌های مرتبط'],
 ['Reconciling Swagger and API documentation', 'تطبیق سوئگر با مستند API', 'Reconciling contracts', 'تطبیق سوئگرهای مستند و Swagger'],
 ['AI semantic analysis', 'تحلیل معنایی با هوش مصنوعی', 'آغاز تحلیل معنایی و سناریوها'],
 ['Rendering documentation', 'ساخت صفحات مستندات'],
 ['AI analysis interrupted. Retry available.', 'تحلیل هوش مصنوعی ناتمام؛ امکان تلاش مجدد'],
 ['Needs review', 'نیازمند بررسی', 'موارد نیازمند Review شناسایی شدند'],
 ['Completed', 'تکمیل شد', 'تحلیل تکمیل شد', 'تکمیل‌شده'],
 ['Analysis complete, evidence limitations remain', 'تحلیل تکمیل شد؛ شواهد محدود است', 'تکمیل با محدودیت'],
 ['Failed', 'ناموفق'],
 ['Analysis interrupted after shutdown. Resume available.', 'تحلیل نیمه‌تمام پس از بسته‌شدن برنامه — قابل ادامه'],
 ['Analysis interrupted after shutdown', 'اجرای ناتمام پس از بسته‌شدن برنامه'],
 ['Resumed analysis completed in a new run', 'ادامه تحلیل در اجرای جدید تکمیل شد'],
 ['Stopped by user', 'متوقف‌شده به درخواست کاربر', 'متوقف شده به درخواست کاربر'],
 ['Cancelled by user', 'لغوشده به درخواست کاربر', 'لغو شده به درخواست کاربر', 'Canceled by user', 'لغو‌شده به درخواست کاربر'],
 ['Queued to resume analysis', 'در صف ادامه تحلیل'],
 ['Resuming unfinished analysis stages', 'ادامه مراحل تکمیل‌نشده تحلیل'],
 ['Running', 'در حال تحلیل', 'در حال پردازش'],
 ['AI connection required', 'نیازمند اتصال AI'],
 ['Unknown stage', 'مرحله نامشخص']
];
function paaStageKey(value){
 return String(value??'').normalize('NFC').trim().replace(/[\s\u200c_]+/g,' ').toLowerCase();
}
const paaStageLookup = new Map(paaStageLabels.flatMap(labels=>labels.map(label=>[paaStageKey(label),labels])));
const paaStageStatus = {
 QUEUED:'Queued', RUNNING:'Running', NEEDS_REVIEW:'Needs review', COMPLETED:'Completed',
 FAILED:'Failed', PARTIAL:'Analysis complete, evidence limitations remain', NEEDS_AI:'AI connection required',
 AI_INTERRUPTED:'AI analysis interrupted. Retry available.', INTERRUPTED:'Analysis interrupted after shutdown', SUPERSEDED:'Resumed analysis completed in a new run',
 CANCELLED:'Cancelled by user', STOPPED:'Stopped by user', PAUSED:'Stopped by user'
};
const paaNumberedStages = [
 ['استخراج سناریوها و قوانین، بخش','Extracting scenarios and rules, part'],
 ['بررسی ارتباطات سرویس‌ها، گروه','Checking service relationships, group'],
 ['بازیابی خودکار سناریوها، بخش','Recovering scenarios, part'],
 ['بازیابی خودکار ارتباطات، گروه','Recovering service relationships, group']
];
function paaStageLabelsFor(raw,status) {
 const key=paaStageKey(raw);
 const known=paaStageLookup.get(key);
 if(known)return known;
 for(const [fa,en] of paaNumberedStages){
  const match=key.match(new RegExp('^(?:'+paaStageKey(fa)+'|'+paaStageKey(en)+') ([0-9۰-۹٠-٩]+)(?: (?:از|of) ([0-9۰-۹٠-٩]+))?$'));
  if(!match)continue;
  const latin=value=>value?.replace(/[۰-۹٠-٩]/g,d=>String(d.charCodeAt(0)-(d<='٩'?0x660:0x6f0)));
  const part=latin(match[1]), total=latin(match[2]);
  return [en+' '+part+(total?' of '+total:''),fa+' '+faDigits(part)+(total?' از '+faDigits(total):'')];
 }
 return paaStageLookup.get(paaStageKey(Object.hasOwn(paaStageStatus,status)?paaStageStatus[status]:'Unknown stage'));
}
function stageEnglish(raw,status){return paaStageLabelsFor(raw,status)[0]}
function stageFa(raw,status){return paaStageLabelsFor(raw,status)[paaAppearance.english?0:1]}
function analysisStageHistoryHTML(history,finished=false){
 const steps=arr(history),last=new Map();steps.forEach((s,i)=>last.set(String(s.stage),i));
 const unique=steps.filter((s,i)=>last.get(String(s.stage))===i).slice(-15);
 return unique.map((x,i)=>{const pct=Math.max(0,Math.min(100,Number(x.progress)||0));const done=finished||i<unique.length-1;
 const isFailure=/ناموفق|ناتمام|قطع|خطا|failed|interrupted/i.test(String(x.stage));
 const label=isFailure?'نیازمند بررسی · '+pct.toLocaleString(paaAppearance.english?'en-GB':'fa-IR')+'٪ کل تحلیل':(done?'مرحله ثبت‌شده · ':'مرحله جاری · ')+pct.toLocaleString(paaAppearance.english?'en-GB':'fa-IR')+'٪ کل تحلیل';
 return `<li><span>${esc(stageFa(x.stage))}</span><b class="${isFailure?'stage-pending':done?'stage-done':'stage-active'}">${label}</b></li>`}).join('')
}
function progressExperience(r){const pct=Math.max(0,Math.min(100,Number(r.progress)||0));const steps=arr(r.stageHistory);return `<section class="neon-progress-card" id="liveProgress" aria-live="polite"><div class="neon-progress-head">${paaProcessingClock("analysis-processing",r)}<div><small>${paaT("پردازش فعال · مرحله جاری")}</small><h2 id="liveStageName">${esc(stageFa(r.stage))}</h2><span class="paa-info-tip" tabindex="0" title="${paaT("زمان تکمیل به حجم مستند و پاسخ‌گویی مدل هوش مصنوعی وابسته است. نتایج مراحل موفق در سامانه ثبت می‌شوند.")}">ⓘ</span></div><div class="neon-progress-percent" id="liveProgressPercent">${pct.toLocaleString(paaAppearance.english?'en-GB':'fa-IR')}<small>${paaT("٪")}</small></div></div><div class="neon-progress-track" role="progressbar" aria-label="${paaT("پیشرفت مراحل تحلیل")}" aria-valuemin="0" aria-valuemax="100" aria-valuenow="${pct}"><div id="liveProgressFill" class="neon-progress-fill" style="width:${pct}%"></div></div><div class="neon-progress-pulse" title="${paaT("وضعیت هر مرحله از سرور دریافت می‌شود")}"><span class="live-beacon"></span>${paaT("پردازش فعال")}</div><details class="stage-history"><summary id="liveHistoryHeader">${paaT("مشاهده اقدامات انجام‌شده تا این لحظه (")}${steps.length}) ▾</summary><ol id="liveStageList">${analysisStageHistoryHTML(steps)}</ol></details></section>`}
async function loadSwaggerImpact(run){const box=document.getElementById('swaggerImpactArea');if(!box)return;try{const report=await get(`/analysis/${run}/swagger-impact`);if(!document.getElementById('swaggerImpactArea'))return;box.innerHTML=swaggerImpactReport(report,true)}catch(e){box.innerHTML=`<div class="ux-help impact-error"><strong>${paaT("مقایسه Swagger کامل نشد")}</strong><p>${bidiError(e.message)}</p><p>${paaT("فایل‌های نسخه فعال و نسخه مبنای تحلیل باید در دسترس و قابل خواندن باشند. این خطا نتیجه تحلیل قبلی را تغییر نمی‌دهد.")}</p></div>`}}
function swaggerImpactReport(rep,single=false){
 const r=obj(rep),affected=arr(r.affected),newOperations=arr(r.newOperations),fieldChanges=arr(r.fieldChanges);
 const csv=`<button class="btn small ghost" onclick="paaSwaggerDownload('/analysis/${Number(r.runId)}/swagger-impact?format=csv','analysis-impact-${Number(r.runId)}.csv')">${paaT("⇩ CSV · جزئیات کامل")}</button>`;
 const json=`<button class="btn small ghost" onclick="paaSwaggerDownload('/analysis/${Number(r.runId)}/swagger-impact','analysis-impact-${Number(r.runId)}.json')">⇩ JSON</button>`;
 const fieldTable=single&&fieldChanges.length?`<h3>${paaT("تغییرات فیلدهای سرویس‌های مورد استفاده")}</h3><div class="table-wrap"><table><thead><tr><th>${paaT("سرویس / متد")}</th><th>${paaT("نوع تغییر")}</th><th>${paaT("نام فیلد / محل")}</th><th>${paaT("قبل")}</th><th>${paaT("بعد")}</th></tr></thead><tbody>${fieldChanges.slice(0,100).map(c=>`<tr><td><code dir="ltr">${paaSwaggerLinkHTML(c.operation,r.swaggerTargets)}</code></td><td>${esc(paaSwaggerKindLabel?.[c.kind]||c.kind)}</td><td><code dir="ltr">${esc(c.field||c.location||'—')}</code></td><td><code dir="ltr">${esc(c.before||'—')}</code></td><td><code dir="ltr">${esc(c.after||'—')}</code></td></tr>`).join('')}</tbody></table></div>${fieldChanges.length>100?`<p class="paa-sw-muted">${paaT("نمایش ۱۰۰ مورد نخست از")} ${faDigits(fieldChanges.length)} ${paaT("مورد؛ گزارش کامل در خروجی CSV/JSON موجود است.")}</p>`:''}`:'';
 return `<section class="panel"><div class="panel-head"><div><h2>${single?esc(r.title||paaT('اثر تغییر Swagger بر مستند تحلیل')):paaT('مقایسه سوئگر فنی')}</h2><p>${paaT("نسخه مبنا:")} ${esc(r.baselineVersion??'نامشخص')} → ${paaT("نسخه فعال:")} ${esc(r.activeVersion??'نامشخص')}</p></div>${r.same?("<span class=\"decision-badge approved\">" + paaT("بدون تغییر") + "</span>"):`<span class="decision-badge ${affected.length?'rejected':'edited'}">${faDigits(affected.length)} ${paaT("سرویس نیازمند بازبینی")}</span>`}</div><div class="impact-content">${single?`<div class="toolbar">${csv}${json}</div>`:''}${r.same?("<p>" + paaT("نسخه استفاده‌شده در این تحلیل با نسخه فعال از نظر سوئگر برابر است.") + "</p>"):`<p><b>${faDigits(affected.length)}</b> ${paaT("عملیات مورد استفاده تغییر کرده یا حذف شده‌اند.")} <b>${faDigits(newOperations.length)}</b> ${paaT("عملیات جدید به Swagger افزوده شده‌اند که به‌صورت خودکار متعلق به این تحلیل تلقی نمی‌شوند.")}</p>`}
 ${affected.map(c=>`<details class="ux-disclosure impact-row"><summary>${methodBadge(c.method)} <b>${esc(c.businessName||'سرویس مرتبط')}</b> <bdi dir="ltr">${paaSwaggerLinkHTML(c.method+' '+c.endpoint,r.swaggerTargets)}</bdi> <span class="decision-badge ${c.kind==='REMOVED'?'rejected':'edited'}">${c.kind==='REMOVED'?'حذف‌شده':paaT('تغییر سوئگر')}</span></summary><div class="ux-disclosure-body"><p>${esc(c.explanation)}</p><p>${paaT("مستند قبلی تغییر نکرده است؛ لازم است فیلدها، قواعد و سناریوهای مرتبط بازبینی شوند.")}</p></div></details>`).join('')}
 ${r.fieldComparisonLimited?("<p role=\"status\" class=\"journey-gap\">" + paaT("پوشش مقایسهٔ فیلدها کامل نیست. ردیف‌ها بر اساس بخش‌های قابل تطبیق سوئگر گزارش شده‌اند.") + "</p>"):''}
 ${fieldTable}
 ${single&&newOperations.length?`<details class="ux-disclosure impact-row"><summary>${paaT("عملیات اضافه‌شده به Swagger (")}${faDigits(newOperations.length)}) ▾</summary><div class="ux-disclosure-body">${newOperations.slice(0,70).map(c=>`<p>${methodBadge(c.method)} <bdi dir="ltr">${paaSwaggerLinkHTML(c.method+' '+c.endpoint,r.swaggerTargets)}</bdi></p>`).join('')}${newOperations.length>70?("<p>" + paaT("فقط ۷۰ مورد نخست نمایش داده شده‌اند.") + "</p>"):''}</div></details>`:''}
 ${arr(r.missingEvidence).map(x=>`<p class="journey-gap">${esc(x)}</p>`).join('')}</div></section>`
}
async function openTeamSwaggerImpact(team){
 modal(paaT("اثر تغییر Swagger بر مستندات تحلیل"),`<div id="teamImpactArea" class="impact-modal-loading">${paaT("در حال دریافت گزارش تحلیل‌ها…")}</div><div id="teamImpactPager"></div>`,true);
 await paaTeamSwaggerImpactPage(team,0);
}
async function paaTeamSwaggerImpactPage(team,offset){
 const box=document.getElementById('teamImpactArea');if(!box)return;
 try{
  const data=await get(`/teams/${team}/swagger-impact?offset=${Number(offset)||0}&limit=${paaListPageSize}`);
  if(!box.isConnected)return;
  const list=arr(data.analyses);
  const header=`<div class="toolbar"><span class="pill">${faDigits(data.total)} ${paaT("مستند در محدوده مجاز")}</span><button class="btn small ghost" onclick="paaSwaggerDownload('/teams/${team}/swagger-impact?format=csv','team-impact-${team}.csv')">${paaT("⇩ گزارش کامل CSV")}</button></div><p class="paa-sw-explain">${paaT("نام هر مستند جایگزین شناسه داخلی شده است. گزارش تغییرات نسبت به نسخه مبنای همان تحلیل محاسبه می‌شود.")}</p>`;
  box.innerHTML=header+(list.map(r=>`<div class="team-impact-entry"><a href="/analysis/${Number(r.runId)}?tab=swaggerImpact" target="_blank" rel="noopener">${esc(r.title||paaT('مستند تحلیل بدون عنوان'))} ↖</a>${r.error?`<p class="journey-gap">${esc(r.error)}</p>`:swaggerImpactReport(r,false)}</div>`).join('')||("<p>" + paaT("تحلیلی در این محدوده ثبت نشده است.") + "</p>"));
  const pager=document.getElementById('teamImpactPager');
  const total=Number(data.total)||0;
  const page=Math.floor((Number(offset)||0)/paaListPageSize);
  const last=Math.max(0,Math.ceil(total/paaListPageSize)-1);
  if(page>last) {
   void paaTeamSwaggerImpactPage(team,last*paaListPageSize);
   return;
  }
  if(pager)pager.replaceChildren(paaPagerButtons(total,page,next=>paaTeamSwaggerImpactPage(team,next*paaListPageSize)).nav);
  if(typeof paaEnhanceTables==='function')paaEnhanceTables(box);
 }catch(e){if(document.getElementById('teamImpactArea'))box.textContent='امکان بررسی وجود ندارد: '+e.message}
}
analysisTabHTML=function(r,t){
 if(t==='swaggerImpact')return infoBanner('swaggerImpact')+("<div id=\"swaggerImpactArea\" class=\"impact-modal-loading\">" + paaT("در حال محاسبه تغییرات نسبت به نسخه مبنا…") + "</div>");
 const a=obj(r.analysis),s=obj(a.analysisSummary);
 if(t==='overview')return originalAnalysisTabHTML(r,t);
 if(t==='mapping')return infoBanner(t)+`<div class="relation-explain">${paaT("Mapping نشان می‌دهد خروجی کدام فیلد به ورودی کدام فیلد منتقل می‌شود؛ Dependency نشان می‌دهد اجرای کدام سرویس به نتیجه سرویس دیگر وابسته است. روابط خودارجاع یا بدون شاهد در بخش جداگانه برای بازبینی نمایش داده می‌شوند.")}</div><div class="split equal"><section class="panel"><div class="panel-head"><h2>${paaT("Mapping · انتقال داده")}</h2></div><div class="ux-stack">${relationCards(a,a.fieldMappings,'mapping')}</div></section><section class="panel"><div class="panel-head"><h2>${paaT("Dependency · ترتیب اجرا")}</h2></div><div class="ux-stack">${relationCards(a,a.dependencies,'dependency')}</div></section></div>`;
 return originalAnalysisTabHTML(r,t);
};
helpText.swaggerImpact='تغییرات Swagger فعال تیم با نسخه‌ای که همین تحلیل بر اساس آن اجرا شده مقایسه می‌شود. فقط عملیات واقعاً مورد استفاده به عنوان «تحت تأثیر» علامت می‌خورند؛ اضافه‌شدن عملیات جدید به معنی تغییر قطعی Use Case قبلی نیست.';
