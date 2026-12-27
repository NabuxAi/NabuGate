import { test } from 'node:test';
import assert from 'node:assert/strict';
import { receipt, totals, comparisonRows, receiptsCSV } from './receipts.mjs';
import { chatMessages } from './studio.js';

test('retries are included in cost per selected output', () => {
  const a = receipt('one', { cost: 0.25 });
  const b = receipt('two', { cost: 0.5 });
  assert.equal(totals([a,b]).perOutput,null);
  b.useful = true;
  assert.deepEqual(totals([a,b]),{known:0.75,unknown:0,useful:1,perOutput:0.75});
});
test('missing prices are never silently treated as free', () => {
  const a = receipt('one', { cost: 0 });
  a.useful = true;
  assert.equal(totals([a]).perOutput,0);
  for (const cost of [null,undefined,NaN,Infinity,-1]) {
    assert.equal(totals([a,receipt('two',{cost})]).perOutput,null);
  }
});
test('exclude filtered and failed attempts from usable count and omit private content', () => {
  const a = receipt('one',{cost:0,billing:'filtered-no-charge',data:{text:'PRIVATE'}});
  const b = receipt('two',{error:'PRIVATE',key:'PRIVATE'});
  a.useful = b.useful = true;
  assert.equal(totals([a,b]).useful,0);
  assert.equal(totals([a,b]).unknown,1);
  assert.ok(!JSON.stringify([a,b]).includes('PRIVATE'));
});

test('model comparison includes attempts, cancelled unknown charges and successful median only', () => {
  const r = (alias, provider, model, latency, cost, flags = {}, meta = {}) =>
    receipt(alias, { provider, model, ms:latency, cost, ...flags }, meta);
  const a = r('nabu-fast','p1','m1',100,0.1,{}, {run:1,independent:true});
  const b = r('nabu-fast','p2','m1',300,0.3,{}, {run:1,independent:true});
  a.useful = true; b.useful = true;
  const rows=[a,b,r('nabu-fast','p1','m1',1,0,{billing:'filtered-no-charge'}),r('nabu-fast',null,null,2,null,{cancelled:true}),r('nabu-fast',null,null,5,null,{error:'hidden'}),r('nabu-smart','p2','m2',50,0.2)];
  const [fast,smart]=comparisonRows(rows);
  assert.equal(fast.attempts,5);
  assert.equal(fast.completed,2);
  assert.equal(fast.filtered,1);
  assert.equal(fast.errors,1);
  assert.equal(fast.cancelled,1);
  assert.equal(fast.unknown,2);
  assert.equal(fast.perOutput,null);
  assert.equal(fast.medianMs,200);
  assert.equal(fast.measured,2);
  assert.equal(smart.medianMs,50);
  const [independent]=comparisonRows(rows,{independentOnly:true});
  assert.equal(independent.attempts,2);
  assert.equal(independent.perOutput,0.2);
  assert.equal(comparisonRows(rows,{byRoute:true}).length,4);
  const unknown=comparisonRows(rows,{byRoute:true}).find(r=>r.alias==='nabu-fast'&&!r.provider);
  assert.equal(unknown.attempts,2);
  assert.equal(unknown.medianMs,null);
});

test('CSV contains only fixed columns and neutralizes spreadsheet formulas', () => {
  const row=receipt('=SUM(1,2)',{provider:'@evil',model:'normal"quoted',cost:0.02,data:{text:'PRIVATE'}},{run:4,independent:true});
  row.prompt='PRIVATE'; row.key='PRIVATE';
  const csv=receiptsCSV([row]);
  assert.match(csv,/"'=SUM\(1,2\)"/);
  assert.match(csv,/"'@evil"/);
  assert.match(csv,/"normal""quoted"/);
  assert.ok(!csv.includes('PRIVATE'));
  assert.match(csv,/"4","true"/);
});
test('independent comparison sends identical inputs without changing existing histories', () => {
  const historyA=[{role:'assistant',content:'private A'}];
  const historyB=[{role:'assistant',content:'private B'}];
  assert.deepEqual(chatMessages(' sys ',' prompt ',historyA,true),chatMessages(' sys ',' prompt ',historyB,true));
  assert.deepEqual(chatMessages(' sys ',' prompt ',historyA,true),[{role:'system',content:'sys'},{role:'user',content:'prompt'}]);
  assert.equal(chatMessages('', 'prompt',historyA,false)[0].content,'private A');
  assert.equal(historyA.length,1);
  assert.equal(historyB.length,1);
});
