# Changelog

## [v0.6.0](https://github.com/sacloud/skr/compare/v0.5.1...v0.6.0) - 2026-12-15

### 🚀 Changes
- mise.toml と go.mod の Go を 1.27.5 に上げる by @tokuhirom in https://github.com/sacloud/skr/pull/349
- tests.yaml の lint-go ジョブから govulncheck を独立ジョブに切り出す by @tokuhirom in https://github.com/sacloud/skr/pull/351
- build: sakumock を v0.17.0 に更新し、sacloud-sdk-go v0.9.0 の新 API に適応する by @tokuhirom in https://github.com/sacloud/skr/pull/348
- apprun-dedicated create-cluster の待受ポート照合を順序非依存にする by @tokuhirom in https://github.com/sacloud/skr/pull/353
- TestRunnerHeredocCommand を wc に依存しない形に修正する by @tokuhirom in https://github.com/sacloud/skr/pull/354
- 生成先を設定から規約で決め、全設定を一括で再生成・検査する (ADR 0104) by @fujiwara in https://github.com/sacloud/skr/pull/356
- AGENTS.md と Skill から個別の ADR への参照をなくす (ADR 0105) by @fujiwara in https://github.com/sacloud/skr/pull/357
- コマンド package の Runtime を共有の型 core.Runtime にまとめる (ADR 0106) by @fujiwara in https://github.com/sacloud/skr/pull/358
- 引数なしの make をビルドだけにする by @fujiwara in https://github.com/sacloud/skr/pull/359
- ヘルプは 1 つ下の階層だけを一覧にし、最上位をグループに分ける (ADR 0107) by @fujiwara in https://github.com/sacloud/skr/pull/360
- フレームワークに従えば満たされることを確かめるテストを削除する (ADR 0108) by @fujiwara in https://github.com/sacloud/skr/pull/362
- main を取り込み、コマンドモデルの照合を削除する by @fujiwara in https://github.com/sacloud/skr/pull/361
- コマンドを入力の型と共通の実行処理で構成する (ADR 0109) by @fujiwara in https://github.com/sacloud/skr/pull/363
- ライブ E2E をリリース前と SDK 更新時に実行する (ADR 0110) by @fujiwara in https://github.com/sacloud/skr/pull/364
- main を取り込む (#362、#364) by @fujiwara in https://github.com/sacloud/skr/pull/365
- gslbapi を入力の型と共通の実行処理に載せ替える by @fujiwara in https://github.com/sacloud/skr/pull/366
- --request の未知のフィールドをエラーにする (ADR 0111) by @fujiwara in https://github.com/sacloud/skr/pull/368
- localrouterapi を入力の型と共通の実行処理に載せ替える by @fujiwara in https://github.com/sacloud/skr/pull/369
- proxylbapi を入力の型と共通の実行処理に載せ替える by @fujiwara in https://github.com/sacloud/skr/pull/370
- 生成する API コマンドを入力の型と共通の実行処理に載せ替える by @fujiwara in https://github.com/sacloud/skr/pull/371
- 高レベルコマンドの手本として eventbus を共通の実行処理に載せ替える by @fujiwara in https://github.com/sacloud/skr/pull/372
- --request の扱いの宣言を型で必須にする by @fujiwara in https://github.com/sacloud/skr/pull/373
- 生成コマンドの中の手書き操作を入力の型だけ手書きにできるようにする by @fujiwara in https://github.com/sacloud/skr/pull/374
- nfs を入力の型と共通の実行処理に載せ替える by @fujiwara in https://github.com/sacloud/skr/pull/375
- object-storage-api を入力の型と共通の実行処理に載せ替える by @fujiwara in https://github.com/sacloud/skr/pull/376
- networking-suite-api を入力の型と共通の実行処理に載せ替える by @fujiwara in https://github.com/sacloud/skr/pull/378
- apprun-dedicated-api を入力の型と共通の実行処理に載せ替える by @fujiwara in https://github.com/sacloud/skr/pull/379
- container-registry-api を入力の型と共通の実行処理に載せ替える by @fujiwara in https://github.com/sacloud/skr/pull/377
- 利用者とのやり取りを Console で受け渡し、simplemq の手書きの Run をなくす by @fujiwara in https://github.com/sacloud/skr/pull/380
- iam-api の手書き操作を入力の型に載せ替える by @fujiwara in https://github.com/sacloud/skr/pull/382
- security-control-api の手書き操作を入力の型に載せ替える by @fujiwara in https://github.com/sacloud/skr/pull/384
- iaas-api の icon と database の手書き操作を入力の型に載せ替える by @fujiwara in https://github.com/sacloud/skr/pull/386
- iaas-api の zone・region・product license・server boot の手書き操作を入力の型に載せ替える by @fujiwara in https://github.com/sacloud/skr/pull/387
- secretmanager-api と service-endpoint-gateway-api の手書き操作を入力の型に載せ替える by @fujiwara in https://github.com/sacloud/skr/pull/388
- workflows-api の手書き操作を入力の型に載せ替える by @fujiwara in https://github.com/sacloud/skr/pull/381
- simplemq-api の手書き操作を入力の型に載せ替える by @fujiwara in https://github.com/sacloud/skr/pull/383
- monitoring-suite-api の手書き操作を入力の型に載せ替える by @fujiwara in https://github.com/sacloud/skr/pull/385
- secretmanager を入力の型と共通の実行処理に載せ替える by @fujiwara in https://github.com/sacloud/skr/pull/389
- 種別を固定する手書き操作を入力の型に載せ替える by @fujiwara in https://github.com/sacloud/skr/pull/390
- 載せ替え後のレビュー指摘に対応する (database のヘルプ、icon の検索条件のテスト) by @fujiwara in https://github.com/sacloud/skr/pull/391
- apprun-dedicated の高レベルコマンドを入力の型と共通の実行処理に載せ替える by @fujiwara in https://github.com/sacloud/skr/pull/392
- http と config を入力の型と共通の実行処理に載せ替える by @fujiwara in https://github.com/sacloud/skr/pull/393
- 生成器から従来の handwritten 指定と、使われない Runtime のデコードを削除する by @fujiwara in https://github.com/sacloud/skr/pull/395
- 手書きの Run をなくし、規約のテストで検査する by @fujiwara in https://github.com/sacloud/skr/pull/394
- 秘密情報を含められる --request で、JSON の直接指定を受け付けない by @fujiwara in https://github.com/sacloud/skr/pull/396
- 日次の CI で Windows のビルドと動作を確認し、リリース PR でも実行する by @fujiwara in https://github.com/sacloud/skr/pull/397
- IaaS プラン系 5 package の検索条件の処理を共有する by @fujiwara in https://github.com/sacloud/skr/pull/398
- 秘密情報のファイル読み込みを共通化する by @fujiwara in https://github.com/sacloud/skr/pull/399
- --request の読み込みとデコードを共通の実装にまとめる by @fujiwara in https://github.com/sacloud/skr/pull/402
- 標準入力を読み込む項目を 1 回の実行で 1 つに制限する by @fujiwara in https://github.com/sacloud/skr/pull/403
- internal/cli の CLI 起動テストを整理する by @fujiwara in https://github.com/sacloud/skr/pull/404
- test ジョブのビルドキャッシュを専用のキーで保存・復元する by @fujiwara in https://github.com/sacloud/skr/pull/405
- 設計文書の古い記述を現在の構成に合わせる by @fujiwara in https://github.com/sacloud/skr/pull/406
- コマンドの package のテストから kong への依存をなくす by @fujiwara in https://github.com/sacloud/skr/pull/407
- 設定の required を SDK 同梱の OpenAPI の定義と照合する by @fujiwara in https://github.com/sacloud/skr/pull/408
- サービス追加を定型化するための内部構造のリファクタ (feature branch) by @fujiwara in https://github.com/sacloud/skr/pull/355
- dependabot のバージョン更新 PR を評価するスキルを追加 by @tokuhirom in https://github.com/sacloud/skr/pull/411
- gomod の dependabot 更新にも cooldown を設定 by @tokuhirom in https://github.com/sacloud/skr/pull/412
- SecretFile のテストを Windows でも実行できるようにする by @tokuhirom in https://github.com/sacloud/skr/pull/413
### 📦 Dependency Updates
- go: bump golang.org/x/term from 0.48.0 to 0.49.0 by @dependabot[bot] in https://github.com/sacloud/skr/pull/409
- ci: bump jdx/mise-action from 5.5.0 to 5.6.0 by @dependabot[bot] in https://github.com/sacloud/skr/pull/410

## [v0.5.1](https://github.com/sacloud/skr/compare/v0.5.0...v0.5.1) - 2026-12-08

### 🚀 Changes
- GoReleaser のリリースノートを GitHub 生成 API に切り替える by @tokuhirom in https://github.com/sacloud/skr/pull/345

## [v0.5.0](https://github.com/sacloud/skr/compare/v0.4.0...v0.5.0) - 2026-12-08

### 🚀 Changes
- 開発ツールを mise で管理し、共通 Makefile の取り込みをやめる by @fujiwara in https://github.com/sacloud/skr/pull/305
- 開発フローの規約を減らす by @fujiwara in https://github.com/sacloud/skr/pull/307
- ADR 0058 を Superseded にする by @tokuhirom in https://github.com/sacloud/skr/pull/310
- 高レベルコマンド skr secretmanager exec / export を追加する by @fujiwara in https://github.com/sacloud/skr/pull/304
- #304 の文書を ADR 0101 の規約に追従させる by @tokuhirom in https://github.com/sacloud/skr/pull/311
- SimpleMQ の高レベルコマンド send / receive を追加 by @fujiwara in https://github.com/sacloud/skr/pull/306
- #306 の文書を規約に追従させ、ライブ検証の結果を反映する by @tokuhirom in https://github.com/sacloud/skr/pull/312
- 検証状況の記録を網羅表に一本化する (ADR 0102) by @tokuhirom in https://github.com/sacloud/skr/pull/313
- 未対応作業の管理を GitHub Issues に移行し PLAN.md を廃止する (ADR 0103) by @tokuhirom in https://github.com/sacloud/skr/pull/343
- sacloud-sdk-go v0.8.0 と sakumock v0.16.1 への追従 by @tokuhirom in https://github.com/sacloud/skr/pull/344
### 📦 Dependency Updates
- go: bump github.com/sacloud/sakumock from 0.15.0 to 0.15.1 by @dependabot[bot] in https://github.com/sacloud/skr/pull/301
- go: bump github.com/golang-jwt/jwt/v5 from 5.3.1 to 5.4.0 by @dependabot[bot] in https://github.com/sacloud/skr/pull/303
- go: bump github.com/sacloud/sakumock from 0.15.1 to 0.16.1 by @dependabot[bot] in https://github.com/sacloud/skr/pull/309

## [v0.4.0](https://github.com/sacloud/skr/compare/v0.3.0...v0.4.0) - 2026-11-24

### 🚀 Changes
- skr dns-api で DNS ゾーンとレコードを操作できるようにする by @tokuhirom in https://github.com/sacloud/skr/pull/289
- monitoring-suite-api のコマンド群を追加する by @tokuhirom in https://github.com/sacloud/skr/pull/291
- nfs-api コマンドを追加する by @tokuhirom in https://github.com/sacloud/skr/pull/292
- sacloud-sdk-go を dependabot の対象から外し、更新手順をスキルとして整理する by @tokuhirom in https://github.com/sacloud/skr/pull/295
- sakumock v0.15.0 で解消した差分に対応するワークアラウンドを撤去する by @tokuhirom in https://github.com/sacloud/skr/pull/298
- PLAN.md の IaaS リソース候補に SDK 定義から確認した説明を追記する by @tokuhirom in https://github.com/sacloud/skr/pull/297
- PLAN.md に vpcrouter を次の対応対象として明記し、nosql を見送りとして記載する by @tokuhirom in https://github.com/sacloud/skr/pull/299
- ゾーン必須の IaaS 操作で入力なし実行に --zone の指定を促すメッセージを返す by @tokuhirom in https://github.com/sacloud/skr/pull/300
### 📦 Dependency Updates
- go: bump github.com/sacloud/sacloud-sdk-go from 0.7.0 to 0.7.1 by @dependabot[bot] in https://github.com/sacloud/skr/pull/293
- go: bump github.com/sacloud/sakumock from 0.14.0 to 0.15.0 by @dependabot[bot] in https://github.com/sacloud/skr/pull/294
- ci: bump actions/setup-go from 7.0.0 to 7.1.0 by @dependabot[bot] in https://github.com/sacloud/skr/pull/296

## [v0.3.0](https://github.com/sacloud/skr/compare/v0.2.2...v0.3.0) - 2026-11-19

### 🚀 Changes
- グローバル --query-raw フラグを追加し、チュートリアルの jq 依存を解消する by @tokuhirom in https://github.com/sacloud/skr/pull/278
- チュートリアルスクリプトの実行検証 harness を追加する (ADR 0088) by @tokuhirom in https://github.com/sacloud/skr/pull/280
- チュートリアル harness で eventbus.md を sakumock に対して実行する by @tokuhirom in https://github.com/sacloud/skr/pull/281
- apprun-dedicated のインフラライフサイクル 3 コマンドを live に更新する by @tokuhirom in https://github.com/sacloud/skr/pull/282
- チュートリアル harness で simplemq-api.md を sakumock に対して実行する by @tokuhirom in https://github.com/sacloud/skr/pull/283
- Workflows API コマンド群を追加する by @tokuhirom in https://github.com/sacloud/skr/pull/284
- sakumock と sakumockiaas の差分管理を別ファイルに分離する by @tokuhirom in https://github.com/sacloud/skr/pull/285
- IaaS のローカル mock の not-found を SDK の APIError に合わせる by @tokuhirom in https://github.com/sacloud/skr/pull/286
- API 生成器の生成型名の衝突検査を名前集合の登録として明示する by @tokuhirom in https://github.com/sacloud/skr/pull/287
- skr apprun-dedicated に create-cluster を追加する (#266) by @tokuhirom in https://github.com/sacloud/skr/pull/288

## [v0.2.2](https://github.com/sacloud/skr/compare/v0.2.1...v0.2.2) - 2026-11-17

### 🚀 Changes
- local-router-api: ローカルルータ API コマンドを追加 by @tokuhirom in https://github.com/sacloud/skr/pull/268
- apprun-dedicated: チュートリアルのノード IP 取得を CIDR 表記に対応 by @tokuhirom in https://github.com/sacloud/skr/pull/270
- --request を request body 用に限定し、list 操作は個別フラグに統一 by @tokuhirom in https://github.com/sacloud/skr/pull/271
- --request の round-trip テストを追加し、wire までの変換を固定する by @tokuhirom in https://github.com/sacloud/skr/pull/272
- トレースと秘密情報の方針を注意喚起に統一する by @tokuhirom in https://github.com/sacloud/skr/pull/273
- IAM の SDK 提案を取りやめ、skr 内部で完結させる方針を記録する by @tokuhirom in https://github.com/sacloud/skr/pull/275
- --request を受け付ける全コマンドに単体テストを要求するルールを導入する by @tokuhirom in https://github.com/sacloud/skr/pull/276
- sacloud-sdk-go v0.7.0 を取り込む by @tokuhirom in https://github.com/sacloud/skr/pull/277

## [v0.2.1](https://github.com/sacloud/skr/compare/v0.2.0...v0.2.1) - 2026-11-13

### 🚀 Changes
- ADR 0082, 0083: 高レベルコマンドの待機オプションと AppRun Dedicated ライフサイクルスケルトン by @tokuhirom in https://github.com/sacloud/skr/pull/258
- apprun-dedicated: インフラライフサイクル操作をサービス層に追加 by @tokuhirom in https://github.com/sacloud/skr/pull/259
- apprun-dedicated: インフラライフサイクル高レベルコマンドと E2E・マニュアルを追加 by @tokuhirom in https://github.com/sacloud/skr/pull/263
- apprun-dedicated: 待機オプションを negatable な --wait 単一フラグに変更 by @tokuhirom in https://github.com/sacloud/skr/pull/264
- apprun-dedicated: ワーカノード待機条件を Status ベースに修正し E2E の後片付けを強化 by @tokuhirom in https://github.com/sacloud/skr/pull/265
### 📦 Dependency Updates
- go: bump golang.org/x/term from 0.47.0 to 0.48.0 by @dependabot[bot] in https://github.com/sacloud/skr/pull/261
- go: bump github.com/sacloud/sacloud-sdk-go from 0.5.0 to 0.6.0 by @dependabot[bot] in https://github.com/sacloud/skr/pull/262

## [v0.2.0](https://github.com/sacloud/skr/compare/v0.1.0...v0.2.0) - 2026-11-12

### 🚀 Changes
- Go 1.27.4 に更新 by @tokuhirom in https://github.com/sacloud/skr/pull/230
- EventBus の高レベルコマンド skr eventbus と service 層の独立モジュール化 by @tokuhirom in https://github.com/sacloud/skr/pull/227
- docs: AppRun Dedicated 高レベルデプロイフローコマンドの設計 by @tokuhirom in https://github.com/sacloud/skr/pull/231
- AppRun 専有型の service 層 (service/apprun-dedicated-service-go) を追加 by @tokuhirom in https://github.com/sacloud/skr/pull/232
- AppRun 専有型の高レベルコマンド skr apprun-dedicated を追加 by @tokuhirom in https://github.com/sacloud/skr/pull/233
- diff の hunk 統合条件を GNU diff の unified 形式に合わせる by @tokuhirom in https://github.com/sacloud/skr/pull/234
- AppRun 専有型高レベルコマンドのライブ E2E を追加 by @tokuhirom in https://github.com/sacloud/skr/pull/235
- apprun-dedicated-api の一覧操作の max-items 既定値を 20 に変更 by @tokuhirom in https://github.com/sacloud/skr/pull/236
- deploy と rollback の反映待ちで要求されたコンテナ数を確認する by @tokuhirom in https://github.com/sacloud/skr/pull/248
- deploy が反映待ちで失敗してもアプリケーションを後片付けする by @tokuhirom in https://github.com/sacloud/skr/pull/244
- apprun-dedicated の --wait-timeout を待機中の API 呼び出しにも適用する by @tokuhirom in https://github.com/sacloud/skr/pull/245
- apprun-dedicated-api のヘルプから SDK 内部型名を除く by @tokuhirom in https://github.com/sacloud/skr/pull/243
- AppRun 専有型のチュートリアルを追加 by @tokuhirom in https://github.com/sacloud/skr/pull/242
- AppRun 専有型チュートリアルの実行順と成功条件を明確にする by @tokuhirom in https://github.com/sacloud/skr/pull/249
- http コマンドにシグナルによるキャンセル伝播を追加 by @tokuhirom in https://github.com/sacloud/skr/pull/250
- AppRun 専有型の高レベルコマンドにユーザーズマニュアルを追加 by @tokuhirom in https://github.com/sacloud/skr/pull/252
- EventBus のユーザーズマニュアルを追加する by @tokuhirom in https://github.com/sacloud/skr/pull/253
### 📦 Dependency Updates
- go: bump github.com/sacloud/sakumock from 0.13.1-0.20261106064007-b549aa2fc6d3 to 0.14.0 by @dependabot[bot] in https://github.com/sacloud/skr/pull/228
- ci: bump docker/login-action from 4.7.0 to 4.8.0 by @dependabot[bot] in https://github.com/sacloud/skr/pull/246

## [v0.1.0](https://github.com/sacloud/skr/compare/v0.0.7...v0.1.0) - 2026-11-10

### 🚀 Changes
- API コマンド名を operationId から機械派生する方針を ADR と design doc に記録する by @tokuhirom in https://github.com/sacloud/skr/pull/205
- operationId 機械派生の移行フェーズ 1 として CI と baseline を導入する by @tokuhirom in https://github.com/sacloud/skr/pull/207
- simplemq-api のコマンド名を operationId 派生名に移行する (フェーズ 2) by @tokuhirom in https://github.com/sacloud/skr/pull/208
- simplemq-api の operationId 派生名でライブ E2E を再実行した結果を記録する by @tokuhirom in https://github.com/sacloud/skr/pull/209
- kms-api のコマンド名を operationId 派生名に移行する (フェーズ 3) by @tokuhirom in https://github.com/sacloud/skr/pull/210
- kms-api の operationId 派生名でライブ E2E を再実行した結果を記録する by @tokuhirom in https://github.com/sacloud/skr/pull/211
- secretmanager-api のコマンド名を operationId 派生名に移行する (フェーズ 3) by @tokuhirom in https://github.com/sacloud/skr/pull/212
- secretmanager-api の operationId 派生名でライブ E2E を再実行した結果を記録する by @tokuhirom in https://github.com/sacloud/skr/pull/213
- CI の不要なツール準備を削除 by @tokuhirom in https://github.com/sacloud/skr/pull/216
- security-control-api のコマンド名を operationId 派生名に移行する (フェーズ 3) by @tokuhirom in https://github.com/sacloud/skr/pull/215
- service-endpoint-gateway-api のコマンド名を operationId 派生名に移行する (フェーズ 3) by @tokuhirom in https://github.com/sacloud/skr/pull/217
- networking-suite-api のコマンド名を operationId 派生名に移行する (フェーズ 3) by @tokuhirom in https://github.com/sacloud/skr/pull/218
- eventbus-api のコマンド名を operationId 派生名に移行する (フェーズ 3) by @tokuhirom in https://github.com/sacloud/skr/pull/219
- apprun-api のコマンド名を operationId 派生名に移行する (フェーズ 3) by @tokuhirom in https://github.com/sacloud/skr/pull/220
- simple-notification-api のコマンド名を operationId 派生名に移行する (フェーズ 3) by @tokuhirom in https://github.com/sacloud/skr/pull/221
- object-storage-api のコマンド名を operationId 派生名に移行する (フェーズ 3) by @tokuhirom in https://github.com/sacloud/skr/pull/222
- apprun-dedicated-api のコマンド名を operationId 派生名に移行する (フェーズ 3) by @tokuhirom in https://github.com/sacloud/skr/pull/223
- iam-api のコマンド名を operationId 派生名に移行する (フェーズ 3) by @tokuhirom in https://github.com/sacloud/skr/pull/224
- ADR 0074 の移行を完了し baseline 機構を廃止する by @tokuhirom in https://github.com/sacloud/skr/pull/225
### 📦 Dependency Updates
- ci: bump Songmu/tagpr from 1.21.4 to 1.22.0 by @dependabot[bot] in https://github.com/sacloud/skr/pull/226

## [v0.0.7](https://github.com/sacloud/skr/compare/v0.0.6...v0.0.7) - 2026-11-06

### 🚀 Changes
- sacloud-sdk-go を v0.5.0 に更新する by @tokuhirom in https://github.com/sacloud/skr/pull/203

## [v0.0.6](https://github.com/sacloud/skr/compare/v0.0.5...v0.0.6) - 2026-11-06

### 🚀 Changes
- kms-api コマンドを追加 by @tokuhirom in https://github.com/sacloud/skr/pull/184
- object-storage 暗号化シナリオをテスト専用 KMS キーで実行 (#141) by @tokuhirom in https://github.com/sacloud/skr/pull/186
- secretmanager 対応を追加 by @tokuhirom in https://github.com/sacloud/skr/pull/187
- Server チュートリアルのアーカイブとディスクプラン選択を簡潔にする by @tokuhirom in https://github.com/sacloud/skr/pull/188
- service-endpoint-gateway-api のコマンド、ライブ E2E とチュートリアルを追加 by @tokuhirom in https://github.com/sacloud/skr/pull/190
- iaas-api database コマンドを追加 by @tokuhirom in https://github.com/sacloud/skr/pull/191
- iaas-api database を api 層経由に変更し review 指摘に対応 by @tokuhirom in https://github.com/sacloud/skr/pull/192
- iaas-api を API 層経由に移行する by @tokuhirom in https://github.com/sacloud/skr/pull/196
- proxylb-api コマンドグループを追加する by @tokuhirom in https://github.com/sacloud/skr/pull/198
- security-control-api コマンドグループを追加する by @tokuhirom in https://github.com/sacloud/skr/pull/201
### 📦 Dependency Updates
- go: bump github.com/itchyny/gojq from 0.12.19 to 0.12.20 by @dependabot[bot] in https://github.com/sacloud/skr/pull/197
- go: bump github.com/yuin/goldmark from 1.8.6 to 1.8.7 by @dependabot[bot] in https://github.com/sacloud/skr/pull/195
- go: bump github.com/alecthomas/kong from 1.16.1 to 1.17.0 by @dependabot[bot] in https://github.com/sacloud/skr/pull/194

## [v0.0.5](https://github.com/sacloud/skr/compare/v0.0.4...v0.0.5) - 2026-10-30

### 🚀 Changes
- AppRun 共用型 API コマンドとライブ E2E を追加 by @tokuhirom in https://github.com/sacloud/skr/pull/140
- Object Storage 管理 API・チュートリアル・全サブコマンドの E2E を追加 by @tokuhirom in https://github.com/sacloud/skr/pull/143
- ライブ E2E のコマンド網羅状況の整備と iam-api・タスク1/2 のライブ検証 by @tokuhirom in https://github.com/sacloud/skr/pull/145
- AGENTS.md にコードコメントを日本語とするルールを追加 by @tokuhirom in https://github.com/sacloud/skr/pull/146
- E2E 証跡レポートのステップ説明を呼び出し元に記述し、シナリオ情報を Recorder 生成時に渡す by @tokuhirom in https://github.com/sacloud/skr/pull/147
- コメントを日本語化 by @tokuhirom in https://github.com/sacloud/skr/pull/148
- E2E の SSH 待機とログイン確認を test/e2e/internal/sshrun に集約し、待機の要約を 1 件記録する by @tokuhirom in https://github.com/sacloud/skr/pull/149
- E2e runner shared library by @tokuhirom in https://github.com/sacloud/skr/pull/150
- E2e scenario migration by @tokuhirom in https://github.com/sacloud/skr/pull/151
- internal/saclient/client_test.go を testify に統一した by @tokuhirom in https://github.com/sacloud/skr/pull/152
- test/e2e/version を testing.T ベースのシナリオテストに作り直した by @tokuhirom in https://github.com/sacloud/skr/pull/153
- test/e2e/switch を testing.T ベースのシナリオテストに作り直した by @tokuhirom in https://github.com/sacloud/skr/pull/154
- test/e2e/simplemq を testing.T ベースのシナリオテストに作り直した by @tokuhirom in https://github.com/sacloud/skr/pull/155
- test/e2e/simple-notification を testing.T ベースのシナリオテストに作り直した by @tokuhirom in https://github.com/sacloud/skr/pull/156
- test/e2e/serviceclass を testing.T ベースのシナリオテストに作り直した by @tokuhirom in https://github.com/sacloud/skr/pull/157
- test/e2e/serverplan を testing.T ベースのシナリオテストに作り直した by @tokuhirom in https://github.com/sacloud/skr/pull/158
- test/e2e/server の偽の操作による単体テストを廃止し、テストファイルを整理した by @tokuhirom in https://github.com/sacloud/skr/pull/159
- E2E コマンド網羅を baseline で管理する仕組みを追加 by @tokuhirom in https://github.com/sacloud/skr/pull/160
- region の E2E を testing.T ベースのシナリオテストへ移行 by @tokuhirom in https://github.com/sacloud/skr/pull/161
- object-storage-api のライブ E2E を testing.T ベースのシナリオに移行 by @tokuhirom in https://github.com/sacloud/skr/pull/163
- networking-suite のライブ E2E を testing.T ベースのシナリオに移行 by @tokuhirom in https://github.com/sacloud/skr/pull/164
- http のライブ E2E を testing.T ベースのシナリオに移行 by @tokuhirom in https://github.com/sacloud/skr/pull/165
- packetfilter の E2E を testing.T ベースのシナリオテストへ移行 by @tokuhirom in https://github.com/sacloud/skr/pull/162
- iam-api の E2E を testing.T ベースのシナリオテストへ移行 by @tokuhirom in https://github.com/sacloud/skr/pull/166
- iaas-product-plans の E2E を testing.T ベースのシナリオテストへ移行する by @tokuhirom in https://github.com/sacloud/skr/pull/167
- GSLB E2E を testing.T ベースのシナリオへ移行し、Server 共通処理を helper に整理 by @tokuhirom in https://github.com/sacloud/skr/pull/168
- icon の E2E を testing.T ベースのシナリオテストへ移行する by @tokuhirom in https://github.com/sacloud/skr/pull/169
- internet の E2E を testing.T ベースのシナリオテストへ移行する by @tokuhirom in https://github.com/sacloud/skr/pull/170
- iaas-lookup の E2E をコマンド名ごとのシナリオテストへ移行・分割する by @tokuhirom in https://github.com/sacloud/skr/pull/171
- 使われていない test/e2e/internal/evidence と sshrun を削除する by @tokuhirom in https://github.com/sacloud/skr/pull/172
- 生成型名をモードと操作名から導出する by @tokuhirom in https://github.com/sacloud/skr/pull/173
- internal/cli の配線コードを設定から生成する (ADR 0068) by @tokuhirom in https://github.com/sacloud/skr/pull/174
- simple-notification ドメインを標準形に再設計して配線を生成する by @tokuhirom in https://github.com/sacloud/skr/pull/175
- apprun ドメインの配線を設定から生成する by @tokuhirom in https://github.com/sacloud/skr/pull/176
- iam-user-2fa の配線を設定から生成する by @tokuhirom in https://github.com/sacloud/skr/pull/179
- ipv6net、ipv6addr、ipaddress の IaaS API コマンドを追加する by @tokuhirom in https://github.com/sacloud/skr/pull/181
- IPv6 と逆引き設定のマニュアルへのリンクを修正する by @tokuhirom in https://github.com/sacloud/skr/pull/182
- ipv6addr・ipaddress の変更系コマンドのライブ E2E を追加 by @tokuhirom in https://github.com/sacloud/skr/pull/183
### 📦 Dependency Updates
- ci: bump Songmu/tagpr from 1.21.2 to 1.21.3 by @dependabot[bot] in https://github.com/sacloud/skr/pull/138
- ci: bump Songmu/tagpr from 1.21.3 to 1.21.4 by @dependabot[bot] in https://github.com/sacloud/skr/pull/178
- ci: bump docker/login-action from 4.6.0 to 4.7.0 by @dependabot[bot] in https://github.com/sacloud/skr/pull/177

## [v0.0.4](https://github.com/sacloud/skr/compare/v0.0.3...v0.0.4) - 2026-10-22

### 🚀 Changes
- GSLB API コマンドと ping 監視チュートリアルを追加 by @tokuhirom in https://github.com/sacloud/skr/pull/123
- API 開発とライブ E2E の安全確認を明確化する by @tokuhirom in https://github.com/sacloud/skr/pull/125
- IaaS Region API コマンドを追加 by @tokuhirom in https://github.com/sacloud/skr/pull/126
- 当面対応しない API を PLAN.md で明示 by @tokuhirom in https://github.com/sacloud/skr/pull/127
- IaaS ServiceClass API を追加 by @tokuhirom in https://github.com/sacloud/skr/pull/128
- Go 1.27.3 に更新 by @tokuhirom in https://github.com/sacloud/skr/pull/133
- Potential fix for code scanning alert no. 1: Workflow does not contain permissions by @tokuhirom in https://github.com/sacloud/skr/pull/134
- IaaS プラン API を route に沿って追加 by @tokuhirom in https://github.com/sacloud/skr/pull/135
- Simple Notification API コマンドとライブ E2E を追加 by @tokuhirom in https://github.com/sacloud/skr/pull/131

## [v0.0.3](https://github.com/sacloud/skr/compare/v0.0.2...v0.0.3) - 2026-10-19

### 🚀 Changes
- API コマンド生成器に反復入力と型付きリクエスト変換を追加 by @tokuhirom in https://github.com/sacloud/skr/pull/106
- Disk API の create/update にフラグ入力を追加 by @tokuhirom in https://github.com/sacloud/skr/pull/110
- Server 作成時の NoWait と BootAfterCreate を早期検証 by @tokuhirom in https://github.com/sacloud/skr/pull/111
- Server update のヘルプを実際のフラグと JSON 専用項目に合わせる by @tokuhirom in https://github.com/sacloud/skr/pull/112
- IaaS PacketFilter コマンド・ライブ E2E・チュートリアルを追加 by @tokuhirom in https://github.com/sacloud/skr/pull/113
- API コマンド検証を同一パッケージ内で直接呼び出す by @tokuhirom in https://github.com/sacloud/skr/pull/115
- API コマンド初期化を constructor に統一 by @tokuhirom in https://github.com/sacloud/skr/pull/116
- IaaS のゾーン検証を共通化し、本文検証を SDK／API に委ねる by @tokuhirom in https://github.com/sacloud/skr/pull/117
- Internet API とルータ経由の SSH E2E・チュートリアルを追加 by @tokuhirom in https://github.com/sacloud/skr/pull/118
- feat: IaaS Icon API コマンドを追加 by @tokuhirom in https://github.com/sacloud/skr/pull/119
- Networking Suite API コマンドを追加 by @tokuhirom in https://github.com/sacloud/skr/pull/120
### 📦 Dependency Updates
- ci: bump Songmu/tagpr from 1.21.1 to 1.21.2 by @dependabot[bot] in https://github.com/sacloud/skr/pull/109
- go: bump golang.org/x/term from 0.46.0 to 0.47.0 by @dependabot[bot] in https://github.com/sacloud/skr/pull/108
- ci: bump goreleaser/goreleaser-action from 7.2.3 to 7.3.0 by @dependabot[bot] in https://github.com/sacloud/skr/pull/122
- go: bump github.com/sacloud/sacloud-sdk-go from 0.3.0 to 0.3.1 by @dependabot[bot] in https://github.com/sacloud/skr/pull/121

## [v0.0.2](https://github.com/sacloud/skr/compare/v0.0.1...v0.0.2) - 2026-10-14

### 🚀 Changes
- build: Docker ビルドを簡素化し実行用を Distroless に変更 by @tokuhirom in https://github.com/sacloud/skr/pull/46
- feat: add IaaS Disk API commands by @tokuhirom in https://github.com/sacloud/skr/pull/53
- docs: require live E2E and tutorials for IaaS commands by @tokuhirom in https://github.com/sacloud/skr/pull/54
- feat: add version command by @tokuhirom in https://github.com/sacloud/skr/pull/55
- Add jq query filtering and IaaS zone listing by @tokuhirom in https://github.com/sacloud/skr/pull/57
- fix: make default checks work for module layout by @tokuhirom in https://github.com/sacloud/skr/pull/56
- Add AppRun Dedicated API commands by @tokuhirom in https://github.com/sacloud/skr/pull/58
- Add config profile list and show commands by @tokuhirom in https://github.com/sacloud/skr/pull/63
- Remove YAML API output by @tokuhirom in https://github.com/sacloud/skr/pull/64
- Add service principal authentication profile management by @tokuhirom in https://github.com/sacloud/skr/pull/65
- config use コマンドを追加 by @tokuhirom in https://github.com/sacloud/skr/pull/66
- table 出力を廃止し JSON と --query に統一する by @tokuhirom in https://github.com/sacloud/skr/pull/67
- IAM API の中核3リソースを追加 by @tokuhirom in https://github.com/sacloud/skr/pull/69
- IaaS の全ゾーン検索を廃止する by @tokuhirom in https://github.com/sacloud/skr/pull/68
- E2E 実行レポートを Markdown で生成 by @tokuhirom in https://github.com/sacloud/skr/pull/71
- Potential fix for code scanning alert no. 6: Workflow does not contain permissions by @tokuhirom in https://github.com/sacloud/skr/pull/72
- Add remaining IAM API commands by @tokuhirom in https://github.com/sacloud/skr/pull/70
- Set identifiable User-Agent headers by @tokuhirom in https://github.com/sacloud/skr/pull/74
- Document command argument guidelines by @tokuhirom in https://github.com/sacloud/skr/pull/76
- docs: API コマンド対応計画を更新 by @tokuhirom in https://github.com/sacloud/skr/pull/77
- Container Registry API コマンドとライブ E2E を追加 by @tokuhirom in https://github.com/sacloud/skr/pull/78
- Show help for incomplete commands by @tokuhirom in https://github.com/sacloud/skr/pull/79
- Add --tags flags to IaaS API commands by @tokuhirom in https://github.com/sacloud/skr/pull/80
- Simplify README authentication and output sections by @tokuhirom in https://github.com/sacloud/skr/pull/81
- AGENTS.md にレビュー指摘の再発防止方針を追加する by @tokuhirom in https://github.com/sacloud/skr/pull/94
- 重複する ADR 番号を整理する by @tokuhirom in https://github.com/sacloud/skr/pull/96
- PLAN.md に Disk / Server / Switch / Zone の対応状況を反映 by @tokuhirom in https://github.com/sacloud/skr/pull/97
- Switch のリクエスト検証に単体テストを追加 by @tokuhirom in https://github.com/sacloud/skr/pull/98
- EventBus と AppRun Dedicated の入力処理・エラー経路に単体テストを追加 by @tokuhirom in https://github.com/sacloud/skr/pull/99
- README の日本語説明と Disk チュートリアルのタグ指定を整える by @tokuhirom in https://github.com/sacloud/skr/pull/100
- Server の cloud-init 起動と SSH 接続チュートリアルを追加 by @tokuhirom in https://github.com/sacloud/skr/pull/103
- IaaS Archive / DiskPlan の検索・参照コマンドを追加 by @tokuhirom in https://github.com/sacloud/skr/pull/105
### 📦 Dependency Updates
- ci: bump actions/deploy-pages from 4.0.5 to 5.0.1 by @dependabot[bot] in https://github.com/sacloud/skr/pull/62
- ci: bump actions/configure-pages from 5.0.0 to 6.0.0 by @dependabot[bot] in https://github.com/sacloud/skr/pull/61
- ci: bump actions/upload-pages-artifact from 4.0.0 to 5.0.0 by @dependabot[bot] in https://github.com/sacloud/skr/pull/60
- go: bump github.com/sacloud/sakumock from 0.12.0 to 0.13.0 by @dependabot[bot] in https://github.com/sacloud/skr/pull/95

## [v0.0.1](https://github.com/sacloud/skr/commits/v0.0.1) - 2026-10-06

### 🚀 Changes
- Add EventBus API commands and tutorial by @tokuhirom in https://github.com/sacloud/skr/pull/9
- docs: record project architecture decisions by @tokuhirom in https://github.com/sacloud/skr/pull/13
- docs: write skill files in Japanese by @tokuhirom in https://github.com/sacloud/skr/pull/14
- docs: clarify Japanese writing and text lint rules by @tokuhirom in https://github.com/sacloud/skr/pull/15
- docs: define CLI command architecture by @tokuhirom in https://github.com/sacloud/skr/pull/18
- Add IaaS Switch API commands and tutorial by @tokuhirom in https://github.com/sacloud/skr/pull/19
- Add all-zone IaaS search support by @tokuhirom in https://github.com/sacloud/skr/pull/20
- Support configurable JSON, YAML, and table output by @tokuhirom in https://github.com/sacloud/skr/pull/21
- Add SimpleMQ API commands and E2E by @tokuhirom in https://github.com/sacloud/skr/pull/22
- Clarify first-party documentation voice by @tokuhirom in https://github.com/sacloud/skr/pull/23
- Remove CLI help from tutorial references by @tokuhirom in https://github.com/sacloud/skr/pull/24
- Add EventBus SimpleMQ live E2E tutorial by @tokuhirom in https://github.com/sacloud/skr/pull/25
- README を現状に合わせて整理 by @tokuhirom in https://github.com/sacloud/skr/pull/26
- CI: push-triggered tests only on main by @tokuhirom in https://github.com/sacloud/skr/pull/27
- Unify E2E evidence and document table output by @tokuhirom in https://github.com/sacloud/skr/pull/28
- docs: organize user manuals under docs/manual by @tokuhirom in https://github.com/sacloud/skr/pull/29
- ci: categorize release notes by @tokuhirom in https://github.com/sacloud/skr/pull/30
- feat: add IaaS API command generator by @tokuhirom in https://github.com/sacloud/skr/pull/33
- sacloud-sdk-go API対応計画を追加 by @tokuhirom in https://github.com/sacloud/skr/pull/34
- GitHub Pages artifact でドキュメントを公開 by @tokuhirom in https://github.com/sacloud/skr/pull/35
- Add IaaS Server API commands by @tokuhirom in https://github.com/sacloud/skr/pull/36
- Add shared Ogen API generator and migrate SimpleMQ by @tokuhirom in https://github.com/sacloud/skr/pull/38
- Add expand/collapse controls to command help by @tokuhirom in https://github.com/sacloud/skr/pull/37
- Add authenticated HTTP request command by @tokuhirom in https://github.com/sacloud/skr/pull/39
- Add -H short option for skr http --header by @tokuhirom in https://github.com/sacloud/skr/pull/40
- feat: generate EventBus API commands by @tokuhirom in https://github.com/sacloud/skr/pull/41
- Add global SDK HTTP tracing option by @tokuhirom in https://github.com/sacloud/skr/pull/42
- Move CLI package under cmd/skr and internal/cli by @tokuhirom in https://github.com/sacloud/skr/pull/43
- Update Docker Go image to 1.27.1 by @tokuhirom in https://github.com/sacloud/skr/pull/44
- ci: tagpr を起点にバイナリとコンテナイメージをリリース by @tokuhirom in https://github.com/sacloud/skr/pull/45
### 📦 Dependency Updates
- docker: bump golang from 1.26.1 to 1.27.0 by @dependabot[bot] in https://github.com/sacloud/skr/pull/4
- ci: bump docker/login-action from 3.7.0 to 4.6.0 by @dependabot[bot] in https://github.com/sacloud/skr/pull/8
- docker: bump alpine from 3.23.3 to 3.24.2 by @dependabot[bot] in https://github.com/sacloud/skr/pull/6
- ci: bump docker/setup-qemu-action from 3.7.0 to 4.4.0 by @dependabot[bot] in https://github.com/sacloud/skr/pull/7
- ci: bump docker/metadata-action from 5.10.0 to 6.2.0 by @dependabot[bot] in https://github.com/sacloud/skr/pull/5
- ci: bump actions/setup-go from 6.2.0 to 7.0.0 by @dependabot[bot] in https://github.com/sacloud/skr/pull/3
- ci: bump actions/checkout from 6.0.2 to 7.0.1 by @dependabot[bot] in https://github.com/sacloud/skr/pull/2
- ci: bump Songmu/tagpr from 1.9.0 to 1.21.0 by @dependabot[bot] in https://github.com/sacloud/skr/pull/10
- ci: bump docker/build-push-action from 6.18.0 to 7.4.0 by @dependabot[bot] in https://github.com/sacloud/skr/pull/11
- ci: bump docker/setup-buildx-action from 3.12.0 to 4.4.1 by @dependabot[bot] in https://github.com/sacloud/skr/pull/12
- go: bump google.golang.org/grpc from 1.82.1 to 1.83.2 by @dependabot[bot] in https://github.com/sacloud/skr/pull/16
- go: Bump go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp from 1.44.0 to 1.45.0 by @dependabot[bot] in https://github.com/sacloud/skr/pull/17
- go: bump github.com/sacloud/sakumock from 0.9.1 to 0.12.0 by @dependabot[bot] in https://github.com/sacloud/skr/pull/32
- ci: bump Songmu/tagpr from 1.21.0 to 1.21.1 by @dependabot[bot] in https://github.com/sacloud/skr/pull/31
