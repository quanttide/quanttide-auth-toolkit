# 现有实现对照

已经接入的仓：

| 仓 | 用的包 | 干什么 | 网关环境变量 |
|----|--------|--------|--------------|
| qtclass | `pkg/identity` | `/me` 做 userinfo 校验取账号；报名记录以 `sub` 落库；`role=admin` 判后台 | `QTCLASS_API_BASE_URL` |
| qtadmin | `pkg/identity` | `/me` 做 userinfo 校验取账号；注入 15 秒超时客户端 | `QTADMIN_API_BASE_URL` |
| qtconsult | `pkg/identity` | 认领与实施反馈共用一个客户端，`sub` 当认领人 | `QTCONSULT_API_BASE_URL` |
| qtdata | `pkg/identity` | 配方认领以 `sub` 记录认领人 | `QTDATA_API_BASE_URL`（兼容 `API_BASE_URL`） |
| qtcloud-pay | `pkg/tokenverify` + `pkg/servicetoken` | HS256 验签与服务间令牌签发 | — |

四仓的网关基址默认值都是 `https://api.quanttide.com`。各仓 pin 的版本一律以其 `go.mod` 为准，本页不记账。上表四行的版本都还在 `v0.1.1-alpha.2` 之前，也就是说它们手上的包里没有 `HTTPError` / `WriteHTTPError` / `AuthBaseURL`，映射与基址派生仍各自写着（差异见下面两张表）。除上表外，各仓与本页默认写法的具体差别：

- 客户端超时：四仓都用默认 5 秒；qtadmin 在首次上线时碰上冷启动第一个请求 502，之后改成注入 15 秒客户端。
- `/me` 写回：qtclass、qtadmin 直接 `writeJSON(w, http.StatusOK, user)`，不裁剪字段。
- 属主判定：qtdata 直接比 `sub`，没走 `owner.MatchSubject`：

  ```go
  if claim.Owner != user.Sub {
  	WriteError(w, "FORBIDDEN", "只能读自己认领的记录", http.StatusForbidden)
  	return
  }
  ```

- 验签：qtcloud-pay 把验签与服务间令牌签发收在同一个 `internal/security` 包里。
- 中间件：`pkg/middleware`、`pkg/rbac`、`pkg/owner` 目前没有业务仓在用，只有 `examples/http-server` 演示。

错误映射的既有写法，改既有仓时才需要对：

| 语义 | qtclass | qtadmin | qtconsult / qtdata |
|------|---------|---------|--------------------|
| 已撤销 | `token_revoked`，401 | `token_revoked`，401 | 与过期合并成一句「登录已失效，请重新登录」，码 `unauthorized` / `UNAUTHORIZED` |
| 已过期 | `token_expired`，401 | `token_expired`，401 | 同上 |
| 其他无效凭据 | `authorization required`（空格），401 | `authorization_required`（下划线），401 | 同上 |
| 上游故障 | `auth upstream unavailable`，502 | `auth_upstream_unavailable`，502 | `identity_unavailable` / `IDENTITY_UNAVAILABLE`，502 |

响应体分两种：qtclass 是一层 `{"error":"..."}`，qtadmin、qtconsult、qtdata 是两层 `{"error":{"code":"...","message":"..."}}`。`identity.WriteHTTPError` 就是两层这一套（下划线码，文案中文）；qtclass 要统一时改调 `identity.HTTPError` 自己渲染一层体，不必再写 switch。

接入时的新写法见[远程校验](remote-verify.md)与[本地验签](local-verify.md)；版本对应关系见[安装与版本](install.md)。
