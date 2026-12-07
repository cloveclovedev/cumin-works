# cumin-works

GitHubのIssueとラベルを状態として、Agentに計画、実装、レビューをさせ、判断をMaintainerに回すワークフローエンジン。

## 概要

- [要求仕様書](requirements/overview.md)
- [技術要素](requirements/technology.md)
- [用語集](requirements/glossary.md)
- [バックログ](requirements/backlog.md)

## 要件

- [要件一覧](requirements/index.md)
- [ラベル](requirements/label/index.md)
- [権限](requirements/access/index.md)
- [計画](requirements/plan/index.md)
- [実装](requirements/impl/index.md)
- [チェック](requirements/check/index.md)
- [レビュー](requirements/review/index.md)
- [マージ](requirements/merge/index.md)
- [受け入れ](requirements/accept/index.md)
- [判断の依頼](requirements/ask/index.md)
- [Agent](requirements/agent/index.md)
- [利用制限](requirements/limit/index.md)
- [定期確認](requirements/poll/index.md)
- [Hostでの動かし方](requirements/host/index.md)
- [通知](requirements/notify/index.md)
- [plugin](requirements/plugin/index.md)
- [判断](requirements/decide/index.md)
- [要求](requirements/require/index.md)
- [リリース](requirements/release/index.md)

## 設計

- [ソースコード全体構成](architecture/overview.md)
- [レビューの提案とフォローアップノートの項目](designs/review-follow-up/index.md)
- [Maintainerのplugin](designs/maintainer-plugin/index.md)
- [利用制限](designs/usage-limits/index.md)
- [Assigneeを付ける](designs/assignee/index.md)
- [受け入れ確認](designs/acceptance-check/index.md)

## 運用ガイド

- [既存のプロダクトにcuminを入れる](operations/adoption.md)
- [セットアップの手順](operations/setup-guide.md)
- [GitHub Appの登録手順](operations/github-app-setup.md)
- [設定の一覧](operations/configuration.md)
- [Hostの一般の道具](operations/host-tools.md)
- [メニューバーのアプリを作って起動する](operations/status-menu-bar.md)
- [作業場所の片付け](operations/work-directory.md)
- [Maintainerのセッションにskillを入れる](operations/maintainer-skills.md)
- [Maintainerのユーザアカウントを用意する](operations/maintainer-account.md)

## 開発

- [はじめに](getting-started.md)
- [設計文書の書き方](development/design-documents.md)
- [図の描き方](development/diagrams.md)
- [実機の確認 (live test)](development/live-tests.md)
- [Agentの実機の確認](development/agent-live-check.md)
- [launchd での実機の確認](development/launchd-live-check.md)

## 要件の外の文書

- [要求Issueの分割基準](reference/requirement-sizing.md)
- [実装Issueの分割基準](reference/issue-sizing.md)
- [GitHubに残す文章のテンプレート](reference/writing-templates.md)
