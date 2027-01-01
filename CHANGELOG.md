# 変更履歴

バージョンごとの変更。タグはバージョンと対応する。

## 未リリース

- コネクタに `POST /v1/console` を足した。`{"target": "paper" | "velocity", "command": "..."}` を、許可リストを通さずにコンソールへそのまま送り、応答を加工せずに返す (Paper は RCON で複数パケットの応答も全部、Velocity は中継 `{VELOCITY_CONSOLE_URL}/console`)。送ってよいかは、コネクタの認可 (Admin 以上) が決める。呼び出しは、成否に関わらず、コマンドの全文・target・結果・頼んだ人 (Discord の ID と名前) を audit.jsonl に残す。設定に `VELOCITY_CONSOLE_URL`、`VELOCITY_CONSOLE_TOKEN` (`_FILE` も可) を足した (両方空なら velocity は使えない)
- Velocity の中継が HTTP 200 + `{"ok":false,...}` (未知のコマンド・完了待ちの超過・実行の例外) を返したとき、成功として返し監査にも `ok` と残していたのを、失敗として扱うようにした。`POST /v1/console` は 503 を返し、メッセージは中継の `error`、応答に集まった分があれば次の行にそれを続ける。監査の `outcome` は `error`。`ok` の無い応答は壊れた応答として 503
- RCON で、本文が空の返事 (出力の無いコマンド) を受けたとき、期限まで待ってエラーにしていたのを、空の応答として返すようにした
- 認証サービスの答えの `scope` が `null` のとき、「scope の無いトークン」と同じに通していたのを、文字列でない scope と同じく 503 で断るようにした。api と mcp の判定 (`null` は通さない) にそろえる
- Go を 1.27.5 へ更新した (標準ライブラリ net/http の脆弱性 GO-2026-7052 の修正)。コードの変更は無い

## v0.5.2

- auth の introspection (`/introspect`) に共有の秘密を付けられるようにした。`AUTH_INTROSPECT_SECRET` (auth の `INTROSPECT_SECRET` と同じ値) があれば `X-Toro-Token` で送る。無ければ従来どおり付けない

## v0.5.1

- Go を 1.27.4 へ更新した (標準ライブラリ net/http の脆弱性 GO-2026-6859 の修正)。コードの変更は無い

## v0.5.0

- コネクタの Discord のツールを、Admin 以上の認証では全て使えるようにした。既定の `CONNECTOR_DISCORD_ALLOW` は `^discord_[a-z0-9_]+$` (ロールの更新・チャンネルの変更と削除・BAN などを含む)。通報フォーラムだけに限っていたチャンネルの範囲と、`discord_update_channel` を `applied_tags` だけにしていた限定を外した。ロールの更新 (`discord_update_guild_role`) も項目を限らない
- Admin 未満は、従来どおりコネクタの全経路で 403 (Discord の経路にも届かない)。認可の判定と、投稿の `allowed_mentions` の固定は変えていない
- `pathParams` の値は、ID の形に限らず、区切り (`/` `\` `?` `#`) と `..` を含まない文字列に改めた (絵文字や招待コードのパスのため)
- 監査 (audit.jsonl) に、理由 (`reason`) と対象 (`path_params`) を足した。誰の頼みか (`user`) は従来どおり

## v0.4.0

- 撮影を BlueMap のブラウザ撮影から TORO-Renderer の描画 API へ替えた。ブラウザ (Chromium、chromedp) は持たなくなった。印 (壊された列の線、範囲の枠、ラベル) は、Renderer が返すカメラの変換を使ってこちらで描く。地図の更新待ち (`bluemap update`) は無くなり、撮る前の `save-all flush` だけを残した
- コンソールの転送を、Docker のソケットを持つ別プロセス (中継、`console-relay`) から、Paper 標準の RCON へ替えた。crime-buster は Docker のソケットを持たなくなった。送れるコマンドの許可リストは、送る側で送る前に確かめる形にし、通す形は変えていない (BlueMap の形だけを除いた)。RCON の応答はコマンドへの返事だけなので、ロールバックの成否は従来どおりデータベースで確かめる
- 設定の変更: `CONSOLE_URL`、`BLUEMAP_URL`、`BROWSER_URL`、`BLUEMAP_RESOLVE`、`CHROME_PATH`、`CHROME_FLAGS`、`SHOT_SETTLE` と、中継の設定 (`CONSOLE_ADDR`、`DOCKER_SOCKET`、`MC_CONTAINER`) を廃止し、`RCON_ADDR`、`RCON_PASSWORD`、`RENDERER_URL` を足した。`MAP_IDS` の対応先は Renderer のマップ名になった。コンソールを使うモード (review、live) では `RCON_ADDR` と `RCON_PASSWORD` が必須になった
- `console-relay` サブコマンドと `healthcheck -relay` を廃止した。`check -console` は RCON の疎通の確認になった

## v0.3.0

- コネクタの環境変数の旧名 (`CONTROL_ADDR`、`CONTROL_REQUIRE_LIVE_ROLES`、`CONTROL_DISCORD_ALLOW`) の互換を廃止した。新しい名前 (`CONNECTOR_`) のみを読む

## v0.2.1

- 状態の応答の `version` が常に `dev` になっていたのを直した (CI がイメージのビルドへバージョンを渡していなかった)

## v0.2.0

- 設定を用途別のグループに分け、検証を `Validate` に集約した
- 事件の状態に型を付け、遷移を `Transition` の 1 箇所に集約した
- モードの能力を `CapabilitiesFor` に一元化した
- パッケージを `cmd/crime-buster` と `internal` の各パッケージに分割した
- 依存をインターフェース (ポート) 越しにし、`Guard` の責務を事件処理・チャット処理・保持期間に分割した
- コネクタの識別子を connector に統一した (環境変数の旧名は、互換として受理する)
- 文書を役割ごとに分割し、設定リファレンスとコードの機械照合を CI に加えた
- 依存を更新した (chromedp 0.23.0、cdproto 0.159.2 など)

## v0.1.3

- このリポジトリでの最初の公開。プログラムの内容は v0.1.2 を引き継ぐ
- Discord の ID の固定値を、コードの既定値と設定例から除いた。未設定のときは、通報は外部へ試みずに止まり、コネクタはどのロールでも通さない (安全な側に倒す)

## v0.1.2

- 名称を CrimeBuster に統一したバージョン

## v0.1.1

- 初期の公開バージョン

## v0.1.0

- 初期の公開バージョン
