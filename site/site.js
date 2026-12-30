// On every page: the search box, and the list at the side that follows what you're reading.
// Without JS the search button stays hidden and the list is plain links.
(function () {
  'use strict';
  var d = document, up = d.currentScript.getAttribute('data-up') || '';
  var $$ = function (s, el) { return Array.prototype.slice.call((el || d).querySelectorAll(s)); };

  // ---------- the list at the side ----------
  var toc = d.querySelector('.toc');
  if (toc) {
    var links = $$('a[href^="#"]', toc), now = null, held = false, due = false;
    var heads = links.map(function (a) { return d.getElementById(decodeURIComponent(a.hash.slice(1))); });
    var follow = function () {
      due = false;
      if (held) return;
      var room = d.documentElement.scrollHeight - innerHeight, left = room - scrollY;
      // A heading is current once it passes a line near the top. In the last screenful the line
      // slides down to the bottom, so the last short sections get their turn too.
      var line = 180 + (room > 0 ? Math.max(0, 1 - left / Math.min(innerHeight, room)) * (innerHeight - 180) : 0), i = 0;
      heads.forEach(function (h, j) { if (h && h.getBoundingClientRect().top <= line) i = j; });
      mark(links[i]);
    };
    var mark = function (a) {
      if (!a || a === now) return;
      if (now) now.removeAttribute('aria-current');
      now = a;
      a.setAttribute('aria-current', 'true');
      if (toc.scrollHeight > toc.clientHeight) { // keep it in view when the list itself scrolls
        var t = a.offsetTop - toc.offsetTop;
        if (t < toc.scrollTop + 40 || t > toc.scrollTop + toc.clientHeight - 60) toc.scrollTop = t - toc.clientHeight / 2;
      }
    };
    var ask = function () { if (!due) { due = true; requestAnimationFrame(follow); } };
    // The one you clicked stays marked until you scroll yourself, even if it can't reach the top.
    var jump = function () {
      var a = links.filter(function (l) { return l.hash === location.hash; })[0];
      if (a) { held = true; mark(a); }
    };
    links.forEach(function (a) { a.addEventListener('click', function () { held = true; mark(a); }); });
    ['wheel', 'touchmove', 'keydown', 'pointerdown'].forEach(function (ev) {
      addEventListener(ev, function (e) { if (!(e.target.closest && e.target.closest('.toc'))) held = false; }, { passive: true });
    });
    addEventListener('scroll', ask, { passive: true });
    addEventListener('resize', ask);
    addEventListener('hashchange', jump);
    follow();
    jump();
  }

  // ---------- search ----------
  var btn = d.querySelector('[data-find]');
  if (!btn || !window.HTMLDialogElement || !window.fetch) return;
  var box, input, list, note, data, asked, hits = [], at = -1;
  var KIND = { fixes: 'error · unbotch fixes it', explains: 'error · unbotch explains it', docs: 'docs', releases: 'release' };
  btn.hidden = false;
  btn.addEventListener('click', open);
  addEventListener('keydown', function (e) {
    var t = e.target, typing = t.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(t.tagName);
    var k = (e.key || '').toLowerCase();
    if ((k === '/' && !typing && !e.ctrlKey && !e.metaKey && !e.altKey) || (k === 'k' && (e.ctrlKey || e.metaKey) && !e.shiftKey && !e.altKey)) {
      e.preventDefault();
      open();
    }
  });

  function el(tag, cls, text) {
    var n = d.createElement(tag);
    if (cls) n.className = cls;
    if (text) n.textContent = text;
    return n;
  }
  function make() {
    box = el('dialog', 'finder');
    box.setAttribute('aria-label', 'Search the site');
    var bar = el('div', 'finder-bar');
    input = el('input');
    input.type = 'text';
    input.placeholder = 'Search, or paste an error';
    input.setAttribute('enterkeyhint', 'go');
    ['autocomplete', 'autocorrect', 'autocapitalize'].forEach(function (a) { input.setAttribute(a, 'off'); });
    input.spellcheck = false;
    input.setAttribute('role', 'combobox');
    input.setAttribute('aria-label', 'Search the docs, errors and releases');
    input.setAttribute('aria-expanded', 'false');
    input.setAttribute('aria-controls', 'found');
    input.setAttribute('aria-autocomplete', 'list');
    var shut = el('button', '', 'Close');
    shut.type = 'button';
    shut.addEventListener('click', function () { box.close(); });
    bar.append(input, shut);
    note = el('p', 'finder-note');
    note.setAttribute('role', 'status');
    list = el('ul');
    list.id = 'found';
    list.setAttribute('role', 'listbox');
    list.setAttribute('aria-label', 'Results');
    box.append(bar, note, list);
    d.body.append(box);
    input.addEventListener('input', look);
    input.addEventListener('keydown', function (e) {
      if (e.isComposing) return;
      if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
        e.preventDefault();
        if (hits.length) go((at + (e.key === 'ArrowDown' ? 1 : hits.length - 1)) % hits.length);
      } else if (e.key === 'Enter' && hits[at]) {
        e.preventDefault();
        hits[at].querySelector('a').click();
      }
    });
    box.addEventListener('click', function (e) {
      if (e.target === box || e.target.closest('a')) box.close(); // outside it, or a result on this same page
    });
  }
  function open() {
    if (!box) make();
    if (!box.open) box.showModal();
    input.focus();
    input.select();
    load();
    look();
  }
  function load() {
    if (data || asked) return;
    asked = true;
    fetch(up + 'search.json').then(function (r) {
      if (!r.ok) throw new Error(r.status);
      return r.json();
    }).then(function (rows) {
      rows.forEach(function (e) { e.lt = ((e.p ? e.p + ' ' : '') + e.t).toLowerCase(); e.lx = (e.x || '').toLowerCase(); });
      data = rows;
      look();
    }).catch(function () {
      asked = false; // opening it again tries again
      note.textContent = "Search couldn't load. Check your connection, then type again.";
    });
  }
  function words(s) {
    var seen = {};
    return (s.toLowerCase().match(/[\p{L}\p{N}_]+(?:[.\-][\p{L}\p{N}_]+)*|\.\p{L}[\p{L}\p{N}_]*|--?\p{L}[\p{L}\-]*/gu) || []).filter(function (w) {
      return seen[w] ? false : (seen[w] = true);
    }).slice(0, 40);
  }
  // Does w start a word in s? A match inside a word counts for less.
  function starts(s, w) { return begins(s, w, 0) > -1; }
  function begins(s, w, from) {
    for (var i = s.indexOf(w, from); i > -1; i = s.indexOf(w, i + 1)) if (!i || !/[\p{L}\p{N}]/u.test(s[i - 1])) return i;
    return -1;
  }
  function search(q) {
    var ws = words(q), whole = q.trim().toLowerCase(), n = data.length;
    if (!ws.length) return { ws: ws, out: [] };
    // A word on few pages says more than one on many: that's what finds the right page in a pasted log line.
    var worth = ws.map(function (w) {
      var c = data.filter(function (e) { return e.lt.indexOf(w) > -1 || e.lx.indexOf(w) > -1; }).length;
      return c ? Math.log(1 + n / c) : 0;
    });
    var total = worth.reduce(function (a, b) { return a + b; }, 0), out = [];
    var paste = ws.length > 4;
    data.forEach(function (e) {
      var score = 0, got = 0, missed = false;
      ws.forEach(function (w, i) {
        var t = starts(e.lt, w) ? 9 : w.length > 2 && e.lt.indexOf(w) > -1 ? 5 : 0;
        var x = starts(e.lx, w) ? 2 : w.length > 2 && e.lx.indexOf(w) > -1 ? 1 : 0;
        if (e.x.length > 1500) x /= 2; // a long part has every common word somewhere
        if (t || x) { got += worth[i]; score += worth[i] * (t + x); } else missed = true;
      });
      var own = 0; // how much of an error page's own error is in what was pasted
      if (paste && KIND[e.k].indexOf('error') === 0) {
        var title = words(e.t);
        if (title.length > 1) own = title.filter(function (w) { return ws.indexOf(w) > -1; }).length / title.length;
      }
      // A few words must all be there. In a pasted error the paths and names won't be.
      if (!got || (paste ? own < 0.6 && got < total * 0.45 : missed)) return;
      if (own >= 0.6) score *= 1 + 4 * own;
      if (e.t.toLowerCase() === whole) score *= 3;
      else if (e.lt.indexOf(whole) > -1) score *= 1.6;
      if (!e.p) score *= 1.1; // a page before its parts
      out.push({ e: e, s: score / Math.sqrt(1 + e.lt.length / 60) });
    });
    out.sort(function (a, b) { return b.s - a.s; });
    if (paste) out = out.filter(function (o) { return o.s > out[0].s * 0.3; }); // the page it's about, not every page with "error" in it
    return { ws: ws, out: out.slice(0, 12) };
  }
  // Text with the searched words marked, built as nodes so nothing typed is read as HTML.
  function marked(into, text, ws) {
    var low = text.toLowerCase(), i = 0;
    while (i < text.length) {
      var best = -1, len = 0;
      ws.forEach(function (w) {
        if (w.length < 2) return;
        var j = begins(low, w, i);
        if (j > -1 && (best < 0 || j < best || (j === best && w.length > len))) { best = j; len = w.length; }
      });
      if (best < 0 || low.length !== text.length) break;
      into.append(text.slice(i, best), el('mark', '', text.slice(best, best + len)));
      i = best + len;
    }
    into.append(text.slice(i));
    return into;
  }
  function snippet(e, ws) {
    var i = -1;
    ws.forEach(function (w) { if (w.length > 1) { var j = begins(e.lx, w, 0); if (j > -1 && (i < 0 || j < i)) i = j; } });
    var from = i > 60 ? e.x.lastIndexOf(' ', i - 40) + 1 : 0, part = e.x.slice(from, from + 150);
    if (from + 150 < e.x.length) part = part.replace(/\s\S*$/, '') + ' …';
    return (from ? '… ' : '') + part;
  }
  function go(i) {
    if (hits[at]) hits[at].setAttribute('aria-selected', 'false');
    at = i;
    if (!hits[at]) { input.removeAttribute('aria-activedescendant'); return; }
    hits[at].setAttribute('aria-selected', 'true');
    input.setAttribute('aria-activedescendant', hits[at].id);
    hits[at].scrollIntoView({ block: 'nearest' });
  }
  function look() {
    var q = input.value, first = !q.trim();
    load();
    if (!data) { if (asked) note.textContent = 'Loading…'; return; }
    var r = first ? { ws: [], out: START.map(function (u) { return { e: data.filter(function (e) { return e.u === u; })[0] }; }).filter(function (o) { return o.e; }) } : search(q);
    list.textContent = '';
    hits = r.out.map(function (o, i) {
      var e = o.e, li = el('li'), a = el('a');
      li.id = 'hit-' + i;
      li.setAttribute('role', 'option');
      li.setAttribute('aria-selected', 'false');
      a.href = up + e.u;
      a.tabIndex = -1;
      a.append(marked(el('b', /^(fixes|explains)$/.test(e.k) ? 'mono' : ''), e.t, r.ws));
      a.append(el('small', '', KIND[e.k] + (e.p ? ' · ' + e.p : '')));
      if (e.x) a.append(marked(el('span'), snippet(e, r.ws), r.ws));
      li.append(a);
      li.addEventListener('mousemove', function () { if (at !== i) go(i); });
      list.append(li);
      return li;
    });
    input.setAttribute('aria-expanded', hits.length ? 'true' : 'false');
    note.textContent = first ? 'Good places to start' : hits.length ? hits.length + (hits.length === 12 ? ' best results' : hits.length === 1 ? ' result' : ' results') : '';
    if (!hits.length) {
      note.append('Nothing here matches that. For an error, try ', el('code', '', 'unbotch explain'), ' with its text, or ');
      var a = el('a', '', 'report it');
      a.href = 'https://github.com/pritam-ago/unbotch/issues/new/choose';
      a.target = '_blank';
      a.rel = 'noopener';
      note.append(a, '.');
    }
    at = -1;
    list.scrollTop = 0;
    go(first ? -1 : 0);
  }
  var START = ['docs/#use', 'install/', 'docs/#up', 'how-it-works/', 'releases/'];
})();
