import assert from 'node:assert/strict';
import fs from 'node:fs';
import vm from 'node:vm';
import { transformSync } from 'esbuild';
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';

const manifest=JSON.parse(fs.readFileSync('public/i18n/catalog.json','utf8'));
const coverage=JSON.parse(fs.readFileSync('src/i18n/coverage.generated.json','utf8'));
const vars=s=>(s.match(/\{\w+\}/g)||[]).sort().join('|');
const packs=Object.fromEntries(['fa','ar','ur'].map(code=>[code,JSON.parse(fs.readFileSync('src/i18n/catalogs/'+code+'.json','utf8'))]));
for (const code of ['fa','ar','ur']) {
 assert.equal(manifest.coverage[code],manifest.sources.length);
 assert.ok(coverage.complete.includes(code));
 for (const {text} of manifest.sources) {
   assert.ok(packs[code][text]?.trim(),code+': '+text);
   assert.equal(vars(packs[code][text]),vars(text),code+': '+text);
 }
}
const runtime=fs.readFileSync('src/i18n/autoTranslate.js','utf8');
const lookup=runtime.slice(runtime.indexOf('function valid('),runtime.indexOf('async function drain()')).replace('export function sourceTranslation','function sourceTranslation');
const sourceTranslation=vm.runInNewContext(lookup+'\nsourceTranslation',{packs,variables:vars,lookupOverride:()=>undefined,cache:new Map(),active:'en'});
for (const code of ['fa','ar','ur']) for (const {text} of manifest.sources) assert.equal(sourceTranslation(text,code),packs[code][text],code+': '+text);
const source=fs.readFileSync('src/i18n/index.jsx','utf8');
const interpolation=source.slice(source.indexOf('function interpolate('),source.indexOf('\n}\n',source.indexOf('function interpolate('))+3);
const lookupDict=source.slice(source.indexOf('export function translate('),source.indexOf('\n}\n',source.indexOf('export function translate('))+3).replace('export function translate','function translate').replace('import.meta.env?.DEV','false');
const js=transformSync(interpolation+'\n'+lookupDict,{loader:'jsx',jsxFactory:'React.createElement'}).code;
const translate=vm.runInNewContext(js+'\ntranslate',{React,Fragment:React.Fragment,sourceTranslation,lookupOverride:()=>undefined});
for (const code of ['fa','ar','ur']) {
 assert.equal(translate({en:{message:'Dashboard'}},code,'message'),packs[code].Dashboard);
 const text='Each request deducts the model’s actual price from your balance. The {balanceHeader} header on every response shows what is left.';
 const html=renderToStaticMarkup(React.createElement(React.Fragment,null,translate({en:{message:text}},code,'message',{balanceHeader:React.createElement('code',{dir:'ltr'},'X-Nabu-Balance-USD')})));
 assert.ok(html.includes('<code dir="ltr">X-Nabu-Balance-USD</code>'));
 assert.ok(!html.includes('{balanceHeader}')&&!html.includes('[object Object]'));
}
console.log('PASS: full Persian, Arabic and Urdu catalog, runtime fallback and rich interpolation ('+manifest.sources.length+' strings per language)');
