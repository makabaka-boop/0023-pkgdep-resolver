const API = '/api/v1';

function api(path, method, body) {
  const opts = { method, headers: { 'Content-Type': 'application/json' } };
  if (body !== undefined) opts.body = JSON.stringify(body);
  return fetch(API + path, opts).then(async (res) => {
    const data = await res.json();
    return { status: res.status, data };
  });
}

function switchView(name) {
  document.querySelectorAll('.view').forEach(v => v.classList.add('hidden'));
  document.getElementById('view-' + name).classList.remove('hidden');
  document.querySelectorAll('nav button').forEach(b => {
    b.classList.toggle('active', b.dataset.view === name);
  });
}

document.querySelectorAll('nav button').forEach(b => {
  b.addEventListener('click', () => switchView(b.dataset.view));
});

function loadPackages() {
  return api('/packages?page=1&page_size=100', 'GET').then(({ data }) => {
    const list = document.getElementById('packages-list');
    const sel = document.getElementById('version-pkg');
    list.innerHTML = '';
    sel.innerHTML = '';
    (data.packages || []).forEach(p => {
      const div = document.createElement('div');
      div.className = 'item';
      div.innerHTML = `<strong>${p.name}</strong> <span class="chip">id ${p.id}</span>`;
      list.appendChild(div);
      const opt = document.createElement('option');
      opt.value = p.name;
      opt.textContent = p.name;
      sel.appendChild(opt);
    });
  });
}

function loadConflicts() {
  return api('/conflicts', 'GET').then(({ data }) => {
    const list = document.getElementById('conflicts-list');
    list.innerHTML = '';
    (data.conflicts || []).forEach(c => {
      const div = document.createElement('div');
      div.className = 'item';
      div.innerHTML = `<strong>${c.package_a}</strong> ⇔ <strong>${c.package_b}</strong><br>${c.reason || ''}`;
      list.appendChild(div);
    });
  });
}

document.getElementById('btn-create-pkg').addEventListener('click', () => {
  const name = document.getElementById('pkg-name').value.trim();
  api('/packages', 'POST', { name }).then(({ status, data }) => {
    if (status >= 400) return alert(JSON.stringify(data));
    document.getElementById('pkg-name').value = '';
    loadPackages();
  });
});

document.getElementById('btn-create-version').addEventListener('click', () => {
  const sel = document.getElementById('version-pkg');
  const name = sel.value;
  const version = document.getElementById('pkg-version').value.trim();
  let deps = [];
  try {
    deps = JSON.parse(document.getElementById('pkg-deps').value || '[]');
  } catch (e) {
    return alert('Invalid dependencies JSON');
  }
  api(`/packages/${name}/versions`, 'POST', { version, dependencies: deps }).then(({ status, data }) => {
    if (status >= 400) return alert(JSON.stringify(data));
    document.getElementById('pkg-version').value = '';
    document.getElementById('pkg-deps').value = '';
  });
});

document.getElementById('btn-resolve').addEventListener('click', () => {
  let manifest;
  try {
    manifest = JSON.parse(document.getElementById('resolve-manifest').value);
  } catch (e) {
    return alert('Invalid manifest JSON');
  }
  api('/resolutions', 'POST', { manifest }).then(({ status, data }) => {
    const el = document.getElementById('resolve-result');
    el.textContent = JSON.stringify(data, null, 2);
    el.className = 'result';
  });
});

document.getElementById('btn-detail').addEventListener('click', () => {
  const id = document.getElementById('detail-id').value.trim();
  api(`/resolutions/${id}`, 'GET').then(({ data }) => {
    const el = document.getElementById('detail-result');
    el.innerHTML = '';
    if (data.conflict_chain && data.conflict_chain.length) {
      const c = document.createElement('div');
      c.className = 'result highlight';
      c.textContent = 'Conflict chain:\n' + JSON.stringify(data.conflict_chain, null, 2);
      el.appendChild(c);
    }
    if (data.selected && data.selected.length) {
      const s = document.createElement('div');
      s.className = 'result';
      s.textContent = 'Selected:\n' + data.selected.map(x => `${x.name}@${x.version}`).join('\n');
      el.appendChild(s);
    }
    if (data.graph && data.graph.nodes && data.graph.nodes.length) {
      renderGraph(el, data.graph);
    }
    if (!el.innerHTML) {
      el.textContent = JSON.stringify(data, null, 2);
      el.className = 'result';
    }
  });
});

// renderGraph draws an SVG dependency graph with expandable nodes.
function renderGraph(container, graph) {
  const wrap = document.createElement('div');
  wrap.className = 'result';
  const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
  const W = 900, H = 400;
  svg.setAttribute('width', W);
  svg.setAttribute('height', H);
  svg.setAttribute('viewBox', `0 0 ${W} ${H}`);
  wrap.appendChild(svg);

  const nodes = graph.nodes || [];
  const edges = graph.edges || [];
  const byId = {};
  nodes.forEach(n => { byId[n.id] = n; });
  // Simple circular layout.
  const cx = W / 2, cy = H / 2, R = Math.min(W, H) / 2 - 60;
  const pos = {};
  nodes.forEach((n, i) => {
    const ang = (2 * Math.PI * i) / Math.max(nodes.length, 1);
    pos[n.id] = { x: cx + R * Math.cos(ang), y: cy + R * Math.sin(ang) };
  });
  // Resolve edge endpoints by node name.
  const nameToId = {};
  nodes.forEach(n => { nameToId[n.name] = n.id; });
  edges.forEach(e => {
    const from = pos[nameToId[e.from]];
    const to = pos[nameToId[e.to]];
    if (!from || !to) return;
    const line = document.createElementNS('http://www.w3.org/2000/svg', 'line');
    line.setAttribute('x1', from.x); line.setAttribute('y1', from.y);
    line.setAttribute('x2', to.x); line.setAttribute('y2', to.y);
    line.setAttribute('stroke', '#94a3b8'); line.setAttribute('stroke-width', '1.5');
    line.setAttribute('marker-end', 'url(#arrow)');
    svg.appendChild(line);
  });
  // Arrow marker.
  const defs = document.createElementNS('http://www.w3.org/2000/svg', 'defs');
  defs.innerHTML = '<marker id="arrow" markerWidth="8" markerHeight="8" refX="8" refY="4" orient="auto"><path d="M0,0 L8,4 L0,8 z" fill="#94a3b8"/></marker>';
  svg.appendChild(defs);
  // Draw nodes (expandable).
  nodes.forEach(n => {
    const p = pos[n.id];
    const g = document.createElementNS('http://www.w3.org/2000/svg', 'g');
    g.setAttribute('transform', `translate(${p.x},${p.y})`);
    const circle = document.createElementNS('http://www.w3.org/2000/svg', 'circle');
    circle.setAttribute('r', 18);
    circle.setAttribute('fill', '#2563eb');
    circle.style.cursor = 'pointer';
    circle.addEventListener('click', () => toggleNodeDeps(n.name, g));
    const text = document.createElementNS('http://www.w3.org/2000/svg', 'text');
    text.setAttribute('text-anchor', 'middle');
    text.setAttribute('dy', '4');
    text.setAttribute('fill', '#fff');
    text.setAttribute('font-size', '9');
    text.textContent = n.name;
    g.appendChild(circle); g.appendChild(text);
    svg.appendChild(g);
  });
  container.appendChild(wrap);
}

function toggleNodeDeps(name, g) {
  api(`/packages/${name}/versions`, 'GET').then(({ data }) => {
    const info = document.createElementNS('http://www.w3.org/2000/svg', 'title');
    info.textContent = JSON.stringify(data.versions || [], null, 2);
    g.appendChild(info);
  });
}

document.getElementById('btn-create-conflict').addEventListener('click', () => {
  const body = {
    package_a: document.getElementById('conflict-a').value.trim(),
    package_b: document.getElementById('conflict-b').value.trim(),
    reason: document.getElementById('conflict-reason').value.trim(),
  };
  api('/conflicts', 'POST', body).then(({ status, data }) => {
    if (status >= 400) return alert(JSON.stringify(data));
    document.getElementById('conflict-a').value = '';
    document.getElementById('conflict-b').value = '';
    document.getElementById('conflict-reason').value = '';
    loadConflicts();
  });
});

function loadStats() {
  return api('/stats', 'GET').then(({ data }) => {
    const el = document.getElementById('stats-summary');
    el.textContent = 'Status counts: ' + JSON.stringify(data.status_counts || {}) +
      '\nPool: ' + JSON.stringify(data.pool || {}) +
      '\nActive retry tasks: ' + (data.active_retry_tasks || 0);
  });
}

function loadHistory() {
  const status = document.getElementById('hist-status').value.trim();
  const pkg = document.getElementById('hist-package').value.trim();
  const sort = document.getElementById('hist-sort').value;
  const q = `?status=${encodeURIComponent(status)}&package=${encodeURIComponent(pkg)}&sort=${encodeURIComponent(sort)}&page_size=50`;
  return api('/resolutions' + q, 'GET').then(({ data }) => {
    const list = document.getElementById('history-list');
    list.innerHTML = '';
    (data.resolutions || []).forEach(r => {
      const div = document.createElement('div');
      div.className = 'item';
      div.innerHTML = `<strong>#${r.id}</strong> <span class="chip">${r.status}</span> ${r.request_hash.slice(0, 12)}…`;
      list.appendChild(div);
    });
  });
}

document.getElementById('btn-load-history').addEventListener('click', () => {
  loadStats();
  loadHistory();
});

document.querySelectorAll('nav button').forEach(b => {
  b.addEventListener('click', () => {
    switchView(b.dataset.view);
    if (b.dataset.view === 'history') { loadStats(); loadHistory(); }
  });
});

loadPackages();
loadConflicts();
