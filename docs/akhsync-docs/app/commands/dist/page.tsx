import PageHeader from '@/components/PageHeader/PageHeader';
import ContentSection from '@/components/ContentSection/ContentSection';
import CodeBlock from '@/components/CodeBlock/CodeBlock';
import InfoBox from '@/components/InfoBox/InfoBox';
import Alert from '@/components/Alert/Alert';
import NavigationButtons from '@/components/NavigationButtons/NavigationButtons';
import styles from '../commands.module.css';

export default function DistCommand() {
    return (
        <>
            <PageHeader title='📦 akhsync dist' description='配布用の .mcaddon / .mcworld パッケージを生成するコマンド' />

            <ContentSection>
                <h2>概要</h2>
                <p>
                    対象アドオンを本番モード（minify 有効・ソースマップなし）でビルドした上で、配布用アーカイブを <code>./dist/</code> に生成します。生成処理は一時ステージングディレクトリでアトミックに完了してから <code>./dist/</code> に反映されます。
                </p>
                <ul>
                    <li>
                        <code>addon</code>: 検出・指定された<strong>各アドオンごとに</strong> <code>dist/&lt;addonID&gt;-&lt;version&gt;.mcaddon</code> を生成します。
                    </li>
                    <li>
                        <code>world</code>: ワールドディレクトリ（<code>worldDirName</code>）をコピーし、Pure-Go の Bedrock リトルエンディアン NBT 処理で <code>level.dat</code> の <code>LevelName</code>（および存在する場合は <code>levelname.txt</code>）を書き換え、ビルド済みパックを <code>behavior_packs/</code>・<code>resource_packs/</code> に組み込んだ <code>dist/&lt;name&gt;-world-&lt;version&gt;.mcworld</code> を生成します。
                    </li>
                </ul>
            </ContentSection>

            <ContentSection>
                <h2>Usage</h2>
                <CodeBlock code='akhsync dist [directory...] [options]' lang='bash' />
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
                                    <code>directory...</code>
                                </td>
                                <td>配布パッケージに含めるアドオン ID を指定します。省略した場合はプロジェクト内のすべてのアドオンが対象になります。</td>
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
                                    <code>-t, --type &lt;type&gt;</code>
                                </td>
                                <td>
                                    出力形式（<code>addon</code> または <code>world</code>）を指定します。両方出力する場合はカンマ区切り（<code>-t addon,world</code>）または複数回指定（<code>-t addon -t world</code>）を使用します。
                                </td>
                                <td>
                                    <code>addon</code>
                                </td>
                            </tr>
                            <tr>
                                <td style={{ fontWeight: 600 }}>
                                    <code>-o, --only &lt;type&gt;</code>
                                </td>
                                <td>
                                    パッケージに含めるパック種別を <code>behavior</code>・<code>resource</code>・<code>all</code> から指定します。
                                </td>
                                <td>
                                    <code>all</code>
                                </td>
                            </tr>
                            <tr>
                                <td style={{ fontWeight: 600 }}>
                                    <code>--set-version &lt;semver&gt;</code>
                                </td>
                                <td>
                                    配布アーカイブに使用するバージョンを SemVer 形式（<code>x.y.z</code> または <code>x.y.z-prerelease</code>）で明示指定します。省略時の解決優先順位は下表を参照してください。
                                </td>
                                <td>自動解決</td>
                            </tr>
                            <tr>
                                <td style={{ fontWeight: 600 }}>
                                    <code>--set-world-name &lt;template&gt;</code>
                                </td>
                                <td>
                                    <code>.mcworld</code> の <code>level.dat</code> / <code>levelname.txt</code> に書き込むワールド名テンプレートを指定します。<code>{'{name}'}</code> はプロジェクトルートディレクトリ名、<code>{'{version}'}</code> は解決されたバージョンに置換されます。
                                </td>
                                <td>
                                    <code>&quot;{'{name}'} {'{version}'}&quot;</code>
                                </td>
                            </tr>
                            <tr>
                                <td style={{ fontWeight: 600 }}>
                                    <code>--debug</code>
                                </td>
                                <td>詳細なデバッグログを出力します（全コマンド共通のグローバルオプション）。</td>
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

                <Alert type='important' title='❗ world 出力の前提条件'>
                    <p>
                        <code>-t world</code> を指定する場合、プロジェクトルートにワールドディレクトリ（<code>akhsync.config.json</code> の <code>worldDirName</code>、デフォルトは <code>world</code>）が存在し、その中に有効な <code>level.dat</code> と <code>db/</code> ディレクトリが含まれている必要があります。元のワールドフォルダ自体は変更されません。
                    </p>
                </Alert>

                <Alert type='warning' title='⚠️ 複数タイプ指定の書き方（Cobra 形式）'>
                    <p>
                        <code>addon</code> と <code>world</code> の両方を出力する場合は、<code>-t addon,world</code>（カンマ区切り）または <code>-t addon -t world</code>（フラグ繰り返し）を指定してください。スペース区切り（<code>-t addon world</code>）は <code>world</code> がアドオン ID 引数として解釈されるためご注意ください。
                    </p>
                </Alert>
            </ContentSection>

            <ContentSection>
                <h2>バージョン自動解決の優先順位</h2>
                <p>
                    <code>--set-version</code> を省略した場合、以下の優先順位でバージョン文字列が決定されます:
                </p>
                <div className={styles.tableWrapper}>
                    <table className={styles.table}>
                        <thead>
                            <tr>
                                <th>出力形式</th>
                                <th>優先順位（左から順に採用）</th>
                            </tr>
                        </thead>
                        <tbody>
                            <tr>
                                <td style={{ fontWeight: 600 }}><code>.mcaddon</code></td>
                                <td>
                                    1. 各アドオンの <code>manifest.json</code> の <code>header.version</code> → 2. <code>package.json</code> の <code>version</code> → 3. <code>1.0.0</code>
                                </td>
                            </tr>
                            <tr>
                                <td style={{ fontWeight: 600 }}><code>.mcworld</code></td>
                                <td>
                                    1. <code>package.json</code> の <code>version</code> → 2. 単一アドオン時の <code>manifest.json</code> の <code>header.version</code> → 3. <code>1.0.0</code>
                                </td>
                            </tr>
                        </tbody>
                    </table>
                </div>
            </ContentSection>

            <ContentSection>
                <h2>Examples</h2>

                <h3>アドオン単体（.mcaddon）を生成（デフォルト）</h3>
                <CodeBlock code='akhsync dist' lang='bash' />

                <h3>.mcaddon と .mcworld の両方を生成（カンマ区切り / 繰り返し）</h3>
                <CodeBlock code={`akhsync dist -t addon,world\n# または\nakhsync dist -t addon -t world`} lang='bash' />

                <h3>バージョンとワールド名を明示指定して配布</h3>
                <CodeBlock code='akhsync dist -t addon,world --set-version 1.2.3 --set-world-name "My World v{version}"' lang='bash' />

                <h3>特定のアドオンのみビヘイビアパックを配布</h3>
                <CodeBlock code='akhsync dist my-addon --only behavior --set-version 2.0.0-beta.1' lang='bash' />
            </ContentSection>

            <ContentSection>
                <h2>よくある使用例</h2>
                <InfoBox>
                    <p>
                        <strong>💡 リリース前の確認ポイント</strong>
                        <br />
                        スペースを含むワールド名を指定する場合は、シェルの引数分割を避けるため引用符（<code>&quot;...&quot;</code>）で囲んでください。また、プレリリース版を配布する際は <code>--set-version 1.0.0-rc.1</code> のように SemVer プレリリース表記が利用できます。
                    </p>
                </InfoBox>
            </ContentSection>

            <NavigationButtons
                prev={{
                    href: '/commands/watch',
                    label: '← 前へ',
                    title: 'watch コマンド',
                }}
                next={{
                    href: '/config',
                    label: '次へ →',
                    title: '設定ファイル',
                }}
            />
        </>
    );
}
