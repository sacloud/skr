# ADR 0114: 生成コマンドの中の手書き操作は入力の型だけを手書きにする

- Status: Accepted
- Date: 2026-12-12

## Context

`api/commands/*.json` から生成するコマンドは、入力の型と共通の実行処理 `core.Command` で構成します ([ADR 0109](0109-command-contract.md))。一方、設定で `handwritten` を指定した操作は、コマンド構造体と `Run` を手書きで持ち、生成器は `runtime` と `factory` のフィールドへ直接代入する配線を出力していました。

この配線は手書きのコマンド構造体の形に依存するため、手書きの側だけを `core.Command` へ載せ替えることができませんでした。該当する操作は 16 package に 42 個あります。

また、復号した平文のように、整形せずに標準出力へ書き出す操作があります。これらは `Run` の中で標準出力へ直接書いており、`Call` が出力する値を返す契約には収まりませんでした。

## Decision

- 設定に `handwritten_input` を追加します。指定した操作では、生成器は親コマンドの `core.Command` のフィールド、API interface のメソッド、依存の注入を出力し、入力の型 `<操作名>Input` だけを手書きにします。
- `Request` が返す型は、既定では `request_type` へのポインター、`request_type` がなければ `core.NoRequest` です。それ以外の型は `handwritten_request_type` に書きます。
- `handwritten_input` の操作には `request_input` を書けません。`--request` の扱いは、手書きの入力の型に埋め込む宣言で決まります ([ADR 0113](0113-declare-request-input.md))。
- 整形せずに書き出す値のために `core.RawOutput` を追加します。`Call` がこの型を返すと、共通の実行処理はバイト列をそのまま標準出力へ書き出します。
- 手本は `internal/kmsapi` です。現行の規約は [`AGENTS.md`](../../AGENTS.md) に記載します。

## Consequences

- 生成コードと手書きが混在する package を、package ごとに独立して載せ替えられます。
- 従来の `handwritten` は、すべての操作を載せ替えた変更で削除します。それまでは両方の指定が併存します。
- `core.RawOutput` を返す操作にも、出力オプションの事前検証は実行されます。`--query` などは検証だけされて、出力には適用されません。
- 逐次出力や、失敗時に途中までの結果を出力する操作は、この決定の対象外です。

## Alternatives considered

- **手書き操作を親コマンドから外し、手書きの親構造体に `core.Command` を並べる**: 生成器の変更は不要ですが、API interface と factory の生成から操作が外れ、同じリソースの操作が 2 つの構造体に分かれます。コマンドの並びも変わるため採用しませんでした。
- **入力の型に標準出力の書き込み先を渡す**: 入力の型が出力処理に依存し、テストで書き込み先を用意する必要が生じます。値を返す形のほうが、契約を変えずに済みます。
