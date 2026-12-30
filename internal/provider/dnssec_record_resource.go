package provider

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/identityschema"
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
	_ resource.ResourceWithIdentity    = &DNSSECRecordResource{}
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

type dnssecRecordIdentity struct {
	Domain types.String `tfsdk:"domain"`
	KeyTag types.String `tfsdk:"key_tag"`
}

func (r *DNSSECRecordResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = identityschema.Schema{
		Attributes: map[string]identityschema.Attribute{
			"domain":  identityschema.StringAttribute{RequiredForImport: true, Description: "The registered domain, such as example.com."},
			"key_tag": identityschema.StringAttribute{RequiredForImport: true, Description: "The key tag from ds_data, as a decimal string."},
		},
	}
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
				MarkdownDescription: "Delegation signer (DS) record parameters. Porkbun identifies the record by its key tag.",
				Required:            true,
				Attributes: map[string]schema.Attribute{
					"key_tag": schema.StringAttribute{
						Validators:          []validator.String{stringvalidator.RegexMatches(regexp.MustCompile(`\S`), "Key tag must not be blank.")},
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
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.RequiresReplace(),
				},
			},
			"key_data": schema.SingleNestedAttribute{
				MarkdownDescription: "Optional DNSKEY record data submitted alongside `ds_data`. **Note:** The Porkbun API does not return this value, so drift detection for this argument is disabled.",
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

	keyTag, err := data.keyTag()
	if err != nil {
		resp.Diagnostics.AddError("Invalid DNSSEC Record", "Set ds_data.key_tag to a non-empty key tag.")
		return
	}
	dnssecRecord.KeyTag = keyTag
	dnssecRecord.Alg = porkbun.DNSSECAlgorithm(strconv.FormatInt(data.DSData.Algorithm.ValueInt64(), 10))
	dnssecRecord.DigestType = porkbun.DNSSECDigestType(strconv.FormatInt(data.DSData.DigestType.ValueInt64(), 10))
	dnssecRecord.Digest = data.DSData.Digest.ValueString()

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
		addAPIDiagnostics(&resp.Diagnostics, "Error Creating DNSSEC", err)
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
	resp.Diagnostics.Append(setResourceIdentity(ctx, resp.Identity, dnssecRecordIdentity{Domain: data.Domain, KeyTag: data.DSData.KeyTag})...)
}

func (r *DNSSECRecordResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data DNSSECRecordResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	keyTag, err := data.keyTag()
	if err != nil {
		addAPIDiagnostics(&resp.Diagnostics, "Error Reading DNSSEC", err)
		return
	}

	dnssecRecord, ok, err := r.readDNSSECRecord(ctx, data.Domain.ValueString(), keyTag)
	if err != nil {
		addAPIDiagnostics(&resp.Diagnostics, "Error Reading DNSSEC", err)
		return
	}
	if !ok {
		resp.State.RemoveResource(ctx)
		return
	}

	if dnssecRecord.Alg != "" {
		data.DSData = &DNSSECDSDataModel{
			KeyTag:     types.StringValue(keyTag),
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
	resp.Diagnostics.Append(setResourceIdentity(ctx, resp.Identity, dnssecRecordIdentity{Domain: data.Domain, KeyTag: data.DSData.KeyTag})...)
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
		addAPIDiagnostics(&resp.Diagnostics, "Error Deleting DNSSEC", err)
		return
	}

	if _, err := r.client.DNS.DeleteDNSSECRecord(ctx, data.Domain.ValueString(), keyTag); err != nil {
		addAPIDiagnostics(&resp.Diagnostics, "Error Deleting DNSSEC", err)
		return
	}
}

func (r *DNSSECRecordResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	var identity dnssecRecordIdentity
	if req.Identity != nil && !req.Identity.Raw.IsNull() {
		resp.Diagnostics.Append(req.Identity.Get(ctx, &identity)...)
		if resp.Diagnostics.HasError() {
			return
		}
	} else {
		domain, keyTag, _ := strings.Cut(req.ID, ":")
		identity.Domain = types.StringValue(domain)
		identity.KeyTag = types.StringValue(keyTag)
	}
	if strings.TrimSpace(identity.Domain.ValueString()) == "" || strings.TrimSpace(identity.KeyTag.ValueString()) == "" {
		resp.Diagnostics.AddError("Invalid Import ID", "Provide a domain and DNSSEC key tag. Expected string format: <domain>:<key_tag>")
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &DNSSECRecordResourceModel{
		Domain: identity.Domain,
		DSData: &DNSSECDSDataModel{KeyTag: identity.KeyTag},
	})...)
	resp.Diagnostics.Append(setResourceIdentity(ctx, resp.Identity, identity)...)
}

// keyTag returns the ds_data key tag, which identifies this record in the
// Porkbun API. ds_data is required by the schema, but state written by an
// older provider version could lack it, and that must not be dereferenced.
func (m *DNSSECRecordResourceModel) keyTag() (string, error) {
	if m.DSData == nil || m.DSData.KeyTag.ValueString() == "" {
		return "", errors.New("ds_data.key_tag is not set, so the DNSSEC record cannot be identified. " +
			"Verify the key tag in Porkbun before reimporting the record as <domain>:<key_tag>")
	}
	return m.DSData.KeyTag.ValueString(), nil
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
