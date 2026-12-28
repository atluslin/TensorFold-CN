function budgetHint() {
  const n = Number($("VisionTokens").value);
  $("budgetHint").textContent =
    Number.isInteger(n) && n >= 256 && n <= 4096
      ? "按实际张数均分 · 4 张最多 " +
        Math.floor(n / 4) +
        " / 张 · 16 张最多 " +
        Math.floor(n / 16) +
        " / 张。修改后保存并重新启动引擎。"
      : "请输入 256–4096 的整数。";
}
$("VisionTokens").oninput = budgetHint;
// The image allowance includes prior turns, which are replayed on each request.
let photos = [],
  reading = false,
  photoEpoch = 0;
const imageCap = () => Math.min(16, Math.max(0, live?.maxImages || 0));
const visionReady = () => live?.ready && live.cfg.Vision && imageCap() > 0;
const imageCount = () =>
  historyList.reduce(
    (n, m) =>
      n +
      (Array.isArray(m.content)
        ? m.content.filter((p) => p.type === "image_url").length
        : 0),
    0,
  );
const imagePart = (url) => ({ type: "image_url", image_url: { url } });
function updateVision() {
  const state = !live?.cfg.Vision
    ? "已关闭"
    : !live.ready
      ? "等待引擎就绪"
      : live.maxImages < 0
        ? "引擎未报告图片能力"
        : !live.maxImages
          ? "未加载，请查看运行日志"
          : "已加载 · 每次请求最多 " + imageCap() + " 张（含历史）";
  $("visionStatus").textContent =
    "图片理解 · " +
    state +
    (visionReady() ? " · 共享预算 " + live.cfg.VisionTokens + " Token" : "");
  $("probe16").disabled = busy || reading || !visionReady() || imageCap() < 16;
  $("pickImages").disabled =
    busy ||
    reading ||
    !visionReady() ||
    imageCount() + photos.length >= imageCap();
  $("probe").disabled = busy || reading || !visionReady();
  $("photoHint").textContent = reading
    ? "正在处理图片…"
    : !visionReady()
      ? state
      : "拖拽或 Ctrl + V 粘贴 · 已用 " +
        (imageCount() + photos.length) +
        "/" +
        imageCap() +
        " 张 · PNG / JPEG / WebP · 清空可释放历史" +
        (imageCount() + photos.length
          ? " · 每张最多 " +
            Math.floor(live.cfg.VisionTokens / (imageCount() + photos.length)) +
            " Token"
          : "");
}
function thumbnail(url) {
  const img = new Image();
  img.src = url;
  img.alt = "图片预览";
  return img;
}
function renderPhotos() {
  $("pictures").replaceChildren();
  photos.forEach((url, i) => {
    const btn = document.createElement("button");
    btn.append(thumbnail(url), "移除 " + (i + 1));
    btn.onclick = () => {
      if (busy || reading) return;
      photos.splice(i, 1);
      renderPhotos();
    };
    $("pictures").append(btn);
  });
  updateVision();
}
function clearPhotos() {
  photoEpoch++;
  photos = [];
  $("pictures").replaceChildren();
  $("probeReport").hidden = true;
  if (live) updateVision();
}
async function addImages(files) {
  if (!files.length || busy || reading) return;
  if (!visionReady()) return toast("请先启用图片理解并等待引擎就绪");
  if (imageCount() + photos.length + files.length > imageCap())
    return toast("图片数量超限，历史图片也占用额度，请清空后再试");
  const epoch = photoEpoch,
    pending = [];
  reading = true;
  updateVision();
  try {
    for (const file of files) {
      if (!["image/jpeg", "image/png", "image/webp"].includes(file.type))
        throw Error("仅支持 JPG、PNG 和 WebP");
      if (file.size > 10 * 1024 * 1024) throw Error("原图不能超过 10 MiB");
      const img = new Image(),
        url = URL.createObjectURL(file);
      try {
        img.src = url;
        await img.decode();
        const w = img.naturalWidth,
          h = img.naturalHeight;
        if (w * h > 16777216 || Math.max(w, h) > 8192)
          throw Error("请缩小图片至 16 Mi 像素以内，单边不超过 8192");
        const scale = Math.min(1, 2048 / Math.max(w, h));
        const c = document.createElement("canvas");
        c.width = Math.round(w * scale);
        c.height = Math.round(h * scale);
        if (Math.min(c.width, c.height) < 28)
          throw Error("缩放后短边至少需要 28 像素");
        const ctx = c.getContext("2d");
        // PNG is decoded natively even if optional JPEG/WebP libraries are missing.
        let data;
        for (;;) {
          ctx.fillStyle = "white";
          ctx.fillRect(0, 0, c.width, c.height);
          ctx.drawImage(img, 0, 0, c.width, c.height);
          data = c.toDataURL("image/png");
          if (data.length <= 4 * 1024 * 1024) break;
          c.width = Math.floor(c.width * 0.8);
          c.height = Math.floor(c.height * 0.8);
          if (Math.min(c.width, c.height) < 28) throw Error("请缩小图片后重试");
        }
        if (data.length > 4 * 1024 * 1024 || !data.startsWith("data:image/"))
          throw Error("图片编码过大，请缩小后重试");
        pending.push(data);
      } finally {
        URL.revokeObjectURL(url);
      }
    }
    if (epoch === photoEpoch && visionReady()) photos.push(...pending);
  } catch (e) {
    toast(
      e.name === "EncodingError" ? "无法解码，请检查图片是否损坏" : e.message,
    );
  } finally {
    reading = false;
    renderPhotos();
  }
}
$("pickImages").onclick = () => $("files").click();
$("files").onchange = (e) => {
  const files = Array.from(e.target.files);
  e.target.value = "";
  addImages(files);
};
document.addEventListener("paste", (e) => {
  if ($("chatTab").hidden || !e.clipboardData?.files.length) return;
  e.preventDefault();
  addImages(Array.from(e.clipboardData.files));
});
for (const type of ["dragover", "dragleave", "drop"]) {
  document.addEventListener(type, (e) => {
    if (!e.dataTransfer?.types.includes("Files")) return;
    e.preventDefault();
    if ($("chatTab").hidden) return;
    $("dropzone").classList.toggle("dragging", type === "dragover");
    if (type === "drop") addImages(Array.from(e.dataTransfer.files));
  });
}

// Only the pixels carry the expected order. All requests go through the authenticated API.
function colorChart() {
  const colors = [
    ["RED", "#ff0000"],
    ["BLUE", "#0000ff"],
    ["GREEN", "#00cc00"],
    ["YELLOW", "#ffff00"],
  ];
  for (let i = 3; i > 0; i--) {
    const j = Math.floor(Math.random() * (i + 1));
    [colors[i], colors[j]] = [colors[j], colors[i]];
  }
  const c = document.createElement("canvas");
  c.width = 672;
  c.height = 224;
  const ctx = c.getContext("2d");
  colors.forEach((x, i) => {
    ctx.fillStyle = x[1];
    ctx.fillRect(i * 168, 0, 168, 224);
  });
  return { url: c.toDataURL(), expected: colors.map((x) => x[0]).join(" ") };
}
function sixteenCharts() {
  const colors = [
    ["RED", "#ff0000"],
    ["BLUE", "#0000ff"],
    ["GREEN", "#00cc00"],
    ["YELLOW", "#ffff00"],
  ];
  const urls = [],
    names = [];
  const c = document.createElement("canvas");
  c.width = 224;
  c.height = 224;
  const ctx = c.getContext("2d");
  for (let i = 0; i < 16; i++) {
    const [name, fill] = colors[Math.floor(Math.random() * 4)];
    ctx.fillStyle = fill;
    ctx.fillRect(0, 0, 224, 224);
    ctx.fillStyle = "#ffffff";
    ctx.font = "18px sans-serif";
    ctx.fillText(String(i + 1), 10, 24);
    names.push(name);
    urls.push(c.toDataURL());
  }
  return { urls, expected: names.join(" ") };
}
$("probe").onclick = () => runProbe(false);
$("probe16").onclick = () => runProbe(true);
async function runProbe(multi) {
  if (!visionReady() || busy || reading) return;
  const pid = live.pid,
    flash = live.cfg.Flash,
    model = live.cfg.Name;
  const chart = multi ? sixteenCharts() : colorChart();
  const expected = chart.expected,
    urls = multi ? chart.urls : [chart.url];
  const report = $("probeReport");
  report.hidden = false;
  report.textContent =
    (multi ? "16 图联合自检" : "单图自检") + " · 预期 " + expected + "\n";
  const prompt = multi
    ? "Read all 16 images in order. Output exactly 16 English background color names separated by spaces, including repeats. Use RED, BLUE, GREEN, YELLOW. No numbering."
    : "Read the four vertical bands from left to right. Output only the four color names in English, separated by spaces. Choose from RED, BLUE, GREEN, YELLOW.";
  const ctrl = new AbortController();
  controller = ctrl;
  busy = true;
  updateVision();
  $("bench").disabled = $("send").disabled = true;
  $("cancel").hidden = false;
  const check = async (anthropic, baseline) => {
    const label = anthropic
      ? "Anthropic Messages"
      : baseline
        ? "OpenAI 基线"
        : "OpenAI 默认";
    const images = urls.map((url) =>
      anthropic
        ? {
            type: "image",
            source: {
              type: "base64",
              media_type: "image/png",
              data: url.split(",")[1],
            },
          }
        : imagePart(url),
    );
    const body = {
      model,
      temperature: 0,
      max_tokens: multi ? 256 : 128,
      stream: false,
      messages: [
        { role: "user", content: [...images, { type: "text", text: prompt }] },
      ],
    };
    if (!anthropic)
      Object.assign(body, {
        seed: 42,
        chat_template_kwargs: { enable_thinking: false },
      });
    if (baseline) body.draft = false;
    report.textContent += label + " · ";
    try {
      const response = await fetch(
        anthropic ? "/probe-anthropic" : "/probe-openai",
        { ...opts(body), signal: ctrl.signal },
      );
      const raw = await response.text();
      if (!response.ok)
        throw Error("HTTP " + response.status + " " + raw.slice(0, 220));
      const j = JSON.parse(raw);
      if (j.error) throw Error(j.error.message || String(j.error));
      const text = anthropic
        ? j.content
            ?.filter((x) => x.type === "text")
            .map((x) => x.text)
            .join(" ")
        : j.choices?.[0]?.message?.content;
      const actual = (text || "")
        .toUpperCase()
        .replace(/[^A-Z]+/g, " ")
        .trim();
      const ok = actual === expected;
      const stats = j.speculative;
      const valid =
        Number.isInteger(stats?.drafted) &&
        Number.isInteger(stats?.accepted) &&
        stats.accepted >= 0 &&
        stats.drafted >= stats.accepted;
      report.textContent +=
        (ok ? "识别正确" : "未匹配：" + (text || "无正文").slice(0, 110)) +
        (anthropic
          ? ""
          : valid
            ? " · 接受 " + stats.accepted + " / " + stats.drafted
            : " · 无草稿统计") +
        "\n";
      return {
        ok,
        stats: valid ? stats : null,
        enabled: j.tensorfold?.drafts,
        sha: j.tensorfold?.token_sha256,
      };
    } catch (e) {
      if (ctrl.signal.aborted) throw e;
      report.textContent += "失败：" + e.message.slice(0, 240) + "\n";
      return {};
    }
  };
  try {
    const base = flash ? await check(false, true) : null;
    const active = await check(false, false);
    const anth = await check(true, false);
    const current = await post("status");
    if (pid !== current.pid || !current.ready)
      throw Error("引擎状态变化，请重新检测");
    if (!anth.ok)
      report.textContent += "Anthropic 检测未通过，请独立检查此接口。\n";
    if (!flash) report.textContent += "DFlash-2 已关闭，未做投机对照。";
    else if (!base.ok || !active.ok)
      report.textContent += "图像识别未通过对照，无法确认兼容性。";
    else if (
      base.stats?.drafted !== 0 ||
      base.enabled === true ||
      !active.stats?.drafted ||
      active.enabled === false
    )
      report.textContent +=
        "色卡正确，未证实带图投机。请检查辅助模型和运行日志。";
    else if (base.sha && active.sha && base.sha !== active.sha)
      report.textContent += "带图投机有草稿，但输出 token 不一致，请复核。";
    else
      report.textContent +=
        "OpenAI 视觉与投机共同测试通过 · " +
        (active.stats.accepted ? "存在被接受的草稿" : "草稿未被接受") +
        "，不代表实际提速。";
  } catch (e) {
    report.textContent += ctrl.signal.aborted ? "已取消" : e.message;
  } finally {
    busy = false;
    $("cancel").hidden = true;
    updateVision();
    refresh();
  }
}
