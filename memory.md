# LT 制作メモ

このプロジェクト固有の判断・気づき・落とし穴を時系列で残す。

## 決まった軸（2026-05-19）

ユーザー（tesso）との対話で決まったストーリー：
**shift/reset を Go で再現したくなり、panic をハックして goroutine を半死にさせる方向で攻め、最後に Go の型システム（答え型変換）で倒れる**。
発想の面白さで魅せる方向。社内エンジニア向け 15 分 LT。
スライドは tesso 本人が後で作成、本リポジトリは「話す原案」まで。

## 重要な設計判断

### サンプルコードは「動くもの＋動かないもの」のペアで見せる
- 試み 2 で **one-shot は動く `k(10)` の例** と **multi-shot で詰む `k(k(10))` の例** を両方見せる
- 「動かないコードを見せる」のが発想で魅せる LT の核
- これがそのまま「Go チームが iter.Pull で one-shot だけ降ろした」という結論につながる

### toolexec はサブストーリーに格下げ
- ユーザーの一言「AST 書き換えはコード書き換えだから微妙」で判断
- メインの「panic→goroutine 半死に→one-shot で止まる」のストーリーの後に、別ベクトルの抜け道として軽く触れる
- garble / Orchestrion はその実例として紹介

### Asai 浅井先生のチュートリアルを必読扱い
- 日本語で一番丁寧、現役の研究者がメンテナンスしている
- LT の語り口（コルーチン・例外・非決定計算が同じ道具で書ける）はここから

## サンプルコード検証メモ

`output/script.md` の試み 2 のサンプルコードについて、手でトレース済み（2026-05-19）。

- `k(10)` 一回呼び：body goroutine が一度だけ復活、`1+10=11` を返す。正しく動く
- `k(k(10))` 二回呼び：一回目で body goroutine が終了、二回目の `p.toBody <- 11` で受信者なしのデッドロック。**狙い通り動かない**

LT 当日、`go vet` や `go run` で実演する場合はこのデッドロックを `panic: all goroutines are asleep` で見せられる。実演入れるならスライドにターミナル画像を仕込むと刺さる（tesso 判断）。

## 想定リスク

1. **コードの読み下しで時間オーバー**：試み 2 のコードが二画面分あり、最も時間を食うパート。1.5 分で抜ける練習を当日前にする
2. **答え型変換の説明が刺さらない**：Scala 例で踏ん張る。深追いされたら「型理論の話で 1 時間枠ほしい」と逃げてOK
3. **質問で coroswitch の中身を聞かれる**：runtime/coro パッケージは internal なので一般プログラマは触れない、と正直に答える

## 想定外質問の対処

- 「OCaml 5 の effect handler との関係は？」 → 同じファミリー、effect handler は delimited continuations を意味論に持つ
- 「Loom（Java）や Kotlin の coroutine との関係は？」 → 内部で one-shot 限定継続を使っている、構造は半死 goroutine と同じ
- 「具体的に Go で shift/reset がほしくなる業務シーンは？」 → 正直、滅多にない。一回欲しくなったら多くは状態機械か channel で書ける、と答える

## 進捗

- [x] 軸の決定（LT として）
- [x] 予習リスト作成（reading-list.md）
- [x] 骨子・時間配分（outline.md）
- [x] 原案 v1
- [x] 自己レビュー
- [x] 原案 v2（one-shot/multi-shot の正直な説明に書き直し）
- [x] サンプルコードの手トレース検証
- [x] 原案 v3（panic→toolexecオチに振り直し）
- [x] 原案 v4（スタック捕捉軸＋Adam Langley引用、ただし「panic書き換え」は技術的に空想寄り）
- [x] **方針転換**: panic 書き換えではなく「Shift の評価文脈 E[□] を AST から取り出す」CPS 化に変更（docs/shift-reset-ast-transform.md）
- [x] LT 原案を raw/ に退避（保存はしておく）
- [x] MVP 実装: cmd/cctool, internal/transform, cc/, examples/basic, examples/sideeffect
- [x] テスト 7 ケース通過、basic で 23、sideeffect で 205+sideA=1+sideB=2 を確認

## 実装メモ（2026-05-19）

### 動いた

- `cc.Reset(func() T { return E[cc.Shift(...)] })` パターンの認識
- `+` 二項演算ツリーを上向きに辿って評価文脈 `E[□]` を抽出
- `Shift` より左の部分式を `__cctmpN` に hoist（副作用 1 回保証）
- `Shift` 位置を `__cc_v` で置換した `__cc_k` を合成
- `return shiftBody(__cc_k)` で締める

### ハマった

- AST 合成ノードにポジション情報がないと go/printer が改行を入れる
  - go/format.Source も解決しない（元の位置を尊重するため）
  - 解決: テスト側で `strings.Fields` 経由の whitespace 寛容比較に切替
- printer 出力に紛れる余計な改行は実害なし（Go コードとしては合法）

### MVP 対象外

実装側で明示的にエラー化:
- 複数 `cc.Shift` （MVP: exactly one）
- `+` 以外の演算子
- 単一 return 以外の body
- 関数 lit の引数なし＋戻り値1個以外

これらの拡張は後続イシュー化候補。
