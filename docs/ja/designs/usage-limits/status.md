# cumin statusの表示

[利用制限の設計](index.md) の細部。

## 表示の順

![cumin statusの表示](status-output.svg)

図の元ファイル: [status-output.puml](status-output.puml)

図は、`cumin status` の表示を上から順に示す。

## 決まり

| 項目 | 決まり | 理由 |
|---|---|---|
| 使用率 | 最後に読んだ値とその時刻を、しきい値の判定と同じHostのタイムゾーンで表示する | 最小の実行をしない |
| `agent starts` の行 | 止めているときは、止めた制限と次に試す時刻を添える。止めるのは全てのAgent起動である | 確認は、Agent起動の全てを通す ([Agent起動の前の確認](start-check.md)) |
| `not read yet` | 状態ファイルに使用率がないときは、この1行だけにし、制限の行も `agent starts` の行も出さない | 止めているかどうかを計算できない |
| `Weeks:` の行 | 週の記録のファイルから、今週 (リセット時刻が今より後の記録) と、直近の`status.weeks`週 (リセット時刻が今より前の `7×status.weeks` 日の中の記録) を、新しい順に1行ずつ表示する。記録のない週は表示しないが、`status.weeks`週の1週に数える。表示する記録がないときは `none` の1行にする。使用率を読んでいない記録 (`HasRead`、目標が0) は、使用率と目標の代わりに `usage not read` と表示する | 記録は週ごとに1件で、`cumin run` だけが書く ([週ごとの使用率は週の記録のファイルに残す](index.md#週ごとの使用率は週の記録のファイルに残す)) |
| 週の記録のファイルがない、または壊れている | そのことを1行で示し、ほかの表示を続ける。終了コードは変えない | 記録は失ってもよいローカルのファイルである |
| 実行中のAgent | GitHubのラベルから読む。`planning` と `accepting` の要求Issue、`implementing` と `reviewing` の開いている実装Issueである | `cumin run` とプロセスが違い、手元に実行中の一覧を持たない |
| `implementing` の要求Issue | 実行中のAgentに数えない | Agentが動いていない (「mark the requirement as in work」) |
| 実行中のAgentの注記 | 見出しのすぐ下に、一覧が空のときも1行表示する | ラベルは、Agentが今動いているかどうかまでは示さない |
| `cumin run` が持つ実行の一覧 | モニターファイルから読んで、別の一覧にする ([モニターファイルとメニューバーのアプリの設計](../../designs-old/status-menu-bar.md) の「`cumin status` の読み方」) | 同上 |
| 全部を読めないIssue | リポジトリ、番号、超えた上限を1行ずつ表示する。なければ見出しごと出さない。終了コードは0のままである | 通知は1回だけなので、Operatorがあとから確かめられる |
| Pull Request、check、レビューの上限 | 表示しない | それらを読む2つ目の問い合わせを送らない |
| 読めなかったリポジトリ | 理由を添えて表示し、終了コードを0以外にする。ほかのリポジトリと利用制限は表示する | 1つの失敗で全部を隠さない |

## GitHubの読み方

- `cumin run` と同じ `cumin-core` のtokenと、定期確認と同じスナップショットの問い合わせで読む。GitHubから見た身元も、読むものも増えない。
- Keychainの秘密鍵を読むので、`cumin run` と同じHostのユーザで実行する。読む鍵は `cumin-core` の分だけで、リポジトリごとに読む。
