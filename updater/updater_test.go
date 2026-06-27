package updater

import "testing"

func TestCompareSemver(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"1.10.0", "1.9.0", 1},   // главная ловушка лексикографики
		{"v1.9.0", "1.10.0", -1}, //
		{"1.0.0", "1.0.0", 0},
		{"2.0.0", "1.99.99", 1},
		{"1.2.3", "1.2.3-beta", 0}, // pre-release метка отбрасывается
		{"v1.0.1", "v1.0.0", 1},
	}
	for _, c := range cases {
		if got := compareSemver(c.a, c.b); got != c.want {
			t.Errorf("compareSemver(%q,%q)=%d, ожидали %d", c.a, c.b, got, c.want)
		}
	}
}
