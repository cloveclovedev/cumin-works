# 受け入れ確認の設計

要求Issueの実装Issueがすべて閉じてから、`cumin/status/accepting`を出るまでの設計を決める。Plannerが残課題をどう仕分け、cuminがどの事実から出口を選ぶかを書く。

## 要件

- [受け入れ](../../requirements/accept/index.md)
  - `CWK-ACCEPT-001` 受け入れ確認を始める
  - `CWK-ACCEPT-002` 受け入れ確認の完了を判断する
  - `CWK-ACCEPT-003` 受け入れを求める
  - `CWK-ACCEPT-004` 修正の実装Issueの確認を求める
  - `CWK-ACCEPT-005` 受け入れ確認をやり直す
  - `CWK-ACCEPT-006` 受け入れ確認を止める
  - `CWK-ACCEPT-007` 受け入れ
  - `CWK-ACCEPT-008` 差し戻し
  - `CWK-ACCEPT-009` 受け入れ確認のコメント
  - `CWK-ACCEPT-010` Plannerが読むもの
  - `CWK-ACCEPT-011` 残課題を仕分ける
  - `CWK-ACCEPT-012` 修正の実装Issue
  - `CWK-ACCEPT-013` 修正の実装Issueは1回だけ作る
  - `CWK-ACCEPT-014` 判断が必要な残課題
  - `CWK-ACCEPT-015` 直さない
  - `CWK-ACCEPT-016` やり直しで二重に作らない

## 全体像

[ソースコード全体構成](../../architecture/overview.md)の`internal/workflow`（受け入れ確認を依頼し、`cumin/status/accepting`の出口を決める）と`internal/platform/github`（要求Issueのコメントを読む）にあたる。仕分けと修正の実装Issueは、Plannerのroleの指示（`roles/planner.md`）、disciplineの指示（`disciplines/software-engineering/planner.md`）、テンプレート（`templates/acceptance-check.md`）にある。

![受け入れ確認のまわりの要求Issueの状態](accepting-states.svg)

図の元ファイル: [accepting-states.puml](accepting-states.puml)

赤い状態が`cumin/status/accepting`で、赤い矢印がその4つの出口である。出口の条件は、Plannerの実行が終わっていることを前提にする。

## 決めたこと

- 採らなかった案: cuminが受け入れ確認のコメントの組を読んで、次の状態を決める。cuminがAgentの書いた見出し以外の文を読むことになり、要求Issue #987 の制約に反する。

### 残課題の3つの組と、その順

Plannerは、残課題ごとに3つの問いを決まった順に問い、最初に当てはまった組に入れる。順は「対応しない」、「判断が必要」、「この要求で直す」である。

- 理由: 範囲を広げる誤りを防ぐ。範囲を変える項目を「この要求で直す」に入れると、Maintainerの見ないまま、要らない実装Issueができる。
- 理由: 迷ったら「判断が必要」に入れる。Maintainerが1つ選べば済む。
- 受け入れた限界: 問いの当てはめは、Plannerの判断である。cuminは確かめない。誤った組は、Maintainerが修正の実装Issueの確認か、受け入れのときに直す。
- 採らなかった案: `Fail`の行だけを直す組に入れる。多くの残課題は範囲の中の小さな不具合で、Maintainerが手で仕分けることが残る。

### 修正の実装Issueは最初の受け入れ確認だけで作る

Plannerは、最後の実装Issueが閉じる前に`cumin-planner`が書いた受け入れ確認のコメントを探す。あれば2回目以降の確認とし、直す組の残課題も「判断が必要」に入れる。

- 理由: 受け入れ確認と修正が止まらずに往復しない。
- 理由: 使う事実（コメントの作成者、作成の時刻、実装Issueの`closedAt`）は、cuminも読んでいる。新しい印を持たないので、Hostの状態ファイルを失っても結果は変わらない。
- 理由: 同じ確認のやり直しは、最初の確認と同じ扱いになる。前の実行のコメントは、最後の実装Issueが閉じたあとに書かれているためである。
- 受け入れた限界: 最初の確認が何も作らなかったときも、2回目からは作れない。差し戻しのあとの確認も2回目以降になる。どちらも、Maintainerが「判断が必要」から選んで実装Issueを足せる。
- 採らなかった案: 修正の実装Issueにラベルか題の印を付けて数える。新しいラベルが要り、Maintainerが手で作った実装Issueとの区別も要る。
- 採らなかった案: Hostの状態ファイルに「作った」を持つ。失うと、修正の実装Issueがもう一度作られる。

### 修正の実装Issueの本文の`Remaining item: <ID>`の行

修正の実装Issueは、本文の「Context」の下に`Remaining item: <ID>`の1行を持つ。`<ID>`は、受け入れ確認のコメントの残課題のID（`R<n>`、`C<n>`、フォローアップノートの項目の`F<Pull Requestの番号>-<連番>`）である。行が要件のIDも書いていても、この行には書かない。

- 理由: やり直しのPlannerは、新しいセッションで始まることがあり、同じ残課題を違う題で書きうる。決まった形の1行なら、同じIDの実装Issueを探して、足りない分だけを作れる。
- 理由: IDの形を1つに決める。最初の実行が要件のIDを、やり直しが`R<n>`を書くと、同じ残課題の実装Issueを見つけられず、二重に作る。
- 理由: Assigneeが差し戻しで足す実装Issueも、同じ行で残課題を示せる。
- 採らなかった案: 元の指摘のコメントや`Fail`の行へのリンクを、出どころの印にする。リンクの形が1つに決まらず、同じものかどうかの比べ方が要る。

### `cumin/status/accepting`の4つの出口

出口は、純粋関数`AcceptanceEnd`が、要求Issueの事実と「Plannerが動いているか」から決める。定期確認も、Plannerの実行の終わりも、同じ関数で決める。

- 理由: 確認の途中でcuminが再起動しても、次の定期確認が同じ結果を出す。実行のあとの手順を何も持っておかない。
- 理由: リスクのラベルを見るのは、開いている実装Issueだけである。開いている実装Issueがなければ「ask for the acceptance」だけが、あれば残りの3つのどれか1つだけが成り立つ。差し戻しで足され、ラベルの誤ったまま閉じた実装Issueは、受け入れを止めない。
- 理由: 修正の実装Issueを「ask for the plan review」に回し、計画の実装Issueと同じ確認を通す。`cumin/status/ready`は、Maintainerがリスクと範囲を見てから付ける。Plannerは付けない。
- 理由: 「ask for the plan review」は、分割のあとと同じ動作（`ReviewPlan`）で、同じラベルの付け替えを使う。Maintainerから見て、修正の実装Issueの確認と計画の確認は同じ操作である。通知の理由だけは、分割ではなく修正の実装Issueの確認と書く（`FixIssuesReviewReason`）。分割の全体像のコメントはないためである。
- 理由: やり直しのあとに止めるときは、成り立った事実を理由に書く。確認のコメントがなければ、コメントがないこと（`NoAcceptanceCheckReason`）を書く。コメントがあれば、リスクのラベルが1つだけでない開いている実装Issueのうち、番号の一番小さいものを書く（`FixIssueReason`）。Maintainerが、直すIssueをすぐ見つけられる。
- 理由: やり直しは、`cumin/status/accepting`の間に1回だけである。回数はHostの状態ファイルに持ち、実行が始まる直前に数える。始まらなかった依頼は、回数を使わない。
- 理由: やり直しは、最初の実行のセッションが状態ファイルにあれば、その続きから始める。要求Issueが`cumin/status/accepting`に入るときと出るときに、状態ファイルのその要求Issueの分を消す。
- 理由: 「ask for the acceptance」は、ラベルを替えるだけで、Agentを起動しない。そのため判定の一番先に決め、同時に進めるIssueの数の空きを使わない。
- 理由: Plannerの質問で止めるときは、cuminはコメントを書かず、ラベルを`cumin/status/awaiting-decision`に替えて通知するだけである。理由は、Plannerの質問のコメントにある。
- 理由: 「stop the acceptance check」はラベルを先に替える。替えられなければ、コメントも通知も出さず、状態ファイルの回数も消さない。次の定期確認が、依頼せずに同じ停止を決め直す。
- 理由: 実行の終わりは、`done`でも異常終了でも、要求Issueを読み直して`AcceptanceEnd`で決める。`blocked`だけは読まずに「stop the acceptance check」にし、cuminが`blocked_reason`をコメントに書く。
- 理由: ラベルかコメントの時刻を読めなかったときは、決めない。次の定期確認が決める。止まる途中のcuminは、依頼し直さず、ラベルも替えない。
- 受け入れた限界: 状態ファイルを失うと回数は0に戻り、もう1回だけ余分に依頼する。Plannerは同じ回のコメントを書き直すので、コメントは増えない。
- 受け入れた限界: 要求Issueが`cumin/status/implementing`のままで受け入れ確認のコメントが既にあるとき（ラベルを移す前のcuminが依頼した確認）は、cuminは何もしない。`AcceptanceEnd`は`cumin/status/accepting`だけを見て、「request the acceptance check」はコメントがあると成り立たない。要求Issueは、Maintainerが動かすまで`cumin/status/implementing`のまま残る。
- 受け入れた限界: 修正が小さくても、Maintainerの操作が1回要る。

### `cumin/status/ready`の付いた要求Issueは確認しない

要求Issueに`cumin/status/ready`が付いている間は、実装Issueがすべて閉じていても「request the acceptance check」を依頼しない。`cumin/status/implementing`と`cumin/status/awaiting-plan-review`からも、計画が完了した`cumin/status/planning`からも同じである。

- 理由: `cumin/status/ready`は、Assigneeが答えを書き、Plannerに要求Issueを読み直させる印である（`CWK-ACCEPT-006`）。受け入れ確認を先に始めると、答えを読まずに確認し、状態ラベルが`cumin/status/planning`の依頼と競う。
- 理由: 「request the split」が`cumin/status/ready`で始まるので、同じ要求Issueに2つの依頼が同時に成り立たない。
- 理由: 判定は、ラベルの並びの順によらない。状態ラベルは並びの最初のものを読むので、`cumin/status/ready`を状態ラベルとは別に探す（`everySubIssueClosed`、`SplitEnd`）。
- 理由: 計画が完了し、実装Issueがすべて閉じていて、`cumin/status/ready`があれば、`SplitEnd`は何も返さない。「request the split」がやり直しの分割を始める。
- 受け入れた限界: この要求Issueにblocked byの開いているIssueがあると、cuminは待つが、「tell that cumin waits」は通知しない。`MovesWithoutMaintainer`は`cumin/status/planning`のIssueを数えるためである。blocked byのIssueが閉じると、「request the split」が始まる。

### 受け入れ確認の依頼

「request the acceptance check」は、要求Issueのラベルを`cumin/status/accepting`に替えてから、新しいセッションでPlannerに依頼する。替えられなければ依頼せず、次の定期確認でやり直す。

- 理由: cuminは、状態ラベルを替えてから依頼する。同じ作業を2回依頼しない。
- 理由: 作業場所は、依頼のたびに前のworktreeを消して、既定のブランチの先頭から作り直す。受け入れ確認は、mergeされた全ての実装Issueを含むmainを読む必要があり、分割のときのworktreeは古い。Plannerは何も書かないので、消して失うものはない。
- 理由: `cumin/status/accepting`の要求Issueは、Plannerが動いていなくても、同時に進めるIssueの数に数える。やり直しが、空きを待たずに始まる。分割の確認を通って実装Issueがすべて閉じていたときも、同じ理由で空きを待たない。
- 理由: 最初の依頼は、「request the split」と「request the implementation」と同じ空きを、同じ順番（要求Issueの優先度のラベル、Issueの番号）で分け合う。
- 理由: 依頼の前に、Issue Ownerのログイン名を読む。読めなければ依頼せず、次の定期確認でやり直す。
- 理由: 依頼文には、依頼の種類、リポジトリ、要求Issueの番号、作業場所と短い指示だけを入れる。skillの名前や、GitHubに残すものは、roleの指示にある。
- 理由: 短い指示は、確かめること、仕分けること、修正の実装Issueを作ること、コメントすることを、この順に挙げる。「実装Issueがすべて閉じている」とは書かない。「request the acceptance check again」も同じ依頼文を送り、そのときは修正の実装Issueが開いていることがあるためである。

### 受け入れ確認のコメントの読み取り

コメントは、受け入れ確認の判断が成り立ちうる要求Issueのときだけ、定期確認とは別の問い合わせで読む。新しいほうから50件ずつ、最後の実装Issueが閉じた時刻に届くまで遡って読む。

- 理由: 定期確認の問い合わせのコストを保つ。成り立ちうるのは、`cumin/status/accepting`のときと、実装Issueが1つ以上あってすべて閉じているときである（`NeedsComments`）。
- 理由: 決まった件数だけを読むと、確認のあとにコメントが多く付いたとき、確認のコメントが読む範囲から外れる。Plannerは同じ回のコメントを書き直すだけで、作成の時刻は変わらないので、cuminが依頼を繰り返してしまう。
- 理由: 同じ読み取りから、Plannerの質問のコメント（1行目が`## Decision needed`）の時刻も取る。質問として数えるのは、PlannerのAppか`cumin-core`のAppが書いたものである。Plannerの`blocked_reason`は、`cumin-core`がコメントに書くためである。
- 理由: 読めなかったときは、ログに出して、その要求Issueでは判断しない。次の定期確認で読み直す。
- 理由: 「request the acceptance check」は、閉じた実装Issueのフォローアップノートを書き終えるまで待つ。書き終えたとは、閉じた実装Issueのそれぞれに、ノートがあるか、mergeされずに閉じたことである。定期確認は、これを要求Issueごとに`FollowUpsDone`に残す。最後の実装Issueが閉じた回は、同じ定期確認の中でノートを書いてから依頼する。「ask for the acceptance」は待たない。確認のコメントは依頼のあとにしか書かれないためである。
- 実測: 1ページで届き、コストは1ポイントだった（2026-09-30にcumin-worksで実測）。
