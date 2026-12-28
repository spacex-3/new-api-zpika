const MODEL = "gemini-nano-banana-3-svg";
const ROUTE = "gemini-nano-banana-3@ID38675";
const SVG = "svg_layering";

export const meta = {
  apiVersion: 1, key: "banana-svg", name: "Banana 3 SVG", version: "1.0.0",
  author: { name: "Zpika" },
  description: { en: "Layered SVG and transparent image generation", zh: "可编辑分层 SVG 与透明素材生成" },
  models: [MODEL], fetchMode: "per_task",
  usageSchema: {
    jobs: { type: "number", unit: "count", description: { en: "Task unit price", zh: "任务单价" } },
  },
  routes: [
    { method: "GET", path: "/v1/images/generations/:task_id", type: "query", render: "imageTask" },
    { method: "GET", path: "/v1/images/edits/:task_id", type: "query", render: "imageTask" },
  ],
  protocols: [{ name: "openai_image", models: [MODEL], supports: ["sync", "background"] }],
};

function decode(ctx) {
  const b = ctx.body && ctx.body.kind === "json" && ctx.body.value;
  if (ctx.model !== MODEL || !b || typeof b.prompt !== "string" || !b.prompt.trim()) throw new Error("JSON prompt required");
  if (b.n !== undefined && b.n !== 1) throw new Error("n must be 1");
  const quality = b.quality === undefined ? "1k" : String(b.quality).toLowerCase();
  if (!["512", "1k", "2k", "4k"].includes(quality)) throw new Error("quality must be 512, 1k, 2k or 4k");
  if (b.size !== undefined && !["auto", "1:1", "16:9", "9:16", "4:3", "3:4", "3:2", "2:3", "21:9"].includes(b.size)) {
    throw new Error("invalid size ratio");
  }
  if (b.background !== undefined && !["auto", "opaque", "transparent"].includes(b.background)) throw new Error("invalid background");
  if (b.output_format !== undefined && !["png", "jpeg"].includes(b.output_format)) throw new Error("invalid output_format");
  if (b.task !== undefined && b.image_task !== undefined && b.task !== b.image_task) throw new Error("task and image_task must agree");
  if (b.layer !== undefined || b.layer_max_count !== undefined) throw new Error("Use task=bitmap_layers for bitmap layers");
  const transparent = b.background === "transparent";
  const mode = b.task === undefined ? b.image_task : b.task;
  if (mode !== undefined && mode !== SVG && mode !== "bitmap_layers") throw new Error("unsupported task");
  if (transparent && (mode !== undefined || b.output_format === "jpeg")) throw new Error("transparent output requires PNG and no task");
  const body = { model: MODEL, prompt: b.prompt, quality: quality, n: 1, "async": true, response_format: "url" };
  // Bitmap separation is prompt-driven. Only the vector mode has a wire task.
  if (!transparent && mode !== "bitmap_layers") body.task = SVG;
  if (b.seed !== undefined && !Number.isInteger(b.seed)) throw new Error("invalid seed");
  for (const key of ["size", "background", "output_format", "seed"]) {
    if (b[key] !== undefined) body[key] = b[key];
  }
  if (b.image !== undefined && b.images !== undefined) throw new Error("Use either image or images");
  const images = b.images !== undefined ? b.images : b.image === undefined ? [] : [b.image];
  if (!Array.isArray(images) || images.length > 14) throw new Error("Expected up to 14 reference images");
  for (const url of images) {
    if (typeof url !== "string" || !(/^https:\/\/[^\s]+$/i.test(url) && !/\.svg(?:[?#]|$)/i.test(url) ||
      /^data:image\/(png|jpeg|webp);base64,[A-Za-z0-9+/]+=*$/i.test(url))) throw new Error("Use HTTPS or data URLs for raster images");
  }
  if (ctx.operation === "edit" && !images.length) throw new Error("images required for editing");
  if (images.length) body.images = images;
  return { kind: "submit", model: MODEL, action: images.length ? "image_edit" : "image_generation", requestBody: body };
}

export function extractUsage(ctx) {
  return ctx.usagePurpose === "billing_ratios" ? {} : { jobs: 1 };
}

function endpoint(ctx) {
  const base = String(ctx.baseUrl || "").replace(/\/+$/, "");
  if (!/^https:\/\/([a-z0-9-]+\.)*cangyuansuanli\.cn$/i.test(base)) throw new Error("invalid channel host");
  return base + (ctx.action === "image_edit" ? "/v1/images/edits" : "/v1/images/generations");
}

export function buildSubmitRequest(ctx) {
  if (ctx.model !== MODEL) throw new Error("invalid model");
  return { method: "POST", url: endpoint(ctx), action: ctx.action,
    headers: { Authorization: "Bearer " + ctx.apiKey, "Content-Type": "application/json" },
    body: Object.assign({}, ctx.requestBody, { model: ROUTE }) };
}

export function parseSubmitResponse(ctx, response) {
  const body = response.body || {};
  const id = body.id || body.task_id;
  if (typeof id !== "string" || !id.trim()) throw new Error("Missing task ID");
  return { taskId: id, taskData: body, state: { vector: ctx.requestBody.task === SVG } };
}

export function buildQueryRequest(ctx) {
  return { method: "GET", url: endpoint(ctx) + "/" + encodeURIComponent(ctx.taskId),
    headers: { Authorization: "Bearer " + ctx.apiKey } };
}

function files(body) {
  return body && Array.isArray(body.data) ? body.data.filter(function (x) {
    return x && typeof x.url === "string" && /^https:\/\//i.test(x.url);
  }) : [];
}

export function parseTaskResult(ctx, body) {
  const state = String((body || {}).status || "").toLowerCase();
  if (["completed", "succeeded", "success"].includes(state)) {
    const out = files(body);
    if (!out.length || (ctx.state && ctx.state.vector && (out.length !== 2 ||
      /\.(png|jpe?g|webp)(?:[?#]|$)/i.test(out[0].url) || /\.svg(?:[?#]|$)/i.test(out[1].url)))) {
      return { status: "FAILURE", reason: "Missing expected output files" };
    }
    return { status: "SUCCESS", progress: "100%" };
  }
  if (["failed", "error", "expired", "cancelled", "canceled"].includes(state)) return { status: "FAILURE", reason: "Image generation failed (" + state + ")" };
  const status = ["queued", "pending", "submitted"].includes(state) ? "QUEUED" :
    ["processing", "running", "in_progress"].includes(state) ? "IN_PROGRESS" : "UNKNOWN";
  return { status: status, progress: String((body || {}).progress || 0) };
}

export function listArtifacts(task) {
  if (task.status !== "SUCCESS") return [];
  return files(task.data).map(function (item, i) {
    const out = { key: "image-" + (i + 1), type: "image" };
    if (task.state && task.state.vector) out.mimeType = i === 0 ? "image/svg+xml" : "image/png";
    return out;
  });
}

export function buildContentRequest(ctx) {
  const match = /^image-([1-9][0-9]*)$/.exec(ctx.artifactKey);
  const file = match && files(ctx.data)[Number(match[1]) - 1];
  if (!file) throw new Error("artifact_not_found");
  return { url: file.url, method: ctx.clientRequest.method, credentialless: true };
}

function render(ctx, task) {
  const states = { SUCCESS: "completed", FAILURE: "failed", IN_PROGRESS: "in_progress" };
  const out = { id: task.task_id, model: MODEL, object: "image.task", status: states[task.status] || "queued",
    progress: task.progress, created_at: task.created_at };
  if (task.status === "FAILURE") out.error = { message: "Image generation failed" };
  if (task.status === "SUCCESS") {
    out.data = files(task.data).map(function (_, i) {
      const file = (ctx.artifacts || {})["image-" + (i + 1)];
      if (!file || !file.url) throw new Error("artifact_not_found");
      return { url: file.url };
    });
  }
  return out;
}

export const native = { imageTask: render };
export const protocols = { openai_image: { decodeRequest: decode, render: render } };
