# akhsync

[![GitHub license](https://img.shields.io/github/license/AKHstudio/akh_file_sync.svg)](https://github.com/AKHstudio/akh_file_sync/blob/main/LICENSE)
[![npm version](https://img.shields.io/npm/v/@akhstudio/akhsync.svg)](https://www.npmjs.com/package/@akhstudio/akhsync/v/latest)
[![npm downloads](https://img.shields.io/npm/dt/@akhstudio/akhsync.svg)](https://www.npmjs.com/package/@akhstudio/akhsync)

[English README](./README.md)

## akhsync とは？

`akhsync` v2 は、AKHStudio が開発した **Go + esbuild** 製の高速な単一バイナリ CLI ツールです。Minecraft Bedrock Edition（統合版）のアドオン開発における初期化・ビルド・同期・監視・配布パッケージ生成を一貫して効率化します。

詳細なコマンドリファレンスとガイドは GitHub Pages に公開しています：

[ドキュメントはこちら](https://akhstudio.github.io/akh_file_sync/)

### 主な特徴

- **Go + esbuild による高速な単一バイナリ CLI**: 高速起動と esbuild による TypeScript / JavaScript バンドル（ES2022 ESM、`@minecraft/*` の自動 external 扱い、開発モードでのソースマップ出力）に対応。
- **軽量なジャンクション / シンボリックリンク同期**: 毎回ファイルをコピーする代わりに、Windows では NTFS ジャンクション（管理者権限不要）、Linux / macOS ではシンボリックリンクで `development_behavior_packs` / `development_resource_packs` へべき等にリンクします。再ビルドは `./build` 内でインプレース更新されるため、リンクが維持されます。
- **柔軟なアドオン自動検出**: `manifest.json` を再帰探索し、UUID 依存関係からビヘイビアパックとリソースパックを自動でペアリングします。`src/` ディレクトリは**必須ではありません**。
- **`akhsync init` によるプロジェクト雛形生成**: UUIDv4 を自動生成した `manifest.json`、`akhsync.config.json`、`tsconfig.json` などを含むビルド可能なプロジェクトを対話式またはフラグ指定で即座に作成できます。
- **Pure-Go 配布パッケージ生成（`.mcaddon` / `.mcworld`）**: アドオン単位の `.mcaddon` 生成と、Pure-Go の Bedrock リトルエンディアン NBT 処理による `level.dat` ワールド名書き換え付き `.mcworld` 生成に対応しています。

## インストール

### 方法 1: npm（JS / TS プロジェクト向け・推奨）

**Node.js 18 以上**が必要です。`@akhstudio/akhsync` は `optionalDependencies` を通じて、Windows / Linux / macOS（`x64`・`arm64`）向けのビルド済みネイティブバイナリを自動でインストールします。

プロジェクトの開発依存としてインストール：

```sh
npm install -D @akhstudio/akhsync
```

グローバルにインストール：

```sh
npm install -g @akhstudio/akhsync
```

### 方法 2: スタンドアロンバイナリ（Node.js 不要）

[GitHub Releases](https://github.com/AKHstudio/akh_file_sync/releases) からお使いの OS・アーキテクチャ向けアーカイブ（`win32` / `linux` / `darwin` × `x64` / `arm64`）をダウンロードし、`akhsync`（Windows では `akhsync.exe`）を展開して `PATH` の通ったディレクトリに配置してください。

インストール確認：

```sh
akhsync --version
```

## クイックスタート

### 1. `akhsync init` でプロジェクトを作成

対話形式で作成する場合：

```sh
akhsync init my-addon
```

フラグを指定して非対話で作成する場合：

```sh
akhsync init my-addon -y --lang ts --pack all
```

`akhsync init` を実行すると、すぐにビルドできるプロジェクト構成が生成されます：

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
> `akhsync init` はデフォルトで `src/` 配下にパックを作成しますが、**`src/` ディレクトリは必須ではありません**。プロジェクトルート配下の任意の場所（例: ルート直下の `behavior_packs/`、`packs/`、複数アドオンフォルダなど）から `manifest.json` を自動検出し、UUID の依存関係に基づいてアドオンを構成します。

### 2. Minecraft Script API の型定義をインストール（任意）

TypeScript やエディタ補完で Script API を利用する場合：

```sh
cd my-addon
npm install
# 必要に応じて追加パッケージをインストール
npm install -D @minecraft/server @minecraft/server-ui
```

### 3. ビルド・同期・監視・配布

```sh
# すべてのアドオンを ./build/ にビルド
akhsync build

# 開発モード（ソースマップ付き・minify 無効）でビルドし、Minecraft へリンク同期
akhsync sync -d

# ファイル変更を監視して自動ビルド＆同期
akhsync watch -d

# Minecraft の development_*_packs から同期リンクを解除
akhsync async

# .mcaddon と .mcworld の配布アーカイブを ./dist/ に生成
akhsync dist -t addon,world --set-version 1.0.0
```

> [!TIP]
> `package.json` の npm scripts 経由で追加オプションを渡す場合は、`--` の後ろに記述します：
>
> ```sh
> npm run build -- -d
> npm run dist -- -t addon,world --set-version 1.2.0
> ```

## 設定ファイル（`akhsync.config.json`）

プロジェクトルートに任意の `akhsync.config.json` を配置することで、同期先ディレクトリやワールドフォルダ名をカスタマイズできます。`$schema` を指定するとエディタ上で補完・検証が有効になります。

```json
{
  "$schema": "https://raw.githubusercontent.com/AKHstudio/akh_file_sync/main/schema.json",
  "syncTargetDir": "./com.mojang",
  "worldDirName": "world"
}
```

| 項目 | 型 | デフォルト値 | 説明 |
| :--- | :--- | :--- | :--- |
| `$schema` | `string` | *(なし)* | エディタ補完・バリデーション用の JSON Schema URL。 |
| `syncTargetDir` | `string` | `%AppData%\Minecraft Bedrock\Users\Shared\games\com.mojang`（OS 標準設定ディレクトリ配下） | Minecraft の `com.mojang` ディレクトリへのパス（相対パスはプロジェクトルート基準で解決）。 |
| `worldDirName` | `string` | `"world"` | `dist -t world` で使用するプロジェクトルート直下のワールドディレクトリ名。 |

> [!IMPORTANT]
> **v1 からの移行について:** v1 で使用していた JS / TS 形式の設定ファイル（`akhsync.config.ts` / `.mts` / `.js` / `.mjs` / `.cjs`）は v2 では廃止されました。`akhsync.config.json` へ移行してください。

## コマンド一覧

### グローバルオプション

- `--debug`: 詳細なデバッグログを出力（全コマンド共通）
- `-v, --version`: `akhsync` のバージョンを表示
- `-h, --help`: コマンドのヘルプを表示

### サブコマンド

| コマンド | 説明 | 主なオプション |
| :--- | :--- | :--- |
| `akhsync init [dir]` | UUIDv4 入りマニフェストを含む新規アドオンプロジェクトを初期化 | `-y, --yes`, `--name`, `--description`, `--lang <ts\|js>`, `--pack <all\|behavior\|resource>`, `--git` / `--no-git`, `--force` |
| `akhsync build [addon...]` | esbuild でスクリプトをバンドルし、`./build/` へインプレース出力 | `-d, --development`, `-o, --only <all\|behavior\|resource>` |
| `akhsync sync [addon...]` | ビルド（`--no-build` で省略可）し、ジャンクション / シンボリックリンクで同期 | `-d, --development`, `-o, --only <all\|behavior\|resource>`, `--no-build` |
| `akhsync async [addon...]` | Minecraft の開発パックフォルダから `akhsync-*` リンクを安全に解除 | `-o, --only <all\|behavior\|resource>` |
| `akhsync watch [addon...]` | ファイル変更を監視して自動ビルド＆同期（`Ctrl+C` で終了） | `-d, --development`, `-o, --only <all\|behavior\|resource>` |
| `akhsync dist [addon...]` | 本番ビルドを行い、`.mcaddon` / `.mcworld` を `./dist/` に生成 | `-t, --type <addon\|world>`（カンマ区切り `-t addon,world` または複数指定 `-t addon -t world`）, `-o, --only <all\|behavior\|resource>`, `--set-version <semver>`, `--set-world-name <template>` |

## ライセンス

[GPL-3.0](./LICENSE) ライセンスのもとで公開されています。
