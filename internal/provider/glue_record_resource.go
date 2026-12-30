package provider

import (
	"context"
	"errors"
	"net/netip"
	"regexp"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/identityschema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/tuzzmaniandevil/porkbun-go"
)

var (
	_ resource.Resource                = &GlueRecordResource{}
	_ resource.ResourceWithIdentity    = &GlueRecordResource{}
	_ resource.ResourceWithImportState = &GlueRecordResource{}
)

func NewGlueRecordResource() resource.Resource {
	return &GlueRecordResource{}
}

type GlueRecordResource struct {
	client *porkbun.Client
}

type GlueRecordResourceModel struct {
	Domain    types.String `tfsdk:"domain"`
	Subdomain types.String `tfsdk:"subdomain"`
	IPs       types.Set    `tfsdk:"ips"`
}

type glueRecordIdentity struct {
	Domain    types.String `tfsdk:"domain"`
	Subdomain types.String `tfsdk:"subdomain"`
}

func (r *GlueRecordResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = identityschema.Schema{
		Attributes: map[string]identityschema.Attribute{
			"domain":    identityschema.StringAttribute{RequiredForImport: true, Description: "The registered domain, such as example.com."},
			"subdomain": identityschema.StringAttribute{RequiredForImport: true, Description: "The nameserver host relative to the domain, such as ns1."},
		},
	}
}

func (r *GlueRecordResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_glue_record"
}

const glueHostLabel = `[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?`

var glueHostName = regexp.MustCompile("^" + glueHostLabel + `(?:\.` + glueHostLabel + ")*$")

func (r *GlueRecordResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manage the glue record for a nameserver hosted under a domain registered with Porkbun. " +
			"Use one resource per nameserver. To change the domain's delegation, use `porkbun_nameservers`.",
		Attributes: map[string]schema.Attribute{
			"domain": schema.StringAttribute{
				MarkdownDescription: "The registered domain, such as `example.com`. Changing the domain replaces the record.",
				Required:            true,
				Validators:          []validator.String{stringvalidator.RegexMatches(glueHostName, "Enter a domain without a trailing dot.")},
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"subdomain": schema.StringAttribute{
				MarkdownDescription: "The host portion of the nameserver, such as `ns1` for `ns1.example.com`. Changing the subdomain replaces the record.",
				Required:            true,
				Validators:          []validator.String{stringvalidator.RegexMatches(glueHostName, "Enter a hostname without a trailing dot.")},
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"ips": schema.SetAttribute{
				MarkdownDescription: "One or more public IPv4 or IPv6 addresses for the nameserver. Registries can reject private, loopback, and documentation addresses. Updates replace the entire address set in place.",
				Required:            true,
				ElementType:         types.StringType,
				Validators:          []validator.Set{setvalidator.SizeAtLeast(1), glueIPsValidator{}},
			},
		},
	}
}

func (r *GlueRecordResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = getPorkbunClient(req.ProviderData, &resp.Diagnostics)
}

func decodeGlueRecordPlan(ctx context.Context, plan tfsdk.Plan, diags *diag.Diagnostics) (GlueRecordResourceModel, []string) {
	var data GlueRecordResourceModel
	var ips []string
	diags.Append(plan.Get(ctx, &data)...)
	if !diags.HasError() {
		diags.Append(data.IPs.ElementsAs(ctx, &ips, false)...)
	}
	return data, ips
}

func (r *GlueRecordResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	data, ips := decodeGlueRecordPlan(ctx, req.Plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	if _, err := r.client.Domains.CreateGlueRecord(ctx, data.Domain.ValueString(), data.Subdomain.ValueString(), ips); err != nil {
		addAPIDiagnostics(&resp.Diagnostics, "Error Creating Glue Record", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
	resp.Diagnostics.Append(setResourceIdentity(ctx, resp.Identity, glueRecordIdentity{Domain: data.Domain, Subdomain: data.Subdomain})...)
}

func (r *GlueRecordResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data GlueRecordResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	domain := data.Domain.ValueString()
	records, err := r.client.Domains.GetGlueRecords(ctx, domain)
	if errors.Is(err, porkbun.ErrCodeDomainNotFound) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		addAPIDiagnostics(&resp.Diagnostics, "Error Reading Glue Record", err)
		return
	}

	// The SDK accepts relative and qualified names on writes, but reads always return full names.
	host := normalizeNameserver(data.Subdomain.ValueString())
	suffix := "." + normalizeNameserver(domain)
	if !strings.HasSuffix(host, suffix) {
		host += suffix
	}
	idx := slices.IndexFunc(records.Hosts, func(record porkbun.GlueRecord) bool {
		return normalizeNameserver(record.Host) == host
	})
	if idx < 0 {
		resp.State.RemoveResource(ctx)
		return
	}

	ips := records.Hosts[idx].IPs
	set, diags := types.SetValueFrom(ctx, types.StringType, glueRecordAddresses(ips, data.IPs))
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	data.IPs = set
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
	resp.Diagnostics.Append(setResourceIdentity(ctx, resp.Identity, glueRecordIdentity{Domain: data.Domain, Subdomain: data.Subdomain})...)
}

func (r *GlueRecordResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	data, ips := decodeGlueRecordPlan(ctx, req.Plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	if _, err := r.client.Domains.UpdateGlueRecord(ctx, data.Domain.ValueString(), data.Subdomain.ValueString(), ips); err != nil {
		addAPIDiagnostics(&resp.Diagnostics, "Error Updating Glue Record", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
	resp.Diagnostics.Append(setResourceIdentity(ctx, resp.Identity, glueRecordIdentity{Domain: data.Domain, Subdomain: data.Subdomain})...)
}

func (r *GlueRecordResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data GlueRecordResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	_, err := r.client.Domains.DeleteGlueRecord(ctx, data.Domain.ValueString(), data.Subdomain.ValueString())
	if err != nil && !errors.Is(err, porkbun.ErrCodeDomainNotFound) {
		addAPIDiagnostics(&resp.Diagnostics, "Error Deleting Glue Record", err)
	}
}

func (r *GlueRecordResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	var identity glueRecordIdentity
	if req.Identity != nil && !req.Identity.Raw.IsNull() {
		resp.Diagnostics.Append(req.Identity.Get(ctx, &identity)...)
		if resp.Diagnostics.HasError() {
			return
		}
	} else {
		domain, subdomain, _ := strings.Cut(req.ID, ":")
		identity.Domain = types.StringValue(domain)
		identity.Subdomain = types.StringValue(subdomain)
	}
	if !glueHostName.MatchString(identity.Domain.ValueString()) || !glueHostName.MatchString(identity.Subdomain.ValueString()) {
		resp.Diagnostics.AddError("Invalid Import ID", "Provide a valid domain and nameserver subdomain. Expected string format: <domain>:<subdomain>")
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &GlueRecordResourceModel{
		Domain:    identity.Domain,
		Subdomain: identity.Subdomain,
		IPs:       types.SetNull(types.StringType),
	})...)
	resp.Diagnostics.Append(setResourceIdentity(ctx, resp.Identity, identity)...)
}

// Use canonical IPv6 spelling on import and preserve configured spelling on refresh.
func glueRecordAddresses(ips porkbun.GlueIPs, prior types.Set) []string {
	addresses := slices.Concat(ips.V4, ips.V6)
	spellings := make(map[netip.Addr]string)
	for _, elem := range prior.Elements() {
		ip, ok := elem.(types.String)
		if !ok {
			continue
		}
		if addr, err := netip.ParseAddr(ip.ValueString()); err == nil {
			spellings[addr] = ip.ValueString()
		}
	}
	for i, ip := range addresses {
		addr, err := netip.ParseAddr(ip)
		if err != nil {
			continue
		}
		if original, ok := spellings[addr]; ok {
			addresses[i] = original
		} else {
			addresses[i] = addr.String()
		}
	}
	return addresses
}

// IsGlobalUnicast includes private addresses and documentation prefixes.
var glueDocumentationPrefixes = []netip.Prefix{
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("3fff::/20"),
}

func isPublicGlueIP(addr netip.Addr) bool {
	addr = addr.Unmap()
	if !addr.IsGlobalUnicast() || addr.IsPrivate() {
		return false
	}
	return !slices.ContainsFunc(glueDocumentationPrefixes, func(prefix netip.Prefix) bool {
		return prefix.Contains(addr)
	})
}

type glueIPsValidator struct{}

func (glueIPsValidator) Description(context.Context) string {
	return "Provide unique public IPv4 or IPv6 addresses without prefixes or zone identifiers."
}

func (v glueIPsValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v glueIPsValidator) ValidateSet(ctx context.Context, req validator.SetRequest, resp *validator.SetResponse) {
	seen := make(map[netip.Addr]bool)
	for _, elem := range req.ConfigValue.Elements() {
		if elem.IsUnknown() {
			continue
		}
		ip, ok := elem.(types.String)
		addr, err := netip.ParseAddr(ip.ValueString())
		if !ok || err != nil || addr.Zone() != "" || seen[addr] {
			resp.Diagnostics.AddAttributeError(req.Path.AtSetValue(elem), "Invalid glue record IP address", v.Description(ctx))
			continue
		}
		if !isPublicGlueIP(addr) {
			resp.Diagnostics.AddAttributeError(req.Path.AtSetValue(elem), "Non-public glue record IP address",
				"Use a public nameserver address. Private, loopback, and documentation addresses cannot be used for glue records.")
			continue
		}
		seen[addr] = true
	}
}
