# ソースコード全体構成

cumin-worksのコードの全体構成である。機能ごとの設計文書の全体像は、このページを指す。コードの構成の方針と理由は、[技術要素](../requirements/technology.md)に書く。まだこのページに移していない話題（テストのファイルの分け方）は、[コードの構成の設計](../designs-old/code-layout.md)に残っている。

## 依存の向き

![パッケージと依存の向き](overview.svg)

図の元ファイル: [overview.puml](overview.puml)

- 依存は、図の矢印の向きにだけ持つ
- `cmd/cumin`が、全てのパッケージを組み立てる。ほかのパッケージは、互いの実装をつながない。図では、`cmd/cumin`の矢印を省いている。
- `internal/core/`は`internal/platform/`を使わない。`internal/platform/`は`internal/core/`を使ってよい。
- `internal/platform/`は、機能のパッケージ（`internal/workflow`、`internal/agent`、`internal/quota`、`internal/notify`、`internal/setup`）を使わない
- GitHubの型（RESTの本文、GraphQLの応答）は、`internal/platform/github`の中で止める。ほかのパッケージには、cuminの型だけを渡す。
- 判定のファイルは、HTTPのクライアント、`os/exec`、GitHubの型を使わない
- `roles`、`disciplines`、`templates`は、自分のMarkdownを読み出すだけで、互いを使わない。Agentに渡す指示にまとめるのは、`internal/agent`だけである。
- `internal/notify`は、送る手段を外から受け取る。`internal/platform/discord`はその手段の1つで、`internal/notify`を使わない。2つをつなぐのは`cmd/cumin`である。

## パッケージ

| パッケージ | 役割 | 設計 |
|---|---|---|
| `cmd/cumin` | サブコマンドを振り分け、設定と鍵を読み、全てのパッケージを組み立てて動かす | [利用制限](../designs/usage-limits/index.md) |
| `internal/workflow` | GitHubの事実から次のアクションを決める判定と、それを適用する定期確認 | [レビューの提案とフォローアップノートの項目](../designs/review-follow-up/index.md)、[利用制限](../designs/usage-limits/index.md)、[Assigneeを付ける](../designs/assignee/index.md) |
| `internal/agent` | 1回のAgent起動。指示の合成、作業ディレクトリ、Claude CodeのCLIの実行、使用率の読み取り | なし |
| `internal/quota` | 利用制限の判定 | [利用制限](../designs/usage-limits/index.md) |
| `internal/notify` | 通知の内容と文章、送る入口 | なし |
| `internal/setup` | `cumin setup`の手順 | なし |
| `internal/core/config` | Hostの設定とリポジトリの設定の読み込み、初期値 | なし |
| `internal/core/state` | Hostのローカルのファイルの形と読み書き | なし |
| `internal/core/testenv` | テストだけが使う補助 | なし |
| `internal/platform/github` | GitHubのRESTとGraphQLの呼び出し、GitHub Appの認証 | [レビューの提案とフォローアップノートの項目](../designs/review-follow-up/index.md)、[Assigneeを付ける](../designs/assignee/index.md) |
| `internal/platform/github/githubtest` | 受け入れテストの偽のGitHub | なし |
| `internal/platform/discord` | Discordのwebhookで文章を送る | なし |
| `internal/platform/keychain` | macOSのKeychainの読み書き | なし |
| `roles` | roleごとの契約の文章と、その読み出し | [レビューの提案とフォローアップノートの項目](../designs/review-follow-up/index.md) |
| `disciplines` | 専門知識ごとの基準と、リスクの基準の初期値 | [レビューの提案とフォローアップノートの項目](../designs/review-follow-up/index.md) |
| `templates` | GitHubに残す文章のテンプレート | [レビューの提案とフォローアップノートの項目](../designs/review-follow-up/index.md) |
| `criteria` | roleにも専門知識にもよらない、cuminの基準。原本は英語。今は[要求Issueの分割基準](../reference/requirement-sizing.md)の原本`criteria/requirement-issue-sizing.md`だけ | なし |
| `plugins/cumin-maintainer` | 人が使うClaude Codeのplugin | なし |
| `tools/status-bar` | モニターファイルを読むメニューバーのアプリ | なし |
| `scripts` | Hostと対象のリポジトリの道具 | なし |

図を描く道具（`tools/plantuml`）、リポジトリの設定（`.cumin`、`.claude`、`.claude-plugin`、`.github`）は、この表に載せない。

## ファイルの役割

機能のパッケージの中は、役割ごとのファイルに分ける。

| ファイル | 役割 |
|---|---|
| `domain.go`と、判定を主題ごとに分けたファイル | 型と、GitHubの事実から次のアクションを決める判定 |
| `service.go`と、アクションごとのファイル | 手順。判定を呼び、GitHubとAgentの起動をつなぐ |
| 外部の相手の名前のファイル | 外部とのやりとり |
