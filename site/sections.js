// The scenes below the opening. Without JS every scene shows its end state and its real output.
(function () {
  'use strict';
  var d = document, root = d.documentElement;
  if (!root.classList.contains('js')) return;
  var $ = function (s, el) { return (el || d).querySelector(s); };
  var $$ = function (s, el) { return Array.prototype.slice.call((el || d).querySelectorAll(s)); };
  var calm = matchMedia('(prefers-reduced-motion: reduce)');
  var CLICK = 'cubic-bezier(.34, 1.56, .64, 1)', OUT = 'cubic-bezier(.2, .8, .3, 1)';
  function anim(el, frames, ms, easing, extra) {
    var o = { duration: calm.matches ? 1 : ms, easing: easing || 'ease', fill: 'forwards' };
    if (extra) for (var k in extra) o[k] = extra[k];
    return el.animate(frames, o);
  }
  function hl(pre, sel) {
    $$('.hl', pre).forEach(function (e) { e.classList.remove('hl'); });
    if (sel) $$(sel, pre).forEach(function (e) { e.classList.add('hl'); });
  }

  // ---------- a small Caddy for each scene ----------
  // A copy of the drawing from the opening. It's decoration: every control works the same without it.
  var art = $('#bot svg');
  var minis = [];
  function wait(ms) { return anim(d.createElement('i'), [{ opacity: 0 }, { opacity: 0 }], ms).finished; }
  function Mini(host, w, cls) {
    var el = d.createElement('div'), inn = d.createElement('div');
    el.className = 'minibot' + (cls ? ' ' + cls : ''); el.setAttribute('aria-hidden', 'true');
    inn.className = 'minibot-in';
    inn.appendChild(art.cloneNode(true)); el.appendChild(inn); host.appendChild(el);
    var m = { el: el, x: 0, y: 0, face: 1, host: host };
    m.part = function (n) { return el.querySelector('.b-' + n); };
    m.size = function () { var r = el.getBoundingClientRect(); return { w: r.width, h: r.height }; };
    m.width = function (px) { el.style.width = px + 'px'; };
    if (w) m.width(w);
    m.rel = function (node) { // a rect relative to the host
      var r = node.getBoundingClientRect(), h = host.getBoundingClientRect();
      return { x: r.left - h.left, y: r.top - h.top, w: r.width, h: r.height, r: r.right - h.left, b: r.bottom - h.top, cx: r.left - h.left + r.width / 2, cy: r.top - h.top + r.height / 2 };
    };
    function tf(x, y) { var s = m.size(); return 'translate(' + (x - s.w / 2) + 'px,' + (y - s.h) + 'px)'; }
    m.tf = tf;
    m.place = function (x, y, f) {
      if (f) m.face = f;
      m.x = x; m.y = y;
      el.style.transform = tf(x, y); inn.style.transform = 'scaleX(' + m.face + ')';
    };
    m.squash = function () {
      return anim(inn, [{ transform: 'scaleX(' + m.face + ')' }, { transform: 'scaleX(' + m.face + ') scale(1.08,.9)', offset: .35 }, { transform: 'scaleX(' + m.face + ') scale(.97,1.04)', offset: .7 }, { transform: 'scaleX(' + m.face + ')' }], 280, 'ease-out', { fill: 'none' }).finished;
    };
    m.roll = function (x, y, ms, f) {
      var dx = x - m.x, dy = y - m.y, s = m.size();
      m.face = f || (dx < -2 ? -1 : dx > 2 ? 1 : m.face);
      inn.style.transform = 'scaleX(' + m.face + ')';
      var frames = [{ transform: tf(m.x, m.y) }, { transform: tf(x, y) }];
      if (Math.abs(dy) > 4) frames.splice(1, 0, { transform: tf(m.x + dx / 2, Math.min(m.y, y) - s.h * .35), easing: 'ease-in' });
      anim(m.part('stand'), [{ transform: 'rotate(-55deg)' }, { transform: 'rotate(-55deg)', offset: .85 }, { transform: 'none' }], ms, 'linear', { fill: 'none' });
      anim(m.part('wheel'), [{ transform: 'none' }, { transform: 'rotate(' + (Math.abs(dx) / (s.w * 9 / 160) * 57.3) + 'deg)' }], ms, 'ease-in-out', { fill: 'none' });
      var a = anim(el, frames, ms, Math.abs(dy) > 4 ? 'ease-out' : 'cubic-bezier(.6,0,.3,1)');
      return a.finished.then(function () { m.place(x, y); a.cancel(); m.squash(); });
    };
    // Point the arm (magnet or torch) at a point in the host. The arm hangs at 131deg in the drawing.
    m.aim = function (px, py) {
      var sh = m.rel(m.part('armo').firstElementChild);
      var ax = m.face > 0 ? sh.r : sh.x, ay = sh.y;
      var ang = Math.atan2(py - ay, (px - ax) * m.face) * 57.3;
      if (ang < 0) ang += 360;
      return Math.max(-150, Math.min(90, ang - 131));
    };
    m.point = function (px, py, ms) {
      var r = m.aim(px, py);
      return anim(m.part('armo'), [{ transform: 'rotate(' + r + 'deg)' }], ms || 180, OUT).finished.then(function () { return r; });
    };
    m.tip = function () { return m.rel(m.part(el.classList.contains('torch') ? 'torch' : 'tips')); };
    m.look = function (px, py) {
      var e = m.rel(m.part('lens')), dx = px - e.cx, dy = py - e.cy, l = Math.sqrt(dx * dx + dy * dy) || 1;
      anim(m.part('pupil'), [{ transform: 'translate(' + (dx / l * 3.4 * m.face) + 'px,' + (dy / l * 3.4) + 'px)' }], 120, OUT);
    };
    m.tap = function (ms) {
      return anim(m.part('armw'), [{ transform: 'none' }, { transform: 'rotate(-70deg)', offset: .45 }, { transform: 'rotate(-10deg)', offset: .8 }, { transform: 'none' }], ms || 260, 'ease-in-out', { fill: 'none' }).finished;
    };
    m.rest = function () { ['armo', 'armw', 'pupil', 'head'].forEach(function (n) { m.part(n).getAnimations().forEach(function (a) { a.cancel(); }); }); };
    m.pleased = function () {
      el.classList.add('pleased');
      anim(inn, [{ transform: 'scaleX(' + m.face + ')' }, { transform: 'scaleX(' + m.face + ') translateY(-10px)', offset: .4 }, { transform: 'scaleX(' + m.face + ') scale(1.06,.92)', offset: .75 }, { transform: 'scaleX(' + m.face + ')' }], 340, 'ease-out', { fill: 'none' });
      clearTimeout(m.pt); m.pt = setTimeout(function () { el.classList.remove('pleased'); }, 1800);
    };
    minis.push(m);
    return m;
  }
  // SVG scenes: convert drawing units to pixels in the bench.
  function svgMap(svg, host) {
    var r = svg.getBoundingClientRect(), h = host.getBoundingClientRect(), s = r.width / svg.viewBox.baseVal.width;
    return { s: s, x: function (u) { return r.left - h.left + u * s; }, y: function (v) { return r.top - h.top + v * s; },
      ux: function (px) { return (px - (r.left - h.left)) / s; }, uy: function (py) { return (py - (r.top - h.top)) / s; } };
  }

  // ---------- tabs ----------
  var tabs = $$('.tab'), layouts = {};
  function pick(tab, focus) {
    tabs.forEach(function (t) {
      var on = t === tab;
      t.setAttribute('aria-selected', on); t.tabIndex = on ? 0 : -1;
      d.getElementById(t.getAttribute('aria-controls')).hidden = !on;
    });
    var id = tab.getAttribute('aria-controls');
    if (layouts[id]) layouts[id]();
    if (focus) tab.focus();
  }
  tabs.forEach(function (t, i) {
    t.addEventListener('click', function () { pick(t); });
    t.addEventListener('keydown', function (e) {
      var n = { ArrowRight: 1, ArrowLeft: -1, Home: -i, End: tabs.length - 1 - i }[e.key];
      if (n === undefined) return;
      e.preventDefault();
      pick(tabs[(i + n + tabs.length) % tabs.length], true);
    });
  });

  // ---------- busy port: Caddy pushes your plug in, then moves it to 3211 ----------
  (function () {
    var svg = $('#plugs'), plugB = $('.plugB', svg), sock2 = $('.sock2', svg), note = $('.note', svg), lab = $('.sock1-lab', svg);
    var btn = $('[data-act="port"]'), pre = $('#s-port .log'), bench = $('#s-port .bench'), busy = false, done = false;
    var cad = Mini(bench, 0);
    // Caddy rides on your plug's cable, just behind the plug, and moves with it.
    function spot(dx, dy) { var g = svgMap(svg, bench); return { x: g.x(334 + dx), y: g.y(78 + dy), s: g.s }; }
    function layout() { var p = spot(done ? -60 : 0, done ? 70 : 0); cad.width(66 * p.s); p = spot(done ? -60 : 0, done ? 70 : 0); cad.place(p.x, p.y, 1); }
    layouts['s-port'] = layout;
    // Move Caddy along the same path as the plug (offsets in drawing units).
    function follow(path, ms, easing, extra) {
      var frames = path.map(function (k) { var p = spot(k[0], k[1]); var f = { transform: cad.tf(p.x, p.y) }; if (k[2] !== undefined) f.offset = k[2]; if (k[3]) f.easing = k[3]; return f; });
      return anim(cad.el, frames, ms, easing, extra);
    }
    btn.addEventListener('click', function () {
      if (busy) return;
      if (done) {
        svg.classList.remove('plugs-done'); done = false; hl(pre);
        btn.textContent = 'Plug your app in';
        anim(plugB, [{ transform: 'translate(-60px,70px)' }, { transform: 'none' }], 400, OUT, { fill: 'none' });
        follow([[-60, 70], [0, 0]], 400, OUT, { fill: 'none' });
        layout();
        return;
      }
      busy = true;
      var b = cad.rel($('rect:last-of-type', plugB));
      cad.look(b.cx, b.cy);
      cad.point(b.cx, b.cy + 4, 160).then(function () {
        // It pushes your plug in, hits the plug that's already there, and bounces off.
        var path = [[0, 0], [-74, 0, .45, 'ease-in'], [-66, 0, .55], [-74, 0, .65], [-10, 0]];
        var a = anim(plugB, path.map(function (k) { var f = { transform: k[0] ? 'translate(' + k[0] + 'px,' + k[1] + 'px)' : 'none' }; if (k[2] !== undefined) f.offset = k[2]; if (k[3]) f.easing = k[3]; return f; }), 620, 'ease-out');
        follow(path, 620, 'ease-out');
        anim(note, [{ opacity: 0 }, { opacity: 1, offset: .4 }, { opacity: 1, offset: .8 }, { opacity: 0 }], 1100, 'linear', { delay: 240 });
        anim(lab, [{ fill: '#183a2a' }, { fill: '#c4321f', offset: .3 }, { fill: '#c4321f', offset: .8 }, { fill: '#183a2a' }], 1100, 'linear', { delay: 240 });
        hl(pre, '.why, .chk');
        return a.finished;
      }).then(function () {
        // A second socket clicks in, and Caddy carries the plug there instead.
        anim(sock2, [{ opacity: 0, transform: 'scale(.4)' }, { opacity: 1, transform: 'none' }], 360, CLICK);
        cad.look(spot(-60, 70).x - 40, spot(-60, 70).y);
        var path = [[-10, 0], [-30, 40, undefined, 'ease-in'], [-60, 70]];
        follow(path, 520, CLICK, { delay: 260 });
        return anim(plugB, [{ transform: 'translate(-10px,0)' }, { transform: 'translate(-30px,40px)', easing: 'ease-in' }, { transform: 'translate(-60px,70px)' }], 520, CLICK, { delay: 260 }).finished;
      }).then(function () {
        svg.classList.add('plugs-done');
        $$('.plugB, .sock2', svg).forEach(function (e) { e.getAnimations().forEach(function (x) { x.cancel(); }); });
        done = true;
        cad.el.getAnimations().forEach(function (x) { x.cancel(); });
        layout(); cad.rest(); cad.squash(); cad.pleased();
        hl(pre, '.fixing, .working');
        busy = false; btn.textContent = 'Unplug';
      });
    });
  })();

  // ---------- empty .env value: drop the value in, Caddy pushes it home ----------
  (function () {
    var chip = $('#chip'), slot = $('#slot'), box = $('.envbox'), hint = $('#chip-help'), file = $('.envfile');
    var pre1 = $('#s-env .env1'), pre2 = $('#s-env .env2'), cap = $('#s-env .env-cap'), bench = $('#s-env .bench'), full = false, busy = false;
    var cad = Mini(bench, 56);
    bench.classList.add('has-bot');
    pre2.hidden = true;
    // Caddy waits on top of the .env card.
    function home() { var f = cad.rel(file); return { x: f.r - cad.size().w / 2 - 4, y: f.y }; }
    function layout() { var h = home(); cad.place(h.x, h.y, -1); }
    layouts['s-env'] = layout;
    function words(on) {
      pre1.hidden = on; pre2.hidden = !on;
      cap.textContent = on ? 'Real output: second run, value filled in' : 'Real output: first run, value empty';
      slot.setAttribute('aria-label', on ? 'filled with demo-key' : 'empty value');
      hint.textContent = on ? 'Filled in. Now nothing loads the .env file, so unbotch loads it for that run. Press the value to take it out.' : 'Drag the value into the slot, or press it.';
      hl(on ? pre2 : pre1, on ? '.chk, .fixing, .working' : '.why, .chk');
    }
    function set(on) {
      if (busy) return;
      full = on;
      // FLIP: note where the chip is, move it in the DOM, then slide it from there.
      var r0 = chip.getBoundingClientRect();
      (on ? slot : box).appendChild(chip);
      slot.classList.toggle('full', on);
      var r1 = chip.getBoundingClientRect(), dx = r0.left - r1.left, dy = r0.top - r1.top;
      words(on);
      if (!on) { anim(chip, [{ transform: 'translate(' + dx + 'px,' + dy + 'px)' }, { transform: 'none' }], 380, CLICK, { fill: 'none' }); return; }
      // It lands sticking out a little; Caddy hops down beside it and pushes it home.
      busy = true;
      var into = anim(chip, [{ transform: 'translate(' + dx + 'px,' + dy + 'px)' }, { transform: 'translate(16px,0) rotate(4deg)' }], 340, OUT);
      var c = cad.rel(chip), f = cad.rel(file), w = cad.size().w;
      var side = { x: f.r + w * .42, y: f.b };
      Promise.all([into.finished, cad.roll(side.x, side.y, 360, 1)]).then(function () {
        cad.look(c.r + 16, c.cy);
        return cad.point(c.r + 18, c.cy, 140);
      }).then(function (r) {
        anim(cad.part('armo'), [{ transform: 'rotate(' + r + 'deg)' }, { transform: 'rotate(' + (r - 14) + 'deg)', offset: .5 }, { transform: 'rotate(' + r + 'deg)' }], 260, 'ease-in-out');
        anim(cad.el, [{ transform: cad.tf(side.x, side.y) }, { transform: cad.tf(side.x - 14, side.y), offset: .5 }, { transform: cad.tf(side.x, side.y) }], 260, 'ease-in-out', { fill: 'none' });
        var push = anim(chip, [{ transform: 'translate(16px,0) rotate(4deg)' }, { transform: 'none' }], 300, CLICK, { delay: 90 });
        return push.finished.then(function () { push.cancel(); into.cancel(); });
      }).then(function () {
        cad.rest(); cad.pleased();
        var h = home();
        return wait(300).then(function () { return cad.roll(h.x, h.y, 380, -1); });
      }).then(function () { busy = false; }, function () { busy = false; });
    }
    var drag = null;
    chip.addEventListener('pointerdown', function (e) {
      if (full || busy) return;
      drag = { x: e.clientX, y: e.clientY, id: e.pointerId, moved: false };
      chip.setPointerCapture(e.pointerId);
    });
    chip.addEventListener('pointermove', function (e) {
      if (!drag || e.pointerId !== drag.id) return;
      var dx = e.clientX - drag.x, dy = e.clientY - drag.y;
      if (Math.abs(dx) + Math.abs(dy) > 4) drag.moved = true;
      if (!drag.moved) return;
      chip.classList.add('dragging');
      chip.style.transform = 'translate(' + dx + 'px,' + dy + 'px) rotate(-4deg)';
      var s = slot.getBoundingClientRect();
      slot.classList.toggle('over', e.clientX > s.left - 20 && e.clientX < s.right + 20 && e.clientY > s.top - 20 && e.clientY < s.bottom + 20);
    });
    function end() {
      if (!drag) return;
      var moved = drag.moved, over = slot.classList.contains('over');
      drag = null; chip.classList.remove('dragging'); slot.classList.remove('over');
      if (!moved) return; // a plain press is handled by click
      chip.dataset.dragged = '1';
      if (over) { set(true); chip.style.transform = ''; return; }
      var from = chip.style.transform; chip.style.transform = '';
      anim(chip, [{ transform: from }, { transform: 'none' }], 300, OUT, { fill: 'none' });
    }
    chip.addEventListener('pointerup', end);
    chip.addEventListener('pointercancel', end);
    chip.addEventListener('click', function () {
      if (chip.dataset.dragged) { delete chip.dataset.dragged; return; }
      set(!full);
      chip.focus();
    });
    hl(pre1, '.why, .chk');
  })();

  // ---------- wrong Python: Caddy swaps the cog ----------
  (function () {
    var svg = $('#cogs'), btn = $('[data-act="py"]'), pre = $('#s-py .log'), bench = $('#s-py .bench');
    var big = $('.cog-big', svg), good = $('.cog-good', svg);
    var pBad = $('.pos-bad', svg), pGood = $('.pos-good', svg), goodLab = $('.good-lab', svg), badLab = $('.bad-lab', svg);
    var spins = [], done = false, busy = false, jam = null;
    var cad = Mini(bench, 0);
    // Caddy stands on the shelf, beside the right cog.
    function layout() { var g = svgMap(svg, bench); cad.width(64 * g.s); cad.place(g.x(326), g.y(197.5), 1); }
    layouts['s-py'] = layout;
    function jamWiggle() {
      // The wrong teeth don't mesh: the big cog only twitches.
      if (calm.matches) return;
      jam = big.animate([{ transform: 'rotate(0deg)' }, { transform: 'rotate(4deg)', offset: .1 }, { transform: 'rotate(-1deg)', offset: .18 }, { transform: 'rotate(0deg)', offset: .25 }, { transform: 'rotate(0deg)' }], { duration: 2200, iterations: Infinity });
    }
    function spin() {
      if (calm.matches) return;
      spins = [big.animate([{ transform: 'rotate(0deg)' }, { transform: 'rotate(360deg)' }], { duration: 9000, iterations: Infinity }),
        good.animate([{ transform: 'rotate(37.6deg)' }, { transform: 'rotate(' + (37.6 - 360 * 12 / 7) + 'deg)' }], { duration: 9000, iterations: Infinity })];
    }
    jamWiggle();
    hl(pre, '.why, .chk');
    // The magnet pulls a cog onto its face: returns the cog's spot there, in drawing units.
    function grab(pos, from, rot) {
      var g = svgMap(svg, bench), t = cad.tip(), r = cad.rel(pos.firstElementChild);
      var vx = r.cx - t.cx, vy = r.cy - t.cy, l = Math.sqrt(vx * vx + vy * vy) || 1, k = r.w * .5;
      var at = [g.ux(t.cx + vx / l * k), g.uy(t.cy + vy / l * k)];
      var a = anim(pos, [{ transform: 'translate(' + from[0] + 'px,' + from[1] + 'px)' }, { transform: 'translate(' + at[0] + 'px,' + at[1] + 'px) rotate(' + rot + 'deg)' }], 300, CLICK);
      anim(cad.part('armo'), [{ transform: 'rotate(' + cad.aim(r.cx, r.cy) + 'deg)' }, { transform: 'rotate(' + (cad.aim(r.cx, r.cy) + 8) + 'deg)', offset: .6 }, { transform: 'rotate(' + cad.aim(r.cx, r.cy) + 'deg)' }], 300, 'ease-out');
      return a.finished.then(function () { return at; });
    }
    btn.addEventListener('click', function () {
      if (busy) return;
      if (done) {
        spins.forEach(function (a) { a.cancel(); }); spins = [];
        svg.classList.remove('cogs-done'); done = false; btn.textContent = 'Swap the cog';
        jamWiggle(); hl(pre, '.why, .chk');
        return;
      }
      busy = true;
      if (jam) { jam.cancel(); jam = null; }
      var b = cad.rel(pBad.firstElementChild);
      cad.look(b.cx, b.cy);
      anim(badLab, [{ opacity: 1 }, { opacity: 0 }], 200);
      // 1. The magnet pulls the wrong cog out, and Caddy flings it away.
      cad.point(b.cx, b.cy, 180).then(function () { return grab(pBad, [183, 110], 20); }).then(function (at) {
        anim(cad.part('armo'), [{ transform: 'rotate(' + (cad.aim(b.cx, b.cy) - 60) + 'deg)' }], 160, 'ease-in');
        return anim(pBad, [{ transform: 'translate(' + at[0] + 'px,' + at[1] + 'px) rotate(20deg)' }, { transform: 'translate(300px,-30px) rotate(-200deg)', opacity: 0 }], 380, 'ease-in').finished;
      }).then(function () {
        // 2. It picks up the right cog from the shelf and flicks it into the gap.
        var r = cad.rel(pGood.firstElementChild);
        cad.look(r.cx, r.cy);
        anim(goodLab, [{ opacity: 1 }, { opacity: 0 }], 200);
        return cad.point(r.cx, r.cy, 160).then(function () { return grab(pGood, [262, 166], 30); });
      }).then(function (at) {
        var g = svgMap(svg, bench);
        cad.look(g.x(183), g.y(110));
        anim(cad.part('armo'), [{ transform: 'rotate(' + cad.aim(g.x(183), g.y(110)) + 'deg)' }, { transform: 'rotate(0deg)' }], 520, OUT);
        return anim(pGood, [{ transform: 'translate(' + at[0] + 'px,' + at[1] + 'px) rotate(30deg)' }, { transform: 'translate(220px,40px) rotate(10deg)', easing: 'ease-in' }, { transform: 'translate(183px,110px)' }], 520, CLICK).finished;
      }).then(function () {
        svg.classList.add('cogs-done');
        [pBad, pGood, badLab, goodLab].forEach(function (e) { e.getAnimations().forEach(function (x) { x.cancel(); }); });
        cad.rest(); cad.pleased();
        spin(); hl(pre, '.fixing, .working');
        busy = false; done = true; btn.textContent = 'Put the wrong one back';
      });
    });
  })();

  // ---------- the torch behind the panel: Caddy holds it ----------
  (function () {
    var plate = $('#plate'), lift = $('#lift'), box = $('.torchbox'), x = .3, y = .2;
    var cad = Mini(box, 58, 'torch'), cx = 0, target = 0, raf = 0, ready = false;
    // Caddy rolls along under the panel, aiming the torch at the light.
    function ground() { var p = cad.rel(plate); return p.b + cad.size().h + 14; }
    function lightAt() { var p = cad.rel(plate); return { x: p.x + x * p.w, y: p.y + y * p.h }; }
    function range(v) {
      var p = cad.rel(plate), w = cad.size().w, l = cad.rel(lift);
      var min = Math.max(p.x + w / 2, l.y > p.b && l.y < ground() ? l.r + w / 2 + 8 : 0);
      return Math.max(min, Math.min(p.r - w / 2, v));
    }
    function aim() {
      var L = lightAt();
      cad.place(cx, ground(), L.x < cx - 4 ? 1 : L.x > cx + 4 ? -1 : cad.face);
      cad.part('armo').style.transform = 'rotate(' + cad.aim(L.x, L.y) + 'deg)';
      var e = cad.rel(cad.part('lens')), dx = L.x - e.cx, dy = L.y - e.cy, l = Math.sqrt(dx * dx + dy * dy) || 1;
      cad.part('pupil').style.transform = 'translate(' + (dx / l * 3.4 * cad.face) + 'px,' + (dy / l * 3.4) + 'px)';
    }
    function step() {
      var dx = target - cx;
      cx += Math.abs(dx) < .5 ? dx : dx * .18;
      cad.part('wheel').style.transform = 'rotate(' + (cx * 2.2) + 'deg)';
      aim();
      raf = Math.abs(target - cx) > .5 ? requestAnimationFrame(step) : 0;
    }
    function follow() {
      if (!ready) return;
      var L = lightAt();
      // The torch points across, so Caddy stands a little to the side of the light.
      target = range(L.x + (L.x > cad.rel(plate).cx ? -60 : 60));
      if (calm.matches) { cx = target; aim(); return; }
      if (!raf) raf = requestAnimationFrame(step);
    }
    function put(px, py) {
      var r = plate.getBoundingClientRect();
      x = Math.max(0, Math.min(1, px)); y = Math.max(0, Math.min(1, py));
      plate.style.setProperty('--x', (x * r.width) + 'px');
      plate.style.setProperty('--y', (y * r.height) + 'px');
      follow();
    }
    function at(e) { var r = plate.getBoundingClientRect(); put((e.clientX - r.left) / r.width, (e.clientY - r.top) / r.height); }
    plate.addEventListener('pointermove', at);
    plate.addEventListener('pointerdown', at);
    plate.addEventListener('keydown', function (e) {
      var r = plate.getBoundingClientRect(), s = 28;
      var m = { ArrowLeft: [-s, 0], ArrowRight: [s, 0], ArrowUp: [0, -s], ArrowDown: [0, s] }[e.key];
      if (!m) return;
      e.preventDefault();
      put(x + m[0] / r.width, y + m[1] / r.height);
    });
    lift.addEventListener('click', function () {
      var on = plate.classList.toggle('lifted');
      lift.textContent = on ? 'Put the panel back' : 'Lift the panel';
      if (on) cad.pleased();
    });
    function layout() { ready = true; var L = lightAt(); cx = target = range(L.x + 60); aim(); }
    box.classList.add('has-bot');
    put(x, y); layout();
    addEventListener('resize', function () { put(x, y); layout(); });
  })();

  // ---------- the score: 30 parts in a tray, 13 stamped ----------
  (function () {
    // The parts are in the page (from docs/scores/scan-scores.md); this only shows what each one is.
    var tray = $('#tray'), info = $('#tray-info'), parts = $$('.part', tray);
    parts.forEach(function (b) {
      var lab = b.getAttribute('aria-label'), k = lab.lastIndexOf(': ');
      var name = lab.slice(0, k), verdict = lab.slice(k + 2), why = b.dataset.why;
      function show() {
        parts.forEach(function (x) { x.setAttribute('aria-pressed', x === b); });
        info.textContent = '';
        var n = d.createElement('b'); n.textContent = name;
        info.appendChild(n);
        info.appendChild(d.createTextNode(' (set ' + b.dataset.set + '): ' + verdict + (why ? '. ' + why + '.' : '.')));
      }
      b.addEventListener('click', show);
      b.addEventListener('mouseenter', show);
      b.addEventListener('focus', show);
    });
    // One Tab stop for the whole tray; arrow keys move between parts.
    function cols() { return getComputedStyle(tray).gridTemplateColumns.split(' ').length; }
    parts.forEach(function (b, i) {
      b.tabIndex = i ? -1 : 0;
      b.addEventListener('focus', function () { parts.forEach(function (x) { x.tabIndex = x === b ? 0 : -1; }); });
      b.addEventListener('keydown', function (e) {
        var n = { ArrowRight: 1, ArrowLeft: -1, ArrowDown: cols(), ArrowUp: -cols(), Home: -i, End: parts.length - 1 - i }[e.key];
        if (n === undefined) return;
        e.preventDefault();
        var j = i + n;
        if (j >= 0 && j < parts.length) parts[j].focus();
      });
    });
    // Caddy rides along the top of the tray and stamps the 13 that were fully right.
    var wrap = $('.tray-wrap'), cad = Mini(wrap, 54), moving = false;
    wrap.classList.add('has-bot');
    function lane() { var t = cad.rel(tray), w = cad.size().w; return { y: t.y - 2, x0: t.x + w / 2, x1: t.r - w / 2 }; }
    function park() { if (moving) return; var l = lane(); cad.place(l.x1, l.y, -1); }
    park();
    addEventListener('resize', park);
    if (calm.matches || !('IntersectionObserver' in window)) return;
    parts.forEach(function (b) { b.style.opacity = 0; });
    var io = new IntersectionObserver(function (es) {
      if (!es[0].isIntersecting) return;
      io.disconnect();
      // The parts drop into the tray first.
      parts.forEach(function (b, i) {
        b.animate([{ opacity: 0, transform: 'translateY(-40px) rotate(' + ((i * 47) % 60 - 30) + 'deg)' }, { opacity: 1, transform: 'none' }], { duration: 420, delay: i * 28, easing: CLICK, fill: 'backwards' });
        b.style.opacity = '';
      });
      // Then Caddy rolls across, and its wrench stamps each part as it passes over the column.
      var l = lane(), w = cad.size().w, start = 950, dur = 2400, reach = w * .36;
      moving = true;
      cad.place(l.x0, l.y, 1);
      var a = anim(cad.el, [{ transform: cad.tf(l.x0, l.y) }, { transform: cad.tf(l.x1, l.y) }], dur, 'linear', { delay: start });
      anim(cad.part('wheel'), [{ transform: 'none' }, { transform: 'rotate(' + ((l.x1 - l.x0) / (w * 9 / 160) * 57.3) + 'deg)' }], dur, 'linear', { delay: start, fill: 'none' });
      anim(cad.part('stand'), [{ transform: 'rotate(-55deg)' }, { transform: 'rotate(-55deg)' }], dur, 'linear', { delay: start, fill: 'none' });
      var cols = {};
      parts.forEach(function (b) {
        var st = $('.stamp', b);
        if (!st) return;
        var r = cad.rel(b), k = Math.round(r.cx);
        var t = start + Math.max(0, Math.min(1, (r.cx - reach - l.x0) / (l.x1 - l.x0))) * dur;
        st.animate([{ opacity: 0, transform: 'scale(2.2)' }, { opacity: 1, transform: 'scale(.9)', offset: .7 }, { opacity: 1, transform: 'none' }], { duration: 260, delay: t + 90, easing: 'ease-in', fill: 'backwards' });
        if (!cols[k]) { cols[k] = 1; anim(cad.part('armw'), [{ transform: 'none' }, { transform: 'rotate(-75deg)', offset: .4 }, { transform: 'rotate(10deg)', offset: .75 }, { transform: 'none' }], 240, 'ease-in-out', { delay: t - 60, fill: 'none' }); }
      });
      a.finished.then(function () { a.cancel(); moving = false; park(); cad.squash(); cad.pleased(); });
    }, { threshold: .35 });
    io.observe(tray);
  })();

  // ---------- copy the go install line ----------
  (function () {
    var btn = $('#copy'), code = $('#goget'), msg = $('#copied');
    btn.addEventListener('click', function () {
      var txt = code.textContent;
      function selectIt() { var r = d.createRange(); r.selectNodeContents(code); var s = getSelection(); s.removeAllRanges(); s.addRange(r); msg.textContent = 'Selected: press Ctrl+C (or Cmd+C) to copy.'; }
      if (navigator.clipboard && window.isSecureContext) navigator.clipboard.writeText(txt).then(function () { msg.textContent = 'Copied.'; btn.textContent = 'Copied'; setTimeout(function () { btn.textContent = 'Copy'; }, 1600); }, selectIt);
      else selectIt();
    });
  })();

  // Show the first scene, and keep each scene's Caddy in place when the page is resized.
  pick(tabs[0]);
  addEventListener('resize', function () { tabs.forEach(function (t) { var id = t.getAttribute('aria-controls'); if (t.getAttribute('aria-selected') === 'true' && layouts[id]) layouts[id](); }); });

  // ---------- pause what moves when it's off screen ----------
  if ('IntersectionObserver' in window) {
    var watch = new IntersectionObserver(function (es) {
      es.forEach(function (e) {
        e.target.getAnimations({ subtree: true }).forEach(function (a) {
          if (e.isIntersecting) { if (a.playState === 'paused') a.play(); } else if (a.playState === 'running') a.pause();
        });
      });
    });
    $$('.sec').forEach(function (s) { watch.observe(s); });
  }
})();
