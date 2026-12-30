package util_test

import (
	"reflect"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/marcfrederick/terraform-provider-porkbun/internal/util"
)

func TestMustMapToList(t *testing.T) {
	type args[T any] struct {
		elements    []T
		elementType attr.Type
		f           func(T) attr.Value
	}
	type testCase[T any] struct {
		name string
		args args[T]
		want types.List
	}
	tests := []testCase[string]{
		{
			name: "empty",
			args: args[string]{
				elements:    []string{},
				elementType: types.StringType,
				f:           func(s string) attr.Value { return types.StringValue(s) },
			},
			want: types.ListValueMust(types.StringType, []attr.Value{}),
		},
		{
			name: "non-empty",
			args: args[string]{
				elements:    []string{"a", "b", "c"},
				elementType: types.StringType,
				f:           func(s string) attr.Value { return types.StringValue(s) },
			},
			want: types.ListValueMust(types.StringType, []attr.Value{
				types.StringValue("a"),
				types.StringValue("b"),
				types.StringValue("c"),
			}),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := util.MustMapToList(tt.args.elements, tt.args.elementType, tt.args.f); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("MustMapToList() = %v, want %v", got, tt.want)
			}
		})
	}
}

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
