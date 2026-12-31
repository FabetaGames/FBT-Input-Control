// Converte os desenhos do Gamepad Asset Pack (MIT, Al. Lopez) para web/pads:
// limpa metadados, dá volume e marca cada botão. Uso: node tools/gerar-controles.js
const { chromium } = require("playwright"), fs = require("fs"), path = require("path");
const root = path.join(__dirname, "..");
const B = { S: 0, E: 1, W: 2, N: 3, L1: 4, R1: 5, L2: 6, R2: 7, back: 8, start: 9, L3: 10, R3: 11, up: 12, down: 13, left: 14, right: 15, guide: 16, extra: 17, mute: 18 };
// btn: botão -> [elementos que acendem, símbolos que contrastam]
const xbox = {
  btn: { S: [["path34469"], ["rect11350"]], E: [["path34661"], ["rect22987-7"]], W: [["path34765"], ["path18147-0"]], N: [["path34870"], ["rect9503"]],
    back: [["path29787"], ["path27438"]], start: [["path29913"], ["path26"]], extra: [["rect94547"], ["path1468"]], guide: [["path8160-9-5"], []] },
  well: { l: "ellipse1627", r: "ellipse2049" }, trig: { l: "path25529", r: "path27128" }, stick: { l: "g95973", r: "g4173" }, stickC: { l: ["path8421-0-9", "ellipse90978-1"], r: ["path8421", "ellipse68241"] },
  arms: "path19817", armBase: "rect30451", bumper: "rect35488", body: ["path6090"], round: ["rect35488", "path25529", "path27128", "path34469", "path34661", "path34765", "path34870"],
};
const ps5 = {
  btn: { S: [["path1875"], ["path1925"]], E: [["path1879"], ["path1927"]], W: [["path1871"], ["path1929"]], N: [["path1867"], ["path1931"]],
    up: [["path1887"], ["path1935"]], left: [["path1889"], ["path1933"]], down: [["path1883"], ["path1939"]], right: [["path1885"], ["path1937"]],
    back: [["path58460"], []], start: [["path58460-3"], []], guide: [["path1961"], []], mute: [["path76576"], []],
    L1: [["path40949-1"], ["path1917-6"]], R1: [["path34635-4"], ["path1909-2"]] },
  well: { l: "path14149", r: "path14160" }, trig: { l: "path1863-4", r: "path1865-5" }, stick: { l: "g5800", r: "g5696" }, stickC: { l: ["path99901-2"], r: ["path99901"] },
  touch: true, body: ["path1855-7", "path1859-9"], round: ["path1863-4", "path1865-5", "path40949-1", "path34635-4"],
};
const sw = {
  btn: { S: [["path1729-5"], ["path5714"]], E: [["path1725-4"], ["path5684"]], W: [["path1733-7"], ["path5704"]], N: [["path1737-4"], ["path5694"]],
    back: [["path1767-5"], []], start: [["path1773-8"], []], extra: [["path1759-9"], []], guide: [["path4084"], []],
    L1: [["path2365"], []], R1: [["path5183"], []], L2: [["path8519"], []], R2: [["path1458"], []] },
  well: { l: "path1695-1", r: "path1711-8" }, stick: { l: "g2489", r: "g2495" }, stickC: { l: ["path1701-7"], r: ["path1717-9"] },
  arms: "path1779-7", body: ["path9073", "path9067", "path9077"], round: ["path1729-5", "path1725-4", "path1733-7", "path1737-4", "path2365", "path5183", "path8519", "path1458"],
};
const jobs = [["xbox-preto", xbox, "#54575e"], ["xbox-branco", xbox, "#a3a6ab"], ["ps5-branco", ps5, "#8b9096"], ["ps5-preto", ps5, "#565a62", "ps5-branco", { ebeef0: "2b2d32", e1e3e6: "1d1f24", b8babc: "4a4d54" }], ["switch", sw, null]];

(async () => {
  const b = await chromium.launch();
  await Promise.all(jobs.map(async ([name, spec, line, src = name, swap = {}]) => {
    const p = await b.newPage();
    let art = fs.readFileSync(path.join(root, "arte-original", src + ".svg"), "utf8");
    for (const c in swap) art = art.replace(new RegExp("#" + c, "gi"), "#" + swap[c]);
    await p.setContent(art.replace(/^[\s\S]*?(?=<svg)/, ""));
    const out = await p.evaluate(({ spec, B, line, name }) => {
      const NS = "http://www.w3.org/2000/svg", svg = document.querySelector("svg");
      const get = id => { const e = document.getElementById(id); if (!e) throw Error(name + ": falta " + id); return e; };
      for (const s of "lr") spec.stickC[s] = spec.stickC[s].map(id => { if (document.getElementById(id)) return id; const e = get(spec.stick[s]).querySelector("ellipse,path"); return e.id; });
      const mk = (t, a, parent) => { const e = document.createElementNS(NS, t); for (const k in a) e.setAttribute(k, a[k]); parent && parent.append(e); return e; };
      const defs = mk("defs", {}, svg); svg.prepend(defs);
      // remove camadas ocultas e metadados do Inkscape
      for (const e of [...svg.querySelectorAll("*")]) if (e.isConnected && getComputedStyle(e).display === "none" && !e.closest("defs") && !["style", "title", "metadata"].includes(e.localName)) e.remove();
      for (const e of [...svg.querySelectorAll("metadata,title,desc,style")]) e.remove();
      for (const e of [...svg.getElementsByTagName("*")]) if (/namedview|perspective|path-effect/.test(e.localName)) e.remove();
      const rgb = e => getComputedStyle(e).fill.match(/[\d.]+/g).slice(0, 3).map(Number);
      const tone = (c, k) => `rgb(${c.map(v => Math.round(k > 0 ? v + (255 - v) * k : v * (1 + k))).join()})`;
      let n = 0;
      const paint = (e, type, attrs, stops) => { const id = "v" + n++, g = mk(type, { id, ...attrs }, defs); for (const [o, c] of stops) mk("stop", { offset: o, "stop-color": c }, g); e.style.fill = `url(#${id})`; };
      if (line) for (const e of svg.querySelectorAll("path,ellipse,circle,rect")) {
        for (const prop of ["fill", "stroke"]) if (/^#(7f7f7f|808080|707373)$/i.test(e.style[prop] ? "#" + (e.style[prop].match(/\d+/g) || []).slice(0, 3).map(v => (+v).toString(16).padStart(2, "0")).join("") : "")) e.style[prop] = line;
      }
      // volume
      for (const id of spec.body) { const e = get(id), c = rgb(e), light = c[0] > 150;
        paint(e, "linearGradient", { x1: 0, y1: 0, x2: 0, y2: 1 }, light ? [[0, "#ffffff"], [.45, tone(c, 0)], [1, tone(c, -.17)]] : [[0, tone(c, .16)], [.4, tone(c, .04)], [1, tone(c, -.35)]]); }
      for (const id of spec.round) { const e = get(id), c = rgb(e); paint(e, "linearGradient", { x1: 0, y1: 0, x2: 0, y2: 1 }, [[0, tone(c, .22)], [1, tone(c, -.12)]]); }
      for (const s of "lr") spec.stickC[s].forEach((id, i) => { const e = get(id), c = rgb(e);
        paint(e, "radialGradient", { cx: .5, cy: i || spec.stickC[s].length < 2 ? .6 : .4, r: .62 }, [[0, tone(c, i ? -.3 : .02)], [.7, tone(c, .06)], [1, tone(c, .3)]]); });
      // botões
      const tag = (e, bit) => e.setAttribute("data-b", bit);
      for (const k in spec.btn) { for (const id of spec.btn[k][0]) { tag(get(id), B[k]); get(id).classList.add("c"); } for (const id of spec.btn[k][1]) { tag(get(id), B[k]); get(id).classList.add("k"); } }
      const over = (src, bit, x, y, w, h) => { // cópia recortada, invisível até acender
        const id = "r" + n++, e = src.cloneNode(true); e.removeAttribute("id"); e.style.fill = ""; mk("rect", { x, y, width: w, height: h }, mk("clipPath", { id }, defs));
        const g = mk("g", { "clip-path": `url(#${id})`, class: "o" }); if (bit !== null) tag(g, bit);
        if (src.getAttribute("transform")) { g.setAttribute("transform", src.getAttribute("transform")); e.removeAttribute("transform"); }
        g.append(e); src.after(g); return id; };
      if (spec.arms) { const e = get(spec.armBase || spec.arms), q = e.getBBox(), t = .345;
        const at = [["up", t, 0, 1 - 2 * t, t], ["down", t, 1 - t, 1 - 2 * t, t], ["left", 0, t, t, 1 - 2 * t], ["right", 1 - t, t, t, 1 - 2 * t]];
        for (const [k, x, y, w, h] of at) over(e, B[k], q.x + x * q.width, q.y + y * q.height, w * q.width, h * q.height); }
      if (spec.bumper) { const e = get(spec.bumper), q = e.getBBox(), w = q.width * .305; over(e, B.L1, q.x, q.y, w, q.height); over(e, B.R1, q.x + q.width - w, q.y, w, q.height); }
      for (const s in spec.trig || {}) { const e = get(spec.trig[s]), q = e.getBBox(), id = over(e, null, q.x, q.y, q.width, q.height), r = defs.querySelector(`#${id} rect`);
        r.id = s + "t"; r.dataset.y = q.y; r.dataset.h = q.height * (spec.touch ? .52 : 1); /* no PS5 o L1/R1 cobre a parte de baixo */ r.setAttribute("height", 0); }
      for (const s of "lr") { const e = get(spec.stick[s]), w = mk("g", { id: s + "s" }); e.before(w); w.append(e);
        // centro e raio do encaixe, nas coordenadas do analógico: a mira de direção gira em volta dele
        const q = get(spec.well[s]).getBBox(), m = w.getScreenCTM().inverse().multiply(get(spec.well[s]).getScreenCTM());
        const p1 = new DOMPoint(q.x, q.y).matrixTransform(m), p2 = new DOMPoint(q.x + q.width, q.y + q.height).matrixTransform(m);
        Object.assign(w.dataset, { cx: (p1.x + p2.x) / 2, cy: (p1.y + p2.y) / 2, rx: Math.abs(p2.x - p1.x) / 2, ry: Math.abs(p2.y - p1.y) / 2 });
        w.dataset.r = w.getBBox().width * .2; tag(w, B[s === "l" ? "L3" : "R3"]); w.classList.add("st"); }
      if (spec.touch) { const g = get("g14144"); // área do touchpad, ausente como forma própria no original
        const e = mk("path", { d: "M178,72 Q272,64 371,72 Q394,75 391,93 L370,168 Q365,183 348,183 H201 Q184,183 179,168 L158.5,93 Q156,75 178,72Z", class: "o tp" }); tag(e, B.extra); g.before(e); }
      // ids não usados e atributos do Inkscape
      const used = new Set([...svg.outerHTML.matchAll(/(?:url\(["&quot;]*#|href="#)([\w-]+)/g)].map(m => m[1]).concat("ls", "rs", "lt", "rt"));
      for (const e of svg.querySelectorAll("*")) { for (const a of [...e.attributes]) if (/^(inkscape|sodipodi|xmlns:|xml:)/.test(a.name)) e.removeAttribute(a.name); if (e.id && !used.has(e.id)) e.removeAttribute("id"); if (!e.children.length && ["g", "defs"].includes(e.localName)) e.remove();
        if (e.style && e.style.length) { const s = e.style, keep = ["fill", "fill-opacity", "fill-rule", "stroke", "stroke-width", "stroke-linecap", "stroke-linejoin", "stroke-miterlimit", "stroke-opacity", "stroke-dasharray", "opacity", "stop-color", "stop-opacity"].filter(k => s.getPropertyValue(k)).map(k => k + ":" + s.getPropertyValue(k).replace(/"/g, "")); e.setAttribute("style", keep.join(";")); } }
      for (const e of [...defs.parentNode.querySelectorAll("linearGradient,radialGradient,clipPath,filter")]) if (e.id && !used.has(e.id)) e.remove();
      const vb = svg.getAttribute("viewBox"); for (const a of [...svg.attributes]) svg.removeAttribute(a.name);
      const [x, y, w, h] = vb.split(/[ ,]+/).map(Number), m = w * .008; svg.setAttribute("viewBox", [x - m, y - m, w + 2 * m, h + 2 * m].join(" ")); 
      return svg.outerHTML;
    }, { spec, B, line, name }).catch(e => { throw e; });
    fs.writeFileSync(path.join(root, "web/pads", name + ".svg"), out.replace(/\n\s*/g, " "));
  }));
  await b.close();
})();
