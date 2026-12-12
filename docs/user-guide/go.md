# Go 接入指南

你的服务现在自己解 token、自己维护管理员名单，每接一个新服务就抄一遍。这个包把这部分收走：请求进来，一次身份校验，拿到 `sub` 和 `role`，业务侧只做三件事——身份校验、权限校验、错误映射。

前提是一个能跑的 Go 服务（Go 1.26.4 及以上），请求上带 `Authorization: Bearer <token>`。接口签名、结构体字段与错误码速查见 [Go API 参考](../api-references/go.md)。

## 按主题读

| 文档 | 内容 |
|------|------|
| [安装与版本](install.md) | 模块路径、`go get`、版本带上什么、发布与升级 |
| [远程校验：userinfo](remote-verify.md) | 默认方式：把令牌发给身份云，五步接完 `/me` |
| [本地验签](local-verify.md) | 用密钥或公钥自己验 JWT，含中间件与服务间凭据 |
| [单测](testing.md) | 本地没有身份云时用 `httptest` 跑假服务 |
| [排错](troubleshooting.md) | 拉不到版本、401/502、挑战头问题 |
| [现有实现对照](legacy.md) | 已接入各仓的写法与差异 |

## 选哪种校验

「这个 token 是谁」的答案只有两个来源：

| 校验方式 | 答案从哪来 | 什么时候用 |
|------|-----------|------------|
| 远程校验：`GET /userinfo`（`pkg/identity`） | 把 token 发给身份云，问它 | 默认。access token 与 PAT（`qtpat_`，不透明串）通吃 |
| 本地验签（`pkg/tokenverify` + `pkg/jwks`） | 用密钥或公钥自己验签、自己读 | 手里已有密钥或公钥、只接 JWT、愿意少一次往返 |

判据一句话：请求上可能带 `qtpat_` 开头的 PAT，就必须走远程校验——那是不透明串，本地没有签可验；确认只接 access token，才够条件走本地验签。

两种校验方式并列，不互相封装——不要把两种校验合并成一个统一接口。

## 最小接法：一个文件

放到任何位置编译即通，没有业务侧自造的符号：

```go
package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"

	"github.com/quanttide/quanttide-auth-toolkit/packages/go/pkg/identity"
)

func main() {
	// 身份云是 API 网关下的 /qtcloud-auth，派生在包里
	auth := identity.New(identity.AuthBaseURL(os.Getenv("AUTH_API_BASE_URL")))

	mux := http.NewServeMux()
	mux.HandleFunc("GET /me", func(w http.ResponseWriter, r *http.Request) {
		user, err := auth.UserInfo(r.Context(), r.Header.Get("Authorization"))
		if err != nil {
			identity.WriteHTTPError(w, err) // 四类语义 → 401 / 401 / 401 / 502，401 带 WWW-Authenticate
			return
		}
		writeJSON(w, http.StatusOK, user)
	})
	log.Fatal(http.ListenAndServe(":8080", mux))
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
```

`AUTH_API_BASE_URL` 指向 API 网关，不填时用 `https://api.quanttide.com`。令牌由身份云发：网页登录后拿到的 access token（JWT 格式），或 `qtpat_` 前缀的 personal access token（PAT）——PAT 在身份云 `/tokens` 上创建，本机试手先建一个最省事。

```bash
AUTH_API_BASE_URL=https://api.quanttide.com go run .
curl -H "Authorization: Bearer qtpat_..." localhost:8080/me
```

错误响应不用自己拼：`identity.WriteHTTPError(w, err)` 写出 `{"error":{"code":"token_revoked","message":"令牌已撤销，请重新创建"}}`，并给 401 补上 `WWW-Authenticate`。状态码、code、挑战头都由包里定，详见[远程校验的失败映射](remote-verify.md)。要保留自己的响应体形状（比如一层的 `{"error":"..."}`），改调 `identity.HTTPError(err)` 取 `(status, code, message)` 自己渲染——既有业务仓就是这么做的，写法见[现有实现对照](legacy.md)。

示例用的是远程校验。本地验签的接法见[本地验签](local-verify.md)。
