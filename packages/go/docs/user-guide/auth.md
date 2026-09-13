# 使用指南

## 静态 JWK 接入

```go
verifier, err := tokenverify.New(tokenverify.Config{
    HMACSecret:      os.Getenv("SECRET_KEY"),
    StaticPublicJWK: os.Getenv("AUTH_JWT_PUBLIC_JWK"),
    Issuer:          os.Getenv("AUTH_JWT_ISSUER"),
    Audience:        os.Getenv("AUTH_JWT_AUDIENCE"),
})
```

`Issuer` 和 `Audience` 为空时不强校验，对齐当前 `qtcloud-auth` 的空 `iss`、无 `aud` 现状。

## HTTP 中间件

```go
mw := middleware.RequireAuth(verifier)
http.ListenAndServe(":8080", mw(next))
```

中间件从 `Authorization: Bearer` 或 `X-Service-Token` 读取 token，校验后把 `Identity` 写入请求上下文。

## 服务间凭据

```go
signer := servicetoken.NewSigner("secret", "qtcloud-pay", "qtcloud-pay")
token, err := signer.Sign("worker", time.Hour)
```
