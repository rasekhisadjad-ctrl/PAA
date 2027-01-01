/* Account and workspace scoped assistant. No runtime or polling until opened. */
const paaAssistant = {
  chat: null,
  convo: null,
  refs: [],
  files: [],
  providers: [],
  modelRequest: 0,
  submitting: false,
  events: 0,
  active: false,
  open: false,
  context: '',
  request: 0,
  timer: null,
};
async function asAPI(path, options = {}) {
  const r = await (options.body instanceof FormData&&typeof paaTransfers!=='undefined'?paaTransfers.transfer:fetch)('/api/assistant/' + path, {
    ...options,
    headers: {
      Authorization: 'Bearer ' + token(),
      ...(options.body instanceof FormData ? {} : {'Content-Type': 'application/json'}),
      ...options.headers,
    },
    cache: 'no-store',
  });
  if (r.status === 204) return;
  const out = await r.json().catch(error=>{if(r.ok)throw error;return {}});
  if (!r.ok) {
    const error = new Error(paaResponseMessage(out,'خطا در پردازش درخواست. دوباره تلاش کنید.',r.status));
    error.code = out?.code;
    error.details = out;
    throw error;
  }
  return out;
}
function asWorkspaceKey() {
  const w = typeof paaWorkspace === 'function' ? paaWorkspace() : null;
  return [user()?.id, w?.mode, w?.teamId].join(':');
}
function asButton(label, action, cls = 'as-icon') {
  const b = document.createElement('button');
  b.type = 'button';
  b.className = cls;
  b.textContent = paaT(label);
  b.title = paaT(label);
  b.onclick = action;
  return b;
}
function asNode(tag, cls, text) {
  const n = document.createElement(tag);
  if (cls) n.className = cls;
  if (text != null) n.textContent = text;
  return n;
}
const asIconPaths = {
  copy: '<rect x="8" y="8" width="12" height="12" rx="2"/><path d="M16 8V6a2 2 0 0 0-2-2H6a2 2 0 0 0-2 2v8a2 2 0 0 0 2 2h2"/>',
  save: '<path d="M4 5h16v14H4zM4 14h5l2 2h2l2-2h5M12 7v5m-2-2 2 2 2-2"/>',
  attach: '<path d="M12 5v14M5 12h14"/>',
  send: '<path d="M12 19V5m-6 6 6-6 6 6"/>',
  trash: '<path d="M4 7h16m-13 0 1 13h8l1-13M9 7V4h6v3m-5 4v5m4-5v5"/>',
  stop: '<rect x="7" y="7" width="10" height="10" rx="2"/>',
  new: '<path d="M12 5H6a2 2 0 0 0-2 2v11a2 2 0 0 0 2 2h11a2 2 0 0 0 2-2v-6M14 10l5-5m-5 5v-5m0 5h5"/>',
};
function asIcon(name) {
  return '<svg aria-hidden="true" width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">' + asIconPaths[name] + '</svg>';
}
function asInstall() {
  if (document.getElementById('paa-assistant-launch')) return;
  const launcher = asButton('✦', () => asToggle(), 'paa-assistant-launch');
  launcher.id = 'paa-assistant-launch';
  launcher.title = paaT("دستیار کاری");
  launcher.setAttribute('aria-label', paaT('باز کردن دستیار کاری'));
  document.body.append(launcher);
  const panel = asNode('section', 'paa-assistant');
  panel.id = 'paa-assistant';
  panel.hidden = true;
  panel.setAttribute('aria-label', paaT('دستیار کاری'));
  const tool = (action, caption, glyph) => `<button type="button" class="as-icon" data-action="${action}" aria-label="${paaT(caption)}" title="${paaT(caption)}">${glyph}</button>`;
  panel.innerHTML = `<div class="as-notice" role="status" hidden></div><section class="as-chat-screen"><header><h2><span class="as-ai-mark" aria-hidden="true">✦</span> ${paaT("دستیار کاری")}</h2>
 <div class="as-toolbar">${tool('tour','راهنما','?')}${tool('new','گفتگوی جدید',asIcon('new'))}${tool('history','گفتگوها','☷')}${tool('settings','تنظیمات هوش مصنوعی','⚙')}${tool('trash','حذف گفتگو',asIcon('trash'))}${tool('full','تغییر اندازه','⛶')}${tool('close','بستن','×')}</div></header>
 <div class="as-info"><label class="as-provider-label">${paaT("انتخاب هوش مصنوعی")} <select id="as-provider" aria-label="${paaT("انتخاب هوش مصنوعی")}" title="${paaT("انتخاب هوش مصنوعی")}"></select></label>
 <label id="as-model-label" class="as-provider-label" hidden>${paaT("مدل")} <select id="as-model" aria-label="${paaT("انتخاب مدل")}" title="${paaT("انتخاب مدل")}"></select></label></div>
 <div class="as-content"><div class="as-work"><div class="as-messages" role="log" aria-label="${paaT("پیام‌های گفتگو")}"></div><div class="as-live" role="status" hidden><i aria-hidden="true"></i><span>${paaT("در حال بررسی درخواست")}</span></div>
 <form class="as-composer"><div class="as-files" aria-live="polite"></div><input hidden id="as-file-input" type="file" multiple accept="image/*,.pdf,.docx,.xlsx,.pptx,.txt,.md,.csv,.tsv,.json,.yaml,.yml,.xml,.log,.go,.py,.js,.ts,.tsx,.html,.css"><div class="as-composer-row">
 <button type="button" class="as-icon as-attach" data-action="attach" aria-label="${paaT("افزودن پیوست")}" title="${paaT("افزودن پیوست")}">${asIcon('attach')}</button>
 <textarea id="as-input" dir="auto" autocomplete="off" autocorrect="off" autocapitalize="off" spellcheck="false" data-gramm="false" data-gramm_editor="false" data-enable-grammarly="false" data-lt-active="false" aria-label="${paaT("دستور شما")}" placeholder="${paaT("دستور خود را بنویسید…")}" maxlength="40000"></textarea>
 <button class="as-send" type="submit" disabled aria-label="${paaT("ارسال")}" title="${paaT("ارسال")}">${asIcon('send')}</button>
 <button class="as-icon as-stop" type="button" data-action="stop" aria-label="${paaT("توقف")}" title="${paaT("توقف")}" hidden>${asIcon('stop')}</button></div>
<p class="as-error" id="as-error" role="alert" hidden></p></form></div></div></section><section class="as-secondary" hidden></section>`;
  document.body.append(panel);
  panel.addEventListener('click', (e) => {
    const b = e.target.closest('[data-action]');
    if (!b) return;
    const actions = {
      close: () => asToggle(false),
      full: asFull,
      history: () => asHistory(),
      trash: asTrash,
      settings: () => { paaAssistant.settingsReturn = location.pathname+location.search; asToggle(false); go('/settings'); },
      tour: () => asTour(true),
      attach: () => panel.querySelector("#as-file-input").click(),
      new: asNew,
      stop: asStop,
    };
    actions[b.dataset.action]?.();
  });
  const picker = panel.querySelector('#as-file-input');
  picker.onchange = () => { asAddFiles(picker.files); picker.value = ''; };
  const composer = panel.querySelector('.as-composer');
  composer.addEventListener('dragover', event => {
    if (event.dataTransfer.types.includes('Files')) event.preventDefault();
  });
  composer.addEventListener('drop', event => {
    if (event.dataTransfer.files.length) {
      event.preventDefault();
      asAddFiles(event.dataTransfer.files);
    }
  });
  composer.addEventListener('paste', event => {
    if (event.clipboardData.files.length) {
      event.preventDefault();
      asAddFiles(event.clipboardData.files);
    }
  });
  panel.querySelector('form.as-composer').onsubmit = (e) => {
    e.preventDefault();
    asClosePanel();
    asSend();
  };
  const input = panel.querySelector('#as-input');
  input.addEventListener('keydown', asInputKey);
  input.addEventListener('input', asUpdateSend);

  for (const select of panel.querySelectorAll('#as-provider,#as-model')) {
    select.addEventListener('change', asUpdateSend);
  }
  panel.querySelector('#as-provider').onchange = () => {
    asLoadModels();
    asUpdateSend();
    const key = asProviderPreferenceKey();
    if (key) localStorage.setItem(key, document.getElementById('as-provider').value);
  };
  panel.addEventListener('keydown', (e) => {
    if (e.key === 'Escape') {
      const back = panel.querySelector('.as-secondary .as-back');
      if (back) {
        const menu=panel.querySelector('.as-chat-menu');
        if (menu) {const trigger=menu.parentElement.querySelector('[aria-haspopup]');menu.remove();trigger.focus();}
        else back.click();
      }
      else asToggle(false);
    }
  });
  asSyncVisibility();
}
function asRefreshLocale() {
  document.getElementById('paa-assistant-launch')?.remove();
  document.getElementById('paa-assistant')?.remove();
  asInstall();
}
function asSyncVisibility() {
  const logged = !!token() && !!document.querySelector('.sidebar');
  document.getElementById('paa-assistant-launch').hidden = !logged;
  if (!logged && paaAssistant.open) asToggle(false);
}
function asError(e) {
  const n = document.getElementById('as-error');
  n.textContent = e instanceof TypeError?paaReadableError(e.message):e?.message || String(e || '');
  n.hidden = !e;
}
async function asToggle(force) {
  const s = paaAssistant;
  s.open = force ?? !s.open;
  document.getElementById('paa-assistant').hidden = !s.open;
  document.body.classList.toggle('as-open', s.open);
  document.body.classList.toggle(
    'as-full',
    s.open && document.getElementById('paa-assistant').classList.contains('full'),
  );
  clearTimeout(s.timer);
  if (!s.open) {
    asClosePanel();
    document.getElementById('paa-assistant-launch').focus();
    return;
  }
  const scope = asWorkspaceKey();
  if (s.context !== scope) {
    s.context = scope;
    s.chat = null;
    s.convo = null;
    s.refs = [];
    s.files = [];
    asRenderFiles();
    s.events = 0;
    s.active = false;
  }
  document.getElementById('as-input').focus();
  asTour(false);
  s.refs=[];
  try {
    await Promise.all([asLoad(), asLoadProviders(scope)]);
    if (s.open && s.context===scope) {
      const match = /^\/analysis\/(\d+)$/.exec(location.pathname);
      if (match) {
        const rows = await asAPI('resources?kind=analysis&q=' + match[1]);
        const ref = rows.find((r) => r.id === match[1]);
        if (ref && s.open && s.context===scope && location.pathname==='/analysis/'+match[1]) s.refs=[ref];
      }
    }
  } catch (e) {
    asError(e);
  }
  if (!s.open || s.context !== scope) return;
  asPoll();

}
function asFull() {
  const panel = document.getElementById('paa-assistant');
  panel.classList.toggle('full');
  document.body.classList.toggle('as-full', panel.classList.contains('full'));
}
function asMessage(role, text, settings) {
  const n = asNode('article', 'as-message ' + role);
  if (settings) {
    const meta = [settings.provider, settings.model, settings.effort, settings.tier].filter(Boolean).join(' · ');
    if (meta) n.append(asNode('small', '', meta));
  }
  const body = asNode('div', 'as-message-body');
  body.dir = 'auto';
  if (role === 'assistant') asRichText(body, text);
  else body.textContent = text;
  n.append(body);
  return n;
}
function asRenderConversation() {
  const s = paaAssistant,
    area = document.querySelector('.as-messages');
  area.replaceChildren();
  if (!s.convo?.messages?.length) {
    const welcome = asNode('div', 'as-welcome');
    welcome.append(asNode('h3', '', paaT('روی چه کاری شروع کنیم؟')));
    for (const text of [
      'تحلیل‌های در دسترس را نشان بده',
      'تغییرات Swagger را بررسی کن',
      'تحلیل‌های ناموفق را بررسی کن',
    ])
      welcome.append(
        asButton(
          text,
          () => {
            document.getElementById('as-input').value = paaT(text);
            document.getElementById('as-input').focus();
            asUpdateSend();
          },
          '',
        ),
      );
    area.append(welcome);
  }
  const messages = s.convo?.messages || [];
  const byMessage = new Map(messages.map(message => [message.id, []]));
  const older = [];
  for (const proposal of s.convo?.proposals || []) {
    if (!proposal.runId && !proposal.path) continue;
    const group = proposal.messageId && byMessage.get(proposal.messageId);
    if (group) group.push(proposal);
    else if (!proposal.applied && proposal.outcome !== 'cancelled') older.push(proposal);
  }
  if (older.length) {
    const archive = asNode('details', 'as-message assistant as-proposal-archive');
    archive.append(asNode('summary', '', paaT('پیشنهادهای اصلاح قبلی')));
    for (const proposal of older) archive.append(asProposalCard(proposal));
    area.append(archive);
  }
  for (const msg of messages) {
    const legacyError = msg.role === 'error' && !msg.settings?.connectionId;
    const message = asMessage(msg.role, legacyError ? paaT('این پیام در نسخهٔ قبلی با خطا مواجه شد.') : msg.text, msg.settings);
    for (const name of msg.attachments || []) message.append(asNode('div', 'as-file-label', name));
    if ((msg.role==='assistant' || msg.role==='user') && msg.id) {
      const chat=s.chat;
      const actions=asNode('div','as-message-tools');
      if (msg.text) actions.append(asLabeledIcon('رونوشت','copy',()=>asCopyText(msg.text)));
      actions.append(asLabeledIcon('انتقال به فضای شخصی','save',async event=>{
        const button=event.currentTarget;
        button.disabled=true;
        try { await asSaveItem({chat,message:msg.id}); }
        finally {button.disabled=false;}
      }));
      message.append(actions);
    }
    area.append(message);
    for (const proposal of byMessage.get(msg.id) || []) area.append(asProposalCard(proposal));
  }
  area.scrollTop = area.scrollHeight;
}

function asProposalCard(proposal) {
  const s = paaAssistant;
  const row = asNode('div', 'as-message assistant as-proposal');
  const summary=asNode('p','',paaProposalSummary(proposal.summary));
  summary.dir='auto';
  row.append(summary);
  if (proposal.preview && proposal.preview !== '{}') {
    const details = asNode('details', 'as-proposal-preview');
    details.append(asNode('summary','',paaT('جزئیات پیشنهاد')));
    const data = asNode('pre','',proposal.preview);
    data.dir = 'ltr';
    details.append(data);
    row.append(details);
  }
  if (proposal.applied || proposal.outcome === 'cancelled') {
    row.append(asNode('p', 'as-proposal-status', paaT(proposal.applied ? (proposal.runId?'اصلاح اعمال شد.':'عملیات انجام شد.') : 'از این پیشنهاد انصراف داده شد.')));
    const path = proposal.resultPath || (proposal.runId ? '/analysis/' + proposal.runId : '');
    if (proposal.applied && /^\/(?:analysis|business|teams)\/[1-9][0-9]*$/.test(path)) {
      const link = asNode('a','btn small ghost',paaT('مشاهده نتیجه'));
      link.href = path;
      link.dataset.nav = '';
      row.append(link);
    }
    return row;
  }
  const issue = asNode('p', 'as-proposal-status');
  issue.setAttribute('role', 'status');
  issue.hidden = !proposal.issue;
  if (proposal.issue) issue.textContent = asProposalIssueText(proposal.issue);
  row.append(issue);
  const actions = asNode('div', 'as-proposal-actions');
  const decide = async action => {
    const {chat, context} = s;
    apply.disabled = cancel.disabled = true;
    try {
      const result = await asAPI('conversations/' + chat + '/apply', {
        method:'POST', body:JSON.stringify({id:proposal.id, action}),
      });
      if (context !== s.context || chat !== s.chat) return;
      proposal.applied = result.outcome === 'applied' || result.updated === true;
      proposal.outcome = proposal.applied ? 'applied' : result.outcome;
      proposal.resultPath = result.resultPath;
      row.replaceWith(asProposalCard(proposal));
      asNotify(result.warning || (proposal.applied ? (proposal.runId?paaT('اصلاح اعمال و خروجی‌ها بازسازی شدند'):'عملیات انجام شد.') : paaT('انصراف ثبت شد')));
      if (proposal.applied && (!proposal.runId || location.pathname === '/analysis/' + proposal.runId) && typeof render === 'function') {
        try { await render(); } catch (_) { /* Saved result can be reopened. */ }
      }
    } catch (error) {
      if (context !== s.context || chat !== s.chat) return;
      if (error.code === 'PROPOSAL_STALE' || error.code === 'PROPOSAL_CANCELLED') {
        proposal.outcome = error.code === 'PROPOSAL_STALE' ? 'stale' : 'cancelled';
        proposal.issue = error.details;
        row.replaceWith(asProposalCard(proposal));
        return;
      }
      issue.textContent = error.message;
      issue.hidden = false;
      apply.disabled = cancel.disabled = false;
    }
  };
  const apply = asButton(proposal.runId?'تأیید و اعمال اصلاح':'تأیید و اجرا', () => decide('apply'), 'btn small primary');
  const cancel = asButton('انصراف', () => decide('cancel'), 'btn small ghost');
  if (!['stale','executing'].includes(proposal.outcome)) actions.append(apply);
  actions.append(cancel);
  row.append(actions);
  return row;
}

function asProposalIssueText(issue) {
  if (issue.code !== 'PROPOSAL_STALE') return issue.detail;
  const revised = Date.parse(issue.revisionAt);
  const submitted = Date.parse(issue.createdAt);
  if (!Number.isFinite(revised)) return paaT(issue.detail) + ' ' + paaT('زمان دقیق تغییر برای این نسخه ثبت نشده است.');
  const when = new Intl.DateTimeFormat(paaAppearance.english?'en-GB':'fa-IR', {dateStyle:'medium', timeStyle:'medium'}).format(revised);
  const label = Number.isFinite(submitted) && revised > submitted
    ? 'تحلیل پس از ثبت این پیشنهاد به‌روزرسانی شد'
    : 'زمان ثبت نسخهٔ فعلی تحلیل';
  return paaT(label) + (paaAppearance.english?', ':'، ') + when + (issue.cause ? ' (' + paaT(issue.cause) + ')' : '') + '. ' + paaT(issue.detail);
}

async function asLoad() {
  const s = paaAssistant,
    scope = s.context;
  if (!s.chat) {
    const chats = await asAPI('conversations');
    if (scope !== s.context) return;
    s.chat = chats[0]?.id || null;
  }
  if (s.chat) {
    const out = await asAPI('conversations/' + s.chat);
    if (scope !== s.context) return;
    s.convo = out.conversation;
    s.active = out.active;
    if (!out.active && s.convo.status === 'running')
      asError(
        new Error(paaT('اجرای قبلی قطع شده است. تاریخچه محفوظ است و می‌توانید دستور را ادامه دهید.')),
      );
  } else {
    s.convo = null;
    s.active = false;
  }
  asRenderConversation();
  asActive(s.active);
  const archived = !!(s.convo?.archived || s.convo?.trashed);
  document.querySelector('.as-composer').hidden = archived;
  document.querySelector('[data-action=trash]').disabled = !s.chat || s.active || archived;
}
async function asNew() {
  if (paaAssistant.active) {
    asError(new Error(paaT('ابتدا اجرای فعال را متوقف کنید')));
    return;
  }
  try {
    const c = await asAPI('conversations', { method: 'POST', body: '{}' });
    paaAssistant.chat = c.id;
    paaAssistant.convo = c;
    paaAssistant.refs = [];
    paaAssistant.files = [];
    asRenderFiles();
    paaAssistant.events = 0;
    asRenderConversation();
    document.querySelector('.as-composer').hidden = false;
    document.querySelector('[data-action=trash]').disabled = false;
    asClosePanel();
    asUpdateSend();
    asError(null);
  } catch (e) {
    asError(e);
  }
}
function asLabeledIcon(label, iconName, action) {
  const button=asButton(label,action,'as-icon as-message-tool');
  const icon=asNode('span');icon.innerHTML=asIcon(iconName);
  button.setAttribute('aria-label',paaT(label));
  button.replaceChildren(icon);
  return button;
}
function asNotify(text, isError=false) {
  const notice=document.querySelector('.as-notice');
  clearTimeout(paaAssistant.noticeTimer);
  notice.textContent=paaT(text);
  notice.classList.toggle('error',isError);
  notice.hidden=false;
  paaAssistant.noticeTimer=setTimeout(()=>{notice.hidden=true;},2700);
}
function asShowScreen(secondary) {
  const panel=document.getElementById('paa-assistant');
  const screen=panel.querySelector('.as-secondary');
  panel.querySelector('.as-chat-screen').hidden=!!secondary;
  screen.hidden=!secondary;
  screen.replaceChildren(...(secondary?[secondary]:[]));
}
function asClosePanel() {
  asShowScreen(null);
}
function asBackToChat() {
  asClosePanel();
  document.querySelector('[data-action=history]').focus();
}
async function asHistory() {
  const sheet = asSheet('گفتگوها', asBackToChat, false);
  const personal=asLabeledIcon('فضای شخصی','save',asPrivate);
  personal.append(asNode('span','','فضای شخصی'));
  personal.classList.add('as-personal-shortcut');
  sheet.header.after(personal);
  const list=sheet.body;
  list.classList.add('as-history-list');
  list.dataset.paaPaginate='.as-history-card';
  list.setAttribute('data-paa-page-always','');
  try {
    const chats=await asAPI('conversations');
    if (!asSheetVisible(sheet)) return;
    const current=paaAssistant.chat;
    chats.sort((left,right)=>Number(right.id===current)-Number(left.id===current));
    for (const chat of chats) {
      const card=asNode('div','as-history-card');
      const open=asButton(chat.title,async()=>{
        asClosePanel();
        if (chat.id===paaAssistant.chat) return;
        paaAssistant.files=[];
        asRenderFiles();
        paaAssistant.chat=chat.id;
        paaAssistant.events=0;
        try {await asLoad();asPoll();}catch(error){asError(error);}
      });
      open.setAttribute('aria-haspopup','menu');
      if (chat.id===current) open.setAttribute('aria-current','true');
      open.oncontextmenu=event=>{
        event.preventDefault();
        asChatMenu(card,chat);
      };
      open.onkeydown=event=>{
        if (event.key==='ContextMenu' || (event.shiftKey && event.key==='F10')) {
          event.preventDefault();
          asChatMenu(card,chat);
        }
      };
      card.append(open);
      list.append(card);
    }
  }catch(error){if (asSheetVisible(sheet)) asNotify(error.message,true);}
}
function asChatMenu(card,chat) {
  document.querySelector('.as-chat-menu')?.remove();
  const menu=asNode('div','as-chat-menu');
  menu.setAttribute('role','menu');
  const rename=asButton('تغییر نام',()=>asRename(chat));
  const archive=asButton('آرشیو',()=>asUpdateChat(chat,{archived:true}));
  for (const action of [rename,archive]) action.setAttribute('role','menuitem');
  menu.append(rename,archive);
  card.append(menu);
  rename.focus();
}
function asRename(chat) {
  const sheet=asSheet(paaT('نام گفتگو'),asHistory);
  const input=asNode('input');
  input.value=chat.title;
  input.setAttribute('aria-label',paaT('نام گفتگو'));
  sheet.body.append(input,asButton('ذخیره',()=>asUpdateChat(chat,{title:input.value}),'as-primary'));
  input.focus();
}
async function asUpdateChat(chat,patch) {
  try {
    const ownerScreen=document.querySelector('.as-secondary .as-sheet');
    await asAPI('conversations/'+chat.id,{method:'PATCH',body:JSON.stringify(patch)});
    if (paaAssistant.chat===chat.id) {
      if (patch.archived || patch.trashed) paaAssistant.chat=null;
      await asLoad();
    }
    if (ownerScreen?.isConnected && paaAssistant.open) asHistory();
  }catch(error){asNotify(error.message,true);}
}
function asTrash() {
  if (!paaAssistant.convo || paaAssistant.active) return;
  const chat=paaAssistant.convo;
  const sheet=asSheet('حذف گفتگو',asBackToChat);
  sheet.body.append(asNode('p','','این گفتگو به سطل زباله منتقل می‌شود و قابل بازگرداندن است.'),
    asButton('انتقال به سطل زباله',()=>asUpdateChat(chat,{trashed:true}),'as-primary'));
}
async function asSaveItem(message) {
  try {
    await asAPI('private',{method:'POST',body:JSON.stringify(message)});
    asNotify(paaT("در فضای شخصی ذخیره شد"));
  }catch(e){asNotify(e.message,true);}
}
async function asCopyText(text) {
  try {
    await navigator.clipboard.writeText(text);
    asNotify(paaT("رونوشت آماده است"));
  } catch (_) {
    asNotify(paaT("تهیهٔ رونوشت ممکن نشد"),true);
  }
}
function asDeleteSaved(item) {
  const sheet=asSheet(paaT('حذف از فضای شخصی'),asPrivate);
  const confirm=asButton('حذف',async()=>{
    confirm.disabled=true;
    try {
      await asAPI('private/'+encodeURIComponent(item.id),{method:'DELETE'});
      if (asSheetVisible(sheet)) asPrivate();
      asNotify(paaT("از فضای شخصی حذف شد"));
    }catch(error){
      confirm.disabled=false;
      asNotify(error.message,true);
    }
  },'as-primary');
  sheet.body.append(asNode('p','','این مورد از فضای شخصی حذف شود؟'),confirm);
}
async function asDownloadSaved(item,index) {
  try {
    const response=await (typeof paaTransfers==='undefined'?fetch:paaTransfers.transfer)(paaExportURL('/api/assistant/private/'+item.id+'/files/'+index),{headers:{Authorization:'Bearer '+token()}});
    if (!response.ok) throw new Error(paaResponseMessage(await response.json().catch(()=>null),'دریافت فایل انجام نشد',response.status));
    const url=URL.createObjectURL(await response.blob());
    const link=asNode('a');link.href=url;link.download=item.files[index];link.click();
    setTimeout(()=>URL.revokeObjectURL(url),1000);
  }catch(e){asError(e);}
}
async function asPrivate() {
  const sheet=asSheet('فضای شخصی',asHistory);
  const contents=sheet.body;
  contents.dataset.paaPaginate='.as-saved-item';
  contents.setAttribute('data-paa-page-always','');
  contents.append(asNode('p','as-loading','در حال دریافت موارد ذخیره‌شده'));
  try {
    const items=await asAPI('private');
    if (!asSheetVisible(sheet)) return;
    contents.replaceChildren();
    if (!items.length) contents.append(asNode('p','as-empty','برای افزودن یک مورد، روی آیکون انتقال کنار پیام گفتگو بزنید.'));
    for (const item of items) {
      const row=asNode('article','as-saved-item');
      if (item.text) {const text=asNode('div');asRichText(text,item.text);row.append(text);}
      for (const [index,name] of (item.files||[]).entries()) row.append(asButton('↓ '+name,()=>asDownloadSaved(item,index)));
      const actions=asNode('div','as-message-tools');
      const copyText=item.text || (item.files||[]).join('\n');
      actions.append(
        asLabeledIcon('رونوشت','copy',()=>asCopyText(copyText)),
        asLabeledIcon('حذف','trash',()=>asDeleteSaved(item)),
      );
      row.append(actions);
      contents.append(row);
    }
  }catch(e){if (asSheetVisible(sheet)) contents.replaceChildren(asNode('p','as-error',e.message));}
}
function asTour(force) {
  const key='paa.assistant.tour:'+user()?.id;
  if (!paaAssistant.open || (!force && localStorage.getItem(key))) return;
  localStorage.setItem(key,'1');
  const panel=document.getElementById('paa-assistant');
  if (panel.querySelector('.as-tour')) return;
  const guide=asNode('aside','as-tour');
  const pointer=asNode('span','as-tour-pointer','➤');
  const label=asNode('span','as-tour-label');
  guide.setAttribute('aria-hidden','true');
  guide.append(pointer,label);panel.append(guide);
  const targets=['[data-action=new]','[data-action=history]','[data-action=settings]','[data-action=trash]','[data-action=full]','[data-action=close]','#as-provider','#as-model','[data-action=attach]','.as-send'];
  let index=0,timer,target;
  const stopper=new AbortController();
  function stop() {
    clearTimeout(timer);
    target?.classList.remove('as-tour-target');
    guide.remove();
    stopper.abort();
  }
  for (const name of ['pointerdown','keydown','wheel']) document.addEventListener(name,stop,{capture:true,signal:stopper.signal});
  function place() {
    const r=target.getBoundingClientRect();
    const p=panel.getBoundingClientRect();
    const left=r.left-p.left-panel.clientLeft;
    const top=r.top-p.top-panel.clientTop;
    const x=left+r.width/2;
    const y=top+r.height/2;
    pointer.style.left=x+'px';
    pointer.style.top=y+'px';
    label.style.left=Math.max(6,Math.min(panel.clientWidth-label.offsetWidth-6,x-label.offsetWidth/2))+'px';
    label.style.top=(top>label.offsetHeight+9?top-label.offsetHeight-6:top+r.height+6)+'px';
  }
  function next() {
    target?.classList.remove('as-tour-target');
    if (!paaAssistant.open || index>=targets.length) {stop();return;}
    const selector=targets[index++];
    target=panel.querySelector(selector);
    if (!target || !target.getClientRects().length) {next();return;}
    target.classList.add('as-tour-target');
    guide.dataset.step=selector;
    label.textContent=target.title||target.getAttribute('aria-label');
    place();
    timer=setTimeout(next,950);
  }
  window.addEventListener('resize',()=>{if(target?.isConnected)place();},{signal:stopper.signal});
  next();
}
function asActive(active) {
  paaAssistant.active = active;
  document.getElementById('as-model').disabled = active || document.getElementById('as-model').options.length<2;
  document.querySelector('[data-action=trash]').disabled = active || !paaAssistant.chat || !!(paaAssistant.convo?.archived || paaAssistant.convo?.trashed);
  document.getElementById('as-provider').disabled = active || !paaAssistant.providers.length;
  document.querySelector('.as-live').hidden = !active;
  asUpdateSend();
  document.querySelector('.as-send').hidden = active;
  document.querySelector('.as-attach').disabled = active || !!paaAssistant.preparingFiles;
  document.querySelector('[data-action=stop]').hidden = !active;
  document.querySelector('[data-action=new]').disabled = active;
}
function asHasDraft(text, files) { return !!(text.trim() || files.length); }
function asUpdateSend() {
  const s=paaAssistant;
  const input=document.getElementById('as-input');
  document.querySelector('.as-send').disabled=s.active || s.submitting || s.preparingFiles || !asSelectedProvider() || !asHasDraft(input.value,s.files);
}
function asRenderFiles() {
  asUpdateSend();
  const row = document.querySelector('.as-files');
  row.replaceChildren();
  paaAssistant.files.forEach((file, index) => {
    const chip = asNode('span', 'as-ref');
    const label = asNode('span', 'as-file-label', file.name);
    label.title = file.name;
    const remove = asButton('×', () => {
      if (paaAssistant.submitting) return;
      paaAssistant.files.splice(index, 1);
      asRenderFiles();
    }, '');
    remove.setAttribute('aria-label', paaFormat('حذف پیوست {name}',{name:file.name}));
    chip.append(label, remove);
    row.append(chip);
  });
}
async function asPrepareFile(file) {
  const limit = 10 * 1024 * 1024;
  if (!file.size || file.size > limit) throw new Error(paaT('حجم هر فایل باید بین ۱ بایت و ۱۰ مگابایت باشد.'));
  const name = file.name.toLowerCase();
  if (/\.(png|jpe?g)$/.test(name)) return file;
  const isImage = file.type.startsWith('image/') || /\.(gif|webp|avif|bmp|tiff?|heic|heif|ico|svg)$/.test(name);
  if (isImage) {
    if (file.type === 'image/svg+xml' || name.endsWith('.svg')) throw new Error(paaT('برای پیوست SVG، آن را به PNG تبدیل کنید.'));
    let bitmap;
    try {
      bitmap = await createImageBitmap(file);
      const ratio = Math.min(1, 3072 / Math.max(bitmap.width, bitmap.height));
      const canvas = document.createElement('canvas');
      canvas.width = Math.max(1, Math.round(bitmap.width * ratio));
      canvas.height = Math.max(1, Math.round(bitmap.height * ratio));
      canvas.getContext('2d').drawImage(bitmap, 0, 0, canvas.width, canvas.height);
      const blob = await new Promise(resolve => canvas.toBlob(resolve, 'image/png'));
      if (!blob || blob.size > limit) throw new Error('converted image exceeds limit');
      return new File([blob], file.name.replace(/\.[^.]+$/, '') + '.png', {type:'image/png'});
    } catch {
      throw new Error(paaT('مرورگر نتوانست تصویر «{name}» را تبدیل کند. از PNG یا JPEG استفاده کنید.').replace('{name}',()=>file.name));
    } finally {
      bitmap?.close();
    }
  }
  const allowed = document.getElementById('as-file-input').accept.split(',');
  if (!allowed.some(ext => ext.startsWith('.') && name.endsWith(ext))) throw new Error(paaT('قالب این پیوست پشتیبانی نمی‌شود.'));
  return file;
}
async function asAddFiles(files) {
  const state = paaAssistant;
  if (state.active || state.submitting || state.preparingFiles) return;
  const candidates = Array.from(files);
  if (!candidates.length) return;
  if (state.files.length + candidates.length > 4) { asError(paaT('حداکثر چهار پیوست برای هر پیام مجاز است.')); return; }
  const scope = state.context, chat = state.chat;
  state.preparingFiles = true;
  asUpdateSend();
  const button = document.querySelector('.as-attach');
  button.disabled = true;
  try {
    const prepared = [];
    for (const file of candidates) prepared.push(await asPrepareFile(file));
    if (scope !== state.context || chat !== state.chat) return;
    state.files.push(...prepared);
    asError(null);
    asRenderFiles();
  } catch (error) { if (scope === state.context && chat === state.chat) asError(error); }
  finally { state.preparingFiles = false; button.disabled = state.active; asUpdateSend(); }
}
async function asSend() {
  const s = paaAssistant,
    input = document.getElementById('as-input'),
    text = input.value.trim();
  if (!asHasDraft(text, s.files) || s.active || s.submitting || s.preparingFiles) return;
  const files = s.files.slice();
  const provider = asSelectedProvider();
  if (!provider) { asError(new Error(paaT('یک اتصال فعال هوش مصنوعی انتخاب کنید.'))); return; }
  const scope = s.context;
  s.submitting = true;
  asUpdateSend();
  asError(null);
  try {
    if (!s.chat) {
      const selected = s.refs.slice();
      await asNew();
      if (scope !== s.context) return;
      s.refs = selected;
      s.files = files.slice();
      asRenderFiles();
    
      if (!s.chat) return;
    }
    const settings = { model: document.getElementById('as-model')?.value || provider.model, provider: provider.provider, connectionId: provider.id },
      clientId =
        typeof crypto.randomUUID === 'function'
          ? crypto.randomUUID()
          : Array.from(crypto.getRandomValues(new Uint8Array(16)), (b) =>
              b.toString(16).padStart(2, '0'),
            ).join('');
    asActive(true);
    const chat = s.chat;
    let body = JSON.stringify({ text, ...settings, locale: paaAppearance.english ? 'en' : 'fa', resources: s.refs, clientId });
    if (files.length) {
      const form = new FormData();
      form.append('message', body);
      for (const file of files) form.append('files', file);
      body = form;
    }
    await asAPI('conversations/' + chat + '/send', {method: 'POST', body});
    if (scope !== s.context || chat !== s.chat) return;
    s.files = [];
    asRenderFiles();
    input.value = '';
    s.events = 0;
    s.convo.messages.push({ id: clientId, role: 'user', text, settings, attachments: files.map(file => file.name) });
    asRenderConversation();
    asPoll();
  } catch (e) {
    if (scope === s.context) { asActive(false); asError(e); }
  } finally { s.submitting = false; asUpdateSend(); }
}
async function asStop() {
  try {
    await asAPI('conversations/' + paaAssistant.chat + '/stop', { method: 'POST', body: '{}' });
  } catch (e) {
    asError(e);
  }
}
function asProviderPreferenceKey() {
  return paaAssistant.context ? 'paa.assistant.provider:' + paaAssistant.context : '';
}
function asSelectedProvider() {
  const value = Number(document.getElementById('as-provider').value);
  return paaAssistant.providers.find(connection => connection.id === value);
}
async function asLoadModels() {
  const connection=asSelectedProvider();
  const model=document.getElementById('as-model');
  const field=document.getElementById('as-model-label');
  const seq=++paaAssistant.modelRequest;
  model.replaceChildren();
  model.disabled=true;
  field.hidden=!connection;
  if (!connection) {asUpdateSend();return;}
  model.add(new Option(connection.model,connection.model));
  field.hidden=false;
  asUpdateSend();
  try {
    const response=await fetch('/api/ai/'+connection.id+'/models',{headers:{Authorization:'Bearer '+token()}});
    if (seq!==paaAssistant.modelRequest || asSelectedProvider()?.id!==connection.id) return;
    if (!response.ok) {
      const data=await response.json().catch(()=>null);
      if(seq===paaAssistant.modelRequest)asError(new Error(paaResponseMessage(data,'دریافت مدل‌های هوش مصنوعی ناموفق بود.',response.status)));
      return;
    }
    const rows=await response.json();
    if (seq!==paaAssistant.modelRequest) return;
    for (const row of rows) if (row.id && row.id!==connection.model) model.add(new Option(row.name||row.id,row.id));
    model.disabled=paaAssistant.active || model.options.length<2;
  }catch(_) { if (seq===paaAssistant.modelRequest) model.disabled=true; }
}
async function asLoadProviders(scope) {
  const providers = await asAPI('providers');
  if (scope !== paaAssistant.context) return;
  paaAssistant.providers = Array.isArray(providers) ? providers : [];
  const select = document.getElementById('as-provider');
  select.replaceChildren();
  for (const connection of paaAssistant.providers) {
    const title = paaProviderOption(connection);
    select.add(new Option(title, String(connection.id)));
  }
  const saved = Number(localStorage.getItem(asProviderPreferenceKey()));
  const selected = paaAssistant.providers.find(connection => connection.id === saved)
    || paaAssistant.providers.find(connection => connection.isDefault) || paaAssistant.providers[0];
  if (selected) select.value = String(selected.id);
  else select.add(new Option(paaT('در تنظیمات هوش مصنوعی اتصال اضافه کنید'), ''));
  select.disabled = !selected || paaAssistant.active;
  asLoadModels();
}
async function asPoll() {
  const s = paaAssistant;
  clearTimeout(s.timer);
  if (!s.open || !s.chat || document.hidden) return;
  const chat = s.chat,
    scope = s.context;
  try {
    const out = await asAPI('conversations/' + chat + '/events?after=' + s.events);
    if (chat !== s.chat || scope !== s.context) return;
    for (const event of out.events || []) {
      s.events = Math.max(s.events, event.seq);
      if (event.type === 'error')
        asError(
          new Error(typeof event.data === 'string' ? event.data : JSON.stringify(event.data)),
        );
    }
    if (out.text) {
      let live = document.getElementById('as-live-message');
      if (!live) {
        live = asMessage('assistant', '');
        live.id = 'as-live-message';
        document.querySelector('.as-messages').append(live);
      }
      live.querySelector('div').textContent = out.text;
    }
    const was = s.active;
    asActive(out.active);
    if (was && !out.active) {
      await asLoad();
      return;
    }
  } catch (e) {
    asError(e);
  }
  if (s.open && s.active) s.timer = setTimeout(asPoll, 850);
}
function asSheet(title, onClose, showTitle = true) {
  const node=asNode('section','as-sheet');
  node.setAttribute('aria-label',paaT(title));
  const header=asNode('header','as-screen-header');
  const button=asButton('×',onClose,'as-icon as-back');
  button.title=paaT("بستن");
  button.setAttribute('aria-label',paaT('بستن'));
  if (showTitle) header.append(asNode('h2','',title));
  header.append(button);
  const body=asNode('div','as-sheet-body');
  node.append(header,body);
  asShowScreen(node);
  button.focus();
  return {node,header,body};
}
function asSheetVisible(sheet) {return sheet.node.isConnected&&paaAssistant.open;}
function asInputKey(event) {
  if (!event.isComposing && event.key==='Enter' && !event.shiftKey) {
    event.preventDefault();
    asSend();
  }
}
async function asReturnFromSettings() {
  const path=paaAssistant.settingsReturn;
  paaAssistant.settingsReturn=null;
  await go(path||'/');
  await asToggle(true);
}
document.addEventListener('visibilitychange', () => {
  if (!document.hidden && paaAssistant.open) asPoll();
});
window.addEventListener('storage', (e) => {
  if (e.key === 'paa_token' || e.key === 'paa_user') {
    paaAssistant.context = '';
    asToggle(false);
    asSyncVisibility();
  }
});
window.addEventListener('popstate', () => {
  if (paaAssistant.open && asWorkspaceKey() !== paaAssistant.context) asToggle(true);
});
asInstall();
new MutationObserver(() => {
  asSyncVisibility();
  if (paaAssistant.open && asWorkspaceKey() !== paaAssistant.context) asToggle(true);
}).observe(document.getElementById('app'), { childList: true });

function asRichText(node, text) {
  node.replaceChildren();
  let code = null;
  const inline = (target, value) => {
    const re = /`([^`]+)`|\[([^\]]+)\]\(([^\s)]+)\)/g;
    let at = 0,
      match;
    while ((match = re.exec(value))) {
      target.append(document.createTextNode(value.slice(at, match.index)));
      if (match[1]) {
        const token = asNode('code', '', match[1]);
        token.dir = 'ltr';
        target.append(token);
      } else {
        let valid = false;
        try {
          const u = new URL(match[3], location.origin);
          valid = ['http:', 'https:'].includes(u.protocol) && !u.username && !u.password;
        } catch {}
        if (valid) {
          const a = asNode('a', '', match[2]);
          a.href = match[3];
          if (a.origin !== location.origin) {
            a.target = '_blank';
            a.rel = 'noopener noreferrer';
          }
          target.append(a);
        } else target.append(document.createTextNode(match[2]));
      }
      at = re.lastIndex;
    }
    target.append(document.createTextNode(value.slice(at)));
  };
  const lines=String(text).split('\n');
  const cells=line=>line.trim().replace(/^\||\|$/g,'').split('|').map(v=>v.trim());
  for (let index=0;index<lines.length;index++) {
    const line=lines[index];
    if (line.trim().startsWith('```')) {
      if (code) {
        code = null;
      } else {
        code = asNode('pre', 'as-code');
        code.dir = 'ltr';
        node.append(code);
      }
      continue;
    }
    if (code) {
      code.append(document.createTextNode(line + '\n'));
      continue;
    }
    if (line.trim().startsWith('|') && lines[index+1]?.trim().startsWith('|')) {
      const headings=cells(line), dividers=cells(lines[index+1]);
      if (headings.length>1 && dividers.length===headings.length && dividers.every(v=>/^:?-{3,}:?$/.test(v))) {
        const wrapper=asNode('div','as-pipe-scroll'), table=asNode('table','as-pipe-table');
        const head=asNode('thead'), body=asNode('tbody');
        const appendRow=(target,values,tag)=>{
          const row=asNode('tr');
          for (const value of values) {const cell=asNode(tag);inline(cell,value);row.append(cell);}
          target.append(row);
        };
        appendRow(head,headings,'th');
        index++;
        while (lines[index+1]?.trim().startsWith('|') && cells(lines[index+1]).length===headings.length) {
          appendRow(body,cells(lines[++index]),'td');
        }
        table.append(head,body);wrapper.append(table);node.append(wrapper);
        continue;
      }
    }
    const match = /^(#{1,4})\s+(.*)$/.exec(line);
    const element = asNode(match ? 'h4' : 'p');
    inline(element, match ? match[2] : line);
    node.append(element);
  }
}
