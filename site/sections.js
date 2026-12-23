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

  // ---------- tabs ----------
  var tabs = $$('.tab');
  function pick(tab, focus) {
    tabs.forEach(function (t) {
      var on = t === tab;
      t.setAttribute('aria-selected', on); t.tabIndex = on ? 0 : -1;
      d.getElementById(t.getAttribute('aria-controls')).hidden = !on;
    });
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
  pick(tabs[0]);

  // ---------- busy port: two plugs, one socket ----------
  (function () {
    var svg = $('#plugs'), plugB = $('.plugB', svg), sock2 = $('.sock2', svg), note = $('.note', svg), lab = $('.sock1-lab', svg);
    var btn = $('[data-act="port"]'), pre = $('#s-port .log'), busy = false, done = false;
    btn.addEventListener('click', function () {
      if (busy) return;
      if (done) {
        svg.classList.remove('plugs-done'); done = false; hl(pre);
        btn.textContent = 'Plug your app in';
        anim(plugB, [{ transform: 'translate(-60px,70px)' }, { transform: 'none' }], 400, OUT, { fill: 'none' });
        return;
      }
      busy = true;
      // It pushes in, hits the plug that's already there, and bounces off.
      var a = anim(plugB, [{ transform: 'none' }, { transform: 'translate(-74px,0)', offset: .45, easing: 'ease-in' },
        { transform: 'translate(-66px,0)', offset: .55 }, { transform: 'translate(-74px,0)', offset: .65 }, { transform: 'translate(-10px,0)' }], 620, 'ease-out');
      anim(note, [{ opacity: 0 }, { opacity: 1, offset: .4 }, { opacity: 1, offset: .8 }, { opacity: 0 }], 1100, 'linear', { delay: 240 });
      anim(lab, [{ fill: '#183a2a' }, { fill: '#c4321f', offset: .3 }, { fill: '#c4321f', offset: .8 }, { fill: '#183a2a' }], 1100, 'linear', { delay: 240 });
      hl(pre, '.why, .chk');
      a.finished.then(function () {
        // A second socket clicks in, and the plug goes there instead.
        anim(sock2, [{ opacity: 0, transform: 'scale(.4)' }, { opacity: 1, transform: 'none' }], 360, CLICK);
        return anim(plugB, [{ transform: 'translate(-10px,0)' }, { transform: 'translate(-30px,40px)', easing: 'ease-in' }, { transform: 'translate(-60px,70px)' }], 520, CLICK, { delay: 260 }).finished;
      }).then(function () {
        svg.classList.add('plugs-done');
        $$('.plugB, .sock2', svg).forEach(function (e) { e.getAnimations().forEach(function (x) { x.cancel(); }); });
        hl(pre, '.fixing, .working');
        busy = false; done = true; btn.textContent = 'Unplug';
      });
    });
  })();

  // ---------- empty .env value: drop the value in ----------
  (function () {
    var chip = $('#chip'), slot = $('#slot'), box = $('.envbox'), hint = $('#chip-help');
    var pre1 = $('#s-env .env1'), pre2 = $('#s-env .env2'), cap = $('#s-env .env-cap'), full = false;
    pre2.hidden = true;
    function set(on) {
      full = on;
      // FLIP: note where the chip is, move it in the DOM, then slide it from there.
      var r0 = chip.getBoundingClientRect();
      (on ? slot : box).appendChild(chip);
      slot.classList.toggle('full', on);
      var r1 = chip.getBoundingClientRect();
      anim(chip, [{ transform: 'translate(' + (r0.left - r1.left) + 'px,' + (r0.top - r1.top) + 'px)' }, { transform: 'none' }], 380, CLICK, { fill: 'none' });
      pre1.hidden = on; pre2.hidden = !on;
      cap.textContent = on ? 'Real output: second run, value filled in' : 'Real output: first run, value empty';
      slot.setAttribute('aria-label', on ? 'filled with demo-key' : 'empty value');
      hint.textContent = on ? 'Filled in. Now nothing loads the .env file, so unbotch loads it for that run. Press the value to take it out.' : 'Drag the value into the slot, or press it.';
      hl(on ? pre2 : pre1, on ? '.chk, .fixing, .working' : '.why, .chk');
    }
    var drag = null;
    chip.addEventListener('pointerdown', function (e) {
      if (full) return;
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
    function end(e) {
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

  // ---------- wrong Python: swap the cog ----------
  (function () {
    var svg = $('#cogs'), btn = $('[data-act="py"]'), pre = $('#s-py .log');
    var big = $('.cog-big', svg), good = $('.cog-good', svg), bad = $('.cog-bad', svg);
    var pBad = $('.pos-bad', svg), pGood = $('.pos-good', svg), goodLab = $('.good-lab', svg), badLab = $('.bad-lab', svg);
    var spins = [], done = false, busy = false, jam = null;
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
      anim(badLab, [{ opacity: 1 }, { opacity: 0 }], 200);
      var out = anim(pBad, [{ transform: 'translate(183px,110px)', opacity: 1 }, { transform: 'translate(200px,40px) rotate(-30deg)', opacity: 1, offset: .5 }, { transform: 'translate(230px,-10px) rotate(-60deg)', opacity: 0 }], 420, 'ease-in');
      anim(goodLab, [{ opacity: 1 }, { opacity: 0 }], 200);
      var into = anim(pGood, [{ transform: 'translate(292px,166px)' }, { transform: 'translate(250px,60px)', offset: .5, easing: 'ease-in' }, { transform: 'translate(183px,110px)' }], 560, CLICK, { delay: 260 });
      Promise.all([out.finished, into.finished]).then(function () {
        svg.classList.add('cogs-done');
        [pBad, pGood, badLab, goodLab].forEach(function (e) { e.getAnimations().forEach(function (x) { x.cancel(); }); });
        spin(); hl(pre, '.fixing, .working');
        busy = false; done = true; btn.textContent = 'Put the wrong one back';
      });
    });
  })();

  // ---------- the torch behind the panel ----------
  (function () {
    var plate = $('#plate'), lift = $('#lift'), x = .3, y = .2;
    function put(px, py) {
      var r = plate.getBoundingClientRect();
      x = Math.max(0, Math.min(1, px)); y = Math.max(0, Math.min(1, py));
      plate.style.setProperty('--x', (x * r.width) + 'px');
      plate.style.setProperty('--y', (y * r.height) + 'px');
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
    });
    put(x, y);
    addEventListener('resize', function () { put(x, y); });
  })();

  // ---------- the score: 30 parts in a tray, 13 stamped ----------
  (function () {
    // From docs/scan-scores.md: set A (20) and set B (10), never seen before the scan.
    var R = 'fully right', P = 'partly right', W = 'wrong';
    var data = [
      ['proshop-v2', P, 'says pnpm, but package-lock.json is there too and the README uses npm'],
      ['mern-tutorial', R, ''], ['mern-ecommerce', R, ''],
      ['mern-chat-app', P, 'backend port missed; yarn, where the README says npm'],
      ['next-template', R, ''], ['nextjs-postgres-auth-starter', R, ''],
      ['whoami', P, 'port 80 missed: a flag default'],
      ['go-gin-example', P, 'MySQL missed; port 8000 in conf/app.ini missed'],
      ['go-rest-api', P, 'port in config/local.yml missed; README setup missing'],
      ['wild-workouts', P, 'tools/c4 listed as a part; Firestore unknown; ports from env missing'],
      ['glow', R, ''],
      ['go-coffeeshop', P, 'ports missing; two parts wrongly need PostgreSQL and RabbitMQ'],
      ['fastapi-realworld', W, '"only libraries": the app is made by get_application()'],
      ['django-on-docker', P, '"needs" PostgreSQL though its settings fall back to sqlite3'],
      ['bluelog', W, '"only libraries": Flask(\'bluelog\'), so .flaskenv was never read'],
      ['taiga-back', P, 'RabbitMQ missed; Redis doubtful; tests use pytest'],
      ['gs-rest-service', P, 'four alternative copies, all listed to start together on 8080'],
      ['jhipster-sample-app', R, ''],
      ['spring-boot-mysql tutorial', P, 'the README\'s "create the database" step missing'],
      ['commons-lang', R, ''],
      ['vercel/chatbot', R, ''], ['3D developer portfolio', R, ''],
      ['Next-js-Boilerplate', P, 'port 3008 from playwright.config.ts (README: 3000)'],
      ['go-chi/chi', R, ''],
      ['benbjohnson/wtf', P, 'the server has no port; a client and a dev tool listed as parts'],
      ['gofiber/boilerplate', R, ''],
      ['flask-celery-example', P, 'the Celery worker, a second process, is missing'],
      ['cookiecutter', P, 'used as cookiecutter <template>, not python __main__.py'],
      ['spring-boot-rest-example', R, ''], ['spring-petclinic-rest', R, ''],
    ];
    var tray = $('#tray'), info = $('#tray-info'), parts = [];
    data.forEach(function (p, i) {
      var b = d.createElement('button');
      b.type = 'button';
      b.className = 'part ' + (p[1] === R ? 'ok' : p[1] === W ? 'bad' : 'mid');
      b.setAttribute('aria-pressed', 'false');
      b.setAttribute('aria-label', p[0] + ': ' + p[1]);
      if (p[1] === R) { var s = d.createElement('span'); s.className = 'stamp'; s.textContent = '✓'; s.setAttribute('aria-hidden', 'true'); b.appendChild(s); }
      function show() {
        parts.forEach(function (x) { x.setAttribute('aria-pressed', x === b); });
        info.innerHTML = '';
        var n = d.createElement('b'); n.textContent = p[0];
        info.appendChild(n);
        info.appendChild(d.createTextNode(' (set ' + (i < 20 ? 'A' : 'B') + '): ' + p[1] + (p[2] ? '. ' + p[2] + '.' : '.')));
      }
      b.addEventListener('click', show);
      b.addEventListener('mouseenter', show);
      b.addEventListener('focus', show);
      tray.appendChild(b); parts.push(b);
    });
    // The parts drop into the tray the first time it's seen, then the 13 get their stamp.
    if (calm.matches || !('IntersectionObserver' in window)) return;
    parts.forEach(function (b) { b.style.opacity = 0; });
    var io = new IntersectionObserver(function (es) {
      if (!es[0].isIntersecting) return;
      io.disconnect();
      parts.forEach(function (b, i) {
        var a = b.animate([{ opacity: 0, transform: 'translateY(-40px) rotate(' + ((i * 47) % 60 - 30) + 'deg)' }, { opacity: 1, transform: 'none' }], { duration: 420, delay: i * 28, easing: CLICK, fill: 'backwards' });
        b.style.opacity = '';
        var st = $('.stamp', b);
        if (st) st.animate([{ opacity: 0, transform: 'scale(2.2)' }, { opacity: 1, transform: 'scale(.9)', offset: .7 }, { opacity: 1, transform: 'none' }], { duration: 300, delay: 30 * 28 + 300 + i * 35, easing: 'ease-in', fill: 'backwards' });
        return a;
      });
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
