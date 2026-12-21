import PageHeader from '@/components/PageHeader/PageHeader';
import ContentSection from '@/components/ContentSection/ContentSection';
import CodeBlock from '@/components/CodeBlock/CodeBlock';
import InfoBox from '@/components/InfoBox/InfoBox';
import Alert from '@/components/Alert/Alert';
import NavigationButtons from '@/components/NavigationButtons/NavigationButtons';
import styles from '../commands.module.css';

export default function BuildCommand() {
    return (
        <>
            <PageHeader title='🔨 akhsync build' description='アドオンを esbuild でバンドルし ./build/ に出力するコマンド' />

            <ContentSection>
                <h2>概要</h2>
                <p>
                    プロジェクトルート配下から自動検出したアドオンをビルドし、<code>./build/&lt;addonID&gt;/behavior_packs</code> および <code>./build/&lt;addonID&gt;/resource_packs</code> に出力します。
                </p>
                <p>
                    ビヘイビアパックにスクリプトモジュール（<code>.ts</code> / <code>.mts</code> / <code>.cts</code> / <code>.js</code> / <code>.mjs</code> / <code>.cjs</code>）がある場合は、内蔵の <strong>esbuild</strong> で ES2022 ESM 形式へ高速バンドルします（<code>@minecraft/*</code> モジュールは自動で external 扱い）。ルートに <code>tsconfig.json</code> が存在する場合は自動で参照されます。
                </p>

                <Alert type='tip' title='💡 インプレース更新で同期リンクを維持'>
                    <p>
                        v2 の <code>build</code> は各パックの出力ディレクトリ自体を削除せず、<strong>配下の子ファイルのみを入れ替える（インプレース更新）</strong>ため、<code>akhsync sync</code> で作成した NTFS ジャンクションやシンボリックリンクが再ビルド後も壊れずに維持されます。
                    </p>
                </Alert>
            </ContentSection>

            <ContentSection>
                <h2>Usage</h2>
                <CodeBlock code='akhsync build [directory...] [options]' lang='bash' />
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
                                <td>
                                    ビルド対象のアドオン ID（ディレクトリ名から自動導出）を 1 つ以上指定します。省略した場合はプロジェクト内で検出されたすべてのアドオンがビルドされます。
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
                                    <code>-d, --development</code>
                                </td>
                                <td>開発モードでビルドを行います。リンク形式のソースマップ（<code>.js.map</code>）を出力し、コードの minify（圧縮）を無効化します。</td>
                                <td>
                                    <code>false</code>
                                </td>
                            </tr>
                            <tr>
                                <td style={{ fontWeight: 600 }}>
                                    <code>-o, --only &lt;type&gt;</code>
                                </td>
                                <td>
                                    ビルド対象のパック種別を <code>behavior</code>・<code>resource</code>・<code>all</code> から指定します。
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

                <h3>本番モードで全アドオンをビルド（minify 有効・ソースマップなし）</h3>
                <CodeBlock code='akhsync build' lang='bash' />

                <h3>開発モードでビルド（ソースマップ出力・minify 無効）</h3>
                <CodeBlock code='akhsync build -d' lang='bash' />

                <h3>特定のアドオンのみビルド</h3>
                <CodeBlock code='akhsync build my-addon extra-addon' lang='bash' />

                <h3>ビヘイビアパックのみビルド</h3>
                <CodeBlock code='akhsync build --only behavior' lang='bash' />

                <h3>デバッグログ付きでビルド</h3>
                <CodeBlock code='akhsync build --debug' lang='bash' />
            </ContentSection>

            <ContentSection>
                <h2>よくある使用例</h2>
                <InfoBox>
                    <p>
                        <strong>💡 開発ビルドと本番ビルドの使い分け</strong>
                        <br />
                        デバッグ中は <code>akhsync build -d</code> を使用すると Minecraft Bedrock Debugger でソースマップによるブレークポイント設定が利用しやすくなります。配布時はデフォルト（フラグなし）の本番ビルドまたは <code>akhsync dist</code> を使用してください。
                    </p>
                </InfoBox>
            </ContentSection>

            <NavigationButtons
                prev={{
                    href: '/commands/init',
                    label: '← 前へ',
                    title: 'init コマンド',
                }}
                next={{
                    href: '/commands/sync',
                    label: '次へ →',
                    title: 'sync コマンド',
                }}
            />
        </>
    );
}
