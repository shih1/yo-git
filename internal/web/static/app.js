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
    const res = await fetch(path, {
      headers: { 'Content-Type': 'application/json', ...(opts.headers || {}) },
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

  function renderDiffFiles(files) {
    if (!files || files.length === 0) {
      return '<div class="box"><div class="box-header">No file changes</div></div>';
    }
    return files.map((f) => {
      const lines = (f.patch || '').split('\n').map((l) => {
        if (l.startsWith('+++') || l.startsWith('---') || l.startsWith('diff --git') || l.startsWith('index ')) {
          return '';
        }
        let cls = 'diff-ctx';
        if (l.startsWith('@@')) cls = 'diff-hunk';
        else if (l.startsWith('+')) cls = 'diff-add';
        else if (l.startsWith('-')) cls = 'diff-del';
        return `<div class="diff-line ${cls}">${esc(l)}</div>`;
      }).join('');
      return `
        <div class="box">
          <div class="box-header">
            <span><strong>${esc(f.path)}</strong> <span class="pill">${esc(f.status)}</span></span>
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
    const rows = (data.tokens || []).map((t) => `
      <div class="list-row">
        <div><strong>${esc(t.name)}</strong> <span class="side-muted">(${esc(t.owner)})</span></div>
        <code>${esc(t.value)}</code>
      </div>
    `).join('') || '<div style="padding:12px" class="side-muted">No tokens yet — git push is currently open for local/private use. Creating a token enables HTTP Basic auth for git push.</div>';

    openModal(`
      <h3>Personal access tokens (Git HTTPS push auth)</h3>
      <div class="box">${rows}</div>
      <form id="frmNewTok" style="display:flex;gap:8px;margin-top:12px">
        <input type="text" class="gh-input" name="name" placeholder="laptop-cli" style="flex:1" required />
        <button type="submit" class="btn btn-primary">Generate token</button>
      </form>
      <div id="newTokOut" style="margin-top:12px"></div>
      <div class="form-actions"><button type="button" class="btn" id="btnCancelModal">Close</button></div>
    `);
    document.getElementById('btnCancelModal').onclick = closeModal;
    document.getElementById('frmNewTok').onsubmit = async (e) => {
      e.preventDefault();
      const fd = new FormData(e.target);
      const tok = await api('/api/tokens', {
        method: 'POST',
        body: JSON.stringify({ name: fd.get('name'), owner: state.meta.default_owner }),
      });
      document.getElementById('newTokOut').innerHTML = `
        <div class="box" style="padding:10px;border-color:#238636">
          <div style="font-size:12px;color:#3fb950;margin-bottom:4px">Copy this token now (use as password for git push):</div>
          <code style="word-break:break-all">${esc(tok.value)}</code>
        </div>
      `;
    };
  }

  async function renderDashboard() {
    breadcrumb.innerHTML = `<a href="/" data-nav="/">Dashboard</a>`;
    const data = await api('/api/repos');
    state.repos = data.repos || [];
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
          <button class="repo-tab ${activeTab === 'issues' ? 'active' : ''}" data-nav="${base}/issues">⊙ Issues <span class="tab-count">${info.open_issues}</span></button>
          <button class="repo-tab ${activeTab === 'pulls' ? 'active' : ''}" data-nav="${base}/pulls">⇄ Pull requests <span class="tab-count">${info.open_prs}</span></button>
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

    renderRepoShell(info, 'code', `
      <div class="code-grid">
        <div>
          <div class="code-toolbar">
            <div class="code-toolbar-left">
              <select id="branchSelect" class="gh-select">${branchOpts}</select>
              <span class="side-muted">${(info.branches || []).length} branches · ${(info.tags || []).length} tags</span>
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
      const stateCls = pr.state === 'merged' ? 'pill-merged' : (pr.state === 'open' ? 'pill-open' : 'pill-closed');
      const comments = (pr.comments || []).map((c) => `
        <div class="comment-card">
          <div class="comment-head"><strong>${esc(c.author)}</strong> commented ${relTime(c.created_at)}</div>
          <div class="comment-body">${esc(c.body)}</div>
        </div>
      `).join('');

      const mergeBox = pr.state === 'open' ? `
        <div class="box" style="padding:14px;border-color:${cmp && !cmp.mergeable ? '#f85149' : '#238636'}">
          <div style="display:flex;align-items:center;justify-content:space-between;gap:12px;flex-wrap:wrap">
            <div>
              <strong>${cmp && !cmp.mergeable ? 'This branch has conflicts that must be resolved' : 'This branch has no conflicts with the base branch'}</strong>
              <div class="side-muted" style="font-size:12px">Merging <code>${esc(pr.head_branch)}</code> into <code>${esc(pr.base_branch)}</code></div>
            </div>
            <button class="btn btn-primary" id="btnMergePR" ${cmp && !cmp.mergeable ? 'disabled' : ''}>Merge pull request</button>
          </div>
        </div>
      ` : (pr.state === 'merged' ? `
        <div class="box" style="padding:14px;border-color:#a371f7">
          <strong>Pull request successfully merged and closed</strong>
          <div class="side-muted" style="font-size:12px">Commit <code>${esc(pr.merge_commit || '')}</code> merged by ${esc(pr.merged_by || '')}</div>
        </div>
      ` : '');

      renderRepoShell(info, 'pulls', `
        <div style="margin-bottom:16px">
          <h2 style="margin:0 0 8px">${esc(pr.title)} <span class="side-muted" style="font-weight:400">#${pr.number}</span></h2>
          <div style="display:flex;align-items:center;gap:10px;flex-wrap:wrap">
            <span class="pill ${stateCls}">${esc(pr.state)}</span>
            <span class="side-muted"><strong>${esc(pr.author)}</strong> wants to merge <code>${esc(pr.head_branch)}</code> into <code>${esc(pr.base_branch)}</code></span>
          </div>
        </div>
        <div class="comment-card">
          <div class="comment-head"><strong>${esc(pr.author)}</strong> opened ${relTime(pr.created_at)}</div>
          <div class="comment-body">${esc(pr.body || 'No description provided.')}</div>
        </div>
        ${comments}
        ${mergeBox}
        <h3 style="margin:20px 0 10px">Files changed (${cmp && cmp.files ? cmp.files.length : 0})</h3>
        ${cmp ? renderDiffFiles(cmp.files) : '<div class="side-muted">Unable to compute diff.</div>'}
        <form id="frmPRComment" class="box" style="padding:14px;margin-top:16px">
          <textarea class="gh-textarea" name="body" rows="3" placeholder="Leave a review comment" required></textarea>
          <div style="display:flex;justify-content:flex-end;gap:8px;margin-top:10px">
            <button type="submit" class="btn btn-primary">Comment</button>
          </div>
        </form>
      `);

      document.getElementById('btnMergePR')?.addEventListener('click', async () => {
        try {
          await api(`/api/repos/${owner}/${name}/pulls/${prNum}/merge`, { method: 'POST' });
          toast('Pull request merged!');
          route();
        } catch (err) { toast(err.message, true); }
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
      return `
        <div class="list-row">
          <div>
            <span class="pill ${cls}" style="margin-right:6px">${esc(pr.state)}</span>
            <a class="list-row-title" href="${base}/pulls/${pr.number}" data-nav="${base}/pulls/${pr.number}">${esc(pr.title)}</a>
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
      const bOpts = branches.map((b) => `<option value="${esc(b)}">${esc(b)}</option>`).join('');
      const nonDef = branches.find((b) => b !== info.repo.default_branch) || info.repo.default_branch;
      openModal(`
        <h3>Open a pull request</h3>
        <form id="frmNewPR">
          <div class="form-row" style="display:grid;grid-template-columns:1fr 1fr;gap:10px">
            <div><label>Base branch</label><select class="gh-select" name="base_branch">${bOpts}</select></div>
            <div><label>Compare branch</label><select class="gh-select" name="head_branch">${branches.map((b) => `<option value="${esc(b)}" ${b === nonDef ? 'selected' : ''}>${esc(b)}</option>`).join('')}</select></div>
          </div>
          <div class="form-row"><label>Title</label><input type="text" class="gh-input" name="title" placeholder="Describe your change" required autofocus /></div>
          <div class="form-row"><label>Description</label><textarea class="gh-textarea" name="body" rows="5"></textarea></div>
          <div class="form-actions">
            <button type="button" class="btn" id="btnCancelModal">Cancel</button>
            <button type="submit" class="btn btn-primary">Create pull request</button>
          </div>
        </form>
      `);
      document.getElementById('btnCancelModal').onclick = closeModal;
      document.getElementById('frmNewPR').onsubmit = async (e) => {
        e.preventDefault();
        const fd = new FormData(e.target);
        try {
          const created = await api(`/api/repos/${owner}/${name}/pulls`, {
            method: 'POST',
            body: JSON.stringify({
              base_branch: fd.get('base_branch'),
              head_branch: fd.get('head_branch'),
              title: fd.get('title'),
              body: fd.get('body'),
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

  async function route() {
    const parts = window.location.pathname.replace(/^\/+|\/+$/g, '').split('/').filter(Boolean);
    try {
      if (parts.length === 0) {
        await renderDashboard();
        return;
      }
      const [owner, name, section, ...rest] = parts;
      if (!name) {
        await renderDashboard();
        return;
      }
      if (!section) {
        await renderCodeView(owner, name, 'tree', '', '');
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
  searchInput.addEventListener('input', () => {
    state.filter = searchInput.value;
    if (window.location.pathname === '/') renderDashboard();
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
