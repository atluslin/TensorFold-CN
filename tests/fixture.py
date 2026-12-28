# Synthetic sparse files for schema tests only. No model weights.
import json,sys,struct,pathlib
root=pathlib.Path(sys.argv[1])/'models'
refs=json.load(open(pathlib.Path(__file__).resolve().parents[1]/'ui/layout.json'))
for role,name in [('main','Glimmer-Uncensored-NVFP4'),('draft','Glimmer-DFlash2')]:
 d=root/name;d.mkdir(parents=True,exist_ok=True)
 cfg=dict(hidden_size=6656,num_hidden_layers=52,vocab_size=202048)
 if role=='main':
  cfg=dict(model_type='muse_glimmer',vision_config={'hidden_size':1536},text_config=cfg,quantization_config=dict(quant_method='modelopt',quant_algo='MIXED_PRECISION'))
  (d/'tokenizer.json').write_text('{}')
 else:
  cfg.update(intermediate_size=19968,num_attention_heads=32,num_key_value_heads=8,head_dim=128,sliding_window=2048,model_type='qwen3',architectures=['DFlash2DraftModel'],num_hidden_layers=5,num_target_layers=52,dflash_config=dict(conv_kernel_size=2,conv_group_size=16,selector_rank=256,selector_top_k=16,block_size=16,mask_token_id=201818,target_layer_ids=[1,13,25,37,49]),quantization_config=dict(quant_method='modelopt',quant_algo='W4A16_NVFP4'))
 (d/'config.json').write_text(json.dumps(cfg))
 idx={}
 for n,s in refs.items():
  if not n.startswith(role+'/'):continue
  f=n.split('/')[1];pos=0
  for k,v in s['items'].items():
   idx[k]=f;size=v['data_offsets'];v['data_offsets']=[pos,pos+size];pos+=size
  h=json.dumps(s['items']).encode()
  with (d/f).open('wb') as out:
   out.write(struct.pack('<Q',len(h))+h);out.truncate(pos+8+len(h))
 (d/'model.safetensors.index.json').write_text(json.dumps(dict(weight_map=idx)))
