'use strict';

const $ = id => document.getElementById(id);
const api = window.go?.main?.App;
const words = {
  folder: ['폴더 열기', 'Open folder'],
  url: ['osu!Collector URL 또는 컬렉션 ID 입력', 'Enter an osu!Collector URL or collection ID'],
  load: ['컬렉션 불러오기', 'Load collection'],
  output: ['다운로드 폴더', 'Download folder'],
  mirror: ['다운로드 미러', 'Download mirror'],
  interval: ['요청 간격 (초)', 'Interval (seconds)'],
  intervalHelp: ['2~3,600초 사이로 설정하세요. 서버 제한에 따라 더 길어질 수 있습니다.', 'Minimum time between requests, 2–3,600 seconds. The server may require a longer wait.'],
  skip: ['설치된 맵 제외', 'Skip installed'],
  skipHelp: ['osu!stable에 설치된 난이도를 건너뜁니다.', 'Skip difficulties already installed in osu!stable.'],
  noVideo: ['영상 제외', 'No video'],
  videoHelp: ['배경 영상을 뺀 .no-video.osz 파일을 별도로 저장합니다.', 'Save a separate .no-video.osz file without background videos.'],
  songs: ['osu! 또는 Songs 폴더 선택', 'Choose your osu! or Songs folder'],
  chooseSongs: ['Songs 폴더 선택', 'Choose osu! Songs folder'],
  chooseOutput: ['다운로드 폴더 선택', 'Choose download folder'],
  export: ['ID 내보내기', 'Export IDs…'],
  exportHelp: ['마지막으로 확인한 모든 설치 비트맵 ID를 저장합니다.', 'Save all installed IDs from the last scan.'],
  exported: ['설치된 비트맵 ID {0}개를 저장했습니다.', 'Exported {0} installed beatmap IDs.'],
  title: ['비트맵 세트', 'Beatmap sets'],
  empty: ['컬렉션을 불러오세요', 'Load a collection'],
  description: ['위에 URL이나 ID를 입력하면 다운로드할 세트가 여기에 표시됩니다.', 'Enter a URL or ID above to preview the beatmap sets.'],
  nothing: ['다운로드할 세트가 없습니다', 'Nothing to download'],
  allInstalled: ['모든 비트맵이 이미 설치되어 있습니다.', 'All available beatmaps are already installed.'],
  noMaps: ['이 컬렉션에 다운로드할 수 있는 비트맵이 없습니다.', 'This collection has no available beatmaps.'],
  search: ['ID 또는 상태 검색', 'Search by ID or status'],
  noResults: ['검색 결과가 없습니다.', 'No matching sets.'],
  set: ['세트 ID', 'Set ID'],
  openSet: ['기본 브라우저에서 osu! 비트맵 세트 {0} 열기', 'Open osu! beatmap set {0} in your default browser'],
  difficulties: ['난이도 수', 'Difficulties'],
  ids: ['비트맵 ID', 'Beatmap IDs'],
  status: ['상태', 'Status'],
  pending: ['대기 중', 'Queued'],
  active: ['진행 중', 'In progress'],
  downloaded: ['저장됨', 'Saved'],
  cached: ['기존 파일', 'Existing'],
  failed: ['실패', 'Failed'],
  ready: ['준비 완료', 'Ready'],
  details: ['오류 상세', 'Error details'],
  error: ['오류 · {0}', 'Error · {0}'],
  open: ['완료 후 osu!에서 열기', 'Open in osu! when done'],
  openHelp: ['기존 파일을 포함해 이번 작업에서 검증된 .osz만 엽니다.', 'Open all verified .osz files for this job, including existing files.'],
  stop: ['중지', 'Stop'],
  download: ['전체 다운로드', 'Download all'],
  resume: ['이어받기', 'Resume'],
  verify: ['다시 검증', 'Verify again'],
  close: ['닫기', 'Close'],
  loading: ['컬렉션을 불러오는 중…', 'Loading collection…'],
  preparing: ['다운로드 준비 중…', 'Preparing download…'],
  opening: ['검증된 파일을 여는 중…', 'Opening verified files…'],
  downloading: ['세트 {0} 처리 중…', 'Processing set {0}…'],
  scanning: ['Songs 폴더 검사 중 · 파일 {0}개 확인', 'Scanning Songs… {0} files checked'],
  waiting: ['다음 요청까지 {0}초', 'Next request in {0} s'],
  estimating: ['남은 시간 계산 중…', 'Estimating time left…'],
  eta: ['약 {0} 남음', 'About {0} left'],
  stopping: ['작업을 중지하는 중…', 'Stopping…'],
  stopped: ['중지했습니다. 이어받을 때 기존 파일을 다시 검증합니다.', 'Stopped. Existing files will be verified when you resume.'],
  loadStopped: ['컬렉션 불러오기를 중지했습니다.', 'Stopped loading the collection.'],
  loaded: ['목록을 collection-{0}.json에 저장했습니다.', 'List saved to collection-{0}.json'],
  retry: ['일부 세트가 실패했습니다. 이어받기를 눌러 다시 시도하세요.', 'Some sets failed. Click Resume to retry.'],
  verified: ['모든 세트를 검증했습니다.', 'All sets verified.'],
  verifiedSome: ['다운로드 가능한 세트를 검증했습니다. 미해결 항목 {0}개', 'All available sets verified · {0} unresolved'],
  unavailable: ['목록 저장 완료 · 미제출 {0}개 · 확인 대기 {1}개', 'List saved · {0} unsubmitted · {1} pending'],
  skipped: ['설치 ID {0}개 확인 · 난이도 {1}개 제외', 'Found {0} installed IDs. Skipped {1} difficulties.'],
  refresh: ['설치 목록을 반영하려면 컬렉션을 다시 불러오세요.', 'Load the collection again to refresh the download list.'],
  changed: ['다운로드를 시작하면 새 폴더에 목록을 저장합니다.', 'The list will be saved in the new folder when you start downloading.'],
  videoOff: ['배경 영상을 제외합니다.', 'Videos will be excluded.'],
  videoOn: ['기본 파일을 다운로드합니다.', 'Standard download selected.'],
  count: ['비트맵 {0}개', '{0} beatmaps'],
  sets: ['{0}세트', '{0} sets'],
  installed: ['설치됨 {0}개', '{0} installed'],
  unresolved: ['미해결 {0}개', '{0} unresolved'],
  unreadable: ['읽기 실패 {0}개', '{0} unreadable'],
  invalid: ['올바른 osu!Collector URL 또는 숫자 ID를 입력하세요.', 'Enter a valid osu!Collector URL or numeric ID.'],
  missingSongs: ['Songs 폴더를 선택하거나 설치된 맵 제외를 해제하세요.', 'Choose a Songs folder or uncheck Skip installed.']
};

let language = 'ko';
let preview = null;
let changes = new Map();
let elements = new Map();
let busy = false;
let stopping = false;
let action = 'download';
let notification = { key: 'ready', args: [], detail: '' };
let saveQueue = Promise.resolve();

const number = n => n.toLocaleString('en-US');
function t(key, ...args) {
  if (language === 'en' && args[0] === 1) {
    if (key === 'count') return '1 beatmap';
    if (key === 'sets') return '1 set';
  }
  const value = words[key][language === 'ko' ? 0 : 1];
  return value.replace(/\{(\d+)\}/g, (_, i) => typeof args[i] === 'number' ? number(args[i]) : args[i] ?? '');
}

function translate() {
  document.documentElement.lang = language;
  $('language').querySelector('span').textContent = language === 'ko' ? 'EN' : '한국어';
  document.querySelectorAll('[data-i]').forEach(el => el.textContent = t(el.dataset.i));
  document.querySelectorAll('[data-hint]').forEach(el => {
    el.placeholder = t(el.dataset.hint);
    el.setAttribute('aria-label', el.placeholder);
  });
  document.querySelectorAll('[data-tip]').forEach(el => {
    el.title = t(el.dataset.tip);
    if (el.tagName === 'BUTTON') el.setAttribute('aria-label', el.title);
  });
  renderTable();
  showMessage();
}

function showMessage() {
  const {key, args, detail} = notification;
  const label = t(key, ...args);
  $('message').textContent = label;
  $('message').title = detail || label;
  $('message').classList.toggle('error', Boolean(detail));
  $('details').hidden = !detail;
  $('errorText').textContent = detail;
}

function message(key, args = [], detail = '') {
  notification = {key, args, detail};
  showMessage();
}

function report(err) {
  const detail = String(err);
  if (detail.includes('expected osu!Collector')) {
    message('invalid', [], 'https://osucollector.com/collections/44');
    $('url').focus();
  } else {
    message('error', [detail.split('\n')[0]], detail);
  }
}

function options() {
  return {
    language, output: $('output').value.trim(), songs: $('songs').value.trim(),
    mirror: $('mirror').value, interval: Number($('interval').value),
    noVideo: $('noVideo').checked, skipInstalled: $('skipInstalled').checked
  };
}

function save() {
  const opt = options();
  if (!$('interval').checkValidity()) return;
  saveQueue = saveQueue.then(() => api.SaveSettings(opt)).catch(report);
}

function controls() {
  document.querySelectorAll('.lock').forEach(el => el.disabled = busy);
  $('export').disabled = busy || !preview?.installed;
  $('stop').hidden = !busy;
  $('stop').disabled = stopping;
  $('download').disabled = busy || !preview?.rows.length;
  $('download').querySelector('span').textContent = t(action);
}

function formatDuration(seconds) {
  const hours = Math.floor(seconds / 3600);
  const minutes = Math.floor(seconds / 60) % 60;
  const units = language === 'ko' ? ['시간', '분', '초'] : ['h', 'm', 's'];
  return [hours, minutes, seconds % 60]
    .map((n, i) => n ? n + units[i] : '')
    .filter(Boolean).join(' ');
}

function showETA(status) {
  const visible = status?.running && status.phase === 'downloading' && !stopping;
  $('eta').hidden = !visible;
  if (!visible) return;
  const label = status.etaSeconds > 0 ? t('eta', formatDuration(status.etaSeconds)) : t('estimating');
  if ($('etaText').textContent !== label) $('etaText').textContent = label;
}

function progress() {
  const counts = {downloaded: 0, failed: 0, cached: 0};
  for (const {state} of changes.values()) {
    if (state in counts) counts[state]++;
  }
  const total = elements.size;
  const done = counts.downloaded + counts.failed + counts.cached;
  $('saved').textContent = number(counts.downloaded);
  $('existing').textContent = number(counts.cached);
  $('failed').textContent = number(counts.failed);
  $('bar').max = total || 1;
  $('bar').value = done;
  $('counter').textContent = number(done) + ' / ' + t('sets', total) + (total ? '  ·  ' + Math.floor(done * 100 / total) + '%' : '');
}

function filterRows() {
  const query = $('search').value.trim().toLowerCase();
  let visible = 0;
  for (const [id, el] of elements) {
    const state = changes.get(id)?.state || 'pending';
    el.hidden = !!query && !el.dataset.ids.includes(query) && !words[state].some(s => s.toLowerCase().includes(query));
    if (!el.hidden) visible++;
  }
  $('noResults').hidden = visible > 0;
}

function setState(change) {
  const el = elements.get(change.id);
  if (!el) return;
  changes.set(change.id, change);
  el.lastElementChild.textContent = t(change.state);
  el.lastElementChild.className = change.state;
  el.title = change.detail || el.cells[2].textContent;
}

function renderTable() {
  const p = preview;
  const hasRows = Boolean(p?.rows.length);
  const summary = [];
  if (p) {
    summary.push(t('count', p.total - p.skipped), t('sets', p.rows.length));
    if (p.skipped) summary.push(t('installed', p.skipped));
    if (p.unsubmitted + p.pending) summary.push(t('unresolved', p.unsubmitted + p.pending));
    if (p.unreadable) summary.push(t('unreadable', p.unreadable));
  }
  $('title').textContent = p ? p.name || 'Collection ' + p.id : t('title');
  $('title').title = $('title').textContent;
  $('summary').textContent = summary.join('  ·  ');
  $('summary').title = p ? t('count',p.total) + '\n' + summary.join('\n') : '';
  $('filter').hidden = $('list').hidden = !hasRows;
  $('empty').hidden = hasRows;
  $('emptyTitle').textContent = t(p ? 'nothing' : 'empty');
  $('description').textContent = t(!p ? 'description' : p.skipped ? 'allInstalled' : 'noMaps');
  elements.clear();
  const fragment = document.createDocumentFragment();
  for (const {id, maps} of p?.rows || []) {
    const row = document.createElement('tr');
    const ids = maps.join(', ');
    const link = document.createElement('a');
    link.className = 'set-link';
    link.href = `https://osu.ppy.sh/beatmapsets/${id}`;
    link.textContent = id;
    link.title = t('openSet', id);
    link.setAttribute('aria-label', link.title);
    row.insertCell().append(link);
    for (const text of [maps.length, ids, t('pending')]) {
      row.insertCell().textContent = text;
    }
    row.lastElementChild.className = 'pending';
    row.title = ids;
    row.dataset.ids = [id, maps.length, ids].join(' ');
    elements.set(id, row);
    fragment.append(row);
  }
  $('rows').replaceChildren(fragment);
  for (const change of changes.values()) setState(change);
  filterRows();
  progress();
  controls();
}

function reset(clear, key = 'ready') {
  showETA();
  if (clear) {
    preview = null;
    $('search').value = '';
  }
  changes.clear();
  action = 'download';
  renderTable();
  message(key);
}

function finish(status, download) {
  const failures = [...changes.values()].filter(change => change.state === 'failed');
  const retry = status.error || status.stopped || failures.length;
  if (download) action = retry ? 'resume' : 'verify';
  if (status.error) return report(status.error);
  if (status.stopped) return message(download ? 'stopped' : 'loadStopped');
  if (failures.length) return message('retry', [], failures.map(f => f.id + '   ' + f.detail).join('\n'));
  const p = preview;
  const unresolved = p.unsubmitted + p.pending;
  if (!download && unresolved) return message('unavailable', [p.unsubmitted, p.pending]);
  if (!p.rows.length) return message(p.skipped ? 'allInstalled' : 'noMaps');
  if (download) return message(unresolved ? 'verifiedSome' : 'verified', [unresolved]);
  if ($('skipInstalled').checked) return message('skipped', [p.installed,p.skipped]);
  message('loaded',[p.id]);
}

async function run(download) {
  if (busy || (download && !preview?.rows.length)) return;
  if (!$('interval').reportValidity()) return;
  if (!options().output) {
    $('output').focus();
    return message('chooseOutput');
  }
  if (options().skipInstalled && !options().songs) {
    $('songs').focus();
    return message('missingSongs');
  }
  const req = {download, options: options(), collection: $('url').value, open: $('open').checked};
  save();
  busy = true;
  reset(!download, download ? 'preparing' : 'loading');
  $('bar').removeAttribute('value');
  let current = '';
  try {
    await api.Start(req);
    if (stopping) await api.Stop();
    while (true) {
      const status = await api.Poll();
      showETA(status);
      if (status.preview) {
        preview = status.preview;
        renderTable();
      }
      if (status.changes) {
        for (const change of status.changes) {
          setState(change);
          if (change.state === 'active') current = change.id;
        }
        if ($('search').value) filterRows();
        else elements.get(current)?.scrollIntoView({block:'nearest'});
        progress();
      }
      if (!status.running) {
        finish(status, download);
        break;
      }
      if (!stopping) {
        if (status.wait > 0) message('waiting',[status.wait]);
        else message(status.phase,[status.phase === 'scanning' ? status.scanned : current]);
      }
      await new Promise(resolve => setTimeout(resolve, 140));
    }
  } catch (err) {
    report(err);
  } finally {
    busy = stopping = false;
    showETA();
    controls();
    progress();
    if (notification.key === 'invalid') $('url').focus();
  }
}

function changeLibrary() {
  reset(true, preview ? 'refresh' : 'ready');
}

async function browse(library) {
  const input = $(library ? 'songs' : 'output');
  try {
    const path = await api.Browse(input.value, library, t(library ? 'chooseSongs' : 'chooseOutput'));
    if (!path) return;
    input.value = path;
    input.dispatchEvent(new Event('input'));
    save();
  } catch (err) { report(err); }
}

async function init() {
  const settings = await api.Settings();
  const env = await window.runtime.Environment();
  $('open').closest('label').hidden = env.platform !== 'windows';
  language = settings.language;
  for (const id of ['output','songs','mirror','interval']) $(id).value = settings[id];
  for (const id of ['skipInstalled','noVideo']) $(id).checked = settings[id];
  translate();
  $('url').focus();
  $('url').oninput = () => reset(true);
  $('url').onkeydown = event => {
    if (event.key === 'Enter' && !event.isComposing) run(false);
  };
  $('load').onclick = () => run(false);
  $('download').onclick = () => run(true);
  $('stop').onclick = () => {
    stopping = true;
    showETA();
    controls();
    message('stopping');
    api.Stop().catch(report);
  };
  $('language').onclick = () => {
    language = language === 'ko' ? 'en' : 'ko';
    translate();
    save();
  };
  $('output').oninput = () => { if (preview) reset(false, 'changed'); };
  $('songs').oninput = () => {
    $('skipInstalled').checked = Boolean($('songs').value.trim());
    changeLibrary();
  };
  $('skipInstalled').oninput = changeLibrary;
  $('noVideo').oninput = () => {
    if (preview) reset(false, $('noVideo').checked ? 'videoOff' : 'videoOn');
  };
  $('minus').onclick = () => { $('interval').stepDown(); save(); };
  $('plus').onclick = () => { $('interval').stepUp(); save(); };
  document.querySelector('.settings').onchange = event => {
    if (event.target.id !== 'url') save();
  };
  $('browseSongs').onclick = () => browse(true);
  $('browseOutput').onclick = () => browse(false);
  $('folder').onclick = () => api.OpenFolder($('output').value).catch(report);
  $('export').onclick = async () => {
    try {
      const n = await api.Export(t('exportHelp'));
      if (n) message('exported', [n]);
    } catch (err) { report(err); }
  };
  $('search').oninput = filterRows;
  $('rows').onclick = event => {
    const link = event.target.closest('a.set-link');
    if (link) {
      event.preventDefault();
      window.runtime.BrowserOpenURL(link.href);
    }
    $('rows').querySelector('.selected')?.classList.remove('selected');
    event.target.closest('tr')?.classList.add('selected');
  };
  $('details').onclick = () => $('dialog').showModal();
  $('dialog').querySelector('button').onclick = () => $('dialog').close();
  window.addEventListener('dragover', event => event.preventDefault());
  window.addEventListener('drop', event => event.preventDefault());
}

init().catch(report);
