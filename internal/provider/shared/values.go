package shared

import "github.com/hashicorp/terraform-plugin-framework/types"

// UsePriorIfUnknown keeps known and null plan values, and fills unknowns from state.
func UsePriorIfUnknown[T interface{ IsUnknown() bool }](plan, state T) T {
	if plan.IsUnknown() {
		return state
	}
	return plan
}

// StringFromPointer maps an omitted API string to an empty Terraform string.
func StringFromPointer[T ~string](value *T) types.String {
	if value == nil {
		return types.StringValue("")
	}
	return types.StringValue(string(*value))
}

// NullStringFromPointer preserves an omitted API string as null.
func NullStringFromPointer[T ~string](value *T) types.String {
	if value == nil {
		return types.StringNull()
	}
	return types.StringValue(string(*value))
}

func BoolFromPointer(value *bool) types.Bool {
	return types.BoolValue(value != nil && *value)
}

func Int64FromPointer(value *int64) types.Int64 {
	if value == nil {
		return types.Int64Value(0)
	}
	return types.Int64Value(*value)
}

// SetStringIfKnown omits null and unknown values from a create request.
func SetStringIfKnown[T ~string](field **T, value types.String) {
	if !value.IsNull() && !value.IsUnknown() {
		SetString(field, value.ValueString())
	}
}

func SetBoolIfKnown(field **bool, value types.Bool) {
	if !value.IsNull() && !value.IsUnknown() {
		*field = new(value.ValueBool())
	}
}

func SetInt64IfKnown(field **int64, value types.Int64) {
	if !value.IsNull() && !value.IsUnknown() {
		*field = new(value.ValueInt64())
	}
}

// SetStringIfChanged sends a known change. Null clears a nonnullable field.
func SetStringIfChanged[T ~string](field **T, plan, state types.String) bool {
	if plan.IsUnknown() || plan.Equal(state) {
		return false
	}
	SetString(field, plan.ValueString())
	return true
}

func SetBoolIfChanged(field **bool, plan, state types.Bool) bool {
	if plan.IsUnknown() || plan.Equal(state) {
		return false
	}
	*field = new(plan.ValueBool())
	return true
}

func SetInt64IfChanged(field **int64, plan, state types.Int64) bool {
	if plan.IsUnknown() || plan.Equal(state) {
		return false
	}
	*field = new(plan.ValueInt64())
	return true
}
