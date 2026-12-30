"use client";

import { useEffect, useState } from "react";
import { Button } from "@kandev/ui/button";
import { Input } from "@kandev/ui/input";
import { Badge } from "@kandev/ui/badge";
import { useTranslation } from "react-i18next";
import { searchAgentProjectMemory } from "@/lib/api/domains/agent-projects-api";
import type { AgentProjectMemoryResult } from "@/lib/types/http-agent-projects";

type Search = { q?: string; key?: string; before_revision?: number };

export function ProjectMemoryTab({
  workspaceId,
  projectId,
}: {
  workspaceId: string;
  projectId: string;
}) {
  const { t } = useTranslation();
  const [input, setInput] = useState("");
  const [search, setSearch] = useState<Search>({});
  const [result, setResult] = useState<AgentProjectMemoryResult | null>(null);
  const [error, setError] = useState(false);
  useEffect(() => {
    let active = true;
    setResult(null);
    setError(false);
    const controller = new AbortController();
    void searchAgentProjectMemory(workspaceId, projectId, search, {
      init: { signal: controller.signal },
    })
      .then((data) => {
        if (active) setResult(data);
      })
      .catch(() => {
        if (active) setError(true);
      });
    return () => {
      active = false;
      controller.abort();
    };
  }, [workspaceId, projectId, search]);
  const recordHistory = Boolean(search.key);
  return (
    <section className="space-y-4 py-4">
      <p className="text-sm text-muted-foreground">{t("projects:memoryExplanation")}</p>
      <form
        className="flex gap-2"
        onSubmit={(event) => {
          event.preventDefault();
          setSearch({ q: input.trim() });
        }}
      >
        <Input
          aria-label={t("projects:memoryQuery")}
          value={input}
          onChange={(e) => setInput(e.target.value)}
          maxLength={128}
        />
        <Button type="submit">{t("projects:memorySearch")}</Button>
      </form>
      {recordHistory && (
        <div className="flex items-center gap-2 text-sm">
          <Button variant="outline" onClick={() => setSearch({ q: input.trim() })}>
            {t("projects:memoryBack")}
          </Button>
          <code>{search.key}</code>
        </div>
      )}
      {error && (
        <p role="alert" className="text-sm text-destructive">
          {t("projects:memoryLoadFailed")}
        </p>
      )}
      {!error && !result && (
        <p role="status" className="text-sm">
          {t("common:loading")}
        </p>
      )}
      {result && (
        <>
          <h3 className="font-medium">
            {t(recordHistory ? "projects:memoryRevisionHistory" : "projects:memoryCurrent")}
          </h3>
          {result.records.length === 0 && (
            <p className="text-sm text-muted-foreground">{t("projects:memoryEmpty")}</p>
          )}
          {result.records.map((record) => (
            <article
              key={`${record.key}:${record.revision}`}
              className="space-y-2 rounded-md border p-3"
            >
              <div className="flex flex-wrap items-center gap-2">
                <h4 className="font-medium">{record.title}</h4>
                <Badge variant="outline">{t(`projects:memoryKinds.${record.kind}`)}</Badge>
              </div>
              <p className="whitespace-pre-wrap break-words text-sm">{record.content}</p>
              <p className="break-all text-xs text-muted-foreground">
                {record.key} · {t("projects:revision", { generation: record.revision })} ·{" "}
                {new Date(record.created_at).toLocaleString()} · {record.author}
              </p>
              {record.source_report_id && (
                <p className="break-all text-xs text-muted-foreground">
                  {t("projects:memorySourceReport")}: {record.source_report_id}
                </p>
              )}
              {!recordHistory && (
                <Button variant="outline" size="sm" onClick={() => setSearch({ key: record.key })}>
                  {t("projects:memoryRevisionHistory")}
                </Button>
              )}
            </article>
          ))}
          {recordHistory && result.more_records && (
            <Button
              variant="outline"
              onClick={() =>
                setSearch({ key: search.key, before_revision: result.records.at(-1)?.revision })
              }
            >
              {t("projects:loadMoreHistory")}
            </Button>
          )}
          {!recordHistory && (
            <>
              {result.more_records && (
                <p className="text-xs text-muted-foreground">{t("projects:memoryNarrowSearch")}</p>
              )}
              <h3 className="font-medium">{t("projects:memoryAcceptedReports")}</h3>
              {result.accepted_reports.length === 0 && (
                <p className="text-sm text-muted-foreground">{t("projects:memoryEmpty")}</p>
              )}
              {result.accepted_reports.map((report) => (
                <article key={report.report_id} className="space-y-2 rounded-md border p-3">
                  <p className="whitespace-pre-wrap break-words text-sm">{report.summary}</p>
                  <p className="break-all text-xs text-muted-foreground">
                    {report.report_id} · {t("projects:revision", { generation: report.generation })}{" "}
                    · {new Date(report.accepted_at).toLocaleString()}
                  </p>
                  <a className="text-sm text-primary underline" href={report.history_link}>
                    {t("projects:openReport")}
                  </a>
                </article>
              ))}
              {result.more_reports && (
                <p className="text-xs text-muted-foreground">{t("projects:memoryNarrowSearch")}</p>
              )}
            </>
          )}
        </>
      )}
    </section>
  );
}
