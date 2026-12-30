package util

import (
	"fmt"
	"strconv"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// MustMapToList converts a slice of elements of type T to a types.List.
func MustMapToList[T any](elements []T, elementType attr.Type, f func(T) attr.Value) types.List {
	values := make([]attr.Value, 0, len(elements))
	for _, v := range elements {
		values = append(values, f(v))
	}
	return types.ListValueMust(elementType, values)
}

// ParseInt64 converts an optional numeric API string to a Terraform integer.
func ParseInt64(value string, diagnostics *diag.Diagnostics) types.Int64 {
	if value == "" {
		return types.Int64Null()
	}
	i, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		diagnostics.AddError("Invalid value", fmt.Sprintf("Value %q must be a valid int64", value))
		return types.Int64Null()
	}
	return types.Int64Value(i)
}
