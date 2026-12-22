import test from 'node:test';
import assert from 'node:assert/strict';
import { studioRequest, estimateRange, safeFlow, validateFlow, answer } from '../src/studio.js';
test('estimate uses configured price range; unknown never looks free',()=>{
 const a={rungs:[{coordinates:[{priced:true,price:{input:1,output:2}},{priced:true,price:{input:3,output:4}}]}]};
 assert.deepEqual(estimateRange(a,1000000,500000),{min:2,max:5});
 assert.equal(estimateRange({rungs:[{coordinates:[{priced:false}]}]},1000,1000),null);
 assert.equal(estimateRange(a,-1,10),null);
});
test('workflow validates bounds and exports only safe fields',()=>{
 const s={model:'nabu-fast',instruction:'Summarize',secret:'not exported'};
 assert.equal(validateFlow([s]),true);
 assert.equal(validateFlow(Array(6).fill(s)),false);
 assert.throws(()=>safeFlow({steps:[{model:'',instruction:'x'}]}));
 assert.deepEqual(safeFlow({name:'Example',steps:[s],secret:'not exported'}),{name:'Example',steps:[{model:'nabu-fast',instruction:'Summarize'}]});
});
test('request keeps key at same-origin fixed endpoints, returns actual metering',async()=>{
 const original=globalThis.fetch;
 try {
  let seen;
  globalThis.fetch=async (path,options)=>{seen={path,options};return new Response(JSON.stringify({choices:[{message:{content:'Example'}}],usage:{total_tokens:14}}),{status:200,headers:{'X-Nabu-Cost-USD':'0.004','X-Nabu-Provider':'test','X-Nabu-Model':'model'}})};
  const r=await studioRequest('unit-test-key','/v1/chat/completions',{body:{model:'nabu-fast'}});
  assert.equal(answer(r),'Example');assert.equal(r.cost,.004);assert.equal(r.tokens,14);assert.equal(r.provider,'test');
  assert.equal(seen.options.redirect,'error');assert.equal(seen.options.credentials,'omit');
  assert.equal(seen.options.headers.Authorization,'Bearer unit-test-key');
  await assert.rejects(()=>studioRequest('unit-test-key','https://example.test/steal'));
  await assert.rejects(()=>studioRequest('unit-test-key','/api/admins'));
 }finally{globalThis.fetch=original}
});

test('Studio existing project uses same-origin session and never a bearer secret',async()=>{
 const old=globalThis.fetch;
 try {
  let seen;
  globalThis.fetch=async (path,options)=>{seen={path,options};return new Response(JSON.stringify({data:[]}),{status:200})};
  await studioRequest({project:'My project / example'},'/v1/models');
  assert.equal(seen.path,'/api/studio/gateway/v1/models');
  assert.equal(seen.options.credentials,'same-origin');
  assert.equal(seen.options.headers['X-Nabu-Studio-Project'],encodeURIComponent('My project / example'));
  assert.equal(seen.options.headers.Authorization,undefined);
  await assert.rejects(()=>studioRequest({project:'My project'},'/api/admins'));
 }finally{globalThis.fetch=old}
});
