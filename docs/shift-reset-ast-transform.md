# Go AST 変換による限定継続の実験メモ

## 目的

Go の `-toolexec` を用いてコンパイル直前に AST 変換を挟み、`shift/reset` 風の限定継続を実験的に実装する。

ここでの目的は、`panic/recover` の単なる置き換えではない。`Shift` が現れた位置から `Reset` の終端までの「残りの計算」を AST 上から取り出し、それを明示的な関数 `k` として構成することである。

## やりたいこと

入力コードとして、次のような形を想定する。

```go
x := cc.Reset(func() int {
    return 10 + cc.Shift(func(k func(int) int) int {
        return k(1) + k(2)
    })
})
```

Shift の位置を穴 □ として見ると、残りの計算は次の形である。

```go
10 + □
```

したがって、変換後には概念的に次のような `k` を生成したい。

```go
k := func(v int) int {
    return 10 + v
}
```

その結果、`k(1) + k(2)` は `(10 + 1) + (10 + 2)` となり、全体の結果は **23** になる。

## なぜ toolexec を使うのか

通常の Go の関数呼び出しでは、`cc.Shift(...)` は自分がどの式の中に置かれているかを知ることができない。

たとえば、次の Shift は外側に `10 + □` という文脈を持っている。

```go
return 10 + cc.Shift(...)
```

しかし、通常の関数として実装された `Shift` からは、この `10 + □` を観測できない。

AST 変換を行うと、`Shift` がどの式の中にあるかを構文木として解析できる。そのため、`Shift` の周囲にある評価文脈を取り出し、`k` として明示的に生成できる。

## MVP の対象範囲

最初の MVP では、対象を大きく制限する。

対応する形は以下のみとする。

```go
cc.Reset(func() T {
    return <expr>
})
```

さらに、`<expr>` の中に `cc.Shift(...)` がちょうど 1 個だけ現れるものを対象にする。

```go
return E[cc.Shift(func(k func(A) T) T {
    ...
})]
```

ここで `E[□]` が、`Shift` から `Reset` までの残りの計算である。

## 変換の基本方針

変換は次の手順で行う。

1. `cc.Reset(func() T { return expr })` を見つける。
2. `expr` の中から `cc.Shift(...)` を探す。
3. `Shift` の位置を穴 □ として、評価文脈 `E[□]` を取り出す。
4. `E[□]` を `func(v A) T { return E[v] }` に変換する。
5. `Shift` の本体に、その `k` を渡して実行する。

単純な例では、次の変換になる。

入力:

```go
return 10 + cc.Shift(func(k func(int) int) int {
    return k(1) + k(2)
})
```

概念的な変換後:

```go
k := func(v int) int {
    return 10 + v
}

return func(k func(int) int) int {
    return k(1) + k(2)
}(k)
```

## 副作用の扱い

重要なのは、副作用を持つ式の評価順である。

たとえば、次の例を考える。

```go
return sideA() + cc.Shift(func(k func(int) int) int {
    return k(1) + k(2)
}) + sideB()
```

`Shift` に到達した時点で、`sideA()` はすでに評価済みである。一方で、`sideB()` はまだ評価されていない。

したがって、期待する挙動は次である。

```
sideA() は 1 回だけ実行される
sideB() は k が呼ばれるたびに実行される
```

そのため、単純に次のような `k` を作るのは誤りである。

```go
k := func(v int) int {
    return sideA() + v + sideB()
}
```

これでは `k` を複数回呼んだとき、`sideA()` も複数回実行されてしまう。

正しくは、`Shift` より前に評価される式を一時変数に逃がす必要がある。

```go
tmpA := sideA()

k := func(v int) int {
    return tmpA + v + sideB()
}
```

このようにすると、`sideA()` は `Shift` 到達前の計算として 1 回だけ実行され、`sideB()` は残りの計算の一部として `k` の呼び出しごとに実行される。

## 最初に対応する式

最初は、次のような単純な式に対応する。

```go
return const + Shift(...)
return ident + Shift(...)
return callBefore() + Shift(...)
return callBefore() + Shift(...) + callAfter()
```

特に、`+` のような二項演算子から始める。
Go の二項演算子は左から右に評価されるため、`Shift` より左側にある式は評価済み、右側にある式は継続側に残るものとして扱う。

## 最初は対応しないもの

MVP では、次は対応しない。

```
複数の Shift
ネストした Reset
return 以外の文中にある Shift
if / for / switch をまたぐ Shift
defer
go statement
select
break / continue / goto
名前付き返り値
型パラメータ
メソッド値の細かい評価順
panic / recover との相互作用
```

これらは後続の課題とする。

## 実装方針

実装は `toolexec` で `go tool compile` の前にラッパーを挟む。

流れは以下である。

```
go build -toolexec=...
  ↓
toolexec wrapper が compile 呼び出しを受け取る
  ↓
compile 対象の .go ファイルを読む
  ↓
AST を構築する
  ↓
cc.Reset / cc.Shift を含む箇所を変換する
  ↓
一時ディレクトリに変換後の .go ファイルを書き出す
  ↓
compile の引数を一時ファイル側へ差し替える
  ↓
本物の go tool compile を実行する
```

## 実験としてのゴール

最初のゴールは、次のコードが動くことである。

```go
x := cc.Reset(func() int {
    return 10 + cc.Shift(func(k func(int) int) int {
        return k(1) + k(2)
    })
})
```

期待する結果は **23** である。

次に、副作用の例を動かす。

```go
x := cc.Reset(func() int {
    return sideA() + cc.Shift(func(k func(int) int) int {
        return k(1) + k(2)
    }) + sideB()
})
```

期待する観測は次である。

```
sideA() は 1 回
sideB() は 2 回
```

この結果が得られれば、AST 変換によって「残りの計算」をある程度正しく捕捉できていると言える。

## この実験の位置づけ

`panic/recover` で実現できるのは、基本的には **escape continuation** である。つまり、現在の計算を捨てて外側へ脱出することはできるが、残りの計算を関数として再利用することはできない。

一方、この AST 変換では、`Shift` の周囲の評価文脈を構文木から取り出し、明示的な関数 `k` として生成する。

そのため、この実験は `panic/recover` のラップではなく、Go の式を **限定的に CPS 変換する試み** である。

## 今後の拡張

MVP の後は、次を検討する。

```
if 式相当の制御フローへの対応
複数 return への対応
複数 Shift への対応
ネストした Reset への対応
型推論と go/types による検査
副作用を考慮した評価順の一般化
SSA ベースの変換への移行
```

最終的には、Go の既存構文の範囲で、限定継続をどこまで自然に表現できるかを調べる。
