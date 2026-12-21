import PageHeader from '@/components/PageHeader/PageHeader';
import ContentSection from '@/components/ContentSection/ContentSection';
import CodeBlock from '@/components/CodeBlock/CodeBlock';
import Alert from '@/components/Alert/Alert';
import NavigationButtons from '@/components/NavigationButtons/NavigationButtons';
import QuickLinkCard from '@/components/QuickLinkCard/QuickLinkCard';
import styles from './quickstart.module.css';

export default function Quickstart() {
    return (
        <>
            <PageHeader title='🚀 クイックスタートガイド' description='akhsync init を使って最速で Minecraft Bedrock アドオン開発を始める' />

            <ContentSection>
                <h2>1. akhsync init でプロジェクトを作成</h2>
                <p>
                    v2 では <code>akhsync init</code> コマンドひとつで、すぐにビルド可能なアドオンプロジェクト一式（新しい UUIDv4 入り <code>manifest.json</code>・<code>akhsync.config.json</code>・<code>package.json</code>・<code>tsconfig.json</code>・<code>.gitignore</code>）を作成できます。
                </p>

                <h3>対話形式で作成</h3>
                <CodeBlock code='akhsync init my-addon' lang='bash' />

                <h3>フラグ指定で非対話作成</h3>
                <CodeBlock code='akhsync init my-addon -y --lang ts --pack all' lang='bash' />

                <p>生成されるディレクトリ構成の例:</p>

                {/* prettier-ignore */}
                <div className={styles.fileTree}>
                    {`my-addon/
├── akhsync.config.json
├── package.json
├── tsconfig.json        (TypeScript 選択時)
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
                └── en_US.lang`}
                </div>

                <Alert type='tip' title='💡 柔軟なディレクトリ構成（src/ は必須ではありません）'>
                    <p>
                        <code>akhsync init</code> は標準構成として <code>src/&lt;addonID&gt;/</code> を作成しますが、v2 のアドオン自動検出では <strong><code>src/</code> ディレクトリは必須ではありません</strong>。
                    </p>
                    <p>
                        プロジェクトルート配下の任意のフォルダにある <code>manifest.json</code> を再帰的に検出し、UUID の依存関係からビヘイビアパックとリソースパックを自動でペアリングします（ルート直下の <code>behavior_packs/</code> / <code>resource_packs/</code>、<code>packs/bp</code>、複数アドオンフォルダなどに対応）。
                    </p>
                </Alert>
            </ContentSection>

            <ContentSection>
                <h2>2. 依存パッケージのインストール（Script API 利用時）</h2>
                <p>
                    生成されたプロジェクトは <code>npm install</code> なしでもそのまま <code>akhsync build</code> できますが、TypeScript の型補完や <code>@minecraft/server</code> 等の Script API を利用する場合はパッケージをインストールします:
                </p>

                <CodeBlock code={`cd my-addon\nnpm install`} lang='bash' />

                <p>UI API など追加モジュールを使う場合:</p>
                <CodeBlock code='npm install -D @minecraft/server-ui' lang='bash' />

                <Alert type='note' title='📌 @minecraft/* の外部モジュール扱い'>
                    <p>
                        <code>@minecraft/server</code>・<code>@minecraft/server-ui</code>・<code>@minecraft/server-admin</code>・<code>@minecraft/server-gametest</code>・<code>@minecraft/server-net</code>・<code>@minecraft/server-common</code>・<code>@minecraft/server-editor</code>・<code>@minecraft/debug-utilities</code> はビルド時に自動で external 扱いとなるため、追加のバンドラ設定は不要です。
                    </p>
                </Alert>
            </ContentSection>

            <ContentSection>
                <h2>3. ビルド・同期・監視を実行</h2>
                <p>作成したプロジェクトで実際にビルドや Minecraft への同期を試してみましょう:</p>

                <h3>ビルド（./build/ に出力）</h3>
                <CodeBlock code='akhsync build' lang='bash' />

                <h3>開発モードでビルド＆リンク同期</h3>
                <CodeBlock code='akhsync sync -d' lang='bash' />
                <p>
                    Windows では NTFS ジャンクション、Linux / macOS ではシンボリックリンクとして <code>development_behavior_packs</code> / <code>development_resource_packs</code> に同期されます。
                </p>

                <h3>リアルタイム監視で開発</h3>
                <CodeBlock code='akhsync watch -d' lang='bash' />
                <p>
                    ファイルを保存するたびに自動で再ビルド＆同期されます（<code>Ctrl + C</code> で終了）。
                </p>

                <h3>配布パッケージ（.mcaddon / .mcworld）の生成</h3>
                <CodeBlock code='akhsync dist -t addon --set-version 1.0.0' lang='bash' />
            </ContentSection>

            <ContentSection>
                <h2>4. package.json の npm scripts 経由での実行</h2>
                <p>
                    <code>akhsync init</code> が生成する <code>package.json</code> には便利な npm scripts があらかじめ登録されています:
                </p>

                <CodeBlock
                    code={`{
  "scripts": {
    "build": "akhsync build",
    "build:dev": "akhsync build -d",
    "sync": "akhsync sync",
    "async": "akhsync async",
    "watch": "akhsync watch -d",
    "dist": "akhsync dist"
  }
}`}
                    lang='json'
                />

                <Alert type='tip' title='💡 npm run に追加オプションを渡す'>
                    <p>
                        npm scripts に追加オプションを渡したい場合は、<code>--</code> の後ろに続けて指定します。
                    </p>
                </Alert>

                <CodeBlock code='npm run dist -- -t addon,world --set-version 1.2.0' lang='bash' />
            </ContentSection>

            <ContentSection>
                <h2>次のステップ</h2>
                <p>各コマンドの詳細オプションや設定ファイルのカスタマイズ方法を確認しましょう。</p>

                <div className={styles.quickLinks}>
                    <QuickLinkCard href='/commands/init' title='✨ init コマンド' description='プロジェクト初期化オプションの詳細' />
                    <QuickLinkCard href='/config' title='⚙️ 設定ファイル' description='akhsync.config.json の書き方' />
                    <QuickLinkCard href='/#commands' title='⌨️ コマンド一覧' description='すべてのコマンドを確認' />
                </div>
            </ContentSection>

            <NavigationButtons
                prev={{
                    href: '/installation',
                    label: '← 前へ',
                    title: 'インストール',
                }}
                next={{
                    href: '/commands/init',
                    label: '次へ →',
                    title: 'init コマンド',
                }}
            />
        </>
    );
}
