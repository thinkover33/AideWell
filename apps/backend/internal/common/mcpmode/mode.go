// Package mcpmode defines the MCP mode values shared by the orchestrator and
// agentctl. Keeping the wire contract here prevents the two process tiers from
// accepting different values.
package mcpmode

const (
	Task               = "task"
	TaskTitlePending   = "task-title-pending"
	Config             = "config"
	External           = "external"
	Office             = "office"
	Automation         = "automation"
	Coordinator        = "coordinator"
	ProjectCoordinator = "project-coordinator"
	ProjectWorker      = "project-worker"
)

var instanceModes = [...]string{
	Task,
	TaskTitlePending,
	Config,
	Office,
	Automation,
	Coordinator,
	ProjectCoordinator,
	ProjectWorker,
}

// InstanceModes returns the modes accepted by the agentctl instance API.
// External is intentionally excluded because it belongs to the backend MCP
// endpoint, not to a live agentctl instance.
func InstanceModes() []string {
	return append([]string(nil), instanceModes[:]...)
}

// IsInstanceMode reports whether mode is valid for the agentctl instance API.
func IsInstanceMode(mode string) bool {
	for _, accepted := range instanceModes {
		if mode == accepted {
			return true
		}
	}
	return false
}

// ProjectMode derives the restricted mode for a persisted project tier.
// An invalid tier or missing project identity must never silently become
// the ordinary task mode during workspace-only restoration.
func ProjectMode(projectID, tier string) (string, bool) {
	if projectID == "" {
		return "", tier == ""
	}
	switch tier {
	case "coordinator":
		return ProjectCoordinator, true
	case "economy", "frontier":
		return ProjectWorker, true
	default:
		return "", false
	}
}
