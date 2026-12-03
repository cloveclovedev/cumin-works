# Maintainerのpluginの設計

plugin `cumin-maintainer` のskill `session-start` が、判断を待つIssueをどこから読み、どの形で示すかを決める。pluginの入れ方と権限のルールは、[Maintainerのセッションにskillを入れる](../../guides/maintainer-skills.md) にある。

## 要件

- [判断](../../requirements/decide/index.md)
  - `CWK-DECIDE-001` 判断を待つIssueをツリー形式で示す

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
