"""Exercise the installed gateway against the mock's PNG-only backend."""
from PIL import Image
import base64,io

def check_claude_images(t):
    base='http://127.0.0.1:8090/v1/messages?beta=true'
    headers={'x-api-key':t.locator('#key').input_value(),'anthropic-version':'2023-06-01'}
    for fmt in ('JPEG','WEBP'):
        data=io.BytesIO()
        Image.new('RGB',(320,180),'blue').save(data,fmt)
        block={'type':'image','source':{'type':'base64','media_type':'image/'+fmt.lower(),'data':base64.b64encode(data.getvalue()).decode()}}
        for part in [block,{'type':'tool_result','tool_use_id':'id','content':[block]}]:
            response=t.request.post(base,headers=headers,data={'model':'glimmer-uncensored','max_tokens':40,'stream':True,'messages':[{'role':'user','content':[part]}]})
            assert response.ok and 'Images 1' in response.text(),response.status
    print('Claude JPEG/WebP direct and tool_result PASS',flush=True)
    older={'type':'tool_result','tool_use_id':'prior','content':[block]*12}
    current={'role':'user','content':[block]*10}
    body={'model':'glimmer-uncensored','max_tokens':40,'stream':True,'messages':[
        {'role':'user','content':[older]}, {'role':'assistant','content':'ok'},current]}
    response=t.request.post(base,headers=headers,data=body)
    assert response.ok and 'Images 16' in response.text(),response.status
    assert response.headers.get('x-tf-history-images-omitted')=='6'
    current['content']=[block]*17
    response=t.request.post(base,headers=headers,data=body)
    assert response.status==400 and 'maximum 16' in response.text()
    print('Claude 22 -> 16 with tool history, current 17 refusal PASS',flush=True)
