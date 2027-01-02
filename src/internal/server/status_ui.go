package server

import (
	"net/http"
)

func (s *Server) handleShutdown(w http.ResponseWriter, _ *http.Request) {
	s.updateStateMu.Lock()
	fn := s.shutdownFn
	s.updateStateMu.Unlock()
	if fn == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"ok":    false,
			"error": "shutdown handler not available",
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "stopping": true})
	go fn()
}

func (s *Server) handleStatusUI(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(statusFormHTML))
}

const statusFormHTML = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>AntiLocal Status</title>
<style>
:root{
  --bg:#0b101b; --card:#121929; --panel:#172136; --line:rgba(148,163,184,.18);
  --text:#e8eef8; --muted:#93a4be; --em:#10d998; --cyan:#38bdf8;
  --amber:#f59e0b; --red:#f43f5e;
}
*{box-sizing:border-box}
html,body{margin:0;padding:0;background:var(--bg);color:var(--text);font:14px/1.45 -apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,sans-serif;min-height:100vh}
body{display:flex;align-items:flex-start;justify-content:center;padding:16px}
.form-win{width:100%;max-width:540px;background:var(--card);border:1px solid var(--line);border-radius:14px;box-shadow:0 18px 48px rgba(0,0,0,.55);overflow:hidden}
.hdr{display:flex;align-items:center;justify-content:space-between;gap:12px;padding:16px 18px;border-bottom:1px solid var(--line);background:linear-gradient(180deg,rgba(16,217,152,.08),transparent)}
.hdr-left{display:flex;align-items:center;gap:11px;min-width:0}
.logo{width:34px;height:34px;border-radius:9px;background:rgba(16,217,152,.14);border:1px solid rgba(16,217,152,.45);display:grid;place-items:center;font-weight:700;color:var(--em);font-size:15px;flex:0 0 auto}
.title{font-size:16px;font-weight:700;letter-spacing:.2px;margin:0}
.sub{font-size:12px;color:var(--muted);white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.pill{display:inline-flex;align-items:center;gap:6px;padding:4px 10px;border-radius:999px;font-size:11px;font-weight:700;letter-spacing:.06em;text-transform:uppercase;border:1px solid rgba(16,217,152,.45);background:rgba(16,217,152,.12);color:var(--em);flex:0 0 auto}
.pill.off{border-color:rgba(244,63,94,.5);background:rgba(244,63,94,.14);color:var(--red)}
.dot{width:7px;height:7px;border-radius:50%;background:currentColor}
.body{padding:16px 18px;display:flex;flex-direction:column;gap:14px}
.kpis{display:grid;grid-template-columns:repeat(4,1fr);gap:8px}
.kpi{background:var(--panel);border:1px solid var(--line);border-radius:10px;padding:10px 10px 9px}
.kpi-l{font-size:11px;color:var(--muted);text-transform:uppercase;letter-spacing:.04em}
.kpi-v{font-size:17px;font-weight:700;margin-top:2px;color:var(--text)}
.sec{background:var(--panel);border:1px solid var(--line);border-radius:10px;padding:12px 14px}
.sec-h{display:flex;align-items:center;justify-content:space-between;font-size:11px;font-weight:700;color:var(--muted);text-transform:uppercase;letter-spacing:.06em;margin-bottom:8px}
.ctx-row{display:flex;align-items:center;justify-content:space-between;gap:8px;font-size:12.5px}
.ctx-name{font-weight:600;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.ctx-num{color:var(--cyan);font-family:Consolas,monospace;font-size:12px;flex:0 0 auto}
.bar{height:6px;border-radius:999px;background:rgba(255,255,255,.08);overflow:hidden;margin-top:7px}
.bar>span{display:block;height:100%;background:linear-gradient(90deg,var(--em),var(--cyan));border-radius:999px;transition:width .3s}
.prov-list{display:flex;flex-direction:column;gap:6px;max-height:200px;overflow:auto}
.prov{display:flex;align-items:center;justify-content:space-between;gap:8px;padding:6px 8px;border-radius:8px;background:rgba(255,255,255,.025);border:1px solid rgba(255,255,255,.05);font-size:12.5px}
.prov-name{font-weight:600}
.prov-meta{font-size:11.5px;color:var(--muted);margin-left:6px}
.st{font-size:11px;font-weight:600;padding:2px 8px;border-radius:999px;border:1px solid rgba(16,217,152,.35);color:var(--em);background:rgba(16,217,152,.1)}
.st.warn{border-color:rgba(245,158,11,.4);color:var(--amber);background:rgba(245,158,11,.12)}
.st.bad{border-color:rgba(244,63,94,.45);color:var(--red);background:rgba(244,63,94,.12)}
.meta{font-size:11.5px;color:var(--muted);display:flex;justify-content:space-between;gap:10px;flex-wrap:wrap;padding:0 2px}
.meta code{color:var(--cyan);font-family:Consolas,monospace;font-size:11px}
.toast{display:none;padding:8px 11px;border-radius:8px;font-size:12px;border:1px solid rgba(56,189,248,.4);background:rgba(56,189,248,.12);color:var(--cyan)}
.toast.show{display:block}
.toast.err{border-color:rgba(244,63,94,.45);background:rgba(244,63,94,.12);color:var(--red)}
.actions{display:flex;gap:8px;padding:13px 18px;border-top:1px solid var(--line);background:rgba(0,0,0,.18)}
button{appearance:none;border:1px solid var(--line);background:var(--panel);color:var(--text);font:600 12.5px/1 inherit;padding:9px 13px;border-radius:8px;cursor:pointer;transition:.15s;display:inline-flex;align-items:center;justify-content:center;gap:6px}
button:hover{border-color:var(--cyan);color:var(--cyan)}
button:disabled{opacity:.45;cursor:not-allowed}
.btn-primary{border-color:rgba(16,217,152,.5);color:var(--em);background:rgba(16,217,152,.1)}
.btn-primary:hover{background:var(--em);color:#06121a}
.btn-danger{margin-left:auto;border-color:rgba(244,63,94,.45);color:var(--red);background:rgba(244,63,94,.08)}
.btn-danger:hover{background:var(--red);color:#fff;border-color:var(--red)}
</style>
</head>
<body>
<div class="form-win">
  <div class="hdr">
    <div class="hdr-left">
      <div class="logo">AL</div>
      <div style="min-width:0">
        <h1 class="title">AntiLocal <span id="ver" style="color:var(--muted);font-weight:500">...</span></h1>
        <div class="sub" id="addr">127.0.0.1:24180</div>
      </div>
    </div>
    <div class="pill" id="pill"><span class="dot"></span><span id="pillTxt">Running</span></div>
  </div>

  <div class="body">
    <div class="kpis">
      <div class="kpi"><div class="kpi-l">Uptime</div><div class="kpi-v" id="uptime">--</div></div>
      <div class="kpi"><div class="kpi-l">Models</div><div class="kpi-v" id="models">--</div></div>
      <div class="kpi"><div class="kpi-l">In-Flight</div><div class="kpi-v" id="inflight">0</div></div>
      <div class="kpi"><div class="kpi-l">Cache Hit</div><div class="kpi-v" id="cache">--</div></div>
    </div>

    <div class="sec">
      <div class="sec-h"><span>Latest Active Model</span><span id="ctxPct">--</span></div>
      <div class="ctx-row">
        <span class="ctx-name" id="ctxModel">Waiting for requests...</span>
        <span class="ctx-num" id="ctxNum">--</span>
      </div>
      <div class="bar"><span id="ctxBar" style="width:0%"></span></div>
    </div>

    <div class="sec">
      <div class="sec-h"><span>Providers</span><span id="provCount">--</span></div>
      <div class="prov-list" id="provList"></div>
    </div>

    <div class="meta">
      <span>PID: <code id="pid">--</code></span>
      <span>Auto-exit: <code>10m without AG</code></span>
    </div>
    <div class="toast" id="toast"></div>
  </div>

  <div class="actions">
    <button class="btn-primary" id="btnReload" type="button">Reload Config</button>
    <button id="btnStudio" type="button">Full Studio</button>
    <button class="btn-danger" id="btnStop" type="button">Stop AntiLocal</button>
  </div>
</div>

<script>
const $ = id => document.getElementById(id);
let stopped = false;

function fmtUptime(sec){
  sec = Math.max(0, Number(sec)||0);
  const h = Math.floor(sec/3600), m = Math.floor((sec%3600)/60), s = sec%60;
  if (h > 0) return h + 'h ' + m + 'm';
  if (m > 0) return m + 'm ' + s + 's';
  return s + 's';
}
function fmtK(n){
  n = Number(n)||0;
  if (n >= 1000000) return (n/1000000).toFixed(1) + 'M';
  if (n >= 1000) return Math.round(n/1000) + 'K';
  return String(n);
}
function showToast(msg, isErr){
  const el = $('toast');
  el.textContent = msg;
  el.className = 'toast show' + (isErr ? ' err' : '');
  clearTimeout(showToast._t);
  showToast._t = setTimeout(() => { el.className = 'toast'; }, 4000);
}
function setOnline(){
  $('pill').className = 'pill';
  $('pillTxt').textContent = 'Running';
  $('btnReload').disabled = false;
  $('btnStop').disabled = false;
}
function setOffline(){
  $('pill').className = 'pill off';
  $('pillTxt').textContent = 'Stopped';
  $('btnReload').disabled = true;
  $('btnStop').disabled = true;
}

async function refresh(){
  if (stopped) return;
  try {
    const [hzRes, ovRes] = await Promise.all([
      fetch('/healthz', {cache:'no-store'}),
      fetch('/api/v1/overview', {cache:'no-store'})
    ]);
    if (!hzRes.ok) throw new Error('HTTP ' + hzRes.status);
    if (!ovRes.ok) throw new Error('HTTP ' + ovRes.status);
    const hz = await hzRes.json();
    const ov = await ovRes.json();
    if (!stopped) setOnline();

    $('ver').textContent = 'v' + (hz.version || ov.version || '?');
    $('addr').textContent = ov.endpoint || location.origin;
    $('pid').textContent = hz.pid || '--';
    $('uptime').textContent = fmtUptime(hz.uptimeSec ?? ov.uptimeSec);
    $('inflight').textContent = String(ov.inFlight ?? 0);

    const enabledModels = (ov.models || []).filter(m => m.enabled && !m.hidden);
    $('models').textContent = String(enabledModels.length);

    const hit = ov.summary && typeof ov.summary.overallCacheHitPct === 'number'
      ? ov.summary.overallCacheHitPct.toFixed(0) + '%' : '--';
    $('cache').textContent = hit;

    const lc = ov.summary && ov.summary.latestContext;
    if (lc && lc.modelRef) {
      $('ctxModel').textContent = lc.modelRef;
      $('ctxNum').textContent = fmtK(lc.promptTokens) + ' / ' + fmtK(lc.contextWindow);
      const pct = Math.min(100, Math.max(0, Number(lc.fillPct)||0));
      $('ctxPct').textContent = pct.toFixed(1) + '%';
      $('ctxBar').style.width = pct + '%';
    } else {
      $('ctxModel').textContent = '--';
      $('ctxNum').textContent = '--';
      $('ctxPct').textContent = '0%';
      $('ctxBar').style.width = '0%';
    }

    const counts = {};
    enabledModels.forEach(m => { counts[m.providerId] = (counts[m.providerId]||0) + 1; });
    const health = ov.health || [];
    $('provCount').textContent = health.length + ' configured';
    const list = $('provList');
    list.innerHTML = '';
    health.forEach(p => {
      const row = document.createElement('div');
      row.className = 'prov';
      const left = document.createElement('div');
      const name = document.createElement('span');
      name.className = 'prov-name';
      name.textContent = p.providerId;
      const meta = document.createElement('span');
      meta.className = 'prov-meta';
      meta.textContent = (counts[p.providerId]||0) + ' models';
      left.append(name, meta);

      const st = document.createElement('span');
      const s = (p.state || 'closed').toLowerCase();
      st.className = 'st' + (s === 'open' ? ' bad' : s === 'half-open' ? ' warn' : '');
      st.textContent = s === 'closed' ? 'Healthy' : s;
      row.append(left, st);
      list.append(row);
    });
  } catch (e) {
    setOffline();
  }
}

$('btnReload').onclick = async () => {
  $('btnReload').disabled = true;
  try {
    const r = await fetch('/api/v1/reload', {method:'POST', headers:{'Content-Type':'application/json'}, body:'{}'});
    if (!r.ok) throw new Error('HTTP ' + r.status);
    showToast('Config reloaded cleanly.', false);
    await refresh();
  } catch (e) {
    showToast('Reload failed: ' + e.message, true);
  } finally {
    if (!stopped) $('btnReload').disabled = false;
  }
};

$('btnStudio').onclick = () => { window.open('/studio', '_blank'); };

$('btnStop').onclick = async () => {
  if (!confirm('Stop AntiLocal gateway now?')) return;
  stopped = true;
  setOffline();
  try {
    await fetch('/api/v1/shutdown', {method:'POST', headers:{'Content-Type':'application/json'}, body:'{}'});
    showToast('AntiLocal stopped cleanly.', false);
  } catch (e) {
    showToast('AntiLocal stopped.', false);
  }
};

refresh();
setInterval(refresh, 3000);
</script>
</body>
</html>`
