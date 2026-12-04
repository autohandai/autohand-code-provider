package provider

import (
	"context"
	"encoding/json"
	"errors"
	"math/big"

	"github.com/autohandai/autohand-code-provider/internal/cliconfig"
	"github.com/hashicorp/terraform-plugin-framework/function"
	framework "github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

var _ framework.ProviderWithFunctions = (*autohandProvider)(nil)

func (p *autohandProvider) Functions(context.Context) []func() function.Function {
	return []func() function.Function{
		func() function.Function { return cliConfigFunction{"cli_config", cliconfig.User, "user config.json"} },
		func() function.Function {
			return cliConfigFunction{"cli_workspace_config", cliconfig.Workspace, "shared .autohand/config.json"}
		},
		func() function.Function {
			return cliConfigFunction{"cli_project_settings", cliconfig.ProjectLocal, "personal .autohand/settings.local.json"}
		},
	}
}

type cliConfigFunction struct {
	name     string
	scope    cliconfig.Scope
	filename string
}

func (f cliConfigFunction) Metadata(_ context.Context, _ function.MetadataRequest, resp *function.MetadataResponse) {
	resp.Name = f.name
}

func (f cliConfigFunction) Definition(_ context.Context, _ function.DefinitionRequest, resp *function.DefinitionResponse) {
	resp.Definition = function.Definition{
		Summary:     "Validate and render an Autohand " + f.filename + " document.",
		Description: "Accepts a native object with the CLI's camelCase options and returns formatted JSON. Rendering is offline and never runs configured commands.",
		Parameters:  []function.Parameter{function.DynamicParameter{Name: "configuration", Description: "Settings for " + f.filename + ", including nested objects and lists."}},
		Return:      function.StringReturn{},
	}
}

func (f cliConfigFunction) Run(ctx context.Context, req function.RunRequest, resp *function.RunResponse) {
	var input types.Dynamic
	resp.Error = req.Arguments.Get(ctx, &input)
	if resp.Error != nil {
		return
	}
	raw, err := input.ToTerraformValue(ctx)
	if err != nil {
		resp.Error = function.NewFuncError("Cannot read configuration.")
		return
	}
	if !raw.IsFullyKnown() {
		resp.Error = resp.Result.Set(ctx, types.StringUnknown())
		return
	}
	native, err := cliValue(raw)
	if err != nil {
		resp.Error = function.NewArgumentFuncError(0, "Configuration must contain JSON-compatible types.")
		return
	}
	rendered, err := cliconfig.RenderScope(native, f.scope)
	if err != nil {
		resp.Error = function.NewArgumentFuncError(0, err.Error())
		return
	}
	resp.Error = resp.Result.Set(ctx, rendered)
}

// Preserve heterogeneous tuples and objects. Avoid converting Terraform numbers
// to float64 before writing, which can round large integer literals.
func cliValue(value tftypes.Value) (any, error) {
	if value.IsNull() {
		return nil, nil
	}
	switch {
	case value.Type().Is(tftypes.String):
		var out string
		err := value.As(&out)
		return out, err
	case value.Type().Is(tftypes.Bool):
		var out bool
		err := value.As(&out)
		return out, err
	case value.Type().Is(tftypes.Number):
		var number big.Float
		if err := value.As(&number); err != nil {
			return nil, err
		}
		return json.Number(number.Text('g', -1)), nil
	}
	switch value.Type().(type) {
	case tftypes.Object, tftypes.Map:
		var fields map[string]tftypes.Value
		if err := value.As(&fields); err != nil {
			return nil, err
		}
		out := make(map[string]any, len(fields))
		for k, field := range fields {
			v, err := cliValue(field)
			if err != nil {
				return nil, err
			}
			out[k] = v
		}
		return out, nil
	case tftypes.Tuple, tftypes.List, tftypes.Set:
		var elements []tftypes.Value
		if err := value.As(&elements); err != nil {
			return nil, err
		}
		out := make([]any, len(elements))
		for i, element := range elements {
			v, err := cliValue(element)
			if err != nil {
				return nil, err
			}
			out[i] = v
		}
		return out, nil
	}
	return nil, errors.New("unsupported Terraform value type")
}
