import PageHeader from '@/components/PageHeader/PageHeader';
import ContentSection from '@/components/ContentSection/ContentSection';
import CodeBlock from '@/components/CodeBlock/CodeBlock';
import InfoBox from '@/components/InfoBox/InfoBox';
import Alert from '@/components/Alert/Alert';
import NavigationButtons from '@/components/NavigationButtons/NavigationButtons';
import styles from '../commands.module.css';

export default function AsyncCommand() {
    return (
        <>
            <PageHeader title='🧹 akhsync async' description='同期済みのジャンクション / シンボリックリンクを安全に解除するコマンド' />

            <ContentSection>
                <h2>概要</h2>
                <p>
                    <code>akhsync sync</code> で <code>development_behavior_packs</code>・<code>development_resource_packs</code> に作成した <code>akhsync-&lt;addonID&gt;</code> のジャンクション / シンボリックリンクを解除します。
                </p>
                <p>
                    引数なしで実行した場合は、現在のプロジェクトで検出されたアドオンに加えて、本プロジェクトの <code>./build/</code> を指している孤立した <code>akhsync-*</code> リンク（削除済み・リネーム済みアドオンの残りリンク）も自動的に検出してクリーンアップします。
                </p>
            </ContentSection>

            <ContentSection>
                <h2>Usage</h2>
                <CodeBlock code='akhsync async [directory...] [options]' lang='bash' />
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
                                <td>リンク解除対象のアドオン ID を指定します。省略した場合はプロジェクトのすべての同期リンク（孤立リンクを含む）が解除されます。</td>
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
                                    <code>-o, --only &lt;type&gt;</code>
                                </td>
                                <td>
                                    リンク解除対象のパック種別を <code>behavior</code>・<code>resource</code>・<code>all</code> から指定します。
                                </td>
                                <td>
                                    <code>all</code>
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

                <h3>すべての同期リンクを解除</h3>
                <CodeBlock code='akhsync async' lang='bash' />

                <h3>特定のアドオンのみリンク解除</h3>
                <CodeBlock code='akhsync async my-addon extra-addon' lang='bash' />

                <h3>ビヘイビアパックのみリンク解除</h3>
                <CodeBlock code='akhsync async --only behavior' lang='bash' />
            </ContentSection>

            <ContentSection>
                <h2>安全性とよくある使用例</h2>
                <InfoBox>
                    <p>
                        <strong>💡 使用シーン</strong>
                        <br />
                        別のプロジェクトへ切り替える前や、Minecraft の開発用パック一覧をクリーンな状態に戻したい場合に使用します。リンクのみを削除するため、プロジェクト内のソースコードや <code>./build/</code> の成果物は一切削除されません。
                    </p>
                </InfoBox>

                <Alert type='note' title='📌 実ディレクトリ保護'>
                    <p>
                        <code>async</code> は削除前に対象がジャンクション / シンボリックリンクであることを事前検証します。万が一リンクではない通常のディレクトリやファイルが配置されている場合は削除せずエラーで安全に停止します。
                    </p>
                </Alert>
            </ContentSection>

            <NavigationButtons
                prev={{
                    href: '/commands/sync',
                    label: '← 前へ',
                    title: 'sync コマンド',
                }}
                next={{
                    href: '/commands/watch',
                    label: '次へ →',
                    title: 'watch コマンド',
                }}
            />
        </>
    );
}
