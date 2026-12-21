import test from "node:test";
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const { PLATFORMS, resolveBinaryPath } = require("./cli.js");

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const BIN_SCRIPT = path.resolve(__dirname, "../bin/akhsync");

test("PLATFORMS maps all 6 supported OS/arch targets", () => {
  const expected = {
    "win32-x64": { pkg: "@akhstudio/akhsync-win32-x64", subpath: "bin/akhsync.exe" },
    "win32-arm64": { pkg: "@akhstudio/akhsync-win32-arm64", subpath: "bin/akhsync.exe" },
    "linux-x64": { pkg: "@akhstudio/akhsync-linux-x64", subpath: "bin/akhsync" },
    "linux-arm64": { pkg: "@akhstudio/akhsync-linux-arm64", subpath: "bin/akhsync" },
    "darwin-x64": { pkg: "@akhstudio/akhsync-darwin-x64", subpath: "bin/akhsync" },
    "darwin-arm64": { pkg: "@akhstudio/akhsync-darwin-arm64", subpath: "bin/akhsync" },
  };

  assert.deepEqual(Object.keys(PLATFORMS).sort(), Object.keys(expected).sort());

  for (const [key, want] of Object.entries(expected)) {
    const [platform, arch] = key.split("-");
    let resolvedSpecifier = null;
    const got = resolveBinaryPath({
      platform,
      arch,
      env: {},
      resolveFn: (spec) => {
        resolvedSpecifier = spec;
        return `/fake/node_modules/${spec}`;
      },
    });
    assert.equal(resolvedSpecifier, `${want.pkg}/${want.subpath}`);
    assert.equal(got, `/fake/node_modules/${want.pkg}/${want.subpath}`);
  }
});

test("resolveBinaryPath honors AKHSYNC_BINARY_PATH override", () => {
  let called = false;
  const got = resolveBinaryPath({
    platform: "freebsd",
    arch: "riscv64",
    env: { AKHSYNC_BINARY_PATH: "  /custom/path/akhsync  " },
    resolveFn: () => {
      called = true;
      return "should-not-be-called";
    },
  });
  assert.equal(got, "/custom/path/akhsync");
  assert.equal(called, false);
});

test("resolveBinaryPath reports clear error on unsupported platform", () => {
  assert.throws(
    () =>
      resolveBinaryPath({
        platform: "freebsd",
        arch: "ia32",
        env: {},
        resolveFn: () => "",
      }),
    (err) => {
      assert.match(err.message, /Unsupported platform\/architecture "freebsd-ia32"/);
      assert.match(err.message, /linux-x64/);
      assert.match(err.message, /win32-x64/);
      assert.match(err.message, /https:\/\/github\.com\/AKHstudio\/akh_file_sync\/releases/);
      return true;
    }
  );
});

test("resolveBinaryPath reports helpful error when optionalDependency is missing", () => {
  assert.throws(
    () =>
      resolveBinaryPath({
        platform: "linux",
        arch: "x64",
        env: {},
        resolveFn: () => {
          const e = new Error("Cannot find module");
          e.code = "MODULE_NOT_FOUND";
          throw e;
        },
      }),
    (err) => {
      assert.match(err.message, /@akhstudio\/akhsync-linux-x64/);
      assert.match(err.message, /--no-optional/);
      assert.match(err.message, /npm install/);
      assert.match(err.message, /https:\/\/github\.com\/AKHstudio\/akh_file_sync\/releases/);
      return true;
    }
  );
});

test("bin/akhsync spawns binary and forwards args and exit codes", () => {
  const tmpDir = fs.mkdtempSync(path.join(os.tmpdir(), "akhsync-cli-test-"));
  try {
    const isWin = process.platform === "win32";
    const shimPath = path.join(tmpDir, isWin ? "shim.cmd" : "shim.sh");

    if (isWin) {
      fs.writeFileSync(
        shimPath,
        `@echo off\r\nif "%1"=="fail" exit /b 42\r\necho args:%*\r\nexit /b 0\r\n`
      );
    } else {
      fs.writeFileSync(
        shimPath,
        `#!/bin/sh\nif [ "$1" = "fail" ]; then exit 42; fi\necho "args:$*"\nexit 0\n`,
        { mode: 0o755 }
      );
      fs.chmodSync(shimPath, 0o755);
    }

    const okRes = spawnSync(process.execPath, [BIN_SCRIPT, "hello", "--flag"], {
      env: { ...process.env, AKHSYNC_BINARY_PATH: shimPath },
      encoding: "utf8",
    });
    assert.equal(okRes.status, 0, `stderr: ${okRes.stderr}`);
    assert.match(okRes.stdout, /args:hello --flag/);

    const failRes = spawnSync(process.execPath, [BIN_SCRIPT, "fail"], {
      env: { ...process.env, AKHSYNC_BINARY_PATH: shimPath },
      encoding: "utf8",
    });
    assert.equal(failRes.status, 42, `stderr: ${failRes.stderr}`);
  } finally {
    fs.rmSync(tmpDir, { recursive: true, force: true });
  }
});
