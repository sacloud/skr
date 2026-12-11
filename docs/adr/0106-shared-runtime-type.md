# ADR 0106: コマンド package が受け取る Runtime を共有の型にまとめる

- Status: Accepted
- Date: 2026-12-12

## Context

コマンド package は、`--request` のデコードと出力処理を `Runtime` という構造体で CLI から受け取ります ([ADR 0045](0045-initialize-api-commands-with-constructors.md))。この型は、生成器が設定ごとに生成し、手書きの package も個別に定義していました。その結果、同じ 3 つのフィールド (`DecodeRequest`、`ValidateOutput`、`WriteOutput`) を持つ型が 81 個あり、`internal/cli` の配線とテストは同じ値を 100 か所以上で組み立てていました。未設定時の検査とエラーメッセージも package ごとに複製され、文言が揃っていませんでした。

型が設定ごとに異なっていた理由は、[ADR 0042](0042-generated-request-transform.md) で導入した入力変換 (`request_transform`、`request_input_transform`) を Runtime のフィールドとして注入していたことです。変換関数は生成コマンドと同じ package に置く規約のため、CLI から注入する必要はありません。リクエスト検証 (`request_validator`) は、同じ理由で生成コードから直接呼び出しています ([ADR 0044](0044-typed-request-validator-callbacks.md))。

新しいサービスを追加するたびに、型の定義、配線での組み立て、テスト用の組み立てを書き写す必要があり、書き写しの差が package ごとの不揃いを増やしていました。

## Decision

- `internal/core` に `Runtime` 型を 1 つ定義し、生成コードと手書きの package の両方がこの型を使います。フィールドは `DecodeRequest`、`DecodeProtectedRequest`、`ValidateOutput`、`WriteOutput` です。
- 未設定時の検査は `Runtime` のメソッド (`Decode`、`PrepareOutput`、`Output`) にまとめ、生成コードはこのメソッドを呼び出します。
- `internal/cli` は `apiRuntime()` の 1 か所で値を組み立てます。生成した配線、手書きの配線、テストはこの関数を使います。ドメイン固有の decoder を使う設定では、`apiRuntime().WithDecodeRequest(...)` で decoder だけを差し替えます。
- 入力変換は Runtime のフィールドにせず、`request_validator` と同じく、生成コードから package の関数を直接呼び出します。設定した関数が存在しない場合や型が一致しない場合は、ビルド時に検出されます。この点で ADR 0042 の接続方法を変更します。設定の書き方 (`request_transform`、`request_input_transform`) は変わりません。
- 生成器は Runtime 型を生成しません。生成型名の導出 ([ADR 0067](0067-derive-generated-type-names.md)) の対象は、コマンド、API interface、factory、操作ごとのコマンド型になります。
- CLI のコマンド、フラグ、ヘルプ、出力は変更しません。コマンドモデルのゴールデンテストで差分がないことを確認します。

共有の型に載らない追加の依存 (SDK クライアントの構築、パスワードの対話入力など) を持つ次の package は、この ADR では独自の `Runtime` を維持します: `networkingsuiteapi`、`apprundedicatedapi`、`apprundedicated`、`containerregistryapi`。これらの扱いは別の変更で検討します。

## Consequences

- サービスを追加するときに Runtime の型定義と組み立てを書く必要がなくなります。配線は `New...Commands(apiRuntime(), factory)` の形に揃います。
- 入力変換をテストで差し替えることはできなくなります。変換の順序と適用の有無は、実際の変換関数を通した入出力で検証します。
- 未設定時のエラーメッセージは共通の文言になります。これらは配線の誤りを示す内部エラーで、利用者が通常の操作で目にすることはありません。
- `DecodeRequest` を使わない package にも decoder が渡ります。使わないフィールドは参照されないため、動作は変わりません。
- コマンド package は `internal/core` に依存します。`internal/core` は `internal/cli` にもドメインの package にも依存しません。

## Alternatives considered

- 入力変換を Runtime に残し、型パラメーターで共通化する方法は、操作ごとにコマンド型とリクエスト型が異なるため型引数が設定ごとに変わり、型の数が減らないので採用しませんでした。
- 共有の型を `internal/cli` に置く方法は、コマンド package から `internal/cli` への依存が生じ、依存の向きの規約に反するため採用しませんでした。
- interface にする方法は、テストで一部の処理だけを差し替える書き方が冗長になり、既存のテストの書き換えが大きくなるため採用しませんでした。
