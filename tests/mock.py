#!/usr/bin/env python3
"""CPU protocol fixture. No model inference or fabricated performance claims."""
import base64, http.server, io, json, sys
from PIL import Image

vision = '--vision' in sys.argv
if vision:
    assert sys.argv[sys.argv.index('--vision-max-images') + 1] == '16'
    assert 256<=int(sys.argv[sys.argv.index('--vision-image-tokens')+1])<=4096
    assert sys.argv[sys.argv.index('--vision-image-share')+1]=='request'
drafted = accepted = 0

def decode(part):
    if part['type'] == 'image':
        source = part['source']
        assert source['type'] == 'base64' and source['media_type'] == 'image/png'
        data = source['data']
    else:
        prefix, data = part['image_url']['url'].split(',', 1)
        assert prefix in ('data:image/png;base64', 'data:image/jpeg;base64')
    return Image.open(io.BytesIO(base64.b64decode(data,validate=True))).convert('RGB')

class Engine(http.server.BaseHTTPRequestHandler):
    def reply(self, obj):
        self.send_response(200)
        self.send_header('Content-Type','application/json')
        self.end_headers()
        self.wfile.write(json.dumps(obj).encode())

    def do_GET(self):
        if self.path == '/metrics':
            self.send_response(200)
            self.end_headers()
            self.wfile.write(f'tensorfold:mtp_drafted_total {drafted}\ntensorfold:mtp_accepted_total {accepted}\n'.encode())
        else:
            limits = {'max_images_per_request':16 if vision else None}
            self.reply({'data':[{'id':sys.argv[sys.argv.index('--name')+1], 'capabilities':{'limits':limits}}]})

    def do_POST(self):
        global drafted, accepted
        o = json.loads(self.rfile.read(int(self.headers['Content-Length'])))
        flash = '--drafter' in sys.argv and o.get('draft',True)
        a,b = (8,6) if flash else (0,0)
        drafted += a
        accepted += b
        stats = {'drafted':a,'accepted':b,'rounds':2}
        parts = [p for m in o['messages'] if isinstance(m['content'],list)
                 for part in m['content'] for p in (part['content'] if part['type']=='tool_result' else [part]) if p['type'] in ('image','image_url')]
        assert not parts or (vision and len(parts)<=16)
        pictures = [decode(p) for p in parts]
        if not o.get('stream'):
            assert len(pictures) in (1,16)
            img = pictures[0]
            palette = {(255,0,0):'RED',(0,0,255):'BLUE',(0,204,0):'GREEN',(255,255,0):'YELLOW'}
            if len(pictures)==1:
                result = ' '.join(palette[img.getpixel((84+168*i,112))] for i in range(4))
            if len(pictures)==16:
                result=' '.join(palette[p.getpixel((112,112))] for p in pictures)
            if self.path == '/v1/messages':
                assert parts[0]['type']=='image' and self.headers['anthropic-version']=='2023-06-01'
                return self.reply({'content':[{'type':'text','text':result}]})
            assert parts[0]['type']=='image_url' and self.path=='/v1/chat/completions'
            return self.reply({'choices':[{'message':{'content':result}}],'speculative':stats,'tensorfold':{'drafts':flash}})
        self.send_response(200)
        self.send_header('Content-Type','text/event-stream')
        self.end_headers()
        text = f'Images {len(pictures)}' if pictures else 'Test OK'
        for chunk in [{'choices':[{'delta':{'content':text}}]},{'choices':[],'usage':{'completion_tokens':8},'speculative':stats}]:
            self.wfile.write(('data: '+json.dumps(chunk)+'\n\n').encode())
        self.wfile.write(b'data: [DONE]\n\n')

http.server.HTTPServer(('127.0.0.1',int(sys.argv[sys.argv.index('--port')+1])),Engine).serve_forever()
