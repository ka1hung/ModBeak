class Component extends DCLogic {
  start = '%%FOCUS%%';
  state = { n: 0, all: %%ALL%%, side: 260, open: true, dev: '%%DEV%%', layout: 'Grid', set: { 'd1:3:102': 0x1234 }, modes: { 's1:3:3': 'inc', 's1:3:4': 'inc', 's1:3:11': 'rnd', 's1:3:12': 'rnd' }, dlg: %%DLG%%, focus: this.start,
    devs: [
      { id: 'd1', name: 'TCP Sample', tag: 'TCP', ep: '192.168.3.205:502', on: true, ms: 1000 },
      { id: 'd2', name: 'Meter RS-485', tag: 'RTU', ep: 'COM3 @ 9600 8N1', on: false, ms: 1000 },
      ...(%%ALL%% ? [{ id: 'd3', name: 'Local Test', tag: 'TCP', ep: '127.0.0.1:1502', on: true, ms: 1000 }] : []),
      { id: 's1', name: 'TCP Simulator', tag: 'TCP', ep: '0.0.0.0:1502', on: true, sim: true },
      { id: 's2', name: 'RTU Simulator', tag: 'RTU', ep: 'COM5 @ 9600 8N1', on: false, sim: true }],
    wins: [
      { k: 'a', dev: 'd1', id: 1, fc: 3, addr: 1, qty: 50, fmt: 'f32le', view: 'TABLE', mode: 'normal' },
      { k: 'b', dev: 'd1', id: 1, fc: 4, addr: 1, qty: 50, fmt: 'u16', view: 'TABLE', mode: 'normal' },
      { k: 'c', dev: 'd1', id: 1, fc: 1, addr: 1, qty: 10, fmt: 'u16', view: 'TABLE', mode: 'normal' },
      { k: 'd', dev: 'd1', id: 1, fc: 3, addr: 101, qty: 8, fmt: 'bin', view: this.start === 'd' ? 'TABLE' : 'COMM', mode: 'normal' },
      { k: 'e', dev: 'd1', id: 1, fc: 2, addr: 1, qty: 10, fmt: 'u16', view: 'TABLE', mode: 'min' },
      { k: 'f', dev: 'd2', id: 2, fc: 3, addr: 1, qty: 20, fmt: 'f32be', view: 'TABLE', mode: 'normal' },
      { k: 'g', dev: 's1', id: 1, fc: 3, addr: 1, qty: 50, fmt: 'u16', view: 'TABLE', mode: 'normal' },
      { k: 'h', dev: 's1', id: 1, fc: 4, addr: 1, qty: 40, fmt: 'f32be', view: 'TABLE', mode: 'normal' },
      { k: 'i', dev: 's1', id: 1, fc: 1, addr: 1, qty: 16, fmt: 'u16', view: 'TABLE', mode: 'normal' },
      { k: 'j', dev: 's1', id: 1, fc: 3, addr: 1, qty: 50, fmt: 'u16', view: 'COMM', mode: 'normal' }] };
  constructor(p) {
    super(p); if (!this.state.all) return;
    // 並排示意：Local Test 連到本機的 TCP Simulator，左右兩邊是同一份資料
    const w = this.state.wins.map((x) => ({ ...x, mode: 'hidden' })), g = { ...w.find((x) => x.k === 'g'), mode: 'normal' }, i = { ...w.find((x) => x.k === 'i'), mode: 'normal' };
    this.state.wins = [{ ...g, k: 'm', dev: 'd3' }, g, { ...i, k: 'o', dev: 'd3' }, i, ...w.filter((x) => x.k !== 'g' && x.k !== 'i')];
  }
  src(d) { return d === 'd3' ? 's1' : d; }
  componentDidMount() { this.timer = setInterval(() => this.setState({ n: this.state.n + 1 }), 1000); }
  componentWillUnmount() { clearInterval(this.timer); }
  hash(a) { return (Math.imul(a ^ 0x5bd1, 0x9E3779B1) >>> 8) & 0xFFFF; }
  split(v) { const b = new DataView(new ArrayBuffer(4)); b.setFloat32(0, v); return [b.getUint16(0), b.getUint16(2)]; }
  raw(w, a, n) {
    const dv = this.src(w.dev), key = dv + ':' + w.fc + ':' + a, s = this.state.set[key], m = this.state.modes[key], sim = dv[0] === 's';
    if (w.fc < 3) return s !== undefined ? s : (this.hash(a * 3 + w.fc) >> 5) & 1;
    if (m === 'inc') return ((s !== undefined ? s : a * 10) + n) & 0xFFFF;
    if (m === 'rnd') return this.hash(a * 977 + n * 31) % 1000;
    if (s !== undefined) return s;
    if (sim && w.fc === 3) return a <= 30 ? a * 10 : 0;
    const L = [896, 51.2, 23.9, 71.5, 18.75, 230.4, 49.98, 12, 3.14159, .5, 1250, 88.8, 7.25, 660, 35.6, 99.9, 450.75, 26.85, 123.45, -.99, 1013.25, 75, 60, 440, 5];
    if (w.fc === 3 && a < 100) { const i = (a - 1) >> 1, v = L[i % 25] + (!sim && i % 6 === 2 && i !== 8 ? Math.sin(n / 3 + i) * .4 : 0), r = this.split(v); return w.dev === 'd2' ? r[(a - 1) & 1] : r[a & 1 ? 1 : 0]; }
    if (sim) return this.split(L[((a - 1) >> 1) % 25])[(a - 1) & 1];
    return w.fc === 3 ? this.hash(a) : (13 + (a - 1) * 37 + (a % 11 === 3 ? n : 0)) & 0xFFFF;
  }
  bin(v) { return v.toString(2).padStart(16, '0').replace(/(....)(?=.)/g, '$1 '); }
  dec(f, r) {
    if (f === 'u16') return String(r[0]); if (f === 'i16') return String(r[0] > 32767 ? r[0] - 65536 : r[0]);
    if (f === 'hex') return '0x' + r[0].toString(16).toUpperCase().padStart(4, '0'); if (f === 'bin') return this.bin(r[0]);
    if (f === 'ascii') return r.flatMap((x) => [x >> 8, x & 255]).map((x) => x > 31 && x < 127 ? String.fromCharCode(x) : '.').join('');
    const b = new DataView(new ArrayBuffer(4)), le = f.endsWith('le'); b.setUint16(0, r[le ? 1 : 0]); b.setUint16(2, r[le ? 0 : 1]);
    if (f[0] === 'u') return String(b.getUint32(0)); if (f[0] === 'i') return String(b.getInt32(0));
    const v = b.getFloat32(0), a = Math.abs(v); return a !== 0 && (a < 1e-4 || a >= 1e8) ? v.toExponential(4) : v.toPrecision(7);
  }
  enc(f, t) {
    const s = t.trim(), v = f === 'hex' ? (/^(0x)?[0-9a-f]+$/i.test(s) ? parseInt(s.replace(/^0x/i, ''), 16) : NaN) : s === '' ? NaN : Number(s);
    if (f === 'ascii') return Array.from({ length: 4 }, (_, i) => ((s.charCodeAt(i * 2) || 0) << 8 | (s.charCodeAt(i * 2 + 1) || 0)) & 0xFFFF);
    if (Number.isNaN(v)) return 'Not a valid number';
    const R = { u16: [0, 65535], hex: [0, 65535], i16: [-32768, 32767], u32: [0, 4294967295], i32: [-2147483648, 2147483647] }[f.replace(/[bl]e$/, '')];
    if (R && (v < R[0] || v > R[1] || !Number.isInteger(v))) return 'Must be ' + R[0] + '..' + R[1];
    if (!f.includes('32')) return [v & 0xFFFF]; const q = f[0] === 'f' ? this.split(v) : [(v >>> 16) & 0xFFFF, v & 0xFFFF]; return f.endsWith('le') ? [q[1], q[0]] : q;
  }
  renderVals() {
    const { n, all, dev, devs, wins, layout, focus, set, modes } = this.state, S = (o) => this.setState(o);
    const F = { u16: 'UInt16', i16: 'Int16', hex: 'Hex', bin: 'Binary', u32be: 'UInt32 BE', u32le: 'UInt32 LE', i32be: 'Int32 BE', i32le: 'Int32 LE', f32be: 'Float32 BE', f32le: 'Float32 LE', ascii: 'ASCII' };
    const H = { u16: '0..65535', i16: '-32768..32767', hex: '0x0000..0xFFFF', u32: '0..4294967295', i32: '-2147483648..2147483647', f32: 'IEEE-754 float (e.g. 3.14, -1.5e3)', ascii: 'up to 8 ASCII chars' };
    const FC = ['', 'FC01 Coils', 'FC02 DI', 'FC03 HR', 'FC04 IR'], D = devs.find((d) => d.id === dev), range = (w) => w.addr + '–' + (w.addr + w.qty - 1);
    const up = (k, o) => S({ wins: this.state.wins.map((w) => w.k === k ? { ...w, ...o } : w) }), hb = (x) => x.toString(16).toUpperCase().padStart(2, '0');
    const clock = (k, ms) => { const s = 492 + n - k; return '14:' + String(Math.floor(s / 60) % 60).padStart(2, '0') + ':' + String(((s % 60) + 60) % 60).padStart(2, '0') + '.' + ms; };
    const crc = (a) => { let c = 0xFFFF; a.forEach((x) => { c ^= x; for (let i = 0; i < 8; i++) c = c & 1 ? (c >> 1) ^ 0xA001 : c >> 1; }); return [...a, c & 255, c >> 8]; };
    const mine = wins.filter((w) => all || w.dev === dev), vis = mine.filter((w) => w.mode !== 'min' && w.mode !== 'hidden'), mins = mine.filter((w) => w.mode === 'min');
    const W = 1440 - (this.state.open ? this.state.side : 0), Ht = 900 - 44 - 50 - 36 - (mins.length ? 32 : 0), N = vis.length;
    const rect = (i) => {
      if (layout === 'Cascade') return [14 + i * 34, 14 + i * 34, 660, 400]; if (layout === 'Rows') return [0, i * Ht / N, W, Ht / N]; if (layout === 'Cols') return [i * W / N, 0, W / N, Ht];
      const c = Math.ceil(Math.sqrt(N)), r = Math.ceil(N / c); return [(i % c) * W / c, Math.floor(i / c) * Ht / r, W / c, Ht / r]; };
    const errsOf = (D) => D.sim || D.id === 'd3' ? [] : [['CONN', 412, 'connect timeout after 2000 ms'], ['POLL', 96, 'timeout: no response in 2000 ms'], ...(n >= 3 ? [['POLL', n - 3, 'Modbus exception 02: illegal data address']] : [])];
    const panes = vis.map((w, i) => {
      const D = devs.find((d) => d.id === w.dev), errs = errsOf(D);
      const bit = w.fc < 3, step = bit ? 1 : w.fmt === 'ascii' ? 4 : w.fmt.includes('32') ? 2 : 1, max = w.mode === 'max', g = 3, r = max ? [0, 0, W, Ht] : rect(i), h = r[3] - 2 * g;
      const rows = Math.max(1, Math.floor((h - 32 - 42 - 24 - 6) / 26)), cells = [], write = D.sim || w.fc === 1 || w.fc === 3;
      if (D.on) for (let a = w.addr; a + step <= w.addr + w.qty; a += step) {
        const R = Array.from({ length: step }, (_, q) => this.raw(w, a + q, n)), key = this.src(w.dev) + ':' + w.fc + ':' + a, txt = bit ? '' : this.dec(w.fmt, R), ad = a;
        cells.push({ a: String(a), v: bit ? (R[0] ? 'TRUE' : 'FALSE') : txt, mw: bit ? '54px' : '0', al: bit ? 'center' : 'right', fs: bit ? '11px' : '13px', vb: bit ? (R[0] ? '@accent' : '@raised') : 'transparent', vc: bit ? (R[0] ? '@onaccent' : '@muted') : '@text',
          tap: () => { if (bit && write) S({ set: { ...this.state.set, [key]: R[0] ? 0 : 1 } }); },
          edit: () => { if (!bit && write) S({ dlg: { win: w.k, addr: ad, text: txt, val: R[0], mode: modes[key] || 'fix', err: '' } }); } });
      }
      const log = [];
      for (let k = 0; k < 8; k++) {
        const pdu = [w.fc, (w.addr - 1) >> 8, (w.addr - 1) & 255, w.qty >> 8, w.qty & 255], d = [];
        if (bit) for (let x = 0; x < w.qty; x += 8) { let v = 0; for (let y = 0; y < 8 && x + y < w.qty; y++) v |= this.raw(w, w.addr + x + y, n - k) << y; d.push(v); } else for (let x = 0; x < w.qty; x++) { const v = this.raw(w, w.addr + x, n - k); d.push(v >> 8, v & 255); }
        const wrap = (q) => { const u = [w.id, ...q], t = 96 + n - k; return (D.tag === 'RTU' ? crc(u) : [t >> 8 & 255, t & 255, 0, 0, u.length >> 8, u.length & 255, ...u]).map(hb).join(' '); };
        const bad = !D.sim && w.k === 'd' && n - k === 3, row = (t, dir, hex, er) => ({ t, dir, hex, sum: (D.tag === 'RTU' ? 'slv=' : 'unit=') + hb(w.id) + ' FC=' + hb(w.fc) + (er ? '*' : ' '), sc: er ? '@bad' : '@muted', dc: dir === 'TX' ? '@tx' : '@ok' });
        log.unshift(row(clock(k, '004'), D.sim ? 'RX' : 'TX', wrap(pdu)), row(clock(k, '016'), D.sim ? 'TX' : 'RX', wrap(bad ? [w.fc | 128, 2] : [w.fc, d.length, ...d]), bad));
      }
      const num = (e, lo, hi, old) => Math.min(hi, Math.max(lo, parseInt(e.target.value, 10) || old)), st = (k, v, c) => ({ k, v: String(v), c }), er = w.k === 'd' && n >= 3 ? 1 : 0;
      return { tag: all && D.sim ? 'SIM' : '', title: D.name + ' · ' + FC[w.fc] + ' · ' + range(w) + (D.sim ? '' : ' · ' + D.ms + 'ms'), x: r[0] + g + 'px', y: r[1] + g + 'px', w: r[2] - 2 * g + 'px', h: h + 'px', z: max ? 20 : w.k === focus ? 10 : i, bd: w.k === focus ? '@accenttext' : '@line', dot: D.on ? '@ok' : '@muted',
        focus: () => { if (this.state.focus !== w.k) S({ focus: w.k, dev: w.dev }); }, max: () => up(w.k, { mode: max ? 'normal' : 'max' }),
        tabs: ['TABLE', 'COMM', 'ERRORS'].map((t) => ({ name: t, on: w.view === t ? 'true' : 'false', bg: w.view === t ? '@panel' : 'transparent', badge: t === 'ERRORS' && errs.length ? String(errs.length) : '', pick: () => up(w.k, { view: t }) })),
        icons: [['Edit watch', 'M1 10L1.5 7.5L8 1L10 3L3.5 9.5Z', () => {}], ['Minimise', 'M1 9.5H10', () => up(w.k, { mode: 'min' })], [max ? 'Restore' : 'Maximise', max ? 'M1 3.5H7.5V10H1ZM3.5 3.5V1H10V7.5H7.5' : 'M1 1H10V10H1Z', () => up(w.k, { mode: max ? 'normal' : 'max' })], ['Close pane', 'M1 1L10 10M10 1L1 10', () => up(w.k, { mode: 'hidden' })]].map(([name, d, run]) => ({ name, d, run })),
        isTable: w.view === 'TABLE', isComm: w.view === 'COMM', isErr: w.view === 'ERRORS', isReg: !bit, isBit: bit, addr: String(w.addr), qty: String(w.qty), id: String(w.id), fc: String(w.fc), fmt: w.fmt,
        setAddr: (e) => up(w.k, { addr: num(e, 1, 65536, w.addr) }), setQty: (e) => up(w.k, { qty: num(e, 1, bit ? 2000 : 125, w.qty) }), setId: (e) => up(w.k, { id: num(e, 0, 255, w.id) }), setFc: (e) => up(w.k, { fc: Number(e.target.value) }), setFmt: (e) => up(w.k, { fmt: e.target.value }),
        live: D.on ? 'LIVE' : (D.sim ? 'STOPPED' : 'PAUSED'), liveC: D.on ? '@ok' : '@muted', offline: !D.on, offT: D.sim ? 'Stopped' : 'Disconnected', offS: D.sim ? 'Press Start to serve this range' : 'Connect this device first',
        rows, cells, colW: { bin: '222px', hex: '116px', ascii: '136px' }[bit ? '' : w.fmt] || (bit ? '130px' : step === 2 ? '156px' : '106px'), log, errN: errs.length + ' errors', errs: errs.map(([src, ago, m]) => ({ src, t: clock(ago === n - 3 && src === 'POLL' ? ago : ago + n, '016'), m, w: src === 'CONN' ? '' : 'FC03 101–108', c: src === 'CONN' ? '@warn' : '@bad' })),
        stats: D.sim ? [st('REQ', 1840 + n * 2, '@ok'), st('WRITE', 3, '@text'), st('EXC', 0, '@muted')] : [st('OK', 1284 + n, '@ok'), st('ERR', er, er ? '@bad' : '@muted'), st('AVG', [12, 14, 9, 11][i % 4] + 'ms', '@text')], last: '' };
    });
    const unhide = (f) => S({ wins: this.state.wins.map((w) => all || w.dev === dev ? { ...w, mode: f } : w) });
    const tool = (name, run, on, ml) => ({ name, run, bg: on ? '@accentbg' : 'transparent', ml: ml || '0' });
    const g = this.state.dlg, gw = g && wins.find((w) => w.k === g.win), isBits = g && gw.fmt === 'bin', sd = (o) => S({ dlg: { ...this.state.dlg, ...o } }), sim = gw && gw.dev[0] === 's';
    const drag = (e) => {
      e.preventDefault(); const x0 = e.clientX, w0 = this.state.side;
      const move = (m) => { const w = w0 + m.clientX - x0; S(w < 120 ? { open: false } : { open: true, side: Math.round(Math.min(480, Math.max(180, w))) }); };
      const up = () => { window.removeEventListener('mousemove', move); window.removeEventListener('mouseup', up); };
      window.addEventListener('mousemove', move); window.addEventListener('mouseup', up); };
    return { sideOpen: this.state.open, sideW: this.state.side + 'px', sideDrag: drag, sideReset: () => S({ side: 260, open: true }), sideToggle: () => S({ open: !this.state.open }), panes, count: String(mine.length), hasMin: mins.length > 0, minText: mins.length + ' minimised', mins: mins.map((w) => ({ name: (all ? devs.find((d) => d.id === w.dev).name + ' · ' : '') + FC[w.fc].slice(0, 4) + ' · ' + range(w), dot: devs.find((d) => d.id === w.dev).on ? '@ok' : '@muted', run: () => S({ focus: w.k, dev: w.dev, wins: wins.map((q) => q.k === w.k ? { ...q, mode: 'normal' } : q) }) })),
      groups: [['Devices', false], ['Simulators', true]].map(([name, s]) => ({ name, items: devs.filter((d) => !!d.sim === s).map((d) => ({ name: d.name, tag: d.tag, ep: d.ep, bg: d.id === dev ? '@accentbg' : 'transparent', dot: d.on ? '@ok' : 'transparent', dotB: d.on ? '@ok' : '@muted', dotR: '50%', open: all || d.id === dev, pick: () => S({ dev: d.id, focus: (wins.find((w) => w.dev === d.id) || {}).k }),
        wins: all || d.id === dev ? wins.filter((w) => w.dev === d.id).map((w) => ({ fc: FC[w.fc].slice(0, 4), range: range(w), fmt: w.fc < 3 ? 'Bool' : F[w.fmt], dot: d.on ? '@ok' : '@muted', bg: w.k === focus ? '@raised' : 'transparent', pick: () => S({ focus: w.k, dev: w.dev, wins: wins.map((q) => q.k === w.k && (q.mode === 'min' || q.mode === 'hidden') ? { ...q, mode: 'normal' } : q) }) })) : [] })) })),
      dev: { ...D, st: D.on ? (D.sim ? 'RUNNING' : 'ONLINE') : (D.sim ? 'STOPPED' : 'OFFLINE'), stC: D.on ? '@ok' : '@muted', extra: D.sim && D.on ? '2 clients' : '', btn: D.on ? (D.sim ? 'Stop' : 'Disconnect') : (D.sim ? 'Start' : 'Connect'), btnBg: D.on ? 'transparent' : '@accent', btnC: D.on ? '@text' : '@onaccent', btnB: D.on ? '@line' : '@accent' },
      toggleConn: () => S({ devs: devs.map((d) => d.id === dev ? { ...d, on: !d.on } : d) }),
      tools: [tool('This device', () => S({ all: false, focus: (wins.find((w) => w.k === focus && w.dev === dev) || wins.find((w) => w.dev === dev) || {}).k }), !all), tool('All devices', () => S({ all: true }), all), ...['Cascade', 'Rows', 'Cols', 'Grid'].map((m, i) => tool(m, () => S({ layout: m, wins: wins.map((w) => (all || w.dev === dev) && w.mode === 'max' ? { ...w, mode: 'normal' } : w) }), layout === m, i ? '0' : '14px')), tool('Show all', () => unhide('normal'), false, '14px'), tool('Close all', () => unhide('hidden')), tool('Reset counters', () => {})],
      dlg: g ? { title: (sim ? 'Set register ' : 'Write to register ') + g.addr, sub: isBits ? 'Holding register · 16 bits (bit 15 … bit 0)' : F[gw.fmt] + ' · ' + (H[gw.fmt] || H[gw.fmt.slice(0, 3)]), w: isBits ? '460px' : '380px', isBits, isText: !isBits, text: g.text, err: g.err, type: (e) => sd({ text: e.target.value, err: '' }),
        bits: Array.from({ length: 16 }, (_, i) => { const b = 15 - i, v = (g.val >> b) & 1; return { n: String(b), v: String(v), on: v ? 'true' : 'false', bg: v ? '@accent' : '@raised', fg: v ? '@onaccent' : '@text', flip: () => sd({ val: g.val ^ (1 << b) }) }; }), bin: this.bin(g.val), hex: '0x' + g.val.toString(16).toUpperCase().padStart(4, '0') + '  ·  dec ' + g.val,
        clear: () => sd({ val: 0 }), all: () => sd({ val: 65535 }), inv: () => sd({ val: ~g.val & 65535 }), cancel: () => S({ dlg: null }), okText: sim ? 'Set' : 'Write', sim: sim && !isBits && !gw.fmt.includes('32') && gw.fmt !== 'ascii',
        modes: [['fix', 'Fixed'], ['inc', '+1 / s'], ['rnd', 'Random']].map(([k, name]) => ({ name, on: g.mode === k ? 'true' : 'false', bg: g.mode === k ? '@accent' : '@raised', fg: g.mode === k ? '@onaccent' : '@text', pick: () => sd({ mode: k }) })),
        ok: () => { const r = isBits ? [g.val] : this.enc(gw.fmt, g.text); if (typeof r === 'string') return sd({ err: r }); const o = { ...set }, b = this.src(gw.dev) + ':' + gw.fc + ':'; r.forEach((x, i) => { o[b + (g.addr + i)] = g.mode === 'inc' ? (x - n) & 0xFFFF : x; }); S({ set: o, modes: { ...modes, [b + g.addr]: g.mode }, dlg: null }); } } : null };
  }
}
