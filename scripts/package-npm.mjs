#!/usr/bin/env node

import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const REPO_ROOT = path.resolve(__dirname, "..");

const SEMVER_RE = /^\d+\.\d+\.\d+(-[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?$/;

const TARGETS = [
  { key: "win32-x64", os: "win32", cpu: "x64", srcBin: "akhsync-win32-x64.exe", dstBin: "akhsync.exe", unixExec: false },
  { key: "win32-arm64", os: "win32", cpu: "arm64", srcBin: "akhsync-win32-arm64.exe", dstBin: "akhsync.exe", unixExec: false },
  { key: "linux-x64", os: "linux", cpu: "x64", srcBin: "akhsync-linux-x64", dstBin: "akhsync", unixExec: true },
  { key: "linux-arm64", os: "linux", cpu: "arm64", srcBin: "akhsync-linux-arm64", dstBin: "akhsync", unixExec: true },
  { key: "darwin-x64", os: "darwin", cpu: "x64", srcBin: "akhsync-darwin-x64", dstBin: "akhsync", unixExec: true },
  { key: "darwin-arm64", os: "darwin", cpu: "arm64", srcBin: "akhsync-darwin-arm64", dstBin: "akhsync", unixExec: true },
];

function parseArgs(argv) {
  const opts = {
    version: "",
    binariesDir: "",
    outDir: "",
    licenses: "",
  };

  for (let i = 0; i < argv.length; i++) {
    const arg = argv[i];
    const next = () => {
      if (i + 1 >= argv.length) {
        throw new Error(`Missing value for ${arg}`);
      }
      i += 1;
      return argv[i];
    };

    switch (arg) {
      case "--version":
        opts.version = next();
        break;
      case "--binaries-dir":
        opts.binariesDir = next();
        break;
      case "--out-dir":
        opts.outDir = next();
        break;
      case "--licenses":
        opts.licenses = next();
        break;
      default:
        throw new Error(`Unknown argument: ${arg}`);
    }
  }

  if (!opts.version) {
    throw new Error("--version is required");
  }
  opts.version = opts.version.replace(/^v/, "");
  if (!SEMVER_RE.test(opts.version)) {
    throw new Error(`Invalid SemVer --version "${opts.version}"`);
  }
  if (!opts.binariesDir) {
    throw new Error("--binaries-dir is required");
  }
  if (!opts.outDir) {
    throw new Error("--out-dir is required");
  }

  return opts;
}

function assertFileExists(filePath, label) {
  let stat;
  try {
    stat = fs.statSync(filePath);
  } catch {
    throw new Error(`Missing ${label}: ${filePath}`);
  }
  if (!stat.isFile()) {
    throw new Error(`Expected regular file for ${label}: ${filePath}`);
  }
}

function writeJSON(filePath, obj) {
  fs.writeFileSync(filePath, `${JSON.stringify(obj, null, 2)}\n`, "utf8");
}

function main() {
  const opts = parseArgs(process.argv.slice(2));
  const binariesDir = path.resolve(opts.binariesDir);
  const outDir = path.resolve(opts.outDir);
  const licensesPath = opts.licenses ? path.resolve(opts.licenses) : "";

  const wrapperRoot = path.join(REPO_ROOT, "npm", "akhsync");
  const wrapperPkgPath = path.join(wrapperRoot, "package.json");
  const wrapperBinPath = path.join(wrapperRoot, "bin", "akhsync");
  const wrapperCliPath = path.join(wrapperRoot, "lib", "cli.js");
  const rootLicensePath = path.join(REPO_ROOT, "LICENSE");
  const rootReadmePath = path.join(REPO_ROOT, "README.md");

  assertFileExists(wrapperPkgPath, "wrapper package.json");
  assertFileExists(wrapperBinPath, "wrapper bin/akhsync");
  assertFileExists(wrapperCliPath, "wrapper lib/cli.js");
  assertFileExists(rootLicensePath, "LICENSE");
  assertFileExists(rootReadmePath, "README.md");
  if (licensesPath) {
    assertFileExists(licensesPath, "third-party licenses file");
  }

  for (const target of TARGETS) {
    assertFileExists(path.join(binariesDir, target.srcBin), `binary for ${target.key}`);
  }

  const basePkg = JSON.parse(fs.readFileSync(wrapperPkgPath, "utf8"));
  const sharedMeta = {
    license: basePkg.license,
    repository: basePkg.repository,
    homepage: basePkg.homepage,
    bugs: basePkg.bugs,
    engines: basePkg.engines,
  };

  fs.mkdirSync(outDir, { recursive: true });

  const optionalDependencies = {};

  for (const target of TARGETS) {
    const pkgName = `@akhstudio/akhsync-${target.key}`;
    optionalDependencies[pkgName] = opts.version;

    const pkgDir = path.join(outDir, `akhsync-${target.key}`);
    fs.rmSync(pkgDir, { recursive: true, force: true });
    const binDir = path.join(pkgDir, "bin");
    fs.mkdirSync(binDir, { recursive: true });

    const srcBin = path.join(binariesDir, target.srcBin);
    const dstBin = path.join(binDir, target.dstBin);
    fs.copyFileSync(srcBin, dstBin);
    if (target.unixExec) {
      fs.chmodSync(dstBin, 0o755);
    }

    fs.copyFileSync(rootLicensePath, path.join(pkgDir, "LICENSE"));
    const files = ["bin/", "README.md", "LICENSE"];
    if (licensesPath) {
      fs.copyFileSync(licensesPath, path.join(pkgDir, "THIRD_PARTY_LICENSES.txt"));
      files.push("THIRD_PARTY_LICENSES.txt");
    }

    const platformReadme =
      `# ${pkgName}\n\n` +
      `Prebuilt \`akhsync\` binary for \`${target.os}\` (\`${target.cpu}\`).\n\n` +
      `This package is an internal optional dependency of [\`@akhstudio/akhsync\`](https://github.com/AKHstudio/akh_file_sync). ` +
      `Install \`@akhstudio/akhsync\` instead of installing this package directly.\n`;
    fs.writeFileSync(path.join(pkgDir, "README.md"), platformReadme, "utf8");

    writeJSON(path.join(pkgDir, "package.json"), {
      name: pkgName,
      version: opts.version,
      description: `Prebuilt akhsync binary for ${target.os} (${target.cpu})`,
      ...sharedMeta,
      os: [target.os],
      cpu: [target.cpu],
      preferUnplugged: true,
      files,
    });
  }

  // Stage top-level wrapper package (@akhstudio/akhsync)
  const mainDir = path.join(outDir, "akhsync");
  fs.rmSync(mainDir, { recursive: true, force: true });
  fs.mkdirSync(path.join(mainDir, "bin"), { recursive: true });
  fs.mkdirSync(path.join(mainDir, "lib"), { recursive: true });

  const dstWrapperBin = path.join(mainDir, "bin", "akhsync");
  fs.copyFileSync(wrapperBinPath, dstWrapperBin);
  fs.chmodSync(dstWrapperBin, 0o755);

  fs.copyFileSync(wrapperCliPath, path.join(mainDir, "lib", "cli.js"));
  fs.copyFileSync(rootReadmePath, path.join(mainDir, "README.md"));
  fs.copyFileSync(rootLicensePath, path.join(mainDir, "LICENSE"));

  const mainFiles = ["bin/", "lib/", "README.md", "LICENSE"];
  if (licensesPath) {
    fs.copyFileSync(licensesPath, path.join(mainDir, "THIRD_PARTY_LICENSES.txt"));
    mainFiles.push("THIRD_PARTY_LICENSES.txt");
  }

  writeJSON(path.join(mainDir, "package.json"), {
    ...basePkg,
    version: opts.version,
    files: mainFiles,
    optionalDependencies,
  });

  console.log(`Packaged @akhstudio/akhsync@${opts.version} and ${TARGETS.length} platform packages into ${outDir}`);
}

try {
  main();
} catch (err) {
  console.error(`package-npm error: ${err.message}`);
  process.exit(1);
}
