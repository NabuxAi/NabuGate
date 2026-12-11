from playwright.sync_api import sync_playwright
import subprocess,time,json,base64,os
p=subprocess.Popen(['npm','run','preview','--','--host','127.0.0.1','--port','4203','--strictPort'],cwd='web',stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
def pdf_sample():
    objs=[b'<< /Type /Catalog /Pages 2 0 R >>',b'<< /Type /Pages /Count 1 /Kids [3 0 R] >>',b'<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 200] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>',b'<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>']
    stream=b'BT /F1 18 Tf 20 100 Td (Studio PDF Test) Tj ET'
    objs.append(b'<< /Length '+str(len(stream)).encode()+b' >>\nstream\n'+stream+b'\nendstream')
    out=b'%PDF-1.4\n';offsets=[0]
    for i,obj in enumerate(objs,1):
        offsets.append(len(out));out+=str(i).encode()+b' 0 obj\n'+obj+b'\nendobj\n'
    start=len(out);out+=b'xref\n0 6\n0000000000 65535 f \n'+b''.join(f'{x:010d} 00000 n \n'.encode() for x in offsets[1:])+b'trailer\n<< /Size 6 /Root 1 0 R >>\nstartxref\n'+str(start).encode()+b'\n%%EOF'
    return out
def assert_fit(page,w):
    r=page.evaluate("() => ({width:innerWidth,scroll:document.documentElement.scrollWidth,errors:document.querySelectorAll('.error-boundary').length})")
    assert r['scroll']<=w+1 and not r['errors'],r
try:
 time.sleep(1)
 with sync_playwright() as pw:
  browser=pw.chromium.launch(headless=True, **({'executable_path':os.environ['CHROME_EXECUTABLE']} if os.environ.get('CHROME_EXECUTABLE') else {}))
  for w,h,lang in [(390,844,'en'),(320,568,'fa'),(768,1024,'ar'),(1280,800,'en')]:
   ctx=browser.new_context(viewport={'width':w,'height':h},locale=lang)
   page=ctx.new_page();page.set_default_timeout(30000);errors=[];calls=[];teams=[];listings=[]
   projects=[{'name':'test-project','workspace':'Research','team_id':'','prefix':'ng-test','disabled':False,'day_usd':.5,'month_usd':2,'daily_budget_usd':3,'monthly_budget_usd':10,'tracked_since':'2026-12-10'}]
   def mock(route):
    path=route.request.url.split('127.0.0.1:4203',1)[-1].split('?',1)[0];method=route.request.method
    body=route.request.post_data_json if method in ('POST','PUT') and 'application/json' in route.request.headers.get('content-type','') and route.request.post_data else {}
    data={}
    hdr={}
    project=''
    if path.startswith('/api/studio/gateway/'):
     from urllib.parse import unquote
     project=unquote(route.request.headers.get('x-nabu-studio-project',''))
     assert project in [x['name'] for x in projects],project
     assert 'authorization' not in route.request.headers
     path=path.removeprefix('/api/studio/gateway')
    if path=='/api/status':data={'authenticated':True,'is_admin':False,'payments_enabled':True}
    elif path=='/api/me':data={'email':'owner@example.test','balance':15}
    elif path=='/api/aliases':data={'aliases':[{'alias':m,'kind':'models' if m!='nabu-transcribe' else 'transcription','rungs':[{'coordinates':[{'priced':True,'price':{'input':1,'output':2}}]}]} for m in ['nabu-fast','nabu-smart','nabu-ocr-fa','nabu-transcribe']]}
    elif path=='/v1/models':data={'data':[{'id':m} for m in ['nabu-fast','nabu-smart','nabu-ocr-fa','nabu-transcribe']]}
    elif path=='/v1/health':data={'project':project or 'test-project','status':'ok','agents':['test-agent'],'flows':['test-flow'],'aliases':[{'id':m,'kind':'chat' if m!='nabu-transcribe' else 'transcription','live_targets':1,'configured_targets':1,'providers':['test'],'warnings':[]} for m in ['nabu-fast','nabu-smart','nabu-ocr-fa','nabu-transcribe']]}
    elif path=='/v1/templates':data={'data':[{'name':'summary','title':{'en':'Summary','fa':'خلاصه'},'description':{'en':'Summarize'},'model':'nabu-fast','variables':[{'name':'text','label':{'en':'Text'},'required':True}]}]}
    elif path=='/v1/skills':data={'data':[{'name':'structured','title':{'en':'Structured'},'description':{'en':'JSON output'}}]}
    elif path=='/v1/chat/completions' or path.startswith('/v1/templates/'):
     if not project:assert route.request.headers.get('authorization')=='Bearer ng-test-studio'
     calls.append(path);data={'choices':[{'message':{'content':'Mock answer'}}],'usage':{'total_tokens':12},'provider':'test','upstream_model':'model'};hdr={'X-Nabu-Cost-USD':'0.002','X-Nabu-Provider':'test','X-Nabu-Model':'model'}
    elif path=='/v1/audio/transcriptions':
     calls.append(path);data={'text':'Mock transcription'}
    elif path=='/api/tokens' and method=='POST':
     assert body['name']=='Studio inline QA' and body['allow']==['nabu-*'] and body['rate_limit']==60
     projects.append(dict(projects[0],name=body['name'],prefix='ng-new',team_id='',disabled=False))
     data={'token':{'name':body['name']},'secret':'ng-inline-test-only'}
    elif path=='/api/studio/projects':
     data={'projects':projects}
    elif path=='/api/studio/projects/test-project' and method=='PUT':
     projects[0].update(body);data={'projects':projects}
    elif path=='/api/studio/teams':
     if method=='POST':teams.append({'id':'team-demo','name':body['name'],'owner':'owner@example.test','role':'owner','status':'active','members':[],'projects':0,'day_usd':0,'month_usd':0})
     data={'teams':teams}
    elif path=='/api/studio/teams/team-demo/invite':
     teams[0]['members'].append({'email':body['email'],'role':body['role'],'status':'invited'});data={'teams':teams}
    elif path=='/api/studio/projects/test-project/team':
     projects[0]['team_id']=body['team_id'];data={'projects':projects}
    elif path=='/api/studio/catalog':
     if method=='POST':listings.append(dict(body,id='listing-1',status='pending',mine=True))
     data={'listings':listings}
    route.fulfill(status=200,content_type='application/json',body=json.dumps(data),headers=hdr)
   page.route('**/api/**',mock);page.route('**/v1/**',mock)
   page.route('**/healthz',lambda r:r.fulfill(status=200,body='{"status":"ok"}'))
   page.on('pageerror',lambda e:errors.append(str(e)))
   page.add_init_script("localStorage.setItem('nabugate_lang',"+json.dumps(lang)+");localStorage.setItem('nabugate_onboarding_done','true')")
   page.goto('http://127.0.0.1:4203/panel/studio',wait_until='commit',timeout=60000)
   page.locator('.studio-tabs').wait_for(timeout=15000)
   page.wait_for_timeout(500)
   assert page.locator('html').get_attribute('dir')==('ltr' if lang=='en' else 'rtl')
   for i in range(6):
    page.locator('.studio-tabs button').nth(i).click();page.wait_for_timeout(150);assert_fit(page,w)
   page.locator('.studio-tabs button').nth(0).click()
   picker=page.locator('select.studio-key')
   picker.wait_for()
   page.wait_for_function("document.querySelector('select.studio-key').value === 'test-project'")
   page.locator('form.studio-actions button.btn-primary').first.click()
   page.locator('select.studio-model').first.wait_for()
   page.wait_for_function("document.querySelector('select.studio-model').options.length>1")
   page.locator('select.studio-model').nth(1).select_option('nabu-smart')
   page.locator('textarea').first.fill('Test prompt')
   page.locator('form.studio-form button.btn-primary').first.click()
   page.wait_for_function("document.querySelectorAll('.studio-result').length===2")
   assert len([p for p in calls if p=='/v1/chat/completions'])==2
   assert page.locator('.studio-result').first.inner_text().find('Mock answer')>=0
   assert 'ng-test-studio' not in page.evaluate("JSON.stringify(localStorage)+JSON.stringify(sessionStorage)")
   if lang=='en':
    page.locator('.studio-tabs button').nth(3).click()
    page.get_by_label('Input',exact=True).fill('Workflow text')
    page.get_by_label('Step instructions',exact=True).fill('Summarize')
    page.get_by_role('button',name='Run',exact=True).click()
    page.locator('.studio-result').first.wait_for(timeout=15000)
    page.locator('.studio-tabs button').nth(4).click()
    page.get_by_role('button',name='PDF local text',exact=True).click()
    page.locator('input[type=file]').set_input_files({'name':'sample.pdf','mimeType':'application/pdf','buffer':pdf_sample()})
    page.get_by_role('button',name='Run',exact=True).click()
    page.locator('.studio-output').wait_for(timeout=15000)
    assert 'Studio PDF Test' in page.locator('.studio-output').inner_text(),page.locator('.studio-output').inner_text()
    page.get_by_role('button',name='Image OCR',exact=True).click()
    page.locator('input[type=file]').set_input_files({'name':'sample.png','mimeType':'image/png','buffer':base64.b64decode('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+aHOkAAAAASUVORK5CYII=')})
    page.get_by_role('button',name='Run',exact=True).click()
    page.locator('.studio-output').wait_for(timeout=15000)
    assert 'Mock answer' in page.locator('.studio-output').inner_text()
    page.locator('.studio-tabs button').nth(1).click()
    page.get_by_label('Workspace group',exact=True).fill('Engineering')
    page.get_by_label('Daily threshold (USD)',exact=True).fill('4')
    page.get_by_role('button',name='Save',exact=True).first.click()
    page.wait_for_function("document.querySelector('.banner-ok') !== null")
    assert projects[0]['daily_budget_usd']==4
    page.get_by_label('Workspace name',exact=True).fill('Team QA')
    page.get_by_role('button',name='Create workspace',exact=True).click()
    page.get_by_text('Team QA',exact=True).first.wait_for()
    page.get_by_label('Account email',exact=True).fill('member@example.test')
    page.get_by_label('Role',exact=True).select_option('contributor')
    page.get_by_role('button',name='Invite member',exact=True).click()
    page.get_by_text('member@example.test',exact=True).wait_for()
    page.get_by_label('Assign project test-project',exact=True).select_option('team-demo')
    page.get_by_role('button',name='Save',exact=True).last.click()
    page.wait_for_timeout(200)
    assert projects[0]['team_id']=='team-demo'
    page.locator('.studio-tabs button').nth(5).click()
    page.get_by_label('Title',exact=True).fill('Community QA')
    page.get_by_label('Description',exact=True).fill('Example')
    page.get_by_label('Model',exact=True).select_option('nabu-fast')
    page.get_by_label('Reusable prompt',exact=True).fill('Summarize')
    page.get_by_role('button',name='Submit for review',exact=True).click()
    page.get_by_text('Community QA',exact=True).wait_for()
    assert listings[0]['status']=='pending'
    page.get_by_role('button',name='Switch key',exact=True).click()
    page.get_by_role('button',name='Create a new key',exact=True).click()
    page.get_by_label('Project name',exact=True).fill('Studio inline QA')
    page.get_by_role('button',name='Create & connect',exact=True).click()
    page.get_by_label('New API key — copy if you need it outside Studio',exact=True).wait_for()
    assert page.get_by_label('New API key — copy if you need it outside Studio',exact=True).input_value()=='ng-inline-test-only'
    page.get_by_role('button',name='Switch key',exact=True).wait_for()
    assert page.get_by_text('Key connected · Studio inline QA',exact=True).is_visible()
    page.get_by_role('button',name='Done',exact=True).click()
    assert page.get_by_label('New API key — copy if you need it outside Studio',exact=True).count()==0
    assert 'ng-inline-test-only' not in page.evaluate("JSON.stringify(localStorage)+JSON.stringify(sessionStorage)")
    page.get_by_role('button',name='Switch key',exact=True).click()
    page.get_by_role('button',name='Enter a key manually',exact=True).click()
    page.locator('input.studio-key[type=password]').fill('ng-test-studio')
    page.locator('form.studio-actions button.btn-primary').first.click()
    page.get_by_role('button',name='Switch key',exact=True).wait_for()
    assert 'ng-test-studio' not in page.evaluate("JSON.stringify(localStorage)+JSON.stringify(sessionStorage)")

   assert_fit(page,w);assert not errors,errors
   print(w,h,lang,'studio tabs + key + comparison',('workflow/PDF/OCR/budget/team/catalog' if lang=='en' else ''),'OK',flush=True)
   ctx.close()
  browser.close()
finally:
 p.terminate()
