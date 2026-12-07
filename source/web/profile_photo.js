const paaProfilePhoto = {session: '', url: '', request: null, known: false, saving: false};

function paaProfileControl(u) {
  const label = esc(paaT('مدیریت عکس پروفایل'));
  return `<button type="button" class="avatar paa-profile-avatar" onclick="paaOpenProfilePhoto()"
      aria-label="${label}" title="${label}" aria-haspopup="dialog">
    <span class="paa-profile-initial" aria-hidden="true">${esc(u?.fullName?.trim().slice(0, 1) || 'U')}</span>
    <img class="paa-profile-image" alt="" hidden>
    <span class="paa-profile-camera" aria-hidden="true">
      <svg viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.6">
        <path d="M3 6h3l1.5-2h5L14 6h3v10H3z" stroke-linejoin="round"/>
        <circle cx="10" cy="11" r="2.5"/>
      </svg>
    </span>
  </button>`;
}

function paaShowProfilePhoto() {
  document.querySelectorAll('.paa-profile-image').forEach(img => {
    img.hidden = !paaProfilePhoto.url;
    if (paaProfilePhoto.url) img.src = paaProfilePhoto.url;
    else img.removeAttribute('src');
  });
}

function paaResetProfilePhoto(session = '') {
  if (paaProfilePhoto.url) URL.revokeObjectURL(paaProfilePhoto.url);
  Object.assign(paaProfilePhoto, {session, url: '', request: null, known: false, saving: false});
  paaShowProfilePhoto();
}

async function paaPhotoRequest(session, method, file) {
  return fetch('/api/profile/photo', {
    method,
    headers: {Authorization: `Bearer ${session}`, ...(file ? {'Content-Type': file.type || 'application/octet-stream'} : {})},
    body: file,
    cache: 'no-store',
    signal: AbortSignal.timeout(15000)
  });
}

function paaLoadProfilePhoto() {
  const session = token();
  if (paaProfilePhoto.session !== session) paaResetProfilePhoto(session);
  paaShowProfilePhoto();
  if (!session || paaProfilePhoto.known || paaProfilePhoto.request) return paaProfilePhoto.request;

  const pending = paaPhotoRequest(session, 'GET').then(async response => {
    const photo = response.ok ? await response.blob() : null;
    if (paaProfilePhoto.session !== session || paaProfilePhoto.request !== pending) return;
    if (response.ok || response.status === 404) paaProfilePhoto.known = true;
    if (photo?.type === 'image/jpeg') paaProfilePhoto.url = URL.createObjectURL(photo);
    paaShowProfilePhoto();
  }).catch(() => {}).finally(() => {
    if (paaProfilePhoto.request === pending) paaProfilePhoto.request = null;
  });
  paaProfilePhoto.request = pending;
  return pending;
}

function paaOpenProfilePhoto() {
  const text = value => esc(paaT(value));
  modal('عکس پروفایل', `<div class="paa-profile-form" role="group" aria-label="${text('مدیریت عکس پروفایل')}">
    <label for="paa-profile-file">${text('انتخاب عکس')}</label>
    <input id="paa-profile-file" type="file" accept="image/jpeg,image/png" aria-describedby="paa-profile-help">
    <small id="paa-profile-help">${text('JPG یا PNG، حداکثر ۸ مگابایت. مرکز عکس در قاب دایره‌ای نمایش داده می‌شود.')}</small>
    <p class="paa-profile-status" aria-live="polite" hidden></p>
    <div class="modal-actions">
      <button type="button" class="btn ghost" onclick="closeModal()">${text('انصراف')}</button>
      <button type="button" class="btn danger" id="paa-profile-remove" onclick="paaChangeProfilePhoto('DELETE')" ${paaProfilePhoto.url ? '' : 'hidden'}>${text('حذف عکس')}</button>
      <button type="button" class="btn primary" onclick="paaChangeProfilePhoto('PUT')">${text('ذخیره عکس')}</button>
    </div>
  </div>`);
  const form = document.querySelector('.paa-profile-form');
  const input = document.getElementById('paa-profile-file');
  input.focus();
  Promise.resolve(paaLoadProfilePhoto()).then(() => {
    if (form.isConnected) form.querySelector('#paa-profile-remove').hidden = !paaProfilePhoto.url;
  });
}

async function paaChangeProfilePhoto(method) {
  const form = document.querySelector('.paa-profile-form');
  const status = form.querySelector('.paa-profile-status');
  const file = method === 'PUT' ? form.querySelector('input').files[0] : undefined;
  const explain = text => {
    status.textContent = paaT(text);
    status.hidden = false;
  };
  if (paaProfilePhoto.saving) return;
  if (method === 'PUT' && !file) return explain('ابتدا یک عکس انتخاب کنید.');
  if (file?.size > 8 * 1024 * 1024) return explain('حجم عکس پروفایل باید حداکثر ۸ مگابایت باشد.');

  const session = token();
  const controls = form.querySelectorAll('button, input');
  paaProfilePhoto.saving = true;
  controls.forEach(el => { el.disabled = true; });
  explain('در حال پردازش درخواست');
  try {
    const response = await paaPhotoRequest(session, method, file);
    if (!response.ok) {
      const body = await response.json().catch(() => ({}));
      return explain(paaResponseMessage(body, 'ذخیره عکس پروفایل ناموفق بود.',response.status));
    }
    if (token() !== session) return;
    paaResetProfilePhoto(session);
    if (method === 'DELETE') paaProfilePhoto.known = true;
    else await paaLoadProfilePhoto();
    if (form.isConnected) {
      closeModal();
      document.querySelector('.paa-profile-avatar')?.focus();
    }
    toast(paaT(method === 'DELETE' ? 'عکس پروفایل حذف شد.' : 'عکس پروفایل ذخیره شد.'));
  } catch (_) {
    explain('ارتباط با سامانه برقرار نشد. دوباره تلاش کنید.');
  } finally {
    if (paaProfilePhoto.session === session) paaProfilePhoto.saving = false;
    controls.forEach(el => { el.disabled = false; });
  }
}
