# Changelog

このファイルは利用者向けの変更履歴です。日付の無い版は、まだタグを打っていません。

## 0.4.0 - 2026-12-09

### 追加

- `(*Schema).InactiveVariantFields(v lkal.Value) ([]string, error)`: 解決済みの `discriminator` / `variant` 連鎖が許可しない存在フィールドの正準 `/` パスを辞書順で返す読み取り専用クエリ（ADR 0016）。

### 互換性

- 既存の公開 API、スキーマ言語（`"0.2"`・`"0.3"`）、データ文書（`@lkal "0.1"`）、および CLI の振る舞いは変更していない。`"0.2"` のスキーマでは妥当なレコードに対し常に空の結果を返す。

## 0.3.0 - 2026-12-06

### 追加

- スキーマ言語 `"0.3"`（`lkal-schema = "0.3"`）と自己記述メタスキーマ `schema/meta-0.3.lkal`（`lkal:meta/0.3`）。
- 9 つのキーワード: `min-exclusive`、`max-exclusive`、`unit-scales`、`discriminator`、`variant`、`at-least-one`、`at-most-one`、`non-decreasing`、`key-ref`。
- `.quantity` の `min`・`max`・`min-exclusive`・`max-exclusive` 境界（`unit-scales` による有理数の厳密比較）。
- 検証エラーコード `L511`（`conflicting fields`）と `L512`（`unresolved key reference`）。

### 変更

- `L607` の hint を `this implementation accepts "0.2" and "0.3"` に変更した。
- `lkal-schema = "0.2"` のスキーマで 0.3 のキーワードを使ったときの `L601` の hint を `<keyword> requires lkal-schema = "0.3"` にした。0.3 でもその位置に書けないキーワードでは、従来の未知フィールドの hint のままにする。

### 互換性

- `lkal-schema = "0.2"` のスキーマは、上記の 2 つの hint を除いて v0.2.0 と同一に動作する。`schema/meta.lkal` は 1 バイトも変更していない（凍結）。
- 0.3 は 0.2 の上位集合であり、コンパイルできる 0.2 のスキーマの `lkal-schema` を `"0.3"` に書き換えてもコンパイル結果と検証結果は変わらない。
- Go の公開 API は変更していない（新たにエクスポートした識別子はない）。データ文書も `@lkal "0.1"` のままである。

### 既知の制限

- `.int` に `min-exclusive = 1, max-exclusive = 2` のように整数を含まない区間を書いても、空区間の判定は有理数上で行うためコンパイル時には検出しない。
- `.map` の複合キーによる `unique-by`、厳密に増加する順序（`<`）のフィールド群制約、文字列の順序比較、および文書をまたぐキー参照は提供しない。
- `default` 展開の循環検査は選択されるバリアントにかかわらず全バリアントのフィールドを辿るため、選択されたバリアント経由では停止する `default` であっても型が循環していれば `L606` で拒否する。

## 0.2.0 - 2026-11-21

この版はタグ `v0.2.0` だけがあり、GitHub Release とビルド済みバイナリはありません。

### 追加

- v0.2 スキーマ言語。スキーマは `@lkal "0.1"` 文書で、`lkal-schema = "0.2"` を持つ。
- `github.com/Kaikei-e/LKAL/schema` の `Compile`、`Validate`、`ValidateValue`、`Default`、`Complete`。
- 検証エラー `L501`〜`L510` とスキーマコンパイルエラー `L601`〜`L607`。
- `lkal check --schema`、`lkal set --schema`、`lkal schema check`。
- `Error.Path` と `(*File).Locate`。`lkal version`。

### 変更

- スカラー共用体の `one-of` は、共用体のすべての型を制約できないとき `L606` になる。`.int` と `.decimal` は同じ 10 進の許可集合を共有する。
- 循環する `default` 展開はコンパイル時に `L606` で拒否する。
- `lkal-schema` が `"0.2"` 以外の文字列のときは `L607` だけを返す。
- `Set` で置き換えた値のスキーマエラーは、値に位置が無いときキーの位置を使う。

## 0.1.0

v0.1 の文書構文、正準形、LKAL-JSON、パス操作、`lkal` コマンド。この版のタグは打っていません。
