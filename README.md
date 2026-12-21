# akhsync

[![GitHub license](https://img.shields.io/github/license/AKHstudio/akh_file_sync.svg)](https://github.com/AKHstudio/akh_file_sync/blob/main/LICENSE)
[![npm version](https://img.shields.io/npm/v/@akhstudio/akhsync.svg)](https://www.npmjs.com/package/@akhstudio/akhsync/v/latest)
[![npm downloads](https://img.shields.io/npm/dt/@akhstudio/akhsync.svg)](https://www.npmjs.com/package/@akhstudio/akhsync)

[日本語のREADMEはこちら](./README_JP.md)

## What is akhsync?

`akhsync` v2 is a fast, single-binary CLI tool created by AKHStudio for developing Minecraft Bedrock Edition add-ons, powered by **Go** and **esbuild**.

Full command reference and guides are available on GitHub Pages:

[View Documentation](https://akhstudio.github.io/akh_file_sync/)

### Key Features

- **Single-Binary Speed (Go + esbuild)**: Instant startup and fast TypeScript / JavaScript bundling (ES2022 ESM with built-in `@minecraft/*` externals and linked source maps in development mode).
- **Lightweight Junction / Symlink Sync**: Syncs built packs to Minecraft's `development_behavior_packs` and `development_resource_packs` using idempotent NTFS directory junctions (Windows, no admin required) or Unix symlinks (Linux / macOS) instead of slow file copying. Rebuilds update `build/` in-place so existing links stay intact.
- **Flexible Add-on Discovery**: Automatically discovers Behavior Packs and Resource Packs anywhere in your project via `manifest.json` and pairs them by UUID dependencies — a `src/` directory is **not** required.
- **Built-in Project Scaffolding**: `akhsync init` generates ready-to-build TypeScript or JavaScript add-on projects with fresh UUIDv4 manifests, `akhsync.config.json`, and optional Git initialization.
- **Pure-Go Packaging (`.mcaddon` & `.mcworld`)**: Packages per-addon `.mcaddon` archives and `.mcworld` archives with pure-Go Bedrock little-endian NBT `level.dat` world name rewriting.

## Installation

### Option 1: npm (Recommended for JS/TS projects)

Requires **Node.js >= 18**. `@akhstudio/akhsync` automatically downloads the prebuilt native binary for your platform via `optionalDependencies` (Windows / Linux / macOS on `x64` and `arm64`).

Install as a project dev dependency:

```sh
npm install -D @akhstudio/akhsync
```

Or install globally:

```sh
npm install -g @akhstudio/akhsync
```

### Option 2: Standalone Binary (No Node.js required)

Download the prebuilt archive for your OS and architecture (`win32`, `linux`, `darwin` × `x64`, `arm64`) from [GitHub Releases](https://github.com/AKHstudio/akh_file_sync/releases), extract the `akhsync` binary (`akhsync.exe` on Windows), and add it to your `PATH`.

Verify your installation:

```sh
akhsync --version
```

## Quickstart

### 1. Create a New Project with `akhsync init`

Interactive setup:

```sh
akhsync init my-addon
```

Or non-interactive setup with flags:

```sh
akhsync init my-addon -y --lang ts --pack all
```

`akhsync init` scaffolds a ready-to-build project containing `akhsync.config.json`, `package.json`, `tsconfig.json` (for TypeScript), `.gitignore`, and Behavior / Resource packs with fresh UUIDv4 manifests:

```text
my-addon/
├── akhsync.config.json
├── package.json
├── tsconfig.json
├── .gitignore
└── src/
    └── my-addon/
        ├── behavior_packs/
        │   ├── manifest.json
        │   └── scripts/
        │       └── main.ts
        └── resource_packs/
            ├── manifest.json
            └── texts/
                └── en_US.lang
```

> [!NOTE]
> `src/` is the default layout created by `akhsync init`, but it is **not** mandatory. `akhsync` recursively discovers packs anywhere under your project root (for example `packs/bp`, `behavior_packs/` at the root, or multiple add-ons in separate folders) by scanning `manifest.json` files and pairing packs via UUID dependencies.

### 2. Install Minecraft Script API Types (Optional)

If you use Minecraft Script APIs with TypeScript/IDE completion:

```sh
cd my-addon
npm install
# Or install specific API packages:
npm install -D @minecraft/server @minecraft/server-ui
```

### 3. Build, Watch, Sync, and Distribute

```sh
# Build all add-ons into ./build/
akhsync build

# Build in development mode (linked source maps, unminified) and link into Minecraft
akhsync sync -d

# Watch files and automatically rebuild & sync on save
akhsync watch -d

# Remove synced links from Minecraft development_*_packs
akhsync async

# Package .mcaddon and .mcworld archives into ./dist/
akhsync dist -t addon,world --set-version 1.0.0
```

> [!TIP]
> When running via npm scripts (`package.json`), pass extra flags after `--`:
>
> ```sh
> npm run build -- -d
> npm run dist -- -t addon,world --set-version 1.2.0
> ```

## Configuration (`akhsync.config.json`)

Place an optional `akhsync.config.json` in your project root to customize sync and world settings. Adding `$schema` enables editor validation and autocompletion:

```json
{
  "$schema": "https://raw.githubusercontent.com/AKHstudio/akh_file_sync/main/schema.json",
  "syncTargetDir": "./com.mojang",
  "worldDirName": "world"
}
```

| Field | Type | Default | Description |
| :--- | :--- | :--- | :--- |
| `$schema` | `string` | *(none)* | JSON Schema URL for IDE autocompletion and validation. |
| `syncTargetDir` | `string` | `%AppData%\Minecraft Bedrock\Users\Shared\games\com.mojang` (OS user config dir) | Path to the Minecraft `com.mojang` directory (relative paths resolve from the project root). |
| `worldDirName` | `string` | `"world"` | Single directory name of the Bedrock world folder in the project root used by `dist -t world`. |

> [!IMPORTANT]
> **Migrating from v1:** v1 JavaScript/TypeScript config files (`akhsync.config.ts`, `.mts`, `.js`, `.mjs`, `.cjs`) are no longer supported in v2. Replace them with `akhsync.config.json`.

## Commands

### Global Flags

- `--debug`: Enable verbose debug logging (available on all commands)
- `-v, --version`: Display the installed `akhsync` version
- `-h, --help`: Show help for any command

### Command Summary

| Command | Description | Key Flags |
| :--- | :--- | :--- |
| `akhsync init [dir]` | Scaffold a new add-on project with fresh UUIDv4 manifests | `-y, --yes`, `--name`, `--description`, `--lang <ts\|js>`, `--pack <all\|behavior\|resource>`, `--git` / `--no-git`, `--force` |
| `akhsync build [addon...]` | Bundle scripts with esbuild and output packs to `./build/` in-place | `-d, --development`, `-o, --only <all\|behavior\|resource>` |
| `akhsync sync [addon...]` | Build (unless `--no-build`) and link packs via NTFS junctions / symlinks | `-d, --development`, `-o, --only <all\|behavior\|resource>`, `--no-build` |
| `akhsync async [addon...]` | Unlink `akhsync-*` junctions/symlinks from Minecraft development packs | `-o, --only <all\|behavior\|resource>` |
| `akhsync watch [addon...]` | Watch for changes and automatically rebuild & sync (stop with `Ctrl+C`) | `-d, --development`, `-o, --only <all\|behavior\|resource>` |
| `akhsync dist [addon...]` | Build for production and package `.mcaddon` and/or `.mcworld` in `./dist/` | `-t, --type <addon\|world>` (comma-separated `-t addon,world` or repeatable `-t addon -t world`), `-o, --only <all\|behavior\|resource>`, `--set-version <semver>`, `--set-world-name <template>` |

## License

Licensed under the [GPL-3.0](./LICENSE).
