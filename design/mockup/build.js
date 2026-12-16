// 由 src/ 產生 project/*.dc.html（畫布用）與 preview/*.html（瀏覽器直接開）
const fs = require('fs');
process.chdir(__dirname);
for (const d of ['project', 'preview']) fs.mkdirSync(d, { recursive: true });
const dark = { cell:'#282B30', bg:'#17181B', panel:'#1F2125', raised:'#2A2D32', line:'#43474F', text:'#EEEDE8', muted:'#A5A59E', accentbg:'#3A3522', accenttext:'#FAD65B', accent:'#FAD65B', onaccent:'#211B05', ok:'#6FD0AE', badbg:'#3B2324', bad:'#FF8B80', tx:'#93BCFF', warnbg:'#35261E', warn:'#FF9A62' };
const light = { cell:'#EFEFEB', bg:'#E9E9E5', panel:'#FBFBF9', raised:'#DCDCD6', line:'#B4B4AC', text:'#1E1F22', muted:'#5A5B56', accentbg:'#FBEBAE', accenttext:'#735400', accent:'#FAD65B', onaccent:'#211B05', ok:'#0B6A4C', badbg:'#FADBD7', bad:'#AB2318', tx:'#1F57AE', warnbg:'#F8DDCD', warn:'#9C3E0B' };
const bird = '<svg width="30" height="30" viewBox="8 2 92 86" aria-hidden="true"><path d="M56 24L74 6L64 32Z" fill="#FAD65B"></path><path d="M64 26L90 10L72 36Z" fill="#F0C032"></path><path d="M70 34L96 28L78 44Z" fill="#D9A519"></path><path d="M30 50C30 30 44 22 56 22C72 22 82 34 82 52C82 72 70 84 54 84C38 84 28 74 28 62V56Z" fill="#FCE088"></path><circle cx="44" cy="63" r="11" fill="#FF7C3D"></circle><circle cx="42" cy="46" r="4" fill="#1A0F08"></circle><path d="M28 50Q14 56 14 66Q16 71 24 70Q30 66 32 60Z" fill="#5A3A2A"></path></svg>';
const sans = "'IBM Plex Sans','Noto Sans TC',sans-serif";
function bar(l) {
  const b = (n, st = 'background:transparent;color:@text') => `<button type="button" style="height:30px;padding:0 12px;border:0;border-radius:5px;${st};font:600 13px ${sans}">${n}</button>`;
  const w = (n, d) => `<button type="button" aria-label="${n}" style="width:42px;height:44px;border:0;background:transparent;color:@muted;display:flex;align-items:center;justify-content:center"><svg width="11" height="11" viewBox="0 0 11 11" aria-hidden="true"><path d="${d}" fill="none" stroke="currentColor" stroke-width="1.1"></path></svg></button>`;
  return `<header style="height:44px;flex:none;display:flex;align-items:center;gap:6px;padding-left:12px;background:@raised">${bird}<h1 style="margin:0 4px 0 2px;font-size:16px;font-weight:400">Mod<b>Beak</b></h1><span style="font:12px 'IBM Plex Mono',monospace;color:@muted;margin-right:12px">v2.0.0</span>${b('+ Device', 'background:@text;color:@bg')}${b('+ Simulator', 'background:@accent;color:@onaccent')}${b('+ Watch', 'background:transparent;color:@text')}<span style="flex:1"></span>${b('Import')}${b('Export')}${b(l ? 'Dark' : 'Light')}<span style="width:8px"></span>${w('Minimise', 'M0 5.5H11')}${w('Maximise', 'M.5 .5H10.5V10.5H.5Z')}${w('Close', 'M0 0L11 11M11 0L0 11')}</header>`;
}
const css = `body{margin:0}
a{color:@accenttext}a:hover{color:@text}
button{cursor:pointer}
button:focus-visible,input:focus-visible,select:focus-visible,a:focus-visible{outline:2px solid @accenttext;outline-offset:1px}
.l{display:flex;align-items:center;gap:5px}
.g{height:32px;padding:0 12px;border:0;border-radius:5px;background:@raised;color:@text;font:500 13px 'IBM Plex Sans',sans-serif}
.f{height:26px;box-sizing:border-box;border:1px solid @line;border-radius:4px;background:@bg;color:@text;font:12px 'IBM Plex Mono',monospace;padding:0 5px}
`;
const font = '<link rel="stylesheet" href="https://fonts.googleapis.com/css2?family=IBM+Plex+Mono:wght@400;500;600&family=IBM+Plex+Sans:wght@400;500;600;700&family=Noto+Sans+TC:wght@400;500;600;700&display=swap">';
const sub = (s, t) => s.replace(/@(accenttext|accentbg|accent|onaccent|badbg|bad|warnbg|warn|bg|panel|raised|cell|line|text|muted|ok|tx)\b/g, (_, k) => t[k]);
// 只給本機預覽用的極簡 runtime
const mini = 'class DCLogic{constructor(p){this.props=p||{}}setState(s){Object.assign(this.state,s);window.__r&&window.__r()}}';
const rt = `const c=new Component({});
const get=(p,s)=>{const v=p.trim().split('.').reduce((o,k)=>o==null?o:o[k],s);if(v===undefined)console.error('MISSING '+p);return v};
function walk(n,s,out){
 if(n.nodeType==3){out.append(n.data.replace(/{{(.+?)}}/g,(_,p)=>get(p,s)));return}
 if(n.nodeType!=1)return;
 if(n.hasAttribute('data-for')){for(const x of get(n.getAttribute('list').slice(2,-2),s))n.content.childNodes.forEach(k=>walk(k,{...s,[n.getAttribute('as')]:x},out));return}
 if(n.hasAttribute('data-if')){if(get(n.getAttribute('value').slice(2,-2),s))n.content.childNodes.forEach(k=>walk(k,s,out));return}
 const e=n.cloneNode(false);
 for(const a of [...e.attributes]){const m=a.value.match(/^{{([^{}]+)}}$/);
  if(a.name.startsWith('on')&&m){e.removeAttribute(a.name);const h=get(m[1],s);e.addEventListener(a.name=='ondoubleclick'?'dblclick':a.name.slice(2),x=>{window.__ev=1;h(x);window.__ev=0})}
  else if(a.value.includes('{{'))e.setAttribute(a.name,a.value.replace(/{{(.+?)}}/g,(_,p)=>get(p,s)))}
 out.append(e);n.childNodes.forEach(k=>walk(k,s,e));if(e.tagName=='SELECT')e.value=e.getAttribute('value')}
const T=document.createElement('template');T.innerHTML=SRC;
window.__r=()=>{const A=document.activeElement;if(A&&/INPUT|SELECT/.test(A.tagName)&&!window.__ev)return;const f=document.createDocumentFragment(),v=c.renderVals();T.content.childNodes.forEach(k=>walk(k,v,f));document.getElementById('app').replaceChildren(f)};
window.__r();c.componentDidMount();`;
const B = [['Main', 'Main', 1, 'Scan', 'd1', 'a', 'null'], ['Simulator', 'Main', 1, 'Simulator', 's1', 'g', 'null'], ['WriteBits', 'Main', 1, 'Scan：Binary 位元寫入', 'd1', 'd', "{ win: 'd', addr: 102, text: '', val: 0x1234, mode: 'fix', err: '' }"], ['Dark', 'Main', 0, 'Scan（深色）', 'd1', 'a', 'null'], ['AllDevices', 'Main', 1, '不同裝置同時顯示', 'd3', 'm', 'null', true]];
for (const [o, src, l, title, dev, focus, dlg, all = false] of B) {
  const t = l ? light : dark, c = sub(css, t);
  const body = sub(fs.readFileSync(`src/${src}.html`, 'utf8').replace('%%BAR%%', bar(l)), t);
  const js = sub(fs.readFileSync(`src/${src}.js`, 'utf8').replace('%%DEV%%', dev).replace('%%FOCUS%%', focus).replace('%%DLG%%', dlg).replace(/%%ALL%%/g, all), t);
  fs.writeFileSync(`project/${o}.dc.html`, `<!doctype html>
<html lang="zh-Hant">
<head>
<meta charset="utf-8">
<title>ModBeak ${title}</title>
<script src="./support.js"></script>
</head>
<body>
<x-dc>
<helmet>
${font}
<style>
${c}</style>
</helmet>
${body}</x-dc>
<script type="text/x-dc" data-dc-script data-props='{"$preview":{"width":1440,"height":900}}'>
${js}</script>
</body>
</html>
`);
  const tpl = body.replace(/<sc-for /g, '<template data-for ').replace(/<\/sc-for>/g, '</template>').replace(/<sc-if /g, '<template data-if ').replace(/<\/sc-if>/g, '</template>').replace(/\.dc\.html/g, '.html');
  fs.writeFileSync(`preview/${o}.html`, `<!doctype html><html lang="zh-Hant"><head><meta charset="utf-8"><title>ModBeak ${title}</title>${font}<style>${c}</style></head><body><div id="app"></div><script>${mini}\n${js}\nconst SRC=${JSON.stringify(tpl).replace(/<\//g, '<\\/')};\n${rt}</script></body></html>`);
}
const boards = {}, pos = [[0, 0], [1520, 0], [0, 1020], [1520, 1020], [0, 2040]];
B.forEach(([o, , , title], i) => boards[o + '.dc.html'] = { x: pos[i][0], y: pos[i][1], w: 1440, h: 900, title, is_interactive: true });
fs.writeFileSync('project/canvas.json', JSON.stringify({ v: 3, createdOnFiles: { v: 1, at: new Date().toISOString() }, title: 'ModBeak 2 UI 示意圖', launch: { view: 'canvas' }, pages: [], boards, order: Object.keys(boards), notes: {}, designSystems: [] }));
