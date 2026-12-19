package buildinfo

import "testing"

func TestNormalizeVersion(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"", ""},
		{"(devel)", ""},
		{"v0.1.0", "v0.1.0"},
		{"v0.1.0+dirty", "v0.1.0"},
		{"v0.1.1-0.20261219122104-cbc9db8c276f", "v0.1.1-0.20261219122104-cbc9db8c276f"},
	}
	for _, c := range cases {
		if got := normalizeVersion(c.in); got != c.want {
			t.Fatalf("normalizeVersion(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
