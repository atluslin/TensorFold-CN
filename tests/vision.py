from io import BytesIO
from PIL import Image

def check_vision(t):
    t.wait_for_selector('text=图片理解 · 已加载')
    t.click('#probe')
    t.wait_for_selector('text=视觉与投机共同测试通过')
    report=t.inner_text('#probeReport')
    assert report.count('识别正确')==3 and '接受 6 / 8' in report,report
    print(report,flush=True)
    t.click('#probe16')
    t.wait_for_function("document.querySelector('#probeReport').textContent.includes('16 图联合自检') && document.querySelector('#probeReport').textContent.includes('共同测试通过')")
    report=t.inner_text('#probeReport')
    assert report.count('识别正确')==3 and '接受 6 / 8' in report,report
    print(report,flush=True)
    buf=BytesIO()
    Image.new('RGB',(200,120),'blue').save(buf,'PNG')
    pic={'name':'图.png','mimeType':'image/png','buffer':buf.getvalue()}
    for fmt in ['JPEG','WEBP']:
        sample=BytesIO()
        Image.new("RGB",(300,150),"green").save(sample,fmt)
        t.set_input_files("#files",{"name":"sample."+fmt.lower(),"mimeType":"image/"+fmt.lower(),"buffer":sample.getvalue()})
        t.wait_for_selector("#pictures button")
        assert t.locator("#pictures img").get_attribute("src").startswith("data:image/png")
        t.locator("#pictures button").click()
    t.set_input_files('#files',[pic,pic])
    t.wait_for_selector('#pictures button:nth-child(2)')
    t.locator('#pictures button').first.click()
    for i,mode in enumerate(['paste','drop']):
        t.evaluate("""async mode=>{
          const d=new DataTransfer(),c=document.createElement('canvas');
          const blob=await new Promise(ok=>c.toBlob(ok));
          d.items.add(new File([blob],'capture.png',{type:'image/png'}));
          document.dispatchEvent(mode==='paste'?new ClipboardEvent(mode,{clipboardData:d}):new DragEvent(mode,{dataTransfer:d}));
        }""",mode)
        t.wait_for_selector(f'#pictures button:nth-child({i+2})')
    t.set_input_files('#files',[pic]*14)
    t.wait_for_selector('text=图片数量超限')
    t.fill('#prompt','比较三张图片')
    t.click('#send')
    t.wait_for_selector('text=Images 3')
    t.set_input_files('#files',[pic]*13)
    t.wait_for_selector('#pictures button:nth-child(13)')
    t.click('#send')
    t.wait_for_selector('text=Images 16')
    assert t.is_disabled('#pickImages')
    t.click('#clear')
    t.wait_for_function("!document.querySelector('#pickImages').disabled")
    print("Upload, delete, paste, drop, multi-turn image limit PASS",flush=True)
    # No drafts, conflicting token hashes and a failed protocol must not
    # masquerade as a successful combined probe.
    def no_draft(route):
        data=route.fetch().json()
        data['speculative']={'drafted':0,'accepted':0}
        route.fulfill(json=data)
    t.route('**/probe-openai',no_draft)
    t.click('#probe')
    t.wait_for_selector('text=未证实带图投机')
    t.unroute('**/probe-openai',no_draft)
    def disagree(route):
        data=route.fetch().json()
        data['tensorfold']['token_sha256']='a' if data['tensorfold']['drafts'] else 'b'
        route.fulfill(json=data)
    t.route('**/probe-openai',disagree)
    t.click('#probe')
    t.wait_for_selector('text=输出 token 不一致')
    t.unroute('**/probe-openai',disagree)
    def broken(route):
        route.fulfill(status=400,body='invalid image')
    t.route('**/probe-anthropic',broken)
    t.click('#probe')
    t.wait_for_selector('text=Anthropic Messages · 失败')
    t.wait_for_function("!document.querySelector('#probe').disabled")
    t.unroute('**/probe-anthropic',broken)
    print("Zero drafts, mismatched tokens and API failures PASS",flush=True)
