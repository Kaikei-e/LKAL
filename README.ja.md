# LKAL

[![CI](https://github.com/Kaikei-e/LKAL/actions/workflows/ci.yml/badge.svg)](https://github.com/Kaikei-e/LKAL/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/Kaikei-e/LKAL.svg)](https://pkg.go.dev/github.com/Kaikei-e/LKAL)

[English](README.md) · [Design Principles](docs/PRINCIPLE.md) · [ADR](docs/ADR) · [Apache-2.0](LICENSE)

LKAL (Literals, Keys, and Labels) は、あるべき状態を宣言するための最小のデータ形式です。値の型は書き方だけで決まり、構造は `{}` だけで表し、ラベルで入れ子のレコードを圧縮することで、すべての項目を名前付きの `/` パスで一意に指せます。

```lkal
@lkal "0.1"

### フロントエンドのWebサーバー
service "web" {
  replicas = 3
  traffic-share = 0.25
  labels { "app.kubernetes.io/name" = "web", tier = "frontend" }

  container "app" {
    image = "ghcr.io/acme/web:1.4.2"
    args = ["--port", "8080"]
    memory = 512Mi
    timeout = 30s
    port "http" { number = 8080, protocol = .tcp }
    secret = &secret/db-creds
  }

  startup =
    \\#!/bin/sh
    \\exec /app/web --port 8080
}
```

このリポジトリは LKAL の Go リファレンス実装（意味規則の検査を含むパーサー、正準フォーマッタ、LKAL-JSON 変換、パス操作、スキーマ検証パッケージ `github.com/Kaikei-e/LKAL/schema`、および `lkal` コマンド）を提供します。標準ライブラリのみで実装されています。仕様は **ドラフト v0.3**（コア文書構文 `@lkal "0.1"`、スキーマ言語 `lkal-schema = "0.2"`・`"0.3"`）であり、変更される可能性があります。

## 値の型

| 書き方 | Go の型 | LKAL-JSON |
| --- | --- | --- |
| `"text"`, `\\` 行 | `String` (`string`) | `"text"` |
| `42` | `Int` (`int64`) | `42` |
| `0.25` | `Decimal`（正規化済み10進表記の `string`） | `0.25` |
| `true`, `false` | `Bool` (`bool`) | `true`, `false` |
| `.tcp` | `Enum`（先頭の `.` を除いた `string`） | `{"$enum": "tcp"}` |
| `512Mi`, `30s` | `Quantity` (`struct{ Number, Unit string }`) | `{"$qty": "512Mi"}` |
| `&secret/db-creds` | `Ref` (`[]string`) | `{"$ref": "secret/db-creds"}` |
| `["a", "b"]` | `List`（`[]Value`、同一型のスカラー） | `["a", "b"]` |
| `key { … }`, `key "label" { … }`, `key "label" = …` | `Record`（`struct{ Fields []Field }`、ラベルは入れ子のレコードに展開） | `{"key": {…}}` |

すべての文書は `@lkal "0.1"` で始まります（`L105`, `L207`）。コメントは各行を `###` で始め、複数行文字列は各行を `\\` で始めます。引用符付き文字列のエスケープは `\"`, `\\`, `\n`, `\r`, `\t`, `\u{HEX}` のみを受け付け（`L003`）、UTF-8 BOM と `\t` 以外の制御文字は拒否されます（`L008`）。数値は符号付き10進の整数（`int64`）と小数（最大100桁、`L005`）のみを受け付け、先頭の余分な `0`（`01`）、基数接頭辞（`0xFF`, `0b10`, `0o77`）、指数表記（`1e5`）、複合単位（`1h30m`, `L004`）はすべて拒否されます。値の位置の裸の単語（`true` と `false` を除く）、`null`、`$` で始まるキー・ラベル（`L205`）、および重複キーやパスの衝突（`L201`）もすべてエラーになります。ブロックとラベルの入れ子は最大 1000 段です（`L107`）。設計規則の詳細は [`docs/PRINCIPLE.md`](docs/PRINCIPLE.md) を参照してください。

## インストール

```sh
go get github.com/Kaikei-e/LKAL
go install github.com/Kaikei-e/LKAL/cmd/lkal@latest
```

Go 1.27.3 以降が必要です（標準ライブラリの `encoding/json/jsontext` および `encoding/json/v2` を使用）。

## 使い方

```go
import lkal "github.com/Kaikei-e/LKAL"

f, err := lkal.Parse("app.lkal", src)
if err != nil {
	log.Fatal(err) // *lkal.ErrorList
}

data := f.Data() // lkal.Record
```

`Parse`、`Format`、`FromJSON`、`ParseValue`、`Get`、`Set`、`Delete`、および `schema` パッケージの各関数はエラー時に `*lkal.ErrorList`（`Errors []*lkal.Error`）を返し、1 始まりの行番号と Unicode コードポイント列番号（`Pos{Line, Col}`、位置のないエラーはその後に `Path` 順）で最大 20 件のエラーを報告します。各エラーは固定のコード、任意の論理パス `Path`（空でないとき `path: <Path>` として表示）、および修正のヒントを持ちます。

```text
bad.lkal:2:12: L102 bare word in value position
  hint: write "three" for a string or .three for an enum
```

エラーコードは段階ごとに分類されています。

| 範囲 | 段階 | コード |
| --- | --- | --- |
| `L001`–`L009` | 字句解析 | `###` コメント（`L001`, `L002`）、エスケープ（`L003`）、複合単位（`L004`）、`int64`・100桁上限（`L005`）、ディレクティブ（`L006`）、未閉鎖の文字列（`L007`）、不正文字・BOM（`L008`）、不正トークン（`L009`） |
| `L101`–`L107` | 構文解析 | 見出し行の改行（`L101`）、値の位置の裸の単語（`L102`）、未閉鎖の括弧（`L103`）、`\\` 行の途中の空行・コメント（`L104`）、`@lkal` 宣言（`L105`）、予期しないトークン（`L106`）、1000段超の入れ子（`L107`） |
| `L201`–`L207` | 意味規則 | 重複キーまたは経路衝突（`L201`）、型の混在リスト（`L204`）、`$` で始まるキー・ラベル（`L205`）、未対応の版（`L207`） |
| `L301`–`L305` | LKAL-JSON | 不正な JSON（`L301`）、`null`（`L302`）、指数表記（`L303`）、非スカラーのリスト要素（`L304`）、不正な `$enum` / `$qty` / `$ref` タグ（`L305`） |
| `L401`–`L403` | パス・値操作 | 不正なパス（`L401`）、存在しないパス（`L402`）、`Set`・`ValidateValue`・`Complete`・`InactiveVariantFields` に渡した不正な `Value`（`L403`） |
| `L501`–`L512` | スキーマ検証 | 型の不一致（`L501`）、必須フィールド欠落（`L502`）、未知・予約済みフィールド（`L503`）、範囲外の値（`L504`）、正規表現の不一致（`L505`）、許可されていない値（`L506`）、許可されていない単位（`L507`）、許可されていない参照先（`L508`）、重複した値（`L509`）、不正なマップキー（`L510`）、競合するフィールド（`L511`）、未解決のキー参照（`L512`） |
| `L601`–`L607` | スキーマ定義 | 不正なスキーマ構造（`L601`）、未定義の参照先（`L602`）、定義の循環（`L603`）、不正な正規表現（`L604`）、デフォルト値の型・制約違反（`L605`）、矛盾する制約（`L606`）、未対応のスキーマ版（`L607`） |

残りのコア API はパース済みの `*lkal.File` または `lkal.Value` に対して動作します。

| 関数 | 用途 |
| --- | --- |
| `f.Name()`, `f.Version()`, `f.Data()` | ファイル名、文書の版（`"0.1"`）、および `Record` データモデルの取得 |
| `lkal.Format(src)`, `f.Format()` | 正準形への整形（冪等。コメント・空行・1行ブロック・ラベル記法を保持） |
| `lkal.ToJSON(f, plain)` | LKAL-JSON（`plain = false`、`"$lkal"` 付きの可逆変換）または一方向の plain JSON（`plain = true`、`$enum`・`$qty`・`$ref` を文字列に展開） |
| `lkal.FromJSON(src)` | LKAL-JSON から `*lkal.File` への復元 |
| `f.Get(path)`, `f.Set(path, v)`, `f.Delete(path)` | `/` パス（例: `service/web/container/app/image`）による値の取得・編集。コメントや未編集項目のレイアウトは保持される |
| `f.Locate(path)` | パス（`[]string`）に対応する構文木上の位置（`Location{Key, Value, Elems}`）を読み取り専用で逆引きする |
| `lkal.ParseValue(src)`, `lkal.FormatValue(v)` | `lkal get` や `lkal set` で使われる単一の値テキスト（スカラー・リスト・`\\` 行・`{ … }` レコード）の解析・整形 |
| `lkal.Equal(a, b)` | スキーマ非依存の意味的等価判定（レコードのキー順は無視し、リストの要素順は区別する） |

### スキーマ検証（`github.com/Kaikei-e/LKAL/schema`）

スキーマは通常の `@lkal "0.1"` 文書（`lkal-schema = "0.2"` または `"0.3"`、`root { … }`、任意の `def "<name>" { … }`）として記述し、独立した `schema` サブパッケージでコンパイル・検証します。スキーマ言語 `"0.3"` は `"0.2"` の上位集合です。使えるキーワードの集合は版ごとに固定されており（`"0.2"` のスキーマで 0.3 のキーワードを使うと `L601` になります）、各版はそれぞれの埋め込みメタスキーマ（`"0.2"` は凍結された `schema/meta.lkal`、`"0.3"` は `schema/meta-0.3.lkal`）で検証されます。

| 関数 | 用途 |
| --- | --- |
| `schema.Compile(name, src)`, `schema.CompileFile(f)` | スキーマを各版の埋め込みメタスキーマ（`schema/meta.lkal` または `schema/meta-0.3.lkal`）で検証し、不変な `*schema.Schema` にコンパイルする（`L601`–`L607`） |
| `s.ID()`, `s.Version()` | スキーマ先頭に宣言された `id` と `version` メタデータの取得 |
| `s.Validate(f)`, `s.ValidateValue(v)` | `*lkal.File`（ソース位置および `Error.Path` 付き）または任意の `lkal.Value` を検証する（`L501`–`L512`）。`ValidateValue` と `Complete` は、値が LKAL の構造規則を破るとき（重複キー、混合リスト、1000 段を超える入れ子、`Set` と同じケース）`L403` を返す |
| `s.Default(path)` | スキーマ上の `/` パスに宣言された `default` 値（`lkal.Value`）を取得する |
| `s.Complete(v)` | 親の `Record` がすでに存在する場合に限り、省略された任意フィールドへ宣言的 `default` を補完した新しい `lkal.Value` を返す（冪等・非破壊） |
| `s.InactiveVariantFields(v)` | 解決済みの `discriminator` に対して非選択の `variant` のみに属する存在フィールドの正準 `/` パスを辞書順で返す（読み取り専用・非破壊・デフォルト非割り当て。構造違反や非レコードの `v` には `L403` を返す） |

#### スキーマ言語 0.3

| 追加機能 | 振る舞い | 検証コード |
| --- | --- | --- |
| `min-exclusive`, `max-exclusive` | `.int`・`.decimal`・`.quantity` の排他的な下限・上限（同じ側の `min`/`max` とは併記不可） | `L504` |
| `unit-scales` と量の `min`/`max`/`min-exclusive`/`max-exclusive` | `units` に代わる単位と換算係数の表（`units` と併記不可）。`数値部 × 係数` の厳密な有理数比較で量の上下限を検査する。コア言語は単位を換算せず、`Equal(1024Mi, 1Gi)` は `false` のまま | `L507`（許可外の単位）、`L504`（範囲外） |
| `discriminator`, `variant` | 必須の単一型 `.enum` フィールドで網羅的な `variant` ブロックを選択する（入れ子可）。選ばれなかった `variant` のみに属するフィールドは、`open = true` のレコードでも拒否される | `L502`（必須フィールド欠落）、`L503`（非選択 `variant` のフィールド） |
| `at-least-one`, `at-most-one`, `non-decreasing` | レコードや `variant` 上の 2 つ以上の兄弟フィールド名を並べた制約（`non-decreasing` は存在する数値または同一 `unit-scales` の量を比較） | `L502`（`at-least-one`）、`L511`（`at-most-one`）、`L504`（`non-decreasing`） |
| `key-ref` | 宣言元レコードから下向きにたどる `from`/`to` パス（`*` は `.map` の全エントリを表し、`from` は `.string` または `.string` の `.list`、`to` は `*` なしの `.map` が終点） | `L512` |

```lkal
@lkal "0.1"

lkal-schema = "0.3"

def "memory" {
  type = .quantity
  unit-scales { Mi = 1, Gi = 1024 }
  min = 64Mi
  max = 512Gi
}

root {
  field "claim" {
    type = .record
    discriminator = "mode"
    field "weight" { type = .decimal, min-exclusive = 0, max = 1 }
    field "min" { use = &def/memory }
    field "max" { use = &def/memory }
    field "mode" { type = .enum, required = true, values = [.exclusive, .shared] }
    variant "exclusive" {}
    variant "shared" {
      field "max-tenants" { type = .int, required = true, min = 2 }
    }
    at-least-one "bound" = ["min", "max"]
    non-decreasing "order" = ["min", "max"]
  }
}
```

上記のスキーマに対する診断の例:

```text
claim.lkal:5:9: L504 value out of range
  path: claim/max
  hint: must be >= min (4Gi)
claim.lkal:7:3: L503 unknown field
  path: claim/max-tenants
  hint: field "max-tenants" is not allowed when mode is .exclusive
```

`discriminator`/`variant` を持つレコードでは、`Complete` は本体のフィールドと選択された `variant` の `default` のみを補完し（選ばれなかった `variant` には注入しません）、`Default(path)` は本体のフィールドだけをたどります（`variant` 内のフィールドを通るパスには `(nil, false)` を返します）。また、`non-decreasing` の要素に `default` があるときは `Validate(v)` が成功しても `Validate(Complete(v))` が成功するとは限らないため、補完後の値を使う場合は `Complete` の後に検証してください。

## コマンド

```text
lkal version
lkal fmt [-w] [-l] [--json] FILE…
lkal check [--schema SCHEMA] [--json] FILE…
lkal schema check [--json] FILE…
lkal json [-plain] [--json] FILE
lkal from-json [--json] FILE
lkal get [-r] [--json] FILE PATH
lkal set [--schema SCHEMA] [--json] FILE PATH VALUE
lkal del [--json] FILE PATH
```

すべてのコマンドで `--json`（または `-json`）を付けると、エラーを1行の JSON 配列（`[{"file","line","col","code","message","hint"}]`、`Path` が空でないときは `"path"` を含む）として標準エラー出力に出します。`lkal check --schema SCHEMA` はパースに成功した各ファイルを `SCHEMA` で検証し、`lkal set --schema SCHEMA` は変更後のファイルをメモリ上で検証してからファイルまたは標準出力へ書き出します。`lkal schema check` はスキーマ文書単体を検証します。`FILE` に `-` を渡すと標準入力から読み込みます（`set -` と `del -` は更新後の正準形 LKAL を標準出力に出し、`fmt -w -` はエラーになります）。`get -r` は `String`、`Enum`、`Ref` の値を引用符や先頭の `.` / `&` なしの生形式で出力します。終了コードは `0` が成功、`1` が LKAL またはスキーマのエラー、`2` が使い方または I/O のエラーです。

```sh
lkal schema check app.schema.lkal
lkal check --schema app.schema.lkal web.lkal
lkal set --schema app.schema.lkal web.lkal service/web/container/app/image '"ghcr.io/acme/web:1.5.0"'
lkal get web.lkal service/web/container/app/port/http/number   # 8080
lkal get -r web.lkal service/web/container/app/image           # ghcr.io/acme/web:1.5.0
```

## リリース

`lkal version`（`--version` と `-version` も同じ）は、リンク時に埋め込んだ版（`-X main.version`、リリースタグ）を出します。未設定のときは `debug.BuildInfo` のモジュール版を使い、`go install` や手元の `go build` ではそちらが出ます。その版が空または `(devel)` のときは `devel` です。

タグ付きリリースは `main` から Release ワークフローで作ります。`v0.2.0` のような `version` 入力を含む手順は [`docs/RELEASING.md`](docs/RELEASING.md) にあります。このリポジトリは、そのワークフローを実行するまでリリースを公開しません。

## 開発

```sh
go test ./...
go test -race -short -count=1 -shuffle=on ./...   # 高負荷環境でタイミング検査をスキップ
go vet ./...
gofmt -s -l .
go test -run '^$' -fuzz=FuzzParse -fuzztime=30s
go test -run '^$' -fuzz=FuzzFormat -fuzztime=30s
go test -run '^$' -fuzz=FuzzFromJSON -fuzztime=30s
go test -run '^$' -fuzz=FuzzEqual -fuzztime=30s
go test -run '^$' -fuzz=FuzzParseValue -fuzztime=30s
go test -run '^$' -fuzz=FuzzPath -fuzztime=30s
go test -run '^$' -fuzz=FuzzStructured -fuzztime=30s
go test -run '^$' -fuzz=FuzzCompile -fuzztime=30s ./schema
go test -run '^$' -fuzz=FuzzValidate -fuzztime=30s ./schema
```

設計原則は [`docs/PRINCIPLE.md`](docs/PRINCIPLE.md)、設計上の意思決定は [`docs/ADR`](docs/ADR)（[DocDag](https://github.com/Kaikei-e/DocDag) で検証）に記録されています。

## ライセンス

[Apache License 2.0](LICENSE)
