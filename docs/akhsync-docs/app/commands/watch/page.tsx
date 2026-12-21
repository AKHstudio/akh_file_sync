import PageHeader from '@/components/PageHeader/PageHeader';
import ContentSection from '@/components/ContentSection/ContentSection';
import CodeBlock from '@/components/CodeBlock/CodeBlock';
import InfoBox from '@/components/InfoBox/InfoBox';
import Alert from '@/components/Alert/Alert';
import NavigationButtons from '@/components/NavigationButtons/NavigationButtons';
import styles from '../commands.module.css';

export default function WatchCommand() {
    return (
        <>
            <PageHeader title='👀 akhsync watch' description='プロジェクトの変更をリアルタイム監視して自動ビルド・同期するコマンド' />

            <ContentSection>
                <h2>概要</h2>
                <p>
                    起動時に初回のビルドとリンク同期を実行した後、<code>fsnotify</code> を用いてプロジェクトルート配下のビヘイビアパック・リソースパック双方のファイル変更を再帰的に監視します。
                </p>
                <p>
                    変更を検知すると <strong>200ms のデバウンス</strong> 後に自動的に再ビルド＆同期を実行します。新規に作成されたサブディレクトリも自動で監視対象に追加されます。
                </p>

                <Alert type='note' title='📌 自動除外されるディレクトリ'>
                    <p>
                        無限ループや不要な再ビルドを防ぐため、<code>build/</code>・<code>dist/</code>・ワールドディレクトリ（<code>worldDirName</code>）・<code>syncTargetDir</code>・<code>node_modules/</code>・ドット始まりディレクトリ（<code>.git</code> 等）の変更は自動的に無視されます。
                    </p>
                </Alert>
            </ContentSection>

            <ContentSection>
                <h2>Usage</h2>
                <CodeBlock code='akhsync watch [directory...] [options]' lang='bash' />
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
                                <td>自動ビルド＆同期の対象とするアドオン ID を指定します。省略した場合はプロジェクト内のすべてのアドオンが対象になります。</td>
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
                                <td>開発モード（ソースマップ付き・minify 無効）で自動ビルド＆同期を行います。</td>
                                <td>
                                    <code>false</code>
                                </td>
                            </tr>
                            <tr>
                                <td style={{ fontWeight: 600 }}>
                                    <code>-o, --only &lt;type&gt;</code>
                                </td>
                                <td>
                                    ビルド＆同期対象のパック種別を <code>behavior</code>・<code>resource</code>・<code>all</code> から指定します。
                                </td>
                                <td>
                                    <code>all</code>
                                </td>
                            </tr>
                            <tr>
                                <td style={{ fontWeight: 600 }}>
                                    <code>--debug</code>
                                </td>
                                <td>検知したファイルイベントを含む詳細なデバッグログを出力します（全コマンド共通のグローバルオプション）。</td>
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

                <h3>開発モードで監視（推奨）</h3>
                <CodeBlock code='akhsync watch -d' lang='bash' />

                <h3>通常モードで監視</h3>
                <CodeBlock code='akhsync watch' lang='bash' />

                <h3>特定アドオンのビヘイビアパックのみ監視</h3>
                <CodeBlock code='akhsync watch my-addon -d --only behavior' lang='bash' />

                <h3>デバッグログ付きで監視</h3>
                <CodeBlock code='akhsync watch -d --debug' lang='bash' />
            </ContentSection>

            <ContentSection>
                <h2>よくある使用例</h2>
                <InfoBox>
                    <p>
                        <strong>💡 リアルタイム開発ワークフロー</strong>
                        <br />
                        <code>akhsync watch -d</code> を起動したままエディタでスクリプトやリソースを編集すると、保存のたびに自動ビルド＆ジャンクション経由で Minecraft に反映されます。ビルドエラーが発生しても監視は継続し、修正して保存すれば自動で再ビルドされます。
                    </p>
                </InfoBox>

                <Alert type='tip' title='💡 監視の停止方法'>
                    <p>
                        監視を終了するには、ターミナルで <code>Ctrl + C</code> を押してください（<code>SIGINT</code> / <code>SIGTERM</code> を受け取って安全に終了します）。
                    </p>
                </Alert>
            </ContentSection>

            <NavigationButtons
                prev={{
                    href: '/commands/async',
                    label: '← 前へ',
                    title: 'async コマンド',
                }}
                next={{
                    href: '/commands/dist',
                    label: '次へ →',
                    title: 'dist コマンド',
                }}
            />
        </>
    );
}
