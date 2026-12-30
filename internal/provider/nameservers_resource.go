package provider

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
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
	_ resource.Resource                = &DomainNameserversResource{}
	_ resource.ResourceWithIdentity    = &DomainNameserversResource{}
	_ resource.ResourceWithImportState = &DomainNameserversResource{}
)

func NewDomainNameserversResource() resource.Resource {
	return &DomainNameserversResource{}
}

type DomainNameserversResource struct {
	client *porkbun.Client
}

type DomainNameserversResourceModel struct {
	Domain      types.String `tfsdk:"domain"`
	Nameservers []string     `tfsdk:"nameservers"`
}

type nameserversIdentity struct {
	Domain types.String `tfsdk:"domain"`
}

func (r *DomainNameserversResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = identityschema.Schema{
		Attributes: map[string]identityschema.Attribute{
			"domain": identityschema.StringAttribute{RequiredForImport: true, Description: "The registered domain, such as example.com."},
		},
	}
}

func (r *DomainNameserversResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_nameservers"
}

func (r *DomainNameserversResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manage custom nameservers for domains registered through Porkbun.\n\n" +
			"Destroying this resource removes it from Terraform state and leaves the domain's nameservers unchanged. " +
			"Terraform does not restore the previous nameservers or Porkbun's defaults.",
		Attributes: map[string]schema.Attribute{
			"domain": schema.StringAttribute{
				MarkdownDescription: "The domain name to manage nameservers for. Must be a domain registered with Porkbun. Changing the domain replaces this resource.",
				Required:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"nameservers": schema.ListAttribute{
				Validators:          []validator.List{listvalidator.SizeAtLeast(1), nameserverValidator{}},
				MarkdownDescription: "Provide at least one non-empty nameserver hostname. Names must be unique ignoring case and a trailing dot. Refresh preserves the configured order when Porkbun returns the same nameservers in a different order.",
				ElementType:         types.StringType,
				Required:            true,
			},
		},
	}
}

func (r *DomainNameserversResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = getPorkbunClient(req.ProviderData, &resp.Diagnostics)
}

func (r *DomainNameserversResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	r.apply(ctx, req.Plan, &resp.State, resp.Identity, &resp.Diagnostics)
}

func (r *DomainNameserversResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	r.apply(ctx, req.Plan, &resp.State, resp.Identity, &resp.Diagnostics)
}

func (r *DomainNameserversResource) apply(ctx context.Context, plan tfsdk.Plan, state *tfsdk.State, identity *tfsdk.ResourceIdentity, diags *diag.Diagnostics) {
	var data DomainNameserversResourceModel
	diags.Append(plan.Get(ctx, &data)...)
	if diags.HasError() {
		return
	}

	if _, err := r.client.Domains.UpdateNameServers(ctx, data.Domain.ValueString(), data.Nameservers); err != nil {
		addAPIDiagnostics(diags, "Error Setting Nameservers", err)
		return
	}

	diags.Append(state.Set(ctx, &data)...)
	diags.Append(setResourceIdentity(ctx, identity, nameserversIdentity{Domain: data.Domain})...)
}

func (r *DomainNameserversResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data DomainNameserversResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	nsResp, err := r.client.Domains.GetNameServers(ctx, data.Domain.ValueString())
	if errors.Is(err, porkbun.ErrCodeDomainNotFound) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		addAPIDiagnostics(&resp.Diagnostics, "Error Reading Nameservers", err)
		return
	}

	// The registry returns nameservers in no particular order. Keep the order
	// from state when the set is unchanged, so a reordering is not drift.
	if data.Nameservers == nil || !sameNameserverSet(data.Nameservers, nsResp.NS) {
		data.Nameservers = append([]string{}, nsResp.NS...)
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
	resp.Diagnostics.Append(setResourceIdentity(ctx, resp.Identity, nameserversIdentity{Domain: data.Domain})...)
}

func (r *DomainNameserversResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	// Nameservers cannot be removed from a domain; the Porkbun API requires
	// at least one. Removing the resource from state stops managing them.
}

func (r *DomainNameserversResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	var identity nameserversIdentity
	if req.Identity != nil && !req.Identity.Raw.IsNull() {
		resp.Diagnostics.Append(req.Identity.Get(ctx, &identity)...)
		if resp.Diagnostics.HasError() {
			return
		}
	} else {
		identity.Domain = types.StringValue(req.ID)
	}
	if strings.TrimSpace(identity.Domain.ValueString()) == "" {
		resp.Diagnostics.AddError("Invalid Import ID", "A domain is required.")
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &DomainNameserversResourceModel{
		Domain: identity.Domain,
	})...)
	resp.Diagnostics.Append(setResourceIdentity(ctx, resp.Identity, identity)...)
}

// sameNameserverSet reports whether a and b hold the same nameservers,
// ignoring order, case and a trailing dot.
func sameNameserverSet(a, b []string) bool {
	normalize := func(in []string) []string {
		out := make([]string, len(in))
		for i, ns := range in {
			out[i] = normalizeNameserver(ns)
		}
		slices.Sort(out)
		return out
	}
	return slices.Equal(normalize(a), normalize(b))
}

func normalizeNameserver(ns string) string {
	return strings.ToLower(strings.TrimSuffix(ns, "."))
}

type nameserverValidator struct{}

func (nameserverValidator) Description(context.Context) string {
	return "Nameservers must be non-empty and unique ignoring case and a trailing dot."
}

func (v nameserverValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v nameserverValidator) ValidateList(ctx context.Context, req validator.ListRequest, resp *validator.ListResponse) {
	seen := make(map[string]bool)
	for i, elem := range req.ConfigValue.Elements() {
		if elem.IsUnknown() {
			continue
		}
		ns, ok := elem.(types.String)
		name := normalizeNameserver(strings.TrimSpace(ns.ValueString()))
		if !ok || name == "" || seen[name] {
			resp.Diagnostics.AddAttributeError(req.Path.AtListIndex(i), "Invalid nameserver", v.Description(ctx))
			continue
		}
		seen[name] = true
	}
}
