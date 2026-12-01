package provider

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/objectvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/tuzzmaniandevil/porkbun-go"

	"github.com/marcfrederick/terraform-provider-porkbun/internal/util"
	"github.com/marcfrederick/terraform-provider-porkbun/internal/validator/enumvalidator"
)

var (
	_ resource.Resource                = &DNSSECRecordResource{}
	_ resource.ResourceWithImportState = &DNSSECRecordResource{}
)

// NewDNSSECRecordResource returns a new instance of the resource.
func NewDNSSECRecordResource() resource.Resource {
	return &DNSSECRecordResource{}
}

// DNSSECRecordResource implements CRUD operations for Porkbun DNSSEC records.
type DNSSECRecordResource struct {
	client *porkbun.Client
}

type DNSSECRecordResourceModel struct {
	Domain     types.String        `tfsdk:"domain"`
	MaxSigLife types.Int64         `tfsdk:"max_sig_life"`
	DSData     *DNSSECDSDataModel  `tfsdk:"ds_data"`
	KeyData    *DNSSECKeyDataModel `tfsdk:"key_data"`
}

type DNSSECDSDataModel struct {
	KeyTag     types.String `tfsdk:"key_tag"`
	Algorithm  types.Int64  `tfsdk:"algorithm"`
	DigestType types.Int64  `tfsdk:"digest_type"`
	Digest     types.String `tfsdk:"digest"`
}

type DNSSECKeyDataModel struct {
	Flags     types.Int64  `tfsdk:"flags"`
	Protocol  types.Int64  `tfsdk:"protocol"`
	Algorithm types.Int64  `tfsdk:"algorithm"`
	PublicKey types.String `tfsdk:"public_key"`
}

func (r *DNSSECRecordResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_dnssec_record"
}

func (r *DNSSECRecordResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages DNSSEC settings (DS/DNSKEY) for a domain registered with Porkbun.",
		Attributes: map[string]schema.Attribute{
			"domain": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Fully‑qualified domain name (FQDN) whose DNSSEC settings will be managed, for example `example.com`.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"max_sig_life": schema.Int64Attribute{
				Optional:            true,
				MarkdownDescription: "Maximum lifetime of a DNSSEC signature (RRSIG), in seconds. **Note:** The Porkbun API does not return this value, so it cannot be read back and drift detection for this argument is disabled.",
				Validators: []validator.Int64{
					int64validator.AtLeast(0),
				},
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.RequiresReplace(),
				},
			},
			"ds_data": schema.SingleNestedAttribute{
				MarkdownDescription: "Delegation‑Signer (DS) record parameters. Many registries require DS data to enable DNSSEC, while some ignore or reject it. If your registry returns an error, omit this block and provide `key_data` instead. **At least one of `ds_data` or `key_data` must be supplied.**",
				Optional:            true,
				Attributes: map[string]schema.Attribute{
					"key_tag": schema.StringAttribute{
						Required:            true,
						MarkdownDescription: "Key tag (key ID) calculated from the public key. Provided as a decimal string.",
					},
					"algorithm": schema.Int64Attribute{
						Required:            true,
						MarkdownDescription: "DNSSEC algorithm identifier, as defined in RFC 8624.",
						Validators: []validator.Int64{
							enumvalidator.Valid(
								porkbun.DNSSECAlgorithmRSAMD5,
								porkbun.DNSSECAlgorithmDSASHA1,
								porkbun.DNSSECAlgorithmRSASHA1,
								porkbun.DNSSECAlgorithmDSANSEC3SHA1,
								porkbun.DNSSECAlgorithmRSASHA1NSEC3,
								porkbun.DNSSECAlgorithmRSASHA256,
								porkbun.DNSSECAlgorithmRSASHA512,
								porkbun.DNSSECAlgorithmECCGOST,
								porkbun.DNSSECAlgorithmECDSAP256SHA256,
								porkbun.DNSSECAlgorithmECDSAP384SHA384,
								porkbun.DNSSECAlgorithmED25519,
								porkbun.DNSSECAlgorithmED448,
							),
						},
					},
					"digest_type": schema.Int64Attribute{
						Required:            true,
						MarkdownDescription: "Hash algorithm identifier used to create the DS digest.",
						Validators: []validator.Int64{
							enumvalidator.Valid(
								porkbun.DNSSECDigestTypeSHA1,
								porkbun.DNSSECDigestTypeSHA256,
								porkbun.DNSSECDigestTypeGOSTR341194,
								porkbun.DNSSECDigestTypeSHA384,
							),
						},
					},
					"digest": schema.StringAttribute{
						Required:            true,
						MarkdownDescription: "Digest (hash) of the DNSKEY record, encoded in hexadecimal. Length and contents depend on `digest_type`.",
					},
				},
				Validators: []validator.Object{
					objectvalidator.AtLeastOneOf(
						path.MatchRoot("ds_data"),
						path.MatchRoot("key_data"),
					),
				},
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.RequiresReplace(),
				},
			},
			"key_data": schema.SingleNestedAttribute{
				MarkdownDescription: "DNSKEY record data. Some registries accept `key_data` instead of, or in addition to, `ds_data`. If DS records are rejected, try creating DNSSEC with `key_data` only. **At least one of `ds_data` or `key_data` must be supplied.**",
				Optional:            true,
				Attributes: map[string]schema.Attribute{
					"flags": schema.Int64Attribute{
						Required:            true,
						MarkdownDescription: "DNSKEY flags field (RFC 4034 §2.1). Common values are `256` (ZSK) and `257` (KSK).",
					},
					"protocol": schema.Int64Attribute{
						Required:            true,
						MarkdownDescription: "DNSSEC protocol value. Must be `3` (DNSSEC).",
						Validators: []validator.Int64{
							int64validator.OneOf(3),
						},
					},
					"algorithm": schema.Int64Attribute{
						Required:            true,
						MarkdownDescription: "DNSSEC algorithm identifier, as defined in RFC 8624.",
						Validators: []validator.Int64{
							enumvalidator.Valid(
								porkbun.DNSSECAlgorithmRSAMD5,
								porkbun.DNSSECAlgorithmDSASHA1,
								porkbun.DNSSECAlgorithmRSASHA1,
								porkbun.DNSSECAlgorithmDSANSEC3SHA1,
								porkbun.DNSSECAlgorithmRSASHA1NSEC3,
								porkbun.DNSSECAlgorithmRSASHA256,
								porkbun.DNSSECAlgorithmRSASHA512,
								porkbun.DNSSECAlgorithmECCGOST,
								porkbun.DNSSECAlgorithmECDSAP256SHA256,
								porkbun.DNSSECAlgorithmECDSAP384SHA384,
								porkbun.DNSSECAlgorithmED25519,
								porkbun.DNSSECAlgorithmED448,
							),
						},
					},
					"public_key": schema.StringAttribute{
						Required:            true,
						MarkdownDescription: "Base64‑encoded public key material of the DNSKEY record.",
					},
				},
				Validators: []validator.Object{
					objectvalidator.AtLeastOneOf(
						path.MatchRoot("ds_data"),
						path.MatchRoot("key_data"),
					),
				},
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.RequiresReplace(),
				},
			},
		},
	}
}

func (r *DNSSECRecordResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = getPorkbunClient(req.ProviderData, &resp.Diagnostics)
}

func (r *DNSSECRecordResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data DNSSECRecordResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	dnssecRecord := porkbun.DNSSECRecord{}
	if !data.MaxSigLife.IsNull() {
		maxSigLife := strconv.FormatInt(data.MaxSigLife.ValueInt64(), 10)
		dnssecRecord.MaxSigLife = &maxSigLife
	}

	if data.DSData != nil {
		dnssecRecord.KeyTag = data.DSData.KeyTag.ValueString()
		dnssecRecord.Alg = porkbun.DNSSECAlgorithm(strconv.FormatInt(data.DSData.Algorithm.ValueInt64(), 10))
		dnssecRecord.DigestType = porkbun.DNSSECDigestType(strconv.FormatInt(data.DSData.DigestType.ValueInt64(), 10))
		dnssecRecord.Digest = data.DSData.Digest.ValueString()
	}

	if data.KeyData != nil {
		flags := strconv.FormatInt(data.KeyData.Flags.ValueInt64(), 10)
		protocol := strconv.FormatInt(data.KeyData.Protocol.ValueInt64(), 10)
		algorithm := porkbun.DNSSECAlgorithm(strconv.FormatInt(data.KeyData.Algorithm.ValueInt64(), 10))
		dnssecRecord.KeyDataFlags = &flags
		dnssecRecord.KeyDataProtocol = &protocol
		dnssecRecord.KeyDataAlgo = &algorithm
		dnssecRecord.KeyDataPubKey = data.KeyData.PublicKey.ValueStringPointer()
	}

	if _, err := r.client.DNS.CreateDNSSECRecord(ctx, data.Domain.ValueString(), &dnssecRecord); err != nil {
		resp.Diagnostics.AddError("Error Creating DNSSEC", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *DNSSECRecordResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data DNSSECRecordResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	keyTag, err := data.keyTag()
	if err != nil {
		resp.Diagnostics.AddError("Error Reading DNSSEC", err.Error())
		return
	}

	dnssecRecord, ok, err := r.readDNSSECRecord(ctx, data.Domain.ValueString(), keyTag)
	if err != nil {
		resp.Diagnostics.AddError("Error Reading DNSSEC", err.Error())
		return
	}
	if !ok {
		resp.State.RemoveResource(ctx)
		return
	}

	// Only refresh ds_data when it is managed (configured, or being imported).
	// For a key_data-only record the registry derives DS data itself, and
	// writing it into state would plan a replacement on every run.
	if data.DSData != nil && dnssecRecord.Alg != "" {
		data.DSData = &DNSSECDSDataModel{
			KeyTag:     types.StringValue(dnssecRecord.KeyTag),
			Algorithm:  util.Int64Value(string(dnssecRecord.Alg), &resp.Diagnostics),
			DigestType: util.Int64Value(string(dnssecRecord.DigestType), &resp.Diagnostics),
			Digest:     types.StringValue(dnssecRecord.Digest),
		}
	}

	// key_data is never returned by the API (the KeyData* fields are
	// create-only), so the configured value is kept as-is.

	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *DNSSECRecordResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data DNSSECRecordResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// All attributes require replacement; no update logic necessary.

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *DNSSECRecordResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data DNSSECRecordResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	keyTag, err := data.keyTag()
	if err != nil {
		resp.Diagnostics.AddError("Error Deleting DNSSEC", err.Error())
		return
	}

	if _, err := r.client.DNS.DeleteDNSSECRecord(ctx, data.Domain.ValueString(), keyTag); err != nil {
		resp.Diagnostics.AddError("Error Deleting DNSSEC", err.Error())
		return
	}
}

func (r *DNSSECRecordResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	idParts := strings.SplitN(req.ID, ":", 2)

	if len(idParts) != 2 || idParts[0] == "" || idParts[1] == "" {
		resp.Diagnostics.AddError("Invalid Import ID", "Expected format: <domain>:<key_tag>")
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &DNSSECRecordResourceModel{
		Domain: types.StringValue(idParts[0]),
		DSData: &DNSSECDSDataModel{
			KeyTag: types.StringValue(idParts[1]),
		},
	})...)
}

// keyTag returns the key tag that identifies this record in the Porkbun API:
// the one given in ds_data, or else the one computed from key_data.
func (m *DNSSECRecordResourceModel) keyTag() (string, error) {
	if m.DSData != nil && m.DSData.KeyTag.ValueString() != "" {
		return m.DSData.KeyTag.ValueString(), nil
	}

	if m.KeyData != nil {
		tag, err := dnskeyKeyTag(
			m.KeyData.Flags.ValueInt64(),
			m.KeyData.Protocol.ValueInt64(),
			m.KeyData.Algorithm.ValueInt64(),
			m.KeyData.PublicKey.ValueString(),
		)
		if err != nil {
			return "", fmt.Errorf("computing key tag from key_data: %w", err)
		}
		return strconv.FormatUint(uint64(tag), 10), nil
	}

	return "", errors.New("neither ds_data.key_tag nor key_data is set, so the DNSSEC record cannot be identified")
}

// dnskeyKeyTag computes the key tag of a DNSKEY record as defined in
// RFC 4034, Appendix B. publicKey is the base64-encoded key material.
func dnskeyKeyTag(flags, protocol, algorithm int64, publicKey string) (uint16, error) {
	key, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(publicKey), ""))
	if err != nil {
		return 0, fmt.Errorf("public_key is not valid base64: %w", err)
	}

	// Algorithm 1 (RSA/MD5) uses the most significant 16 of the least
	// significant 24 bits of the modulus instead (RFC 4034, Appendix B.1).
	if algorithm == 1 {
		if len(key) < 3 {
			return 0, errors.New("public_key is too short for an RSA/MD5 key")
		}
		return binary.BigEndian.Uint16(key[len(key)-3 : len(key)-1]), nil
	}

	rdata := make([]byte, 4, 4+len(key))
	binary.BigEndian.PutUint16(rdata[0:2], uint16(flags))
	rdata[2] = byte(protocol)
	rdata[3] = byte(algorithm)
	rdata = append(rdata, key...)

	var ac uint32
	for i, b := range rdata {
		if i&1 == 1 {
			ac += uint32(b)
		} else {
			ac += uint32(b) << 8
		}
	}
	ac += (ac >> 16) & 0xFFFF
	return uint16(ac & 0xFFFF), nil
}

// readDNSSECRecord retrieves the DNSSEC record for the specified domain and key tag.
func (r *DNSSECRecordResource) readDNSSECRecord(ctx context.Context, domain, keyTag string) (*porkbun.DNSSECRecord, bool, error) {
	resp, err := r.client.DNS.GetDNSSECRecords(ctx, domain)
	if err != nil {
		return nil, false, fmt.Errorf("error getting DNSSEC records: %w", err)
	}

	dnssecRecord, ok := resp.Records[keyTag]
	if !ok {
		return nil, false, nil
	}

	return &dnssecRecord, true, nil
}
