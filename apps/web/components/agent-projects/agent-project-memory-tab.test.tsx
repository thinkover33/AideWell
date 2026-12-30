import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ProjectMemoryTab } from "./agent-project-memory-tab";

const { search } = vi.hoisted(() => ({ search: vi.fn() }));
vi.mock("react-i18next", () => ({ useTranslation: () => ({ t: (key: string) => key }) }));
vi.mock("@/lib/api/domains/agent-projects-api", () => ({ searchAgentProjectMemory: search }));

const record = {
  key: "gripper",
  revision: 2,
  kind: "fact",
  title: "夹爪 π₀.₅",
  content: "current",
  author: "coordinator:test",
  source_report_id: "report-1",
  created_at: 1000,
};
const result = {
  records: [record],
  accepted_reports: [],
  more_records: false,
  more_reports: false,
};

describe("project memory tab", () => {
  afterEach(() => {
    cleanup();
    search.mockReset();
  });
  it("searches scoped current records and reveals old revisions only by key", async () => {
    search
      .mockResolvedValueOnce(result)
      .mockResolvedValueOnce(result)
      .mockResolvedValueOnce({
        ...result,
        records: [record, { ...record, revision: 1, content: "old" }],
      });
    render(<ProjectMemoryTab workspaceId="ws-1" projectId="project-1" />);
    await screen.findByText("current");
    expect(screen.queryByText("old")).toBeNull();
    fireEvent.change(screen.getByLabelText("projects:memoryQuery"), { target: { value: "夹爪" } });
    fireEvent.click(screen.getByRole("button", { name: "projects:memorySearch" }));
    await waitFor(() =>
      expect(search).toHaveBeenCalledWith("ws-1", "project-1", { q: "夹爪" }, expect.anything()),
    );
    await screen.findByText("current");
    fireEvent.click(screen.getByRole("button", { name: "projects:memoryRevisionHistory" }));
    await waitFor(() =>
      expect(search).toHaveBeenCalledWith(
        "ws-1",
        "project-1",
        { key: "gripper" },
        expect.anything(),
      ),
    );
    expect(await screen.findByText("old")).toBeTruthy();
  });
  it("discards a delayed result from an earlier query", async () => {
    let resolve!: (value: unknown) => void;
    search
      .mockImplementationOnce(
        () =>
          new Promise((r) => {
            resolve = r;
          }),
      )
      .mockResolvedValueOnce({ ...result, records: [{ ...record, content: "new search" }] });
    render(<ProjectMemoryTab workspaceId="ws-1" projectId="project-1" />);
    fireEvent.change(screen.getByLabelText("projects:memoryQuery"), { target: { value: "new" } });
    fireEvent.click(screen.getByRole("button", { name: "projects:memorySearch" }));
    await screen.findByText("new search");
    resolve(result);
    await waitFor(() => expect(screen.queryByText("current")).toBeNull());
  });
});
