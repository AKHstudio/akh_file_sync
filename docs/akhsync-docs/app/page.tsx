import PageHeader from '@/components/PageHeader/PageHeader';
import ContentSection from '@/components/ContentSection/ContentSection';
import QuickLinkCard from '@/components/QuickLinkCard/QuickLinkCard';
import InfoBox from '@/components/InfoBox/InfoBox';
import styles from './page.module.css';

export default function Home() {
    return (
        <>
            <PageHeader title='🎮 akhsync ドキュメント' description='Minecraft Bedrock Edition アドオン開発のための高速な Go + esbuild 製 CLI ツール' isHero />

            <ContentSection id='home'>
                <h2>Welcome to akhsync v2</h2>
                <p>
                    <code>akhsync</code> v2 は、AKHStudio が開発した <strong>Go + esbuild</strong> 製の単一バイナリ CLI ツールです。Minecraft Bedrock Edition（統合版）のアドオン開発における初期化・ビルド・リンク同期・リアルタイム監視・配布アーカイブ生成を高速かつシンプルに実現します。
                </p>

                <InfoBox>
                    <p>
                        <strong>🚀 単一バイナリ &amp; ジャンクション同期で開発を高速化</strong>
                        <br />
                        毎回ファイルをコピーする代わりに NTFS ジャンクション（Windows）やシンボリックリンク（Linux / macOS）で Minecraft に直接リンクします。Node.js なしでもスタンドアロンバイナリとして動作します。
                    </p>
                </InfoBox>
            </ContentSection>

            <ContentSection>
                <h2>What is akhsync?</h2>
                <p>
                    <code>akhsync</code> は、<code>manifest.json</code> の自動検出と UUID 依存関係の解析により、自由なディレクトリ構成のアドオンプロジェクトをそのままビルド・同期・配布できる開発支援 CLI です。
                </p>

                <h3>主な機能</h3>
                <ul>
                    <li>
                        <span className={styles.badge}>Go + esbuild</span>
                        単一バイナリによる高速起動と TypeScript / JavaScript バンドル（ES2022 ESM・ソースマップ対応）
                    </li>
                    <li>
                        <span className={`${styles.badge} ${styles.secondary}`}>Link Sync</span>
                        NTFS ジャンクション / シンボリックリンクによる軽量かつべき等な同期（再ビルド時もリンクを維持）
                    </li>
                    <li>
                        <code>akhsync init</code> による UUIDv4 入りプロジェクト雛形の自動生成
                    </li>
                    <li>
                        <code>src/</code> ディレクトリ不要の柔軟なアドオン自動検出（UUID 依存関係で BP / RP を自動ペアリング）
                    </li>
                    <li>
                        <code>fsnotify</code> によるリアルタイム監視（200ms デバウンス付き自動ビルド＆同期）
                    </li>
                    <li>
                        Pure-Go 実装によるアドオン単位の <code>.mcaddon</code> および NBT ワールド名書き換え付き <code>.mcworld</code> 生成
                    </li>
                </ul>
            </ContentSection>

            <ContentSection>
                <h2>Quick Links</h2>
                <div className={styles.quickLinks}>
                    <QuickLinkCard href='/installation' title='📦 インストール' description='npm パッケージまたは単体バイナリの導入方法' />
                    <QuickLinkCard href='/quickstart' title='🚀 クイックスタート' description='akhsync init から始める最速ガイド' />
                    <QuickLinkCard href='#commands' title='⌨️ コマンド一覧' description='6 つのコマンドの詳細リファレンス' />
                    <QuickLinkCard href='/config' title='⚙️ 設定ファイル' description='akhsync.config.json と JSON Schema 設定' />
                </div>
            </ContentSection>

            <ContentSection id='commands'>
                <h2>コマンド一覧</h2>
                <p>
                    <code>akhsync</code> は以下の 6 つのサブコマンドを提供しています。全コマンド共通で <code>--debug</code>・<code>-h, --help</code> が利用でき、ルートコマンドで <code>-v, --version</code> を確認できます。
                </p>

                <div className={styles.quickLinks}>
                    <QuickLinkCard href='/commands/init' title='✨ init' description='新規アドオンプロジェクトの雛形を作成します' />
                    <QuickLinkCard href='/commands/build' title='🔨 build' description='アドオンを ./build/ へインプレースビルドします' />
                    <QuickLinkCard href='/commands/sync' title='🔄 sync' description='ジャンクション / シンボリックリンクで同期します' />
                    <QuickLinkCard href='/commands/async' title='🧹 async' description='同期済みのリンクを安全に解除します' />
                    <QuickLinkCard href='/commands/watch' title='👀 watch' description='ファイル変更を監視して自動ビルド＆同期します' />
                    <QuickLinkCard href='/commands/dist' title='📦 dist' description='.mcaddon / .mcworld の配布パッケージを作成します' />
                </div>
            </ContentSection>

            <ContentSection id='development'>
                <h2>リソース &amp; フィードバック</h2>
                <p>akhsync の詳細情報、バイナリダウンロード、フィードバックは以下のリンクからアクセスできます。</p>

                <div style={{ marginTop: '1.5rem' }}>
                    <a href='https://github.com/AKHstudio/akh_file_sync' className={styles.linkButton} target='_blank' rel='noopener noreferrer'>
                        📂 GitHub Repository
                    </a>
                    <a href='https://github.com/AKHstudio/akh_file_sync/releases' className={styles.linkButton} target='_blank' rel='noopener noreferrer'>
                        ⬇️ GitHub Releases
                    </a>
                    <a href='https://www.npmjs.com/package/@akhstudio/akhsync' className={styles.linkButton} target='_blank' rel='noopener noreferrer'>
                        📦 npm Package
                    </a>
                    <a href='https://github.com/AKHstudio/akh_file_sync/issues' className={`${styles.linkButton} ${styles.secondary}`} target='_blank' rel='noopener noreferrer'>
                        🐛 Issue Report
                    </a>
                </div>

                <InfoBox style={{ marginTop: '2rem' }}>
                    <p>
                        <strong>📢 バグ報告やフィードバック</strong>
                        <br />
                        GitHub リポジトリの{' '}
                        <a href='https://github.com/AKHstudio/akh_file_sync/issues' target='_blank' rel='noopener noreferrer'>
                            Issues セクション
                        </a>{' '}
                        で受け付けています。お気軽にご報告ください。
                    </p>
                </InfoBox>
            </ContentSection>
        </>
    );
}
