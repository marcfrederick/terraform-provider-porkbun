package util_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/marcfrederick/terraform-provider-porkbun/internal/util"
)

func TestParseInt64(t *testing.T) {
	for _, tc := range []struct {
		value   string
		want    types.Int64
		wantErr bool
	}{
		{"42", types.Int64Value(42), false},
		{"", types.Int64Null(), false},
		{"invalid", types.Int64Null(), true},
		{"9223372036854775808", types.Int64Null(), true},
	} {
		t.Run(tc.value, func(t *testing.T) {
			var diags diag.Diagnostics
			got := util.ParseInt64(tc.value, &diags)
			if !got.Equal(tc.want) || diags.HasError() != tc.wantErr {
				t.Fatalf("got %v, diagnostics %v", got, diags)
			}
		})
	}
}
