# 低レベル API コマンド生成器

- Status: Implemented
- Related ADR: [ADR 0016](../adr/0016-generate-low-level-api-commands.md)、[ADR 0068](../adr/0068-generate-cli-wiring.md)、[ADR 0104](../adr/0104-derive-generated-outputs-and-regenerate-all.md)

## 目的

`cmd/apigen` は、`api/commands/*.json` に明示した SDK 操作のコマンド登録、型付き API インターフェース、操作ハンドラー、標準的なリクエスト入力と出力を Go ソースに生成します。同じ設定 JSON から `internal/cli` 配下の配線コードも生成します (ADR 0068)。生成コードはリポジトリに含め、実行時や通常のビルド時に生成器を必要としません。設定解析と共有可能な生成処理は `internal/apigen` にあります。IaaS と Ogen 系 API は生成する型名と配線の形が異なるため、生成器の内部でモードを分け、共通化できる範囲で実装を共有します。

生成器は SDK の操作を探索して公開範囲や入力の意味を決めません。対象操作、SDK メソッド名、リクエスト／レスポンス型、個別フラグ、ヘルプは設定で明示します。IaaS API コマンドは [ADR 0071](../adr/0071-iaas-api-uses-api-layer.md) に従い、`sacloud-sdk-go/api/iaas` の API 操作を直接呼び出します。IaaS の操作入力型は各 `internal/iaas/<resource>api/` package が定義し、API 層の操作引数へ変換します。設定内容は SDK の公開 API interface と API 用リクエスト型に照らして確認します。一部の更新リクエスト型は未指定値とゼロ値を区別できず、SDK がすべてのフィールドを送信するため、Internet と Server の手書き adapter は現在値を読み、未指定フィールドを保持してから API 操作を呼び出します。

## 設定と実行

設定は JSON ファイルです。たとえば、次の項目をリソースごとに記述します。

```json
{
  "package": "main",
  "resource": "example",
  "imports": {
    "example": "github.com/sacloud/example-sdk/api/example"
  },
  "operations": [
    {
      "name": "Find",
      "command_name": "find",
      "help": "項目を検索します。",
      "method": "FindWithContext",
      "request_type": "example.FindRequest",
      "response_type": "[]*example.Item",
      "flags": [
        {
          "name": "name",
          "field": "Name",
          "type": "string",
          "help": "検索する名前です。",
          "required": false
        }
      ]
    }
  ]
}
```

生成型名は設定で宣言せず、生成器がモードと操作名から導出します (ADR 0067)。IaaS は固定名 `Commands` / `API` / `APIFactory` と、操作ごとの `<操作名>Command` を導出します。Ogen 系 API は `command_prefix` (例: `"command_prefix": "Eventbus"`) から `<接頭辞>Commands` などのトップレベル型名と、操作ごとの `<接頭辞><操作名>Command` を導出します。接頭辞はドメイン package 内のエクスポート済み識別子として必須で、IaaS 設定では指定できません。利用者向け CLI 名は `command_name` で明示し、型名の表記ゆれには影響されません。

SDK のメソッドは `context.Context` と、指定した場合は `*request_type` を受け取ります。結果を返す操作には `response_type` を指定し、戻り値と `error` を出力します。`response_type` を省略した操作は `error` のみを返し、成功時に出力しません。`request_type` を省略した操作は入力なしで呼び出します。インポートの別名を含む型名は、`imports` に定義します。

Kong の既定のコマンド名で表記できない略語を含む場合は、各操作に `command_name` を指定して利用者向けの kebab-case 名を明示します。指定する場合は、すべての操作に指定し、コマンド名が重複しないようにします。省略時は Go フィールド名から Kong が生成する名前を使います。

## IaaS 以外の API ドメイン

IaaS 以外の EventBus と SimpleMQ も、同じ `cmd/apigen` から生成します。ドメイン package を共有するため、設定には `command_prefix` を記述します。たとえば次の項目は、位置引数を取る操作と値渡しのリクエストを表します。

```json
{
  "command_prefix": "Example",
  "arguments": [
    {
      "name": "id",
      "field": "ID",
      "type": "string",
      "help": "対象リソースの ID。"
    }
  ],
  "request_type": "v1.UpdateRequest",
  "request_by_value": true
}
```

`arguments` は SDK 操作の `context.Context` の後に並ぶ引数を定義します。既定では Kong の位置引数になり、`flag: true` を指定すると名前付きフラグになります。`required: true` は名前付きフラグの必須指定を表します。`factory_arguments` は各操作コマンドに共通して生成する名前付き入力と、API クライアント factory に渡す引数を定義します。SimpleMQ メッセージ API のキュー名と API キーファイルはこの方法でクライアント生成へ渡します。`request_by_value` は `request_type` をポインターではなく値で SDK 操作へ渡します。省略時はポインターで渡します。これらは SDK のメソッドシグネチャに合わせるための指定であり、操作範囲、引数の意味、ヘルプを自動推測するものではありません。

生成器が利用できることは、EventBus / SimpleMQ の全操作が生成済み、または CLI で公開済みであることを意味しません。プロバイダークラスの補完、秘密情報の扱い、独自の入力検証などは設定から意味を推測せず、対象の設計に従って手書きに残します。

SimpleMQ のキュー／メッセージコマンドは `api/commands/simplemq-queue.json` と `api/commands/simplemq-message.json` から `internal/simplemqapi/` に生成します。生成コマンドと Provider クラス補完、キュー設定のフラットなフラグ、メッセージ数と API キーの出力形状を同じ内部パッケージに置き、ルートの `package main` は CLI 登録と Runtime／SDK factory の接続を担当します。コマンド群の依存は生成された `New...Commands(runtime, factory)` constructor で一度に注入します。

EventBus のコマンドも `api/commands/eventbus.json` から `internal/eventbusapi/` に生成します。実行設定のシークレット更新 (`set-process-configuration-secret`)、Provider クラス補完、SDK クライアント生成は同じ内部パッケージの手書きコードに置きます。実行設定・スケジュール・トリガーは CommonServiceItem として統合し、`--provider-class` で種別を選択します (詳細は [api-command-operation-id-naming.md](api-command-operation-id-naming.md) を参照)。

生成器は操作名とフィールド名を Go 識別子として扱います。Kong のコマンド名は既定で Go フィールド名から生成し、略語など既定表記が適切でない場合は設定の `command_name` で明示します。フラグ型は `string`、`bool`、`int`、`int64` に加えて、IaaS API のトップレベル `Tags` 専用の `[]string`、日時の `time.Time` をサポートします。配列フラグは `name: "tags"`、`field: "Tags"`、`type: "[]string"`、`separator: ","` の組み合わせだけを受け付けます。これは配列入力全般をフラグ化するものではなく、他の配列は JSON 経路に残します。`time.Time` フラグは Kong が RFC3339 形式でデコードし、形式が不正な値は CLI の解析エラーとして拒否します。モニタリングの開始・終了日時など、API リクエストの単純なスカラー日時項目に使います。この拡張は [ADR 0066](../adr/0066-internet-monitor-router-flags.md) に記録しています。`pointer: true` は明示指定された値だけをリクエストのポインター項目へ設定します。更新時の `Tags` がポインター型なら `pointer: true` を指定し、省略時の未指定状態を維持します。`conversion` を指定すると、その型へ変換してから設定します。`required: true` はフラグ経路での指定有無を検証します。`request_validator` を指定すると、JSON／フラグからリクエストを構築した後、SDK 呼び出し前にサービス固有の検証関数を実行します。

リクエストを持つ操作では `--request` にインライン JSON または `@path.json` を指定できます。個別フラグを設定した場合は `--request` と併用できません。JSON 経路では個別フラグの必須指定を要求せず、フラグ経路では必須フラグと、少なくとも 1 つのフラグの指定を確認してから SDK を呼び出します。ゾーン必須の操作では、`--request` と個別フラグの両方が省略された実行に対して `--zone` の指定を促すメッセージを返します。検索条件なしの実行 (`--zone` のみ) は有効なため、条件フラグの不足ではなくゾーンの指定を最初に伝えます。IaaS API のトップレベル `Tags` 配列は例外として `--tags` でも指定できますが、JSON 経路での `Tags` 配列も引き続き利用でき、両経路を混在させることはできません。その他の配列、map、union、nullable 値、秘密情報など生成器の単純な型で表現しない入力は `--request` に残します。

`--request` は API の request body を表す引数です ([ADR 0085](../adr/0085-request-flag-scope.md))。query params や path params をマッピングする用途には生成しません。query params を受ける list 操作では個別フラグに入力を統一し、`no_request_flag: true` を指定して `--request` の生成を抑制します。`request_type` は SDK 呼び出しの型として必要なため残し、設定検証で `handwritten`、`request_input`、`request_input_transform`、フラグなし操作との併用を拒否します。`no_request_flag` を指定した操作は、フラグからリクエスト型を構築するだけの `Run` を生成し、JSON デコード経路と相互排他チェックを生成しません。IaaS の find は GET にリクエストボディを付けて送る API 形式のため、`FindRequest` JSON は body として維持します。

`--request` を生成する操作には、`request_input` を必ず指定します。秘密情報を含む可能性があり、インライン JSON を引数として受け付けない操作には `request_input: protected` を、含まないことを確認した操作には `request_input: plain` を指定します。`request_input` を指定できるのは、`--request` を生成する操作だけです。`request_type` のない操作、`handwritten` の操作、`no_request_flag` の操作に指定すると、設定検証でエラーになります。

`protected` の操作は `--request` を必須とし、入力値として `@path` または `-`（標準入力）だけを受け付けます。`request_optional`、`flags`、`repeated_flags` との併用は設定検証で拒否します。`plain` の操作にこの制約はなく、個別フラグと組み合わせられます。

この規則は生成器の共通設定で扱う入力を対象とします。複雑な操作を JSON 専用と機械的に決めず、主要な作業に必要な値をサービス固有の個別フラグや厳密な反復可能オプションで表現できるか検討します。独自構文を設ける場合はユーザーと合意し、サービスパッケージの実装とテスト、ヘルプ、チュートリアル、ADR、設計文書に記録します。特定サービス向けの構文を他の配列や操作へ自動的に一般化しません。

[ADR 0049](../adr/0049-internet-workflow-options.md) の単一名検索では、`name: "name"`、`field: "Names"`、`type: "string"`、`singleton: true` を指定します。Find 操作だけに許可し、`pointer`、`conversion`、`separator` との併用を拒否します。コマンドでは任意の単一文字列として受け取り、明示された場合だけ `[]string{value}` を設定します。カンマや空白を分割せず、空文字列も明示入力として保持します。複数名は JSON に残します。現在の適用対象は Internet、Server、Disk で、JSON の `Names` と同じ部分一致検索です。

IaaS の検索では、フラグと `--request` JSON のどちらでも対象ゾーンを明示します。`Zone` に `all` を指定したゾーン横断検索はサポートせず、生成コードにゾーン列挙や複数ゾーンの結果集約を含めません。

[ADR 0046](../adr/0046-common-iaas-zone-validation.md) に従い、単一ゾーンを対象とする生成操作には `validate_zone: true` を指定します。生成コードはフラグの代入・入力変換または JSON デコードの後、`request_validator` と API クライアント生成の前に `zones.ValidateSingleZone(request.Zone)` を呼び出します。空文字列と `all` を両経路で拒否し、空文字列は `Zone が必要です (--request JSON も指定できます)` と表示します。既存の必須フラグの指定有無の確認は維持します。Zone は文字列のフィールドを前提とし、型の一致は生成コードのビルドで検証します。この設定はリクエストを持つ生成操作だけで利用でき、手書きハンドラーでは共通関数を直接呼び出します。フラグ名から検証を自動推測せず、設定で有効化しない操作には検証とインポートを追加しません。

## 再生成と生成先

リポジトリルートで次を実行すると、すべての設定からコマンドと配線を再生成します ([ADR 0104](../adr/0104-derive-generated-outputs-and-regenerate-all.md))。

```console
$ make generate
```

生成器のモードと生成先は設定から規約で決まり、設定ごとの引数や `Makefile` への登録はありません。

- モード: `command_prefix` を持つ設定は Ogen 系 API、持たない設定は IaaS API として扱います。
- コマンドの生成先: コマンド package のディレクトリ (IaaS は `internal/iaas/<package>/`、Ogen 系は `internal/<package>/`) に、設定ファイル名の `-` を `_` に置き換えた名前で出力します。[`api/commands/iaas-switch.json`](../../api/commands/iaas-switch.json) は `internal/iaas/switchapi/iaas_switch_api_generated.go`、`api/commands/kms-key.json` は `internal/kmsapi/kms_key_api_generated.go` になります。
- 配線の生成先: `wiring_target` の最初の要素を小文字にした名前で `internal/cli` に出力します。`IaaSAPI.Switch` は `internal/cli/iaasapi_wiring_generated.go` になります。

再生成は、どの設定にも対応しなくなった生成ファイル (`*_api_generated.go`、`*_wiring_generated.go`) を削除します。

生成器は、不正な JSON、未知のフィールド、重複した操作名／メソッド、未対応のフラグ型、モードに合わない `command_prefix` を含む設定を受け付けず、出力は `go/format` で整形します。設定検証では、導出された Commands / API / Factory / Runtime と操作ごとの型を 1 つの名前集合へ登録して重複を拒否します。構築子 `New<Commands>` がインポートの別名と衝突しないことも、登録した名前集合に対して別途検査します。型の重複宣言でコンパイルできない生成コードを出力する前にエラーを返します。生成コードの整形だけでは設定との一致を保証しないため、全設定の再生成結果とコミット済み生成ファイルの一致を `internal/apigen` の `TestRepositoryGeneratedFilesAreUpToDate` で検証します。このテストは設定ディレクトリを走査するため、設定を追加してもテストへの登録は不要です。

## 生成するコマンドの形

生成する操作は、手書きのコマンドと同じ構成です ([ADR 0109](../adr/0109-command-contract.md))。操作ごとに入力の型 `<操作名>Input` を出力し、`Request` と `Call` を実装します。コマンドの集合は `core.Command[API, リクエスト型, 入力の型]` をフィールドに持ち、実行は共通の `Run` が担当します。操作ごとの `Run` は生成しません。

| 設定 | 生成する内容 |
|---|---|
| `request_type` なし | `Request` は `core.NoRequest` を返します。入力の型には `core.NoRequestJSON` を埋め込みます。 |
| `request_type` あり、`request_input: plain` | `core.PlainRequestFlag` を埋め込み、`DecodeRequest` で `--request` の有無と個別フラグとの排他を判定します。未知のフィールドはエラーにし、`--allow-unknown-fields` で無視できます ([ADR 0111](../adr/0111-reject-unknown-request-fields.md))。 |
| `request_input: protected` | `core.ProtectedRequestFlag` を埋め込み、JSON の直接指定を拒否します。 |
| `decoder` | `core.PlainCustomRequestFlag` (`protected` では `core.ProtectedCustomRequestFlag`) を埋め込み、設定の decoder でデコードします。未知のフィールドの扱いは decoder が決めるため、`--allow-unknown-fields` は持ちません。 |
| `no_request_flag` | `--request` を持たず、個別フラグだけからリクエストを組み立てます。入力の型には `core.NoRequestJSON` を埋め込みます。 |
| `request_input_transform` | `DecodeAdjustedRequest` で、デコードの前に入力を加工します。 |
| `request_help` | `--request` の共通のヘルプの末尾に、kong の変数 `request_help` として追加します。 |
| `factory_arguments` | `core.BindWithInput` で、入力の値から API クライアントを構築します。 |

`--request` を生成する操作では、`request_input` が必須です。`plain` はリクエストが秘密情報を含まないことの宣言、`protected` は含められることの宣言です。省略時の既定値はなく、書かない設定と、`--request` を生成しない操作に書いた設定は、どちらも検証でエラーになります ([ADR 0113](../adr/0113-declare-request-input.md))。

`request_transform`、`request_input_transform` の関数は、第 1 引数に入力の型へのポインタを受け取ります。

入力の処理を生成できない操作 (ファイルから読み込む値、列挙値への変換など) には `handwritten_input: true` を指定します。生成器は親コマンドの `core.Command` のフィールド、API interface のメソッド、依存の注入を出力し、入力の型 `<操作名>Input` は出力しません。入力の型は、生成コードと同じ package に手書きで置き、`Request` と `Call`、`--request` の扱いの宣言を実装します。`Request` が返す型は、既定では `request_type` へのポインター、`request_type` がなければ `core.NoRequest` です。それ以外の型を返す場合は `handwritten_request_type` に Go の型の式を書きます。`--request` を生成しないため、`request_input` は書けません。`factory_arguments` を持つ設定では、手書きの入力の型に `FactoryArguments` メソッドを実装し、factory の引数と同じ型の並びを返します。種別を固定する操作は、フラグを持たずに固定の値を返します。構成は `internal/kmsapi` に合わせます ([ADR 0114](../adr/0114-handwritten-input-in-generated-commands.md))。

`handwritten` の操作は、`handwritten_input` へ載せ替えるまで従来の `<操作名>Command` と `Run` を手書きで持ちます。

生成した操作の確認は、入力の型に値を設定して `Request` を直接呼び出します。生成器が出力する共通処理は `internal/apigen` と `internal/core` のテストで確認し、設定ごとのテストは、手書きの変換・検証・decoder に限ります。

## internal/cli 配下の配線コード

[ADR 0068](../adr/0068-generate-cli-wiring.md) に従い、`cmd/apigen` は同じ設定 JSON から `internal/cli` 配下の配線コードを生成します。配線対象の設定には、代入先を表す `wiring_target` (例: `"IaaSAPI.Archive"`) と、API クライアント生成式を表す `sdk_factory` (例: `"archive.New"`) を記述します。IaaS の設定では、共有クライアント生成式を `client_factory` (例: `"iaasclient.New"`) にも記述し、2 段階のクロージャで `client, err := client_factory(c.Trace)` から `sdk_factory(client)` を組み立てます。IaaS 以外の設定では `sdk_factory` を `c.Trace` で直接呼び出します。

ドメイン固有の decoder を使う設定には `decoder` (例: `"iamapi.DecodeRequest"`) を記述します。生成する操作は、同じ package にある decoder を直接呼び出します。配線は `apiRuntime().WithDecodeRequest(...)` で decoder を差し替えます。`handwritten` の操作は、`Runtime` 経由で同じ decoder を使います。省略時は `apiRuntime()` をそのまま渡します。`request_transform` を指定した操作は、transform 関数をドメイン package に置きます。生成コードが直接呼び出すため、配線での接続はありません。`factory_arguments` を持つ設定は、`factory_arguments` を引数に取る factory クロージャを生成します。`sdk_factory` は `c.Trace` に続けて `factory_arguments` を受け取る必要があります (例: `iamapi.NewUser2FAAPI(c.Trace, UserID)`)。IaaS API は `client_factory` で共有 `api/iaas.Client` を構築し、`sdk_factory` にはコマンド package の `NewAPI` を指定して API 層操作を注入します。IaaS API 用の配線とコマンド package は `sacloud-sdk-go/service/iaas` を import しません (ADR 0071)。`factory_arguments` と `client_factory` の併用は設定検証で拒否します。標準パターンに合わない設定には `"wiring": "handwritten"` を指定して配線対象から外し、手書き init に残します (例: 認証機構が別の simplemq-message)。

配線コードはドメインごとに 1 ファイルへまとめます。`initIaaSAPI` のように、`wiring_target` の最初の要素を関数名の一部にします。同一ファイルに含まれる設定の `wiring_target` は同じ最初の要素を持つ必要があり、異なる最初の要素の混在は検証で拒否します。ルート構造体、フラグ定義、`newCLI()` からの init 呼び出しは手書きのままにします。

配線を生成する設定には `wiring_target` が必須です。手書きの配線を使う設定には `"wiring": "handwritten"` を明示します。どちらも指定しない設定は読み込み時にエラーになります。配線コードも `make generate` で再生成し、設定との一致は同じテストが確認します。

## 手書きコードとの境界

[ADR 0047](../adr/0047-minimize-cli-request-body-validation.md) に従い、CLI の検証は入力経路と CLI 固有の制約を中心にします。本文の必須項目、値の範囲、サービス上の相関制約は SDK と API に委ね、`request.Validate()` の重複呼び出しは行いません。`validate_zone` と、無視される補助入力を防ぐ Archive の未知 OSType 拒否は維持します。変更項目のない更新も SDK へ渡し、そのエラーを利用者へ返します。EventBus の `Set*Provider` は入力補完なので残します。

`--request` を維持するドメインでは、デコード先の型に json タグがない場合、wire 名のキーが黙って無視されないことを単体テストで固定します。値が落ちる経路には 2 種類あります ([ADR 0085](../adr/0085-request-flag-scope.md))。wire 名キーがタグなし型に結びつかない「デコード時に落ちる」機構は `DisallowUnknownFields` でエラー化できます。デコード先の型自体にフィールドが存在しない「エンコード時に落ちる」機構は round-trip テストでのみ捉えられ、デコード結果から SDK が送信する形への変換までを検証します。実際の round-trip テストは proxylb / gslb / kms / secretmanager / IaaS find・create の各テストにあり、テストダブルやテスト用 HTTP サーバーが受信した wire body を検証します。手書きラッパー型をデコード先に使う操作では、wire 名タグ付き中間構造体による明示変換と `DisallowUnknownFields` を採用します。SDK の params 型にフィールドが追加されたときの追従漏れをエラーとして顕在化させます (iamapi の `DecodeRequest` がこの方式です)。

`--request` の JSON は、共通の入力処理では読み込みとデコードだけを行い、内容を検査しません ([ADR 0108](../adr/0108-do-not-test-framework-behavior.md))。項目の検証や補完が必要なコマンドは、ドメイン固有の decoder、`request_input_transform`、`request_validator`、手書きの入力処理のいずれかをそのコマンドの package に実装し、同じ package で単体テストします。JSON をそのまま SDK のリクエスト型へデコードして渡すだけのコマンドには、`--request` のためのテストを設けません。

生成ファイルは編集せず、設定を直して再生成します。`package` はリソース単位で指定し、コマンド、API interface、factory の型名はモードと操作名から導出します (ADR 0067)。生成コマンド package は `internal/` 配下に配置して CLI 本体から分離し、共有の型 `core.Runtime` (`internal/core`) で JSON decoder、出力の事前検証、出力処理を受け取ります。`Runtime` は生成せず、すべてのコマンド package が同じ型を使います ([ADR 0106](../adr/0106-shared-runtime-type.md))。値は `internal/cli` の `apiRuntime()` が 1 か所で組み立てます。リクエスト検証関数はコマンドと同じ package に置き、生成コードから直接呼び出します。設定した関数が存在しない場合や引数型が一致しない場合はビルド時に検出されます。[ADR 0044](../adr/0044-typed-request-validator-callbacks.md) に従い、文字列キー、`any` による振り分け、CLI の検証 callback 接続は使いません。生成されたコマンド群の `Runtime` と SDK API factory は `New...Commands(runtime, factory)` でまとめて注入し、setter による段階的な初期化を避けます。[ADR 0045](../adr/0045-initialize-api-commands-with-constructors.md) を参照してください。

[ADR 0030](../adr/0030-remove-table-output.md) に従い、出力形式は JSON のみです。`ValidateOutput func(*kong.Context) error` は結果を返す操作の API 呼び出し前にクエリを検証し、`WriteOutput func(*kong.Context, any) error` は結果全体またはクエリ結果を JSON で書き込みます。出力形式と表示用 Zone ラベルは callback に渡しません。手書きハンドラーも同じ契約に揃えます。

`request_validator` は、JSON／フラグからリクエストを構築した後、SDK 呼び出し前に実行する検証関数名です。生成コードと同じ package に関数を定義し、生成器は `ValidateRequest(request)` のように直接呼び出します。`handwritten: true` の操作も、手書きハンドラーから同じ package の検証関数を直接呼び出します。これは操作を親コマンドと型付き API インターフェースに登録しながら、コマンド構造体と `Run` ハンドラーを手書きにする指定です。これにより、標準操作と個別処理を同じコマンド階層に配置できます。

### 反復可能な入力と型付き変換

[ADR 0042](../adr/0042-generated-request-transform.md) に従い、標準処理を生成したまま、フラグ経路の入力変換だけを手書きの関数に委ねられます。操作の設定例は次のとおりです。

```json
{
  "request_transform": "TransformCreateRequest",
  "repeated_flags": [
    {
      "name": "disk",
      "field": "Disks",
      "help": "ディスク1個を指定します。繰り返し指定できます。"
    }
  ]
}
```

これは Server Create の設定の抜粋です。実際のヘルプでは対応キー、必須条件、値の形式を説明します。`repeated_flags` は `name`、`field`、`help` を持ち、コマンドに `[]string` の入力フィールドを生成します。各指定の文字列を分割・補正せず、空文字列も含めて指定順に保持します。API リクエストの同名フィールドへ直接代入する設定ではありません。反復入力の指定も `--request` と相互排他です。

`request_transform` は、生成コマンドと同じ package に置く変換関数の名前です。Server Create では、生成コードが `TransformCreateRequest(c *CreateCommand, request *server.CreateRequest) error` を直接呼び出します ([ADR 0106](../adr/0106-shared-runtime-type.md))。生成器は関数の実装を探索せず、関数がない場合や型が合わない場合はビルド時に検出されます。他の変換関数、`request_validator`、生成型名と同じ名前は拒否します。反復入力には変換を必須とし、`handwritten: true` またはリクエストのない操作では使えません。

`request_input_transform` は `--request` の生 JSON を、生成コードによるデコードの前に調整する関数の名前です。シグネチャーは `func(*CommandType, string) (string, error)` で、手書きの実装をドメイン package に置き、生成コードが直接呼び出します。SDK がデコード時に必須項目を検証する場合など、デコード後の `request_transform` では間に合わない入力補完に使います。eventbus-api では `--provider-class` の値で `--request` の `CommonServiceItem.Provider.Class` を設定するために使用します (詳細は [api-command-operation-id-naming.md](api-command-operation-id-naming.md) を参照)。

フラグ経路では必須入力の確認とスカラー値の代入後に変換し、その後で `request_validator` と API 呼び出しへ進みます。反復入力のない指定でも変換は実行します。変換エラーは API 呼び出し前に返します。JSON 経路は変換を通らず、デコード後に同じ検証関数を直接呼び出します。

生成器は `key=value` の構文、キーの意味、値の範囲、要素間の制約を扱いません。Server ではドメイン側がディスク名の補完、virtio 接続、正の整数の検証、shared NIC の位置制約を担当します。反復入力は対象操作が明示的に採用するもので、任意の配列や秘密情報をフラグ化する機構ではありません。

Switch では `find`、`read`、`create`、`update`、`delete` を生成します。すべての操作で対象ゾーンを明示し、`validate_zone: true` による共通検証で空文字列と `all` を SDK 呼び出し前に拒否します。ID や Name の検証は SDK に委ねます。`handwritten: true` を設定した操作は、親コマンドと API インターフェースに登録しながらコマンド構造体と handler を手書きにできます。SDK の provider class 設定、秘密情報の読み込み、複雑なリクエスト構築、通常と異なる出力や失敗処理は引き続き手書きの実装に残します。対象コマンドで `go test` を実行し、SDK 呼び出し、入力、出力、エラー経路を確認してから生成コードを採用します。

Server では `find`、`read`、`create`、`update`、`delete` を生成します。`create` のディスク／NIC 入力は型付き変換 callback に接続し、`boot` は `handwritten_input: true` で、入力の型 `BootInput` を手書きにします。設定は [`api/commands/iaas-server.json`](../../api/commands/iaas-server.json)、生成先は `internal/iaas/serverapi/` です。各操作では対象ゾーンを明示し、対応するフラグと JSON のどちらでも `Zone: "all"` を SDK 呼び出し前に拒否します。

Server 作成では Zone、Name、CPU、MemoryGB と単純な独立スカラー値をフラグで指定できます。IaaS のトップレベル `Tags` は `--tags` にカンマ区切りで指定できます。[ADR 0041](../adr/0041-server-repeatable-disk-and-nic-options.md) の限定例外として、反復可能な `--disk` と `--nic` でディスクと NIC を指定順に構築します。ディスクは Server 作成後に Disk API で作成・接続し、plan-id と size-gb が必須で、任意の archive-id を受け付け、virtio 接続にします。作成したディスクの情報は応答の `Disks` に出力します。サーバ作成 API の応答にディスクが含まれない場合も、CLI が実行したディスク作成の応答で補完して、作成したディスクの ID を応答から確定できるようにします。NIC は Server API の接続スイッチ入力へ変換し、upstream=shared、upstream=disconnected、または正のスイッチ ID を受け付けます。`BootAfterCreate` は Server API の Boot 操作を追加で呼び出します。service 層固有の `NoWait` は公開しません。それ以外の複雑な構成は JSON リクエストで渡し、JSON と個別フラグの併用を拒否します。

Boot は Zone と ID を必須とし、任意の user-data を `--user-data @path` または `--user-data -` で読み込みます。省略時は通常どおり起動し、インラインの user-data は拒否します。更新では単純なスカラーと `--tags` を任意フラグにし、未指定値を保持します。指定項目がない更新リクエストも SDK へ渡します。削除はディスクを既定で残し、`WithDisks` と `Force` を明示した場合だけ、それぞれ接続ディスクの削除と起動中サーバの強制停止を許可します。`Force` では起動中サーバに停止 API を送り、その後停止状態を API で確認し、停止を確認できない場合は削除しません。本文の検証は SDK と API に委ね、手書きハンドラーと CLI 独自の入力処理は `internal/iaas/serverapi/` に置きます。`internal/iaas/serverapi/` の単体テストで検証します。CLI 全体を起動するテストは置きません。

Disk では `find`、`read`、`create`、`update`、`delete` を生成します。設定は [`api/commands/iaas-disk.json`](../../api/commands/iaas-disk.json)、生成先は `internal/iaas/diskapi/` です。各検索では対象ゾーンを明示し、`--tags` でタグ条件をカンマ区切り指定できます。Create は Zone、Name、DiskPlanID、Connection、SizeGB と API 操作の引数である KMSKeyID、DedicatedStorageContractID、DistantFrom を受け付けます。Update は Zone と ID を必須とし、Name、Description、Tags、IconID、Connection を API 更新リクエストへ変換します。サービス層固有の EditParameter、OSType、NoWait、削除待機は公開しません。個別フラグと `--request` JSON は併用できず、SDK の API 操作へ入力を直接渡します。

PacketFilter では `find`、`read`、`create`、`update`、`delete` を生成します。設定は [`api/commands/iaas-packetfilter.json`](../../api/commands/iaas-packetfilter.json)、生成先は `internal/iaas/packetfilterapi/` です。`Expression` はルールの複雑な配列なので、各ルールを個別の CLI フラグにはせず、`--expressions` に JSON 配列を直接または `@path.json` で渡せる入力変換 callback を接続します。`--request` の完全な JSON 入力も維持し、両経路は併用できません。更新時の `OriginalExpressionHash` は読み取り結果の `ExpressionHash` を受け取るスカラー値です。単一ゾーンは共通処理で検証し、ID や更新内容の検証は SDK と API に委ねます。ライブ E2E はフィルタの作成・ルール更新・削除を確認しますが、NIC への適用と通信の許可／拒否は行いません。

PacketFilter のライブ E2E は、選択中プロファイルが指すプロジェクトの `is1b` を使います。実行前に対象と変更内容の承認を得て、次のコマンドを実行します。

```console
$ make build
$ ./skr config current
$ go run ./test/e2e/packetfilter --skr ./skr --confirm-is1b-live
```

作成・検索・参照・ルール更新・削除と削除後の不在をライブ環境で確認済みです。シナリオはランダムな専用名を使い、同名リソースがある場合は変更せず停止します。成功時と途中失敗時のどちらでも、今回作成したフィルタの ID、名前、説明を削除直前に照合してから後片付けします。サーバや NIC は作成・変更しません。`SKR_E2E` を設定して `go test` を実行すると `skr-e2e` プロファイルでライブ実行し、実行記録は helper が Git 管理外の `e2e-output/` 配下の Markdown に保存します。2026-10-28 にライブ E2E を実行し、作成から削除後の不在までのシナリオが成功することを確認しました。

### 読み取り専用の商品プラン API

InternetPlan、LicenseInfo、PrivateHostPlan の runner は、選択中プロファイルで商品情報を検索・参照するだけで、クラウドリソースを作成、変更、削除しません。InternetPlan と PrivateHostPlan は `is1b` で Find の先頭 ID を Read し、プランの主要項目が一致することを確認します。LicenseInfo は SDK が公開する Find のみを確認し、利用条件本文は証跡に含めません。

```console
$ make build
$ ./skr config current
$ go run ./test/e2e/iaas-product-plans --skr ./skr --confirm-read-only-live
```

runner は確認フラグを必須にします。標準出力と終了ステータスの記録先は `tmp/iaas-product-plans-api/<YYYYMMDDHHmm>/` です。SDK の HTTP トレースは認証情報や利用条件本文を含むことがあります。標準エラー出力は証跡へ記録しません。対象プロファイル名も証跡に記録される可能性があります。証跡を Git へ追加・共有しないでください。ライブ環境を使わないテストでは検索条件、ID の一致、エラー伝播を確認します。
