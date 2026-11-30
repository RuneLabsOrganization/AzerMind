/* AzerMind landing page: native JS, no third-party runtime, no account tracking. */
(() => {
  'use strict';
  const REPO = 'mateusmaaia/AzerMind-wow';
  const GITHUB = `https://github.com/${REPO}`;
  const API = `https://api.github.com/repos/${REPO}/releases?per_page=30`;
  const fallback = {
    changes: `${GITHUB}/blob/main/CHANGELOG.md`,
  };
  const $ = id => document.getElementById(id);
  const t = key => window.AzerMindI18n?.t(key) || key;
  const locale = () => window.AzerMindI18n?.locale || 'pt-BR';
  const client = $('client-download');
  const addon = $('addon-download');
  const notice = $('release-notice');
  const switchers = Array.from(document.querySelectorAll('[data-channel]'));
  let releases = [];
  let fetchStatus = 'loading';
  let activeChannel = 'stable';
  let requestInFlight = false;

  const localDate = value => {
    if (!value) return '';
    const d = new Date(value);
    return isNaN(d.getTime()) ? '' : new Intl.DateTimeFormat(locale(), {day:'numeric',month:'long',year:'numeric',timeZone:'UTC'}).format(d);
  };
  const bytes = n => {
    if (!Number.isFinite(n) || n <= 0) return '';
    return n < 1048576 ? `${Math.round(n/1024)} KB` : `${(n/1048576).toLocaleString(locale(),{minimumFractionDigits:1,maximumFractionDigits:1})} MB`;
  };
  const downloads = window.AzerMindDownloads;
  const platformSelect = $('download-platform');
  const architectureSelect = $('download-architecture');
  const detectedPlatform = downloads.detectPlatform(navigator);
  platformSelect.value = detectedPlatform;
  let platformWasChosen = false;
  const platformNames = { windows: 'Windows', macos: 'macOS', linux: 'Linux' };
  const releaseList = channel => releases.filter(r => !r.draft && Boolean(r.prerelease) === (channel === 'prerelease'));
  function setLink(element, url) {
    if (url) {
      element.href = url;
      element.removeAttribute('aria-disabled');
      element.removeAttribute('tabindex');
    } else {
      element.removeAttribute('href');
      element.setAttribute('aria-disabled', 'true');
      element.setAttribute('tabindex', '-1');
    }
  }
  function renderDownloads() {
    const channelReleases = releaseList(activeChannel);
    const latest = channelReleases[0];
    const platform = platformSelect.value;
    const armOption = $('arm64-option');
    if (armOption) armOption.textContent = platform === 'macos' ? 'Apple Silicon (ARM64)' : 'ARM64';
    const refresh = $('refresh-releases');
    if (refresh) {
      refresh.disabled = requestInFlight;
      refresh.textContent = t(requestInFlight ? 'Consultando versões…' : fetchStatus === 'error' ? 'Tentar novamente' : 'Atualizar versões');
      refresh.setAttribute('aria-busy', String(requestInFlight));
    }
    const architecture = architectureSelect.value;
    const match = downloads.latestCompatible(channelReleases, platform, architecture);
    const release = match?.release || latest;
    const asset = match?.asset || null;
    const name = platformNames[platform];
    const version = release?.tag_name || release?.name || '';
    const curseforge = downloads.curseForgeURL(window.AzerMindDistribution?.curseForgeURL);
    setLink(addon, curseforge);
    $('addon-label').textContent = t('Instalar pelo CurseForge');
    $('addon-subtitle').textContent = t(curseforge ? 'Instalação e atualizações do addon' : 'Link do CurseForge em preparação');
    $('platform-hint').textContent = t(detectedPlatform && !platformWasChosen ? 'Sistema sugerido pelo navegador. Você pode alterar.' : 'Você pode escolher outro sistema a qualquer momento.');
    $('release-subtitle').textContent = release ? `${version} · ${localDate(release.published_at)}` : t(fetchStatus === 'loading' ? 'Consultando versões…' : 'Nenhuma versão neste canal');
    const tag = $('release-tag');
    tag.textContent = release ? (activeChannel === 'prerelease' ? 'Beta' : t('Estável')) : 'Client';
    tag.className = asset ? 'tag tag-live' : 'tag tag-source';
    $('hero-version').textContent = t('Addon no jogo. Client no computador.');
    $('client-label').textContent = name ? `${t('Baixar para')} ${name}` : t('Baixar AzerMind Client');
    $('client-subtitle').textContent = asset ? `${asset.name} · ${bytes(asset.size)}` : t(fetchStatus === 'loading' ? 'Consultando versões…' : 'Nenhum pacote compatível publicado para esta seleção.');
    setLink(client, asset?.browser_download_url);
    let message;
    if (fetchStatus === 'loading') message = 'Consultando versões…';
    else if (fetchStatus === 'error') message = 'Não foi possível consultar as versões. Tente novamente ou veja as releases.';
    else if (!platform) message = 'Escolha seu sistema para encontrar o Client.';
    else if (!release) message = 'Ainda não há um Client publicado neste canal.';
    else if (asset && release !== latest) message = 'Esta é a última versão compatível com sua seleção; existe uma versão mais recente para outras plataformas.';
    else if (asset) message = 'Client disponível para a seleção acima.';
    else if (!architecture) message = 'Escolha o processador. Se houver pacote universal, ele será selecionado automaticamente.';
    else message = 'Nenhum pacote compatível publicado para esta seleção.';
    notice.textContent = t(message);
  }
  platformSelect.addEventListener('change', () => { platformWasChosen = true; renderDownloads(); });
  architectureSelect.addEventListener('change', renderDownloads);

  let demoFailed = false;
  function renderDemo() {
    const video = $('real-demo');
    if (!video) return;
    const config = window.AzerMindDistribution || {};
    const mediaPath = value => typeof value === 'string' && /^assets\/[a-zA-Z0-9_./-]+\.(?:mp4|webm|vtt)$/.test(value) && !value.includes('..');
    const ready = !demoFailed && config.demoVerified === true && mediaPath(config.demoVideoURL) &&
      /\.(?:mp4|webm)$/.test(config.demoVideoURL) && ['pt','en','es'].every(lang => mediaPath(config.demoCaptions?.[lang]) && config.demoCaptions[lang].endsWith('.vtt'));
    $('demo-cta-label').textContent = t(ready ? 'Ver em ação' : 'Conhecer a interface');
    video.hidden = !ready;
    const screenshot = video.parentElement.querySelector('img');
    if (screenshot) screenshot.hidden = Boolean(ready);
    $('demo-media-kind').textContent = t(ready ? 'Demonstração real com legendas' : 'Captura da interface real');
    $('demo-status').textContent = t(ready ? 'Demonstração real com legendas' : 'Captura real da interface. A gravação do fluxo completo será adicionada após a validação do Client.');
    if (ready && !video.getAttribute('src')) {
      video.src = config.demoVideoURL;
      for (const lang of ['pt','en','es']) {
        const track = document.createElement('track');
        track.kind = 'captions'; track.srclang = lang;
        track.label = {pt:'Português',en:'English',es:'Español'}[lang];
        track.src = config.demoCaptions[lang];
        video.append(track);
      }
    }
    if (ready) for (const track of video.textTracks) track.mode = track.language === window.AzerMindI18n?.language ? 'showing' : 'disabled';
  }
  $('real-demo')?.addEventListener('error', () => {
    demoFailed = true;
    const video = $('real-demo'); video.hidden = true;
    const screenshot = video.parentElement.querySelector('img');
    if (screenshot) screenshot.hidden = false;
    $('demo-cta-label').textContent = t('Conhecer a interface');
    $('demo-status').textContent = t('Vídeo indisponível. Veja a captura real.');
  });

  function renderChangelog() {
    const latest = releases.filter(r => !r.draft)[0];
    if (!latest) return;
    const ver = latest.tag_name || latest.name || t('Versão publicada');
    $('changelog-version').textContent = ver;
    $('changelog-date').textContent = localDate(latest.published_at) || '';
    $('changelog-source').textContent = 'GitHub Releases';
    $('changelog-link').href = latest.html_url || fallback.changes;
    const notes = (latest.body || '').split('\n').map(s => s.trim())
      .filter(s => /^[-*]\s+/.test(s) && !/<!--|https?:\/\//.test(s))
      .map(s => s.replace(/^[-*]\s+/, '').replace(/[*_`#]/g,'').replace(/\[[^\]]*\]\([^)]*\)/g, ''))
      .filter(Boolean).slice(0,5);
    if (!notes.length) return;
    const ul = $('changelog-list');
    ul.replaceChildren(...notes.map(line => { const li = document.createElement('li'); li.textContent = line; return li; }));
  }

  async function fetchReleases() {
    if (requestInFlight) return;
    requestInFlight = true;
    fetchStatus = 'loading';
    renderDownloads();
    const controller = new AbortController();
    const timer = setTimeout(() => controller.abort(), 7500);
    try {
      const response = await fetch(API,{headers:{Accept:'application/vnd.github+json'},signal:controller.signal});
      if (!response.ok) throw new Error(`HTTP ${response.status}`);
      const data = await response.json();
      if (!Array.isArray(data)) throw new Error('Invalid release response');
      releases = data.filter(r => !r.draft).sort((a,b) => new Date(b.published_at || b.created_at || 0) - new Date(a.published_at || a.created_at || 0));
      fetchStatus = 'ok';
    } catch (_error) {
      fetchStatus = 'error';
    } finally {
      clearTimeout(timer);
      requestInFlight = false;
      renderDownloads();
      renderChangelog();
    }
  }
  window.addEventListener('azermind:languagechange',() => {
    renderDownloads();
    renderDemo();
    renderChangelog();
    // GitHub release notes come from their authors and are not machine translated.
  });
  switchers.forEach(button => button.addEventListener('click',() => {
    activeChannel = button.dataset.channel;
    switchers.forEach(b => {const on = b === button; b.classList.toggle('active',on); b.setAttribute('aria-pressed',String(on));});
    renderDownloads();
  }));
  $('refresh-releases')?.addEventListener('click', fetchReleases);
  renderDownloads();
  renderDemo();
  fetchReleases();

  // User interaction: mobile nav with matching aria-expanded.
  const toggle = $('mobile-toggle');
  const menu = $('site-menu');
  if (toggle && menu) {
    const close = () => {menu.classList.remove('open');toggle.setAttribute('aria-expanded','false');};
    toggle.addEventListener('click',() => {const isOpen=menu.classList.toggle('open');toggle.setAttribute('aria-expanded',String(isOpen));});
    menu.querySelectorAll('a').forEach(a => a.addEventListener('click',close));
    document.addEventListener('keydown',e => {if(e.key==='Escape') close();});
    document.addEventListener('click',e => {if(!menu.contains(e.target) && !toggle.contains(e.target)) close();});
  }

  // Readable full-size preview of the genuine AzerMind interface.
  const dialog = $('preview-dialog');
  if (dialog && typeof dialog.showModal === 'function') {
    $('open-preview').addEventListener('click', () => dialog.showModal());
    dialog.addEventListener('click', e => { if (e.target === dialog) dialog.close(); });
  }

})();
