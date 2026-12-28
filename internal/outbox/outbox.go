// Package outbox reads the JSON files a resident writes to workspace/outbox.
package outbox

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"sort"
	"strings"

	"github.com/Greebbie/livingroom/internal/lang"
)

// Help is the fixed part of every AGENTS.md. The examples are complete files:
// a small model copies what it sees.
const Help = `## 怎么把东西交给用户

用户看不到你在这里打的字。要让用户看到，只有一个办法：在当前目录的 outbox/ 里写一个 .json 文件，宿主会收走它。一件事一个文件，一个文件里只有一个 JSON 对象，没有别的字。换行写成 \n，双引号写成 \"。

type 只有四种。照下面的例子写，字段名一个字都不要改。

1. 交付一份成果，type 是 delivery。先把成果写成当前目录里的一个文件，再写这个。例如先写好 report.md，再写 outbox/1.json：

{"type":"delivery","title":"12 月 26 日 供应商对比","file":"report.md","summary":"三家中甲的报价最低，但交期多两周。乙尚未报价。","buttons":[{"key":"open","label":"查看全文","open":true},{"key":"short","label":"仅保留结论"}]}

   file 是那个文件的相对路径。summary 是两三句话的结论，用户先看到它。buttons 可以不写，最多三个，"open":true 的按钮只是打开成果，点别的按钮会再叫你来做。

2. 问用户一个问题，type 是 ask。例如 outbox/2.json：

{"type":"ask","question":"由谁负责回访月亮齿轮厂？","text":"会议决定回访，但未确定负责人。","options":["陈工","林经理"],"allow_text":true}

   options 是用户能直接点的答案，一到三个。"allow_text":true 表示也可以自己写。

3. 提议一个对外操作，type 是 propose。例如 outbox/3.json：

{"type":"propose","action":"操作名","text":"会议已确定负责人，截止日期为下周二。请确认以下内容。","content":{"字段名":"值","另一个字段名":"值"}}

   action 和字段名只能用这份说明最后列出来的。标了“必填”的都要有值，值都写成文字。你只提议，用户点了确认，宿主才去办。

4. 说一件事，type 是 note。例如 outbox/4.json：

{"type":"note","text":"今天没有新的会议记录，因此没有纪要。"}

规则：
- 写好一个就算交了，不要再写第二遍，也不要改名重写。宿主会自己取走。
- 每次开工至少交出一样，否则用户什么也看不到。交付了成果就不用再写 note 复述它。
- ask 和 propose 写完，这次工作就结束。不要等，也不要假设答案。用户答复以后会再叫你。
- 同一件事，要么问，要么提议。缺了必须知道的东西就问，问清楚了下一次再提议。
- 没有做到的事不说做到了。操作办没办成，以宿主告诉你的为准。
- 写给用户的话用第一人称，像一位可靠的同事：书面、简洁、礼貌，不用口语，不用感叹号和表情符号。不提 JSON、outbox、文件名和你用的命令。
`

const maxSize = 256 << 10

type Item struct {
	Type      string                     `json:"type"`
	Title     string                     `json:"title"`
	Text      string                     `json:"text"`
	File      string                     `json:"file"`
	Summary   string                     `json:"summary"`
	Buttons   []Button                   `json:"buttons"`
	Question  string                     `json:"question"`
	Options   []string                   `json:"options"`
	AllowText bool                       `json:"allow_text"`
	Action    string                     `json:"action"`
	Content   map[string]json.RawMessage `json:"content"`
}

// Button is offered under a delivery. Open means it only opens the delivery;
// any other button wakes the resident. A bare string is a button with that label.
type Button struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Open  bool   `json:"open"`
}

func (b *Button) UnmarshalJSON(data []byte) error {
	if len(data) > 0 && data[0] == '"' {
		return json.Unmarshal(data, &b.Label)
	}
	type plain Button
	return json.Unmarshal(data, (*plain)(b))
}

// File is one thing in an outbox file; usually there is one per file. Err is set
// when it cannot be used; during a run that may just mean it is still being
// written.
type File struct {
	Name string
	Key  string // the same for the same content, so ingestion can be repeated safely
	Item Item
	Err  error
}

// Scan reads every .json file directly inside outbox/. Links and folders are
// ignored: a resident may only hand over what it wrote here.
func Scan(workspace *os.Root) ([]File, error) {
	d, err := workspace.Open("outbox")
	if err != nil {
		return nil, err
	}
	entries, err := d.ReadDir(-1)
	d.Close()
	if err != nil {
		return nil, err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	var out []File
	for _, e := range entries {
		if !e.Type().IsRegular() || !strings.HasSuffix(strings.ToLower(e.Name()), ".json") {
			continue
		}
		out = append(out, read(workspace, e.Name())...)
	}
	return out, nil
}

func read(root *os.Root, name string) []File {
	f, err := root.Open("outbox/" + name)
	if err != nil {
		return nil
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxSize+1))
	if err != nil {
		return nil
	}
	sum := sha256.Sum256(b)
	one := File{Name: name, Key: hex.EncodeToString(sum[:12])}
	if len(b) > maxSize {
		one.Err = lang.Errorf("文件过大，超过 256 KB")
		return []File{one}
	}
	items, err := Parse(b)
	if err != nil {
		one.Err = err
		return []File{one}
	}
	var out []File
	for i, it := range items {
		x := one
		if i > 0 {
			x.Key += fmt.Sprintf("|%d", i+1)
		}
		x.Item, x.Err = it, it.check()
		out = append(out, x)
	}
	return out
}

func (i *Item) check() error {
	for _, s := range []*string{&i.Title, &i.Text, &i.Question, &i.Summary} {
		*s = strings.TrimSpace(*s)
	}
	switch i.Type {
	case "delivery":
		if i.Title == "" || i.File == "" {
			return lang.Errorf("delivery 必须包含 title 和 file，file 为已写好的成果文件的相对路径")
		}
		i.Buttons = cleanButtons(i.Buttons)
	case "note":
		if i.Text == "" {
			return lang.Errorf("note 必须包含 text")
		}
	case "ask":
		if i.Question == "" {
			return lang.Errorf("ask 必须包含 question")
		}
		// A card holds three buttons, and a text field counts as one. Options that
		// do not fit are listed in the text and can be typed.
		i.Options = clean(i.Options)
		if len(i.Options) == 0 || len(i.Options) > 3 {
			i.AllowText = true
		}
		if i.AllowText && len(i.Options) > 2 {
			i.Text = strings.TrimSpace(i.Text + lang.T("\n也可以回答：") + lang.Comma(i.Options[2:]))
			i.Options = i.Options[:2]
		}
	case "propose":
		if i.Action == "" || len(i.Content) == 0 {
			return lang.Errorf("propose 必须包含 action 和 content，content 为操作的字段")
		}
	default:
		return lang.Errorf("type 必须为 delivery、ask、propose 或 note，当前为 %q", i.Type)
	}
	return nil
}

var buttonKey = regexp.MustCompile(`^[a-z0-9_-]{1,32}$`)

// cleanButtons keeps the first three buttons that have a label. Keys end up in
// URLs and must be unique, so one that will not do is replaced by b1, b2 or b3.
func cleanButtons(in []Button) []Button {
	var out []Button
	seen := map[string]bool{}
	for _, b := range in {
		if b.Label = strings.TrimSpace(b.Label); b.Label == "" {
			continue
		}
		if len(out) == 3 {
			break
		}
		if !buttonKey.MatchString(b.Key) || seen[b.Key] {
			b.Key = ""
		}
		seen[b.Key] = true
		out = append(out, b)
	}
	for i := range out {
		for n := i + 1; out[i].Key == ""; n = n%3 + 1 {
			if k := fmt.Sprintf("b%d", n); !seen[k] {
				out[i].Key, seen[k] = k, true
			}
		}
	}
	return out
}

func clean(in []string) []string {
	var out []string
	for _, s := range in {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}
