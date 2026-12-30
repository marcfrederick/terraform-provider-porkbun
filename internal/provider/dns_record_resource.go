package provider

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/identityschema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/tuzzmaniandevil/porkbun-go"

	"github.com/marcfrederick/terraform-provider-porkbun/internal/validator/enumvalidator"
)

var (
	_ resource.Resource                = &DNSRecordResource{}
	_ resource.ResourceWithIdentity    = &DNSRecordResource{}
	_ resource.ResourceWithImportState = &DNSRecordResource{}
)

func NewDNSRecordResource() resource.Resource {
	return &DNSRecordResource{}
}

type DNSRecordResource struct {
	client *porkbun.Client
}

type DNSRecordResourceModel struct {
	ID        types.Int64  `tfsdk:"id"`
	Domain    types.String `tfsdk:"domain"`
	Subdomain types.String `tfsdk:"subdomain"`
	Type      types.String `tfsdk:"type"`
	Content   types.String `tfsdk:"content"`
	TTL       types.Int64  `tfsdk:"ttl"`
	Prio      types.Int64  `tfsdk:"prio"`
	Notes     types.String `tfsdk:"notes"`
}

type dnsRecordIdentity struct {
	Domain types.String `tfsdk:"domain"`
	ID     types.Int64  `tfsdk:"id"`
}

func (r *DNSRecordResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = identityschema.Schema{
		Attributes: map[string]identityschema.Attribute{
			"domain": identityschema.StringAttribute{RequiredForImport: true, Description: "The registered domain, such as example.com."},
			"id":     identityschema.Int64Attribute{RequiredForImport: true, Description: "The numeric record ID assigned by Porkbun."},
		},
	}
}

func (r *DNSRecordResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_dns_record"
}

func (r *DNSRecordResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manage DNS records for domains registered through Porkbun.",
		Attributes: map[string]schema.Attribute{
			"id": schema.Int64Attribute{
				MarkdownDescription: "The ID of the DNS record. This is assigned by Porkbun and used for record management.",
				Computed:            true,
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
			},
			"domain": schema.StringAttribute{
				MarkdownDescription: "The domain name for which to create the DNS record (e.g., example.com).",
				Required:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"subdomain": schema.StringAttribute{
				MarkdownDescription: "The subdomain for the record being created, not including the domain itself. Omit or leave blank to create a record on the root domain. Use * to create a wildcard record.",
				Optional:            true,
				Computed:            true,
				Default:             stringdefault.StaticString(""),
			},
			"type": schema.StringAttribute{
				MarkdownDescription: "The type of DNS record to create (A, AAAA, CNAME, MX, TXT, NS, ALIAS, SRV, TLSA, CAA, HTTPS, SVCB, SSHFP).",
				Required:            true,
				Validators: []validator.String{
					enumvalidator.Valid(
						porkbun.A,
						porkbun.MX,
						porkbun.CNAME,
						porkbun.ALIAS,
						porkbun.TXT,
						porkbun.NS,
						porkbun.AAAA,
						porkbun.SRV,
						porkbun.TLSA,
						porkbun.CAA,
						porkbun.HTTPS,
						porkbun.SVCB,
						porkbun.SSHFP,
					),
				},
			},
			"content": schema.StringAttribute{
				MarkdownDescription: "The answer content for the record. Please see the DNS management popup from the domain management console for proper formatting of each record type.",
				Required:            true,
			},
			"ttl": schema.Int64Attribute{
				MarkdownDescription: "The time to live in seconds for the record. The minimum and the default is 600 seconds.",
				Optional:            true,
				Computed:            true,
				Default:             int64default.StaticInt64(600),
				Validators: []validator.Int64{
					int64validator.AtLeast(600),
				},
			},
			"prio": schema.Int64Attribute{
				MarkdownDescription: "The priority of the record for those that support it.",
				Optional:            true,
				Computed:            true,
				Default:             int64default.StaticInt64(0),
			},
			"notes": schema.StringAttribute{
				MarkdownDescription: "Notes for the DNS record. This is read-only and can only be set from the Porkbun web interface.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
		},
	}
}

func (r *DNSRecordResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = getPorkbunClient(req.ProviderData, &resp.Diagnostics)
}

func (r *DNSRecordResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data DNSRecordResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	record := porkbun.DNSRecord{
		Name:    data.Subdomain.ValueString(),
		Type:    porkbun.DNSRecordType(data.Type.ValueString()), // guaranteed to be valid by schema validation
		Content: data.Content.ValueString(),
		TTL:     porkbun.FlexInt64(data.TTL.ValueInt64()),
		Prio:    porkbun.FlexInt64(data.Prio.ValueInt64()),
	}

	apiResp, err := r.client.DNS.CreateRecord(ctx, data.Domain.ValueString(), &record)
	if errors.Is(err, errCodeDuplicateRecord) {
		resp.Diagnostics.AddError("DNS Record Already Exists", apiErrorDetail(err)+"\n"+r.duplicateRecordDetail(ctx, data.Domain.ValueString(), record))
		return
	}
	if err != nil {
		addAPIDiagnostics(&resp.Diagnostics, "Error Creating DNS Record", err)
		return
	}

	id := apiResp.ID.Int64()
	if id <= 0 {
		resp.Diagnostics.AddError(
			"Invalid DNS Record ID",
			"Porkbun reported success without returning a valid record ID. Check whether the record exists before retrying.",
		)
		return
	}

	data.ID = types.Int64Value(id)
	data.Notes = types.StringValue("") // empty on create
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
	resp.Diagnostics.Append(setResourceIdentity(ctx, resp.Identity, dnsRecordIdentity{Domain: data.Domain, ID: data.ID})...)
}

func (r *DNSRecordResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data DNSRecordResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if data.ID.IsNull() || data.ID.IsUnknown() {
		resp.Diagnostics.AddError("Invalid ID", "ID cannot be null or unknown.")
		return
	}

	record, ok, err := r.getDNSRecord(ctx, data.Domain.ValueString(), data.ID.ValueInt64())
	if err != nil {
		addAPIDiagnostics(&resp.Diagnostics, "Error Fetching DNS Record", err)
		return
	}
	if !ok {
		resp.State.RemoveResource(ctx)
		return
	}

	subdomain, err := r.subdomainFromDomain(record.Name, data.Domain.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error Parsing Subdomain", err.Error())
		return
	}

	data.ID = types.Int64Value(record.ID.Int64())
	data.Subdomain = types.StringValue(subdomain)
	data.Type = types.StringValue(string(record.Type))
	data.Content = types.StringValue(record.Content)
	data.Notes = types.StringValue(record.Notes)
	data.TTL = types.Int64Value(record.TTL.Int64())
	data.Prio = types.Int64Value(record.Prio.Int64())
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
	resp.Diagnostics.Append(setResourceIdentity(ctx, resp.Identity, dnsRecordIdentity{Domain: data.Domain, ID: data.ID})...)
}

func (r *DNSRecordResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data DNSRecordResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	_, err := r.client.DNS.EditRecord(ctx, data.Domain.ValueString(), data.ID.ValueInt64(), &porkbun.EditRecord{
		Name:    data.Subdomain.ValueString(),
		Type:    porkbun.DNSRecordType(data.Type.ValueString()),
		Content: data.Content.ValueString(),
		TTL:     data.TTL.ValueInt64(),
		Prio:    new(data.Prio.ValueInt64()),
	})
	if err != nil {
		addAPIDiagnostics(&resp.Diagnostics, "Error Updating DNS Record", err)
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
	resp.Diagnostics.Append(setResourceIdentity(ctx, resp.Identity, dnsRecordIdentity{Domain: data.Domain, ID: data.ID})...)
}

func (r *DNSRecordResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data DNSRecordResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	_, err := r.client.DNS.DeleteRecord(ctx, data.Domain.ValueString(), data.ID.ValueInt64())
	if err != nil && !errors.Is(err, porkbun.ErrCodeInvalidRecordID) {
		addAPIDiagnostics(&resp.Diagnostics, "Error Deleting DNS Record", err)
	}
}

func (r *DNSRecordResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	var identity dnsRecordIdentity
	if req.Identity != nil && !req.Identity.Raw.IsNull() {
		resp.Diagnostics.Append(req.Identity.Get(ctx, &identity)...)
		if resp.Diagnostics.HasError() {
			return
		}
	} else {
		domain, recordID, _ := strings.Cut(req.ID, ":")
		id, err := strconv.ParseInt(strings.TrimSpace(recordID), 10, 64)
		if err != nil {
			resp.Diagnostics.AddError("Invalid Import ID", "Expected format: <domain>:<record_id> with a positive integer record ID.")
			return
		}
		identity.Domain = types.StringValue(strings.TrimSpace(domain))
		identity.ID = types.Int64Value(id)
	}
	if strings.TrimSpace(identity.Domain.ValueString()) == "" || identity.ID.ValueInt64() <= 0 {
		resp.Diagnostics.AddError("Invalid Import ID", "A domain and a positive integer record ID are required. Expected format: <domain>:<record_id>")
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &DNSRecordResourceModel{
		Domain: identity.Domain,
		ID:     identity.ID,
	})...)
	resp.Diagnostics.Append(setResourceIdentity(ctx, resp.Identity, identity)...)
}

// getDNSRecord fetches the DNS record from Porkbun using the domain and record ID.
func (r *DNSRecordResource) getDNSRecord(ctx context.Context, domain string, id int64) (*porkbun.DNSRecord, bool, error) {
	apiResp, err := r.client.DNS.GetRecord(ctx, domain, id)
	if errors.Is(err, porkbun.ErrCodeInvalidRecordID) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("error fetching DNS record: %w", err)
	}

	switch len(apiResp.Records) {
	case 0:
		return nil, false, nil
	case 1:
		record := &apiResp.Records[0]
		if record.ID.Int64() != id {
			return nil, false, fmt.Errorf("expected DNS record ID %d in domain %q, received %d", id, domain, record.ID.Int64())
		}
		return record, true, nil
	default:
		return nil, false, fmt.Errorf("multiple DNS records found for ID %q in domain %q", strconv.FormatInt(id, 10), domain)
	}
}

const errCodeDuplicateRecord porkbun.ErrorCode = "DUPLICATE_RECORD"

// Only suggest a specific import ID when the existing record is unambiguous.
func (r *DNSRecordResource) duplicateRecordDetail(ctx context.Context, domain string, want porkbun.DNSRecord) string {
	const fallback = "To manage the existing record, import it using <domain>:<record_id>."
	records, err := r.client.DNS.GetRecordsByType(ctx, domain, want.Type, &want.Name)
	if err != nil {
		return fallback
	}
	var id int64
	for _, rec := range records.Records {
		sub, err := r.subdomainFromDomain(rec.Name, domain)
		if err != nil || !strings.EqualFold(sub, want.Name) || rec.Type != want.Type || rec.Content != want.Content || rec.Prio != want.Prio {
			continue
		}
		if id != 0 || rec.ID <= 0 {
			return fallback
		}
		id = rec.ID.Int64()
	}
	if id == 0 {
		return fallback
	}
	return fmt.Sprintf("To manage the existing record, import it using %q.", fmt.Sprintf("%s:%d", domain, id))
}

// subdomainFromDomain extracts the subdomain from a record's fully-qualified
// name by stripping the zone's domain. It must not guess the zone from the
// number of labels, since public suffixes such as "co.uk" span several.
func (r *DNSRecordResource) subdomainFromDomain(name, domain string) (string, error) {
	name = strings.TrimSuffix(name, ".")
	domain = strings.TrimSuffix(domain, ".")

	if strings.EqualFold(name, domain) {
		return "", nil
	}

	if len(name) > len(domain)+1 && strings.EqualFold(name[len(name)-len(domain)-1:], "."+domain) {
		return name[:len(name)-len(domain)-1], nil
	}

	return "", fmt.Errorf("record name %q is not within domain %q", name, domain)
}
