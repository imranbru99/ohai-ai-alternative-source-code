(() => {
  const $ = (s, r = document) => r.querySelector(s), $$ = (s, r = document) => [...r.querySelectorAll(s)];
  $$('[data-toggle]').forEach(b => b.onclick = () => document.getElementById(b.dataset.toggle).classList.toggle('open'));
  $$('[data-submit]').forEach(s => s.onchange = () => s.form.submit());
  $$('[data-print]').forEach(b => b.onclick = () => print());
  const sent = new WeakMap();
  document.addEventListener('submit', e => {
    const b = e.submitter, f = e.target; if (b && b.dataset.confirm && !confirm(b.dataset.confirm)) return e.preventDefault();
    if (e.defaultPrevented || f.getAttribute('method') !== 'post') return;
    const what = [b?.getAttribute('formaction') || f.getAttribute('action'), ...[...new FormData(f)].map(([k, v]) => k + '=' + (v.name ?? v)), b?.name, b?.value].join('\n');
    if (sent.get(f) === what) return e.preventDefault(); // a double click sends the same form only once
    setTimeout(() => { if (!e.defaultPrevented) { sent.set(f, what); setTimeout(() => sent.delete(f), 10000); } });
  });
  const links = $$('aside nav a').filter(a => location.pathname === a.pathname || (!['/app', '/admin'].includes(a.pathname) && location.pathname.startsWith(a.pathname + '/')));
  if (links.length) links.at(-1).classList.add('on');
  if (document.body.classList.contains('app')) {
    const es = new EventSource('/app/live'); window.live = es;
    addEventListener('pagehide', () => es.close()); addEventListener('pageshow', e => { if (e.persisted) location.reload(); });
    es.addEventListener('notification', e => {
      const d = JSON.parse(e.data), u = $('#unread'); u.hidden = false; u.textContent = +(u.textContent || 0) + 1;
      const t = document.createElement('a'); t.className = 'toast'; t.textContent = d.title; t.href = d.href || '/app/notifications'; document.body.append(t); setTimeout(() => t.remove(), 6000);
    });
  }
  // parts of a page that follow what others do
  const swap = (el, html) => {
    const fresh = new DOMParser().parseFromString(html, 'text/html').getElementById(el.id);
    if (fresh) el.replaceChildren(...fresh.childNodes);
    document.body.classList.toggle('offline', false);
    return !!fresh;
  };
  const resting = el => !el.querySelector('details.more[open]') && !(el.contains(document.activeElement) && /^(INPUT|TEXTAREA|SELECT)$/.test(document.activeElement.tagName));
  let sending = 0;
  const refresh = async el => {
    if (sending || !resting(el)) { el.dataset.late = 1; return; }
    try {
      const r = await fetch(el.dataset.part || location.href, { cache: 'no-store' });
      const t = await r.text();
      if (sending) el.dataset.late = 1; else if (r.ok) swap(el, t);
    } catch { document.body.classList.add('offline'); }
  };
  $$('[data-live]').forEach(el => {
    let timer;
    if (window.live) { live.addEventListener(el.dataset.live, () => { clearTimeout(timer); timer = setTimeout(() => refresh(el), 150); }); let first = true; live.addEventListener('open', () => { if (!first) refresh(el); first = false; }); }
    setInterval(() => { if (el.dataset.late && !sending && resting(el)) { delete el.dataset.late; refresh(el); } }, 1500);
  });
  $$('[data-poll]').forEach(el => setInterval(() => refresh(el), el.dataset.poll * 1000));
  // ticks are sent without loading the page again; without script the same forms work as usual
  document.addEventListener('submit', async e => {
    const f = e.target, el = f.dataset.quiet && document.getElementById(f.dataset.quiet);
    if (!el || e.defaultPrevented) return;
    e.preventDefault();
    const d = new URLSearchParams(new FormData(f, e.submitter)), row = f.closest('li,.turnbox');
    row?.classList.add('busy'); sending++;
    try {
      const r = await fetch(f.action, { method: 'POST', body: d }); const t = await r.text();
      if (!r.ok) throw 0;
      const said = new DOMParser().parseFromString(t, 'text/html').querySelector('.flash');
      if (said) { const n = document.createElement('div'); n.className = 'toast'; n.textContent = said.textContent; document.body.append(n); setTimeout(() => n.remove(), 5000); } else if (!el.contains(f)) f.reset();
      if (sending === 1) swap(el, t); else el.dataset.late = 1;
    } catch { document.body.classList.add('offline'); row?.classList.remove('busy'); } finally { sending--; if (el.dataset.late && !sending) { delete el.dataset.late; refresh(el); } }
  });
})();
