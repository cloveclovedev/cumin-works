# Maintainerのpluginの設計

plugin `cumin-maintainer` のskill `session-start` が、判断を待つIssueをどこから読み、どの形で示すかを決める。判断の4つのskillが、判断のための報告をどの形で書くかと、skill `plan-review` が計画を要求Issueとどう比べるかも決める。pluginの入れ方と権限のルールは、[Maintainerのセッションにskillを入れる](../../guides/maintainer-skills.md) にある。

## 要件

- [判断](../../requirements/decide/index.md)
  - `CWK-DECIDE-001` 判断を待つIssueをツリー形式で示す
  - `CWK-DECIDE-003` 判断のための報告に書くこと
  - `CWK-DECIDE-004` 計画結果の確認で確かめること

## 全体像

[ソースコード全体構成](../../architecture/overview.md) の `plugins/cumin-maintainer` にあたる。cuminのバイナリには入らない。

![skill session-startは、スクリプトlist-waiting.shを1回動かし、GitHubだけを読む。cuminを動かすアカウントのモニターファイルは読まない](maintainer-plugin-packages.svg)

図の元ファイル: [maintainer-plugin-packages.puml](maintainer-plugin-packages.puml)

赤い矢印が、待つ決定の読み取りである。セッションは、Maintainerのアカウントで動く。灰色の点線は、読まないものを示す。

## 決めたこと

### 一覧はGitHubだけを読む

skill `session-start` は、スクリプト `list-waiting.sh` を1回動かして、待つ決定の木を示す。スクリプトは、セッションを起動したディレクトリのリポジトリを、GitHubから読むだけである。セッションの始めと、Maintainerが頼んだときに、同じ木を示す。頼まれたときは、木だけを示し、引き継ぎのメモと始めの質問を繰り返さない。

- 理由: Maintainerは、cuminを動かすアカウントとは別のアカウントで働く。`cumin status` とモニターファイルは、cuminを動かすアカウントのものなので、Maintainerのセッションでは読めない。
- 理由: 待つIssueとその木は、ラベル、Assignee、sub-issue、Pull RequestとしてGitHubにある。cuminがローカルに持つものを読まなくても、同じ一覧になる。
- 理由: 選び方、木の作り方、待っている時間の元 (状態のラベルの最新の `labeled` のイベント) をスクリプトに置くと、テストで確かめられ、セッションごとに読み方が変わらない。
- 理由: 木の各項目の短い意味、状態、待っている時間は、セッションがスクリプトの出力と `date -u` から作る。スクリプトの出力は、ガイドの「`session-start` のスクリプト」にある。
- 採らなかった案: モニターファイルを読み、読めないときだけGitHubを読む。Maintainerのアカウントでは、いつも読めないので、使わない道が残る。
- 採らなかった案: cuminの健康 (最後の定期確認、使用量の制限、実行中のAgent) も示す。cuminを動かすアカウントでしか読めない。Operatorは、skill `host` と `cumin status` で読む。
- 採らなかった案: Hostが扱う全てのリポジトリを読む。Hostの設定を読むことになる。一覧は、今のリポジトリだけを読む。
- 採らなかった案: セッションが `gh` のコマンドを1つずつ実行して木を作る。手順が長く、テストで確かめられない。
- 細部: スクリプトの引数、出力、終了コードは、ガイドの「`session-start` のスクリプト」にある。

### 判断のための報告は1つのファイルに置き、4つのskillが写す

報告の形は `report.md` にある。5つの部分 (What to decide、What was checked、Concerns、Recommendation、Options)、30行までという長さ、事実と推測の分け方を持つ。skill `plan-review`、`merge-decision`、`decision-request`、`acceptance-leftovers` は、これを節「The report for a decision」に、`rules.md` と同じように写す。各skillは、自分の種類が5つの部分に何を書くかを、別の節「The report」の表に持つ。

- 理由: Maintainerは、スマホで、形を1回だけ覚えればよい。skillごとに見出しが違うと、報告ごとに読み方を変えることになる。
- 理由: `rules.md` と同じく、skillの本文だけで形が分かり、別のファイルを読む手順に頼らない。写しが `report.md` と同じことと、各skillが5つの部分の全てに何を書くかを持つことは、テスト (`plugin_test.go`) が確かめる。
- 理由: 確かめた事実には出典を付け、推測は `Guess:` で始めて「Concerns」か「Recommendation」にだけ置く。Maintainerは、確かめ直すものと、そのまま使えるものを分けられる。
- 理由: `acceptance-leftovers` は、確認のコメントに残った作業 (`Fail` の行、満たさない制約、提案された直し、要求のあとに残る作業) がない要求Issueも報告する。受け入れを待つ全ての要求Issueが、同じ形の報告を受ける。
- 採らなかった案: skillごとに自分の形を持つ。`merge-decision` の4つの見出し、`plan-review` の表、`decision-request` の3つの部分があり、Maintainerが形ごとに覚えることになった。
- 採らなかった案: 報告の形を `rules.md` に入れる。判断を準備しないskill (`hand-over`、`host` など) にも、使わない形が入る。
- 採らなかった案: GitHubに記録が残る操作の前の質問 (承認の決まった質問など) も、この形にする。質問は1つの操作の許しで、報告のあとに、元の形のまま聞く。
- 細部: 5つの部分の中身は、[Maintainerのセッションにskillを入れる](../../guides/maintainer-skills.md) の「判断のための報告」にある。

### 計画の確認は、sub-issueを要求Issueと比べ、Plannerへの指示を下書きする

![skill plan-reviewは、要求Issueとsub-issueを読んで比べ、報告の表を作る。計画を変えたほうがよいときは、Plannerへの指示を下書きする](plan-review-compare.svg)

図の元ファイル: [plan-review-compare.puml](plan-review-compare.puml)

赤い矢印が、比べることと、指示の下書きである。赤い箱が、下書きである。点線は、Maintainerが答えたあとにだけ起きることを示す。

skill `plan-review` の報告の表は、sub-issueごとに1行を持ち、満たす決まり、riskのラベル、blocked byを並べる。どのsub-issueも満たさない決まりは、「Concerns」に挙げる。順番は、足りないblocked by、輪、要らないblocked byの3つを確かめる。計画そのものを変えたほうがよいときは、変更ごとに理由を付けた英語のコメントを下書きする。下書きを先に見せ、コメントの前に聞き、要求Issueへの `cumin/status/ready` の前にもう一度聞く。

- 理由: 計画を変えるのはPlannerである。セッションが計画を直すと、Plannerの次の計画とずれる。Plannerは要求Issueのコメントを読むので、下書きをコメントにすれば、Maintainerは書き直さずに渡せる。
- 理由: 指示のコメントと `cumin/status/ready` は、GitHubに残る別々の操作である。1つの答えは1つの操作だけを許すという、セッションの決まりに合わせる。
- 理由: 表に全てのsub-issueを並べると、Maintainerは、所見のないsub-issueも含めて、計画の全体を要求Issueと比べられる。
- 理由: 順番は、cuminがsub-issueを始める時を決める。足りないblocked byは先に始まる作業を、輪は始まらない作業を、要らないblocked byは無駄な待ちを生む。
- 採らなかった案: 所見のある行だけを表に出す。比べた範囲が報告から読めない。
- 採らなかった案: セッションが、blocked byやsub-issueを自分で直す。計画の変更はPlannerが行い、Maintainerが確認する。
- 採らなかった案: 推奨だけを示し、指示の文章はMaintainerが書く。スマホで英語の指示を書くのは重い。
- 細部: 手順、表の列、下書きの形は、skill `plan-review` の本文にある。
