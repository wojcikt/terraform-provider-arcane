package shared

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestUsePriorIfUnknown(t *testing.T) {
	for _, tt := range []struct {
		name        string
		plan, state types.String
		want        types.String
	}{
		{"unknown", types.StringUnknown(), types.StringValue("prior"), types.StringValue("prior")},
		{"null", types.StringNull(), types.StringValue("prior"), types.StringNull()},
		{"empty", types.StringValue(""), types.StringValue("prior"), types.StringValue("")},
		{"known", types.StringValue("new"), types.StringValue("prior"), types.StringValue("new")},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := UsePriorIfUnknown(tt.plan, tt.state); !got.Equal(tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
	if got := UsePriorIfUnknown(types.BoolValue(false), types.BoolValue(true)); !got.Equal(types.BoolValue(false)) {
		t.Fatalf("false was replaced: %v", got)
	}
	if got := UsePriorIfUnknown(types.Int64Unknown(), types.Int64Value(0)); !got.Equal(types.Int64Value(0)) {
		t.Fatalf("zero was lost: %v", got)
	}
	list := StringListValue([]string{"prior"})
	if got := UsePriorIfUnknown(types.ListUnknown(types.StringType), list); !got.Equal(list) {
		t.Fatalf("list was not preserved: %v", got)
	}
}

func TestPointerValues(t *testing.T) {
	type apiString string
	empty, value := apiString(""), apiString("value")
	yes, zero := true, int64(0)
	if !StringFromPointer[apiString](nil).Equal(types.StringValue("")) ||
		!StringFromPointer(&value).Equal(types.StringValue("value")) ||
		!NullStringFromPointer[apiString](nil).Equal(types.StringNull()) ||
		!NullStringFromPointer(&empty).Equal(types.StringValue("")) ||
		!BoolFromPointer(nil).Equal(types.BoolValue(false)) ||
		!BoolFromPointer(&yes).Equal(types.BoolValue(true)) ||
		!Int64FromPointer(nil).Equal(types.Int64Value(0)) ||
		!Int64FromPointer(&zero).Equal(types.Int64Value(0)) {
		t.Fatal("pointer conversion changed the expected fallback")
	}
}

func TestSetIfChanged(t *testing.T) {
	type apiString string
	var str *apiString
	var boolean *bool
	var number *int64
	if SetStringIfChanged(&str, types.StringUnknown(), types.StringValue("old")) || str != nil {
		t.Fatal("unknown string should be omitted")
	}
	if SetStringIfChanged(&str, types.StringValue("same"), types.StringValue("same")) || str != nil {
		t.Fatal("unchanged string should be omitted")
	}
	if !SetStringIfChanged(&str, types.StringNull(), types.StringValue("old")) || str == nil || *str != "" {
		t.Fatal("cleared nonnullable string should send an empty value")
	}
	if !SetBoolIfChanged(&boolean, types.BoolValue(false), types.BoolValue(true)) || boolean == nil || *boolean {
		t.Fatal("false should be sent")
	}
	if !SetInt64IfChanged(&number, types.Int64Value(0), types.Int64Value(1)) || number == nil || *number != 0 {
		t.Fatal("zero should be sent")
	}
	if SetBoolIfChanged(&boolean, types.BoolUnknown(), types.BoolValue(true)) ||
		SetInt64IfChanged(&number, types.Int64Unknown(), types.Int64Value(1)) {
		t.Fatal("unknown values should be omitted")
	}
}

func TestSetIfKnown(t *testing.T) {
	var str *string
	var boolean *bool
	var number *int64
	SetStringIfKnown(&str, types.StringNull())
	SetBoolIfKnown(&boolean, types.BoolUnknown())
	SetInt64IfKnown(&number, types.Int64Null())
	if str != nil || boolean != nil || number != nil {
		t.Fatal("null and unknown values should be omitted")
	}
	SetStringIfKnown(&str, types.StringValue(""))
	SetBoolIfKnown(&boolean, types.BoolValue(false))
	SetInt64IfKnown(&number, types.Int64Value(0))
	if str == nil || *str != "" || boolean == nil || *boolean || number == nil || *number != 0 {
		t.Fatal("known zero values should be sent")
	}
}
