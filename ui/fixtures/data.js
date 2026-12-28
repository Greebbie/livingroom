// FIXTURE DATA. Every name, number, link and ticket id here is made up for the
// visual test bed (SR-1042 included). None of it is shipped as product content.
export const DATE = [2026, 11, 26]; // a Saturday
const MODES = [['ask', '每次询问', '每次修改文件或运行命令前，都等待确认'], ['accept-edits', '自动改文件', '自动修改居民文件夹和成果位置，其他操作需等待确认'], ['auto', '自动运行', '自动修改文件和运行命令，不逐次询问；运行引擎自带的安全检查仍然有效'], ['full-access', '完全授权', '不询问，也没有沙箱限制，可操作整台电脑']]
  .map(([name, title, detail]) => ({ name, title, detail }));
const at = (h, m = 0, day = 0) => {
  const p = n => String(n).padStart(2, '0');
  return `2026-12-${p(26 + day)}T${p(h)}:${p(m)}:00+08:00`;
};

const look = (species, coat, pattern, accessory, hat, held, seed) => ({ species, coat, pattern, accessory, hat, held, seed });
export const LOOKS = {
  yan: look('bear', 'cream', 'plain', 'scarf', 'beret', '', 125), mi: look('owl', 'brown', 'plain', 'badge', 'cap', '', 101),
  zhang: look('sheep', 'gray', 'plain', 'glasses', '', '', 3), he: look('turtle', 'ochre', 'patch', '', 'beanie', '', 11), bao: look('seal', 'gray', 'plain', '', '', 'mug', 5),
  pai: look('penguin', 'blue', 'plain', 'tie', '', '', 2), yi: look('mouse', 'cream', 'patch', 'satchel', 'beret', '', 9), cai: look('cat', 'brown', 'plain', '', 'leaf', '', 4),
  shu: look('fox', 'tan', 'blaze', '', 'beret', 'plant', 6), fa: look('duck', 'cream', 'plain', '', '', 'book', 8), tu: look('panda', 'black', 'plain', 'bandana', '', '', 10),
  cang: look('hedgehog', 'umber', 'plain', 'glasses', '', '', 12), zhao: look('rabbit', 'peach', 'plain', 'scarf', '', '', 13), biao: look('elephant', 'slate', 'plain', '', 'straw', '', 14),
};
const MODEL = { executor: 'claude', executor_title: 'Claude Code', model: 'haiku', effort: '', connection_id: '', connection_name: '' };
const resident = (id, name, purpose, o = {}) => ({
  id, name, role: '', purpose, appearance: LOOKS[id], model: MODEL, run: null, unread: 0, pending: 0, resting: false, rest_until: null,
  next: { automation_id: 's_' + id, name: '每日', at: at(8, 0, 1) }, watching: '', ...o,
});
const work = step => ({ id: 'u_9', kind: 'automation', name: '每日简报', step, started_at: at(8) });

const yan = o => resident('yan', '小研', '我每天早上跟踪行业动态，整理成一页简报。', o);
const mi = o => resident('mi', '小秘', '我将会议记录整理成纪要，并跟进待办。', { role: '会议秘书', model: { ...MODEL, executor: 'codex', executor_title: 'Codex', model: 'gpt-5.6-luna' }, next: { automation_id: 's_mi', name: '每日整理', at: at(18) }, ...o });
const zhang = o => resident('zhang', '小账', '我在每个工作日结束前核对账目。', o);
const he = o => resident('he', '小合', '我跟踪合同的到期日期并提前提醒。', o);
const bao = o => resident('bao', '小包', '收发快递并登记单号。', o);

const others = [['pai', '小排', '安排排期，查询成员空闲时间。', { run: work('正在安排下周排期') }], ['yi', '小译', '翻译往来邮件。', { run: work('正在查看第 2 封邮件') }], ['cai', '小采', '采购比价。', { resting: true }], ['shu', '小数', '每周五提交数据周报。', { unread: 1 }],
  ['fa', '小法', '初审合同，标注存疑条款。', { run: work('正在撰写审阅意见') }], ['tu', '小图', '为文章配图。', { run: work('正在画第 2 张') }], ['cang', '小仓', '库存盘点。', { run: work('正在编制清单') }], ['zhao', '小招', '简历筛选。', { pending: 1 }], ['biao', '小标', '整理投标资料。', {}]];
const act = (key, label, style = 'secondary', input = false) => ({ key, label, style, input });
const msg = (id, who, kind, title, body, o = {}) => ({
  id, resident_id: who, resident_name: { yan: '小研', mi: '小秘', zhang: '小账', he: '小合' }[who], run_id: 'u_' + id, kind, title, body, actions: [],
  section: 'new', needs_you: false, created_at: at(8, 6), read_at: null, resolved_at: null, resolution: '', context_message_id: '',
  delivery: null, operation: null, ...o,
});

const BRIEF = `# 12 月 26 日行业简报

今天查阅了 14 个来源，选出三件要事，其中两件与我们相关。

## 1. 谐波减速器再次降价

两家国产厂商将 14 和 17 型号的报价下调约 10%，交期由六周缩短至四周。

- 与我们的关系：一季度备货可推迟两周再决定。
- 来源：[厂商公告](https://example.com/a)，2026-12-25 发布

## 2. 一家同行公布了装配线的节拍数据

单台装配时间从 52 分钟降至 41 分钟，主要节省在力矩复检环节。

- 与我们的关系：我们同样有复检环节，但做法不同。
- 来源：[公开课讲义](https://example.com/b)，2026-12-25 发布

## 仍值得关注的较早消息

### 3. 12 月 11 日：协作机器人新标准开始征求意见

征求意见截至 1 月 20 日，主要修改接触力的测量方法。

- 来源：[征求意见稿](https://example.com/c)，2026-12-11 发布

---

未能打开的来源：协会月度数据。
`;
const delivery = { id: 'd_1', resident_id: 'yan', run_id: 'u_1', message_id: 'm_brief', title: '12 月 26 日简报', summary: '三件要事，其中两件与我们相关。', file_name: 'brief-1226.md', mime: 'text/markdown', size: 2314, trial: false, saved_to: '/Users/me/Documents/小研/brief-1226.md', created_at: at(8, 6) };

const brief = o => msg('m_brief', 'yan', 'delivery', '12 月 26 日简报', '今天查阅了 14 个来源，选出三件要事，其中两件与我们相关。一个来源未能打开。', {
  delivery, actions: [{ ...act('b1', '查看今日简报', 'primary'), open: true }, act('b2', '仅看与我们相关的'), act('b3', '重试未打开的来源', 'text')], ...o,
});
const ask = o => msg('m_ask', 'mi', 'ask', '是否为月亮齿轮厂创建工单？', '昨天的会议中，客户反映三号机主轴有异响，希望下周安排检查。纪要未注明负责人。', {
  actions: [act('opt1', '选择负责人并预览工单', 'primary'), act('opt2', '查看纪要原文'), act('opt3', '暂不创建', 'text')],
  section: 'waiting', needs_you: true, created_at: at(9, 2), ...o,
});
const permission = o => msg('m_perm', 'yan', 'permission', '运行命令', 'curl -s https://example.com/price.csv | head -20', {
  actions: [act('allow', '允许一次', 'primary'), act('always', '本次运行均允许'), act('deny', '拒绝'), act('auto', '不再逐次询问：将这位居民改为自动运行', 'text')], section: 'waiting', needs_you: true, created_at: at(9, 40), ...o });
const overBudget = msg('m_budget', 'yan', 'budget', '本月预算已用完', '本月已使用约 $20.40，上限为 $20。我已暂停新的任务，日程也不会运行。1 月 1 日重置。', {
  actions: [act('raise', '提高上限', 'primary', true), act('wait', '等待下月')], section: 'waiting', needs_you: true, created_at: at(9, 50) });
const note = msg('m_note', 'zhang', 'note', '昨日对账推迟 40 分钟完成', '电脑在 17:00 处于睡眠状态，我在 17:40 补运行了一次。账目已核对平衡。', { created_at: at(17, 44, -1) });
const old = [
  msg('m_o1', 'yan', 'delivery', '12 月 25 日简报', '', { section: 'earlier', read_at: at(9, 0, -1), created_at: at(8, 5, -1), delivery: { ...delivery, id: 'd_0', title: '12 月 25 日简报', created_at: at(8, 5, -1) } }),
  msg('m_o2', 'mi', 'ask', '是否将周三的会议改到下午？', '', { section: 'earlier', read_at: at(15, 0, -2), created_at: at(14, 30, -2), resolved_at: at(15, 1, -2), resolution: '改到 15:00' }),
];

const PREVIEW = [['customer', '客户', '月亮齿轮厂'], ['device', '设备', '三号机，主轴'], ['task', '任务内容', '上门检查主轴异响，携带备用轴承'], ['owner', '负责人', '周工'], ['due', '截止日期', '12 月 31 日']].map(([key, label, value]) => ({ key, label, value }));
const ORDER = ['confirmed', 'submitting', 'verifying', 'succeeded'];
const op = (state, o = {}) => ({
  id: 'o_1', resident_id: 'mi', message_id: 'm_op', name: 'create_ticket', title: '创建工单', target: 'https://tickets.example.com', state,
  preview: PREVIEW, content_hash: 'sha256:0', reason: '', result: null,
  followups: [{ name: 'link_minutes', title: '将工单链接添加到纪要', state: 'pending', reason: '' }],
  summary: '', can_retry: false, retry_label: '', attempts: 0,
  log: ORDER.slice(0, ORDER.indexOf(state) + 1).map(s => ({ at: at(9, 5), state: s, detail: '' })),
  created_at: at(9, 4), confirmed_at: null, finished_at: null, ...o,
});
const RESULT = { id: 'SR-1042', url: 'https://tickets.example.com/SR-1042' };
const opMsg = (operation, o = {}) => msg('m_op', 'mi', 'propose', '创建工单', '会议已确定负责人和截止日期。请确认以下内容，无误后我将创建工单。', {
  operation, section: 'waiting', needs_you: operation.state === 'proposed', created_at: at(9, 4), read_at: at(9, 4),
  actions: operation.state === 'proposed' ? [act('confirm', '确认创建', 'primary'), act('decline', '暂不创建')] : [], ...o,
});
export const opDone = m => ({ ...m, section: 'earlier', needs_you: false, resolved_at: at(9, 5), actions: [], operation: op('succeeded', {
  result: RESULT, summary: '工单已创建，编号 SR-1042。', followups: [{ name: 'link_minutes', title: '将工单链接添加到纪要', state: 'succeeded', reason: '' }] }) });
export const opAt = (m, state) => ({ ...m, needs_you: false, actions: [], operation: op(state) });
export const makeProposal = () => opMsg(op('proposed'));
export const newcomer = () => mi({ next: null, model: MODEL });

const automation = (id, who, name, prompt, cron, when_text, today, o = {}) => ({ id, resident_id: who, name, prompt, cron, on: null, timezone: '', when_text, missed: 'catch_up', enabled: true, next_at: at(8, 0, 1), today, ...o });
const run = (id, kind, name, status, from, to, reason = '') => ({ id, resident_id: 'yan', kind, name, status, step: '', reason, automation_id: '', slot: null, created_at: from, started_at: from, ended_at: to, cost: status === 'done' ? { usd: 0.42, estimated: true, tokens_in: 51200, tokens_out: 2100, tokens_cached: 30000 } : null });
const detail = {
  yan: {
    settings: {
      home: '/Users/me/Library/Application Support/LivingRoom/residents/小研', source: 'resident', moved_in_at: at(10, 0, -12), delivery_dir: '/Users/me/Documents/小研',
      skills: [
        { name: 'brief', description: '撰写每日简报：查阅来源，选出三件要事，整理成一页并注明出处。', enabled: true },
        { name: 'weekly', description: '每周六将五份简报汇总为一页小结。', enabled: true, problem: '' },
        { name: 'price-table', description: '将多家报价整理成对比表。', enabled: false }],
      memory: { facts: 6, latest: '简报首先报告减速器，并补充两家报价。', files: [{ path: 'MEMORY.md', size: 412 }, { path: 'memory/来源.md', size: 980 }, { path: 'memory/供应商.md', size: 1510 }] },
      automations: [
        automation('s_yan', 'yan', '每日简报', '使用 brief 技能撰写今天的简报。', '0 8 * * *', '每天 8:00', { status: 'fired', at: at(8) }),
        automation('s_week', 'yan', '每周小结', '使用 weekly 技能撰写本周小结。', '0 17 * * 6', '每周六 17:00', { status: 'pending', at: at(17) }, { missed: 'skip', next_at: at(17) })],
      tools: [
        { name: 'search', url: 'https://mcp.example.com/search', command: '', args: [], keys: [{ name: 'Authorization', set: true }], enabled: true },
        { name: 'notes', url: '', command: 'npx', args: ['-y', 'notes-mcp'], keys: [{ name: 'NOTES_TOKEN', set: false }], enabled: false }],
      actions: [], services: [], problems: {},
      permission: { mode: 'accept-edits', title: '自动改文件', detail: MODES[1].detail, modes: MODES },
      budget: { cap: 20, used: 3.2, estimated: true, tokens_in: 91000, tokens_out: 7400, tokens_cached: 60000, unpriced: 0, resets_at: '2027-01-01T00:00:00+08:00', timezone: '', full: false },
      notifications: { needs_permission: true, task_complete: true, could_not_finish: true },
      allowance: { title: 'Claude Code', as_of: at(8, 6), windows: [{ minutes: 300, used: 38, resets_at: at(13), reached: false }, { minutes: 10080, used: 12, resets_at: at(9, 0, 5), reached: false }] },
    },
    runs: [
      run('u_1', 'automation', '每日简报', 'done', at(8), at(8, 6)),
      run('u_0', 'chat', '', 'done', at(16, 12, -1), at(16, 15, -1)),
      run('u_x', 'automation', '每日简报', 'interrupted', at(8, 0, -2), at(8, 1, -2), '电脑曾重启，稍后已补运行')],
    deliveries: [delivery],
  },
};
const blank = { settings: { ...detail.yan.settings, source: 'orca', allowance: null, memory: { facts: 0, latest: '', files: [] }, tools: [],
  skills: [{ name: 'minutes', description: '将会议记录整理成纪要，逐项注明负责人和日期。', enabled: true }],
  services: [{ name: 'tickets', title: '工单系统', base_url: 'https://tickets.example.com', has_key: true }],
  actions: [{ name: 'create_ticket', title: '创建工单', kind: 'http', service: 'tickets', commands: [], definition: '{\n  "name": "create_ticket",\n  "title": "创建工单"\n}', last: { id: 'o_1', state: 'succeeded', summary: '工单已创建，编号 SR-1042。', at: at(9, 5) } }],
  automations: [automation('s_mi', 'mi', '每日整理', '整理今天的会议记录。', '0 18 * * 1-5', '工作日 18:00', { status: 'pending', at: at(18) })] }, runs: [], deliveries: [] };
export const BROKEN = '第 5 行附近格式有误：缺少逗号';
export const FILES = {
  'automations.json': '[\n  {\n    "id": "s_yan",\n    "name": "每日简报",\n    "cron": "0 8 * * *",\n    "prompt": "使用 brief 技能撰写今天的简报。",\n    "enabled": true\n  }\n]\n',
  'skills/weekly/SKILL.md': '---\nname: weekly\ndescription: 每周六将五份简报汇总为一页小结。\n---\n\n仅收录最近五天的简报。\n',
  'SOUL.md': '# 小研\n\n我每天早上跟踪行业动态，整理成一页简报。\n\n## How I work\n\n- 先查阅来源，再得出结论，每件事注明出处。\n- 只写三件要事，与你们相关的排在前面。\n- 未能打开的来源列在最后。\n\n## Never\n\n- 不把推测写成事实。\n- 不代你对外发送任何内容。\n',
  'MEMORY.md': '- 2026-12-25 简报首先报告减速器，并补充两家报价。\n- 2026-12-22 协会的月度数据每月 26 日更新。\n',
};
// Only listed where it is found.
export const LEGACY = { name: 'gemini', title: 'Gemini CLI（旧版）', program: 'gemini', available: true, version: '0.70.1', signed_in: '', private: false, note: '登录状态未知', sign_in: 'gemini', free: '', models: [], efforts: [] };
export const OPTIONS = {
  modes: MODES,
  executors: [
    { name: 'claude', title: 'Claude Code', path: '/opt/homebrew/bin/claude', available: true, version: '2.1.354', signed_in: 'yes', private: false, note: '已登录', sign_in: '', free: '', models: ['haiku', 'sonnet', 'opus'], efforts: ['low', 'medium', 'high'] },
    { name: 'codex', title: 'Codex', path: '/opt/homebrew/bin/codex', available: true, version: '0.178.0', signed_in: 'no', private: false, note: '尚未登录', sign_in: 'codex login', free: '', models: [], efforts: ['low', 'medium', 'high'] },
    { name: 'antigravity', title: 'Antigravity（原 Gemini CLI）', available: true, version: '1.6.4', signed_in: 'yes', private: false, note: '已登录', sign_in: '', free: '', models: ['gemini-4-neon'], efforts: ['low', 'medium', 'high', 'xhigh'] },
    { name: 'grok', title: 'Grok', available: false, version: '', signed_in: '', private: false, note: '未找到 grok', sign_in: '', free: '', models: [], efforts: [] },
    { name: 'opencode', title: 'opencode', available: false, version: '', signed_in: '', private: false, note: '未找到 opencode', sign_in: '', free: '', models: [], efforts: [] }].map(e => ({ ...e, program: { antigravity: 'agy' }[e.name] || e.name })),
  looked: ['/usr/bin', '/bin', '/Users/me/.local/bin', '/opt/homebrew/bin'],
  install: { offered: true, title: 'opencode', version: '2.6.7', size: 113797936, page: 'https://example.com', folder: '/Users/me/Library/Application Support/LivingRoom/tools/opencode', state: '', source: '', done: 0, message: '' },
  connections: [{ id: 'c_1', name: '公司接口', base_url: 'https://llm.example.com', has_key: true, used_by: 1, prices: { '*': { in: 0.28, out: 0.42 } } }],
  prices: { 'claude-haiku-5-5': { in: 0.1, out: 0.5, cached: 0.01 }, 'deepseek-flash': { in: 0.15, out: 0.6, cached: 0.003 } },
  samples: [['yan', '小研', '行业研究', '我每天早上跟踪一个行业的最新动态，选出三件要事，整理成一页简报并附上出处。'], ['mi', '小秘', '会议秘书', '我将你放入文件夹的会议记录整理成纪要，记录待办，并拟好需要创建的工单供你确认。']].map(([id, name, role, purpose]) => ({ id, name, role, purpose, appearance: LOOKS[id] })),
  sources: ['sample', 'new', 'resident', 'orca', 'openclaw', 'folder'].map(kind => ({ kind, available: true, path: '' })), documents: '/Users/me/Documents',
};
export const BOTS = [{ id: 'b_1', name: '小账', agent: 'codex', purpose: '我在每个工作日结束前核对账目。', paused: false }, { id: 'b_2', name: '小合', agent: 'claude', purpose: '我跟踪合同的到期日期并提前提醒。', paused: true }];
const userSaid = msg('m_u', 'yan', 'user', '', '明天请重点关注减速器', { created_at: at(16, 12, -1), read_at: at(16, 12, -1), section: 'earlier' });
const answered = msg('m_ua', 'yan', 'note', '', '已记录。明天的简报将首先报告减速器，并补充两家报价。', { created_at: at(16, 15, -1), read_at: at(16, 20, -1), section: 'earlier' });

const row = (group, what, detail) => ({ group, what, detail, kind: { 日程: 'automation', 外部系统: 'service', 模型服务: 'connection' }[what] || '' });
const can = (what, detail) => ({ what, detail });
export const PREVIEWS = {
  new: { source: 'new', name: '小记', purpose: '每晚将当天的支出整理成表。', appearance: LOOKS.he, blanks: [], services: [], connection: null, rows: [row('ready', '角色设定', 'SOUL.md，已创建初稿')] },
  resident: { source: 'resident', name: '小研', purpose: '我每天早上跟踪行业动态，整理成一页简报。', appearance: LOOKS.yan, connection: null, services: [],
    blanks: [{ key: 'industry', label: '关注的行业', hint: '尽量具体', options: [], default: '', required: true }, { key: 'length', label: '简报篇幅', hint: '', options: ['一页', '半页', '仅三句话'], default: '一页', required: true }],
    rows: [row('ready', '角色设定', 'SOUL.md'), row('ready', '技能', 'brief、weekly'), row('ready', '日程', '每日简报 · 每天 8:00 · 默认关闭'), row('ready', '日程', '每周小结 · 每周六 17:00 · 默认关闭')] },
  // A file somebody made from packs/zh/penny; the rows are worded as internal/importer words them.
  penny: { source: 'resident', name: '小秘', purpose: '我将会议记录整理成纪要，并跟进待办。', appearance: LOOKS.mi, connection: null,
    services: [{ name: 'tickets', title: '工单系统', base_url: '', needs_key: false }],
    blanks: [{ key: 'people', label: '常见参会人', hint: '姓名和分工，以顿号分隔，可留空', options: [], default: '', required: false }, { key: 'style', label: '纪要详细程度', hint: '', options: ['仅结论和待办', '包含讨论过程'], default: '仅结论和待办', required: true }],
    rows: [row('ready', '角色设定', '我将会议记录整理成纪要，并跟进待办。'), row('ready', '技能', 'follow-up、minutes'), row('ready', '日程', '整理会议记录 · “会议记录”有新文件时 · 默认关闭'), row('ready', '日程', '每周跟进 · 每周五 16:00 · 默认关闭'),
      row('ready', '外部操作', '创建工单 · 每次执行前确认'), row('reconnect', '外部系统', '工单系统，填写地址，可稍后补充')],
    abilities: [can('外部操作', '创建工单 · 确认后连接 “工单系统”（地址由你填写）'), can('日程', '整理会议记录 · “会议记录”有新文件时 · 监视成果位置中的“会议记录”'), can('日程', '每周跟进 · 每周五 16:00')] },
  orca: { source: 'orca', name: '小账', purpose: '我在每个工作日结束前核对账目。', appearance: LOOKS.zhang, blanks: [], services: [], connection: null,
    rows: [row('ready', '角色设定', 'SOUL.md'), row('ready', '记忆', '14 条，3 个主题文件'), row('ready', '技能', 'reconcile、month-end'), row('ready', '日程', '对账 · 工作日 17:00 · 默认关闭'),
      row('reconnect', '模型', 'Orca 未提供模型和思考深度，使用默认值'), row('reconnect', '工具', 'ledger · https://mcp.example.com，需填写 Authorization · 默认关闭'),
      row('left', '聊天和登录', '不迁移聊天记录、日志和连接器登录'), row('left', '日程', '年底盘点：仅运行一次，不迁移')] },
};
// The same file from somebody who works with a service of their own, and one with more to fill in than there is room for.
const deepseek = row('reconnect', '模型服务', 'https://llm.example.com，需填写密钥');
PREVIEWS.keyed = { ...PREVIEWS.penny, connection: { name: 'DeepSeek', base_url: 'https://llm.example.com' }, rows: [...PREVIEWS.penny.rows, deepseek], needs: 'deepseek-flash' };
// Everything a file can bring, and a maker who would like it to be asked less.
PREVIEWS.able = { ...PREVIEWS.penny, suggested_permission: 'auto', suggested_permission_reason: '每天要打开许多网页', abilities: [can('工具', 'notes · 开启后在本机运行 npx -y notes-server'), can('工具', 'ledger · 开启后连接 https://mcp.example.com'), ...PREVIEWS.penny.abilities] };
PREVIEWS.nameless = { ...PREVIEWS.keyed, needs: '' };
PREVIEWS.much = { ...PREVIEWS.keyed, services: ['工单系统', '客户', '备件', '地址'].map((title, i) => ({ name: 's' + i, title, base_url: '', needs_key: true })),
  rows: [...PREVIEWS.penny.rows.slice(0, 5), ...['工单系统', '客户', '备件', '地址'].map(title => row('reconnect', '外部系统', title + '，填写地址和密钥，可稍后补充')), deepseek] };
PREVIEWS.long = { ...PREVIEWS.orca, rows: [...PREVIEWS.orca.rows.slice(0, 4), ...Array.from({ length: 24 }, (_, i) => row('ready', '日程', `第 ${i + 1} 条 · 每天 ${i % 24}:00`)), ...PREVIEWS.orca.rows.slice(4)] };
for (const p of Object.values(PREVIEWS)) Object.assign(p, { abilities: p.abilities || [], unverified: p.source === 'resident', suggested_permission: p.suggested_permission || '', suggested_permission_reason: p.suggested_permission_reason || '', token: 'p_1', expires_at: at(12), model: { executor: 'claude', model: p.needs || '', effort: '' }, default_delivery_dir: `/Users/me/Documents/LivingRoom/${p.name}` });

const trio = [yan({ run: work('正在查看第 3 个来源') }), mi({ unread: 1 }), zhang({ resting: true, rest_until: at(8, 0, 2) })];
const box = [ask(), brief(), note, ...old];
const card = extra => ({ residents: [yan({ unread: 0, role: '行业研究' }), mi(), zhang()], messages: [brief({ read_at: at(8, 30), section: 'waiting', needs_you: true }), answered, userSaid], view: { name: 'card', id: 'yan', ...extra } });
// The week is used up, and the CLI did not say how far the other one is.
const planOut = () => { const f = card({ tab: 'settings' }), limit = 'Claude Code 本周额度已用完，周四 9:00 重置。'; Object.assign(f.residents[0], { limit }); f.residents[2].limit = limit; f.allowance = { title: 'Claude Code', as_of: at(8, 6), windows: [{ minutes: 300, used: null, resets_at: at(13), reached: false }, { minutes: 10080, used: null, resets_at: at(9, 0, 5), reached: true }] }; return f; };
const movein = o => ({ residents: [], view: { name: 'movein', ...o } });
const opView = m => ({ residents: [yan(), mi({ pending: m.needs_you ? 1 : 0, run: null }), zhang()], messages: [m], view: { name: 'card', id: 'mi' } });

// The five of the pictures in docs/images (scripts/shots.sh): two at work, one with news, one
// waiting for a decision and one asleep. In `flow` only the one that is waiting has a mark.
const five = o => [
  yan({ role: '行业研究', run: work('正在查看第 3 个来源') }), mi({ pending: 1, next: null, watching: '会议记录', ...o }), zhang({ role: '对账', run: work('正在编制本周对账单') }),
  he({ role: '合同管理', unread: o ? 0 : 1 }), bao({ role: '快递收发', resting: true, rest_until: at(8, 0, 2) })];
const minutes = msg('m_min', 'mi', 'delivery', '12 月 26 日项目会纪要', '确定两项，待办三项。月亮齿轮厂的主轴需在本周检查。', {
  delivery: { ...delivery, id: 'd_m', resident_id: 'mi', message_id: 'm_min', title: '12 月 26 日项目会纪要', summary: '确定两项，待办三项。', file_name: 'minutes-1226.md' },
  section: 'earlier', read_at: at(9, 3), created_at: at(9, 3) });
const expiring = msg('m_he', 'he', 'note', '两份合同将于下月到期', '仓库租约于 1 月 15 日到期，保洁合同于 1 月 31 日到期。', { created_at: at(9, 30) });
const ticket = o => [opMsg(op('proposed'), o), minutes];
const minuted = { ...run('u_m', 'automation', '整理会议记录', 'done', at(9, 1), at(9, 3)), resident_id: 'mi', cost: { usd: 0.02, estimated: true, tokens_in: 21400, tokens_out: 1900, tokens_cached: 12000 } };

// A normal morning: yesterday's brief, and today's not read yet.
const robots = (id, day, body, o) => msg('m_r' + id, 'yan', 'delivery', `12 月 ${26 + day} 日 工业机器人简报`, body, {
  delivery: { ...delivery, id: day ? 'd_0' : 'd_1', message_id: 'm_r' + id, title: `12 月 ${26 + day} 日 工业机器人简报`, file_name: `简报 2026-12-${26 + day}.md`, saved_to: `/Users/me/Documents/小研/简报 2026-12-${26 + day}.md`, created_at: at(8, 6, day) },
  actions: [{ ...act('b1', '查看全文', 'primary'), open: true }, act('b2', '仅看与我们相关的')], created_at: at(8, 6, day), ...o });
const mornings = [robots('t', 0, '今日重点：谐波减速器报价下调约 10%，给月亮齿轮厂的报价可重新核算。另外两件：一家同行公布了装配节拍数据；协作机器人新标准开始征求意见。'),
  robots('y', -1, '今日重点：伺服电机交期延长至八周，月亮齿轮厂的备件需提前下单。另外两件：行业协会发布年度出货量；一家同行在苏州设立服务中心。', { read_at: at(8, 40, -1), section: 'earlier' })];
const mornRuns = [{ ...run('u_1', 'automation', '每日简报', 'done', at(8), at(8, 6)), cost: { usd: .06, estimated: true, tokens_in: 51200, tokens_out: 2100, tokens_cached: 30000 } }, { ...run('u_0', 'automation', '每日简报', 'done', at(8, 0, -1), at(8, 7, -1)), cost: { usd: .05, estimated: true, tokens_in: 46800, tokens_out: 1900, tokens_cached: 28000 } }];

const emptied = run('u_e', 'schedule', '每日简报', 'empty', at(8), at(8, 1), 'Failed to create the process');
export const DETAIL = detail, BLANK = blank, MINUTED = minuted, EMPTIED = emptied, MORNINGS = mornRuns, DOCS = { d_1: BRIEF, d_0: BRIEF.replaceAll('26 日', '25 日'), d_t: BRIEF, d_m: '# 项目会 · 2026-12-26\n' };
// name -> { time, residents, messages, view }
export const FIXTURES = {
  empty: { residents: [], time: '14:00' }, scanning: { residents: [], time: '14:00' }, 'scanning-bare': { residents: [], time: '14:00' }, app: { residents: [yan(), mi(), zhang()], view: { name: 'app' } },
  dawn: { time: '06:30', residents: [yan({ run: work('工作中') }), mi(), zhang({ resting: true })] },
  day: { time: '10:20', residents: trio, messages: [ask()] },
  crew: { time: '10:20', residents: [yan({ role: '行业研究' }), mi({ role: '会议秘书兼行政助理', next: null, watching: '会议记录' }), zhang({ role: '应收应付对账' }), he({ role: '合同到期提醒' }), bao({ role: '快递收发登记' })] },
  shelf: { time: '10:20', residents: five(), messages: [expiring] },
  result: { time: '08:20', residents: five({ pending: 0 }).map(r => r.id === 'yan' ? yan({ role: '行业研究', unread: 1 }) : r), messages: mornings, view: { name: 'card', id: 'yan' } },
  handover: { time: '09:04', residents: five().filter(r => !['mi', 'he'].includes(r.id)), view: { name: 'movein', preview: 'penny' } },
  movein: { ...movein({ preview: 'penny' }), time: '10:20', residents: five().filter(r => !['mi', 'he'].includes(r.id)) },
  ...Object.fromEntries(['keyed', 'nameless', 'much', 'able'].map(k => ['movein-' + k, movein({ preview: k })])), 'movein-signin': movein({ preview: 'penny' }),
  one: { time: '10:20', residents: [yan()] }, two: { time: '10:20', residents: [yan(), mi()] },
  bare: movein({ preview: 'resident' }),
  dusk: { time: '18:10', residents: [yan(), mi({ run: work('正在整理今天的会议记录') }), zhang({ pending: 1 })] },
  night: { time: '21:40', residents: [yan({ resting: true, rest_until: at(8, 0, 1) }), mi({ unread: 1 }), zhang({ run: work('正在核对第 2 本账') })], messages: [ask()] },
  five: { time: '15:00', residents: [yan({ run: work('正在查看第 3 个来源') }), mi({ unread: 1 }), zhang(), he(), bao({ pending: 1 })], messages: [ask()] },
  many: { time: '10:20', residents: [yan({ run: work('正在查看第 3 个来源') }), mi({ pending: 1 }), zhang({ run: work('正在核对第 2 本账') }), he({ resting: true }), bao({ unread: 1 }), ...others.map(([id, name, purpose, o]) => resident(id, name, purpose, o))], messages: [ask()] },
  full: { time: '15:00', max: 5, residents: [yan(), mi(), zhang(), he(), bao()] },
  inbox: { residents: [yan({ unread: 1 }), mi({ unread: 1 }), zhang({ unread: 1 })], messages: box, view: { name: 'inbox' } },
  doc: { residents: [yan({ unread: 1 }), mi(), zhang()], messages: box, view: { name: 'doc', message: 'm_brief' } },
  card: card(), 'card-context': card({ context: { id: 'm_brief', title: '12 月 26 日简报' } }),
  ...Object.fromEntries(['soul', 'model', 'permission', 'budget', 'notify', 'skills', 'memory', 'automations', 'tools', 'look', 'leave'].map(k => ['set-' + k, card({ tab: 'settings', open: k })])),
  ...Object.fromEntries(['gemini', 'nogemini'].map(k => { const f = card({ tab: 'settings', open: 'model' }); f.residents[0].model = { ...f.residents[0].model, executor: 'gemini', executor_title: 'Gemini CLI（旧版）', model: '', effort: '' }; return ['set-' + k, f]; })),
  finished: card(), settings: card({ tab: 'settings' }), 'plan-out': planOut(), broken: card({ tab: 'settings', open: 'automations' }),
 'set-actions': { ...card({ tab: 'settings', open: 'actions' }), view: { name: 'card', id: 'mi', tab: 'settings', open: 'actions' } },
  'movein-sample': movein({ source: 'sample' }), 'movein-new': movein({ source: 'new' }), 'movein-resident': movein({ source: 'resident' }), 'movein-orca': movein({ source: 'orca' }), 'movein-folder': movein({ source: 'folder' }),
  'preview-new': movein({ preview: 'new' }), 'preview-resident': movein({ preview: 'resident' }), 'preview-orca': movein({ preview: 'orca' }), 'preview-long': movein({ preview: 'long' }),
  permission: { residents: [yan({ run: work('等待批准'), pending: 1 }), mi(), zhang()], messages: [permission(), answered, userSaid], view: { name: 'inbox' } },
  budget: { residents: [yan({ unread: 1 }), mi(), zhang()], messages: [overBudget], view: { name: 'inbox' } },
  ask: { residents: [yan(), mi({ unread: 1 }), zhang()], messages: [ask()], view: { name: 'inbox' } },
  'op-before': opView(opMsg(op('proposed'))),
  'op-many': opView(opMsg({ ...op('proposed'), preview: [...PREVIEW, ...['联系人', '电话', '地址', '备件', '工时', '备注'].map((label, i) => ({ key: 'x' + i, label, value: '待填 ' + (i + 1) }))] })),
  'op-progress': opView(opAt(opMsg(op('proposed')), 'verifying')),
  'op-done': opView(opDone(opMsg(op('proposed')))),
  'op-partial': opView(opMsg(op('succeeded', { result: RESULT, summary: '工单已创建，编号 SR-1042。纪要未更新。', can_retry: true, followups: [{ name: 'link_minutes', title: '将工单链接添加到纪要', state: 'failed', reason: '文件不存在：2026-12-26.md' }] }),
    { needs_you: true, actions: [act('retry', '重试：将工单链接添加到纪要', 'primary'), act('handled', '自行处理')] })),
  'op-human': opView(opMsg(op('needs_human', { log: ['confirmed', 'submitting', 'verifying'].map(state => ({ at: at(9, 5), state, detail: '' })), summary: '无法确定工单是否已创建。', reason: '提交后未收到答复，核实时也无法连接工单系统。' }),
    { needs_you: true, actions: [act('retry', '重新核实', 'primary'), act('handled', '自行处理')] })),
};
