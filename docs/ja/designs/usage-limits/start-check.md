# Agent起動の前の確認

[利用制限の設計](index.md) の細部。

## 確認を通る依頼

確認を通るのは、Agentへの依頼の全てである。新しい依頼を足すときは、この表にも足す。`internal/workflow` のテスト (`everyrequest_test.go`) が、表の1行を `permitStart` の呼び出しの1つとして確かめる。

| Role | 依頼 |
|---|---|
| Planner | 分割 (「request the split」)、分割の依頼し直し、受け入れの確認 (定期確認から、分割の実行の終わりから)、受け入れの確認の依頼し直し |
| Implementer | 実装 (「request the implementation」)、実装の依頼し直し、checkの修正 (「request a check fix」)、指摘の修正 (「request a review fix」)、衝突の解消 (merge、`cumin/status/checking`、`cumin/status/awaiting-merge-decision` から)、Maintainerのレビューへの対応 (「send back for changes」) |
| Reviewer | レビュー (「request the review」)、レビューの依頼し直し、原因の整理 (「request the cause」) |

## 使用率を読まないとき

| とき | 理由 |
|---|---|
| 読んだばかりの使用率が状態ファイルにある | その使用率で判定する |
| 止めていて、次に試す時刻が先で、新しい許可がない | 読み直しても止まる |
| 同じ定期確認で、前に読めなかった | 同じ理由でまた失敗する |
| 実行を待ってから止める間 | 依頼は、どちらにしても次の起動まで待つ |
| 同じ定期確認の2件目からの起動 | 1件目の最小の実行の値が、読んだばかりの使用率になる |

## 実行の終わり

Agentの実行が終わるたびに、その結果の使用率を、読んだ時刻とともに残す。しきい値以上なら、そこで「Agent起動を止める」。次の起動を待たずに止められる。読めた使用率を残すので、「読めなかった」の通知の印もそこで消える。

## 読めなかったときのログ

読めなかったときの停止のログ (`quota usage not read` と `stop agent starts: the quota usage was not read`) は、次の項目を、あるときだけ持つ。

| 項目 | 中身 |
|---|---|
| `exit_code` | CLIの終了コード |
| `cli_reason` | CLIが示した理由の文。Agentの実行の異常終了と同じ関数で安全にする ([Agentの実行の設計](../../designs-old/agent-run.md)) |

- CLIの出力を読むのはアダプタ (`internal/agent`) だけである。`internal/workflow` は `QuotaNotRead` の項目をログに書くだけである。
- 通知の文には理由の文を入れない。cuminは、理由の文で何も判断しない。
