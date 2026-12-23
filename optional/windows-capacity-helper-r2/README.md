# Windows 容量取得用の任意プレビュー補助プログラム (r2)

通常の nbeat は Go の CLI です。この Windows x64 用補助プログラムは、別製品である Xpotato Hub の任意プレビューにおいて、固定した nbeat 実行ファイルから容量を読み取るための参考実装です。通常の nbeat のビルド、利用には必要ありません。Hub や外部サービス、別の PC、管理者権限は必要ありません。

このディレクトリでは補助プログラムのソースと再現用のビルド手順だけを提供します。実行ファイル、SDK、Hub の設定、署名済み製品やリリースは含みません。

## 再現ビルド

Windows x64 の .NET Framework 4.8 ランタイムと Windows PowerShell または PowerShell 7 を用意します。Visual Studio や .NET SDK のインストールは不要です。

次の Microsoft 公式 NuGet パッケージを自分の作業場所に保存し、通常の信頼できる手順で配布元と署名を確認します。OS の保護機能や実行ポリシーは変更しないでください。

- [Microsoft.Net.Compilers.Toolset 4.12.0](https://api.nuget.org/v3-flatcontainer/microsoft.net.compilers.toolset/4.12.0/microsoft.net.compilers.toolset.4.12.0.nupkg)
- [Microsoft.NETFramework.ReferenceAssemblies.net48 1.0.3](https://api.nuget.org/v3-flatcontainer/microsoft.netframework.referenceassemblies.net48/1.0.3/microsoft.netframework.referenceassemblies.net48.1.0.3.nupkg)

このディレクトリで次を実行します。出力先は自分の書き込み可能な既存の親ディレクトリ内にある、まだ存在しないディレクトリです。

~~~powershell
.\build-preview.ps1 -CompilerPackage '<compiler.nupkg の絶対パス>' -ReferencePackage '<reference.nupkg の絶対パス>' -OutputDirectory '<新しい出力ディレクトリ>'
~~~

スクリプトはソース、パッケージ全体、コンパイラ、参照アセンブリのサイズと SHA-256 を照合します。必要なファイルのみ一時展開し、固定したコンパイラでコンパイルした後、作成した一時領域のみを消します。パッケージをインストールしたり、生成した実行ファイルを起動したりすることはありません。

一致すべき未署名実行ファイルは次のとおりです。

- 名前: HubOptionalRead.exe
- バリアント: `nbeat-capacity-win-x64-net48-roslyn412-r2`
- サイズ: 13,312 バイト
- SHA-256: `0fe4eb614eba988d82e55e9d67a92409be7120610e16dc3ed5202f7370bc7772`

異なるハッシュのファイルをこのバリアントとして採用しないでください。

## ソースと検証記録

[BUILD.json](BUILD.json) は補助プログラムの再現ビルドに使った固定記録です。`sourceRevision` と `sourceFile` は取り込んだ C# ソースの元の Hub 側のリビジョンとパス、`selectedFiles` 内のソースパスは検証時の配置名です。このツリーでは実際の C# ソースを同じディレクトリの [HubOptionalRead.cs](HubOptionalRead.cs) に置き、元のバイト列および SHA-256 を保持しています。Hub 側の履歴や検証用ディレクトリを取得する必要はありません。

別の `nbeatRevision` は Go 実装のリビジョン `a48bd30f610e404baf4b96af9b73118c50c93278` であり、C# ソースのリビジョンではありません。この Go 実装に由来する特定の対象バイナリのハッシュが補助プログラムに組み込まれています。任意の nbeat バイナリに対する汎用ランチャーではなく、この手順は対象の Go バイナリを生成するものでもありません。

記録されたコンパイラは Microsoft の Roslyn 4.12.0、参照パッケージは .NET Framework 4.8 用の 1.0.3 です。絶対ディレクトリの異なるビルドで上記のハッシュとの一致を確認しています。記録の旧バイナリとは別物で、旧バイナリのビルド手順を遡及的に証明するものではありません。実際のディスククォータ設定済みの端末での検証、一般リリース、標準インストールへの採用は行っていません。

## ライセンス

補助プログラムは [Apache License 2.0](LICENSE) を適用し、元の [NOTICE](NOTICE) を同梱しています。指定した NuGet パッケージは各配布元の条件に従ってください。
