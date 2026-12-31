"use strict";
const $ = id => document.getElementById(id);
const parts = location.pathname.split("/");           // /o/<código>[/visão]
const view = parts[3] || "tudo";
const events = `ws://${location.host}/o/${parts[2]}/events?view=${view}`;
let look = null, layouts = null, builtPad = "", builtKb = "", lastPad = null;
const keyEls = new Map();

// ---------- teclado ----------
function buildKeyboard(name) {
  if (builtKb === name) return;
  builtKb = name; keyEls.clear();
  const kb = $("kb"); kb.replaceChildren();
  for (const r of layouts[name]) {
    const row = document.createElement("div"); row.className = "row";
    for (const k of r) {
      const d = document.createElement("div");
      d.style.width = k.w * 54 + "px";
      if (k.c) {
        d.className = "key" + ([...k.l].length > 1 ? " long" : "");
        const i = document.createElement("i"); i.textContent = k.l; d.append(i);
        if (!keyEls.has(k.c)) keyEls.set(k.c, []);
        keyEls.get(k.c).push(d);
      }
      row.append(d);
    }
    kb.append(row);
  }
}

// ---------- mouse ----------
// Tons de cada cor: [topo, meio, base, emenda, fio de luz, roda clara, roda escura, sombra da borda]
const mouseTones = {
  cinza: ["#e9e9ea", "#d3d3d5", "#a3a3a7", "#2c2d30", "#ffffff", "#f1f1f2", "#8b8b90", .2],
  branco: ["#ffffff", "#f3f4f6", "#c6c9cf", "#5d626b", "#ffffff", "#ffffff", "#a9adb5", .14],
  preto: ["#50535a", "#33353b", "#18191c", "#050506", "#7b7f88", "#6a6e77", "#1d1e22", .42],
};
let builtMouse = "", mouseEls = [];
function buildMouse(color) {
  if (builtMouse === color) return;
  builtMouse = color;
  const [top, mid, low, seam, light, w1, w2, shade] = mouseTones[color];
  const body = "M120,12 C160,12 188,21 203,48 C214,69 216,101 216,140 C216,184 215,201 219,224 C223,246 225,260 225,279 C225,346 181,390 120,390 C59,390 15,346 15,279 C15,260 17,246 21,224 C25,201 24,184 24,140 C24,101 26,69 37,48 C52,21 80,12 120,12Z";
  const edge = "M42,42 Q33,55 31,76 Q26,130 31,187 Q32,199 43,198 Q76,190 108,188 Q118,187 119,178";   // emenda do botão esquerdo
  const button = edge + " V0 H42Z", flip = 'transform="matrix(-1 0 0 1 240 0)"';
  let ridges = ""; for (let y = 40; y < 130; y += 4.5) ridges += `M109,${y}h22`;
  $("mouse").innerHTML = `<svg viewBox="-54 -48 348 498"><defs>
 <clipPath id="mclip"><path d="${body}"/></clipPath><clipPath id="wclip"><rect x="109" y="55" width="22" height="50" rx="6"/></clipPath>
 <linearGradient id="mg" x1=".62" y1="0" x2=".4" y2="1"><stop offset="0" stop-color="${top}"/><stop offset=".5" stop-color="${mid}"/><stop offset="1" stop-color="${low}"/></linearGradient>
 <linearGradient id="edge" x1="0" x2="1"><stop offset="0" stop-opacity="${shade}"/><stop offset=".22" stop-opacity="0"/><stop offset=".86" stop-opacity="0"/><stop offset="1" stop-opacity="${shade * .7}"/></linearGradient>
 <radialGradient id="hump" cx=".6" cy=".64" r=".42"><stop offset="0" stop-color="#fff" stop-opacity="${color === "preto" ? .09 : .4}"/><stop offset="1" stop-color="#fff" stop-opacity="0"/></radialGradient>
 <linearGradient id="wg" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="${w2}"/><stop offset=".45" stop-color="${w1}"/><stop offset="1" stop-color="${w2}"/></linearGradient></defs>
<path id="mdir" class="dir" d="M-15,7 L0,-8 L15,7 M-15,21 L0,6 L15,21" opacity="0"/>
<g id="mbody">
 <rect class="c" data-m="1005" x="15" y="138" width="24" height="44" rx="7" style="fill:${low};stroke:${seam};stroke-width:1.5"/>
 <rect class="c" data-m="1004" x="13" y="187" width="24" height="47" rx="7" style="fill:${low};stroke:${seam};stroke-width:1.5"/>
 <path d="${body}" fill="url(#mg)"/>
 <g clip-path="url(#mclip)">
  <path class="c press" data-m="1001" d="${button}"/><path class="c press" data-m="1002" d="${button}" ${flip}/>
  <path d="${body}" fill="url(#hump)"/><path d="${body}" fill="url(#edge)"/>
  <g fill="none" stroke="${light}" stroke-opacity=".5" stroke-width="1.5" transform="translate(0,2)"><path d="${edge}"/><path d="${edge}" ${flip}/></g>
  <g fill="none" stroke="${seam}" stroke-width="2.2" stroke-linecap="round"><path d="${edge}"/><path d="${edge}" ${flip}/><path d="M120,0V182"/></g>
 </g>
 <rect x="106" y="52" width="28" height="56" rx="8" fill="${seam}"/>
 <rect class="c" data-m="1003" x="109" y="55" width="22" height="50" rx="6" style="fill:url(#wg)"/>
 <g clip-path="url(#wclip)"><path id="ridges" d="${ridges}" stroke="#000" stroke-opacity=".3" stroke-width="1.6"/></g>
 <rect x="114.5" y="136" width="11" height="26" rx="5.5" fill="${mid}" stroke="${seam}" stroke-width="2"/>
 <path id="wup" class="dir" d="M110,43l10,-10l10,10" opacity="0"/><path id="wdn" class="dir" d="M110,117l10,10l10,-10" opacity="0"/>
 <path d="${body}" fill="none" stroke="${seam}" stroke-opacity=".45" stroke-width="1.5"/>
</g></svg>`;
  mouseEls = [...document.querySelectorAll("[data-m]")];
}
let vx = 0, vy = 0, sx = 0, sy = 0, wUp = 0, wDn = 0, roll = 0, rollTo = 0, prev = null, running = false;

// O servidor só avisa mudanças; a volta ao centro é animada aqui.
function animate() {
  const now = performance.now();
  sx += (vx - sx) * .35; sy += (vy - sy) * .35;
  vx *= .82; vy *= .82;
  const len = Math.hypot(sx, sy), a = len ? Math.min(1, Math.log1p(len) / 4.2) : 0;
  const ux = len ? sx / len : 0, uy = len ? sy / len : 0;
  roll += (rollTo - roll) * .3;
  $("ridges").setAttribute("transform", `translate(0,${((roll % 9) + 9) % 9 - 9})`);
  $("mbody").setAttribute("transform", `translate(${ux * a * 12},${uy * a * 12})`);
  const out = 1 + .3 * Math.abs(ux * uy);                          // folga extra nas diagonais
  $("mdir").setAttribute("transform", `translate(${120 + ux * 146 * out},${200 + uy * 222 * out}) rotate(${Math.atan2(ux, -uy) * 180 / Math.PI})`);
  $("mdir").setAttribute("opacity", a > .12 ? a : 0);
  $("wup").setAttribute("opacity", now < wUp ? 1 : 0);
  $("wdn").setAttribute("opacity", now < wDn ? 1 : 0);
  running = len > .05 || Math.abs(rollTo - roll) > .1 || now < wUp || now < wDn;
  if (running) requestAnimationFrame(animate);
}

// ---------- controles ----------
// Desenhos em /pads, gerados por tools/gerar-controles.js, já com cada botão marcado.
const idle = { b: 0, lx: 0, ly: 0, rx: 0, ry: 0, lt: 0, rt: 0 }, art = {};
let padEls = [], wanted = "";
function padFile(kind) {
  if (kind === "switch") return "switch";
  const color = look.shell !== "original" ? look.shell : kind === "ps5" ? "branco" : "preto";
  return kind + "-" + color;
}
async function buildPad(name) {
  if (wanted === name) return;
  wanted = name;
  try {
    if (!art[name]) { const r = await fetch(`/pads/${name}.svg`); if (!r.ok) throw r; art[name] = await r.text(); }
  } catch {                                                        // tenta de novo até conseguir
    setTimeout(() => { if (wanted === name) { wanted = ""; drawPad(lastPad); } }, 1500);
    return;
  }
  if (wanted !== name) return;                                   // trocaram de modelo enquanto carregava
  builtPad = name; $("pad").innerHTML = art[name];
  padEls = [...$("pad").querySelectorAll("[data-b]")];
  for (const id of ["ls", "rs"]) addAim(id);
  drawPad(lastPad); fit();
}
// Mira do analógico: trilho em volta do encaixe, arco e ponta para onde ele aponta.
function addAim(id) {
  const s = $(id), d = s.dataset, R = +d.rx * 1.06, u = R / 40;       // u = unidade proporcional ao desenho
  const p = (deg, r) => [Math.sin(deg * Math.PI / 180) * r, -Math.cos(deg * Math.PI / 180) * r].join();
  const g = document.createElementNS("http://www.w3.org/2000/svg", "g");
  g.setAttribute("transform", `translate(${d.cx},${d.cy}) scale(1,${d.ry / d.rx})`);
  const track = g.cloneNode();
  track.innerHTML = `<circle r="${R}" fill="none" class="aimtrack" stroke-width="${3 * u}"/>`;
  g.innerHTML = `<g id="${id}aim" opacity="0"><path class="aimarc" fill="none" stroke-width="${6.5 * u}" stroke-linecap="round" d="M${p(-38, R)}A${R},${R} 0 0 1 ${p(38, R)}"/>
   <path class="aimtip" stroke-width="${2 * u}" stroke-linejoin="round" d="M${-9 * u},${-R - 5 * u}L0,${-R - 17 * u}L${9 * u},${-R - 5 * u}z"/></g>`;
  s.before(track); s.after(g);                                   // a seta fica por cima do analógico
  const b = s.getBBox(), cap = document.createElementNS("http://www.w3.org/2000/svg", "circle");
  for (const [k, v] of Object.entries({ id: id + "cap", class: "aimcap", cx: b.x + b.width / 2, cy: b.y + b.height / 2 + (b.height - b.width) / 4, r: b.width * .2, opacity: 0 })) cap.setAttribute(k, v);
  s.append(cap);
}
let lastKind = "xbox", pausedNow = false;
function drawPad(p) {
  if (!look.padHide || p) $("pad").classList.remove("gone");
  else if (!pausedNow) $("pad").classList.add("gone");             // some sem mexer no resto da cena; pausa não conta
  const name = padFile(look.skin !== "auto" ? look.skin : lastKind);
  if (builtPad !== name) { buildPad(name); if (!builtPad) return; }
  p = p || idle;
  for (const e of padEls) e.classList.toggle("on", !!(p.b >>> e.dataset.b & 1));
  for (let [id, x, y] of [["ls", p.lx, p.ly], ["rs", p.rx, p.ry]]) {
    const e = $(id); let d = Math.hypot(x, y); if (d < .08) x = y = d = 0;   // folga natural do analógico
    const s = (d > 1 ? 1 / d : 1) * e.dataset.r;
    e.setAttribute("transform", `translate(${x * s},${y * s})`);
    const aim = $(id + "aim"), force = Math.min(1, d);
    if (d) aim.setAttribute("transform", `rotate(${Math.atan2(x, -y) * 180 / Math.PI})`);
    aim.setAttribute("opacity", d ? .35 + .65 * force : 0);              // mais forte quanto mais inclinado
    $(id + "cap").setAttribute("opacity", d ? .3 + .7 * force : 0);
  }
  for (const [id, v] of [["lt", p.lt], ["rt", p.rt]]) {
    const r = $(id); if (!r) continue;                             // gatilhos do Switch são digitais
    const y = +r.dataset.y, h = +r.dataset.h;
    r.setAttribute("height", h * v); r.setAttribute("y", y + h * (1 - v));
  }
}

// ---------- quadro a quadro ----------
function draw(f) {
  if (!look) return;
  if (look.keyboard) {
    const on = new Set(f.k);
    for (const [c, els] of keyEls) for (const e of els) e.classList.toggle("on", on.has(c));
  }
  if (look.mouse) {
    const on = new Set(f.m);
    for (const e of mouseEls) e.classList.toggle("on", on.has(+e.dataset.m));
    if (prev) {
      vx += f.x - prev.x; vy += f.y - prev.y;
      const w = f.w - prev.w, until = performance.now() + 160;
      rollTo += -w * 27;
      if (w > 0) wUp = until; else if (w < 0) wDn = until;
      if ((vx || vy || w) && !running) { running = true; requestAnimationFrame(animate); }
    }
    prev = f;
  }
  pausedNow = !!f.z;
  if (f.n) lastKind = f.n === "ps4" ? "ps5" : f.n;
  if (look.pad) drawPad(lastPad = f.p);
}
function setLook(l) {
  look = l; prev = null;
  const root = document.documentElement, n = parseInt(l.accent.slice(1), 16);
  root.dataset.theme = l.theme;
  root.style.setProperty("--on", l.accent);
  const lum = .299 * (n >> 16) + .587 * (n >> 8 & 255) + .114 * (n & 255);
  root.style.setProperty("--onink", lum > 140 ? "#0b0d12" : "#fff");
  $("kb").hidden = !l.keyboard; $("mouse").hidden = !l.mouse; $("pad").hidden = !l.pad;
  $("left").hidden = !l.keyboard && !l.mouse;
  if (l.keyboard) buildKeyboard(l.layout);
  if (l.mouse) buildMouse(l.mouseColor);
  if (l.pad) drawPad(lastPad);
  fit();
}
// Ocupa a fonte inteira, seja qual for o tamanho definido no OBS.
function fit() {
  const s = $("stage"), w = s.offsetWidth, h = s.offsetHeight;
  if (!w || !h) return;
  const k = Math.min(innerWidth / w, innerHeight / h);
  s.style.transform = `translate(${(innerWidth - w * k) / 2}px,${(innerHeight - h * k) / 2}px) scale(${k})`;
}
addEventListener("resize", fit);

// ---------- conexão ----------
let es, alive = 0, lastFrame = null, version = "";
const on = {
  version(v) { if (version && v !== version) location.reload(); version = v; },   // o programa foi atualizado
  look(l) { setLook(l); if (lastFrame) draw(lastFrame); },
  f(f) {
    const show = () => { lastFrame = f; draw(f); };
    look && look.delay ? setTimeout(show, look.delay) : show();
  },
  ping() {},
};
function connect() {
  if (es) { es.onmessage = null; es.close(); }
  alive = Date.now();
  es = new WebSocket(events);
  es.onmessage = m => {
    alive = Date.now(); $("stage").classList.remove("off");
    const { e, d } = JSON.parse(m.data); on[e](d);
  };
}
// Se o PC de jogos sumir, solta tudo, esmaece e fica tentando voltar sozinho.
setInterval(() => {
  if (Date.now() - alive < 6000) return;
  $("stage").classList.add("off");
  prev = null; lastFrame = null;
  draw({ k: [], m: [], x: 0, y: 0, w: 0 }); prev = null;
  connect();
}, 1000);
async function start() {
  try { layouts = await (await fetch("/layouts.json")).json(); connect(); }
  catch { setTimeout(start, 2000); }
}
start();
