"use strict";

const { spawnSync } = require("child_process");

const RELEASES_URL = "https://github.com/AKHstudio/akh_file_sync/releases";

const PLATFORMS = Object.freeze({
  "win32-x64": Object.freeze({
    pkg: "@akhstudio/akhsync-win32-x64",
    subpath: "bin/akhsync.exe",
  }),
  "win32-arm64": Object.freeze({
    pkg: "@akhstudio/akhsync-win32-arm64",
    subpath: "bin/akhsync.exe",
  }),
  "linux-x64": Object.freeze({
    pkg: "@akhstudio/akhsync-linux-x64",
    subpath: "bin/akhsync",
  }),
  "linux-arm64": Object.freeze({
    pkg: "@akhstudio/akhsync-linux-arm64",
    subpath: "bin/akhsync",
  }),
  "darwin-x64": Object.freeze({
    pkg: "@akhstudio/akhsync-darwin-x64",
    subpath: "bin/akhsync",
  }),
  "darwin-arm64": Object.freeze({
    pkg: "@akhstudio/akhsync-darwin-arm64",
    subpath: "bin/akhsync",
  }),
});

function resolveBinaryPath(options = {}) {
  const platform = options.platform ?? process.platform;
  const arch = options.arch ?? process.arch;
  const env = options.env ?? process.env;
  const resolveFn = options.resolveFn ?? require.resolve;

  const override = env && typeof env.AKHSYNC_BINARY_PATH === "string"
    ? env.AKHSYNC_BINARY_PATH.trim()
    : "";
  if (override !== "") {
    return override;
  }

  const key = `${platform}-${arch}`;
  const target = PLATFORMS[key];
  if (!target) {
    const supported = Object.keys(PLATFORMS).join(", ");
    throw new Error(
      `Unsupported platform/architecture "${key}" for @akhstudio/akhsync.\n` +
        `Supported targets: ${supported}.\n` +
        `You can download a standalone binary or build from source at ${RELEASES_URL} ` +
        `and set AKHSYNC_BINARY_PATH to override the executable path.`
    );
  }

  const specifier = `${target.pkg}/${target.subpath}`;
  try {
    return resolveFn(specifier);
  } catch (err) {
    throw new Error(
      `Failed to locate the platform binary package "${target.pkg}" (${specifier}).\n` +
        `If you installed with "--no-optional" or "--omit=optional", reinstall with "npm install" ` +
        `so optionalDependencies are installed, or download a standalone binary from ${RELEASES_URL} ` +
        `and set AKHSYNC_BINARY_PATH.`,
      { cause: err }
    );
  }
}

function run(args = process.argv.slice(2)) {
  let binaryPath;
  try {
    binaryPath = resolveBinaryPath();
  } catch (err) {
    console.error(err.message);
    process.exit(1);
  }

  const res = spawnSync(binaryPath, args, { stdio: "inherit" });
  if (res.error) {
    console.error(`Failed to execute akhsync binary "${binaryPath}": ${res.error.message}`);
    process.exit(1);
  }
  if (res.signal) {
    process.kill(process.pid, res.signal);
    process.exit(1);
  }
  process.exit(res.status ?? 1);
}

module.exports = {
  PLATFORMS,
  resolveBinaryPath,
  run,
};
