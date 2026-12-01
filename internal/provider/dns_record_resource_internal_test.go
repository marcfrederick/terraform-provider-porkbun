package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestPrioResetRequiresReplace(t *testing.T) {
	tests := []struct {
		name  string
		state types.Int64
		plan  types.Int64
		want  bool
	}{
		{"non-zero to zero", types.Int64Value(10), types.Int64Value(0), true},
		{"zero to non-zero", types.Int64Value(0), types.Int64Value(10), false},
		{"non-zero to non-zero", types.Int64Value(10), types.Int64Value(20), false},
		{"unchanged zero", types.Int64Value(0), types.Int64Value(0), false},
		{"unchanged non-zero", types.Int64Value(10), types.Int64Value(10), false},
		{"null state", types.Int64Null(), types.Int64Value(0), false},
		{"unknown plan", types.Int64Value(10), types.Int64Unknown(), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp := &int64planmodifier.RequiresReplaceIfFuncResponse{}
			prioResetRequiresReplace(t.Context(), planmodifier.Int64Request{StateValue: tt.state, PlanValue: tt.plan}, resp)
			if resp.RequiresReplace != tt.want {
				t.Errorf("RequiresReplace = %v, want %v", resp.RequiresReplace, tt.want)
			}
		})
	}
}
