function paaExportStyle(){
 return document.documentElement.dataset.theme==='dotin'?'dotin':'system';
}
function paaExportURL(path){
 const url=new URL(path,location.origin);
 if(url.origin!==location.origin)throw new Error(paaT('دریافت فایل موفق نبود.'));
 url.searchParams.set('exportStyle',paaExportStyle());
 return url;
}
async function paaSaveResponse(url,name){
 const end=paaBeginWait();
 try{
  const r=await (typeof paaTransfers==='undefined'?fetch:paaTransfers.transfer)(url,{headers:{Authorization:`Bearer ${token()}`},cache:'no-store'});
  if(!r.ok){toast(paaResponseMessage(await r.json().catch(()=>null),'دریافت فایل موفق نبود.',r.status),'error');return}
  const disposition=r.headers.get('Content-Disposition')||'';
  const serverName=disposition.match(/filename\s*=\s*"([^"]+)"|filename\s*=\s*([^;]+)/i);
  const encodedName=disposition.match(/filename\*=UTF-8''([^;]+)/i);
  let unicodeName='';
  try{if(encodedName)unicodeName=decodeURIComponent(encodedName[1]);}catch{}
  const href=URL.createObjectURL(await r.blob());
  const link=document.createElement('a');
  link.href=href;link.download=unicodeName||serverName?.[1]||serverName?.[2]?.trim()||name||url.pathname.split('/').pop();
  document.body.append(link);link.click();link.remove();
  setTimeout(()=>URL.revokeObjectURL(href),120000);
 }catch(e){toast(paaReadableError(e.message,'دریافت فایل موفق نبود.'),'error')}finally{end()}
}
async function paaFileDownload(path,name){
 try{await paaSaveResponse(paaExportURL(path),name)}
 catch(error){toast(error.message,'error')}
}
document.addEventListener('click',event=>{
 const link=event.target.closest('a[href]');
 if(!link)return;
 const url=new URL(link.href,location.origin);
 if(url.origin!==location.origin)return;
 const analysisExport=/^\/api\/analysis\/\d+\/(?:export\/|document-export\/)/.test(url.pathname);
 const documentDownload=/^\/api\/analysis\/\d+\/documentation\//.test(url.pathname)&&url.searchParams.get('download')==='1';
 if(!analysisExport&&!documentDownload)return;
 event.preventDefault();
 paaFileDownload(url,link.download||undefined);
},true);

const paaEndpointPattern=/^(?:(GET|POST|PUT|PATCH|DELETE|OPTIONS|HEAD|TRACE)\s+)?(\/[^\s<>]*)$/;
function paaSwaggerEndpointURL(value,targets){
 const match=paaEndpointPattern.exec(String(value||'').trim());
 if(!match||match[2].startsWith('//')||!targets)return '';
 const raw=targets.operations?.[match[1]+' '+match[2]]||targets.operations?.[match[2]]||targets.default;
 if(!raw)return '';
 try{
  const link=new URL(raw,location.origin);
  return ['http:','https:'].includes(link.protocol)&&!link.username&&!link.password?link.href:'';
 }catch{return ''}
}
function paaSwaggerLinkHTML(value,targets){
 const url=paaSwaggerEndpointURL(value,targets);
 return url?`<a class="paa-swagger-endpoint" href="${esc(url)}" dir="ltr" target="_blank" rel="noopener noreferrer" title="${paaT("باز کردن Swagger تیم")}">${esc(value)}</a>`:esc(value||'—');
}
function paaLinkVisibleEndpoints(root){
 if(root.nodeType!==1)return;
 const selector='code,bdi,.tech-inline,[data-swagger-endpoint]';
 const candidates=[...(root.matches(selector)?[root]:[]),...root.querySelectorAll(selector)];
 for(const node of candidates){
  if(node.childElementCount||node.closest('a,pre,button,select,.paa-sw-op-picker'))continue;
  const path=location.pathname;
  const targets=node.closest('.paa-sw-detail')?
   (typeof paaSwaggerCurrentEvent==='undefined'?null:paaSwaggerCurrentEvent?.swaggerTargets):
   /^\/analysis\/\d+$/.test(path)?window._run?.swaggerTargets:
   /^\/business\/\d+$/.test(path)?window._paaBusinessSwagger:
   null;
  const dest=paaSwaggerEndpointURL(node.textContent,targets);
  if(!dest)continue;
  const link=document.createElement('a');
  link.className='paa-swagger-endpoint';link.href=dest;link.textContent=node.textContent;
  link.title=paaT("باز کردن Swagger تیم");link.dir='ltr';link.target='_blank';link.rel='noopener noreferrer';
  node.replaceChildren(link);
 }
}
for(const id of ['app','overlay']){
 const surface=document.getElementById(id);
 if(surface)new MutationObserver(records=>{
  for(const record of records)for(const node of record.addedNodes)paaLinkVisibleEndpoints(node);
 }).observe(surface,{childList:true,subtree:true});
}
