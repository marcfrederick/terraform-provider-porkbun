package provider

import "testing"

func TestSameNameserverSet(t *testing.T) {
	tests := []struct {
		name string
		a, b []string
		want bool
	}{
		{"identical", []string{"a.ns.example", "b.ns.example"}, []string{"a.ns.example", "b.ns.example"}, true},
		{"reordered", []string{"a.ns.example", "b.ns.example"}, []string{"b.ns.example", "a.ns.example"}, true},
		{"case and trailing dot", []string{"A.NS.example."}, []string{"a.ns.example"}, true},
		{"different", []string{"a.ns.example"}, []string{"c.ns.example"}, false},
		{"subset", []string{"a.ns.example", "b.ns.example"}, []string{"a.ns.example"}, false},
		{"both empty", nil, []string{}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := sameNameserverSet(tt.a, tt.b); got != tt.want {
				t.Errorf("sameNameserverSet() = %v, want %v", got, tt.want)
			}
		})
	}
}
