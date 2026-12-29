package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestDNSSECRecordResourceModel_keyTag(t *testing.T) {
	tests := []struct {
		name    string
		model   DNSSECRecordResourceModel
		want    string
		wantErr bool
	}{
		{
			name:  "ds_data key tag",
			model: DNSSECRecordResourceModel{DSData: &DNSSECDSDataModel{KeyTag: types.StringValue("64087")}},
			want:  "64087",
		},
		{
			// State from a provider version that allowed key_data without
			// ds_data: this used to panic.
			name:    "missing ds_data",
			model:   DNSSECRecordResourceModel{KeyData: &DNSSECKeyDataModel{Flags: types.Int64Value(257)}},
			wantErr: true,
		},
		{
			name:    "empty key tag",
			model:   DNSSECRecordResourceModel{DSData: &DNSSECDSDataModel{KeyTag: types.StringValue("")}},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.model.keyTag()
			if (err != nil) != tt.wantErr {
				t.Fatalf("keyTag() error = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("keyTag() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestDNSSECRecordResource_Schema(t *testing.T) {
	var resp resource.SchemaResponse
	r := DNSSECRecordResource{}
	r.Schema(t.Context(), resource.SchemaRequest{}, &resp)
	if !resp.Schema.Attributes["ds_data"].IsRequired() || !resp.Schema.Attributes["key_data"].IsOptional() {
		t.Fatal("expected required ds_data and optional key_data")
	}
}
