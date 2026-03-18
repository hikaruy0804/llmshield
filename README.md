# llmshield

LLM を使うコーディングエージェント実行時に、`.env` などの機密ファイルを一時的に作業ディレクトリ外へ退避し、作業後に元の場所へ復元する Go 製 CLI です。

GUI 版のコーディングエージェントなどを使う場合は、別ターミナルから `llmshield` で対象ワークスペースを指定して `hide` と `show` を手動実行します。`run` は CLI で起動できる別コマンド向けの補助機能です。

## 前提

* Go 1.25 以降
* macOS / Linux
* zsh 想定。ただし一般的な POSIX シェルでも利用可能

## 実装済み機能

* 設定ファイル `.llmshield.json` の読み込み
* `scan` による対象ファイル確認
* `hide` / `show` による退避と復元
* `status` による退避状態確認
* `run -- <command>` による退避 → CLI コマンド実行 → 復元
* manifest 保存
* dry-run
* 同時実行防止ロック
* `run` 実行中のシグナル転送と復元

## コード構成

主要ファイルの役割は次です。

* `main.go`: エントリポイントです。CLI に処理を委譲します。
* `internal/cli/cli.go`: コマンド解析、`--workspace` の解決、各サブコマンドの実行制御を担当します。
* `internal/config/config.go`: `.llmshield.json` の読み書きと、退避先ディレクトリの解決を担当します。
* `internal/manifest/manifest.go`: 退避済みファイル一覧の保存と読み込みを担当します。
* `internal/vault/vault.go`: ファイル走査、退避、復元、ロック、状態確認などの中核ロジックを担当します。
* `internal/cli/cli_test.go`: CLI 補助関数のテストです。
* `internal/config/config_test.go`: 設定読み込みと退避先解決のテストです。
* `internal/vault/vault_test.go`: 走査、退避、復元、dry-run、ロックのテストです。

処理の流れは次です。

1. `internal/cli/cli.go` が `--workspace` を受け取り、対象ワークスペースを決定する
2. `internal/config/config.go` が対象ワークスペース内の `.llmshield.json` を読む
3. `internal/vault/vault.go` が対象ファイルを走査し、退避や復元を実行する
4. `internal/manifest/manifest.go` が退避状態を記録し、`show` や `status` で参照される

## 用語

* 対象ファイル: `includes` に一致し、かつ `excludes` に一致しないファイルです。実際に退避候補になるファイルを指します。
* 退避: 対象ファイルを作業ディレクトリ外の `stash_dir` に一時的に移動することです。
* 復元: 退避したファイルを元の場所へ戻すことです。
* 除外: パターンに一致しても退避対象から外すことです。除外されたファイルは最初から移動しません。
* manifest: どのファイルをどこからどこへ移したかを記録する管理情報です。

退避と除外の違い:

* 退避は、対象になったファイルを実際に移動する処理です。
* 除外は、そもそも対象にしない条件です。

## 対象ファイルの既定値

* `.env`
* `.env.*`
* `*.pem`
* `*.key`

追加の対象や除外は `.llmshield.json` で指定できます。

## 導入方法

### 開発リポジトリでビルドする

このリポジトリで 1 回だけビルドします。

```bash
go build -o llmshield .
```

### 実行ファイルを使いやすい場所へ置く

例:

```bash
mkdir -p ~/bin
cp ./llmshield ~/bin/llmshield
```

`~/bin` に PATH が通っていない場合は、次のどちらかで使います。

* シェル設定に `export PATH="$HOME/bin:$PATH"` を追加する
* 毎回絶対パスで `~/bin/llmshield` を実行する

以降の例では `llmshield` というコマンド名で使える前提で書きます。PATH を通していない場合は `~/bin/llmshield` に読み替えてください。

## 基本方針

`llmshield` は、普段コーディングエージェントが見ている対象プロジェクトのターミナルではなく、別のターミナルから実行する想定です。

つまり、次のような使い方にします。

* ターミナル A: `llmshield` を実行する
* ターミナル B または GUI: コーディングエージェントを使う

`llmshield` は毎回 `--workspace /path/to/your-project` で対象ディレクトリを指定します。

### 運用イメージ

```mermaid
flowchart LR
    A["Terminal A<br/>llmshield を実行"] --> B["対象ワークスペース<br/>/path/to/your-project"]
    B --> C["hide<br/>機密ファイルを退避"]
    D["GUI / Terminal B<br/>コーディングエージェント"] --> B
    C --> D
    D --> E["show<br/>機密ファイルを復元"]
    E --> B
```

## 設定ファイル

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
  ],
  "stash_dir": "/tmp/llmshield"
}
```

* `includes`: 退避候補にするパターン
* `excludes`: 退避候補から外すパターン
* `stash_dir`: 退避先ディレクトリ。未指定時は `$XDG_CONFIG_HOME/llmshield/stash` または `$HOME/.config/llmshield/stash` を使用

`stash_dir` は必ず作業ディレクトリ外を指定してください。

既定の退避先イメージ:

```text
$HOME/.config/llmshield/stash/my-project-a1b2c3d4/
```

この中に manifest や退避ファイルが入ります。作業プロジェクト直下には置かれません。

### 配置イメージ

```mermaid
flowchart TB
    subgraph X["llmshield を実行する側"]
        A["~/bin/llmshield"]
        B["$HOME/.config/llmshield/stash/my-project-a1b2c3d4/"]
        B1["manifest.json"]
        B2["files/.env"]
        B3["files/config/server.key"]
        B --> B1
        B --> B2
        B --> B3
    end

    subgraph Y["対象ワークスペース"]
        C["/path/to/your-project"]
        C1[".llmshield.json"]
        C2["アプリ本体"]
        C --> C1
        C --> C2
    end

    A --> C
    C -. hide/show .-> B
```

判定順は次です。

1. `includes` に一致したファイルを候補にする
2. その中から `excludes` に一致したファイルを除外する
3. 最後に残ったファイルだけを `hide` や `run` が退避する

例:

* `includes` が `[".env", "*.key"]`
* `excludes` が `[".env.example"]`

この場合、`.env` や `server.key` は対象になり、`.env.example` は対象外です。

## GUI 版コーディングエージェントを使う手順

GUI 版のコーディングエージェントは `llmshield` から自動起動できません。通常運用は `hide` と `show` を手動で使います。

### 1. 対象ワークスペースを指定して初期設定を作る

```bash
llmshield init --workspace /path/to/your-project
```

`.gitignore` から除外候補も取り込みたい場合:

```bash
llmshield init --workspace /path/to/your-project --from-gitignore
```

これで `/path/to/your-project/.llmshield.json` が作られます。必要ならこの設定ファイルを編集して `includes` / `excludes` / `stash_dir` を調整します。

### 2. 退避対象を確認する

```bash
llmshield scan --workspace /path/to/your-project
```

実際に移動せず確認だけしたい場合:

```bash
llmshield hide --workspace /path/to/your-project --dry-run
```

### 3. エージェントを起動する前に退避する

```bash
llmshield hide --workspace /path/to/your-project
```

状態確認:

```bash
llmshield status --workspace /path/to/your-project
```

`status: hidden` なら退避中です。

### 4. GUI のコーディングエージェントを手動で使う

`llmshield` のコマンドではなく、普段どおり GUI から起動します。

### 5. 作業後に復元する

```bash
llmshield show --workspace /path/to/your-project
```

### 6. 毎回の最短手順

```bash
llmshield scan --workspace /path/to/your-project
llmshield hide --workspace /path/to/your-project
# ここで GUI のコーディングエージェントを手動起動
llmshield show --workspace /path/to/your-project
```

## コマンド一覧

* `scan --workspace <path>`: 何が退避対象になるか確認するだけです。ファイルは移動しません。
* `hide --workspace <path>`: 対象ファイルを退避します。
* `show --workspace <path>`: `hide` で退避したファイルを復元します。
* `status --workspace <path>`: 現在退避中かどうかを確認します。
* `run --workspace <path> -- <command>`: `hide` → `<command>` 実行 → `show` を 1 コマンドでまとめて実行します。

## run コマンドについて

`run` は GUI アプリ用ではなく、CLI で起動できる外部コマンド用です。

使える例:

```bash
llmshield run --workspace /path/to/your-project -- sh -c 'env | grep APP_'
```

```bash
llmshield run --workspace /path/to/your-project -- your-agent-cli
```

使えない例:

* GUI 版のコーディングエージェントを手で開く運用
* `llmshield` が終了を待てない GUI アプリ

`run` を使わない場合でも、`hide` → GUI 操作 → `show` で同じ目的は達成できます。

## dry-run

対象確認や手順確認だけ行いたい場合:

```bash
llmshield hide --workspace /path/to/your-project --dry-run
llmshield show --workspace /path/to/your-project --dry-run
llmshield run --workspace /path/to/your-project --dry-run -- sh -c 'echo hello'
```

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

## テスト内容

* 設定ファイルの読み込みと退避先バリデーション
* パターン走査と除外処理
* `hide` / `show` の往復動作
* dry-run 時に実ファイルを変更しないこと
* ロックによる同時実行防止
* `.gitignore` 読み込み補助関数

## 注意事項

* 本ツールは「機密ファイルを一時的に見えなくする」ことを目的とし、完全な秘密保護を保証するものではありません。
* ホームディレクトリ配下の資格情報や環境変数は別途対策が必要です。
