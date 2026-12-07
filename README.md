# Rootyard

Your local project workspace.

Rootyard 是面向 AI 开发时代的本地项目工作台。它在一处管理本地项目、启动命令、
运行状态、日志、Docker、文件、Git 状态、Git/Codex 配置与 Skills，AI Agent 也可通过 CLI 或 MCP
操作同一套桌面运行态。

容器详情提供「日志 / 文件」页签，可浏览运行中的 Linux 容器目录、上传下载文件，并编辑文本配置。
保存前检查文件变化；切换文件或页面时，会提示处理未保存的改动。

---

- **体验** — <https://attson.github.io/rootyard/>
- **下载** — [GitHub Releases](https://github.com/attson/rootyard/releases/latest)
- **文档** — <https://attson.github.io/rootyard/guide/>
- **协议** — MIT

---

## 跑起来

```bash
# 只用桌面端:到 Releases 下载对应平台的正式安装包。
# macOS 打开 DMG 后运行 Rootyard.pkg;Linux 使用 Deb;Windows 使用安装器。

# 源码调试:
make dev              # Wails 桌面端(Ubuntu 24.04 自带 -tags webkit2_41)
```

依赖 Go 1.24+ / Node 20+ / Wails v2。Linux 需 `libwebkit2gtk-4.1-dev libayatana-appindicator3-dev`。
正式安装完成后,三个平台都通过 `rootyard` 调用 CLI/MCP;Windows 需新开终端。
tar/zip 便携包不会自动加入 PATH。

AI Agent / 脚本控制:

```bash
rootyard cli project list
rootyard cli project start <project> --command default
rootyard mcp                                             # stdio MCP server
```

环境管理使用显式工作流，保存资源、预设、规则和目标绑定都不会修改原生配置：

```text
扫描并选择导入配置 / Skills -> 创建 Preset -> 绑定目标或配置目录规则
-> 预览目标的 Settings / Skills 变更 -> 手动确认 -> 应用 -> 从历史回滚
```

资源池将配置与 Skills 分开浏览。Skill 详情展示内容哈希、文件清单、原始 `SKILL.md` 和引用关系；
支持本地预估 Skill 的入口、正文及附加文本 Token，以 K/M 单位紧凑显示。仓库详情按实际发现的可用 Skills 汇总预估，无需绑定预设；
原生 Codex 配置单独估算。仓库状态直接展示 Skill 数量和技能入口 Token，悬停可查看使用 K/M 单位的分项指标，并支持按数量或入口 Token 排序；列表与目录树均可切换、折叠和筛选。
预估不扫描仓库源码，不代表模型实际请求用量。
预设选择确切的配置项及 Skill 版本。扫描会同步发现的配置目录和仓库；待导入 Skills 仍需手动选择确认。

环境中的「资源池 → MCP」支持管理和扫描 stdio / HTTP MCP 资源。「扫描资源」也会读取
Codex、Claude Code、Antigravity（agy）的用户配置与所选目录配置，并展示 MCP 导入结果和冲突警告。
在预设中为各工具选择服务。在「目录规则 → AI 工具 / MCP」选择用户或项目目录后，先预览原生文件变更，再确认应用；应用历史支持
受保护的回滚。Codex、Claude 和 Antigravity 均支持连接信息管理，Claude 和 Antigravity 另支持各自的常用配置。
「资源池 → 配置 → 管理字段」可选择内置字段，或添加需要管理的原生配置键。默认启用 Git 姓名/邮箱及各 AI 客户端的连接字段。

「预设 → 字段 → ENV」与 Git、Codex 共用统一预设，保存可复用的 `KEY=value` 变量集。在编辑项目的启动命令中，从环境变量框上方
选择预设即可填入，仍可手动修改或另存为预设。命令保存独立副本，后续预设修改不会覆盖它；
这些变量在进程启动时注入，与项目 `.env` 文件无关。

![资源池中的 Skill 详情](docs/screenshots/environments-skill-drawer.png)

| 目标 | 可管理内容 |
| --- | --- |
| 用户 / 系统 | 各自的原生 Skills 目录 |
| 普通目录 | 本目录的 `.codex/config.toml` 与 `.agents/skills` |
| Git 仓库 | 仓库本地 Git 配置、本目录的 Codex 配置与 Skills |

手动绑定优先于目录规则。绑定预设后，目标的 Skill 集合与预设保持一致：新增或替换为资源池链接，
未选择的原生条目先归档。每个目标独立执行事务；预览过期时必须重新预览，失败时尝试恢复原状态。
历史保留原始字节、权限与链接信息，回滚前也会归档当前状态。

![目标的配置与 Skills 变更预览](docs/screenshots/environments-target-preview.png)

系统目标在最终写入和回滚时请求平台管理员授权。拒绝授权不会修改原生目标或添加成功历史。
归档和目标跨文件系统时，系统事务会安全失败。上图来自隔离的本地演示数据。

桌面未启动时，也可用独立的离线命令管理仓库环境：

```bash
rootyard env preset list
rootyard env scan
rootyard env resource scan --root /path/to/project
rootyard env diff /path/to/repository
rootyard env apply /path/to/repository          # 交互确认
rootyard env apply /path/to/repository --yes    # 自动化中的显式确认
rootyard env preset set --name Company --codex-set model=custom-model
rootyard env diff /path/to/repository --codex-set sandbox_mode=workspace-write
rootyard env apply /path/to/repository --codex-clear model --yes
rootyard env apply /path/to/repository --codex-set sandbox_mode=danger-full-access \
  --codex-set approval_policy=never --yes --accept-dangerous
```

Git adapter 只管理仓库本地的 `user.name`、`user.email`、`user.signingKey`、
`commit.gpgSign`、`tag.gpgSign` 和 `gpg.format`。扫描、解析、诊断和预览均不会写 Git 配置；
linked worktree 会按共享的 Git common directory 合并为一个应用目标。

Codex adapter 只管理目录或 worktree 的 `.codex/config.toml` 中五个项目级字段，不修改全局
Codex 配置，也不验证账号是否可用某个模型。`danger-full-access` 与 `never` 同时生效时，
非交互应用除 `--yes` 外还必须显式传入 `--accept-dangerous`。

MCP 最省事的接法(任意客户端,无需 plugin marketplace):

```bash
claude mcp add rootyard -- npx -y @attson/rootyard-mcp
```

---

## 文档

[快速上手](https://attson.github.io/rootyard/guide/) ·
[AI CLI / MCP](https://attson.github.io/rootyard/guide/ai-cli) ·
[FAQ](https://attson.github.io/rootyard/guide/faq.html)

贡献者从 [CLAUDE.md](./CLAUDE.md) 开始;架构 / 契约规范在 [docs/specs/](./docs/specs/)。
