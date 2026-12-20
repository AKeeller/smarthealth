package health

import "testing"

func TestWear(t *testing.T) {
	for _, tc := range []struct {
		n              int64
		status, health string
	}{
		{0, Good, Good}, {49, Good, Good}, {50, Warning, Good}, {79, Warning, Good}, {80, Warning, Warning}, {99, Warning, Warning}, {100, Critical, Critical}, {101, Critical, Critical}, {255, Critical, Critical},
	} {
		r := Report{Health: Good}
		r.wear(tc.n, DefaultPolicy())
		if r.Health != tc.health || r.Attributes[0].Status != tc.status || *r.Remaining != max(0, 100-tc.n) {
			t.Error(tc, r)
		}
	}
}
