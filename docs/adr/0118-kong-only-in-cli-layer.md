# ADR 0118: kong への依存を internal/core と internal/cli に限定する

- Status: Accepted
- Date: 2026-12-13

## Context

kong は CLI のインターフェースです。コマンドの package (`internal/<domain>api`、`internal/iaas/<resource>api`、高レベルコマンド) の入力の型は、[ADR 0109](0109-command-contract.md) で kong に依存しない構成になり、テスト以外で kong を import する箇所は `internal/core` と `internal/cli` だけになりました。

一方、テストには kong への依存が残っていました。[ADR 0108](0108-do-not-test-framework-behavior.md) は、1 つのドメインのコマンドを確認するテストを「コマンドの構造体だけを kong に渡して実行する」と定めていたためです。4 つの package のテストが kong で引数を解析して実行するか、`core.Runtime` の引数型として `*kong.Context` を参照していました。このテストは、引数の解析や既定値など kong が担う処理も合わせて確かめることになり、ADR 0108 の「フレームワークが保証することをテストしない」という方針とも重なっていました。

## Decision

kong を import できるのは `internal/core` と `internal/cli` だけにします。テストも対象です。

- コマンドの package と `service/` 配下のモジュールは、テストを含めて kong を import しません。入力の型は構造体タグでフラグと引数を宣言するだけにします。
- 1 つのドメインのコマンドを確認するテストは、入力の型に値を設定して `Request` と `Call` を直接呼び出します。ADR 0108 のうち「コマンドの構造体だけを kong に渡して実行する」という部分を、この決定で置き換えます。
- kong のモデルを走査する確認 (ヘルプの文言の検査など) は `internal/cli` のテストに置きます。
- この規約は `test/conventions` のテストで検査します。

## Consequences

- コマンドの package のテストは、引数の文字列ではなく入力の型の値で書きます。フラグ名の誤りはコンパイルエラーになります。
- 引数の解析、`default` や `enum`、`required` などのタグの効果は、コマンドの package のテストでは確かめません。既定値に依存するロジックのテストは、既定値と同じ値を入力に設定します。
- `core.Command.Run` の流れ (リクエストの組み立てに失敗したら API クライアントを構築しないこと、構築や出力のエラーを返すことなど) は `internal/core` のテストで 1 回だけ確認し、コマンドの package ごとには確かめません。
- 構造体タグは kong の記法のままです。タグは文字列なので import の依存にはなりませんが、CLI のフレームワークを替える場合はタグの書き換えが必要です。

## Alternatives considered

- `core.Runtime` の関数の引数から `*kong.Context` をなくし、テストで `Runtime` を組み立てても kong を import しないで済むようにする方法は採用しませんでした。`Command.Run` を経由するテストは `core.Command` の動作の確かめ直しになるため、`Runtime` を組み立てるテスト自体をコマンドの package に置きません。
- kong の解析を包むテスト用の関数を `internal/core` に用意する方法は採用しませんでした。import は消えますが、コマンドの package のテストが kong の解析に依存したままになります。
