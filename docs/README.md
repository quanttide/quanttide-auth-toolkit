# 量潮身份认证标准库文档

本目录是 `quanttide-auth-toolkit` 的 MyST 文档站源文件，发布到 GitHub Pages。读者分两类：接入身份云的 resource server，以及维护契约与实现的开发者。

## 结构

- `user-guide/`：先按请求生命周期解释角色、凭据、校验方式等概念，再给 Go 的远程校验、本地校验与安装分篇。
- `dev-guide/`：领域概念、令牌、claims、校验方式、失败语义与配置。
- `api-references/`：Go、TypeScript 与 React 包的接口、类型与失败语义。

`index.md` 是站点首页，`myst.yml` 定义目录与站点配置。

## 本地构建

需要 Node.js 22 与 MyST：

```bash
npm install -g mystmd
cd docs
myst start
```

构建静态页用 `myst build --html`，产物在 `docs/_build/html`。

## 部署

推送 `docs/**` 到 `main` 会触发 `.github/workflows/deploy-docs.yml`，构建后部署到 GitHub Pages。

## 版本

文档站按 scope 发版，tag 形如 `docs/vX.Y.Z`。版本号以最新的 `docs/*` tag 为准；没有 tag 时，变更记在 `CHANGELOG.md` 的 `[Unreleased]` 下。
