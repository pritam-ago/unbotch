// The staged opening: Caddy fixes the botched page by hand. Without JS the page is already fixed.
(function () {
  'use strict';
  var d = document, root = d.documentElement;
  if (!root.classList.contains('js')) return;
  var $ = function (s) { return d.querySelector(s); };
  var hero = $('#hero'), bot = $('#bot'), botIn = $('#bot-in'), term = $('#term'), out = $('#term-out');
  var runBtn = $('#run'), againBtn = $('#again'), errEl = $('#err'), fall = $('#fall'), p2 = $('#p2');
  var pill = d.querySelector('#err .bad'), started = 0;
  var logo = $('#logo'), gh = $('#gh'), panels = $('#panels'), bolt = $('#bolt'), tapes = $('#tapes');
  var part = function (n) { return bot.querySelector('.b-' + n); };
  var calm = matchMedia('(prefers-reduced-motion: reduce)');
  var phone = matchMedia('(max-width: 760px)');
  var touch = matchMedia('(hover: none) and (pointer: coarse)').matches;
  var CLICK = 'cubic-bezier(.34, 1.56, .64, 1)', OUT = 'cubic-bezier(.2, .8, .3, 1)', INOUT = 'cubic-bezier(.6, 0, .3, 1)';

  var LINES = [
    ['port', 'port 3000 is busy', 'now 3001'],
    ['letter', 'a letter fell off', 'back in'],
    ['heading', 'heading out of line', 'straight'],
    ['panel', 'panel 2 hangs loose', 'bolted'],
    ['chrome', 'logo, button crooked', 'straight'],
  ];
  var FIXES = ['port', 'letter', 'logo', 'heading', 'panel', 'github'];

  var state = 'botched', token = 0, ours = [], pos = { x: 0, y: 0 }, face = 1, idleTimer = 0;
  var clock = d.createElement('i');
  var ABORT = {};

  // ---------- helpers ----------
  function anim(el, frames, ms, easing, extra) {
    var o = { duration: calm.matches ? 1 : ms, easing: easing || 'ease', fill: 'forwards' };
    if (extra) for (var k in extra) o[k] = extra[k];
    var a = el.animate(frames, o);
    ours.push(a);
    return a;
  }
  function done(a, t) { return a.finished.then(function () { check(t); }, function () { throw ABORT; }); }
  function wait(ms, t) { return done(anim(clock, [{ opacity: 0 }, { opacity: 0 }], ms), t); }
  function check(t) { if (t !== token) throw ABORT; }
  function rel(el) {
    var r = el.getBoundingClientRect(), h = hero.getBoundingClientRect();
    return { x: r.left - h.left, y: r.top - h.top, w: r.width, h: r.height, r: r.right - h.left, b: r.bottom - h.top, cx: r.left - h.left + r.width / 2, cy: r.top - h.top + r.height / 2 };
  }
  function ok(name) { root.classList.add('ok-' + name); }
  // Animate from the botched look to straight, then let the ok- class hold it.
  function straighten(el, name, ms, t, delay) {
    var from = getComputedStyle(el).transform;
    var a = anim(el, [{ transform: from === 'none' ? 'none' : from }, { transform: 'none' }], ms, CLICK, { delay: delay || 0 });
    return done(a, t).then(function () { ok(name); a.cancel(); });
  }
  function visible(el) {
    var r = el.getBoundingClientRect();
    return r.bottom > 40 && r.top < innerHeight - 40;
  }

  // ---------- the terminal ----------
  function printProblems() {
    out.textContent = '';
    LINES.forEach(function (l) {
      var s = d.createElement('span');
      s.className = 'tl'; s.dataset.id = l[0];
      s.innerHTML = '<b>✕</b> ' + l[1] + '<span class="res"></span>\n';
      s.hidden = true;
      out.appendChild(s);
    });
  }
  function showLine(i) { var s = out.children[i]; if (s) s.hidden = false; }
  function markLine(id) {
    var s = out.querySelector('[data-id="' + id + '"]');
    if (!s || s.classList.contains('ok')) return;
    var l = LINES.filter(function (x) { return x[0] === id; })[0];
    s.hidden = false; s.classList.add('ok');
    s.firstChild.textContent = '✓';
    s.querySelector('.res').textContent = ': ' + l[2];
  }
  function finishLine() {
    if (out.querySelector('.done')) return;
    var s = d.createElement('span'); s.className = 'tl done'; s.textContent = 'ready   your project works again';
    out.appendChild(s);
  }

  // ---------- Caddy ----------
  function size() { var r = bot.getBoundingClientRect(); return { w: r.width || 120, h: r.height || 120 }; }
  function place(x, y, f) {
    var s = size();
    pos = { x: x, y: y };
    if (f) face = f;
    bot.style.transform = 'translate(' + (x - s.w / 2) + 'px,' + (y - s.h) + 'px)';
    botIn.style.transform = 'scaleX(' + face + ')';
  }
  function setPart(n, tf) { part(n).style.transform = tf; }
  function look(el, t) {
    // The eye looks first, then the head leans a little toward it.
    var e = part('lens').getBoundingClientRect(), r = el.getBoundingClientRect();
    var dx = (r.left + r.width / 2) - (e.left + e.width / 2), dy = (r.top + r.height / 2) - (e.top + e.height / 2);
    var len = Math.sqrt(dx * dx + dy * dy) || 1;
    var px = dx / len * 3.4 * face, py = dy / len * 3.4;
    var a = anim(part('pupil'), [{ transform: 'translate(' + px + 'px,' + py + 'px)' }], 140, OUT);
    anim(part('head'), [{ transform: 'rotate(' + Math.max(-12, Math.min(12, px * 2.4)) + 'deg)' }], 260, OUT, { delay: 80 });
    return done(a, t);
  }
  function squash(t) {
    return done(anim(botIn, [
      { transform: 'scaleX(' + face + ') scale(1,1)' },
      { transform: 'scaleX(' + face + ') scale(1.08,.9)', offset: .35 },
      { transform: 'scaleX(' + face + ') scale(.97,1.04)', offset: .7 },
      { transform: 'scaleX(' + face + ') scale(1,1)' }], 300, 'ease-out'), t);
  }
  function roll(x, y, ms, t) {
    var s = size(), from = pos, dx = x - from.x, dy = y - from.y;
    var f = dx < -2 ? -1 : dx > 2 ? 1 : face;
    face = f; botIn.style.transform = 'scaleX(' + f + ')';
    anim(part('stand'), [{ transform: 'rotate(-55deg)' }], 140, OUT);
    anim(part('torso'), [{ transform: 'rotate(0deg)' }], 140, OUT);
    var t0 = 'translate(' + (from.x - s.w / 2) + 'px,' + (from.y - s.h) + 'px)';
    var t1 = 'translate(' + (x - s.w / 2) + 'px,' + (y - s.h) + 'px)';
    var frames = [{ transform: t0 }, { transform: t1 }];
    if (phone.matches && !bot.classList.contains('out')) setTimeout(function () { bot.classList.add('out'); }, ms * .5);
    if (Math.abs(dy) > 4) {
      var top = Math.min(from.y, y) - s.h * .45;
      frames = [{ transform: t0 }, { transform: 'translate(' + (from.x + dx * .5 - s.w / 2) + 'px,' + (top - s.h) + 'px)', easing: 'ease-in' }, { transform: t1 }];
    }
    var turns = Math.abs(dx) / (s.w * 9 / 160) * 57.3;
    anim(part('wheel'), [{ transform: 'rotate(0deg)' }, { transform: 'rotate(' + turns + 'deg)' }], ms, INOUT);
    var a = anim(bot, frames, ms, Math.abs(dy) > 4 ? 'ease-out' : INOUT);
    return done(a, t).then(function () {
      place(x, y, f); a.cancel();
      bot.classList.add('out'); // clear of the terminal now, so it can pass in front of things
      anim(part('stand'), [{ transform: 'rotate(0deg)' }], 160, CLICK);
      anim(part('torso'), [{ transform: 'rotate(4deg)' }], 260, CLICK, { delay: 60 });
      squash(t).catch(function () {});
    });
  }

  // ---------- where things are ----------
  function ground() { return phone.matches ? rel(term).y : rel(panels).y; }
  function startSpot() {
    var tr = rel(term), s = size();
    return phone.matches ? { x: tr.x + s.w / 2 + 24, y: tr.y + s.h + 10 } : { x: tr.x + s.w / 2 + 18, y: rel(panels).y };
  }
  function parkSpot() {
    var tr = rel(term), s = size();
    return phone.matches ? { x: tr.r - s.w / 2 - 6, y: tr.y } : { x: tr.x + s.w * .3, y: tr.b + 4 };
  }
  function layoutFall() {
    // Where the fallen letter lies: on the shelf the robot stands on, away from the error.
    fall.style.setProperty('--fall', 'none');
    root.classList.add('ok-letter');
    var home = rel(fall);
    root.classList.remove('ok-letter');
    fall.style.removeProperty('--fall');
    var g = ground();
    var tx = phone.matches ? rel(term).x + 30 : rel(panels).x + 56;
    var ty = g - home.w / 2 - 3;
    fall.style.setProperty('--fall', 'translate(' + (tx - home.cx) + 'px,' + (ty - home.cy) + 'px) rotate(97deg)');
  }

  // ---------- the tape ----------
  function tapePath(pts) { return 'M' + pts.map(function (p) { return p[0] + ' ' + p[1]; }).join(' L'); }
  function shootTape(pts, ms, t) {
    var dd = tapePath(pts);
    ['tape-reveal', 'tape-edge', 'tape-strip', 'tape-ticks'].forEach(function (id) { d.getElementById(id).setAttribute('d', dd); });
    var rev = d.getElementById('tape-reveal'), len = rev.getTotalLength();
    rev.style.strokeDasharray = len + ' ' + len;
    var a = pts[pts.length - 2], b = pts[pts.length - 1];
    var vx = b[0] - a[0], vy = b[1] - a[1], l = Math.sqrt(vx * vx + vy * vy) || 1;
    var nx = -vy / l * 7, ny = vx / l * 7;
    var hook = d.getElementById('tape-hook');
    hook.setAttribute('d', 'M' + (b[0] - nx) + ' ' + (b[1] - ny) + ' L' + (b[0] + nx) + ' ' + (b[1] + ny));
    hook.style.opacity = 0;
    tapes.style.display = 'block';
    var r = anim(rev, [{ strokeDashoffset: len }, { strokeDashoffset: 0 }], ms, 'cubic-bezier(.2,.9,.3,1)');
    return done(r, t).then(function () { hook.style.opacity = 1; return { rev: rev, len: len, hook: hook, anim: r }; });
  }
  function pullTape(tp, ms, t) {
    tp.hook.style.opacity = 0;
    var a = anim(tp.rev, [{ strokeDashoffset: 0 }, { strokeDashoffset: tp.len }], ms, 'ease-in');
    return done(a, t).then(function () { tapes.style.display = 'none'; tp.anim.cancel(); a.cancel(); });
  }
  function tapeMouth() { var h = rel(part('hook')); return [h.cx, h.cy]; }

  // ---------- the fixes ----------
  var steps = {
    port: function (t) {
      var e = rel(pill), tr = rel(term), w = size().w;
      var x = phone.matches ? tr.x + tr.w * .6 : e.r + w / 2 + 4;
      return roll(x, ground(), 540, t)
        .then(function () { return look(pill, t); })
        .then(function () {
          anim(part('lens'), [{ transform: 'scale(1)' }, { transform: 'scale(1.2)' }], 200, CLICK);
          return wait(180, t);
        })
        .then(function () {
          anim(part('lens'), [{ transform: 'scale(1)' }], 160, OUT);
          return done(anim(part('armw'), [{ transform: 'rotate(-110deg)' }], 170, OUT), t);
        })
        .then(function () { return done(anim(part('armw'), [{ transform: 'rotate(-30deg)' }], 100, 'ease-in'), t); })
        .then(function () {
          anim(part('armw'), [{ transform: 'rotate(0deg)' }], 260, CLICK);
          spark();
          return done(anim(errEl.querySelector('.roll'), [{ transform: 'translateY(0)' }, { transform: 'translateY(-1.3em)' }], 240, CLICK), t);
        })
        .then(function () {
          ok('port'); markLine('port');
          anim(errEl, [{ transform: 'scale(.94)' }, { transform: 'scale(1)' }], 260, CLICK, { fill: 'none' });
        });
    },
    letter: function (t) {
      return look(fall, t).then(function () {
        var f = rel(fall);
        anim(part('armo'), [{ transform: 'rotate(' + (f.cx < pos.x === (face > 0) ? 40 : -40) + 'deg)' }], 200, OUT);
        return wait(90, t);
      }).then(function () {
        var from = getComputedStyle(fall).transform;
        var a = anim(fall, [{ transform: from }, { transform: 'translate(0,-26px) rotate(-12deg)', offset: .6 }, { transform: 'none' }], 480, 'ease-in-out');
        var g = straighten(logo, 'logo', 400, t, 120);
        return Promise.all([done(a, t).then(function () { ok('letter'); a.cancel(); }), g]);
      }).then(function () {
        anim(part('armo'), [{ transform: 'rotate(0deg)' }], 240, CLICK);
        markLine('letter');
      });
    },
    heading: function (t) {
      var h = $('#h .orig');
      return look(h, t).then(function () {
        var m = tapeMouth(), r = rel(h), y = r.b + 4;
        var pts = phone.matches ? [m, [m[0], y], [r.x - 4, y]] : [m, [r.r + 14, y], [r.x - 6, y]];
        return shootTape(pts, 300, t);
      }).then(function (tp) {
        var lines = h.querySelectorAll('.ln');
        var all = Array.prototype.map.call(lines, function (ln, i) {
          var from = getComputedStyle(ln).transform;
          var a = anim(ln, [{ transform: from }, { transform: 'none' }], 380, CLICK, { delay: i * 70 });
          return done(a, t).then(function () { return a; });
        });
        return Promise.all(all).then(function (as) {
          ok('heading'); as.forEach(function (a) { a.cancel(); });
          markLine('heading');
          pullTape(tp, 200, t).catch(function () {});
        });
      });
    },
    panel: function (t) {
      root.classList.add('ok-panel');
      var p = rel(p2);
      root.classList.remove('ok-panel');
      // On a phone the panels are stacked, so Caddy stands on panel 2 itself.
      var x = phone.matches ? p.r - size().w / 2 - 4 : Math.min(p.cx, rel(panels).r - size().w / 2);
      return roll(x, phone.matches ? p.y : rel(panels).y, 460, t)
        .then(function () { return look(p2, t); })
        .then(function () { return done(anim(part('lid'), [{ transform: 'rotate(-24deg)' }], 140, OUT), t); })
        .then(function () {
          // The bolt hops out of the box and lands where panel 2's missing corner bolt goes.
          root.classList.add('ok-panel');
          var target = rel(p2);
          root.classList.remove('ok-panel');
          var lid = rel(part('lid'));
          var bx = lid.cx - 7, by = lid.y - 7, tx = target.r - 20, ty = target.y + 5;
          bolt.style.display = 'block';
          var a = anim(bolt, [
            { transform: 'translate(' + bx + 'px,' + by + 'px) rotate(0deg)' },
            { transform: 'translate(' + (bx + tx) / 2 + 'px,' + (Math.min(by, ty) - 60) + 'px) rotate(200deg)', easing: 'ease-in' },
            { transform: 'translate(' + tx + 'px,' + ty + 'px) rotate(360deg)' }], 420, 'ease-out');
          anim(part('lid'), [{ transform: 'rotate(0deg)' }], 240, CLICK, { delay: 180 });
          return Promise.all([done(a, t).then(function () { return a; }), straighten(p2, 'panel', 420, t, 220)]);
        })
        .then(function (r) {
          var a = r[0];
          markLine('panel');
          anim(bolt, [{ transform: getComputedStyle(bolt).transform }, { transform: getComputedStyle(bolt).transform + ' rotate(180deg)' }], 200, OUT)
            .finished.then(function () { bolt.style.display = 'none'; a.cancel(); }, function () {});
        });
    },
    github: function (t) {
      var pk = parkSpot();
      return roll(pk.x, pk.y, 560, t)
        .then(function () { return look(gh, t); })
        .then(function () {
          var m = tapeMouth(), g = rel(gh);
          return shootTape([m, [g.x + 10, g.b - 2]], 280, t);
        })
        .then(function (tp) {
          return straighten(gh, 'github', 300, t).then(function () { markLine('chrome'); pullTape(tp, 180, t).catch(function () {}); });
        });
    },
  };
  function spark() {
    var s = part('spark'); s.style.display = 'inline';
    anim(s, [{ opacity: 1 }, { opacity: 0 }], 320, 'ease-out').finished.then(function () { s.style.display = ''; }, function () {});
  }

  // ---------- running it ----------
  function order() {
    // On-screen fixes first; the rest wait until they come into view.
    var list = [['port', errEl], ['letter', fall], ['heading', $('#h')], ['panel', p2], ['github', gh]];
    return list;
  }
  function start() {
    if (state !== 'botched') return;
    if (calm.matches) { finish(); return; }
    state = 'running';
    started = performance.now();
    var t = ++token;
    root.classList.add('running');
    runBtn.textContent = 'Press again to skip';
    printProblems();
    var sp = startSpot();
    bot.classList.remove('out', 'asleep', 'pleased');
    bot.classList.add('shown');
    place(sp.x, sp.y, -1);
    var lineAnims = LINES.map(function (l, i) { return wait(90 * (i + 1), t).then(function () { showLine(i); }); });
    var queue = order();
    wait(200, t)
      .then(function () { return next(); })
      .then(function () { return Promise.all(lineAnims); })
      .catch(function (e) { if (e !== ABORT) { console.error(e); finish(); } });

    function next() {
      check(t);
      if (!queue.length) return wrapUp();
      var pick = -1;
      for (var i = 0; i < queue.length; i++) if (visible(queue[i][1])) { pick = i; break; }
      if (pick < 0) {
        // Nothing left on screen: park, then carry on when the visitor scrolls to the rest.
        return parkIfNeeded(t).then(function () { return whenVisible(queue.map(function (q) { return q[1]; }), t); }).then(next);
      }
      var job = queue.splice(pick, 1)[0][0];
      return steps[job](t).then(next);
    }
  }
  function parkIfNeeded(t) {
    var pk = parkSpot();
    if (Math.abs(pos.x - pk.x) < 4 && Math.abs(pos.y - pk.y) < 4) return Promise.resolve();
    return roll(pk.x, pk.y, 560, t);
  }
  function whenVisible(els, t) {
    return new Promise(function (res, rej) {
      function tick() {
        if (t !== token) { removeEventListener('scroll', tick); rej(ABORT); return; }
        for (var i = 0; i < els.length; i++) if (visible(els[i])) { removeEventListener('scroll', tick); res(); return; }
      }
      addEventListener('scroll', tick, { passive: true });
    });
  }
  function wrapUp() {
    var t = token;
    return parkIfNeeded(t).then(function () {
      anim(part('head'), [{ transform: 'rotate(0deg)' }], 200, OUT);
      anim(part('pupil'), [{ transform: 'translate(0,0)' }], 200, OUT);
      bot.classList.add('pleased');
      return done(anim(botIn, [
        { transform: 'scaleX(' + face + ') translateY(0)' },
        { transform: 'scaleX(' + face + ') translateY(-14px)', offset: .4 },
        { transform: 'scaleX(' + face + ') translateY(0) scale(1.06,.92)', offset: .75 },
        { transform: 'scaleX(' + face + ') translateY(0)' }], 380, 'ease-out'), t);
    }).then(function () { finish(); });
  }
  function finish() {
    token++;
    ours.forEach(function (a) { try { a.cancel(); } catch (e) {} });
    ours = [];
    if (!out.querySelector('.tl')) printProblems();
    FIXES.forEach(ok);
    LINES.forEach(function (l, i) { showLine(i); markLine(l[0]); });
    finishLine();
    tapes.style.display = 'none'; bolt.style.display = 'none';
    ['stand', 'torso', 'armw', 'armo', 'lid', 'head', 'pupil', 'wheel', 'lens'].forEach(function (n) { setPart(n, ''); });
    var pk = parkSpot();
    bot.classList.add('shown', 'out', 'pleased');
    place(pk.x, pk.y, -1);
    root.classList.remove('running', 'botched');
    root.classList.add('done');
    if (state === 'running') window.__openingMs = Math.round(performance.now() - started);
    state = 'done';
    runBtn.hidden = true; againBtn.hidden = false;
    if (d.activeElement === runBtn || d.activeElement === d.body || d.activeElement === term) againBtn.focus();
    resetIdle();
  }
  function breakIt() {
    token++;
    ours.forEach(function (a) { try { a.cancel(); } catch (e) {} });
    ours = [];
    FIXES.forEach(function (n) { root.classList.remove('ok-' + n); });
    root.classList.remove('done', 'running');
    root.classList.add('botched');
    bot.classList.remove('shown', 'out', 'pleased', 'asleep');
    out.textContent = '';
    state = 'botched';
    layoutFall();
    runBtn.textContent = touch ? 'Tap to fix it' : 'Press Enter to fix it';
    runBtn.hidden = false; againBtn.hidden = true;
    runBtn.focus();
  }

  // ---------- falling asleep ----------
  function resetIdle() {
    if (bot.classList.contains('asleep')) bot.classList.remove('asleep');
    clearTimeout(idleTimer);
    idleTimer = setTimeout(function () { if (state === 'done') bot.classList.add('asleep'); }, 20000);
  }
  ['mousemove', 'scroll', 'touchstart', 'keydown', 'pointerdown'].forEach(function (ev) { addEventListener(ev, resetIdle, { passive: true }); });

  // ---------- pause when off screen ----------
  if ('IntersectionObserver' in window) {
    new IntersectionObserver(function (es) {
      var on = es[0].isIntersecting;
      d.getAnimations().forEach(function (a) { if (on) { if (a.playState === 'paused') a.play(); } else if (a.playState === 'running') a.pause(); });
    }).observe(hero);
  }

  // ---------- wiring ----------
  runBtn.addEventListener('click', function () { if (state === 'running') finish(); else start(); });
  againBtn.addEventListener('click', breakIt);
  term.addEventListener('click', function (e) { if (!e.target.closest('button') && state !== 'done') runBtn.click(); });
  d.addEventListener('keydown', function (e) {
    if (e.key !== 'Enter' || e.defaultPrevented) return;
    var a = d.activeElement;
    if (a && a !== d.body && a !== term && a.closest('a, button, input, textarea, select')) return;
    if (state !== 'done') { e.preventDefault(); runBtn.click(); }
  });
  var lastW = innerWidth;
  addEventListener('resize', function () {
    if (innerWidth === lastW) return; // phones fire resize when the address bar moves
    lastW = innerWidth;
    if (state === 'running') finish();
    else if (state === 'done') { var pk = parkSpot(); place(pk.x, pk.y); }
    else layoutFall();
  });

  printProblems(); out.textContent = '';
  layoutFall();
  runBtn.textContent = touch ? 'Tap to fix it' : 'Press Enter to fix it';
  runBtn.hidden = false;
  if (/[?&]state=done/.test(location.search)) finish();
})();
