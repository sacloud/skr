---
name: dependabot-review
description: dependabot が作成したバージョン更新の PR (github_actions、gomod、docker) を評価してレビューコメントを書くときに使用します。バージョン間の変更の把握、skr での利用箇所への影響評価、dependabot.yml の cooldown の考慮、コメントの作成までを行います。sakumock は sakumock-update を、sacloud-sdk-go は dependabot の対象外のため sacloud-sdk-go-update を使用します。
---

# dependabot のバージョン更新 PR の評価

dependabot は、github_actions、gomod、docker の各エコシステムのバージョン更新 PR を日常的に作成します。レビューの目的は、CI の成否や dependabot の動作の確認ではなく、**更新が skr に与える影響の評価**です。評価の結果を PR のコメントとして報告します。

sakumock と sacloud-sdk-go は専用の手順があるため、このスキルの対象外です ([sakumock-update](../sakumock-update/SKILL.md)、[sacloud-sdk-go-update](../sacloud-sdk-go-update/SKILL.md))。

## 評価手順

1. **変更内容の把握**: PR の差分で、更新される依存、バージョン、変更されるファイルを確認します。
2. **バージョン間の変更の確認**: PR 本文のリリースノートとコミット一覧を読み、必要に応じて upstream の diff も確認します。追加、挙動変更、修正のそれぞれが、skr が使う範囲に及ぶかを見ます。
3. **利用箇所の特定**: skr のコードで依存を利用している箇所を特定します。利用していない機能の追加 (デフォルト値が変わらない新しい input など) は影響なしと判断できます。利用している箇所がある場合は、変更がその利用に及ぶかを評価します。
4. **cooldown の確認**: `.github/dependabot.yml` に `cooldown: default-days: 7` を設定しています。PR の対象バージョンより新しいバージョンが存在するときは、それがリリースから 7 日以内 (cooldown 期間内) かを確認します。cooldown 内であれば、PR が最新バージョンを掴んでいないのは想定どおりの動作で、解除後に dependabot が追従します。security update (Dependabot alert 由来) は cooldown の対象外です。
5. **コメントの作成**: 評価結果を「コメントの書き方」に従って PR にコメントします。

## コメントの書き方

コメントの目標は、読んだ人がマージの可否を判断できるようにすることです。skr への影響の評価だけを書きます。

- 「確認しました」で始めます。
- 次の内容を書きます。
  - 新バージョンの実質的な変更と、skr での利用状況から見た影響の有無
  - cooldown で最新バージョンが対象外になっている場合、その説明と、cooldown 中のバージョンの変更内容の評価、dependabot が追従する見込み
- 次の内容は書きません。
  - CI の成否 (PR を見れば分かります)
  - dependabot の動作の正しさ (SHA とリリースコミットの一致など、システムが正しく行うことの確認として書きません)
  - PR 本文の内容の再掲

## ケースごとの扱い

- **PR がコンフリクトしている**: dependabot のブランチには手動で push できず、merge による解消も選べません。`@dependabot rebase` をコメントして dependabot 自身に再生成させます。
- **cooldown 中のバージョンに critical な修正が含まれる**: dependabot PR を close して、自分の PR で手動でバンプします。`rebase` や `recreate` では cooldown を越えられません。脆弱性として alert が出ている修正は cooldown の対象外です。そのため、このケースは alert が出ていない critical な修正に限られます。継続的に即時追従させたい依存があれば、dependabot.yml の `cooldown.exclude` への追加を検討します。
