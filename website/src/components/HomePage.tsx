import { For, createSignal, onCleanup, onMount } from 'solid-js';
import { Dynamic } from 'solid-js/web';
import { Link } from './Link';
import CliShowcase from './CliShowcase';
import SessionWall from './SessionWall';
import HeroTerminal from './HeroTerminal';
import {
  ArrowRightIcon,
  ArrowUpRightIcon,
  BellIcon,
  BotIcon,
  DownloadIcon,
  LayersIcon,
  PauseIcon,
  PhoneIcon,
  PlayIcon,
  PuzzleIcon,
  ServerIcon,
  TerminalIcon,
} from './Icons';
import { localize, pageHead, type Locale } from '../lib/i18n';

const icons = [TerminalIcon, LayersIcon, ServerIcon, BellIcon, BotIcon, PhoneIcon, PuzzleIcon, ArrowRightIcon];
const featureLinks = [
  '/docs/configuration',
  '/docs/panes',
  '/docs/sessions',
  '/docs/status',
  '/docs/agents',
  '/docs/quick-start',
  '/docs/plugin-tutorial',
  '/docs/pane-collaboration',
];

// Keep each workflow linked to the guide in the active language.
type Frontier = {
  prompt: string;
  name: string;
  summary: string;
  points: string[];
  cmd: string;
  href: string;
  link: string;
};

const frontiers: Record<Locale, Frontier[]> = {
  en: [
    {
      name: 'Parallel Universe',
      summary: 'Give several agents the same prompt in separate worktrees. Preview the results side by side and combine the parts you prefer.',
      points: ['Detect the preview server in each worktree', 'Mirror clicks, typing and navigation', 'Compare tests, memory and response times'],
      prompt: '/universe Compare three search designs',
      cmd: '$ hyla universe preview <id> --pane',
      href: '/docs/universe',
      link: 'Parallel Universe guide',
    },
    {
      name: 'Dream Mode',
      summary: 'Schedule a one-time run in isolated worktrees. In the morning, inspect the results and decide which changes to keep.',
      points: ['Limit time, CPU and memory per task', 'Set token and cost budgets for Claude', 'Review and replay tasks in the desktop app'],
      prompt: '/dream Plan a test run for 23:00',
      cmd: '$ hyla dream start --at 23:00 --dry-run',
      href: '/docs/dream',
      link: 'Dream Mode guide',
    },
    {
      name: 'Agent Wormhole',
      summary: 'Move a work in progress to another machine. Pack a private directory, transfer it securely and restore into a fresh checkout.',
      points: ['Keep staged and unstaged edits separate', 'Choose which pane supplies task context', 'Continue in a new agent session'],
      prompt: '/wormhole Continue on my laptop',
      cmd: '$ hyla help wormhole',
      href: '/docs/wormhole',
      link: 'Agent Wormhole guide',
    },
    {
      name: 'Hyla Swarm',
      summary: 'Keep the current agent as coordinator and assign roles to workers in adjacent panes. Follow the conversation on the shared board.',
      points: ['Use path claims or isolated worktrees', 'Route messages with mentions and channels', 'Review members and post from Swarm Board'],
      prompt: '/pane-swarm Split API and test work',
      cmd: '$ hyla swarm board --unread',
      href: '/docs/swarm',
      link: 'Hyla Swarm guide',
    },
  ],
  ja: [
    {
      name: 'Parallel Universe',
      summary: '同じ依頼を複数のエージェントに渡し、別々の作業ツリーで作った結果を並べて比較します。',
      points: ['起動コマンドを自動検出', 'クリック、入力、ページ遷移を同期', 'テスト結果、メモリ、応答時間を比較'],
      prompt: '/universe 検索画面の案を3つ比較',
      cmd: '$ hyla universe preview <id> --pane',
      href: '/docs/universe',
      link: 'Parallel Universe ガイド',
    },
    {
      name: 'Dream Mode',
      summary: '夜間の実行を予約し、独立した作業ツリーで改善案を試します。翌朝に結果を確認して採用する変更を選べます。',
      points: ['時間、CPU、メモリの上限を設定', 'Claude のトークンと費用を管理', 'デスクトップで確認して再実行'],
      prompt: '/dream 今夜23時のテストを計画',
      cmd: '$ hyla dream start --at 23:00 --dry-run',
      href: '/docs/dream',
      link: 'Dream Mode ガイド',
    },
    {
      name: 'Agent Wormhole',
      summary: '作業中のプロジェクトを非公開ディレクトリにまとめます。安全に転送し、別のマシンで復元できます。',
      points: ['ステージ済みと未ステージの変更を区別', '必要なペインの作業履歴を選択', '新しいセッションで作業を再開'],
      prompt: '/wormhole 別のマシンで続ける',
      cmd: '$ hyla help wormhole',
      href: '/docs/wormhole',
      link: 'Agent Wormhole ガイド',
    },
    {
      name: 'Hyla Swarm',
      summary: '今のエージェントが調整役となり、隣のペインに役割を割り当てます。進捗は共有ボードで確認できます。',
      points: ['パスの予約や作業ツリーで分担', 'メンションとチャンネルで連絡', 'デスクトップでメンバーを確認して投稿'],
      prompt: '/pane-swarm API とテストを分担',
      cmd: '$ hyla swarm board --unread',
      href: '/docs/swarm',
      link: 'Hyla Swarm ガイド',
    },
  ],
  zh: [
    {
      name: 'Parallel Universe 平行宇宙编程',
      summary: '把同一份需求交给多个智能体，在独立工作树中并排预览各自的实现，再把喜欢的部分合成新版本。',
      points: ['自动识别各工作树的启动命令', '同步点击、输入与页面跳转', '比较测试结果、内存和响应时间'],
      prompt: '/universe 给我三个搜索方案并比较',
      cmd: '$ hyla universe preview <id> --pane',
      href: '/docs/universe',
      link: 'Parallel Universe 指南',
    },
    {
      name: 'Dream Mode 做梦模式',
      summary: '预约夜间任务，让智能体在独立工作树中尝试改进。第二天查看晨报，决定保留哪些修改。',
      points: ['限制每个任务的时间、CPU 和内存', '为 Claude 设置 token 和费用预算', '在桌面评审并重放实验'],
      prompt: '/dream 今晚 23 点跑测试，先预演',
      cmd: '$ hyla dream start --at 23:00 --dry-run',
      href: '/docs/dream',
      link: 'Dream Mode 指南',
    },
    {
      name: 'Agent Wormhole 跨机器工作迁移',
      summary: '将手头的工作打包到私有目录。安全传输后，在另一台机器的新目录中继续开发。',
      points: ['保留暂存和未暂存修改的区别', '按需携带指定窗格的任务上下文', '从新的智能体会话继续'],
      prompt: '/wormhole 换台电脑继续开发',
      cmd: '$ hyla help wormhole',
      href: '/docs/wormhole',
      link: 'Agent Wormhole 指南',
    },
    {
      name: 'Hyla Swarm 多智能体协作群',
      summary: '让当前智能体负责协调，在相邻窗格里按角色分工。你可以在共享消息板上跟进每个人的进度。',
      points: ['认领文件路径或使用独立工作树', '用提及和频道分发消息', '在桌面查看成员状态并发帖'],
      prompt: '/pane-swarm 把接口和测试分工并行开发',
      cmd: '$ hyla swarm board --unread',
      href: '/docs/swarm',
      link: 'Hyla Swarm 指南',
    },
  ],
};

const frontierHead: Record<Locale, { kicker: string; title: string; lead: string; more: string }> = {
  en: {
    kicker: '07 — experimental features',
    title: 'Agent workflows',
    lead: 'Session → AI Workspace · Press Cmd/Ctrl+Shift+I and type “compare three search designs”. Copy the suggested prompt into your agent. These examples follow the current source.',
    more: 'View the roadmap',
  },
  ja: {
    kicker: '07 — 実験的な機能',
    title: 'エージェントの使い方',
    lead: 'セッション → AI ワークスペース · Cmd/Ctrl+Shift+I で「検索画面の案を3つ比較」と入力し、おすすめの指示をエージェントに貼り付けます。例は現在のソースに対応しています。',
    more: 'ロードマップを見る',
  },
  zh: {
    kicker: '07 — 实验特性',
    title: '智能体工作流',
    lead: '会话 → AI 工作台 · 按 Cmd/Ctrl+Shift+I，输入“给我三个搜索方案”，复制推荐的提示词，粘贴给智能体。以下示例对应当前源码。',
    more: '查看功能路线图',
  },
};

// Every machine Hyla drives, or is made of: the ticker between the hero and
// the window.
const ticker = [
  'Claude Code',
  'Codex',
  'OpenCode',
  'Pi',
  'Pigo',
  'Gemini',
  'Ghostty',
  'tmux',
  'lazygit',
  'yazi',
  'Android',
  'pair code',
  'hyla CLI',
];

const LINUX_POCKET = 'https://github.com/smallnest/hyla-pocket';

// Each card says where it comes from: the terminal Hyla forked, or Hyla
// itself.
type CollabMode = {
  id: string;
  tab: string;
  tag: string;
  title: string;
  body: string;
  cmd: string;
  points: string[];
  image: string;
  alt: string;
};

type Feature = {
  from: 'kero' | 'hyla';
  title: string;
  body: string;
  points: string[];
  label: string;
};

const copy = {
  en: {
    title: 'Hyla — a terminal for coding agents',
    description:
      'A terminal for coding agents: sessions outlive the window, the sidebar says who needs you, and a phone reads the same sessions.',
    eyebrow: 'Hyla · protocol 4',
    hero: ['Run your', 'agents.'],
    lead: 'One window for every agent in flight. Sessions outlive the window, and the sidebar says who needs you.',
    getStarted: 'Get started',
    download: 'Download',
    stats: ['sessions outlive the window', 'ghostty · panes · themes', 'macos · windows · linux'],
    appKicker: '01 — the window',
    appTitle: 'Every agent, one window',
    appLead: 'An agent reviews, lazygit shows the diff, and the dev server runs beside them.',
    appAlt: 'Hyla’s window: a session list in the sidebar, and an agent working in the pane beside it',
    demoKicker: '02 — the loop',
    demoTitle: 'Start it, close it, come back',
    demoLead: 'Sessions live in hylad, so quitting Hyla leaves them running.',
    demoLabels: { working: 'working', done: 'turn done' },
    cliKicker: '03 — the shell',
    cliTitle: 'Drive it from the shell',
    cliLead: 'Start, split, type, wait and read — from your shell or your agent’s.',
    collabKicker: '04 — pane collaboration',
    collabTitle: 'Five ways panes talk',
    collabLead: 'Panes stay isolated by default, then share context cleanly when you want them to.',
    collabLink: 'Read the collaboration guide',
    collabModes: [
      {
        id: 'handoff',
        tab: '01 Handoff',
        tag: '⌘⇧X / Ctrl+Alt+X',
        title: 'Cross-agent handoff in one step',
        body: 'Extract recent timeline turns, git status, and shared notes into a structured Markdown brief, then open a new split agent or feed an existing pane.',
        cmd: '$ hyla handoff --to codex "Implement and test the login handler"',
        points: ['claude, codex, agy, opencode, pi', 'brief file on disk, zero paste truncation', 'split new or reuse existing pane'],
        image: '/pane-handoff.jpg',
        alt: 'Hyla cross-pane handoff dialog choosing split or existing pane target',
      },
      {
        id: 'context',
        tab: '02 Shared Context',
        tag: '⌥⌘I · Info panel',
        title: 'Session shared context board',
        body: 'Pin API contracts and design decisions for sibling panes. Running Claude Code panes receive only incremental updates on UserPromptSubmit.',
        cmd: '$ hyla context set api-contract "POST /v1/login -> {token}" --files auth.go',
        points: ['SessionStart + UserPromptSubmit hooks', 'zero tokens when board is unchanged', 'optional Auto-sync turn summaries'],
        image: '/pane-context-board.jpg',
        alt: 'Hyla Info side panel displaying Shared Context entries and Auto-sync toggle',
      },
      {
        id: 'fork',
        tab: '03 Fork Session',
        tag: '⌘⇧F',
        title: 'Branch the same agent conversation',
        body: 'Clone 100% of an active conversation into a split pane to test an alternative direction without polluting the main context.',
        cmd: 'Pane › Fork Agent Session  (claude · codex · pi · opencode · agy)',
        points: ['native agent fork commands', 'isolated side-by-side split', 'keep main thread clean'],
        image: '/pane-split-collab.jpg',
        alt: 'Side-by-side panes running commands inside one Hyla session',
      },
      {
        id: 'review',
        tab: '04 Cross-Review',
        tag: '⌘⇧V / Ctrl+Alt+R',
        title: 'Adversarial review by a second model',
        body: 'Split a read-only pane running a different coding agent to inspect git diff and catch bugs, regressions, or missing tests.',
        cmd: '$ hyla review --branch',
        points: ['auto-picks an installed peer agent', 'read-only diff inspection', 'never marks its own homework'],
        image: '/pane-handoff.jpg',
        alt: 'Cross-agent pane coordination inside Hyla',
      },
      {
        id: 'claims',
        tab: '05 CLI & Claims',
        tag: '$HYLA_SESSION · $HYLA_PANE',
        title: 'Drive sibling panes & guard shared files',
        body: 'Agents split test panes, wait on exit status, read screens, and lock sensitive paths with warn/block PreToolUse hooks.',
        cmd: '$ hyla claim add "internal/auth/*" --mode block --reason "Migrating tokens"',
        points: ['split · send · wait · read · diff', 'warn or block concurrent writes', 'scoped per repo & worktree'],
        image: '/pane-split-collab.jpg',
        alt: 'Two panes inspecting hyla handoff, hyla context ls, and hyla claim ls',
      },
    ] as CollabMode[],
    featuresKicker: '05 — what is inside',
    featuresTitle: 'Kero’s terminal, Hyla’s sessions',
    featuresLead: 'Rendering, panes and config come from Kero. Sessions, agents and phones are Hyla’s own.',
    features: [
      {
        from: 'kero',
        title: 'Ghostty draws it',
        body: 'libghostty renders every pane: fast, correct, familiar.',
        points: ['every Ghostty theme', 'plain-text config'],
        label: 'Configuration',
      },
      {
        from: 'kero',
        title: 'Panes, tabs, splits',
        body: 'Split, zoom and rearrange; tmux habits keep working.',
        points: ['tmux-style keys', 'drag to split'],
        label: 'Panes',
      },
      {
        from: 'hyla',
        title: 'Sessions outlive the window',
        body: 'Every session runs in hylad, scrollback and panes included.',
        points: ['survives quitting', 'back after a reboot'],
        label: 'Sessions',
      },
      {
        from: 'hyla',
        title: 'Know which one needs you',
        body: 'Working, waiting, done: the one waiting on you stands out.',
        points: ['⌘J jumps to it', 'notified when a turn ends'],
        label: 'Status',
      },
      {
        from: 'hyla',
        title: 'Agents drive the CLI',
        body: 'They split panes, wait for tests and report progress. Feishu chats run the same turns.',
        points: ['split · send · wait · read', 'Feishu / Lark'],
        label: 'Agents',
      },
      {
        from: 'hyla',
        title: 'Another machine, or a phone',
        body: 'An address and a password reach another machine; the APK reads the same sessions.',
        points: ['no relay, no account', 'Android APK'],
        label: 'Remote',
      },
      {
        from: 'hyla',
        title: 'Plugins, without a rebuild',
        body: 'Teach Hyla an agent, bring a theme, draw a card, a page or a pane.',
        points: ['a pack of files', 'a process, or a WebView', 'link it, or pack and share'],
        label: 'Plugins',
      },
      {
        from: 'hyla',
        title: 'Work across panes',
        body: 'Hand off a brief, share a session context board, fork a thread, or cross-review.',
        points: ['hyla handoff · hyla context', 'warn/block path claims'],
        label: 'Collaboration',
      },
    ] as Feature[],
    pocketKicker: '06 — android',
    pocketTitle: 'Hyla, in your pocket',
    pocketLead: 'HylaPocket reads this machine’s sessions from an Android phone.',
    pocketAlt: 'Hyla Pocket on Android: a session’s transcript and the terminal key row',
    pocketPoints: ['Every session, with its panes', 'Key row: esc, tab, ctrl, alt', 'Split, and pick up where you left off'],
    pocketMeta: ['signed APK', 'android 9+', 'free'],
    pocketDownload: 'Download APK',
    pocketReleases: 'All releases',
    pocketSource: 'Source',
    pauseTicker: 'Stop the scrolling band',
    playTicker: 'Start the scrolling band',
    ctaKicker: '08 — start',
    ctaTitle: 'Hop in.',
    ctaLead: 'Install Hyla, and stop losing track of your agents.',
    getStarted2: 'Quick start',
    cliReference: 'CLI reference',
  },
  ja: {
    title: 'Hyla — コーディングエージェントのためのターミナル',
    description:
      'コーディングエージェントのためのターミナル。セッションは終了後も動き続け、サイドバーが対応が必要なものを教え、スマートフォンからも同じセッションを読めます。',
    eyebrow: 'Hyla · protocol 4',
    hero: ['走らせたまま、', '続きはそのまま。'],
    lead: '進行中のエージェントをひとつのウインドウに。セッションはウインドウより長生きし、サイドバーが対応が必要なものを教えます。',
    getStarted: 'はじめる',
    download: 'ダウンロード',
    stats: ['セッションはウインドウより長生き', 'ghostty · ペイン · テーマ', 'macos · windows · linux'],
    appKicker: '01 — ウインドウ',
    appTitle: 'すべてのエージェントを、ひとつのウインドウに',
    appLead: 'エージェントがレビューし、lazygit が差分を出し、その横で開発サーバーが動く。',
    appAlt: 'Hyla のウインドウ: サイドバーのセッション一覧と、その横で動くエージェント',
    demoKicker: '02 — ループ',
    demoTitle: '始めて、閉じて、また戻る',
    demoLead: 'セッションは hylad の中で動くので、Hyla を終了してもそのままです。',
    demoLabels: { working: '作業中', done: 'ターン完了' },
    cliKicker: '03 — シェル',
    cliTitle: 'シェルから操作する',
    cliLead: '開始、分割、入力、待機、読み取り。あなたのシェルからでも、エージェントのシェルからでも。',
    collabKicker: '04 — ペイン間の連携',
    collabTitle: '5 つのペイン連携モード',
    collabLead: '各ペインの文脈は既定で分離され、必要なときだけクリーンに引き継ぎ・共有できます。',
    collabLink: 'ペイン間の連携ガイドを見る',
    collabModes: [
      {
        id: 'handoff',
        tab: '01 引き継ぎ',
        tag: '⌘⇧X / Ctrl+Alt+X',
        title: '異なるエージェントへワンステップで引き継ぎ',
        body: '直近ターン・Git 状態・共有ノートを Markdown ブリーフへ書き出し、新しい分割ペインまたは既存ペインへ渡します。',
        cmd: '$ hyla handoff --to codex "設計に沿って実装とテストを進めて"',
        points: ['claude / codex / agy / opencode / pi', 'ペースト崩れのないブリーフファイル', '新規分割または既存ペイン指定'],
        image: '/pane-handoff.jpg',
        alt: 'Hyla のクロスエージェント引き継ぎダイアログ',
      },
      {
        id: 'context',
        tab: '02 共有コンテキスト',
        tag: '⌥⌘I · 情報パネル',
        title: 'セッション共有コンテキストボード',
        body: 'API 仕様や設計決定を同一セッションのペイン同士で共有。更新された差分だけを UserPromptSubmit フックで増分注入します。',
        cmd: '$ hyla context set api-contract "POST /v1/login -> {token}" --files auth.go',
        points: ['SessionStart + UserPromptSubmit 連携', '変更なしなら追加トークン 0', 'ターン完了時の自動サマリー対応'],
        image: '/pane-context-board.jpg',
        alt: '情報サイドパネルの共有コンテキストカード',
      },
      {
        id: 'fork',
        tab: '03 セッション分岐',
        tag: '⌘⇧F',
        title: '同じエージェントの会話をネイティブ分岐',
        body: 'メインの会話コンテキストを汚さずに、同じ会話履歴のまま隣のペインで別案を試せます。',
        cmd: 'Pane › Fork Agent Session  (claude · codex · pi · opencode · agy)',
        points: ['エージェント純正フォークに対応', '並べて比較できる分割ペイン', '本線の文脈をクリーンに保持'],
        image: '/pane-split-collab.jpg',
        alt: '1 つのセッション内で左右に分割されたペイン',
      },
      {
        id: 'review',
        tab: '04 クロスレビュー',
        tag: '⌘⇧V / Ctrl+Alt+R',
        title: '別のモデルによる読み取り専用レビュー',
        body: '実装した本人とは違うエージェントを隣に開き、git diff からバグやエッジケースを客観的に指摘させます。',
        cmd: '$ hyla review --branch',
        points: ['未選択のエージェントを自動選定', '読み取り専用で安全に監査', '思い込みバイアスを回避'],
        image: '/pane-handoff.jpg',
        alt: 'Hyla の異種モデル連携',
      },
      {
        id: 'claims',
        tab: '05 CLI と占有ロック',
        tag: '$HYLA_SESSION · $HYLA_PANE',
        title: '他ペインの駆動と編集競合ガード',
        body: '他ペインでテストを回して結果を読むだけでなく、hyla claim で共有パスをロックして同時上書きを防ぎます。',
        cmd: '$ hyla claim add "internal/auth/*" --mode block --reason "Migrating tokens"',
        points: ['split · send · wait · read · diff', 'PreToolUse で警告またはブロック', 'ワークツリー単位の安全な隔離'],
        image: '/pane-split-collab.jpg',
        alt: '左右ペインで hyla handoff と context ls を実行している画面',
      },
    ] as CollabMode[],
    featuresKicker: '05 — 中身',
    featuresTitle: 'Kero のターミナル、Hyla のセッション',
    featuresLead: '描画、ペイン、設定は Kero から。セッション、エージェント、スマートフォンは Hyla のもの。',
    features: [
      {
        from: 'kero',
        title: '描画は Ghostty',
        body: 'libghostty がすべてのペインを描きます: 速く、正確で、おなじみ。',
        points: ['Ghostty の全テーマ', 'プレーンテキスト設定'],
        label: '設定',
      },
      {
        from: 'kero',
        title: 'ペイン、タブ、分割',
        body: '分割、ズーム、並べ替え。tmux の習慣もそのまま。',
        points: ['tmux 風のキー', 'ドラッグで分割'],
        label: 'ペイン',
      },
      {
        from: 'hyla',
        title: 'ウインドウより長生きするセッション',
        body: 'セッションは hylad の中で、スクロールバックもペインも保ちます。',
        points: ['終了しても残る', '再起動後に復元'],
        label: 'セッション',
      },
      {
        from: 'hyla',
        title: '対応が必要なものがわかる',
        body: '作業中、待機中、完了。待っているものが目立ちます。',
        points: ['⌘J で移動', '完了時に通知'],
        label: '状態',
      },
      {
        from: 'hyla',
        title: 'エージェントが CLI を動かす',
        body: 'ペインを分割し、テストを待ち、進捗を報告。Feishu の会話も同じターンです。',
        points: ['split · send · wait · read', 'Feishu / Lark'],
        label: 'エージェント',
      },
      {
        from: 'hyla',
        title: '別のマシンでも、スマートフォンでも',
        body: 'アドレスとパスワードで別のマシンへ。APK は同じセッションを読みます。',
        points: ['リレーもアカウントも不要', 'Android APK'],
        label: 'リモート',
      },
      {
        from: 'hyla',
        title: '作り直さずに拡張',
        body: 'エージェントを教え、テーマを持ち込み、カードやページ、ペインを描く。',
        points: ['ファイルだけのパック', 'プロセス、または WebView', 'リンクで使う。配るならパッケージ'],
        label: 'プラグイン',
      },
      {
        from: 'hyla',
        title: 'ペイン間の連携',
        body: 'ブリーフの引き継ぎ、共有コンテキストボード、会話分岐、クロスレビュー。',
        points: ['hyla handoff · hyla context', 'warn/block パスロック'],
        label: '連携',
      },
    ] as Feature[],
    pocketKicker: '06 — android',
    pocketTitle: 'ポケットの中の Hyla',
    pocketLead: 'HylaPocket は、このマシンのセッションを Android から読むクライアントです。',
    pocketAlt: 'Android の Hyla Pocket: セッションの記録とターミナルのキー行',
    pocketPoints: ['すべてのセッションを、ペインごと', 'キー行: esc、tab、ctrl、alt', '分割して、前回の場所へ'],
    pocketMeta: ['署名済み APK', 'android 9+', '無料'],
    pocketDownload: 'APK をダウンロード',
    pocketReleases: 'すべてのリリース',
    pocketSource: 'ソース',
    pauseTicker: '流れる帯を止める',
    playTicker: '流れる帯を再開する',
    ctaKicker: '08 — はじめる',
    ctaTitle: '飛び込もう。',
    ctaLead: 'Hyla を入れて、エージェントを見失うのをやめましょう。',
    getStarted2: 'クイックスタート',
    cliReference: 'CLI リファレンス',
  },
  zh: {
    title: 'Hyla —— 为编程智能体打造的终端',
    description: '为编程智能体打造的终端：退出后会话照常运行，边栏告诉你谁需要你，手机也能读同一批会话。',
    eyebrow: 'Hyla · protocol 4',
    hero: ['智能体一直跑，', '关闭应用也不停。'],
    lead: '所有进行中的智能体都在一个窗口里。会话比窗口活得更久，边栏告诉你谁需要你。',
    getStarted: '快速上手',
    download: '下载',
    stats: ['会话比窗口活得更久', 'ghostty · 窗格 · 主题', 'macos · windows · linux'],
    appKicker: '01 — 窗口',
    appTitle: '所有智能体，一个窗口',
    appLead: '一个智能体在审查改动，lazygit 显示差异，开发服务器在一旁运行。',
    appAlt: 'Hyla 窗口：边栏是会话列表，旁边是一个正在工作的智能体',
    demoKicker: '02 — 循环',
    demoTitle: '启动、关掉、再回来',
    demoLead: '会话跑在 hylad 里，退出 Hyla 也不影响。',
    demoLabels: { working: '工作中', done: '本轮完成' },
    cliKicker: '03 — 命令行',
    cliTitle: '在 Shell 里驱动它',
    cliLead: '新建、拆分、输入、等待、读屏：在你的 Shell 里，或在智能体的 Shell 里。',
    collabKicker: '04 — 窗格协同',
    collabTitle: '五种窗格交互形式',
    collabLead: '各窗格默认上下文隔离，需要协同时提供五种干净、低损耗的互通方式。',
    collabLink: '阅读窗格协同完整文档',
    collabModes: [
      {
        id: 'handoff',
        tab: '01 热交接',
        tag: '⌘⇧X / Ctrl+Alt+X',
        title: '跨模型一键交接上下文',
        body: '自动提取最近几轮对话结论、Git 状态与共享笔记写入简报文件，在旁新开异构智能体或直接投喂给已有窗格。',
        cmd: '$ hyla handoff --to codex "按架构结论实现并补齐单测"',
        points: ['支持 claude / codex / agy / opencode / pi', '简报落盘传路径，长文本不丢字', '新开分栏或投喂已有窗格'],
        image: '/pane-handoff.jpg',
        alt: 'Hyla 跨模型热交接弹窗：选择新开异构分栏或已有窗格',
      },
      {
        id: 'context',
        tab: '02 共享黑板',
        tag: '⌥⌘I · 信息面板',
        title: '会话级共享上下文黑板',
        body: '同会话内多窗格对齐接口契约与设计决定。仅在黑板被其他窗格更新时通过 Hook 增量注入，无改动 0 Token。',
        cmd: '$ hyla context set api-contract "POST /v1/login 返回 {token}" --files auth.go',
        points: ['SessionStart + UserPromptSubmit 增量注入', '未变更时零 Token 额外消耗', '支持轮次结束自动摘要 Auto-sync'],
        image: '/pane-context-board.jpg',
        alt: 'Hyla 信息侧边栏中的共享上下文卡片与自动摘要开关',
      },
      {
        id: 'fork',
        tab: '03 会话分叉',
        tag: '⌘⇧F',
        title: '同款智能体对话历史分支',
        body: '调用各家智能体原生 fork 能力，在旁边分出独立窗格带着 100% 原始上下文试验备选方案，不弄脏主线。',
        cmd: '窗格 › 分叉智能体会话  (claude · codex · pi · opencode · agy)',
        points: ['原生对话历史完整克隆', '左右分屏对照试验', '主线上下文零污染'],
        image: '/pane-split-collab.jpg',
        alt: '同一 Hyla 会话下的左右双窗格协同视图',
      },
      {
        id: 'review',
        tab: '04 交叉审查',
        tag: '⌘⇧V / Ctrl+Alt+R',
        title: '异构模型只读对抗审阅',
        body: '故意避开当前窗格所用模型，拉起另一款已安装智能体针对 git diff 做只读代码审计，防止左手审右手。',
        cmd: '$ hyla review --branch',
        points: ['自动挑选异构评审模型', '只读审核不乱改代码', '专注 Bug、边界与缺失测试'],
        image: '/pane-handoff.jpg',
        alt: 'Hyla 跨窗格异构协同界面',
      },
      {
        id: 'claims',
        tab: '05 CLI 与路径锁',
        tag: '$HYLA_SESSION · $HYLA_PANE',
        title: '跨窗格读写与防改撞路径锁',
        body: '智能体直接分栏跑测试并抓回屏幕输出，同时可用 hyla claim 锁定敏感路径，借助 PreToolUse 钩子拦截并发冲突。',
        cmd: '$ hyla claim add "internal/auth/*" --mode block --reason "Migrating tokens"',
        points: ['split · send · wait · read · diff', 'PreToolUse 警告或阻断写操作', '跨工作树与进程安全隔离'],
        image: '/pane-split-collab.jpg',
        alt: '左右分栏并行使用 hyla handoff 与 hyla context ls 命令',
      },
    ] as CollabMode[],
    featuresKicker: '05 — 里面有什么',
    featuresTitle: 'Kero 的终端，Hyla 的会话',
    featuresLead: '渲染、窗格和配置来自 Kero；会话、智能体和手机是 Hyla 自己的。',
    features: [
      {
        from: 'kero',
        title: '底层是 Ghostty',
        body: 'libghostty 渲染每个窗格：快、准、熟悉。',
        points: ['全部 Ghostty 主题', '纯文本配置'],
        label: '配置',
      },
      {
        from: 'kero',
        title: '窗格、标签与分屏',
        body: '拆分、缩放、重排；tmux 的习惯照旧。',
        points: ['tmux 风格按键', '拖动即分屏'],
        label: '窗格',
      },
      {
        from: 'hyla',
        title: '比窗口活得更久的会话',
        body: '每个会话都在 hylad 里，回滚缓冲和窗格一起保留。',
        points: ['退出不中断', '重启后恢复'],
        label: '会话',
      },
      {
        from: 'hyla',
        title: '一眼看出谁需要你',
        body: '工作中、等待中、已完成：等你的那个最醒目。',
        points: ['⌘J 直达', '完成时通知'],
        label: '状态',
      },
      {
        from: 'hyla',
        title: '智能体能驱动 CLI',
        body: '拆分窗格、等待测试、报告进度；飞书的对话也是同一轮会话。',
        points: ['split · send · wait · read', '飞书 / Lark'],
        label: '智能体',
      },
      {
        from: 'hyla',
        title: '另一台机器，或者一部手机',
        body: '地址加密码就连上另一台机器；APK 读同一批会话。',
        points: ['不需要中继和账号', 'Android APK'],
        label: '远程',
      },
      {
        from: 'hyla',
        title: '插件，无需重新编译',
        body: '教会 Hyla 一个新的智能体，带一个主题，画一张卡片、一个页面或一个窗格。',
        points: ['一个只有文件的包', '一个进程，或一个 WebView', '本地 link，分享就打包'],
        label: '插件',
      },
      {
        from: 'hyla',
        title: '窗格间协同交互',
        body: '跨模型热交接、会话共享黑板、对话分叉、异构交叉审查与路径锁。',
        points: ['hyla handoff · hyla context', 'warn/block 路径锁'],
        label: '窗格协同',
      },
    ] as Feature[],
    pocketKicker: '06 — android',
    pocketTitle: '口袋里的 Hyla',
    pocketLead: 'HylaPocket 用 Android 手机读这台机器的会话。',
    pocketAlt: 'Android 上的 Hyla Pocket：会话记录与终端键行',
    pocketPoints: ['每个会话，连同窗格', '键行：esc、tab、ctrl、alt', '分屏，回来接着上次'],
    pocketMeta: ['已签名 APK', 'android 9+', '免费'],
    pocketDownload: '下载 APK',
    pocketReleases: '所有版本',
    pocketSource: '源码',
    pauseTicker: '暂停滚动条',
    playTicker: '继续滚动条',
    ctaKicker: '08 — 开始',
    ctaTitle: '上车吧。',
    ctaLead: '装上 Hyla，从此不再找不到你的智能体。',
    getStarted2: '快速上手',
    cliReference: '命令行参考',
  },
};

export function homeHead(locale: Locale) {
  return pageHead(locale, '/', copy[locale].title, copy[locale].description);
}

export default function HomePage(props: { locale: Locale }) {
  const c = () => copy[props.locale];
  const to = (path: string) => localize(path, props.locale);

  let main!: HTMLElement;
  let hero!: HTMLElement;
  const [tickerPaused, setTickerPaused] = createSignal(false);
  const [collabTab, setCollabTab] = createSignal(0);
  const activeCollab = () => c().collabModes[collabTab()] ?? c().collabModes[0]!;

  onMount(() => {
    const less = matchMedia('(prefers-reduced-motion: reduce)').matches;
    if (less) return;
    // Reveal: nothing is hidden until the script says the page moves.
    main.classList.add('hx--anim');
    const rows = main.querySelectorAll<HTMLElement>('.hx-reveal');
    if (typeof IntersectionObserver !== 'function') {
      rows.forEach((el) => el.classList.add('is-in'));
      return;
    }
    const io = new IntersectionObserver(
      (entries) => {
        for (const e of entries) {
          if (!e.isIntersecting) continue;
          e.target.classList.add('is-in');
          io.unobserve(e.target);
        }
      },
      { rootMargin: '0px 0px -12% 0px', threshold: 0.12 },
    );
    rows.forEach((el) => io.observe(el));
    onCleanup(() => io.disconnect());
  });

  // The hero's light follows the pointer, in one write a frame.
  let frame = 0;
  let at: { x: number; y: number } | undefined;
  const aim = (e: PointerEvent) => {
    at = { x: e.clientX, y: e.clientY };
    if (frame) return;
    frame = requestAnimationFrame(() => {
      frame = 0;
      if (!at || !hero) return;
      const r = hero.getBoundingClientRect();
      hero.style.setProperty('--hx-mx', `${((at.x - r.left) / r.width) * 100}%`);
      hero.style.setProperty('--hx-my', `${((at.y - r.top) / r.height) * 100}%`);
    });
  };
  onCleanup(() => {
    if (frame) cancelAnimationFrame(frame);
  });

  return (
    <main class="hx" ref={main}>
      {/* Hero */}
      <section class="hx-hero" ref={hero} onPointerMove={aim}>
        <div class="hx-hero__bg" aria-hidden="true">
          <div class="hx-grid" />
          <div class="hx-beams">
            <div class="hx-beam hx-beam--a" />
            <div class="hx-beam hx-beam--b" />
          </div>
          <div class="hx-spot" />
        </div>
        <div class="hx-wrap hx-hero__inner">
          <div>
            <p class="hx-eyebrow">
              <span class="hx-eyebrow__dot" />
              {c().eyebrow}
            </p>
            <h1 class="hx-title">
              <span class="hx-title__line">
                <span style={{ '--i': 0 }}>{c().hero[0]}</span>
              </span>
              <span class="hx-title__line hx-title__line--accent">
                <span style={{ '--i': 1 }}>{c().hero[1]}</span>
              </span>
            </h1>
            <p class="hx-lead">{c().lead}</p>
            <div class="hx-actions">
              <Link href={to('/docs/quick-start')} class="hx-btn hx-btn--primary">
                {c().getStarted} <ArrowUpRightIcon size={15} />
              </Link>
              <Link href={to('/download')} class="hx-btn">
                <DownloadIcon size={15} /> {c().download}
              </Link>
            </div>
            <ul class="hx-stats">
              <For each={c().stats}>{(s) => <li>{s}</li>}</For>
            </ul>
          </div>
          <div class="hx-art">
            <SessionWall />
            <div class="hx-art__scan" />
            <span class="hx-art__tag">sessions · live</span>
          </div>
        </div>
      </section>

      {/* Ticker: a band of what Hyla drives, which a reader can stop. */}
      <div class="hx-ticker" classList={{ 'is-paused': tickerPaused() }}>
        <div class="hx-ticker__mask" aria-hidden="true">
          <div class="hx-ticker__scroller">
            <For each={[0, 1]}>
              {() => (
                <div class="hx-ticker__row">
                  <For each={ticker}>{(t) => <span>{t}</span>}</For>
                </div>
              )}
            </For>
          </div>
        </div>
        <button
          type="button"
          class="hx-ticker__pause"
          aria-label={tickerPaused() ? c().playTicker : c().pauseTicker}
          title={tickerPaused() ? c().playTicker : c().pauseTicker}
          onClick={() => setTickerPaused(!tickerPaused())}
        >
          {tickerPaused() ? <PlayIcon size={13} /> : <PauseIcon size={13} />}
        </button>
      </div>

      {/* The window, as it is */}
      <section class="hx-section">
        <div class="hx-wrap">
          <header class="hx-head hx-reveal">
            <div class="hx-head__copy">
              <span class="hx-kicker">{c().appKicker}</span>
              <h2 class="hx-title2">{c().appTitle}</h2>
              <p class="hx-sub">{c().appLead}</p>
            </div>
          </header>
          <div class="hx-stage hx-reveal">
            <div class="hx-shot">
              <img src="/hyla.jpg" alt={c().appAlt} width={2750} height={1652} loading="lazy" decoding="async" />
            </div>
          </div>
        </div>
      </section>

      {/* The loop */}
      <section class="hx-section">
        <div class="hx-wrap hx-demo">
          <div class="hx-reveal">
            <span class="hx-kicker">{c().demoKicker}</span>
            <h2 class="hx-title2">{c().demoTitle}</h2>
            <p class="hx-sub">{c().demoLead}</p>
          </div>
          <div class="hx-reveal">
            <HeroTerminal labels={c().demoLabels} />
          </div>
        </div>
      </section>

      {/* CLI */}
      <section class="hx-section">
        <div class="hx-wrap">
          <header class="hx-head hx-reveal">
            <div class="hx-head__copy">
              <span class="hx-kicker">{c().cliKicker}</span>
              <h2 class="hx-title2">{c().cliTitle}</h2>
              <p class="hx-sub">{c().cliLead}</p>
            </div>
            <Link href={to('/docs/cli')} class="hx-btn">
              {c().cliReference} <ArrowUpRightIcon size={15} />
            </Link>
          </header>
          <div class="hx-reveal">
            <CliShowcase />
          </div>
        </div>
      </section>

      {/* Five ways panes interact */}
      <section class="hx-section" id="pane-collaboration">
        <div class="hx-wrap">
          <header class="hx-head hx-reveal">
            <div class="hx-head__copy">
              <span class="hx-kicker">{c().collabKicker}</span>
              <h2 class="hx-title2">{c().collabTitle}</h2>
              <p class="hx-sub">{c().collabLead}</p>
            </div>
            <Link href={to('/docs/pane-collaboration')} class="hx-btn">
              {c().collabLink} <ArrowUpRightIcon size={15} />
            </Link>
          </header>

          <div class="hx-collab hx-reveal">
            <div class="hx-collab__tabs" role="tablist" aria-label={c().collabTitle}>
              <For each={c().collabModes}>
                {(mode, i) => (
                  <button
                    type="button"
                    role="tab"
                    aria-selected={collabTab() === i()}
                    class="hx-collab__tab"
                    classList={{ 'is-active': collabTab() === i() }}
                    onClick={() => setCollabTab(i())}
                  >
                    <span class="hx-collab__tab-name">{mode.tab}</span>
                    <span class="hx-collab__tab-tag">{mode.tag}</span>
                  </button>
                )}
              </For>
            </div>

            <div class="hx-collab__grid" role="tabpanel">
              <div class="hx-collab__panel">
                <span class="hx-card__tag hx-card__tag--hyla">{activeCollab().tag}</span>
                <h3>{activeCollab().title}</h3>
                <p>{activeCollab().body}</p>
                <pre class="hx-collab__cmd">{activeCollab().cmd}</pre>
                <ul class="hx-card__list">
                  <For each={activeCollab().points}>{(pt) => <li>{pt}</li>}</For>
                </ul>
              </div>
              <div class="hx-stage hx-collab__stage">
                <div class="hx-shot">
                  <img
                    src={activeCollab().image}
                    alt={activeCollab().alt}
                    width={1800}
                    height={1177}
                    loading="lazy"
                    decoding="async"
                  />
                </div>
              </div>
            </div>
          </div>
        </div>
      </section>

      {/* What is inside, and where it came from */}
      <section class="hx-section">
        <div class="hx-wrap">
          <header class="hx-head hx-reveal">
            <div class="hx-head__copy">
              <span class="hx-kicker">{c().featuresKicker}</span>
              <h2 class="hx-title2">{c().featuresTitle}</h2>
              <p class="hx-sub">{c().featuresLead}</p>
            </div>
          </header>
          <div class="hx-bento">
            <For each={c().features}>
              {(f, i) => (
                <Link
                  href={to(featureLinks[i()]!)}
                  class="hx-card hx-reveal"
                  classList={{ 'hx-card--wide': i() < 2 }}
                >
                  <div class="hx-card__top">
                    <span class="hx-card__num">{String(i() + 1).padStart(2, '0')}</span>
                    <span class="hx-card__tag" classList={{ 'hx-card__tag--hyla': f.from === 'hyla' }}>
                      {f.from}
                    </span>
                  </div>
                  <Dynamic component={icons[i()]} size={22} class="hx-card__icon" />
                  <h3>{f.title}</h3>
                  <p>{f.body}</p>
                  <ul class="hx-card__list">
                    <For each={f.points}>{(p) => <li>{p}</li>}</For>
                  </ul>
                  <span class="hx-card__go">
                    {f.label} <ArrowUpRightIcon size={13} />
                  </span>
                </Link>
              )}
            </For>
          </div>
        </div>
      </section>

      {/* Pocket */}
      <section class="hx-section" id="pocket">
        <div class="hx-wrap">
          <div class="hx-pocket hx-reveal">
            <div>
              <span class="hx-kicker">{c().pocketKicker}</span>
              <h2 class="hx-title2">{c().pocketTitle}</h2>
              <p class="hx-sub">{c().pocketLead}</p>
              <ul class="hx-pocket__points">
                <For each={c().pocketPoints}>{(p) => <li>{p}</li>}</For>
              </ul>
              <div class="hx-actions">
                <a class="hx-btn hx-btn--primary" href={`${LINUX_POCKET}/releases/latest`}>
                  <DownloadIcon size={15} /> {c().pocketDownload}
                </a>
                <a class="hx-btn" href={`${LINUX_POCKET}/releases`}>
                  {c().pocketReleases} <ArrowUpRightIcon size={15} />
                </a>
                <a class="hx-btn" href={LINUX_POCKET}>
                  {c().pocketSource}
                </a>
              </div>
              <ul class="hx-pocket__meta">
                <For each={c().pocketMeta}>{(m) => <li>{m}</li>}</For>
              </ul>
            </div>
            <div class="hx-pocket__art">
              <div class="hx-phone-shot">
                <img src="/pocket.jpg" alt={c().pocketAlt} width={1280} height={2772} loading="lazy" decoding="async" />
              </div>
            </div>
          </div>
        </div>
      </section>

      {/* Agent workflows */}
      <section class="hx-section" id="frontiers">
        <div class="hx-wrap">
          <header class="hx-head hx-reveal">
            <div class="hx-head__copy">
              <span class="hx-kicker">{frontierHead[props.locale].kicker}</span>
              <h2 class="hx-title2">{frontierHead[props.locale].title}</h2>
              <p class="hx-sub">{frontierHead[props.locale].lead}</p>
            </div>
            <Link href={to('/docs/roadmap')} class="hx-btn">
              {frontierHead[props.locale].more} <ArrowUpRightIcon size={15} />
            </Link>
          </header>
          <div class="hx-frontiers">
            <For each={frontiers[props.locale]}>
              {(f) => (
                <article class="hx-frontier hx-reveal">
                  <h3>{f.name}</h3>
                  <p>{f.summary}</p>
                  <pre class="hx-collab__cmd">{f.prompt}</pre>
                  <pre class="hx-collab__cmd">{f.cmd}</pre>
                  <ul class="hx-card__list">
                    <For each={f.points}>{(pt) => <li>{pt}</li>}</For>
                  </ul>
                  <Link href={to(f.href)} class="hx-card__go">
                    {f.link} <ArrowUpRightIcon size={13} />
                  </Link>
                </article>
              )}
            </For>
          </div>
        </div>
      </section>

      {/* CTA */}
      <section class="hx-cta">
        <div class="hx-wrap">
          <span class="hx-kicker">{c().ctaKicker}</span>
          <h2 class="hx-cta__title">{c().ctaTitle}</h2>
          <p class="hx-cta__lead">{c().ctaLead}</p>
          <pre class="hx-cmdbox">
            <span>$</span> hyla skill setup{'\n'}
            <span>$</span> hyla skill show hyla{'\n'}
            <span>$</span> hyla new -n my-task -- claude
          </pre>
          <div class="hx-actions">
            <Link href={to('/docs/quick-start')} class="hx-btn hx-btn--primary">
              {c().getStarted2} <ArrowUpRightIcon size={15} />
            </Link>
            <Link href={to('/download')} class="hx-btn">
              <DownloadIcon size={15} /> {c().download}
            </Link>
          </div>
        </div>
      </section>
    </main>
  );
}
