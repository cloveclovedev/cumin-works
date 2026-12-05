# Maintainerのユーザアカウントを用意する

いつも動いているMacのHostに、Maintainerがplugin`cumin-maintainer`を使うためのmacOSのユーザアカウントを用意する手順と、日々の使い方。pluginの入れ方と使い方は[Maintainerのセッションにskillを入れる](maintainer-skills.md)にある。この文書はその前後に要るアカウントと端末の準備を書く。

ここに書く構成は勧める使い方であり、要件ではない（[plugin](../requirements/plugin/index.md)の全体像）。Claude Codeを手元のPCだけで動かしてもよい。

## 想定する構成

- Hostにはcuminを動かすユーザアカウント、Operatorのユーザアカウント、Maintainerのユーザアカウントを分けて作る。この文書ではMaintainerのユーザアカウントを作る。
- Maintainerのユーザアカウントは管理者にしない。Hostを変える操作（cuminの入れ替え、設定の変更）は、OperatorがOperatorのユーザアカウントで行う。
- MaintainerはノートPCからSSHでHostに入り、`tmux`の中でClaude Codeを動かす。SSHが切れても、チャットはHostで動き続ける。
- Remote Controlをオンにしておき、同じチャットをスマホからも続ける。

この文書ではMaintainerのユーザアカウントの名前を`cumin-<name>`、ノートPCの`~/.ssh/config`での名前を`host-maintainer`とする。

## 準備する

準備の多くはHostの画面で行う。Hostの画面とは、Hostにつないだディスプレイとキーボード、またはノートPCからの画面共有のことで、どちらでもよい。Claude Codeと`gh`はログインの情報をKeychainに保存し、SSHのセッションからはKeychainに書き込めないことがあるためである。

### 1. ユーザアカウントを作る

Hostの管理者のユーザアカウントで、システム設定の「ユーザとグループ」から、種類を「通常」にしてユーザアカウントを作る。

同じ管理者のユーザアカウントで、システム設定の「一般」→「共有」を開き、「リモートログイン」の「アクセスを許可」に、作ったユーザアカウントを加える。画面共有を使うなら、「画面共有」にも加える。「すべてのユーザ」が選ばれていれば、加えなくてよい。「リモートログイン」に加えないと、SSHの鍵が合っていても、接続は`Connection closed`で閉じられる。

### 2. Hostの画面で入る

Hostの画面で、作ったユーザアカウントにログインする。画面共有では、ユーザアカウントの名前とパスワードを入れる。別のユーザアカウントがHostの画面を使っていると、画面共有はつなぎ方を聞く。「Log in as yourself」（自分としてログイン）を選ぶと、今の画面を残したまま、このユーザアカウントのセッションが別に始まる。

初めて入ると、macOSの初期設定の画面が出る。Apple Accountなどの設定は、どれも飛ばしてよい。

### 3. Claude Codeを入れてログインする

ターミナルで、公式のインストーラを実行する。

```sh
curl -fsSL https://claude.ai/install.sh | bash
```

- 公式のインストーラはClaude Codeを`~/.local/bin/claude`と`~/.local/share/claude/`に入れる。ほかのユーザアカウントで入れたClaude Codeは、このユーザアカウントからは使えないので、入れ直す。自動で更新され、管理者の権限は要らない。
- Homebrewで入れたClaude Codeは、ほかのユーザアカウントからも動かせる。ただ、自動で更新されず、更新できるのはHomebrewを入れた管理者だけである。
- 新しいターミナルで`claude --version`を実行し、pluginが求めるバージョン（[Maintainerのセッションにskillを入れる](maintainer-skills.md)の「インストールする」）以上であることを確かめる。`claude`が見つからないときは、`~/.zprofile`に`export PATH="$HOME/.local/bin:$PATH"`を足す。

`claude`を起動し、`/login`でclaude.aiのアカウントにログインする。Remote Controlを使えるのは、claude.aiのサブスクリプションでログインしたときだけである。APIキーでは使えない。

### 4. `gh`にログインする

`gh auth login`を実行し、次のように答える。

| 質問 | 答え |
|---|---|
| Where do you use GitHub? | GitHub.com |
| What is your preferred protocol for Git operations on this host? | HTTPS |
| Authenticate Git with your GitHub credentials? | Yes |
| How would you like to authenticate GitHub CLI? | Login with a web browser |

- Maintainer本人のGitHubアカウントでログインする。skill `session-start`は、`gh`のアカウントが担当者であるIssueだけを示す。
- HTTPSを選ぶと、gitの認証にも`gh`のトークンを使う。SSHを選ぶと、このユーザアカウントでSSHの鍵を作って、GitHubアカウントに登録することになる。
- `gh auth status`で、本人のアカウントで`(keyring)`に保存されたことを確かめる。

### 5. ブラウザの同期をオンにしない

このユーザアカウントでブラウザが要るのは、Claude Codeと`gh`のログインのときだけである。ブラウザのプロフィールにはログインせず、claude.aiとGitHubにだけログインする。同期をオンにすると、個人のパスワードやCookieが、Claude Codeのセッションから読める場所に入る。

### 6. SSHの鍵を置く

ノートPCの`~/.ssh/config`に、このユーザアカウントの項目を足す。`ForwardAgent`は付けない。チャットが動くユーザアカウントに、ノートPCの鍵を渡さないためである。

```text
Host host-maintainer
    HostName <Hostの名前>
    User cumin-<name>
```

HostのSSHがパスワードでのログインを受け付けないときは、`ssh-copy-id`が使えない。Hostの画面で、公開鍵を直接置く。画面共有ならクリップボードを共有できるので、ノートPCで、Hostに使う鍵の公開鍵だけを`pbcopy < ~/.ssh/<key>.pub`でコピーし、Hostのターミナルで次を実行する。画面共有を使わないときは、公開鍵のファイルを別の方法でHostに渡し、`pbpaste`の代わりに`cat <ファイル>`を使う。`ssh-add -L`は、ssh-agentに入っている全ての鍵を出すので使わない。

```sh
mkdir -p ~/.ssh && chmod 700 ~/.ssh
pbpaste >> ~/.ssh/authorized_keys
chmod 600 ~/.ssh/authorized_keys
```

ノートPCから`ssh host-maintainer`で入れることを確かめる。

### 7. 端末の定義を入れる

ノートPCの端末がHostの知らない端末の種類（`TERM`）を名乗ると、`tmux`は`missing or unsuitable terminal`で起動しない。たとえばGhosttyは`xterm-ghostty`と名乗る。その端末で、`tmux`の外から1回実行し、定義をHostのユーザアカウントにコピーする。

```sh
infocmp -x "$TERM" | ssh host-maintainer -- tic -x -
```

Ghosttyの定義では`older tic versions may treat the description field as an alias`という警告が出る。Ghosttyの文書によれば、無視してよい。管理者でないユーザアカウントでは、定義は`~/.terminfo/`に入る。

### 8. リポジトリを取得してpluginを入れる

```sh
gh repo clone <owner>/<repo> ~/<repo>
cd ~/<repo>
claude
```

ディレクトリを信頼するかを聞かれたら、信頼する。pluginは[Maintainerのセッションにskillを入れる](maintainer-skills.md)の「インストールする」の手順で入れる。

### 9. `tmux`を画面から起動する

Hostの画面のターミナルで、`tmux`のセッションを起動する。

```sh
tmux new -A -s maintainer
```

この`tmux`は、SSHからではなく画面から起動する。画面から起動した`tmux`の中では、あとからSSHでつないで開いたウィンドウでも、Claude Codeと`gh`がKeychainを読める。SSHのセッションで直接動かした`gh`は、Keychainを読めず、`Failed to log in`になる。

Remote Controlは`claude --remote-control`で起動するか、セッションの中で`/remote-control`を実行するとオンになる。オンにしたチャットは、スマホのClaudeのアプリやclaude.aiから続けられる。

## 日々の使い方

### 入る、抜ける

```sh
ssh host-maintainer
tmux attach -t maintainer
```

| 操作 | コマンドかキー |
|---|---|
| 入る | `tmux attach -t maintainer` |
| ほかの場所がつながっていても入る | `tmux attach -d -t maintainer`（ほかを抜けさせる。画面の大きさが小さいほうに合わない） |
| 抜ける | プレフィックスのあとに`d` |

抜けても、`tmux`とClaude Codeは動き続ける。`tmux`のプレフィックスは、既定では`Ctrl-b`である。

SSHのエスケープ（Enterのあとの`~.`）で接続を切らない。`tmux`とClaude Codeは動き続けるが、ノートPCの端末がマウスの動きを送るモードのまま残り、マウスを動かすたびに`35;85;8M`のような文字が入る。そうなったら、`Ctrl-c`のあとに`reset`を実行する。

### チャットを始める、閉じる

1つのチャットに、`tmux`のウィンドウを1つ使う。

1. プレフィックスのあとに`c`で、新しいウィンドウを作る。プレフィックスのあとに`,`で、ウィンドウにリポジトリか話題の名前を付ける。
2. `cd ~/<repo>`のあとに`claude --remote-control`を起動する。
3. 終わったら、`/exit`でClaude Codeを閉じ、`exit`でウィンドウを閉じる。

開いたままのチャットはHostのメモリを使う。使い終わったチャットは閉じる。

### ノートPCの`tmux`の中から入る

ノートPCでも`tmux`を使っていると、`tmux`が二重になる。プレフィックスは、外側（ノートPC）の`tmux`が先に受け取る。

- 内側（Host）の`tmux`を操作するには、外側の`tmux`に、プレフィックスを内側に送るキーを割り当てる。プレフィックスが`Ctrl-s`なら、外側の設定に`bind C-s send-prefix`を書く。プレフィックスを2回押すと、2回目が内側に届く（`Ctrl-s` `Ctrl-s` `d`で、内側から抜ける）。
- 外側と内側のプレフィックスを変える方法もある。
- `tmux`を使わない端末のウィンドウからSSHで入れば、二重にならない。

## Hostを再起動したあと

再起動すると、`tmux`とその中のチャットは終わる。

1. Hostの画面で、このユーザアカウントに入る。
2. ターミナルで`tmux new -A -s maintainer`を起動する。
3. ログアウトはせずに、Hostの画面から離れる（画面共有なら切る）。
4. ノートPCから`ssh host-maintainer`のあとに`tmux attach -t maintainer`で入り、チャットを始める。

cuminも再起動のあとは、LaunchAgentを入れたユーザアカウントが画面からログインするまで動かない（[セットアップの手順](setup-guide.md)）。同じときに済ませる。

SSHだけでチャットを立て直す方法は、確かめていない。

## つまずいたとき

| 起きたこと | 原因 | 対処 |
|---|---|---|
| SSHが`Connection closed`で閉じる | 「リモートログイン」の「アクセスを許可」に、このユーザアカウントがない | 「1. ユーザアカウントを作る」の手順で加える |
| `ssh-copy-id`が`Permission denied (publickey)`になる | HostのSSHが、パスワードでのログインを受け付けない | 「6. SSHの鍵を置く」の手順で、Hostの画面で公開鍵を置く |
| `tmux`が`missing or unsuitable terminal`で起動しない | Hostが、ノートPCの端末の種類を知らない | 「7. 端末の定義を入れる」 |
| `gh`が`Failed to log in`になる | SSHのセッションから、Keychainを読めない | 画面から起動した`tmux`の中で動かす |
| `claude`が見つからない | 別のユーザアカウントで入れた、または`~/.local/bin`がPATHにない | 「3. Claude Codeを入れてログインする」 |
| ノートPCで、マウスを動かすと文字が入る | SSHのエスケープで接続を切った | `Ctrl-c`のあとに`reset` |

## 確かめた公式の文書

| 文書 | 確かめたこと |
|---|---|
| Claude Code「Remote Control」（https://code.claude.com/docs/en/remote-control） | `claude --remote-control`と`/remote-control`。claude.aiのサブスクリプションが要り、APIキーでは使えない。プロセスが止まるかMacがスリープすると、チャットはオフラインになる |
| Claude Code「Set up Claude Code」（https://code.claude.com/docs/en/setup） | 公式のインストーラは`~/.local/bin/claude`と`~/.local/share/claude/`に入れる。Homebrewで入れたものは自動で更新されない |
| Ghostty「Terminfo」（https://ghostty.org/docs/help/terminfo） | `infocmp -x xterm-ghostty \| ssh <host> -- tic -x -`で定義をコピーする。古い`tic`の警告は無視してよい |

`tmux`の画面とKeychainの振る舞い、画面共有とリモートログインの許可は、Hostで確かめたことである。公式の文書では確かめていない。
