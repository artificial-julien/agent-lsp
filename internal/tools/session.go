package tools

import (
	"context"
	"fmt"

	"github.com/blackwell-systems/agent-lsp/internal/lsp"
	"github.com/blackwell-systems/agent-lsp/internal/types"
)

// ParseScopePaths extracts scope paths from the args value.
// Accepts a single string or []interface{} (JSON array).
func ParseScopePaths(raw any) []string {
	switch v := raw.(type) {
	case string:
		if v == "" {
			return nil
		}
		return []string{v}
	case []any:
		paths := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok && s != "" {
				paths = append(paths, s)
			}
		}
		return paths
	default:
		return nil
	}
}

// HandleRestartLspServer restarts the LSP server with the given root dir.
// root_dir is required: omitting it would construct a malformed "file://" rootURI.
func HandleRestartLspServer(ctx context.Context, client *lsp.LSPClient, args map[string]any) (types.ToolResult, error) {
	if err := CheckInitialized(client); err != nil {
		return types.ErrorResult(err.Error()), nil
	}

	rootDir, _ := args["root_dir"].(string)
	if rootDir == "" {
		return types.ErrorResult("root_dir is required for restart_lsp_server"), nil
	}
	if err := client.Restart(ctx, rootDir); err != nil {
		return types.ErrorResult(fmt.Sprintf("failed to restart LSP server: %s", err)), nil
	}
	// M4: In multi-server configurations only the default client is restarted.
	// Other configured servers remain running. Restart each independently if needed.
	return types.TextResult("LSP server restarted successfully. Note: in multi-server configurations only the default server was restarted; other configured servers are unaffected."), nil
}

// HandleOpenDocument opens a document in the LSP server.
func HandleOpenDocument(ctx context.Context, client *lsp.LSPClient, args map[string]any) (types.ToolResult, error) {
	if err := CheckInitialized(client); err != nil {
		return types.ErrorResult(err.Error()), nil
	}

	filePath, ok := args["file_path"].(string)
	if !ok || filePath == "" {
		return types.ErrorResult("file_path is required"), nil
	}

	// Validate path to prevent traversal attacks, consistent with WithDocument.
	if _, err := ValidateFilePath(filePath, client.RootDir()); err != nil {
		return types.ErrorResult(fmt.Sprintf("invalid file_path: %s", err)), nil
	}

	languageID, _ := args["language_id"].(string)
	if languageID == "" {
		languageID = "plaintext"
	}

	// text is an optional Go-specific extension not present in the TypeScript schema.
	// Callers may provide file content directly to avoid a disk read.
	// If omitted or empty, the LSP server will read the file from disk on didOpen.
	text, _ := args["text"].(string)
	fileURI := CreateFileURI(filePath)

	if err := client.OpenDocument(ctx, fileURI, text, languageID); err != nil {
		return types.ErrorResult(fmt.Sprintf("failed to open document: %s", err)), nil
	}

	// Auto-scope: shift the scope to the package containing this file.
	if client.AutoScope() {
		lsp.UpdateAutoScope(client, filePath, languageID)
	}

	return types.TextResult(fmt.Sprintf("Document opened: %s", filePath)), nil
}

// HandleCloseDocument closes a document in the LSP server.
func HandleCloseDocument(ctx context.Context, client *lsp.LSPClient, args map[string]any) (types.ToolResult, error) {
	if err := CheckInitialized(client); err != nil {
		return types.ErrorResult(err.Error()), nil
	}

	filePath, ok := args["file_path"].(string)
	if !ok || filePath == "" {
		return types.ErrorResult("file_path is required"), nil
	}

	fileURI := CreateFileURI(filePath)
	if err := client.CloseDocument(ctx, fileURI); err != nil {
		return types.ErrorResult(fmt.Sprintf("failed to close document: %s", err)), nil
	}
	return types.TextResult(fmt.Sprintf("Document closed: %s", filePath)), nil
}
