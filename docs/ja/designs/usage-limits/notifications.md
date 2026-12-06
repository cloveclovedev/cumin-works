# 通知の重複の防ぎ方

[利用制限の設計](index.md) の細部。

## 印の一覧

| 印 | 持つ単位 | 付けるとき | 消すとき |
|---|---|---|---|
| 「Agent起動を止める」(利用制限) | 制限ごと、全てのリポジトリで共通 | 制限がAgent起動を止めて通知したとき | 使用率を読んで、その制限がしきい値を下回ったとき |
| 「Agent起動を止める」(利用制限リセット) | 登録ごと (通知した期限)、全てのリポジトリで共通 | 利用制限リセットがある間に週間制限がAgent起動を止めて通知したとき。週間制限の印も付ける | 週間制限がしきい値を下回ったとき。利用制限リセットのない判定のとき。期限の違う登録は、新しい登録として知らせる |
| 「Agent起動を止める」(読めないこと) | 全てのリポジトリで共通 | 読めずに通知したとき | 使用率を読めたとき |
| 「Agent起動を止める」(ツール動作確認) | リポジトリごと | [cumin本体の設計メモ](../../designs-old/cumin-core.md) の「道具の確認の通知」 | 同じ |
| 待ち状態 (tell that cumin waits) | cuminに1つ | 通知したとき。チャンネルが失敗したら付けない | cuminが何かアクションを決めたとき。失敗した定期確認でも、決めたアクションがあれば消す |

印が消えたあとに同じ制限がまたしきい値に達したら、新しい停止として知らせる。

## 待ち状態の通知

![待ち状態の確認](waiting-check.svg)

図の元ファイル: [waiting-check.puml](waiting-check.puml)

- 図は、全てのリポジトリの定期確認が終わったあとの確認を、上から順に示す。
- 利用制限かツール動作確認で止まった「request the split」と「request the implementation」も、判定が決めたアクションに数える。
- 定期確認が1つでも失敗したら送らない。読めなかったリポジトリに、進められるIssueがあるかもしれないためである。
- 必須チェックがいつまでも結果を返さない間は、待ち状態の通知は出ない。

## 利用制限だけで待っているAgent起動の記録

- `permitStart` が、利用制限かツール動作確認がAgent起動を止めたときに、リポジトリごとに記録する。Agentの実行の終わりに止めたAgent起動も記録する。
- そのリポジトリの次の定期確認の始めに消す。その定期確認が、まだ待っているAgent起動を全て判定し直すためである。
- どの状態のIssueでも同じである。たとえば、`cumin/status/awaiting-merge-decision` のIssueへのMaintainerの変更の求めは、判定が決めたアクションに数えないが、この記録で待ち状態の通知を止める。
- 1つのリポジトリにあれば、全てのリポジトリについて待ち状態の通知を出さない。「Agent起動を止める」が原因を知らせているためである。

## cuminがMaintainerなしで進めるIssue

スナップショットの純粋な関数 (`Snapshot.MovesWithoutMaintainer`) が、リポジトリごとに決める。1つのリポジトリにあれば、待ち状態の通知を出さない。

| 数える | 数えない |
|---|---|
| `cumin/status/checking` の開いているsub-issue | blocked byのIssueが開いている `cumin/status/ready` のIssue |
| 作業中のラベル (`planning`、`implementing`、`reviewing`、`accepting`、`merging`) のIssue。Agentが動いていなくても数える | Maintainerを待つIssue |
| 同時に進めるIssueの数の上限だけで待っている `cumin/status/ready` のIssue | 最新の `cumin/status/ready` をMaintainerでない人が付けたと読めたIssue ([定期確認の設計](../../designs-old/poll.md) の「Maintainerのreadyの確認 (request the split、request the implementation)」) |
| sub-issueが1つ以上あり全て閉じていて、`cumin/status/ready` のない `cumin/status/awaiting-plan-review` の要求Issue | `cumin-core` でもMaintainerでもないアカウントがラベルを付けたと読めたIssue |

- 作業中のラベルのIssueを数えるのは、次の定期確認が事実から次のアクションを決めるためである。
