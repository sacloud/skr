# シークレットマネージャーの高レベルコマンド (`skr secretmanager`)

`skr secretmanager` は、シークレットマネージャーの Vault に保管したシークレットを環境変数としてコマンドへ渡す高レベルコマンドです。

このページはコマンドの対象、構造、各サブコマンドの挙動と制約を説明するリファレンスです。Vault とシークレットを作成して値を取得する手順は [SecretManager API: シークレット保管庫を作成し、シークレットを保管・取得する](tutorials/secretmanager-api.md) を参照してください。フラグと使用例の一覧は `--help` で確認できます。

## 対象と対象外

対象は、シークレットの値を取得して環境変数に設定する次の 2 つの操作です。

- シークレットを環境変数に設定してコマンドを実行する (`exec`)
- シークレットをシェルの `export` 文として出力する (`export`)

対象外は、Vault の作成・参照・更新・削除、シークレットの作成・一覧・削除、シークレットの値をそのまま出力する操作です。これらは低レベルコマンド `skr secretmanager-api` で操作します。

## 概念

シークレットマネージャーは、シークレットを **Vault** (シークレット保管庫) に保管します。シークレットは名前で識別します。同じ名前で値を登録するたびに、新しい**バージョン**が作られます。値を取得するときは、バージョンを指定するか、省略して最新バージョンを取得します。

サービスの詳細は [シークレットマネージャー基本情報](https://manual.sakura.ad.jp/cloud/appliance/secretsmanager/index.html) を参照してください。

## コマンド一覧

| コマンド | 役割 |
| --- | --- |
| `exec` | シークレットを環境変数に設定してコマンドを実行する |
| `export` | シークレットを POSIX シェルの `export` 文として出力する |

高レベルコマンドと低レベル `skr secretmanager-api` の対応は次のとおりです。

| `skr secretmanager` の操作 | 低レベル `skr secretmanager-api` の操作 |
| --- | --- |
| `exec`、`export` | `--secret` の指定ごとに `unveil-secret` を 1 回 |

Vault ID は `skr secretmanager-api list-vaults` で確認できます。

## シークレットの指定 (`--secret`)

`exec` と `export` は、取得するシークレットを `--secret` で指定します。値はカンマ区切りの `key=value` で、複数のシークレットは `--secret` を繰り返します。

| キー | 必須 | 内容 |
| --- | --- | --- |
| `name` | 必須 | シークレット名です。 |
| `version` | 任意 | 取得するバージョン番号です。1 以上の整数で指定します。省略すると最新バージョンを取得します。 |
| `json` | 任意 | `true` を指定すると、値を JSON オブジェクトとして解析し、キーごとに環境変数へ展開します。`true` または `false` を指定します。 |
| `prefix` | 任意 | 環境変数名の先頭に付ける文字列です。 |

値は字義どおりに扱います。カンマは要素の区切りのため、カンマを含むシークレット名と prefix は指定できません。

### 環境変数名

環境変数名は次の規則で決まります。

1. `prefix` とシークレット名を連結します。`json=true` の場合は、シークレット名の代わりに JSON オブジェクトの各キーを使います。
2. 英数字とアンダースコア以外の文字をアンダースコアに置き換えます。
3. 大文字にします。

| `--secret` の指定 | シークレットの値 | 設定される環境変数 |
| --- | --- | --- |
| `name=db-password` | `VALUE` | `DB_PASSWORD=VALUE` |
| `name=api.key,prefix=app-` | `VALUE` | `APP_API_KEY=VALUE` |
| `name=db-credentials,json=true` | `{"host":"db.example.com","port":5432}` | `HOST=db.example.com`、`PORT=5432` |
| `name=db-credentials,json=true,prefix=DB_` | `{"host":"db.example.com","port":5432}` | `DB_HOST=db.example.com`、`DB_PORT=5432` |

### JSON オブジェクトの展開

`json=true` を指定したシークレットの値は、JSON オブジェクトである必要があります。キーの値は文字列、数値、真偽値を受け付けます。数値は JSON の表記のまま、真偽値は `true` または `false` の文字列として環境変数に設定します。オブジェクト、配列、null の値は展開できません。

## `exec`

```
skr secretmanager exec --vault-id VAULT_ID --secret KEY=VALUE,... [--secret ...] -- COMMAND [ARGS...]
```

`--secret` で指定したシークレットを取得し、環境変数に設定して `COMMAND` を実行します。`COMMAND` と引数は、skr のフラグと区別するため `--` の後ろに指定します。

```console
$ skr secretmanager exec --vault-id "$VAULT_ID" \
    --secret name=db-password \
    --secret name=db-credentials,json=true,prefix=DB_ \
    -- ./my-app --port 8080
```

挙動は次のとおりです。

- `COMMAND` は現在の環境変数を引き継ぎます。シークレットと同名の環境変数がある場合は、シークレットの値で置き換えます。
- `COMMAND` の終了コードがそのまま終了コードになります。標準入力、標準出力、標準エラー出力も `COMMAND` にそのまま渡します。
- Linux と macOS では、skr のプロセスを `COMMAND` へ置き換えます。Windows では `COMMAND` を子プロセスとして実行し、終了を待ちます。
- `--secret` の指定の誤りと、実行できない `COMMAND` は、シークレットの取得前にエラーとして検出します。シークレットの取得が失敗した場合は `COMMAND` を実行しません。
- シークレットの値は、標準出力と標準エラー出力のどちらへも出力しません。

`COMMAND` には認証に使う環境変数 (`SAKURA_ACCESS_TOKEN` など) も引き継がれます。`COMMAND` に渡したくない環境変数がある場合は、`env -u NAME COMMAND` のように `COMMAND` 側で取り除いてください。

## `export`

```
skr secretmanager export --vault-id VAULT_ID --secret KEY=VALUE,... [--secret ...]
```

`--secret` で指定したシークレットを取得し、POSIX シェルの `export` 文として標準出力へ出力します。出力は環境変数名の昇順です。

```console
$ skr secretmanager export --vault-id "$VAULT_ID" --secret name=db-credentials,json=true,prefix=DB_
export DB_HOST='db.example.com'
export DB_PORT='5432'
```

現在のシェルに環境変数を設定するには、出力を `eval` で評価します。

```console
$ eval "$(skr secretmanager export --vault-id "$VAULT_ID" --secret name=db-password)"
```

挙動と制約は次のとおりです。

- 値は単一引用符で囲みます。値に含まれる単一引用符はエスケープするため、空白、改行、記号を含む値もそのまま設定できます。
- 出力は `sh`、`bash`、`zsh` などの POSIX 互換シェル向けです。
- `--query` と `--query-raw` には対応しません。指定するとエラーになります。
- いずれかのシークレットの取得に失敗した場合は、何も出力せずエラーになります。
- 出力には秘密情報が含まれます。ファイルへのリダイレクトや端末への表示は避け、`eval` での評価に使ってください。シェルの変数や履歴に値を残したくない場合は `exec` を使ってください。

## エラーと対処

- `--secret: 各要素は空でない key=value 形式で指定してください` — `--secret db-password` のようにシークレット名だけを指定しています。`--secret name=db-password` の形式で指定してください。
- `--secret: 未対応のキーです` — 指定できるキーは `name`、`version`、`json`、`prefix` です。
- `シークレット "NAME" の取得に失敗しました` — Vault ID、シークレット名、バージョン番号を確認してください。シークレットの一覧は `skr secretmanager-api list-vault-secrets VAULT_ID` で確認できます。
- `環境変数名 NAME が重複しています` — 複数の指定が同じ環境変数名になっています。`prefix` を指定して区別してください。
- `環境変数名 "NAME" は使用できません` — 環境変数名が数字で始まるなど、環境変数名として使えません。`prefix` を指定してください。
- `値を JSON オブジェクトとして解析できません` — `json=true` を指定したシークレットの値が JSON オブジェクトではありません。値を確認するか、`json=true` を外してください。
- `コマンド "COMMAND" を実行できません` — `COMMAND` が `PATH` にないか、実行権限がありません。
