# ADR 0099: 開発ツールを mise で管理し、共通 Makefile の取り込みをやめる

- Status: Accepted
- Date: 2026-12-04

## Context

skr の Makefile は、sacloud プロダクト共通の Makefile ([sacloud/makefile](https://github.com/sacloud/makefile)) を `git subtree` で `includes/` に取り込み、`includes/go/common.mk` と `includes/go/single.mk` を `include` していました。この構成には次の問題がありました。

- sacloud/makefile はアーカイブ済みで、更新されません。skr は golangci-lint のバージョン、`vulncheck` ターゲット、`service/` 配下の独立モジュールへの対応などを `includes/` に直接書き加えており、取り込んだファイルは実質的に skr 専用になっていました。上流に追従する前提の構成だけが残り、ターゲットの定義が 3 ファイルに分かれていました。
- `make tools` (`dev-tools`) は golangci-lint、govulncheck、gosimports などの開発ツールを `$(go env GOPATH)/bin` に導入します。この場所は開発者がほかのリポジトリと共用するため、skr が必要とするバージョンへの更新が、手元の共用ツールを書き換えていました。
- 手元のツールを更新しないままにすると、`go.mod` の Go バージョンより古い Go でビルドされたツールがソースを解析できず、`make lint-go` や `make vulncheck` が失敗します。原因がツールの古さにあることは、エラーメッセージから分かりにくい状態でした。

リポジトリには Go のバージョンを指定する `mise.toml` が既にあります。

## Decision

- `includes/` を削除し、使用しているターゲット (`test`、`fmt`、`goimports`、`set-license`、`go-licenses-check`、`lint`、`lint-go`、`lint-text`、`lint-action`、`vulncheck`、`build`、`install`、`clean`) をリポジトリ直下の `Makefile` に統合します。取り込み元とライセンスは `Makefile` の冒頭に記載します。
- skr で使っていないターゲット (`testacc`、`godoc`) とツール (stringer、misspell の単体コマンド) は引き継ぎません。スペルチェックは golangci-lint の misspell リンターで行っています。
- 開発ツールとそのバージョンは `mise.toml` だけで管理します。`GOPATH/bin` に導入する `dev-tools` ターゲットは廃止します。
- `mise.toml` のツールは、すべて具体的なバージョンで固定します。`latest` は使いません。導入する時期によってツールのバージョンが変わると、手元と CI で lint の結果が食い違うためです。タグのないツール (sacloud/addlicense) は、Go の疑似バージョンで固定します。
- `make tools` は `mise install` を実行します。ツールは mise の管理領域に導入され、`GOPATH/bin` は更新しません。
- `mise` コマンドが使える環境では、Makefile が `mise bin-paths` の結果を `PATH` の先頭に追加します。シェルで mise を有効化 (`mise activate`) していなくても、`make lint-go` などのターゲットは `mise.toml` のツールを使います。`PATH` はレシピの実行時に評価するため、`make tools lint-go` のように同じ実行内で導入したツールも後続のターゲットから使えます。
- `mise` コマンドがない環境では、Makefile は `PATH` を変更しません。各ターゲットは `PATH` にあるツールをそのまま使い、`make tools` は mise の導入を案内して失敗します。`make build` と `make test` は開発ツールを必要としないため、mise がなくても動作します。
- CI の lint ジョブは [jdx/mise-action](https://github.com/jdx/mise-action) で `mise.toml` からツールを導入します。日次のテストは開発ツールを使わないため、ツールの導入手順を削除します。

## Consequences

- ターゲットの定義が `Makefile` の 1 ファイルにまとまり、ツールのバージョンは `mise.toml` の 1 か所になります。
- mise を使う開発者は、手元の共用ツールを書き換えずに、CI と同じバージョンのツールで lint と脆弱性チェックを実行できます。
- mise を使わない開発者は、`mise.toml` に記載したツールを自分で `PATH` に用意する必要があります。`make tools` による `GOPATH/bin` への導入はできなくなります。
- mise が使える環境では、レシピの実行のたびに `mise bin-paths` を呼び出します。`mise.toml` を信頼していない (`mise trust` 未実行の) 場合は `PATH` を変更せず、`make tools` の `mise install` が信頼の確認を求めます。
- mise のグローバル設定で導入しているツールも、`make` の中では `PATH` の先頭に加わります。
- CI は mise-action に依存します。アクションは SHA で固定します。
- ツールのバージョンは自動では上がりません。dependabot は `mise.toml` を更新の対象にしないため、更新するときは `mise.toml` を手で書き換えます。
- Go のマイナーバージョンを上げるときは、`mise.toml` のツールも新しい Go に対応したバージョンへ上げます。golangci-lint は配布バイナリのため、新しい Go でビルドされたリリースが必要です。`go:` で導入するツールは導入時の Go でビルドされるため、バージョンを変えない場合は手元で `mise install --force` を実行して入れ直します。CI は毎回新しく導入するため、入れ直しは不要です。
- `make test` は `TESTACC` 環境変数を空にする指定をやめます。skr には `TESTACC` を参照するテストがありません。

## Alternatives considered

- `includes/` を残し、リポジトリ直下の `Makefile` で `tools` だけを上書きする案: 上流がアーカイブ済みのため、取り込みを維持する利点がありません。golangci-lint のバージョンも `mise.toml` と `includes/go/common.mk` の 2 か所で管理することになります。採用しません。
- mise がない環境向けに `GOPATH/bin` への導入を残す案: バージョンの二重管理が残り、手元の共用ツールを書き換える経路も残ります。採用しません。
- `go.mod` の `tool` 指定で管理する案: ツールの依存が `go.mod` に混ざります。採用しません。
