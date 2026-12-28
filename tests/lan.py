from playwright.sync_api import sync_playwright
import os,subprocess

def cli(action):
 return subprocess.check_output(["packaging/tf-gx10",action],env=dict(os.environ,HOME=os.environ["TMPHOME"]),text=True).strip()

with sync_playwright() as p:
 b=p.chromium.launch(executable_path=os.getenv("CHROME"),args=["--no-sandbox","--no-proxy-server","--host-resolver-rules=MAP 192.168.5.1 127.0.0.1"])
 t=b.new_page()
 t.set_default_timeout(4000)
 t.on('pageerror',lambda e: print(e))
 t.goto("http://192.168.5.1:8091")
 t.fill("input","bad")
 t.click("button")
 t.wait_for_selector("text=管理密钥错误")
 old=cli("web-key")
 api=cli("key")
 t.fill("input",api)
 t.click("button")
 t.wait_for_selector("text=这是 API 密钥")
 cli("check-web-key")
 cli("reset-web-key")
 cli("check-web-key")
 assert cli("key")==api
 t.fill("input",old)
 t.click("button")
 t.wait_for_selector("text=管理密钥错误")
 t.fill("input",cli("web-key"))
 t.click("button")
 t.wait_for_selector("#logout")
 t.click('nav button:text-is("API 接入")')
 assert t.locator("#anthropic").input_value()=="http://127.0.0.1:8090"
 t.click("#logout")
 t.wait_for_selector("text=登录局域网控制台")
 print("LAN browser PASS")
 b.close()
