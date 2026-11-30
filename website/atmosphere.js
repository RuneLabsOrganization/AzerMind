/* Progressive decoration: content remains visible if JS or observation is unavailable. */
(() => {
  'use strict';
  const root = document.documentElement;
  const button = document.getElementById('motion-toggle');
  const preference = matchMedia('(prefers-reduced-motion: reduce)');
  let manualPause = false;
  try { manualPause = localStorage.getItem('azermind-motion') === 'paused'; } catch { /* optional storage */ }
  const updateMotion = () => {
    const paused = manualPause || preference.matches;
    root.classList.toggle('motion-paused', paused || document.hidden);
    button?.setAttribute('aria-pressed', String(paused));
  };
  button?.addEventListener('click', () => {
    // The system preference always wins; the control can still store a manual pause.
    manualPause = !manualPause;
    try { localStorage.setItem('azermind-motion', manualPause ? 'paused' : 'playing'); } catch { /* optional storage */ }
    updateMotion();
  });
  preference.addEventListener('change', updateMotion);
  document.addEventListener('visibilitychange', updateMotion);
  updateMotion();
  if (!('IntersectionObserver' in window)) return;
  const items = document.querySelectorAll('.section-heading,.feature-card,.demo-media,.demo-copy,.step,.download-panel,.download-aside,.updates-copy,.updates-panel,.agent,.faq-heading,.faq-items,.final-content');
  const reveal = new IntersectionObserver(entries => {
    for (const entry of entries) {
      if (!entry.isIntersecting) continue;
      entry.target.classList.add('is-visible');
      reveal.unobserve(entry.target);
    }
  }, { threshold: 0, rootMargin: '0px 0px -24px 0px' });
  items.forEach((item, index) => {
    item.dataset.reveal = '';
    item.style.setProperty('--reveal-delay', `${index % 3 * 65}ms`);
    reveal.observe(item);
  });
  root.classList.add('reveal-ready');
  const ambient = new IntersectionObserver(entries => {
    for (const entry of entries) entry.target.classList.toggle('ambient-offscreen', !entry.isIntersecting);
  });
  const hero = document.querySelector('.hero');
  if (hero) ambient.observe(hero);
})();
