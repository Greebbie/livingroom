package host

import (
	"math"
	"regexp"
	"strings"

	"github.com/Greebbie/livingroom/internal/executor"
	"github.com/Greebbie/livingroom/internal/store"
)

// prices is what models cost by their makers' own lists, in dollars per million
// tokens: in, out, read from a cache. As of 2026-12, from models.dev. It is only
// good for an estimate; a connection can have prices of its own.
var prices = map[string]store.Price{
	"claude-fable-5-2":  {In: 8, Out: 40, Cached: 0.2},
	"claude-fable-5-1":  {In: 10, Out: 50, Cached: 0.25},
	"claude-opus-5-6":   {In: 4, Out: 20, Cached: 0.2},
	"claude-opus-5-5":   {In: 4, Out: 20, Cached: 0.2},
	"claude-opus-5":     {In: 5, Out: 25, Cached: 0.5},
	"claude-sonnet-5-6": {In: 2, Out: 10, Cached: 0.1},
	"claude-sonnet-5-5": {In: 2, Out: 10, Cached: 0.1},
	"claude-sonnet-5":   {In: 2, Out: 10, Cached: 0.2},
	"claude-haiku-5-5":  {In: 0.1, Out: 0.5, Cached: 0.01},
	"claude-haiku-4-5":  {In: 1, Out: 5, Cached: 0.1},

	"gpt-6.3-astra": {In: 8, Out: 40, Cached: 0.4},
	"gpt-6.2-astra": {In: 8, Out: 40, Cached: 0.4},
	"gpt-6.2-sol":   {In: 2, Out: 10, Cached: 0.1},
	"gpt-6.1-sol":   {In: 2, Out: 10, Cached: 0.1},
	"gpt-6-sol":     {In: 2, Out: 10, Cached: 0.2},
	"gpt-6.1-terra": {In: 1, Out: 5, Cached: 0.05},
	"gpt-5.6-luna":  {In: 0.2, Out: 1.2, Cached: 0.02},
	"gpt-6-luna":    {In: 0.1, Out: 0.5, Cached: 0.01},

	"deepseek-flash":    {In: 0.15, Out: 0.6, Cached: 0.003},
	"deepseek-v4-flash": {In: 0.15, Out: 0.6, Cached: 0.003},
	"deepseek-v4-pro":   {In: 0.66, Out: 1.98, Cached: 0.022},

	"gemini-4-carbon":       {In: 4, Out: 20, Cached: 0.2},
	"gemini-4-argon":        {In: 4, Out: 20, Cached: 0.2},
	"gemini-4-neon":         {In: 3, Out: 15, Cached: 0.15},
	"gemini-4-hydrogen":     {In: 1.5, Out: 7.5, Cached: 0.075},
	"gemini-3.8-flash":      {In: 1.5, Out: 7.5, Cached: 0.15},
	"gemini-3.5-flash-lite": {In: 0.3, Out: 2.5, Cached: 0.03},
}

// aliases are the short names Claude Code takes, which its own output replaces
// by the full one.
var aliases = map[string]string{"haiku": "claude-haiku-5-5", "sonnet": "claude-sonnet-5-6", "opus": "claude-opus-5-6", "fable": "claude-fable-5-2"}

var dated = regexp.MustCompile(`-(\d{8}|\d{4}-\d{2}-\d{2}|latest)$`)

// modelName takes off what does not change the price: the provider in front, a
// date or a context size behind.
func modelName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = s[strings.LastIndex(s, "/")+1:]
	s, _, _ = strings.Cut(s, "[")
	s = dated.ReplaceAllString(s, "")
	if a := aliases[s]; a != "" {
		return a
	}
	return s
}

// priceOf looks at the connection first: what the owner typed is what is paid.
func priceOf(model string, c *store.Connection) (store.Price, bool) {
	name := modelName(model)
	if c != nil {
		for m, p := range c.Prices {
			if m != "*" && (m == model || modelName(m) == name) {
				return p, true
			}
		}
		if p, ok := c.Prices["*"]; ok {
			return p, true
		}
	}
	p, ok := prices[name]
	return p, ok
}

// price turns what the CLI reported into what is kept, in millionths of a
// dollar. Nothing is asked of a provider: tokens times a price list. Only an
// amount the vendor really charges is taken as it is.
func price(u executor.Usage, c *store.Connection) (cost int64, kind string) {
	official := c == nil || c.BaseURL == "" // otherwise the CLI has the wrong price list
	if u.Priced && u.Cost > 0 && official {
		return int64(math.Round(u.Cost * 1e6)), store.CostReported
	}
	if u.In+u.Out == 0 {
		return 0, ""
	}
	if p, ok := priceOf(u.Model, c); ok {
		if p.Cached == 0 {
			p.Cached = p.In
		}
		cached := min(u.Cached, u.In)
		return int64(math.Round(float64(u.In-cached)*p.In + float64(cached)*p.Cached + float64(u.Out)*p.Out)), store.CostEstimated
	}
	if u.Cost > 0 && official {
		return int64(math.Round(u.Cost * 1e6)), store.CostEstimated
	}
	return 0, ""
}
