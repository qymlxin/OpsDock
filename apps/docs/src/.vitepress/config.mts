import { defineConfig } from "vitepress";

const base = process.env.DOCS_BASE || "/";

export default defineConfig({
  base,
  title: "OpsDock",
  description: "One Core. Endless Possibilities. Plugin-driven unified operations & release control plane.",
  appearance: "dark",
  cleanUrls: true,
  lastUpdated: true,
  head: [
    ["link", { rel: "icon", type: "image/svg+xml", href: `${base}logo.svg` }],
    ["meta", { name: "theme-color", content: "#060911" }],
  ],
  themeConfig: {
    logo: "/logo.svg",
    siteTitle: "OpsDock",
    socialLinks: [
      { icon: "github", link: "https://github.com/qymlxin/OpsDock" },
    ],
    search: {
      provider: "local",
      options: {
        locales: {
          zh: {
            translations: {
              button: { buttonText: "搜索文档", buttonAriaLabel: "搜索文档" },
              modal: {
                noResultsText: "未找到匹配文档",
                resetButtonTitle: "清除搜索",
                footer: { selectText: "选择", navigateText: "切换", closeText: "关闭" },
              },
            },
          },
        },
      },
    },
  },
  locales: {
    root: {
      label: "English",
      lang: "en-US",
      themeConfig: {
        nav: [
          { text: "Guide", link: "/guide/introduction", activeMatch: "/guide/" },
          { text: "Editions", link: "/guide/editions" },
          { text: "Operations", link: "/operations/deployment", activeMatch: "/operations/" },
          { text: "Developer", link: "/developer/architecture", activeMatch: "/developer/" },
          {
            text: "v1.1.0",
            items: [
              { text: "Roadmap", link: "/roadmap" },
              { text: "Changelog", link: "/changelog" },
              { text: "GitHub Releases", link: "https://github.com/qymlxin/OpsDock/releases/tag/v1.1.0" },
            ],
          },
        ],
        sidebar: {
          "/guide/": [
            {
              text: "Getting Started",
              items: [
                { text: "Introduction", link: "/guide/introduction" },
                { text: "Quick Start", link: "/guide/quick-start" },
                { text: "Personal / Team / Enterprise Editions", link: "/guide/editions" },
              ],
            },
            {
              text: "Core Capabilities",
              items: [
                { text: "Materials, Diff & Releases", link: "/guide/releases" },
                { text: "Visual RBAC & Audited Console", link: "/guide/rbac-console" },
                { text: "P1 / P2 / P3 Full Ecosystem", link: "/guide/ecosystem" },
                { text: "Web, Desktop & Mobile Clients", link: "/guide/clients" },
              ],
            },
          ],
          "/operations/": [
            {
              text: "Production Operations",
              items: [
                { text: "Server Deployment (PG16 / Docker / Helm)", link: "/operations/deployment" },
                { text: "In-Place Upgrade & Rollback", link: "/operations/upgrade-rollback" },
                { text: "Production Security Checklist", link: "/operations/security" },
              ],
            },
          ],
          "/developer/": [
            {
              text: "Architecture & Extensibility",
              items: [
                { text: "System Architecture & Boundaries", link: "/developer/architecture" },
                { text: "Plugin SDK & Zero-Side-Effect Contract", link: "/developer/plugin-sdk" },
                { text: "OpenAPI 3.1.1, TypeScript SDK & Codegen", link: "/developer/api-sdk" },
              ],
            },
            {
              text: "Engineering Standards",
              items: [
                { text: "SemVer 2.0.0, Principles & Contributing", link: "/developer/contributing" },
                { text: "Architecture Decisions (ADRs)", link: "/developer/decisions" },
              ],
            },
          ],
        },
        footer: {
          message: "One Core. Endless Possibilities. · Released under Open Source License.",
          copyright: "Copyright © 2026 OpsDock Contributors",
        },
      },
    },
    zh: {
      label: "简体中文",
      lang: "zh-CN",
      title: "OpsDock · 运维坞",
      description: "一个内核，无限可能。插件化、本地与集群同构的企业级运维与发布控制面。",
      themeConfig: {
        siteTitle: "OpsDock 运维坞",
        nav: [
          { text: "使用指南", link: "/zh/guide/introduction", activeMatch: "/zh/guide/" },
          { text: "分级版本", link: "/zh/guide/editions" },
          { text: "生产运维", link: "/zh/operations/deployment", activeMatch: "/zh/operations/" },
          { text: "开发文档", link: "/zh/developer/architecture", activeMatch: "/zh/developer/" },
          {
            text: "v1.1.0",
            items: [
              { text: "版本路线图", link: "/zh/roadmap" },
              { text: "更新日志", link: "/zh/changelog" },
              { text: "GitHub Releases", link: "https://github.com/qymlxin/OpsDock/releases/tag/v1.1.0" },
            ],
          },
        ],
        sidebar: {
          "/zh/guide/": [
            {
              text: "快速开始",
              items: [
                { text: "产品简介与核心理念", link: "/zh/guide/introduction" },
                { text: "五分钟快速上手", link: "/zh/guide/quick-start" },
                { text: "个人 / 团队 / 企业分级与开关", link: "/zh/guide/editions" },
              ],
            },
            {
              text: "核心功能指南",
              items: [
                { text: "不可变物料、差异预检与发布回退", link: "/zh/guide/releases" },
                { text: "可视化 RBAC 与受控审计终端", link: "/zh/guide/rbac-console" },
                { text: "P1 / P2 / P3 全生态能力总览", link: "/zh/guide/ecosystem" },
                { text: "Web、桌面端与移动端指南", link: "/zh/guide/clients" },
              ],
            },
          ],
          "/zh/operations/": [
            {
              text: "生产部署与运维",
              items: [
                { text: "多副本部署（PG16 / Docker / Helm）", link: "/zh/operations/deployment" },
                { text: "原地升级、备份与回滚手册", link: "/zh/operations/upgrade-rollback" },
                { text: "生产安全上线自检清单", link: "/zh/operations/security" },
              ],
            },
          ],
          "/zh/developer/": [
            {
              text: "系统架构与插件研发",
              items: [
                { text: "系统架构与依赖边界红线", link: "/zh/developer/architecture" },
                { text: "插件 SDK 与零副作用契约", link: "/zh/developer/plugin-sdk" },
                { text: "OpenAPI 3.1.1、TypeScript SDK 与代码生成", link: "/zh/developer/api-sdk" },
              ],
            },
            {
              text: "工程规范与决策",
              items: [
                { text: "SemVer 2.0.0、开发原则与贡献指南", link: "/zh/developer/contributing" },
                { text: "架构决策记录（ADR）", link: "/zh/developer/decisions" },
              ],
            },
          ],
        },
        docFooter: { prev: "上一页", next: "下一页" },
        outline: { label: "本页目录" },
        lastUpdated: { text: "最后更新于" },
        footer: {
          message: "一个内核，无限可能 · 企业级开源运维与发布控制面",
          copyright: "Copyright © 2026 OpsDock Contributors",
        },
      },
    },
  },
});
