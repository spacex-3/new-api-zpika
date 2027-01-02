// Standalone upload plugin derived from seedance-select 1.0.0; not factory-enabled.
// Provider contract: /docs/seedance-jimeng.html (2026-12-31).
const VIDEO_MODELS = {
  "doubao-seedance-2-0-260128": { resolutions: ["480p", "720p", "1080p", "4k"], maxDuration: 15 },
  "doubao-seedance-2-0-fast-260128": { resolutions: ["480p", "720p"], maxDuration: 15 },
  "doubao-seedance-2-0-mini-260615": { resolutions: ["480p", "720p"], maxDuration: 15 },
  "doubao-seedance-2-5-260628": { resolutions: ["480p", "720p", "1080p"], maxDuration: 30 },
};
const JIMENG_MODELS = {
  "doubao-seedance-2-0-260128": "seedance-jimeng-2.0",
  "doubao-seedance-2-0-fast-260128": "seedance-jimeng-fast",
  "doubao-seedance-2-0-mini-260615": "seedance-jimeng-mini",
  "doubao-seedance-2-5-260628": "seedance-jimeng-2.5",
};
const MODELS = Object.keys(VIDEO_MODELS);
const ALL_RESOLUTIONS = ["480p", "720p", "1080p", "4k"];
const DEFAULT_PROFILE = { resolutions: ALL_RESOLUTIONS, maxDuration: 30 };

function usageSchema(profile) {
  return {
    tokens: {
      type: "number",
      unit: "token",
      description: { en: "Video generation token unit price", zh: "视频生成 Token 单价" },
    },
    output_seconds: {
      type: "number",
      unit: "second",
      description: { en: "Video generation unit price", zh: "视频生成单价" },
    },
    reference_seconds: {
      type: "number",
      unit: "second",
      description: { en: "Reference video unit price", zh: "参考视频单价" },
    },
    resolution: {
      enum: profile.resolutions,
      description: { en: "Output video resolution", zh: "输出视频分辨率" },
    },
    video_input: {
      enum: ["none", "video"],
      enumLabels: {
        none: { en: "No reference video", zh: "无参考视频" },
        video: { en: "With reference video", zh: "有参考视频" },
      },
      description: { en: "Reference video input", zh: "参考视频输入" },
    },
  };
}

function usageExamples(profile) {
  return [{
    label: "720p · " + profile.maxDuration + "s",
    facts: {
      tokens: profile.maxDuration * 21600,
      output_seconds: profile.maxDuration,
      reference_seconds: 0,
      resolution: "720p",
      video_input: "none",
    },
  }];
}

const DIMENSION_HOST = "dimensions.example.invalid";

export const meta = {
  apiVersion: 1,
  key: "seedance-jimeng",
  name: "渠道 6",
  icon: "Doubao.Color",
  description: {
    en: "Video generation, editing and extension",
    zh: "视频生成、编辑与延长",
  },
  version: "1.0.4",
  allowedHosts: [DIMENSION_HOST],
  author: { name: "QuantumNous" },
  baseUrl: "https://zexitongxue.com",
  models: MODELS,
  fetchMode: "per_task",
  requiredCapabilities: ["duration-auto@1"],
  usageSchema: usageSchema(DEFAULT_PROFILE),
  usageExamples: usageExamples(DEFAULT_PROFILE),
  usageProfiles: MODELS.map(function (model) {
    return { models: [model], schema: usageSchema(VIDEO_MODELS[model]), examples: usageExamples(VIDEO_MODELS[model]) };
  }),
  routes: [
    { method: "POST", path: "/v1/video/generations", type: "submit", decode: "createArkTask", render: "arkTaskCreated", models: MODELS },
    { method: "GET", path: "/v1/video/generations/:task_id", type: "query", render: "arkTaskStatus" },
    { method: "POST", path: "/api/v3/contents/generations/tasks", type: "submit", decode: "createArkTask", render: "arkTaskCreated", models: MODELS },
    { method: "GET", path: "/api/v3/contents/generations/tasks/:task_id", type: "query", render: "arkTaskStatus" },
  ],
  protocols: [{ name: "openai_video", models: MODELS }],
};

function trimmed(value) {
  return String(value || "").trim();
}

function object(value) {
  return value && typeof value === "object" && !Array.isArray(value) ? value : {};
}

function publicStatus(status) {
  const names = {
    NOT_START: "queued",
    SUBMITTED: "queued",
    QUEUED: "queued",
    IN_PROGRESS: "in_progress",
    SUCCESS: "completed",
    FAILURE: "failed",
  };
  return names[String(status || "").toUpperCase()] || "queued";
}

function modelProfile(model) {
  const key = trimmed(model);
  if (VIDEO_MODELS[key]) return VIDEO_MODELS[key];
  for (const name of MODELS) if (JIMENG_MODELS[name] === key) return VIDEO_MODELS[name];
  return DEFAULT_PROFILE;
}

function validateResolution(value, model) {
  const profile = modelProfile(model);
  const resolution = trimmed(value || "720p").toLowerCase();
  if (!profile.resolutions.includes(resolution)) {
    throw new Error("resolution must be one of: " + profile.resolutions.join(", "));
  }
  return resolution;
}

function referenceItems(value) {
  return Array.isArray(value) ? value : value === undefined || value === null || value === "" ? [] : [value];
}

function referenceURL(item) {
  if (typeof item === "string") return trimmed(item);
  item = object(item);
  for (const value of [item.url, item.video_url, item.image_url, item.audio_url]) {
    if (typeof value === "string" && trimmed(value)) return trimmed(value);
    const nested = object(value);
    if (trimmed(nested.url)) return trimmed(nested.url);
  }
  return "";
}

function validateReferenceURLs(value, name) {
  for (const item of referenceItems(value)) {
    const url = referenceURL(item);
    if (!url || !/^https?:\/\//.test(url)) throw new Error(name + " must contain public HTTP or HTTPS URLs");
  }
}

function referenceType(item) {
  item = object(item);
  return trimmed(item.type || item.kind).toLowerCase();
}

function hasReference(payload) {
  for (const key of ["reference_image_urls", "reference_videos", "reference_audios", "video_urls", "image_urls", "references"]) {
    if (referenceItems(payload[key]).length > 0) return true;
  }
  if (trimmed(payload.first_image_url || payload.last_image_url)) return true;
  return Array.isArray(payload.content) && payload.content.some(function (item) { return referenceType(item) !== "text"; });
}

function arkMediaItem(type, role, url) {
  const item = { type: type, role: role };
  item[type] = { url: url };
  return item;
}

function arkContent(payload) {
  const content = [];
  const media = [];
  const explicitFields = [
    "reference_image_urls", "reference_videos", "reference_audios", "video_urls", "image_urls",
    "references", "first_image_url", "last_image_url",
  ];
  if (payload.content !== undefined && payload.content !== null) {
    if (!Array.isArray(payload.content)) throw new Error("metadata.content must be an array");
    if (explicitFields.some(function (key) { return payload[key] !== undefined && payload[key] !== null; })) {
      throw new Error("metadata.content cannot be combined with reference_* or first/last image fields");
    }
    for (const raw of payload.content) {
      const item = object(raw);
      const type = referenceType(item);
      if (type === "text") {
        if (trimmed(item.text)) content.push({ type: "text", text: item.text });
        continue;
      }
      const url = referenceURL(item);
      if (!url || !/^https?:\/\//.test(url)) throw new Error("metadata.content must contain public HTTP or HTTPS URLs");
      let role = trimmed(item.role).toLowerCase();
      if (!role && type === "image_url") role = "reference_image";
      if (!role && type === "video_url") role = "reference_video";
      if (!role && type === "audio_url") role = "reference_audio";
      if ((type === "image_url" && ["reference_image", "first_frame", "last_frame"].includes(role)) ||
          (type === "video_url" && role === "reference_video") ||
          (type === "audio_url" && role === "reference_audio")) {
        media.push(arkMediaItem(type, role, url));
      } else {
        throw new Error("metadata.content type and role do not match");
      }
    }
  } else {
    const fields = [
      ["reference_image_urls", "image_url", "reference_image"],
      ["image_urls", "image_url", "reference_image"],
      ["reference_videos", "video_url", "reference_video"],
      ["video_urls", "video_url", "reference_video"],
      ["reference_audios", "audio_url", "reference_audio"],
    ];
    for (const field of fields) {
      for (const value of referenceItems(payload[field[0]])) {
        const url = referenceURL(value);
        if (!url || !/^https?:\/\//.test(url)) throw new Error(field[0] + " must contain public HTTP or HTTPS URLs");
        media.push(arkMediaItem(field[1], field[2], url));
      }
    }
    for (const value of referenceItems(payload.references)) {
      const type = referenceType(value);
      const url = referenceURL(value);
      if (!url || !/^https?:\/\//.test(url)) throw new Error("references must contain public HTTP or HTTPS URLs");
      if (type === "image" || type === "image_url") media.push(arkMediaItem("image_url", "reference_image", url));
      else if (type === "video" || type === "video_url") media.push(arkMediaItem("video_url", "reference_video", url));
      else if (type === "audio" || type === "audio_url") media.push(arkMediaItem("audio_url", "reference_audio", url));
      else throw new Error("references type is not supported");
    }
    if (trimmed(payload.first_image_url)) {
      validateReferenceURLs([payload.first_image_url], "first_image_url");
      media.push(arkMediaItem("image_url", "first_frame", trimmed(payload.first_image_url)));
    }
    if (trimmed(payload.last_image_url)) {
      validateReferenceURLs([payload.last_image_url], "last_image_url");
      media.push(arkMediaItem("image_url", "last_frame", trimmed(payload.last_image_url)));
    }
  }

  const roles = media.map(function (item) { return item.role; });
  const firstFrames = roles.filter(function (role) { return role === "first_frame"; }).length;
  const lastFrames = roles.filter(function (role) { return role === "last_frame"; }).length;
  const ordinary = roles.filter(function (role) { return role !== "first_frame" && role !== "last_frame"; });
  if (firstFrames > 1 || lastFrames > 1) throw new Error("only one first_frame and one last_frame are allowed");
  if (lastFrames && !firstFrames) throw new Error("last_frame requires first_frame");
  if ((firstFrames || lastFrames) && ordinary.length) throw new Error("first/last frames cannot be combined with ordinary reference media");
  if (roles.includes("reference_audio") && !roles.includes("reference_image") && !roles.includes("reference_video")) {
    throw new Error("reference audio requires at least one reference image or video");
  }
  if (!content.length && trimmed(payload.prompt)) content.push({ type: "text", text: trimmed(payload.prompt) });
  if (!content.length) throw new Error("prompt or content text is required");
  return content.concat(media);
}

function videoURL(data) {
  data = object(data);
  const content = object(data.content);
  const result = object(data.result);
  const metadata = object(data.metadata);
  if (trimmed(metadata.url)) return trimmed(metadata.url);
  if (trimmed(data.url)) return trimmed(data.url);
  if (trimmed(content.video_url)) return trimmed(content.video_url);
  if (trimmed(result.url)) return trimmed(result.url);
  if (trimmed(data.video_url)) return trimmed(data.video_url);
  if (Array.isArray(data.data) && data.data.length > 0) {
    const first = object(data.data[0]);
    if (trimmed(first.video_url || first.url)) return trimmed(first.video_url || first.url);
  }
  const expires = Number(data.jm_video_url_expires_at || metadata.jm_video_url_expires_at);
  if (!expires || expires > utils.unixNow()) return trimmed(data.jm_video_url || metadata.jm_video_url);
  return "";
}

function taskData(task) {
  return object(task && task.data);
}

function publicVideoTask(ctx, task) {
  const output = {
    id: task.task_id, task_id: task.task_id, object: "video", model: ctx.model,
    status: publicStatus(task.status), progress: task.progress,
  };
  if (task.status === "SUCCESS") {
    const artifacts = object(ctx.artifacts);
    const url = trimmed(object(artifacts.video).url);
    if (url) {
      output.video_url = url;
      output.result = { url: url };
      output.content = { video_url: url };
    }
    const last = trimmed(object(artifacts.last_frame).url);
    if (last) output.last_frame_url = last;
  }
  if (task.status === "FAILURE") output.error = { message: publicError(task.fail_reason) };
  return output;
}

function publicError(message) {
  return trimmed(message).replace(/https?:\/\/[^\s]+|sk-[A-Za-z0-9_-]+/gi, "[redacted]")
    .replace(/seedance-jimeng[-.\w]*|zexitongxue(\.com)?/gi, "video") || "video generation failed";
}

function arkStatus(ctx, task) {
  const output = publicVideoTask(ctx, task);
  const result = { id: output.id, model: output.model, status: output.status };
  if (output.status === "in_progress") result.status = "running";
  if (output.status === "completed") {
    result.status = "succeeded";
    result.content = output.content || {};
    if (output.last_frame_url) result.content.last_frame_url = output.last_frame_url;
  }
  if (output.error) result.error = { code: "InternalServiceError", message: output.error.message };
  return result;
}

// Eligibility only. The submitted duration must cover even the longest
// billable reference (30s for 2.5, 15s otherwise) at fixed 24fps, with
// 5% pixel headroom. Recheck on changes to pricing or group multipliers.
// Reject during shared decoding so other eligible plugins can still serve it.
function checkVideoTier(payload, model) {
  const minimum = {
    "seedance-jimeng-2.5": { "480p": 26, "720p": 12, "1080p": 14 },
    "seedance-jimeng-2.0": { "480p": 13, "720p": 13, "1080p": 13, "4k": 10 },
    "seedance-jimeng-fast": { "480p": 15, "720p": 15 },
    "seedance-jimeng-mini": { "480p": 15, "720p": 15 },
  };
  const seconds = object(minimum[JIMENG_MODELS[model] || model])[payload.resolution];
  if (!seconds || payload.duration < seconds || !["16:9", "9:16"].includes(payload.ratio)) {
    throw new Error("unsupported reference video duration or ratio for this route");
  }
}

// Flatten before validating or deriving usage so nested parameters cannot change
// the billed resolution, duration or reference-video tier after reservation.
function normalizedPayload(body, model) {
  const payload = Object.assign({}, object(body.extra), object(body.metadata), body);
  delete payload.extra;
  delete payload.metadata;
  const aliases = {
    seconds: "duration", aspect_ratio: "ratio", generateAudio: "generate_audio", audio: "generate_audio",
    first_frame: "first_image_url", first_image: "first_image_url", first_frame_url: "first_image_url",
    start_frame: "first_image_url", image: "first_image_url",
    last_frame: "last_image_url", last_image: "last_image_url", last_frame_url: "last_image_url", end_frame: "last_image_url",
    reference_images: "reference_image_urls", referenceImages: "reference_image_urls", imageUrls: "image_urls",
    images: "image_urls", image_url: "image_urls",
    referenceVideos: "reference_videos", videoUrls: "video_urls", videos: "video_urls", video_url: "video_urls",
    referenceAudios: "reference_audios", audio_urls: "reference_audios", audioUrls: "reference_audios",
    audios: "reference_audios", audio_url: "reference_audios",
  };
  for (const key of Object.keys(aliases)) {
    if (payload[key] === undefined) continue;
    const target = aliases[key];
    const sameDuration = target === "duration" && Number(payload[target]) === Number(payload[key]);
    if (payload[target] !== undefined && !sameDuration && JSON.stringify(payload[target]) !== JSON.stringify(payload[key])) {
      throw new Error("conflicting fields: " + target + " and " + key);
    }
    payload[target] = payload[key];
    delete payload[key];
  }
  if (payload.callback_url !== undefined && payload.callback_url !== null) throw new Error("callback_url is not supported; query the task instead");
  if (payload.draft_task_id !== undefined || referenceItems(payload.content).some(function (item) { return referenceType(item) === "draft_task"; })) {
    throw new Error("draft upgrades are not supported by this plugin");
  }
  if (payload.draft !== undefined && payload.draft !== false) throw new Error("draft generation is not supported by this plugin");
  // Frames and duration are alternative length controls upstream. Do not allow
  // a hidden frames value to override the seconds reserved by this plugin.
  if (payload.frames !== undefined) throw new Error("use duration instead of frames");
  if (payload.size !== undefined) {
    const size = trimmed(payload.size).toLowerCase();
    const sizes = { "854x480": ["480p", "16:9"], "480x854": ["480p", "9:16"],
      "1280x720": ["720p", "16:9"], "720x1280": ["720p", "9:16"],
      "1920x1080": ["1080p", "16:9"], "1080x1920": ["1080p", "9:16"],
      "3840x2160": ["4k", "16:9"], "2160x3840": ["4k", "9:16"] };
    const dimensions = sizes[size];
    const resolution = dimensions ? dimensions[0] : size;
    if (payload.resolution !== undefined && trimmed(payload.resolution).toLowerCase() !== resolution) throw new Error("size conflicts with resolution");
    payload.resolution = resolution;
    if (dimensions && (payload.ratio === undefined || payload.ratio === "adaptive")) payload.ratio = dimensions[1];
    delete payload.size;
  }
  payload.resolution = validateResolution(payload.resolution, model);
  const duration = payload.duration === undefined ? 5 : Number(payload.duration);
  const maximum = modelProfile(model).maxDuration;
  if ((typeof payload.duration !== "number" && typeof payload.duration !== "string" && payload.duration !== undefined) ||
      !Number.isInteger(duration) || duration < 4 || duration > maximum) {
    throw new Error("duration must be an integer between 4 and " + maximum + "; automatic duration (-1) is not supported");
  }
  payload.duration = duration;
  if (payload.generate_audio !== undefined && typeof payload.generate_audio !== "boolean") throw new Error("generate_audio must be a boolean");
  if (payload.mode !== undefined) {
    if (payload.mode !== "video_edit") throw new Error("mode must be video_edit when provided");
    if (payload.omni_reference_task_type !== undefined && payload.omni_reference_task_type !== "edit") throw new Error("mode conflicts with omni_reference_task_type");
    payload.omni_reference_task_type = "edit";
  }
  if (payload.contract_version !== undefined && payload.contract_version !== "video-v1") throw new Error("contract_version must be video-v1");
  const mode = payload.omni_reference_task_type;
  if (mode !== undefined) {
    if (model !== "seedance-jimeng-2.5" && JIMENG_MODELS[model] !== "seedance-jimeng-2.5") throw new Error("omni_reference_task_type is only supported by Seedance 2.5");
    if (!["auto", "reference", "edit", "extend"].includes(mode)) throw new Error("invalid omni_reference_task_type");
  }
  payload.content = arkContent(payload);
  const videoCount = payload.content.filter(function (item) { return item.type === "video_url"; }).length;
  if ((mode === "edit" || mode === "extend") && !videoCount) throw new Error("edit and extend require a reference video");
  if ((model === "seedance-jimeng-mini" || JIMENG_MODELS[model] === "seedance-jimeng-mini") && videoCount && duration < 5) {
    throw new Error("Mini with reference video requires duration of at least 5 seconds");
  }
  // Keep adaptive images eligible until the selected channel can read the
  // first image header. Decoders run on every candidate and must do no I/O.
  if (payload.ratio === "adaptive" && !payload.content.some(function (item) { return item.type === "image_url"; })) {
    if (mode === "edit" || mode === "extend") delete payload.ratio;
    else if (!videoCount) payload.ratio = "16:9";
  }
  for (const key of ["prompt", "mode", "contract_version", "reference_image_urls", "reference_videos", "reference_audios",
    "video_urls", "image_urls", "references", "first_image_url", "last_image_url"]) delete payload[key];
  if (videoCount) checkVideoTier(payload, model);
  if (payload.ratio === undefined && hasReference(payload) && !payload.content.some(function (item) { return item.role === "first_frame"; }) && mode !== "edit" && mode !== "extend") payload.ratio = "16:9";
  const allowed = ["model", "content", "duration", "resolution", "ratio", "generate_audio", "return_last_frame",
    "seed", "watermark", "camera_fixed", "negative_prompt", "prompt_extend", "omni_reference_task_type"];
  for (const key of Object.keys(payload)) {
    if (!allowed.includes(key) && key !== "draft" && key !== "async" && key !== "fps") {
      throw new Error("unsupported video parameter");
    }
  }
  if (payload.fps !== undefined && payload.fps !== 24) throw new Error("video requires 24 fps");
  delete payload.fps;
  delete payload["async"];
  delete payload.draft;
  return payload;
}

function decodeRequest(ctx) {
  if (!ctx.body || ctx.body.kind !== "json") throw new Error("JSON body required");
  const body = ctx.body.value;
  if (!body || typeof body !== "object" || Array.isArray(body)) throw new Error("request body must be an object");
  const model = trimmed(ctx.model || body.model);
  if (!model) throw new Error("model is required");
  const payload = normalizedPayload(body, ctx.upstreamModel || model);
  return { kind: "submit", model: model, action: hasReference(payload) ? "image_to_video" : "text_to_video", requestBody: { payload: payload } };
}

export const native = {
  createArkTask: decodeRequest,
  arkTaskCreated: function (ctx, task) {
    return { id: task.task_id, model: ctx.model };
  },
  arkTaskStatus: arkStatus,
  error: function (ctx, error) { return { error: { code: error.code || "upstream_error", message: publicError(error.message) } }; },
};

export const protocols = {
  openai_video: { decodeRequest: decodeRequest, render: publicVideoTask },
};

function submittedPayload(ctx) {
  const model = trimmed(ctx.upstreamModel || ctx.model);
  const upstreamModel = JIMENG_MODELS[model] || model;
  if (!Object.values(JIMENG_MODELS).includes(upstreamModel)) throw new Error("unsupported video model mapping");
  return Object.assign({}, normalizedPayload(object(object(ctx.requestBody).payload), model), { model: upstreamModel });
}

// Deploy with the trusted image relay hostname in DIMENSION_HOST. The relay
// receives a per-channel verification key, never the provider credential.
function imageDimensions(url, apiKey) {
  if (!apiKey || !url.startsWith("https://") || url.length > 8192) return null;
  try {
    const source = utils.base64URL(url);
    if (source.length > 8192) return null;
    const stamp = String(utils.unixNow());
    const secret = utils.hmacSHA256("zpika/seedance/image-dimensions/v1", apiKey);
    const response = utils.fetch({
      method: "GET", url: "https://" + DIMENSION_HOST + "/v1/dimensions",
      headers: {
        "X-Reference-Source": source, "X-Reference-Timestamp": stamp,
        "X-Reference-Signature": utils.hmacSHA256("GET /v1/dimensions\n" + stamp + "\n" + source, secret),
      },
    });
    if (response.status !== 200) return null;
    const size = object(response.body);
    for (const n of [size.width, size.height]) {
      if (!Number.isInteger(n) || n < 1 || n > 65535) return null;
    }
    return size;
  } catch (e) {
    return null;
  }
}

// Older hosts include plugin identifiers in thrown errors. Request a static
// HTTP 400 without attaching provider headers, user input or media URLs.
function ratioError(reason) {
  return { method: "POST", url: "https://" + DIMENSION_HOST + "/v1/ratio-error/" + reason, body: {} };
}

const RATIOS = ["9:16", "3:4", "1:1", "4:3", "16:9", "21:9"];

export function buildSubmitRequest(ctx) {
  const payload = submittedPayload(ctx);
  if (payload.ratio === "adaptive") {
    let first = "", last = "";
    for (const item of payload.content) {
      if (item.role === "last_frame") last = item.image_url.url;
      if (item.role === "first_frame" || (!first && item.role === "reference_image")) first = item.image_url.url;
    }
    if (!first) return ratioError("invalid");
    const size = imageDimensions(first, ctx.apiKey);
    if (!size) return ratioError("unreadable");
    if (last && last !== first) {
      const end = imageDimensions(last, ctx.apiKey);
      if (!end) return ratioError("unreadable");
      if (size.width !== end.width || size.height !== end.height) return ratioError("frames");
    }
    let best = Infinity;
    for (const ratio of RATIOS) {
      const parts = ratio.split(":");
      const distance = Math.abs(Math.log((size.width / size.height) / (Number(parts[0]) / Number(parts[1]))));
      if (distance < best) {
        best = distance;
        payload.ratio = ratio;
      }
    }
  }
  if (payload.ratio !== undefined && !RATIOS.includes(payload.ratio)) return ratioError("invalid");
  if (payload.ratio === undefined && payload.content.some(function (item) { return item.role === "first_frame"; })) {
    return ratioError("invalid");
  }
  return {
    url: trimmed(ctx.baseUrl).replace(/\/+$/, "") + "/v1/videos",
    method: "POST",
    headers: { "Content-Type": "application/json", Accept: "application/json", Authorization: "Bearer " + ctx.apiKey },
    body: payload,
    action: ctx.action,
  };
}

export function parseSubmitResponse(ctx, response) {
  const body = object(response.body);
  const taskId = trimmed(body.id || body.task_id);
  if (!taskId) throw new Error("task_id is empty");
  const payload = submittedPayload(ctx);
  return { taskId: taskId, taskData: body, state: { resolution: payload.resolution } };
}

export function buildQueryRequest(ctx) {
  return {
    url: trimmed(ctx.baseUrl).replace(/\/+$/, "") + "/v1/videos/" + encodeURIComponent(ctx.taskId),
    method: "GET",
    headers: { Accept: "application/json", Authorization: "Bearer " + ctx.apiKey },
  };
}

export function parseTaskResult(ctx, body) {
  body = object(body);
  const status = String(body.status || "").toLowerCase();
  if (status === "not_start" || status === "submitted" || status === "queued" || status === "pending") return { status: "QUEUED", progress: String(body.progress === undefined ? 10 : body.progress) };
  if (status === "running" || status === "processing" || status === "in_progress") return { status: "IN_PROGRESS", progress: String(body.progress === undefined ? 50 : body.progress) };
  if (status === "success" || status === "succeeded" || status === "completed") {
    const url = videoURL(body) || "/v1/videos/" + encodeURIComponent(ctx.taskId) + "/content";
    return { status: "SUCCESS", progress: "100%", url: url };
  }
  if (status === "failure" || status === "failed" || status === "expired" || status === "cancelled") {
    return { status: "FAILURE", progress: "100%", reason: publicError(object(body.error).message || body.fail_reason || status) };
  }
  return { status: "UNKNOWN", reason: "unrecognized status: " + status };
}

export function listArtifacts(task) {
  if (task.status !== "SUCCESS") return [];
  const data = taskData(task);
  const artifacts = [];
  artifacts.push({ key: "video", type: "video", mimeType: "video/mp4" });
  if (trimmed(object(data.content).last_frame_url || data.last_frame_url)) artifacts.push({ key: "last_frame", type: "image" });
  return artifacts;
}

export function buildContentRequest(ctx) {
  const data = taskData(ctx);
  let url = ctx.artifactKey === "last_frame" ? trimmed(object(data.content).last_frame_url || data.last_frame_url) : videoURL(data);
  if (!url && ctx.artifactKey === "video" && ctx.upstreamTaskId) url = "/v1/videos/" + encodeURIComponent(ctx.upstreamTaskId) + "/content";
  if (!url || url.startsWith("//")) throw new Error("artifact_not_found");
  // A direct link is signed by the media provider. Never attach the channel key.
  const direct = url === trimmed(data.jm_video_url || object(data.metadata).jm_video_url);
  const base = trimmed(ctx.baseUrl).replace(/\/+$/, "");
  if (url.startsWith("/")) url = base + url;
  if (!direct && url.startsWith(base + "/")) {
    return { url: url, method: ctx.clientRequest.method, headers: { Authorization: "Bearer " + ctx.apiKey } };
  }
  return { url: url, method: ctx.clientRequest.method, credentialless: true };
}

// usage.reference_tokens is a procurement receipt (input plus output).
// It stays in task.data for reconciliation. Replacing the public quantity
// with it would change the customer's bill depending on routing.
// Keep the same output-duration conversion as SDJ. These are equivalent
// tokens, using the original MAI reservation's fixed 24fps resolution rates.
// They are not presented as measured upstream token consumption. Input video
// only selects the existing price tier; its duration is never added here.
function tokenRate(resolution) {
  if (resolution === "480p") return 9607.5;
  if (resolution === "1080p") return 48600;
  if (resolution === "4k") return 194400;
  return 21600;
}

export function extractUsage(ctx) {
  if (ctx.usagePurpose === "billing_ratios") return null;
  const payload = submittedPayload(ctx);
  return {
    tokens: payload.duration * tokenRate(payload.resolution),
    output_seconds: payload.duration,
    reference_seconds: 0,
    resolution: payload.resolution,
    video_input: payload.content.some(function (item) { return item.type === "video_url"; }) ? "video" : "none",
  };
}

export function extractUsageOnComplete(ctx, result, body) {
  body = object(body);
  if (!["completed", "succeeded", "success"].includes(trimmed(body.status).toLowerCase())) return {};
  const usage = object(body.usage);
  const billing = object(body.billing);
  const content = object(body.content);
  const resolution = trimmed(object(ctx.state).resolution || billing.resolution || content.resolution || body.resolution).toLowerCase();
  if (!modelProfile(ctx.upstreamModel || ctx.model).resolutions.includes(resolution)) return {};
  for (const value of [usage.output_video_duration, usage.billing_seconds, usage.seconds, billing.output_seconds, body.seconds]) {
    if (typeof value !== "number" && typeof value !== "string") continue;
    if (typeof value === "string" && !value.trim()) continue;
    const seconds = Number(value);
    if (!Number.isFinite(seconds) || seconds <= 0 || seconds > modelProfile(ctx.upstreamModel || ctx.model).maxDuration) continue;
    return { tokens: seconds * tokenRate(resolution), output_seconds: seconds, reference_seconds: 0, resolution: resolution };
  }
  // Missing or malformed duration retains the frozen reservation, never zero.
  return {};
}
