// S4: how Node and Bun (Claude Code runs on Bun) see a junction (Windows) or symlink (elsewhere) to a hub folder.
// usage: node|bun fs_junction.js   — prints RESULT lines, always exits 0.
const fs = require("fs");
const os = require("os");
const path = require("path");
const { execFileSync } = require("child_process");

const runtime = typeof Bun !== "undefined" ? "bun" : "node";
const root = fs.mkdtempSync(path.join(os.tmpdir(), "klauds-s4-"));
const target = path.join(root, "hub", "skills", "demo");
fs.mkdirSync(target, { recursive: true });
fs.writeFileSync(path.join(target, "SKILL.md"), "v1");
const link = path.join(root, "acct", "skills", "demo");
fs.mkdirSync(path.dirname(link), { recursive: true });
const kind = process.platform === "win32" ? "junction" : "symlink";
if (process.platform === "win32") execFileSync("cmd", ["/c", "mklink", "/J", link, target]);
else fs.symlinkSync(target, link);

const d = { spike: "S4", probe: `${runtime}-fs-${kind}`, os: process.platform, runtime };
try {
  d.lstatIsSymlink = fs.lstatSync(link).isSymbolicLink();
  d.statIsDir = fs.statSync(link).isDirectory();
  d.readdir = fs.readdirSync(path.dirname(link), { withFileTypes: true })
    .map((e) => ({ name: e.name, dir: e.isDirectory(), symlink: e.isSymbolicLink() }));
  d.realpath = fs.realpathSync(link);
  d.realpathNative = fs.realpathSync.native(link);
  d.readThrough = fs.readFileSync(path.join(link, "SKILL.md"), "utf8");
} catch (e) {
  d.error = String(e);
}

let events = 0;
let watcher;
try {
  watcher = fs.watch(link, () => events++);
} catch (e) {
  d.watchError = String(e);
}
setTimeout(() => fs.writeFileSync(path.join(target, "SKILL.md"), "v2"), 300);
setTimeout(() => {
  if (watcher) watcher.close();
  d.watchEventsThroughLink = events;
  d.ok = !d.error && d.readThrough === "v1" && d.statIsDir === true;
  console.log("RESULT " + JSON.stringify(d));
  fs.rmSync(root, { recursive: true, force: true });
}, 1500);
