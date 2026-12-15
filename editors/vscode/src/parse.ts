// Pure helpers: no vscode import, so they can be unit-tested with plain mocha.

export type FileKind = "request" | "flow" | "other";

export interface FlowiDiagnostic {
  code: string;
  severity: string; // "error" | "warning" | ...
  file: string;
  line: number; // 1-based, 0 when unknown
  column: number; // 1-based, 0 when unknown
  path?: string;
  message: string;
  hint?: string;
}

/** Classifies a file by name: requests are *.req.yaml, flows are *.arazzo.yaml (or *.flow.yaml). */
export function classify(fileName: string): FileKind {
  const n = fileName.replace(/\\/g, "/");
  if (n.endsWith(".req.yaml")) return "request";
  if (n.endsWith(".arazzo.yaml") || n.endsWith(".flow.yaml")) return "flow";
  return "other";
}

/** The reference `flowi send`/`flowi run` accept: the path below the last requests/ or flows/ folder. */
export function refFor(fileName: string, kind: FileKind): string | undefined {
  const n = fileName.replace(/\\/g, "/");
  const dir = kind === "request" ? "requests/" : kind === "flow" ? "flows/" : "";
  if (!dir) return undefined;
  const at = n.lastIndexOf("/" + dir);
  const rest = at >= 0 ? n.slice(at + 1 + dir.length) : n.startsWith(dir) ? n.slice(dir.length) : undefined;
  return rest && rest.length > 0 ? rest : undefined;
}

/** Parses the NDJSON that `flowi validate --output json` writes to stdout. Unparseable lines are skipped. */
export function parseValidateOutput(stdout: string): FlowiDiagnostic[] {
  const out: FlowiDiagnostic[] = [];
  for (const raw of stdout.split(/\r?\n/)) {
    const line = raw.trim();
    if (!line.startsWith("{")) continue;
    let o: Record<string, unknown>;
    try {
      o = JSON.parse(line) as Record<string, unknown>;
    } catch {
      continue;
    }
    if (typeof o.code !== "string" || typeof o.message !== "string") continue;
    out.push({
      code: o.code,
      severity: typeof o.severity === "string" ? o.severity : "error",
      file: typeof o.file === "string" ? o.file : "",
      line: typeof o.line === "number" ? o.line : 0,
      column: typeof o.column === "number" ? o.column : 0,
      path: typeof o.path === "string" ? o.path : undefined,
      message: o.message,
      hint: typeof o.hint === "string" && o.hint ? o.hint : undefined,
    });
  }
  return out;
}

/** Zero-based [line, column] for the VS Code Range of a diagnostic. */
export function zeroBased(d: FlowiDiagnostic): [number, number] {
  return [Math.max(d.line - 1, 0), Math.max(d.column - 1, 0)];
}

/** Message shown in the Problems panel: the message plus the hint, when there is one. */
export function problemText(d: FlowiDiagnostic): string {
  return d.hint ? `${d.message} (${d.hint})` : d.message;
}

/** Returns the first line of a YAML document that is not blank or a comment: where a CodeLens sits. */
export function lensLine(text: string): number {
  const lines = text.split(/\r?\n/);
  for (let i = 0; i < lines.length; i++) {
    const t = lines[i].trim();
    if (t !== "" && !t.startsWith("#") && t !== "---") return i;
  }
  return 0;
}

/** Arguments for `flowi validate` (collection dir) as JSON. */
export function validateArgs(dir: string, env: string): string[] {
  const a = ["validate", "--output", "json", "--color", "never"];
  if (env) a.push("--env", env);
  a.push(dir);
  return a;
}

export function sendArgs(ref: string, env: string): string[] {
  const a = ["send", ref, "--headers", "--color", "never"];
  if (env) a.push("--env", env);
  return a;
}

export function runArgs(ref: string, env: string, output: string): string[] {
  const a = ["run", ref, "--color", "never"];
  if (output === "json") a.push("--output", "json");
  if (env) a.push("--env", env);
  return a;
}
