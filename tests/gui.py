from playwright.sync_api import sync_playwright
import time,os
with sync_playwright() as p:
 b=p.chromium.launch(executable_path=os.getenv("CHROME"),args=["--no-sandbox"] if os.getenv("EMU") else [])
 t=b.new_page(viewport={'width':1250,'height':900})
 t.on("pageerror",lambda x: print(x,flush=True))
 t.set_default_timeout(18000)
 t.goto('http://127.0.0.1:8091/')
 t.wait_for_function("document.querySelector('#Model').value.length>0")
 t.screenshot(path="gui.png")
 t.locator('button:text-is("浏览")').first.click()
 t.click('#pick')
 t.click('#check')
 t.wait_for_selector('text=索引与分片文件检查通过')
 t.click('#start')
 t.wait_for_selector('text=运行中')
 u="http://127.0.0.1:8090/v1/models"
 assert t.request.get(u).status==401
 assert t.request.get(u,headers={'Authorization':'Bearer '+t.locator('#key').input_value()}).ok
 assert t.request.post('http://127.0.0.1:8091/config').status==403
 t.click('nav button:text-is("对话测试")')
 t.fill('#prompt','测试');t.click('#send');t.wait_for_selector('text=Test OK')
 t.wait_for_selector("text=本次接受 6 / 8")
 t.wait_for_selector("text=已验证 8")
 t.click("#bench");t.wait_for_selector("text=速度比")
 assert "接受 12 / 16" in t.locator("#result").inner_text()
 t.click('#stop');t.wait_for_selector('text=未运行')
 t.click('nav button:text-is("模型配置")')
 t.uncheck('#Flash');t.fill('#Draft','/nonexistent')
 t.click('#start');t.wait_for_selector('text=运行中')
 assert '--no-drafts' in t.locator('#logs').text_content()
 assert '--drafter ' not in t.locator('#logs').text_content()
 t.click('#stop');t.wait_for_selector('text=未运行')
 t.set_viewport_size({'width':390,'height':840})
 t.click('nav button:text-is("模型配置")')
 print("mobile width",t.evaluate('document.body.scrollWidth'))
 t.fill('#Model','/nonexistent');t.click('#check');t.wait_for_selector('text=主模型目录缺少')
 print("PASS",flush=True);b.close()
