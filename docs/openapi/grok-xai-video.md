# Grok Video 接入说明

本文描述 `multimodal.vibelearning.top` 当前自营号池链路。旧外部渠道的实测结论不再作为当前行为依据。

## 当前状态（2026-07-12）

- 当前唯一启用的 Grok 渠道是自营号池渠道。
- 旧 Grok 视频渠道已停用。
- rc20 已适配当前 xAI Video API 协议：
  - 创建：上游 `POST /v1/videos/generations`
  - 创建响应：读取 `request_id`
  - 查询：上游 `GET /v1/videos/{request_id}`
  - 成功状态：`done`
  - 失败状态：`failed`、`expired`
- 对外仍保持稳定兼容接口：
  - `POST /v1/videos`
  - `GET /v1/videos/{task_id}`
  - `GET /v1/videos/{task_id}/content`
- 当前号池已有可用的 xAI 视频账号。生产限额测试已验证基础模型文生视频和 1.5 单图生视频均能正常完成并返回成片地址。

## 为什么旧文档不再适用

旧适配器针对历史渠道存在以下假设：

- 创建请求发送到上游 `/v1/videos`
- 创建响应包含 `id` 或 `task_id`
- 同时向上游发送 `seconds` 与 `duration`

当前自营号池采用现行 xAI 契约：

- 创建路径是 `/v1/videos/generations`
- 创建响应字段是 `request_id`
- `seconds` 被视为 `duration` 的兼容别名；同时发送二者会触发重复字段错误

因此公开兼容层会把旧字段规范化后再转发，而不是把原始请求直接透传到号池。

## 支持的公开模型

原始按秒模型：

- `grok-imagine-video`
- `grok-imagine-video-1.5-preview`

固定时长包装模型：

- `grok-video-10s` → `grok-imagine-video`，固定 10 秒
- `grok-video-15s` → `grok-imagine-video`，固定 15 秒
- `grok-video-1.5-preview-10s` → `grok-imagine-video-1.5-preview`，固定 10 秒
- `grok-video-1.5-preview-15s` → `grok-imagine-video-1.5-preview`，固定 15 秒

`grok-imagine-video-1.5-preview` 是当前 `grok-imagine-video-1.5` 的兼容别名，只支持图生视频。

## 请求规范化

### 时长

- 推荐使用数字型 `duration`。
- 公开接口仍兼容字符串型 `seconds`，但转发号池前会统一成一个数字型 `duration`。
- 不要同时依赖 `seconds` 与 `duration`。
- 固定包装模型会覆盖调用方传入的时长。

### 图片

公开接口接受：

```json
{
  "image_url": "https://example.com/input.png"
}
```

转发自营号池时会规范成：

```json
{
  "image": {
    "url": "https://example.com/input.png"
  }
}
```

`images` 单元素数组也可兼容成单图；多元素数组会规范成 `reference_images`。

### 多图参考

推荐直接使用当前 xAI 结构：

```json
{
  "reference_images": [
    {"url": "https://example.com/subject.png"},
    {"url": "https://example.com/style.png"}
  ]
}
```

每项可使用 `url` 或 `file_id`。当前号池尚未重新验证最终多图成片效果。

### 尺寸

推荐使用：

```json
{
  "aspect_ratio": "16:9",
  "resolution": "720p"
}
```

公开接口继续兼容常见 `size`：

- `1280x720` → `16:9` + `720p`
- `720x1280` → `9:16` + `720p`
- `854x480` → `16:9` + `480p`
- `480x854` → `9:16` + `480p`
- `720x720` / `1024x1024` → `1:1` + `720p`

## 调用示例

### 固定 10 秒文生视频

```bash
curl https://multimodal.vibelearning.top/v1/videos \
  -H 'Authorization: Bearer sk-REPLACE_WITH_SITE_KEY' \
  -H 'Content-Type: application/json' \
  --data '{
    "model": "grok-video-10s",
    "prompt": "A calm ocean horizon at sunrise, static camera, gentle waves.",
    "aspect_ratio": "16:9",
    "resolution": "720p"
  }'
```

### 原始模型按秒调用

```json
{
  "model": "grok-imagine-video",
  "prompt": "A tiger running across a grassland, cinematic daylight.",
  "duration": 10,
  "aspect_ratio": "16:9",
  "resolution": "720p"
}
```

### 1.5 单图生视频

```json
{
  "model": "grok-video-1.5-preview-10s",
  "prompt": "Animate the portrait with natural blinking and gentle hair movement.",
  "image_url": "https://example.com/input.png",
  "aspect_ratio": "16:9",
  "resolution": "720p"
}
```

## 对外任务生命周期

创建成功后返回本地任务 ID：

```json
{
  "id": "task_xxx",
  "task_id": "task_xxx",
  "model": "grok-video-10s",
  "status": "queued",
  "progress": 0,
  "seconds": "10",
  "query_endpoint": "/v1/videos/task_xxx"
}
```

客户端每 5–10 秒轮询一次：

```bash
curl https://multimodal.vibelearning.top/v1/videos/task_xxx \
  -H 'Authorization: Bearer sk-REPLACE_WITH_SITE_KEY'
```

对外状态统一为：

- `queued`
- `processing`
- `completed`
- `failed`

成功后使用带鉴权的客户端请求 `/v1/videos/{task_id}/content`，不要用浏览器裸地址或 `HEAD` 预探测。

## 计费与失败退款

- 原始模型继续按秒计费。
- 固定包装模型按次预扣。
- 分组倍率和模型价格来自运行时配置，公开价格页是最终依据。
- 2026-07-12 的自营号池复测中，`grok-video-10s` 成功完成并计费 0.33 美元，`grok-video-1.5-preview-10s` 成功完成并计费 0.44 美元；两项合计 0.77 美元。
- 客户端遇到提交或任务失败时应查询原任务，不要盲目重复提交。

## 测试 Key 约束

- 所有生产测试 Key 必须归属 role 100 的超管账号。
- 必须关闭无限额度。
- 必须限制允许模型与分组。
- 必须设置短期有效期和明确美元预算。
- 测试结束后立即停用并清理明文凭据。
- 禁止使用客户 Key 做生产验证。

## 当前验证结果

2026-07-12 使用超管名下、关闭无限额度、限制模型且总预算 2 美元的临时 Key 完成生产验证：

- 公开请求规范化正确
- 自营渠道选择正确
- 当前 xAI 创建与查询协议正确
- 本地任务轮询正确
- 基础模型 `grok-video-10s` 文生视频完成，固定时长 10 秒，进度 100%
- 1.5 模型 `grok-video-1.5-preview-10s` 单图生视频完成，固定时长 10 秒，进度 100%
- 两项均由自营渠道处理，并返回可用的成片地址
- 失败退款机制已由此前无可用账号时的测试确认

多图参考最终成片尚未在当前号池重新验证。不要据此推断多图时长或方向字段的实际行为。
