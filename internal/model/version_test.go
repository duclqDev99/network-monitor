package model

import "testing"

func TestVersionNewer(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"0.1.1", "0.1.0", true},
		{"0.2.0", "0.1.9", true},
		{"1.0.0", "0.9.9", true},
		{"0.1.0", "0.1.0", false},
		{"0.1.0", "0.1.1", false}, // cũ hơn -> không nâng
		{"v0.1.1", "0.1.0", true}, // chấp nhận tiền tố v
		{"0.1", "0.1.0", false},   // 0.1 == 0.1.0
		{"0.1.2", "0.1", true},
		{"", "0.1.0", false},       // rỗng -> không ép
		{"nightly", "0.1.0", true}, // không phân tích được nhưng khác -> ép
		{"nightly", "nightly", false},
	}
	for _, c := range cases {
		if got := VersionNewer(c.a, c.b); got != c.want {
			t.Errorf("VersionNewer(%q, %q) = %v, muốn %v", c.a, c.b, got, c.want)
		}
	}
}
