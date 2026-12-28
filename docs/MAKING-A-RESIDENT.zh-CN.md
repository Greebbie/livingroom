# 制作居民

[English](MAKING-A-RESIDENT.md)

本文面向制作 Agent 并交付他人使用的人。居民是一个普通文件夹。下文将完整制作一位居民“小账”：读取新发票，并在记账前请求确认。文中的每个示例都经过自动测试。

## 文件夹

```
ledger/
├─ SOUL.md                    角色设定：身份、工作方式和禁止事项
├─ skills/invoice/SKILL.md    技能：某一类任务的做法
├─ resident.json              名称，以及需要接收者填写的信息
├─ automations.json           日程：何时运行
├─ actions/book_invoice.json  经确认后可执行的外部操作
└─ tools.json                 MCP 服务，按需添加
```

只有 `SOUL.md` 是必需的，其余文件可按需省略。`SOUL.md` 的第一行是名称，下一段是展示给接收者的介绍。

```md SOUL.md
# 小账

我读取你放入文件夹的发票，列出应付款项，并准备好记账内容供你确认。

## 禁止事项

- 不推测金额。无法辨认时先询问。
```

```md skills/invoice/SKILL.md
---
name: invoice
description: 读取一张发票，撰写简短摘要，并提议记账。
---

1. 读取本次任务指定的文件。
2. 将供应商、金额和到期日写入 invoice.md 并交付。
3. 三项信息均明确时，提议 book_invoice；否则先询问。
```

`resident.json` 包含名称和**填写项**（`blanks`），即接收者在入住时填写一次的信息。每项答案会成为 `MEMORY.md` 中的一行。未指定模型时，使用接收者电脑上可用的模型。

无论使用哪种引擎，新居民都可修改自己文件夹和成果位置中的文件；运行命令前会在信箱中等待批准，按日程运行时也是如此。如需更宽松的权限，可添加 `"suggested_permission": "auto"`（自动运行）或 `"full-access"`（完全授权），并在 `"suggested_permission_reason"` 中写明理由，最多 80 个字，例如“每天要打开许多网页”。接收者会看到默认值与你的建议并列，并附有理由，由接收者选择；建议不会自动生效。导出居民时，建议值为它当时的权限。

```json resident.json
{
  "id": "ledger",
  "name": "小账",
  "role": "记账",
  "services": [{ "name": "books", "title": "记账系统", "base_url": "", "needs_key": true }],
  "blanks": [
    { "key": "company", "label": "公司名称", "hint": "与发票抬头一致", "required": true },
    { "key": "tone", "label": "详细程度", "options": ["简短", "完整"], "default": "简短" }
  ]
}
```

## 日程

日程可在指定时间运行（`cron`：分、时、日、月、星期），或在文件夹中有新文件时运行（`on`），每条只能选择一种。文件夹未写完整路径时，会创建在成果位置中，方便接收者查找。日程默认关闭，由接收者开启。

```json automations.json
[
  {
    "id": "invoices",
    "name": "新发票",
    "prompt": "收到一张新发票。请阅读 skills/invoice/SKILL.md 并按其中的步骤处理。",
    "on": { "folder": "发票", "match": "*.pdf" }
  },
  {
    "id": "monday",
    "name": "本周到期",
    "prompt": "列出本周到期的款项，写入 due.md 并交付。",
    "cron": "0 8 * * 1",
    "missed": "catch_up"
  }
]
```

如果到时电脑未开机，`catch_up` 会在稍后补运行，`skip` 则跳过本次。

## 交付内容

接收者看不到 Agent 的命令行输出。Agent 需要在 `outbox/` 中写入 JSON 文件，每项内容一个文件，由 LivingRoom 展示。内容共有四种。你无需向 Agent 说明这些格式，LivingRoom 会自动为每位居民添加说明。

交付成果。先写好文件，再写入：

```json outbox/1.json
{ "type": "delivery", "title": "北风公司发票", "file": "invoice.md", "summary": "金额 480 元，周五到期。" }
```

提出问题，最多提供三个可直接选择的答案：

```json outbox/2.json
{ "type": "ask", "question": "这张发票应计入车间还是办公室？", "options": ["车间", "办公室"], "allow_text": true }
```

提议一项外部操作，等待确认：

```json outbox/3.json
{ "type": "propose", "action": "book_invoice", "text": "供应商、金额和到期日均已明确，请确认。", "content": { "supplier": "北风公司", "amount": "480.00", "due": "2026-12-30" } }
```

发送一条简短消息：

```json outbox/4.json
{ "type": "note", "text": "本周没有新发票。" }
```

## 外部操作

文件名即操作名。操作由 LivingRoom 提交，而不是由 Agent 提交，并且只有在用户查看 `preview` 中的内容并确认后才会执行。每次提议的 `op_id` 都是唯一的：请在提交时附上它，并让 `verify` 按它查询。这样在网络中断后，LivingRoom 可以核实账目是否已登记，避免重复提交。

```json actions/book_invoice.json
{
  "name": "book_invoice",
  "title": "登记发票",
  "service": "books",
  "confirm_label": "确认登记",
  "decline_label": "暂不登记",
  "done": "发票已登记，编号 {{result.id}}",
  "fields": {
    "supplier": { "label": "供应商", "required": true },
    "amount": { "label": "金额", "required": true, "hint": "例如 480.00" },
    "due": { "label": "到期日", "required": true, "hint": "例如 2026-12-30" }
  },
  "preview": ["supplier", "amount", "due"],
  "submit": {
    "http": {
      "method": "POST",
      "url": "{{conn.base}}/bookings",
      "headers": { "Authorization": "Bearer {{conn.key}}" },
      "body": { "reference": "{{op_id}}", "supplier": "{{supplier}}", "amount": "{{amount}}", "due": "{{due}}" }
    }
  },
  "verify": {
    "http": {
      "method": "GET",
      "url": "{{conn.base}}/bookings?reference={{op_id}}",
      "headers": { "Authorization": "Bearer {{conn.key}}" }
    },
    "result": { "items": "bookings", "id": "id", "url": "url", "match": { "reference": "{{op_id}}" } }
  }
}
```

请勿在这些文件中写入密钥。`{{conn.key}}` 代表接收者自行填写的密钥，只能用于 headers。

## 让两位居民协作

一位居民的成果可以触发另一位居民运行：让第二位居民监视第一位的成果文件夹。接收者可在“成果位置”中查看该文件夹，默认为 `文稿/LivingRoom/<名称>`，路径写作 `~/Documents/LivingRoom/<名称>`。

```json automations.json（第二位）
[
  {
    "name": "从简报提取待办",
    "prompt": "收到一份新简报。请提取三项待办，写入 todos.md 并交付。",
    "on": { "folder": "~/Documents/LivingRoom/小研", "match": "*.md" }
  }
]
```

每个文件只触发一次。文件修改后视为新文件；开启日程之前已存在的文件不会触发。请勿让两位居民互相监视对方的文件夹，否则会无限循环。

只有使用 `pack build` 打包时才会保留完整路径。从应用中导出时仅保留最后一级文件夹名称，因为完整路径在其他电脑上无效；接收者需要在“日程”中重新选择文件夹。

## 打包

```sh
livingroom pack check ledger                   # 查看包含和不迁移的内容
livingroom pack build ledger ledger.resident   # 生成要发送的文件
```

该命令可在本仓库中通过 `go build ./cmd/livingroom` 构建。如不想自行构建，可从“文件夹”导入并入住，测试完成后在设置的“导出 / 搬离”中导出。记忆仅在你选择时包含，密钥始终不会包含。

接收者双击文件后，会看到其中包含的内容；“居民可执行的操作”列出文件中的全部命令、地址、文件夹和日程，并注明制作者身份未经验证，建议你事先告知对方。随后填写你设置的填写项、各外部系统的地址和密钥，以及成果位置。如果电脑上没有 Agent 命令行工具，LivingRoom 会提供下载。最后点击“入住”，并开启所需的日程。
