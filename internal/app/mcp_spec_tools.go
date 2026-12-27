package app

import (
	"context"

	"vessel/internal/core"
	"vessel/internal/mcp"
)

func (b *mcpBackend) registerSpecTools(s *mcp.Server) {
	s.AddTool(mcp.Tool{
		Name: "vessel_apply_spec", Title: "应用声明式规格",
		Description: "应用 vessel.yaml 声明式规格：按名称创建或更新网络与实例（不删除未声明条目），start:true 的实例会被启动。",
		InputSchema: schemaObject([]string{"yaml"}, map[string]any{
			"yaml": propString("vessel.yaml 全文（networks / instances）"),
		}),
		Handler: toolHandler(func(ctx context.Context, args *struct {
			YAML string `json:"yaml"`
		}) (any, error) {
			var result core.SpecApplyResult
			var applyErr error
			if uiErr := b.onUI(func() { result, applyErr = b.app.applySpecText(args.YAML) }); uiErr != nil {
				return nil, uiErr
			}
			if applyErr != nil {
				return nil, applyErr
			}
			return map[string]any{
				"created_networks":  result.CreatedNetworks,
				"updated_networks":  result.UpdatedNetworks,
				"created_instances": result.CreatedInstances,
				"updated_instances": result.UpdatedInstances,
			}, nil
		}),
	})
	s.AddTool(mcp.Tool{
		Name: "vessel_export_spec", Title: "导出声明式规格", Annotations: readOnlyAnnotations(),
		Description: "把当前工作区的网络与实例导出为 vessel.yaml 文本。",
		InputSchema: schemaObject(nil, map[string]any{}),
		Handler: toolHandler(func(ctx context.Context, args *struct{}) (any, error) {
			var text string
			var exportErr error
			if uiErr := b.onUI(func() { text, exportErr = core.ExportSpec(&b.app.state) }); uiErr != nil {
				return nil, uiErr
			}
			if exportErr != nil {
				return nil, exportErr
			}
			return map[string]any{"yaml": text}, nil
		}),
	})
}
