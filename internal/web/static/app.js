(() => {
  const state = {
    meta: { public_url: window.location.origin, default_owner: 'yoshih', version: '0.1.0' },
    repos: [],
    filter: '',
  };

  const root = document.getElementById('appRoot');
  const breadcrumb = document.getElementById('headerBreadcrumb');
  const modalBackdrop = document.getElementById('modalBackdrop');
  const modalBox = document.getElementById('modalBox');
  const toastEl = document.getElementById('toast');
  const plusMenu = document.getElementById('plusMenu');

  function esc(s) {
    return String(s ?? '')
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;');
  }

  let toastTimer = null;
  function toast(msg, isErr = false) {
    toastEl.textContent = msg;
    toastEl.style.background = isErr ? '#da3633' : '#1f6feb';
    toastEl.classList.remove('hidden');
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => toastEl.classList.add('hidden'), 2800);
  }

  async function api(path, opts = {}) {
    const savedTok = localStorage.getItem('yo_git_token') || '';
    const authHeader = savedTok ? { Authorization: `Bearer ${savedTok}` } : {};
    const res = await fetch(path, {
      headers: { 'Content-Type': 'application/json', ...authHeader, ...(opts.headers || {}) },
      ...opts,
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) {
      throw new Error(data.error || `HTTP ${res.status}`);
    }
    return data;
  }

  function relTime(iso) {
    if (!iso) return '';
    const diff = Math.max(0, Math.floor((Date.now() - Date.parse(iso)) / 1000));
    if (diff < 60) return `${diff}s ago`;
    if (diff < 3600) return `${Math.floor(diff / 60)}m ago`;
    if (diff < 86400) return `${Math.floor(diff / 3600)}h ago`;
    return `${Math.floor(diff / 86400)}d ago`;
  }

  function renderMarkdown(md) {
    if (!md) return '';
    const lines = md.replace(/\r\n/g, '\n').split('\n');
    let out = '';
    let inCode = false;
    let codeBuf = [];
    let inList = false;

    const inline = (txt) =>
      esc(txt)
        .replace(/`([^`]+)`/g, '<code>$1</code>')
        .replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>')
        .replace(/\*([^*]+)\*/g, '<em>$1</em>')
        .replace(/\[([^\]]+)\]\(([^)]+)\)/g, '<a href="$2" target="_blank" rel="noreferrer">$1</a>');

    for (const line of lines) {
      if (line.trim().startsWith('```')) {
        if (!inCode) {
          if (inList) { out += '</ul>'; inList = false; }
          inCode = true;
          codeBuf = [];
        } else {
          out += `<pre><code>${esc(codeBuf.join('\n'))}</code></pre>`;
          inCode = false;
        }
        continue;
      }
      if (inCode) {
        codeBuf.push(line);
        continue;
      }
      if (/^#{1,6}\s/.test(line)) {
        if (inList) { out += '</ul>'; inList = false; }
        const lvl = line.match(/^#+/)[0].length;
        out += `<h${lvl}>${inline(line.slice(lvl + 1))}</h${lvl}>`;
      } else if (/^\s*[-*]\s+/.test(line)) {
        if (!inList) { out += '<ul>'; inList = true; }
        out += `<li>${inline(line.replace(/^\s*[-*]\s+/, ''))}</li>`;
      } else if (/^>\s?/.test(line)) {
        if (inList) { out += '</ul>'; inList = false; }
        out += `<blockquote>${inline(line.replace(/^>\s?/, ''))}</blockquote>`;
      } else if (line.trim() === '') {
        if (inList) { out += '</ul>'; inList = false; }
      } else {
        if (inList) { out += '</ul>'; inList = false; }
        out += `<p>${inline(line)}</p>`;
      }
    }
    if (inList) out += '</ul>';
    if (inCode) out += `<pre><code>${esc(codeBuf.join('\n'))}</code></pre>`;
    return out;
  }

  function renderDiffFiles(files, outOfScopeSet = null, inlineCtx = null) {
    if (!files || files.length === 0) {
      return '<div class="box"><div class="box-header">No file changes</div></div>';
    }
    // Put out-of-scope files at the top so reviewers spot scope drift immediately
    const ordered = outOfScopeSet && outOfScopeSet.size > 0
      ? [...files].sort((a, b) => (outOfScopeSet.has(b.path) ? 1 : 0) - (outOfScopeSet.has(a.path) ? 1 : 0))
      : files;
    const inlineByKey = {};
    if (inlineCtx && Array.isArray(inlineCtx.comments)) {
      for (const c of inlineCtx.comments) {
        const k = `${c.path}:${c.line}`;
        (inlineByKey[k] ||= []).push(c);
      }
    }
    return ordered.map((f) => {
      const isDrifted = outOfScopeSet && outOfScopeSet.has(f.path);
      let newLine = 0;
      const lines = (f.patch || '').split('\n').map((l) => {
        if (l.startsWith('+++') || l.startsWith('---') || l.startsWith('diff --git') || l.startsWith('index ')) {
          return '';
        }
        let cls = 'diff-ctx';
        let canComment = false;
        if (l.startsWith('@@')) {
          cls = 'diff-hunk';
          const m = l.match(/\+(\d+)/);
          if (m) newLine = parseInt(m[1], 10) - 1;
        } else if (l.startsWith('+')) {
          cls = 'diff-add';
          newLine++;
          canComment = !!inlineCtx;
        } else if (l.startsWith('-')) {
          cls = 'diff-del';
        } else {
          newLine++;
          canComment = !!inlineCtx;
        }
        const addBtn = canComment
          ? `<button type="button" class="diff-add-btn" data-il-path="${esc(f.path)}" data-il-line="${newLine}" title="Add review comment on line ${newLine}">+</button>`
          : '';
        let threadHTML = '';
        if (canComment) {
          const items = inlineByKey[`${f.path}:${newLine}`] || [];
          if (items.length > 0) {
            threadHTML = `<div class="inline-thread">${items.map((c) => `
              <div class="inline-thread-item ${c.resolved ? 'resolved' : ''}">
                <div class="inline-thread-head">
                  <span><strong>${esc(c.author)}</strong> on line ${c.line} · ${relTime(c.created_at)}</span>
                  <button type="button" class="btn btn-sm" data-il-resolve="${esc(c.id)}" data-il-next="${c.resolved ? '0' : '1'}">${c.resolved ? 'Unresolve' : 'Resolve'}</button>
                </div>
                <div>${esc(c.body)}</div>
              </div>
            `).join('')}</div>`;
          }
        }
        return `<div class="diff-line ${cls}">${addBtn}${esc(l)}</div>${threadHTML}`;
      }).join('');
      return `
        <div class="box" ${isDrifted ? 'style="border-color:rgba(210,153,34,0.75)"' : ''}>
          <div class="box-header">
            <span><strong>${esc(f.path)}</strong> <span class="pill">${esc(f.status)}</span> ${isDrifted ? '<span class="check-pill check-pending" style="margin-left:6px">⚠ outside folder scope</span>' : ''}</span>
            <span><span style="color:#3fb950">+${f.additions}</span> <span style="color:#f85149">-${f.deletions}</span></span>
          </div>
          <div>${lines}</div>
        </div>
      `;
    }).join('');
  }

  function navigate(path) {
    if (window.location.pathname + window.location.search !== path) {
      window.history.pushState({}, '', path);
    }
    route();
  }

  function openModal(html) {
    modalBox.innerHTML = html;
    modalBackdrop.classList.remove('hidden');
  }
  function closeModal() {
    modalBackdrop.classList.add('hidden');
    modalBox.innerHTML = '';
  }
  modalBackdrop.addEventListener('click', (e) => {
    if (e.target === modalBackdrop) closeModal();
  });

  function showNewRepoModal() {
    openModal(`
      <h3>Create a new repository</h3>
      <form id="frmNewRepo">
        <div class="form-row">
          <label>Owner / Repository name</label>
          <div style="display:flex;gap:8px;align-items:center">
            <input type="text" class="gh-input" name="owner" value="${esc(state.meta.default_owner)}" style="width:140px" required />
            <span>/</span>
            <input type="text" class="gh-input" name="name" placeholder="my-repo" required autofocus />
          </div>
        </div>
        <div class="form-row">
          <label>Description (optional)</label>
          <input type="text" class="gh-input" name="description" placeholder="Short description of this repository" />
        </div>
        <div class="form-row">
          <label>GitHub Mirror URL (optional — auto-mirrors on every push)</label>
          <input type="text" class="gh-input" name="mirror_url" placeholder="https://github.com/you/my-repo.git" />
        </div>
        <div class="form-row">
          <label>GitHub PAT (optional, for pushing to mirror)</label>
          <input type="password" class="gh-input" name="mirror_token" placeholder="ghp_..." />
        </div>
        <div class="form-row" style="display:flex;gap:16px">
          <label style="display:flex;align-items:center;gap:6px;font-weight:500"><input type="checkbox" name="init_readme" checked /> Add a README file</label>
          <label style="display:flex;align-items:center;gap:6px;font-weight:500"><input type="checkbox" name="mirror_auto" checked /> Auto-mirror on push</label>
        </div>
        <div class="form-actions">
          <button type="button" class="btn" id="btnCancelModal">Cancel</button>
          <button type="submit" class="btn btn-primary">Create repository</button>
        </div>
      </form>
    `);
    document.getElementById('btnCancelModal').onclick = closeModal;
    document.getElementById('frmNewRepo').onsubmit = async (e) => {
      e.preventDefault();
      const fd = new FormData(e.target);
      try {
        const created = await api('/api/repos', {
          method: 'POST',
          body: JSON.stringify({
            owner: fd.get('owner'),
            name: fd.get('name'),
            description: fd.get('description'),
            init_readme: fd.get('init_readme') === 'on',
            mirror_url: fd.get('mirror_url'),
            mirror_token: fd.get('mirror_token'),
            mirror_auto: fd.get('mirror_auto') === 'on',
          }),
        });
        closeModal();
        toast(`Created ${created.owner}/${created.name}`);
        navigate(`/${created.owner}/${created.name}`);
      } catch (err) {
        toast(err.message, true);
      }
    };
  }

  function showImportRepoModal() {
    openModal(`
      <h3>Import repository from GitHub</h3>
      <form id="frmImportRepo">
        <div class="form-row">
          <label>GitHub Clone URL</label>
          <input type="text" class="gh-input" name="clone_url" placeholder="https://github.com/owner/repo.git" required autofocus />
        </div>
        <div class="form-row">
          <label>Local Owner / Name (leave name blank to auto-detect)</label>
          <div style="display:flex;gap:8px;align-items:center">
            <input type="text" class="gh-input" name="owner" value="${esc(state.meta.default_owner)}" style="width:140px" required />
            <span>/</span>
            <input type="text" class="gh-input" name="name" placeholder="auto" />
          </div>
        </div>
        <div class="form-row">
          <label>GitHub Personal Access Token (optional for public repos, required for private or mirror push)</label>
          <input type="password" class="gh-input" name="token" placeholder="ghp_..." />
        </div>
        <div class="form-row">
          <label style="display:flex;align-items:center;gap:6px;font-weight:500"><input type="checkbox" name="mirror_auto" checked /> Keep mirroring pushes back to GitHub automatically</label>
        </div>
        <div class="form-actions">
          <button type="button" class="btn" id="btnCancelModal">Cancel</button>
          <button type="submit" class="btn btn-primary" id="btnDoImport">Begin import</button>
        </div>
      </form>
    `);
    document.getElementById('btnCancelModal').onclick = closeModal;
    document.getElementById('frmImportRepo').onsubmit = async (e) => {
      e.preventDefault();
      const btn = document.getElementById('btnDoImport');
      btn.disabled = true;
      btn.textContent = 'Importing...';
      const fd = new FormData(e.target);
      try {
        const created = await api('/api/repos/import', {
          method: 'POST',
          body: JSON.stringify({
            clone_url: fd.get('clone_url'),
            owner: fd.get('owner'),
            name: fd.get('name'),
            token: fd.get('token'),
            mirror_auto: fd.get('mirror_auto') === 'on',
          }),
        });
        closeModal();
        toast(`Imported ${created.owner}/${created.name}`);
        navigate(`/${created.owner}/${created.name}`);
      } catch (err) {
        btn.disabled = false;
        btn.textContent = 'Begin import';
        toast(err.message, true);
      }
    };
  }

  async function showTokensModal() {
    const data = await api('/api/tokens');
    const rows = (data.tokens || []).map((t) => {
      const scopeParts = [];
      if (t.allow_paths?.length) scopeParts.push(`allow: ${t.allow_paths.join(', ')}`);
      if (t.deny_paths?.length) scopeParts.push(`deny: ${t.deny_paths.join(', ')}`);
      if (t.role === 'agent') scopeParts.push(t.allow_land ? 'can-land' : 'review-required');
      return `
        <div class="list-row">
          <div>
            <strong>${esc(t.name)}</strong>
            ${t.role === 'agent' ? '<span class="agent-badge">🤖 agent</span>' : '<span class="pill">human</span>'}
            <span class="side-muted">(${esc(t.owner)})</span>
            ${scopeParts.length ? `<div class="side-muted" style="font-size:12px;margin-top:2px">${esc(scopeParts.join(' · '))}</div>` : ''}
          </div>
          <code>${esc(t.value)}</code>
        </div>
      `;
    }).join('') || '<div style="padding:12px" class="side-muted">No tokens yet — git push & API writes are open for local use. Create a path-scoped agent token to bound autonomous writes.</div>';

    const savedTok = localStorage.getItem('yo_git_token') || '';
    const authPill = state.meta.auth_mode === 'protected'
      ? '<span class="check-pill check-pass">🔒 Remote writes protected</span>'
      : '<span class="check-pill check-pending">🔓 Open local mode (create a token before exposing publicly)</span>';

    openModal(`
      <div style="display:flex;justify-content:space-between;align-items:center;gap:8px;flex-wrap:wrap;margin-bottom:10px">
        <h3 style="margin:0">Access &amp; Agent IAM Tokens</h3>
        ${authPill}
      </div>
      <div class="box" style="padding:10px 12px;margin-bottom:12px">
        <div style="font-size:12px;color:var(--fg-muted);margin-bottom:6px">Browser Session Token (required for writes when visiting remotely via HTTPS / Cloudflare Tunnel):</div>
        <div style="display:flex;gap:8px">
          <input type="password" class="gh-input" id="inpBrowserTok" value="${esc(savedTok)}" placeholder="Paste yogit_... token to sign in this browser" style="flex:1" />
          <button type="button" class="btn btn-sm" id="btnSaveBrowserTok">Save</button>
          ${savedTok ? '<button type="button" class="btn btn-sm btn-danger" id="btnClearBrowserTok">Clear</button>' : ''}
        </div>
      </div>
      <div class="box">${rows}</div>
      <form id="frmNewTok" style="margin-top:14px">
        <div class="form-row" style="display:grid;grid-template-columns:1fr 120px;gap:8px">
          <div><label>Token name</label><input type="text" class="gh-input" name="name" placeholder="eval-agent-1" required /></div>
          <div><label>Role</label><select class="gh-select" name="role"><option value="agent">Agent (IAM)</option><option value="human">Human</option></select></div>
        </div>
        <div class="form-row" style="display:grid;grid-template-columns:1fr 1fr;gap:8px">
          <div><label>Allow paths (globs, CSV)</label><input type="text" class="gh-input" name="allow_paths" placeholder="experiments/**,evals/**" /></div>
          <div><label>Deny paths (globs, CSV)</label><input type="text" class="gh-input" name="deny_paths" placeholder="infra/**,go.mod" /></div>
        </div>
        <div class="form-row">
          <label style="display:flex;align-items:center;gap:6px;font-weight:500">
            <input type="checkbox" name="allow_land" /> Allow direct land to base branch (otherwise requires Review Inbox)
          </label>
        </div>
        <button type="submit" class="btn btn-primary">Generate token</button>
      </form>
      <div id="newTokOut" style="margin-top:12px"></div>
      <div class="form-actions"><button type="button" class="btn" id="btnCancelModal">Close</button></div>
    `);
    document.getElementById('btnCancelModal').onclick = closeModal;
    document.getElementById('btnSaveBrowserTok').onclick = () => {
      const val = document.getElementById('inpBrowserTok').value.trim();
      if (val) {
        localStorage.setItem('yo_git_token', val);
        toast('Browser token saved');
      } else {
        localStorage.removeItem('yo_git_token');
        toast('Browser token cleared');
      }
      showTokensModal();
    };
    document.getElementById('btnClearBrowserTok')?.addEventListener('click', () => {
      localStorage.removeItem('yo_git_token');
      toast('Browser token cleared');
      showTokensModal();
    });
    document.getElementById('frmNewTok').onsubmit = async (e) => {
      e.preventDefault();
      const fd = new FormData(e.target);
      const csv = (v) => String(v || '').split(',').map((s) => s.trim()).filter(Boolean);
      const tok = await api('/api/tokens', {
        method: 'POST',
        body: JSON.stringify({
          name: fd.get('name'),
          owner: state.meta.default_owner,
          role: fd.get('role'),
          allow_paths: csv(fd.get('allow_paths')),
          deny_paths: csv(fd.get('deny_paths')),
          allow_land: fd.get('allow_land') === 'on',
        }),
      });
      document.getElementById('newTokOut').innerHTML = `
        <div class="box" style="padding:10px;border-color:#238636">
          <div style="font-size:12px;color:#3fb950;margin-bottom:4px">Copy this ${esc(tok.role)} token now (Authorization: Bearer &lt;token&gt;):</div>
          <code style="word-break:break-all">${esc(tok.value)}</code>
        </div>
      `;
    };
  }

  async function renderDashboard() {
    breadcrumb.innerHTML = `<a href="/" data-nav="/">Dashboard</a>`;
    const [data, actData] = await Promise.all([
      api('/api/repos'),
      api('/api/activity').catch(() => ({ activity: [] })),
    ]);
    state.repos = data.repos || [];
    const activity = actData.activity || [];
    const q = state.filter.toLowerCase();
    const filtered = state.repos.filter((r) => `${r.owner}/${r.name} ${r.description}`.toLowerCase().includes(q));

    const sideItems = filtered.map((r) => `
      <li><a href="/${esc(r.owner)}/${esc(r.name)}" data-nav="/${esc(r.owner)}/${esc(r.name)}">
        <span>📁</span><span>${esc(r.owner)}/${esc(r.name)}</span>
      </a></li>
    `).join('') || '<li class="side-muted">No repositories yet.</li>';

    const cards = filtered.map((r) => `
      <div class="repo-card">
        <div>
          <div class="repo-card-title">
            <a href="/${esc(r.owner)}/${esc(r.name)}" data-nav="/${esc(r.owner)}/${esc(r.name)}">${esc(r.owner)} / ${esc(r.name)}</a>
            <span class="pill">${r.private ? 'Private' : 'Public'}</span>
            ${r.mirror_url ? `<span class="pill pill-mirror">⇄ GitHub Mirror ${r.mirror_status ? '· ' + esc(r.mirror_status) : ''}</span>` : ''}
          </div>
          ${r.description ? `<div class="repo-card-desc">${esc(r.description)}</div>` : ''}
          <div class="repo-card-meta">
            <span>⎇ ${esc(r.default_branch || 'main')}</span>
            <span>⊙ ${r.open_issues || 0} open issues</span>
            <span>⇄ ${r.open_prs || 0} open PRs</span>
            <span>Updated ${relTime(r.updated_at)}</span>
          </div>
        </div>
        <div style="display:flex;align-items:flex-start;gap:8px">
          <a class="btn btn-sm" href="/${esc(r.owner)}/${esc(r.name)}" data-nav="/${esc(r.owner)}/${esc(r.name)}">Open</a>
        </div>
      </div>
    `).join('') || `
      <div class="box empty-setup">
        <h3 style="margin-top:0">Welcome to yo-git</h3>
        <p class="side-muted">Create your first repository or import an existing repo from GitHub with automatic outbound mirroring.</p>
        <div style="display:flex;gap:10px;margin-top:12px">
          <button class="btn btn-primary" id="emptyNewRepo">New repository</button>
          <button class="btn" id="emptyImportRepo">Import from GitHub</button>
        </div>
      </div>
    `;

    root.innerHTML = `
      <div class="dash-layout">
        <aside class="dash-sidebar">
          <div class="dash-sidebar-head">
            <h3>Top Repositories</h3>
            <button class="btn btn-primary btn-sm" id="sideNewRepo">New</button>
          </div>
          <ul class="dash-repo-list">${sideItems}</ul>
        </aside>
        <section class="dash-main">
          <div class="dash-main-head">
            <h2>Repositories</h2>
            <div style="display:flex;gap:8px">
              <button class="btn" id="mainImportRepo">Import from GitHub</button>
              <button class="btn btn-primary" id="mainNewRepo">New repository</button>
            </div>
          </div>
          ${cards}
          ${activity.length ? `
            <div class="activity-list">
              <h3 style="margin:20px 0 8px">Recent Activity</h3>
              <div class="box">
                ${activity.slice(0, 12).map((ev) => `
                  <div class="activity-item">
                    <span><strong>${esc(ev.actor)}</strong> <a href="${esc(ev.url || '/')}" data-nav="${esc(ev.url || '/')}">${esc(ev.summary)}</a></span>
                    <span class="side-muted">${relTime(ev.created_at)}</span>
                  </div>
                `).join('')}
              </div>
            </div>
          ` : ''}
        </section>
      </div>
    `;
    document.getElementById('sideNewRepo')?.addEventListener('click', showNewRepoModal);
    document.getElementById('mainNewRepo')?.addEventListener('click', showNewRepoModal);
    document.getElementById('mainImportRepo')?.addEventListener('click', showImportRepoModal);
    document.getElementById('emptyNewRepo')?.addEventListener('click', showNewRepoModal);
    document.getElementById('emptyImportRepo')?.addEventListener('click', showImportRepoModal);
  }

  function renderRepoShell(info, activeTab, bodyHTML) {
    const r = info.repo;
    const base = `/${r.owner}/${r.name}`;
    breadcrumb.innerHTML = `
      <a href="/" data-nav="/">${esc(r.owner)}</a>
      <span class="sep">/</span>
      <a href="${base}" data-nav="${base}">${esc(r.name)}</a>
    `;

    const mirrorPill = r.mirror_url
      ? `<span class="pill ${r.mirror_status === 'error' ? 'pill-closed' : 'pill-mirror'}" title="${esc(r.mirror_error || r.mirror_url)}">⇄ GitHub Mirror · ${esc(r.mirror_status || 'configured')}</span>
         <button class="btn btn-sm" id="btnTopSyncMirror">Sync mirror</button>`
      : '';

    root.innerHTML = `
      <div class="repo-subheader">
        <div class="repo-title-row">
          <div class="repo-title-left">
            <a href="/" data-nav="/">${esc(r.owner)}</a>
            <span class="side-muted">/</span>
            <a href="${base}" data-nav="${base}"><strong>${esc(r.name)}</strong></a>
            <span class="pill">${r.private ? 'Private' : 'Public'}</span>
          </div>
          <div style="display:flex;align-items:center;gap:8px">${mirrorPill}</div>
        </div>
        <div class="repo-tabs">
          <button class="repo-tab ${activeTab === 'code' ? 'active' : ''}" data-nav="${base}">&lt;&gt; Code</button>
          <button class="repo-tab ${activeTab === 'inbox' ? 'active' : ''}" data-nav="${base}/inbox">⚡ Review Inbox <span class="tab-count">${info.open_changesets || 0}</span></button>
          <button class="repo-tab ${activeTab === 'issues' ? 'active' : ''}" data-nav="${base}/issues">⊙ Issues <span class="tab-count">${info.open_issues}</span></button>
          <button class="repo-tab ${activeTab === 'pulls' ? 'active' : ''}" data-nav="${base}/pulls">⇄ Pull requests <span class="tab-count">${info.open_prs}</span></button>
          <button class="repo-tab ${activeTab === 'releases' ? 'active' : ''}" data-nav="${base}/releases">🏷 Releases <span class="tab-count">${(info.releases || []).length}</span></button>
          <button class="repo-tab ${activeTab === 'settings' ? 'active' : ''}" data-nav="${base}/settings">⚙ Settings</button>
        </div>
      </div>
      <div class="repo-container">${bodyHTML}</div>
    `;

    document.getElementById('btnTopSyncMirror')?.addEventListener('click', async () => {
      try {
        toast('Syncing mirror to GitHub...');
        await api(`/api/repos/${r.owner}/${r.name}/mirror`, { method: 'POST' });
        toast('GitHub mirror synced!');
        route();
      } catch (err) {
        toast(err.message, true);
      }
    });
  }

  async function renderCodeView(owner, name, mode, ref, subPath) {
    const info = await api(`/api/repos/${owner}/${name}`);
    const r = info.repo;
    const activeRef = ref || r.default_branch || 'main';
    const base = `/${owner}/${name}`;

    if (info.empty) {
      const cloneURL = info.clone_url;
      renderRepoShell(info, 'code', `
        <div class="box empty-setup">
          <h3 style="margin-top:0">Quick setup — if you've done this kind of thing before</h3>
          <div class="clone-input-row" style="max-width:520px;margin-bottom:16px">
            <input type="text" class="gh-input" value="${esc(cloneURL)}" readonly />
            <button class="btn" id="btnCopyEmptyClone">Copy</button>
          </div>
          <h4>…or create a new repository on the command line</h4>
          <pre>echo "# ${esc(name)}" >> README.md
git init
git add README.md
git commit -m "first commit"
git branch -M ${esc(activeRef)}
git remote add origin ${esc(cloneURL)}
git push -u origin ${esc(activeRef)}</pre>
          <h4>…or push an existing repository from the command line</h4>
          <pre>git remote add origin ${esc(cloneURL)}
git branch -M ${esc(activeRef)}
git push -u origin ${esc(activeRef)}</pre>
        </div>
      `);
      document.getElementById('btnCopyEmptyClone')?.addEventListener('click', () => {
        navigator.clipboard?.writeText(cloneURL);
        toast('Copied clone URL');
      });
      return;
    }

    const branchOpts = (info.branches || []).map((b) =>
      `<option value="${esc(b)}" ${b === activeRef ? 'selected' : ''}>⎇ ${esc(b)}</option>`
    ).join('');

    if (mode === 'blob') {
      const blob = await api(`/api/repos/${owner}/${name}/blob?ref=${encodeURIComponent(activeRef)}&path=${encodeURIComponent(subPath)}`);
      const lines = (blob.content || '').split('\n');
      const codeRows = blob.is_binary
        ? `<div style="padding:20px" class="side-muted">Binary file (${blob.size} bytes)</div>`
        : `<table class="code-table">${lines.map((l, i) => `<tr><td class="code-ln">${i + 1}</td><td class="code-line">${esc(l)}</td></tr>`).join('')}</table>`;

      const crumbs = subPath.split('/').map((seg, idx, arr) => {
        const part = arr.slice(0, idx + 1).join('/');
        if (idx === arr.length - 1) return `<strong>${esc(seg)}</strong>`;
        return `<a href="${base}/tree/${encodeURIComponent(activeRef)}/${part}" data-nav="${base}/tree/${encodeURIComponent(activeRef)}/${part}">${esc(seg)}</a>`;
      }).join(' / ');

      renderRepoShell(info, 'code', `
        <div class="code-toolbar">
          <div class="code-toolbar-left">
            <select id="branchSelect" class="gh-select">${branchOpts}</select>
            <span><a href="${base}" data-nav="${base}">${esc(name)}</a> / ${crumbs}</span>
          </div>
          <div class="code-toolbar-right">
            <button class="btn btn-sm" id="btnCopyRaw">Copy raw</button>
            <button class="btn btn-sm" id="btnEditFile">Edit file</button>
          </div>
        </div>
        <div class="box">
          <div class="box-header">
            <span>${lines.length} lines · ${blob.size} bytes</span>
            <span>${esc(activeRef)}</span>
          </div>
          <div id="blobViewer">${codeRows}</div>
        </div>
      `);

      document.getElementById('branchSelect').onchange = (e) => navigate(`${base}/blob/${encodeURIComponent(e.target.value)}/${subPath}`);
      document.getElementById('btnCopyRaw').onclick = () => { navigator.clipboard?.writeText(blob.content || ''); toast('Copied file contents'); };
      document.getElementById('btnEditFile').onclick = () => {
        document.getElementById('blobViewer').innerHTML = `
          <form id="frmSaveFile" style="padding:16px">
            <textarea class="gh-textarea" name="content" rows="22">${esc(blob.content || '')}</textarea>
            <div style="display:flex;gap:8px;margin-top:10px">
              <input class="gh-input" name="message" value="Update ${esc(subPath)}" style="flex:1" required />
              <button type="submit" class="btn btn-primary">Commit changes</button>
            </div>
          </form>
        `;
        document.getElementById('frmSaveFile').onsubmit = async (ev) => {
          ev.preventDefault();
          const fd = new FormData(ev.target);
          try {
            await api(`/api/repos/${owner}/${name}/blob`, {
              method: 'PUT',
              body: JSON.stringify({ branch: activeRef, path: subPath, content: fd.get('content'), message: fd.get('message') }),
            });
            toast('Committed changes');
            route();
          } catch (err) {
            toast(err.message, true);
          }
        };
      };
      return;
    }

    // Tree view
    const tree = await api(`/api/repos/${owner}/${name}/tree?ref=${encodeURIComponent(activeRef)}&path=${encodeURIComponent(subPath || '')}`);
    const parentRow = subPath ? (() => {
      const up = subPath.split('/').slice(0, -1).join('/');
      const href = up ? `${base}/tree/${encodeURIComponent(activeRef)}/${up}` : `${base}/tree/${encodeURIComponent(activeRef)}`;
      return `<div class="file-row"><span>📁</span><a class="file-name" href="${href}" data-nav="${href}">..</a><span></span><span></span></div>`;
    })() : '';

    const rows = (tree.entries || []).map((e) => {
      const icon = e.type === 'tree' ? '📁' : '📄';
      const href = `${base}/${e.type === 'tree' ? 'tree' : 'blob'}/${encodeURIComponent(activeRef)}/${e.path}`;
      return `
        <div class="file-row">
          <span>${icon}</span>
          <a class="file-name" href="${href}" data-nav="${href}">${esc(e.name)}</a>
          <span class="file-msg">${esc(e.last_commit_msg || '')}</span>
          <span class="file-time">${esc(e.last_commit_at || '')}</span>
        </div>
      `;
    }).join('');

    const lc = tree.last_commit;
    const commitBanner = lc ? `
      <div class="box-header">
        <div style="display:flex;align-items:center;gap:8px;min-width:0">
          <strong>${esc(lc.author)}</strong>
          <a href="${base}/commit/${esc(lc.sha)}" data-nav="${base}/commit/${esc(lc.sha)}" style="color:var(--fg-muted);overflow:hidden;text-overflow:ellipsis;white-space:nowrap">${esc(lc.subject)}</a>
        </div>
        <div style="display:flex;align-items:center;gap:12px;white-space:nowrap">
          <a href="${base}/commit/${esc(lc.sha)}" data-nav="${base}/commit/${esc(lc.sha)}" style="font-family:var(--font-mono);font-size:12px">${esc(lc.short_sha)}</a>
          <span class="side-muted">${esc(lc.relative)}</span>
          <a href="${base}/commits/${encodeURIComponent(activeRef)}" data-nav="${base}/commits/${encodeURIComponent(activeRef)}" class="btn btn-sm">⏱ Commits</a>
        </div>
      </div>
    ` : '';

    const readmeCard = tree.readme_content ? `
      <div class="box">
        <div class="box-header"><strong>📖 ${esc(tree.readme_name || 'README.md')}</strong></div>
        <div class="markdown-body">${renderMarkdown(tree.readme_content)}</div>
      </div>
    ` : '';

    const activeScope = (info.branch_scopes || {})[activeRef] || [];
    const scopePillHTML = activeScope.length > 0
      ? `<button class="check-pill check-pass" id="btnEditBranchScope" title="Click to edit declared folder scope for ${esc(activeRef)}" style="cursor:pointer">📁 scope: ${esc(activeScope.join(', '))}</button>`
      : `<button class="btn btn-sm" id="btnEditBranchScope" title="Declare where the bulk of changes on this branch should live">Set scope</button>`;

    renderRepoShell(info, 'code', `
      <div class="code-grid">
        <div>
          <div class="code-toolbar">
            <div class="code-toolbar-left">
              <select id="branchSelect" class="gh-select">${branchOpts}</select>
              <button class="btn btn-sm" id="btnNewBranch" title="Create a branch with a declared folder scope">+ Branch</button>
              ${scopePillHTML}
            </div>
            <div class="code-toolbar-right">
              <button class="btn" id="btnAddFile">Add file +</button>
              <div class="dropdown-wrap">
                <button class="btn btn-primary" id="btnCloneDrop">&lt;&gt; Code ▾</button>
                <div id="clonePopover" class="clone-popover hidden">
                  <div style="font-weight:600;font-size:13px">Clone via HTTPS</div>
                  <div class="clone-input-row">
                    <input type="text" class="gh-input" value="${esc(info.clone_url)}" readonly id="cloneUrlInput" />
                    <button class="btn btn-sm" id="btnCopyClone">Copy</button>
                  </div>
                  <div class="side-muted" style="font-size:12px;margin-top:8px">Works with standard <code>git clone</code>, <code>git push</code>, and <code>git pull</code>.</div>
                </div>
              </div>
            </div>
          </div>

          <div class="box">
            ${commitBanner}
            ${parentRow}
            ${rows}
          </div>
          ${readmeCard}
        </div>

        <aside>
          <div class="side-section">
            <h4>About</h4>
            <p class="side-muted" style="margin:0">${esc(r.description || 'No description provided.')}</p>
          </div>
          <div class="side-section">
            <h4>GitHub Mirror</h4>
            ${r.mirror_url ? `
              <div class="side-muted" style="word-break:break-all;margin-bottom:8px">${esc(r.mirror_url)}</div>
              <div style="display:flex;gap:6px;align-items:center;flex-wrap:wrap">
                <span class="pill ${r.mirror_status === 'error' ? 'pill-closed' : 'pill-open'}">${esc(r.mirror_status || 'ready')}</span>
                <span class="side-muted" style="font-size:12px">${r.mirror_last_at ? relTime(r.mirror_last_at) : ''}</span>
              </div>
              <button class="btn btn-sm" id="btnSideSync" style="margin-top:10px">Sync to GitHub now</button>
            ` : `<p class="side-muted" style="margin:0 0 8px">Not configured.</p><a class="btn btn-sm" href="${base}/settings" data-nav="${base}/settings">Configure mirror</a>`}
          </div>
          <div class="side-section">
            <h4>Quick Clone</h4>
            <code style="font-size:12px;color:var(--fg-muted);word-break:break-all">git clone ${esc(info.clone_url)}</code>
          </div>
        </aside>
      </div>
    `);

    document.getElementById('branchSelect').onchange = (e) => {
      const next = subPath ? `${base}/tree/${encodeURIComponent(e.target.value)}/${subPath}` : `${base}/tree/${encodeURIComponent(e.target.value)}`;
      navigate(next);
    };
    document.getElementById('btnNewBranch')?.addEventListener('click', () => {
      openModal(`
        <h3>Create a new branch</h3>
        <form id="frmNewBranch">
          <div class="form-row"><label>Branch name</label><input type="text" class="gh-input" name="name" placeholder="feat/auth-flow" required autofocus /></div>
          <div class="form-row"><label>From branch</label><select class="gh-select" name="from_ref">${branchOpts}</select></div>
          <div class="form-row">
            <label>Folder scope <span class="side-muted" style="font-weight:400">(where the bulk of the change should be — soft warning on drift)</span></label>
            <input type="text" class="gh-input" name="scope_paths" placeholder="e.g. src/auth/, internal/store/" />
          </div>
          <div class="form-actions">
            <button type="button" class="btn" id="btnCancelModal">Cancel</button>
            <button type="submit" class="btn btn-primary">Create branch</button>
          </div>
        </form>
      `);
      document.getElementById('btnCancelModal').onclick = closeModal;
      document.getElementById('frmNewBranch').onsubmit = async (ev) => {
        ev.preventDefault();
        const fd = new FormData(ev.target);
        const scopes = String(fd.get('scope_paths') || '').split(',').map((s) => s.trim()).filter(Boolean);
        try {
          const created = await api(`/api/repos/${owner}/${name}/branches`, {
            method: 'POST',
            body: JSON.stringify({ name: fd.get('name'), from_ref: fd.get('from_ref'), scope_paths: scopes }),
          });
          closeModal();
          toast(`Created branch ${created.name}`);
          navigate(`${base}/tree/${encodeURIComponent(created.name)}`);
        } catch (err) { toast(err.message, true); }
      };
    });
    document.getElementById('btnEditBranchScope')?.addEventListener('click', () => {
      openModal(`
        <h3>Folder scope for <code>${esc(activeRef)}</code></h3>
        <form id="frmBranchScope">
          <div class="form-row">
            <label>Where the bulk of the change should be <span class="side-muted" style="font-weight:400">(comma-separated folders, soft warning only)</span></label>
            <input type="text" class="gh-input" name="scope_paths" value="${esc(activeScope.join(', '))}" placeholder="e.g. src/auth/, docs/" autofocus />
          </div>
          <div class="form-actions">
            <button type="button" class="btn" id="btnCancelModal">Cancel</button>
            <button type="submit" class="btn btn-primary">Save scope</button>
          </div>
        </form>
      `);
      document.getElementById('btnCancelModal').onclick = closeModal;
      document.getElementById('frmBranchScope').onsubmit = async (ev) => {
        ev.preventDefault();
        const fd = new FormData(ev.target);
        const scopes = String(fd.get('scope_paths') || '').split(',').map((s) => s.trim()).filter(Boolean);
        try {
          await api(`/api/repos/${owner}/${name}/branches/scope`, {
            method: 'PUT',
            body: JSON.stringify({ branch: activeRef, scope_paths: scopes }),
          });
          closeModal();
          toast('Updated branch folder scope');
          route();
        } catch (err) { toast(err.message, true); }
      };
    });
    document.getElementById('btnCloneDrop').onclick = (e) => {
      e.stopPropagation();
      document.getElementById('clonePopover').classList.toggle('hidden');
    };
    document.getElementById('btnCopyClone').onclick = () => {
      navigator.clipboard?.writeText(info.clone_url);
      toast('Copied clone URL');
    };
    document.getElementById('btnSideSync')?.addEventListener('click', async () => {
      try {
        toast('Syncing mirror...');
        await api(`/api/repos/${owner}/${name}/mirror`, { method: 'POST' });
        toast('Synced to GitHub!');
        route();
      } catch (err) { toast(err.message, true); }
    });
    document.getElementById('btnAddFile').onclick = () => {
      openModal(`
        <h3>Create new file on ${esc(activeRef)}</h3>
        <form id="frmAddFile">
          <div class="form-row"><label>File path</label><input type="text" class="gh-input" name="path" placeholder="${subPath ? esc(subPath) + '/' : ''}notes.md" required autofocus /></div>
          <div class="form-row"><label>Contents</label><textarea class="gh-textarea" name="content" rows="10"></textarea></div>
          <div class="form-row"><label>Commit message</label><input type="text" class="gh-input" name="message" value="Add new file" required /></div>
          <div class="form-actions">
            <button type="button" class="btn" id="btnCancelModal">Cancel</button>
            <button type="submit" class="btn btn-primary">Commit new file</button>
          </div>
        </form>
      `);
      document.getElementById('btnCancelModal').onclick = closeModal;
      document.getElementById('frmAddFile').onsubmit = async (ev) => {
        ev.preventDefault();
        const fd = new FormData(ev.target);
        try {
          await api(`/api/repos/${owner}/${name}/blob`, {
            method: 'PUT',
            body: JSON.stringify({ branch: activeRef, path: fd.get('path'), content: fd.get('content'), message: fd.get('message') }),
          });
          closeModal();
          toast('Committed new file');
          route();
        } catch (err) { toast(err.message, true); }
      };
    };
  }

  async function renderCommitsView(owner, name, ref) {
    const info = await api(`/api/repos/${owner}/${name}`);
    const activeRef = ref || info.repo.default_branch || 'main';
    const data = await api(`/api/repos/${owner}/${name}/commits?ref=${encodeURIComponent(activeRef)}&limit=60`);
    const base = `/${owner}/${name}`;
    const rows = (data.commits || []).map((c) => `
      <div class="list-row">
        <div>
          <a class="list-row-title" href="${base}/commit/${esc(c.sha)}" data-nav="${base}/commit/${esc(c.sha)}">${esc(c.subject)}</a>
          <div class="list-row-meta"><strong>${esc(c.author)}</strong> committed ${esc(c.relative)}</div>
        </div>
        <a class="btn btn-sm" style="font-family:var(--font-mono)" href="${base}/commit/${esc(c.sha)}" data-nav="${base}/commit/${esc(c.sha)}">${esc(c.short_sha)}</a>
      </div>
    `).join('') || '<div style="padding:16px" class="side-muted">No commits yet.</div>';

    renderRepoShell(info, 'code', `
      <div class="code-toolbar">
        <h3 style="margin:0">Commits on <code>${esc(activeRef)}</code></h3>
        <a class="btn btn-sm" href="${base}" data-nav="${base}">← Back to code</a>
      </div>
      <div class="box">${rows}</div>
    `);
  }

  async function renderCommitDetail(owner, name, sha) {
    const info = await api(`/api/repos/${owner}/${name}`);
    const data = await api(`/api/repos/${owner}/${name}/commits/${encodeURIComponent(sha)}`);
    const c = data.commit;
    renderRepoShell(info, 'code', `
      <div class="box">
        <div class="box-header">
          <div><strong>${esc(c.subject)}</strong><div class="side-muted" style="font-size:12px">${esc(c.author)} committed ${esc(c.relative)}</div></div>
          <code>${esc(c.sha)}</code>
        </div>
        ${c.body ? `<div style="padding:12px 16px;white-space:pre-wrap" class="side-muted">${esc(c.body)}</div>` : ''}
      </div>
      ${renderDiffFiles(data.files)}
    `);
  }

  async function renderIssuesView(owner, name, issueNum) {
    const info = await api(`/api/repos/${owner}/${name}`);
    const base = `/${owner}/${name}`;

    if (issueNum) {
      const iss = await api(`/api/repos/${owner}/${name}/issues/${issueNum}`);
      const comments = (iss.comments || []).map((c) => `
        <div class="comment-card">
          <div class="comment-head"><strong>${esc(c.author)}</strong> commented ${relTime(c.created_at)}</div>
          <div class="comment-body">${esc(c.body)}</div>
        </div>
      `).join('');

      renderRepoShell(info, 'issues', `
        <div style="margin-bottom:16px">
          <h2 style="margin:0 0 8px">${esc(iss.title)} <span class="side-muted" style="font-weight:400">#${iss.number}</span></h2>
          <div style="display:flex;align-items:center;gap:10px">
            <span class="pill ${iss.state === 'open' ? 'pill-open' : 'pill-closed'}">${esc(iss.state)}</span>
            <span class="side-muted"><strong>${esc(iss.author)}</strong> opened this issue ${relTime(iss.created_at)}</span>
          </div>
        </div>
        <div class="comment-card">
          <div class="comment-head"><strong>${esc(iss.author)}</strong> opened ${relTime(iss.created_at)}</div>
          <div class="comment-body">${esc(iss.body || 'No description provided.')}</div>
        </div>
        ${comments}
        <form id="frmIssueComment" class="box" style="padding:14px">
          <textarea class="gh-textarea" name="body" rows="4" placeholder="Leave a comment" required></textarea>
          <div style="display:flex;justify-content:flex-end;gap:8px;margin-top:10px">
            <button type="button" class="btn" id="btnToggleIssue">${iss.state === 'open' ? 'Close issue' : 'Reopen issue'}</button>
            <button type="submit" class="btn btn-primary">Comment</button>
          </div>
        </form>
      `);
      document.getElementById('btnToggleIssue').onclick = async () => {
        const next = iss.state === 'open' ? 'closed' : 'open';
        await api(`/api/repos/${owner}/${name}/issues/${issueNum}`, { method: 'PATCH', body: JSON.stringify({ state: next }) });
        toast(`Issue ${next}`);
        route();
      };
      document.getElementById('frmIssueComment').onsubmit = async (e) => {
        e.preventDefault();
        const fd = new FormData(e.target);
        await api(`/api/repos/${owner}/${name}/issues/${issueNum}/comments`, { method: 'POST', body: JSON.stringify({ body: fd.get('body') }) });
        route();
      };
      return;
    }

    const data = await api(`/api/repos/${owner}/${name}/issues`);
    const issues = data.issues || [];
    const rows = issues.map((it) => `
      <div class="list-row">
        <div>
          <span class="pill ${it.state === 'open' ? 'pill-open' : 'pill-closed'}" style="margin-right:6px">${esc(it.state)}</span>
          <a class="list-row-title" href="${base}/issues/${it.number}" data-nav="${base}/issues/${it.number}">${esc(it.title)}</a>
          <div class="list-row-meta">#${it.number} opened ${relTime(it.created_at)} by ${esc(it.author)} · ${(it.comments || []).length} comments</div>
        </div>
      </div>
    `).join('') || '<div style="padding:24px;text-align:center" class="side-muted">No issues yet.</div>';

    renderRepoShell(info, 'issues', `
      <div class="code-toolbar">
        <h3 style="margin:0">Issues</h3>
        <button class="btn btn-primary" id="btnNewIssue">New issue</button>
      </div>
      <div class="box">${rows}</div>
    `);
    document.getElementById('btnNewIssue').onclick = () => {
      openModal(`
        <h3>New issue</h3>
        <form id="frmNewIssue">
          <div class="form-row"><label>Title</label><input type="text" class="gh-input" name="title" required autofocus /></div>
          <div class="form-row"><label>Description</label><textarea class="gh-textarea" name="body" rows="6"></textarea></div>
          <div class="form-actions">
            <button type="button" class="btn" id="btnCancelModal">Cancel</button>
            <button type="submit" class="btn btn-primary">Submit new issue</button>
          </div>
        </form>
      `);
      document.getElementById('btnCancelModal').onclick = closeModal;
      document.getElementById('frmNewIssue').onsubmit = async (e) => {
        e.preventDefault();
        const fd = new FormData(e.target);
        const created = await api(`/api/repos/${owner}/${name}/issues`, {
          method: 'POST',
          body: JSON.stringify({ title: fd.get('title'), body: fd.get('body') }),
        });
        closeModal();
        navigate(`${base}/issues/${created.number}`);
      };
    };
  }

  async function renderPullsView(owner, name, prNum) {
    const info = await api(`/api/repos/${owner}/${name}`);
    const base = `/${owner}/${name}`;

    if (prNum) {
      const data = await api(`/api/repos/${owner}/${name}/pulls/${prNum}`);
      const pr = data.pull;
      const cmp = data.compare;
      const ciRuns = data.ci_runs || [];
      const scopeRep = data.scope_report || null;
      const outSet = scopeRep && scopeRep.out_of_scope ? new Set(scopeRep.out_of_scope) : null;
      const stateCls = pr.state === 'merged' ? 'pill-merged' : (pr.state === 'open' ? 'pill-open' : 'pill-closed');
      const comments = (pr.comments || []).map((c) => `
        <div class="comment-card">
          <div class="comment-head"><strong>${esc(c.author)}</strong> commented ${relTime(c.created_at)}</div>
          <div class="comment-body">${esc(c.body)}</div>
        </div>
      `).join('');

      const reviews = pr.reviews || [];
      const reviewPills = reviews.map((rv) => {
        const cls = rv.state === 'approved' ? 'check-pass' : rv.state === 'changes_requested' ? 'check-fail' : 'check-pending';
        const icon = rv.state === 'approved' ? '✓ Approved' : rv.state === 'changes_requested' ? '✕ Changes requested' : '💬 Reviewed';
        return `<span class="check-pill ${cls}" title="${esc(rv.body || '')}">${icon} by ${esc(rv.author)}</span>`;
      }).join('');
      const reviewCards = reviews.map((rv) => `
        <div class="comment-card" style="border-color:${rv.state === 'approved' ? 'rgba(63,185,80,0.45)' : rv.state === 'changes_requested' ? 'rgba(248,81,73,0.45)' : 'var(--border)'}">
          <div class="comment-head"><strong>${esc(rv.author)}</strong> · <strong>${esc(rv.state.replace('_', ' '))}</strong> ${relTime(rv.created_at)}</div>
          <div class="comment-body">${esc(rv.body || '(No summary text)')}</div>
        </div>
      `).join('');

      const latestCI = ciRuns[0] || null;
      const ciBanner = `
        <div class="box" style="padding:10px 14px;margin-bottom:12px">
          <div style="display:flex;justify-content:space-between;align-items:center;gap:8px;flex-wrap:wrap">
            <div style="display:flex;align-items:center;gap:8px;flex-wrap:wrap">
              <strong>Checks</strong>
              ${latestCI
                ? `<span class="check-pill ${latestCI.status === 'pass' ? 'check-pass' : 'check-fail'}">${latestCI.status === 'pass' ? '✓' : '✕'} ${esc(latestCI.command)} (${latestCI.duration_ms}ms)</span>`
                : '<span class="side-muted" style="font-size:12px">No CI runs yet on this branch</span>'}
            </div>
            <button class="btn btn-sm" id="btnRunPRCI">▶ Run CI</button>
          </div>
          ${latestCI && latestCI.output ? `<details style="margin-top:8px"><summary class="side-muted" style="cursor:pointer;font-size:12px">View CI output</summary><pre style="margin:8px 0 0;padding:10px;background:#010409;border-radius:6px;overflow-x:auto;font-size:12px">${esc(latestCI.output)}</pre></details>` : ''}
        </div>
      `;

      let scopeBanner = '';
      if (scopeRep) {
        const scopesStr = (scopeRep.scope_paths || []).map((s) => `<code>${esc(s)}</code>`).join(', ');
        if (scopeRep.has_drift) {
          const driftedList = (scopeRep.out_of_scope || []).map((f) => `<code>${esc(f)}</code>`).join(', ');
          scopeBanner = `
            <div class="box" style="padding:12px 14px;margin-bottom:12px;border-color:rgba(210,153,34,0.75);background:rgba(210,153,34,0.08)">
              <div style="display:flex;justify-content:space-between;align-items:center;gap:8px;flex-wrap:wrap">
                <strong style="color:#d29922">⚠ Soft scope warning: ${scopeRep.out_of_scope.length} of ${scopeRep.total_files} files outside declared folder scope (${scopeRep.in_scope_line_pct}% of diff lines in scope)</strong>
                <button class="btn btn-sm" id="btnEditPRScope">Edit scope</button>
              </div>
              <div class="side-muted" style="font-size:12px;margin-top:4px">Declared bulk scope: ${scopesStr} · Outside scope: ${driftedList}</div>
            </div>
          `;
        } else {
          scopeBanner = `
            <div class="box" style="padding:10px 14px;margin-bottom:12px;border-color:rgba(63,185,80,0.45);display:flex;justify-content:space-between;align-items:center;gap:8px;flex-wrap:wrap">
              <div>
                <strong style="color:#3fb950">✓ In scope (${scopeRep.total_files}/${scopeRep.total_files} files · 100% of diff lines)</strong>
                <span class="side-muted" style="font-size:12px;margin-left:8px">Declared bulk scope: ${scopesStr}</span>
              </div>
              <button class="btn btn-sm" id="btnEditPRScope">Edit scope</button>
            </div>
          `;
        }
      } else if (pr.state === 'open') {
        scopeBanner = `
          <div class="box" style="padding:10px 14px;margin-bottom:12px;display:flex;justify-content:space-between;align-items:center;gap:8px">
            <span class="side-muted" style="font-size:12px">No folder scope declared on this PR yet.</span>
            <button class="btn btn-sm" id="btnEditPRScope">Set folder scope</button>
          </div>
        `;
      }

      const mergeBox = pr.state === 'open' ? `
        <div class="box" style="padding:14px;border-color:${cmp && !cmp.mergeable ? '#f85149' : '#238636'}">
          <div style="display:flex;align-items:center;justify-content:space-between;gap:12px;flex-wrap:wrap">
            <div>
              <strong>${cmp && !cmp.mergeable ? 'This branch has conflicts that must be resolved' : 'This branch has no conflicts with the base branch'}</strong>
              <div class="side-muted" style="font-size:12px">Merging <code>${esc(pr.head_branch)}</code> into <code>${esc(pr.base_branch)}</code></div>
              <label style="display:inline-flex;align-items:center;gap:6px;font-size:12px;margin-top:6px;color:var(--fg-muted)">
                <input type="checkbox" id="chkDeleteBranch" checked /> Delete head branch after merge
              </label>
            </div>
            <div style="display:flex;gap:8px;align-items:center">
              <select id="selMergeStrategy" class="gh-select">
                <option value="merge">Merge commit</option>
                <option value="squash">Squash &amp; merge</option>
                <option value="rebase">Rebase &amp; merge</option>
              </select>
              <button class="btn btn-primary" id="btnMergePR" ${cmp && !cmp.mergeable ? 'disabled' : ''}>Merge pull request</button>
            </div>
          </div>
        </div>
      ` : (pr.state === 'merged' ? `
        <div class="box" style="padding:14px;border-color:#a371f7">
          <strong>Pull request successfully merged (${esc(pr.merge_strategy || 'merge')})</strong>
          <div class="side-muted" style="font-size:12px">Commit <code>${esc(pr.merge_commit || '')}</code> merged by ${esc(pr.merged_by || '')}</div>
        </div>
      ` : '');

      renderRepoShell(info, 'pulls', `
        <div style="margin-bottom:16px">
          <h2 style="margin:0 0 8px">${esc(pr.title)} <span class="side-muted" style="font-weight:400">#${pr.number}</span></h2>
          <div style="display:flex;align-items:center;gap:10px;flex-wrap:wrap">
            <span class="pill ${stateCls}">${esc(pr.state)}</span>
            <span class="side-muted"><strong>${esc(pr.author)}</strong> wants to merge <code>${esc(pr.head_branch)}</code> into <code>${esc(pr.base_branch)}</code></span>
            ${reviewPills}
          </div>
        </div>
        <div class="comment-card">
          <div class="comment-head"><strong>${esc(pr.author)}</strong> opened ${relTime(pr.created_at)}</div>
          <div class="comment-body">${esc(pr.body || 'No description provided.')}</div>
        </div>
        ${comments}
        ${reviewCards}
        ${scopeBanner}
        ${ciBanner}
        ${mergeBox}
        ${pr.state === 'open' ? `
          <form id="frmPRReview" class="box" style="padding:14px;margin-top:12px">
            <div style="font-weight:600;margin-bottom:8px">Submit a review</div>
            <textarea class="gh-textarea" name="body" rows="2" placeholder="Optional review summary..."></textarea>
            <div style="display:flex;justify-content:flex-end;gap:8px;margin-top:8px;flex-wrap:wrap">
              <button type="button" class="btn" data-rev-state="commented">Comment</button>
              <button type="button" class="btn btn-danger" data-rev-state="changes_requested">Request changes</button>
              <button type="button" class="btn btn-primary" data-rev-state="approved">✓ Approve</button>
            </div>
          </form>
        ` : ''}
        <h3 style="margin:20px 0 10px">Files changed (${cmp && cmp.files ? cmp.files.length : 0}) <span class="side-muted" style="font-size:12px;font-weight:400">· hover any line &amp; click + to leave an inline review comment</span></h3>
        ${cmp ? renderDiffFiles(cmp.files, outSet, { comments: pr.inline_comments || [] }) : '<div class="side-muted">Unable to compute diff.</div>'}
        <form id="frmPRComment" class="box" style="padding:14px;margin-top:16px">
          <textarea class="gh-textarea" name="body" rows="3" placeholder="Leave a general comment" required></textarea>
          <div style="display:flex;justify-content:flex-end;gap:8px;margin-top:10px">
            <button type="submit" class="btn btn-primary">Comment</button>
          </div>
        </form>
      `);

      document.getElementById('btnEditPRScope')?.addEventListener('click', () => {
        openModal(`
          <h3>Folder scope for PR #${pr.number}</h3>
          <form id="frmEditPRScope">
            <div class="form-row">
              <label>Where the bulk of the change should be <span class="side-muted" style="font-weight:400">(comma-separated folders, soft warning only)</span></label>
              <input type="text" class="gh-input" name="scope_paths" value="${esc((pr.scope_paths || []).join(', '))}" placeholder="e.g. src/auth/, internal/store/" autofocus />
            </div>
            <div class="form-actions">
              <button type="button" class="btn" id="btnCancelModal">Cancel</button>
              <button type="submit" class="btn btn-primary">Save scope</button>
            </div>
          </form>
        `);
        document.getElementById('btnCancelModal').onclick = closeModal;
        document.getElementById('frmEditPRScope').onsubmit = async (ev) => {
          ev.preventDefault();
          const fd = new FormData(ev.target);
          const scopes = String(fd.get('scope_paths') || '').split(',').map((s) => s.trim()).filter(Boolean);
          try {
            await api(`/api/repos/${owner}/${name}/pulls/${prNum}`, {
              method: 'PATCH',
              body: JSON.stringify({ scope_paths: scopes }),
            });
            closeModal();
            toast('Updated PR folder scope');
            route();
          } catch (err) { toast(err.message, true); }
        };
      });
      document.getElementById('btnMergePR')?.addEventListener('click', async () => {
        try {
          const strategy = document.getElementById('selMergeStrategy')?.value || 'merge';
          const deleteBranch = !!document.getElementById('chkDeleteBranch')?.checked;
          await api(`/api/repos/${owner}/${name}/pulls/${prNum}/merge`, {
            method: 'POST',
            body: JSON.stringify({ strategy, delete_branch: deleteBranch }),
          });
          toast(`Pull request merged (${strategy})!`);
          route();
        } catch (err) { toast(err.message, true); }
      });
      document.getElementById('btnRunPRCI')?.addEventListener('click', async () => {
        const btn = document.getElementById('btnRunPRCI');
        btn.disabled = true;
        btn.textContent = 'Running...';
        try {
          const run = await api(`/api/repos/${owner}/${name}/ci/run`, {
            method: 'POST',
            body: JSON.stringify({ ref: pr.head_branch }),
          });
          toast(`CI ${run.status} (${run.duration_ms}ms)`, run.status !== 'pass');
          route();
        } catch (err) {
          btn.disabled = false;
          btn.textContent = '▶ Run CI';
          toast(err.message, true);
        }
      });
      document.querySelectorAll('#frmPRReview [data-rev-state]').forEach((btn) => {
        btn.onclick = async () => {
          const body = document.querySelector('#frmPRReview textarea[name="body"]')?.value || '';
          try {
            await api(`/api/repos/${owner}/${name}/pulls/${prNum}/reviews`, {
              method: 'POST',
              body: JSON.stringify({ state: btn.getAttribute('data-rev-state'), body }),
            });
            toast('Review submitted');
            route();
          } catch (err) { toast(err.message, true); }
        };
      });
      document.querySelectorAll('.diff-add-btn[data-il-path]').forEach((btn) => {
        btn.onclick = () => {
          const filePath = btn.getAttribute('data-il-path');
          const lineNum = parseInt(btn.getAttribute('data-il-line'), 10);
          openModal(`
            <h3>Review comment on <code>${esc(filePath)}:${lineNum}</code></h3>
            <form id="frmInlineCmt">
              <div class="form-row"><textarea class="gh-textarea" name="body" rows="4" placeholder="Leave an inline code review comment..." required autofocus></textarea></div>
              <div class="form-actions">
                <button type="button" class="btn" id="btnCancelModal">Cancel</button>
                <button type="submit" class="btn btn-primary">Add line comment</button>
              </div>
            </form>
          `);
          document.getElementById('btnCancelModal').onclick = closeModal;
          document.getElementById('frmInlineCmt').onsubmit = async (ev) => {
            ev.preventDefault();
            const fd = new FormData(ev.target);
            try {
              await api(`/api/repos/${owner}/${name}/pulls/${prNum}/inline-comments`, {
                method: 'POST',
                body: JSON.stringify({ path: filePath, line: lineNum, body: fd.get('body') }),
              });
              closeModal();
              toast('Inline comment added');
              route();
            } catch (err) { toast(err.message, true); }
          };
        };
      });
      document.querySelectorAll('[data-il-resolve]').forEach((btn) => {
        btn.onclick = async () => {
          const cid = btn.getAttribute('data-il-resolve');
          const resolved = btn.getAttribute('data-il-next') === '1';
          try {
            await api(`/api/repos/${owner}/${name}/pulls/${prNum}/inline-comments/${cid}`, {
              method: 'PATCH',
              body: JSON.stringify({ resolved }),
            });
            route();
          } catch (err) { toast(err.message, true); }
        };
      });
      document.getElementById('frmPRComment').onsubmit = async (e) => {
        e.preventDefault();
        const fd = new FormData(e.target);
        await api(`/api/repos/${owner}/${name}/pulls/${prNum}/comments`, { method: 'POST', body: JSON.stringify({ body: fd.get('body') }) });
        route();
      };
      return;
    }

    const data = await api(`/api/repos/${owner}/${name}/pulls`);
    const pulls = data.pulls || [];
    const rows = pulls.map((pr) => {
      const cls = pr.state === 'merged' ? 'pill-merged' : (pr.state === 'open' ? 'pill-open' : 'pill-closed');
      let scopeBadge = '';
      if (pr.scope_report) {
        if (pr.scope_report.has_drift) {
          scopeBadge = `<span class="check-pill check-pending" style="margin-left:6px">⚠ drift: ${pr.scope_report.out_of_scope.length}/${pr.scope_report.total_files} outside (${pr.scope_report.in_scope_line_pct}% lines in scope)</span>`;
        } else {
          scopeBadge = `<span class="check-pill check-pass" style="margin-left:6px">✓ in scope</span>`;
        }
      } else if (pr.scope_paths && pr.scope_paths.length) {
        scopeBadge = `<span class="pill" style="margin-left:6px">📁 ${esc(pr.scope_paths.join(', '))}</span>`;
      }
      return `
        <div class="list-row">
          <div>
            <span class="pill ${cls}" style="margin-right:6px">${esc(pr.state)}</span>
            <a class="list-row-title" href="${base}/pulls/${pr.number}" data-nav="${base}/pulls/${pr.number}">${esc(pr.title)}</a>${scopeBadge}
            <div class="list-row-meta">#${pr.number} · <code>${esc(pr.head_branch)}</code> → <code>${esc(pr.base_branch)}</code> · opened ${relTime(pr.created_at)} by ${esc(pr.author)}</div>
          </div>
        </div>
      `;
    }).join('') || '<div style="padding:24px;text-align:center" class="side-muted">No pull requests yet. Push a branch and open one!</div>';

    renderRepoShell(info, 'pulls', `
      <div class="code-toolbar">
        <h3 style="margin:0">Pull requests</h3>
        <button class="btn btn-primary" id="btnNewPR">New pull request</button>
      </div>
      <div class="box">${rows}</div>
    `);

    document.getElementById('btnNewPR').onclick = () => {
      const branches = info.branches || [];
      const branchScopes = info.branch_scopes || {};
      const bOpts = branches.map((b) => `<option value="${esc(b)}">${esc(b)}</option>`).join('');
      const nonDef = branches.find((b) => b !== info.repo.default_branch) || info.repo.default_branch;
      const initialScope = (branchScopes[nonDef] || []).join(', ');
      openModal(`
        <h3>Open a pull request</h3>
        <form id="frmNewPR">
          <div class="form-row" style="display:grid;grid-template-columns:1fr 1fr;gap:10px">
            <div><label>Base branch</label><select class="gh-select" name="base_branch">${bOpts}</select></div>
            <div><label>Compare branch</label><select class="gh-select" name="head_branch" id="selPRHead">${branches.map((b) => `<option value="${esc(b)}" ${b === nonDef ? 'selected' : ''}>${esc(b)}</option>`).join('')}</select></div>
          </div>
          <div class="form-row"><label>Title</label><input type="text" class="gh-input" name="title" placeholder="Describe your change" required autofocus /></div>
          <div class="form-row">
            <label>Folder scope <span class="side-muted" style="font-weight:400">(where the bulk of the change should be — soft warning on drift)</span></label>
            <input type="text" class="gh-input" name="scope_paths" id="inpPRScope" value="${esc(initialScope)}" placeholder="e.g. src/auth/, internal/store/" />
          </div>
          <div class="form-row"><label>Description</label><textarea class="gh-textarea" name="body" rows="5"></textarea></div>
          <div class="form-actions">
            <button type="button" class="btn" id="btnCancelModal">Cancel</button>
            <button type="submit" class="btn btn-primary">Create pull request</button>
          </div>
        </form>
      `);
      document.getElementById('selPRHead').onchange = (ev) => {
        const sc = branchScopes[ev.target.value] || [];
        document.getElementById('inpPRScope').value = sc.join(', ');
      };
      document.getElementById('btnCancelModal').onclick = closeModal;
      document.getElementById('frmNewPR').onsubmit = async (e) => {
        e.preventDefault();
        const fd = new FormData(e.target);
        const scopePaths = String(fd.get('scope_paths') || '').split(',').map((s) => s.trim()).filter(Boolean);
        try {
          const created = await api(`/api/repos/${owner}/${name}/pulls`, {
            method: 'POST',
            body: JSON.stringify({
              base_branch: fd.get('base_branch'),
              head_branch: fd.get('head_branch'),
              title: fd.get('title'),
              body: fd.get('body'),
              scope_paths: scopePaths,
            }),
          });
          closeModal();
          navigate(`${base}/pulls/${created.number}`);
        } catch (err) { toast(err.message, true); }
      };
    };
  }

  async function renderSettingsView(owner, name) {
    const info = await api(`/api/repos/${owner}/${name}`);
    const r = info.repo;
    renderRepoShell(info, 'settings', `
      <div style="max-width:720px">
        <div class="box" style="padding:18px">
          <h3 style="margin-top:0">General</h3>
          <form id="frmRepoSettings">
            <div class="form-row"><label>Description</label><input type="text" class="gh-input" name="description" value="${esc(r.description)}" /></div>
            <div class="form-row"><label>Default branch</label><input type="text" class="gh-input" name="default_branch" value="${esc(r.default_branch)}" /></div>
            <h3 style="margin-top:20px">GitHub Outbound Mirror</h3>
            <div class="form-row"><label>GitHub Remote URL</label><input type="text" class="gh-input" name="mirror_url" value="${esc(r.mirror_url)}" placeholder="https://github.com/you/repo.git" /></div>
            <div class="form-row"><label>GitHub PAT ${info.has_mirror_token ? '(saved — enter new to replace)' : ''}</label><input type="password" class="gh-input" name="mirror_token" placeholder="ghp_..." /></div>
            <div class="form-row"><label style="display:flex;align-items:center;gap:6px;font-weight:500"><input type="checkbox" name="mirror_auto" ${r.mirror_auto ? 'checked' : ''} /> Automatically mirror every push & PR merge to GitHub</label></div>
            <div style="display:flex;gap:8px;margin-top:12px">
              <button type="submit" class="btn btn-primary">Save settings</button>
              <button type="button" class="btn" id="btnSettingsSync">Sync to GitHub now</button>
            </div>
          </form>
        </div>

        <div class="box" style="padding:18px;border-color:rgba(248,81,73,0.45)">
          <h3 style="margin-top:0;color:#f85149">Danger Zone</h3>
          <p class="side-muted">Deleting this repository permanently removes the bare Git repository and all issues/PRs from disk.</p>
          <button class="btn btn-danger" id="btnDeleteRepo">Delete this repository</button>
        </div>
      </div>
    `);

    document.getElementById('frmRepoSettings').onsubmit = async (e) => {
      e.preventDefault();
      const fd = new FormData(e.target);
      try {
        await api(`/api/repos/${owner}/${name}`, {
          method: 'PATCH',
          body: JSON.stringify({
            description: fd.get('description'),
            default_branch: fd.get('default_branch'),
            mirror_url: fd.get('mirror_url'),
            mirror_token: fd.get('mirror_token'),
            mirror_auto: fd.get('mirror_auto') === 'on',
          }),
        });
        toast('Settings saved');
        route();
      } catch (err) { toast(err.message, true); }
    };
    document.getElementById('btnSettingsSync').onclick = async () => {
      try {
        toast('Syncing mirror...');
        await api(`/api/repos/${owner}/${name}/mirror`, { method: 'POST' });
        toast('Synced to GitHub!');
        route();
      } catch (err) { toast(err.message, true); }
    };
    document.getElementById('btnDeleteRepo').onclick = async () => {
      if (!confirm(`Permanently delete ${owner}/${name}?`)) return;
      await api(`/api/repos/${owner}/${name}`, { method: 'DELETE' });
      toast('Repository deleted');
      navigate('/');
    };
  }

  let inboxKeyHandler = null;
  function clearInboxKeys() {
    if (inboxKeyHandler) {
      document.removeEventListener('keydown', inboxKeyHandler);
      inboxKeyHandler = null;
    }
  }

  async function renderInboxView(owner, name, selectedNum) {
    clearInboxKeys();
    const [info, csData] = await Promise.all([
      api(`/api/repos/${owner}/${name}`),
      api(`/api/repos/${owner}/${name}/changesets?state=all`),
    ]);
    const allCS = csData.changesets || [];
    const openCS = allCS.filter((c) => c.state === 'open');
    const queue = openCS.length > 0 ? openCS : allCS;
    let active = queue.find((c) => c.number === selectedNum) || queue[0] || null;

    let detail = null;
    if (active) {
      detail = await api(`/api/repos/${owner}/${name}/changesets/${active.number}`);
    }

    const snap = info.snapshot_stats || {};
    const snapTotal = (snap.hits || 0) + (snap.misses || 0);
    const snapRate = snapTotal > 0 ? `${Math.round((snap.hit_rate || 0) * 100)}%` : '—';

    const renderCheckPills = (checks) => {
      if (!checks || checks.length === 0) {
        return '<span class="check-pill check-pending">⏳ No verification checks reported yet</span>';
      }
      return checks.map((c) => {
        const cls = c.status === 'pass' ? 'check-pass' : c.status === 'fail' ? 'check-fail' : 'check-pending';
        const icon = c.status === 'pass' ? '✓' : c.status === 'fail' ? '✕' : '⏳';
        const sum = c.summary ? ` · ${esc(c.summary)}` : '';
        return `<span class="check-pill ${cls}">${icon} ${esc(c.name)}${sum}</span>`;
      }).join('');
    };

    const railHTML = queue.map((cs) => {
      const checks = cs.checks || [];
      const anyFail = checks.some((c) => c.status === 'fail');
      const allPass = checks.length > 0 && checks.every((c) => c.status === 'pass');
      const badge = anyFail ? '<span style="color:#f85149">✕</span>' : allPass ? '<span style="color:#3fb950">✓</span>' : '<span style="color:#d29922">•</span>';
      const isAct = active && cs.number === active.number;
      return `
        <div class="inbox-item ${isAct ? 'active' : ''}" data-cs="${cs.number}">
          <div class="inbox-item-title">
            <span>${badge} #${cs.number} ${esc(cs.title)}</span>
            <span class="pill">${esc(cs.state)}</span>
          </div>
          <div class="inbox-item-meta">
            ${cs.author_role === 'agent' ? '<span class="agent-badge">🤖 ' + esc(cs.author) + '</span>' : '<span>' + esc(cs.author) + '</span>'}
            <span>${(cs.changed_paths || []).length} files</span>
            <span>→ ${esc(cs.base_branch)}</span>
            <span>${relTime(cs.created_at)}</span>
          </div>
        </div>
      `;
    }).join('') || `<div style="padding:18px" class="side-muted">Queue empty! Agents submit API-first changesets via <code>yo-git submit</code> or <code>POST /api/repos/${esc(owner)}/${esc(name)}/changesets</code>.</div>`;

    let rightHTML = `
      <div class="box" style="padding:24px;text-align:center">
        <h3 style="margin-top:0">⚡ High-Velocity Review Inbox</h3>
        <p class="side-muted">No open changesets in the queue. Submit one via CLI, Agent API, or the button above.</p>
      </div>
    `;

    if (active && detail) {
      const cs = detail.changeset;
      const canLand = cs.state === 'open' && detail.mergeable;
      rightHTML = `
        <div class="box" style="padding:14px 16px;margin-bottom:12px">
          <div style="display:flex;justify-content:space-between;align-items:flex-start;gap:12px;flex-wrap:wrap">
            <div>
              <h3 style="margin:0 0 6px 0">#${cs.number} ${esc(cs.title)}</h3>
              <div class="inbox-item-meta">
                ${cs.author_role === 'agent' ? '<span class="agent-badge">🤖 ' + esc(cs.author) + '</span>' : '<span>👤 ' + esc(cs.author) + '</span>'}
                <span>base: <code>${esc(cs.base_branch)}</code></span>
                <span>ref: <code>${esc(cs.ref_name)}</code></span>
                <span>${detail.mergeable ? '<span style="color:#3fb950">✓ Lock-free mergeable</span>' : '<span style="color:#f85149">⚠ Conflict with ' + esc(cs.base_branch) + '</span>'}</span>
              </div>
              ${cs.body ? `<p style="margin:10px 0 0 0;color:var(--fg-muted)">${esc(cs.body)}</p>` : ''}
            </div>
            <div style="display:flex;gap:8px;align-items:center">
              ${cs.state === 'open' ? `
                <button class="btn btn-primary" id="btnInboxLand" ${canLand ? '' : 'disabled'}>⚡ Land to ${esc(cs.base_branch)} <span class="kbd-hint">m</span></button>
                <button class="btn btn-danger" id="btnInboxClose">Close <span class="kbd-hint">x</span></button>
              ` : `<span class="pill">${esc(cs.state)} ${cs.landed_commit ? '· ' + esc(cs.landed_commit.slice(0, 8)) : ''}</span>`}
            </div>
          </div>
        </div>
        <div class="check-strip">${renderCheckPills(cs.checks)}</div>
        ${renderDiffFiles(detail.files || [])}
      `;
    }

    renderRepoShell(info, 'inbox', `
      <div class="inbox-toolbar">
        <div style="display:flex;align-items:center;gap:10px;flex-wrap:wrap">
          <h3 style="margin:0">⚡ Review Inbox</h3>
          <span class="pill">Snapshots: ${snap.hits || 0} hits / ${snap.misses || 0} misses (${snapRate})</span>
          <span class="side-muted" style="font-size:12px">Keys: <span class="kbd-hint">j</span>/<span class="kbd-hint">k</span> next/prev · <span class="kbd-hint">m</span> 1-key land · <span class="kbd-hint">x</span> close</span>
        </div>
        <button class="btn btn-primary btn-sm" id="btnQuickSubmit">+ Submit changeset</button>
      </div>
      <div class="inbox-layout">
        <div class="inbox-rail">${railHTML}</div>
        <div>${rightHTML}</div>
      </div>
    `);

    const base = `/${owner}/${name}/inbox`;
    document.querySelectorAll('.inbox-item[data-cs]').forEach((el) => {
      el.onclick = () => navigate(`${base}/${el.getAttribute('data-cs')}`);
    });

    const doLand = async () => {
      if (!active || active.state !== 'open') return;
      try {
        const res = await api(`/api/repos/${owner}/${name}/changesets/${active.number}/land`, { method: 'POST' });
        toast(`Landed #${active.number} (${(res.landed_commit || '').slice(0, 8)})`);
        renderInboxView(owner, name, null);
      } catch (err) { toast(err.message, true); }
    };
    const doClose = async () => {
      if (!active || active.state !== 'open') return;
      try {
        await api(`/api/repos/${owner}/${name}/changesets/${active.number}/close`, { method: 'POST' });
        toast(`Closed changeset #${active.number}`);
        renderInboxView(owner, name, null);
      } catch (err) { toast(err.message, true); }
    };

    document.getElementById('btnInboxLand')?.addEventListener('click', doLand);
    document.getElementById('btnInboxClose')?.addEventListener('click', doClose);

    document.getElementById('btnQuickSubmit').onclick = () => {
      openModal(`
        <h3>Submit API-First Changeset (Server-Side Commit)</h3>
        <form id="frmQuickCS">
          <div class="form-row"><label>Title</label><input type="text" class="gh-input" name="title" placeholder="Tune eval harness prompt" required autofocus /></div>
          <div class="form-row" style="display:grid;grid-template-columns:1fr 1fr;gap:8px">
            <div><label>File path</label><input type="text" class="gh-input" name="path" placeholder="experiments/eval.py" required /></div>
            <div><label>Base branch</label><input type="text" class="gh-input" name="base_branch" value="${esc(info.repo.default_branch)}" /></div>
          </div>
          <div class="form-row"><label>File content</label><textarea class="gh-textarea" name="content" rows="6" placeholder="# code here..." required></textarea></div>
          <div class="form-row"><label>Verification check summary (optional)</label><input type="text" class="gh-input" name="check_summary" placeholder="42/42 evals passed (98.4%)" /></div>
          <div class="form-actions">
            <button type="button" class="btn" id="btnCancelModal">Cancel</button>
            <button type="submit" class="btn btn-primary">Submit changeset</button>
          </div>
        </form>
      `);
      document.getElementById('btnCancelModal').onclick = closeModal;
      document.getElementById('frmQuickCS').onsubmit = async (e) => {
        e.preventDefault();
        const fd = new FormData(e.target);
        const checkSum = String(fd.get('check_summary') || '').trim();
        try {
          const created = await api(`/api/repos/${owner}/${name}/changesets`, {
            method: 'POST',
            body: JSON.stringify({
              title: fd.get('title'),
              base_branch: fd.get('base_branch'),
              files: [{ path: fd.get('path'), content: fd.get('content') }],
              checks: checkSum ? [{ name: 'evals', status: 'pass', summary: checkSum }] : [],
            }),
          });
          closeModal();
          toast(`Submitted changeset #${created.number}`);
          navigate(`${base}/${created.number}`);
        } catch (err) { toast(err.message, true); }
      };
    };

    inboxKeyHandler = (e) => {
      if (!modalBackdrop.classList.contains('hidden')) return;
      if (['INPUT', 'TEXTAREA', 'SELECT'].includes(document.activeElement?.tagName)) return;
      if (!queue.length) return;
      const idx = active ? queue.findIndex((c) => c.number === active.number) : 0;
      if (e.key === 'j') {
        e.preventDefault();
        const next = queue[(idx + 1) % queue.length];
        navigate(`${base}/${next.number}`);
      } else if (e.key === 'k') {
        e.preventDefault();
        const prev = queue[(idx - 1 + queue.length) % queue.length];
        navigate(`${base}/${prev.number}`);
      } else if (e.key === 'm') {
        e.preventDefault();
        doLand();
      } else if (e.key === 'x') {
        e.preventDefault();
        doClose();
      }
    };
    document.addEventListener('keydown', inboxKeyHandler);
  }

  async function renderReleasesView(owner, name) {
    const [info, relData] = await Promise.all([
      api(`/api/repos/${owner}/${name}`),
      api(`/api/repos/${owner}/${name}/releases`),
    ]);
    const releases = relData.releases || [];
    const cards = releases.map((rel) => `
      <div class="box" style="padding:16px;margin-bottom:12px">
        <div style="display:flex;justify-content:space-between;align-items:center;gap:10px;flex-wrap:wrap">
          <div>
            <h3 style="margin:0 0 4px">${esc(rel.title)} <span class="pill">🏷 ${esc(rel.tag)}</span></h3>
            <div class="side-muted" style="font-size:12px">Released ${relTime(rel.created_at)} by ${esc(rel.author)} · commit <code>${esc((rel.commit_sha || '').slice(0, 8))}</code></div>
          </div>
          <a class="btn btn-sm" href="/api/repos/${esc(owner)}/${esc(name)}/archive/${encodeURIComponent(rel.tag)}.tar.gz">⬇ Source code (.tar.gz)</a>
        </div>
        ${rel.notes ? `<div class="markdown-body" style="padding:12px 0 0">${renderMarkdown(rel.notes)}</div>` : ''}
      </div>
    `).join('') || '<div class="box" style="padding:24px;text-align:center" class="side-muted">No releases yet. Draft your first tagged release!</div>';

    renderRepoShell(info, 'releases', `
      <div class="code-toolbar">
        <h3 style="margin:0">Releases</h3>
        <button class="btn btn-primary" id="btnNewRelease">Draft a new release</button>
      </div>
      ${cards}
    `);

    document.getElementById('btnNewRelease').onclick = () => {
      const bOpts = (info.branches || []).map((b) => `<option value="${esc(b)}">${esc(b)}</option>`).join('');
      openModal(`
        <h3>Draft a new release</h3>
        <form id="frmNewRel">
          <div class="form-row" style="display:grid;grid-template-columns:1fr 1fr;gap:10px">
            <div><label>Tag version</label><input type="text" class="gh-input" name="tag" placeholder="v1.0.0" required autofocus /></div>
            <div><label>Target branch</label><select class="gh-select" name="target_ref">${bOpts}</select></div>
          </div>
          <div class="form-row"><label>Release title</label><input type="text" class="gh-input" name="title" placeholder="v1.0.0 — Initial release" /></div>
          <div class="form-row"><label>Release notes (Markdown)</label><textarea class="gh-textarea" name="notes" rows="6" placeholder="## What changed\n- ..."></textarea></div>
          <div class="form-actions">
            <button type="button" class="btn" id="btnCancelModal">Cancel</button>
            <button type="submit" class="btn btn-primary">Publish release</button>
          </div>
        </form>
      `);
      document.getElementById('btnCancelModal').onclick = closeModal;
      document.getElementById('frmNewRel').onsubmit = async (ev) => {
        ev.preventDefault();
        const fd = new FormData(ev.target);
        try {
          await api(`/api/repos/${owner}/${name}/releases`, {
            method: 'POST',
            body: JSON.stringify({
              tag: fd.get('tag'),
              target_ref: fd.get('target_ref'),
              title: fd.get('title'),
              notes: fd.get('notes'),
            }),
          });
          closeModal();
          toast('Release published!');
          route();
        } catch (err) { toast(err.message, true); }
      };
    };
  }

  async function renderSearchView(query) {
    breadcrumb.innerHTML = `<a href="/" data-nav="/">Dashboard</a><span class="sep">/</span><span>Code Search</span>`;
    const data = await api(`/api/search?q=${encodeURIComponent(query)}`);
    const results = data.results || [];
    const rows = results.map((m) => `
      <div class="list-row">
        <div style="min-width:0;flex:1">
          <div>
            <a href="/${esc(m.owner)}/${esc(m.repo)}/blob/${encodeURIComponent(m.ref)}/${esc(m.path)}" data-nav="/${esc(m.owner)}/${esc(m.repo)}/blob/${encodeURIComponent(m.ref)}/${esc(m.path)}"><strong>${esc(m.owner)}/${esc(m.repo)}</strong> · ${esc(m.path)}</a>
            <span class="pill" style="margin-left:6px">line ${m.line}</span>
          </div>
          <pre style="margin:6px 0 0;padding:6px 10px;background:#010409;border-radius:4px;overflow-x:auto;font-size:12px">${esc(m.text)}</pre>
        </div>
      </div>
    `).join('') || `<div style="padding:24px;text-align:center" class="side-muted">No code matches found for <code>${esc(query)}</code>.</div>`;

    root.innerHTML = `
      <div class="repo-container" style="margin-top:20px">
        <div class="code-toolbar">
          <h3 style="margin:0">Code search results for <code>${esc(query)}</code> (${results.length})</h3>
          <a href="/" data-nav="/" class="btn btn-sm">← Back to Dashboard</a>
        </div>
        <div class="box">${rows}</div>
      </div>
    `;
  }

  async function route() {
    clearInboxKeys();
    const parts = window.location.pathname.replace(/^\/+|\/+$/g, '').split('/').filter(Boolean);
    try {
      if (parts.length === 0) {
        await renderDashboard();
        return;
      }
      if (parts[0] === 'search') {
        const q = new URLSearchParams(window.location.search).get('q') || '';
        await renderSearchView(q);
        return;
      }
      const [owner, name, section, ...rest] = parts;
      if (!name) {
        await renderDashboard();
        return;
      }
      if (!section) {
        await renderCodeView(owner, name, 'tree', '', '');
      } else if (section === 'inbox') {
        await renderInboxView(owner, name, rest[0] ? parseInt(rest[0], 10) : null);
      } else if (section === 'releases') {
        await renderReleasesView(owner, name);
      } else if (section === 'tree' || section === 'blob') {
        const ref = decodeURIComponent(rest[0] || '');
        const subPath = rest.slice(1).map(decodeURIComponent).join('/');
        await renderCodeView(owner, name, section, ref, subPath);
      } else if (section === 'commits') {
        await renderCommitsView(owner, name, decodeURIComponent(rest[0] || ''));
      } else if (section === 'commit') {
        await renderCommitDetail(owner, name, rest[0] || '');
      } else if (section === 'issues') {
        await renderIssuesView(owner, name, rest[0] ? parseInt(rest[0], 10) : null);
      } else if (section === 'pulls') {
        await renderPullsView(owner, name, rest[0] ? parseInt(rest[0], 10) : null);
      } else if (section === 'settings') {
        await renderSettingsView(owner, name);
      } else {
        await renderCodeView(owner, name, 'tree', '', '');
      }
    } catch (err) {
      root.innerHTML = `<div class="repo-container"><div class="box" style="padding:20px;border-color:#f85149"><strong>Error:</strong> ${esc(err.message)}</div></div>`;
    }
  }

  // Global navigation & menus
  document.addEventListener('click', (e) => {
    const navEl = e.target.closest('[data-nav]');
    if (navEl && !e.metaKey && !e.ctrlKey) {
      e.preventDefault();
      navigate(navEl.getAttribute('data-nav'));
      return;
    }
    if (!e.target.closest('.dropdown-wrap')) {
      plusMenu.classList.add('hidden');
      document.getElementById('clonePopover')?.classList.add('hidden');
    }
  });

  document.getElementById('btnPlusMenu').onclick = (e) => {
    e.stopPropagation();
    plusMenu.classList.toggle('hidden');
  };
  document.getElementById('actNewRepo').onclick = () => { plusMenu.classList.add('hidden'); showNewRepoModal(); };
  document.getElementById('actImportRepo').onclick = () => { plusMenu.classList.add('hidden'); showImportRepoModal(); };
  document.getElementById('actTokens').onclick = () => { plusMenu.classList.add('hidden'); showTokensModal(); };

  const searchInput = document.getElementById('globalSearch');
  searchInput.placeholder = 'Type / to search repos or press Enter for code search';
  searchInput.addEventListener('input', () => {
    state.filter = searchInput.value;
    if (window.location.pathname === '/') renderDashboard();
  });
  searchInput.addEventListener('keydown', (e) => {
    if (e.key === 'Enter' && searchInput.value.trim()) {
      e.preventDefault();
      navigate(`/search?q=${encodeURIComponent(searchInput.value.trim())}`);
    }
  });
  document.addEventListener('keydown', (e) => {
    if (e.key === '/' && document.activeElement.tagName !== 'INPUT' && document.activeElement.tagName !== 'TEXTAREA') {
      e.preventDefault();
      searchInput.focus();
    }
  });

  window.addEventListener('popstate', route);

  (async () => {
    try {
      state.meta = await api('/api/meta');
      document.getElementById('headerAvatar').textContent = (state.meta.default_owner || 'Y')[0].toUpperCase();
    } catch {}
    route();
  })();
})();
