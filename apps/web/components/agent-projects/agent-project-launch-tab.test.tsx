import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { AgentProject, AgentProjectLaunchIntent } from "@/lib/types/http-agent-projects";
import { ProjectLaunchTab } from "./agent-project-launch-tab";

const { list, manage } = vi.hoisted(() => ({ list: vi.fn(), manage: vi.fn() }));
vi.mock("react-i18next", () => ({ useTranslation: () => ({ t: (key: string) => key }) }));
vi.mock("@/lib/api/domains/agent-projects-api", () => ({
  listAgentProjectLaunches: list,
  manageAgentProjectLaunch: manage,
}));
const project = {
  id: "p",
  workers: [
    {
      worker_task_id: "parent",
      title: "Research evidence",
      review_state: "reviewable",
      generation: 2,
      latest_report_id: "new",
    },
  ],
} as AgentProject;
const queued: AgentProjectLaunchIntent = {
  project_id: "p",
  request_id: "q",
  request: { title: "Dependent", prompt: "Use evidence", tier: "economy" },
  dependencies: [{ worker_task_id: "parent", required_paths: ["result.txt"] }],
  manifest: [],
  state: "queued",
  created_at: 1000,
  claimed_at: 0,
};
const uncertain: AgentProjectLaunchIntent = {
  ...queued,
  request_id: "u",
  state: "claimed",
  claimed_at: 2000,
  manifest: [
    {
      worker_task_id: "parent",
      generation: 1,
      report_id: "old",
      summary: "Pinned old report",
      artifacts: [],
    },
  ],
};

describe("project launch operator tab", () => {
  afterEach(() => {
    cleanup();
    list.mockReset();
    manage.mockReset();
  });
  it("does not dispatch on list; explicit dispatch and reconcile use scoped distinct actions", async () => {
    list.mockResolvedValue({ intents: [queued, uncertain] });
    manage.mockResolvedValue({ message: "Checked" });
    render(<ProjectLaunchTab workspaceId="w" project={project} onOpenWorker={vi.fn()} />);
    await screen.findByText("projects:launchStatus.queued");
    expect(screen.getByText("projects:launchStatus.uncertain")).toBeTruthy();
    expect(screen.getByText("projects:launchSuperseded")).toBeTruthy();
    expect(manage).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole("button", { name: "projects:launchDispatch" }));
    await waitFor(() =>
      expect(manage).toHaveBeenCalledWith("w", "p", { action: "dispatch", request_id: "q" }),
    );
    await screen.findByText("projects:launchStatus.uncertain");
    fireEvent.click(screen.getByRole("button", { name: "projects:launchReconcile" }));
    await waitFor(() =>
      expect(manage).toHaveBeenCalledWith("w", "p", { action: "reconcile", request_id: "u" }),
    );
  });
  it("queues with selected prerequisite and exact artifact paths", async () => {
    list.mockResolvedValue({ intents: [] });
    manage.mockResolvedValue({ message: "Queued" });
    render(<ProjectLaunchTab workspaceId="w" project={project} onOpenWorker={vi.fn()} />);
    fireEvent.click(screen.getByRole("button", { name: "projects:launchNew" }));
    fireEvent.change(screen.getByLabelText("projects:launchTitle"), {
      target: { value: "Synthesis" },
    });
    fireEvent.change(screen.getByLabelText("projects:launchPrompt"), {
      target: { value: "Read results" },
    });
    fireEvent.click(screen.getByRole("checkbox", { name: /Research evidence/ }));
    fireEvent.change(screen.getByLabelText("projects:launchRequiredPaths"), {
      target: { value: "result.txt\n报告.md" },
    });
    fireEvent.click(screen.getByRole("button", { name: "projects:launchQueue" }));
    await waitFor(() =>
      expect(manage).toHaveBeenCalledWith("w", "p", {
        action: "queue",
        request_id: expect.any(String),
        worker: { title: "Synthesis", prompt: "Read results", tier: "economy" },
        dependencies: [{ worker_task_id: "parent", required_paths: ["result.txt", "报告.md"] }],
      }),
    );
  });
});
