package provider

import (
	"testing"

	"github.com/tuzzmaniandevil/porkbun-go"
)

func fwd(id, subdomain, location string) porkbun.URLForwardRecord {
	return porkbun.URLForwardRecord{
		ID:         id,
		URLForward: porkbun.URLForward{Subdomain: subdomain, Location: location},
	}
}

func TestFindNewURLForward(t *testing.T) {
	want := &porkbun.URLForward{Subdomain: "www", Location: "https://new.example"}

	tests := []struct {
		name   string
		before []porkbun.URLForwardRecord
		after  []porkbun.URLForwardRecord
		wantID string
		wantOK bool
	}{
		{
			name:   "ignores pre-existing forward on the same subdomain",
			before: []porkbun.URLForwardRecord{fwd("1", "www", "https://old.example")},
			after:  []porkbun.URLForwardRecord{fwd("1", "www", "https://old.example"), fwd("2", "www", "https://new.example")},
			wantID: "2", wantOK: true,
		},
		{
			name:   "prefers the exact match among new forwards",
			after:  []porkbun.URLForwardRecord{fwd("3", "www", "https://other.example"), fwd("4", "www", "https://new.example")},
			wantID: "4", wantOK: true,
		},
		{
			name:   "rejects a different destination on the same subdomain",
			after:  []porkbun.URLForwardRecord{fwd("5", "www", "https://new.example/")},
			wantOK: false,
		},
		{
			name:   "ambiguous without an exact match",
			after:  []porkbun.URLForwardRecord{fwd("6", "www", "https://a.example"), fwd("7", "www", "https://b.example")},
			wantOK: false,
		},
		{
			name:  "two identical new forwards",
			after: []porkbun.URLForwardRecord{fwd("9", "www", want.Location), fwd("10", "www", want.Location)},
		},
		{
			name:  "same destination but different type",
			after: []porkbun.URLForwardRecord{{ID: "11", URLForward: porkbun.URLForward{Subdomain: "www", Location: want.Location, Type: porkbun.Masked}}},
		},
		{
			name:   "nothing new",
			before: []porkbun.URLForwardRecord{fwd("1", "www", "https://new.example")},
			after:  []porkbun.URLForwardRecord{fwd("1", "www", "https://new.example")},
			wantOK: false,
		},
		{
			name:   "new forward on another subdomain",
			after:  []porkbun.URLForwardRecord{fwd("8", "blog", "https://new.example")},
			wantOK: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotID, gotOK := findNewURLForward(tt.before, tt.after, want)
			if gotID != tt.wantID || gotOK != tt.wantOK {
				t.Errorf("findNewURLForward() = (%q, %v), want (%q, %v)", gotID, gotOK, tt.wantID, tt.wantOK)
			}
		})
	}
}
