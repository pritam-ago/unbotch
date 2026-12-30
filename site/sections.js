// The visitor's system, the Copy buttons and the replay of `unbotch up`.
// Without JS: the install command is Homebrew, every command is selectable, and the whole run shows, still.
(function () {
  'use strict';
  var d = document;
  var $$ = function (s, el) { return Array.prototype.slice.call((el || d).querySelectorAll(s)); };

  // ---------- the visitor's system ----------
  var ua = navigator.userAgent || '', uad = navigator.userAgentData;
  var plat = (uad && uad.platform) || navigator.platform || '';
  var os = '';
  if (/Android|iPhone|iPad|iPod/i.test(ua) || (/Mac/i.test(plat) && navigator.maxTouchPoints > 1)) os = '';
  else if (/Win/i.test(plat)) os = 'windows';
  else if (/Mac/i.test(plat)) os = 'darwin';
  else if (/Linux|X11/i.test(plat) && !/CrOS/.test(ua)) os = 'linux';
  // ---------- the install switcher (Homebrew, Script, Scoop, Go) ----------
  var WAYS = {
    brew: ['brew install pritam-ago/tap/unbotch'],
    script: ['curl -fsSL https://raw.githubusercontent.com/pritam-ago/unbotch/main/install.sh | sh'],
    scoop: ['scoop bucket add unbotch https://github.com/pritam-ago/scoop-unbotch', 'scoop install unbotch/unbotch'],
    go: ['go install github.com/pritam-ago/unbotch@latest']
  };
  var heroCode = d.querySelector('#hero-cmd code'), tabs = d.querySelector('.ways-tabs');
  function pick(way) {
    heroCode.innerHTML = WAYS[way].map(function (l) { return '<span class="ln">' + l + '</span>'; }).join('');
    if (tabs) $$('[data-way]', tabs).forEach(function (b) { b.setAttribute('aria-pressed', b.getAttribute('data-way') === way ? 'true' : 'false'); });
  }
  if (tabs) {
    tabs.parentNode.hidden = false;
    $$('[data-way]', tabs).forEach(function (b) { b.addEventListener('click', function () { pick(b.getAttribute('data-way')); }); });
  }
  if (os === 'windows') pick('scoop');
  function mark(arch) { $$('[data-dl]').forEach(function (a) { a.classList.toggle('mine', a.getAttribute('data-dl') === os + '-' + arch); }); }
  if (os) mark(os === 'darwin' ? 'arm64' : 'amd64');
  if (os === 'windows' && uad && uad.getHighEntropyValues) uad.getHighEntropyValues(['architecture']).then(function (v) { if (v.architecture === 'arm') mark('arm64'); }, function () {});

  // ---------- copy ----------
  var msg = d.getElementById('copied');
  $$('[data-copy]').forEach(function (btn) {
    var row = btn.closest('.cmd, tr, .step'), code = row.querySelector('code'), label = btn.firstChild, timer;
    function text() { return $$('.ln', code).length ? $$('.ln', code).map(function (l) { return l.textContent; }).join('\n') : code.textContent; }
    function say(s) {
      label.nodeValue = s; msg.textContent = s;
      clearTimeout(timer);
      timer = setTimeout(function () { label.nodeValue = 'Copy'; msg.textContent = ''; }, 1800);
    }
    function select() {
      var r = d.createRange(), sel = getSelection();
      r.selectNodeContents(code); sel.removeAllRanges(); sel.addRange(r);
      say('Selected');
    }
    btn.hidden = false;
    btn.addEventListener('click', function () {
      if (navigator.clipboard && window.isSecureContext) navigator.clipboard.writeText(text()).then(function () { say('Copied'); }, select);
      else select();
    });
  });

  // ---------- the main commands: a list, and the picked one's output beside it (under it on a phone) ----------
  var cx = d.getElementById('cx');
  if (cx) {
    var cbs = $$('.c-b', cx), narrow = matchMedia('(max-width: 980px)');
    var pickCmd = function (b, user) {
      // On a phone a second tap closes it; beside the list there is always one open.
      var shut = user && narrow.matches && b.getAttribute('aria-expanded') === 'true', y = b.getBoundingClientRect().top;
      cbs.forEach(function (o) {
        var on = o === b && !shut;
        o.setAttribute('aria-expanded', on ? 'true' : 'false');
        d.getElementById(o.getAttribute('aria-controls')).hidden = !on;
      });
      if (user) scrollBy(0, b.getBoundingClientRect().top - y); // one above it closed: keep it under the finger
    };
    cx.classList.add('live');
    pickCmd(cbs[0]);
    cbs.forEach(function (b, i) {
      b.addEventListener('click', function () { pickCmd(b, true); });
      b.addEventListener('keydown', function (e) {
        var to = e.key === 'ArrowDown' ? cbs[i + 1] : e.key === 'ArrowUp' ? cbs[i - 1] : null;
        if (to) { e.preventDefault(); to.focus(); if (!narrow.matches) pickCmd(to); }
      });
    });
    narrow.addEventListener('change', function () { if (!cx.querySelector('[aria-expanded="true"]')) pickCmd(cbs[0]); });
  }

  // ---------- the languages and services: a project's file is read, and what it needs lights up ----------
  // It plays only while on screen, and waits for Play when the visitor asked for less motion.
  var cov = d.getElementById('cov'), read = cov && cov.querySelector('.read');
  if (read && window.IntersectionObserver) (function () {
    var scenes = JSON.parse(read.getAttribute('data-scenes')), cells = {};
    var file = read.querySelector('.f'), ol = read.querySelector('ol'), btn = read.querySelector('button');
    var stop = matchMedia('(prefers-reduced-motion: reduce)').matches, seen = false, at = 0, step = 0, timer;
    cov.querySelectorAll('.r li').forEach(function (li) { cells[li.textContent] = li; });
    function light(name) { cells[name].classList.add('on'); }
    function clear() { ol.textContent = ''; cov.querySelectorAll('.on').forEach(function (li) { li.classList.remove('on'); }); }
    function open(s) { clear(); file.textContent = s[0]; light(s[1]); }
    function find(dep) {
      var li = d.createElement('li'), arrow = d.createElement('i'), b = d.createElement('b');
      arrow.textContent = ' \u2192 '; b.textContent = dep[1];
      li.append(dep[0], arrow, b); ol.append(li); light(dep[1]);
    }
    function tick() {
      var s = scenes[at], deps = s[2], wait = 750;
      if (step === 0) open(s);
      else if (step <= deps.length) { find(deps[step - 1]); if (step === deps.length) wait = 2600; }
      else { clear(); at = (at + 1) % scenes.length; step = -1; wait = 350; }
      step++;
      timer = setTimeout(tick, wait);
    }
    function go() { clearTimeout(timer); btn.textContent = stop ? 'Play' : 'Pause'; if (seen && !stop) timer = setTimeout(tick, 300); }
    btn.addEventListener('click', function () { stop = !stop; go(); });
    if (stop) { open(scenes[0]); scenes[0][2].forEach(find); at = 1; }
    read.hidden = false;
    new IntersectionObserver(function (es) { seen = es[es.length - 1].isIntersecting; go(); }).observe(cov);
  })();

  // ---------- the replay ----------
  var box = d.getElementById('replay'), tx = d.getElementById('tx'), again = d.getElementById('again');
  if (!box || !window.IntersectionObserver || matchMedia('(prefers-reduced-motion: reduce)').matches) return;
  var lines = tx.innerHTML.split('\n');
  var CUR = '<span class="cur"></span>';
  var run = 0;
  // Until it plays, the window shows how the run ends, so it is never an empty box.
  box.setAttribute('data-live', '');
  show(lines.join('\n') + '\n<span class="f">$</span> ' + CUR);
  function wait(ms) { return new Promise(function (r) { setTimeout(r, ms); }); }
  function show(h) { tx.innerHTML = h; }
  function play() {
    var me = ++run, done = [];
    box.setAttribute('data-live', '');
    again.hidden = false;
    function out(extra) { show(done.join('\n') + (done.length ? '\n' : '') + (extra || '')); }
    var i = 0;
    function next() {
      if (me !== run) return;
      if (i >= lines.length) { out('<span class="f">$</span> ' + CUR); return; }
      var h = lines[i++];
      if (i === 1) { // the command, typed
        var cmd = 'unbotch up', k = 0;
        return (function type() {
          if (me !== run) return;
          if (k <= cmd.length) { out('<span class="f">$</span> ' + cmd.slice(0, k++) + CUR); return wait(k === 1 ? 600 : 70).then(type); }
          done.push(h); out(); return wait(500).then(next);
        })();
      }
      var ask = h.lastIndexOf('[y/N] y');
      if (ask > -1 && ask === h.length - 7) { // a question, answered
        out(h.slice(0, -1) + CUR);
        return wait(900).then(function () { if (me !== run) return; done.push(h); out(); return wait(250).then(next); });
      }
      var pause = /ready|\^C/.test(h) ? 700 : 0;
      return wait(pause).then(function () { if (me !== run) return; done.push(h); out(CUR); return wait(110).then(next); });
    }
    next();
  }
  var io = new IntersectionObserver(function (es) {
    if (es.some(function (e) { return e.isIntersecting; })) { io.disconnect(); play(); }
  }, { threshold: 0.35 });
  io.observe(box);
  again.addEventListener('click', play);
})();
