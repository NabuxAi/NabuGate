// Offline catalog builder. It never translates customer data: the input is
// static English UI copy extracted from checked-in source code.
// Run with --extract or --check for free; generation requires an explicitly
// configured OpenAI-compatible translation service and explicit language list.
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { parse } from '@babel/parser';
import { LANGS, BUILTIN } from '../src/i18n/languages.js';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const catalogDir = path.join(root, 'src/i18n/catalogs');
const strings = new Set();
const native = {fa: {}, ar: {}};
const scopes = new Map();
let currentFile = "";
const args = process.argv.slice(2);
const scope = args.find(a => a.startsWith('--scope='))?.slice(8);
const eligible = s => /[A-Za-z]/.test(s) && s.trim() && !/^\/(?:[^\s{}]+\/)*[^\s{}]+\.(?:jpg|png|webp|svg|mp4|webm|json|js|css|woff2?)$/i.test(s);
const vars = s => (s.match(/\{\w+\}/g) || []).sort().join('|');
const add = s => {
  if (typeof s === 'string' && eligible(s)) {
    strings.add(s);
    if (!scopes.has(s)) scopes.set(s, new Set());
    scopes.get(s).add(currentFile);
  }
};
function collect(value) {
  if (!value) return;
  if (value.type === 'StringLiteral') add(value.value);
  else if (value.type === 'TemplateLiteral' && !value.expressions.length) add(value.quasis[0]?.value.cooked);
  else if (value.type === 'ObjectExpression') value.properties.forEach(p => collect(p.value));
  else if (value.type === 'ArrayExpression') value.elements.forEach(collect);
}
function visit(node) {
  if (!node || typeof node !== 'object') return;
  if (Array.isArray(node)) { node.forEach(visit); return; }
  if (node.type === 'ObjectExpression') {
    const prop = name => node.properties.find(p => (p.key?.name || p.key?.value) === name);
    if (prop('en') && (prop('fa') || prop('ar'))) {
      collect(prop('en').value);
      const read = n => n?.type === 'StringLiteral' ? n.value : n?.type === 'TemplateLiteral' && !n.expressions.length ? n.quasis[0]?.value.cooked : undefined;
      function match(en, local, lang) {
        const a=read(en), b=read(local);
        if (typeof a==='string' && eligible(a) && typeof b==='string' && b.trim() && vars(a)===vars(b)) {
          native[lang][a] ??= b; return;
        }
        if (en?.type==='ObjectExpression' && local?.type==='ObjectExpression') {
          const key=p=>p.key?.name || p.key?.value;
          for (const p of en.properties) {
            const other=local.properties.find(q=>key(q)===key(p));
            if (other) match(p.value,other.value,lang);
          }
        }
        if(en?.type==='ArrayExpression' && local?.type==='ArrayExpression')
          en.elements.forEach((v,i)=>match(v,local.elements[i],lang));
      }
      for (const lang of ['fa','ar']) match(prop('en').value,prop(lang)?.value,lang);
    }
  }
  if (node.type === 'CallExpression' && node.callee?.name === 'lt' && node.arguments[0]?.type === 'StringLiteral') add(node.arguments[0].value);
  for (const [k,v] of Object.entries(node)) {
    if (!['loc','start','end','leadingComments','trailingComments','innerComments','extra'].includes(k) && typeof v === 'object') visit(v);
  }
}
function walk(dir) {
  for (const item of fs.readdirSync(dir,{withFileTypes:true})) {
    const file = path.join(dir,item.name);
    if (item.isDirectory()) walk(file);
    else if (/\.(jsx|js)$/.test(item.name)) { currentFile=path.relative(path.join(root,'src'),file); visit(parse(fs.readFileSync(file,'utf8'), {sourceType:'module',plugins:['jsx']})); }
  }
}
if (scope === 'plans') {
  for (const rel of ['views/Plans.jsx','components/PaymentNotices.jsx','i18n/planText.js','nav.js']) { currentFile=rel; visit(parse(fs.readFileSync(path.join(root,'src',rel),'utf8'),{sourceType:'module',plugins:['jsx']})); }
} else walk(path.join(root,'src'));
const source = [...strings].sort();
const readPack = code => {
  const file = path.join(catalogDir,code+'.json');
  return fs.existsSync(file) ? JSON.parse(fs.readFileSync(file,'utf8')) : {};
};
const good = (a,b) => typeof b === 'string' && !!b.trim() && vars(a) === vars(b);
if (args.includes('--manifest')) {
  const sources=source.map(text=>({text,files:[...(scopes.get(text)||[])].sort()}));
  const coverage=Object.fromEntries(Object.keys(LANGS).map(lang=>{const pack=readPack(lang);return [lang,source.filter(text=>lang==='en'||good(text,native[lang]?.[text])||good(text,pack[text])).length];}));
  const file=path.join(root,'public/i18n/catalog.json');
  fs.mkdirSync(path.dirname(file),{recursive:true});
  fs.writeFileSync(file,JSON.stringify({languages:Object.keys(LANGS),sources,native,coverage})+'\n');
  // Keep the runtime status aligned with audited static catalog coverage.
  const complete = Object.keys(coverage).filter(code => coverage[code] === source.length);
  fs.writeFileSync(path.join(root,'src/i18n/coverage.generated.json'),JSON.stringify({total:source.length,complete})+'\n');
  console.log('Catalog manifest:',source.length,'strings,',Object.keys(LANGS).length,'languages');
  process.exit(0);
}
if (args.includes('--extract')) {
  console.log(JSON.stringify(source,null,2));
  process.exit(0);
}
if (args.includes('--check')) {
  let count = 0;
  for (const code of Object.keys(LANGS)) {
    const pack = readPack(code);
    if (!Object.keys(pack).length) continue;
    for (const [a,b] of Object.entries(pack)) if (!good(a,b)) throw new Error('Invalid placeholders: '+code+': '+a);
    const n = source.filter(s => good(s,pack[s])).length;
    const combined = source.filter(s => good(s,pack[s]) || good(s,native[code]?.[s])).length;
    console.log(code+': '+combined+'/'+source.length+' static source strings (pack: '+n+')');
    count++;
  }
  console.log('Validated '+count+' offline packs; '+source.length+' extracted strings.');
  process.exit(0);
}
const option = name => args.find(s => s.startsWith(name+'='))?.slice(name.length+1);
const requested = option('--languages')?.split(',') || [];
const languages = args.includes('--all') ? Object.keys(LANGS).filter(c=>!BUILTIN.includes(c)) : [...new Set(requested)];
if (!languages.length || languages.some(c => !Object.hasOwn(LANGS,c))) throw new Error('Use --languages=fr,es or --all explicitly; --extract/--check do not contact a service.');
const base = process.env.NABU_TRANSLATION_BASE_URL;
const key = process.env.NABU_TRANSLATION_API_KEY;
const model = process.env.NABU_TRANSLATION_MODEL;
if (!base || !key || !model) throw new Error('Configure NABU_TRANSLATION_BASE_URL, NABU_TRANSLATION_API_KEY and NABU_TRANSLATION_MODEL in the environment. No requests were sent.');
const cap = Number(option('--max-batches') || 20);
if (!Number.isInteger(cap) || cap < 1 || cap > 10000) throw new Error('Invalid --max-batches.');
let batches = 0;
fs.mkdirSync(catalogDir,{recursive:true});
function save(code, pack) {
  const file = path.join(catalogDir,code+'.json');
  fs.writeFileSync(file+'.tmp',JSON.stringify(pack,null,2)+'\n');
  fs.renameSync(file+'.tmp',file);
}
for (const code of languages) {
  const pack = readPack(code);
  const missing = source.filter(s => !good(s,pack[s]));
  for (let i=0;i<missing.length;i+=25) {
    if (batches >= cap) { console.log('Batch cap reached; validated translations saved. Resume with the same command.'); process.exit(0); }
    const batch = missing.slice(i,i+25);
    const prompt = 'Translate the following static software interface strings from English to '+LANGS[code].name+' (ISO '+code+'). Return ONLY a JSON array of strings of identical length and order. Preserve every {placeholder}, brand name, API identifier, URL, and technical code exactly. Do not add explanation. Input: '+JSON.stringify(batch);
    batches++;
    const response = await fetch(base.replace(/\/$/,'')+'/chat/completions',{
      method:'POST', headers:{'Content-Type':'application/json',Authorization:'Bearer '+key},
      body:JSON.stringify({model,messages:[{role:'user',content:prompt}],temperature:0.1,max_tokens:4096}),
      signal:AbortSignal.timeout(120000),
    });
    if (!response.ok) throw new Error('Translation request failed: HTTP '+response.status+'; no response details or credentials logged.');
    const data = await response.json();
    const text = data.choices?.[0]?.message?.content;
    const result = JSON.parse(String(text).trim().replace(/^\x60\x60\x60(?:json)?\s*/i,'').replace(/\s*\x60\x60\x60$/,''));
    if (!Array.isArray(result) || result.length !== batch.length || result.some((v,j)=>!good(batch[j],v))) throw new Error('Invalid translation batch for '+code+'; previous batches retained.');
    batch.forEach((s,j)=>{pack[s]=result[j]});
    save(code,pack);
    console.log(code+': '+source.filter(s=>good(s,pack[s])).length+'/'+source.length);
  }
}
