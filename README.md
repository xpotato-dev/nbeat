# nbeat

指定したディレクトリが載っているファイルシステムの空き容量を読み、有効期限付きのJSONで返す開発版CLIです。Hubや外部サービスは不要です。空き容量を実測できるのはLinuxとWindowsのローカル固定ドライブです。端末全体の総容量は取得せず、設定変更や容量の解放も行いません。

## 使い方

Go 1.26以降を用意し、チェックアウトしたリポジトリのルートで実行します。

```sh
go run ./cmd/nbeat --scope-ref 0123456789abcdef0123456789abcdef --ttl 30 .
```

`observation.available_bytes` が呼び出し元から利用可能な容量（バイト）です。`fresh` は期限内、`stale` は期限切れ、`unknown` は取得できないか対象が一致しない状態です。macOSは未対応のため、`unknown` を返します。

Windowsでは、指定フォルダーに対して現在のユーザーが利用可能な領域を読みます。ユーザー別のディスク割当がある場合、ドライブ全体の空きより小さくなり得ます。管理者権限は不要です。ネットワーク共有・リムーバブルドライブ・ジャンクション・クラウドの再取得が必要なフォルダーは対象外です。対象や親を安全に開けない場合も、0バイトとみなさず `null` と `unknown` を返します。

取り込み側は `nbeat.Project(raw, expectedScopeRef, now)` で対象の参照と期限を照合できます。例の参照は試用専用です。参照は端末や送信元の認証ではなく、容量の値は個別ディレクトリへの書き込みを保証しません。

## 旧名からの移行

Go の import 先は `github.com/xpotato-dev/nbeat`、CLI 名は `nbeat` です。旧名 `observe` の起動コマンドと import 先は更新してください。旧CLI名の別名は同梱していません。JSON の識別子 `endpoint-observation.capacity.v1` と各フィールドの意味は変わりません。

## 検証

外部Goモジュールへの依存はありません。`go test -mod=readonly ./...` で検証できます。

## 任意の Windows 補助プログラム

Xpotato Hub の容量取得プレビュー用の[任意補助プログラム](optional/windows-capacity-helper-r2/)について、再現用のソースとビルド手順を提供しています。通常の nbeat の利用やビルドには不要です。

## ライセンス

[Apache License 2.0](LICENSE) · [著作権表示](NOTICE)
