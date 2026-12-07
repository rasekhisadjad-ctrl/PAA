function paaProcessingText(seconds) {
 const total=Math.max(0,Math.floor(Number(seconds)||0));
 return faDigits([Math.floor(total/3600),Math.floor(total/60)%60,total%60].map(n=>String(n).padStart(2,'0')).join(':'));
}
function paaProcessingPaint(clock) {
 const start=Date.parse(clock.dataset.started);
 const saved=Number(clock.dataset.seconds)||0;
 const elapsed=Number.isFinite(start)?Math.max(0,(Date.now()-start)/1000):0;
 clock.textContent=paaProcessingText(saved+elapsed);
}
let paaProcessingTimer=0;
function paaProcessingTick() {
 const clocks=document.querySelectorAll('[data-paa-clock][data-started]:not([data-started=""])');
 if(!clocks.length){clearInterval(paaProcessingTimer);paaProcessingTimer=0;return}
 for(const clock of clocks)paaProcessingPaint(clock);
}
function paaProcessingBind(root=document) {
 root.querySelectorAll('[data-paa-clock]').forEach(paaProcessingPaint);
 if(!paaProcessingTimer && root.querySelector('[data-paa-clock]:not([data-started=""])'))paaProcessingTimer=setInterval(paaProcessingTick,1000);
}
function paaProcessingClock(scope,run) {
 const live=['RUNNING','CANCEL_REQUESTED'].includes(run.status)&&!run.completedAt;
 return `<time class="paa-processing-clock" id="${scope}" dir="ltr" data-paa-clock data-seconds="${Number(run.processingSeconds)||0}" data-started="${esc(live?run.startedAt||'':'')}" aria-label="${paaT('زمان پردازش')}">${paaProcessingText(run.processingSeconds)}</time>`;
}
function paaProcessingSync(id,run) {
 const clock=document.getElementById(id);
 if(!clock)return;
 clock.dataset.seconds=String(Number(run.processingSeconds)||0);
 clock.dataset.started=['RUNNING','CANCEL_REQUESTED'].includes(run.status)&&!run.completedAt?run.startedAt||'':'';
 paaProcessingBind(clock.parentElement);
}
