import PageHeader from '@/components/PageHeader/PageHeader';
import ContentSection from '@/components/ContentSection/ContentSection';
import CodeBlock from '@/components/CodeBlock/CodeBlock';
import Alert from '@/components/Alert/Alert';
import NavigationButtons from '@/components/NavigationButtons/NavigationButtons';
import styles from './installation.module.css';

export default function Installation() {
    return (
        <>
            <PageHeader title='📦 インストール方法' description='npm ラッパーまたは GitHub Releases の単体バイナリで akhsync v2 を導入する' />

            <ContentSection>
                <h2>1. npm でインストール（JS / TS プロジェクト向け）</h2>
                <p>
                    <code>@akhstudio/akhsync</code> は、<code>optionalDependencies</code> を使ってお使いの OS・CPU アーキテクチャに合った Go 製ネイティブバイナリを自動的に配置する npm ラッパーパッケージです。
                </p>

                <Alert type='note' title='📌 動作要件'>
                    <p>
                        npm ラッパーの利用には <strong>Node.js 18.0.0 以上</strong> が必要です。<code>--no-optional</code> 付きでインストールするとプラットフォーム別バイナリが入らないためご注意ください。
                    </p>
                </Alert>

                <h3>プロジェクトへのローカルインストール（推奨）</h3>
                <CodeBlock code='npm install -D @akhstudio/akhsync' lang='bash' />
                <p>
                    開発依存関係（<code>devDependencies</code>）として追加され、<code>npx akhsync</code> や <code>package.json</code> の scripts から実行できます。
                </p>

                <h3>グローバルインストール</h3>
                <CodeBlock code='npm install -g @akhstudio/akhsync' lang='bash' />
                <p>
                    どのディレクトリからでも直接 <code>akhsync</code> コマンド（新規作成時の <code>akhsync init</code> など）を実行できるようになります。
                </p>
            </ContentSection>

            <ContentSection>
                <h2>2. スタンドアロンバイナリ（Node.js 不要）</h2>
                <p>
                    Node.js をインストールしていない環境や、Script API の型定義を使わない純粋なリソースパック / ビヘイビアパック開発では、単一バイナリを直接ダウンロードして利用できます。
                </p>

                <ol style={{ listStyle: 'decimal', paddingLeft: '2rem', color: 'var(--text-secondary)', marginBottom: '1rem' }}>
                    <li style={{ padding: '0.4rem 0' }}>
                        <a href='https://github.com/AKHstudio/akh_file_sync/releases' target='_blank' rel='noopener noreferrer'>
                            GitHub Releases
                        </a>{' '}
                        から対応する OS・アーキテクチャのアーカイブ（Windows は <code>.zip</code>、Linux / macOS は <code>.tar.gz</code>）をダウンロードします。
                    </li>
                    <li style={{ padding: '0.4rem 0' }}>
                        アーカイブを展開し、<code>akhsync</code>（Windows は <code>akhsync.exe</code>）を取り出します。
                    </li>
                    <li style={{ padding: '0.4rem 0' }}>
                        <code>PATH</code> の通ったディレクトリに配置します（Linux / macOS では必要に応じて <code>chmod +x akhsync</code> を実行）。
                    </li>
                </ol>

                <Alert type='tip' title='💡 カスタムバイナリの指定'>
                    <p>
                        npm ラッパー経由で任意のローカルビルドバイナリを使いたい場合は、環境変数 <code>AKHSYNC_BINARY_PATH</code> に実行ファイルのパスを指定できます。
                    </p>
                </Alert>
            </ContentSection>

            <ContentSection>
                <h2>対応プラットフォーム</h2>
                <p>npm のプラットフォーム別パッケージおよび GitHub Releases のバイナリは以下の 6 ターゲットに対応しています:</p>

                <div className={styles.tableWrapper}>
                    <table className={styles.table}>
                        <thead>
                            <tr>
                                <th>OS</th>
                                <th>アーキテクチャ</th>
                                <th>npm プラットフォームパッケージ</th>
                            </tr>
                        </thead>
                        <tbody>
                            <tr>
                                <td style={{ fontWeight: 600 }}>Windows</td>
                                <td><code>x64</code> / <code>arm64</code></td>
                                <td><code>@akhstudio/akhsync-win32-x64</code> / <code>@akhstudio/akhsync-win32-arm64</code></td>
                            </tr>
                            <tr>
                                <td style={{ fontWeight: 600 }}>Linux</td>
                                <td><code>x64</code> / <code>arm64</code></td>
                                <td><code>@akhstudio/akhsync-linux-x64</code> / <code>@akhstudio/akhsync-linux-arm64</code></td>
                            </tr>
                            <tr>
                                <td style={{ fontWeight: 600 }}>macOS</td>
                                <td><code>x64</code> / <code>arm64</code></td>
                                <td><code>@akhstudio/akhsync-darwin-x64</code> / <code>@akhstudio/akhsync-darwin-arm64</code></td>
                            </tr>
                        </tbody>
                    </table>
                </div>
            </ContentSection>

            <ContentSection>
                <h2>インストール方法の選択</h2>
                <div className={styles.tableWrapper}>
                    <table className={styles.table}>
                        <thead>
                            <tr>
                                <th>インストール方法</th>
                                <th>メリット</th>
                                <th>推奨用途</th>
                            </tr>
                        </thead>
                        <tbody>
                            <tr>
                                <td style={{ fontWeight: 600 }}>npm ローカル (<code>-D</code>)</td>
                                <td>プロジェクトごとにバージョンを固定・共有できる</td>
                                <td>チーム開発や Script API (TS / JS) プロジェクト</td>
                            </tr>
                            <tr>
                                <td style={{ fontWeight: 600 }}>npm グローバル (<code>-g</code>)</td>
                                <td>どこからでも <code>akhsync init</code> などを直接実行できる</td>
                                <td>複数プロジェクトの横断管理</td>
                            </tr>
                            <tr>
                                <td style={{ fontWeight: 600 }}>GitHub Releases バイナリ</td>
                                <td>Node.js 不要で単一ファイルだけで動作する</td>
                                <td>Node.js を使わない環境・CI での高速セットアップ</td>
                            </tr>
                        </tbody>
                    </table>
                </div>
            </ContentSection>

            <ContentSection>
                <h2>動作確認</h2>
                <p>インストールが完了したら、バージョン表示で正常に動作することを確認します:</p>
                <CodeBlock code='akhsync --version' lang='bash' />
                <p>
                    ローカルインストールの場合は <code>npx akhsync --version</code>（短縮形 <code>-v</code>）で確認できます。
                </p>
            </ContentSection>

            <NavigationButtons
                prev={{
                    href: '/',
                    label: '← 前へ',
                    title: 'ホーム',
                }}
                next={{
                    href: '/quickstart',
                    label: '次へ →',
                    title: 'クイックスタート',
                }}
            />
        </>
    );
}
