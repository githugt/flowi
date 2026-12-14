import * as vscode from "vscode";
import { execFile } from "node:child_process";
import * as fs from "node:fs";
import * as path from "node:path";
import { classify, lensLine, parseValidateOutput, problemText, refFor, runArgs, sendArgs, validateArgs, zeroBased } from "./parse";

interface Result { code: number | null; stdout: string; stderr: string; spawnError?: string }

function cfg() {
  const c = vscode.workspace.getConfiguration("flowi");
  return {
    bin: c.get<string>("binaryPath") || "flowi",
    env: c.get<string>("defaultEnvironment") || "",
    onSave: c.get<boolean>("validateOnSave") ?? true,
    runOutput: c.get<string>("runOutput") || "text",
  };
}

function exec(args: string[], cwd: string): Promise<Result> {
  return new Promise((resolve) => {
    execFile(cfg().bin, args, { cwd, maxBuffer: 64 * 1024 * 1024 }, (err, stdout, stderr) => {
      if (err && (err as NodeJS.ErrnoException).code === "ENOENT") {
        resolve({ code: null, stdout, stderr, spawnError: `cannot start "${cfg().bin}": set flowi.binaryPath` });
        return;
      }
      const code = err ? (typeof (err as { code?: unknown }).code === "number" ? (err as { code: number }).code : 1) : 0;
      resolve({ code, stdout, stderr });
    });
  });
}

/** The collection root: nearest ancestor with flowi.yaml, else the workspace folder. */
function collectionRoot(file: string): string {
  let dir = path.dirname(file);
  for (;;) {
    if (fs.existsSync(path.join(dir, "flowi.yaml"))) return dir;
    const up = path.dirname(dir);
    if (up === dir) break;
    dir = up;
  }
  return vscode.workspace.getWorkspaceFolder(vscode.Uri.file(file))?.uri.fsPath ?? path.dirname(file);
}

let diagnostics: vscode.DiagnosticCollection;
let channel: vscode.OutputChannel;

class Lenses implements vscode.CodeLensProvider {
  provideCodeLenses(doc: vscode.TextDocument): vscode.CodeLens[] {
    const kind = classify(doc.fileName);
    if (kind === "other") return [];
    const line = lensLine(doc.getText());
    const range = new vscode.Range(line, 0, line, 0);
    return [new vscode.CodeLens(range, kind === "request"
      ? { title: "$(play) Send", command: "flowi.send", arguments: [doc.uri] }
      : { title: "$(play) Run", command: "flowi.run", arguments: [doc.uri] })];
  }
}

async function target(arg: vscode.Uri | undefined): Promise<vscode.Uri | undefined> {
  return arg ?? vscode.window.activeTextEditor?.document.uri;
}

async function sendOrRun(uri: vscode.Uri | undefined, want: "request" | "flow"): Promise<void> {
  const u = await target(uri);
  if (!u) return;
  const kind = classify(u.fsPath);
  const ref = kind === want ? refFor(u.fsPath, kind) : undefined;
  if (!ref) {
    void vscode.window.showWarningMessage(`Flowi: this file is not a ${want} inside a requests/ or flows/ folder.`);
    return;
  }
  const c = cfg();
  const args = want === "request" ? sendArgs(ref, c.env) : runArgs(ref, c.env, c.runOutput);
  channel.show(true);
  channel.appendLine(`$ ${c.bin} ${args.join(" ")}`);
  const r = await vscode.window.withProgress({ location: vscode.ProgressLocation.Notification, title: `Flowi: ${want === "request" ? "sending" : "running"} ${ref}` },
    () => exec(args, collectionRoot(u.fsPath)));
  if (r.spawnError) { channel.appendLine(r.spawnError); void vscode.window.showErrorMessage(r.spawnError); return; }
  channel.append(r.stdout);
  if (r.stderr) channel.append(r.stderr);
  channel.appendLine(`exit ${r.code}\n`);
}

async function validate(uri: vscode.Uri | undefined): Promise<void> {
  const u = await target(uri);
  if (!u) return;
  const root = collectionRoot(u.fsPath);
  const r = await exec(validateArgs(root, cfg().env), root);
  if (r.spawnError) { void vscode.window.showErrorMessage(r.spawnError); return; }
  diagnostics.clear();
  const byFile = new Map<string, vscode.Diagnostic[]>();
  for (const d of parseValidateOutput(r.stdout)) {
    const file = d.file ? path.resolve(root, d.file) : u.fsPath;
    const [line, col] = zeroBased(d);
    const diag = new vscode.Diagnostic(new vscode.Range(line, col, line, Math.max(col, 1000)), problemText(d),
      d.severity === "error" ? vscode.DiagnosticSeverity.Error : vscode.DiagnosticSeverity.Warning);
    diag.code = d.code;
    diag.source = "flowi";
    const list = byFile.get(file) ?? [];
    list.push(diag);
    byFile.set(file, list);
  }
  for (const [f, list] of byFile) diagnostics.set(vscode.Uri.file(f), list);
  if (byFile.size === 0 && r.code !== 0 && r.code !== null) {
    channel.appendLine(`flowi validate exit ${r.code}\n${r.stderr}`);
  }
}

export function activate(ctx: vscode.ExtensionContext): void {
  diagnostics = vscode.languages.createDiagnosticCollection("flowi");
  channel = vscode.window.createOutputChannel("Flowi");
  const sel: vscode.DocumentSelector = [{ pattern: "**/*.req.yaml" }, { pattern: "**/*.arazzo.yaml" }, { pattern: "**/*.flow.yaml" }];
  ctx.subscriptions.push(
    diagnostics, channel,
    vscode.languages.registerCodeLensProvider(sel, new Lenses()),
    vscode.commands.registerCommand("flowi.send", (u?: vscode.Uri) => sendOrRun(u, "request")),
    vscode.commands.registerCommand("flowi.run", (u?: vscode.Uri) => sendOrRun(u, "flow")),
    vscode.commands.registerCommand("flowi.validate", (u?: vscode.Uri) => validate(u)),
    vscode.workspace.onDidSaveTextDocument((doc) => {
      if (cfg().onSave && doc.fileName.endsWith(".yaml") && (classify(doc.fileName) !== "other" || /(^|[\\/])(flowi|_folder)\.yaml$/.test(doc.fileName))) {
        void validate(doc.uri);
      }
    }),
  );
}

export function deactivate(): void {}
