package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Root zone DNSKEYs (". DNSKEY") with their published key tags.
const (
	rootKSK2017 = "AwEAAaz/tAm8yTn4Mfeh5eyI96WSVexTBAvkMgJzkKTOiW1vkIbzxeF3 +/4RgWOq7HrxRixHlFlExOLAJr5emLvN7SWXgnLh4+B5xQlNVz8Og8kv " +
		"ArMtNROxVQuCaSnIDdD5LKyWbRd2n9WGe2R8PzgCmr3EgVLrjyBxWezF 0jLHwVN8efS3rCj/EWgvIWgb9tarpVUDK/b58Da+sqqls3eNbuv7pr+e " +
		"oZG+SrDK6nWeL3c6H5Apxz7LjVc1uTIdsIXxuOLYA4/ilBmSVIzuDWfd RUfhHdY6+cn8HFRm+2hM8AnXGXws9555KrUB5qihylGa8subX2Nn6UwN " +
		"R1AkUTV74bU="
	rootKSK2024 = "AwEAAa96jeuknZlaeSrvyAJj6ZHv28hhOKkx3rLGXVaC6rXTsDc449/c idltpkyGwCJNnOAlFNKF2jBosZBU5eeHspaQWOmOElZsjICMQMC3aeHb " +
		"GiShvZsx4wMYSjH8e7Vrhbu6irwCzVBApESjbUdpWWmEnhathWu1jo+s iFUiRAAxm9qyJNg/wOZqqzL/dL/q8PkcRU5oUKEpUge71M3ej2/7CPqp " +
		"dVwuMoTvoB+ZOT4YeGyxMvHmbrxlFzGOHOijtzN+u1TQNatX2XBuzZNQ 1K+s2CXkPIZo7s6JgZyvaBevYtxPvYLw4z9mR7K2vaF18UYH9Z9GNUUe " +
		"ayffKC73PYc="
	rootZSK = "AwEAAcorNxNc9t0ue1ZenPjVMRujlQ2YLBJ0pR/4XMjHby9vr03cRxFS KnWpxeg5PL384D9VeqdS1bjrGyTsHtoagzI3NiXFd8sjHMOnZxu5pp/+ " +
		"UBIg7tasYgVMMdUiM1Yu/c+t30d1Qw/v6NYLNnOnywTu6HuUh7Y1sZRq /GZcrxLENXHQoyKpOrOr8R3+qd6wK69IKB80ZBZtkX9rdEqKJk+yYXjE " +
		"ZzZ0zkAFthmNgCreAoU9PVlU66dyOsaLjf3wKUlUm9SNOKs+tK6LuSmR bK6+1T/tPaRaMBSEuv2G6vXfnJ1uyMbGvtpRn/YDcvTjrp6DzE6XyF44 " +
		"QdwJ3oKx4ek="
)

func TestDnskeyKeyTag(t *testing.T) {
	tests := []struct {
		name      string
		flags     int64
		publicKey string
		want      uint16
	}{
		{"root KSK-2017", 257, rootKSK2017, 20326},
		{"root KSK-2024", 257, rootKSK2024, 38696},
		{"root ZSK", 256, rootZSK, 8763},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := dnskeyKeyTag(tt.flags, 3, 8, tt.publicKey)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("dnskeyKeyTag() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestDnskeyKeyTag_invalidBase64(t *testing.T) {
	if _, err := dnskeyKeyTag(257, 3, 13, "not base64!"); err == nil {
		t.Fatal("expected an error for invalid base64")
	}
}

func TestDNSSECRecordResourceModel_keyTag(t *testing.T) {
	keyData := &DNSSECKeyDataModel{
		Flags:     types.Int64Value(257),
		Protocol:  types.Int64Value(3),
		Algorithm: types.Int64Value(8),
		PublicKey: types.StringValue(rootKSK2017),
	}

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
			name: "ds_data wins over key_data",
			model: DNSSECRecordResourceModel{
				DSData:  &DNSSECDSDataModel{KeyTag: types.StringValue("64087")},
				KeyData: keyData,
			},
			want: "64087",
		},
		{
			name:  "key_data only",
			model: DNSSECRecordResourceModel{KeyData: keyData},
			want:  "20326",
		},
		{
			name:    "neither",
			model:   DNSSECRecordResourceModel{},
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
