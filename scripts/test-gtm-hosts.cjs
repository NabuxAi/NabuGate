const assert=require('node:assert/strict');const vm=require('node:vm');
const {readFileSync}=require('node:fs');const path=require('node:path');
const cfg={"mapping": {"gate.nabuxai.ir": "GTM-PXRVNCF4", "nabugate.ir": "GTM-KVFQSWXP"}, "files": {"web/index.html": "html"}};
for(const [file,kind] of Object.entries(cfg.files)){
  let source=readFileSync(path.join(__dirname,'..',file),'utf8');
  let js;
  if(kind.startsWith('jsx')){
    const line=source.split('\n').find(x=>x.includes('dangerouslySetInnerHTML')&&x.includes('nabux-gtm:start'));
    assert.ok(line,file);const match=line.match(/__html:\s*("(?:\\.|[^"\\])*")/);
    assert.ok(match,file);js=JSON.parse(match[1]);
  }else{
    const start=source.indexOf('/* nabux-gtm:start */'),end=source.indexOf('/* nabux-gtm:end */');
    assert.ok(start>=0&&end>start,file);js=source.slice(start,end+'/* nabux-gtm:end */'.length);
  }
  function execute(host,pathname='/',search='',hash=''){
    const appended=[];const w={location:{hostname:host,pathname,search,hash}};
    const d={createElement:()=>({}),head:{appendChild:t=>appended.push(t)}};
    const ctx={window:w,document:d};vm.runInNewContext(js,ctx);vm.runInNewContext(js,ctx);
    return {w,appended};
  }
  for(const [host,id] of Object.entries(cfg.mapping)){
    const {w,appended}=execute(host);assert.equal(appended.length,1,file+' '+host);
    assert.equal(appended[0].src,'https://www.googletagmanager.com/gtm.js?id='+id);
    assert.equal(w.dataLayer.length,1);assert.equal(w.dataLayer[0].event,'gtm.js');
    assert.equal(execute(host,'/oauth/callback').appended.length,0);
    assert.equal(execute(host,'/','?access_token=test').appended.length,0);
  }
  assert.equal(execute('unrelated.example').appended.length,0);
  assert.equal(execute('constructor').appended.length,0);
}
console.log('GTM routing, duplicate prevention and sensitive URL guards PASS');
