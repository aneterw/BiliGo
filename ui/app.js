// BiliGo Frontend Application
console.log('=== BiliGo JS START ===');

// Global state
const state = {
  currentTab: 'search',
  videos: [],
  history: [],
  keywordHistory: [],
  subscriptions: [],
  biliSubscriptions: [],
  biliSubError: '',
  config: {},
  view: 'search',
  lastKeyword: (() => { try { return localStorage.getItem('biligo_last_keyword') || null; } catch (e) { return null; } })(),
  searchPage: 1,
  searchTotalPages: 1,
  upMid: null,
  upOrigin: 'search',
  upPage: 1,
  upTotalPages: 1,
  upInfoCache: null,
  player: {
    isOpen: false,
    currentVideo: null,
    qualities: [],
    currentQuality: 0,
    speed: 1.0,
    volume: 100,
    muted: false,
    duration: 0,
    position: 0,
    paused: true,
    fullscreen: false
  }
};

// i18n
const i18n = {
  strings: {},
  init(lang) {
    return mygo.call('I18nService.GetStrings', lang).then(r => {
      this.strings = r || {};
      this.apply();
    });
  },
  t(key) { return this.strings[key] || key; },
  apply() {
    document.querySelectorAll('[data-i18n]').forEach(el => {
      const key = el.dataset.i18n;
      if (this.strings[key]) el.textContent = this.strings[key];
    });
    document.querySelectorAll('[data-i18n-title]').forEach(el => {
      const key = el.dataset.i18nTitle;
      if (this.strings[key]) el.title = this.strings[key];
    });
    document.querySelectorAll('[data-i18n-placeholder]').forEach(el => {
      const key = el.dataset.i18nPlaceholder;
      if (this.strings[key]) el.placeholder = this.strings[key];
    });
  }
};

// Toast
function showToast(message, type = 'info') {
  const container = document.getElementById('toastContainer');
  const toast = document.createElement('div');
  toast.className = `toast ${type}`;
  const icons = {
    success: '<svg class="toast-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="20 6 9 17 4 12"/></svg>',
    error: '<svg class="toast-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><line x1="15" y1="9" x2="9" y2="15"/><line x1="9" y1="9" x2="15" y2="15"/></svg>',
    warning: '<svg class="toast-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M10.29 3.86L1.82 18a2 2 0 001.71 3h16.94a2 2 0 001.71-3L13.71 3.86a2 2 0 00-3.42 0z"/><line x1="12" y1="9" x2="12" y2="13"/><line x1="12" y1="17" x2="12.01" y2="17"/></svg>',
    info: '<svg class="toast-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><line x1="12" y1="16" x2="12" y2="12"/><line x1="12" y1="8" x2="12.01" y2="8"/></svg>'
  };
  toast.innerHTML = icons[type] + '<span class="toast-text">' + message + '</span>';
  container.appendChild(toast);
  setTimeout(() => toast.remove(), 4000);
}

// Theme
function applyTheme(theme) {
  const root = document.documentElement;
  if (theme === 'auto') {
    const prefersDark = window.matchMedia('(prefers-color-scheme: dark)').matches;
    theme = prefersDark ? 'dark' : 'light';
  }
  root.dataset.theme = theme;
  document.getElementById('themeSelect').value = theme;
  updateThemeIcon(theme);
  mygo.call('ThemeService.GetThemeCSS', theme).then(css => {
    document.getElementById('theme-style').textContent = css;
  });
}

function updateThemeIcon(theme) {
  const btn = document.getElementById('themeBtn');
  const isDark = theme === 'dark';
  btn.querySelector('.icon-sun').style.display = isDark ? 'block' : 'none';
  btn.querySelector('.icon-moon').style.display = isDark ? 'none' : 'block';
}

function toggleTheme() {
  const current = document.documentElement.dataset.theme || 'dark';
  const next = current === 'dark' ? 'light' : 'dark';
  applyTheme(next);
  saveConfig({ theme: next });
}

// Modal helpers
function showModal(id) { document.getElementById(id).classList.add('show'); }
function hideModal(id) { document.getElementById(id).classList.remove('show'); }

function setSearchKeywordLabel(keyword) {
  const el = document.getElementById('searchKeywordLabel');
  if (!el) return;
  if (!keyword) { el.style.display = 'none'; el.textContent = ''; return; }
  el.textContent = '搜尋：' + keyword;
  el.style.display = 'inline-flex';
}

// Search
let searchAbort = null;
async function doSearch(keyword, page = 1) {
  console.log('=== doSearch entry ===', JSON.stringify(keyword), 'page', page);
  if (!keyword || !keyword.trim()) {
    console.warn('=== doSearch aborted: empty keyword ===');
    return;
  }
  const btn = document.getElementById('searchBtn');
  btn.classList.add('loading');
  btn.disabled = true;
  // Make sure we are showing the search view (not the UP channel view).
  if (state.view === 'up') leaveUPChannel();
  try {
    const call = mygo.call('SearchService.Search', keyword, page);
    const timeout = new Promise((_, rej) =>
      setTimeout(() => rej(new Error('搜尋逾時（25 秒）')), 25000));
    const res = await Promise.race([call, timeout]);
    console.log('=== Search resolved ===', res && Object.keys(res), 'results:', res && res.results ? res.results.length : 'N/A');
    let results = res && res.results;
    if (!results && Array.isArray(res)) results = res; // defensive: bare array
    results = results || [];
    state.videos = results;
    state.lastKeyword = keyword;
    const inputEl = document.getElementById('searchInput');
    if (inputEl && !inputEl.value.trim()) inputEl.value = keyword;
    setSearchKeywordLabel(keyword);
    try {
      localStorage.setItem('biligo_last_keyword', keyword);
      // Keep a local copy so a fresh launch can restore the list even if the
      // network is slow/blocked when returning from a UP channel.
      localStorage.setItem('biligo_last_results', JSON.stringify({
        keyword, page: res.page, total_pages: res.total_pages,
        total: res.total, videos: results,
      }));
    } catch (e) {}
    state.searchPage = res.page || 1;
    state.searchTotalPages = res.total_pages || 1;
    state.view = 'search';
    try {
      renderVideoGrid('searchGrid', results);
      renderSearchPager(res.page, res.total_pages, res.total);
      updatePageIndicator(res.page, res.total_pages, res.total);
      saveSession();
      // The keyword stays in the box after a search — surface the clear "×"
      // now (previously it only appeared after the next input event).
      updateSearchClear();
      if (results.length > 0) {
        showToast(`已載入 ${results.length} 筆結果（第 ${state.searchPage} / ${state.searchTotalPages} 頁）`, 'success');
      }
    } catch (re) {
      console.error('=== Search render error ===', re);
      const empty = document.getElementById('searchEmpty');
      if (empty) {
        empty.style.display = 'flex';
        empty.querySelector('h3').textContent = '顯示結果失敗: ' + (re.message || re);
      }
    }
    switchTab('search');
    updateTabCounts();
    loadKwList();
  } catch (e) {
    console.error('=== Search rejected ===', e && e.message, e && e.stack);
    showToast('搜尋失敗: ' + (e.message || String(e)), 'error');
  } finally {
    if (btn) {
      btn.classList.remove('loading');
      btn.disabled = false;
    }
  }
}

window.doSearch = doSearch;

// Search pager
function updatePageIndicator(page, totalPages, total) {
  const ind = document.getElementById('pageIndicator');
  if (!ind) return;
  if (totalPages && totalPages > 1) {
    ind.style.display = 'inline-flex';
    document.getElementById('piNow').textContent = page;
    document.getElementById('piTotal').textContent = totalPages;
    const c = document.getElementById('piCount');
    if (c) c.textContent = total ? (total + ' 筆') : '';
  } else {
    ind.style.display = 'none';
  }
}

// Search pager — 6 numbered pages at a time, arrows move the window by 6.
function renderSearchPager(page, totalPages, total) {
  const pager = document.getElementById('searchPager');
  if (!pager) return;
  if (!totalPages || totalPages <= 1) { pager.style.display = 'none'; return; }
  pager.style.display = 'flex';

  const nums = document.getElementById('pageNums');
  const start = ((Math.ceil(page / 6) - 1) * 6) + 1;
  const end = Math.min(totalPages, start + 5);
  let html = '';
  for (let p = start; p <= end; p++) {
    html += `<button class="pager-num ${p === page ? 'active' : ''}" data-page="${p}">${p}</button>`;
  }
  nums.innerHTML = html;
  nums.querySelectorAll('.pager-num').forEach(btn => {
    btn.addEventListener('click', () => {
      if (state.lastKeyword) doSearch(state.lastKeyword, parseInt(btn.dataset.page, 10));
    });
  });

  document.getElementById('pagePrev').disabled = start <= 1;
  document.getElementById('pageNext').disabled = end >= totalPages;
  const tc = document.getElementById('pageTotalCount');
  if (tc) tc.textContent = total ? (total + ' 筆結果') : '';
}

// pagerWindowStart returns the first page of the 6-page window containing page.
function pagerWindowStart(page) {
  return ((Math.ceil(page / 6) - 1) * 6) + 1;
}

function bindSearchPager() {
  document.getElementById('pagePrev').addEventListener('click', () => {
    if (!state.lastKeyword) return;
    const target = Math.max(1, pagerWindowStart(state.searchPage) - 6);
    if (target !== state.searchPage) doSearch(state.lastKeyword, target);
  });
  document.getElementById('pageNext').addEventListener('click', () => {
    if (!state.lastKeyword) return;
    const target = Math.min(state.searchTotalPages, pagerWindowStart(state.searchPage) + 6);
    if (target !== state.searchPage) doSearch(state.lastKeyword, target);
  });
}

// UP channel view (click a UP name to browse their videos)
function setUPHeaderCounts(follower, videos) {
  const el = document.getElementById('upFollower');
  if (!el || !state.upMid) return;
  state.upInfoCache = state.upInfoCache || {};
  if (follower) state.upInfoCache.follower = follower;
  if (videos) state.upInfoCache.videos = videos;
  const f = Number(state.upInfoCache.follower || 0);
  const v = Number(state.upInfoCache.videos || 0);
  el.textContent = (f ? f.toLocaleString() : '—') + ' 粉絲 · ' + (v ? v.toLocaleString() : '—') + ' 影片';
}

async function openUPChannel(mid, startPage = 1, origin = 'search') {
  // data-* attributes are strings; Go expects int64 — normalize.
  mid = Number(mid);
  if (!mid) return;
  state.view = 'up';
  state.upOrigin = origin || 'search';
  state.upMid = mid;
  state.upInfoCache = null;
  state.upPage = startPage;
  state.upTotalPages = 1;
  switchTab('search');

  document.getElementById('upChannelView').style.display = 'block';
  document.getElementById('searchGrid').style.display = 'none';
  document.getElementById('searchEmpty').style.display = 'none';
  document.getElementById('searchPager').style.display = 'none';
  const sh = document.querySelector('#searchSection .section-header');
  if (sh) sh.style.display = 'none';

  document.getElementById('upName').textContent = '載入中...';
  document.getElementById('upFollower').textContent = '';
  document.getElementById('upSign').textContent = '';
  document.getElementById('upSign').style.display = 'none';
  document.getElementById('upFace').removeAttribute('src');
  document.getElementById('upPager').style.display = 'none';
  const upInd = document.getElementById('upPageIndicator');
  if (upInd) upInd.style.display = 'none';
  document.getElementById('upGrid').innerHTML = '';
  refreshUpSubBtn();

  // Load channel info (face / followers / sign) in parallel with the first page.
  mygo.call('SearchService.GetUPInfo', mid).then(info => {
    if (state.upMid !== mid) return; // user navigated away
    state.upInfoCache = info;
    document.getElementById('upName').textContent = info.name || ('UP ' + mid);
    setUPHeaderCounts(info.follower || 0, info.videos || 0);
    const signEl = document.getElementById('upSign');
    if (info.sign) {
      signEl.textContent = info.sign;
      signEl.style.display = '';
    }
    if (info.face) document.getElementById('upFace').src = info.face;
  }).catch(() => {
    if (state.upMid === mid) document.getElementById('upName').textContent = 'UP ' + mid;
  });

  await loadUPChannelPage(startPage);
}

async function loadUPChannelPage(page) {
  const mid = state.upMid;
  try {
    const p = await mygo.call('SearchService.GetUPVideosPaged', mid, page);
    if (state.upMid !== mid) return; // stale
    state.upPage = p.page;
    state.upTotalPages = p.total_pages || 1;
    if (p.total) setUPHeaderCounts(0, p.total);
    renderVideoGrid('upGrid', p.results);
    renderUPPager(p.page, state.upTotalPages);
    saveSession();
  } catch (e) {
    showToast('載入 UP 主影片失敗: ' + (e.message || String(e)), 'error');
  }
}

// Numbered pager for the UP channel view (same 6-at-a-time window).
function renderUPPager(page, totalPages) {
  const pager = document.getElementById('upPager');
  const indicator = document.getElementById('upPageIndicator');
  if (!pager) return;
  if (!totalPages || totalPages <= 1) {
    pager.style.display = 'none';
    if (indicator) indicator.style.display = 'none';
    return;
  }
  pager.style.display = 'flex';
  if (indicator) {
    indicator.style.display = '';
    document.getElementById('upPiNow').textContent = page;
    document.getElementById('upPiTotal').textContent = totalPages;
  }
  const nums = document.getElementById('upPageNums');
  const start = pagerWindowStart(page);
  const end = Math.min(totalPages, start + 5);
  let html = '';
  for (let p = start; p <= end; p++) {
    html += `<button class="pager-num ${p === page ? 'active' : ''}" data-page="${p}">${p}</button>`;
  }
  nums.innerHTML = html;
  nums.querySelectorAll('.pager-num').forEach(btn => {
    btn.addEventListener('click', () => loadUPChannelPage(parseInt(btn.dataset.page, 10)));
  });
  document.getElementById('upPagePrev').disabled = start <= 1;
  document.getElementById('upPageNext').disabled = end >= totalPages;
}

function leaveUPChannel(goToOrigin = false) {
  const origin = state.upOrigin || 'search';
  state.view = 'search';
  state.upMid = null;
  document.getElementById('upChannelView').style.display = 'none';
  document.getElementById('searchGrid').style.display = '';
  document.getElementById('searchPager').style.display = (state.searchTotalPages > 1) ? 'flex' : 'none';
  const sh = document.querySelector('#searchSection .section-header');
  if (sh) sh.style.display = '';
  setSearchKeywordLabel(state.lastKeyword);
  if (!goToOrigin) return;
  if (origin === 'subscriptions') {
    switchTab('subscriptions');
    return;
  }
  switchTab('search');
  // Always show the remembered results immediately, then refresh them. A
  // channel opened after a fresh launch has no in-memory list otherwise.
  if (!state.videos || !state.videos.length) restoreCachedResults();
  else renderVideoGrid('searchGrid', state.videos);
  if (state.lastKeyword) doSearch(state.lastKeyword, state.searchPage || 1);
}

// Subscribe button on the UP channel header (adds/removes from the APP list).
function isUpSubscribed(mid) {
  return (state.subscriptions || []).some(s => Number(s.mid) === Number(mid));
}
function refreshUpSubBtn() {
  const btn = document.getElementById('upSubBtn');
  if (!btn || !state.upMid) return;
  const subbed = isUpSubscribed(state.upMid);
  btn.textContent = subbed ? '✓ 已訂閱' : '＋ 訂閱';
  btn.classList.toggle('subscribed', subbed);
}
async function toggleUpSub() {
  const mid = state.upMid;
  if (!mid) return;
  const subbed = isUpSubscribed(mid);
  try {
    if (subbed) {
      await mygo.call('SubscriptionService.RemoveSubscription', mid);
      showToast('已取消訂閱', 'success');
    } else {
      await mygo.call('SubscriptionService.AddSubscription', mid);
      showToast('已加入 APP 訂閱', 'success');
    }
    await loadSubscriptions();
    refreshUpSubBtn();
  } catch (e) {
    showToast((subbed ? '取消訂閱失敗: ' : '訂閱失敗: ') + e.message, 'error');
  }
}

function bindUPChannel() {
  document.getElementById('upBackBtn').addEventListener('click', () => leaveUPChannel(true));
  document.getElementById('upSubBtn').addEventListener('click', toggleUpSub);
  document.getElementById('upPagePrev').addEventListener('click', () => {
    if (!state.upMid) return;
    const target = Math.max(1, pagerWindowStart(state.upPage) - 6);
    if (target !== state.upPage) loadUPChannelPage(target);
  });
  document.getElementById('upPageNext').addEventListener('click', () => {
    if (!state.upMid) return;
    const target = Math.min(state.upTotalPages, pagerWindowStart(state.upPage) + 6);
    if (target !== state.upPage) loadUPChannelPage(target);
  });
}

// Keyword history dropdown (translucent, frosted, glowing)
let kwList = [];
async function loadKwList() {
  try {
    kwList = await mygo.call('HistoryService.GetKeywordHistory');
    if (!Array.isArray(kwList)) kwList = [];
  } catch (e) { kwList = []; }
}

function renderKwDropdown() {
  const dd = document.getElementById('keywordDropdown');
  const input = document.getElementById('searchInput');
  const f = (input.value || '').trim().toLowerCase();
  const items = f ? kwList.filter(k => (k.keyword || '').toLowerCase().includes(f)) : kwList;
  if (!items.length) { dd.style.display = 'none'; return; }

  const clock = '<svg class="kw-lead" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><polyline points="12 6 12 12 16 14"/></svg>';
  const x = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>';
  const trash = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="3 6 5 6 21 6"/><path d="M19 6v14a2 2 0 01-2 2H7a2 2 0 01-2-2V6m3 0V4a2 2 0 012-2h4a2 2 0 012 2v2"/></svg>';

  dd.innerHTML = items.map(k => `
    <div class="kw-item" data-kw="${escapeHtml(k.keyword)}">
      ${clock}<span class="kw-text">${escapeHtml(k.keyword)}</span>
      <button class="kw-x" data-kw="${escapeHtml(k.keyword)}" title="移除">${x}</button>
    </div>`).join('') +
    `<div class="kw-clear" id="kwClearAll">${trash} 清除全部搜尋記錄</div>`;
  dd.style.display = 'block';

  dd.querySelectorAll('.kw-item').forEach(el => {
    el.addEventListener('click', (e) => {
      if (e.target.closest('.kw-x')) return;
      input.value = el.dataset.kw;
      hideKwDropdown();
      doSearch(el.dataset.kw);
    });
  });
  dd.querySelectorAll('.kw-x').forEach(btn => {
    btn.addEventListener('click', async (e) => {
      e.stopPropagation();
      try { await mygo.call('HistoryService.RemoveKeywordHistory', btn.dataset.kw); } catch (err) {}
      await loadKwList();
      renderKwDropdown();
    });
  });
  const clearAll = document.getElementById('kwClearAll');
  if (clearAll) {
    clearAll.addEventListener('click', async () => {
      try { await mygo.call('HistoryService.ClearKeywordHistory'); } catch (err) {}
      kwList = [];
      hideKwDropdown();
    });
  }
}

function showKwDropdown() { renderKwDropdown(); }
function hideKwDropdown() {
  const dd = document.getElementById('keywordDropdown');
  if (dd) dd.style.display = 'none';
}

// Show the "×" clear mark only when the search box has text; clicking it
// wipes the keyword so a new search doesn't require manually deleting it.
function updateSearchClear() {
  const input = document.getElementById('searchInput');
  const btn = document.getElementById('searchClearBtn');
  if (!input || !btn) return;
  btn.style.display = input.value ? 'flex' : 'none';
}

function clearSearchInput() {
  const input = document.getElementById('searchInput');
  if (!input) return;
  input.value = '';
  input.focus();
  hideKwDropdown();
  updateSearchClear();
}

function bindKwDropdown() {
  const input = document.getElementById('searchInput');
  // Load the saved keywords (async) BEFORE rendering, otherwise a fresh
  // page load renders an empty list and the dropdown stays hidden.
  input.addEventListener('focus', async () => { await loadKwList(); renderKwDropdown(); updateSearchClear(); });
  // On typing, filter the in-memory list (focus already loaded it).
  input.addEventListener('input', () => { renderKwDropdown(); updateSearchClear(); });
  input.addEventListener('blur', () => setTimeout(hideKwDropdown, 150));
  document.addEventListener('click', (e) => {
    if (!e.target.closest('.kw-dropdown') && !e.target.closest('#searchInput')) hideKwDropdown();
  });
  const clearBtn = document.getElementById('searchClearBtn');
  if (clearBtn) clearBtn.addEventListener('click', clearSearchInput);
}

// Render video grid
const THUMB_ATTRS = 'referrerpolicy="no-referrer" loading="lazy"';
// B站 highlights keywords with <em> in titles when highlight=1; strip the tags.
function cleanTitle(t) {
  return (t || '').replace(/<\/?em[^>]*>/g, '');
}

// B站 search results carry pubdate as a Unix timestamp. Show it as a compact
// YYYY-MM-DD label next to the view / danmaku / favorite counts.
function formatPubDate(ts) {
  if (!ts) return '';
  const d = new Date(Number(ts) * 1000);
  if (isNaN(d.getTime())) return '';
  return d.getFullYear() + '-' + String(d.getMonth() + 1).padStart(2, '0') + '-' + String(d.getDate()).padStart(2, '0');
}

function renderVideoGrid(containerId, videos) {
  const container = document.getElementById(containerId);
  const empty = document.getElementById(containerId.replace('Grid', 'Empty'));
  // Track the list being shown so the player's prev/next can step through it.
  window.__currentVideoList = Array.isArray(videos) ? videos : [];
  if (!videos || videos.length === 0) {
    container.innerHTML = '';
    if (empty) empty.style.display = 'flex';
    return;
  }
  if (empty) empty.style.display = 'none';
  container.innerHTML = videos.map((v, i) => {
    let cover = v.cover;
    if (cover && cover.startsWith('//')) cover = 'https:' + cover;
    let avatar = v.cover;
    if (avatar && avatar.startsWith('//')) avatar = 'https:' + avatar;
    const title = cleanTitle(v.title);
    return `
    <article class="video-card" data-index="${i}" tabindex="0" role="button" aria-label="${escapeHtml(title)}">
      <div class="video-thumb">
        <img src="${escapeHtml(cover)}" alt="" ${THUMB_ATTRS} onerror="this.style.display='none'">
        <span class="duration-badge">${escapeHtml(v.duration)}</span>
      </div>
      <div class="video-info">
        <h3 class="video-title">${escapeHtml(title)}</h3>
        <div class="video-meta">
          <span class="video-meta-item"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z"/><circle cx="12" cy="12" r="3"/></svg> ${(v.view ?? 0).toLocaleString()}</span>
          <span class="video-meta-item"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M21 11.5a8.38 8.38 0 01-.9 3.8 8.5 8.5 0 01-7.6 4.7 8.5 8.5 0 01-3.8-.9L3 21l1.9-5.7a8.5 8.5 0 01-.9-3.8 8.5 8.5 0 014.7-7.6 8.5 8.5 0 013.8.9h.5a8.48 8.48 0 018 8v.5z"/></svg> ${(v.danmaku ?? 0).toLocaleString()}</span>
          <span class="video-meta-item" title="收藏"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polygon points="12 2 15.09 8.26 22 9.27 17 14.14 18.18 21.02 12 17.77 5.82 21.02 7 14.14 2 9.27 8.91 8.26 12 2"/></svg> ${(v.favorites ?? 0).toLocaleString()}</span>
          ${formatPubDate(v.pub_date) ? `<span class="video-meta-item" title="發布日期"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="3" y="4" width="18" height="18" rx="2"/><line x1="16" y1="2" x2="16" y2="6"/><line x1="8" y1="2" x2="8" y2="6"/><line x1="3" y1="10" x2="21" y2="10"/></svg> ${formatPubDate(v.pub_date)}</span>` : ''}
        </div>
        <div class="video-up" data-mid="${v.up_mid}">
          <img class="video-up-avatar" src="${escapeHtml(avatar)}" alt="" ${THUMB_ATTRS} onerror="this.style.visibility='hidden'">
          <span class="video-up-name">${escapeHtml(v.up_name)}</span>
        </div>
      </div>
    </article>
    `;
  }).join('');
  container.querySelectorAll('.video-card').forEach(card => {
    const v = videos[parseInt(card.dataset.index)];
    const up = card.querySelector('.video-up');
    if (up) up.addEventListener('click', (e) => {
      e.stopPropagation();
      openUPChannel(up.dataset.mid);
    });
    card.addEventListener('click', () => playVideo(v));
    card.addEventListener('keydown', e => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); card.click(); } });
  });
}

function escapeHtml(text) {
  const div = document.createElement('div');
  div.textContent = text;
  return div.innerHTML;
}

// History
async function loadHistory() {
  try {
    state.history = await mygo.call('HistoryService.GetWatchHistory');
    state.keywordHistory = await mygo.call('HistoryService.GetKeywordHistory');
    renderHistory();
    renderKeywordHistory();
    updateTabCounts();
  } catch (e) {
    showToast('載入歷史失敗: ' + e.message, 'error');
  }
}

function historyVideo(h) {
  return {
    bvid: h.bvid, cid: h.cid, title: h.title, cover: h.cover,
    up_name: h.up_name, up_mid: h.up_mid || 0,
    duration: formatDuration(h.duration), page: h.page || 1,
  };
}

function renderHistory() {
  const container = document.getElementById('historyList');
  const empty = document.getElementById('historyEmpty');
  if (!state.history || state.history.length === 0) {
    container.innerHTML = '';
    window.__currentVideoList = [];
    empty.style.display = 'flex';
    return;
  }
  empty.style.display = 'none';
  window.__currentVideoList = state.history.map(historyVideo);
  container.innerHTML = state.history.map((h, i) => {
    const pct = h.duration > 0 ? Math.min(100, h.progress / h.duration * 100) : 0;
    return `
    <article class="history-card" data-index="${i}" tabindex="0" role="button">
      <div class="history-thumb-wrap">
        <img class="history-thumb" src="${escapeHtml(h.cover)}" alt="" ${THUMB_ATTRS} onerror="this.style.display='none'">
        <span class="duration-badge">${formatDuration(h.duration)}</span>
        <div class="history-actions">
          <button class="history-action-btn" data-action="remove" data-index="${i}" aria-label="移除"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="3 6 5 6 21 6"/><path d="M19 6v14a2 2 0 01-2 2H7a2 2 0 01-2-2V6m3 0V4a2 2 0 012-2h4a2 2 0 012 2v2"/></svg></button>
        </div>
      </div>
      <div class="history-info">
        <div class="history-title">${escapeHtml(h.title)}</div>
        <div class="history-meta">
          <span>${escapeHtml(h.up_name || '')}</span>
          <span>${formatTime(h.watched_at)}</span>
          <span>${Math.round(pct)}%</span>
        </div>
        <div class="history-progress"><div class="history-progress-bar" style="width:${pct}%"></div></div>
      </div>
    </article>
    `;
  }).join('');
  container.querySelectorAll('.history-card').forEach(card => {
    const h = state.history[parseInt(card.dataset.index, 10)];
    card.addEventListener('click', () => playVideo(historyVideo(h)));
    card.addEventListener('keydown', e => {
      if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); card.click(); }
    });
  });
  container.querySelectorAll('[data-action="remove"]').forEach(btn => {
    btn.addEventListener('click', e => {
      e.stopPropagation();
      const idx = parseInt(btn.dataset.index);
      const item = state.history[idx];
      mygo.call('HistoryService.RemoveWatchHistory', item.bvid, item.page).then(() => {
        state.history.splice(idx, 1);
        renderHistory();
        showToast(i18n.t('toast.removed_history'), 'success');
      });
    });
  });
}

function renderKeywordHistory() {
  // Not shown in UI currently, but loaded for search suggestions
}

// Subscriptions
function updateSubCounts() {
  const el = document.getElementById('subCounts');
  if (!el) return;
  const bili = (state.biliSubscriptions || []).length;
  const local = (state.subscriptions || []).length;
  el.textContent = `官方 ${bili} 個 · 本機 ${local} 個`;
}

async function loadSubscriptions() {
  try {
    state.subscriptions = await mygo.call('SubscriptionService.GetSubscriptions');
  } catch (e) {
    showToast('載入訂閱失敗: ' + e.message, 'error');
  }
  renderSubscriptions();
  updateTabCounts();
  updateSubCounts();
  loadBiliSubscriptions();
}

// Official category: UPs the logged-in B站 account actually follows. A login
// failure just hides the category — it never blocks the app-added list.
async function loadBiliSubscriptions() {
  try {
    const list = await mygo.call('SubscriptionService.GetBiliSubscriptions');
    state.biliSubscriptions = Array.isArray(list) ? list : [];
    state.biliSubError = '';
  } catch (e) {
    state.biliSubscriptions = [];
    state.biliSubError = e.message || String(e);
  }
  renderBiliSubscriptions();
  updateSubCounts();
}

function renderBiliSubscriptions() {
  const container = document.getElementById('biliSubList');
  const empty = document.getElementById('biliSubEmpty');
  const list = state.biliSubscriptions || [];
  if (state.biliSubError) {
    // Show the real API reason (e.g. 未登录 / SESSDATA 失效) instead of a
    // generic "empty" state, so the user knows why the official list is empty.
    container.innerHTML = '';
    empty.style.display = 'flex';
    empty.innerHTML = '<h3>載入官方訂閱失敗</h3><p>' + escapeHtml(state.biliSubError) + '</p>';
    return;
  }
  if (!list.length) {
    container.innerHTML = '';
    empty.style.display = 'flex';
    empty.innerHTML = '<h3>B站帳號未登入，或無官方訂閱</h3>';
    return;
  }
  empty.style.display = 'none';
  container.innerHTML = list.map(s => `
    <div class="sub-card" data-mid="${s.mid}" tabindex="0" role="button" title="${escapeHtml(s.name)}">
      <img class="sub-avatar" src="${escapeHtml(s.face || '')}" alt="" ${THUMB_ATTRS} onerror="this.style.visibility='hidden'">
      <div class="sub-card-name">${escapeHtml(s.name)}</div>
      ${Number(s.follower || 0) > 0 ? `<div class="sub-card-fans">${Number(s.follower).toLocaleString()} 粉絲</div>` : ''}
    </div>
  `).join('');
  container.querySelectorAll('.sub-card').forEach(card => {
    card.addEventListener('click', () => openUPChannel(Number(card.dataset.mid), 1, 'subscriptions'));
    card.addEventListener('keydown', e => {
      if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); card.click(); }
    });
  });
}

function renderSubscriptions() {
  const container = document.getElementById('subList');
  const empty = document.getElementById('subEmpty');
  if (!state.subscriptions || state.subscriptions.length === 0) {
    container.innerHTML = '';
    empty.style.display = 'flex';
    return;
  }
  empty.style.display = 'none';
  container.innerHTML = state.subscriptions.map(s => `
    <div class="sub-card" data-mid="${s.mid}" tabindex="0" role="button" title="${escapeHtml(s.name)}">
      <div class="sub-card-actions">
        <button data-action="sync" data-mid="${s.mid}" title="同步" aria-label="同步"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M21 12a9 9 0 11-3-6.7L21 8"/><path d="M21 3v5h-5"/></svg></button>
        <button class="danger" data-action="remove" data-mid="${s.mid}" title="移除" aria-label="移除"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="3 6 5 6 21 6"/><path d="M19 6v14a2 2 0 01-2 2H7a2 2 0 01-2-2V6m3 0V4a2 2 0 012-2h4a2 2 0 012 2v2"/></svg></button>
      </div>
      <img class="sub-avatar" src="${escapeHtml(s.face || '')}" alt="" ${THUMB_ATTRS} onerror="this.style.visibility='hidden'">
      <div class="sub-card-name">${escapeHtml(s.name)}</div>
      ${Number(s.follower || 0) > 0 ? `<div class="sub-card-fans">${Number(s.follower).toLocaleString()} 粉絲</div>` : ''}
    </div>
  `).join('');
  container.querySelectorAll('.sub-card').forEach(card => {
    card.addEventListener('click', e => {
      if (e.target.closest('.sub-card-actions')) return;
      openUPChannel(Number(card.dataset.mid));
    });
    card.addEventListener('keydown', e => {
      if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); card.click(); }
    });
  });
  container.querySelectorAll('[data-action="sync"]').forEach(btn => {
    btn.addEventListener('click', e => {
      e.stopPropagation();
      const mid = parseInt(btn.dataset.mid);
      const iconHtml = btn.innerHTML;
      btn.disabled = true;
      btn.textContent = '…';
      mygo.call('SubscriptionService.SyncSubscription', mid).then(videos => {
        btn.disabled = false;
        btn.innerHTML = iconHtml;
        showToast(`同步完成，發現 ${videos?.length || 0} 個新影片`, 'success');
        loadSubscriptions();
      }).catch(err => {
        btn.disabled = false;
        btn.innerHTML = iconHtml;
        showToast('同步失敗: ' + err.message, 'error');
      });
    });
  });
  container.querySelectorAll('[data-action="remove"]').forEach(btn => {
    btn.addEventListener('click', e => {
      e.stopPropagation();
      const mid = parseInt(btn.dataset.mid);
      if (confirm(i18n.t('dialog.confirm') + ' 移除此訂閱？')) {
        mygo.call('SubscriptionService.RemoveSubscription', mid).then(() => {
          loadSubscriptions();
          showToast(i18n.t('toast.removed_subscription'), 'success');
        });
      }
    });
  });
}

// Settings
async function loadSettings() {
  try {
    state.config = await mygo.call('SettingsService.GetConfig');
    applySettingsToUI(state.config);
  } catch (e) {
    showToast('載入設定失敗: ' + e.message, 'error');
  }
}

function applySettingsToUI(cfg) {
  const isInternal = cfg.playback_mode === 'internal' || cfg.use_internal;
  document.getElementById('playbackMode').value = cfg.playback_mode || 'internal';
  document.getElementById('mpvPathRow').style.display = isInternal ? 'none' : 'flex';
  document.getElementById('playerArgsRow2').style.display = isInternal ? 'none' : 'flex';
  document.getElementById('hwdecRow').style.display = isInternal ? 'flex' : 'none';
  document.getElementById('voRendererRow').style.display = isInternal ? 'flex' : 'none';
  document.getElementById('hwdecSelect').value = cfg.hwdec || 'd3d11va-copy';
  document.getElementById('voRendererSelect').value = cfg.vo_renderer || 'gpu';
  // The external mpv keeps its own saved program path. If empty, seed it
  // from the legacy generic player_path so a path saved before the field
  // was split isn't lost.
  document.getElementById('mpvPath').value = cfg.mpv_path || (cfg.playback_mode === 'mpv' ? (cfg.player_path || '') : '');
  document.getElementById('playerArgs2').value = cfg.player_args || '';
  document.getElementById('themeSelect').value = cfg.theme || 'dark';
  document.getElementById('languageSelect').value = cfg.language || 'zh-TW';
  document.getElementById('preferQuality').value = cfg.prefer_quality || 120;
  document.getElementById('preferCodec').value = cfg.prefer_codec || 'av01';
  document.getElementById('allowAkam').checked = cfg.allow_akam || false;
  document.getElementById('autoPlay').checked = cfg.auto_play !== false;
  document.getElementById('volumeSlider').value = cfg.volume || 100;
  document.getElementById('volumeValue').textContent = (cfg.volume || 100) + '%';
  applyTheme(cfg.theme || 'dark');
  i18n.init(cfg.language || 'zh-TW');
}

function toggleExternalPlayerRows(useInternal) {
  document.getElementById('mpvPathRow').style.display = useInternal ? 'none' : 'flex';
  document.getElementById('playerArgsRow2').style.display = useInternal ? 'none' : 'flex';
  document.getElementById('hwdecRow').style.display = useInternal ? 'flex' : 'none';
}

function collectSettingsFromUI() {
  const mode = document.getElementById('playbackMode').value;
  const isInternal = mode === 'internal';
  const mpvPath = document.getElementById('mpvPath').value;
  // The active player's path is also stored as the generic player_path for
  // backward compatibility / auto-detect fallback.
  const activePath = mode === 'mpv' ? mpvPath : '';
  return {
    use_internal: isInternal,
    playback_mode: mode,
    player_path: isInternal ? '' : activePath,
    mpv_path: mpvPath,
    player_args: isInternal ? '' : document.getElementById('playerArgs2').value,
    theme: document.getElementById('themeSelect').value,
    language: document.getElementById('languageSelect').value,
    prefer_quality: parseInt(document.getElementById('preferQuality').value),
    prefer_codec: document.getElementById('preferCodec').value,
    allow_akam: document.getElementById('allowAkam').checked,
    auto_play: document.getElementById('autoPlay').checked,
    volume: parseFloat(document.getElementById('volumeSlider').value),
    hwdec: document.getElementById('hwdecSelect').value,
    vo_renderer: document.getElementById('voRendererSelect').value
  };
}

async function saveSettings() {
  const cfg = collectSettingsFromUI();
  try {
    await mygo.call('SettingsService.SaveConfig', cfg);
    state.config = cfg;
    applySettingsToUI(cfg);
    showToast(i18n.t('toast.settings_saved'), 'success');
  } catch (e) {
    showToast('儲存失敗: ' + e.message, 'error');
  }
}

async function resetSettings() {
  if (confirm(i18n.t('dialog.confirm') + ' 重置所有設定？')) {
    try {
      await mygo.call('SettingsService.ResetConfig');
      await loadSettings();
      showToast('設定已重置', 'success');
    } catch (e) {
      showToast('重置失敗: ' + e.message, 'error');
    }
  }
}

async function validatePaths() {
  const cfg = collectSettingsFromUI();
  try {
    const result = await mygo.call('SettingsService.ValidateSettingsPaths', cfg);
    let html = '<div style="display:flex;flex-direction:column;gap:12px;">';
    for (const [key, val] of Object.entries(result)) {
      const icon = val.valid ? '<svg class="toast-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="20 6 9 17 4 12"/></svg>' : '<svg class="toast-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><line x1="15" y1="9" x2="9" y2="15"/><line x1="9" y1="9" x2="15" y2="15"/></svg>';
      html += `<div style="display:flex;align-items:center;gap:12px;padding:12px;background:var(--bg-tertiary);border-radius:8px;">${icon}<div><strong>${key === 'player' ? '播放器' : '下載資料夾'}</strong><br><small style="color:var(--fg-muted)">${val.message}</small></div></div>`;
    }
    html += '</div>';
    document.getElementById('validateContent').innerHTML = html;
    showModal('validateModal');
  } catch (e) {
    showToast('驗證失敗: ' + e.message, 'error');
  }
}

// Hot searches (removed - not used)

// Tabs
function switchTab(tab) {
  state.currentTab = tab;
  document.querySelectorAll('.tab').forEach(t => {
    t.classList.toggle('active', t.dataset.tab === tab);
    t.setAttribute('aria-selected', t.dataset.tab === tab);
  });
  document.querySelectorAll('.section').forEach(s => {
    s.classList.toggle('active', s.id === tab + 'Section');
  });
  if (tab === 'history') loadHistory();
  if (tab === 'subscriptions') loadSubscriptions();
  if (tab === 'settings') loadSettings();
  saveSession();
}

function updateTabCounts() {
  document.getElementById('searchCount').textContent = state.videos.length;
  document.getElementById('historyCount').textContent = state.history.length;
  document.getElementById('subCount').textContent = state.subscriptions.length;
}

// Session persistence: remember the last-shown video list (search results or a
// UP channel) so the app restores it after a restart. Saved (fire-and-forget)
// whenever that list changes; restored on startup.
function saveSession() {
  const s = {
    view: state.view === 'up' ? 'up' : 'search',
    tab: state.currentTab,
    keyword: state.lastKeyword || '',
    page: state.searchPage || 1,
    up_mid: Number(state.upMid) || 0,
    up_page: state.upPage || 1,
    up_origin: state.upOrigin || 'search',
  };
  mygo.call('SessionService.SaveSession', s).catch(() => {});
}

function restoreCachedResults() {
  try {
    const raw = localStorage.getItem('biligo_last_results');
    if (!raw) return false;
    const cached = JSON.parse(raw);
    if (!cached || !Array.isArray(cached.videos) || !cached.videos.length) return false;
    state.videos = cached.videos;
    state.lastKeyword = cached.keyword || state.lastKeyword;
    state.searchPage = cached.page || state.searchPage;
    state.searchTotalPages = cached.total_pages || 1;
    renderVideoGrid('searchGrid', state.videos);
    renderSearchPager(state.searchPage, state.searchTotalPages, cached.total || 0);
    updatePageIndicator(state.searchPage, state.searchTotalPages, cached.total || 0);
    setSearchKeywordLabel(state.lastKeyword);
    updateTabCounts();
    return true;
  } catch (e) {
    return false;
  }
}

async function restoreSession() {
  let s;
  try { s = await mygo.call('SessionService.GetSession'); } catch (e) { return; }
  if (!s || !s.view) return;
  if (s.view === 'up' && Number(s.up_mid)) {
    // The UP channel view lives inside the search section. Keep the search
    // params so "back" can restore the previous result list after a restart.
    state.view = 'up';
    state.upMid = Number(s.up_mid);
    state.upOrigin = s.up_origin || 'search';
    state.lastKeyword = s.keyword || state.lastKeyword;
    state.searchPage = s.page || state.searchPage;
    switchTab('search');
    restoreCachedResults();
    openUPChannel(Number(s.up_mid), s.up_page || 1, s.up_origin || 'search');
  } else if (s.view === 'search' && s.keyword) {
    switchTab('search');
    doSearch(s.keyword, s.page || 1);
  } else if (s.tab === 'subscriptions') {
    switchTab('subscriptions');
  } else if (s.tab === 'history') {
    switchTab('history');
  }
}

// Playback speed steps (module scope so playVideo can reset on a new video).
const SPEED_STEPS = [0.5, 0.6, 0.8, 1, 1.25, 1.5, 1.75, 2];
let speedIdx = SPEED_STEPS.indexOf(1);

// Player
function playVideo(video) {
  state.player.currentVideo = video;
  const bvid = video.bvid || video.url || '';
  const aid = video.aid || 0;
  // A result with neither bvid nor aid can't be resolved to a stream.
  if (!bvid && !aid) {
    state.player.isOpen = false;
    showToast('影片資訊不完整（缺少 bvid/aid），無法播放', 'error');
    return;
  }
  state.player.isOpen = true;
  document.getElementById('playerTitle').textContent = video.title;

  // New video: reset the playback speed to 1.0x (display + internal mpv, which
  // otherwise keeps the previous video's rate on the reused handle).
  speedIdx = SPEED_STEPS.indexOf(1);
  document.getElementById('speedText').textContent = '1.0x';
  mygo.call('PlayerService.SetSpeed', 1.0).catch(() => {});
  // Start every video audible with the saved volume (old configs had 0).
  const savedVolume = (state.config && state.config.volume) || 100;
  state.player.volume = savedVolume;
  state.player.muted = false;
  mygo.call('PlayerService.SetVolume', savedVolume).catch(() => {});

  // Authoritative playback mode: the saved config (synced at startup), so the
  // JS never assumes the stale select default. Fall back to the select.
  const mode = (state.config && state.config.playback_mode) ||
    document.getElementById('playbackMode').value || 'internal';
  const isExternal = mode !== 'internal';
  if (isExternal) {
    // External player (mpv): launch it directly. Do NOT bring up the internal
    // overlay or poll the internal player status — that was the redundant
    // "internal player starts first" behavior.
    mygo.call('PlayerService.Play', bvid, aid, video.cid || 0, video.page || 1)
      .then(() => {
        recordWatch(video);
        showToast('已啟動外部播放器（' + mode + '）', 'success');
      })
      .catch(e => showToast('外部播放器啟動失敗: ' + e.message, 'error'));
    return;
  }

  document.getElementById('playerOverlay').classList.add('show');
  document.body.style.overflow = 'hidden';

  mygo.call('PlayerService.Play', bvid, aid, video.cid || 0, video.page || 1)
    .then(() => recordWatch(video))
    .catch(e => {
      showToast('播放失敗: ' + e.message, 'error');
      closePlayer();
    });

  startPlayerProgress();
  startControlsAutohide();
}

// Record a watch-history entry (capped at 60, FIFO — enforced in storage).
function recordWatch(video) {
  if (!video) return;
  const item = {
    bvid: video.bvid || video.url || '',
    cid: video.cid || 0,
    title: cleanTitle(video.title || ''),
    cover: video.cover || '',
    up_name: video.up_name || '',
    up_mid: Number(video.up_mid) || 0,
    progress: 0,
    duration: parseDurationSeconds(video.duration) || 0,
    page: video.page || 1,
    total_pages: video.total_pages || 1,
  };
  if (!item.bvid) return;
  mygo.call('HistoryService.AddWatchHistory', item).then(() => {
    updateTabCounts();
  }).catch(() => {});
}

function parseDurationSeconds(str) {
  if (!str) return 0;
  const parts = String(str).split(':').map(x => parseInt(x, 10) || 0);
  if (parts.length === 1) return parts[0];
  if (parts.length === 2) return parts[0] * 60 + parts[1];
  return parts[0] * 3600 + parts[1] * 60 + (parts[2] || 0);
}

function closePlayer() {
  state.player.isOpen = false;
  state.player.fullscreen = false;
  const fsBtn = document.getElementById('playerFullscreenBtn');
  fsBtn.classList.remove('active');
  fsBtn.setAttribute('aria-label', '全螢幕');
  clearControlsAutohide();
  const ov = document.getElementById('playerOverlay');
  ov.classList.remove('show', 'controls-hidden');
  document.body.style.overflow = '';
  mygo.call('PlayerService.Stop').catch(() => {});
  stopPlayerProgress();
}
// Exposed so the native mpv window can forward ESC via Go -> Page.Eval.
window.closePlayer = closePlayer;

let progressInterval = null;
function startPlayerProgress() {
  stopPlayerProgress();
  progressInterval = setInterval(async () => {
    try {
      const status = await mygo.call('PlayerService.GetStatus');
      updatePlayerUI(status);
    } catch (e) {}
  }, 500);
}

function stopPlayerProgress() {
  if (progressInterval) { clearInterval(progressInterval); progressInterval = null; }
}

// Report the #playerVideo region (as fractions of the viewport) to Go, so the
// embedded native mpv window aligns to it — and the follow-loop keeps it
// tracking the app as it moves/resizes.
function reportVideoArea() {
  const el = document.getElementById('playerVideo');
  if (!el) return;
  const r = el.getBoundingClientRect();
  const iw = window.innerWidth || 1;
  const ih = window.innerHeight || 1;
  mygo.call('PlayerService.EmbedVideoArea', r.left / iw, r.top / ih, r.width / iw, r.height / ih).catch(() => {});
}

// Keep the reported fractions fresh when the window is resized (the Go side
// multiplies them by the CURRENT client size on every follow-loop tick).
window.addEventListener('resize', () => {
  if (state.player.isOpen) requestAnimationFrame(reportVideoArea);
});

// After ~4.5s of no interaction, slide the player banners away (top up,
// bottom down) so the video is the focus. Any mouse/touch/key pokes bring
// them back and restart the timer.
let controlsIdleTimer = null;
function startControlsAutohide() {
  clearControlsAutohide();
  const ov = document.getElementById('playerOverlay');
  if (!ov) return;
  ov.classList.remove('controls-hidden');
  requestAnimationFrame(reportVideoArea);
  controlsIdleTimer = setTimeout(() => ov.classList.add('controls-hidden'), 6000);
}
function clearControlsAutohide() {
  if (controlsIdleTimer) { clearTimeout(controlsIdleTimer); controlsIdleTimer = null; }
}
function pokeControls() {
  const ov = document.getElementById('playerOverlay');
  if (!ov) return;
  if (ov.classList.contains('controls-hidden')) ov.classList.remove('controls-hidden');
  clearControlsAutohide();
  controlsIdleTimer = setTimeout(() => ov.classList.add('controls-hidden'), 6000);
}

function updatePlayerUI(status) {
  state.player.paused = status.pause;
  state.player.position = status.position || 0;
  state.player.duration = status.duration || 0;
  state.player.volume = status.volume || 100;

  const playPauseBtn = document.getElementById('playerPlayPauseBtn');
  playPauseBtn.querySelector('.play-icon').style.display = status.pause ? 'block' : 'none';
  playPauseBtn.querySelector('.pause-icon').style.display = status.pause ? 'none' : 'block';

  const progress = state.player.duration > 0 ? (state.player.position / state.player.duration * 100) : 0;
  document.getElementById('playerProgressFill').style.width = progress + '%';
  document.getElementById('playerTimeDisplay').textContent = formatDuration(state.player.position) + ' / ' + formatDuration(state.player.duration);

  const muteBtn = document.getElementById('playerMuteBtn');
  muteBtn.querySelector('.volume-high').style.display = state.player.muted || state.player.volume === 0 ? 'none' : 'block';
  muteBtn.querySelector('.volume-low').style.display = (!state.player.muted && state.player.volume > 0 && state.player.volume < 50) ? 'block' : 'none';
  muteBtn.querySelector('.volume-muted').style.display = (state.player.muted || state.player.volume === 0) ? 'block' : 'none';
  document.getElementById('playerVolumeSlider').value = state.player.volume;
}

function formatDuration(sec) {
  if (!sec || sec < 0) return '00:00';
  const m = Math.floor(sec / 60);
  const s = Math.floor(sec % 60);
  return `${m.toString().padStart(2, '0')}:${s.toString().padStart(2, '0')}`;
}

function formatTime(date) {
  const d = new Date(date);
  const now = new Date();
  const diff = now - d;
  if (diff < 60000) return '剛剛';
  if (diff < 3600000) return `${Math.floor(diff / 60000)} 分鐘前`;
  if (diff < 86400000) return `${Math.floor(diff / 3600000)} 小時前`;
  return d.toLocaleDateString();
}

// Event listeners
document.addEventListener('DOMContentLoaded', async () => {
  console.log('=== BiliGo JS START ===');
  // Load theme CSS
  console.log('Loading theme CSS...');
  await mygo.call('ThemeService.GetThemeCSS', 'dark').then(css => {
    console.log('Theme CSS loaded');
    document.getElementById('theme-style').textContent = css;
  });

  // Initialize i18n
  console.log('Loading config...');
  const cfg = await mygo.call('SettingsService.GetConfig');
  console.log('Config loaded:', cfg);
  state.config = cfg;
  applySettingsToUI(cfg);
  await i18n.init(cfg.language || 'zh-TW');
  console.log('i18n initialized');

  // Restore the last-shown video list (search results or a UP channel).
  restoreSession();

  // Surface which binary is actually running (stale builds look identical).
  mygo.call('SearchService.BuildID').then(id => {
    console.log('BiliGo build:', id);
    showToast(`BiliGo ${id} 已啟動`, 'info');
  }).catch(() => {});

  // Search - with debug logging
  console.log('DEBUG: Script executing, about to check DOM');
  setTimeout(() => {
    console.log('DEBUG: searchBtn exists?', !!document.getElementById('searchBtn'));
    console.log('DEBUG: searchInput exists?', !!document.getElementById('searchInput'));
    console.log('DEBUG: body.innerHTML length:', document.body.innerHTML.length);
    console.log('DEBUG: all IDs:', Array.from(document.querySelectorAll('[id]')).map(e => e.id));
    console.log('DEBUG: document.readyState:', document.readyState);
    console.log('DEBUG: location.href:', location.href);
  }, 1000);
  
  const searchBtn = document.getElementById('searchBtn');
  const searchInput = document.getElementById('searchInput');
  if (searchBtn) {
    searchBtn.addEventListener('click', () => {
      console.log('DEBUG: searchBtn clicked');
      doSearch(searchInput?.value || '');
    });
  } else {
    console.error('DEBUG: searchBtn NOT FOUND');
  }
  if (searchInput) {
    searchInput.addEventListener('keydown', e => {
      if (e.key === 'Enter') doSearch(e.target.value);
    });
  } else {
    console.error('DEBUG: searchInput NOT FOUND');
  }
  
  // (auto-trigger search test removed)

  // Pager + UP channel + keyword dropdown bindings
  bindSearchPager();
  bindUPChannel();
  bindKwDropdown();

  // Tabs
  document.querySelectorAll('.tab').forEach(tab => {
    tab.addEventListener('click', () => switchTab(tab.dataset.tab));
  });

  // Theme
  document.getElementById('themeBtn').addEventListener('click', toggleTheme);

  // Settings
  document.getElementById('settingsBtn').addEventListener('click', () => switchTab('settings'));
  document.getElementById('loginBtn').addEventListener('click', () => {
    switchTab('settings');
    const row = document.getElementById('loginStatusRow');
    if (row) row.scrollIntoView({ behavior: 'smooth', block: 'center' });
  });
  document.getElementById('playbackMode').addEventListener('change', e => {
    const isExternal = e.target.value !== 'internal';
    toggleExternalPlayerRows(!isExternal);
  });
  document.getElementById('saveSettingsBtn').addEventListener('click', saveSettings);
  document.getElementById('resetSettingsBtn').addEventListener('click', resetSettings);
  document.getElementById('validatePathsBtn').addEventListener('click', validatePaths);

  // Browse buttons (native folder/file pickers)
  document.getElementById('browseMpvBtn').addEventListener('click', async () => {
    try {
      const file = await mygo.call('SettingsService.BrowseFile', '選擇 mpv 程式');
      if (file) document.getElementById('mpvPath').value = file;
    } catch (e) {
      showToast('瀏覽失敗: ' + e.message, 'error');
    }
  });
  document.getElementById('closeValidateBtn').addEventListener('click', () => hideModal('validateModal'));
  document.getElementById('closeValidateModal').addEventListener('click', () => hideModal('validateModal'));
  document.getElementById('volumeSlider').addEventListener('input', e => {
    document.getElementById('volumeValue').textContent = e.target.value + '%';
  });

  // Language
  document.getElementById('languageSelect').addEventListener('change', async e => {
    await i18n.init(e.target.value);
    saveSettings();
  });

  // Theme select
  document.getElementById('themeSelect').addEventListener('change', async e => {
    applyTheme(e.target.value);
    saveSettings();
  });

  // Add subscription
  document.getElementById('addSubBtn').addEventListener('click', () => showModal('addSubModal'));
  document.getElementById('closeAddSubModal').addEventListener('click', () => hideModal('addSubModal'));
  document.getElementById('cancelAddSub').addEventListener('click', () => hideModal('addSubModal'));
  document.getElementById('confirmAddSub').addEventListener('click', async () => {
    const input = document.getElementById('subInput').value.trim();
    if (!input) return;
    let mid = null;
    if (/^\d+$/.test(input)) mid = parseInt(input);
    else if (input.includes('bilibili.com')) {
      const m = input.match(/\/(\d+)/);
      if (m) mid = parseInt(m[1]);
    }
    if (!mid) {
      showToast('請輸入有效的 UID 或主頁連結', 'warning');
      return;
    }
    try {
      await mygo.call('SubscriptionService.AddSubscription', mid);
      hideModal('addSubModal');
      document.getElementById('subInput').value = '';
      loadSubscriptions();
      showToast(i18n.t('toast.added_subscription'), 'success');
    } catch (e) {
      showToast('新增失敗: ' + e.message, 'error');
    }
  });

  // Sync all subscriptions
  document.getElementById('syncAllSubBtn').addEventListener('click', async () => {
    const btn = document.getElementById('syncAllSubBtn');
    btn.disabled = true;
    btn.textContent = '同步中...';
    try {
      const result = await mygo.call('SubscriptionService.SyncAllSubscriptions');
      let total = 0;
      for (const v of Object.values(result)) total += v.length;
      showToast(`全部同步完成，共 ${total} 個新影片`, 'success');
    } catch (e) {
      showToast('同步失敗: ' + e.message, 'error');
    }
    btn.disabled = false;
    btn.textContent = i18n.t('subscriptions.sync_all');
    loadSubscriptions();
  });

  // Clear history
  document.getElementById('clearHistoryBtn').addEventListener('click', async () => {
    if (confirm(i18n.t('dialog.confirm') + ' 清空所有觀看歷史？')) {
      try {
        await mygo.call('HistoryService.ClearWatchHistory');
        loadHistory();
        showToast(i18n.t('toast.cleared_history'), 'success');
      } catch (e) {
        showToast('清空失敗: ' + e.message, 'error');
      }
    }
  });

  // View mode
  document.getElementById('gridViewBtn').addEventListener('click', () => {
    document.getElementById('gridViewBtn').classList.add('active');
    document.getElementById('listViewBtn').classList.remove('active');
  });
  document.getElementById('listViewBtn').addEventListener('click', () => {
    document.getElementById('listViewBtn').classList.add('active');
    document.getElementById('gridViewBtn').classList.remove('active');
  });

  // Player controls
  document.getElementById('playerCloseBtn').addEventListener('click', closePlayer);
  // Any activity over the overlay brings the (auto-hidden) banners back and
  // restarts the 4.5s auto-hide timer.
  const playerOverlay = document.getElementById('playerOverlay');
  ['mousemove', 'touchstart', 'keydown'].forEach(evt =>
    playerOverlay.addEventListener(evt, pokeControls, { passive: true }));
  // The back arrow (返回來源頁) returns to the source view (the video list),
  // i.e. closes the player — same as the close button.
  document.getElementById('playerOriginBtn').addEventListener('click', closePlayer);
  document.getElementById('playerPlayPauseBtn').addEventListener('click', async () => {
    if (state.player.paused) await mygo.call('PlayerService.Resume');
    else await mygo.call('PlayerService.Pause');
  });
  document.getElementById('playerRewindBtn').addEventListener('click', async () => {
    await mygo.call('PlayerService.Seek', -10);
  });
  document.getElementById('playerForwardBtn').addEventListener('click', async () => {
    await mygo.call('PlayerService.Seek', 10);
  });
  document.getElementById('playerMuteBtn').addEventListener('click', async () => {
    state.player.muted = !state.player.muted;
    await mygo.call('PlayerService.SetVolume', state.player.muted ? 0 : state.player.volume);
  });
  document.getElementById('playerVolumeSlider').addEventListener('input', e => {
    state.player.volume = parseFloat(e.target.value);
    state.player.muted = state.player.volume === 0;
    mygo.call('PlayerService.SetVolume', state.player.volume);
  });
  document.getElementById('playerProgress').addEventListener('click', e => {
    const progress = document.getElementById('playerProgress');
    const rect = progress.getBoundingClientRect();
    const percent = (e.clientX - rect.left) / rect.width;
    const seekTime = percent * state.player.duration;
    mygo.call('PlayerService.Seek', seekTime - state.player.position);
  });

  // Playback speed: cycle 0.5 → 2.0x on each click.
  document.getElementById('playerSpeedBtn').addEventListener('click', async () => {
    speedIdx = (speedIdx + 1) % SPEED_STEPS.length;
    const rate = SPEED_STEPS[speedIdx];
    state.player.speed = rate;
    document.getElementById('speedText').textContent = rate + 'x';
    await mygo.call('PlayerService.SetSpeed', rate).catch(() => {});
  });

  // Audio delay: range -5..+5 seconds, step 0.1s (100ms). Updates mpv's audio-delay property.
  const audioDelaySlider = document.getElementById('audioDelaySlider');
  const audioDelayLabel = document.getElementById('audioDelayLabel');
  audioDelaySlider.addEventListener('input', e => {
    const delay = parseFloat(e.target.value);
    audioDelayLabel.textContent = '音頻延遲: ' + Math.round(delay * 1000) + 'ms';
    mygo.call('PlayerService.SetAudioDelay', delay).catch(() => {});
  });

  // Previous / next video in the current list.
  function playPrevNext(delta) {
    const cur = state.player.currentVideo;
    const list = window.__currentVideoList || [];
    if (!cur || !list.length) return;
    const id = cur.bvid || cur.url;
    const idx = list.findIndex(v => (v.bvid || v.url) === id);
    if (idx < 0) return;
    const ni = idx + delta;
    if (ni < 0 || ni >= list.length) return;
    playVideo(list[ni]);
  }
  document.getElementById('playerPrevBtn').addEventListener('click', () => playPrevNext(-1));
  document.getElementById('playerNextBtn').addEventListener('click', () => playPrevNext(1));

  // Fullscreen: the native mpv window covers the ENTIRE screen (taskbar
  // included); the app's own overlay controls are hidden behind it until
  // exited. Toggle back with the button, the F key, or ESC.
  document.getElementById('playerFullscreenBtn').addEventListener('click', () => {
    mygo.call('PlayerService.ToggleFullscreen').then(fs => {
      state.player.fullscreen = !!fs;
      const btn = document.getElementById('playerFullscreenBtn');
      btn.classList.toggle('active', !!fs);
      btn.setAttribute('aria-label', fs ? '退出全螢幕' : '全螢幕');
      btn.setAttribute('title', fs ? '退出全螢幕' : '全螢幕');
      pokeControls();
    }).catch(() => {});
  });

  // PiP
  document.getElementById('playerPipBtn').addEventListener('click', async () => {
    try {
      const videoEl = document.querySelector('#playerVideo video');
      if (videoEl) {
        if (document.pictureInPictureElement) {
          await document.exitPictureInPicture();
        } else {
          await videoEl.requestPictureInPicture();
        }
      }
    } catch (e) {
      showToast('畫中畫不支援', 'warning');
    }
  });

  // Close modals on overlay click
  document.querySelectorAll('.modal-overlay').forEach(overlay => {
    overlay.addEventListener('click', e => {
      if (e.target === overlay) overlay.classList.remove('show');
    });
  });

  // Keyboard shortcuts
  document.addEventListener('keydown', e => {
    if (e.key === 'Escape') {
      document.querySelectorAll('.modal-overlay.show').forEach(m => m.classList.remove('show'));
      if (state.player.isOpen) {
        // ESC always closes the internal player and returns to the film list
        // (fullscreen included) — one press is enough.
        e.preventDefault();
        closePlayer();
        return;
      }
    }
    if (state.player.isOpen && !e.target.matches('input, select')) {
      switch (e.key) {
        case ' ': e.preventDefault(); document.getElementById('playerPlayPauseBtn').click(); break;
        case 'ArrowLeft': e.preventDefault(); mygo.call('PlayerService.Seek', -10); break;
        case 'ArrowRight': e.preventDefault(); mygo.call('PlayerService.Seek', 10); break;
        case 'ArrowUp': e.preventDefault(); mygo.call('PlayerService.SetVolume', Math.min(100, state.player.volume + 5)); break;
        case 'ArrowDown': e.preventDefault(); mygo.call('PlayerService.SetVolume', Math.max(0, state.player.volume - 5)); break;
        case 'm': e.preventDefault(); document.getElementById('playerMuteBtn').click(); break;
        case 'f': e.preventDefault(); document.getElementById('playerFullscreenBtn').click(); break;
      }
    }
  });

  // Lifecycle
  mygo.call('LifecycleService.OnShown').catch(() => {});
  window.addEventListener('beforeunload', () => {
    mygo.call('LifecycleService.OnClosing').catch(() => {});
  });

  // QR Code Login
  let qrPollTimer = null;
  let currentQrcodeKey = null;

  function applyHeaderAccount(username, face, loggedIn) {
    const btn = document.getElementById('loginBtn');
    const svg = btn ? btn.querySelector('svg') : null;
    const img = document.getElementById('headerLoginAvatar');
    const label = document.getElementById('headerLoginText');
    const dot = document.getElementById('headerLoginDot');
    if (loggedIn) {
      if (img && face) {
        img.src = face;
        img.style.display = 'block';
        if (svg) svg.style.display = 'none';
        if (btn) btn.classList.add('has-avatar');
      } else {
        if (img) img.style.display = 'none';
        if (svg) svg.style.display = '';
        if (btn) btn.classList.remove('has-avatar');
      }
      if (label) label.textContent = username || '帳號';
      if (dot) dot.className = 'header-login-dot online';
      if (btn) btn.title = username ? username + '（B站已登入）' : '帳號已登入';
    } else {
      if (btn) btn.classList.remove('has-avatar');
      if (img) { img.style.display = 'none'; img.removeAttribute('src'); }
      if (svg) svg.style.display = '';
      if (label) label.textContent = i18n.t('login');
      if (dot) dot.className = 'header-login-dot offline';
      if (btn) btn.title = '帳號登入 / 匯入 Cookies';
    }
  }

  async function updateLoginStatus() {
    try {
      const status = await mygo.call('LoginService.GetCookieStatus');
      const icon = document.getElementById('loginStatusIcon');
      const text = document.getElementById('loginStatusText');
      const qrRow = document.getElementById('qrLoginRow');
      const logoutRow = document.getElementById('logoutRow');
      if (status.is_logged_in) {
        icon.className = 'status-indicator online';
        text.textContent = '已登入';
        qrRow.style.display = 'none';
        document.getElementById('cookiesFileRow').style.display = 'none';
        logoutRow.style.display = 'flex';
        // Live check: show the real B站 avatar + nickname in the header.
        try {
          const r = await mygo.call('LoginService.VerifyAccount');
          if (r && r.is_logged_in && !r.need_relogin) {
            applyHeaderAccount(r.username, r.face, true);
            text.textContent = '已登入：' + (r.username || 'B站帳號');
            return;
          }
          if (r && r.need_relogin) {
            applyHeaderAccount('', '', false);
            text.textContent = r.message || i18n.t('toast.session_expired');
            showToast(i18n.t('toast.session_expired'), 'warning');
            return;
          }
        } catch (e) {}
        applyHeaderAccount('', '', true);
      } else {
        icon.className = 'status-indicator offline';
        text.textContent = '未登入（部分功能需要登入）';
        qrRow.style.display = 'flex';
        document.getElementById('cookiesFileRow').style.display = 'flex';
        logoutRow.style.display = 'none';
        applyHeaderAccount('', '', false);
      }
    } catch (e) {
      console.error('Login status check failed:', e);
    }
  }

  // Local QR code renderer (qrcode-generator UMD global from vendor/qrcode.min.js).
  // Renders a crisp data-URL image locally — no external service, no blurriness.
  function generateQrCode(text, sizePx) {
    if (typeof qrcode === 'function') {
      const qr = qrcode(0, 'L');
      qr.addData(text);
      qr.make();
      const cell = Math.max(2, Math.floor(sizePx / (qr.getModuleCount() + 4)));
      return qr.createSvgTag({ cellSize: cell, margin: 4, scalable: true });
    }
    // Fallback: external QR image service
    console.log('qrcode global not found, using external service');
    return 'https://api.qrserver.com/v1/create-qr-code/?size=' + sizePx + 'x' + sizePx + '&data=' + encodeURIComponent(text);
  }

  document.getElementById('generateQRBtn').addEventListener('click', async () => {
      try {
      const qr = await mygo.call('LoginService.GetQRCode');
      currentQrcodeKey = qr.qrcode_key;
      // Render QR locally (vendor/qrcode.min.js) for a clear, scannable SVG
      document.getElementById('qrCodeHolder').innerHTML = generateQrCode(qr.url, 260);
      document.getElementById('qrCodeHint').textContent = '請使用哔哩哔哩 APP 掃描';
      document.getElementById('qrCodeContainer').style.display = 'flex';
      document.getElementById('generateQRBtn').disabled = true;

      // Poll every 2 seconds
      qrPollTimer = setInterval(async () => {
        try {
          const cookies = await mygo.call('LoginService.PollQRCode', currentQrcodeKey);
          // Success
          clearInterval(qrPollTimer);
          qrPollTimer = null;
          document.getElementById('qrCodeContainer').style.display = 'none';
          document.getElementById('generateQRBtn').disabled = false;
          showToast('登入成功！', 'success');
          updateLoginStatus();
        } catch (e) {
          const msg = e.message || '';
          if (msg.includes('expired')) {
            clearInterval(qrPollTimer);
            qrPollTimer = null;
            document.getElementById('qrCodeHint').textContent = '二維碼已過期，請重新生成';
            document.getElementById('generateQRBtn').disabled = false;
          } else if (msg.includes('scanned')) {
            document.getElementById('qrCodeHint').textContent = '已掃描，請在手機上確認登入';
          } else if (msg.includes('waiting for scan')) {
            document.getElementById('qrCodeHint').textContent = '等待掃描中...';
          }
        }
      }, 2000);
    } catch (e) {
      showToast('生成二維碼失敗: ' + e.message, 'error');
    }
  });

  document.getElementById('cancelQRBtn').addEventListener('click', () => {
    if (qrPollTimer) { clearInterval(qrPollTimer); qrPollTimer = null; }
    document.getElementById('qrCodeContainer').style.display = 'none';
    document.getElementById('generateQRBtn').disabled = false;
  });

  // Import cookies.txt (Netscape format from yt-dlp / browser export)
  document.getElementById('importCookiesBtn').addEventListener('click', async () => {
    try {
      const file = await mygo.call('SettingsService.BrowseFile', '選擇 cookies.txt');
      if (!file) return;
      const result = await mygo.call('LoginService.ImportCookiesFile', file);
      if (result.sessdata) {
        showToast(`匯入成功！SESSDATA ✓ bili_jct ${result.bili_jct ? '✓' : '✗'} DedeUserID ${result.dedeuserid ? '✓' : '✗'}`, 'success');
        updateLoginStatus();
      } else {
        showToast('匯入失敗：檔案中找不到 SESSDATA', 'error');
      }
    } catch (e) {
      showToast('匯入失敗: ' + e.message, 'error');
    }
  });

  document.getElementById('logoutBtn').addEventListener('click', async () => {
    if (confirm('確定要登出嗎？')) {
      try {
        await mygo.call('LoginService.ClearCookies');
        showToast('已登出', 'success');
        updateLoginStatus();
      } catch (e) {
        showToast('登出失敗: ' + e.message, 'error');
      }
    }
  });

  // Verify the saved cookies against B站 (live check, not just local fields).
  document.getElementById('verifyAccountBtn').addEventListener('click', async () => {
    const btn = document.getElementById('verifyAccountBtn');
    const icon = document.getElementById('loginStatusIcon');
    const text = document.getElementById('loginStatusText');
    btn.disabled = true;
    try {
      const r = await mygo.call('LoginService.VerifyAccount');
      if (!r.verified) {
        showToast(i18n.t('error.api'), 'error');
      } else if (r.need_relogin) {
        icon.className = 'status-indicator offline';
        applyHeaderAccount('', '', false);
        text.textContent = r.message || i18n.t('toast.session_expired');
        showToast(text.textContent, 'warning');
      } else if (r.is_logged_in) {
        icon.className = 'status-indicator online';
        applyHeaderAccount(r.username, r.face, true);
        text.textContent = (r.username ? r.username + ' · ' : '') + i18n.t('toast.account_valid');
        showToast(i18n.t('toast.account_valid'), 'success');
      } else {
        icon.className = 'status-indicator offline';
        applyHeaderAccount('', '', false);
        text.textContent = r.message || i18n.t('toast.account_invalid');
        showToast(i18n.t('toast.account_invalid'), 'warning');
      }
    } catch (e) {
      showToast('驗證失敗: ' + (e.message || String(e)), 'error');
    } finally {
      btn.disabled = false;
    }
  });

  updateLoginStatus();
});

function saveConfig(cfg) {
  mygo.call('SettingsService.SaveConfig', cfg).catch(() => {});
}