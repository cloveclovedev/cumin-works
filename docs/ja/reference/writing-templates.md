# GitHubに残す文章のテンプレート

MaintainerとAgentがGitHubに残す文章の型を定める。テンプレートそのものは英語で、リポジトリの直下の`templates/`にある。この文書は、それぞれの狙いと、決めた理由を説明する。

GitHubに残す文章は、平易な英語で書く。読み手は、英語を母語としないMaintainerと、他のAgentである。

## テンプレートの一覧

| テンプレート | 書く人 | 読む人 | 使う場面 |
|---|---|---|---|
| [writing-rules.md](../../../templates/writing-rules.md) | 全てのAgent | — | 平易な英語の決まり。全ての文章に当てはまる |
| [requirement-issue.md](../../../templates/requirement-issue.md) | Maintainer | Planner | 要求Issueを書く |
| [implementation-issue.md](../../../templates/implementation-issue.md) | Planner | Implementer、Reviewer | 実装Issueを作る |
| [plan-summary.md](../../../templates/plan-summary.md) | Planner | Maintainer | 要求Issueに、分割の全体像をコメントする |
| [acceptance-check.md](../../../templates/acceptance-check.md) | Planner | Maintainer | sub-issueが全て閉じたあとに、要求が満たされているかを確かめた結果を、要求Issueにコメントする |
| [pull-request.md](../../../templates/pull-request.md) | Implementer | Reviewer、Maintainer | Pull Requestの説明を書く |
| [review.md](../../../templates/review.md) | Reviewer | Implementer、Maintainer | レビューの指摘と、レビューのまとめを書く |
| [review-reply.md](../../../templates/review-reply.md) | Implementer | Reviewer、Maintainer | レビューの指摘に返答する |
| [decision-request.md](../../../templates/decision-request.md) | 全てのAgent | Maintainer | Maintainerに判断を求める。`blocked`のときと、ラウンドの上限で指摘が残ったとき |
| [follow-up-note.md](../../../templates/follow-up-note.md) | cumin（Agentではない）| Maintainer | mergeのあとに、残った作業をフォローアップノートとして要求Issueに転記する |

`decision-request.md`、`stop-note.md`、`implementation-issue.md`、`requirement-issue.md` は、Maintainerのpluginの `plugins/cumin-maintainer/skills/*/templates/` に写しがある。この4つを変えるPull Requestは、写しも同じに変える。写しが違うと、`plugins/cumin-maintainer` のテストが失敗する ([Maintainerのpluginの設計](../designs/maintainer-plugin/index.md))。

## どのテンプレートにも共通の決まり

- 見出しは、テンプレートの通りに書く。見出しは、AgentとcuminとMaintainerの間の約束である。
- 書くことがない節は、消さずに「None」と書く
- 1つの実装Issueが、1つのPull Requestになる
- 太字は使わない

## テンプレートごとの狙い

### 要求Issue

- Maintainerが書くのは「何が欲しいか」と「なぜか」である。作り方は、制約でない限り書かない。大きなOSSの機能要望のテンプレートも、人が書く欄はこの2つに絞っている。
- 要求は、正しいか正しくないかを確かめられる決まりとして、1行に1つ書く
- 1つの要求Issueの大きさは、[要求Issueの分割基準](requirement-sizing.md)に従う
- 決めていないことは「Open questions」に書く。Plannerは、分割が変わるような未決事項に当たったら、推測せずに`blocked`を返す。
- 目的の1文には、「When（状況）、I want（したいこと）、so I can（得たい結果）」の型を使ってもよい。利用者の人物像を決めなくても書ける。

### 実装Issue

- 本文だけで作業できるようにする。Implementerは、本文、リンクされた文書、リポジトリから作業する。あとから付いたコメントには頼らない。
- 背景、範囲、完了条件、関連する文書の4つの節に、2つの節を足した。「Pointers」（変更するファイルと、手本にする既存のコード）と、「How to verify」（確かめるためのコマンド）である。GitHub Copilot、Claude Code、Codexの公式の手引きが、そろってこの2つを求めている。
- 依存関係は、本文ではなく、GitHubのblocked byの関係で記録する。同じことを2か所に書かない。

### 分割の全体像

- Maintainerが、実装Issueを1つずつ開かなくても、分割の全体をつかめるようにする
- 「Requirement coverage」で、要求の1つ1つが、どの実装Issueで満たされるかを示す。抜けがあれば、ここで見つかる。
- 「Assumptions」に、要求に書かれていなかったのでPlannerが決めたことを書く。Maintainerは、作業が始まる前に直せる。
- 承認の方法は、返信ではなく、実装Issueに`cumin/status/ready`を付けることである

### 受け入れの確認

- Maintainerが、自分で確かめ直さなくても、受け入れるかどうかを決められるようにする
- 要求IssueのRequirementsとConstraintsの1項目を、表の1行にする。要求と結果が、1対1で対応する。行の先頭には、`R<n>`か`C<n>`のIDと、行が書いている要件のIDを書かせる。残課題の仕分けと差し戻しで、同じIDで項目を示せる。
- 証拠の欄に、実行したコマンドと結果を書かせる。確かめ方の間違いで、不具合があるように見えることがある。証拠があれば、Maintainerが切り分けられる。
- Failがあっても、Plannerはコードを直さない。残課題（Failの行とフォローアップノートの項目）を、「Fix in this requirement」、「Needs a decision」、「No action」の3つの節に、IDと1行の理由を付けて分ける。Maintainerが手で仕分けなくて済む。
- 「Fix in this requirement」には、Plannerがコメントの前に作った修正の実装Issueの番号を書かせる。「Needs a decision」には、勧める行き先（新しい要求Issueか、バックログ）を一言で書かせる。書くのはMaintainerである。
- 「To accept」に、受け入れのときに「Needs a decision」の項目を書き写すことと、差し戻しの実装Issueに`Remaining item: <ID>`の行を書くことを書く。
- 見出しの`## Acceptance check`は、cuminが確認の済んだことを判定するのに使う

### Pull Requestの説明

- 題はConventional Commitsの形にし、命令形で書く
- 「How it was checked」は、変えたものごとに「何を、どう確かめ、結果はどうか」の表にする。コマンドの出力は畳んで添える。「テストは通った」と書くだけにしない。
- 「Documentation」は、文書を直したか、直す必要がないかを、必ず書かせる
- Pull Requestから要件へたどれるように、実装Issueが要件のIDを挙げているときは、`Closes`の下の「Requirements:」の行にそのIDを書かせる。
- 処理の流れ、状態、構造のどれかが変わるときは、「What」に、左に変更前、右に変更後を並べた図を1枚貼らせる。変わるところには色を付ける。どれも変わらないときは、図の代わりに、図がない理由を1行書かせる。
- 「Design」には、使える方法が2つ以上あった選択を、1つにつき1項目で全て書かせる。項目の末尾には、誰が決めたか（実装Issue、このPull Request、レビュー）を書く。実装Issueが決めた選択には選んだ方法だけを、ほかの選択には方法と選んだ方法と理由を書く。レビューで変わった選択には、前の選択も書く。図のほうが分かりやすい選択は、方法を並べて選んだほうに色を付けた図を、1枚まで貼らせる。Maintainerは、この節で各選択がプロジェクトの方針に沿うかを確かめる。
- 「Follow-up」は、1項目を1つの箇条書きにする。cuminは、`- `で始まる行から次の`- `で始まる行の前までを、1項目として読む。見出しと`---`の行は、中に書かない。`## `で始まる行と`---`だけの行で、cuminが読むのをやめるためである。

### レビュー

- 指摘の形式はConventional Commentsに従う。行へのコメントの全てに、ラベルを1つと、`(blocking)`か`(non-blocking)`のどちらかを必ず付ける。
- 修正が必要な指摘`(blocking)`が残っておらず、提案`(non-blocking)`のすべてにImplementerの返答があるときだけ`APPROVE`にし、それ以外は`REQUEST_CHANGES`にする。前のラウンドの指摘も含める。
- Pull Requestの前から既定のブランチにあり、変更が新しく行き着くことも悪くすることもない問題は、まとめの`### Pre-existing problems`に書き、行へのコメントにしない。`APPROVE`を止めず、返答も要らない。
- `(blocking)`にしてよい理由を、9つに限った。Reviewerの要件の「修正が必要な指摘にしてよいもの」と同じである。どれにも当たらないが、直したほうがよいもの（重複や不要なコード、分かりにくい名前や構成、性能や使い勝手の改善など）は、提案にする。同じ種類の誤りは、1つの指摘にまとめる。2ラウンド目から新しく指摘してよいのは、直し方の誤り、納得できない返答、前回のレビューからの差分の中の動作の誤りとセキュリティの問題だけである。こうしないと、ラウンドを重ねても指摘がなくならない。
- 指摘には、必ず「Why」を書く。理由のない指摘は、Implementerが直しようがない。
- 指摘は、書いた人ではなく、コードについて書く

### レビューの指摘への返答

- 修正が必要な指摘と提案のすべてに返答する。Reviewerの`(non-blocking)`の指摘は、ラベルを問わず、すべて提案である。元からある問題には返答しない。
- 修正が必要な指摘への返答は、`Fixed`、`Not changed`、`Deferred`、`Answer`のどれかで始める
- 指摘の修正（`review fix`）では、Reviewerの前のレビューの提案も含めて、返答のまだない提案のすべてに返答する。次のレビューは、前の提案を繰り返さないためである。
- 提案への返答は、`Fixed`（このPull Requestで直した）、`Deferred`（判断が必要で、変えない）、`Not changed`（対応せず、変えない）のどれかで始め、1行の理由を付ける
- 同意しないときは、事実（テストの結果、文書、相手の案の具体的な問題）を示してから、質問を1つする
- 同じ反論を繰り返さない。ラウンドの上限で決着しなければ、Maintainerが決める。
- コメントのスレッドを解決済みにする操作は、v0.1ではどのAgentも行わない。cuminは、レビューの結果だけで判定する。

### Maintainerに判断を求める

- 1行目に、決めてほしいことを書く。Maintainerが、残りを読まなくても問いが分かるようにする。
- 「Not decided」に、何が決まっていないのか、それをどこに書くべきかを書く。ラウンドの上限で指摘が残るのは、多くの場合、要求の側に決まっていないことがあるためである。
- 選択肢を2つか3つ、良い点と悪い点を付けて示し、1つを勧める
- 続け方も書く。Maintainerは、コメントで答えるかIssueを直してから、止めたIssue（起動の依頼の「扱うIssue」。要求Issueのことも、実装Issueのこともある）に`cumin/status/ready`を付ける。文章は、roleの名前やIssueの種類を決め打ちせず、「止めたIssue」と書く。
- Agentが`blocked`を返すときは、この形式の文章を`blocked_reason`に入れる。cuminが、それをIssueのコメントとして投稿する。

### フォローアップノート

- Implementerが`Follow-up`に書いた範囲の外の作業、対応されなかった`(non-blocking)`の指摘、Reviewerがレビューの本文に書いた元からある問題は、mergeされるとPull Requestの中に埋もれる。cuminがこれを、フォローアップノートとして要求Issueに転記する。
- cuminはAIの判断を使わない。機械的に拾えるのは、指摘に必ず`(blocking)`か`(non-blocking)`が付き、返答が`Fixed`などの決まった言葉で始まり、元からある問題は決まった見出しの下に1行ずつ書かれるからである。テンプレートの形式は、このためにも守らせる。
- フォローアップノートは記録であり、Issueにはしない。Maintainerがやりたいものを新しい要求Issueに書けば、通常のフローで実装Issueになる。

## 長さと図

Maintainerは、GitHubに残る文章の多くを、スマートフォンで、1回だけ読む。読む時間を減らすために、[writing-rules.md](../../../templates/writing-rules.md)の11〜14で、次を決めている。

- 長さの上限。実装Issueは40行、Pull Requestの説明は40行、Maintainerに判断を求める文章は20行、分割の全体像と受け入れの確認は表と15行、Maintainerへのその他のコメントは15行。コマンドの出力や長い一覧は、畳める`<details>`に入れる。
- 文書の行や規則の番号、状態の名前を単独で書かない。遷移は、[Issueのラベルと状態遷移](../workflow/issue-states.md)の表の名前で書く（「request the review」）。状態の名前には、「`checking`（checkを待つ）」のように、5語以内の意味を毎回添える。
- 流れや状態は、文章より先に図で示す。図は、リポジトリが持つSVGを、コミットを指定した画像として貼る。Issueのために描いた図（ブランチ`cumin/diagrams`の`issue-<番号>/<名前>.svg`。対象に色を付ける）か、設計文書のSVGである。画像のラベルは全て英語にする。色を付けた箱か矢印を、1文で名指しする。文字の図は、箱が1列に並ぶ4個までの流れにだけ使う。分岐や状態は必ずSVGにする。Mermaidは、GitHubのアプリで描画されないので使わない。文章は、図に書けないことだけを書く。
- 位置づけ（製品のどの部分を変えるか）は、Plannerが実装Issueの「Where this fits」で決める。粒度は、読み手が図の1か所を指せること。Plannerは、実装Issueごとに設計文書の図から描いた図を`cumin/diagrams`に置き、その画像を貼る。Pull Requestは同じ見出し「Where this fits」にそれをそのまま写し、実装で変わったときだけ書き直す。書き直すときは、Implementerが直した図を`cumin/diagrams`の`issue-<実装Issueの番号>/`に新しいファイルとして足す。Pull Requestのブランチには置かない。Pull Requestが設計文書の図を変えたときは、そのブランチのコミットの設計文書のSVGを貼る。図がない部分は、実装Issueの完了条件に「設計文書にこの部分の図を足す」と書く。
- 最初の2行に要点を書く。IssueやテンプレートやIssueに書いてあることを繰り返さず、リンクする。

Pull Requestの説明は、「Where this fits」（実装Issueと同じ位置づけ）のあとの「What」に、設計メモの差分が与えるのと同じ情報を書く。前はどう動いていて、このPull Requestで何をどういう方針で変えるか（変更前と変更後の図、BeforeとAfter）。Maintainerは、それと「Design」と「How it was checked」の表を読めば、方針の正しさを判断できる。「How it was checked」は、変えたものごとに、何を、どう確かめ、結果がどうだったかを1行の表にする。テストの一覧やコマンドの出力は、畳んで添える。

## 平易な英語の決まり

[writing-rules.md](../../../templates/writing-rules.md)の10項目。文の長さの上限（指示は20語、説明は25語）は、Simplified Technical Englishという規格の数字である。他の項目は、Google、Microsoft、米国政府の、英語を母語としない読み手に向けた文章の手引きに共通している。

## 置き場所

| テンプレート | 置き場所 |
|---|---|
| 要求Issue | 対象のリポジトリの`.github/ISSUE_TEMPLATE/`に置くと、MaintainerがGitHubの画面でIssueを作るときに使える |
| Pull Requestの説明 | 対象のリポジトリの`.github/pull_request_template.md`に置いてもよい。ただし、AgentがAPIでPull Requestを作るときには使われない（実測52）ので、cuminがskillとして渡す |
| それ以外 | cuminが、依頼のたびに、roleとしての指示と一緒にskillとして渡す。テンプレートごとに1つのskillにし、Agentはその文章を書く直前にskillを読む。skillはroleごとのディレクトリに置き、そのroleが書く文章のものだけを渡す。roleが書かない文章のskillを見せると、そのroleがしてはいけない行動を誘うためである。平易な英語の決まりだけは、全ての文章に当てはまるので、指示の本文に入れる |

GitHubのIssueのテンプレートと入力フォームは、画面でIssueを作るときだけ働く。AgentがAPIでIssueを作るときには働かないので、Agentは自分で見出しを書く。

## 出典

調査は2026-09-19に行った。引用は、ページを要約する取得ツールを通して確かめたものが多い。文言をそのまま使うときは、原文を確かめ直すこと。

| 出典 | 使った箇所 |
|---|---|
| Conventional Comments https://conventionalcomments.org/ | 指摘のラベルと、`(blocking)` `(non-blocking)` |
| Google Engineering Practices（レビューする側）https://google.github.io/eng-practices/review/reviewer/comments.html、https://google.github.io/eng-practices/review/reviewer/standard.html | 理由を書く。コードについて書く。完璧でなくても、良くなっていれば承認する。決着しないときは上に回す |
| Google Engineering Practices（書く側）https://google.github.io/eng-practices/review/developer/cl-descriptions.html、https://google.github.io/eng-practices/review/developer/handling-comments.html | 説明の1行目は命令形。同意しないときの書き方 |
| GitHub Copilot coding agent https://docs.github.com/en/copilot/tutorials/coding-agent/get-the-best-results | 実装Issueに要るもの（問題の説明、完了条件、変更するファイル）|
| Claude Code best practices https://code.claude.com/docs/en/best-practices | 実行できる確認手段を渡す。範囲の外を明記する。証拠を示させる。Reviewerには、正しさと要件に関わる点だけを指摘させる |
| OpenAI Codex prompting https://learn.chatgpt.com/docs/prompting | 確かめ方を書く |
| Kubernetesのテンプレートhttps://github.com/kubernetes/kubernetes/tree/master/.github | 人が書く欄は「何を」と「なぜ」に絞る。レビューする人への注記 |
| Cucumber（Example Mapping、Gherkin）https://cucumber.io/docs/bdd/example-mapping/ | 決まりの一覧として完了条件を書く。未決事項を別に書き出す |
| SBAR https://www.ihi.org/library/tools/sbar-tool-situation-background-assessment-recommendation、MADR https://adr.github.io/madr/ | 判断を求める文章の順序。選択肢と得失 |
| Google developer documentation style guide https://developers.google.com/style/translation、Microsoft Style Guide https://learn.microsoft.com/en-us/style-guide/global-communications/writing-tips、digital.gov https://digital.gov/guides/plain-language/writing、ASD-STE100 https://www.asd-ste100.org/ | 平易な英語の決まり |
| GitHub Docs（テンプレート、レビュー、Issueを閉じる言葉）https://docs.github.com/en/communities/using-templates-to-encourage-useful-issues-and-pull-requests/about-issue-and-pull-request-templates、https://docs.github.com/en/rest/pulls/reviews | テンプレートの置き場所。レビューの結果の種類。`REQUEST_CHANGES`には本文が要る |

出典に基づかず、この文書で決めたこと:

- 指摘の「Why」「Fix」という項目名と、ラウンド数の表示
- 返答の4つの書き出しと、直したコミットを書く決まり
- 判断を求める文章の「Not decided」「To continue」「Until then」の行
- 分割の全体像の「Requirement coverage」と、承認の方法
