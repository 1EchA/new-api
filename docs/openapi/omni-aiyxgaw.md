# Omni `omni_flash-10s` 接入说明

## 上游链路

- 提交任务: `POST https://api.aiyxgaw.com/v1/videos`
- 查询任务: `GET https://video.aiyxgaw.com/v1/videos/{task_id}`
- 模型: `omni_flash-10s`

## 线上接入状态

- 站点: `https://multimodal.vibelearning.top`
- 对外模型: `omni_flash-10s`
- 对外分组: `omni`
- 对外渠道:
  - `channel_id = 9`
  - `name = omni-aiyxgaw`
  - `type = 58`
  - `base_url = https://api.aiyxgaw.com`
  - `task_query_base_url = https://video.aiyxgaw.com`

说明:

- 客户实际调用走 `multimodal` 站内 key，不直接暴露上游 key。
- `omni` 分组已经加入:
  - `GroupRatio`
  - `UserUsableGroups`
- `ModelPrice` 已加入 `omni_flash-10s`

## 实测结果

### 提交

使用 key 直连 `https://api.aiyxgaw.com/v1/videos`，可成功返回 `200`。

示例响应:

```json
{
  "id": "task_Mry1VJB0AcZa66kjNDy4zOIqj77Oym8O",
  "task_id": "task_Mry1VJB0AcZa66kjNDy4zOIqj77Oym8O",
  "object": "",
  "model": "",
  "status": "queued",
  "progress": 0,
  "created_at": 0
}
```

注意:

- Apifox 示例里是嵌套 `task` 结构。
- 实际上游返回是扁平顶层结构。
- new-api 适配器已兼容这两种返回。

### 查询

使用 `https://video.aiyxgaw.com/v1/videos/{task_id}` 可成功轮询状态。

注意:

- 查询接口不需要 Omni/NewAPI token。
- 查询结果里可能同时出现:
  - `task_id`
  - `upstream_task_id`
  - `local_task_id`
- 对外仍应统一暴露 new-api 本地任务 ID。

### 站内测试结果

在 `2026-06-02` 已用 `multimodal` 站内链路完成以下验证:

- `POST /v1/videos` 返回 `200`
- `GET /v1/videos/{task_id}` 返回 `200`
- `GET /v1/models` 可见 `omni_flash-10s`

示例本地任务:

- `task_8DpJ8xhphtZC4PY6J9ZDMrjLS1FPEVjI`
- `task_P0vFwD6279uw2PVdjNTGayap9qZnpVKM`

## new-api 渠道配置

渠道类型:

- `Omni` (`type = 58`)

推荐配置:

```json
{
  "name": "omni-aiyxgaw",
  "type": 58,
  "models": "omni_flash-10s",
  "base_url": "https://api.aiyxgaw.com",
  "group": "omni",
  "status": 1,
  "settings": "{\"task_query_base_url\":\"https://video.aiyxgaw.com\"}"
}
```

说明:

- `base_url` 只负责提交。
- `other_settings.task_query_base_url` 只负责轮询。
- 这是一个提交域名和查询域名分离的任务型上游，不能按普通 OpenAI 单域名方式接。

## 站内 Key 规范

建议:

- 单独给 Omni 建 token group: `omni`
- 不要和 `default`、`sd`、`image2-*` 混用
- 客户调用只走 `/v1/*` OpenAI 兼容接口

注意:

- `站内 key` 可调用:
  - `GET /v1/models`
  - `POST /v1/videos`
  - `GET /v1/videos/{task_id}`
- `站内 key` 不能调用 console 登录态接口:
  - `GET /api/user/self`
  - `GET /api/user/models`
  - `GET /api/user/self/groups`

原因:

- `/api/*` 这组接口校验的是站内用户 `access_token` / session。
- 对客户开放的 API key 应只文档化 `/v1/*` 能力。

## 请求格式

最小文本生视频请求:

```json
{
  "model": "omni_flash-10s",
  "prompt": "A calm ocean wave under golden sunset, cinematic, smooth camera movement.",
  "duration": 10,
  "aspect_ratio": "16:9"
}
```

图生视频请求:

```json
{
  "model": "omni_flash-10s",
  "prompt": "A calm ocean wave under golden sunset, cinematic, smooth camera movement.",
  "duration": 10,
  "aspect_ratio": "16:9",
  "image_url": "https://example.com/input.png"
}
```

兼容说明:

- new-api 适配器额外兼容内部别名:
  - `image`
  - `images[0]`
- 如果请求里没有 `image_url`，适配器会自动补到上游所需字段。

## 对外调用示例

列模型:

```bash
curl https://multimodal.vibelearning.top/v1/models \
  -H 'Authorization: Bearer sk-REPLACE_WITH_SITE_KEY'
```

文生视频:

```bash
curl https://multimodal.vibelearning.top/v1/videos \
  -H 'Authorization: Bearer sk-REPLACE_WITH_SITE_KEY' \
  -H 'Content-Type: application/json' \
  --data '{
    "model": "omni_flash-10s",
    "prompt": "A silver train cutting through a snowy mountain pass at dawn, cinematic camera movement.",
    "duration": 10,
    "aspect_ratio": "16:9"
  }'
```

查询任务:

```bash
curl https://multimodal.vibelearning.top/v1/videos/task_xxx \
  -H 'Authorization: Bearer sk-REPLACE_WITH_SITE_KEY'
```

成功提交后的典型返回:

```json
{
  "id": "task_xxx",
  "task_id": "task_xxx",
  "model": "omni_flash-10s",
  "status": "queued",
  "progress": 0,
  "query_endpoint": "/v1/videos/task_xxx"
}
```

## 代码改动点

- 新增渠道类型: `constant/channel.go`
- 新增查询域名配置: `dto/channel_settings.go`
- 新增 Omni 任务适配器:
  - `relay/channel/task/omni/constants.go`
  - `relay/channel/task/omni/adaptor.go`
- 接入 OpenAI Video 路由:
  - `common/api_type.go`
  - `common/endpoint_type.go`
  - `common/endpoint_defaults.go`
  - `common/model.go`
  - `relay/relay_adaptor.go`
- 排除通用渠道测试:
  - `controller/channel-test.go`
- 前端渠道类型与默认配置:
  - `web/default/src/features/channels/constants.ts`
  - `web/default/src/features/channels/lib/channel-type-config.ts`
  - `web/default/src/features/channels/types.ts`
  - `web/classic/src/constants/channel.constants.js`
- 默认定价:
  - `setting/ratio_setting/model_ratio.go`

## 模型广场影响

- `omni_flash-10s` 作为独立模型接入
- 只要该模型被启用到 `omni` 分组，模型广场即可正常展示
- 若 `GET /v1/models` 返回空列表，先检查:
  - `abilities` 表里是否有 `group=omni, model=omni_flash-10s`
  - `ModelPrice` 是否包含 `omni_flash-10s`

## 风险提示

- 远端 `multimodal` 构建目录当前存在大量未提交改动，不能直接整仓覆盖。
- 若需要上线，建议先在服务器上只打 Omni 最小补丁，再单独构建一个新镜像标签进行灰度替换。
- 上游 Omni key 余额不足时，提交会直接返回 `insufficient_user_quota`。
- `multimodal` 服务存在一次 `InitChannelCache panic: assignment to entry in nil map` 的自恢复日志，当前会自动拉起，但后续建议单独排查 `channel_cache.go` 的空 map 初始化问题。
