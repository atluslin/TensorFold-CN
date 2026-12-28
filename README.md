# TensorFold GX10 中文控制台

在华硕 Ascent GX10 或 NVIDIA DGX Spark 上管理本地 Muse Glimmer 1.5 NVFP4 模型。用浏览器选择模型目录、检查权重、启停推理、查看日志，并对比 DFlash-2 开关前后的速度。

**v1.2.1** 修复管理密钥换行与运行中更新后登录失败的问题。v1.2.0 新增局域网管理登录和 Anthropic Messages 接口。保留 OpenAI 兼容入口。项目为社区构建，未附模型、驱动或 CUDA 系统库。

| 用途 | 默认地址 | 访问方式 |
| --- | --- | --- |
| 控制台 | `http://127.0.0.1:8091` | 本机直接访问，私有 IPv4 地址访问需要管理密钥 |
| Anthropic Base URL | `http://127.0.0.1:8090` | 使用 API 密钥，客户端追加 `/v1/messages` |
| OpenAI Base URL | `http://127.0.0.1:8090/v1` | 使用 API 密钥，默认仅限本机 |

## 安装或升级

适用于 Ubuntu 24.04 / DGX OS 的 ARM64 用户会话，需 glibc 2.39 或更新版本、可用的 GB10 驱动和 CUDA 13 运行环境。安装包不要求 Zig、Go、nvcc 或 Docker。将安装包保存在 GX10 上，在其所在目录执行以下命令。

升级前先等当前请求结束，以原用户执行 `tf-gx10 stop`。安装会保留原有模型、配置和 API 密钥。新装直接执行下面三行，只有安装命令使用 sudo。

```bash
sudo apt install ./tf-gx10_1.2.1-1_arm64.deb
tf-gx10 start
tf-gx10 check
```

服务随当前用户登录启动。本机打开 [中文控制台](http://127.0.0.1:8091)，也可以执行 `tf-gx10 open`。

## 从另一台电脑或手机管理

在 GX10 的普通用户终端执行以下命令，找到与访问设备同网段的私有 IPv4 地址，并读取管理密钥。

```bash
ip -br -4 addr
tf-gx10 web-key
```

例如 GX10 的地址为 `192.168.1.50`，浏览器打开 `http://192.168.1.50:8091`，输入管理密钥。登录绑定来源 IP，8 小时后过期。点击「退出登录」或重启控制台可使会话失效。登录后可以浏览设备目录、查看 API 密钥并控制推理，请只给管理员使用。普通客户端只需 `tf-gx10 key` 显示的 API 密钥。

- **管理页**默认监听所有 IPv4 网卡。远程登录要求来源与访问地址均为私有 IPv4，直接使用 IP 访问。连接超时时检查主机防火墙和无线客户端隔离，只对可信网段开放 TCP 8091。
- **推理接口**单独控制。若要从其他电脑调用，停止引擎，勾选「允许局域网调用 API」，再点「保存并启动」。此时 API 监听所有 IPv4 网卡，应在防火墙上将 API 端口限制到可信设备。只需远程管理时可保持关闭。
- **网络安全**。HTTP 明文传输密钥和内容，请勿映射到公网。回环地址访问免登录，仅适合可信单用户主机。不要用未鉴权的反向代理转发回环管理端口。

如需关闭管理页的局域网监听，执行 `systemctl --user edit tf-gx10.service`，加入以下内容并保存，再执行 `tf-gx10 restart`。

```ini
[Service]
Environment=TF_WEB_HOST=127.0.0.1
```

在不可信网络中，可在客户端运行下列 SSH 隧道，然后通过上述本机地址访问管理页和 API。客户端本地端口须空闲。

```bash
ssh -N -L 8091:127.0.0.1:8091 -L 8090:127.0.0.1:8090 用户名@GX10地址
```

## 管理密钥排错

在运行服务的设备上，以启动控制台的同一 Linux 用户执行 `tf-gx10 check-web-key`。自检使用 curl 通过回环地址检查当前文件能否通过登录验证，不显示密钥。若通过，执行 `tf-gx10 web-key`，复制完整的 `web-` 开头的输出，检查浏览器地址并刷新登录页。请勿使用 `tf-gx10 key` 输出的 API 密钥。

如需更换管理密钥，执行 `tf-gx10 reset-web-key`，再执行 `tf-gx10 check-web-key` 和 `tf-gx10 web-key`。从 1.2.1 起，新密钥即时生效，旧会话在下一次请求时失效，无需停止模型。此操作保留 API 密钥。

## 第一次加载

1. 在「模型配置」选择包含 config.json、tokenizer.json、model.safetensors.index.json 和全部分片的 Glimmer 1.5 NVFP4 文件夹。浏览器列出 GX10 上当前 Linux 用户能访问的文件夹。目录支持空格、中文和 ~/ 前缀。
2. 如有 Meta 的 Muse-Glimmer-1.5-30B-NVFP4-assistant，选择包含 config.json 与 safetensors 的辅助模型文件夹。只有主模型时关掉「投机解码」。图片理解可单独关闭。
3. 点击「检查模型文件」后「保存并启动」。结构检查与完整校验的区别见下文。内存占用为系统统一内存总用量。初始上下文 131072，并发 4，端口 8090。修改已运行的配置须先停止引擎。首次不自动加载模型。
4. 查看「运行日志」。运行中可进入「对话测试」。默认关闭思考，测试输出上限 2048 tokens。网页对话保存在当前页面内存，刷新即清除，推理引擎本身可写入磁盘缓存。

## Bzzimmy 与投机解码

- 主目录选 Bzzimmy/Muse-Glimmer-1.5-30B-NVFP4-Uncensored 的完整五分片版本。编辑文件 abliteration_edit_nvfp4.safetensors 不需要再合并，索引不引用它。不能只下载编辑文件。辅助模型选 meta-models/Muse-Glimmer-1.5-30B-NVFP4-assistant，包含 config.json 和 model.safetensors。其 model_type 是 qwen3，架构为 DFlash2DraftModel。关闭投机解码时不检查辅助目录，并显式传入 --no-drafts。
- 「检查模型文件」按两套公开权重的张量名称、类型、形状、大小、连续区间、分片索引与关键配置检查。限同布局的 NVFP4 权重。重分片版本、GGUF、Basalt、BF16 不在本版支持范围。tokenizer.json 只检查文件存在且非空，其内容仍由引擎解析。
- 「完整 SHA-256 校验」读取所选权重的全部字节，与 2026 年 12 月 28 日记录的 Bzzimmy 五个主分片及勾选时的 Meta 辅助权重哈希比较。不会上传或修改文件。首次建议暂停推理后校验，读取总量约 19.3 GB。校验不涵盖词表、配置和额外文件。其他发布版本的哈希可能不同，不一致时先确认来源。
- 「投机解码」统计来自本次引擎进程 /metrics 中的 tensorfold:mtp_drafted_total 与 tensorfold:mtp_accepted_total。等待验证表示还没看到已完成请求的草稿。统计不可用时检查日志及单次对话反馈。已验证表示有实际草稿参与，接受率不能直接换算成速度。
- 在「对话测试」点击「对比 DFlash-2」。先等其他客户端停止请求。使用固定中文编程题、温度 0、固定种子、关闭思考。两次预热后，按普通、投机、投机、普通的顺序各测两次，最多生成 128 tokens。普通请求使用 draft=false，辅助权重仍驻留。速度为输出 token 总数除以对应请求总时间，包含首字等待及 HTTP 开销。该结果用于本机诊断，不代表所有任务。只有响应确认基线没有草稿、两次投机请求都有草稿才显示速度比。若输出不同或接受率低，请换实际任务复核。
- 若启动失败，先关闭投机解码和图片理解再试。只在关闭投机时成功，请核对辅助权重哈希和日志。确认主模型可用后逐项开启。日志出现 DriverUnavailable 时先执行 tf-gx10 check。

## Anthropic Messages

引擎运行后在「API 接入」查看地址、模型名称和 API 密钥。以下示例在 GX10 上执行，使用默认模型名。改过名称或端口时同步替换。支持 `x-api-key` 和 `Authorization: Bearer` 两种方式。

```bash
export ANTHROPIC_BASE_URL=http://127.0.0.1:8090
export ANTHROPIC_API_KEY="$(tf-gx10 key)"
export ANTHROPIC_MODEL=glimmer-uncensored

curl -sS -N "$ANTHROPIC_BASE_URL/v1/messages" \
  -H "x-api-key: $ANTHROPIC_API_KEY" \
  -H 'anthropic-version: 2023-06-01' -H 'content-type: application/json' \
  -d '{"model":"glimmer-uncensored","max_tokens":128,"stream":true,"messages":[{"role":"user","content":"用一句话介绍你自己。"}]}'

curl -sS "$ANTHROPIC_BASE_URL/v1/messages/count_tokens" \
  -H "x-api-key: $ANTHROPIC_API_KEY" \
  -H 'anthropic-version: 2023-06-01' -H 'content-type: application/json' \
  -d '{"model":"glimmer-uncensored","messages":[{"role":"user","content":"你好"}]}'
```

将 `stream` 设为 `false` 可获取单次 JSON 响应。代理保留版本头、Beta 头、查询参数和请求体，由 TensorFold 原生处理 SSE、工具调用与结果回传。工具由客户端执行。Token 计数基于本地模型。兼容范围限于这两个 Messages 端点，不保证 Claude 专有工具、所有 Beta 功能或托管服务可用。

### Claude Code 接入示例

在同一终端设置好上述变量后执行以下命令。远程客户端把 Base URL 换成 GX10 的内网地址，在客户端安全设置 API 密钥。使用 SSH 转发时可保留回环地址。请避免同时设置其他认证令牌。

```bash
export ANTHROPIC_DEFAULT_HAIKU_MODEL="$ANTHROPIC_MODEL"
export ANTHROPIC_DEFAULT_SONNET_MODEL="$ANTHROPIC_MODEL"
export ANTHROPIC_DEFAULT_OPUS_MODEL="$ANTHROPIC_MODEL"
claude --model "$ANTHROPIC_MODEL"
```

参考 [Claude Code 网关配置](https://code.claude.com/docs/en/llm-gateway) 和 [Messages 请求格式](https://platform.claude.com/docs/en/api/messages/create)。实际工具选择和参数质量取决于本地模型。

## OpenAI 兼容接口

```bash
curl -H "Authorization: Bearer $(tf-gx10 key)" http://127.0.0.1:8090/v1/models
```

代理也允许 `/v1/chat/completions`、`/v1/completions`、`/v1/responses`、`/v1/embeddings` 和 `/health`。具体能力以所加载模型与引擎为准。

## 维护

- tf-gx10 check 检查架构、驱动、库及命令帮助。
- tf-gx10 status 查看控制台状态。tf-gx10 logs 查看近期日志。
- tf-gx10 restart 重启控制台和受管引擎。只有勾选自动加载时才会重新加载。
- tf-gx10 stop 暂停服务。tf-gx10 disable 停止并取消登录启动。
- 配置、密钥、日志和缓存位于 ~/.local/share/tf-gx10/ 。日志会在下一次启动引擎时覆盖。缓存可能含请求内容。需要清理时先停止引擎，并只清理该目录的 cache 子目录。
- 若缺少 JPEG 或 WebP 支持，可用 sudo apt install libturbojpeg0 libwebpdecoder3 。CUDA 库请使用机器原有的 NVIDIA 系统环境。
- 排错时先关闭投机解码与图片理解，设置上下文 32768、并发 1，再逐项启用。不同权重、不同固件和驱动的性能与兼容性需实机验证。不要将 GGUF、Basalt 包或 LoRA 单文件作为主模型。
- 卸载前执行 tf-gx10 disable，随后 sudo apt remove tf-gx10 。保留个人数据和模型。

## 从源码构建

源码仓库只保留控制台、打包脚本、测试、权重布局元数据和许可声明。预编译 DEB 可单独放在 GitHub Releases。源码 ZIP 解压后进入项目根目录，准备 Linux、Go 1.25.5、Zig 0.17.0、CUDA nvcc 13.0.88、GCC/G++、Git、curl、tar、sha256sum 和 dpkg-deb。

```bash
go test ./...
go vet ./...
bash prepare.sh
JOBS=3 bash build.sh
```

`prepare.sh` 下载指定版本的依赖并逐一校验 SHA-256，依次应用 Glimmer release-v3 的 159 个补丁，核对 Git tree 为 `2bad793ef6de945f58e50a2d9ac04a915db95631`。缓存位于 `work/downloads/`。构建脚本会自动调用准备步骤并复用已准备的工作树。若要从头校验，先移走整个 `work/`。上游归档哈希不符时请核查来源。

构建目标为 `aarch64-linux-gnu.2.39`、Spark SM121。输出为 `out/` 中的三个程序或库以及项目根目录的 DEB。只修改控制台且已经具备两个原生构建产物时可执行以下命令。

```bash
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -buildvcs=false -trimpath -ldflags='-s -w' -o out/tf-panel ./ui
bash package.sh
```

### 分阶段构建

本次预编译安装包采用分阶段构建。GPU 内核仍由 CUDA 13.0.88 按上游参数编译。ARM64 主程序先由 Zig 0.17.0 生成 LLVM 位码，用 llvm-split-22 分为 16 个编译单元，再用同一工具链内置的 Clang 以 -O1 生成主机目标文件，最后使用 Zig 链接。与上游单步优化构建相比，主机处理性能可能不同，尚无实机速度比较。推荐在内存充足的 GX10 上重建时使用默认的 bash build.sh 。如要使用分阶段路径，在干净源码目录执行 SPLIT=1 bash build.sh ，此模式额外需要 Python 3.10+ 和 LLVM 22.1.8 的 llvm-split-22。split-build.py 从 Zig --verbose 输出提取本次构建命令并单独处理最后的程序编译步骤。Zig 0.17.0 在生成位码后会报告未启用 libLLVM 无法直接输出程序，脚本只接受该特定诊断，后续由 Clang 解析和编译位码。安装包本身不需要上述工具链。

## 测试与验证范围

- `go test ./...` 检查权重校验、缓存隔离、投机统计、管理鉴权和 Anthropic 代理。代理测试使用模拟上游。
- `bash tests/run.sh` 在 Linux amd64 上运行浏览器测试，需安装 Python Playwright 和 Chromium，可用 `CHROME` 指定浏览器路径。请空出 8090、8091 端口并使用支持稀疏文件的文件系统。测试使用模拟引擎和模拟内网地址。
- v1.2.1 重新编译 ARM64 控制台，复用 v1.1.0 的 TensorFold 1.4.6 和 xgrammar。未在 GB10 上验证实际权重加载、推理速度或 Claude Code 端到端工具调用。

## 许可与致谢

控制台与打包脚本采用 [Apache-2.0](LICENSE)。第三方许可与声明见 [licenses](licenses/)。模型权重须自行取得并遵循各自许可。

- [TensorFold](https://github.com/ashhart/TensorFold) 提供推理引擎。
- [Jay Leaton 的 Glimmer 配方](https://github.com/jayleaton/muse-glimmer-30b-tensorfold) 提供模型适配补丁。
- [xgrammar](https://github.com/mlc-ai/xgrammar) 与 [DLPack](https://github.com/dmlc/dlpack) 提供结构化生成相关依赖。
"# TensorFold-CN" 
