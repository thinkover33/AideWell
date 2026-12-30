package projects

import (
	"context"
	"database/sql"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/kandev/kandev/internal/authz"
)

// An operator route resolves the coordinator from the requested workspace
// and project. No caller-supplied task identity, executor or project bypass.
func (s *Service) ManageLaunchesByOperator(ctx context.Context, workspaceID, projectID string, req LaunchManagementRequest) (*LaunchManagementResult, error) {
	if err := s.requireEnabled(); err != nil {
		return nil, err
	}
	scope := authz.ScopeWorkspaceRead
	if req.Action != "list" {
		scope = authz.ScopeTaskWrite
	}
	if err := s.tasks.AuthorizeWorkspaceScope(ctx, workspaceID, scope); err != nil {
		return nil, err
	}
	project, err := s.store.Get(ctx, workspaceID, projectID)
	if err != nil {
		return nil, err
	}
	return s.ManageLaunchIntents(ctx, project.MainTaskID, req)
}

func (h *Handler) listLaunches(c *gin.Context) {
	result, err := h.service.ManageLaunchesByOperator(c.Request.Context(), c.Param("id"), c.Param("projectID"), LaunchManagementRequest{Action: "list", AfterRequestID: c.Query("cursor")})
	if err != nil {
		h.writeError(c, err)
		return
	}
	c.Header("Cache-Control", "private, no-store")
	c.JSON(http.StatusOK, result)
}

func (h *Handler) manageLaunches(c *gin.Context) {
	var req LaunchManagementRequest
	if err := decodeStrictJSON(c, &req); err != nil {
		h.writeError(c, invalidInputError(err))
		return
	}
	if req.Action == "list" {
		h.writeError(c, ErrInvalidWorkerRequest)
		return
	}
	result, err := h.service.ManageLaunchesByOperator(c.Request.Context(), c.Param("id"), c.Param("projectID"), req)
	if err != nil {
		h.writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

// Reconciliation only locates a task that already owns the reserved identity.
// It does not create, resume, mark a start admitted, or reset a claim. A missing
// row is not proof that an external start did not happen.
func (s *Service) reconcileLaunchIntent(ctx context.Context, project *Project, requestID string) (*LaunchManagementResult, error) {
	intent, err := s.store.GetLaunchIntent(ctx, project.ID, requestID)
	if err != nil {
		return nil, err
	}
	if intent.State != LaunchIntentClaimed {
		return &LaunchManagementResult{Intent: intent, Message: "No claimed launch to reconcile."}, nil
	}
	if intent.WorkerTaskID != "" {
		task, lookupErr := s.tasks.GetTask(ctx, intent.WorkerTaskID)
		if lookupErr != nil || task == nil || task.AgentProjectID != project.ID || task.WorkspaceID != project.WorkspaceID || task.ParentID != project.MainTaskID || taskSSHBinding(task) != requestSSHBinding(intent.Request) || task.ExternalID != launchExternalID(project.ID, requestID) {
			return &LaunchManagementResult{Intent: intent, Message: "Recorded task is unavailable or identity no longer matches. No replacement was created."}, nil
		}
		return &LaunchManagementResult{Intent: intent, Message: "Recorded task found. Inspect its session to determine execution outcome; no start was requested."}, nil
	}
	var taskID string
	err = s.store.db.GetContext(ctx, &taskID, s.store.db.Rebind(`SELECT id FROM tasks WHERE workspace_id=? AND agent_project_id=? AND parent_id=? AND agent_project_tier=? AND external_id=?`),
		project.WorkspaceID, project.ID, project.MainTaskID, intent.Request.Tier, launchExternalID(project.ID, requestID))
	if errors.Is(err, sql.ErrNoRows) {
		return &LaunchManagementResult{Intent: intent, Message: "No matching task was found. The claim remains uncertain; no start was requested."}, nil
	}
	if err != nil {
		return nil, err
	}
	task, err := s.tasks.GetTask(ctx, taskID)
	if err != nil {
		return nil, err
	}
	if task == nil || task.AgentProjectID != project.ID || task.WorkspaceID != project.WorkspaceID || task.ParentID != project.MainTaskID || task.AgentProjectTier != intent.Request.Tier || (intent.Request.ExecutorProfileID != "" && workerPlacement(task) != intent.Request.ExecutorProfileID) || task.ExternalID != launchExternalID(project.ID, requestID) {
		return nil, ErrLaunchRequestConflict
	}
	if err := s.store.recordLaunchTask(ctx, project.ID, requestID, taskID); err != nil {
		// A concurrent reconciler may have recorded the same task.
		current, loadErr := s.store.GetLaunchIntent(ctx, project.ID, requestID)
		if loadErr != nil || current.WorkerTaskID != taskID {
			return nil, err
		}
	}
	intent, err = s.store.GetLaunchIntent(ctx, project.ID, requestID)
	if err != nil {
		return nil, err
	}
	return &LaunchManagementResult{Intent: intent, Message: "Recovered the existing task identity; start outcome is still unknown. No start was requested."}, nil
}
