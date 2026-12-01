package provider

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/tuzzmaniandevil/porkbun-go"

	"github.com/marcfrederick/terraform-provider-porkbun/internal/util"
	"github.com/marcfrederick/terraform-provider-porkbun/internal/validator/enumvalidator"
)

var (
	_ resource.Resource                = &DNSRecordResource{}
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
				MarkdownDescription: "The priority of the record for those that support it. Changing a non-zero priority back to `0` replaces the record.",
				Optional:            true,
				Computed:            true,
				Default:             int64default.StaticInt64(0),
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.RequiresReplaceIf(
						prioResetRequiresReplace,
						"Replaces the record when a non-zero priority is changed back to 0.",
						"Replaces the record when a non-zero priority is changed back to `0`.",
					),
				},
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
	if err != nil {
		if errors.Is(err, errCodeDuplicateRecord) {
			resp.Diagnostics.AddError("DNS Record Already Exists", r.duplicateRecordDetail(ctx, &data, err))
			return
		}
		resp.Diagnostics.AddError("Error Creating DNS Record", err.Error())
		return
	}

	data.ID = types.Int64Value(apiResp.ID.Int64())
	data.Notes = types.StringValue("") // empty on create
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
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
		resp.Diagnostics.AddError("Error Fetching DNS Record", err.Error())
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
	// The API sends prio as null for record types without a priority;
	// FlexInt64 decodes that as 0, matching the schema default.
	data.Prio = types.Int64Value(record.Prio.Int64())

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *DNSRecordResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data DNSRecordResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	_, err := r.client.DNS.EditRecord(ctx, data.Domain.ValueString(), data.ID.ValueInt64(), &porkbun.EditRecord{
		Name:    data.Subdomain.ValueString(),
		Type:    porkbun.DNSRecordType(data.Type.ValueString()), // guaranteed to be valid by schema validation
		Content: data.Content.ValueString(),
		TTL:     data.TTL.ValueInt64(),
		Prio:    data.Prio.ValueInt64(),
	})
	if err != nil {
		resp.Diagnostics.AddError("Error Updating DNS Record", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *DNSRecordResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data DNSRecordResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if _, err := r.client.DNS.DeleteRecord(ctx, data.Domain.ValueString(), data.ID.ValueInt64()); err != nil {
		resp.Diagnostics.AddError("Error Deleting DNS Record", err.Error())
		return
	}
}

func (r *DNSRecordResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	idParts := strings.SplitN(req.ID, ":", 2)

	if len(idParts) != 2 {
		resp.Diagnostics.AddError("Invalid Import ID", "Expected format: <domain>:<record_id>")
		return
	}

	domain := strings.TrimSpace(idParts[0])
	recordID := strings.TrimSpace(idParts[1])
	if domain == "" || recordID == "" {
		resp.Diagnostics.AddError("Invalid Import ID", "Domain and record ID cannot be empty. Expected format: <domain>:<record_id>")
		return
	}

	model := &DNSRecordResourceModel{
		Domain: types.StringValue(domain),
		ID:     util.Int64Value(recordID, &resp.Diagnostics),
	}
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}

// prioResetRequiresReplace forces a replacement when a non-zero priority is
// changed back to 0. The edit endpoint keeps the current value of any field
// that is left out, and the API client omits a zero priority from the request,
// so an in-place update could never reset it.
func prioResetRequiresReplace(_ context.Context, req planmodifier.Int64Request, resp *int64planmodifier.RequiresReplaceIfFuncResponse) {
	if req.StateValue.IsNull() || req.StateValue.IsUnknown() || req.PlanValue.IsUnknown() {
		return
	}
	resp.RequiresReplace = req.StateValue.ValueInt64() != 0 && req.PlanValue.ValueInt64() == 0
}

// getDNSRecord fetches the DNS record from Porkbun using the domain and record ID.
func (r *DNSRecordResource) getDNSRecord(ctx context.Context, domain string, id int64) (*porkbun.DNSRecord, bool, error) {
	apiResp, err := r.client.DNS.GetRecord(ctx, domain, id)
	if errors.Is(err, porkbun.ErrCodeInvalidRecordID) {
		return nil, false, nil // record was deleted outside of Terraform
	}
	if err != nil {
		return nil, false, fmt.Errorf("error fetching DNS record: %w", err)
	}

	switch len(apiResp.Records) {
	case 0:
		return nil, false, nil
	case 1:
		return &apiResp.Records[0], true, nil
	default:
		return nil, false, fmt.Errorf("multiple DNS records found for ID %q in domain %q", strconv.FormatInt(id, 10), domain)
	}
}

// errCodeDuplicateRecord is returned by /dns/create (HTTP 400) when a record
// with the same name, type and content already exists. porkbun-go does not
// define a constant for it yet.
const errCodeDuplicateRecord porkbun.ErrorCode = "DUPLICATE_RECORD"

// duplicateRecordDetail builds an actionable error message for a
// DUPLICATE_RECORD response, naming the existing record so it can be
// imported instead of being created a second time.
func (r *DNSRecordResource) duplicateRecordDetail(ctx context.Context, data *DNSRecordResourceModel, cause error) string {
	domain := data.Domain.ValueString()
	fqdn := domain
	if sub := data.Subdomain.ValueString(); sub != "" {
		fqdn = sub + "." + domain
	}

	detail := fmt.Sprintf("Porkbun already has a %s record for %q with this content, so nothing was created. "+
		"This usually means the record was created by an earlier, interrupted apply or outside of Terraform.",
		data.Type.ValueString(), fqdn)

	records, err := r.client.DNS.ListRecords(ctx, domain)
	if err == nil {
		for _, rec := range records.Records {
			if strings.EqualFold(rec.Name, fqdn) &&
				string(rec.Type) == data.Type.ValueString() &&
				rec.Content == data.Content.ValueString() {
				return detail + fmt.Sprintf(" Import the existing record to manage it with Terraform, using the import ID %q.",
					fmt.Sprintf("%s:%d", domain, rec.ID.Int64()))
			}
		}
	}

	return detail + fmt.Sprintf(" Import the existing record (import ID format <domain>:<record_id>) or delete it, then apply again. API error: %s", cause)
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
