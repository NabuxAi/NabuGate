"""Run against the built frontend with a fake read-only API and temporary Chrome profiles."""
import argparse
import functools
import http.server
import json
import os
import pathlib
import subprocess
import tempfile
import threading
from concurrent.futures import ThreadPoolExecutor
from urllib.parse import urlparse

parser = argparse.ArgumentParser()
parser.add_argument('--chrome', default='/Applications/Google Chrome.app/Contents/MacOS/Google Chrome')
parser.add_argument('--languages', help='Comma-separated locale codes for a focused smoke test')
parser.add_argument('--workers', type=int, default=2)
args = parser.parse_args()
dist = pathlib.Path(__file__).resolve().parent.parent / 'dist'
fixture = {'id':'gateway','name':'کلیدهای گیت‌وی','description':'دسترسی به کلیدهای خود سرور، با هزینهٔ مصرف جدا از اشتراک.','price_usd':9,'days':30,'unlocks_all':True,'unlocks':7,'markup':1.4,'includes_credit_usd':2,'popular':True}
class Handler(http.server.SimpleHTTPRequestHandler):
    def log_message(self, *_): pass
    def json_response(self, value):
        body=json.dumps(value).encode()
        self.send_response(200); self.send_header('Content-Type','application/json'); self.send_header('Content-Length',str(len(body))); self.end_headers(); self.wfile.write(body)
    def do_GET(self):
        u=urlparse(self.path)
        if u.path=='/api/status': return self.json_response({'authenticated':True,'payments_enabled':True,'is_admin':'fixture-admin=1' in self.headers.get('Cookie','')})
        if u.path=='/api/admin/localization/catalog': return self.json_response(json.loads((dist/'i18n/catalog.json').read_text()))
        if u.path.startswith('/api/admin/localization/') or u.path.startswith('/api/public/localization/'): return self.json_response({'translations':{}})
        if u.path=='/api/plans': return self.json_response({'plans':[fixture],'balance':20})
        if u.path=='/healthz': return self.json_response({'status':'ok'})
        if u.path.startswith('/api/'): return self.json_response({'email':'fixture@example.invalid','balance':20})
        if u.path.startswith('/panel/') or u.path.startswith('/admin/') or u.path=='/docs':
            body=(dist/'index.html').read_text().replace('</head>', '<script>Object.defineProperty(globalThis,"Translator",{value:undefined,configurable:true});</script></head>')
            if u.path.startswith('/admin/') and 'admin=1' in u.query:
                body=body.replace('</head>', '<script>document.cookie="fixture-admin=1; path=/";</script></head>')
            if 'switch=ur' in u.query:
                body=body.replace('</body>','<script>let i=setInterval(()=>{let x=document.querySelector("select.language-select");if(x){clearInterval(i);x.value="ur";x.dispatchEvent(new Event("change",{bubbles:true}));}},100);</script></body>')
            b=body.encode()
            self.send_response(200);self.send_header('Content-Type','text/html; charset=utf-8');self.send_header('Content-Length',str(len(b)));self.end_headers();self.wfile.write(b);return
        return super().do_GET()
server=http.server.ThreadingHTTPServer(('127.0.0.1',0),functools.partial(Handler,directory=str(dist)))
threading.Thread(target=server.serve_forever,daemon=True).start()
cases=[
('en','ltr','Gateway keys','?lang=en'),
('fa','rtl','کلیدهای گیت‌وی','?lang=fa'),
('ar','rtl','مفاتيح البوابة','?lang=ar'),
('fr','ltr','Clés de la passerelle','?lang=fr'),
('ur','rtl','گیٹ وے کیز','?lang=ur'),
('ja','ltr','ゲートウェイキー','?lang=ja'),
('ru','ltr','Ключи шлюза','?lang=ru'),
('zh','ltr','网关密钥','?lang=zh'),
('hi','ltr','गेटवे कुंजियाँ','?lang=hi'),
('ko','ltr','게이트웨이 키','?lang=ko'),
('pt','ltr','Chaves do gateway','?lang=pt'),
('it','ltr','Chiavi del gateway','?lang=it'),
('nl','ltr','Gatewaysleutels','?lang=nl'),
('pl','ltr','Klucze bramki','?lang=pl'),
('th','ltr','คีย์เกตเวย์','?lang=th'),
('el','ltr','Κλειδιά πύλης','?lang=el'),
('aa','ltr','Translation unavailable','?lang=aa'),
('ur','rtl','گیٹ وے کیز','?lang=fr&switch=ur'),
]
def run(case):
    lang,direction,expected,query=case
    with tempfile.TemporaryDirectory(prefix='nabugate-i18n-smoke-') as profile:
        cmd=[args.chrome,'--headless','--disable-gpu','--no-first-run','--disable-sync','--disable-background-networking','--disable-default-apps','--no-default-browser-check','--user-data-dir='+profile,'--virtual-time-budget=12000','--dump-dom',f'http://127.0.0.1:{server.server_port}/panel/plans{query}']
        proc=subprocess.run(cmd,capture_output=True,text=True,timeout=60)
        html=proc.stdout
        assert f'lang="{lang}"' in html and f'dir="{direction}"' in html and expected in html and ('9.00' in html or '۹.۰۰' in html), (case,proc.returncode,html[-800:])
        assert 'fixture@example.invalid' in html, 'fake session did not load'
        if lang == 'ur':
            for phrase in ['میرے اکاؤنٹ سے رقم کٹ گئی لیکن بیلنس نہیں بڑھا','رقوم ڈالر میں کیوں ہیں؟','میری کلید 402 کی خرابی واپس کرتی ہے','تمام سسٹمز معمول کے مطابق کام کر رہے ہیں']:
                assert phrase in html, ('Urdu visible text missing',phrase)
            for phrase in ['Money left my account but my balance','Why are amounts in dollars?','My key returns a 402 error','Each request deducts the model']:
                assert phrase not in html, ('Unexpected English fallback',phrase)
            assert 'X-Nabu-Balance-USD' in html and 'X-Nabu-Balance-Warning: low' in html, 'Technical headers must not change'
            assert '[object Object]' not in html and '{balanceHeader}' not in html, 'Rich interpolation failed'
            assert 'جزوی ترجمہ — باقی متن انگریزی میں' not in html, 'Complete Urdu catalog must not be marked partial'

        return f'{query}: {lang}/{direction} PASS'
def admin_case():
    with tempfile.TemporaryDirectory(prefix='nabugate-admin-i18n-') as profile:
        cmd=[args.chrome,'--headless','--disable-gpu','--no-first-run','--disable-sync','--disable-background-networking','--no-default-browser-check','--user-data-dir='+profile,'--virtual-time-budget=12000','--dump-dom',f'http://127.0.0.1:{server.server_port}/admin/localization?lang=en&admin=1']
        result=subprocess.run(cmd,capture_output=True,text=True,timeout=60)
        html=result.stdout
        assert all(label in html for label in ['Manage published translations','Missing strings','Publish changes','Export language JSON','Import JSON',str(len(json.loads((dist/'i18n/catalog.json').read_text())['sources']))]), (result.returncode,html[-1200:])
        print('Admin translation manager PASS',flush=True)
try:
    selected = [c for c in cases if not args.languages or c[0] in args.languages.split(',')]
    with ThreadPoolExecutor(max_workers=args.workers) as executor:
        for result in executor.map(run,selected): print(result,flush=True)
    admin_case()
    for lang,expected in [('ar','البوابة'),('ur','ابتدائی رہنمائی')]:
        if args.languages and lang not in args.languages.split(','): continue
        with tempfile.TemporaryDirectory(prefix='nabugate-docs-i18n-') as profile:
            cmd=[args.chrome,'--headless','--disable-gpu','--no-first-run','--disable-sync','--disable-background-networking','--disable-default-apps','--no-default-browser-check','--user-data-dir='+profile,'--virtual-time-budget=12000','--dump-dom',f'http://127.0.0.1:{server.server_port}/docs?lang={lang}#intro']
            result=subprocess.run(cmd,capture_output=True,text=True,timeout=60)
            html=result.stdout
            assert expected in html and 'NabuGate is an OpenAI-compatible gateway: one URL, one key' not in html and 'dir="rtl"' in html, (lang,result.returncode,html[-800:])
            print(f'Docs {lang} PASS',flush=True)
finally:
    server.shutdown()
