# Maintainerのpluginの設計

plugin `cumin-maintainer` のskill `session-start` が、判断を待つIssueをどこから読み、どの形で示すかを決める。skill `watch` が、新しく待つIssueをどこから読むかも決める。判断の4つのskillが、判断のための報告をどの形で書くかと、skill `plan-review` が計画を要求Issueとどう比べ、リスクの基準をどこから読むかも決める。skill `decision-request`、`acceptance-leftovers`、`requirement-issue` が、テンプレートをどこから読むかと、skill `requirement-issue` が要件の文書をいつ直し、要求Issueをどの順で立て、規模の基準をどこから読み、readyのラベルをいつ付けるかも決める。pluginの入れ方と権限のルールは、[Maintainerのセッションにskillを入れる](../../operations/maintainer-skills.md) にある。

## 要件

- [判断](../../requirements/decide/index.md)
  - `CWK-DECIDE-001` 判断を待つIssueをツリー形式で示す
  - `CWK-DECIDE-002` 新しく判断を待つIssueを報告する
  - `CWK-DECIDE-003` 判断のための報告に書くこと
  - `CWK-DECIDE-004` 計画結果の確認で確かめること
- [Agent](../../requirements/agent/index.md)
  - `CWK-AGENT-009` リスクの基準
- [plugin](../../requirements/plugin/index.md)
  - `CWK-PLUGIN-001` pluginをmarketplaceで配る
- [要求](../../requirements/require/index.md)
  - `CWK-REQUIRE-001` 要求Issueの前に要件の文書を直す
  - `CWK-REQUIRE-002` 要求Issueに書くこと
  - `CWK-REQUIRE-003` 要求Issueの規模を確かめる
  - `CWK-REQUIRE-004` 要求Issueを立てる前に重複と依存を確かめる
  - `CWK-REQUIRE-006` 要求Issueにreadyを付ける

## 全体像

[ソースコード全体構成](../../architecture/overview.md) の `plugins/cumin-maintainer` にあたる。cuminのバイナリには入らない。

![skill session-startは、スクリプトlist-waiting.shを1回動かし、GitHubだけを読む。skill watchのスクリプトwait-for-waiting.shは、list-waiting.shを60秒ごとに動かし、報告したIssueのファイルを読み書きする。どちらも、cuminを動かすアカウントのモニターファイルは読まない](maintainer-plugin-packages.svg)

図の元ファイル: [maintainer-plugin-packages.puml](maintainer-plugin-packages.puml)

赤い矢印が、待つ決定の読み取りと、`watch` がそれを間隔を空けて繰り返すところである。セッションは、Maintainerのアカウントで動く。灰色の点線は、読まないものを示す。

## 決めたこと

### 一覧はGitHubだけを読む

skill `session-start` は、スクリプト `list-waiting.sh` を1回動かして、待つ決定の木を示す。スクリプトは、セッションを起動したディレクトリのリポジトリを、GitHubから読むだけである。セッションの始めと、Maintainerが頼んだときに、同じ木を示す。頼まれたときは、木だけを示し、始めの質問を繰り返さない。

- 理由: Maintainerは、cuminを動かすアカウントとは別のアカウントで働く。`cumin status` とモニターファイルは、cuminを動かすアカウントのものなので、Maintainerのセッションでは読めない。
- 理由: 待つIssueとその木は、ラベル、Assignee、sub-issue、Pull RequestとしてGitHubにある。cuminがローカルに持つものを読まなくても、同じ一覧になる。
- 理由: 選び方、木の作り方、待っている時間の元 (状態のラベルの最新の `labeled` のイベント) をスクリプトに置くと、テストで確かめられ、セッションごとに読み方が変わらない。
- 理由: 木の各項目の短い意味、状態、待っている時間は、セッションがスクリプトの出力と `date -u` から作る。スクリプトの出力は、ガイドの「`session-start` のスクリプト」にある。
- 採らなかった案: モニターファイルを読み、読めないときだけGitHubを読む。Maintainerのアカウントでは、いつも読めないので、使わない道が残る。
- 採らなかった案: cuminの健康 (最後の定期確認、使用量の制限、実行中のAgent) も示す。cuminを動かすアカウントでしか読めない。Operatorは、`cumin status` で読む。
- 採らなかった案: 前のセッションが書いた引き継ぎのメモも読む。メモはcuminを動かすアカウントのファイルで、Maintainerは読めない。待つ決定はGitHubにあるので、メモがなくても同じ木になる。
- 採らなかった案: Hostが扱う全てのリポジトリを読む。Hostの設定を読むことになる。一覧は、今のリポジトリだけを読む。
- 採らなかった案: セッションが `gh` のコマンドを1つずつ実行して木を作る。手順が長く、テストで確かめられない。
- 細部: スクリプトの引数、出力、終了コードは、ガイドの「`session-start` のスクリプト」にある。

### skillは要件にたどれるものだけを持つ

pluginのskillは、`session-start`、`watch`、`plan-review`、`merge-decision`、`decision-request`、`acceptance-leftovers`、`requirement-issue` の7つである。テスト (`plugin_test.go`) が、ほかのskillと、消したskillの名前を持つpluginのファイルを見つける。

- 理由: Maintainerは、cuminを動かすアカウントとは別のアカウントで働く。引き継ぎのメモを書くskill、Hostの道具を呼ぶskill、要求Issueと別に要件の文書を手で変えるskillは、どの要件にもたどれず、そのアカウントのコマンドとファイルを要るものもある。
- 理由: 要件の文書を直す手順は、要求Issueを書く前の1つの段として `requirement-issue` にある。この段は `CWK-REQUIRE-001` (要求Issueの前に要件の文書を直す) にたどれる。消した3つのskill (`removedSkills`) は、今もどの要件にもたどれない。
- 採らなかった案: 3つのskillを、Operatorのためにpluginに残す。どの要件にもたどれない手順が、Maintainerのセッションに入る。

### watchは、一覧のスクリプトを間隔を空けて動かす

skill `watch` は、スクリプト `wait-for-waiting.sh` を裏で動かす。スクリプトは、60秒ごとに `list-waiting.sh --no-tree` を動かし、前に報告していない待つIssueだけを出して終わる。セッションは、新しいIssueごとに、種類ごとのskillで、判断のための報告の形で報告する。

- 理由: Maintainerは、cuminを動かすアカウントとは別のアカウントで働くので、モニターファイルを読めない。モニターファイルは、全ての担当者の待つIssueも持つ。
- 理由: `session-start` と同じスクリプトを使うと、一覧と見張りで、待つIssueの選び方が同じになる。読み取りは `list-waiting.sh` の読み取りだけで、GitHubに何も書かない。
- 理由: 報告したIssueのファイルは、リポジトリごとに `${XDG_STATE_HOME:-~/.local/state}/cumin-maintainer/watch-seen/<owner>/<repository>` に置く。Maintainerのアカウントのファイルで、cuminの状態のディレクトリと分ける。GitHubの名前は `/` を持たないので、`a-b/c` と `a/b-c` のように `-` の位置だけが違う2つのリポジトリも、別のファイルになる。
- 理由: 報告したIssueのファイルに書けないときも、新しいIssueを出してから、終了コード3で終わる。出さずに終わると、セッションは何も報告しない。次の呼び出しは同じIssueをまた出すので、セッションはMaintainerが言うまで次のスクリプトを始めない。
- 理由: 報告したIssueのファイルに書けず、新しいIssueもないときは、終了コード4で終わる。セッションは `session-start` の一覧を1回見せ、Maintainerが言うまで次のスクリプトを始めない。待つIssueが同じでも毎回ファイルを書くので、書けないファイルは、次の読み取りで3か4になって現れる。
- 理由: 終了コード3か4のあと、Maintainerが見張りを再び頼んだら、セッションは `session-start` の一覧を1回見せ、その直後にスクリプトを始める。書けなかったファイルは古いままで、止まっている間に一覧から消えてまた待つIssueを持つことがある。次のスクリプトはそのIssueを出さないが、直前の一覧がそのIssueを見せる。
- 採らなかった案: 終了コード4のときだけ一覧を見せる。その一覧は止まったときのGitHubなので、ファイルを直してから次の見張りまでの間にまた待つIssueを、誰も報告しない。
- 採らなかった案: 待つIssueが変わったときだけファイルを書く。書けないあとで同じ一覧に戻ると、古いファイルが黙って残り、また待つIssueを報告しない。
- 理由: ファイルのパスは、`awk -v` ではなく環境変数で `awk` に渡す。`awk -v` は、バックスラッシュを変える。
- 採らなかった案: 前のファイル `watch-seen-<owner>-<repository>` も読む。2つのリポジトリが1つのファイルを使う誤りが残る。前のファイルは読まないので、更新のあとの最初の見張りは、待つIssueを全部1回出す。
- 理由: 時間の上限の初期値は、28800秒 (8時間) にする。上限は、止まったスクリプトを見せるためにある。上限が来るたびにセッションが始め直すので、上限が短いと、長いセッションで始め直しが増える。Maintainerのローカルのセッションでは、裏で動くコマンドに時間の上限がない (公式の文書「Tools reference」の「Time limit for background commands」、2026-12-06に読んだ)。
- 理由: 新しいIssueも失敗した読み取りもなく時間の上限が来たときは、セッションはスクリプトを始め直し、Maintainerに何も書かない。始め直しのたびの1行が画面を埋めると、要る報告が電話で見つけにくい。始めの「見張りが動く」の1行、失敗した読み取り、新しいIssueは、今までどおり言う。
- 費用: 失敗した読み取りは、時間の上限が来たときに言うので、最長で8時間あとになる。この費用は受け入れる。読み取りが失敗しても、スクリプトは次の間隔でまた読む。
- 採らなかった案: 時間の上限を1500秒 (25分) のままにする。長いセッションで、始め直しが25分ごとに起きる。
- 採らなかった案: 時間の上限をなくす。止まったスクリプトが見えなくなる。
- 理由: 間隔は、cuminの定期確認の間隔の初期値 (`poll.interval`) と同じ60秒にする。それより短くしても、新しく待つIssueは早く現れない。1回の読み取りは、待つIssueごとにイベントを1回読むだけである。
- 費用: 1回の読み取りは、`gh` を、3回と待つIssueの数 (N) だけ呼ぶ。待つIssueごとのイベントは、`waiting since` のためで、`watch` は使わない。60秒ごとなので、1時間に (3 + N) × 60回である。Nが10なら780回で、GitHubのREST APIの、認証した利用者の制限 (1時間に5000回。公式の文書「Rate limits for the REST API」、2026-12-03に読んだ) の中に収まる。この費用は受け入れる。イベントを読まない引数を `list-waiting.sh` に足すと、2つのスクリプトの一覧の読み方が分かれる。
- 採らなかった案: モニターファイルを読み続け、読めないときだけGitHubを読む。Maintainerのアカウントでは、いつも読めない。
- 採らなかった案: cuminの通知 (Discord) を受け取る。通知は、cuminを動かす側の設定で、セッションからは受け取れない。見張りは通知と別にする。
- 採らなかった案: セッションが、チャットで `gh` の読み取りを繰り返す。手順が長く、テストで確かめられない。
- 細部: スクリプトの引数、出力、終了コードは、ガイドの「`watch` のスクリプト」にある。

### 判断のための報告は1つのファイルに置き、4つのskillが写す

報告の形は `report.md` にある。5つの部分 (What to decide、What was checked、Concerns、Recommendation、Options)、30行までという長さ、事実と推測の分け方を持つ。skill `plan-review`、`merge-decision`、`decision-request`、`acceptance-leftovers` は、これを節「The report for a decision」に、`rules.md` と同じように写す。各skillは、自分の種類が5つの部分に何を書くかを、別の節「The report」の表に持つ。

- 理由: Maintainerは、スマホで、形を1回だけ覚えればよい。skillごとに見出しが違うと、報告ごとに読み方を変えることになる。
- 理由: `rules.md` と同じく、skillの本文だけで形が分かり、別のファイルを読む手順に頼らない。写しが `report.md` と同じことと、各skillが5つの部分の全てに何を書くかを持つことは、テスト (`plugin_test.go`) が確かめる。
- 理由: 確かめた事実には出典を付け、推測は `Guess:` で始めて「Concerns」か「Recommendation」にだけ置く。Maintainerは、確かめ直すものと、そのまま使えるものを分けられる。
- 理由: `acceptance-leftovers` は、確認のコメントに残った作業 (`Fail` の行、満たさない制約、提案された直し、要求のあとに残る作業) がない要求Issueも報告する。受け入れを待つ全ての要求Issueが、同じ形の報告を受ける。
- 採らなかった案: skillごとに自分の形を持つ。`merge-decision` の4つの見出し、`plan-review` の表、`decision-request` の3つの部分があり、Maintainerが形ごとに覚えることになった。
- 採らなかった案: 報告の形を `rules.md` に入れる。判断を準備しないskill (`session-start`、`watch`) にも、使わない形が入る。
- 採らなかった案: GitHubに記録が残る操作の前の質問 (承認の決まった質問など) も、この形にする。質問は1つの操作の許しで、報告のあとに、元の形のまま聞く。
- 細部: 5つの部分の中身は、[Maintainerのセッションにskillを入れる](../../operations/maintainer-skills.md) の「判断のための報告」にある。

### 計画の確認は、sub-issueを要求Issueと比べ、Plannerへの指示を下書きする

![skill plan-reviewは、要求Issueとsub-issueを読んで比べ、所見のあるsub-issueだけを報告に挙げる。計画を変えたほうがよいときは、Plannerへの指示を下書きする](plan-review-compare.svg)

図の元ファイル: [plan-review-compare.puml](plan-review-compare.puml)

赤い矢印が、比べることと、指示の下書きである。赤い箱が、下書きである。点線は、Maintainerが答えたあとにだけ起きることを示す。コメントとラベルは、セッションが自分のアカウントで行うので、そのアカウントが要求IssueのIssue Ownerであるときだけ、Plannerに届く。

skill `plan-review` は、sub-issueごとに、満たす決まり、riskのラベル、blocked byを確かめる。報告の「What was checked」は、計画の進め方 (分け方、順番、主な設計の選択) を1、2文で書き、所見のあるsub-issueだけを、意味と所見と出典を付けて1つずつ挙げる。Owner taskは、いつも挙げる。残りのsub-issueは、番号とPlan for approvalのコメントへのリンクを付けた1行にする。入りきらないときは、同じ種類の所見を1つにまとめ、所見を落とさない。「Concerns」は、挙げたsub-issueごとにMaintainerが決めることを1行で書き、どのsub-issueも満たさない決まりも挙げる。順番は、足りないblocked by、輪、要らないblocked byの3つを確かめる。計画そのものを変えたほうがよいときは、Plannerがする変更 (Issueやblocked byを足す) を、変更ごとに理由を付けた英語のコメントとして下書きする。下書きを先に見せ、コメントの前に聞き、要求Issueへの `cumin/status/ready` の前にもう一度聞く。Issueを消す、分ける、blocked byを消す変更は、Maintainerが手で行うものとして推奨に書く。報告の全体は、30行の制限を守る。

- 理由: 計画を変えるのはPlannerである。セッションが計画を直すと、Plannerの次の計画とずれる。Plannerは要求Issueのコメントを読むので、下書きをコメントにすれば、Maintainerは書き直さずに渡せる。
- 理由: 指示のコメントと `cumin/status/ready` は、GitHubに残る別々の操作である。1つの答えは1つの操作だけを許すという、セッションの決まりに合わせる。
- 理由: Maintainerは、報告をスマホで読む (`CWK-DECIDE-003`)。計画の全体は、すでにPlan for approvalのコメントにあり、`report.md` は、長い文章を写さずにリンクすると決めている。
- 理由: 所見は、計画の進め方を知ってから読むと意味が分かる。進め方を先に1、2文で書く。
- 理由: Plannerは、やり直しでも、あるsub-issueを残し、足りないものだけを作る (`roles/planner.md`)。消す、分ける変更をPlannerに頼んでも、計画は変わらない。
- 理由: Plannerは、Issue Ownerのコメントだけを答えとして読む。セッションのアカウントがIssue Ownerでないときは、コメントもラベルも聞かず、下書きを見せるだけにする。
- 理由: Plannerに頼むと決めたら、sub-issueの修正とラベルはしない。sub-issueのラベルは要求Issueを `cumin/status/implementing` に進め、Plannerのやり直しとぶつかる。
- 理由: 順番は、cuminがsub-issueを始める時を決める。足りないblocked byは先に始まる作業を、輪は始まらない作業を、要らないblocked byは無駄な待ちを生む。
- 採らなかった案: 全てのsub-issueを1行ずつ表に並べ、表を30行の制限に数えない。スマホで読めず、Plan for approvalのコメントの写しになる。
- 採らなかった案: 要求Issueには `cumin/status/ready` を付けない。Plannerに計画をやり直させる道がなくなる。
- 採らなかった案: セッションが、blocked byやsub-issueを自分で直す。計画の変更はPlannerが行い、Maintainerが確認する。
- 採らなかった案: 推奨だけを示し、指示の文章はMaintainerが書く。スマホで英語の指示を書くのは重い。
- 細部: 手順、所見の種類、下書きの形は、skill `plan-review` の本文にある。

### riskのラベルは、GitHubのリスクの基準と、pluginが持つ写しで確かめる

![skill plan-reviewは、まず既定のブランチの.cumin/risk-criteria.mdをGitHubから読む。GitHubがNot Foundと答えたときだけ、pluginが持つ組み込みのリスクの基準の写しを読む。写しは、cumin-worksのリポジトリのdisciplines/software-engineering/risk-criteria.mdと同じで、テストがバイトで比べる。Hostの設定ファイルとcuminのチェックアウトは読まない](plan-review-risk-criteria.svg)

図の元ファイル: [plan-review-risk-criteria.puml](plan-review-risk-criteria.puml)

赤い箱と赤い矢印が、2つの読む先と、その順番である。灰色の点線は、読まないものを示す。

skill `plan-review` は、既定のブランチの `.cumin/risk-criteria.md` (cuminが読むパス `CuminRiskCriteriaPath`) を、GitHubから読む。GitHubが「Not Found」と答えたときだけ、pluginの `skills/plan-review/risk-criteria.md` を読む。これは、cuminの組み込みのリスクの基準 `disciplines/software-engineering/risk-criteria.md` の写しである。ほかの失敗のときと、ファイルが空白だけかテキストでないときは、riskのラベルを確かめず、そう言う。Agentの実行の制限時間は確かめない。

- 理由: Maintainerは、cuminを動かすアカウントとは別のアカウントで働く。Hostの設定ファイルとcuminのチェックアウトは、Maintainerのセッションにない。リポジトリの基準はGitHubにあるので、Maintainerも読める。
- 理由: pluginは写しを持ち、テストが比べる。pluginの部品のパスは、pluginのディレクトリの中になければならない (公式の文書「Plugins reference」)。テスト (`plugin_test.go`) は、写しが元のファイルと1バイトでも違うと失敗する。同じリリースの写しは、cuminの組み込みの基準と同じになる (`CWK-PLUGIN-001`)。
- 理由: 「Not Found」だけが、リポジトリに基準がないことを示す。権限やネットワークの失敗で組み込みの基準に移ると、リポジトリの基準と違う基準でラベルを確かめてしまう。
- 理由: 空白だけのファイルは、リポジトリの設定の誤りである (`CWK-AGENT-009`)。cuminは、空白だけのファイルとテキストでないファイルを、誤りとして扱う。
- 理由: 制限時間を確かめることは、`CWK-DECIDE-004` が求めていない。制限時間はHostの設定にあり、Maintainerは読めない。
- 採らなかった案: Hostの設定ファイルと同じディレクトリの基準と、cuminのチェックアウトの組み込みの基準も読む。Maintainerのセッションにないファイルである。
- 制限: cuminは、今もHostのスコープのリスクの基準を読む ([設定](../../operations/configuration.md))。OperatorがHostにそのファイルを置くと、Plannerと `plan-review` は違う基準を使う。`plan-review` は、そのファイルを読めない。Hostのスコープをなくすことは、バックログの「[Hostのスコープのリスクの基準をなくす](../../requirements/backlog.md#hostのスコープのリスクの基準をなくす)」にある。
- 採らなかった案: 組み込みの基準を、GitHubのcumin-worksのリポジトリから読む。pluginの版と違う版の基準を読むことがあり、読む先のリポジトリをpluginに書くことになる。
- 採らなかった案: 写しを作らず、skillの本文に基準を書く。元のファイルとの比べ方が、ファイルの比べ方より複雑になる。

### テンプレートは、pluginが持つ写しを読む

skill `decision-request` は `templates/decision-request.md` と `templates/stop-note.md` を、skill `acceptance-leftovers` は `templates/implementation-issue.md` と `templates/requirement-issue.md` を、skill `requirement-issue` は `templates/requirement-issue.md` を、自分のディレクトリから `cat ${CLAUDE_SKILL_DIR}/templates/<name>.md` で読む。どれも、cumin-worksのリポジトリの `templates/` の同じ名前のファイルの写しである。テスト (`plugin_test.go`) は、skillの `templates/` の全てのファイルを元のファイルとバイトで比べ、skillが名前を挙げた `templates/<name>.md` の写しがあることを確かめる。`checkPlugin` は、cuminを動かすアカウントのコマンドとファイル (`cumin status`、`~/.config/cumin/`、`~/.local/state/cumin/`、`checkout of cumin`) を名前で挙げるpluginのファイルを報告する。テストのファイルは確かめない。

- 理由: 入れたpluginは、cuminのチェックアウトを持たない。pluginの部品のパスは、pluginのディレクトリの中になければならない (公式の文書「Plugins reference」)。リスクの基準の写しと同じ形にする。
- 理由: 写しがバイトで同じなら、同じリリースのskillは、cuminとAgentと同じテンプレートの形を読む (`CWK-PLUGIN-001`)。
- 理由: Maintainerは、cuminを動かすアカウントとは別のアカウントで働く。そのアカウントのコマンドとファイルをskillが挙げると、Maintainerのセッションで失敗する。4つの文字をテストで探せば、新しいskillも同じ誤りを持たない。
- 理由: テストのファイルは、探す文字そのものを持ち、セッションは読まない。
- 例外: テンプレートの写し (`skills/<skill>/templates/<file>`) は、元のファイルと同じく、例のIssueの番号 (`#42` など) を持つ。1つのOrganizationの事実の確かめのうち、Issueの番号だけを、写しでは確かめない。ほかの事実は、写しでも確かめる。`.` で始まるファイル (macOSの `.DS_Store` など) とディレクトリは、写しではない。
- 制約: 写しのあるテンプレートは、4つの文字を持てない。写しは元のファイルと同じでなければならず、`checkPlugin` は写しの4つの文字も報告するからである。テンプレートに4つの文字を書くときは、写しをやめるかを先に決める。`checkPlugin` は、写しの4つの文字を、元のテンプレートを直すようにという言葉で報告する。
- 採らなかった案: テンプレートを、GitHubのcumin-worksのリポジトリから読む。pluginの版と違う版を読むことがあり、読む先のリポジトリをpluginに書くことになる。
- 採らなかった案: 写しを持たず、要求の文章そのものから見出しを読む。答えの形 (`templates/decision-request.md` の「Next step」) は、要求の文章にない。
- 採らなかった案: 写しのテストを、pluginの写しの一覧 (`pluginCopies`) に1つずつ書く。テンプレートを足すたびに一覧を直すことになる。skillの `templates/` のファイルを全て比べれば、足したテンプレートも比べる。

### 要求Issueの規模は、pluginが持つ分割基準の写しで確かめる

skill `requirement-issue` は、要求Issueの分割基準を、自分のディレクトリの写し `skills/requirement-issue/requirement-issue-sizing.md` から `cat ${CLAUDE_SKILL_DIR}/requirement-issue-sizing.md` で読む。写しは、cumin-worksのリポジトリの `criteria/requirement-issue-sizing.md` と同じである。テスト (`plugin_test.go`) は、pluginの写しの一覧 (`pluginCopies`) で、写しが元のファイルと1バイトでも違うと失敗する。skillは、対象のリポジトリのcloneとGitHubからは、基準を読まない。

- 理由: 基準は入れたpluginの一部で、対象のリポジトリからは変えられない (`CWK-REQUIRE-003`)。cloneやGitHubから読むと、リポジトリが基準を変えられる。
- 理由: pluginの部品のパスは、pluginのディレクトリの中になければならない (公式の文書「Plugins reference」)。リスクの基準の写しと同じ形にする。
- 理由: 写しがバイトで同じなら、同じリリースのskillは、Plannerが従う基準と同じ基準を読む (`CWK-PLUGIN-001`)。
- 理由: 写しを `templates/` ではなくskillのディレクトリに置く。`templates/` の写しは、cumin-worksのリポジトリの `templates/` の同じ名前のファイルと比べられる。分割基準の元は `criteria/` にある。
- 採らなかった案: 基準を、GitHubのcumin-worksのリポジトリから読む。pluginの版と違う版の基準を読むことがあり、読む先のリポジトリをpluginに書くことになる。
- 採らなかった案: 写しを作らず、skillの本文に基準を書く。元のファイルとの比べ方が、ファイルの比べ方より複雑になる。

### 要求Issueは、下書き、Issue、readyのラベルの順に進める

skill `requirement-issue` は、Maintainerが会話で述べた要求から、`templates/requirement-issue.md` の6つの節を全て下書きし、中身のない節には「None」と書く。下書きの規模を確かめ、同じ中身の開いたIssueを探し、blocked by、マイルストーン、assigneeの案を用意する。下書きと案を見せ、1つの答えのあとで、`cumin/type/requirement` と、Maintainerが採った案を付けてIssueを立てる。`cumin/status/ready` は、Maintainerがそのあと中身を確かめ、別の質問に答えてから付ける。読むのは、GitHub、今のリポジトリのclone、pluginのファイルだけである。

- 理由: readyのラベルは、Plannerを始める (`CWK-REQUIRE-006`)。Issueを立てる答えと分けると、MaintainerはGitHubで立ったIssueを読んでから決められる。
- 理由: skill `session-start` の始めの質問の答えは、計画を読んだあとの `cumin/status/ready` だけを許す。新しい要求Issueは、セッションが読む計画を持たない。このため、どの前の答えも、このラベルに効かないとskillに書く。
- 理由: 6つの節を全て書き、空の節にも「None」と書くと、Plannerは書き忘れと「ない」を区別できる (`CWK-REQUIRE-002`)。
- 理由: 読む先を、GitHub、clone、pluginのファイルに限る。Maintainerは、cuminを動かすアカウントとは別のアカウントで働く。
- 採らなかった案: Issueを立てるときに、readyのラベルも一緒に付ける。Maintainerが、立ったIssueを確かめる時がなくなる。
- 理由: 規模の確かめと同じ中身の検索を、Issueを立てる前に置く。大きすぎる要求Issueは計画を1回無駄にし、同じ中身の2つ目のIssueは作業を2回にする (`CWK-REQUIRE-003`、`CWK-REQUIRE-004`)。
- 理由: blocked by、マイルストーン、assigneeは、`gh issue create` のオプション (`--blocked-by`、`--milestone`、`--assignee`) で、Issueと一緒に記録する。Maintainerは、Issueを立てる1つの質問の答えで、案を1つずつ採るか決める。Issueを立てたあとに3つの記録を足すと、質問が3つ増える。
- 細部: 手順、下書きの表、規模の確かめ方、案の表、コマンドは、skill `requirement-issue` の本文にある。

### 要件の文書は、要求Issueの下書きの前に、Pull Requestで直す

skill `requirement-issue` は、リポジトリの指示と文書の目次から要件の文書を探す。要求が要件を変えるときは、Issueの下書きの前に、cloneに変更がないことを確かめ、更新した既定のブランチからブランチを作ってから、変更を書く。変更をMaintainerに見せ、中身に同意を得てからコミットする。1つの話題を1つのPull Requestにする。`git fetch origin`、ブランチ、コミット、push、Pull Requestは、1つずつ聞く。要求Issueは、Pull Requestごとのリンクと、変わった要件のIDを持つ。`cumin/status/ready` は、全てのPull Requestがmergeされたと読んでから聞く。要件の文書がないときと、要求が要件を変えないときは、そう言って下書きに進む。

- 理由: 要件の文書は、Plannerにとっての正である。文書が先に変わらなければ、要求Issueは文書にない作業を頼む (`CWK-REQUIRE-001`)。
- 理由: Issueが、Pull Requestへのリンクと変わった要件のIDを持てば、Plannerは読む要件を探さずに済む (`CWK-REQUIRE-002`)。
- 理由: Plannerは、既定のブランチの要件の文書を読む。mergeの前にreadyを付けると、Plannerは古い要件で計画する。このため、開いている間は、Issueがmergeを待つと言い、何も聞かない (`CWK-REQUIRE-006`)。
- 理由: 変更を書く前に、cloneと既定のブランチを確かめる。書いたあとに確かめると、Maintainerは違う元の文章に同意する。
- 理由: 1つの話題が1つのPull Requestなので、要求Issueは2つ以上を持てる。1つだけを読むと、残りが開いたままreadyを付ける。
- 理由: 要件の文書の書き方と、コミットとPull Requestの書き方は、リポジトリの決まりに従う。skillは、文書を探す場所だけを決め、書き方を決めない。
- 採らなかった案: Issueを立てる前に、Pull Requestのmergeを待つ。Maintainerは、Issueの下書きを、mergeの前に進められる。
- 細部: 手順とコマンドは、skill `requirement-issue` の本文の「The requirement documents」と「The ready label」にある。本文の節は、手順を番号でなく文で指す。新しい手順が番号をずらしても、指す先が変わらない。テストが番号の参照を見つける。
