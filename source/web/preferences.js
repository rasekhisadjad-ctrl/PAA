// Presentation preferences are applied in the head, before the first stylesheet.
const paaAppearance = (() => {
  const root = document.documentElement;
  function read(key) {
    try { return localStorage.getItem(key); } catch { return null; }
  }
  function write(key, value) {
    try { localStorage.setItem(key, value); } catch { /* restricted browser storage */ }
  }
  function applyTheme(value) {
    root.dataset.theme = value;
    document.querySelector('meta[name="theme-color"]').content = value === 'dotin' ? '#0d2f22' : '#08111f';
  }
  function applyLanguage(value) {
    root.lang = value;
    root.dir = value === 'en' ? 'ltr' : 'rtl';
    document.title = value === 'en' ? 'Product Analysis Agent' : 'دستیار تحلیل محصول';
  }
  applyTheme(read('paa.theme') === 'dotin' ? 'dotin' : 'neon');
  applyLanguage(read('paa.locale') === 'en' ? 'en' : 'fa');
  return {
    get english() { return root.lang === 'en'; },
    get dotin() { return root.dataset.theme === 'dotin'; },
    toggleTheme() {
      const next = this.dotin ? 'neon' : 'dotin';
      applyTheme(next);
      write('paa.theme', next);
    },
    toggleLanguage() {
      const next = this.english ? 'fa' : 'en';
      applyLanguage(next);
      write('paa.locale', next);
      if (typeof asRefreshLocale === 'function') asRefreshLocale();
    },
  };
})();

function paaAppearanceControls() {
  return `<div class="appearance-controls" role="group" aria-label="${paaT('ظاهر و زبان')}">
    <button type="button" id="appearance-theme" class="appearance-switch" role="switch"
       aria-checked="${paaAppearance.dotin}" aria-label="${paaT('تم داتین')}">
      <span>${paaT('نئونی')}</span><span class="appearance-track" aria-hidden="true"></span><span>${paaT('داتین')}</span>
    </button>
    <button type="button" id="appearance-language" class="appearance-switch" role="switch"
       aria-checked="${paaAppearance.english}" aria-label="${paaT('زبان انگلیسی')}">
      <span class="appearance-flag flag-ir" aria-hidden="true"></span><span class="appearance-track" aria-hidden="true"></span><span class="appearance-flag flag-uk" aria-hidden="true"></span>
    </button>
  </div>`;
}

function paaBindAppearanceControls() {
  const theme = document.getElementById('appearance-theme');
  const language = document.getElementById('appearance-language');
  theme.onclick = () => {
    paaAppearance.toggleTheme();
    theme.setAttribute('aria-checked', String(paaAppearance.dotin));
  };
  language.onclick = () => {
    paaAppearance.toggleLanguage();
    const mode = authMode;
    const values = ['firstNameFa', 'lastNameFa', 'email', 'password'].map(id => [id, document.getElementById(id).value]);
    document.querySelector('.auth-page').outerHTML = authPage();
    bindAuth();
    if (mode === 'register') document.getElementById('switchMode').click();
    for (const [id, value] of values) document.getElementById(id).value = value;
    document.getElementById('paa-request-wait-label').textContent = paaT('در حال پردازش درخواست');
    document.getElementById('appearance-language').focus();
  };
}
