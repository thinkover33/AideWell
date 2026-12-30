package projects

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/kandev/kandev/internal/task/models"
	taskservice "github.com/kandev/kandev/internal/task/service"
	"github.com/stretchr/testify/require"
)

func TestOperatorLaunchRoutesAndReconcileLostTaskReceipt(t *testing.T) {
	ctx := context.Background()
	f := newWorkerLifecycleFixture(t)
	p := f.createProject(t, DelegationModeAdvisory)
	other := f.createProject(t, DelegationModeAdvisory)
	parent := f.createWorker(t, p.MainTaskID, CreateWorkerRequest{})
	session := f.addWorkerSession(parent.WorkerTaskID, models.TaskSessionStateWaitingForInput)
	report := f.submitAndReadyReport(t, parent.WorkerTaskID, session.ID, "turn-a", "sub-a", "Accepted evidence", nil)
	_, err := f.service.AcceptWorkerByCoordinator(ctx, p.MainTaskID, WorkerActionRequest{WorkerTaskID: parent.WorkerTaskID, ReportID: report.ReportID, Generation: report.Generation, RequestID: "accept-a"})
	require.NoError(t, err)
	gin.SetMode(gin.TestMode)
	router := gin.New()
	RegisterRoutes(router, f.service)
	route := func(workspace, project string) string {
		return "/api/v1/workspaces/" + workspace + "/agent-projects/" + project + "/launches"
	}
	call := func(method, path string, payload any) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(payload)
		req := httptest.NewRequest(method, path, strings.NewReader(string(raw)))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w
	}
	q := LaunchManagementRequest{Action: "queue", RequestID: "lost", Worker: &CreateWorkerRequest{Tier: models.AgentProjectTierEconomy, Title: "Dependent", Prompt: "Use evidence"}, Dependencies: []LaunchDependency{{WorkerTaskID: parent.WorkerTaskID}}}
	r := call(http.MethodPost, route(p.WorkspaceID, p.ID), q)
	require.Equal(t, http.StatusOK, r.Code, r.Body.String())
	require.Equal(t, http.StatusNotFound, call(http.MethodGet, route("other-workspace", p.ID), nil).Code)
	require.Equal(t, http.StatusNotFound, call(http.MethodPost, route(other.WorkspaceID, other.ID), LaunchManagementRequest{Action: "dispatch", RequestID: "lost"}).Code)
	before := len(f.starter.started)
	_, err = f.service.store.ClaimLaunchIntent(ctx, p.ID, "lost")
	require.NoError(t, err)
	reconcile := LaunchManagementRequest{Action: "reconcile", RequestID: "lost"}
	r = call(http.MethodPost, route(p.WorkspaceID, p.ID), reconcile)
	require.Equal(t, http.StatusOK, r.Code, r.Body.String())
	require.Contains(t, r.Body.String(), "No matching task was found")
	// Simulate the crash window: the task row committed, but no launch receipt.
	created, err := f.tasks.CreateAgentProjectTask(ctx, &taskservice.CreateTaskRequest{WorkspaceID: p.WorkspaceID, AgentProjectID: p.ID, ParentID: p.MainTaskID, AgentProjectTier: models.AgentProjectTierEconomy, AgentProjectProfileID: p.EconomyProfileID, AgentProjectExecutorProfileID: p.ExecutorProfileID, Title: "Dependent", ExternalID: launchExternalID(p.ID, "lost")})
	require.NoError(t, err)
	for range 2 {
		r = call(http.MethodPost, route(p.WorkspaceID, p.ID), reconcile)
		require.Equal(t, http.StatusOK, r.Code, r.Body.String())
		var result LaunchManagementResult
		require.NoError(t, json.Unmarshal(r.Body.Bytes(), &result))
		require.Equal(t, created.Task.ID, result.Intent.WorkerTaskID)
		require.Zero(t, result.Intent.StartAdmittedAt)
		require.Equal(t, before, len(f.starter.started))
	}
	r = call(http.MethodPost, route(p.WorkspaceID, p.ID), LaunchManagementRequest{Action: "dispatch", RequestID: "lost"})
	require.Equal(t, http.StatusOK, r.Code, r.Body.String())
	require.Contains(t, r.Body.String(), "Already claimed")
	require.Equal(t, before, len(f.starter.started))
	r = call(http.MethodGet, route(p.WorkspaceID, p.ID), nil)
	require.Equal(t, http.StatusOK, r.Code, r.Body.String())
	var result LaunchManagementResult
	require.NoError(t, json.Unmarshal(r.Body.Bytes(), &result))
	require.Len(t, result.Intents, 1)
	require.Equal(t, created.Task.ID, result.Intents[0].WorkerTaskID)
	require.Zero(t, result.Intents[0].StartAdmittedAt)
}
