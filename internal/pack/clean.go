package pack

import (
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
)

// MaxFile is the most one imported file may hold.
const MaxFile = 512 << 10

var refusedNames = []string{".env*", "auth.json", "config.yaml", "config.yml", "openclaw.json", "*.db", "*.sqlite", "*.pem", "*.key"}
var refusedWords = []string{"secret", "token", "credential", "password"}
var refusedDirs = []string{"credentials", "devices", "identity", "sessions", "vault", "mcp-tokens", "logs", "sandboxes", ".git", "node_modules"}

// Refused says whether a file may never come in, judging by its slash path.
func Refused(p string) bool {
	parts := strings.Split(strings.ToLower(p), "/")
	for _, d := range parts[:len(parts)-1] {
		if RefusedDir(d) {
			return true
		}
	}
	name := parts[len(parts)-1]
	for _, g := range refusedNames {
		if ok, _ := path.Match(g, name); ok {
			return true
		}
	}
	for _, w := range refusedWords {
		if strings.Contains(name, w) {
			return true
		}
	}
	return false
}

// RefusedDir says whether a folder is skipped without looking inside.
func RefusedDir(name string) bool { return slices.Contains(refusedDirs, strings.ToLower(name)) }

var (
	knownKey = regexp.MustCompile(`\b(sk-[A-Za-z0-9_-]{16,}|gh[pousr]_[A-Za-z0-9]{20,}|github_pat_\w{20,}|xox[abeprs]-[A-Za-z0-9-]{10,}|(AKIA|ASIA)[A-Z0-9]{16}|AIza[\w-]{30,}|glpat-[\w-]{16,}|ntn_\w{20,}|eyJ[\w-]{10,}\.eyJ[\w-]{10,}\.[\w-]{10,}|(?i:bearer)\s+[A-Za-z0-9._~+/-]{16,}=*)`)
	saidKey  = regexp.MustCompile(`(?i)(api[_ -]?key|access[_ -]?key|token|secret|passwd|password|passcode|credential|密码|口令|密钥|令牌)["'` + "`" + `*]*\s*(?:[:=：]|是|为|\bis\b)\**\s*(.*)$`)
	keyValue = regexp.MustCompile(`^["'` + "`" + `*]*([!-~]{6,})`)
	quoted   = regexp.MustCompile(`^["'][A-Za-z0-9_+/=.-]{12,}["']`)
	pemStart = regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY-----`)
	pemEnd   = regexp.MustCompile(`-----END [A-Z ]*PRIVATE KEY-----`)
)

func secretLine(l string, code bool) bool {
	if knownKey.MatchString(l) {
		return true
	}
	m := saidKey.FindStringSubmatch(l)
	if m == nil {
		return false
	}
	rest := strings.TrimSpace(m[2])
	digit := strings.ContainsAny(rest, "0123456789")
	if code { // a script may well say token = os.environ["TOKEN"]
		return digit && quoted.MatchString(rest)
	}
	v := keyValue.FindStringSubmatch(rest)
	if v == nil || strings.ContainsAny(v[1][:1], "$<{([") {
		return false
	}
	// "token: abc123def" is a value; "token: refreshed every day" is a sentence.
	return strings.ContainsAny(v[1], "0123456789") || strings.TrimRight(rest, "\"'`*") == strings.TrimRight(v[1], "\"'`*")
}

// Scrub removes lines that look like secrets and says how many there were.
// code is for files that are programs rather than prose.
func Scrub(s string, code bool) (string, int) {
	lines := strings.SplitAfter(s, "\n")
	out, n, inPEM := lines[:0:0], 0, false
	for _, l := range lines {
		if pemStart.MatchString(l) {
			inPEM = true
		}
		if inPEM || secretLine(strings.TrimRight(l, "\r\n"), code) {
			n++
			if pemEnd.MatchString(l) {
				inPEM = false
			}
			continue
		}
		out = append(out, l)
	}
	if n == 0 {
		return s, 0
	}
	return strings.Join(out, ""), n
}

// cleanURL drops a login and any query parameter that could carry a key.
func cleanURL(raw string) (string, bool) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", true
	}
	cut := u.User != nil
	u.User = nil
	q := u.Query()
	for k, vs := range q {
		if low := strings.ToLower(k); strings.Contains(low, "key") || Refused(low) || slices.ContainsFunc(vs, knownKey.MatchString) {
			q.Del(k)
			cut = true
		}
	}
	if cut {
		u.RawQuery = q.Encode()
	}
	return u.String(), cut
}

// CleanTool takes keys out of an address and arguments. It reports whether
// anything was dropped, in which case the tool needs a look before it works.
func CleanTool(t *Tool) (cut bool) {
	if t.URL != "" {
		t.URL, cut = cleanURL(t.URL)
	}
	args := []string{}
	for i, a := range t.Args {
		flag := strings.ToLower(a)
		prev := ""
		if i > 0 {
			prev = strings.ToLower(t.Args[i-1])
		}
		named := func(s string) bool {
			return strings.HasPrefix(s, "-") && (Refused(strings.TrimLeft(s, "-")) || strings.Contains(s, "key"))
		}
		_, val, eq := strings.Cut(flag, "=")
		if knownKey.MatchString(a) || secretLine(a, false) || (eq && val != "" && named(strings.SplitN(flag, "=", 2)[0])) || (named(prev) && !strings.Contains(prev, "=") && !strings.HasPrefix(a, "-")) {
			cut = true
			continue
		}
		args = append(args, a)
	}
	t.Args = args
	return cut
}
