---
name: apigen-iaas
description: cmd/apigen-iaas を使って IaaS API コマンドの設定を更新し、生成コードを再生成・検証するときに使用します。
---

# apigen-iaas による IaaS API コマンド生成

`cmd/apigen-iaas` を使って低レベル IaaS API コマンドを追加・変更するときに、このスキルを使用してください。IaaS 以外の Ogen 系 API には共通入口 `cmd/apigen-api` を使います。対象サービスの仕様調査やコマンド設計には [`generate-skr-api-command`](../generate-skr-api-command/SKILL.md) も適用します。生成器の機能追加では、生成器自身の実装・テストと、設定・生成結果をまとめて更新します。

入力経路、秘密情報の扱い、文書、E2E など、リポジトリ共通の規約は [`AGENTS.md`](../../../AGENTS.md) に従います。このスキルには、生成器の設定と生成物に固有の手順だけを記載します。

## 基本方針

- 生成対象の SDK 操作、入力規則、ヘルプ、ユーザー向け挙動は人が決め、設定に明記します。SDK のメソッドや型を列挙しただけでコマンドを公開しないでください。
- SDK の公開インターフェースとモデルを確認して設定し、サービス仕様は SDK ドキュメントおよび `manual.sakura.ad.jp` で裏付けます。不明な必須値やフィールドの意味を推測しないでください。
- 生成ファイルは成果物です。直接編集せず、設定または生成器を修正して再生成します。
- SDK 固有の入力変換、秘密情報の扱い、通常と異なる出力・失敗処理など、生成器が責任を持たない処理は手書きコードに残します。無理に汎用化しないでください。

## 作業手順

1. リポジトリルートから [`api-command-generation.md`](../../../docs/design/api-command-generation.md)、[ADR 0016](../../../docs/adr/0016-generate-low-level-api-commands.md)、`cmd/apigen-iaas`、`internal/apigen` と対象の設定 JSON、生成コードを確認します。関連するコマンド登録・手書きコード・テストも読みます。
2. 対象 SDK のバージョン、公開 API メソッド、リクエスト／レスポンス型、SDK の検証動作を確認します。各リクエスト値について、API 用リクエストへの変換を追い、実際に送信される API フィールドと SDK の補助入力を区別します。コマンド名、フラグ、必須値、例、サービス固有の制約は型から推測せず、根拠を確認して設定します。
3. 既存のリソース設定を最小限変更します。設定のルートには `package`、`resource`、`imports`、`operations` を指定します (ADR 0067)。IaaS 設定では生成型名 (`Commands` / `API` / `APIFactory` / `Runtime`、操作ごとの `<操作名>Command`) は導出され、設定しません。Ogen 系 API 設定では `command_prefix` を指定し、そこから生成型名を導出します。操作ごとに API メソッド、必要なリクエスト／レスポンス型、ヘルプ、リクエスト説明、必要なフラグを明記します。
4. フラグは API に送信されるリクエストフィールドと対応させます。生成器が扱うスカラー型は `string`、`bool`、`int`、`int64` です。SDK が API 用リクエストの構築前に検索・変換などに使う補助入力は、別途ユーザー向け操作として設計しない限り API フィールドのフラグにしません。IaaS API のトップレベル `Tags` 配列に限り、`name: "tags"`、`field: "Tags"`、`type: "[]string"`、`separator: ","` の組み合わせで、カンマ区切りの `--tags` フラグを生成できます。SDK の `Tags` 型に変換する場合は `conversion: "types.Tags"` を指定します。更新時に明示指定の有無を保持する必要がある任意値では `pointer: true` を使い、`Tags` がポインター型の場合も同様に設定します。必要な型変換は `conversion` に指定します。その他の配列、map、union、nullable 値、秘密情報、複雑な入力は JSON リクエストに残します。JSON 入力では `Tags` 配列を引き続き使えますが、`--request` と個別フラグの併用・マージは認めません。詳細は [ADR 0035](../../../docs/adr/0035-iaas-tags-flag.md) を参照してください。Internet・Server・Disk の Find の `--name` は、`name: "name"`、`field: "Names"`、`type: "string"`、`singleton: true` を設定し、値を分割せず1要素の `Names` に変換します。
5. SDK 呼び出し前に追加検証が必要な場合は `request_validator` に関数名を指定し、生成コマンドと同じ package に検証関数を実装します。生成コードはその関数を直接呼び出すため、関数名や引数型の不一致をビルド時に検出できます。`handwritten: true` の操作も、同じ package の検証関数を手書きハンドラーから直接呼び出します。Server Create のような明示的な反復入力には、[ADR 0042](../../../docs/adr/0042-generated-request-transform.md) の `repeated_flags` と `request_transform` を使えます。フラグ名、コマンドフィールド名、ヘルプを設定し、Runtime に生成する型付き callback を CLI 側から接続します。変換はフラグ経路のスカラー代入後、リクエスト検証前に実行し、JSON 経路には適用しません。入力の解析と固有制約はドメイン側で実装・テストし、秘密情報や任意の配列を自動的にフラグ化しないでください。IaaS の検索操作では単一の対象ゾーンを必須とし、`Zone` に `all` が渡された場合はフラグ経路と JSON 経路の両方で API 呼び出し前に拒否します。特殊な操作は `handwritten: true` とし、そのハンドラーは手書きで実装します。
6. リポジトリの設定と出力先を明示して生成します。Switch の設定と出力先は次のとおりです。

   ```console
   make generate-iaas-api API_CONFIG=api/commands/iaas-switch.json API_OUTPUT=internal/iaas/switchapi/switch_api_generated.go
   ```

   `API_CONFIG` と `API_OUTPUT` はどちらも必須です。新しいリソースでは既存の設定ファイル配置・命名規則に合わせ、出力先ディレクトリが存在することを確認します。生成後に、設定ファイルと生成ファイルの差分だけでなく、CLI 登録と手書き runtime／factory の接続も確認します。

   配線コードは [ADR 0068](../../../docs/adr/0068-generate-cli-wiring.md) に従い、`make generate-wiring` で再生成します。配線対象の設定には `wiring_target` と `sdk_factory` (IaaS は加えて `client_factory`) を記述し、`factory_arguments` を使う設定など標準パターンに合わないものには `"wiring": "handwritten"` を指定します。配線の追加・変更は `internal/cli/wiring_test.go` の生成物比較テストで検証します。
7. 生成器のロジックやテンプレートを変更した場合は、`internal/apigen` の対象テストを追加・更新し、少なくとも次を実行します。

   ```console
   go test ./internal/apigen ./cmd/apigen-iaas
   ```

   さらに生成対象パッケージと CLI の対象テストを実行します。ルートコマンド登録を変更した場合は、適用可能な範囲で CLI 全体も検証します。対象外・アクセス制限のあるファイルを回避するため全パッケージを探索せず、許可された対象パッケージを明示します。
8. コマンドを追加・変更したら、`test/e2e/<resource>/` の E2E シナリオと網羅表 (`test/e2e/command-coverage/baseline.txt`) を更新します。実環境に実行する場合は、対象サービスが利用できれば `is1b` を基本の実行先にします。
9. 新しいユーザー向け IaaS コマンドには `docs/manual/tutorials/iaas-api/` にチュートリアルを作成し、`docs/manual/README.md` から参照できるようにします。作成には [`generate-skr-api-manual`](../generate-skr-api-manual/SKILL.md) を適用します。
10. 変更した Go ファイルを `gofmt` し、再生成後に生成コードが設定と一致すること、2 回の生成結果が安定していること、対象パッケージと CLI のテスト、`git diff --check` が成功することを確認します。

## 設定と生成物の境界

[ADR 0047](../../../docs/adr/0047-minimize-cli-request-body-validation.md) に従い、本文の必須項目、値の範囲、サービス上の相関制約を CLI で重複検証しません。SDK と API に委ね、エラーを利用者へ返します。CLI の必須オプション、相互排他、ファイル・JSON・独自構文、秘密情報の入力制約は検証します。例外は `validate_zone` と、SDK が無視する Archive の未知 OSType です。EventBus の Provider 補完など、検証ではない入力処理は残します。

- 設定 JSON はコマンドの公開範囲とユーザー向け説明の根拠です。SDK の型だけでは決まらないフラグ、必須条件、ヘルプ、検証関数を明示します。
- 単一ゾーンを対象とする生成操作には `validate_zone: true` を指定します。共通検証はリクエスト構築後、`request_validator` の前に空文字列と `all` を拒否します。リソース固有の validator でゾーン検証を重複させず、手書きハンドラーでは `zones.ValidateSingleZone` を直接呼び出します。詳細は [ADR 0046](../../../docs/adr/0046-common-iaas-zone-validation.md) を参照してください。
- `request_type` がある操作は `--request` と個別フラグを併用させず、JSON とフラグの経路を混ぜません。個別フラグの必須性はフラグ経路だけに適用します。
- `response_type` がない操作は成功時に出力しません。通常と異なる SDK 操作やユーザー向け挙動を隠さないよう、設定と生成コードを対応させます。
- `Runtime` callback と SDK API factory は CLI 側で設定します。生成されたコマンド群には `New...Commands(runtime, factory)` constructor からまとめて渡し、setter による段階的な初期化は使いません。リクエスト検証関数は生成 package に置き、`request_validator` で生成コードから直接呼び出します。文字列キーによる振り分けや CLI の Runtime 検証 callback 接続は使いません。生成 package と `package main` の非公開処理を直接結び付けず、既存の callback パターンに従います。
- 生成器が新しい設定項目を扱う変更では、設定の型、検証、テンプレート、決定性・エラー経路のテスト、設計文書を一緒に見直します。既存の生成物だけを更新して生成器のテストを省略しないでください。
