// S2: reproduce how the VS Code extension launches claudeCode.claudeProcessWrapper
// (spawn(wrapper, [bundledClaude, ...args], {cwd, env, stdio: pipe, windowsHide: true}), no shell).
// usage: node s2_spawn.js <bin dir>   — prints RESULT lines, always exits 0.
const { spawn } = require("child_process");
const fs = require("fs");
const os = require("os");
const path = require("path");

const bin = process.argv[2];
const exe = process.platform === "win32" ? ".exe" : "";
const router = path.join(bin, "router" + exe);
const stub = path.join(bin, "claude-stub" + exe);
const tmp = fs.mkdtempSync(path.join(os.tmpdir(), "klauds-s2-"));
const result = (probe, ok, detail = {}) =>
  console.log("RESULT " + JSON.stringify({ spike: "S2", probe, ok, os: process.platform, ...detail }));

function run(command, args, extraEnv) {
  return new Promise((resolve) => {
    let child;
    try {
      child = spawn(command, args, {
        cwd: tmp, env: { ...process.env, ...extraEnv }, stdio: ["pipe", "pipe", "pipe"], windowsHide: true,
      });
    } catch (e) {
      resolve({ spawnError: e.code || String(e) });
      return;
    }
    let stderr = "";
    child.stderr.on("data", (d) => (stderr += d));
    child.on("error", (e) => resolve({ spawnError: e.code || String(e) }));
    child.on("close", (code) => resolve({ code, stderr, child }));
    child.stdin.end();
  });
}

const stubReport = (stderr) => {
  const line = (stderr || "").split(/\r?\n/).find((l) => l.startsWith("STUB "));
  return line ? JSON.parse(line.slice(5)) : null;
};

(async () => {
  const args = ["--output-format", "stream-json", "a b", 'quo"te', "x\\y"];
  const acct = path.join(tmp, "acct");
  const r = await run(router, [stub, ...args], { STUB_EXIT: "7", KLAUDS_SPIKE_CONFIG_DIR: acct });
  const rep = stubReport(r.stderr);
  result("exe-wrapper", !!rep && r.code === 7 && JSON.stringify(rep.argv.slice(1)) === JSON.stringify(args)
    && rep.env.CLAUDE_CONFIG_DIR === acct && fs.realpathSync(rep.cwd) === fs.realpathSync(tmp),
    { code: r.code, spawnError: r.spawnError, argv: rep && rep.argv, env: rep && rep.env, cwd: rep && rep.cwd });

  if (process.platform === "win32") {
    const cmdWrapper = path.join(tmp, "wrapper.cmd");
    fs.writeFileSync(cmdWrapper, `@"${router}" %*\r\n`);
    const c = await run(cmdWrapper, [stub, "--x"], {});
    result("cmd-wrapper-refused", c.spawnError === "EINVAL", { spawnError: c.spawnError, code: c.code });
  }

  // The extension stops a session with child.kill(); on Windows that is TerminateProcess on the wrapper only.
  const pidfile = path.join(tmp, "stub.pid");
  const child = spawn(router, [stub], {
    cwd: tmp, env: { ...process.env, STUB_MODE: "sleep", STUB_PIDFILE: pidfile }, stdio: "pipe", windowsHide: true,
  });
  for (let i = 0; i < 100 && !fs.existsSync(pidfile); i++) await new Promise((r) => setTimeout(r, 100));
  const stubPid = fs.existsSync(pidfile) ? Number(fs.readFileSync(pidfile, "utf8")) : null;
  child.kill();
  await new Promise((r) => setTimeout(r, 2000));
  let alive = null;
  if (stubPid) {
    try { process.kill(stubPid, 0); alive = true; } catch { alive = false; }
    if (alive) try { process.kill(stubPid); } catch {}
  }
  result("kill-wrapper-kills-claude", alive === false, { routerPid: child.pid, stubPid, stubAliveAfterKill: alive });
  fs.rmSync(tmp, { recursive: true, force: true });
})();
