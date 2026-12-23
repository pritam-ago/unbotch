// The staged opening: Caddy fixes the botched page by hand. Without JS the page is already fixed.
(function () {
  'use strict';
  var d = document, root = d.documentElement;
  if (!root.classList.contains('js')) return;
  var $ = function (s) { return d.querySelector(s); };
  var hero = $('#hero'), bot = $('#bot'), botIn = $('#bot-in'), term = $('#term'), out = $('#term-out');
  var runBtn = $('#run'), againBtn = $('#again'), errEl = $('#err'), fall = $('#fall'), p2 = $('#p2');
  var pill = d.querySelector('#err .bad'), lede = $('.lede'), started = 0, finishedAt = -1e9;
  var logo = $('#logo'), gh = $('#gh'), panels = $('#panels'), bolt = $('#bolt'), tapes = $('#tapes');
  var part = function (n) { return bot.querySelector('.b-' + n); };
  var calm = matchMedia('(prefers-reduced-motion: reduce)');
  var phone = matchMedia('(max-width: 900px)');
  var touch = matchMedia('(hover: none) and (pointer: coarse)').matches;
  var RUN = touch ? 'Tap to fix it' : 'Press Enter to fix it', SKIP = touch ? 'Tap to skip' : 'Press again to skip';
  var CLICK = 'cubic-bezier(.34, 1.56, .64, 1)', OUT = 'cubic-bezier(.2, .8, .3, 1)', INOUT = 'cubic-bezier(.6, 0, .3, 1)';

  var LINES = [
    ['port', 'port 3000 is busy', 'now 3001'],
    ['letter', 'a letter fell off', 'back in'],
    ['heading', 'heading out of line', 'straight'],
    ['panel', 'panel 2 hangs loose', 'bolted'],
    ['chrome', 'logo, button crooked', 'straight'],
  ];
  var FIXES = ['port', 'letter', 'logo', 'heading', 'panel', 'github'];
  var PARTS = ['stand', 'torso', 'armw', 'armo', 'lid', 'head', 'pupil', 'wheel', 'lens', 'spark'];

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
  // The box around an element's text, not its block.
  function textRight(el) {
    var rg = d.createRange(); rg.selectNodeContents(el);
    return rg.getBoundingClientRect().right - hero.getBoundingClientRect().left;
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
  function tr() { return rel(term); }
  function heroW() { return hero.getBoundingClientRect().width; }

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
  function look(el, t) {
    // The eye looks first, then the head leans a little toward it.
    var e = part('lens').getBoundingClientRect(), r = el.getBoundingClientRect();
    var dx = (r.left + r.width / 2) - (e.left + e.width / 2), dy = (r.top + r.height / 2) - (e.top + e.height / 2);
    var len = Math.sqrt(dx * dx + dy * dy) || 1;
    var px = dx / len * 3.4 * face, py = dy / len * 3.4;
    var a = anim(part('pupil'), [{ transform: 'translate(' + px + 'px,' + py + 'px)' }], 110, OUT);
    anim(part('head'), [{ transform: 'rotate(' + Math.max(-12, Math.min(12, px * 2.4)) + 'deg)' }], 260, OUT, { delay: 80 });
    return done(a, t);
  }
  // Moves of the whole body don't stay filled in: the inline style holds which way it faces.
  function squash(t) {
    return done(anim(botIn, [
      { transform: 'scaleX(' + face + ') scale(1,1)' },
      { transform: 'scaleX(' + face + ') scale(1.08,.9)', offset: .35 },
      { transform: 'scaleX(' + face + ') scale(.97,1.04)', offset: .7 },
      { transform: 'scaleX(' + face + ') scale(1,1)' }], 300, 'ease-out', { fill: 'none' }), t);
  }
  function turn(f, t) {
    if (f === face) return Promise.resolve();
    var from = face; face = f;
    botIn.style.transform = 'scaleX(' + f + ')';
    return done(anim(botIn, [{ transform: 'scaleX(' + from + ')' }, { transform: 'scaleX(0.15) scaleY(1.04)' }, { transform: 'scaleX(' + f + ')' }], 150, 'ease-in-out', { fill: 'none' }), t);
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
    if (phone.matches && !bot.classList.contains('out')) setTimeout(function () { if (t === token) bot.classList.add('out'); }, ms * .5);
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
  // Desktop: Caddy works on the top edge of the panels. Phone: on the top edge of the terminal.
  function ground() { return phone.matches ? tr().y : rel(panels).y; }
  function startSpot() {
    var t = tr(), s = size();
    return phone.matches ? { x: t.x + s.w / 2 + 24, y: t.y + s.h + 10 } : { x: t.x + s.w / 2 + 18, y: rel(panels).y };
  }
  function parkSpot() {
    var t = tr(), s = size();
    if (phone.matches) return { x: t.r - s.w / 2 - 6, y: t.y };
    var p3 = rel(panels.children[2]);
    return { x: p3.cx, y: p3.y };
  }
  function portSpot() {
    var t = tr(), s = size();
    return phone.matches ? { x: t.x + t.w * .5, y: t.y } : { x: rel(pill).r + s.w * .36, y: rel(panels).y };
  }
  // Where the fallen letter belongs, and the clear lane to the right of all the text that it and
  // the tape travel up, so neither crosses a word.
  function withLetterHome(fn) {
    var was = fall.style.getPropertyValue('--fall');
    fall.style.setProperty('--fall', 'none');
    root.classList.add('ok-letter');
    var v = fn();
    root.classList.remove('ok-letter');
    if (was) fall.style.setProperty('--fall', was); else fall.style.removeProperty('--fall');
    return v;
  }
  function lane(pad) {
    var right = Math.max(textRight($('#h .ln1')), textRight($('#h .ln2')), textRight($('#h .ln3')), textRight(lede), rel(errEl.querySelector(root.classList.contains('ok-port') ? '.good' : '.bad')).r);
    var max = phone.matches ? heroW() - pad - 2 : tr().x - pad - 2;
    return Math.min(right + pad + 6, max);
  }
  function layoutFall() {
    // The fallen letter lies on the shelf Caddy works on, away from the error and the text.
    fall.style.removeProperty('--fall');
    var home = withLetterHome(function () { return rel(fall); });
    var g = ground(), half = home.h * .5;
    var tx = phone.matches ? tr().x + 26 : rel(panels).r - half - 12;
    var ty = g - home.w / 2 - 2;
    fall.style.setProperty('--fall', 'translate(' + (tx - home.cx) + 'px,' + (ty - home.cy) + 'px) rotate(97deg)');
  }

  // ---------- the tape ----------
  function tapePath(pts) { return 'M' + pts.map(function (p) { return p[0] + ' ' + p[1]; }).join(' L'); }
  function shootTape(pts, ms, t) {
    var dd = tapePath(pts);
    ['tape-reveal', 'tape-rim', 'tape-edge', 'tape-strip', 'tape-ticks'].forEach(function (id) { d.getElementById(id).setAttribute('d', dd); });
    var rev = d.getElementById('tape-reveal'), len = rev.getTotalLength();
    rev.style.strokeDasharray = len + ' ' + len;
    var a = pts[pts.length - 2], b = pts[pts.length - 1];
    var vx = b[0] - a[0], vy = b[1] - a[1], l = Math.sqrt(vx * vx + vy * vy) || 1;
    var nx = -vy / l * 7, ny = vx / l * 7;
    var hook = d.getElementById('tape-hook');
    Array.prototype.forEach.call(hook.children, function (p) { p.setAttribute('d', 'M' + (b[0] - nx) + ' ' + (b[1] - ny) + ' L' + (b[0] + nx) + ' ' + (b[1] + ny)); });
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
  function spark() {
    var s = part('spark'); s.style.display = 'inline';
    anim(s, [{ opacity: 1 }, { opacity: 0 }], 320, 'ease-out').finished.then(function () { s.style.display = ''; }, function () {});
  }
  var steps = {
    port: function (t) {
      var sp = portSpot();
      return roll(sp.x, sp.y, 500, t)
        .then(function () { return look(pill, t); })
        .then(function () {
          anim(part('lens'), [{ transform: 'scale(1)' }, { transform: 'scale(1.2)' }], 200, CLICK);
          return wait(110, t);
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
    // The magnet points at the letter, the letter jumps to it and sticks, then a flick sends it
    // up the clear lane beside the text and into its gap.
    letter: function (t) {
      var lw, home, chan, stuck, rot;
      return look(fall, t).then(function () {
        home = withLetterHome(function () { return rel(fall); });
        lw = home.w;
        chan = lane(lw / 2 + 4);
        // Point the arm: it hangs at 131deg in the drawing; mirrored when Caddy faces left.
        var sh = rel(part('armo').firstElementChild), f = rel(fall);
        var px = face > 0 ? sh.r : sh.x, py = sh.y;
        var ang = Math.atan2(f.cy - py, (f.cx - px) * face) * 57.3;
        if (ang < 0) ang += 360;
        rot = Math.max(-70, Math.min(80, ang - 131));
        return done(anim(part('armo'), [{ transform: 'rotate(' + rot + 'deg)' }], 170, OUT), t);
      }).then(function () {
        // Jump: the letter leaps onto the magnet's face and sticks with a wobble.
        var tip = rel(part('tips')), f = rel(fall);
        var vx = f.cx - tip.cx, vy = f.cy - tip.cy, vl = Math.sqrt(vx * vx + vy * vy) || 1;
        stuck = { x: tip.cx + vx / vl * lw * .55, y: tip.cy + vy / vl * lw * .55 };
        var from = getComputedStyle(fall).transform;
        var at = 'translate(' + (stuck.x - home.cx) + 'px,' + (stuck.y - home.cy) + 'px)';
        var mid = 'translate(' + ((stuck.x + f.cx) / 2 - home.cx) + 'px,' + (Math.min(stuck.y, f.cy) - 18 - home.cy) + 'px) rotate(50deg)';
        var a = anim(fall, [{ transform: from }, { transform: mid, offset: .3, easing: 'ease-in' },
          { transform: at + ' rotate(16deg)', offset: .5 }, { transform: at + ' rotate(28deg)', offset: .68 },
          { transform: at + ' rotate(19deg)', offset: .84 }, { transform: at + ' rotate(23deg)' }], 440, 'ease-out');
        anim(part('armo'), [{ transform: 'rotate(' + rot + 'deg)' }, { transform: 'rotate(' + (rot + 9) + 'deg)', offset: .55 }, { transform: 'rotate(' + rot + 'deg)' }], 440, 'ease-out');
        return done(a, t).then(function () { return a; });
      }).then(function (jump) {
        // Flick: the arm swings up, the letter flies the lane and clicks into place.
        anim(part('armo'), [{ transform: 'rotate(' + rot + 'deg)' }, { transform: 'rotate(' + (rot - 75) + 'deg)', offset: .4 }, { transform: 'rotate(0deg)' }], 480, OUT);
        var pts = [[stuck.x, stuck.y], [chan, stuck.y - 6], [chan, home.cy - 4], [home.cx, home.cy]];
        var seg = [0], tot = 0;
        for (var i = 1; i < pts.length; i++) { tot += Math.hypot(pts[i][0] - pts[i - 1][0], pts[i][1] - pts[i - 1][1]); seg.push(tot); }
        var rots = [23, -60, -250, -360];
        var frames = pts.map(function (p, i) {
          var k = { transform: 'translate(' + (p[0] - home.cx) + 'px,' + (p[1] - home.cy) + 'px) rotate(' + rots[i] + 'deg)', offset: seg[i] / tot };
          k.easing = i === 0 ? 'ease-in' : i === pts.length - 2 ? CLICK : 'linear';
          return k;
        });
        var a = anim(fall, frames, 480, 'linear');
        jump.cancel();
        var g = straighten(logo, 'logo', 400, t, 160);
        return Promise.all([done(a, t).then(function () { ok('letter'); a.cancel(); }), g]);
      }).then(function () { markLine('letter'); });
    },
    heading: function (t) {
      var h = $('#h .orig');
      return turn(1, t).then(function () { return look(h, t); }).then(function () {
        var m = tapeMouth(), r = rel(h), y = r.b + 2, c = lane(9);
        return shootTape([m, [c, m[1]], [c, y], [r.x - 6, y]], 280, t);
      }).then(function (tp) {
        var lines = h.querySelectorAll('.ln');
        var all = Array.prototype.map.call(lines, function (ln, i) {
          var from = getComputedStyle(ln).transform;
          var a = anim(ln, [{ transform: from }, { transform: 'none' }], 340, CLICK, { delay: i * 60 });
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
      var x = phone.matches ? p.r - size().w / 2 - 4 : p.cx;
      return roll(x, phone.matches ? p.y : rel(panels).y, 400, t)
        .then(function () { return look(p2, t); })
        .then(function () { return done(anim(part('lid'), [{ transform: 'rotate(-24deg)' }], 120, OUT), t); })
        .then(function () {
          // The bolt hops out of the box and lands where panel 2's missing corner bolt goes.
          root.classList.add('ok-panel');
          var target = rel(p2);
          root.classList.remove('ok-panel');
          var lid = rel(part('lid')), bs = 16;
          var bx = lid.cx - bs / 2, by = lid.y - bs / 2, tx = target.r - 13 - bs / 2, ty = target.y + 12 - bs / 2;
          bolt.style.display = 'block';
          var a = anim(bolt, [
            { transform: 'translate(' + bx + 'px,' + by + 'px) rotate(0deg)' },
            { transform: 'translate(' + (bx + tx) / 2 + 'px,' + (Math.min(by, ty) - 60) + 'px) rotate(200deg)', easing: 'ease-in' },
            { transform: 'translate(' + tx + 'px,' + ty + 'px) rotate(360deg)' }], 380, 'ease-out');
          anim(part('lid'), [{ transform: 'rotate(0deg)' }], 240, CLICK, { delay: 180 });
          return Promise.all([done(a, t).then(function () { return a; }), straighten(p2, 'panel', 380, t, 180)]);
        })
        .then(function (r) {
          var a = r[0];
          markLine('panel');
          anim(bolt, [{ transform: getComputedStyle(bolt).transform }, { transform: getComputedStyle(bolt).transform + ' rotate(180deg)' }], 200, OUT)
            .finished.then(function () { bolt.style.display = 'none'; a.cancel(); }, function () {});
        });
    },
    // The tape goes up the clear gap beside the heading, then along the top to the button,
    // so it never crosses the terminal or any text.
    github: function (t) {
      var pk = parkSpot();
      return roll(pk.x, pk.y, 460, t)
        .then(function () { return turn(1, t); })
        .then(function () { return look(gh, t); })
        .then(function () {
          var m = tapeMouth(), g = rel(gh), c;
          if (phone.matches) { c = heroW() - 8; return shootTape([m, [c, m[1]], [c, g.cy], [g.r - 6, g.cy]], 320, t); }
          c = (rel(panels).r + tr().x) / 2;
          return shootTape([m, [c, m[1]], [c, g.cy], [g.x - 3, g.cy]], 320, t);
        })
        .then(function (tp) {
          return straighten(gh, 'github', 260, t).then(function () { markLine('chrome'); pullTape(tp, 200, t).catch(function () {}); });
        });
    },
  };

  // ---------- running it ----------
  function start() {
    if (state !== 'botched') return;
    if (calm.matches) { finish(); return; }
    state = 'running';
    started = performance.now();
    var t = ++token;
    root.classList.add('running');
    runBtn.textContent = SKIP;
    printProblems();
    var sp = startSpot();
    bot.classList.remove('out', 'asleep', 'pleased');
    bot.classList.add('shown');
    place(sp.x, sp.y, -1);
    var lineAnims = LINES.map(function (l, i) { return wait(90 * (i + 1), t).then(function () { showLine(i); }); });
    // On-screen fixes first; the rest wait until they come into view. Nothing scrolls by itself.
    var queue = [['port', errEl], ['letter', fall], ['heading', $('#h')], ['panel', p2], ['github', gh]];
    wait(100, t)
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
    return roll(pk.x, pk.y, 520, t);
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
    return parkIfNeeded(t).then(function () { return turn(1, t); }).then(function () {
      anim(part('head'), [{ transform: 'rotate(0deg)' }], 200, OUT);
      anim(part('pupil'), [{ transform: 'translate(0,0)' }], 200, OUT);
      bot.classList.add('pleased');
      return done(anim(botIn, [
        { transform: 'scaleX(' + face + ') translateY(0)' },
        { transform: 'scaleX(' + face + ') translateY(-14px)', offset: .4 },
        { transform: 'scaleX(' + face + ') translateY(0) scale(1.06,.92)', offset: .75 },
        { transform: 'scaleX(' + face + ') translateY(0)' }], 320, 'ease-out', { fill: 'none' }), t);
    }).then(function () { finish(); });
  }
  // Stop everything and clear what the moves left behind: spark, bolt, tape, parts.
  function clean() {
    token++;
    ours.forEach(function (a) { try { a.cancel(); } catch (e) {} });
    ours = [];
    tapes.style.display = 'none'; bolt.style.display = 'none';
    d.getElementById('tape-hook').style.opacity = 0;
    PARTS.forEach(function (n) { var p = part(n); p.style.transform = ''; p.style.display = ''; });
  }
  function finish() {
    var wasRunning = state === 'running';
    clean();
    if (!out.querySelector('.tl')) printProblems();
    FIXES.forEach(ok);
    LINES.forEach(function (l, i) { showLine(i); markLine(l[0]); });
    finishLine();
    var pk = parkSpot();
    bot.classList.remove('asleep');
    bot.classList.add('shown', 'out', 'pleased');
    place(pk.x, pk.y, 1);
    root.classList.remove('running', 'botched');
    root.classList.add('done');
    if (wasRunning) window.__openingMs = Math.round(performance.now() - started);
    state = 'done';
    finishedAt = performance.now();
    runBtn.hidden = true; againBtn.hidden = false;
    var a = d.activeElement;
    if (a === runBtn || a === d.body || a === term || !a) againBtn.focus({ preventScroll: true });
    resetIdle();
  }
  function breakIt() {
    if (performance.now() - finishedAt < 600) return; // a late press right after the ending
    clean();
    FIXES.forEach(function (n) { root.classList.remove('ok-' + n); });
    root.classList.remove('done', 'running');
    root.classList.add('botched');
    bot.classList.remove('shown', 'out', 'pleased', 'asleep');
    out.textContent = '';
    state = 'botched';
    layoutFall();
    runBtn.textContent = RUN;
    runBtn.hidden = false; againBtn.hidden = true;
    runBtn.focus({ preventScroll: true });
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
      ours.concat(hero.getAnimations({ subtree: true })).forEach(function (a) { if (on) { if (a.playState === 'paused') a.play(); } else if (a.playState === 'running') a.pause(); });
    }).observe(hero);
  }

  // ---------- wiring ----------
  runBtn.addEventListener('click', function () { if (state === 'running') finish(); else start(); });
  againBtn.addEventListener('click', breakIt);
  term.addEventListener('click', function (e) { if (!e.target.closest('button') && state !== 'done') runBtn.click(); });
  // Enter: a held key repeats, and a late press just after the ending would break the page again.
  d.addEventListener('keydown', function (e) {
    if (e.key !== 'Enter') return;
    if (e.repeat || performance.now() - finishedAt < 600) { e.preventDefault(); e.stopPropagation(); return; }
    var a = d.activeElement;
    if (a && a !== d.body && a !== term && a.closest('a, button, input, textarea, select, summary, [tabindex]')) return;
    if (state !== 'done') { e.preventDefault(); runBtn.click(); }
  }, true);
  var lastW = innerWidth;
  addEventListener('resize', function () {
    if (innerWidth === lastW) return; // phones fire resize when the address bar moves
    lastW = innerWidth;
    if (state === 'running') finish();
    else if (state === 'done') { var pk = parkSpot(); place(pk.x, pk.y); }
    else layoutFall();
  });

  out.textContent = ''; // the fixed lines are only for visitors without JS
  layoutFall();
  runBtn.textContent = RUN;
  runBtn.hidden = false;
  if (/[?&]state=done/.test(location.search)) { finish(); finishedAt = -1e9; }
})();
