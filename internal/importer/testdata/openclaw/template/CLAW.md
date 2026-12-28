---
agent:
  id: night-clerk
  name: 夜班
  model: some/model
skills:
  - close-up
  - name: missing-one
mcpServers:
  shop:
    command: npx
    args: ["-y", "shop-mcp", "--api-key", "ARG-SENTINEL-99"]
    env:
      SHOP_KEY: ENV-SENTINEL   # never comes over
  board:
    url: https://board.example.com/mcp
automations:
  - id: close
    name: 打烊清单
    schedule:
      cron: "0 22 * * 1-6"
      timezone: Asia/Shanghai
    session: isolated
    message: |
      列出打烊前要做的事。
      一行一件。
    enabled: true
  - id: odd
    name: 每隔一会儿
    schedule: { every: 30m }
    message: 看一眼
---

# 夜班

打烊的时候接手，把店里收好。

## How I work

- 从里往外关灯。

## Never

- 不碰收银机。
