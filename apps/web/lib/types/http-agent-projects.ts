export type AgentProjectTaskSummary = {
  id: string;
  title: string;
  state: string;
  parent_id?: string;
  archived_at?: string | null;
  updated_at: string;
};

export type AgentProjectDelegationMode = "advisory" | "enforced";

export type AgentProjectWorker = AgentProjectTaskSummary & {
  worker_task_id: string;
  task_state?: string;
  generation: number;
  review_state:
    | "working"
    | "reviewable"
    | "accepted"
    | "archive_pending"
    | "archive_blocked"
    | "archived";
  auto_archive: boolean;
  latest_report_id: string | null;
  latest_report_summary?: string;
  latest_report_artifacts?: string[];
  blocked_reason: string | null;
  allowed_actions: Array<
    "accept" | "request_changes" | "cancel_cleanup" | "retry_cleanup" | "archive"
  >;
  tier: "economy" | "frontier";
  profile_id: string;
  executor_profile_id?: string;
  session_state?: string;
  session_error?: string;
  latest_result?: string;
  repositories?: Array<{
    repository_id: string;
    name: string;
    base_branch: string;
    checkout_branch?: string;
  }>;
  change_requests?: Array<{
    provider: string;
    number: number;
    url: string;
    title?: string;
    state: string;
    draft: boolean;
  }>;
};

export type AgentProjectPreservedArtifact = {
  id: string;
  report_id: string;
  name: string;
  source_path: string;
  size: number;
  sha256: string;
};

export type AgentProjectHistoryItem = {
  preserved_artifacts?: AgentProjectPreservedArtifact[];
  worker_task_id: string;
  generation: number;
  report_id: string;
  summary: string;
  artifacts: string[];
  accepted_at: number;
  archive_state: string;
  history_link: string;
};

export type AgentProject = {
  source_mode?: "repository" | "scratch" | "folder" | "remote_folder";
  remote_folder?: { executor_profile_id: string; identity: { path: string } };
  coordinator_placement?: { executor_profile_id: string; connection_id: string; route_stamp: string };
  folder_path?: string;
  id: string;
  workspace_id: string;
  name: string;
  repository_ids: string[];
  primary_repository_id: string;
  coordinator_profile_id: string;
  economy_profile_id: string;
  frontier_profile_id: string;
  executor_profile_id: string;
  worker_executor_profile_ids?: string[];
  main_task_id: string;
  revision: number;
  delegation_mode: AgentProjectDelegationMode;
  enforced_eligible: boolean;
  ineligible_reason: string | null;
  workers: AgentProjectWorker[];
  history: AgentProjectHistoryItem[];
  archived_at?: string | null;
  created_at: string;
  updated_at: string;
  tasks: AgentProjectTaskSummary[];
};

export type AgentProjectContextEntry = {
  name: string;
  path: string;
  kind: "file" | "directory";
  size?: number;
};

export type AgentProjectContextFile = {
  path: string;
  content: string;
  hash: string;
};

export type AgentProjectMemoryRecord = {
  key: string;
  revision: number;
  kind: "fact" | "decision" | "goal" | "open_question" | "lesson" | "withdrawn";
  title: string;
  content: string;
  source_report_id?: string;
  author: string;
  created_at: number;
};

export type AgentProjectMemoryResult = {
  records: AgentProjectMemoryRecord[];
  accepted_reports: AgentProjectHistoryItem[];
  more_records: boolean;
  more_reports: boolean;
};

export type AgentProjectLaunchDependency = {
  worker_task_id: string;
  required_paths?: string[];
};

export type AgentProjectLaunchIntent = {
  project_id: string;
  request_id: string;
  request: {
    title: string;
    prompt: string;
    tier: "economy" | "frontier";
    executor_profile_id?: string;
    auto_archive?: boolean;
  };
  dependencies: AgentProjectLaunchDependency[];
  manifest: Array<{
    worker_task_id: string;
    generation: number;
    report_id: string;
    summary?: string;
    summary_truncated?: boolean;
    artifacts: AgentProjectPreservedArtifact[];
  }>;
  state: "queued" | "claimed" | "cancelled";
  created_at: number;
  claimed_at: number;
  worker_task_id?: string;
  start_admitted_at?: number;
};

export type AgentProjectLaunchResult = {
  intent?: AgentProjectLaunchIntent;
  intents?: AgentProjectLaunchIntent[];
  next_cursor?: string;
  message?: string;
};

export type AgentProjectLaunchAction =
  | {
      action: "queue";
      request_id: string;
      worker: AgentProjectLaunchIntent["request"];
      dependencies: AgentProjectLaunchDependency[];
    }
  | { action: "dispatch" | "cancel" | "reconcile"; request_id: string };
