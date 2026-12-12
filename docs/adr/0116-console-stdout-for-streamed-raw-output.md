# ADR 0116: 整形しない逐次出力を Console の Stdout で受け渡す

- Status: Accepted
- Date: 2026-12-12

## Context

整形せずに書き出す値は、`Call` が `core.RawOutput` で返します ([ADR 0114](0114-handwritten-input-in-generated-commands.md))。結果の逐次出力には `core.Console` の `Emit` を使います ([ADR 0115](0115-console-for-interactive-commands.md))。

`http` コマンドは、このどちらにも収まりません。

- 応答本文を受け取りながら書き出します。本文をすべて読み終えてから返す `RawOutput` では、大きな応答をメモリに保持し、途中までの出力もできません。
- 2xx 以外の応答でも、本文を出力してからエラーを返します。`Call` がエラーを返すと、共通の実行処理は結果を出力しません。
- `Emit` は出力の整形 (`--output`、`--query`) を通すため、応答本文をそのまま書き出す用途には使えません。

`config` の `create` と `edit` は、対話入力のプロンプトを標準出力に表示しています。

## Decision

`core.Console` に `Stdout` を追加します。出力の整形を通さずに、標準出力へ逐次書き出す出力先です。

- 使うのは、結果を `RawOutput` にまとめて返せない操作に限ります。結果を 1 つ返せる操作は、従来どおり `Call` の戻り値または `RawOutput` で返します。
- 入力の型が `os.Stdout` を直接参照しない規約は維持します。テストでは `core.WithConsole` で差し替えます。
- `http` と `config` の 4 コマンド (`show`、`use`、`create`、`edit`) を `core.Command` に載せ替えます。

## Consequences

- `internal/cli` に残っていた手書きの `Run` のうち、API や profile を操作する 5 コマンドがなくなり、kong を使わずにテストできます。
- 共通の実行処理が API 呼び出し前に出力の指定を検証するため、これらのコマンドでも構文の誤った `--query` はエラーになります。構文の正しい `--query` は、従来どおり出力に適用されません。
- 整形を通さない出力の経路が `RawOutput` と `Console.Stdout` の 2 つになります。使い分けは AGENTS.md に記載します。

## Alternatives considered

- `RawOutput` に `io.Reader` を持たせる: 逐次出力はできますが、本文を出力してからエラーを返す動作を表せません。
- `http` だけ手書きの `Run` を残す: 手書きの `Run` をなくす方針の例外になり、テストに kong が必要なままです。
