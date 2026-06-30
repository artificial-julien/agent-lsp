// bootstrap.go performs eager workspace initialization at process startup when
// the --workspace CLI flag is supplied. This replaces the old start_lsp MCP
// tool: instead of an agent calling a tool mid-session to point the server at
// a workspace, the workspace is fixed at launch and initialized before the
// transport starts accepting requests.
package main

import (
	"context"
	"fmt"
	"time"

	"github.com/blackwell-systems/agent-lsp/internal/lsp"
	"github.com/blackwell-systems/agent-lsp/internal/notify"
	"github.com/blackwell-systems/agent-lsp/internal/tools"
)

// workspaceBootstrap bundles the --workspace and related CLI flags. A nil
// *workspaceBootstrap (or a zero-value Workspace) means no eager init: the
// server falls back to the existing lazy auto-init behavior.
type workspaceBootstrap struct {
	Workspace           string
	Language            string
	Connect             string
	ReadyTimeoutSeconds float64
	Scope               string
}

// bootstrapWorkspace eagerly initializes the LSP client(s) for resolver/cs
// using the given workspace bootstrap options. Ported from the former
// start_lsp MCP tool handler (cmd/agent-lsp/tools_workspace.go) so CLI
// startup and the old tool path behave identically.
func bootstrapWorkspace(ctx context.Context, resolver lsp.ClientResolver, cs *clientState, notifyHub *notify.Hub, b *workspaceBootstrap) error {
	if b == nil || b.Workspace == "" {
		return nil
	}

	// Passive mode: connect to an already-running language server via TCP.
	if b.Connect != "" {
		client, err := lsp.NewPassiveClient(b.Connect)
		if err != nil {
			return fmt.Errorf("passive connect failed: %w", err)
		}
		if err := client.Initialize(ctx, b.Workspace); err != nil {
			_ = client.Shutdown(ctx)
			return fmt.Errorf("passive initialize failed: %w", err)
		}
		cs.set(client)
		if notifyHub != nil {
			wireNotificationsToClient(notifyHub, client)
		}
		return nil
	}

	sm, ok := resolver.(*lsp.ServerManager)
	if !ok {
		return fmt.Errorf("--workspace requires a server manager resolver")
	}

	if b.Language != "" {
		if b.Scope != "" {
			scopePaths := tools.ParseScopePaths(b.Scope)
			if len(scopePaths) > 0 {
				sc, err := lsp.GenerateScopeConfig(b.Workspace, b.Language, scopePaths)
				if err != nil {
					return fmt.Errorf("failed to generate scope config: %w", err)
				}
				defer func() {
					if c := cs.get(); c != nil && sc != nil {
						c.SetScopeConfig(sc)
					}
				}()
			}
		}
		client, err := sm.StartForLanguage(ctx, b.Workspace, b.Language)
		if err != nil {
			return err
		}
		cs.set(client)
		if notifyHub != nil {
			wireNotificationsToClient(notifyHub, client)
		}
		if b.ReadyTimeoutSeconds > 0 {
			client.WaitForWorkspaceReadyTimeout(ctx, time.Duration(b.ReadyTimeoutSeconds)*time.Second)
		}
		return nil
	}

	if err := sm.StartAll(ctx, b.Workspace); err != nil {
		return err
	}
	if c := resolver.DefaultClient(); c != nil {
		cs.set(c)
		if notifyHub != nil {
			wireNotificationsToClient(notifyHub, c)
		}
		if b.ReadyTimeoutSeconds > 0 {
			c.WaitForWorkspaceReadyTimeout(ctx, time.Duration(b.ReadyTimeoutSeconds)*time.Second)
		}
	}
	return nil
}
