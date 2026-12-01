package provider

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/tuzzmaniandevil/porkbun-go"

	"github.com/marcfrederick/terraform-provider-porkbun/internal/util"
)

var (
	_ resource.Resource                = &DomainNameserversResource{}
	_ resource.ResourceWithImportState = &DomainNameserversResource{}
)

// porkbunDefaultNameservers are the nameservers Porkbun assigns to a domain by
// default. Destroying a porkbun_nameservers resource restores them, because
// the registry rejects an empty nameserver list.
var porkbunDefaultNameservers = porkbun.NameServers{
	"curitiba.ns.porkbun.com",
	"fortaleza.ns.porkbun.com",
	"maceio.ns.porkbun.com",
	"salvador.ns.porkbun.com",
}

func NewDomainNameserversResource() resource.Resource {
	return &DomainNameserversResource{}
}

type DomainNameserversResource struct {
	client *porkbun.Client
}

type DomainNameserversResourceModel struct {
	Domain      types.String `tfsdk:"domain"`
	Nameservers types.List   `tfsdk:"nameservers"`
}

func (r *DomainNameserversResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_nameservers"
}

func (r *DomainNameserversResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manage custom nameservers for domains registered through Porkbun. " +
			"Destroying this resource restores Porkbun's default nameservers (`curitiba`, `fortaleza`, `maceio` and `salvador.ns.porkbun.com`).",
		Attributes: map[string]schema.Attribute{
			"domain": schema.StringAttribute{
				MarkdownDescription: "The domain name to manage nameservers for. Must be a domain registered with Porkbun.",
				Required:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"nameservers": schema.ListAttribute{
				MarkdownDescription: "A list of name server host names. Order is not significant: the registry stores nameservers as a set.",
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
	var data DomainNameserversResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	nameservers, err := extractNameservers(data.Nameservers)
	if err != nil {
		resp.Diagnostics.AddError("Error Extracting Nameservers", err.Error())
		return
	}

	if _, err := r.client.Domains.UpdateNameServers(ctx, data.Domain.ValueString(), nameservers); err != nil {
		resp.Diagnostics.AddError("Error Setting Nameservers", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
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
		resp.Diagnostics.AddError("Error Reading Nameservers", err.Error())
		return
	}

	// The registry returns nameservers in no particular order. Keep the order
	// from state when the set is unchanged, so a reordering is not drift.
	current, err := extractNameservers(data.Nameservers)
	if err != nil {
		resp.Diagnostics.AddError("Error Extracting Nameservers", err.Error())
		return
	}
	if !sameNameserverSet(current, nsResp.NS) {
		data.Nameservers = util.MustMapToList(nsResp.NS, types.StringType, func(s string) attr.Value { return types.StringValue(s) })
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *DomainNameserversResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data DomainNameserversResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	nameservers, err := extractNameservers(data.Nameservers)
	if err != nil {
		resp.Diagnostics.AddError("Error Extracting Nameservers", err.Error())
		return
	}

	if _, err := r.client.Domains.UpdateNameServers(ctx, data.Domain.ValueString(), nameservers); err != nil {
		resp.Diagnostics.AddError("Error Updating Nameservers", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *DomainNameserversResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data DomainNameserversResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// The registry rejects an empty nameserver list ("invalid name server
	// list"), so restore Porkbun's defaults instead.
	if _, err := r.client.Domains.UpdateNameServers(ctx, data.Domain.ValueString(), porkbunDefaultNameservers); err != nil {
		resp.Diagnostics.AddError("Error Restoring Default Nameservers", err.Error())
	}
}

func (r *DomainNameserversResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("domain"), req, resp)
}

// extractNameservers converts a types.List to a porkbun.NameServers slice.
func extractNameservers(list types.List) (porkbun.NameServers, error) {
	elements := list.Elements()
	result := make(porkbun.NameServers, 0, len(elements))
	for _, elem := range elements {
		stringElem, ok := elem.(types.String)
		if !ok {
			return nil, fmt.Errorf("error converting element to string: %v", elem)
		}
		result = append(result, stringElem.ValueString())
	}
	return result, nil
}

// sameNameserverSet reports whether a and b hold the same nameservers,
// ignoring order, case and a trailing dot.
func sameNameserverSet(a, b []string) bool {
	normalize := func(in []string) []string {
		out := make([]string, len(in))
		for i, ns := range in {
			out[i] = strings.ToLower(strings.TrimSuffix(ns, "."))
		}
		slices.Sort(out)
		return out
	}
	return slices.Equal(normalize(a), normalize(b))
}
