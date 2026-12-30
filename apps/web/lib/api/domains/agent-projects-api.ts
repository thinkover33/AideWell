import { fetchBlob, fetchJson, type ApiRequestOptions } from "../client";
import type {
  AgentProject,
  AgentProjectContextEntry,
  AgentProjectContextFile,
  AgentProjectHistoryItem,
  AgentProjectMemoryResult,
  AgentProjectLaunchAction,
  AgentProjectLaunchResult,
  AgentProjectWorker,
} from "@/lib/types/http-agent-projects";

export type CreateAgentProjectPayload = {
  sourceMode?: "scratch" | "repository" | "folder" | "remote_folder";
  remoteFolderPath?: string;
  remoteFolderExecutorProfileId?: string;
  coordinatorExecutorProfileId?: string;
  folderPath?: string;
  name: string;
  repositoryIds: string[];
  primaryRepositoryId: string;
  coordinatorProfileId: string;
  economyProfileId: string;
  frontierProfileId: string;
  requestKey: string;
  workerExecutorProfileIds?: string[];
  delegationMode?: "advisory" | "enforced";
};

export type UpdateAgentProjectPayload = {
  revision: number;
  applyWorkspaceDefaultExecutor?: boolean;
  name?: string;
  repositoryIds?: string[];
  primaryRepositoryId?: string;
  coordinatorProfileId?: string;
  economyProfileId?: string;
  frontierProfileId?: string;
  workerExecutorProfileIds?: string[];
  delegationMode?: "advisory" | "enforced";
};

export type CreateAgentProjectWorkerPayload = {
  title: string;
  prompt: string;
  tier: "economy" | "frontier";
  executorProfileId?: string;
  repositories?: Array<{ repositoryId: string; baseBranch?: string }>;
  autoArchive: boolean;
};

export type AgentProjectWorkerActionPayload = {
  reportId: string;
  generation: number;
  requestId: string;
  message?: string;
  preserveLocalArtifacts?: boolean;
};

function projectCollectionPath(workspaceId: string): string {
  return `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/agent-projects`;
}

function projectPath(workspaceId: string, projectId: string): string {
  return `${projectCollectionPath(workspaceId)}/${encodeURIComponent(projectId)}`;
}

export async function listAgentProjects(
  workspaceId: string,
  archived = false,
  options?: ApiRequestOptions,
): Promise<{ projects: AgentProject[] }> {
  const query = archived ? "?archived=true" : "";
  return fetchJson<{ projects: AgentProject[] }>(
    `${projectCollectionPath(workspaceId)}${query}`,
    options,
  );
}

export async function openAgentProject(workspaceId: string, projectId: string) {
  return fetchJson<{ opened: boolean }>(`${projectPath(workspaceId, projectId)}/open`, {
    init: { method: "POST" },
  });
}

export async function getAgentProject(
  workspaceId: string,
  projectId: string,
  options?: ApiRequestOptions,
): Promise<AgentProject> {
  return fetchJson<AgentProject>(projectPath(workspaceId, projectId), options);
}

export async function createAgentProject(
  workspaceId: string,
  payload: CreateAgentProjectPayload,
  options?: ApiRequestOptions,
): Promise<AgentProject> {
  return fetchJson<AgentProject>(projectCollectionPath(workspaceId), {
    ...options,
    init: {
      method: "POST",
      body: JSON.stringify({
        name: payload.name,
        source_mode: payload.sourceMode,
        folder_path: payload.folderPath,
        remote_folder_path: payload.remoteFolderPath,
        remote_folder_executor_profile_id: payload.remoteFolderExecutorProfileId,
        coordinator_executor_profile_id: payload.coordinatorExecutorProfileId,
        repository_ids: payload.repositoryIds,
        primary_repository_id: payload.primaryRepositoryId,
        coordinator_profile_id: payload.coordinatorProfileId,
        economy_profile_id: payload.economyProfileId,
        frontier_profile_id: payload.frontierProfileId,
        request_key: payload.requestKey,
        delegation_mode: payload.delegationMode,
        worker_executor_profile_ids: payload.workerExecutorProfileIds,
      }),
      ...(options?.init ?? {}),
    },
  });
}

export async function updateAgentProject(
  workspaceId: string,
  projectId: string,
  payload: UpdateAgentProjectPayload,
  options?: ApiRequestOptions,
): Promise<AgentProject> {
  const body: Record<string, string | number | string[] | boolean> = {
    revision: payload.revision,
  };
  if (payload.applyWorkspaceDefaultExecutor) body.apply_workspace_default_executor = true;
  if (payload.name !== undefined) body.name = payload.name;
  if (payload.repositoryIds !== undefined) body.repository_ids = payload.repositoryIds;
  if (payload.primaryRepositoryId !== undefined) {
    body.primary_repository_id = payload.primaryRepositoryId;
  }
  if (payload.coordinatorProfileId !== undefined) {
    body.coordinator_profile_id = payload.coordinatorProfileId;
  }
  if (payload.economyProfileId !== undefined) body.economy_profile_id = payload.economyProfileId;
  if (payload.frontierProfileId !== undefined) {
    body.frontier_profile_id = payload.frontierProfileId;
  }
  if (payload.workerExecutorProfileIds !== undefined) body.worker_executor_profile_ids = payload.workerExecutorProfileIds;
  if (payload.delegationMode !== undefined) body.delegation_mode = payload.delegationMode;
  return fetchJson<AgentProject>(projectPath(workspaceId, projectId), {
    ...options,
    init: { method: "PATCH", body: JSON.stringify(body), ...(options?.init ?? {}) },
  });
}

export async function createAgentProjectWorker(
  workspaceId: string,
  projectId: string,
  payload: CreateAgentProjectWorkerPayload,
  options?: ApiRequestOptions,
): Promise<AgentProjectWorker> {
  return fetchJson<AgentProjectWorker>(`${projectPath(workspaceId, projectId)}/workers`, {
    ...options,
    init: {
      method: "POST",
      body: JSON.stringify({
        title: payload.title,
        prompt: payload.prompt,
        tier: payload.tier,
        executor_profile_id: payload.executorProfileId,
        repositories: payload.repositories?.map((repository) => ({
          repository_id: repository.repositoryId,
          base_branch: repository.baseBranch,
        })),
        auto_archive: payload.autoArchive,
      }),
      ...(options?.init ?? {}),
    },
  });
}

export async function listAgentProjectHistory(
  workspaceId: string,
  projectId: string,
  cursor?: string,
  options?: ApiRequestOptions,
): Promise<{ items: AgentProjectHistoryItem[]; next_cursor: string }> {
  const query = new URLSearchParams();
  if (cursor) query.set("cursor", cursor);
  const suffix = query.size ? `?${query.toString()}` : "";
  return fetchJson<{ items: AgentProjectHistoryItem[]; next_cursor: string }>(
    `${projectPath(workspaceId, projectId)}/history${suffix}`,
    options,
  );
}

type WorkerActionName = "accept" | "request-changes" | "cancel-cleanup" | "retry-cleanup";

async function applyAgentProjectWorkerAction(input: {
  workspaceId: string;
  projectId: string;
  workerTaskId: string;
  action: WorkerActionName;
  payload: AgentProjectWorkerActionPayload;
  options?: ApiRequestOptions;
}): Promise<AgentProjectWorker> {
  const { workspaceId, projectId, workerTaskId, action, payload, options } = input;
  return fetchJson<AgentProjectWorker>(
    `${projectPath(workspaceId, projectId)}/workers/${encodeURIComponent(workerTaskId)}/${action}`,
    {
      ...options,
      init: {
        method: "POST",
        body: JSON.stringify({
          report_id: payload.reportId,
          generation: payload.generation,
          request_id: payload.requestId,
          message: payload.message,
          preserve_local_artifacts: payload.preserveLocalArtifacts,
        }),
        ...(options?.init ?? {}),
      },
    },
  );
}

export const acceptAgentProjectWorker = (
  workspaceId: string,
  projectId: string,
  workerTaskId: string,
  payload: AgentProjectWorkerActionPayload,
  options?: ApiRequestOptions,
) =>
  applyAgentProjectWorkerAction({
    workspaceId,
    projectId,
    workerTaskId,
    action: "accept",
    payload,
    options,
  });

export const requestAgentProjectWorkerChanges = (
  workspaceId: string,
  projectId: string,
  workerTaskId: string,
  payload: AgentProjectWorkerActionPayload & { message: string },
  options?: ApiRequestOptions,
) =>
  applyAgentProjectWorkerAction({
    workspaceId,
    projectId,
    workerTaskId,
    action: "request-changes",
    payload,
    options,
  });

export const cancelAgentProjectWorkerCleanup = (
  workspaceId: string,
  projectId: string,
  workerTaskId: string,
  payload: AgentProjectWorkerActionPayload,
  options?: ApiRequestOptions,
) =>
  applyAgentProjectWorkerAction({
    workspaceId,
    projectId,
    workerTaskId,
    action: "cancel-cleanup",
    payload,
    options,
  });

export const retryAgentProjectWorkerCleanup = (
  workspaceId: string,
  projectId: string,
  workerTaskId: string,
  payload: AgentProjectWorkerActionPayload,
  options?: ApiRequestOptions,
) =>
  applyAgentProjectWorkerAction({
    workspaceId,
    projectId,
    workerTaskId,
    action: "retry-cleanup",
    payload,
    options,
  });

export async function archiveAgentProject(
  workspaceId: string,
  projectId: string,
  options?: ApiRequestOptions,
): Promise<AgentProject> {
  return fetchJson<AgentProject>(`${projectPath(workspaceId, projectId)}/archive`, {
    ...options,
    init: { method: "POST", ...(options?.init ?? {}) },
  });
}

export async function restoreAgentProject(
  workspaceId: string,
  projectId: string,
  options?: ApiRequestOptions,
): Promise<AgentProject> {
  return fetchJson<AgentProject>(`${projectPath(workspaceId, projectId)}/restore`, {
    ...options,
    init: { method: "POST", ...(options?.init ?? {}) },
  });
}

export async function deleteAgentProject(
  workspaceId: string,
  projectId: string,
  deleteContext: boolean,
  discardWorktreeChanges = false,
  options?: ApiRequestOptions,
): Promise<void> {
  const query = new URLSearchParams();
  if (deleteContext) query.set("delete_context", "true");
  if (discardWorktreeChanges) query.set("discard_worktree_changes", "true");
  const suffix = query.size ? `?${query.toString()}` : "";
  return fetchJson<void>(`${projectPath(workspaceId, projectId)}${suffix}`, {
    ...options,
    init: { method: "DELETE", ...(options?.init ?? {}) },
  });
}

function contextPath(workspaceId: string, projectId: string, endpoint: string): string {
  return `${projectPath(workspaceId, projectId)}/context/${endpoint}`;
}

export async function listAgentProjectContext(
  workspaceId: string,
  projectId: string,
  path = "",
  options?: ApiRequestOptions,
): Promise<{ entries: AgentProjectContextEntry[] }> {
  const query = new URLSearchParams();
  if (path) query.set("path", path);
  const suffix = query.size ? `?${query.toString()}` : "";
  return fetchJson<{ entries: AgentProjectContextEntry[] }>(
    `${contextPath(workspaceId, projectId, "tree")}${suffix}`,
    options,
  );
}

export async function readAgentProjectContextFile(
  workspaceId: string,
  projectId: string,
  path: string,
  options?: ApiRequestOptions,
): Promise<AgentProjectContextFile> {
  const query = new URLSearchParams({ path });
  return fetchJson<AgentProjectContextFile>(
    `${contextPath(workspaceId, projectId, "content")}?${query.toString()}`,
    options,
  );
}

export async function writeAgentProjectContextFile(
  workspaceId: string,
  projectId: string,
  payload: { path: string; content: string; expectedHash: string },
  options?: ApiRequestOptions,
): Promise<{ path: string; hash: string }> {
  return fetchJson<{ path: string; hash: string }>(contextPath(workspaceId, projectId, "content"), {
    ...options,
    init: {
      method: "PUT",
      body: JSON.stringify({
        path: payload.path,
        content: payload.content,
        expected_hash: payload.expectedHash,
      }),
      ...(options?.init ?? {}),
    },
  });
}

export async function searchAgentProjectMemory(
  workspaceId: string,
  projectId: string,
  query: { q?: string; key?: string; before_revision?: number },
  options?: ApiRequestOptions,
): Promise<AgentProjectMemoryResult> {
  const params = new URLSearchParams();
  if (query.q) params.set("q", query.q);
  if (query.key) params.set("key", query.key);
  if (query.before_revision) params.set("before_revision", String(query.before_revision));
  return fetchJson<AgentProjectMemoryResult>(
    `${projectPath(workspaceId, projectId)}/memory?${params.toString()}`,
    options,
  );
}

export async function downloadPreservedProjectArtifact(
  workspaceId: string,
  projectId: string,
  artifactId: string,
): Promise<Blob> {
  return fetchBlob(
    `${projectPath(workspaceId, projectId)}/artifacts/${encodeURIComponent(artifactId)}`,
    { cache: "no-store" },
  );
}

export function listAgentProjectLaunches(
  workspaceId: string,
  projectId: string,
  cursor?: string,
  options?: ApiRequestOptions,
) {
  const suffix = cursor ? `?cursor=${encodeURIComponent(cursor)}` : "";
  return fetchJson<AgentProjectLaunchResult>(
    `${projectPath(workspaceId, projectId)}/launches${suffix}`,
    options,
  );
}

export function manageAgentProjectLaunch(
  workspaceId: string,
  projectId: string,
  payload: AgentProjectLaunchAction,
) {
  return fetchJson<AgentProjectLaunchResult>(`${projectPath(workspaceId, projectId)}/launches`, {
    init: { method: "POST", body: JSON.stringify(payload) },
  });
}
