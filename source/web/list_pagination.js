const paaListPageSize = 10;
const paaListPagers = new WeakMap();

function paaIsAnalysisOutput(node) {
 return /^\/analysis\/\d+\/?$/.test(location.pathname) && !!node.closest('#app, #overlay');
}

function paaPagerButtons(total, page, onPage) {
 const nav=document.createElement('nav');
 nav.className='paa-list-pagination';
 nav.setAttribute('aria-label',paaT('صفحه‌بندی'));
 const label=document.createElement('span');
 label.setAttribute('aria-live','polite');
 const buttons=['صفحه اول','صفحه قبل','صفحه بعد','صفحه آخر'].map(name=>{
  const button=document.createElement('button');
  button.type='button';
  button.className='btn small ghost';
  button.textContent=paaT(name);
  return button;
 });
 nav.append(buttons[0],buttons[1],label,buttons[2],buttons[3]);
 function update(count,index) {
  const pages=Math.max(1,Math.ceil(count/paaListPageSize));
  const destinations=[0,index-1,index+1,pages-1];
  for(let i=0;i<buttons.length;i++) {
   buttons[i].disabled=i<2?index===0:index>=pages-1;
   buttons[i].onclick=()=>onPage(destinations[i]);
  }
  nav.hidden=pages<2;
  label.textContent=paaFormat('صفحه {page} از {pages} · {count} رکورد',{
   page:faDigits(index+1),pages:faDigits(pages),count:faDigits(count),
  });
 }
 update(total,page);
 return {nav,update};
}

function paaPaginateList(list,{anchor=list,items=()=>[...list.children],initialPage=0}={}) {
 let state=paaListPagers.get(list);
 if(state)return state;
 let page=initialPage;
 let pager;
 function update(reset=false) {
  const records=items();
  const eligible=records.filter(row=>!row.hidden);
  if(reset)page=0;
  page=Math.max(0,Math.min(page,Math.ceil(eligible.length/paaListPageSize)-1));
  const start=page*paaListPageSize;
  const shown=new Set(eligible.slice(start,start+paaListPageSize));
  for(const row of records)row.toggleAttribute('data-paa-page-hidden',!shown.has(row));
  if(!pager && eligible.length>paaListPageSize) {
   pager=paaPagerButtons(eligible.length,page,next=>{page=next;update();});
   anchor.after(pager.nav);
  }
  pager?.update(eligible.length,page);
 }
 state={update,get page(){return page;}};
 paaListPagers.set(list,state);
 update();
 return state;
}

function paaMountRecordList(list,initialPage=0) {
 if(!list.isConnected || (paaIsAnalysisOutput(list) && !list.hasAttribute('data-paa-page-always')))return;
 const selector=list.dataset.paaPaginate;
 return paaPaginateList(list,{initialPage,items:()=>[...list.children].filter(row=>!selector||row.matches(selector))});
}

// Record-list markers are explicit so menus, form options and analysis results
// retain their layout. Observe child changes to account for asynchronous lists.
function paaScanRecordLists(node,lists) {
 if(node.nodeType!==1)return;
 if(node.hasAttribute('data-paa-paginate'))lists.add(node);
 for(const list of node.querySelectorAll('[data-paa-paginate]'))lists.add(list);
}
new MutationObserver(records=>{
 const lists=new Set();
 for(const {target,addedNodes} of records) {
  if(target.nodeType===1 && target.hasAttribute('data-paa-paginate'))lists.add(target);
  for(const node of addedNodes)paaScanRecordLists(node,lists);
 }
 for(const list of lists) {
  const existing=paaListPagers.get(list);
  if(existing)existing.update();
  else paaMountRecordList(list);
 }
}).observe(document.body,{childList:true,subtree:true});
