#!/usr/bin/env python3
import sys,http.server,json
d=k=0
class Engine(http.server.BaseHTTPRequestHandler):
 def do_GET(self):
  self.send_response(200);self.end_headers()
  if self.path=='/metrics':
   self.wfile.write(f'tensorfold:mtp_drafted_total {d}\ntensorfold:mtp_accepted_total {k}\n'.encode())
  else:self.wfile.write(b'{"data":[]}')
 def do_POST(self):
  global d,k
  o=json.loads(self.rfile.read(int(self.headers.get('Content-Length'))))
  flash='--drafter' in sys.argv and o.get('draft',True)
  a,b=(8,6) if flash else (0,0)
  d+=a;k+=b
  self.send_response(200);self.send_header('Content-Type','text/event-stream');self.end_headers()
  for chunk in [{'choices':[{'delta':{'content':'Test OK'}}]},{'choices':[],'usage':{'completion_tokens':8},'speculative':{'drafted':a,'accepted':b,'rounds':2}}]:
   self.wfile.write(('data: '+json.dumps(chunk)+'\n\n').encode())
  self.wfile.write(b'data: [DONE]\n\n')
http.server.HTTPServer(('127.0.0.1',int(sys.argv[sys.argv.index('--port')+1])),Engine).serve_forever()
