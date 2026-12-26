import { test } from 'node:test';
import assert from 'node:assert/strict';
import { receipt, totals } from './receipts.mjs';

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
