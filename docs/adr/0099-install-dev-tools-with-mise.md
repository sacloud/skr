# ADR 0099: mise が使える環境では開発ツールを mise で導入する

- Status: Accepted
- Date: 2026-12-04

## Context

`make tools` は `includes/go/common.mk` の `dev-tools` を実行し、golangci-lint、govulncheck、gosimports などの開発ツールを `$(go env GOPATH)/bin` に導入します。この場所は開発者がほかのリポジトリと共用するため、skr が必要とするバージョンへの更新が、手元の共用ツールを書き換えることになります。

一方で、手元のツールを更新しないままにすると、`go.mod` の Go バージョンより古い Go でビルドされたツールがソースを解析できず、`make lint-go` や `make vulncheck` が失敗します。失敗の原因がツールの古さにあることは、エラーメッセージから分かりにくい状態でした。

リポジトリには Go のバージョンを指定する `mise.toml` が既にあります。

## Decision

- `mise.toml` に、`dev-tools` が導入するものと同じ開発ツールを記載します。golangci-lint のバージョンは `includes/go/common.mk` の `GOLANG_CI_LINT_VERSION` に合わせます。
- `mise` コマンドが使える環境では、`make tools` は `mise install` を実行します。ツールは mise の管理領域に導入され、`GOPATH/bin` は更新しません。
- `mise` コマンドが使える環境では、Makefile が `mise bin-paths` の結果を `PATH` の先頭に追加します。シェルで mise を有効化 (`mise activate`) していなくても、`make lint-go` などのターゲットは mise で導入したツールを使います。`PATH` はレシピの実行時に評価するため、`make tools lint-go` のように同じ実行内で導入したツールも後続のターゲットから使えます。
- `mise` コマンドがない環境では、`make tools` は従来どおり `dev-tools` を実行し、`GOPATH/bin` のツールを使います。CI はこの経路を使います。
- `includes/go/common.mk` は変更しません。切り替えはリポジトリ直下の `Makefile` で行います。

## Consequences

- mise を使う開発者は、手元の共用ツールを書き換えずに、skr が必要とするバージョンのツールで lint と脆弱性チェックを実行できます。
- mise を使わない開発者の手順と挙動は変わりません。手元のツールが古い場合に失敗する点も従来と同じです。
- golangci-lint のバージョンを `mise.toml` と `includes/go/common.mk` の 2 か所で管理します。更新するときは両方を揃えます。
- mise が使える環境では、レシピの実行のたびに `mise bin-paths` を呼び出します。`mise.toml` を信頼していない (`mise trust` 未実行の) 場合は `PATH` を変更せず、`make tools` の `mise install` が信頼の確認を求めます。
- mise のグローバル設定で導入しているツールも `PATH` の先頭に加わります。

## Alternatives considered

- `dev-tools` の導入先をリポジトリ内のディレクトリに変える案: `includes/go/common.mk` の変更か、導入先を上書きする仕組みが必要になります。既にある `mise.toml` を使う方が変更が小さいため採用しません。
- `go.mod` の `tool` 指定で管理する案: ツールの依存が `go.mod` に混ざります。採用しません。
- mise を必須にする案: mise を使わない開発者と CI の手順を変える必要があります。mise がない環境の挙動を変えないことを優先します。
