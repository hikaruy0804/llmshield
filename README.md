# llmshield

`llmshield` は、LLM を使うコーディングエージェントを実行する前に、`.env` などのLLMに見られたくないファイル群を一時的に作業ディレクトリの外へ退避させるCLIツールです。

コーディングエージェントを使うときに、別ターミナルから対象ワークスペースに対して `hide` と `show` を手動で実行する用途を想定しています。

`run` は、CLI から起動できる別コマンドをまとめて実行したい場合の補助機能です。

## 前提

* Go 1.25 以降
* macOS / Linux
* zsh 想定。ただし、一般的な POSIX シェルでも利用可能

## 概要

`llmshield` は、コーディングエージェントを操作するターミナルとは**別ターミナル**から実行します。

* ターミナル A: `llmshield` を実行する
* ターミナル B またはGUIのコーディングエージェントを使う

対象のワークスペースは、 `--workspace /path/to/your-project` で指定します。

## 導入手順

このリポジトリのルートディレクトリで `llmshield` をビルドします。

```bash
go build -o llmshield .
```

実行すると、カレントディレクトリに `llmshield` という実行ファイルが作成されます。

継続して使う場合は、`~/bin` など PATH の通ったディレクトリに配置しておくと便利です。次のように配置できます。
以後はどのディレクトリからでも実行できます。

```bash
mkdir -p ~/bin
cp ./llmshield ~/bin/llmshield
llmshield --help
```

またはシェル設定に`export PATH="$HOME/bin:$PATH"`を追加するか絶対パスで実行してください。

```bash
~/bin/llmshield --help
```

以降は省略化のため`llmshield`をコマンド名で実行できる前提で記載しますが、PATHを通さない場合は、絶対パスで実行してください。


### コマンド一覧

* `scan --workspace <path>`: 退避対象を確認します。ファイルは移動しません。
* `hide --workspace <path>`: 対象ファイルを退避します。
* `show --workspace <path>`: `hide` で退避したファイルを復元します。
* `status --workspace <path>`: 現在、退避中かどうかを確認します。
* `run --workspace <path> -- <command>`: `hide` → `<command>` 実行 → `show` をまとめて実行します。

### dry-run

対象確認や手順確認だけを行いたい場合は、`--dry-run` を付けて実行します。

```bash
llmshield hide --workspace /path/to/your-project --dry-run
llmshield show --workspace /path/to/your-project --dry-run
llmshield run --workspace /path/to/your-project --dry-run -- sh -c 'echo hello'
```

## 使い方

### 実行手順

#### 1. 初期設定を作成する

```bash
llmshield init --workspace /path/to/your-project
```

`.gitignore`から除外候補取り込みたい場合

```bash
llmshield init --workspace /path/to/your-project --from-gitignore
```

#### 2. 退避対象を確認する

```bash
llmshield scan --workspace /path/to/your-project
```

移動を実行せず、対象を確認したい場合

```bash
llmshield hide --workspace /path/to/your-project --dry-run
```

#### 3. エージェント起動前に退避する

```bash
llmshield hide --workspace /path/to/your-project
```

状態を確認するには、次を実行します。

```bash
llmshield status --workspace /path/to/your-project
```

`status: hidden` であれば、現在は退避中です。

#### 4. コーディングエージェントを使う

通常どおり別ターミナルからコーディングエージェントを使用します。

#### 5. 作業後に復元する

```bash
llmshield show --workspace /path/to/your-project
```

## その他の説明

### 設定ファイル

生成される `.llmshield.json` の例:

```json
{
  "includes": [
    ".env",
    ".env.*",
    "*.pem",
    "*.key"
  ],
  "excludes": [
    ".git/*",
    ".git/**",
    ".env.example"
  ]
}
```

各項目の意味は次のとおりです。

* `includes`: 退避候補に含めるパターン
* `excludes`: 退避候補から除外するパターン

既定の退避先イメージ:

```text
macOS: $HOME/Library/Application Support/llmshield/stash/my-project-a1b2c3d4e5f67890/
Linux: $XDG_CONFIG_HOME/llmshield/stash/my-project-a1b2c3d4e5f67890/
```

このディレクトリ内に manifestや退避ファイルが保存されます。

既定のログ保存先イメージ:

```text
macOS: $HOME/Library/Application Support/llmshield/logs/my-project-a1b2c3d4e5f67890.log
Linux: $XDG_CONFIG_HOME/llmshield/logs/my-project-a1b2c3d4e5f67890.log
```

### 対象ファイルの判定

既定では、次のパターンに一致するファイルを退避対象として扱います。

* `.env`
* `.env.*`
* `*.pem`
* `*.key`

追加の対象や除外条件は `.llmshield.json` で指定できます。

判定の流れは次のとおりです。

1. `includes` に一致したファイルを候補にする
2. その中から `excludes` に一致したファイルを除外する
3. 最後に残ったファイルだけを `hide` や `run` で退避する

例:

* `includes` が `[".env", "*.key"]`
* `excludes` が `[".env.example"]`

この場合、`.env` と `server.key` は対象になり、`.env.example` は対象外です。

### 用語

* 対象ファイル: `includes` に一致し、かつ `excludes` に一致しないファイル
* 退避: 対象ファイルを作業ディレクトリ外の `stash_dir` に一時的に移動すること
* 復元: 退避したファイルを元の場所へ戻すこと
* 除外: パターンに一致しても退避対象から外すこと
* manifest: どのファイルをどこからどこへ移したかを記録する管理情報

退避と除外の違いは次のとおりです。

* 退避は、対象になったファイルを実際に移動する処理です。
* 除外は、そもそも対象にしないための条件です。

### どこに退避されるか

`hide` を実行すると、対象ファイルは `stash_dir` の直下ではなく、ワークスペースごとの専用ディレクトリに保存されます。
複数のプロジェクトで同時に使う場合でも、退避先が混ざらないように分離されます。

既定値のまま使っている場合、退避先の親ディレクトリは次のどちらかです。

* macOS: `$HOME/Library/Application Support/llmshield/stash`
* Linux: `$XDG_CONFIG_HOME/llmshield/stash`

その下に、ワークスペース名とワークスペースの絶対パスから作ったハッシュ値を組み合わせたディレクトリが自動で作成されます。
そのため、同じ名前のディレクトリを別の場所で使っていても衝突しません。

例:

```text
$HOME/Library/Application Support/llmshield/stash/my-project-a1b2c3d4e5f67890/
```

さらに、その中の `files/` 配下に、元の相対パスを保ったままファイルが退避されます。

例:

```text
$HOME/Library/Application Support/llmshield/stash/my-project-a1b2c3d4e5f67890/files/.env
$HOME/Library/Application Support/llmshield/stash/my-project-a1b2c3d4e5f67890/files/config/server.key
```

同じディレクトリ内の `manifest.json` には、どのファイルをどこへ退避したかが記録されます。
ロックファイルもこのワークスペース専用ディレクトリ内に作成されるため、同じワークスペースに対する二重実行だけを防ぎます。

確認例:

```bash
ls "$HOME/Library/Application Support/llmshield/stash"
find "$HOME/Library/Application Support/llmshield/stash" -name manifest.json
```

`.llmshield.json` で `stash_dir` を指定している場合は、そのディレクトリ配下を確認してください。

### 実行ログ

`--workspace` を指定して実行したコマンドは、ワークスペースごとのログファイルに追記されます。

保存先:

* 既定: macOS は `$HOME/Library/Application Support/llmshield/logs/`、Linux は `$XDG_CONFIG_HOME/llmshield/logs/`
* カスタム: `.llmshield.json` の `log_dir`

ログには、実行時刻、コマンド内容、実行結果、エラー内容が記録されます。

ログレコード例:

```text
[2026-03-18T16:40:20+09:00] status=success
workspace=/path/to/your-project
started_at=2026-03-18T16:40:20+09:00
ended_at=2026-03-18T16:40:21+09:00
duration_ms=824
command="llmshield" "hide" "--workspace" "/path/to/your-project"
result=ok
error=
---
```

### run コマンド

`run` は、CLI から起動できる外部コマンド向けの機能です。

利用例:

```bash
llmshield run --workspace /path/to/your-project -- sh -c 'env | grep APP_'
```

```bash
llmshield run --workspace /path/to/your-project -- your-agent-cli
```

エージェントを使う場合は、`hide` → 操作 → `show` の手順を使ってください。

### 実装済み機能

* 設定ファイル `.llmshield.json` の読み込み
* `scan` による対象ファイルの確認
* `hide` / `show` による退避と復元
* `status` による退避状態の確認
* `run -- <command>` による退避 → CLI コマンド実行 → 復元
* manifest の保存
* dry-run
* 同時実行防止ロック
* `run` 実行中のシグナル転送と復元
* コマンド実行ログの追記保存（実行時刻・内容・結果）

### コード構成

主要ファイルの役割は次のとおりです。

* `main.go`: エントリポイント。CLI に処理を委譲します。
* `internal/cli/cli.go`: コマンド解析、`--workspace` の解決、各サブコマンドの実行制御を担当します。
* `internal/config/config.go`: `.llmshield.json` の読み書きと、退避先・ログ保存先ディレクトリの解決を担当します。
* `internal/manifest/manifest.go`: 退避済みファイル一覧の保存と読み込みを担当します。
* `internal/runlog/runlog.go`: コマンド実行ログの保存を担当します。
* `internal/vault/vault.go`: ファイル走査、退避、復元、ロック、状態確認などの中核ロジックを担当します。
* `internal/cli/cli_test.go`: CLI 補助関数のテストです。
* `internal/config/config_test.go`: 設定読み込みと退避先解決のテストです。
* `internal/vault/vault_test.go`: 走査、退避、復元、dry-run、ロックのテストです。

処理の流れ:

1. `internal/cli/cli.go` が `--workspace` を受け取り、対象ワークスペースを決定する
2. `internal/config/config.go` が対象ワークスペース内の `.llmshield.json` を読む
3. `internal/vault/vault.go` が対象ファイルを走査し、退避や復元を実行する
4. `internal/manifest/manifest.go` が退避状態を記録し、`show` や `status` で参照される
5. `internal/runlog/runlog.go` がコマンド実行結果をワークスペースごとのログへ追記する

## テスト

単体テスト:

```bash
go test ./...
```

ビルド確認:

```bash
go build ./...
```

sandbox などで Go のビルドキャッシュに制約がある環境では、`GOCACHE` を明示してください。

```bash
env GOCACHE=/tmp/go-build-cache go test ./...
env GOCACHE=/tmp/go-build-cache go build ./...
```

### テスト内容

* 設定ファイルの読み込みと退避先バリデーション
* ログ保存先ディレクトリ解決のバリデーション
* パターン走査と除外処理
* `hide` / `show` の往復動作
* dry-run 時に実ファイルを変更しないこと
* ロックによる同時実行防止
* `.gitignore` 読み込み補助関数
* ワークスペース単位のログ追記動作

## 注意事項

* このツールは、機密ファイルを一時的に見えなくするための補助ツールです。完全な秘匿や保護を保証するものではありません。
* ホームディレクトリ配下の資格情報や環境変数については、別途対策が必要です。