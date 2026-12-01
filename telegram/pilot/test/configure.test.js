import assert from "node:assert/strict";
import { mkdir, mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { sep } from "node:path";
import { pathToFileURL } from "node:url";
import { test } from "node:test";
import { writeCloudConfig } from "../configure.js";

test("configuration migration removes the old module and leaves a valid Serverless name", async t => {
  const dir = await mkdtemp(tmpdir() + sep + "xkeen-pilot-config-");
  t.after(() => rm(dir, { recursive: true, force: true }));
  const root = pathToFileURL(dir + sep);
  const config = { operatorUserId: 101, operatorBotId: 102, agentBotId: 103 };
  const source = "export default " + JSON.stringify(config, null, 2) + "\n";
  const legacy = new URL("tgcloud/lib/config.local.js", root);
  const current = new URL("tgcloud/lib/config.js", root);
  await mkdir(new URL("tgcloud/lib/", root), { recursive: true });

  await writeFile(legacy, "operator-edited\n");
  await assert.rejects(writeCloudConfig(config, root), { message: "modified-legacy-config" });
  assert.equal(await readFile(legacy, "utf8"), "operator-edited\n");

  await writeFile(legacy, source);
  await writeCloudConfig(config, root);
  await assert.rejects(readFile(legacy), { code: "ENOENT" });
  await writeCloudConfig(config, root);
  assert.equal(await readFile(current, "utf8"), source);
});
