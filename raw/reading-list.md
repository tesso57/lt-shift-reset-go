# 予習リスト

LT 前に読むべき記事。理解の不安が大きい「shift/reset・call/cc」と「Go の toolexec」を 3 本ずつ。各記事に「LT のどのパートに効くか」「どこを読めば足りるか」を付記。

## shift/reset・call/cc（限定継続）

### 1. 浅井健一「shift/reset プログラミング入門」(2011)
http://pllab.is.ocha.ac.jp/~asai/cw2011tutorial/main-j.pdf

- LT 全体のベース。**最優先**
- ACM SIGPLAN Continuation Workshop 2011 のチュートリアル日本語版
- ゼロから shift/reset を導入し、コルーチン・非決定計算まで触れる
- 読むべき箇所：1〜3章で `reset { 1 + shift k. k(k(10)) }` の動きを手で追えるようにする。4章のコルーチンと5章の非決定計算は LT の「これ一個で全部書ける」の根拠になる

### 2. Wikipedia「Delimited continuation」
https://en.wikipedia.org/wiki/Delimited_continuation

- **shift/reset・control/prompt・shift0/reset0・call/cc の関係を地図化する**ためのリファレンス
- LT で「shift/reset は family の一員」と一言触れる根拠になる
- 読むべき箇所：History 節と Operators の比較表だけで足りる

### 3. nymphium「delimited continuation の夏」(2018)
https://nymphium.github.io/2018/07/19/delimited-continuation%E3%81%AE%E5%A4%8F.html

- 日本語、実装視点。**プログラマ向けに翻訳された浅井チュートリアル**として読める
- OCaml の delimcc やコルーチン実装の感覚をつかめる
- Go の coroutine / channel 案と頭の中で対応づけられるようになる

> 補助: 答え型変換（answer-type modification）の感触が知りたければ Scala の `scala-continuations` のドキュメント（[A Taste of 2.8: Continuations](https://www.scala-lang.org/old/node/2096)）を流し読みすると `@cps[T]` の感じがつかめる。LT で型の話を出すなら 5 分だけ。

---

## Go の `-toolexec`

### 1. cmd/go 公式ドキュメント（`-toolexec` 節）
https://pkg.go.dev/cmd/go

- **一次資料。LT で引用するならここ**
- 「Build flags」の `-toolexec 'cmd args'` の段落と、`TOOLEXEC_IMPORTPATH` の記述まで読む
- 読むべき箇所：`-toolexec` の 1 段落、それだけ。仕様の核は短い

### 2. Datadog「Orchestrion: Compile-time auto-instrumentation for Go」
https://www.datadoghq.com/blog/go-instrumentation-orchestrion/

- **toolexec の実例として最も解像度が高いブログ**
- compile を横取りして AST 書き換え、link を横取りして `importcfg.link` を書き換える、という典型の全パターンを 1 本でカバー
- 読むべき箇所：「How it works」セクションを 1 回通読すれば、LT で「実例：Orchestrion」と言える厚みになる

### 3. golang/go Issue #69887「proposal: cmd/go: compile-time instrumentation and `-toolexec`」
https://github.com/golang/go/issues/69887

- **現状の限界と将来像が議論されている提案スレッド**
- Orchestrion 開発者が起票しており、toolexec で何ができて何が苦しいかが当事者目線で書かれている
- 読むべき箇所：起票本文（最初の長文コメント）と、トップコントリビュータの返信 2〜3 個。LT の「理論上できる、現実にはやらない」の根拠になる

> 補助: 実コード読みたければ [DataDog/orchestrion](https://github.com/DataDog/orchestrion) と [burrowers/garble](https://github.com/burrowers/garble) の `main.go` 冒頭を 30 行ずつ眺めると、`os.Args[1]` の basename で `compile`/`link`/`asm` を分岐する典型パターンが体に入る。

---

## 読む順（おすすめ）

1. cmd/go 公式の `-toolexec` 節（5 分）
2. 浅井チュートリアル 3 章まで（30 分）
3. Wikipedia Delimited continuation（10 分）
4. Datadog Orchestrion ブログ（15 分）
5. nymphium のブログ（20 分）
6. Issue #69887（15 分）

合計 1 時間半でいちおう LT を話せる温度になる想定。
