# Grok Video 接入说明

本文面向 `multimodal.vibelearning.top` 的下游客户，重点覆盖：

- 推荐模型怎么选
- 固定时长包装模型怎么调
- 任务查询怎么轮询
- 哪些参数一定要传
- 哪些行为会踩坑

## 上游链路

- 提交任务: `POST https://zz.erdogai.com/v1/videos`
- 查询任务: `GET https://zz.erdogai.com/v1/videos/{task_id}`
- 已验证模型:
  - `grok-imagine-video`
  - `grok-imagine-video-1.5-preview`

## 接入结论

在 `2026-06-03` 已直接验证:

- `GET /v1/models` 可返回上述两个视频模型
- `POST /v1/videos` 可成功创建异步任务
- `GET /v1/videos/{task_id}` 可正常轮询

注意:

- 原始模型 `grok-imagine-video` / `grok-imagine-video-1.5-preview` 都是按秒计费，不是按次计费
- `grok-imagine-video-1.5-preview` 当前实测不支持纯文生视频
- 只传 `prompt` 会返回:
  - `400`
  - `Text-to-video is not supported for this model.`
- 图生视频可正常创建，建议默认按 `image_url` 路径接入
- 通过 `multimodal` 站内兼容层调用时，`seconds` 建议传字符串
- `grok-imagine-video` 的多图请求当前实测传 `15` 会在提交回包里被规范成 `10`
- `grok-imagine-video` 多图请求建议在 `prompt` 里显式写 `<IMAGE_1>`、`<IMAGE_2>`
- `GET /v1/videos/{task_id}/content` 请直接用 `GET` 拉取，不要用 `HEAD` 预探测

模型差异:

- `grok-imagine-video`
  - 支持文生视频
  - 也可走图生视频
  - 支持 `reference_images`
  - 多图请求当前实测最大有效时长为 `10s`
  - 默认按秒计费: `0.05 USD / second`
- `grok-imagine-video-1.5-preview`
  - 当前只支持图生视频
  - 不支持纯文生视频
  - 请求里必须带 `image_url`、`image` 或 `images[0]`
  - 不支持 `reference_images` 多图参考
  - 当前已实测 `5s` 图生视频可正常出片
  - 默认按秒计费: `0.08 USD / second`

能力矩阵:

| 模型 | 文生视频 | 单图生视频 | 多图参考 |
| --- | --- | --- | --- |
| `grok-imagine-video` | 支持 | 支持 | 支持 |
| `grok-imagine-video-1.5-preview` | 不支持 | 支持 | 不支持 |

## new-api 接入方式

- 走现有 OpenAI Video 兼容路由:
  - `POST /v1/videos`
  - `GET /v1/videos/{task_id}`
  - `GET /v1/videos/{task_id}/content`
- 不新增常驻 adapter 服务
- 直接复用 `new-api` 异步任务框架

代码位置:

- 视频模型识别:
  - `common/model.go`
- xAI 任务适配器:
  - `relay/channel/task/xai/constants.go`
  - `relay/channel/task/xai/adaptor.go`
- 任务适配器注册:
  - `relay/relay_adaptor.go`
- 默认按秒计费:
  - `setting/billing_setting/tiered_billing.go`

## 计费规则

当前默认定价:

- `grok-imagine-video`: `0.05 USD / second`
- `grok-imagine-video-1.5-preview`: `0.08 USD / second`

实现方式:

- 使用 `tiered_expr`
- 表达式:

```txt
grok-imagine-video: tier("per_second", param("duration") * 0.05)
grok-imagine-video-1.5-preview: tier("per_second", param("duration") * 0.08)
```

兼容说明:

- 如果客户端传的是 `seconds`，适配器会在计费前规范化出 `duration`
- 模型广场可直接展示按秒价格

## 固定时长按次包装模型

为了给下游提供更直观的按次价格，推荐优先使用以下包装模型名：

- `grok-video-10s`
  - 上游模型: `grok-imagine-video`
  - 固定时长: `10s`
  - 按次价格: `0.5 USD / request`
- `grok-video-15s`
  - 上游模型: `grok-imagine-video`
  - 固定时长: `15s`
  - 按次价格: `0.75 USD / request`
- `grok-video-1.5-preview-10s`
  - 上游模型: `grok-imagine-video-1.5-preview`
  - 固定时长: `10s`
  - 按次价格: `0.8 USD / request`
- `grok-video-1.5-preview-15s`
  - 上游模型: `grok-imagine-video-1.5-preview`
  - 固定时长: `15s`
  - 按次价格: `1.2 USD / request`

包装模型行为:

- 仍然走相同的 `POST /v1/videos` / `GET /v1/videos/{task_id}` 链路
- 服务端会把包装模型自动映射到真实上游模型
- 服务端会强制覆盖请求里的 `seconds` / `duration`
- 因此下游即使传了别的秒数，也会按包装模型固定秒数提交

按次包装模型能力矩阵:

| 包装模型 | 对应上游 | 固定时长 | 能力限制 |
| --- | --- | --- | --- |
| `grok-video-10s` | `grok-imagine-video` | `10s` | 支持文生视频、单图生视频、多图参考 |
| `grok-video-15s` | `grok-imagine-video` | `15s` | 支持文生视频、单图生视频、多图参考 |
| `grok-video-1.5-preview-10s` | `grok-imagine-video-1.5-preview` | `10s` | 只支持单图生视频，必须传起始图 |
| `grok-video-1.5-preview-15s` | `grok-imagine-video-1.5-preview` | `15s` | 只支持单图生视频，必须传起始图 |

推荐选择:

- 只想做图生视频，优先用 `grok-video-1.5-preview-10s` 或 `grok-video-1.5-preview-15s`
- 需要纯文生视频，使用 `grok-video-10s` 或 `grok-video-15s`
- 需要多图参考，使用 `grok-video-10s` 或 `grok-video-15s`，并在 `prompt` 中显式写 `<IMAGE_1>`、`<IMAGE_2>`

支持比例:

- `auto`
- `1:1`
- `16:9`
- `9:16`
- `4:3`
- `3:4`
- `3:2`
- `2:3`

推荐写法:

- 优先传 `aspect_ratio` + `resolution`
- `resolution` 当前推荐使用 `720p`
- 如果客户端只能传 `size`，可用 `1280x720` 表示横屏 `16:9`，`720x1280` 表示竖屏 `9:16`
- `grok-video-1.5-preview-*` 是图生视频模型，建议输出比例尽量和输入图方向一致

## 按次模型对接规范

推荐给客户的接法:

1. 优先使用固定时长包装模型，不直接把按秒原始模型暴露给终端客户。
2. 把 `model` 当成固定套餐名使用，不要把包装模型当成“可变秒数模型”。
3. `grok-video-10s` / `grok-video-15s` 可做文生视频，也可做图生视频。
4. `grok-video-1.5-preview-10s` / `grok-video-1.5-preview-15s` 只能做单图生视频，必须传起始图。
5. 包装模型即使传了 `seconds` 或 `duration`，服务端也会忽略并覆盖成固定秒数。

推荐字段约束:

- `grok-video-10s`
  - 必填: `model`, `prompt`
  - 可选: `image_url`, `reference_images`, `aspect_ratio`, `resolution`, `size`
- `grok-video-15s`
  - 必填: `model`, `prompt`
  - 可选: `image_url`, `reference_images`, `aspect_ratio`, `resolution`, `size`
- `grok-video-1.5-preview-10s`
  - 必填: `model`, `prompt`, `image_url`
  - 可选: `aspect_ratio`, `resolution`, `size`
  - 不建议传: `reference_images`
- `grok-video-1.5-preview-15s`
  - 必填: `model`, `prompt`, `image_url`
  - 可选: `aspect_ratio`, `resolution`, `size`
  - 不建议传: `reference_images`

不建议的接法:

- 不要把 `grok-video-1.5-preview-*` 当文生视频模型调用。
- 不要给 `grok-video-1.5-preview-*` 传多张参考图并期待做多图融合。
- 不要依赖包装模型里传入的 `seconds` 作为最终执行秒数判断。

示例:

```bash
curl https://multimodal.vibelearning.top/v1/videos \
  -H 'Authorization: Bearer sk-REPLACE_WITH_SITE_KEY' \
  -H 'Content-Type: application/json' \
  --data '{
    "model": "grok-video-1.5-preview-15s",
    "prompt": "Animate the portrait with gentle eye movement and soft hair motion.",
    "image_url": "https://example.com/input.jpg",
    "seconds": "5",
    "size": "1280x720"
  }'
```

上面的请求最终仍会按 `15s` 固定时长提交到上游。

按次文生视频示例:

```bash
curl https://multimodal.vibelearning.top/v1/videos \
  -H 'Authorization: Bearer sk-REPLACE_WITH_SITE_KEY' \
  -H 'Content-Type: application/json' \
  --data '{
    "model": "grok-video-10s",
    "prompt": "A silver train cutting through a snowy mountain pass at dawn, cinematic camera movement.",
    "aspect_ratio": "16:9",
    "resolution": "720p"
  }'
```

按次单图生视频示例:

```bash
curl https://multimodal.vibelearning.top/v1/videos \
  -H 'Authorization: Bearer sk-REPLACE_WITH_SITE_KEY' \
  -H 'Content-Type: application/json' \
  --data '{
    "model": "grok-video-1.5-preview-10s",
    "prompt": "Animate the portrait with natural blinking, a subtle head turn, and gentle hair movement.",
    "image_url": "https://example.com/input.jpg",
    "size": "1280x720"
  }'
```

按次多图参考示例:

```bash
curl https://multimodal.vibelearning.top/v1/videos \
  -H 'Authorization: Bearer sk-REPLACE_WITH_SITE_KEY' \
  -H 'Content-Type: application/json' \
  --data '{
    "model": "grok-video-15s",
    "prompt": "The face of <IMAGE_1> wearing the red jacket from <IMAGE_2>, looking at camera, portrait shot.",
    "reference_images": [
      {"url": "https://example.com/character.webp"},
      {"url": "https://example.com/jacket.jpg"}
    ],
    "aspect_ratio": "9:16",
    "resolution": "720p"
  }'
```

## 对外调用流程

标准调用流程:

1. `POST /v1/videos` 创建任务
2. 读取响应中的 `task_id`
3. 轮询 `GET /v1/videos/{task_id}` 直到 `completed=true`
4. 成功后读取 `video_url`
5. 或使用 `GET /v1/videos/{task_id}/content` 直接取视频流

建议轮询频率:

- 每 5-10 秒轮询一次即可
- 不要 1 秒 1 次高频刷接口

## 请求格式

推荐最小请求:

```json
{
  "model": "grok-imagine-video-1.5-preview",
  "prompt": "Animate the character with subtle blinking, a slight head turn, and gentle hair movement. Keep the framing stable and cinematic.",
  "image_url": "https://example.com/input.jpg",
  "seconds": "5",
  "size": "1280x720"
}
```

多图参考请求:

```json
{
  "model": "grok-imagine-video",
  "prompt": "The face of <IMAGE_1> wearing the red jacket from <IMAGE_2>, looking at camera, portrait shot. Keep the identity from <IMAGE_1> and transfer the clothing from <IMAGE_2>.",
  "reference_images": [
    {
      "url": "https://example.com/character.webp"
    },
    {
      "url": "https://example.com/jacket.jpg"
    }
  ],
  "seconds": "15",
  "aspect_ratio": "9:16",
  "resolution": "720p"
}
```

实测提交回包:

```json
{
  "model": "grok-imagine-video",
  "status": "queued",
  "seconds": "10",
  "size": "720x1280"
}
```

兼容别名:

- 如果没有 `image_url`，适配器会尝试从以下字段补齐:
  - `image`
  - `images[0]`

不建议依赖:

- 不建议只传 `image` 或 `images[0]`，虽然兼容层会补，但对客户最好还是直接传 `image_url`
- 不建议给固定时长包装模型再传自定义 `seconds` 作为业务逻辑判断，因为最终以上游提交秒数为准
- 不建议给 `grok-imagine-video-1.5-preview` 或其包装模型传 `reference_images`

## 上游响应特征

创建任务响应示例:

```json
{
  "id": "task_xxx",
  "task_id": "task_xxx",
  "object": "video",
  "model": "grok-imagine-video-1.5-preview",
  "status": "queued",
  "progress": 0,
  "seconds": "5",
  "size": "1280x720"
}
```

查询完成响应示例:

```json
{
  "id": "task_xxx",
  "model": "grok-imagine-video-1.5-preview",
  "object": "video",
  "progress": 100,
  "seconds": "5",
  "status": "completed",
  "video": {
    "duration": 5,
    "respect_moderation": true,
    "url": "https://..."
  }
}
```

注意:

- 最终视频地址在 `video.url`
- 适配器已把这个字段映射回本地任务结果
- 因此 `GET /v1/videos/{task_id}/content` 可以继续走本地代理逻辑

## 对外调用示例

```bash
curl https://multimodal.vibelearning.top/v1/videos \
  -H 'Authorization: Bearer sk-REPLACE_WITH_SITE_KEY' \
  -H 'Content-Type: application/json' \
  --data '{
    "model": "grok-imagine-video-1.5-preview",
    "prompt": "A tiger running across a grassland, cinematic daylight.",
    "image_url": "https://example.com/input.jpg",
    "seconds": "5",
    "size": "1280x720"
  }'
```

查询:

```bash
curl https://multimodal.vibelearning.top/v1/videos/task_xxx \
  -H 'Authorization: Bearer sk-REPLACE_WITH_SITE_KEY'
```

取视频内容:

```bash
curl https://multimodal.vibelearning.top/v1/videos/task_xxx/content \
  -H 'Authorization: Bearer sk-REPLACE_WITH_SITE_KEY' \
  -o result.mp4
```

## 常见坑位

1. `grok-imagine-video-1.5-preview` 不是纯文生视频模型，必须带图。
2. `grok-imagine-video-1.5-preview` 也不是多图参考模型，不要传 `reference_images` 期待做多图融合。
3. 固定时长包装模型会覆盖你传入的 `seconds` / `duration`。
4. `grok-imagine-video` 多图参考当前实测即使传 `15`，提交回包也可能被规范成 `10`。
5. 多图参考如果不在 `prompt` 中显式写 `<IMAGE_1>`、`<IMAGE_2>`，上游可能偏向最后一张图。
6. `GET /v1/videos/{task_id}/content` 用 `GET`，不要先发 `HEAD`。
7. 如果只想给客户一个稳定按次价格入口，优先发固定时长包装模型，不要直接发按秒原始模型。
