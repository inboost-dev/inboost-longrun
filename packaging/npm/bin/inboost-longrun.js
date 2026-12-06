#!/usr/bin/env node
"use strict";

const { spawnSync } = require("child_process");
const fs = require("fs");
const os = require("os");
const path = require("path");

if (process.env.INBOOST_LONGRUN_SHIM_ACTIVE === "1") {
  console.error(
    "inboost-longrun wrapper recursion detected (binary not installed in PATH). Install a release archive from https://github.com/inboost-dev/inboost-longrun/releases or run 'make build'."
  );
  process.exit(1);
}

const binName = process.platform === "win32" ? "inboost-longrun.exe" : "inboost-longrun";

let selfReal = "";
try {
  selfReal = fs.realpathSync(__filename);
} catch {
  selfReal = path.resolve(__filename);
}

function isExecutableFile(candidate) {
  try {
    const real = fs.realpathSync(candidate);
    if (real === selfReal) {
      return false;
    }
    const st = fs.statSync(real);
    if (!st.isFile()) {
      return false;
    }
    if (process.platform !== "win32") {
      fs.accessSync(real, fs.constants.X_OK);
    }
    return true;
  } catch {
    return false;
  }
}

const candidates = [path.join(__dirname, binName)];
const homeDir = os.homedir();
if (homeDir) {
  candidates.push(path.join(homeDir, ".local", "bin", binName));
}
for (const dir of (process.env.PATH || "").split(path.delimiter)) {
  if (dir) {
    candidates.push(path.join(dir, binName));
  }
}

const target = candidates.find(isExecutableFile);
if (!target) {
  console.error(
    "inboost-longrun binary not found. Install a release archive from https://github.com/inboost-dev/inboost-longrun/releases or run 'make build'."
  );
  process.exit(1);
}

const res = spawnSync(target, process.argv.slice(2), {
  stdio: "inherit",
  env: { ...process.env, INBOOST_LONGRUN_SHIM_ACTIVE: "1" },
});
if (res.error) {
  console.error(`Failed to execute ${target}: ${res.error.message}`);
  process.exit(1);
}
process.exit(res.status ?? 1);
