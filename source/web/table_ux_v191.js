/* Optimized, read-only sticky tables with local sort and filter. */
(()=>{
 const collator=new Intl.Collator(paaAppearance.english?'en':'fa',{numeric:true,sensitivity:'base'});
 const normalize=x=>String(x||'').replace(/[۰-۹]/g,c=>String('۰۱۲۳۴۵۶۷۸۹'.indexOf(c))).replace(/[٠-٩]/g,c=>String('٠١٢٣٤٥٦٧٨٩'.indexOf(c))).trim();
 const pending=new Set();let scheduled=false;
 function decorate(table){
  if(table.dataset.paaTableEnhanced||!table.tHead||!table.tBodies.length)return;
  
  if(paaIsAnalysisOutput(table)&&table.tBodies[0].rows.length>600){table.dataset.paaTableEnhanced='too-large';return;}
  const heads=Array.from(table.tHead.rows[0]?.cells||[]);if(!heads.length)return;
  table.dataset.paaTableEnhanced='1';const body=table.tBodies[0];
  let host=table.parentElement;
  if(!host.classList.contains('table-wrap')&&!host.classList.contains('paa-db-results-scroll')&&!host.classList.contains('paa-sw-table-scroll')){
   const wrapper=document.createElement('div');wrapper.className='paa-table-scroll-v191';host.insertBefore(wrapper,table);wrapper.appendChild(table);host=wrapper;
  }
  host.classList.add('paa-smart-table-host');
  const pager=paaIsAnalysisOutput(table)?null:paaPaginateList(body,{anchor:host,items:()=>Array.from(body.rows)});
  const toolbar=document.createElement('div');toolbar.className='paa-smart-table-toolbar';
  const search=document.createElement('input');search.type='search';search.placeholder=paaT("⌕ فیلتر ردیف‌های جدول");search.setAttribute('aria-label',paaT('فیلتر جدول'));
  const note=document.createElement('small');note.className='paa-smart-table-count';toolbar.append(search,note);host.parentElement.insertBefore(toolbar,host);
  let sortCol=-1,ascending=true;
  function filter(){let visible=0;const query=normalize(search.value).toLowerCase();
   for(const tr of body.rows){const show=!query||normalize(tr.textContent).toLowerCase().includes(query);tr.hidden=!show;if(show)visible++}
   pager?.update(true);
   note.textContent=visible.toLocaleString(paaAppearance.english?'en-GB':'fa-IR')+' '+(paaAppearance.english ? (visible===1 ? 'row' : 'rows') : 'ردیف');}
  search.addEventListener('input',filter);
  for(let index=0;index<heads.length;index++){
   const th=heads[index];th.classList.add('paa-sortable-heading');th.tabIndex=0;th.title=(th.title?th.title+' · ':'')+paaT('مرتب‌سازی جدول');
   const label=document.createElement('span');
   label.className='paa-table-heading-label';
   label.append(...th.childNodes);
   th.appendChild(label);
   function sort(){ascending=sortCol===index?!ascending:true;sortCol=index;
    const rows=Array.from(body.rows);rows.sort((x,y)=>collator.compare(normalize(x.cells[index]?.textContent),normalize(y.cells[index]?.textContent))*(ascending?1:-1));
    for(const tr of rows)body.appendChild(tr);
    for(const h of heads)h.removeAttribute('aria-sort');th.setAttribute('aria-sort',ascending?'ascending':'descending');filter();}
   th.addEventListener('click',e=>{if(!e.target.closest('a,button,input,select'))sort()});
   th.addEventListener('keydown',e=>{if(e.key==='Enter'||e.key===' '){e.preventDefault();sort()}});
  }
  filter();
 }
 function enqueue(root){if(!root||root.nodeType!==1)return;
  if(root.matches?.('table'))pending.add(root);
  root.querySelectorAll?.('table').forEach(t=>pending.add(t));
  if(scheduled||!pending.size)return;
  scheduled=true;requestAnimationFrame(()=>{scheduled=false;const tables=[...pending];pending.clear();tables.forEach(decorate)});
 }
 window.paaEnhanceTables=enqueue;
 function boot(){for(const id of ['app','overlay']){const host=document.getElementById(id);if(!host)continue;
   new MutationObserver(records=>{for(const r of records)for(const n of r.addedNodes)enqueue(n)}).observe(host,{childList:true,subtree:true});
   enqueue(host);
  }}
 if(document.readyState==='loading')document.addEventListener('DOMContentLoaded',boot);else boot();
})();
