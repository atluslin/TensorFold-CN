package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"

	_ "embed"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"

	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

//go:embed index.html
var page []byte

type Config struct {
	Model, Draft, Name       string
	Port, Context, Parallel  int
	Flash, Vision, LAN, Auto bool
	VisionTokens             int
	AutoHistory              bool
}

var home, _ = os.UserHomeDir()
var root = home + "/.local/share/tf-gx10"
var cfg = Config{home + "/models/Glimmer-Uncensored-NVFP4", home + "/models/Glimmer-DFlash2", "glimmer-uncensored", 8090, 131072, 4, true, true, false, false, 4096, true}
var mu sync.Mutex
var cmd *exec.Cmd
var proxy *http.Server
var key, base, msg string
var stopping bool
var client = &http.Client{Timeout: time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func valid(p string) bool {
	f, e := os.Stat(p)
	return e == nil && f.Mode().IsRegular() && f.Size() > 0
}
func expand(s string) string {
	if strings.HasPrefix(s, "~/") {
		return home + s[1:]
	}
	return s
}
func check(c Config) error {
	if c.VisionTokens < 256 || c.VisionTokens > 4096 {
		return fmt.Errorf("视觉 Token 预算范围为 256–4096")
	}

	if !regexp.MustCompile("^[a-zA-Z0-9._/-]{1,96}$").MatchString(c.Name) || c.Port < 1024 || c.Port > 65535 || c.Port == 8091 || c.Context < 2048 || c.Context > 1048576 || c.Parallel < 1 || c.Parallel > 16 {
		return fmt.Errorf("请检查模型名称、端口、上下文及并发数，8091 为控制台保留")
	}
	return validate(c)
}
func start() error {
	if cmd != nil {
		return fmt.Errorf("引擎已启动")
	}

	bin, _ := os.Executable()
	bin = filepath.Dir(bin) + "/tensorfold-native"
	if !valid(bin) {
		return fmt.Errorf("未找到 tensorfold-native")
	}
	addr := "127.0.0.1"
	if cfg.LAN {
		addr = "0.0.0.0"
	}
	ln, e := net.Listen("tcp4", fmt.Sprintf("%s:%d", addr, cfg.Port))
	if e != nil {
		return fmt.Errorf("API 端口不可用 %v", e)
	}
	defer func() {
		if cmd == nil {
			ln.Close()
		}
	}()
	inner, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		return e
	}
	port := strconv.Itoa(inner.Addr().(*net.TCPAddr).Port)
	inner.Close()
	base = "http://127.0.0.1:" + port
	cache := cachePath(cfg)
	if e := os.MkdirAll(cache, 0700); e != nil {
		return e
	}
	args := []string{"serve", cfg.Model, "--host", "127.0.0.1", "--port", port, "--name", cfg.Name, "--context", strconv.Itoa(cfg.Context), "--parallel", strconv.Itoa(cfg.Parallel), "--no-update-check", "--prompt-cache-disk", cache, "--prompt-cache-gib", "8", "--spill-gib", "32", "--learn-gib", "32", "--learn-min-free-gib", "32", "--learn-daily-gib", "64"}
	if cfg.Flash {
		args = append(args, "--drafter", cfg.Draft)
	} else {
		args = append(args, "--no-drafts")
	}
	if cfg.Vision {
		args = append(args, "--vision", "--vision-max-images", "16", "--vision-image-tokens", strconv.Itoa(cfg.VisionTokens), "--vision-image-share", "request")
	}
	f, e := os.OpenFile(root+"/engine.log", os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	defer f.Close()
	p := exec.Command(bin, args...)
	p.Dir = root
	p.Stderr = f
	p.Stdout = f
	fmt.Fprintln(f, time.Now().Format(time.RFC3339), p.String())
	if e = p.Start(); e != nil {
		return e
	}
	cmd = p
	msg = ""
	stopping = false
	dest, _ := url.Parse(base)
	proxy = &http.Server{ReadTimeout: 90 * time.Second, ReadHeaderTimeout: 10 * time.Second, Handler: gateway(dest, key, cfg.AutoHistory)}
	go proxy.Serve(ln)
	go func() {
		err := p.Wait()
		mu.Lock()
		defer mu.Unlock()
		proxy.Close()
		cmd = nil
		msg = "已停止"
		if !stopping && err != nil {
			msg = "引擎退出 " + err.Error() + "，请查看日志"
		}
	}()
	return nil
}
func stop() {
	if cmd == nil || stopping {
		return
	}
	stopping = true
	p := cmd
	p.Process.Signal(syscall.SIGTERM)
	time.AfterFunc(20*time.Second, func() {
		mu.Lock()
		defer mu.Unlock()
		if cmd == p {
			p.Process.Kill()
		}
	})
}
func tail() string {
	f, e := os.Open(root + "/engine.log")
	if e != nil {
		return ""
	}
	defer f.Close()
	if s, _ := f.Stat(); s.Size() > 32000 {
		f.Seek(-32000, 2)
	}
	b, _ := io.ReadAll(f)
	return string(b)
}
func handle(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if !access(w, r) {
		return
	}
	if r.URL.Path == "/" {
		w.Header().Set("Content-Type", "text/html;charset=utf-8")
		w.Write(page)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	ok := func(x any) { json.NewEncoder(w).Encode(x) }
	bad := func(e error) { ok(map[string]string{"error": e.Error()}) }
	limit := int64(4 << 20)
	if r.URL.Path == "/chat" {
		limit = 72 << 20
	}
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	if err != nil {
		bad(fmt.Errorf("请求超过 %d MiB，请清空对话再试", limit>>20))
		return
	}
	if r.URL.Path == "/verify" {
		c := Config{VisionTokens: 4096, AutoHistory: true}
		if json.Unmarshal(b, &c) != nil {
			bad(fmt.Errorf("参数错误"))
			return
		}
		c.Model = expand(c.Model)
		c.Draft = expand(c.Draft)
		select {
		case hashing <- true:
			defer func() { <-hashing }()
		default:
			bad(fmt.Errorf("已有校验任务正在运行"))
			return
		}
		if e := check(c); e != nil {
			bad(e)
			return
		}
		if e := verify(r.Context(), c); e != nil {
			bad(e)
			return
		}
		ok(true)
		return
	}
	if r.URL.Path == "/status" {
		mu.Lock()
		p, st, addr, m, c := cmd, stopping, base, msg, cfg
		mu.Unlock()
		ready := false
		maxImages := -1
		pid := 0
		var metrics any
		if p != nil && !st {
			pid = p.Process.Pid
			res, e := client.Get(addr + "/v1/models")
			if e == nil {
				ready = res.StatusCode == 200
				if ready {
					maxImages = imageLimit(res.Body, c.Name)
				}
				res.Body.Close()
			}
			if ready && c.Flash {
				metrics = readMetrics(addr)
			}
		}
		mem, _ := os.ReadFile("/proc/meminfo")
		var total, avail int
		for _, line := range strings.Split(string(mem), "\n") {
			fmt.Sscanf(line, "MemTotal: %d", &total)
			fmt.Sscanf(line, "MemAvailable: %d", &avail)
		}
		ok(map[string]any{"on": p != nil, "ready": ready, "stop": p != nil && st, "msg": m, "log": tail(), "mem": fmt.Sprintf("%.1f / %.1f GiB", float64(total-avail)/1048576, float64(total)/1048576), "cfg": c, "metrics": metrics, "maxImages": maxImages, "pid": pid})
		return
	}
	if r.URL.Path == "/browse" {
		var path string
		json.Unmarshal(b, &path)
		path = expand(path)
		if path == "" {
			path = home
		}
		if !filepath.IsAbs(path) {
			bad(fmt.Errorf("请输入绝对路径"))
			return
		}
		path = filepath.Clean(path)
		list, e := os.ReadDir(path)
		if e != nil {
			bad(e)
			return
		}
		dirs := []string{}
		for _, d := range list {
			if d.IsDir() || d.Type()&os.ModeSymlink != 0 {
				if s, e := os.Stat(filepath.Join(path, d.Name())); e == nil && s.IsDir() {
					dirs = append(dirs, d.Name())
				}
			}
		}
		ok(map[string]any{"path": path, "parent": filepath.Dir(path), "dirs": dirs, "model": valid(path + "/config.json")})
		return
	}
	mu.Lock()
	if r.URL.Path == "/chat" || r.URL.Path == "/probe-openai" || r.URL.Path == "/probe-anthropic" {
		port := cfg.Port
		running := cmd != nil && !stopping
		mu.Unlock()
		if !running {
			bad(fmt.Errorf("请先启动引擎"))
			return
		}
		endpoint := fmt.Sprintf("http://127.0.0.1:%d/v1/chat/completions", port)
		if r.URL.Path == "/probe-anthropic" {
			endpoint = fmt.Sprintf("http://127.0.0.1:%d/v1/messages", port)
		}
		req, _ := http.NewRequestWithContext(r.Context(), "POST", endpoint, bytes.NewReader(b))
		if r.URL.Path == "/probe-anthropic" {
			req.Header.Set("X-Api-Key", key)
			req.Header.Set("Anthropic-Version", "2023-06-01")
		}
		if r.URL.Path != "/probe-anthropic" {
			req.Header.Set("Authorization", "Bearer "+key)
		}
		req.Header.Set("Content-Type", "application/json")
		res, e := (&http.Client{Timeout: 10 * time.Minute, CheckRedirect: client.CheckRedirect}).Do(req)
		if e != nil {
			bad(e)
			return
		}
		defer res.Body.Close()
		w.Header().Set("Content-Type", res.Header.Get("Content-Type"))
		w.WriteHeader(res.StatusCode)
		buf := make([]byte, 4096)
		for {
			n, e := res.Body.Read(buf)
			if n > 0 {
				if _, err := w.Write(buf[:n]); err != nil {
					return
				}
				w.(http.Flusher).Flush()
			}
			if e != nil {
				break
			}
		}
		return
	}
	defer mu.Unlock()
	switch r.URL.Path {
	case "/config":
		ok(map[string]any{"cfg": cfg, "key": key, "home": home})
		return
	case "/save", "/start", "/check":
		c := Config{VisionTokens: 4096, AutoHistory: true}
		if json.Unmarshal(b, &c) != nil {
			bad(fmt.Errorf("参数错误"))
			return
		}
		c.Model = expand(c.Model)
		c.Draft = expand(c.Draft)
		if e := check(c); e != nil {
			bad(e)
			return
		}
		if r.URL.Path == "/check" {
			ok(true)
			return
		}
		if cmd != nil {
			bad(fmt.Errorf("请先停止引擎再更改配置"))
			return
		}
		data, _ := json.MarshalIndent(c, "", "  ")
		if e := os.WriteFile(root+"/config.tmp", data, 0600); e != nil {
			bad(e)
			return
		}
		if e := os.Rename(root+"/config.tmp", root+"/config.json"); e != nil {
			bad(e)
			return
		}
		cfg = c
		if r.URL.Path == "/start" {
			if e := start(); e != nil {
				msg = e.Error()
				bad(e)
				return
			}
		}
	case "/stop":
		stop()
	default:
		http.NotFound(w, r)
		return
	}
	ok(true)
}
func main() {
	syscall.Umask(0077)
	if e := os.MkdirAll(root+"/cache", 0700); e != nil {
		log.Fatal(e)
	}
	host := os.Getenv("TF_WEB_HOST")
	if host == "" {
		host = "0.0.0.0"
	}
	ln, e := net.Listen("tcp4", net.JoinHostPort(host, "8091"))
	if e != nil {
		log.Fatal(e)
	}
	data, e := os.ReadFile(root + "/config.json")
	if e == nil {
		next := cfg
		if json.Unmarshal(data, &next) != nil {
			backup := root + "/config.broken-" + strconv.FormatInt(time.Now().UnixNano(), 10) + ".json"
			if e := os.Rename(root+"/config.json", backup); e != nil {
				log.Fatal(e)
			}
			msg = "旧配置损坏，已保留备份 " + backup + "，请重新配置"
		} else {
			cfg = next
		}
	}
	data, e = os.ReadFile(root + "/key")
	if os.IsNotExist(e) {
		s := make([]byte, 24)
		if _, e = rand.Read(s); e != nil {
			log.Fatal(e)
		}
		data = []byte("tf-" + hex.EncodeToString(s))
		e = os.WriteFile(root+"/key", data, 0600)
	}
	if e != nil || len(data) < 24 {
		log.Fatal("API 密钥文件异常")
	}
	key = string(data)
	if err := initWebKey(); err != nil {
		log.Fatal(err)
	}
	if cfg.Auto {
		mu.Lock()
		if e := check(cfg); e != nil {
			msg = e.Error()
		} else if e := start(); e != nil {
			msg = e.Error()
		}
		mu.Unlock()
	}
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-ch
		mu.Lock()
		stop()
		mu.Unlock()
		for {
			time.Sleep(100 * time.Millisecond)
			mu.Lock()
			done := cmd == nil
			mu.Unlock()
			if done {
				os.Exit(0)
			}
		}
	}()
	log.Fatal((&http.Server{Handler: http.HandlerFunc(handle), ReadHeaderTimeout: 5 * time.Second}).Serve(ln))
}

//go:embed layout.json
var layout []byte

type descriptor struct {
	Dtype string
	Shape []int
	Bytes int64 `json:"data_offsets"`
}
type fileSpec struct {
	Hash  string
	Items map[string]descriptor
}

var refs = map[string]fileSpec{}
var hashing = make(chan bool, 1)

func init() {
	if json.Unmarshal(layout, &refs) != nil || len(refs) != 6 {
		panic("invalid Glimmer reference")
	}
}
func small(path string, limit int64, v any) error {
	s, e := os.Stat(path)
	if e != nil || !s.Mode().IsRegular() || s.Size() > limit {
		return fmt.Errorf("缺少或无法读取 %s", path)
	}
	b, e := os.ReadFile(path)
	if e != nil {
		return e
	}
	if json.Unmarshal(b, v) != nil {
		return fmt.Errorf("JSON 文件损坏 %s", path)
	}
	return nil
}
func validate(c Config) error {
	if !filepath.IsAbs(c.Model) || !valid(c.Model+"/config.json") {
		return fmt.Errorf("主模型目录缺少 config.json，请选择本地权重目录")
	}
	if c.Flash {
		a, _ := os.Stat(c.Model)
		b, e := os.Stat(c.Draft)
		if e != nil || !filepath.IsAbs(c.Draft) || !b.IsDir() {
			return fmt.Errorf("请选择 DFlash-2 辅助模型目录，只有主模型时请关闭投机解码")
		}
		if a != nil && os.SameFile(a, b) {
			return fmt.Errorf("主模型与辅助模型目录相同")
		}
	}
	for _, role := range []string{"main", "draft"} {
		dir, label := c.Model, "主模型"
		if role == "draft" {
			if !c.Flash {
				continue
			}
			dir, label = c.Draft, "DFlash-2"
		}
		var cfg struct {
			Vision map[string]json.RawMessage `json:"vision_config"`
			Type   string                     `json:"model_type"`
			Arch   []string                   `json:"architectures"`
			Quant  struct {
				Method string `json:"quant_method"`
				Algo   string `json:"quant_algo"`
			} `json:"quantization_config"`
			Hidden  int `json:"hidden_size"`
			Layers  int `json:"num_hidden_layers"`
			Vocab   int `json:"vocab_size"`
			Target  int `json:"num_target_layers"`
			Inter   int `json:"intermediate_size"`
			Heads   int `json:"num_attention_heads"`
			KV      int `json:"num_key_value_heads"`
			HeadDim int `json:"head_dim"`
			Window  int `json:"sliding_window"`
			Text    struct {
				Hidden int `json:"hidden_size"`
				Layers int `json:"num_hidden_layers"`
				Vocab  int `json:"vocab_size"`
			} `json:"text_config"`
			DF struct {
				Kernel int   `json:"conv_kernel_size"`
				Group  int   `json:"conv_group_size"`
				Rank   int   `json:"selector_rank"`
				K      int   `json:"selector_top_k"`
				Block  int   `json:"block_size"`
				Mask   int   `json:"mask_token_id"`
				Taps   []int `json:"target_layer_ids"`
			} `json:"dflash_config"`
		}
		if err := small(dir+"/config.json", 4<<20, &cfg); err != nil {
			return fmt.Errorf("%s %w", label, err)
		}
		if role == "main" {
			if cfg.Type != "muse_glimmer" || cfg.Text.Hidden != 6656 || cfg.Text.Layers != 52 || cfg.Text.Vocab != 202048 || cfg.Quant.Method != "modelopt" || cfg.Quant.Algo != "MIXED_PRECISION" {
				return fmt.Errorf("主模型需要 Muse Glimmer 1.5 30B ModelOpt NVFP4，支持 Bzzimmy 版")
			}
			if c.Vision && len(cfg.Vision) == 0 {
				return fmt.Errorf("主模型缺少 vision_config，请检查权重版本或关闭图片理解")
			}
			if !valid(dir + "/tokenizer.json") {
				return fmt.Errorf("主模型缺少 tokenizer.json")
			}
		} else if len(cfg.Arch) == 0 || cfg.Arch[0] != "DFlash2DraftModel" || cfg.Hidden != 6656 || cfg.Vocab != 202048 || cfg.Target != 52 || cfg.Layers != 5 || cfg.Quant.Method != "modelopt" || cfg.Quant.Algo != "W4A16_NVFP4" || cfg.Inter != 19968 || cfg.Heads != 32 || cfg.KV != 8 || cfg.HeadDim != 128 || cfg.Window != 2048 || cfg.DF.Kernel != 2 || cfg.DF.Group != 16 || cfg.DF.Rank != 256 || cfg.DF.K != 16 || cfg.DF.Block != 16 || cfg.DF.Mask != 201818 || !reflect.DeepEqual(cfg.DF.Taps, []int{1, 13, 25, 37, 49}) {
			return fmt.Errorf("辅助模型不匹配，请使用 Meta Muse-Glimmer-1.5-30B-NVFP4-assistant")
		}
		var idx struct {
			Weights map[string]string `json:"weight_map"`
		}
		path := dir + "/model.safetensors.index.json"
		if _, err := os.Stat(path); role == "main" || !os.IsNotExist(err) {
			if e := small(path, 8<<20, &idx); e != nil {
				return fmt.Errorf("%s %w", label, e)
			}
			if len(idx.Weights) == 0 {
				return fmt.Errorf("%s 权重索引为空", label)
			}
		} else {
			entries, _ := os.ReadDir(dir)
			for _, f := range entries {
				if strings.HasPrefix(f.Name(), "model") && strings.HasSuffix(f.Name(), ".safetensors") && f.Name() != "model.safetensors" {
					return fmt.Errorf("辅助目录混有多个权重文件，请保留独立的官方辅助模型目录")
				}
			}
		}
		count := 0
		for name, ref := range refs {
			if !strings.HasPrefix(name, role+"/") {
				continue
			}
			file := filepath.Base(name)
			if e := inspect(filepath.Join(dir, file), ref, idx.Weights); e != nil {
				return fmt.Errorf("%s %s：%w", label, file, e)
			}
			count += len(ref.Items)
		}
		if idx.Weights != nil && len(idx.Weights) != count {
			return fmt.Errorf("%s 索引包含额外张量", label)
		}
	}
	return nil
}
func inspect(path string, spec fileSpec, index map[string]string) error {
	if !valid(path) {
		return fmt.Errorf("分片不存在或为空")
	}
	f, e := os.Open(path)
	if e != nil {
		return e
	}
	defer f.Close()
	info, e := f.Stat()
	if e != nil {
		return e
	}
	var n int64
	if binary.Read(f, binary.LittleEndian, &n) != nil || n < 2 || n > 8<<20 || n > info.Size()-8 {
		return fmt.Errorf("无效的 Safetensors 文件头，请检查是否下载了 LFS 指针")
	}
	buf := make([]byte, n)
	if _, e = io.ReadFull(f, buf); e != nil {
		return e
	}
	var data map[string]json.RawMessage
	if json.Unmarshal(buf, &data) != nil {
		return fmt.Errorf("无法解析张量表")
	}
	delete(data, "__metadata__")
	if len(data) != len(spec.Items) {
		return fmt.Errorf("张量数不符，预期 %d，实际 %d", len(spec.Items), len(data))
	}
	ranges := make(map[int64]int64)
	for k, t := range spec.Items {
		var tensor struct {
			Dtype   string
			Shape   []int
			Offsets []int64 `json:"data_offsets"`
		}
		if index != nil && index[k] != filepath.Base(path) {
			return fmt.Errorf("分片索引不匹配 %s", k)
		}
		if json.Unmarshal(data[k], &tensor) != nil || t.Dtype != tensor.Dtype || !reflect.DeepEqual(t.Shape, tensor.Shape) || len(tensor.Offsets) != 2 {
			return fmt.Errorf("张量类型或形状不符 %s", k)
		}
		a, b := tensor.Offsets[0], tensor.Offsets[1]
		if a < 0 || b-a != t.Bytes || b > info.Size()-8-n || ranges[a] != 0 {
			return fmt.Errorf("数据越界、重叠或文件未下载完整 %s", k)
		}
		ranges[a] = b
	}
	end := int64(0)
	for range ranges {
		next, ok := ranges[end]
		if !ok || next <= end {
			return fmt.Errorf("张量区间不连续")
		}
		end = next
	}
	if end != info.Size()-8-n {
		return fmt.Errorf("文件长度不匹配")
	}
	return nil
}
func cachePath(c Config) string {
	h := sha256.New()
	fmt.Fprintln(h, c.Model, c.Flash, c.Vision, c.VisionTokens, c.Context, c.Parallel)
	dirs := []string{c.Model}
	if c.Flash {
		dirs = append(dirs, c.Draft)
	}
	for _, dir := range dirs {
		entries, _ := os.ReadDir(dir)
		for _, v := range entries {
			if strings.HasSuffix(v.Name(), ".safetensors") || strings.HasSuffix(v.Name(), ".json") {
				p := filepath.Join(dir, v.Name())
				if st, e := os.Stat(p); e == nil {
					fmt.Fprintln(h, p, st.Size(), st.ModTime().UnixNano())
				}
			}
		}
	}
	return fmt.Sprintf("%s/cache/%x", root, h.Sum(nil)[:16])
}
func verify(ctx context.Context, c Config) error {
	buf := make([]byte, 2<<20)
	for name, ref := range refs {
		dir := c.Model
		if strings.HasPrefix(name, "draft/") {
			if !c.Flash {
				continue
			}
			dir = c.Draft
		}
		f, e := os.Open(filepath.Join(dir, filepath.Base(name)))
		if e != nil {
			return e
		}
		h := sha256.New()
		for {
			if ctx.Err() != nil {
				f.Close()
				return ctx.Err()
			}
			n, err := f.Read(buf)
			h.Write(buf[:n])
			if err == io.EOF {
				break
			}
			if err != nil {
				f.Close()
				return err
			}
		}
		f.Close()
		if fmt.Sprintf("%x", h.Sum(nil)) != ref.Hash {
			return fmt.Errorf("%s 与参考仓库 SHA-256 不一致，可能是不同版本或文件损坏", name)
		}
	}
	return nil
}

type draftStats struct{ Drafted, Accepted int64 }

func readMetrics(addr string) *draftStats {
	r, e := client.Get(addr + "/metrics")
	if e != nil {
		return nil
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return nil
	}
	b, e := io.ReadAll(io.LimitReader(r.Body, 2<<20))
	if e != nil {
		return nil
	}
	s := draftStats{-1, -1}
	for _, line := range strings.Split(string(b), "\n") {
		v := strings.Fields(line)
		if len(v) != 2 {
			continue
		}
		n, e := strconv.ParseInt(v[1], 10, 64)
		if e != nil {
			continue
		}
		switch v[0] {
		case "tensorfold:mtp_drafted_total":
			s.Drafted = n
		case "tensorfold:mtp_accepted_total":
			s.Accepted = n
		}
	}
	if s.Drafted < 0 || s.Accepted < 0 || s.Drafted < s.Accepted {
		return nil
	}
	return &s
}
