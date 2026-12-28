package quiet

import (
	"errors"
	"strings"
)

// ErrArguments means that a batch file cannot be given these arguments safely.
// Nothing was started.
var ErrArguments = errors.New("a batch file cannot take these arguments")

// isBatch says whether Windows hands the file to cmd.exe. npm installs its
// programs as such files.
func isBatch(path string) bool {
	path = strings.ToLower(strings.TrimRight(path, ". "))
	return strings.HasSuffix(path, ".cmd") || strings.HasSuffix(path, ".bat")
}

// batchLine is the command line with which cmd.exe starts a batch file. Go quotes
// arguments the way most programs read them, but cmd.exe reads them differently:
// a quote, & or % in one could start another command or be replaced. Here every
// argument stands in quotes, a quote is doubled, and % is followed by a variable
// that is always empty, so that no name can form. These are the rules of Rust's
// standard library. A line break cannot be passed on at all.
func batchLine(script string, args []string) (string, error) {
	if strings.ContainsAny(script, "\"\r\n\x00") {
		return "", ErrArguments
	}
	var b strings.Builder
	b.WriteString(`cmd.exe /e:ON /v:OFF /d /c ""` + strings.ReplaceAll(script, "%", `%%cd:~,%`) + `"`)
	for _, a := range args {
		if strings.ContainsAny(a, "\r\n\x00") {
			return "", ErrArguments
		}
		b.WriteString(` "`)
		slashes := 0 // before a quote they count double
		for _, r := range a {
			switch r {
			case '\\':
				slashes++
			case '"':
				b.WriteString(strings.Repeat(`\`, slashes) + `"`)
				slashes = 0
			case '%':
				b.WriteString(`%%cd:~,`)
				slashes = 0
			default:
				slashes = 0
			}
			b.WriteRune(r)
		}
		b.WriteString(strings.Repeat(`\`, slashes) + `"`)
	}
	b.WriteString(`"`)
	return b.String(), nil
}
