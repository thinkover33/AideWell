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

// A client can reach the same Linux controller over a private SSH local
// forward. Pin the generated fixture host key, never disable host checking.
async function withPrivateControllerTunnel<T>(target: SSHServerHandle, controllerURL: string, run: (url: string) => Promise<T>): Promise<T> {
  const knownHosts = path.join(target.workDir, "known-hosts");
  const hostKey = (await fs.readFile(path.join(target.workDir, "host-key.pub"), "utf8")).trim().split(" ").slice(0, 2).join(" ");
  await fs.writeFile(knownHosts, `[${target.host}]:${target.port} ${hostKey}\n`, { mode: 0o600 });
  const listener = createServer();
  await new Promise<void>((resolve) => listener.listen(0, "127.0.0.1", resolve));
  const address = listener.address();
  if (!address || typeof address === "string") throw new Error("missing local tunnel port");
  const port = address.port;
  await new Promise<void>((resolve, reject) => listener.close(err => err ? reject(err) : resolve()));
  const dest = new URL(controllerURL);
  if (dest.hostname !== "127.0.0.1" && dest.hostname !== "localhost") throw new Error("controller fixture is not loopback");
  const tunnel = spawn("ssh", [
    // Ignore host-global/client config only for this disposable fixture. All
    // security settings and the generated host key remain explicitly pinned.
    "-F", "/dev/null", "-N", "-i", target.identityFile, "-p", String(target.port), "-o", "BatchMode=yes",
    "-o", "IdentitiesOnly=yes", "-o", "StrictHostKeyChecking=yes", "-o", `UserKnownHostsFile=${knownHosts}`,
    "-o", "ExitOnForwardFailure=yes", "-L", `127.0.0.1:${port}:127.0.0.1:${dest.port}`,
    `${target.user}@${target.host}`,
  ], { stdio: ["ignore", "ignore", "pipe"] });
  let stderr = "";
  tunnel.stderr.on("data", data => { stderr += data.toString(); });
  const closed = new Promise<void>((resolve) => tunnel.once("close", () => resolve()));
  const url = `http://127.0.0.1:${port}`;
  try {
    await expect.poll(async () => {
      if (tunnel.exitCode !== null) throw new Error(`SSH forward exited: ${stderr}`);
      return fetch(`${url}/health`).then(r => r.ok).catch(() => false);
    }, { timeout: 10_000 }).toBe(true);
    return await run(url);
  } finally {
    tunnel.kill();
    await closed;
  }
}

for (const [sourceMode, remoteCoordinator] of [["scratch",false],["remote_folder",false],["scratch",true],["remote_folder",true]] as const) {
 test(`${remoteCoordinator ? "SSH" : "local"} project coordinator dispatches a pinned SSH ${sourceMode} worker that reads project memory and reports`, async ({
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
    const nativeRoleTrace = path.join(ssh.home, "native-role.jsonl");
    const remote = await apiClient.createExecutorProfile(executor.id, { name: "SSH Worker", config: {}, env_vars: [
      { key: "E2E_MOCK_AGENT_NATIVE_ROLE_PROMPT", value: "true" },
      { key: "E2E_MOCK_AGENT_ACP_TRACE_FILE", value: nativeRoleTrace },
    ],
      ...(sourceMode === "remote_folder" ? {prepare_script:"cd {{workspace.path}}; if [ -L source ]; then printf linked > source/worker-result.txt; fi"} : {}), });
    let project: AgentProject;
    if (sourceMode === "remote_folder" || remoteCoordinator) {
      const name = `Remote research ${Date.now()}`;
      await testPage.setViewportSize({width:1280,height:900}); await testPage.goto("/");
      await testPage.getByTestId("agent-project-create-open").click();
      const form=testPage.getByTestId("agent-project-form-desktop");
      await form.getByTestId("agent-project-source-mode").selectOption(sourceMode);
      if (sourceMode === "remote_folder") {
        await form.getByTestId("agent-project-remote-folder-executor").selectOption(remote.id);
        await form.getByTestId("agent-project-remote-folder-path").fill(sourcePath);
      } else {
        await form.getByTestId("agent-project-advanced").locator("summary").click();
        await form.getByTestId(`project-worker-executor-${remote.id}`).check();
      }
      if(remoteCoordinator) await form.getByTestId("agent-project-coordinator-executor").selectOption(remote.id);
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
      if(sourceMode === "remote_folder") expect(project.remote_folder?.identity.path).toBe(sourcePath);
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
    await waitForLatestSessionDone(apiClient, project.main_task_id, 1, "coordinator starts", 90_000);
    const expectNativeRole = async (cwd: string, role: string) => {
      await expect.poll(async () => {
        const trace = await fs.readFile(nativeRoleTrace, "utf8").catch(() => "");
        return trace.split("\n").filter(Boolean).map(line => JSON.parse(line)).some(row =>
          row.event === "session_new" && row.cwd === cwd && row.native_role === role && row.system_prompt_mode === "append");
      }, { timeout: 15_000 }).toBe(true);
    };
    if (remoteCoordinator && sourceMode === "scratch") {
      await withPrivateControllerTunnel(ssh.target, backend.baseUrl, async (url) => {
        const response = await fetch(`${url}/api/v1/workspaces/${seedData.workspaceId}/agent-projects`);
        expect(response.ok).toBe(true);
        expect(await response.text()).toContain(project.id);
      });
    }
    if(remoteCoordinator) {
      expect(project.coordinator_placement?.executor_profile_id).toBe(remote.id);
      const env=await apiClient.getTaskEnvironment(project.main_task_id);expect(env?.executor_type).toBe("ssh");
      const row=(await apiClient.listSSHSessions(executor.id)).find(s=>s.task_id===project.main_task_id);
      const coordinatorCwd=row?.remote_task_dir; expect(coordinatorCwd).toBe(path.join(ssh.home,".kandev","tasks",`aidewell-project-${project.main_task_id}`));
      await expect(fs.stat(path.join(coordinatorCwd!,"context"))).rejects.toThrow();
      await expect(fs.stat(path.join(coordinatorCwd!,"source"))).rejects.toThrow();
      await expectNativeRole(coordinatorCwd!, "coordinator");
    }
    const memory = { key: "fixture", expected_revision: 0, kind: "decision", title: "Fixture", content: "远端记忆 sentinel" };
    const memoryPath=`/api/v1/workspaces/${seedData.workspaceId}/agent-projects/${project.id}/memory`;
    const coordinator = new SessionPage(testPage);
    await testPage.goto(`/t/${project.main_task_id}`);
    await coordinator.waitForLoad();
    if(remoteCoordinator) {
      const notePath=`/api/v1/workspaces/${seedData.workspaceId}/agent-projects/${project.id}/context/content?path=notes.md`;
      const oldNote=await apiClient.rawRequest("GET",notePath);expect(oldNote.ok).toBeTruthy();
      const note={expected_revision:(await oldNote.json()).hash,content:"# 远端管家 notes sentinel\n"};
      await coordinator.sendMessageViaButton([`e2e:mcp:kandev:write_agent_project_notes_kandev(${JSON.stringify(note)})`,`e2e:mcp:kandev:write_agent_project_memory_kandev(${JSON.stringify(memory)})`].join("\n"));
      await expect.poll(async()=>{const r=await apiClient.rawRequest("GET",notePath);return (await r.json()).content;},{timeout:60_000}).toBe(note.content);
      await expect.poll(async()=>{const r=await apiClient.rawRequest("GET",`${memoryPath}?key=fixture`);return (await r.json()).records[0]?.content;},{timeout:60_000}).toBe(memory.content);
      await waitForLatestSessionDone(apiClient,project.main_task_id,1,"remote coordinator writes memory",60_000);
      if(sourceMode==="scratch") {
        const localArgs={tier:"economy",title:"Local Worker",prompt:'e2e:mcp:kandev:report_agent_project_worker_kandev({"submission_id":"local-fixture","summary":"local work complete","artifacts":[]})'};
        await coordinator.sendMessageViaButton(`e2e:mcp:kandev:create_agent_project_worker_kandev(${JSON.stringify(localArgs)})`);
        await expect.poll(async()=>{const view=await readLifecycleProject(apiClient,seedData.workspaceId,project.id);return view.workers.find(w=>w.title===localArgs.title)?.review_state;},{timeout:120_000}).toBe("reviewable");
        const local=(await readLifecycleProject(apiClient,seedData.workspaceId,project.id)).workers.find(w=>w.title===localArgs.title)!;
        expect(local.executor_profile_id).toBe(project.executor_profile_id);
        const localEnv=await apiClient.getTaskEnvironment(local.worker_task_id);expect(localEnv?.executor_type).toBe("worktree");
        await waitForLatestSessionDone(apiClient,project.main_task_id,1,"remote coordinator dispatches local worker",60_000);
      }
    } else {
      const saved = await apiClient.rawRequest("POST", memoryPath, memory);
      expect(saved.ok, await saved.text()).toBeTruthy();
    }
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
    await expectNativeRole(cwd!, "worker");
    if(sourceMode === "remote_folder") {
      expect(await fs.readlink(path.join(cwd!,"source"))).toBe(sourcePath);
      expect(await fs.readFile(path.join(sourcePath,"worker-result.txt"),"utf8")).toBe("linked");
    }
    const sessions = (await apiClient.listTaskSessions(worker.worker_task_id)).sessions;
    await expect.poll(async () => JSON.stringify(await apiClient.listSessionMessages(sessions[0]!.id)), { timeout: 30_000 }).toContain("远端记忆 sentinel");
    if(remoteCoordinator) await expect.poll(async()=>JSON.stringify(await apiClient.listSessionMessages(sessions[0]!.id)),{timeout:30_000}).toContain("远端管家 notes sentinel");
    if (remoteCoordinator && sourceMode === "scratch") {
      await withPrivateControllerTunnel(ssh.target, backend.baseUrl, async (url) => {
        const response = await fetch(`${url}${memoryPath}?key=fixture`);
        expect(response.ok).toBe(true);
        expect((await response.json()).records[0].content).toBe(memory.content);
      });
    }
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
