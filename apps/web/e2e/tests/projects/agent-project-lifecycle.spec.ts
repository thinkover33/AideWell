import fs from "node:fs/promises";
import path from "node:path";
import { test, expect } from "../../fixtures/test-base";
import {
  waitForLatestSessionDone,
  waitForSessionState,
  waitForWorkspacePath,
} from "../../helpers/session";
import { SessionPage } from "../../pages/session-page";
import { setupAgentProjectFixture } from "./agent-projects-fixture";
import {
  createLifecycleProject,
  createLifecycleWorker,
  openLifecycleManager,
  readLifecycleProject,
} from "./agent-project-lifecycle-helpers";

test("desktop project manager revises a report and preserves accepted history after restart", async ({
  testPage,
  apiClient,
  backend,
  seedData,
  prCapture,
}) => {
  test.setTimeout(240_000);
  const fixtureName = `project-lifecycle-desktop-${Date.now()}`;
  const fixture = await setupAgentProjectFixture(apiClient, backend, seedData, fixtureName);
  let projectId = "";
  try {
    const project = await createLifecycleProject(
      apiClient,
      seedData,
      fixture,
      `Lifecycle desktop ${Date.now()}`,
    );
    projectId = project.id;
    await testPage.setViewportSize({ width: 1280, height: 900 });
    await testPage.goto("/");
    const lifecycle = await openLifecycleManager(testPage, project.id, project.name, false);

    const settingsTab = lifecycle.getByRole("tab", { name: "Settings", exact: true });
    await settingsTab.click();
    const delegation = lifecycle.getByRole("combobox", { name: "Coordinator delegation" });
    await expect(delegation.locator('option[value="enforced"]')).toHaveJSProperty("disabled", true);
    await expect(lifecycle).toContainText("Enforced delegation is unavailable:");
    await expect(lifecycle.getByRole("button", { name: "Save delegation" })).toBeDisabled();

    await lifecycle.getByRole("tab", { name: "Workers", exact: true }).click();
    const workerTitle = `Desktop review ${Date.now()}`;
    const workerCreatePath = `/api/v1/workspaces/${seedData.workspaceId}/agent-projects/${project.id}/workers`;
    await testPage.route(
      `**${workerCreatePath}`,
      (route) => route.fulfill({ status: 409, json: { error: "Simulated worker conflict" } }),
      { times: 1 },
    );
    await createLifecycleWorker(
      lifecycle,
      workerTitle,
      false,
      async ({ form, titleInput, promptInput, createButton }) => {
        const conflictResponsePromise = testPage.waitForResponse(
          (response) =>
            response.request().method() === "POST" && response.url().endsWith(workerCreatePath),
        );
        await createButton.click();
        expect((await conflictResponsePromise).status()).toBe(409);
        await expect(lifecycle.getByRole("alert")).toHaveText("Simulated worker conflict");
        await expect(form).toBeVisible();
        await expect(titleInput).toHaveValue(workerTitle);
        await expect(promptInput).toHaveValue("/e2e:agent-project-worker-report");
      },
    );
    let workerTaskId = "";
    await expect
      .poll(async () => {
        const view = await readLifecycleProject(apiClient, seedData.workspaceId, project.id);
        const workers = view.workers.filter((worker) => worker.title === workerTitle);
        workerTaskId = workers[0]?.worker_task_id ?? "";
        return workers.length;
      })
      .toBe(1);
    await waitForLatestSessionDone(
      apiClient,
      workerTaskId,
      1,
      "Waiting for the desktop worker report",
      120_000,
    );
    await expect
      .poll(async () => {
        const view = await readLifecycleProject(apiClient, seedData.workspaceId, project.id);
        return view.workers.find((worker) => worker.worker_task_id === workerTaskId)?.review_state;
      })
      .toBe("reviewable");

    await lifecycle.getByRole("tab", { name: "Reports", exact: true }).click();
    const report = lifecycle.getByTestId(`agent-project-worker-${workerTaskId}`);
    await expect(report).toContainText("The project worker report is ready for review.");
    await expect(report).toContainText("src/worker-result.ts");
    const first = (
      await readLifecycleProject(apiClient, seedData.workspaceId, project.id)
    ).workers.find((worker) => worker.worker_task_id === workerTaskId)!;
    expect(first.latest_report_id).toBeTruthy();
    await report.getByRole("button", { name: "Request changes", exact: true }).click();
    const revisionForm = report.locator("form");
    await revisionForm
      .getByRole("textbox", { name: "What should the worker change?" })
      .fill("/e2e:agent-project-worker-report-revised");
    await revisionForm.getByRole("button", { name: "Request changes", exact: true }).click();
    await expect
      .poll(
        async () => {
          const view = await readLifecycleProject(apiClient, seedData.workspaceId, project.id);
          const worker = view.workers.find((item) => item.worker_task_id === workerTaskId);
          return { state: worker?.review_state, generation: worker?.generation };
        },
        { timeout: 120_000 },
      )
      .toEqual({ state: "reviewable", generation: first.generation + 1 });
    const revised = (
      await readLifecycleProject(apiClient, seedData.workspaceId, project.id)
    ).workers.find((worker) => worker.worker_task_id === workerTaskId)!;
    expect(revised.latest_report_id).toBeTruthy();
    expect(revised.latest_report_id).not.toBe(first.latest_report_id);
    const stale = await apiClient.rawRequest(
      "POST",
      `/api/v1/workspaces/${seedData.workspaceId}/agent-projects/${project.id}/workers/${workerTaskId}/accept`,
      { report_id: first.latest_report_id, generation: first.generation, request_id: "stale-v1" },
    );
    expect(stale.status).toBe(409);
    await expect(report).toContainText("The revised project worker report is ready for review.");
    await expect(report).toContainText("src/revised-result.ts");
    await report.getByRole("button", { name: "Accept report", exact: true }).click();
    await expect
      .poll(async () => {
        const view = await readLifecycleProject(apiClient, seedData.workspaceId, project.id);
        return view.workers.find((worker) => worker.worker_task_id === workerTaskId)?.review_state;
      })
      .toBe("accepted");

    // Restart the real backend with the same database; only the accepted revision
    // should survive into project history.
    await backend.restart();
    await testPage.goto("/");
    const recovered = await openLifecycleManager(testPage, project.id, project.name, false);
    await recovered.getByRole("tab", { name: "Project history", exact: true }).click();
    const historyEntry = recovered.getByRole("heading", { name: workerTitle, exact: true });
    await expect(historyEntry).toBeVisible();
    const acceptedSummary = recovered.getByText(
      "The revised project worker report is ready for review.",
      {
        exact: true,
      },
    );
    await expect(acceptedSummary).toBeVisible();
    const openReport = recovered.getByRole("link", { name: "Open report", exact: true });
    await expect(openReport).toHaveAttribute("href", new RegExp(`/t/${workerTaskId}\\?report=`));
    const historyResponse = await apiClient.rawRequest(
      "GET",
      `/api/v1/workspaces/${seedData.workspaceId}/agent-projects/${project.id}/history`,
    );
    expect(historyResponse.ok).toBeTruthy();
    const history = (await historyResponse.json()) as {
      items: Array<{
        worker_task_id: string;
        report_id: string;
        generation: number;
        summary: string;
        archive_state: string;
      }>;
    };
    expect(history.items).toHaveLength(1);
    expect(history.items[0]).toMatchObject({
      worker_task_id: workerTaskId,
      report_id: revised.latest_report_id,
      generation: revised.generation,
      summary: "The revised project worker report is ready for review.",
      archive_state: "retained",
    });
    await prCapture.screenshot("agent-project-lifecycle-history-desktop", {
      caption: "Desktop project history after accepting a worker report",
    });
    await openReport.click();
    const detail = testPage.getByRole("dialog", { name: workerTitle });
    await expect(detail).toContainText("The revised project worker report is ready for review.", {
      timeout: 30_000,
    });
    await expect(detail).toContainText("src/revised-result.ts");
    await testPage.keyboard.press("Escape");
    await expect(detail).toBeHidden();
  } finally {
    await fixture.cleanup(projectId || undefined);
  }
});

test("project worker question waits for its coordinator and resumes into a report", async ({
  testPage,
  apiClient,
  backend,
  seedData,
}) => {
  test.setTimeout(240_000);
  const fixture = await setupAgentProjectFixture(
    apiClient,
    backend,
    seedData,
    `project-question-${Date.now()}`,
  );
  let projectId = "";
  try {
    const project = await createLifecycleProject(
      apiClient,
      seedData,
      fixture,
      "Project question handoff",
    );
    projectId = project.id;
    await testPage.setViewportSize({ width: 1280, height: 900 });
    await testPage.goto(`/t/${project.main_task_id}`);
    const coordinator = new SessionPage(testPage);
    await coordinator.waitForLoad();
    // The project coordinator's primary conversation receives worker events.
    // Starting an additional session would put the queue hold on the wrong session.
    await coordinator.sendMessageViaButton("/e2e:simple-message");
    await waitForLatestSessionDone(
      apiClient,
      project.main_task_id,
      1,
      "Coordinator session started",
    );
    const parentSessions = (await apiClient.listTaskSessions(project.main_task_id)).sessions;
    expect(parentSessions).toHaveLength(1);
    const parentSession = parentSessions[0]!;
    const identity = await apiClient.getQueueSessionIdentity(
      project.main_task_id,
      parentSession.id,
    );
    await apiClient.setQueueAutoRun(identity, false);

    const args = JSON.stringify({
      context: "AIDEWELL_E2E_PROJECT_QUESTION",
      questions: [
        {
          id: "review",
          title: "Review approach",
          prompt: "Which approach should I take?",
          options: [
            { option_id: "a", label: "Approach A", description: "Submit evidence for review." },
            { option_id: "b", label: "Approach B", description: "Wait for more evidence." },
          ],
        },
      ],
    });
    const create = await apiClient.rawRequest(
      "POST",
      `/api/v1/workspaces/${seedData.workspaceId}/agent-projects/${project.id}/workers`,
      {
        tier: "economy",
        title: "Question worker",
        prompt: `e2e:mcp:kandev:ask_parent_question_kandev(${args})`,
      },
    );
    expect(create.ok, await create.text()).toBeTruthy();
    const worker = (await readLifecycleProject(apiClient, seedData.workspaceId, project.id))
      .workers[0]!;
    let workerSessionId = "";
    await expect
      .poll(
        async () => {
          workerSessionId =
            (await apiClient.listTaskSessions(worker.worker_task_id)).sessions[0]?.id ?? "";
          return workerSessionId;
        },
        { timeout: 60_000 },
      )
      .not.toBe("");
    await waitForSessionState(apiClient, {
      taskId: worker.worker_task_id,
      sessionId: workerSessionId,
      expectedState: "WAITING_FOR_INPUT",
      message: "Worker awaits its coordinator",
      timeout: 60_000,
    });
    let questionId = "";
    await expect
      .poll(
        async () => {
          const { messages } = await apiClient.listSessionMessages(workerSessionId);
          const pending = messages.filter(
            (message) =>
              message.metadata?.parent_question === true && message.metadata?.status === "pending",
          );
          questionId = String(pending[0]?.metadata?.parent_question_id ?? "");
          return pending.length;
        },
        { timeout: 30_000 },
      )
      .toBe(1);
    expect(questionId).not.toBe("");
    // Admission is durable while auto-run is held. Only the coordinator's
    // real MCP response can resume the worker and cause its report.
    await expect
      .poll(
        async () => {
          const queue = await apiClient.getQueueStatus(identity);
          return queue.entries.filter(
            (entry) =>
              entry.content.includes(questionId) &&
              entry.content.includes("PROJECT WORKER QUESTION"),
          ).length;
        },
        { timeout: 30_000 },
      )
      .toBe(1);
    await apiClient.setQueueAutoRun(identity, true);
    await expect
      .poll(
        async () => {
          const view = await readLifecycleProject(apiClient, seedData.workspaceId, project.id);
          return view.workers.find((item) => item.worker_task_id === worker.worker_task_id)
            ?.review_state;
        },
        { timeout: 120_000 },
      )
      .toBe("reviewable");
    const { messages } = await apiClient.listSessionMessages(workerSessionId);
    const answered = messages.filter(
      (message) =>
        message.metadata?.parent_question === true &&
        message.metadata?.parent_question_id === questionId &&
        message.metadata?.status === "answered",
    );
    expect(answered).toHaveLength(1);
    expect(answered[0]?.metadata?.parent_question_response).toBe(
      "/e2e:agent-project-worker-report",
    );
    await expect
      .poll(
        async () => {
          const parentMessages = await apiClient.listSessionMessages(parentSession.id);
          return parentMessages.messages.map((message) => message.content).join("\n");
        },
        { timeout: 30_000 },
      )
      .toContain("Answered the project worker question.");
    await testPage.goto("/");
    const surface = await openLifecycleManager(testPage, project.id, project.name, false);
    await surface.getByRole("tab", { name: "Reports", exact: true }).click();
    const report = surface.getByTestId(`agent-project-worker-${worker.worker_task_id}`);
    await expect(report).toContainText("The project worker report is ready for review.");
    await report.getByRole("button", { name: "Accept report", exact: true }).click();
    await expect
      .poll(
        async () =>
          (await readLifecycleProject(apiClient, seedData.workspaceId, project.id)).workers[0]
            ?.review_state,
      )
      .toBe("accepted");
  } finally {
    await fixture.cleanup(projectId || undefined);
  }
});

for (const sourceMode of ["scratch", "folder"] as const) {
  test(`create a ${sourceMode} project, delegate a worker, and retain both task roots`, async ({
    testPage,
    apiClient,
    backend,
    seedData,
  }) => {
    test.setTimeout(240_000);
    const fixture = await setupAgentProjectFixture(
      apiClient,
      backend,
      seedData,
      `scratch-project-${Date.now()}`,
    );
    let projectId = "";
    const name = `Research notes ${Date.now()}`;
    const sourcePath = path.join(backend.tmpDir, `科研 folder ${Date.now()}`);
    if (sourceMode === "folder") {
      await fs.mkdir(sourcePath);
      await fs.writeFile(path.join(sourcePath, "original.txt"), "original");
    }
    try {
      await testPage.setViewportSize({ width: 1280, height: 900 });
      await testPage.goto("/");
      await testPage.getByTestId("agent-project-create-open").click();
      const form = testPage.getByTestId("agent-project-form-desktop");
      await form.getByTestId("agent-project-source-mode").selectOption(sourceMode);
      if (sourceMode === "folder") {
        await form.getByTestId("agent-project-folder-path").fill(sourcePath);
        await expect(form).toContainText("Changes affect original files");
      }
      await expect(form.getByRole("combobox", { name: "Primary repository" })).toHaveCount(0);
      await form.getByTestId("agent-project-name").fill(name);
      await form
        .getByRole("combobox", { name: "Coordinator profile" })
        .selectOption(fixture.profileId);
      const workerArgs = {
        tier: "economy",
        title: "Research evidence",
        prompt: "/e2e:agent-project-worker-report",
      };
      await form
        .getByTestId("agent-project-initial-prompt")
        .fill("Initialize the research workspace.");
      await expect(form.getByTestId("agent-project-submit")).toBeEnabled();
      await form.getByTestId("agent-project-submit").click();
      const projectList = async () => {
        const response = await apiClient.rawRequest(
          "GET",
          `/api/v1/workspaces/${seedData.workspaceId}/agent-projects`,
        );
        expect(response.ok).toBeTruthy();
        return (await response.json()).projects as Array<{ id: string; name: string }>;
      };
      await expect
        .poll(async () => {
          projectId = (await projectList()).find((item) => item.name === name)?.id ?? "";
          return projectId;
        })
        .not.toBe("");
      const project = await readLifecycleProject(apiClient, seedData.workspaceId, projectId);
      expect(project.source_mode).toBe(sourceMode);
      if (sourceMode === "folder") expect(project.folder_path).toBe(await fs.realpath(sourcePath));
      expect(project.repository_ids).toEqual([]);
      expect(project.primary_repository_id).toBe("");
      await waitForLatestSessionDone(
        apiClient,
        project.main_task_id,
        1,
        "Scratch coordinator starts",
      );
      await testPage.goto(`/t/${project.main_task_id}`);
      const coordinator = new SessionPage(testPage);
      await coordinator.waitForLoad();
      // Initial prompts include the server-owned coordinator task description.
      // Use a subsequent message for the mock's line-oriented MCP script.
      await coordinator.sendMessageViaButton(
        `e2e:mcp:kandev:create_agent_project_worker_kandev(${JSON.stringify(workerArgs)})`,
      );
      await expect
        .poll(
          async () => {
            const view = await readLifecycleProject(apiClient, seedData.workspaceId, projectId);
            return view.workers.find((item) => item.title === workerArgs.title)?.review_state;
          },
          { timeout: 120_000 },
        )
        .toBe("reviewable");
      const worker = (await readLifecycleProject(apiClient, seedData.workspaceId, projectId))
        .workers[0]!;
      expect(worker.repositories ?? []).toEqual([]);
      const coordinatorSession = (await apiClient.listTaskSessions(project.main_task_id))
        .sessions[0]!;
      const workerSession = (await apiClient.listTaskSessions(worker.worker_task_id)).sessions[0]!;
      const home = await fs.realpath(path.join(backend.tmpDir, ".kandev"));
      const coordinatorRoot = await fs.realpath(
        await waitForWorkspacePath(apiClient, project.main_task_id, coordinatorSession.id),
      );
      const workerRoot = await fs.realpath(
        await waitForWorkspacePath(apiClient, worker.worker_task_id, workerSession.id),
      );
      expect(coordinatorRoot).toBe(
        path.join(home, "tasks", seedData.workspaceId, project.main_task_id),
      );
      expect(workerRoot).toBe(
        path.join(home, "tasks", seedData.workspaceId, worker.worker_task_id),
      );
      expect(coordinatorRoot).not.toBe(workerRoot);
      expect(await fs.realpath(path.join(coordinatorRoot, "context"))).toBe(
        await fs.realpath(path.join(workerRoot, "context")),
      );
      if (sourceMode === "folder") {
        expect(await fs.realpath(path.join(coordinatorRoot, "source"))).toBe(
          await fs.realpath(sourcePath),
        );
        expect(await fs.realpath(path.join(workerRoot, "source"))).toBe(
          await fs.realpath(sourcePath),
        );
        await fs.writeFile(
          path.join(workerRoot, "source", "shared.txt"),
          "worker wrote shared fixture",
        );
        expect(await fs.readFile(path.join(coordinatorRoot, "source", "shared.txt"), "utf8")).toBe(
          "worker wrote shared fixture",
        );
        const attach = await apiClient.rawRequest(
          "POST",
          `/api/v1/tasks/${worker.worker_task_id}/workspace-sources`,
          {
            sources: [{ kind: "folder", local_path: sourcePath, display_name: "forged" }],
          },
        );
        expect(attach.status).toBe(409);
        expect(await attach.text()).toContain("local project sources are owned by the project");
      }
      // Synthetic marker files validate workspace persistence, not model-written artifacts.
      await fs.writeFile(path.join(workerRoot, "实验 记录.txt"), "worker-only");
      await fs.writeFile(
        path.join(coordinatorRoot, "context", "fixture-evidence.md"),
        "shared context",
      );
      await expect(fs.readFile(path.join(coordinatorRoot, "实验 记录.txt"))).rejects.toThrow();
      expect(
        await fs.readFile(path.join(workerRoot, "context", "fixture-evidence.md"), "utf8"),
      ).toBe("shared context");

      const dependentTitle = "Dependent research synthesis";
      const launchRequestId = "fixture-dependent-synthesis";
      const launchTool = async (args: Record<string, unknown>, expected: string) => {
        await coordinator.sendMessageViaButton(
          `e2e:mcp:kandev:manage_agent_project_launches_kandev(${JSON.stringify(args)})`,
        );
        await expect
          .poll(
            async () => {
              const { sessions } = await apiClient.listTaskSessions(project.main_task_id);
              return JSON.stringify(
                await Promise.all(sessions.map(({ id }) => apiClient.listSessionMessages(id))),
              );
            },
            { timeout: 60_000 },
          )
          .toContain(expected);
        await waitForLatestSessionDone(apiClient, project.main_task_id, 1, expected);
      };
      if (sourceMode === "folder") {
        await launchTool(
          {
            action: "queue",
            request_id: launchRequestId,
            worker: {
              tier: "economy",
              title: dependentTitle,
              prompt: "Summarize the accepted prerequisite.",
            },
            dependencies: [
              { worker_task_id: worker.worker_task_id, required_paths: ["src/worker-result.ts"] },
            ],
          },
          "Queued without starting an executor",
        );
        await launchTool(
          { action: "dispatch", request_id: launchRequestId },
          "Still queued: all current prerequisite reports",
        );
        expect(
          (await readLifecycleProject(apiClient, seedData.workspaceId, projectId)).workers,
        ).toHaveLength(1);
      }

      await testPage.goto("/");
      const surface = await openLifecycleManager(testPage, projectId, name, false);
      if (sourceMode === "folder") {
        await surface.getByRole("tab", { name: "Launches", exact: true }).click();
        const queued = surface.getByTestId(`project-launch-${launchRequestId}`);
        await expect(queued).toContainText("Queued");
        await expect(queued).toContainText("src/worker-result.ts");
        await queued.getByRole("button", { name: "Dispatch", exact: true }).click();
        await expect(
          surface.getByText(
            "Still queued: all current prerequisite reports and required preserved files must be accepted.",
            { exact: true },
          ),
        ).toBeVisible();
        await surface.getByRole("button", { name: "Queue dependent worker", exact: true }).click();
        await surface.getByLabel("Dependent worker title").fill("Cancelled research plan");
        await surface.getByLabel("Worker instructions").fill("Do not execute this fixture.");
        await surface.getByRole("checkbox", { name: /Research evidence/ }).check();
        await surface.getByRole("button", { name: "Queue without starting", exact: true }).click();
        const cancelled = surface.locator("article").filter({ hasText: "Cancelled research plan" });
        await cancelled.getByRole("button", { name: "Cancel queued launch", exact: true }).click();
        await expect(cancelled).toContainText("Cancelled");
        expect(
          (await readLifecycleProject(apiClient, seedData.workspaceId, projectId)).workers,
        ).toHaveLength(1);
      }
      await surface.getByRole("tab", { name: "Reports", exact: true }).click();
      const report = surface.getByTestId(`agent-project-worker-${worker.worker_task_id}`);
      await expect(report).toContainText("The project worker report is ready for review.");
      if (sourceMode === "folder") {
        await fs.mkdir(path.join(workerRoot, "src"), { recursive: true });
        await fs.writeFile(
          path.join(workerRoot, "src", "worker-result.ts"),
          "preserve exact synthetic bytes",
        );
        await report
          .getByRole("checkbox", { name: /Preserve reported worker-owned local files/ })
          .check();
      }
      await report.getByRole("button", { name: "Accept report", exact: true }).click();
      await expect
        .poll(
          async () =>
            (await readLifecycleProject(apiClient, seedData.workspaceId, projectId)).workers[0]
              ?.review_state,
        )
        .toBe("accepted");
      if (sourceMode === "folder") {
        // Remove only the synthetic original artifact; the accepted snapshot
        // must survive independently of the worker directory.
        await fs.rm(path.join(workerRoot, "src", "worker-result.ts"));
        const memoryPath = `/api/v1/workspaces/${seedData.workspaceId}/agent-projects/${projectId}/memory`;
        const accepted = (await readLifecycleProject(apiClient, seedData.workspaceId, projectId))
          .workers[0]!;
        const input = {
          key: "fixture-gripper",
          expected_revision: 0,
          kind: "fact",
          title: "夹爪 π₀.₅",
          content: "old synthetic assertion",
          source_report_id: accepted.latest_report_id,
        };
        await testPage.goto(`/t/${project.main_task_id}`);
        await coordinator.waitForLoad();
        await coordinator.sendMessageViaButton(
          `e2e:mcp:kandev:write_agent_project_memory_kandev(${JSON.stringify(input)})`,
        );
        await expect
          .poll(
            async () => {
              const response = await apiClient.rawRequest(
                "GET",
                `${memoryPath}?key=fixture-gripper`,
              );
              expect(response.ok).toBeTruthy();
              return (await response.json()).records[0]?.revision;
            },
            { timeout: 60_000 },
          )
          .toBe(1);
        const revisedMemory = {
          ...input,
          expected_revision: 1,
          content: "current synthetic assertion",
        };
        const update = await apiClient.rawRequest("POST", memoryPath, revisedMemory);
        expect(update.status, await update.text()).toBe(201);
        const stale = await apiClient.rawRequest("POST", memoryPath, input);
        expect(stale.status).toBe(409);
        await waitForLatestSessionDone(
          apiClient,
          project.main_task_id,
          1,
          "Memory write completed",
        );
        await coordinator.sendMessageViaButton(
          'e2e:mcp:kandev:search_agent_project_memory_kandev({"query":"夹爪"})',
        );
        await expect
          .poll(
            async () => {
              const { sessions } = await apiClient.listTaskSessions(project.main_task_id);
              const messages = await Promise.all(
                sessions.map(({ id }) => apiClient.listSessionMessages(id)),
              );
              return JSON.stringify(messages);
            },
            { timeout: 60_000 },
          )
          .toContain("current synthetic assertion");
        await waitForLatestSessionDone(apiClient, project.main_task_id, 1, "Memory read completed");
      }
      await backend.restart();
      const recovered = await readLifecycleProject(apiClient, seedData.workspaceId, projectId);
      expect(recovered.source_mode).toBe(sourceMode);
      if (sourceMode === "folder") {
        expect(recovered.folder_path).toBe(await fs.realpath(sourcePath));
        expect(await fs.readFile(path.join(workerRoot, "source", "original.txt"), "utf8")).toBe(
          "original",
        );
      }
      expect(recovered.workers[0]?.review_state).toBe("accepted");
      expect(await fs.readFile(path.join(workerRoot, "实验 记录.txt"), "utf8")).toBe("worker-only");
      expect(
        await fs.readFile(path.join(coordinatorRoot, "context", "fixture-evidence.md"), "utf8"),
      ).toBe("shared context");
      if (sourceMode === "folder") {
        await testPage.goto("/");
        const memorySurface = await openLifecycleManager(testPage, projectId, name, false);
        await memorySurface.getByRole("tab", { name: "Project history", exact: true }).click();
        await expect(memorySurface.getByText("Preserved files", { exact: true })).toBeVisible();
        const downloadPromise = testPage.waitForEvent("download");
        await memorySurface
          .getByRole("button", { name: "Download preserved file", exact: true })
          .click();
        const download = await downloadPromise;
        expect(download.suggestedFilename()).toBe("worker-result.ts");
        expect(await fs.readFile((await download.path())!, "utf8")).toBe(
          "preserve exact synthetic bytes",
        );
        await memorySurface.getByRole("tab", { name: "Memory", exact: true }).click();
        await memorySurface.getByRole("textbox", { name: "Search project memory" }).fill("夹爪");
        await memorySurface.getByRole("button", { name: "Search", exact: true }).click();
        await expect(
          memorySurface.getByText("current synthetic assertion", { exact: true }),
        ).toBeVisible();
        await expect(
          memorySurface.getByText("old synthetic assertion", { exact: true }),
        ).toHaveCount(0);
        await memorySurface.getByRole("button", { name: "Revision history", exact: true }).click();
        await expect(
          memorySurface.getByText("old synthetic assertion", { exact: true }),
        ).toBeVisible();
        const memoryPath = `/api/v1/workspaces/${seedData.workspaceId}/agent-projects/${projectId}/memory`;
        const evidence = await apiClient.rawRequest("GET", `${memoryPath}?q=worker%20report`);
        expect(evidence.ok).toBeTruthy();
        expect((await evidence.json()).accepted_reports).toHaveLength(1);
        // The queued intent predates acceptance and backend restart. Dispatch
        // against the preserved report (the original file is already gone).
        await memorySurface.getByRole("tab", { name: "Launches", exact: true }).click();
        const launchCard = memorySurface.getByTestId(`project-launch-${launchRequestId}`);
        await expect(launchCard).toContainText("Queued");
        await launchCard.getByRole("button", { name: "Dispatch", exact: true }).click();
        await expect(launchCard).toContainText("Start admitted", { timeout: 120_000 });
        await expect(launchCard).toContainText("Pinned accepted evidence");
        await expect(launchCard).toContainText("SHA256");
        let dependentID = "";
        await expect
          .poll(
            async () => {
              const current = await readLifecycleProject(
                apiClient,
                seedData.workspaceId,
                projectId,
              );
              const matches = current.workers.filter((item) => item.title === dependentTitle);
              dependentID = matches[0]?.worker_task_id ?? "";
              return matches.length;
            },
            { timeout: 120_000 },
          )
          .toBe(1);
        await waitForLatestSessionDone(apiClient, dependentID, 1, "Dependent worker admitted");
        const acceptedHistory = await apiClient.rawRequest(
          "GET",
          `/api/v1/workspaces/${seedData.workspaceId}/agent-projects/${projectId}/history`,
        );
        expect(acceptedHistory.ok).toBeTruthy();
        const artifactID = (await acceptedHistory.json()).items[0].preserved_artifacts[0].id;
        await testPage.goto(`/t/${dependentID}`);
        const dependentPage = new SessionPage(testPage);
        await dependentPage.waitForLoad();
        await dependentPage.sendMessageViaButton(
          `e2e:mcp:kandev:read_agent_project_launch_input_kandev(${JSON.stringify({ artifact_id: artifactID })})`,
        );
        await expect
          .poll(
            async () => {
              const { sessions } = await apiClient.listTaskSessions(dependentID);
              return JSON.stringify(
                await Promise.all(sessions.map(({ id }) => apiClient.listSessionMessages(id))),
              );
            },
            { timeout: 60_000 },
          )
          .toContain("preserve exact synthetic bytes");
        await waitForLatestSessionDone(apiClient, dependentID, 1, "Dependent input read completed");
        await testPage.goto(`/t/${project.main_task_id}`);
        await coordinator.waitForLoad();

        await launchTool(
          { action: "dispatch", request_id: launchRequestId },
          "Already claimed; no new launch was attempted",
        );
        expect(
          (await readLifecycleProject(apiClient, seedData.workspaceId, projectId)).workers.filter(
            (item) => item.title === dependentTitle,
          ),
        ).toHaveLength(1);
        const deleted = await apiClient.rawRequest(
          "DELETE",
          `/api/v1/workspaces/${seedData.workspaceId}/agent-projects/${projectId}?discard_worktree_changes=true&delete_context=true`,
        );
        expect(deleted.ok, await deleted.text()).toBeTruthy();
        await expect
          .poll(async () => (await projectList()).some((item) => item.id === projectId))
          .toBe(false);
        projectId = "";
        expect(await fs.readFile(path.join(sourcePath, "original.txt"), "utf8")).toBe("original");
        expect(await fs.readFile(path.join(sourcePath, "shared.txt"), "utf8")).toBe(
          "worker wrote shared fixture",
        );
      }
    } finally {
      await fixture.cleanup(projectId || undefined);
    }
  });
}
