"""Run from work/engine, with the same flags used after zig build in build.sh.
Separate Zig's IR emission and clang code generation to reduce peak RAM.
"""
import subprocess as sp
import sys, os, shlex, pathlib, signal
P=pathlib.Path
def run(*args):
    print(" ".join(map(str,args)),flush=True)
    sp.run(args,check=True)
p=sp.Popen(["zig","build","--verbose",*sys.argv[1:]],start_new_session=True,stdout=sp.PIPE,stderr=sp.STDOUT,text=True)
args=None
try:
    for line in p.stdout:
        if ' build-exe ' in line and line.startswith('info(verbose): '):
            a=shlex.split(line[15:])[2:]
            if len(a)==1 and a[0].startswith('@'):
                a=shlex.split(P(a[0][1:]).read_text())
            if 'tensorfold-native' in a and '--listen=-' in a:
                args=[x for x in a if x!='--listen=-']
                break
        print(line,end='',flush=True)
finally:
    if p.poll() is None:
        os.killpg(p.pid,signal.SIGTERM)
    p.wait()
if args is None:
    if p.returncode==0 and P('zig-out/native/bin/tensorfold-native').exists():sys.exit(0)
    raise SystemExit('Zig command not found, verify Zig version and source paths')
P('split.args').write_text(' '.join('"'+x.replace('\\','\\\\').replace('"','\\"')+'"' for x in args))
bc=P('tf-gx10.bc')
bc.unlink(missing_ok=True)
result=sp.run(['zig','build-exe','@split.args','-fllvm','-fno-libllvm','-fno-emit-bin','-femit-llvm-bc='+str(bc),'-j1'],stderr=sp.PIPE,text=True)
# In Zig 0.17.0 this invocation writes the complete bitcode before declining native codegen.
if result.returncode and result.stderr.strip()!='error: emitting without libllvm not implemented':
    raise SystemExit(result.stderr)
with bc.open('rb') as f:
    if f.read(4)!=b'BC\xc0\xde':raise SystemExit('not LLVM bitcode')
from concurrent.futures import ThreadPoolExecutor
import tempfile
P('zig-out/native/bin').mkdir(parents=True,exist_ok=True)
with tempfile.TemporaryDirectory(dir='.') as tmp:
    run('llvm-split-22','-j','16','-o',tmp+'/p',bc)
    def compile_one(i):
        part=f'{tmp}/p{i}.bc'
        P(f'{tmp}/p{i}').rename(part)
        run('zig','cc','-target','aarch64-linux-gnu.2.39','-O1','-c',part,'-o',part+'.o')
        return part+'.o'
    with ThreadPoolExecutor(max_workers=int(os.getenv('JOBS','5'))) as pool:
        objs=list(pool.map(compile_one,range(16)))
    run('zig','build-exe','-target','aarch64-linux-gnu.2.39','-O','ReleaseFast','-fstrip','-lc',*sorted(objs),'-femit-bin=zig-out/native/bin/tensorfold-native')
