package domain

import "testing"

func TestActivityTransitions(t *testing.T) {
	phases := []Phase{Pending, Prepared, Authorized, Dispatched, Observed, Verified, Committed, Unknown}
	allowed := map[[2]Phase]bool{{Pending, Prepared}: true, {Prepared, Authorized}: true, {Dispatched, Observed}: true, {Observed, Verified}: true, {Verified, Committed}: true}
	for _, from := range phases {
		for _, to := range phases {
			if CanAdvance(from, to) != allowed[[2]Phase{from, to}] {
				t.Fatalf("unexpected transition %s -> %s", from, to)
			}
		}
	}
}
