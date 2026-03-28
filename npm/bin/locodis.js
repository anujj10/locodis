#!/usr/bin/env node
const { spawn } = require("child_process");
const fs = require("fs");
const path = require("path");

const binaryPath = getBinaryPath();

if (!fs.existsSync(binaryPath)) {
  console.error("Locodis binary is missing. Reinstall `locodis`.");
  process.exit(1);
}

const child = spawn(binaryPath, process.argv.slice(2), {
  stdio: "inherit",
});

child.on("error", (error) => {
  console.error(`Failed to launch Locodis: ${error.message}`);
  process.exit(1);
});

child.on("exit", (code) => process.exit(code ?? 1));

function getBinaryPath() {
  const platformKey = `${process.platform}-${process.arch}`;
  const suffix = process.platform === "win32" ? ".exe" : "";
  return path.join(__dirname, "..", "vendor", platformKey, `locodis${suffix}`);
}
