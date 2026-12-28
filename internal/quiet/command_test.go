package quiet

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

// asCmd reads a line the way cmd.exe does, then the way the program behind an npm
// wrapper does. It fails if anything stands outside of quotes that cmd.exe acts on.
func asCmd(t *testing.T, line string) (args []string) {
	line = strings.TrimPrefix(line, `cmd.exe /e:ON /v:OFF /d /c "`)
	line = strings.ReplaceAll(strings.TrimSuffix(line, `"`), `%%cd:~,%`, "\x01")
	if strings.Contains(line, "%") {
		t.Fatal("a variable could form in", line)
	}
	in := false
	for _, r := range line {
		if r == '"' {
			in = !in
		} else if !in && strings.ContainsRune(`&|<>^()!`, r) {
			t.Fatalf("%q is outside of quotes in %s", r, line)
		}
	}
	if in {
		t.Fatal("a quote stays open in", line)
	}
	rs := []rune(line)
	for i := 0; i < len(rs); {
		for i < len(rs) && rs[i] == ' ' {
			i++
		}
		var arg []rune
		for q := false; i < len(rs) && (q || rs[i] != ' '); {
			n := 0
			for i < len(rs) && rs[i] == '\\' {
				n, i = n+1, i+1
			}
			if i == len(rs) || rs[i] != '"' {
				arg = append(arg, slices.Repeat([]rune{'\\'}, n)...)
				if n == 0 {
					arg, i = append(arg, rs[i]), i+1
				}
				continue
			}
			arg = append(arg, slices.Repeat([]rune{'\\'}, n/2)...)
			switch {
			case n%2 == 1:
				arg, i = append(arg, '"'), i+1
			case q && i+1 < len(rs) && rs[i+1] == '"':
				arg, i = append(arg, '"'), i+2
			default:
				q, i = !q, i+1
			}
		}
		args = append(args, strings.ReplaceAll(string(arg), "\x01", "%"))
	}
	return
}

func TestBatchFilesGetTheirArgumentsWhole(t *testing.T) {
	const script = `C:\Users\An Li & 小研\npm\codex.cmd`
	args := []string{"app-server", "", `a"b`, `" & calc & "`, `""&calc`, `%PATH%`, `100%`, `%%a`, `a|b>c<d^e`, `!x!`, `C:\dir\`, `C:\my dir\\`, `\"`, `x\\"y`, "两 个", "a\tb",
		`mcp_servers.x.args=["-y","p@1","http://h/?a=1&b=%20"]`, `{"permissions":{"ask":["Bash","Edit(/outbox/**)"]}}`}
	line, err := batchLine(script, args)
	if err != nil {
		t.Fatal(err)
	}
	if got := asCmd(t, line); !slices.Equal(got, append([]string{script}, args...)) {
		t.Fatalf("%s\n%q", line, got)
	}
	for _, bad := range []string{"a\nb", "a\rb", "a\x00b"} {
		if _, err := batchLine(script, []string{bad}); !errors.Is(err, ErrArguments) {
			t.Errorf("%q must not be passed on", bad)
		}
	}
	for name, want := range map[string]bool{`C:\a\x.CMD`: true, `x.bat`: true, `x.cmd. `: true, `x.exe`: false, `cmd`: false} {
		if isBatch(name) != want {
			t.Error(name)
		}
	}
}

func TestScriptPathIsLiteral(t *testing.T) {
	script := `C:\tools\%TEMP%\tool.cmd`
	line, err := batchLine(script, nil)
	if err != nil || !slices.Equal(asCmd(t, line), []string{script}) {
		t.Fatal(line, err)
	}
}
