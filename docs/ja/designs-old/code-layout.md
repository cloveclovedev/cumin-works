# コードの構成の設計

パッケージの役割と依存の向きは、[ソースコード全体構成](../architecture/overview.md)に移した。コードの構成の方針は、[技術要素](../requirements/technology.md)にある。このページには、まだ移していない話題だけが残る。

## テストのファイル

テストは、動作か話題ごとに1つのファイルに置く。`internal/workflow` の定期確認のテストと、`internal/setup` の `cumin setup github-apps` のテストは、次の図のように分かれる。図は、偽GitHub (`githubtest`) のファイルも示す。

![定期確認と手順のファイル、純粋な判定のファイル、定期確認のテスト、cumin setup github-appsのテスト、偽GitHub、Claude Codeの接続部分、snapshotのファイル](code-layout-files.svg)

図の元ファイル: [code-layout-files.puml](code-layout-files.puml)

矢印は「使う」を表す。「the other *_test.go files that poll」は、定期確認を動かすテストのファイルである。`domain_test.go` や `checks_test.go` のように純粋な判定を試すファイルは、場面 (`scene_test.go`) を使わない。`scene_test.go` と `fakes_test.go` は、テストを持たず、他のファイルが使う偽物と補助の関数だけを持つ。`internal/workflow` の新しいテストは、その動作のファイルに足す。動作のファイルがなければ、新しいファイルを作る。`service_test.go` には、定期確認のループ、リポジトリごとの設定、cuminの停止のテストだけを置く。

偽GitHubは、endpointのグループごとに1つのファイルを持つ。`fake.go` が要求を振り分け、他のファイルが答える。新しいendpointは、そのグループのファイルに足し、`fake.go` の振り分けに1行を足す。

同じ図は、`internal/workflow` の定期確認と手順のファイルも示す。`service.go` のループが `poll.go` の1回の定期確認を呼び、`poll.go` が役割ごとのファイル (`implement.go`、`plan.go`、`acceptance.go`、`review.go`、`merge.go`) の動作を適用し、`convert.go` でGitHubの型を変換する。役割ごとのファイルは、どれも `service.go` の共通の手順を使う。図は、この矢印を省く。

同じ図は、`internal/workflow` の純粋な判定のファイルも示す。`domain.go` の `Decide` が、話題ごとのファイル (`checks.go`、`rounds.go`、`mergerules.go`、`verify.go`、`requirementrules.go`、`pollrules.go`) の判定を集める。どのファイルも、`domain.go` の型を使い、標準ライブラリだけを使う。図は、型を使う矢印を省く。

同じ図は、2つに分けた接続部分のファイルも示す。`claudecode.go` はCLIを実行し、`startrecord.go` の確認を呼ぶ。`snapshot.go` は読み取りを持ち、`snapshotquery.go` の問い合わせの文と応答のノードを使う。
