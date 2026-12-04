# 浏览器安装 PWA 应用

## 基本信息

- 提出日期：2026-12-04
- 当前状态：`done`
- 需求类型：前端应用安装能力

## 用户原始意图摘要

实现 PWA，使浏览器可以将网站安装为应用。

## 影响范围

- 前端：`web/index.html`、`web/src/main.js`、`web/public/manifest.webmanifest`、`web/public/sw.js`、`web/public/icons/`。
- 后端：无需修改。
- 文档：`web/README.md` 的安装与部署说明。

## 已确认约束

- 沿用现有 Gin-Vue-Admin 名称和 Logo，通过浏览器原生入口安装，不新增应用内安装弹窗。
- 生产环境注册 Service Worker；线上需要 HTTPS，本机 localhost 可测试。
- 独立窗口启动，支持 Android 图标安全区与 Apple 主屏幕图标。
- 不缓存业务 API、登录数据或应用资源，不提供离线业务操作；断网导航提供重试提示。
- 部署路径沿用现有 Vite 根路径 `/`。

## 当前进展

- 已接入应用安装清单、图标、Apple 元数据与生产环境 Service Worker。
- 安装入口是否显示由浏览器及其安装条件决定。
