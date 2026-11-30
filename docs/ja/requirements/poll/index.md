# 定期確認

cuminがGitHubをいつ、どの順に読み、どう次のアクションを決めるかを決める。状態ごとのアクションは各カテゴリのページで、Agent起動を止める条件は[Agent](../agent/index.md)の`CWK-AGENT-002`で決める。

## 全体像

1つのリポジトリの1回の定期確認の流れを示す。

![定期確認の全体像](overview.svg)

図の元ファイル: [overview.puml](overview.puml)

作業の状態は、すべてGitHubにある。cuminがローカルに持つのは、失っても作業を失わないものだけである。そのため、cuminを止めても再起動しても、次の定期確認がGitHubの事実から続きを決める。

## 要件

### 決め方

#### `CWK-POLL-001` 閉じた要求Issueには何もしない

cuminは、閉じた要求Issueを読まず、ラベルを替えず、コメントも書かない。

- 検証: `test` GitHub mockでテスト

---

#### `CWK-POLL-002` 事実から決める

cuminは、GitHubの事実と、Agentが動いているか（`CWK-AGENT-001`）だけで、次のアクションを決める。同じ事実からは、いつも同じアクションを決める。決めるのは、定期確認のときと、Agentの実行が終わった直後で、どちらも同じ決め方をする。

- 検証: `test` GitHub mockとCLI mockでテスト

---

#### `CWK-POLL-003` cuminがローカルに持つ情報

cuminがGitHubではなくHostのローカルに持つのは、失っても作業を失わない、次の情報だけである。

- Agentのセッションの番号
- Agentに同じ作業を頼んだ回数（チェックの修正、受け入れ確認など）
- 使用率とリセット時刻
- 週ごとの使用率と、Agentを起動できなかった時間の記録（`CWK-LIMIT-009`、`CWK-LIMIT-011`）
- 利用制限でAgent起動を止めているか
- 5時間制限を使い切る許可
- ツール動作確認の結果
- cuminの停止予約
- 定期確認が続けて失敗した回数
- 通知を送った記録

レビューのラウンドの数はローカルに持たず、Pull Requestのレビューから読む。

- 検証: `test` GitHub mockとCLI mockでテスト

---

### 間隔

#### `CWK-POLL-004` 定期確認の間隔

cuminは、作業中のリポジトリを`poll.interval`（初期値は60秒）ごとに、作業中でないリポジトリを`poll.idle_interval`（初期値は5分）ごとに確かめる。作業中とは、次のどれかが成り立つことである。

- そのリポジトリでAgentが動いている
- 状態が`ready`、`planning`、`accepting`の要求Issueがある
- 状態が`ready`、`implementing`、`checking`、`reviewing`、`merging`の実装Issueがある
- 前回の定期確認で、アクションをしたか、失敗した

`awaiting-`で始まる状態のIssueしかないリポジトリは、作業中でない。そのため、Maintainerの操作には`poll.idle_interval`のうちに気付く。

- 検証: `test` GitHub mockとCLI mockでテスト

---

### 着手

#### `CWK-POLL-005` 同時に進めるIssueの数

1つのリポジトリで同時に進めるIssueの数は、`poll.max_issues_in_progress`（初期値は1）までである。含めるのは、状態が`planning`、`accepting`の要求Issueと、`implementing`、`checking`、`reviewing`、`merging`の開いている実装Issueである。`implementing`の要求Issue、`ready`のIssue、`awaiting-`で始まる状態のIssueは含めない。違うリポジトリのIssueは、並行して進めてよい。

cuminは、Issueの状態を上記の状態に替える前に、数がまだ上限に達していないかを確かめる。上限に達していれば、状態を替えずに、次の定期確認でもう一度確かめる。これは、`ready`から新しく作業を始めるときも、`awaiting-`で始まる状態（Assigneeの判断やほかのIssueのマージを待つ状態）から作業に戻すときも同じである。

一方、上記の状態から、上記の別の状態に替えるときは、数が増えないので確かめない。たとえば、`checking`から`implementing`に戻してチェックの修正を頼むときである。

Agentが動くのは、上記の状態のIssueだけである。なので、1つのリポジトリで同時に動くAgentの数も、この上限を超えない。

- 検証: `test` GitHub mockとCLI mockでテスト

---

#### `CWK-POLL-006` 着手の順番

同時に進めるIssueの数より多くのIssueに着手できるとき、cuminは次の決まりで着手の順番を決める。

- `awaiting-`で始まる状態から作業に戻すIssueを、`ready`から新しく始めるIssueより先にする。途中まで進んだIssueから片付けるためである。
- 次に、優先度の高い順にする
- 同じ優先度なら、Issueの番号の小さい順にする
- 優先度のラベル（[ラベル](../label/index.md)の`CWK-LABEL-006`）のないIssueは、ラベルのあるIssueのあとにする
- 優先度のラベルのない実装Issueは、その要求Issueの優先度を使う
- 優先度のラベルが2つ以上付いたIssueは、高いほうを使う
- 優先度は、着手できるIssueの間の順番だけを決める。blocked byのIssue、同時に進めるIssueの数、利用制限を越えて着手することはなく、動いているAgentを止めることもない。

- 検証: `test` GitHub mockとCLI mockでテスト

---

### GitHubの呼び出しの失敗

#### `CWK-POLL-007` 一時的な失敗のやり直し

一時的な失敗は、接続の失敗（タイムアウトや、応答の途中で切れたことを含む）、5xxの応答、二次のレート制限、一次のレート制限を使い切ったことの4つである。接続の失敗と5xxの応答は、読み取りに限り、数秒あけて3回までやり直す。書き込みはやり直さない。答えが届かなかった書き込みを、二重にしないためである。

- 検証: `test` GitHub mockでテスト

---

#### `CWK-POLL-008` レート制限

レート制限に当たると、cuminはGitHubが返す時刻まで、そのGitHub AppのインストールでGitHubを呼ばない。一次のレート制限はリセットの時刻まで、二次のレート制限は`retry-after`の分、なければ1分待つ。呼び出しの中では待たず、その時刻のあとの定期確認でやり直す。待つ間も、ほかのリポジトリは進める。

- 検証: `test` GitHub mockでテスト

---

#### `CWK-POLL-009` 失敗のあとは次の定期確認に任せる

やり直しても一時的な失敗で終わったとき、cuminは、失敗したアクションをローカルに残して後でやり直すことはしない。Issueは今の状態のまま残り、次の定期確認が、GitHubの事実から改めてアクションを決める。すでに済んだ書き込みは読み直しで見えるので、二重にはしない。

- 検証: `test` GitHub mockとCLI mockでテスト

---

#### `CWK-POLL-010` 続けて失敗したら知らせる

同じリポジトリの定期確認が3回続けて失敗したら、cuminは失敗の理由を書いて通知する。次に知らせるのは、その間に定期確認が成功したあとである。一次のレート制限を使い切ったことも、この通知で分かる。

- 検証: `test` GitHub mockでテスト

---

### 関連する情報の一部を読めないIssue

#### `CWK-POLL-011` 読む数の上限

cuminは、1つのIssueについて読む数に上限を持つ。sub-issueは36件まで読む（1回の分割の上限の12件を3回分）。sub-issueが36件を超えたIssueは、関連する情報の一部を読めないIssueである。ラベル、blocked byのIssue、結び付いたPull Requestがcuminの読む数を超えたIssueも、同じである。sub-issueの1つが関連する情報の一部を読めないIssueなら、その要求Issueも関連する情報の一部を読めないIssueとする。

- 検証: `test` GitHub mockでテスト

---

#### `CWK-POLL-012` 関連する情報の一部を読めないIssueには何もしない

関連する情報の一部を読めないIssueには、cuminは何もせず、ラベルも替えない。ほかのIssueは今までどおり進める。cuminは、Issueと超えた上限を書いて、1回だけ通知する。次に知らせるのは、そのIssueの関連する情報をすべて読めたあとである。

- 検証: `test` GitHub mockでテスト

---


## 範囲外

- 同じリポジトリを、2つのcuminで同時に扱うこと。Agentが動いているか（`CWK-AGENT-001`）は、1つのcuminの中の事実である。

## 未決事項

なし
