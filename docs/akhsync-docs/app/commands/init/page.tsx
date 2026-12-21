import PageHeader from '@/components/PageHeader/PageHeader';
import ContentSection from '@/components/ContentSection/ContentSection';
import CodeBlock from '@/components/CodeBlock/CodeBlock';
import InfoBox from '@/components/InfoBox/InfoBox';
import Alert from '@/components/Alert/Alert';
import NavigationButtons from '@/components/NavigationButtons/NavigationButtons';
import styles from '../commands.module.css';

export default function InitCommand() {
    return (
        <>
            <PageHeader title='✨ akhsync init' description='新規 Minecraft Bedrock アドオンプロジェクトを初期化するコマンド' />

            <ContentSection>
                <h2>概要</h2>
                <p>
                    新しい Minecraft Bedrock Edition アドオンプロジェクトの雛形を生成します。対話形式のプロンプト、または CLI フラグによる非対話形式（<code>-y</code>）の両方に対応しています。
                </p>
                <p>
                    生成される <code>manifest.json</code> には毎回新しいランダムな UUIDv4 が割り当てられ、ビヘイビアパックとリソースパックの両方を生成した場合は BP → RP の依存関係（<code>dependencies</code>）も自動で紐付けられます。
                </p>
            </ContentSection>

            <ContentSection>
                <h2>Usage</h2>
                <CodeBlock code='akhsync init [directory] [options]' lang='bash' />
            </ContentSection>

            <ContentSection>
                <h2>Arguments</h2>
                <div className={styles.tableWrapper}>
                    <table className={styles.table}>
                        <thead>
                            <tr>
                                <th>引数</th>
                                <th>説明</th>
                            </tr>
                        </thead>
                        <tbody>
                            <tr>
                                <td style={{ fontWeight: 600 }}>
                                    <code>directory</code>
                                </td>
                                <td>
                                    プロジェクトを作成するディレクトリパス（任意）。省略時はカレントディレクトリ（<code>.</code>）に初期化します。存在しないディレクトリは自動で作成されます。
                                </td>
                            </tr>
                        </tbody>
                    </table>
                </div>
            </ContentSection>

            <ContentSection>
                <h2>Options</h2>
                <div className={styles.tableWrapper}>
                    <table className={styles.table}>
                        <thead>
                            <tr>
                                <th>オプション</th>
                                <th>説明</th>
                                <th>デフォルト</th>
                            </tr>
                        </thead>
                        <tbody>
                            <tr>
                                <td style={{ fontWeight: 600 }}>
                                    <code>-y, --yes</code>
                                </td>
                                <td>対話プロンプトをスキップし、デフォルト値および指定したフラグで即座にプロジェクトを生成します。</td>
                                <td>
                                    <code>false</code>
                                </td>
                            </tr>
                            <tr>
                                <td style={{ fontWeight: 600 }}>
                                    <code>--name &lt;string&gt;</code>
                                </td>
                                <td>アドオンの表示名を指定します（省略時は対象ディレクトリ名を使用）。</td>
                                <td>ディレクトリ名</td>
                            </tr>
                            <tr>
                                <td style={{ fontWeight: 600 }}>
                                    <code>--description &lt;string&gt;</code>
                                </td>
                                <td>マニフェストおよび言語ファイルに記載するアドオンの説明文を指定します。</td>
                                <td>
                                    <code>&quot;A Minecraft Bedrock Edition addon created with akhsync&quot;</code>
                                </td>
                            </tr>
                            <tr>
                                <td style={{ fontWeight: 600 }}>
                                    <code>--lang &lt;ts|js&gt;</code>
                                </td>
                                <td>
                                    スクリプト言語を指定します（<code>ts</code> または <code>js</code>）。<code>ts</code> 選択時のみ <code>tsconfig.json</code> が生成されます。
                                </td>
                                <td>
                                    <code>ts</code>
                                </td>
                            </tr>
                            <tr>
                                <td style={{ fontWeight: 600 }}>
                                    <code>--pack &lt;all|behavior|resource&gt;</code>
                                </td>
                                <td>
                                    生成するパック種別を指定します（<code>all</code>: BP+RP 両方、<code>behavior</code>: BP のみ、<code>resource</code>: RP のみ）。
                                </td>
                                <td>
                                    <code>all</code>
                                </td>
                            </tr>
                            <tr>
                                <td style={{ fontWeight: 600 }}>
                                    <code>--git</code> / <code>--no-git</code>
                                </td>
                                <td>
                                    <code>.git</code> が存在せず <code>git</code> コマンドが利用可能な場合に <code>git init</code> を実行します。<code>--no-git</code> で無効化できます。
                                </td>
                                <td>
                                    <code>true</code>
                                </td>
                            </tr>
                            <tr>
                                <td style={{ fontWeight: 600 }}>
                                    <code>--force</code>
                                </td>
                                <td>
                                    対象ディレクトリに既存ファイル（<code>.git</code> 以外）が存在する場合でも初期化を続行します。
                                </td>
                                <td>
                                    <code>false</code>
                                </td>
                            </tr>
                            <tr>
                                <td style={{ fontWeight: 600 }}>
                                    <code>--debug</code>
                                </td>
                                <td>デバッグログを有効にします（全コマンド共通のグローバルオプション）。</td>
                                <td>
                                    <code>false</code>
                                </td>
                            </tr>
                            <tr>
                                <td style={{ fontWeight: 600 }}>
                                    <code>-h, --help</code>
                                </td>
                                <td>コマンドのヘルプを表示します。</td>
                                <td>-</td>
                            </tr>
                        </tbody>
                    </table>
                </div>

                <Alert type='warning' title='⚠️ 既存ディレクトリでの実行'>
                    <p>
                        対象ディレクトリに <code>.git</code> 以外のファイルが既に存在する場合、既存データの上書きを防ぐためエラーで中断されます。上書きを許可する場合は <code>--force</code> を指定してください。
                    </p>
                </Alert>
            </ContentSection>

            <ContentSection>
                <h2>生成されるファイル</h2>
                <ul>
                    <li>
                        <code>akhsync.config.json</code> — 公式 JSON Schema 参照とデフォルトの <code>worldDirName</code> を設定済み
                    </li>
                    <li>
                        <code>src/&lt;addonID&gt;/behavior_packs/manifest.json</code> — UUIDv4（header / data / script モジュール）および <code>--pack all</code> 時の RP 依存関係付き
                    </li>
                    <li>
                        <code>src/&lt;addonID&gt;/behavior_packs/scripts/main.ts</code>（または <code>main.js</code>） — <code>npm install</code> なしでもそのままビルド可能なスタータースクリプト
                    </li>
                    <li>
                        <code>src/&lt;addonID&gt;/resource_packs/manifest.json</code> &amp; <code>texts/en_US.lang</code> — UUIDv4 入りリソースパック
                    </li>
                    <li>
                        <code>tsconfig.json</code> — <code>--lang ts</code> 選択時のみ生成（ES2022 / bundler / <code>noEmit: true</code>）
                    </li>
                    <li>
                        <code>package.json</code> — <code>build</code> / <code>build:dev</code> / <code>sync</code> / <code>async</code> / <code>watch</code> / <code>dist</code> スクリプト登録済み
                    </li>
                    <li>
                        <code>.gitignore</code> — <code>node_modules/</code>・<code>build/</code>・<code>dist/</code> 等を除外
                    </li>
                </ul>
            </ContentSection>

            <ContentSection>
                <h2>Examples</h2>

                <h3>対話形式で新規プロジェクトを作成</h3>
                <CodeBlock code='akhsync init my-addon' lang='bash' />

                <h3>デフォルト設定（TypeScript・BP+RP）で非対話作成</h3>
                <CodeBlock code='akhsync init my-addon -y' lang='bash' />

                <h3>JavaScript・ビヘイビアパックのみ・Git 初期化なしで作成</h3>
                <CodeBlock code='akhsync init my-bp-addon -y --lang js --pack behavior --no-git' lang='bash' />

                <h3>表示名と説明文を指定してカレントディレクトリに初期化</h3>
                <CodeBlock code='akhsync init --name "Awesome Addon" --description "My first Bedrock addon" -y' lang='bash' />
            </ContentSection>

            <ContentSection>
                <h2>よくある使用例</h2>
                <InfoBox>
                    <p>
                        <strong>💡 すぐにビルド＆テスト可能</strong>
                        <br />
                        <code>akhsync init my-addon -y</code> で生成されたプロジェクトは、依存インストールなしでもそのまま <code>cd my-addon &amp;&amp; akhsync build</code> や <code>akhsync dist -t addon</code> を実行して動作確認できます。
                    </p>
                </InfoBox>
            </ContentSection>

            <NavigationButtons
                prev={{
                    href: '/quickstart',
                    label: '← 前へ',
                    title: 'クイックスタート',
                }}
                next={{
                    href: '/commands/build',
                    label: '次へ →',
                    title: 'build コマンド',
                }}
            />
        </>
    );
}
