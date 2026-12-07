const assert = require('node:assert/strict');
const fs = require('node:fs');
const test = require('node:test');
const vm = require('node:vm');

const source = fs.readFileSync('web/assistant.js', 'utf8');
const sendSource = source.slice(source.indexOf('function asHasDraft('),source.indexOf('function asUpdateSend(')) + source.slice(source.indexOf('async function asSend()'), source.indexOf('async function asStop()'));

for (const draft of [
  { name: 'automatic resource with message', text: 'بررسی', resource: true },
  { name: 'file only', text: '', file: true },
  { name: 'combined', text: 'بررسی', resource: true, file: true },
  { name: 'failed request preserves draft', text: 'بررسی', resource: true, file: true, fails: true },
]) {
  test(draft.name, async () => {
    const input = { value: draft.text };
    const file = new Blob(['sample'], { type: 'text/plain' });
    const ref = { kind: 'analysis', id: '11' };
    const state = {
      context: 'personal', refs: draft.resource ? [ref] : [], files: draft.file ? [file] : [],
      convo: { messages: [] }, approvals: new Map(),
    };
    let sent;
    let error;
    const noop = () => {};
    const env = {
      FormData, paaAppearance: {english:true}, paaAssistant: state, document: { getElementById: (id) => id === 'as-model' ? null : input },
      crypto: { randomUUID: () => 'fixture' },
      asSelectedProvider: () => ({ id: 17, provider: 'OPENAI', model: 'fixture' }),
      asNew: async () => { state.chat = 'new-chat'; state.refs = []; state.files = []; },
      asUpdateSend: noop, asRenderFiles: noop, asRenderRefs: noop, asRenderConversation: noop, asPoll: noop,
      asActive: value => { state.active = value; },
      asError: value => { error = value; },
      asAPI: async (path, options) => {
        assert.equal(path, 'conversations/new-chat/send');
        sent = options.body;
        if (draft.fails) throw new Error('temporary');
      },
    };
    await vm.runInNewContext(sendSource + '\nasSend()', env);
    const payload = JSON.parse(draft.file ? sent.get('message') : sent);
    assert.equal(payload.text, draft.text);
    assert.equal(payload.connectionId, 17);
    assert.equal(payload.locale, 'en');
    assert.equal(payload.resources.length, draft.resource ? 1 : 0);
    if (draft.file) assert.equal(await sent.get('files').text(), 'sample');
    if (draft.fails) {
      assert.equal(error.message, 'temporary');
      assert.equal(state.files.length, 1);
      assert.equal(state.refs.length, 1);
      assert.equal(input.value, draft.text);
    } else {
      assert.equal(input.value, '');
      assert.equal(state.files.length, 0);
      assert.equal(state.convo.messages.length, 1);
    }
  });
}
test('provider picker and accessible animated frame', () => {
  assert.match(source, /as-provider/);
  assert.doesNotMatch(source, /asSandboxPanel|asConnect\(/);
  const css = fs.readFileSync('web/assistant.css', 'utf8');
  assert.match(css, /@property/);
  assert.match(css, /prefers-reduced-motion/);
});
test('all secondary surfaces exclusively replace the main screen and return', () => {
  const start=source.indexOf('function asShowScreen(');
  const end=source.indexOf('function asBackToChat(',start);
  const chat={hidden:false};
  const screen={hidden:true,children:[],replaceChildren(...nodes){this.children=nodes;}};
  const panel={querySelector:selector=>selector==='.as-chat-screen'?chat:screen};
  const env={document:{getElementById:()=>panel}};
  vm.createContext(env);
  vm.runInContext(source.slice(start,end),env);
  for(const name of ['archive','private','rename','trash']) {
    vm.runInContext('asShowScreen('+JSON.stringify(name)+')',env);
    assert.equal(chat.hidden,true);
    assert.equal(screen.hidden,false);
    assert.deepEqual(screen.children,[name]);
  }
  vm.runInContext('asClosePanel()',env);
  assert.equal(chat.hidden,false);
  assert.equal(screen.hidden,true);
  assert.deepEqual(screen.children,[]);
  const css=fs.readFileSync('web/assistant.css','utf8');
  assert.match(css,/\.paa-assistant \.as-sheet\s*\{\s*position:\s*static/);
  assert.match(css,/\.as-composer-row\s*\{\s*align-items:\s*center/);
});
test('send is disabled without text or files even with automatic resources',()=>{
  const start=source.indexOf('function asHasDraft(');
  const end=source.indexOf('function asRenderFiles(',start);
  const button={},input={value:' '},state={files:[],refs:[{id:'automatic'}]};
  const context=vm.createContext({paaAssistant:state,asSelectedProvider:()=>({id:5}),document:{querySelector:()=>button,getElementById:()=>input}});
  vm.runInContext(source.slice(start,end),context);
  const check=disabled=>{vm.runInContext('asUpdateSend()',context);assert.equal(button.disabled,disabled);};
  check(true);input.value='hi';check(false);input.value='';state.files=['image'];check(false);state.active=true;check(true);
});
test('composer opts out of browser writing overlays and tools have captions', () => {
  assert.match(source, /spellcheck="false".*data-gramm="false"/);
  assert.match(source, /tool\('settings','تنظیمات هوش مصنوعی'/);
  assert.match(source, /tool\('trash','حذف گفتگو'/);
  assert.doesNotMatch(source, /id="as-context"/);
});
test('conversations expose only personal space and directly openable titles',async()=>{
  const start=source.indexOf('async function asHistory()');
  const end=source.indexOf('function asRename(',start);
  const node=(tag,label='')=>({tag,label,children:[],attributes:{},dataset:{},
    classList:{add(){}},append(...child){this.children.push(...child);},
    setAttribute(name,value){this.attributes[name]=value;},focus(){}});
  const sheet={header:node('header'),body:node('main')};
  sheet.header.after=(...items)=>{sheet.header.adjacent=items;};
  const calls=[];
  const env=vm.createContext({
    paaAssistant:{chat:'current'},
    asSheet:(name,close,showTitle)=>{assert.equal(showTitle,false);return sheet;},
    asLabeledIcon:(label,icon,action)=>Object.assign(node('button',label),{action}),
    asNode:(tag,cls,label)=>node(tag,label),
    asButton:(label,action)=>Object.assign(node('button',label),{action}),
    asAPI:async path=>{assert.equal(path,'conversations');return [{id:'past',title:'قبل'},{id:'current',title:'جاری'}];},
    asPrivate(){},asBackToChat(){},asSheetVisible:()=>true,asClosePanel(){calls.push('closed');},
    asRenderFiles(){},asLoad:async()=>calls.push('loaded'),asPoll(){},
    asUpdateChat:(chat,patch)=>calls.push([chat.id,patch.archived]),
    document:{querySelector:()=>null},
  });
  vm.runInContext(source.slice(start,end),env);
  await vm.runInContext('asHistory()',env);
  assert.equal(sheet.header.adjacent.length,1);
  assert.equal(sheet.header.adjacent[0].label,'فضای شخصی');
  const cards=sheet.body.children;
  assert.deepEqual(cards.map(card=>card.children.map(child=>child.label)),[['جاری'],['قبل']]);
  assert.equal(cards[0].children[0].attributes['aria-current'],'true');
  const previous=cards[1].children[0];
  previous.oncontextmenu({preventDefault(){}});
  const menu=cards[1].children[1];
  assert.deepEqual(menu.children.map(child=>child.label),['تغییر نام','آرشیو']);
  menu.children[1].action();
  await previous.action();
  assert.deepEqual(calls,[['past',true],'closed','loaded']);
});
test('chat icon placement and accessible captions',()=>{
  const toolbar=source.match(/<div class="as-toolbar">([^\n]+)/)[1];
  assert.match(toolbar,/^\$\{tool\('tour','راهنما','\?'\)/);
  assert.doesNotMatch(toolbar,/tool\('back'/);
  assert.match(source,/asButton\('×',onClose/);
  assert.match(source,/replaceChildren\(icon\);/);
  assert.ok(source.indexOf("asLabeledIcon('رونوشت','copy'")<source.indexOf("asLabeledIcon('انتقال به فضای شخصی','save'"));
  const css=fs.readFileSync('web/assistant.css','utf8');
  assert.match(css,/\.as-message-tools \{[^}]*direction: ltr;[^}]*justify-content: flex-start/);
});
test('tour demonstrates delete, resize and close even when delete is disabled',()=>{
  const start=source.indexOf('function asTour(');
  const end=source.indexOf('function asActive(',start);
  const timers=[];
  const steps=[];
  const box={left:0,top:0,width:500,height:600};
  const panel={
    querySelector(selector){
      if(selector==='.as-tour') return null;
      return {title:selector,disabled:selector==='[data-action=trash]',classList:{add(){},remove(){}},getClientRects:()=>[box],getBoundingClientRect:()=>box};
    },
    clientLeft:0,clientTop:0,clientWidth:500,getBoundingClientRect:()=>box,append(){},
  };
  const context=vm.createContext({
    paaAssistant:{open:true},user:()=>({id:1}),localStorage:{setItem(){}},
    document:{getElementById:()=>panel,addEventListener(){}},
    window:{addEventListener(){}},
    asNode:()=>({setAttribute(){},append(){},remove(){},style:{},dataset:{},offsetWidth:60,offsetHeight:18,set textContent(value){steps.push(value);}}),
    setTimeout:fn=>timers.push(fn),clearTimeout(){},AbortController,
  });
  vm.runInContext(source.slice(start,end)+'\nasTour(true)',context);
  while(timers.length)timers.shift()();
  assert.deepEqual(steps.slice(3,6),['[data-action=trash]','[data-action=full]','[data-action=close]']);
  assert.equal(steps.length,10);
});
test('personal items expose accessible icon actions',()=>{
  const body=source.slice(source.indexOf('async function asPrivate()'),source.indexOf('function asTour('));
  assert.match(body,/asLabeledIcon\('رونوشت','copy'/);
  assert.match(body,/asLabeledIcon\('حذف','trash'/);
  assert.match(source,/asAPI\('private\/'\+encodeURIComponent\(item.id\),\{method:'DELETE'\}\)/);
});
test('the assistant client accepts a deleted item without a JSON response',async()=>{
  const start=source.indexOf('async function asAPI(');
  const end=source.indexOf('function asWorkspaceKey(',start);
  const env=vm.createContext({FormData,token:()=>'',fetch:async()=>({
    status:204,ok:true,json(){throw Error('204 must never be decoded');},
  })});
  assert.equal(await vm.runInContext(source.slice(start,end)+"\nasAPI('private/item',{method:'DELETE'})",env),undefined);
});
