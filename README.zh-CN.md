<p align="center"><img src="docs/images/mark.png" width="96" height="96" alt=""></p>

<h1 align="center">LivingRoom</h1>

<h3 align="center">调好的 Agent，发过去，对方双击打开。</h3>

<p align="center">只有 Agent 本身：8 MB，一个 <code>.resident</code> 文件，不需要 IDE 和工作台。<br>Agent 入住对方的桌面，按日程运行，交付成果，执行你定义的外部操作前先等待对方确认。</p>

<p align="center">
  <a href="../../releases"><img src="docs/images/badge-version.svg" height="22" alt="version 0.2.1"></a>
  <a href="#当前状态"><img src="docs/images/badge-platforms.svg" height="22" alt="支持 macOS，Windows 为预览版"></a>
  <a href="LICENSE"><img src="docs/images/badge-license.svg" height="22" alt="MIT 许可"></a>
</p>

<p align="center"><a href="../../releases/latest">下载</a> · <a href="docs/MAKING-A-RESIDENT.zh-CN.md">制作居民</a> · <a href="docs/DESIGN.zh-CN.md">工作原理</a> · <a href="README.md">English</a></p>

<p align="center"><img src="docs/images/handover.zh.gif" width="720" alt="四个步骤：对方双击“小秘.resident”；页面列出包含的内容，点击“入住”；猫头鹰来到架子上，开始工作，随后转过身来，头顶出现红圈；对方查看工单内容，点击“确认创建”，收到工单编号"></p>

**一个文件。** 像发 PDF 一样把 Agent 发出去，对方不需要终端，也不需要安装教程。

**8 MB，不绑定。** 它没有自己的 Agent 循环，用对方电脑上的 Claude Code、Codex 或 opencode 运行你的 Agent。居民是一个普通文件夹，随时可以带走。

**确认一次，执行一次。** 对方看到将要提交的完整内容；LivingRoom 原样提交，再按你定义的方式核实。结果不明时先核实，不直接重新提交。

## 为什么做 LivingRoom

大多数调好的 Agent 最后都没有离开制作者的电脑，因为它真正要服务的人不会安装命令行工具，也不会阅读配置文件。

LivingRoom 不负责制作 Agent，只负责让你做好的那个在对方桌面上运行，用的是那台电脑上已有的命令行工具。如果一个也没有，可由 LivingRoom 代为下载。

**为什么不直接使用 Claude Code、Codex 的定时任务，或 Claude、ChatGPT 的桌面应用？** 如果 Agent 由你自己使用，它们可能已经足够。LivingRoom 面向交给他人使用的 Agent：以一个文件交付，由对方电脑上任一受支持的引擎运行，状态和成果无需打开终端即可查看。

## 适合谁

- **自由职业者、外包团队、驻场工程师**，交付给客户。Agent 读取发票，客户的会计逐张核对后点击“确认登记”。
- **公司里的技术负责人或 IT**，交付给运营、销售、法务或人事。你设好权限和预算，由熟悉业务的人决定是否批准。
- **咨询公司、律师事务所和会计师事务所**，交付给客户。文件夹和记录保存在客户的电脑上，Agent 读取的内容会发送给所用的模型服务。
- **替身边的人配置 Agent 的人**，例如讲师交付给学员，子女交付给父母。

不适合的场景：多 Agent 流水线、团队使用的网页后台，以及无需本地安装的托管服务。

## 对方会看到什么

<p align="center"><img src="docs/images/movein.zh.png" width="720" alt="小秘入住前的页面：包含的内容、需重新连接的项目和“入住”按钮"></p>

对方查看包含的内容和它能做什么，填好空项，然后入住。

<p align="center"><img src="docs/images/settings.zh.png" width="720" alt="设置列表：角色设定、模型、权限、预算、订阅额度、技能、记忆、日程"></p>

权限、预算、技能、日程集中在一个列表里，底层都是普通文件。

## 开始使用

1. 下载 [macOS 或 Windows](../../releases/latest) 安装包（约 8 MB）并打开。
2. 双击 `.resident` 文件，或点击房间里的门，选择 Agent 的来源。
3. 填写所需信息，然后点击“入住”。日程默认关闭，由你开启。

**还没有居民？** 在[同一页面](../../releases/latest)下载 `小研.resident`，双击打开，完成入住后点击“试运行”。小研会就你选择的行业撰写一页简报，打开网页前可能会请求批准。`小秘.resident` 将会议记录整理成纪要；如需创建工单，还须有提供 HTTP 接口的工单系统。

<details>
<summary><b>居民文件夹的结构</b></summary>

文件夹沿用其他 Agent 工具的通用结构，另有几个普通的 JSON 文件：

```
小秘/
├─ SOUL.md               角色设定：身份和工作方式
├─ MEMORY.md             记忆，每行一条
├─ memory/               较长的记录
├─ skills/<名字>/SKILL.md   技能：某一类任务的做法
├─ automations.json      日程：在指定时间，或文件夹中有新文件时运行
├─ tools.json            可使用的 MCP 服务
├─ actions/              经确认后可执行的外部操作
├─ deliveries/           已交付的成果
├─ outbox/               待交付的内容，由 LivingRoom 读取
├─ resident.json         名称、模型和形象，由 LivingRoom 写入
└─ AGENTS.md、CLAUDE.md、GEMINI.md   供命令行工具读取，每次运行前重新生成
```

你可以用任何编辑器修改这些文件，LivingRoom 会读取更改。数据库只记录消息、运行和确认。

</details>

<details>
<summary><b>导入与导出：Orca、OpenClaw 和任意文件夹</b></summary>

| 来源 | 导入内容 |
| --- | --- |
| 新建 | 名称和一句话用途 |
| `.resident` 文件 | 角色设定、技能、日程、工具和外部操作，由制作者打包；记忆仅在制作者选择时包含 |
| Orca | 本机某个 bot 的角色设定、记忆、技能和日程。仅读取，不修改 Orca 中的任何内容 |
| OpenClaw | 工作区文件夹或模板包 |
| 任意文件夹，例如 Claude Code 或 Codex 的项目 | 指令、技能和 MCP 服务，其他 Markdown 文件存入记忆；疑似密钥的内容不会导入 |

每次导入前都会显示清单：可直接使用、需重新连接和不迁移的内容。密钥和登录凭据始终不会导入。

搬离时，可导出为 `.resident` 文件，或 Orca“从其他应用导入”可直接读取的文件夹。

</details>

<details>
<summary><b>运行引擎：Claude Code、Codex、opencode、Antigravity、Grok</b></summary>

居民由电脑上的 Agent 命令行工具运行。如果均未安装，可将 opencode 下载到 LivingRoom 自己的文件夹（Mac 版 114 MB，Windows 版 131 MB）；来源为 GitHub 或国内镜像 npmmirror.com，文件须通过内置校验值的核对才会安装。opencode 自带免费模型，无需注册；如需使用自己的模型，可填写密钥。

命令行工具使用自己的登录方式，尚未登录时可点击按钮打开。LivingRoom 不读取你的登录凭据。

| 命令行工具 | 批准请求送达信箱 | 说明 |
| --- | --- | --- |
| Claude Code | 是 | 订阅登录，或使用密钥连接任何兼容 Anthropic 的接口 |
| Codex | 是 | 订阅登录，或密钥 |
| opencode | 是 | 自带的免费模型，或使用密钥连接任何服务商，例如 DeepSeek |
| Antigravity（原 Gemini CLI） | 是 | 仅支持其自身的登录方式，不支持填写密钥 |
| Grok | 是 | 仅支持其自身的登录方式，不支持填写密钥 |

每位居民有一项权限设置，在各引擎上都是同样的四档：“每次询问”“自动改文件”（默认）“自动运行”和“完全授权”，由 LivingRoom 判断哪些操作可以通过。其余请求会出现在信箱中，运行随之暂停，直到你允许或拒绝。Codex 有三类操作在任何一档都不会询问：联网搜索、只读命令，以及你自己在 Codex 中配置的插件和工具。

每月预算可选填。使用 Claude 或 ChatGPT 订阅时，设置中还会显示订阅额度。

尚未测试的部分：

- Grok 可以启动，但尚无一次运行完成。旧版 Gemini CLI 仅在已安装时列出，只用模拟程序测试过。
- 权限设置已在 opencode 和 Codex 上用真实模型测试。Claude Code 使用真实的命令行工具测试，但未连接真实模型，“自动运行”也未测试。其他引擎尚未以此完成过一次运行。

</details>

## 当前状态

这是早期版本，界面支持中文和英文。已知限制如下：

- 已测试的平台为搭载 Apple 芯片的 macOS。Windows 为预览版：安装、入住和批准已在一台 Windows 11 电脑上试过，但尚无居民在其上完成过一次运行（[已验证的项目](docs/TESTING-WINDOWS.md)，英文）。Intel Mac 的安装包未经试用。
- macOS 安装包已签名并通过 Apple 公证。Windows 安装包尚未签名，首次运行时 Windows 会显示警告。
- 居民以你的身份运行，LivingRoom 不另设沙箱。默认情况下，居民可修改自己文件夹和成果位置中的文件，运行命令或操作其他位置前会在信箱中等待批准；Codex 中的只读命令可能不经询问直接执行。选择“自动运行”或“完全授权”后，运行命令不再询问。`.resident` 文件无法证明制作者身份，请仅让来源可信的 Agent 入住。
- macOS 上的系统通知尚未确认可用，目前请以居民头顶的红点和菜单栏图标为准。

## 后续计划

- 由已知制作者签名的居民
- 自动更新
- 在 macOS 上确认系统通知可用
- 经过签名的 Windows 安装包
- 在 Windows 上完成一次运行，并在 Intel Mac 上测试

## 从源码构建

```sh
go test ./...                 # 核心
scripts/build-macos.sh        # .app、.dmg 和示例居民
scripts/build-windows.sh      # 安装包，也可在 macOS 上构建
```

需要 Go 1.25 或更高版本；桌面应用需要 1.26，Go 会自动下载。整体设计见 [docs/DESIGN.zh-CN.md](docs/DESIGN.zh-CN.md)，发布流程见 [docs/RELEASE.md](docs/RELEASE.md)。修改代码前，请先阅读 [CONTRIBUTING.md](CONTRIBUTING.md)。

## 许可

[MIT](LICENSE)。
