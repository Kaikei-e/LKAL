---
title: 解決済みバリアント連鎖が許可しない存在フィールドを列挙する読み取り専用クエリ InactiveVariantFields を schema パッケージに公開する
status: accepted
date: 2026-12-08
depends-on: ["0015", "0006"]
---

# 0016: 解決済みバリアント連鎖が許可しない存在フィールドを列挙する読み取り専用クエリ InactiveVariantFields を schema パッケージに公開する

## コンテキスト

[[0015]] で導入したスキーマ言語 `"0.3"` の `discriminator` / `variant` は、`Complete` と `Validate` の間で次の不変条件を持つ。

- `Complete` は既存のレコードに欠落したデフォルト値を補うだけであり、欠落した親レコードを暗黙に生成しない（`schema/complete.go`）。また、弁別子が切り替わった後に残留した非選択 `variant` のフィールドを削除しない（[[0011]] 決定 4、[[0015]] 決定 7）。
- `Validate` / `ValidateValue` は、弁別子が有効な値 `T` を持つレコードにおいて、選ばれなかった `variant` だけが宣言するフィールドが存在すると、`open = true` のレコードであっても `L503`（`field "<name>" is not allowed when <discriminator> is .<T>`）で拒否する（[[0015]] 決定 4）。
- `Validate` / `ValidateValue` のエラー一覧は 20 件で打ち切られ（`schema/errors.go`）、`L503` は未知フィールド・`reserved` フィールド・非選択 `variant` フィールドの 3 種で共有される。

スキーマ由来のデフォルト葉を削除してから `Complete` を再実行する下流利用者が文書の弁別子を切り替えると、旧バリアントに属していたサブレコードがデフォルト葉の除去後に空レコード `{}` として残り、その後の `Validate` で `L503` となる。

しかし現行の `package schema` の公開 API（`Compile`, `CompileFile`, `ID`, `Version`, `Validate`, `ValidateValue`, `Default`, `Complete`、[[0012]]）には、あるデータ値の中で解決済みバリアント連鎖が許可しない存在フィールドを問い合わせる手段がない。`Default(path)` もレコード本体しかたどらない（[[0015]] 決定 7）。利用者に `discriminator` / `variant` の解決規則（入れ子バリアントを含む）を再実装させるとスキーマ実装との乖離を生むため、`package schema` に読み取り専用のクエリを公開する。

## 決定

### 1. メソッド名とシグネチャ

`package schema` に次のメソッドを追加する。

```go
func (s *Schema) InactiveVariantFields(v lkal.Value) ([]string, error)
```

- 入力を `lkal.Value` とし、`(*Schema).Complete`・`(*Schema).ValidateValue` と対称にする。これにより、パース済み `*lkal.File` の `f.Data()` だけでなく、葉の除去などメモリ上で加工した直後の値にも適用できる。
- 戻り値の各要素は [[0006]] の正準 `/` パス文字列とする。セグメントは `[A-Za-z0-9_.-]+` のみからなる非空文字列なら裸で、それ以外（空文字列 `""`、`/`、空白、`"`、`\`、改行、タブ以外の制御文字、非 ASCII 文字を含むキー）は LKAL 文字列リテラル（`\"`・`\\`・`\n`・`\r`・`\u{...}`）で引用符付きに整形する（`lkal.Error.Path`、[[0012]] と同一）。
- 構造的に妥当な LKAL レコード／マップのキーは先頭が `$` でない任意の妥当な UTF-8 文字列であり、[[0006]] のパス構文はこれを無損失に表現でき、`(*lkal.File).Get` / `Set` / `Delete` とそのまま往復する。
- 該当するフィールドが無い場合は `(nil, nil)` を返す。`Validate` のような 20 件の上限は設けず、すべての該当パスを返す。

### 2. 報告対象の厳密な意味論

`s.root` から入力の `lkal.Record` をスキーマに沿って走査し、以下の規則でパスを収集する。バリアント連鎖の解決は `Validate` と同一の規則（`resolveVariantChain` / `lookupEffectiveField`）を用いる。

- **非選択バリアント専用フィールド**: ある `.record` 仕様（`root` を含む）と実体 `lkal.Record` において、解決済みバリアント連鎖 `chain` と未解決の `variantSet`（`unresolvedVS`）を求める。存在するフィールド `f.Key` が次の 3 条件をすべて満たすとき、そのパスを報告する。
  1. レコード本体および `chain` で選択された各バリアントの有効フィールド集合に含まれない（兄弟バリアント同士が同名フィールドを宣言し、選択側にも存在する場合は許可されるため報告しない）。
  2. `unresolvedVS != nil` のとき、`unresolvedVS.allFieldNames` に含まれない。
  3. `chain` 内のいずれかの `variantSet` の全バリアントフィールド集合（`allFieldNames`）に含まれる。
- **`open = true` のレコード**: [[0015]] 決定 4 と同じく、`open = true` であっても非選択バリアントが宣言するフィールドは報告する。
- **報告したフィールドの内部へは降下しない**: 報告したフィールドの値がレコード等であっても、その子の走査は行わない。`Validate` はそのフィールド自体を 1 件の `L503` で打ち切り、また複数の非選択バリアントが同名フィールドに異なる型を宣言しうるため内部に一意なスキーマが定まらないからである。
- **弁別子が欠落または不正な場合**: 弁別子が存在しない、`.enum` 以外の型である、または宣言された `values` に含まれないときは、その階層の `variantSet` は未解決（`unresolvedVS`）となり、その配下のバリアントフィールドは報告しない（[[0015]] 決定 4 の規則 4 と一致）。ただし、そのレコードの本体のフィールドおよび既に解決済みの外側バリアントのフィールドは有効であるため、それらの値に対しては再帰的に走査を続ける。
- **入れ子の `variant`**:
  - 外側・内側の両弁別子が有効なとき、外側の非選択バリアント専用フィールドも、内側の非選択バリアント専用フィールドも報告する。
  - 外側弁別子が有効で内側弁別子が欠落または不正なとき、内側 `variantSet`（`unresolvedVS`）に属するフィールドは未解決として報告せず、外側の非選択バリアント専用フィールド（かつ `unresolvedVS.allFieldNames` に含まれないもの）だけを報告する。
- **`.map` の値と `.list` の要素**:
  - `.map` 仕様と実体 `lkal.Record` では、`key` 制約（`L510`）の成否にかかわらず全エントリについてエントリキーをパスセグメントとして `value` 仕様へ降下する（`Validate` / `Complete` と同一）。
  - `.list` は LKAL のデータモデルおよびスキーマ言語の不変条件によりスカラー要素のみを許可する（`path.go` の `L403 "use only scalars as list elements"`、`schema/schema.go` の `L601 "list items must be a scalar type"`）。したがって構造的に妥当な `.list` の要素に `.record` は現れず、妥当な `.list` 値は葉として扱う（非選択バリアントに属する `.list` 型フィールド自体は、そのフィールドパスで報告する）。`lkal.List` の要素に `lkal.Record` や `lkal.List` を含む非妥当な値が渡された場合は、下記の構造検査で `L403` を返す。
- **未知フィールドと `reserved` フィールド**: どのバリアントも宣言しない未知フィールド、および `reserved` フィールド（コンパイル時にバリアントフィールドとの重複が `L606` で禁止されている）は報告しない。これらは `Validate` の責務にとどめる。
- **型不一致・`.any`・スカラー共用体**: スキーマが `.record` または `.map` を期待する位置に `lkal.Record` 以外の値がある場合、またはスキーマがスカラー・`.list`・`.any`・スカラー共用体の場合は、そのノード以下へ降下しない。

### 3. 決定的な順序

返却する `[]string` は、Go 標準の文字列昇順（UTF-8 バイト列の辞書順、`slices.Sort`）で整列する。

- Go のマップ反復順や入力 `Record.Fields` の並び順に依存しない。`lkal.Equal` で等しい 2 つの値に対して常に同一のスライスを返す。
- ソース位置を持たない `ValidateValue` のエラー順（`Error.Path` の辞書順、[[0012]]）と一致する。
- 構造検査が重複キーを拒否し、かつ報告したフィールド内部へ降下しないため、結果のパスはすべて相異なり、互いに接頭辞関係を持たない。

### 4. エラー時の振る舞い

`(*Schema).Complete`（`schema/complete.go`）と同一の検査順序および `*lkal.ErrorList` 形式（`File: ""`, `Pos: lkal.Pos{}`, `Path: ""`）に従う。

1. `s == nil || s.root == nil`: `L601`（hint: `use a non-nil schema`）。
2. `lkal.ValueHint(v)` が空でない場合（`v == nil`、不正 UTF-8、`$` 始まりのキー、重複キー、ブロック入れ子 1000 段超過 `nest blocks at most 1000 levels deep`、リスト内の非スカラー要素 `use only scalars as list elements`、混在型リスト、不正な数値・量・列挙子・参照など）: `L403`（hint は `ValueHint` の返却値そのまま）。
3. `v` が `lkal.Record` でない場合: `L403`（hint: `expected a record`）。

デフォルト展開を行わないため、`default expansion exceeded 1000 levels` は発生しない。

### 5. 非破壊性およびデフォルト非割り当て

- 入力 `v` およびその内部スライス（`Record.Fields`, `List`, `Ref`）を一切変更しない。
- スキーマの `default` 値を割り当て・展開・注入せず、入力の正規化複製（`normalizeAndClone`）も行わない。

### 6. 適用対象のスキーマ版

コンパイル済みのすべての `*Schema`（`lkal-schema = "0.2"` および `"0.3"`）に適用する。`"0.2"` のスキーマには `discriminator` / `variant` が存在しないため、構造的に妥当な `lkal.Record` に対する結果は常に `(nil, nil)` となる。上記のエラー検査（`nil` スキーマ、非レコード入力、構造違反）は `"0.2"` スキーマでも同一に実行する。

### 7. バージョン更新と CHANGELOG 案

推奨するリリース版は **`0.4.0`** とする。スキーマ言語（`"0.2"` / `"0.3"`）およびデータ文書（`@lkal "0.1"`）は変更せず、`package schema` に後方互換な公開メソッドを 1 つ追加する変更である。

GREEN 完了時に `CHANGELOG.md` へ追加するエントリ案は次のとおり。

```markdown
## 0.4.0

### 追加

- `(*Schema).InactiveVariantFields(v lkal.Value) ([]string, error)`: 解決済みの `discriminator` / `variant` 連鎖が許可しない存在フィールドの正準 `/` パスを辞書順で返す読み取り専用クエリ（ADR 0016）。

### 互換性

- 既存の公開 API、スキーマ言語（`"0.2"`・`"0.3"`）、データ文書（`@lkal "0.1"`）、および CLI の振る舞いは変更していない。`"0.2"` のスキーマでは妥当なレコードに対し常に空の結果を返す。
```

## 根拠（調査結果・出典）

- **バリアント解決と `L503` の一致**: `schema/validate.go` の `resolveVariantChain`・`lookupEffectiveField`・`validateRecord` は、未解決 `variantSet` の `allFieldNames` を解決済み `chain` より先に確認することで、入れ子バリアントで外側が有効・内側が未解決のときに内側フィールドを誤って `L503` にしない不変条件を保っている（`schema/schema.go` で外側 `allFieldNames` に内側 `allFieldNames` がマージされるため必須）。この未宣言フィールドの 3 状態判定（未解決バリアントによる抑止・非選択バリアントによる禁止・いずれでもない）は `schema/validate.go` の `classifyUndeclaredVariantField` に切り出し、`validateRecord` と `collectInactiveVariantFields`（`schema/inactive.go`）の双方から呼び出すことで乖離を防ぐ。
- **`Complete` の責務境界**: `schema/complete.go` の `completeNode` は既存レコードにのみデフォルトを補い、欠落親レコードの生成も非選択バリアントの除去も行わない（[[0015]] 決定 7）。
- **正準 `/` パスの無損失性**: `path.go` の `validateValue` が許可するレコードキーは `$` で始まらない任意の妥当な UTF-8 文字列であり、`format.go`（`refBody`）および `internal/syntax/syntax.go`（`QuoteString`）は `[A-Za-z0-9_.-]` 以外の文字や空文字列を `\"`, `\\`, `\n`, `\r`, `\u{...}` で引用符付きに整形する。`lexer.go`（`lexScanRef`, `lexScanString`）と `path.go`（`parseRefBody`）はこの表現を無損失に元のセグメント列へ復号できる（[[0006]]）。
- **リストのスカラー限定不変条件**: `docs/PRINCIPLE.md` §4・Out of Scope、`path.go`（`validateValue`）、`schema/schema.go`（`checkListItems`）により、LKAL のリストはスカラーしか持てない。このため配列添字を含むパス構文は不要であり、すべてのレコード・フィールドが [[0006]] の名前付きパスで一意に指せる。
- **順序の `lkal.Equal` 不変性**: `docs/PRINCIPLE.md` §6 により `lkal.Equal` はレコードのフィールド順を区別しない。辞書順整列を採用することで `lkal.Equal` な入力に対する出力の一致と、[[0012]] の `ValidateValue` の `Path` 順との整合を両立できる。
- **バージョニング（`CHANGELOG.md` の履歴）**: 本リポジトリの `CHANGELOG.md` では、`0.2.0 - 2026-11-21` が「`github.com/Kaikei-e/LKAL/schema` の `Compile`、`Validate`、`ValidateValue`、`Default`、`Complete`」（および「`Error.Path` と `(*File).Locate`」）を追加したマイナー版、`0.3.0 - 2026-12-06` が「スキーマ言語 `"0.3"`」を追加したマイナー版（「Go の公開 API は変更していない（新たにエクスポートした識別子はない）」）であり、記載されている既存版は `0.1.0`・`0.2.0`・`0.3.0` のみで公開 API を追加したパッチ版は存在しない。新たな公開メソッドを追加する本変更もこれに合わせてマイナー版（`0.4.0`）とする。

## 検討した代替案

1. **生のセグメント列 `([][]string, error)` を返す**: 不採用。[[0006]] の正準 `/` パスがすべての妥当な UTF-8 マップキーを無損失に表現でき、`(*lkal.File).Delete(path)` や `lkal.Error.Path` とそのまま接続できるため、呼び出し側に毎回のエスケープ整形を強いる理由がない。
2. **`Complete` で非選択バリアントのフィールドを自動削除する、または変更系メソッド（`Prune` 等）を設ける**: 不採用。`Complete` は単調なデフォルト補完にとどめるべきであり、弁別子の誤編集時に既存データを黙って消去するとデータ損失を招く。また `lkal.Value` 上の変更では `*lkal.File` のコメントや書式を保った削除ができない。読み取り専用クエリなら、空レコードのみを削除する・構文木上で `Delete` するといった制御を呼び出し側に委ねられる。
3. **`Validate` / `ValidateValue` のエラーから `L503` の `Hint` を文字列解析する**: 不採用。`L503` は未知フィールド・`reserved` フィールド・非選択バリアントフィールドで共有されており、`Hint` は機械解析用の契約ではない。さらに `Validate` は `maxErrors = 20` で打ち切るため（`schema/errors.go`）、21 件以上の非選択バリアントフィールドを漏れなく取得できない。
4. **入力レコードの出現順でパスを返す**: 不採用。`lkal.Equal` で等しい 2 つの値に対しフィールド順の違いで異なる結果を返すことになり、決定的な処理やテスト比較を損ねる。
5. **リリース版を `0.3.1` にする**: 不採用。エクスポートされたメソッドを増やす変更はバグ修正ではなく公開 API の拡張であり、パッチ版に含めると `0.3.x` 間の API 契約が曖昧になる。

## 影響とトレードオフ

- **得るもの**: 利用者が `discriminator` / `variant` 解決を再実装せずに、弁別子切替後の残留フィールドを正確・網羅的（20 件制限なし）・決定的に特定でき、`(*lkal.File).Delete` や `lkal.Value` からの除去後に `Complete` + `Validate` を安全に再実行できる。
- **失うもの・引き受けるリスク**: `package schema` の公開メソッドが 8 個から 9 個に増える。また 20 件の上限を設けないため、巨大な文書で多数の非選択バリアントフィールドがある場合は結果スライスがその件数に比例する（ただし入力文書サイズに対して線形以下）。
- **今後の課題**: [[0014]] の手順に従い、本 ADR の規則を固定する RED テストを追加した後、GREEN コミットで実装と `CHANGELOG.md` の更新を行う。

## 関連ADR

- [[0015]]: `discriminator` / `variant` の意味論、入れ子バリアント、`L503` 規則、`Complete` / `Default` の振る舞いの基盤（`depends-on`）。
- [[0006]]: 返却する正準 `/` パス文字列の構文と `Get` / `Set` / `Delete` との互換性の基盤（`depends-on`）。
- [[0011]]: `Complete` の純粋性・冪等性およびスキーマ検証エラー体系の前提。
- [[0012]]: `package schema` の公開 API 一覧と `Error.Path` の辞書順整列規則。
- [[0014]]: RED テスト先行・GREEN 実装分離の TDD ワークフロー。
