import PageHeader from '@/components/PageHeader/PageHeader';
import ContentSection from '@/components/ContentSection/ContentSection';
import CodeBlock from '@/components/CodeBlock/CodeBlock';
import Alert from '@/components/Alert/Alert';
import InfoBox from '@/components/InfoBox/InfoBox';
import NavigationButtons from '@/components/NavigationButtons/NavigationButtons';
import styles from './config.module.css';

export default function ConfigPage() {
    return (
        <>
            <PageHeader title='⚙️ 設定ファイル' description='akhsync.config.json と JSON Schema によるプロジェクト設定' />

            <ContentSection>
                <h2>概要</h2>
                <p>
                    <code>akhsync</code> v2 では、プロジェクトルートに <code>akhsync.config.json</code> を配置することで同期先ディレクトリやワールドディレクトリ名をカスタマイズできます。
                </p>
                <p>
                    設定ファイルは<strong>任意</strong>です。<code>akhsync.config.json</code> が存在しない場合は、すべての項目にデフォルト値が適用されます。
                </p>
            </ContentSection>

            <ContentSection>
                <h2>記述例（JSON Schema 対応）</h2>
                <p>
                    <code>$schema</code> に公式スキーマ URL を指定すると、VS Code などのエディタでキー補完・説明表示・バリデーションが有効になります。
                </p>

                <CodeBlock
                    lang='akhsync.config.json'
                    code={`{
  "$schema": "https://raw.githubusercontent.com/AKHstudio/akh_file_sync/main/schema.json",
  "syncTargetDir": "./com.mojang",
  "worldDirName": "world"
}`}
                />

                <Alert type='tip' title='💡 デフォルトの Minecraft フォルダを使う場合'>
                    <p>
                        通常の Minecraft Bedrock インストール先へ同期する場合は、<code>syncTargetDir</code> を省略してください。<code>akhsync init</code> も <code>syncTargetDir</code> を省略した最小構成を生成します。
                    </p>
                </Alert>

                <CodeBlock
                    lang='akhsync.config.json'
                    code={`{
  "$schema": "https://raw.githubusercontent.com/AKHstudio/akh_file_sync/main/schema.json",
  "worldDirName": "world"
}`}
                />
            </ContentSection>

            <ContentSection>
                <h2>設定項目一覧</h2>
                <p>
                    <code>akhsync.config.json</code> では以下のプロパティのみ許可されています（<code>additionalProperties: false</code>）。未定義のキー、重複キー、<code>null</code> 値は読み込みエラーになります。
                </p>

                <div className={styles.tableWrapper}>
                    <table className={styles.table}>
                        <thead>
                            <tr>
                                <th>プロパティ</th>
                                <th>型</th>
                                <th>デフォルト値</th>
                                <th>説明</th>
                            </tr>
                        </thead>
                        <tbody>
                            <tr>
                                <td style={{ fontWeight: 600 }}>
                                    <code>$schema</code>
                                </td>
                                <td><code>string</code></td>
                                <td>なし</td>
                                <td>エディタ補完・検証用の JSON Schema URL。実行時の動作には影響しません。</td>
                            </tr>
                            <tr>
                                <td style={{ fontWeight: 600 }}>
                                    <code>syncTargetDir</code>
                                </td>
                                <td><code>string</code></td>
                                <td>
                                    <code>%AppData%\Minecraft Bedrock\Users\Shared\games\com.mojang</code>
                                    <br />
                                    （OS 標準設定ディレクトリ配下）
                                </td>
                                <td>
                                    同期先の <code>com.mojang</code> ディレクトリへのパス。相対パスを指定した場合はプロジェクトルート基準で解決されます。空白のみの文字列は指定できません。
                                </td>
                            </tr>
                            <tr>
                                <td style={{ fontWeight: 600 }}>
                                    <code>worldDirName</code>
                                </td>
                                <td><code>string</code></td>
                                <td><code>&quot;world&quot;</code></td>
                                <td>
                                    <code>akhsync dist -t world</code> で参照する、プロジェクトルート直下のワールドディレクトリ名。単一のディレクトリ名のみ指定可能で、パス区切り文字（<code>/</code>・<code>\</code>）や <code>.</code>・<code>..</code> は使用できません。
                                </td>
                            </tr>
                        </tbody>
                    </table>
                </div>

                <InfoBox>
                    <p>
                        <strong>📌 遅延解決（Headless / CI 環境対応）</strong>
                        <br />
                        <code>syncTargetDir</code> のデフォルトパス解決は <code>sync</code>・<code>async</code>・<code>watch</code> 実行時にのみ行われるため、Minecraft が入っていない CI 環境でも <code>akhsync build</code> や <code>akhsync dist</code> は問題なく動作します。
                    </p>
                </InfoBox>
            </ContentSection>

            <ContentSection>
                <h2>v1 からの移行</h2>
                <Alert type='important' title='❗ 旧 JS / TS 設定ファイルは v2 で廃止されました'>
                    <p>
                        v1 で使用されていた <code>.js</code> / <code>.cjs</code> / <code>.mjs</code> / <code>.ts</code> / <code>.mts</code> 形式の設定ファイルは v2 ではサポートされていません。旧設定ファイルが残ったまま実行すると、<code>akhsync.config.json</code> への移行を促すエラーが表示されます。
                    </p>
                </Alert>

                <p>移行手順:</p>
                <ol style={{ listStyle: 'decimal', paddingLeft: '2rem', color: 'var(--text-secondary)' }}>
                    <li style={{ padding: '0.4rem 0' }}>
                        設定値（<code>syncTargetDir</code>・<code>worldDirName</code>）をプロジェクトルートの <code>akhsync.config.json</code> に JSON 形式で転記します。
                    </li>
                    <li style={{ padding: '0.4rem 0' }}>
                        旧ファイル（<code>akhsync.config.js</code> 等）を削除します。
                    </li>
                    <li style={{ padding: '0.4rem 0' }}>
                        <code>akhsync build</code> で正常に読み込まれることを確認します。
                    </li>
                </ol>
            </ContentSection>

            <NavigationButtons
                prev={{
                    href: '/commands/dist',
                    label: '← 前へ',
                    title: 'dist コマンド',
                }}
                next={{
                    href: '/#development',
                    label: '次へ →',
                    title: '開発用ドキュメント',
                }}
            />
        </>
    );
}
