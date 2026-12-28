package host

import "testing"

func TestStoredKeyInText(t *testing.T) {
	for _, c := range []struct {
		text, key string
		want      bool
	}{
		{"q7R6s2", "q7R6s2", true}, {"token:q7R6s2.", "q7R6s2", true}, {"xq7R6s2x", "q7R6s2", false}, {"a test", "test", false},
		{"in 2026", "2026", false}, {"密钥q7R6s2", "q7R6s2", true}, {"a1", "a1", false}, {"xlongenough1x", "longenough1", true},
	} {
		if holds([]byte(c.text), c.key) != c.want {
			t.Errorf("%q in %q", c.key, c.text)
		}
	}
}
