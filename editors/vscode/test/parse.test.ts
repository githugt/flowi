import * as assert from "node:assert";
import { classify, lensLine, parseValidateOutput, problemText, refFor, runArgs, sendArgs, validateArgs, zeroBased } from "../src/parse";

describe("classify and refFor", () => {
  it("recognises requests and flows", () => {
    assert.strictEqual(classify("/w/c/requests/auth/login.req.yaml"), "request");
    assert.strictEqual(classify("C:\\w\\flows\\a.arazzo.yaml"), "flow");
    assert.strictEqual(classify("/w/flowi.yaml"), "other");
  });
  it("takes the path below the last requests/ folder", () => {
    assert.strictEqual(refFor("/w/requests/c/requests/auth/login.req.yaml", "request"), "auth/login.req.yaml");
    assert.strictEqual(refFor("/w/c/flows/billing/refund.arazzo.yaml", "flow"), "billing/refund.arazzo.yaml");
    assert.strictEqual(refFor("/w/c/other/login.req.yaml", "request"), undefined);
  });
});

describe("parseValidateOutput", () => {
  const out = [
    '{"code":"FLW-REQ-001","severity":"error","file":"requests/a.req.yaml","line":3,"column":5,"message":"bad","hint":"fix it"}',
    "not json",
    '{"code":"FLW-X","severity":"warning","file":"","line":0,"column":0,"message":"w"}',
    '{"nocode":true}',
  ].join("\n");
  it("reads NDJSON and skips noise", () => {
    const ds = parseValidateOutput(out);
    assert.strictEqual(ds.length, 2);
    assert.strictEqual(ds[0].code, "FLW-REQ-001");
    assert.deepStrictEqual(zeroBased(ds[0]), [2, 4]);
    assert.deepStrictEqual(zeroBased(ds[1]), [0, 0]);
    assert.strictEqual(problemText(ds[0]), "bad (fix it)");
    assert.strictEqual(problemText(ds[1]), "w");
  });
  it("handles empty output", () => assert.deepStrictEqual(parseValidateOutput(""), []));
});

describe("lensLine and args", () => {
  it("skips comments and blanks", () => assert.strictEqual(lensLine("# c\n\nid: x\n"), 2));
  it("builds arguments", () => {
    assert.deepStrictEqual(validateArgs("/c", "dev").slice(-3), ["--env", "dev", "/c"]);
    assert.ok(sendArgs("a", "").includes("--headers"));
    assert.ok(runArgs("f", "", "json").includes("json"));
    assert.ok(!runArgs("f", "", "text").includes("--output"));
  });
});
