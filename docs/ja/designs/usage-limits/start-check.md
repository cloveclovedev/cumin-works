# Agent起動の前の確認

[利用制限の設計](index.md) の細部。

## 確認を通るAgent起動

確認を通るのは、Agent起動の全てである。新しい種類のAgent起動を足すときは、この表にも足す。`internal/workflow` のテスト (`everyrequest_test.go`) が、表の1行を `permitStart` の呼び出しの1つとして確かめる。

| Role | Agent起動 |
|---|---|
| Planner | 計画 (「request the split」)、計画の再度のAgent起動、受け入れ確認 (定期確認から、計画の実行の終わりから)、受け入れ確認の再度のAgent起動 |
| Implementer | 実装 (「request the implementation」)、実装の再度のAgent起動、checkの修正 (「request a check fix」)、指摘の修正 (「request a review fix」)、衝突の解消 (merge、`cumin/status/checking`、`cumin/status/awaiting-merge-decision` から)、Maintainerのレビューへの対応 (「send back for changes」) |
| Reviewer | レビュー (「request the review」)、レビューの再度のAgent起動、原因の整理 (「request the cause」) |

## 使用率を読まないとき

| とき | 理由 |
|---|---|
| 読んだばかりの使用率が状態ファイルにある | その使用率で判定する |
| 止めていて、次に試す時刻が先で、新しい許可がない | 読み直しても止まる |
| 同じ定期確認で、前に読めなかった | 同じ理由でまた失敗する |
| 実行を待ってから止める間 | Agent起動は、どちらにしても、cuminを次に始めるまで待つ |
| 同じ定期確認の2件目からのAgent起動 | 1件目の最小の実行の値が、読んだばかりの使用率になる |

## 読んだばかりの使用率

| 決まり | 値 |
|---|---|
| 読んだばかりの長さ (設定 `quota.read_interval`) | 初期値は5分。ちょうどその長さを含む |
| 定期確認の間隔、アイドルの間隔 | 60秒、5分 |
| 読んだ時刻がない、または今より先 | 読んだばかりではない。最小の実行を1回行う |
| 比べる時刻 | 壁時計の時刻。Goの単調時計の値を外してから比べる |

## 次に試す時刻

| 制限 | 次に試す時刻 |
|---|---|
| 5時間制限 | リセット時刻 |
| 週間制限 (使用率が目標より下) | 週間制限のしきい値が使用率と等しくなる時刻に1分を足した時刻。その時刻ちょうどでは、まだ止まるためである。リセット時刻より後にはしない |
| 週間制限 (使用率が目標以上) | リセット時刻 |
| 両方が止めている | 2つの時刻の遅いほう |

## 実行の終わり

Agentの実行が終わるたびに、その結果の使用率を、読んだ時刻とともに残す。しきい値以上なら、そこで「Agent起動を止める」。次のAgent起動を待たずに止められる。読めた使用率を残すので、「読めなかった」の通知の印もそこで消える。

## 読めなかったときのログ

読めなかったときの停止のログ (`quota usage not read` と `stop agent starts: the quota usage was not read`) は、次の項目を、あるときだけ持つ。停止の行は、原因 `unread` が始まったときにinfoになり、`cause` も持つ。続く間はdebugになる ([利用制限の設計](index.md) の「止めた原因ごとに、始まりと終わりを1回ずつinfoのログに出す」)。

| 項目 | 中身 |
|---|---|
| `exit_code` | CLIの終了コード |
| `cli_reason` | CLIが示した理由の文。Agentの実行の異常終了と同じ関数で安全にする ([Agentの実行の設計](../../designs-old/agent-run.md)) |

- CLIの出力を読むのはアダプタ (`internal/agent`) だけである。`internal/workflow` は `QuotaNotRead` の項目をログに書くだけである。
- 通知の文には理由の文を入れない。cuminは、理由の文で何も判断しない。

## 確かめたこと

- 公式ページ: Go の `time` パッケージの "Monotonic Clocks"。単調時計の値を持つ時刻どうしの差は、単調時計で計る。`Round(0)` で単調時計の値を外せる。
- 推論: 単調時計はHostのスリープの間に止まりうる。そのため、スリープの前に読んだ使用率が、読んだばかりのままになりうる。
