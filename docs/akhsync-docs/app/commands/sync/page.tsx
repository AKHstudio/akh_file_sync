import PageHeader from '@/components/PageHeader/PageHeader';
import ContentSection from '@/components/ContentSection/ContentSection';
import CodeBlock from '@/components/CodeBlock/CodeBlock';
import InfoBox from '@/components/InfoBox/InfoBox';
import Alert from '@/components/Alert/Alert';
import NavigationButtons from '@/components/NavigationButtons/NavigationButtons';
import styles from '../commands.module.css';

export default function SyncCommand() {
    return (
        <>
            <PageHeader title='🔄 akhsync sync' description='ビルド成果物をジャンクション / シンボリックリンクで Minecraft へ同期するコマンド' />

            <ContentSection>
                <h2>概要</h2>
                <p>
                    アドオンをビルドし、<code>syncTargetDir</code>（デフォルトは Minecraft Bedrock の <code>com.mojang</code>）配下の <code>development_behavior_packs</code> および <code>development_resource_packs</code> へ、軽量なディレクトリリンク（<code>akhsync-&lt;addonID&gt;</code>）を作成します。
                </p>

                <Alert type='tip' title='💡 ファイルコピー不要のべき等リンク同期'>
                    <p>
                        v2 では毎回ファイルを丸ごとコピーする代わりに、<strong>Windows では NTFS ディレクトリジャンクション（管理者権限不要）</strong>、<strong>Linux / macOS ではシンボリックリンク</strong>を作成します。
                    </p>
                    <p>
                        既に正しいビルド出力先を指すリンクが存在する場合はそのまま維持（べき等）され、リンク先が異なる場合のみ安全に張り替えます。
                    </p>
                </Alert>
            </ContentSection>

            <ContentSection>
                <h2>Process</h2>
                <p>
                    <code>sync</code> コマンドは以下の手順で実行されます:
                </p>
                <ol style={{ listStyle: 'decimal', paddingLeft: '2rem', color: 'var(--text-secondary)' }}>
                    <li style={{ padding: '0.5rem 0' }}>
                        対象のアドオンを <code>./build/</code> にインプレースビルドします（<code>--no-build</code> 指定時はスキップ）。
                    </li>
                    <li style={{ padding: '0.5rem 0' }}>
                        リンク先（<code>development_behavior_packs/akhsync-&lt;addonID&gt;</code>・<code>development_resource_packs/akhsync-&lt;addonID&gt;</code>）を事前検証します（同名の通常ディレクトリ・ファイルがある場合は上書きせず安全にエラー停止）。
                    </li>
                    <li style={{ padding: '0.5rem 0' }}>
                        必要なジャンクション / シンボリックリンクを作成または更新します（途中で失敗した場合は自動ロールバック）。
                    </li>
                </ol>
            </ContentSection>

            <ContentSection>
                <h2>Usage</h2>
                <CodeBlock code='akhsync sync [directory...] [options]' lang='bash' />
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
                                <td>同期対象のアドオン ID を指定します。省略した場合はプロジェクト内のすべてのアドオンが同期されます。</td>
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
                                    <code>-d, --development</code>
                                </td>
                                <td>開発モード（ソースマップ付き・minify 無効）でビルドしてからリンク同期します。</td>
                                <td>
                                    <code>false</code>
                                </td>
                            </tr>
                            <tr>
                                <td style={{ fontWeight: 600 }}>
                                    <code>-o, --only &lt;type&gt;</code>
                                </td>
                                <td>
                                    同期対象のパック種別を <code>behavior</code>・<code>resource</code>・<code>all</code> から指定します。
                                </td>
                                <td>
                                    <code>all</code>
                                </td>
                            </tr>
                            <tr>
                                <td style={{ fontWeight: 600 }}>
                                    <code>--no-build</code>
                                </td>
                                <td>
                                    ビルドをスキップし、既存の <code>./build/</code> 成果物へのリンク作成・更新のみを実行します。
                                </td>
                                <td>
                                    <code>false</code>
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
            </ContentSection>

            <ContentSection>
                <h2>Examples</h2>

                <h3>ビルド＆リンク同期</h3>
                <CodeBlock code='akhsync sync' lang='bash' />

                <h3>開発モードでビルド＆同期</h3>
                <CodeBlock code='akhsync sync -d' lang='bash' />

                <h3>ビルドをスキップして既存ビルドをリンク</h3>
                <CodeBlock code='akhsync sync --no-build' lang='bash' />

                <h3>特定アドオンのリソースパックのみ同期</h3>
                <CodeBlock code='akhsync sync my-addon --only resource' lang='bash' />
            </ContentSection>

            <ContentSection>
                <h2>よくある使用例</h2>
                <InfoBox>
                    <p>
                        <strong>💡 開発時のワークフロー</strong>
                        <br />
                        一度 <code>akhsync sync -d</code> でリンクを作成すれば、以降は <code>akhsync build -d</code> で再ビルドするだけで Minecraft 側の参照先が即座に更新されます。自動反映したい場合は <code>akhsync watch -d</code> を使うとさらに快適です。
                    </p>
                </InfoBox>
            </ContentSection>

            <NavigationButtons
                prev={{
                    href: '/commands/build',
                    label: '← 前へ',
                    title: 'build コマンド',
                }}
                next={{
                    href: '/commands/async',
                    label: '次へ →',
                    title: 'async コマンド',
                }}
            />
        </>
    );
}
