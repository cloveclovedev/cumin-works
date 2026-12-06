# 要求Issueの分割基準

Maintainerが要求Issueを書くときに、1つの要求Issueの大きさを決めるための判断基準。Plannerは、基準4の上限を超える要求Issueを受け取ったら、分割せずに`blocked`を返す。

実装Issueの大きさは[実装Issueの分割基準](issue-sizing.md)で決める。この文書は、その上の要求Issueの大きさだけを扱う。

## 判断基準

基準の原本は、英語の[criteria/requirement-issue-sizing.md](../../../criteria/requirement-issue-sizing.md)である。基準1〜8と、要求Issueを書く人が従う注意は、原本だけに書く。この文書は、基準の理由と出典だけを書く。

plugin `cumin-maintainer` のskill `requirement-issue` は、原本の写し (`plugins/cumin-maintainer/skills/requirement-issue/requirement-issue-sizing.md`) を読む。テストが写しを原本とバイトで比べるので、原本を変えるPull Requestは、写しも同じに変える。

## 基準の理由

- 基準3は、実装Issueの分割基準の5と同じ考え方である。層ごとに分けると、他のIssueと合わせるまで動くものができない。
- 要求Issueを領域で切り直さないのは、領域ごとに切るのが実装Issueの側であり、Plannerの仕事だからである。
- 基準4の数字の理由は、原本の注意の3つ目に書く。この文書には重ねて書かない。
- 基準7で受け入れを1〜2週間に収めるのは、受け入れが遅れると、間違いに気づくのも遅れるためである。

## 出典

- 基準1、3、5、8の考え方は、[実装Issueの分割基準](issue-sizing.md)の出典のうち、INVEST、SPIDR、Humanizing Workのストーリー分割の指針による。これらはもともと、要求の単位の切り方を扱っている。
- 基準4と7の数字、基準2と6は、出典に基づかず、原本で決めた目安である。運用しながら調整する。
