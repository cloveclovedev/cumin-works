# Maintainerのセッションにskillを入れる

cuminと並んで働くMaintainerやOperatorのClaude Codeのセッションに、cuminとの働き方を教えるplugin `cumin-maintainer` の、インストール、更新、使い方、権限のルールの手順。cuminがAgentに渡すskill ([Agentの実行の設計](../designs-old/agent-run.md)) とは別のものである。cuminは、このpluginを読まない。

## pluginとは何か

![MaintainerのClaude Codeのセッションがpluginのskillを読み込む。pluginのrules.mdは全てのskillに、report.mdは判断の4つのskillに、同じ文章で写される。skill decision-request、skill acceptance-leftovers、skill requirement-issueは、自分のディレクトリにあるテンプレートの写しを読む。写しは、cumin-worksのリポジトリのtemplates/と同じで、テストが比べる。skill session-startとskill watchのスクリプトは、GitHubだけを読む。skillは、道具のcumin statusを動かさず、モニターファイルを読まない](maintainer-skills.svg)

図の元ファイル: [maintainer-skills.puml](maintainer-skills.puml)

赤い箱と赤い矢印が、テンプレートの写しと、それを読むskillである。灰色の点線は、skillが動かさないものと読まないものを示す。

| 部分 | 場所 | 役目 |
|---|---|---|
| セッション | 対象のリポジトリで起動したClaude Code | Maintainerと話し、skillの手順に従う |
| plugin | cumin-worksのリポジトリの `plugins/cumin-maintainer/` | skillと、全てのskillが繰り返すセッションの決まり (`rules.md`) と、判断の4つのskillが繰り返す判断のための報告の形 (`report.md`) を持つ。skillは、自分のスクリプトを、自分のディレクトリに持てる |
| テンプレートの写し | `skills/decision-request/templates/` (`decision-request.md`、`stop-note.md`)、`skills/acceptance-leftovers/templates/` (`implementation-issue.md`、`requirement-issue.md`)、`skills/requirement-issue/templates/` (`requirement-issue.md`) | cumin-worksのリポジトリの `templates/` の同じ名前のファイルの写しである。skillは、`cat ${CLAUDE_SKILL_DIR}/templates/<name>.md` で読む。入れたpluginは、cuminのチェックアウトを持たないからである。テスト (`plugin_test.go`) が、skillの `templates/` の全てのファイルを元のファイルとバイトで比べ、skillが名前を挙げたテンプレートの写しがあることを確かめる |
| 一般の道具 | `cumin status` | Operatorが、cuminを動かすアカウントの端末で使う。Hostの設定とGitHubとモニターファイルを読み、最後の定期確認と失敗した道具の確認とcuminが持っている実行中のAgentも示す。Maintainerは別のアカウントで働くので、skillは `cumin status` を動かさない |
| モニターファイル | `~/.local/state/cumin/monitor.json` | `cumin run` が書く。cuminを動かすアカウントのファイルなので、どのskillも読まない。cuminのコードでは、`cumin status` だけが、表示のためにこのファイルを読む ([モニターファイルとメニューバーのアプリの設計](../designs-old/status-menu-bar.md)) |

- cumin-worksのリポジトリが、そのままpluginのmarketplaceである。`.claude-plugin/marketplace.json` が、marketplaceの名前 `cumin-works` と、pluginの場所を相対パスで持つ。
- pluginは、cuminを動かすアカウントのコマンドとファイル (`cumin status`、`~/.config/cumin/`、`~/.local/state/cumin/`、cuminのチェックアウト) を名前で挙げない。テスト (`plugin_test.go`) が、テストのファイルのほかの、pluginの全てのファイルを確かめる。
- pluginは、1つのOrganizationの事実 (Organization、リポジトリ、App、人の名前) を持たない。テンプレートの写しだけは、元のファイルと同じく、例のIssueの番号を持ってよい。skillがGitHubに書く先のリポジトリは、セッションを起動した場所で決まる。skill `session-start` が待つ決定を読むリポジトリも、セッションを起動した場所で決まる (「`session-start` のスクリプト」)。
- 全てのskillは、同じ「セッションの決まり」と、自分が実行するコマンドの一覧を持つ。判断の4つのskillは、同じ「判断のための報告」も持つ。テスト (`plugins/cumin-maintainer/plugin_test.go`) が確かめる。

## セッションの決まり

`plugins/cumin-maintainer/rules.md` にある。3つの部分からなる。

| 部分 | 中身 |
|---|---|
| cuminの代わりに動かない | cuminが実装できるIssueを実装しない。Maintainerなしで要件の内容を変えない。許された範囲の外を承認しない。Claude Codeの権限の確認が断ったら止まり、別の方法を探さない |
| 話し方 | Maintainerの言語で話す。IssueやPull Requestは、最初に出すときに短い意味を添える。複数あるときは、要求Issue、sub-issue、Pull Requestの木を先に示す。判断の依頼は、選択肢と推奨を付けて短くする。自分の間違いは、何をしたかと合わせて、はっきり言う |
| 聞いてから行う | GitHubに記録が残る操作と、Hostを変える操作は、行う前に聞く。Maintainerが会話の中で許したものだけ、聞かずに行う |

## 判断のための報告

`plugins/cumin-maintainer/report.md` にある。`plan-review`、`merge-decision`、`decision-request`、`acceptance-leftovers` の4つのskillは、これを節「The report for a decision」に写し、判断を同じ5つの部分で報告する。

| 部分 | 中身 |
|---|---|
| What to decide | IssueかPull Requestと、その意味。決めることを1文で |
| What was checked | GitHubかコードで確かめた事実。1行に1つ、出典 (コマンド、ファイルと行、アドレス) を付ける |
| Concerns | 気になる点、出典と違う点、読めなかったことや確かめられなかったこと |
| Recommendation | 選べることの1つを記号で示し、理由を1行で |
| Options | 選べることを、A、B、Cの記号を付けて並べる。それぞれのあとに何が起きるかも書く |

- 報告は30行までにする。
- セッションの推測は `Guess:` で始め、「Concerns」か「Recommendation」にだけ置く。
- 各skillは、自分の種類が5つの部分に何を書くかを、節「The report」の表に持つ。GitHubに記録が残る操作の前の質問は、報告とは別で、元の形のままである。

## 今あるskill

| skill | 呼び方 | すること |
|---|---|---|
| `acceptance-leftovers` | `/cumin-maintainer:acceptance-leftovers` | 受け入れを待つ要求Issueを、判断のための報告の形で報告する。確認のコメントに残った作業 (`Fail` の行、満たさない制約、提案された直し、要求のあとに残る作業) がないときも、同じ形で報告する。残った作業は、1つずつ、sub-issue、backlog、調査・実測で確定した制約の一覧、新しい要求Issueのどれかに振り分ける |
| `requirement-issue` | `/cumin-maintainer:requirement-issue` | リポジトリの指示と文書の目次から要件の文書を探す。要求が要件を変えるときは、Issueの下書きの前に、cloneに変更がないことを確かめ、更新した既定のブランチからブランチを作り、要件の文書の変更を見せる。Maintainerが中身に同意してからコミットし、1つの話題を1つのPull Requestにする。Maintainerが断ったときは、聞いてから変えたファイルを元に戻す。要件の文書がないときや、要求が要件を変えないときは、そう言って下書きに進む。Maintainerが会話で述べた要求から、`templates/requirement-issue.md` の6つの節を全て下書きする。中身のない節には「None」と書く。下書きを、pluginが持つ要求Issueの分割基準の写しで確かめ、超えていれば分け方の案を出し、Maintainerが決めるまでIssueを立てない。同じ中身の開いたIssueを探し、見つけたIssueを意味と共に示す。blocked byにするIssue、マイルストーン、assigneeの案を示し、Maintainerが1つずつ決める。下書きと案を見せ、1つの答えのあとで、`cumin/type/requirement` と、Maintainerが採った案を付けて要求Issueを立てる。Issueは、要件の文書のPull Requestごとのリンクと、変わった要件のIDを持つ。要件にIDがなければ、IDは書かない。Maintainerが中身を確かめたあと、別の質問をしてから `cumin/status/ready` を付ける。要件の文書のPull Requestがあるときは、それぞれの状態を `gh pr view <number> --json state,mergedAt` で読み、全てがmergeされたあとにだけ聞く。1つでも開いている間は、Issueがmergeを待つと言い、何も聞かない。読むのは、GitHub、今のリポジトリのclone、pluginのファイルだけである |
| `plan-review` | `/cumin-maintainer:plan-review` | レビューを待つ計画を、Maintainerが `cumin/status/ready` を付ける前に確かめる。要求Issueの決まり、Plannerの前提、Owner task、riskのラベル、順番 (blocked by)、要件の文書の行の6つを、sub-issueと比べる。riskのラベルは、既定のブランチの `.cumin/risk-criteria.md` があればそれと、なければpluginが持つcuminの組み込みのリスクの基準の写しと比べる。GitHubが「Not Found」以外の失敗を返したときと、ファイルが空白だけかテキストでないときは、riskのラベルを確かめず、そう言う。報告の「What was checked」は、計画の進め方を1、2文で書き、所見のあるsub-issueとOwner taskだけを1つずつ挙げ、残りは番号とPlan for approvalのコメントへのリンクの1行にする。入りきらないときは、同じ種類の所見を1つにまとめる。「Concerns」は、挙げたsub-issueごとに、Maintainerが決めることを1行で書き、どのsub-issueも満たさない決まりも挙げる。報告の全体は30行までである。順番は、足りないblocked by、輪、要らないblocked byの3つを確かめる。sub-issueの文章は、要るときだけ、聞いてから直し、何を変えたかを言う。計画そのものを変えたほうがよいときは、Plannerがする変更 (Issueやblocked byを足す) を、変更ごとに理由を付けた英語のコメントとして下書きし、先に見せる。Issueを消す、分ける、blocked byを消す変更は、Maintainerが手で行うものとして推奨に書く。結果は、判断のための報告の形で示す |
| `decision-request` | `/cumin-maintainer:decision-request` | `cumin/status/awaiting-decision` のIssueの判断依頼か、cuminが止めた理由のコメントを1つ読み、2種類に分ける。要件も方針も範囲も変えない、運用か技術の質問には、`templates/decision-request.md` が求める形 (止まったIssueへのコメント、そのあと `cumin/status/ready`) で答える。答えるのは、セッションが許された範囲の中か、Maintainerの言葉があるときだけである。それ以外の質問と、どちらか分からない質問は、GitHubに何も書かない。どちらの種類も、判断のための報告の形でMaintainerに報告する |
| `session-start` | `/cumin-maintainer:session-start` | セッションの始めに、スクリプト `list-waiting.sh` で、自分が担当者である決定を待つIssueをGitHubから読み、要求Issue、sub-issue、Pull Requestの木で示す。それぞれに短い意味と状態を付け、待つIssueには待っている時間も付ける。そのあと、聞かずにしてよいことを1回だけ聞く。頼まれたときも、同じ木を示す。そのときは、質問をしない。cuminの健康、実行中のAgent、Hostのリポジトリは示さない |
| `merge-decision` | `/cumin-maintainer:merge-decision` | mergeの判断を待つPull Requestを1つ確かめて、判断のための報告の形で報告する。スクリプト `check-pull-request.sh` が、先頭のコミットへの承認、必須のcheck、保護されたパスの変更を、GitHubから1回読んで確かめる。差分はテスト以外を全部読む。承認は、Pull Requestの番号を入れた決まった質問のあとか、セッションが許された範囲の中だけで、1つずつ行う |
| `watch` | `/cumin-maintainer:watch` | 自分が担当者である決定を待つIssueが、新しく現れるのを待つ。スクリプト `wait-for-waiting.sh` を裏で動かす。スクリプトは、GitHubを間隔を空けて読み、新しく待つIssueが出たら、そのIssueだけを出して終わる。セッションは、新しいIssueごとに、種類ごとのskillで、判断のための報告の形で報告する。モニターファイルは読まない |

### セッションの始めの質問

skill `session-start` は、次の4つを聞かずにしてよいかを、1回だけ聞く。

| 項目 | 限り |
|---|---|
| `risk/medium` のPull Requestを承認する | Maintainerが答えの中で述べた条件を満たすものだけ。1つずつ。`risk/high` は承認しない |
| `cumin/status/ready` を付ける | セッションが計画を読み、報告したあとだけ |
| 判断の依頼に答える | 運用や技術の質問だけ。要件や方針の質問は、Maintainerに残す |
| 自分のPull Requestをmergeする | このセッションが開いた、文書だけを変えるものだけ |

- 答えは、そのセッションの間だけ効く。新しいセッションは、もう一度聞く。
- 答えがない項目は、その操作のたびに聞く。
- 答えは、会話の中にだけ持つ。ファイルにも書かない。前のセッションの答えは使わない。
- 待つ決定を読むリポジトリは、セッションを起動したディレクトリのリポジトリである。skillの文章は、リポジトリの名前を持たない。
- item 4 (自分のPull Requestのmerge) は、リポジトリの保護されたパスを変えるPull Requestと、Agentが受け取る文章を変えるPull Requestには効かない。

### `merge-decision` のスクリプト

`plugins/cumin-maintainer/skills/merge-decision/check-pull-request.sh <owner>/<repo> <number>` は、端末からも使える。GitHubを読むだけで、待たず、何も書かない。

| 終了コード | 意味 |
|---|---|
| 0 | Pull Requestが開いていてdraftではなく、先頭のコミットに承認 (`APPROVED`) があり、先頭のコミットに変更の依頼 (`CHANGES_REQUESTED`) がなく、必須のcheckが全て `success` である |
| 1 | まだ判断できない。最後の行が理由を言う: Pull Requestが開いていないかdraftである、承認が古いコミットにある、先頭のコミットに変更の依頼がある、checkが取り消された (`cancelled`)、待っている (`queued`)、飛ばされた (`skipped`)、報告がない、必須のcheckが1つもない |
| 2 | 引数が違う。または、`gh` の読み取りが失敗したか、空だった。何も判断しない |
| 124 | 制限時間 (60秒。環境変数 `CUMIN_CHECK_TIME_LIMIT` で秒数を変える) が来た。何も判断しない |

- 必須のcheckは、cuminと同じく、baseのブランチのrule (`GET /repos/{owner}/{repo}/rules/branches/{branch}`) から読む。Appを指定したruleは、そのAppのcheck runだけが満たす。
- レビューは、cuminと同じく、書いた人ごとに、`APPROVED` か `CHANGES_REQUESTED` の最新のものだけを数える。承認のあとに同じ人が変更を依頼すると、承認は数えない。誰の承認でも数えるので、skillは、承認した人を報告に書く。
- 読み取りの最後に、先頭のコミットをもう1回読む。途中でpushがあると、終了コード2で終わる。
- cuminとGitHubは、飛ばされたcheck (`skipped`) と `neutral` のcheckを通ったと数える。このスクリプトは数えない。人が見る前に、理由を確かめるためである。
- 保護されたパスは、既定のブランチの `.cumin/config.toml` から読む。照合の決まりは、`cumin-protected-paths` のcheckと同じである。ただし、大文字と小文字を同じに扱うのはASCIIの文字だけで、Unicodeの正規化はしない。保護されたパスの変更は、一覧に出すだけで、終了コードを変えない。
- 要るものは、`gh` と標準の道具 (`sh`、`awk`、`grep`、`sed`、`sort`、`mktemp`、`sleep`) だけである。
- テスト (`plugins/cumin-maintainer/merge_decision_test.go`) は、偽の `gh` を `PATH` に置いてスクリプトを動かす。

### `session-start` のスクリプト

`plugins/cumin-maintainer/skills/session-start/list-waiting.sh [--no-tree] [<owner>/<repo>]` は、端末からも使える。決定を待つIssueを、モニターファイルではなくGitHubから読む。Maintainerは、cuminを動かすアカウントとは別のアカウントで働くので、モニターファイルを読めないからである (`CWK-DECIDE-001` (待つ決定を木で示す))。GitHubを読むだけで、待たず、何も書かない。skill `session-start` が、セッションの始めと頼まれたときに、このスクリプトを1回呼ぶ。

- リポジトリを省くと、今のディレクトリのリポジトリ (`gh repo view`) を読む。
- 選ぶのは、開いたIssueのうち、4つのラベル `cumin/status/awaiting-plan-review`、`cumin/status/awaiting-merge-decision`、`cumin/status/awaiting-acceptance`、`cumin/status/awaiting-decision` のどれかを持ち、`gh` のアカウント (`gh api user`) が担当者 (assignee) であるものだけである。Pull Requestは除く。
- 待つIssueごとに、種類 (`plan-review`、`merge-decision`、`acceptance`、`decision`)、番号、題名、URL、状態のラベルの最新の `labeled` のイベントの時刻 (`waiting since`) を出す。イベントがなければ `unknown` と出す。
- 続けて、要求のIssue (待つIssue自身か、その親) ごとに1回、木を出す。木は、要求のIssue、各sub-issueとその状態と状態のラベル、各sub-issueを閉じる開いたPull Requestを持つ。待つIssueには `<- waits: <種類>` が付く。
- `--no-tree` は、待つIssueだけを出す。親、sub-issue、Pull Requestを読まない。

| 終了コード | 意味 |
|---|---|
| 0 | 読めた。待つIssueを出した。待つIssueがなければ、そう言う1行 (`No issue of <owner>/<repo> waits for a decision of <login>.`) を出す |
| 2 | 引数が違う。または、`gh` の読み取りが失敗したか、空だった。sub-issueが100件を超えるか、1つのsub-issueを閉じるPull Requestが10件を超えるか、1つのIssueのラベルが50件を超えるときも、一部を全部と見せないために、2で終わる。親が別のリポジトリにあるときも、同じ番号の別のIssueを見せないために、2で終わる。何も出さない |
| 124 | 制限時間 (120秒。環境変数 `CUMIN_LIST_TIME_LIMIT` で秒数を変える) が来た。何も出さない。ほかのプロセスからの `TERM` は、制限時間とは数えず、143で終わる |

- 読み取りは、`gh repo view` と、メソッドを付けない `gh api` (GET) と、mutationを持たない `gh api graphql` のqueryだけである。
- 親、sub-issue、閉じるPull Requestは、cuminと同じGraphQLのフィールド (`Issue.parent`、`Issue.subIssues`、`Issue.closedByPullRequestsReferences`) で読む。
- GitHubの題名は、そのまま出す。`\` を含む題名も変えない。
- 要るものは、`gh` と標準の道具 (`sh`、`awk`、`cat`、`grep`、`mktemp`、`rm`、`sleep`) だけである。
- テスト (`plugins/cumin-maintainer/list_waiting_test.go`) は、偽の `gh` を `PATH` に置いてスクリプトを動かす。

### `watch` のスクリプト

`plugins/cumin-maintainer/skills/watch/wait-for-waiting.sh [--seen <path>] [--timeout <seconds>] [--interval <seconds>]` は、セッションのためのスクリプトである。間隔を空けて、skill `session-start` の `list-waiting.sh --no-tree` を動かし、今のディレクトリのリポジトリで自分が担当者である決定を待つIssueを、GitHubから読む。前に報告していないIssueが出たら、新しいIssueだけを1行ずつ (種類、リポジトリ、Issueの番号、題名、URL。タブ区切り) 標準出力に出して終わる (`CWK-DECIDE-002` (新しく待つIssueを報告する))。モニターファイルは読まない。Maintainerは、cuminを動かすアカウントとは別のアカウントで働くからである。

| 終了コード | 意味 |
|---|---|
| 0 | 新しいIssueを1つ以上出した |
| 2 | 引数が違う。または、報告したIssueのファイルがあるが、読めない。引数が違うときは、セッションは引数を直して1回だけ始め直す。ファイルが読めないときは、セッションは、Maintainerが言うまで次のスクリプトを始めない |
| 3 | 新しいIssueを1つ以上出したが、報告したIssueのファイルに書けない。標準エラー出力の文がそう言う。次の呼び出しは、同じIssueをまた出す。セッションは、新しいIssueを報告し、Maintainerが言うまで次のスクリプトを始めない |
| 4 | 新しいIssueはないが、報告したIssueのファイルに書けない。標準エラー出力の文が、そのファイルは古いと言う。一覧から消えてまた待つIssueは、新しいIssueとして出ないことがある。ファイルがないときは、文が、新しいIssueを見分けられないと言う。セッションは、`session-start` の一覧を1回見せ、Maintainerが言うまで次のスクリプトを始めない |
| 124 | 時間の上限まで、新しいIssueがなかった。標準エラー出力の文が「time limit」を含む。失敗した読み取りがあれば、その数と最後の理由を言う。失敗した読み取りがなければ、セッションはスクリプトを始め直し、Maintainerに何も書かない。失敗した読み取りがあれば、セッションはスクリプトを始め直し、Maintainerに言う |
| 129、130、143 | ほかのプロセスが、`HUP`、`INT`、`TERM` でスクリプトを止めた。セッションは、見張りが止まったと言い、Maintainerが言うまで次のスクリプトを始めない。セッションが自分で止めたときは、何も言わない |

| 引数 | 初期値 | 意味 |
|---|---|---|
| `--seen <path>` | `${XDG_STATE_HOME:-~/.local/state}/cumin-maintainer/watch-seen/<owner>/<repository>` | 報告したIssueを持つファイル。初期値のファイルは、リポジトリごとにあり、スクリプトが作る。前の `watch-seen-<owner>-<repository>` は読まない。前のファイルは使わないので、消してよい |
| `--timeout <seconds>` | 28800 (8時間) | 時間の上限 |
| `--interval <seconds>` | 60 | GitHubを読む間隔 |

- Issueは、種類、リポジトリ、Issueの番号の組で見分ける。種類が変わったIssueは、新しいIssueである。
- 失敗した読み取りは、飛ばす。`list-waiting.sh` が0以外で終わったときと、その出力が一覧の形ではないときである。「待つものがない」とは数えず、報告したIssueのファイルも変えない。
- 読めたときは、報告したIssueのファイルを、そのときの待つIssueに書き換える。待つIssueが同じでも書くので、書けないファイルは、終了コード3か4で分かる。一覧から消えて、また現れたIssueは、新しいIssueとして報告する。
- 終了コード3か4のあと、Maintainerが見張りを再び頼んだら、セッションは `session-start` の一覧を1回見せ、その直後にスクリプトを始める。報告したIssueのファイルは古いままのことがあり、一覧から消えてまた待つIssueを、次のスクリプトは出さないからである。
- GitHubの読み取りは、`list-waiting.sh` が行う読み取りだけである。書くのは、報告したIssueのファイルだけである。
- 最初の読み取りは、1回の読み取りの制限時間 (`list-waiting.sh` の `CUMIN_LIST_TIME_LIMIT`、120秒) を全部使う。そのあとの読み取りは、残りの時間で切る。残りが1回の間隔以下なら、読み取りを始めずに終わる。スクリプトの時間の上限だけが切った読み取りは、失敗した読み取りと数えない。GitHubは失敗していないからである。
- `CUMIN_LIST_TIME_LIMIT` が秒数でなければ、始めに終了コード2で終わる。
- 1回の読み取りは、`gh` を、3回と待つIssueの数だけ呼ぶ (リポジトリ、アカウント、Issueの一覧、待つIssueごとのイベント)。
- 要るものは、`gh` と標準の道具 (`sh`、`awk`、`cat`、`cp`、`date`、`dirname`、`grep`、`head`、`mkdir`、`mktemp`、`mv`、`rm`、`sleep`) だけである。
- テスト (`plugins/cumin-maintainer/watch_test.go`) は、`list_waiting_test.go` と同じ偽の `gh` を `PATH` に置き、空のホームディレクトリでスクリプトを動かす。

## インストールする

必要なもの: Claude Code v2.1.275 以降 (`claude --version`)。cumin-worksのリポジトリをcloneできるgitの認証。GitHub CLI v2.94.0 以降 (`gh --version`)。`requirement-issue` が使う `gh issue create --blocked-by` は、このリリースで加わった (https://github.com/cli/cli/releases/tag/v2.94.0)。

対象のリポジトリで `claude` を起動し、セッションの中で次を実行する。

```text
/plugin install cumin-maintainer --marketplace cloveclovedev/cumin-works
```

1. Claude Codeが、marketplaceの出どころ (`<owner>/<repository>` の形のGitHubのリポジトリ) を示して、足してよいかを聞く。確かめて進める。
2. pluginの詳細が開く。scopeに「Install for you, in this repo only (local scope)」を選ぶ。
3. 最後の行が `Plugin is now active.` なら、すぐ使える。`Run /reload-plugins to apply.` なら、Claude Codeが読み込み直す。
4. `/` を打ち、`/cumin-maintainer:acceptance-leftovers` が出ることを確かめる。

### scopeの選び方

| scope | 効く範囲 | 書き込む設定 | このガイドの扱い |
|---|---|---|---|
| local | 自分の、このリポジトリのセッションだけ | `.claude/settings.local.json` | 既定。同じアカウントのほかのセッションにskillが出ない |
| project | このリポジトリで働く全員 | `.claude/settings.json` (コミットする) | Maintainerの全員がskillを使いたいリポジトリで選ぶ |
| user | 自分の、このマシンの全てのプロジェクト | `~/.claude/settings.json` | 勧めない。cuminと関係のないセッションにもskillが出る |

- project scopeの `.claude/settings.json` は、cuminの保護されたパス (`.claude/`) にあるので、Agentは変えられない。Maintainerが手でコミットする。コミットしても、ほかの人のマシンにpluginは入らない。それぞれが `claude plugin install cumin-maintainer@cumin-works --scope project` を1回実行する。
- skillを `~/.claude/skills/` にコピーしない。そこに置いたskillは、そのマシンの全てのプロジェクトで読み込まれる。このリポジトリには、そのためのスクリプトもない。

## 更新する

公式ではないmarketplaceは、自動の更新が初めは切ってある。新しいskillが入ったら、端末で次を実行する。

```sh
claude plugin update cumin-maintainer@cumin-works
```

- 動いているセッションは、読み込んだ版のままである。`/reload-plugins` を実行するか、セッションを起動し直す。
- `plugin.json` は `version` を持たない。そのため、cumin-worksのmainのコミットが進むたびに、更新が新しい版を取る。
- 自動の更新にするには、セッションで `/plugin` を開き、Marketplaces の `cumin-works` で「Enable auto-update」を選ぶ。

## 外す

| したいこと | 方法 |
|---|---|
| pluginを一時的に切る | `claude plugin disable cumin-maintainer@cumin-works` |
| pluginを外す | `claude plugin uninstall cumin-maintainer@cumin-works --scope local` |
| marketplaceごと外す | `claude plugin marketplace remove cumin-works`。そこから入れたpluginも外れる |

## skillを使う

skillは、セッションの中で `/cumin-maintainer:<skill>` と打って呼ぶ。Claude Codeが、会話に合うskillを自分で選ぶこともある。それぞれの中身は「今あるskill」にある。

| skill | いつ使う | 先に聞くこと | しないこと |
|---|---|---|---|
| `session-start` | セッションの始め。ほかのskillより先。待つ決定の一覧を、もう一度見たいとき | 聞かずにしてよいこと (4つの項目) を1回。一覧だけを頼まれたときは聞かない | cuminの起動、停止、再起動。GitHubへの書き込み。許しをファイルに残すこと。モニターファイルと `cumin status` を読むこと |
| `watch` | 自分を待つIssueが新しく現れるのを待つとき | なし。スクリプトを1つ、裏で動かす | スクリプトの外でのGitHubの読み取り。モニターファイルを読むこと。GitHubへの書き込み (報告のあとは、種類ごとのskillが聞く) |
| `plan-review` | 要求Issueが計画のレビューを待つとき | sub-issueの本文の修正、`cumin/status/ready`、riskのラベルの付け替え、要求IssueへのPlannerへの指示のコメント、そのあとの要求Issueへの `cumin/status/ready` (2回目の質問)。セッションのアカウントがIssue Ownerでないときは、どちらも聞かずに下書きだけを見せる | 計画そのものの変更 (Issueを足す、消す、分け直す、順序を変える)。Plannerへの指示を下書きするか、Maintainerが手で行うものとして推奨に書くだけである。Plannerに頼むと決めたあとの、sub-issueの修正と `cumin/status/ready`。要求Issueの本文とPlannerのコメントの変更 |
| `merge-decision` | Pull Requestがmergeの判断を待つとき | 承認 (番号を入れた決まった質問)、変更の依頼、checkのやり直し | `risk/high` の承認。2つ以上のまとめての承認。merge |
| `decision-request` | Issueが判断の依頼で止まったとき | 止まったIssueへの答えのコメント、`cumin/status/ready`、checkのやり直し | 要件、方針、範囲を変える質問への答え。その質問は、推奨を付けてMaintainerに渡す |
| `requirement-issue` | 新しい要求を、要求Issueにしてcuminに渡すとき | 要件の文書のための `git fetch origin`、ブランチ、ファイルを元に戻すこと、コミット、push、Pull Requestの作成 (1つずつ聞く)。要求Issueの作成 (Maintainerが採ったblocked by、マイルストーン、assigneeも一緒に記録する)、題名と本文の修正、`cumin/status/ready`。readyは、Maintainerが中身を確かめ、要件の文書のPull Requestがmergeされたあとの別の質問で聞く。`session-start` の答えも、Issueを立てた答えも、このラベルには効かない | Maintainerが同意する前の、要件の文書のコミット。要件の文書のPull Requestのmerge。規模の基準を、pluginの写しの外から読むこと。分け方をMaintainerが決める前に、Issueを立てること |
| `acceptance-leftovers` | 要求Issueが受け入れを待つとき。確認のコメントに残った作業 (`Fail` の行、満たさない制約、提案された直し、要求のあとに残る作業) がないときも使う | Issueの作成、sub-issueへの追加、ブランチのpush、Pull Requestの作成 | 要求Issueを閉じること。受け入れは、Maintainerが決める |

- 全てのskillは、「セッションの決まり」に従う。Claude Codeの権限の確認が断ったら、セッションは止まり、別の方法を探さない。
- 「先に聞くこと」は、Maintainerが会話の中で許したものだけ、聞かずに行う (「セッションの始めの質問」)。ただし、`requirement-issue` が新しい要求Issueに付ける `cumin/status/ready` は、いつも聞く (`CWK-REQUIRE-006` (要求Issueにreadyを付ける))。

### 1日の順序

| 順序 | すること | skill |
|---|---|---|
| 1 | 対象のリポジトリで `claude` を起動し、待つ決定の木を読む。聞かずにしてよいことを答える | `session-start` |
| 2 | 待つIssueが現れるのを待たせる。cuminを動かすアカウントのOperatorは、メニューバーのアプリでも分かる | `watch` |
| 3 | 現れた項目を、種類 (`kind`) ごとのskillで片づける (下の表) | 下の表 |

`watch` が報告する種類は、`list-waiting.sh` が状態のラベルから決める種類である (「`session-start` のスクリプト」)。新しく待つIssueごとに、下の表のskillが、判断のための報告の形で報告する。

| 種類 (`kind`) | 待っているもの | skill |
|---|---|---|
| `plan-review` | 計画のレビュー | `plan-review` |
| `merge-decision` | mergeの判断 | `merge-decision` |
| `decision` | 判断の依頼への答え | `decision-request` |
| `acceptance` | 要求Issueの受け入れ | `acceptance-leftovers`。確認のコメントに残った作業 (`Fail` の行、満たさない制約、提案された直し、要求のあとに残る作業) がないときも使う。受け入れるskillはなく、Maintainerが決める |

## 権限のルール

Claude Codeは、shellのコマンドとファイルの書き込みの前に、許すかを聞く。下の一覧のルールを設定の `permissions.allow` に1回入れると、skillが名前を挙げたコマンドを、聞かずに実行する。ルールの形は、公式のページ「Configure permissions」(https://code.claude.com/docs/en/permissions) を2026-10-09に読んで確かめた。

- ルールを入れる場所は、pluginのscopeと同じに選ぶ。既定は、自分の、このリポジトリだけに効く `.claude/settings.local.json` である。セッションの中の `/permissions` でも足せる。このリポジトリは、設定のファイルを配らない (`.claude/` は保護されたパスである)。
- 「記録・変更」の列が `GitHub` のルールは、GitHubに記録が残るコマンドである。`Host` のルールは、Hostかチェックアウトを変える。この2つは、入れなくてよい。入れなければ、Claude Codeが毎回聞く。このガイドは、入れないことを勧める。
- 印のあるルールを入れても、skillは「聞いてから行う」の決まりに従う。ただし、決まりは文章であり、Claude Codeが強制するのは権限のルールだけである。
- テスト (`plugins/cumin-maintainer/plugin_test.go`) が、全てのskillの `## Commands` のコマンドに一覧のルールがあることと、skillが先に聞くコマンドのルールに印があることを確かめる。同じテストが、このガイドとpluginの設計 (`docs/ja/designs/maintainer-plugin/index.md`) の相対リンクが全てリポジトリのファイルを指すことと、このガイドの `/cumin-maintainer:<skill>` が全てpluginのskillであることも確かめる。

| ルール | 記録・変更 | 使うskill |
|---|---|---|
| `Bash(date -u)` | - | `session-start` |
| `Bash(gh issue view *)` | - | `plan-review`、`merge-decision`、`decision-request`、`acceptance-leftovers`、`requirement-issue` |
| `Bash(gh issue list *)` | - | `decision-request`、`acceptance-leftovers`、`requirement-issue` |
| `Bash(gh pr view *)` | - | `merge-decision`、`decision-request`、`acceptance-leftovers`、`requirement-issue` |
| `Bash(gh pr list *)` | - | `merge-decision`、`decision-request`、`acceptance-leftovers` |
| `Bash(gh pr diff *)` | - | `merge-decision` |
| `Bash(gh pr checks *)` | - | `merge-decision`、`decision-request` |
| `Bash(gh api repos/*)` | - | `plan-review`、`acceptance-leftovers` |
| `Bash(gh api --paginate repos/*)` | - | `decision-request`、`requirement-issue` |
| `Bash(gh repo view *)` | - | `requirement-issue` |
| `Bash(git status *)` | - | `requirement-issue` |
| `Bash(diff -u *)` | - | `plan-review` |
| `Bash(cat <plugin directory>/skills/plan-review/risk-criteria.md)` | - | `plan-review` |
| `Bash(cat <plugin directory>/skills/decision-request/templates/decision-request.md)` | - | `decision-request` |
| `Bash(cat <plugin directory>/skills/decision-request/templates/stop-note.md)` | - | `decision-request` |
| `Bash(cat <plugin directory>/skills/acceptance-leftovers/templates/implementation-issue.md)` | - | `acceptance-leftovers` |
| `Bash(cat <plugin directory>/skills/acceptance-leftovers/templates/requirement-issue.md)` | - | `acceptance-leftovers` |
| `Bash(cat <plugin directory>/skills/requirement-issue/templates/requirement-issue.md)` | - | `requirement-issue` |
| `Bash(cat <plugin directory>/skills/requirement-issue/requirement-issue-sizing.md)` | - | `requirement-issue` |
| `Bash(<plugin directory>/skills/merge-decision/check-pull-request.sh *)` | - | `merge-decision` |
| `Bash(<plugin directory>/skills/session-start/list-waiting.sh *)` | - | `session-start` |
| `Bash(<plugin directory>/skills/watch/wait-for-waiting.sh *)` | - | `watch` |
| `Bash(gh issue create *)` | GitHub | `acceptance-leftovers`、`requirement-issue` |
| `Bash(gh issue comment *)` | GitHub | `plan-review`、`decision-request` |
| `Bash(gh issue edit *)` | GitHub | `plan-review`、`decision-request`、`requirement-issue` |
| `Bash(gh pr create *)` | GitHub | `acceptance-leftovers`、`requirement-issue` |
| `Bash(gh pr review *)` | GitHub | `merge-decision` |
| `Bash(gh run rerun *)` | GitHub | `merge-decision`、`decision-request` |
| `Bash(gh api --method POST repos/*)` | GitHub | `acceptance-leftovers` |
| `Bash(git push -u origin *)` | GitHub | `acceptance-leftovers`、`requirement-issue` |
| `Bash(git fetch origin)` | Host | `requirement-issue` |
| `Bash(git switch -c *)` | Host | `acceptance-leftovers`、`requirement-issue` |
| `Bash(git restore *)` | Host | `requirement-issue` |
| `Bash(git add *)` | Host | `requirement-issue` |
| `Bash(git commit *)` | Host | `acceptance-leftovers`、`requirement-issue` |

### ルールの読み方

公式のページから読んだこと。

| 決まり | 一覧での意味 |
|---|---|
| ルールは `Tool` か `Tool(specifier)` の形である。`*` のないBashのルールは、その1つのコマンドだけに合う | `Bash(date -u)` は、引数が `-u` だけの `date -u` だけを許す |
| `*` は、空白を含むどんな文字にも合う。最後の ` *` は、引数のないコマンドにも合う | `Bash(git commit *)` は、`git commit` にも合う |
| Claude Codeは、`&&`、`\|\|`、`;`、`\|` でコマンドを分け、それぞれにルールを当てる | ルールにないコマンドをつないでも、許されない |
| ルールは、Claudeが書いたコマンドの文字に当てる。同じプログラムの別の書き方には合わない。ルールは、プログラムを囲む安全の境界ではない | skillは、`## Commands` に書いた形でコマンドを書く。別の形は、Claude Codeが聞く |
| 順序は、`deny`、`ask`、`allow` である。先に合ったものが決める | 下の `ask` のルールは、`allow` より先に効く |
| 出力をファイルに向けるコマンド (`> file`) は、向けた先を `Edit` のルールでも確かめる | `plan-review` が本文を一時ファイルに書き出すとき、作業ディレクトリの外の先は、Claude Codeが聞く |
| ファイルの道具のルールは `Edit(path)` と `Read(path)` だけである。`~/` は、ホームからのパスである | 今のskillは、ファイルの道具で書くファイルを `## Commands` に挙げないので、一覧は `Edit` のルールを持たない |
| `cat`、`grep`、`diff`、読むだけの `git` などは、ルールがなくても聞かずに実行する | 一覧は、skillが挙げたコマンドを全て持つので、`cat` と `diff` のルールも持つ。入れなくても、Claude Codeは読むだけの形を聞かずに実行する |

ここからは、公式のページにない、このガイドの判断である。

- `gh api` は、`-X`、`--method`、`-f`、`--raw-field`、`-F`、`--field`、`--input` があると、読み取りではなくなる (GitHub CLIの手引き `gh api`、2026-10-09に読んだ)。`Bash(gh api repos/*)` と `Bash(gh api --paginate repos/*)` は、パスのあとにこれらを書いたコマンドにも合う。skillは、その形を書かない。次を `permissions.ask` に入れると、普通の書き方 (`-X DELETE`、`-XDELETE`、`--method=POST` など) は、Claude Codeが聞く: `Bash(gh api * -X*)`、`Bash(gh api * --method*)`、`Bash(gh api * -f*)`、`Bash(gh api * --raw-field*)`、`Bash(gh api * -F*)`、`Bash(gh api * --field*)`、`Bash(gh api * --input*)`。これは、普通の書き方だけを止める。公式のページは、引数を縛るルールは壊れやすいと言う。書き込みを必ず聞かせたいOperatorは、`gh api` の2つのルールを入れない。
- skillのスクリプト (`check-pull-request.sh`、`wait-for-waiting.sh`) と、`plan-review` が読むリスクの基準の写し (`risk-criteria.md`) と、`requirement-issue` が読む要求Issueの分割基準の写し (`requirement-issue-sizing.md`) と、`decision-request`、`acceptance-leftovers`、`requirement-issue` が読むテンプレートの写し (`templates/<name>.md`) は、pluginを入れた場所の絶対パスで呼ばれる。Claude Codeが、skillの文章の `${CLAUDE_SKILL_DIR}` をそのパスに置き換えるからである。一覧の `<plugin directory>` は、その場所の代わりである。Operatorが、Claude Codeが最初に聞いたときのコマンドのパスから、`/skills/` の前までを書き入れる。パスは更新のたびに変わるので、更新のあとで書き直す。書き入れなければ、Claude Codeが毎回聞く。`<plugin directory>` を `*` に置き換えない。`*` で始まるルールは、どのプログラムにも合う (`Bash(* --version)` の例)。パスを引数に持つだけの別のコマンドも許してしまう。
- 一覧のルールが実機で合うことは、確かめていない。Operatorが、インストールのあとで1回確かめる。

## 確かめた公式の文書

Claude Codeの公式の文書 (https://code.claude.com/docs/) を、2026-10-09に読んだ。

| ページ | 読んだこと |
|---|---|
| Extend Claude with skills | skillは `SKILL.md` を持つディレクトリである。front matterの `name` と `description`。pluginのskillは `<plugin>/skills/<skill>/SKILL.md` に置き、`/<plugin>:<skill>` で呼ぶ。`~/.claude/skills/` のskillは、そのマシンの全てのプロジェクトで読み込まれる |
| Plugins overview | pluginは `.claude-plugin/plugin.json` を持つディレクトリである。`.claude-plugin/marketplace.json` を持つリポジトリがmarketplaceである。有効なpluginは、skillの名前と説明を毎回の文脈に足す |
| Install and manage plugins | 3つのscopeと、それぞれが書き込む設定のファイル。`/plugin install <name> --marketplace <owner>/<repository>` (v2.1.275 以降)。`claude plugin update <plugin>@<marketplace>`。公式ではないmarketplaceの自動の更新は、初めは切ってある |
| Create a marketplace | `marketplace.json` は `name`、`owner`、`plugins` が必須である。相対パスの `source` は、`.claude-plugin/` を持つディレクトリから書く。項目の名前と `plugin.json` の名前を同じにする |
| Configure permissions | ルールの形 `Tool(specifier)`。Bashのルールの `*` の合い方。つないだコマンドの分け方。`deny`、`ask`、`allow` の順序。`Edit` と `Read` のパスの形。ルールがなくても実行する読むだけのコマンド (「権限のルール」) |
| Host and maintain a marketplace | `version` を持たないpluginは、コミットを追う。`version` を持つpluginは、その文字列が変わるまで更新されない |

`session-start` のスクリプトが使う `gh` のコマンドとGitHubのAPIは、次の公式の文書で確かめた (2026-12-02)。

| ページ | 読んだこと |
|---|---|
| GitHub CLI manual: `gh api` | メソッドの初期値はGETで、`-f` か `-F` があるとPOSTになる。`graphql` のエンドポイントは、`-f query=` でqueryを送る。`-F` は数を数に変える。`--paginate` と `--jq` |
| GitHub CLI manual: `gh repo view` | `--json nameWithOwner` と `--jq` |
| REST API: Issues、List repository issues | `state`、`assignee`、`per_page`。Pull Requestも返し、それは `pull_request` を持つ |
| REST API: Issue events、List issue events | `labeled` のイベントは `label.name` と `created_at` を持つ。並びの順は書かれていないので、スクリプトは時刻を比べて最新を選ぶ |
| REST API: Users、Get the authenticated user | `login` |
| GraphQL API: Issues | `Issue.parent`、`Issue.subIssues`、`Issue.closedByPullRequestsReferences`。`includeClosedPrs` の初期値は `false` で、閉じたPull Requestを含めない。スクリプトも `OPEN` だけを出す |

`plan-review` がリスクの基準を読む先は、次の公式の文書で確かめた (2026-12-05)。

| ページ | 読んだこと |
|---|---|
| REST API: Repository contents、Get repository content | `ref` の初期値は、リポジトリの既定のブランチである。ないファイルには404 (Not Found) を返す。`application/vnd.github.raw+json` は、ファイルの中身をそのまま返す。skillの書く `application/vnd.github.raw` も中身をそのまま返すことは、このページになく、2026-12-05に実機で確かめた |
| Plugins reference | pluginの部品のパスは、pluginのディレクトリの中になければならない。外を指すパスは読み込まれない。このため、skillはcuminの組み込みのリスクの基準の写しと、テンプレートの写しを、自分のディレクトリに持つ |

`requirement-issue` が使う `gh` のコマンドとGitHubのAPIは、次の公式の文書で確かめた (2026-12-06)。`gh` の3つのオプションは、`gh` 2.104.0の `--help` でも確かめた。`--blocked-by` は、`gh` v2.94.0 で加わった (GitHub CLIのリリースノート https://github.com/cli/cli/releases/tag/v2.94.0)。

| ページ | 読んだこと |
|---|---|
| GitHub CLI manual: `gh issue create` | `--milestone <name>` は、名前でマイルストーンに入れる。`--assignee <login>` は、loginで担当者にし、`@me` は自分である。`--blocked-by <numbers>` は、新しいIssueを、番号かURLのIssueにblocked byとする |
| GitHub CLI manual: `gh repo view` | `--json defaultBranchRef` は、既定のブランチを出す。項目の名前は、`gh` 2.104.0の `gh repo view --help` の「JSON FIELDS」でも確かめた |
| GitHub CLI manual: `gh pr view` | `--json <fields>` は、選んだ項目をJSONで出す。`state` は `OPEN`、`CLOSED`、`MERGED` のどれかで、`mergedAt` はmergeの時刻である。項目の名前は、`gh` 2.104.0の `gh pr view --help` の「JSON FIELDS」でも確かめた。mergeされたPull Requestの `state` が `MERGED` であることは、2026-12-06に実機で確かめた |
| GitHub CLI manual: `gh issue list` | `--search <query>` は、GitHubのIssueの検索の書き方で探す。`--state` は `open`、`closed`、`all` で、初期値は `open` である。`--label <name>` は、そのラベルのIssueだけを返す。`--limit` は、返すIssueの数の上限で、初期値は30である |
| REST API: Milestones、List milestones | `GET /repos/{owner}/{repo}/milestones`。`state` の初期値は `open` である。`per_page` の初期値は30なので、skillは `--paginate` で全てのページを読む |
| REST API: Assignees、List assignees | `GET /repos/{owner}/{repo}/assignees` は、そのリポジトリのIssueの担当者にできるアカウントを返す。ページの分け方は、`per_page` と `page` である |
| REST API: Issue dependencies | blocked byは、`/repos/{owner}/{repo}/issues/{issue_number}/dependencies/blocked_by` で読み、足す。skillは、このAPIを直接呼ばず、`gh issue create --blocked-by` を使う |

実機では、`claude plugin validate .` と `claude plugin validate ./plugins/cumin-maintainer` が通ることを確かめた。`version` と `author` がないという警告が出る。`version` は上の理由で、`author` は1つのOrganizationの事実を持たないために、書いていない。対象のリポジトリへの実際のインストールは、Maintainerが1回行って確かめる。
