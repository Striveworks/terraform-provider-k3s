package provider

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	frameworkresource "github.com/hashicorp/terraform-plugin-framework/resource"
	resourceschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

func testReplaceSchema() resourceschema.Schema {
	return resourceschema.Schema{
		Attributes: map[string]resourceschema.Attribute{
			"id": resourceschema.StringAttribute{
				Computed: true,
			},
		},
	}
}

func testRawIDValue(t *testing.T, id *string) tftypes.Value {
	t.Helper()

	objType := tftypes.Object{
		AttributeTypes: map[string]tftypes.Type{
			"id": tftypes.String,
		},
	}
	var idVal tftypes.Value
	if id == nil {
		idVal = tftypes.NewValue(tftypes.String, nil)
	} else {
		idVal = tftypes.NewValue(tftypes.String, *id)
	}

	return tftypes.NewValue(objType, map[string]tftypes.Value{
		"id": idVal,
	})
}

func TestReplaceWhenPriorIDNullForcesReplace(t *testing.T) {
	ctx := context.Background()
	s := testReplaceSchema()

	req := frameworkresource.ModifyPlanRequest{
		State: tfsdk.State{
			Schema: s,
			Raw:    testRawIDValue(t, nil),
		},
		Plan: tfsdk.Plan{
			Schema: s,
			Raw:    testRawIDValue(t, nil),
		},
	}
	resp := &frameworkresource.ModifyPlanResponse{
		Plan: req.Plan,
	}

	replaceWhenPriorIDNull(ctx, req, resp)

	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	if got := len(resp.RequiresReplace); got != 1 || !resp.RequiresReplace[0].Equal(path.Root("id")) {
		t.Fatalf("RequiresReplace = %v, want [%v]", resp.RequiresReplace, path.Root("id"))
	}

	var plannedID types.String
	diags := resp.Plan.GetAttribute(ctx, path.Root("id"), &plannedID)
	if diags.HasError() {
		t.Fatalf("Plan.GetAttribute() diagnostics: %v", diags)
	}
	if !plannedID.IsUnknown() {
		t.Errorf("planned id = %v, want unknown", plannedID)
	}
}

func TestReplaceWhenPriorIDPresentDoesNotReplace(t *testing.T) {
	ctx := context.Background()
	s := testReplaceSchema()
	existing := "localhost:22"

	req := frameworkresource.ModifyPlanRequest{
		State: tfsdk.State{
			Schema: s,
			Raw:    testRawIDValue(t, &existing),
		},
		Plan: tfsdk.Plan{
			Schema: s,
			Raw:    testRawIDValue(t, &existing),
		},
	}
	resp := &frameworkresource.ModifyPlanResponse{
		Plan: req.Plan,
	}

	replaceWhenPriorIDNull(ctx, req, resp)

	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
	if len(resp.RequiresReplace) != 0 {
		t.Fatalf("RequiresReplace = %v, want empty", resp.RequiresReplace)
	}

	var plannedID types.String
	diags := resp.Plan.GetAttribute(ctx, path.Root("id"), &plannedID)
	if diags.HasError() {
		t.Fatalf("Plan.GetAttribute() diagnostics: %v", diags)
	}
	if got := plannedID.ValueString(); got != existing {
		t.Errorf("planned id = %q, want %q", got, existing)
	}
}

func TestReplaceWhenStateOrPlanNullIsNoOp(t *testing.T) {
	ctx := context.Background()
	s := testReplaceSchema()
	objType := tftypes.Object{
		AttributeTypes: map[string]tftypes.Type{
			"id": tftypes.String,
		},
	}
	nullObj := tftypes.NewValue(objType, nil)

	tests := map[string]frameworkresource.ModifyPlanRequest{
		"create (null state)": {
			State: tfsdk.State{Schema: s, Raw: nullObj},
			Plan:  tfsdk.Plan{Schema: s, Raw: testRawIDValue(t, nil)},
		},
		"destroy (null plan)": {
			State: tfsdk.State{Schema: s, Raw: testRawIDValue(t, nil)},
			Plan:  tfsdk.Plan{Schema: s, Raw: nullObj},
		},
	}

	for name, req := range tests {
		t.Run(name, func(t *testing.T) {
			resp := &frameworkresource.ModifyPlanResponse{Plan: req.Plan}
			replaceWhenPriorIDNull(ctx, req, resp)

			if resp.Diagnostics.HasError() {
				t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
			}
			if len(resp.RequiresReplace) != 0 {
				t.Fatalf("RequiresReplace = %v, want empty", resp.RequiresReplace)
			}
		})
	}
}
