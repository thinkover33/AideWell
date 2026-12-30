import { spawn, execFileSync } from "node:child_process";
import { createServer, connect } from "node:net";
import fs from "node:fs/promises";
import os from "node:os";
import path from "node:path";
import { randomUUID } from "node:crypto";
import { test, expect } from "../../fixtures/test-base";
import { createTestedSSHRoute, sshBinding } from "../../helpers/ssh-managed-fixture";
import type { SSHServerHandle } from "../../helpers/ssh";
import { waitForLatestSessionDone } from "../../helpers/session";
import { SessionPage } from "../../pages/session-page";
import { setupAgentProjectFixture, type AgentProjectFixture } from "./agent-projects-fixture";
import { readLifecycleProject } from "./agent-project-lifecycle-helpers";
import type { AgentProject } from "../../../lib/types/http-agent-projects";

// Linux-only real OpenSSH fixture, with no Docker dependency, private loopback
// endpoint and disposable user HOME. The backend and sshd are separate child
// processes in the same test network namespace.
async function loopbackSSH(root: string, mock: string) {
  const home = path.join(root, "remote-home");
  await fs.mkdir(home, { recursive: true, mode: 0o700 });
  const bin = path.join(home, "bin");
  await fs.mkdir(bin, { recursive: true });
  await fs.copyFile(mock, path.join(bin, "mock-agent"));
  await fs.chmod(path.join(bin, "mock-agent"), 0o700);
  await fs.writeFile(path.join(home, ".bash_profile"), `export PATH="${bin}:$PATH"\n`);
  const hostKey = path.join(root, "host-key");
  const identityFile = path.join(root, "client-key");
  for (const key of [hostKey, identityFile]) execFileSync("ssh-keygen", ["-q", "-t", "ed25519", "-N", "", "-f", key]);
  const probe = createServer();
  await new Promise<void>((resolve) => probe.listen(0, "127.0.0.1", resolve));
  const address = probe.address();
  if (!address || typeof address === "string") throw new Error("no loopback port");
  const port = address.port;
  await new Promise<void>((resolve, reject) => probe.close((err) => err ? reject(err) : resolve()));
  const user = os.userInfo().username;
  const conf = path.join(root, "sshd_config");
  await fs.writeFile(conf, [
    `Port ${port}`, "ListenAddress 127.0.0.1", `HostKey ${hostKey}`,
    `PidFile ${path.join(root, "sshd.pid")}`, `AuthorizedKeysFile ${identityFile}.pub`,
    "PasswordAuthentication no", "KbdInteractiveAuthentication no", "PermitRootLogin no",
    "PubkeyAuthentication yes", `AllowUsers ${user}`, "AllowTcpForwarding yes",
    "GatewayPorts no", "PermitUserEnvironment no", "StrictModes no", "UsePAM no",
    "Subsystem sftp internal-sftp", `SetEnv HOME=${home}`, "",
  ].join("\n"), { mode: 0o600 });
  const server = spawn("/usr/sbin/sshd", ["-D", "-e", "-f", conf], { stdio: ["ignore", "ignore", "pipe"] });
  let stderr = "";
  server.stderr.on("data", (data) => { stderr += data.toString(); });
  const exit = new Promise<void>((resolve) => server.once("exit", () => resolve()));
  try {
    await expect.poll(async () => {
      if (server.exitCode !== null) throw new Error(`sshd exited: ${stderr}`);
      return new Promise<boolean>((resolve) => {
        const c = connect({ host: "127.0.0.1", port });
        c.once("connect", () => { c.destroy(); resolve(true); });
        c.once("error", () => { c.destroy(); resolve(false); });
      });
    }, { timeout: 10_000 }).toBe(true);
  } catch (error) {
    server.kill();
    await exit;
    throw error;
  }
  const target: SSHServerHandle = {
    containerId: "", containerName: "loopback-only", host: "127.0.0.1", port,
    user, identityFile, publicKeyFile: identityFile + ".pub", hostFingerprint: "", workDir: root,
  };
  return { target, home, close: async () => { server.kill(); await exit; } };
}

for (const sourceMode of ["scratch", "remote_folder"] as const) {
 test(`local project coordinator dispatches a pinned SSH ${sourceMode} worker that reads project memory and reports`, async ({
  testPage, apiClient, backend, seedData,
}) => {
  const helper = process.env.AIDEWELL_E2E_SSH_HELPER;
  const mock = process.env.AIDEWELL_E2E_SSH_MOCK_AGENT;
  test.skip(process.platform !== "linux" || !helper || !mock, "opt-in real loopback SSH fixture");
  test.setTimeout(240_000);
  const root = await fs.mkdtemp(path.join(backend.tmpDir, "aidewell-project-ssh-"));
  const ssh = await loopbackSSH(root, mock!);
  let fixture: AgentProjectFixture | undefined;
  let projectId = "";
  let executorId = "";
  let releaseEnv: (() => Promise<void>) | undefined;
  try {
    fixture = await setupAgentProjectFixture(apiClient, backend, seedData, `project-ssh-${Date.now()}`);
    releaseEnv = await backend.useEnv({ KANDEV_AGENTCTL_LINUX_AMD64_BINARY: helper! });
    const route = await createTestedSSHRoute(backend.baseUrl, "AideWell loopback", ssh.target);
    const executor = await apiClient.createSSHExecutor("AideWell loopback", sshBinding(route));
    executorId = executor.id;
    const sourcePath = path.join(ssh.home, "科研 live source");
    if (sourceMode === "remote_folder") {
      await fs.mkdir(sourcePath); await fs.writeFile(path.join(sourcePath,"original.txt"),"original research");
    }
    const remote = await apiClient.createExecutorProfile(executor.id, { name: "SSH Worker", config: {}, env_vars: [],
      ...(sourceMode === "remote_folder" ? {prepare_script:"cd {{workspace.path}}; printf linked > source/worker-result.txt"} : {}), });
    let project: AgentProject;
    if (sourceMode === "remote_folder") {
      const name = `Remote research ${Date.now()}`;
      await testPage.setViewportSize({width:1280,height:900}); await testPage.goto("/");
      await testPage.getByTestId("agent-project-create-open").click();
      const form=testPage.getByTestId("agent-project-form-desktop");
      await form.getByTestId("agent-project-source-mode").selectOption(sourceMode);
      await form.getByTestId("agent-project-remote-folder-executor").selectOption(remote.id);
      await form.getByTestId("agent-project-remote-folder-path").fill(sourcePath);
      await form.getByTestId("agent-project-name").fill(name);
      await form.getByRole("combobox",{name:"Coordinator profile"}).selectOption(fixture.profileId);
      await form.getByTestId("agent-project-initial-prompt").fill("Initialize local coordinator.");
      await expect(form.getByTestId("agent-project-submit")).toBeEnabled();
      await form.getByTestId("agent-project-submit").click();
      await expect.poll(async ()=>{
        const response=await apiClient.rawRequest("GET",`/api/v1/workspaces/${seedData.workspaceId}/agent-projects`);
        projectId=((await response.json()).projects as AgentProject[]).find(p=>p.name===name)?.id??"";
        return projectId;
      },{timeout:60_000}).not.toBe("");
      project=await readLifecycleProject(apiClient,seedData.workspaceId,projectId);
      expect(project.remote_folder?.identity.path).toBe(sourcePath);
      expect(project.folder_path).toBeFalsy();
    } else {
      const response = await apiClient.rawRequest("POST", `/api/v1/workspaces/${seedData.workspaceId}/agent-projects`, {
        name: "Remote research scratch", source_mode: sourceMode, repository_ids: [], primary_repository_id: "",
        coordinator_profile_id: fixture.profileId, economy_profile_id: fixture.profileId, frontier_profile_id: fixture.profileId,
        worker_executor_profile_ids: [remote.id], request_key: randomUUID(), delegation_mode: "advisory",
      });
      if (!response.ok) throw new Error(`project create failed: ${response.status} ${await response.text()}`);
      project = await response.json() as AgentProject;
      projectId = project.id;
      await apiClient.launchSession({ task_id: project.main_task_id, agent_profile_id: fixture.profileId, prompt: "Initialize local coordinator.", auto_start: true }, 60_000);
    }
    expect(project.executor_profile_id).not.toBe(remote.id);
    expect(project.worker_executor_profile_ids).toEqual([remote.id]);
    await waitForLatestSessionDone(apiClient, project.main_task_id, 1, "local coordinator starts", 90_000);
    const memory = { key: "fixture", expected_revision: 0, kind: "decision", title: "Fixture", content: "远端记忆 sentinel" };
    const saved = await apiClient.rawRequest("POST", `/api/v1/workspaces/${seedData.workspaceId}/agent-projects/${project.id}/memory`, memory);
    expect(saved.ok, await saved.text()).toBeTruthy();
    const coordinator = new SessionPage(testPage);
    await testPage.goto(`/t/${project.main_task_id}`);
    await coordinator.waitForLoad();
    const workerArgs = { tier: "economy", ...(sourceMode === "scratch" ? {executor_profile_id: remote.id} : {}), title: "SSH worker", prompt: [
      'e2e:mcp:kandev:search_agent_project_memory_kandev({"query":"远端记忆"})',
      'e2e:mcp:kandev:read_agent_project_notes_kandev({})',
      'e2e:mcp:kandev:report_agent_project_worker_kandev({"submission_id":"ssh-fixture","summary":"remote work complete","artifacts":[]})',
    ].join("\n") };
    await coordinator.sendMessageViaButton(`e2e:mcp:kandev:create_agent_project_worker_kandev(${JSON.stringify(workerArgs)})`);
    await expect.poll(async () => {
      const view = await readLifecycleProject(apiClient, seedData.workspaceId, project.id);
      return view.workers.find((w) => w.title === workerArgs.title)?.review_state;
    }, { timeout: 120_000 }).toBe("reviewable");
    const worker = (await readLifecycleProject(apiClient, seedData.workspaceId, project.id)).workers.find((w) => w.title === workerArgs.title)!;
    expect(worker.executor_profile_id).toBe(remote.id);
    const env = await apiClient.getTaskEnvironment(worker.worker_task_id);
    expect(env?.executor_type).toBe("ssh");
    const row = (await apiClient.listSSHSessions(executor.id)).find((s) => s.task_id === worker.worker_task_id);
    const cwd = row?.remote_task_dir;
    expect(cwd).toBe(path.join(ssh.home, ".kandev", "tasks", `aidewell-project-${worker.worker_task_id}`));
    expect(await fs.readFile(path.join(cwd!, ".aidewell-project-owner"), "utf8")).toContain(worker.worker_task_id);
    await expect(fs.stat(path.join(cwd!, "context"))).rejects.toThrow();
    if(sourceMode === "remote_folder") {
      expect(await fs.readlink(path.join(cwd!,"source"))).toBe(sourcePath);
      expect(await fs.readFile(path.join(sourcePath,"worker-result.txt"),"utf8")).toBe("linked");
    }
    const sessions = (await apiClient.listTaskSessions(worker.worker_task_id)).sessions;
    await expect.poll(async () => JSON.stringify(await apiClient.listSessionMessages(sessions[0]!.id)), { timeout: 30_000 }).toContain("远端记忆 sentinel");
    await backend.restart();
    const resumed = (await readLifecycleProject(apiClient, seedData.workspaceId, project.id)).workers.find((w) => w.worker_task_id === worker.worker_task_id)!;
    expect(resumed.executor_profile_id).toBe(remote.id);
    expect(resumed.latest_report_summary).toBe("remote work complete");
    expect(await fs.readFile(path.join(cwd!, ".aidewell-project-owner"), "utf8")).toContain(worker.worker_task_id);
    if(sourceMode === "remote_folder") {
      const deleted=await apiClient.rawRequest("DELETE",`/api/v1/workspaces/${seedData.workspaceId}/agent-projects/${projectId}?discard_worktree_changes=true&delete_context=true`);
      expect(deleted.ok,await deleted.text()).toBeTruthy(); projectId="";
      expect(await fs.readFile(path.join(sourcePath,"original.txt"),"utf8")).toBe("original research");
      expect(await fs.readFile(path.join(sourcePath,"worker-result.txt"),"utf8")).toBe("linked");
    }
  } finally {
    try {
      await fixture?.cleanup(projectId || undefined);
      if (executorId) await apiClient.deleteExecutor(executorId).catch(() => undefined);
    } finally {
      await releaseEnv?.().catch(() => undefined);
      await ssh.close();
    }
  }
});

}
