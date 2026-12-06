# リリース手順

LKAL のタグ付きリリースは、GitHub Actions の **Release** ワークフローだけで作ります。手元から `git tag` したり `git push --tags` したりしないでください。この文書の手順も、タグや GitHub Release を自動では作りません。

## オーナーがやること

1. 出したい版の変更が `main` に入っていることを確認する。版の番号は semver で、タグは `v` から始める。例: `v0.2.0`。プレリリースは `v0.2.0-rc.1` の形にする。
2. `CHANGELOG.md` のその版の見出しが、公開したい内容になっていることを確認する。
3. GitHub の **Actions** → **Release** → **Run workflow** を開く。
4. **Use workflow from** を `main` にする。
5. **version** にタグを入れる。例: `v0.2.0`。
6. **Run workflow** を押す。

ワークフローは次を順に行います。

1. `version` が `vMAJOR.MINOR.PATCH`（任意のプレリリースとビルドメタデータ付き）であることを検査する。違う文字列は失敗する。
2. 同じ名前のタグと GitHub Release が既にあれば失敗する。タグだけがあって GitHub Release が無ければ、タグは作らずに、そのタグの公開だけを行う。
3. `main` の先端（その実行の `GITHUB_SHA`）に注釈付きタグを、GitHub API だけで作る。トークンは `gh` の環境変数にだけ渡し、git の引数や設定ファイルには書かない。このジョブはリポジトリを checkout しない。`main` 以外のブランチから起動した場合はタグを作らず失敗する。
4. 同じ実行の中で、作ったタグを checkout してリリースジョブを走らせる。ワークフローのトークンで作ったタグは新しい実行を起動しないので、タグの push には頼らない。
5. GoReleaser が `lkal` を linux / darwin / windows の amd64 と arm64 向けにビルドし、アーカイブと `checksums.txt` を GitHub Release に載せる。バイナリの版は `-X main.version=<tag>` で埋め込む。`lkal version` は `v0.2.0` のようなタグ文字列を出す。

リリースの成果物は、リポジトリの **Releases** ページに出ます。`lkal version` はそのタグの版を出します。

リリースジョブだけが失敗したときは、タグは作り直しません。一時的な失敗なら、その実行の **Re-run failed jobs** でやり直します。ワークフローの誤りが原因なら、修正を `main` に入れてから、同じ **version** でもう一度ワークフローを実行します。ビルドはタグの時点のソースと `.goreleaser.yaml` を使うので、そちらの誤りが原因なら、修正を `main` に入れて次の版を出します。

1 つのコミットに複数のタグがあっても（例: `v0.3.0-rc.1` と `v0.3.0`）、公開するのは **version** に入れたタグです。

## ローカルでの確認

タグは打ちません。設定の検査と、公開しないスナップショットビルドだけを行います。

```sh
goreleaser check
goreleaser release --snapshot --clean --skip=publish
```

`dist/` は生成物なのでコミットしません。
