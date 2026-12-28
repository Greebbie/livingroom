package api

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"sync"

	"github.com/Greebbie/livingroom/internal/host"
	"github.com/Greebbie/livingroom/internal/lang"
)

// TokenHeader carries the token on decisions only the owner may take.
const TokenHeader = "X-LivingRoom-Token"

// Gate knows who is at the window. Its token exists only in this process and in
// the page that was given it: it is never served to somebody who cannot show a
// code, never written to a file and never part of a resident's environment.
type Gate struct {
	token string
	mu    sync.Mutex
	codes map[string]bool
	used  func()
}

func NewGate() *Gate { return &Gate{token: secret(), codes: map[string]bool{}} }

func secret() string {
	b := make([]byte, 24)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// Token is for the desktop shell, which hands it to its page itself.
func (g *Gate) Token() string { return g.token }

// Code makes a code that can be exchanged for the token once.
func (g *Gate) Code() string {
	c := secret()
	g.mu.Lock()
	defer g.mu.Unlock()
	g.codes[c] = true
	return c
}

// OnUsed is called after a code was exchanged.
func (g *Gate) OnUsed(fn func()) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.used = fn
}

func (g *Gate) exchange(code string) (string, error) {
	g.mu.Lock()
	ok, used := g.codes[code], g.used
	delete(g.codes, code)
	g.mu.Unlock()
	if !ok {
		return "", &host.Error{Code: "no_token", Message: lang.T("此地址已使用过。请打开终端中显示的最新地址。")}
	}
	if used != nil {
		used()
	}
	return g.token, nil
}

// check refuses a request that does not come from the window.
func (g *Gate) check(r *http.Request) error {
	if subtle.ConstantTimeCompare([]byte(r.Header.Get(TokenHeader)), []byte(g.token)) == 1 {
		return nil
	}
	return &host.Error{Code: "no_token", Message: lang.T("请在 LivingRoom 窗口中确认。如使用浏览器，请打开终端中显示的地址。")}
}
