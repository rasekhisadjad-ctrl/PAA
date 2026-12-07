/* Trim terminal punctuation of actual headings only, not ordinary content. */
(()=>{
 const selector='h1,h2,h3,h4,h5,h6,.page-head p,.panel-head p,.subhead,.paa-gateway-inner > p';
 let pending=new Set(),scheduled=false;
 function tidy(el){const walker=document.createTreeWalker(el,NodeFilter.SHOW_TEXT);let node,last;
  while((node=walker.nextNode()))if(node.textContent.trim())last=node;
  if(last){const next=last.textContent.replace(/[.。．۔]+\s*$/u,'');if(last.textContent!==next)last.textContent=next;}}
 function enqueue(n){if(!n||n.nodeType!==1)return;
  if(n.matches?.(selector))pending.add(n);
  n.querySelectorAll?.(selector).forEach(el=>pending.add(el));
  if(!pending.size||scheduled)return;
  scheduled=true;requestAnimationFrame(()=>{scheduled=false;const items=[...pending];pending.clear();items.forEach(tidy)});}
 function boot(){for(const id of ['app','overlay']){const host=document.getElementById(id);if(!host)continue;
  new MutationObserver(records=>{for(const r of records)for(const n of r.addedNodes)enqueue(n)}).observe(host,{childList:true,subtree:true});enqueue(host)}}
 if(document.readyState==='loading')document.addEventListener('DOMContentLoaded',boot);else boot();
})();
