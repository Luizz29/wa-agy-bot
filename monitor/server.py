#!/usr/bin/env python3
"""Private status and control panel for wa-agy-bot; no chat content is collected."""
import html
import ipaddress
import re
import json
import os
import socket
import subprocess
import sys
import tempfile
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import parse_qs, urlparse

sys.path.insert(0, "/opt/luizz-auth")
from authlib import LoginLimiter, issue_session, verify_password, verify_session

HOST = "127.0.0.1"
PORT = 8091
ORIGIN = "https://wa.luizz.my.id"
UNIT = "wa-agy-bot.service"
SUDO = ["/usr/bin/sudo", "-n", "/usr/bin/systemctl"]
AUTH_FILE = "/etc/wa-dashboard/auth.json"
SESSION_FILE = "/etc/wa-dashboard/session.key"
COOKIE_NAME = "wa_session"
SESSION_TTL = 28_800
FEATURE_CATALOG_FILE = "/var/lib/wa-dashboard/feature_catalog.json"
FEATURE_FLAGS_FILE = "/var/lib/wa-dashboard/feature_flags.json"
SLOTS_CONFIG_FILE = "/var/lib/wa-dashboard/slots_config.json"
COIN_SOCKET = "/run/wa-agy-bot/coins.sock"
COIN_LOCK = threading.Lock()
SLOT_MULTIPLIERS = (1, 2, 4, 8, 16, 32, 64)
FEATURE_LOCK = threading.Lock()
SLOTS_LOCK = threading.Lock()
AUTH_RECORD = None
SESSION_SECRET = None
LOGIN_LIMITER = LoginLimiter(max_attempts=5, window=900)

PAGE = r"""<!doctype html>
<html lang="id"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>WA Bot · Luizz</title><style>
:root{color-scheme:dark;--bg:#101411;--panel:#171d19;--line:#2b352e;--text:#e8eee9;--muted:#a5b1a8;--green:#7fe0a1;--red:#ff8a80;--amber:#ffd27a}
*{box-sizing:border-box}body{margin:0;background:var(--bg);color:var(--text);font:15px/1.5 system-ui,-apple-system,"Segoe UI",sans-serif}
main{max-width:880px;margin:0 auto;padding:36px 22px 64px}header{display:flex;justify-content:space-between;align-items:flex-start;gap:24px;border-bottom:1px solid var(--line);padding-bottom:22px;margin-bottom:26px}
h1{font-size:25px;letter-spacing:-.03em;margin:0 0 4px}p{margin:0;color:var(--muted)}.tag{font-size:12px;border:1px solid var(--line);border-radius:99px;padding:5px 10px;color:var(--muted);white-space:nowrap}
.card{background:var(--panel);border:1px solid var(--line);border-radius:12px;padding:22px;margin:16px 0}.top{display:flex;align-items:center;justify-content:space-between;gap:16px}.state{display:flex;align-items:center;gap:12px;font-size:20px;font-weight:650}.dot{width:11px;height:11px;border-radius:50%;background:var(--amber);box-shadow:0 0 0 4px #ffd27a22}.dot.active{background:var(--green);box-shadow:0 0 0 4px #7fe0a122}.dot.inactive{background:var(--red);box-shadow:0 0 0 4px #ff8a8022}.meta{display:flex;gap:24px;color:var(--muted);font-size:13px;margin-top:14px}.actions{display:flex;gap:9px}.button{border:1px solid var(--line);border-radius:8px;padding:9px 15px;background:#202922;color:var(--text);font:inherit;cursor:pointer}.button:hover{border-color:#829589}.button.logout{padding:6px 12px;font-size:13px}.button.stop{color:var(--red)}.button.start{color:var(--green)}.button:disabled{opacity:.45;cursor:wait}h2{font-size:15px;margin:0 0 15px}.events{list-style:none;padding:0;margin:0}.events li{display:flex;gap:16px;padding:10px 0;border-top:1px solid var(--line)}.events time{font:12px ui-monospace,monospace;color:var(--muted);min-width:160px}.empty{color:var(--muted);padding:8px 0}.privacy{font-size:12px;color:var(--muted);margin-top:18px}.notice{min-height:22px;color:var(--amber);font-size:13px;margin-top:8px}
.feature-head{display:flex;justify-content:space-between;align-items:center;gap:16px;margin-bottom:14px}.feature-head h2{margin:0}.feature-summary{font-size:12px;color:var(--muted)}.feature-search{width:100%;padding:9px 11px;margin-bottom:10px;border:1px solid var(--line);border-radius:8px;background:#101713;color:var(--text);font:inherit;outline:none}.feature-search:focus{border-color:#5e7666}.feature-list{border-top:1px solid var(--line)}.feature-category{padding:14px 0 7px;color:var(--muted);font-size:11px;font-weight:700;letter-spacing:.08em;text-transform:uppercase}.feature-row{display:grid;grid-template-columns:minmax(130px,1fr) minmax(190px,2fr) auto;gap:14px;align-items:center;padding:11px 0;border-top:1px solid #253029}.feature-row:first-of-type{border-top:0}.feature-command{font:600 13px ui-monospace,monospace;color:var(--green)}.feature-desc{font-size:13px;color:var(--muted)}.toggle{min-width:92px;border:1px solid var(--line);border-radius:8px;padding:7px 10px;background:#202922;color:var(--muted);font:600 12px system-ui,sans-serif;cursor:pointer}.toggle.on{color:var(--green);border-color:#3d6d4b}.toggle.off{color:var(--red);border-color:#71443f}.toggle:disabled{opacity:.5;cursor:wait}
.settings-grid{display:grid;grid-template-columns:minmax(180px,240px) 1fr;gap:20px;align-items:start}.setting-label{display:block;margin-bottom:7px;font-size:13px;color:#cbd8cf}.cost-input{width:100%;padding:10px 11px;border:1px solid var(--line);border-radius:8px;background:#101713;color:var(--text);font:inherit}.checks{display:flex;flex-wrap:wrap;gap:8px}.check{display:flex;align-items:center;gap:7px;padding:8px 10px;border:1px solid var(--line);border-radius:8px;background:#101713;color:var(--muted);font-size:13px;cursor:pointer}.check:has(input:checked){color:var(--green);border-color:#3d6d4b;background:#18251b}.check input{accent-color:#69cf8c}.prank-control{margin-top:14px}.settings-actions{display:flex;align-items:center;gap:12px;margin-top:18px}.settings-note{font-size:12px;color:var(--muted);margin-top:10px}.save-settings{border:1px solid #3d6d4b;border-radius:8px;padding:9px 14px;background:#1d2b20;color:var(--green);font:650 13px system-ui,sans-serif;cursor:pointer}.save-settings:disabled{opacity:.5;cursor:wait}.settings-status{font-size:13px;color:var(--muted)}
@media(max-width:600px){main{padding:24px 15px}.top{align-items:flex-start;flex-direction:column}.meta{flex-direction:column;gap:4px}.events li{display:block}.events time{display:block;margin-bottom:3px}header{align-items:center}.feature-row{grid-template-columns:1fr auto}.feature-desc{grid-column:1/-1;grid-row:2}.feature-head{align-items:flex-start;flex-direction:column;gap:4px}.settings-grid{grid-template-columns:1fr}}
</style></head><body><main>
<header><div><h1>WA Bot</h1><p>Status layanan dan aktivitas koneksi</p></div><form action="/logout" method="post"><button class="button logout" type="submit">Keluar</button></form></header>
<section class="card"><div class="top"><div><div class="state"><span class="dot" id="dot"></span><span id="state">Memuat status…</span></div><div class="meta"><span id="since">—</span><span id="pid">—</span></div></div><div class="actions"><button class="button start" id="start" onclick="act('start')">Nyalakan bot</button><button class="button stop" id="stop" onclick="act('stop')">Matikan bot</button></div></div><div class="notice" id="notice" aria-live="polite"></div></section>
<section class="card"><div class="feature-head"><div><h2>Pengaturan slots</h2><p class="settings-note">Berlaku langsung untuk <code>!slots</code> dan <code>!spin</code>.</p></div></div><form id="slots-form"><div class="settings-grid"><div><label class="setting-label" for="slots-cost">Cost per bid</label><input class="cost-input" id="slots-cost" type="number" min="1" max="1000000" step="1" required><p class="settings-note">Total bid = cost × kelipatan. Hadiah coin mengikuti besar bid.</p></div><div><span class="setting-label">Pilihan kelipatan</span><div class="checks" id="slots-multipliers"><label class="check"><input type="checkbox" value="1">x1</label><label class="check"><input type="checkbox" value="2">x2</label><label class="check"><input type="checkbox" value="4">x4</label><label class="check"><input type="checkbox" value="8">x8</label><label class="check"><input type="checkbox" value="16">x16</label><label class="check"><input type="checkbox" value="32">x32</label><label class="check"><input type="checkbox" value="64">x64</label><label class="check"><input id="slots-all-in" type="checkbox">All-in</label></div></div></div><div class="prank-control"><label class="check"><input id="slots-prank" type="checkbox">Mode prank: paksa target kalah pada bet di atas x1</label><p class="settings-note">Khusus nomor prank yang dikonfigurasi; perubahan berlaku langsung.</p></div><div class="prank-control"><label class="check"><input id="slots-hama" type="checkbox">Prank stiker si hama untuk +62 812-3640-6190</label><p class="settings-note">Kirim stiker “si hama datang, lari ada si hama” saat nomor itu mengirim pesan di grup.</p></div><div class="settings-actions"><button class="save-settings" id="slots-save" type="submit">Simpan pengaturan</button><span class="settings-status" id="slots-status">Memuat…</span></div></form></section>
<section class="card"><h2>Inject coin slots</h2><p class="settings-note">Hanya untuk nomor yang sudah memiliki profil bot. Maksimal 1.000.000 coin per transaksi.</p><form id="coin-form"><div class="settings-grid"><div><label class="setting-label" for="coin-phone">Nomor WhatsApp</label><input class="cost-input" id="coin-phone" type="tel" inputmode="numeric" autocomplete="off" placeholder="628123456789" required></div><div><label class="setting-label" for="coin-amount">Jumlah coin</label><input class="cost-input" id="coin-amount" type="number" min="1" max="1000000" step="1" required></div></div><div class="settings-actions"><button class="save-settings" id="coin-submit" type="submit">Tambahkan coin</button><span class="settings-status" id="coin-status" aria-live="polite"></span></div></form></section>
<section class="card"><div class="feature-head"><h2>Fitur perintah</h2><span class="feature-summary" id="feature-summary">Memuat…</span></div><input class="feature-search" id="feature-search" type="search" placeholder="Cari perintah atau kategori" aria-label="Cari fitur"><div class="feature-list" id="feature-list"><div class="empty">Memuat daftar fitur…</div></div></section>
<section class="card"><h2>Aktivitas layanan</h2><ul class="events" id="events"><li class="empty">Memuat…</li></ul><p class="privacy">Panel ini hanya menampilkan status dan aktivitas layanan yang disaring; dashboard tidak merekam atau menampilkan isi chat.</p></section>
</main><script>
const $=id=>document.getElementById(id);
let features=[];
async function refresh(){try{const r=await fetch('/api/status',{cache:'no-store'});if(!r.ok)throw Error('HTTP '+r.status);const d=await r.json();$('state').textContent=d.state==='active'?'Berjalan':d.state==='inactive'?'Mati':d.state==='failed'?'Gagal':'Status: '+d.state;$('dot').className='dot '+(d.state==='active'?'active':d.state==='inactive'?'inactive':'');$('since').textContent=d.since?'Aktif sejak '+d.since:'Belum aktif';$('pid').textContent=d.pid?'PID '+d.pid:'';$('start').disabled=d.state==='active';$('stop').disabled=d.state!=='active';const ul=$('events');ul.replaceChildren();if(!d.events.length){const li=document.createElement('li');li.className='empty';li.textContent='Belum ada kejadian layanan yang tercatat.';ul.append(li)}else for(const e of d.events){const li=document.createElement('li'),t=document.createElement('time'),s=document.createElement('span');t.textContent=e.time;s.textContent=e.label;li.append(t,s);ul.append(li)}}catch(e){$('state').textContent='Tidak dapat memuat status';$('notice').textContent='Koneksi dashboard bermasalah.'}}
function renderFeatures(){const q=$('feature-search').value.trim().toLowerCase(),list=$('feature-list');list.replaceChildren();const shown=features.filter(f=>!q||[f.name,f.category,f.description,...(f.aliases||[])].join(' ').toLowerCase().includes(q));$('feature-summary').textContent=features.filter(f=>f.enabled).length+' aktif · '+features.filter(f=>!f.enabled).length+' nonaktif';if(!shown.length){const e=document.createElement('div');e.className='empty';e.textContent='Tidak ada fitur yang cocok.';list.append(e);return}let category='';for(const f of shown){if(f.category!==category){category=f.category;const h=document.createElement('div');h.className='feature-category';h.textContent=(category||'Lainnya').replace(/^[^A-Za-z0-9]+/,'');list.append(h)}const row=document.createElement('div'),cmd=document.createElement('div'),desc=document.createElement('div'),toggle=document.createElement('button');row.className='feature-row';cmd.className='feature-command';cmd.textContent=f.usage||'!'+f.name;desc.className='feature-desc';desc.textContent=f.description+(f.aliases&&f.aliases.length?' · alias: '+f.aliases.map(a=>'!'+a).join(', '):'');toggle.className='toggle '+(f.enabled?'on':'off');toggle.textContent=f.enabled?'Aktif':'Nonaktif';toggle.setAttribute('aria-pressed',String(f.enabled));toggle.onclick=()=>toggleFeature(f,toggle);row.append(cmd,desc,toggle);list.append(row)}}
async function loadFeatures(){try{const r=await fetch('/api/features',{cache:'no-store'}),d=await r.json();if(!r.ok)throw Error(d.error||'Gagal memuat fitur');features=d.features;renderFeatures()}catch(e){$('feature-list').textContent='Daftar fitur tidak tersedia: '+e.message}}
async function toggleFeature(feature,button){button.disabled=true;const enabled=!feature.enabled;try{const r=await fetch('/api/feature',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({name:feature.name,enabled})}),d=await r.json();if(!r.ok)throw Error(d.error||'Gagal');features=d.features;$('notice').textContent='Fitur !'+feature.name+' '+(enabled?'diaktifkan.':'dinonaktifkan.');renderFeatures()}catch(e){$('notice').textContent='Perubahan fitur gagal: '+e.message;button.disabled=false}}
function renderSlotsConfig(cfg){$('slots-cost').value=cfg.cost_per_bid;for(const input of document.querySelectorAll('#slots-multipliers input[type=checkbox][value]'))input.checked=cfg.multipliers.includes(Number(input.value));$('slots-all-in').checked=cfg.all_in;$('slots-prank').checked=cfg.prank_enabled;$('slots-hama').checked=cfg.hama_sticker_enabled;$('slots-status').textContent='Tersimpan: '+cfg.cost_per_bid+' coin · '+[...cfg.multipliers.map(x=>'x'+x),...(cfg.all_in?['all-in']:[]),'mode prank '+(cfg.prank_enabled?'aktif':'nonaktif'),'stiker si hama '+(cfg.hama_sticker_enabled?'aktif':'nonaktif')].join(', ')}
async function loadSlotsConfig(){try{const r=await fetch('/api/slots-config',{cache:'no-store'}),d=await r.json();if(!r.ok)throw Error(d.error||'Gagal memuat');renderSlotsConfig(d.config)}catch(e){$('slots-status').textContent='Tidak dapat memuat: '+e.message}}
async function saveSlotsConfig(event){event.preventDefault();const button=$('slots-save');button.disabled=true;$('slots-status').textContent='Menyimpan…';const payload={cost_per_bid:Number($('slots-cost').value),multipliers:[...document.querySelectorAll('#slots-multipliers input[type=checkbox][value]:checked')].map(x=>Number(x.value)),all_in:$('slots-all-in').checked,prank_enabled:$('slots-prank').checked,hama_sticker_enabled:$('slots-hama').checked};try{const r=await fetch('/api/slots-config',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(payload)}),d=await r.json();if(!r.ok)throw Error(d.error||'Gagal menyimpan');renderSlotsConfig(d.config);$('notice').textContent='Pengaturan slots diperbarui dan langsung aktif.'}catch(e){$('slots-status').textContent='Gagal: '+e.message}finally{button.disabled=false}}
async function act(action){if(!confirm(action==='stop'?'Matikan layanan bot WhatsApp sekarang?':'Nyalakan layanan bot WhatsApp sekarang?'))return;const b=action==='stop'?'stop':'start';$(b).disabled=true;$('notice').textContent='Mengirim perintah…';try{const r=await fetch('/api/action',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({action})});const d=await r.json();if(!r.ok)throw Error(d.error||'Gagal');$('notice').textContent=action==='stop'?'Perintah matikan dikirim.':'Perintah nyalakan dikirim.';setTimeout(refresh,1200)}catch(e){$('notice').textContent='Perintah gagal: '+e.message;refresh()}}
async function injectCoins(event){event.preventDefault();const phone=$('coin-phone').value.trim(),amount=Number($('coin-amount').value),button=$('coin-submit');if(!/^\+?[0-9]{8,15}$/.test(phone)||!Number.isSafeInteger(amount)||amount<1||amount>1000000){$('coin-status').textContent='Periksa nomor dan jumlah coin.';return}const normalized=phone.replace(/^\+/, '');if(!confirm('Tambahkan '+amount.toLocaleString('id-ID')+' coin ke nomor '+normalized+'?'))return;button.disabled=true;$('coin-status').textContent='Memproses…';try{const r=await fetch('/api/coins',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({phone:normalized,amount})}),d=await r.json();if(!r.ok)throw Error(d.error||'Gagal');$('coin-status').textContent='Berhasil. Saldo sekarang '+d.coins.toLocaleString('id-ID')+' coin.';$('coin-amount').value=''}catch(e){$('coin-status').textContent=e.message}finally{button.disabled=false}}
$('coin-form').addEventListener('submit',injectCoins);$('feature-search').addEventListener('input',renderFeatures);$('slots-form').addEventListener('submit',saveSlotsConfig);refresh();loadSlotsConfig();loadFeatures();setInterval(refresh,5000);
</script></body></html>"""

LOGIN_PAGE = r"""<!doctype html>
<html lang="id"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="color-scheme" content="dark"><title>Masuk · WA Bot</title><style>
:root{--bg:#0e1512;--panel:#17211c;--line:#2b3b31;--text:#e8f1eb;--muted:#a0b0a5;--green:#25d366;--error:#ff9a90}*{box-sizing:border-box}body{margin:0;min-height:100vh;display:grid;place-items:center;padding:24px;background:var(--bg);color:var(--text);font:15px/1.5 system-ui,-apple-system,"Segoe UI",sans-serif}.card{width:min(100%,420px);padding:30px;background:var(--panel);border:1px solid var(--line);border-radius:14px;box-shadow:0 18px 55px #0005}.brand{display:flex;align-items:center;gap:12px;margin-bottom:30px}.mark{width:44px;height:44px;border-radius:13px;display:grid;place-items:center;background:#25d36618;border:1px solid #25d36655;color:var(--green);font-size:14px;font-weight:750;letter-spacing:-.04em}.eyebrow{font-size:11px;letter-spacing:.13em;text-transform:uppercase;color:var(--muted)}h1{font-size:23px;letter-spacing:-.035em;margin:0 0 6px}p{margin:0;color:var(--muted);font-size:13px}.field{margin-top:18px}label{display:block;margin-bottom:7px;font-size:13px;color:#cbd8cf}input{width:100%;padding:11px 12px;border:1px solid var(--line);border-radius:8px;background:#101813;color:var(--text);font:inherit;outline:none}input:focus{border-color:var(--green);box-shadow:0 0 0 3px #25d36620}button{width:100%;margin-top:22px;padding:11px 14px;border:0;border-radius:8px;background:var(--green);color:#082011;font:650 14px system-ui,sans-serif;cursor:pointer}button:hover{background:#51e181}.error{min-height:20px;margin-top:14px;color:var(--error);font-size:13px}.foot{margin-top:22px;padding-top:16px;border-top:1px solid var(--line);font-size:12px;color:var(--muted)}
</style></head><body><main class="card"><div class="brand"><span class="mark">WA</span><div><div class="eyebrow">Luizz · Operasional</div><strong>WhatsApp Bot</strong></div></div><h1>Masuk ke panel</h1><p>Kelola layanan bot dan lihat status koneksinya.</p><form method="post" action="/login" autocomplete="on"><div class="field"><label for="username">Nama pengguna</label><input id="username" name="username" autocomplete="username" required autofocus></div><div class="field"><label for="password">Kata sandi</label><input id="password" type="password" name="password" autocomplete="current-password" required></div><div class="error" role="alert">{{ERROR}}</div><button type="submit">Masuk</button></form><div class="foot">Sesi berlaku 8 jam. Isi chat tidak ditampilkan di panel ini.</div></main></body></html>"""


def media_type_matches(value, expected):
    return (value or "").split(";", 1)[0].strip().lower() == expected


def write_json_atomic(path, payload):
    dir_path = os.path.dirname(path)
    os.makedirs(dir_path, mode=0o2770, exist_ok=True)
    fd, tmp = tempfile.mkstemp(prefix=".dashboard-config-", dir=dir_path)
    try:
        with os.fdopen(fd, "w", encoding="utf-8") as f:
            json.dump(payload, f, ensure_ascii=False, indent=2)
            f.write("\n")
            f.flush()
            os.fsync(f.fileno())
        os.chmod(tmp, 0o660)
        os.replace(tmp, path)
        dir_fd = os.open(dir_path, os.O_RDONLY | os.O_DIRECTORY)
        try:
            os.fsync(dir_fd)
        finally:
            os.close(dir_fd)
    finally:
        try:
            os.unlink(tmp)
        except FileNotFoundError:
            pass


def normalize_slots_config(data):
    allowed_fields = (
        {"cost_per_bid", "multipliers", "all_in"},
        {"cost_per_bid", "multipliers", "all_in", "prank_enabled"},
        {"cost_per_bid", "multipliers", "all_in", "hama_sticker_enabled"},
        {"cost_per_bid", "multipliers", "all_in", "prank_enabled", "hama_sticker_enabled"},
    )
    if not isinstance(data, dict) or set(data) not in allowed_fields:
        raise ValueError("Konfigurasi slots tidak valid")
    cost = data["cost_per_bid"]
    multipliers = data["multipliers"]
    all_in = data["all_in"]
    prank_enabled = data.get("prank_enabled", False)
    hama_sticker_enabled = data.get("hama_sticker_enabled", False)
    if isinstance(cost, bool) or not isinstance(cost, int) or cost < 1 or cost > 1_000_000:
        raise ValueError("Cost per bid harus 1–1.000.000 coin")
    if not isinstance(all_in, bool):
        raise ValueError("Nilai all-in tidak valid")
    if not isinstance(prank_enabled, bool):
        raise ValueError("Nilai mode prank tidak valid")
    if not isinstance(hama_sticker_enabled, bool):
        raise ValueError("Nilai prank stiker si hama tidak valid")
    if not isinstance(multipliers, list) or any(isinstance(x, bool) or not isinstance(x, int) for x in multipliers):
        raise ValueError("Daftar kelipatan tidak valid")
    if len(set(multipliers)) != len(multipliers) or any(x not in SLOT_MULTIPLIERS for x in multipliers):
        raise ValueError("Kelipatan bid tidak valid")
    if not multipliers and not all_in:
        raise ValueError("Aktifkan minimal satu kelipatan atau all-in")
    return {"cost_per_bid": cost, "multipliers": sorted(multipliers), "all_in": all_in, "prank_enabled": prank_enabled, "hama_sticker_enabled": hama_sticker_enabled}


def load_slots_config(path=SLOTS_CONFIG_FILE):
    with open(path, encoding="utf-8") as f:
        return normalize_slots_config(json.load(f))


def set_slots_config(data, path=SLOTS_CONFIG_FILE):
    normalized = normalize_slots_config(data)
    with SLOTS_LOCK:
        write_json_atomic(path, normalized)
    return normalized


def run_coin_injection(phone, amount, socket_path=None):
    if socket_path is None:
        socket_path = COIN_SOCKET
    if not isinstance(phone, str) or not re.fullmatch(r"[1-9][0-9]{7,14}", phone):
        raise ValueError("Nomor harus format internasional, contoh 628123456789")
    if isinstance(amount, bool) or not isinstance(amount, int) or not 1 <= amount <= 1_000_000:
        raise ValueError("Jumlah harus 1–1.000.000 coin")
    request = json.dumps({"phone": phone, "amount": amount}, separators=(",", ":")).encode("utf-8")
    with COIN_LOCK:
        with socket.socket(socket.AF_UNIX, socket.SOCK_STREAM) as conn:
            conn.settimeout(10)
            conn.connect(socket_path)
            conn.sendall(request)
            conn.shutdown(socket.SHUT_WR)
            chunks = []
            total = 0
            while True:
                chunk = conn.recv(1024)
                if not chunk:
                    break
                total += len(chunk)
                if total > 4096:
                    raise ValueError("Respons IPC terlalu besar")
                chunks.append(chunk)
    data = json.loads(b"".join(chunks))
    if not isinstance(data, dict) or set(data) != {"coins"} or isinstance(data["coins"], bool) or not isinstance(data["coins"], int):
        raise ValueError("Profil tidak ditemukan atau saldo gagal disimpan")
    return data["coins"]


def load_feature_catalog(path=FEATURE_CATALOG_FILE):
    with open(path, encoding="utf-8") as f:
        data = json.load(f)
    if not isinstance(data, list):
        raise ValueError("invalid feature catalog")
    return [item for item in data if isinstance(item, dict) and isinstance(item.get("name"), str)]


def load_disabled_features(path=FEATURE_FLAGS_FILE):
    try:
        with open(path, encoding="utf-8") as f:
            data = json.load(f)
    except FileNotFoundError:
        return set()
    if not isinstance(data, dict) or set(data) != {"disabled"}:
        raise ValueError("invalid feature flags schema")
    disabled = data["disabled"]
    if not isinstance(disabled, list) or any(not isinstance(name, str) or not name.strip() for name in disabled):
        raise ValueError("invalid disabled feature list")
    return {name.strip().lower() for name in disabled}


def feature_snapshot(catalog_path=FEATURE_CATALOG_FILE, flags_path=FEATURE_FLAGS_FILE):
    disabled = load_disabled_features(flags_path)
    return [dict(item, enabled=item["name"] not in disabled) for item in load_feature_catalog(catalog_path)]


def set_feature_enabled(name, enabled, catalog_path=FEATURE_CATALOG_FILE, flags_path=FEATURE_FLAGS_FILE):
    with FEATURE_LOCK:
        allowed = {item["name"] for item in load_feature_catalog(catalog_path)}
        if not isinstance(name, str) or name not in allowed or not isinstance(enabled, bool):
            raise ValueError("Fitur tidak valid")
        disabled = load_disabled_features(flags_path)
        if enabled:
            disabled.discard(name)
        else:
            disabled.add(name)
        write_json_atomic(flags_path, {"disabled": sorted(disabled)})


def parse_status(output):
    props = dict(line.split("=", 1) for line in output.splitlines() if "=" in line)
    try:
        pid = int(props.get("MainPID", "0"))
    except ValueError:
        pid = 0
    return {
        "state": props.get("ActiveState", "unknown"),
        "substate": props.get("SubState", "unknown"),
        "pid": pid or None,
        "since": props.get("ActiveEnterTimestamp", "").strip() or None,
    }


def valid_request_source(origin, fetch_site, forwarded_host, forwarded_proto):
    if origin == ORIGIN:
        return True
    if origin not in (None, "null"):
        return False
    return (
        fetch_site == "same-origin"
        and forwarded_host == "wa.luizz.my.id"
        and forwarded_proto == "https"
    )


def run_action(action):
    if action not in {"start", "stop"}:
        raise ValueError("Aksi tidak diizinkan")
    return subprocess.run(
        SUDO + [action, UNIT], check=True, capture_output=True, text=True, timeout=15,
    )


def safe_log_event(message):
    lower = message.lower()
    if "connected and ready to receive messages" in lower:
        return "WhatsApp tersambung"
    if "successfully authenticated" in lower:
        return "Autentikasi WhatsApp berhasil"
    if "device removed" in lower or "logged out" in lower:
        return "Sesi WhatsApp terputus"
    if "sigterm signal" in lower or ("stopping" in lower and "wa-agy-bot" in lower):
        return "Layanan sedang dihentikan"
    if "started wa-agy-bot" in lower:
        return "Layanan dimulai"
    if "stopped wa-agy-bot" in lower:
        return "Layanan dihentikan"
    if "failed with result" in lower or lower.startswith(("error:", "fatal:", "panic:")):
        return "Layanan melaporkan kendala"
    return None


def recent_events():
    try:
        result = subprocess.run(
            ["/usr/bin/journalctl", "-u", UNIT, "-n", "100", "--no-pager", "-o", "short-iso"],
            check=True, capture_output=True, text=True, timeout=5,
        )
    except (OSError, subprocess.SubprocessError):
        return []
    events = []
    for line in result.stdout.splitlines():
        label = safe_log_event(line)
        if label:
            # Do not return the original journal text; it may contain private data.
            events.append({"time": line[:25].strip(), "label": label})
    return list(reversed(events[-30:]))


def get_status():
    result = subprocess.run(
        ["/usr/bin/systemctl", "show", UNIT,
         "--property=ActiveState,SubState,MainPID,ActiveEnterTimestamp"],
        check=True, capture_output=True, text=True, timeout=5,
    )
    status = parse_status(result.stdout)
    status["events"] = recent_events()
    return status


def load_authentication():
    with open(AUTH_FILE) as f:
        record = json.load(f)
    with open(SESSION_FILE, "rb") as f:
        secret = f.read()
    if len(secret) < 32 or not record.get("username"):
        raise RuntimeError("invalid dashboard authentication configuration")
    return record, secret


class Handler(BaseHTTPRequestHandler):
    server_version = "WAStatus/1.0"

    def _send(self, code, body, ctype, extra=None):
        data = body.encode() if isinstance(body, str) else body
        self.send_response(code)
        self.send_header("Content-Type", ctype)
        self.send_header("Content-Length", str(len(data)))
        self.send_header("Cache-Control", "no-store")
        self.send_header("X-Content-Type-Options", "nosniff")
        self.send_header("X-Frame-Options", "DENY")
        self.send_header("Referrer-Policy", "no-referrer")
        self.send_header("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; script-src 'self' 'unsafe-inline'; connect-src 'self'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'")
        for key, value in (extra or {}).items():
            self.send_header(key, value)
        self.end_headers()
        self.wfile.write(data)

    def _redirect(self, location, cookie=None):
        extra = {"Location": location}
        if cookie:
            extra["Set-Cookie"] = cookie
        return self._send(303, "", "text/plain; charset=utf-8", extra)

    def _cookie(self):
        for part in self.headers.get("Cookie", "").split(";"):
            key, _, value = part.strip().partition("=")
            if key == COOKIE_NAME:
                return value
        return ""

    def _authenticated(self):
        return bool(AUTH_RECORD and SESSION_SECRET and verify_session(
            self._cookie(), SESSION_SECRET, AUTH_RECORD["username"]))

    def _origin_ok(self):
        return valid_request_source(
            self.headers.get("Origin"),
            self.headers.get("Sec-Fetch-Site"),
            self.headers.get("X-Forwarded-Host"),
            self.headers.get("X-Forwarded-Proto"),
        )

    def _client_key(self):
        address = self.client_address[0]
        if address in ("127.0.0.1", "::1"):
            forwarded = self.headers.get("X-Client-IP", "").strip()
            try:
                return str(ipaddress.ip_address(forwarded))
            except ValueError:
                pass
        return address

    def _form(self):
        length = int(self.headers.get("Content-Length", "0"))
        if length < 1 or length > 2048 or not media_type_matches(self.headers.get("Content-Type"), "application/x-www-form-urlencoded"):
            raise ValueError("invalid form")
        return parse_qs(self.rfile.read(length).decode("utf-8"), keep_blank_values=True)

    def _json_payload(self, max_size=2048):
        length = int(self.headers.get("Content-Length", "0"))
        if length < 1 or length > max_size or not media_type_matches(self.headers.get("Content-Type"), "application/json"):
            raise ValueError("Payload tidak valid")
        payload = json.loads(self.rfile.read(length))
        if not isinstance(payload, dict):
            raise ValueError("Payload tidak valid")
        return payload

    def _login_html(self, error=""):
        return LOGIN_PAGE.replace("{{ERROR}}", html.escape(error))

    def send_json(self, code, payload):
        self._send(code, json.dumps(payload, ensure_ascii=False), "application/json; charset=utf-8")

    def do_GET(self):
        path = urlparse(self.path).path
        if path == "/login":
            if self._authenticated():
                return self._redirect("/")
            return self._send(200, self._login_html(), "text/html; charset=utf-8")
        if path == "/":
            if not self._authenticated():
                return self._redirect("/login")
            return self._send(200, PAGE, "text/html; charset=utf-8")
        if path == "/api/status":
            if not self._authenticated():
                return self.send_json(401, {"error": "login_required"})
            try:
                return self.send_json(200, get_status())
            except (OSError, subprocess.SubprocessError):
                return self.send_json(503, {"error": "Status layanan tidak tersedia"})
        if path == "/api/features":
            if not self._authenticated():
                return self.send_json(401, {"error": "login_required"})
            try:
                return self.send_json(200, {"features": feature_snapshot()})
            except (OSError, ValueError, json.JSONDecodeError):
                return self.send_json(503, {"error": "Daftar fitur tidak tersedia"})
        if path == "/api/slots-config":
            if not self._authenticated():
                return self.send_json(401, {"error": "login_required"})
            try:
                return self.send_json(200, {"config": load_slots_config()})
            except (OSError, ValueError, json.JSONDecodeError):
                return self.send_json(503, {"error": "Pengaturan slots tidak tersedia"})
        return self.send_json(404, {"error": "Tidak ditemukan"})

    def do_POST(self):
        path = urlparse(self.path).path
        if path not in ("/login", "/logout", "/api/action", "/api/feature", "/api/slots-config", "/api/coins"):
            return self.send_json(404, {"error": "Tidak ditemukan"})
        if not self._origin_ok():
            return self.send_json(403, {"error": "Origin tidak diizinkan"})
        if path == "/logout":
            return self._redirect("/login", f"{COOKIE_NAME}=; Path=/; Max-Age=0; Secure; HttpOnly; SameSite=Strict")
        if path == "/login":
            client = self._client_key()
            if not LOGIN_LIMITER.allowed(client):
                return self._send(429, self._login_html("Terlalu banyak percobaan. Coba lagi beberapa menit."), "text/html; charset=utf-8")
            try:
                fields = self._form()
                username = fields.get("username", [""])[0][:128]
                password = fields.get("password", [""])[0][:512]
            except (ValueError, UnicodeError):
                return self._send(400, self._login_html("Form login tidak valid."), "text/html; charset=utf-8")
            if not verify_password(username, password, AUTH_RECORD):
                LOGIN_LIMITER.record_failure(client)
                return self._send(401, self._login_html("Nama pengguna atau kata sandi salah."), "text/html; charset=utf-8")
            LOGIN_LIMITER.clear(client)
            token = issue_session(AUTH_RECORD["username"], SESSION_SECRET, ttl=SESSION_TTL)
            cookie = f"{COOKIE_NAME}={token}; Path=/; Max-Age={SESSION_TTL}; Secure; HttpOnly; SameSite=Strict"
            return self._redirect("/", cookie)
        if not self._authenticated():
            return self.send_json(401, {"error": "login_required"})
        if path == "/api/slots-config":
            try:
                config = set_slots_config(self._json_payload())
                return self.send_json(200, {"ok": True, "config": config})
            except (ValueError, json.JSONDecodeError, UnicodeError) as exc:
                return self.send_json(400, {"error": str(exc) or "Payload tidak valid"})
            except OSError:
                return self.send_json(503, {"error": "Pengaturan slots tidak dapat disimpan"})
        if path == "/api/feature":
            try:
                payload = self._json_payload()
                set_feature_enabled(payload.get("name"), payload.get("enabled"))
                return self.send_json(200, {"ok": True, "features": feature_snapshot()})
            except (ValueError, json.JSONDecodeError, UnicodeError) as exc:
                return self.send_json(400, {"error": str(exc) or "Payload tidak valid"})
            except OSError:
                return self.send_json(503, {"error": "Pengaturan fitur tidak dapat disimpan"})
        if path == "/api/coins":
            try:
                payload = self._json_payload(1024)
                if not isinstance(payload, dict) or set(payload) != {"phone", "amount"}:
                    raise ValueError("Payload tidak valid")
                coins = run_coin_injection(payload["phone"], payload["amount"])
                return self.send_json(200, {"ok": True, "coins": coins})
            except (ValueError, json.JSONDecodeError, UnicodeError) as exc:
                return self.send_json(400, {"error": str(exc) or "Payload tidak valid"})
            except (OSError, socket.timeout, subprocess.SubprocessError):
                return self.send_json(503, {"error": "Store bot tidak tersedia; saldo tidak diubah"})
        try:
            payload = self._json_payload(1024)
            run_action(payload.get("action"))
        except ValueError as exc:
            return self.send_json(400, {"error": str(exc)})
        except (OSError, subprocess.SubprocessError):
            return self.send_json(500, {"error": "Perintah systemd gagal"})
        except (json.JSONDecodeError, AttributeError, TypeError):
            return self.send_json(400, {"error": "Payload tidak valid"})
        return self.send_json(200, {"ok": True})

    def log_message(self, fmt, *args):
        print("%s - %s" % (self.client_address[0], fmt % args))


def main():
    global AUTH_RECORD, SESSION_SECRET
    AUTH_RECORD, SESSION_SECRET = load_authentication()
    ThreadingHTTPServer((HOST, PORT), Handler).serve_forever()


if __name__ == "__main__":
    main()
