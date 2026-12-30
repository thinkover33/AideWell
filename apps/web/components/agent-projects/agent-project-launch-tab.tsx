"use client";

import { useEffect, useState } from "react";
import { Badge } from "@kandev/ui/badge";
import { Button } from "@kandev/ui/button";
import { Input } from "@kandev/ui/input";
import { useTranslation } from "react-i18next";
import {
  listAgentProjectLaunches,
  manageAgentProjectLaunch,
} from "@/lib/api/domains/agent-projects-api";
import type {
  AgentProject,
  AgentProjectLaunchAction,
  AgentProjectLaunchIntent,
} from "@/lib/types/http-agent-projects";
import { generateUUID } from "@/lib/utils";

function launchStatus(intent: AgentProjectLaunchIntent) {
  if (intent.state === "claimed") return intent.start_admitted_at ? "admitted" : "uncertain";
  return intent.state;
}

export function ProjectLaunchTab({
  workspaceId,
  project,
  onOpenWorker,
}: {
  workspaceId: string;
  project: AgentProject;
  onOpenWorker: (taskId: string) => void;
}) {
  const { t } = useTranslation();
  const [items, setItems] = useState<AgentProjectLaunchIntent[] | null>(null);
  const [cursor, setCursor] = useState("");
  const [next, setNext] = useState("");
  const [serial, setSerial] = useState(0);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [loadFailed, setLoadFailed] = useState(false);
  const [notice, setNotice] = useState("");
  const [creating, setCreating] = useState(false);
  const [requestId, setRequestId] = useState(generateUUID);
  const [title, setTitle] = useState("");
  const [prompt, setPrompt] = useState("");
  const [tier, setTier] = useState<"economy" | "frontier">("economy");
  const [selected, setSelected] = useState<Record<string, string>>({});
  const workers = project.workers ?? [];
  const archived = Boolean(project.archived_at);
  const nameOf = (id: string) =>
    workers.find((worker) => worker.worker_task_id === id)?.title ?? id;
  useEffect(() => {
    let active = true;
    const controller = new AbortController();
    setItems(null);
    setLoadFailed(false);
    void listAgentProjectLaunches(workspaceId, project.id, cursor, {
      init: { signal: controller.signal },
    })
      .then((data) => {
        if (active) {
          setItems(data.intents ?? []);
          setNext(data.next_cursor ?? "");
        }
      })
      .catch(() => {
        if (active) setLoadFailed(true);
      });
    return () => {
      active = false;
      controller.abort();
    };
  }, [workspaceId, project.id, cursor, serial]);
  const refresh = () => setSerial((value) => value + 1);
  const run = async (payload: AgentProjectLaunchAction) => {
    setBusy(true);
    setError("");
    setNotice("");
    try {
      const result = await manageAgentProjectLaunch(workspaceId, project.id, payload);
      if (result.message) setNotice(result.message);
      if (payload.action === "queue") {
        setCreating(false);
        setTitle("");
        setPrompt("");
        setSelected({});
        setRequestId(generateUUID());
        setCursor("");
      }
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : t("projects:launchActionFailed"));
    } finally {
      setBusy(false);
      refresh();
    }
  };
  const deps = Object.entries(selected).map(([worker_task_id, paths]) => ({
    worker_task_id,
    required_paths: paths
      .split("\n")
      .map((value) => value.trim())
      .filter(Boolean),
  }));
  return (
    <section className="space-y-4 py-4">
      <p className="text-sm text-muted-foreground">{t("projects:launchExplanation")}</p>
      <div className="flex flex-wrap gap-2">
        <Button
          variant="outline"
          onClick={() => {
            setError("");
            refresh();
          }}
          disabled={busy}
        >
          {t("projects:launchRefresh")}
        </Button>
        {!archived && (
          <Button
            variant="outline"
            onClick={() => setCreating(!creating)}
            disabled={busy || workers.length === 0}
          >
            {t(creating ? "projects:launchHideForm" : "projects:launchNew")}
          </Button>
        )}
      </div>
      {creating && !archived && (
        <form
          className="space-y-3 rounded-md border p-3"
          onSubmit={(event) => {
            event.preventDefault();
            if (!busy && title.trim() && prompt.trim() && deps.length)
              void run({
                action: "queue",
                request_id: requestId,
                worker: { title: title.trim(), prompt: prompt.trim(), tier },
                dependencies: deps,
              });
          }}
        >
          <label className="block space-y-1 text-sm">
            <span>{t("projects:launchTitle")}</span>
            <Input
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              required
              maxLength={256}
              disabled={busy}
            />
          </label>
          <label className="block space-y-1 text-sm">
            <span>{t("projects:launchPrompt")}</span>
            <textarea
              className="min-h-24 w-full rounded-md border bg-background p-2"
              value={prompt}
              onChange={(e) => setPrompt(e.target.value)}
              required
              disabled={busy}
            />
          </label>
          <label className="block space-y-1 text-sm">
            <span>{t("projects:launchTier")}</span>
            <select
              className="w-full rounded-md border bg-background p-2"
              value={tier}
              onChange={(e) => setTier(e.target.value === "frontier" ? "frontier" : "economy")}
              disabled={busy}
            >
              <option value="economy">{t("projects:workerTierEconomy")}</option>
              <option value="frontier">{t("projects:workerTierFrontier")}</option>
            </select>
          </label>
          <fieldset className="space-y-2">
            <legend className="text-sm font-medium">{t("projects:launchDependencies")}</legend>
            {workers.map((worker) => {
              const id = worker.worker_task_id;
              const checked = Object.hasOwn(selected, id);
              return (
                <div key={id} className="rounded border p-2">
                  <label className="flex items-center gap-2 text-sm">
                    <input
                      type="checkbox"
                      checked={checked}
                      disabled={busy}
                      onChange={(e) => {
                        setSelected((previous) => {
                          const copy = { ...previous };
                          if (e.target.checked) copy[id] = "";
                          else delete copy[id];
                          return copy;
                        });
                      }}
                    />
                    <span>
                      {worker.title} · {worker.review_state}
                    </span>
                  </label>
                  {checked && (
                    <label className="mt-2 block space-y-1 text-xs">
                      <span>{t("projects:launchRequiredPaths")}</span>
                      <textarea
                        className="w-full rounded border bg-background p-2"
                        value={selected[id]}
                        onChange={(e) =>
                          setSelected((previous) => ({ ...previous, [id]: e.target.value }))
                        }
                        disabled={busy}
                      />
                    </label>
                  )}
                </div>
              );
            })}
          </fieldset>
          <Button
            type="submit"
            disabled={busy || !title.trim() || !prompt.trim() || deps.length === 0}
          >
            {t("projects:launchQueue")}
          </Button>
        </form>
      )}
      {(error || loadFailed) && (
        <p role="alert" className="text-sm text-destructive break-words">
          {error || t("projects:launchLoadFailed")}
        </p>
      )}
      {notice && (
        <p role="status" className="text-sm text-muted-foreground break-words">
          {notice}
        </p>
      )}
      {items === null && !error && !loadFailed && <p role="status">{t("common:loading")}</p>}
      {items?.length === 0 && (
        <p className="text-sm text-muted-foreground">{t("projects:launchEmpty")}</p>
      )}
      {items?.map((intent) => (
        <article
          key={intent.request_id}
          data-testid={`project-launch-${intent.request_id}`}
          className="space-y-3 rounded-md border p-3"
        >
          <div className="flex flex-wrap items-center gap-2">
            <h3 className="font-medium break-words">{intent.request.title}</h3>
            <Badge variant="outline">{t(`projects:launchStatus.${launchStatus(intent)}`)}</Badge>
          </div>
          <p className="whitespace-pre-wrap break-words text-sm">{intent.request.prompt}</p>
          <p className="break-all text-xs text-muted-foreground">
            {intent.request_id} · {new Date(intent.created_at).toLocaleString()}
          </p>
          <h4 className="text-sm font-medium">{t("projects:launchDependencies")}</h4>
          <ul className="space-y-1 text-sm">
            {intent.dependencies.map((dep) => (
              <li key={dep.worker_task_id} className="break-words">
                {nameOf(dep.worker_task_id)}
                {dep.required_paths?.length ? (
                  <p className="text-xs text-muted-foreground">{dep.required_paths.join(", ")}</p>
                ) : null}
              </li>
            ))}
          </ul>
          {intent.manifest?.length > 0 && (
            <div className="space-y-2">
              <h4 className="text-sm font-medium">{t("projects:launchPinnedEvidence")}</h4>
              {intent.manifest.map((item) => {
                const current = workers.find(
                  (worker) => worker.worker_task_id === item.worker_task_id,
                );
                const superseded =
                  current &&
                  (current.generation !== item.generation ||
                    current.latest_report_id !== item.report_id);
                return (
                  <div className="rounded border p-2 text-sm" key={item.report_id}>
                    <div className="flex flex-wrap items-center gap-2">
                      <span>
                        {nameOf(item.worker_task_id)} ·{" "}
                        {t("projects:revision", { generation: item.generation })}
                      </span>
                      {superseded && (
                        <Badge variant="outline">{t("projects:launchSuperseded")}</Badge>
                      )}
                      {!current && (
                        <Badge variant="outline">{t("projects:launchCurrentUnknown")}</Badge>
                      )}
                    </div>
                    <p className="break-all text-xs text-muted-foreground">{item.report_id}</p>
                    <p className="whitespace-pre-wrap break-words">
                      {item.summary}
                      {item.summary_truncated ? "…" : ""}
                    </p>
                    {item.artifacts?.map((artifact) => (
                      <p key={artifact.id} className="break-all text-xs">
                        {artifact.source_path} · SHA256 {artifact.sha256}
                      </p>
                    ))}
                  </div>
                );
              })}
            </div>
          )}
          <div className="flex flex-wrap gap-2">
            {intent.state === "queued" && !archived && (
              <>
                <Button
                  disabled={busy}
                  onClick={() => void run({ action: "dispatch", request_id: intent.request_id })}
                >
                  {t("projects:launchDispatch")}
                </Button>
                <Button
                  variant="outline"
                  disabled={busy}
                  onClick={() => void run({ action: "cancel", request_id: intent.request_id })}
                >
                  {t("projects:launchCancel")}
                </Button>
              </>
            )}
            {intent.state === "claimed" && !intent.start_admitted_at && !archived && (
              <Button
                variant="outline"
                disabled={busy}
                onClick={() => void run({ action: "reconcile", request_id: intent.request_id })}
              >
                {t("projects:launchReconcile")}
              </Button>
            )}
            {intent.worker_task_id && (
              <Button variant="outline" onClick={() => onOpenWorker(intent.worker_task_id!)}>
                {t("projects:launchOpenWorker")}
              </Button>
            )}
          </div>
          {intent.state === "claimed" && !intent.start_admitted_at && (
            <p className="text-sm text-muted-foreground">{t("projects:launchUnknownHelp")}</p>
          )}
        </article>
      ))}
      {(cursor || next) && (
        <div className="flex flex-wrap gap-2">
          {cursor && (
            <Button variant="outline" disabled={busy} onClick={() => setCursor("")}>
              {t("projects:launchFirstPage")}
            </Button>
          )}
          {next && (
            <Button variant="outline" disabled={busy} onClick={() => setCursor(next)}>
              {t("projects:launchNextPage")}
            </Button>
          )}
        </div>
      )}
    </section>
  );
}
