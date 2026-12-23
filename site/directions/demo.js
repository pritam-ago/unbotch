// The staged demo, shared by the three directions. Without JS the page stays fixed.
(function () {
  var root = document.documentElement;
  var out = document.getElementById('term-out');
  var btn = document.getElementById('run');
  var again = document.getElementById('again');
  var calm = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
  var steps = [
    ['heading', 'heading  tilted 4°           straightened'],
    ['panel', 'panel 2  didn\'t load          loaded'],
    ['error', 'error    port 3000 is busy     moved to 3001'],
  ];
  var running = false;
  function botch() {
    root.classList.remove('fixed');
    root.classList.add('botched');
    steps.forEach(function (s) { root.classList.remove('ok-' + s[0]); });
    out.textContent = '';
    btn.hidden = false;
    again.hidden = true;
    running = false;
  }
  function line(t) { out.textContent += t + '\n'; }
  function run() {
    if (running || !root.classList.contains('botched')) return;
    running = true;
    btn.hidden = true;
    var gap = calm ? 150 : 1200;
    line('checking the page...');
    steps.forEach(function (s, i) {
      setTimeout(function () { line(s[1]); root.classList.add('ok-' + s[0]); }, gap * (i + 1));
    });
    setTimeout(function () {
      line('ready    everything in place');
      root.classList.remove('botched');
      root.classList.add('fixed');
      again.hidden = false;
      again.focus();
      running = false;
    }, gap * (steps.length + 1));
  }
  btn.addEventListener('click', run);
  again.addEventListener('click', function () { botch(); btn.focus(); });
  document.addEventListener('keydown', function (e) {
    if (e.key === 'Enter' && document.activeElement === document.body) run();
  });
  if (!/fixed/.test(location.search)) botch();
  else { btn.hidden = true; again.hidden = false; line('ready    everything in place'); }
})();
