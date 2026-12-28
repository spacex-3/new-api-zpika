const IMAGE = "muse-image-2.0";
const SHORT = "muse-video-2.0";
const LONG = "muse-video-60s";
const VIDEO = [SHORT, LONG];

export const meta = {
  apiVersion: 1, key: "muse", name: "Muse", version: "1.0.0",
  author: { name: "Zpika" },
  description: { en: "Muse image and video generation", zh: "Muse 图像和视频生成" },
  models: [IMAGE, SHORT, LONG], fetchMode: "per_task",
  usageSchema: {
    jobs: { type: "number", unit: "count", description: { en: "Task unit price", zh: "任务单价" } },
  },
  usageProfiles: [{ models: [SHORT], schema: {
    seconds: { type: "number", unit: "second", description: { en: "Video second unit price", zh: "视频每秒单价" } },
  } }],
  routes: [
    { method: "GET", path: "/v1/images/generations/:task_id", type: "query", render: "imageTask" },
    { method: "GET", path: "/v1/images/edits/:task_id", type: "query", render: "imageTask" },
  ],
  protocols: [
    { name: "openai_image", models: [IMAGE], supports: ["sync", "background"] },
    { name: "openai_video", models: VIDEO },
  ],
};

function input(ctx) {
  const body = ctx.body && ctx.body.kind === "json" && ctx.body.value;
  if (!body || typeof body !== "object" || Array.isArray(body)) throw new Error("JSON object required");
  if (typeof body.prompt !== "string" || !body.prompt.trim()) throw new Error("prompt is required");
  if (body.n !== undefined && body.n !== 1) throw new Error("n must be 1");
  return body;
}

function copyOptions(from, to, names) {
  for (const name of names) {
    if (from[name] === undefined) continue;
    if (!["string", "number", "boolean"].includes(typeof from[name])) throw new Error("invalid " + name);
    to[name] = from[name];
  }
}

function media(url, image) {
  if (typeof url === "string" && (/^https:\/\/[^\s]+$/i.test(url) ||
    (image && /^data:image\/(png|jpeg|webp);base64,[A-Za-z0-9+/]+=*$/i.test(url)))) return url;
  throw new Error("Use HTTPS media URLs or image data URLs");
}

function refs(items, max, image) {
  if (!Array.isArray(items) || items.length > max) throw new Error("Expected an array of at most " + max + " references");
  return items.map(function (url) { return media(url, image); });
}

function decodeImage(ctx) {
  const b = input(ctx);
  if (ctx.model !== IMAGE) throw new Error("unsupported image model");
  if (b.background === "transparent") throw new Error("Transparent output is unavailable");
  if (b.size !== undefined && !["1:1", "16:9", "9:16", "4:3", "3:4", "3:2", "2:3"].includes(b.size)) throw new Error("invalid size ratio");
  const body = { model: IMAGE, prompt: b.prompt, n: 1, "async": true, response_format: "url" };
  copyOptions(b, body, ["size", "style", "negative_prompt", "seed", "output_format"]);
  if (b.images !== undefined || b.image !== undefined) {
    body.images = refs(b.images === undefined ? [b.image] : b.images, 10, true);
  }
  const edit = body.images && body.images.length;
  if (ctx.operation === "edit" && !edit) throw new Error("images required for editing");
  return { kind: "submit", model: IMAGE, action: edit ? "image_edit" : "image_generation", requestBody: body };
}

function duration(model, value) {
  const short = model === SHORT;
  if (value === undefined) return short ? 4 : 60;
  if (!Number.isInteger(value) || value < (short ? 4 : 1) || value > (short ? 30 : 60)) {
    throw new Error(short ? "duration must be 4–30 whole seconds" : "duration must be 1–60 whole seconds");
  }
  return value;
}

function decodeVideo(ctx) {
  const b = input(ctx);
  const model = ctx.model;
  if (!VIDEO.includes(model)) throw new Error("unsupported video model");
  const short = model === SHORT;
  if (b.seconds !== undefined && b.duration !== undefined && b.seconds !== b.duration) throw new Error("seconds and duration must agree");
  const body = { model: model, prompt: b.prompt, duration: duration(model, b.duration === undefined ? b.seconds : b.duration) };
  if (b.aspect_ratio !== undefined && !["16:9", "9:16", "1:1", "4:3", "3:4"].includes(b.aspect_ratio) &&
    !(short && b.aspect_ratio === "21:9")) throw new Error("unsupported aspect_ratio");
  if (!short && (b.previous_video !== undefined || b.reference_audios !== undefined)) {
    throw new Error("For 60s continuation use reference_videos without reference_audios");
  }
  copyOptions(b, body, ["aspect_ratio", "style", "style_preset", "custom_style", "skill_preset", "custom_skill",
    "camera_movement", "mute_voice", "negative_prompt", "seed"]);
  for (const key of ["first_image_url", "last_image_url", "previous_video"]) {
    if (b[key] !== undefined) body[key] = media(b[key], key !== "previous_video");
  }
  if (b.reference_image_urls !== undefined) body.reference_image_urls = refs(b.reference_image_urls, short ? 20 : 4, true);
  if (b.reference_videos !== undefined) body.reference_videos = refs(b.reference_videos, short ? 5 : 1, false);
  if (b.reference_audios !== undefined) body.reference_audios = refs(b.reference_audios, 5, false);
  const image = body.first_image_url || body.last_image_url || (body.reference_image_urls && body.reference_image_urls.length);
  return { kind: "submit", model: model, action: image ? "image_to_video" : "text_to_video", requestBody: body };
}

// Only the short video has a duration multiplier. The other two are flat per job.
export function extractUsage(ctx) {
  if (ctx.usagePurpose === "billing_ratios") return {};
  if (ctx.model !== SHORT) return { jobs: 1 };
  return { seconds: duration(SHORT, ctx.requestBody.duration) };
}

function endpoint(ctx) {
  const base = String(ctx.baseUrl || "").replace(/\/+$/, "");
  if (!/^https:\/\/([a-z0-9-]+\.)*cangyuansuanli\.cn$/i.test(base)) throw new Error("invalid channel host");
  if (VIDEO.includes(ctx.model)) return base + "/v1/videos";
  if (ctx.model !== IMAGE) throw new Error("unsupported Muse model");
  return base + (ctx.action === "image_edit" ? "/v1/images/edits" : "/v1/images/generations");
}

export function buildSubmitRequest(ctx) {
  const body = ctx.requestBody;
  if (ctx.model !== body.model) throw new Error("model mismatch");
  return { url: endpoint(ctx), method: "POST", action: ctx.action, body: body,
    headers: { Authorization: "Bearer " + ctx.apiKey, "Content-Type": "application/json" } };
}

export function parseSubmitResponse(ctx, response) {
  const body = response.body || {};
  const id = body.id || body.task_id;
  if (typeof id !== "string" || !id.trim()) throw new Error("Missing task ID");
  return { taskId: id, taskData: body };
}

export function buildQueryRequest(ctx) {
  return { method: "GET", url: endpoint(ctx) + "/" + encodeURIComponent(ctx.taskId),
    headers: { Authorization: "Bearer " + ctx.apiKey } };
}

function source(data, video) {
  const first = data && Array.isArray(data.data) && data.data[0];
  const url = (video && data && data.video_url) || (first && first.url);
  return typeof url === "string" && /^https:\/\//.test(url) ? url : "";
}

export function parseTaskResult(ctx, body) {
  const state = String((body || {}).status || "").toLowerCase();
  if (["completed", "succeeded", "success"].includes(state)) {
    const url = source(body, VIDEO.includes(ctx.model));
    if (!url) return { status: "FAILURE", reason: "Missing output file" };
    return { status: "SUCCESS", progress: "100%", url: url };
  }
  if (["failed", "error", "expired", "cancelled", "canceled"].includes(state)) {
    return { status: "FAILURE", reason: "Muse generation failed (" + state + ")" };
  }
  const status = ["queued", "pending", "submitted"].includes(state) ? "QUEUED" :
    ["processing", "running", "in_progress"].includes(state) ? "IN_PROGRESS" : "UNKNOWN";
  return { status: status, progress: String((body || {}).progress || 0) };
}

export function listArtifacts(task) {
  if (task.status !== "SUCCESS") return [];
  const video = ["text_to_video", "image_to_video"].includes(task.action) || VIDEO.includes((task.data || {}).model) || !!(task.data || {}).video_url;
  if (!source(task.data, video)) return [];
  return video ? [{ key: "video", type: "video", mimeType: "video/mp4" }] : [{ key: "image-1", type: "image" }];
}

export function buildContentRequest(ctx) {
  const key = ctx.artifactKey;
  const url = source(ctx.data, key === "video");
  if (!url || !["image-1", "video"].includes(key)) throw new Error("artifact_not_found");
  return { url: url, method: ctx.clientRequest.method, credentialless: true };
}

function render(ctx, task) {
  const video = VIDEO.includes(ctx.model) || VIDEO.includes((task.data || {}).model);
  const states = { SUCCESS: "completed", FAILURE: "failed", IN_PROGRESS: "in_progress" };
  const out = { id: task.task_id, model: video ? (ctx.model || task.data.model) : IMAGE, object: video ? "video" : "image.task",
    status: states[task.status] || "queued", progress: task.progress, created_at: task.created_at };
  if (task.status === "FAILURE") out.error = { message: task.fail_reason || "Muse generation failed" };
  if (task.status === "SUCCESS") {
    const file = (ctx.artifacts || {})[video ? "video" : "image-1"];
    if (!file || !file.url) throw new Error("artifact_not_found");
    out.data = [{ url: file.url }];
    if (video) out.video_url = file.url;
  }
  return out;
}

export const native = { imageTask: render };
export const protocols = {
  openai_image: { decodeRequest: decodeImage, render: render },
  openai_video: { decodeRequest: decodeVideo, render: render },
};
