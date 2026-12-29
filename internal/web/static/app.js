(function () {
  'use strict';

  var root = document.documentElement;

  function preferredTheme() {
    try {
      var saved = localStorage.getItem('gold-dashboard-theme');
      if (saved === 'dark' || saved === 'light') return saved;
    } catch (e) {}
    return window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light';
  }

  function applyTheme(theme) {
    root.dataset.theme = theme;
    try { localStorage.setItem('gold-dashboard-theme', theme); } catch (e) {}
  }

  var toggle = document.getElementById('theme-toggle');
  if (toggle) {
    toggle.addEventListener('click', function () {
      applyTheme(root.dataset.theme === 'dark' ? 'light' : 'dark');
    });
  }

  // Floating tooltip for server-rendered SVG chart points.
  var tooltip = document.getElementById('chart-tooltip');
  if (!tooltip) {
    tooltip = document.createElement('div');
    tooltip.id = 'chart-tooltip';
    tooltip.className = 'chart-tooltip';
    tooltip.setAttribute('role', 'status');
    tooltip.setAttribute('aria-live', 'polite');
    document.body.appendChild(tooltip);
  }

  function showTooltip(point, x, y) {
    var date = point.dataset.date || '';
    var series = point.dataset.series || '';
    var value = point.dataset.value || '';
    tooltip.textContent = '';
    var d = document.createElement('span');
    d.className = 'tooltip-date';
    d.textContent = date;
    var v = document.createElement('strong');
    v.textContent = series + '：' + value;
    tooltip.appendChild(d);
    tooltip.appendChild(v);
    tooltip.classList.add('visible');

    var rect = tooltip.getBoundingClientRect();
    var gap = 14;
    var left = x + gap;
    var top = y - rect.height - gap;
    if (left + rect.width > window.innerWidth - 8) left = x - rect.width - gap;
    if (left < 8) left = 8;
    if (top < 8) top = y + gap;
    tooltip.style.left = left + 'px';
    tooltip.style.top = top + 'px';
  }

  function hideTooltip() {
    tooltip.classList.remove('visible');
  }

  document.addEventListener('pointermove', function (event) {
    var target = event.target;
    if (!(target instanceof Element)) return;
    var point = target.closest('.chart-point');
    if (!point) return;
    showTooltip(point, event.clientX, event.clientY);
  });

  document.addEventListener('pointerleave', hideTooltip);
  document.addEventListener('scroll', hideTooltip, { passive: true });
  document.addEventListener('keydown', function (event) {
    if (event.key === 'Escape') hideTooltip();
  });
})();
