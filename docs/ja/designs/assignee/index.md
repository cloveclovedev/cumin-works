# Assigneeを付ける設計

`cumin/status/ready`の付いたIssueにassigneeがいないとき、cuminがいつ、誰を、どの呼び出しでassigneeにするかを決める。

## 要件

- [権限](../../requirements/access/index.md)
  - `CWK-ACCESS-010` Assigneeを付ける

## 全体像

[ソースコード全体構成](../../architecture/overview.md)の`internal/workflow`（どのIssueに付けるかを決め、定期確認で付ける）と`internal/platform/github`（assigneeを読み、付ける）にあたる。

![1回の定期確認の中のassign the issue](assign-the-issue-sequence.svg)

図の元ファイル: [assign-the-issue-sequence.puml](assign-the-issue-sequence.puml)

赤い枠が「assign the issue」である。最新の`cumin/status/ready`を付けたアカウントを読んだあと、判断の前に置く。判断はassigneeを読まないので、付けられたかどうかで、同じ定期確認の着手と依頼は変わらない。

## 決めたこと

### 開始の候補で読んだ準備完了の操作元を使う

付けるのは、`cumin/status/ready`が付いていてassigneeのいない要求Issueと、開いた実装Issueのうち、定期確認がその`cumin/status/ready`をMaintainerのものと読んだものである。付けるのは、そのMaintainerである。要求Issueと実装Issueに、同じ1つの規則を使う。どのIssueに付けるかは純粋な関数（`IssuesToAssign`）が決め、定期確認が`readReadyIssueOwners`の直後、判断の前に適用する。

- 理由: 誰が`cumin/status/ready`を付けたかは、開始の候補について、定期確認がもう読んでいる。新しい読み取りを足さずに済む。
- 理由: 定期確認の判断は、GitHubの事実のスナップショットからの純粋な関数で決める決まりである。適用だけを入出力の側に置く。
- 理由: 着手するIssueには、着手の前にassigneeを付けられる。着手のあとの判断を求める相手が決まる。
- 採らなかった案: `cumin/status/ready`の付いた全てのIssueについて、操作元を読む。空きのない定期確認でも読み取りが増え、着手しないIssueのためにGitHubの予算を使う。
- 採らなかった案: 着手のあと、Agentの依頼を送ってから付ける。依頼のあとで失敗すると、どの状態でもう一度付けるかの規則が要る。

### assigneeのいるIssueには何もしない

assigneeが1人でもいるIssueには、呼び出しを送らない。そのassigneeが`cumin/status/ready`を付けたMaintainerでなくても、そのままにする。

- 理由: `CWK-ACCESS-010`が決めるのは、assigneeがいないときだけである。assigneeを替えるのは、Maintainerである（`CWK-ACCESS-011`）。
- 理由: 「Add assignees to an issue」は、今のassigneeを置き換えずに足す。assigneeのいるIssueに呼ばなければ、cuminが2人目のassigneeを足すことはない。
- 採らなかった案: 付けたMaintainerと違うassigneeを、付けたMaintainerに替える。Maintainerが手で決めた担当を、cuminが上書きする。
- 受け入れた限界: スナップショットを読んでから呼び出すまでの間に、Maintainerが手でassigneeを付けると、assigneeが2人になる。この間は1回の定期確認の中だけで短く、起きてもMaintainerが手で1人を外せば直る。
- 採らなかった案: 呼び出しの直前に、そのIssueのassigneeを読み直す。Issueごとに読み取りが1回増え、読み直したあとの間はやはり残る。

### 付けられなくても依頼は送る

GitHubが付けることを断ったら、cuminはエラーのログを1行だけ残し、定期確認を続ける。同じ定期確認の着手と依頼は変わらない。ログの行は`assign the issue: `で始める。

- 理由: Agentへの依頼は、assigneeを待たない。付けられないことで依頼を止めると、着手が遅れる。
- 理由: 着手のあと、Issueから`cumin/status/ready`はなくなる。`cumin/status/ready`を過ぎたIssueは範囲の外なので、あとの定期確認は付け直さない。依頼も2回送らない。
- 理由: GitHubは、push権限のないアカウントを201で黙って無視する。`internal/platform/github`は、答えのassigneeにそのアカウントがなければエラーにする。
- 採らなかった案: 付けられるまで着手を待つ。依頼が付けることに左右され、GitHubが断り続けると、Issueがいつまでも始まらない。
- 採らなかった案: 付けられなかったことを通知する。今の範囲では、ログで足りる。

