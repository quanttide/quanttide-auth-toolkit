# ROADMAP

## [0.1.2] — 定稿

### Added

- [x] `pkg/jwks`：未知 `kid` 触发 JWKS 刷新，带最小刷新间隔与 singleflight
- [x] `pkg/jwks`：上游拉取失败且已有缓存时继续使用旧密钥（stale-on-error）
- [x] `pkg/jwks`：以新选项/新构造器提供刷新与保活能力，保持 `NewCachedProvider` 原有默认行为不变
- [x] `pkg/jwks`：支持多块 PEM、PKIX 与 PKCS1 公钥解析
- [x] `pkg/jwks` / `pkg/tokenverify`：新增文件路径、原始 PEM、base64(PEM) 统一公钥加载入口，只增加新函数或可选字段
- [x] `pkg/identity`：可配置错误映射器，支持自定义 `(status, code, message)`，默认四个 `Code*` 常量与 `WWW-Authenticate` 保持原样
- [x] 文档：Go API 参考与 provider 迁移对照（`resolveKey`、`loadPublicKeys`、`mapAuthError` 对应替代）

## [0.1.3] — 定稿

### Changed

- [x] 最低 Go 版本降至 `1.18`（仅调整 `go` 指令与文档，API 与行为不变）

## [0.2.0] — 定稿

### Added

- [ ] 组合校验守卫：显式支持「本地 JWT + 远程 PAT」分流，统一失败语义
- [ ] 统一 `Principal`：`Subject`、`Tenant`、`Roles`、`Permissions`、`Claims` / `User`
- [ ] `pkg/tenant`（或并入组合守卫）：`X-Qtcloud-Tenant` 三态解析与成员查询接口，存储实现留在使用方
- [ ] 项目级 agent 凭据原语：前缀生成、SHA-256 哈希存储接口、常量时间校验与吊销生命周期
- [ ] 审计接口（`audit.Event` / `Sink`）：仅在确认多使用方共享语义时提供，文件布局与 ULID 留在使用方

### Changed

- [ ] `docs/dev-guide/concepts.md`：将「两种校验并列，不合并」调整为「校验原语并列，组合守卫显式启用」
- [ ] 统一 `pkg/middleware` 一层 `{"error":"..."}` 与 `pkg/identity` 两层 `{"error":{"code","message"}}` 响应体口径
- [ ] 将 0.1.2 中以 opt-in 引入的 JWKS 未知 `kid` 刷新与故障保活提升为默认行为（如确认需要）
- [ ] 破坏性变更在 CHANGELOG 与提交信息中写明破坏点和迁移动作
