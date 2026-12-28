// Package lang holds the words people read, in two languages. The Chinese
// sentence in the source is the key; en.go has the English for it. A test makes
// sure that no sentence is without one.
package lang

import (
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"time"
)

const (
	Chinese = "zh"
	English = "en"
)

var english atomic.Bool

// Set switches the whole process over. What was written before stays as it is.
func Set(name string) { english.Store(name == English) }

// Now is the language in use.
func Now() string {
	if english.Load() {
		return English
	}
	return Chinese
}

func En() bool { return english.Load() }

// Pick is the language for a system setting such as zh-Hans-CN or en_US.UTF-8.
func Pick(system string) string {
	if strings.HasPrefix(strings.ToLower(system), "zh") {
		return Chinese
	}
	return English
}

// Known says whether there is such a choice; "" follows the system.
func Known(choice string) bool { return choice == "" || choice == Chinese || choice == English }

func T(zh string) string {
	if english.Load() {
		if s, ok := en[zh]; ok {
			return s
		}
	}
	return zh
}

// one has the English for a count of exactly one, where it differs.
var one = map[string]string{
	"MEMORY.md（%d 条）":          "MEMORY.md (%d fact)",
	"automations.md（%d 条无法识别）": "automations.md (%d unreadable entry)",
	"已移除 %d 行疑似密钥的内容":          "Removed %d line that looks like a key",
	"已提交 %d 次，核实时均未查到记录":       "Submitted %d time, but verification found no record",
	"此前另有 %d 次未运行。":            "%d earlier run was also missed.",
	"仍有 %d 位居民使用此连接。":          "Still used by %d resident.",
}

func format(zh string, a []any) string {
	if s, ok := one[zh]; ok && english.Load() && slices.Contains(a, any(1)) {
		return s
	}
	return T(zh)
}

func Sprintf(zh string, a ...any) string { return fmt.Sprintf(format(zh, a), a...) }
func Errorf(zh string, a ...any) error   { return fmt.Errorf(format(zh, a), a...) }

// Error is an error worth comparing with; it is put into words when it is read.
type Error string

func (e Error) Error() string { return T(string(e)) }

// Comma joins a list the way people write one.
func Comma(list []string) string { return strings.Join(list, T("、")) }

// Bare is a sentence without its full stop, to be put into another one.
func Bare(s string) string { return strings.TrimRight(s, "。.") }

// Gap goes between two sentences.
func Gap() string {
	if En() {
		return " "
	}
	return ""
}

// Day is the short name of a day of the week, as in "每周一、三".
func Day(d time.Weekday) string {
	if En() {
		return d.String()[:3]
	}
	return string([]rune("日一二三四五六")[d])
}

// InWeek is a day of the week in a sentence about the days to come.
func InWeek(d time.Weekday) string {
	if En() {
		return d.String()
	}
	return "周" + Day(d)
}

func Weekday(d time.Weekday) string {
	if En() {
		return d.String()
	}
	return "星期" + Day(d)
}

// Date is a day of this year.
func Date(t time.Time) string {
	if En() {
		return t.Format("Jan 2")
	}
	return fmt.Sprintf("%d 月 %d 日", int(t.Month()), t.Day())
}
