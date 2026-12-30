package acp

import acp "github.com/coder/acp-go-sdk"

// Only use the native append extension after the provider advertises it.
// Preserve provider defaults; the existing kickoff guidance covers older ACP
// agents and other transports, without injecting an unknown wire field.
func (a *Adapter) projectRoleSystemPrompt(capabilities acp.AgentCapabilities) *acp.SystemPrompt {
	if a.cfg == nil || a.cfg.ProjectRoleInstructions == "" || capabilities.SessionCapabilities.SystemPrompt == nil {
		return nil
	}
	return &acp.SystemPrompt{
		Mode:    acp.SystemPromptModeAppend,
		Content: []acp.ContentBlock{acp.TextBlock(a.cfg.ProjectRoleInstructions)},
	}
}
