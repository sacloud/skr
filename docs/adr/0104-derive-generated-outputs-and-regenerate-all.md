# ADR 0104: 生成先を設定から規約で決め、全設定を一括で再生成・検査する

- Status: Accepted
- Date: 2026-12-11

## Context

API コマンドと `internal/cli` の配線コードは `api/commands/*.json` から生成します。これまでは、設定と生成先の対応を次の場所に手で書いていました。

- 再生成のコマンド。設定ごとに `make generate-api` または `make generate-iaas-api` へ `API_CONFIG` と `API_OUTPUT` を渡します。IaaS と Ogen 系 API のどちらの入口を使うかも設定ごとに選びます ([ADR 0017](0017-separate-iaas-api-generator-command.md)、[ADR 0019](0019-generate-non-iaas-api-commands.md))。
- `Makefile` の `generate-wiring`。ドメインごとに、対象の設定と出力ファイルを 1 行ずつ記述します ([ADR 0068](0068-generate-cli-wiring.md))。
- 生成物と設定の一致を確認するテスト。設定ごと、ドメインごとにテスト関数や対象の一覧を追加します。

この構成では、設定を追加するたびに複数の場所へ登録が必要です。登録を忘れても失敗しない箇所があり、実際に一致検査の対象から漏れた設定と配線ファイルがありました。生成ファイルの命名も設定ごとに異なり、設定から生成先を特定できませんでした。

## Decision

- 生成器のモードと生成先は、設定の内容とファイル名から規約で決めます。設定ごとの指定や一覧への登録は設けません。
  - モード: `command_prefix` を持つ設定は Ogen 系 API、持たない設定は IaaS API として扱います。
  - コマンドの生成先: コマンド package のディレクトリに、設定ファイル名の `-` を `_` に置き換えた名前で出力します。`api/commands/kms-key.json` は `internal/kmsapi/kms_key_api_generated.go` になります。
  - 配線の生成先: `wiring_target` の最初の要素を小文字にした名前で `internal/cli` に出力します。`KmsAPI.Key` は `internal/cli/kmsapi_wiring_generated.go` になります。同じ最初の要素を持つ設定を 1 ファイルにまとめます。
- 再生成の入口は `cmd/apigen` と `make generate` の 1 つにします。引数なしで全設定を再生成し、どの設定にも対応しなくなった生成ファイルを削除します。`cmd/apigen-api`、`cmd/apigen-iaas`、`cmd/apigen-wiring` と、`generate-api`、`generate-iaas-api`、`generate-wiring` のターゲットは廃止します。
- 生成物と設定の一致は、`internal/apigen` の 1 つのテストが設定ディレクトリを走査して確認します。設定ごと、ドメインごとの一致テストは廃止します。
- 配線を生成する設定には `wiring_target` を必須とし、手書きの配線を使う設定には `"wiring": "handwritten"` を明示させます。どちらも指定しない設定は読み込み時にエラーにします。
- IaaS と Ogen 系 API で生成する型名と配線の形が異なる点 (ADR 0017、[ADR 0067](0067-derive-generated-type-names.md)) は変更しません。変更するのは入口と生成先の決め方だけです。

## Consequences

- 設定を追加したときに必要な作業は、設定ファイルの作成と `make generate` の実行だけになります。`Makefile` とテストへの登録は不要です。
- 生成ファイルを改名します。内容は変わりません。配線ファイルは生成ヘッダーのコメントだけが変わります。
- 設定の削除や改名で取り残された生成ファイルは、再生成で削除され、テストでも検出されます。
- 1 つの設定だけを再生成する手段はなくなります。全設定の再生成は短時間で終わり、変更のない生成ファイルの内容は変わらないため、実用上の支障はありません。
- ADR 0017 と ADR 0019 のうち、IaaS 専用入口と Ogen 系共通入口を分ける判断と、ADR 0068 のうち `Makefile` に配線の対象を記述する判断を、この ADR で置き換えます。

## Alternatives considered

- 設定に生成先のパスを記述する方法は、設定ごとに自由な名前を付けられますが、記述する項目が増え、命名のばらつきも残るため採用しませんでした。
- 生成対象の package に `//go:generate` を置く方法は、Go の標準的な仕組みですが、設定と package の対応を各 package に書く必要があり、登録箇所が残るため採用しませんでした。
- 従来の入口を残して一括再生成を追加する方法は、再生成の手段が複数になり、どれを使うかの判断が必要になるため採用しませんでした。
