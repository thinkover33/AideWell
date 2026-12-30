package projects

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jmoiron/sqlx"
)

const (
	LaunchIntentQueued    = "queued"
	LaunchIntentClaimed   = "claimed"
	maxLaunchDependencies = 16
)

var (
	ErrLaunchDependenciesBlocked = errors.New("project launch dependencies are not currently accepted")
	ErrLaunchAlreadyClaimed      = errors.New("project launch already claimed; reconcile before starting again")
	ErrLaunchRequestConflict     = errors.New("project launch request conflicts with existing intent")
)

// LaunchDependency names an existing direct worker. Paths are exact names in
// the accepted report's preserved artifact records, not filesystem lookups.
type LaunchDependency struct {
	WorkerTaskID  string   `json:"worker_task_id"`
	RequiredPaths []string `json:"required_paths,omitempty"`
}

// LaunchEvidence pins the accepted generation, report and exact artifact IDs
// at the instant the launch intent is claimed.
type LaunchEvidence struct {
	WorkerTaskID     string              `json:"worker_task_id"`
	Generation       int64               `json:"generation"`
	Summary          string              `json:"summary"`
	SummaryTruncated bool                `json:"summary_truncated,omitempty"`
	ReportID         string              `json:"report_id"`
	Artifacts        []PreservedArtifact `json:"artifacts"`
}

type LaunchIntent struct {
	ProjectID       string              `json:"project_id"`
	RequestID       string              `json:"request_id"`
	Request         CreateWorkerRequest `json:"request"`
	Dependencies    []LaunchDependency  `json:"dependencies"`
	Manifest        []LaunchEvidence    `json:"manifest"`
	State           string              `json:"state"`
	CreatedAt       int64               `json:"created_at"`
	ClaimedAt       int64               `json:"claimed_at"`
	WorkerTaskID    string              `json:"worker_task_id,omitempty"`
	StartAdmittedAt int64               `json:"start_admitted_at,omitempty"`
}

type launchIntentRow struct {
	ProjectID        string `db:"project_id"`
	RequestID        string `db:"request_id"`
	RequestJSON      string `db:"request_json"`
	DependenciesJSON string `db:"dependencies_json"`
	ManifestJSON     string `db:"manifest_json"`
	State            string `db:"state"`
	CreatedAt        int64  `db:"created_at"`
	ClaimedAt        int64  `db:"claimed_at"`
	WorkerTaskID     string `db:"worker_task_id"`
	StartAdmittedAt  int64  `db:"start_admitted_at"`
}

const launchIntentSelect = `SELECT project_id, request_id, request_json,
    dependencies_json, manifest_json, state, created_at, claimed_at, worker_task_id, start_admitted_at
    FROM project_launch_intents`

func decodeLaunchIntent(row launchIntentRow) (*LaunchIntent, error) {
	intent := &LaunchIntent{ProjectID: row.ProjectID, RequestID: row.RequestID,
		State: row.State, CreatedAt: row.CreatedAt, ClaimedAt: row.ClaimedAt, WorkerTaskID: row.WorkerTaskID, StartAdmittedAt: row.StartAdmittedAt}
	if err := json.Unmarshal([]byte(row.RequestJSON), &intent.Request); err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(row.DependenciesJSON), &intent.Dependencies); err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(row.ManifestJSON), &intent.Manifest); err != nil {
		return nil, err
	}
	return intent, nil
}

func canonicalLaunchDependencies(deps []LaunchDependency) ([]LaunchDependency, error) {
	if len(deps) == 0 || len(deps) > maxLaunchDependencies {
		return nil, fmt.Errorf("%w: expected 1-%d dependencies", ErrInvalidWorkerRequest, maxLaunchDependencies)
	}
	result := make([]LaunchDependency, 0, len(deps))
	seen := map[string]bool{}
	for _, dep := range deps {
		if dep.WorkerTaskID == "" || strings.TrimSpace(dep.WorkerTaskID) != dep.WorkerTaskID || seen[dep.WorkerTaskID] {
			return nil, fmt.Errorf("%w: duplicate or invalid dependency", ErrInvalidWorkerRequest)
		}
		seen[dep.WorkerTaskID] = true
		if len(dep.RequiredPaths) > maxPreservedArtifacts {
			return nil, ErrInvalidWorkerRequest
		}
		paths := slices.Clone(dep.RequiredPaths)
		for _, path := range paths {
			if path == "" || strings.TrimSpace(path) != path || len(path) > 4096 {
				return nil, ErrInvalidWorkerRequest
			}
		}
		slices.Sort(paths)
		paths = slices.Compact(paths)
		if len(paths) == 0 {
			paths = nil
		}
		result = append(result, LaunchDependency{WorkerTaskID: dep.WorkerTaskID, RequiredPaths: paths})
	}
	// Deterministic parent row lock order also prevents overlapping claims
	// from deadlocking each other on PostgreSQL.
	slices.SortFunc(result, func(a, b LaunchDependency) int { return strings.Compare(a.WorkerTaskID, b.WorkerTaskID) })
	return result, nil
}

// QueueLaunchIntent persists a logical request before any executor side effect.
// Only existing project workers can be prerequisites; the new worker does not
// yet exist, so this initial model cannot introduce dependency cycles.
// Authorization and full profile/source admission belong to the service caller.
func (s *Store) QueueLaunchIntent(ctx context.Context, projectID, requestID string, request CreateWorkerRequest, dependencies []LaunchDependency) (*LaunchIntent, error) {
	if projectID == "" || requestID == "" || len(requestID) > 128 || strings.TrimSpace(requestID) != requestID {
		return nil, ErrInvalidWorkerRequest
	}
	deps, err := canonicalLaunchDependencies(dependencies)
	if err != nil {
		return nil, err
	}
	reqJSON, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}
	depsJSON, err := json.Marshal(deps)
	if err != nil {
		return nil, err
	}
	var row launchIntentRow
	err = s.withTx(ctx, func(tx *sqlx.Tx) error {
		// Take the write lock on SQLite before reading; on PostgreSQL the
		// unique key serializes concurrent identical submissions.
		inserted, err := tx.ExecContext(ctx, s.db.Rebind(`INSERT INTO project_launch_intents
            (project_id,request_id,request_json,dependencies_json,created_at)
            SELECT id,?,?,?,? FROM agent_projects WHERE id=? AND archived_at IS NULL
            ON CONFLICT(project_id,request_id) DO NOTHING`), requestID, string(reqJSON), string(depsJSON), nowMillis(), projectID)
		if err != nil {
			return err
		}
		err = tx.GetContext(ctx, &row, s.db.Rebind(launchIntentSelect+` WHERE project_id=? AND request_id=?`), projectID, requestID)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if row.RequestJSON != string(reqJSON) || row.DependenciesJSON != string(depsJSON) {
			return ErrLaunchRequestConflict
		}
		// Replays of a durable request must remain readable even after a
		// parent is deleted; new requests cannot reference foreign workers.
		affected, err := inserted.RowsAffected()
		if err != nil {
			return err
		}
		if affected == 0 {
			return nil
		}
		for _, dep := range deps {
			if err := s.validateLaunchParent(ctx, tx, projectID, dep.WorkerTaskID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return decodeLaunchIntent(row)
}

func (s *Store) validateLaunchParent(ctx context.Context, tx *sqlx.Tx, projectID, workerID string) error {
	var count int
	err := tx.GetContext(ctx, &count, s.db.Rebind(`SELECT COUNT(*) FROM tasks t
        JOIN agent_projects p ON p.id=t.agent_project_id AND p.main_task_id=t.parent_id AND p.workspace_id=t.workspace_id
        JOIN project_worker_reviews r ON r.worker_task_id=t.id AND r.project_id=p.id
        WHERE p.id=? AND t.id=? AND p.archived_at IS NULL
        AND t.agent_project_tier IN ('economy','frontier')`), projectID, workerID)
	if err != nil {
		return err
	}
	if count != 1 {
		return ErrWorkerNotFound
	}
	return nil
}

// GetLaunchIntent is project scoped. A claimed record is NOT proof that an
// executor started. It is retained for explicit recovery, never auto-replayed.
func (s *Store) GetLaunchIntent(ctx context.Context, projectID, requestID string) (*LaunchIntent, error) {
	var row launchIntentRow
	err := s.db.GetContext(ctx, &row, s.db.Rebind(launchIntentSelect+` WHERE project_id=? AND request_id=?`), projectID, requestID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return decodeLaunchIntent(row)
}

// ClaimLaunchIntent rechecks every prerequisite under the same transaction
// that records a one-time claim. A blocked attempt rolls back to queued.
// The manifest is immutable after claim even if a parent later advances.
func (s *Store) ClaimLaunchIntent(ctx context.Context, projectID, requestID string) (*LaunchIntent, error) {
	var result *LaunchIntent
	err := s.withTx(ctx, func(tx *sqlx.Tx) error {
		claimedAt := nowMillis()
		res, err := tx.ExecContext(ctx, s.db.Rebind(`UPDATE project_launch_intents
            SET state=?, claimed_at=? WHERE project_id=? AND request_id=? AND state=?
            AND EXISTS (SELECT 1 FROM agent_projects WHERE id=? AND archived_at IS NULL)`),
			LaunchIntentClaimed, claimedAt, projectID, requestID, LaunchIntentQueued, projectID)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n != 1 {
			var state string
			err := tx.GetContext(ctx, &state, s.db.Rebind(`SELECT state FROM project_launch_intents WHERE project_id=? AND request_id=?`), projectID, requestID)
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			if err != nil {
				return err
			}
			if state == LaunchIntentClaimed {
				return ErrLaunchAlreadyClaimed
			}
			return ErrLaunchDependenciesBlocked
		}
		var row launchIntentRow
		if err := tx.GetContext(ctx, &row, s.db.Rebind(launchIntentSelect+` WHERE project_id=? AND request_id=?`), projectID, requestID); err != nil {
			return err
		}
		intent, err := decodeLaunchIntent(row)
		if err != nil {
			return err
		}
		deps, err := canonicalLaunchDependencies(intent.Dependencies)
		if err != nil {
			return err
		}
		manifest := make([]LaunchEvidence, 0, len(deps))
		for _, dep := range deps {
			evidence, err := s.currentLaunchEvidence(ctx, tx, projectID, dep)
			if err != nil {
				return err
			}
			manifest = append(manifest, evidence)
		}
		raw, err := json.Marshal(manifest)
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, s.db.Rebind(`UPDATE project_launch_intents SET manifest_json=? WHERE project_id=? AND request_id=?`), string(raw), projectID, requestID); err != nil {
			return err
		}
		intent.Manifest = manifest
		result = intent
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *Store) currentLaunchEvidence(ctx context.Context, tx *sqlx.Tx, projectID string, dep LaunchDependency) (LaunchEvidence, error) {
	var evidence LaunchEvidence
	// AcceptReport and AdvanceWorkerGeneration both lock this same review
	// row. Previous accepted history alone must never open the gate.
	review, err := s.lockReviewRow(ctx, tx, dep.WorkerTaskID)
	if errors.Is(err, ErrWorkerNotFound) {
		return evidence, ErrLaunchDependenciesBlocked
	}
	if err != nil {
		return evidence, err
	}
	if review.ProjectID != projectID || review.LatestReportID == "" {
		return evidence, ErrLaunchDependenciesBlocked
	}
	if err := s.validateLaunchParent(ctx, tx, projectID, dep.WorkerTaskID); err != nil {
		if errors.Is(err, ErrWorkerNotFound) {
			return evidence, ErrLaunchDependenciesBlocked
		}
		return evidence, err
	}
	var summary string
	err = tx.GetContext(ctx, &summary, s.db.Rebind(`SELECT summary FROM project_worker_handoffs
        WHERE project_id=? AND worker_task_id=? AND generation=? AND report_id=?`),
		projectID, dep.WorkerTaskID, review.Generation, review.LatestReportID)
	if errors.Is(err, sql.ErrNoRows) {
		return evidence, ErrLaunchDependenciesBlocked
	}
	if err != nil {
		return evidence, err
	}
	runes := []rune(summary)
	truncated := len(runes) > 2048
	if truncated {
		summary = string(runes[:2048])
	}
	evidence = LaunchEvidence{WorkerTaskID: dep.WorkerTaskID, Generation: review.Generation, ReportID: review.LatestReportID, Summary: summary, SummaryTruncated: truncated, Artifacts: []PreservedArtifact{}}
	for _, path := range dep.RequiredPaths {
		var artifact PreservedArtifact
		err := tx.GetContext(ctx, &artifact, s.db.Rebind(`SELECT id,report_id,name,source_path,size_bytes,sha256
            FROM project_preserved_artifacts WHERE project_id=? AND report_id=? AND source_path=?`), projectID, evidence.ReportID, path)
		if errors.Is(err, sql.ErrNoRows) {
			return LaunchEvidence{}, ErrLaunchDependenciesBlocked
		}
		if err != nil {
			return LaunchEvidence{}, err
		}
		evidence.Artifacts = append(evidence.Artifacts, artifact)
	}
	return evidence, nil
}
