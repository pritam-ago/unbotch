// The download card: a main button for the visitor's system, the rest under "Other systems",
// and the run steps for that system. Without JS the card lists every file and every system's steps.
(function () {
  'use strict';
  var d = document;
  var main = d.getElementById('dl-main'), other = d.getElementById('dl-other'), otherS = d.getElementById('dl-other-s');
  if (!main || !other) return;
  var ua = navigator.userAgent || '', uad = navigator.userAgentData;
  var plat = (uad && uad.platform) || navigator.platform || '';
  var os = '';
  if (/Android|iPhone|iPad|iPod/i.test(ua) || (/Mac/i.test(plat) && navigator.maxTouchPoints > 1)) os = '';
  else if (/Win/i.test(plat)) os = 'win';
  else if (/Mac/i.test(plat)) os = 'mac';
  else if (/Linux|X11/i.test(plat) && !/CrOS/.test(ua)) os = 'linux';

  function href(k) { var a = d.querySelector('[data-dl="' + k + '"]'); return a ? a.href : '#'; }
  function el(tag, cls, text) { var e = d.createElement(tag); if (cls) e.className = cls; if (text) e.textContent = text; return e; }
  function button(k, title, small) {
    var a = el('a', 'btn big', title); a.href = href(k);
    a.appendChild(el('small', '', small));
    return a;
  }
  function altLink(k, text) { var p = el('p', 'dl-hint'), a = el('a', 'link', text); a.href = href(k); p.appendChild(a); return p; }
  function windows(arm) {
    main.textContent = '';
    if (arm) { main.appendChild(button('windows-arm64', 'Download for Windows on ARM', 'Snapdragon · .zip')); main.appendChild(altLink('windows-amd64', 'Windows on Intel or AMD?')); }
    else { main.appendChild(button('windows-amd64', 'Download for Windows', 'Most PCs, Intel or AMD · .zip')); main.appendChild(altLink('windows-arm64', 'Windows on ARM?')); }
  }

  if (os) {
    if (os === 'win') {
      windows(false);
      // Chrome and Edge can tell ARM from Intel on Windows; other browsers keep the Intel/AMD default.
      if (uad && uad.getHighEntropyValues) uad.getHighEntropyValues(['architecture']).then(function (v) { if (v.architecture === 'arm') windows(true); }, function () {});
    } else if (os === 'mac') {
      main.appendChild(button('darwin-arm64', 'Mac with Apple chip', 'M1 or newer · .tar.gz'));
      main.appendChild(button('darwin-amd64', 'Mac with Intel', '.tar.gz'));
      main.appendChild(el('p', 'dl-hint', 'Not sure? Apple menu › About This Mac: "Chip" means Apple, "Processor" means Intel.'));
    } else {
      main.appendChild(button('linux-amd64', 'Download for Linux', 'Most PCs · .tar.gz'));
      main.appendChild(altLink('linux-arm64', 'Linux on ARM?'));
    }
    main.hidden = false;
    otherS.textContent = 'Other systems';
    other.open = false;
  }

  // The run steps: one system at a time, as tabs.
  var tabs = Array.prototype.slice.call(d.querySelectorAll('#os-tabs .tab'));
  if (!tabs.length) return;
  function pick(t, focus) {
    tabs.forEach(function (x) {
      var on = x === t, panel = d.getElementById(x.getAttribute('aria-controls'));
      x.setAttribute('aria-selected', on ? 'true' : 'false');
      x.tabIndex = on ? 0 : -1;
      panel.hidden = !on;
      panel.setAttribute('data-tabbed', '');
    });
    if (focus) t.focus();
  }
  tabs.forEach(function (t, i) {
    t.addEventListener('click', function () { pick(t); });
    t.addEventListener('keydown', function (e) {
      var n = { ArrowRight: i + 1, ArrowLeft: i - 1, Home: 0, End: tabs.length - 1 }[e.key];
      if (n === undefined) return;
      e.preventDefault();
      pick(tabs[(n + tabs.length) % tabs.length], true);
    });
  });
  d.getElementById('os-tabs').hidden = false;
  pick(d.getElementById('ot-' + (os || 'win')));
})();
