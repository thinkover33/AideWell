"use client";

import { useState } from "react";
import { Button } from "@kandev/ui/button";
import { useTranslation } from "react-i18next";
import { downloadPreservedProjectArtifact } from "@/lib/api/domains/agent-projects-api";
import type { AgentProjectPreservedArtifact } from "@/lib/types/http-agent-projects";
import { triggerBlobDownload } from "@/lib/utils/file-download";

export function PreservedArtifactList({
  workspaceId,
  projectId,
  artifacts,
}: {
  workspaceId: string;
  projectId: string;
  artifacts: AgentProjectPreservedArtifact[];
}) {
  const { t } = useTranslation();
  const [busy, setBusy] = useState<string | null>(null);
  const [error, setError] = useState(false);
  if (!artifacts.length) return null;
  async function download(a: AgentProjectPreservedArtifact) {
    setError(false);
    setBusy(a.id);
    try {
      const blob = await downloadPreservedProjectArtifact(workspaceId, projectId, a.id);
      if (blob.size !== a.size) throw new Error("artifact length mismatch");
      triggerBlobDownload(blob, a.name);
    } catch {
      setError(true);
    } finally {
      setBusy(null);
    }
  }
  return (
    <div className="space-y-2">
      <h4 className="text-xs font-medium">{t("projects:preservedArtifacts")}</h4>
      {artifacts.map((a) => (
        <div key={a.id} className="rounded-md border p-2">
          <p className="break-all text-sm">{a.name}</p>
          <p className="break-all text-xs text-muted-foreground">
            {a.size} B · SHA256 {a.sha256}
          </p>
          <Button
            size="sm"
            variant="outline"
            disabled={busy !== null}
            onClick={() => void download(a)}
          >
            {t("projects:downloadPreservedArtifact")}
          </Button>
        </div>
      ))}
      {error && (
        <p role="alert" className="text-sm text-destructive">
          {t("projects:artifactDownloadFailed")}
        </p>
      )}
    </div>
  );
}
