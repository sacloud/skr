# AppRun Dedicated API コマンド設計

- Status: API commands implemented; live E2E and tutorial tracked in [#59](https://github.com/sacloud/skr/issues/59)
- SDK: `github.com/sacloud/sacloud-sdk-go v0.7.0`
- Related ADR: [ADR 0027](../adr/0027-apprun-dedicated-api-commands.md)

同じデプロイフローを JSON 定義ファイルから行う高レベルコマンド `skr apprun-dedicated` の設計は [AppRun Dedicated 高レベルコマンドの設計](apprun-dedicated.md) にあります。インフラの構築管理 (クラスタ作成を含む) と、バージョン作成・有効化を含む個別の操作は本書の低レベルコマンドが担います。

## コマンド構成

`skr apprun-dedicated-api` は AppRun 専有型の SDK 公開 API を直接呼び出す低レベルコマンドです。コマンド本体と SDK client の生成は `internal/apprundedicatedapi/`、CLI の登録と Runtime 接続は `internal/cli/` に置きます。認証は SDK プロファイル、または `SAKURA_ACCESS_TOKEN` と `SAKURA_ACCESS_TOKEN_SECRET` を使います。

公開コマンドは `cluster`、`application`、`version`、`auto-scaling-group`、`worker-node`、`load-balancer`、`certificate`、`service-class` のリソースに対応する35操作です。

2026-11-09 に [ADR 0074](../adr/0074-api-command-name-structure.md) の移行計画フェーズ 3 として、グループ階層を Kong の embed で展開した 1 階層の operationId 派生名に移行しました。たとえば `list-clusters`、`create-application-version`、`update-worker-node-draining` です。

各操作は SDK の公開オペレーションに対応し、階層リソースの ID は名前付きフラグまたは位置引数で指定します。ページング結果は `items` と `nextCursor` を含む JSON 形状で出力します。一覧操作の `--max-items` の既定値は 20 です。実 API は受け付ける上限を超えるページサイズを HTTP 400 で拒否するため、既定値はその範囲内に収めています。

SDK で追加されたクラスタロードバランサの参照・更新と limits の参照は CLI 未対応です。operationId 派生名の `read-cluster-load-balancer`、`patch-cluster-load-balancer`、`read-limits` として [#339](https://github.com/sacloud/skr/issues/339) で対応します。

## 入力と安全な扱い

- 複雑な作成・更新リクエストは SDK の request model を `--request` で受け付けます。入力は直接 JSON、`@path.json`、標準入力 `-` です。
- `--request` の JSON は未知のフィールドをエラーにします。入力 JSON は API のリクエストと異なる名前のフィールド (アプリケーションバージョンの環境変数は API の `env` に対して `envVars`) を持つため、typo や別名の入力が黙って失われるのを防ぎます。高レベル `skr apprun-dedicated` の定義ファイルと同じ扱いです (`docs/design/apprun-dedicated.md` の「定義ファイル」)。末尾の余分なデータもエラーにします。
- 証明書、アプリケーションバージョンの入力は秘密情報を含み得るため、`@path.json` または標準入力のみ受け付けます。リクエスト内容をコマンドライン引数へ露出しません。
- Application の作成は `--name` と `--cluster-id` を受け付けます。バージョン有効化と解除は `--active-version` または `--deactivate` のどちらか一方を指定します。
- アプリケーションバージョンの入力 JSON で `registryUsername` と `registryPassword` は省略できます。省略時は SDK の変換が API のリクエストに null を設定するため、認証なしのイメージでは入力に書く必要がありません。
- ワーカノードの draining 更新は `--draining true|false` を指定します。
- API エラーは Kong に返し、成功したような出力に変換しません。出力は共通の JSON と jq 処理を使います。

## テスト

`internal/apprundedicatedapi/commands_test.go` は sakumock の AppRun Dedicated server に対して、クラスタ、オートスケーリンググループ、ワーカノード、ロードバランサ、証明書、アプリケーション、バージョンの操作を、入力の型に値を設定して `Request` と `Call` を直接呼び出して実行します。ID の受け渡し、入力ファイル、更新と削除を検証します。秘密情報を含むリクエストのインライン指定が拒否されること、一覧のカーソルと件数の指定も同じ package で検証します。ヘルプに SDK の型名が現れないことは、CLI のモデルを走査する `internal/cli/help_test.go` で検証します。

ワーカノード一覧の出力は API 応答の `addresses` の値 (CIDR 表記を含む) を加工せず出力します。低レベルコマンドが応答を加工しない契約を `internal/apprundedicatedapi` のテストで固定し、CIDR を取り除く処理は利用者側の jq として [`docs/manual/tutorials/apprun-dedicated.md`](../manual/tutorials/apprun-dedicated.md) に記載しています。

is1b のライブ E2E は未実装です。課金を伴うライブ検証の入力、実行、安全なクリーンアップを整える作業を [#59](https://github.com/sacloud/skr/issues/59) で管理します。利用者向けチュートリアルは高レベル層と統合して [`docs/manual/tutorials/apprun-dedicated.md`](../manual/tutorials/apprun-dedicated.md) に作成済みです。

## 根拠

- [AppRun 専有型の概要](https://manual.sakura.ad.jp/cloud/apprun-dedicated/about.html)
- [クイックスタート](https://manual.sakura.ad.jp/cloud/apprun-dedicated/getting_started.html)
- [技術概要](https://manual.sakura.ad.jp/cloud/apprun-dedicated/glossary.html)
- [SDK v0.7.0 AppRun Dedicated API](https://github.com/sacloud/sacloud-sdk-go/tree/v0.7.0/api/apprun-dedicated)
