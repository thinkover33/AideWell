/**
 * AideWell retains upstream catalog keys and compatibility names.
 * Rebrand only static display values, before user or provider data is interpolated.
 * Keep literal paths, commands, repository names, and the legacy upstream
 * contribution workflow (which still targets kdlbs/kandev) intact.
 */
const DISPLAY_BRAND = /(?<![A-Za-z0-9_.\/@-])(?:Kandev|KanDev|kandev)(?![A-Za-z0-9_\/@]|\.[A-Za-z0-9]|-office-config)/g;

const UPSTREAM_KEYS = new Set([
  "configSyncRepoNamePlaceholder",
  "kandevIsOpenSourceAndYou",
  "minKandevVersion",
  "requiresVersion",
  "describeABugYouHitOr",
  "bootsASecondaryKandevDevInstance",
  "preparingKandevRepository",
  "preparingKandevRepositoryInBackground",
  "yourAgentImplementsItInThe",
  "youVerifyAndTestTheChange",
  "theAgentForksKandevToYourAccount",
  "readOnlyManagedByImproveKandev",
  "workflowsReadOnlyImprove",
  "repositoriesReadOnlyImprove",
]);

function retainsUpstreamName(key: string, value: string): boolean {
  return UPSTREAM_KEYS.has(key) || /improve(?:Kandev|Workspace|Step)/i.test(key) ||
    value.includes("kdlbs/kandev") || value.includes("Improve Kandev");
}

export function brandProductMessages(
  namespace: string,
  messages: Record<string, unknown>,
): Record<string, unknown> {
  return Object.fromEntries(
    Object.entries(messages).map(([key, value]) => {
      if (typeof value !== "string" || retainsUpstreamName(key, value)) return [key, value];
      // Storage locations and shell commands are part of the public contract,
      // rather than product copy. The regex retains path/identifier components.
      if (namespace === "task" && key.startsWith("workspaceSourcePlacementKandev")) return [key, value];
      return [key, value.replace(DISPLAY_BRAND, "AideWell")];
    }),
  );
}
