/* Display only support backed by explicitly recorded release evidence. */
(() => {
  'use strict';
  const config = window.AzerMindDistribution || {};
  const render = () => {
    const t = key => window.AzerMindI18n?.t(key) || key;
    for (const row of document.querySelectorAll('[data-support-platform]')) {
      const evidence = (config.validatedTargets || []).find(target=>window.AzerMindLaunch.validatedTarget(target) &&
        target.platform===row.dataset.supportPlatform && target.architecture===row.dataset.supportArchitecture);
      const status = row.querySelector('[data-support-status]');
      status.textContent = t(evidence ? 'Instalação e conversa validadas' : 'Validação pendente');
      const link = row.querySelector('[data-support-evidence]');
      if (link) {
        link.hidden = !evidence;
        if (evidence) { link.href = evidence.evidence; link.textContent = `${t('Ver evidência')} · ${evidence.testedAt}`; }
        else link.removeAttribute('href');
      }
    }
  };
  window.addEventListener('azermind:languagechange', render);
  render();
})();
