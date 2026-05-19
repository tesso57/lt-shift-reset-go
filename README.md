# lt-shift-reset-go — Go AST 変換で限定継続を実験する

`go build -toolexec` で `go tool compile` を横取りし、AST レベルで `cc.Reset` / `cc.Shift` 呼び出しを **インライン CPS 変換** に書き換える実験プロジェクト。

設計の根拠は `docs/shift-reset-ast-transform.md` を参照。

## 何ができるか（MVP）

入力:

```go
x := cc.Reset(func() int {
    return 10 + cc.Shift(func(k func(int) int) int {
        return k(1) + k(2)
    })
})
```

これを `-toolexec=cctool` 経由でビルドすると、コンパイル直前に AST が次のように書き換わる。

```go
x := cc.Reset(func() int {
    __cc_k := func(__cc_v int) int {
        return 10 + __cc_v
    }
    return func(k func(int) int) int {
        return k(1) + k(2)
    }(__cc_k)
})
```

`k(1) + k(2)` は `(10+1) + (10+2) = 23` になる。

副作用を持つ式は、`Shift` より左で評価される部分が一時変数に逃がされる:

```go
return sideA() + cc.Shift(...) + sideB()
```

→

```go
__cctmp1 := sideA()                       // 1 回だけ評価
__cc_k := func(__cc_v int) int {
    return __cctmp1 + __cc_v + sideB()    // sideB は k 呼び出しごとに評価
}
return shiftBody(__cc_k)
```

## 使い方

```bash
go build -o ./cctool ./cmd/cctool
go build -toolexec="$PWD/cctool" -o ./basic ./examples/basic
./basic            # => 23

go build -toolexec="$PWD/cctool" -o ./sideeffect ./examples/sideeffect
./sideeffect       # x=205, sideA 1回, sideB 2回
```

## ディレクトリ構成

```
.
├── README.md                              # このファイル
├── memory.md                              # 制作判断と気づき
├── docs/
│   └── shift-reset-ast-transform.md       # 設計メモ（決定的な仕様）
├── cc/
│   └── cc.go                              # マーカーパッケージ（tesso が後で差し替える想定）
├── cmd/
│   └── cctool/main.go                     # toolexec ラッパー
├── internal/
│   └── transform/                         # AST 変換ロジックとテスト
│       ├── transform.go
│       └── transform_test.go
├── examples/
│   ├── basic/main.go                      # 期待値 23
│   └── sideeffect/main.go                 # 期待値 205, sideA=1回, sideB=2回
└── raw/                                   # 旧 LT 原案などの調査素材
    ├── reading-list.md
    ├── lt-script-v4.md
    └── lt-outline-v3.md
```

## MVP の対象範囲

`docs/shift-reset-ast-transform.md` の通り、以下に限定する。

- `cc.Reset(func() T { return <expr> })` の単一 return 形のみ
- `<expr>` 内に `cc.Shift(...)` がちょうど 1 個
- `<expr>` は `+` の二項演算ツリーと `cc.Shift` のリーフのみ
- 副作用は `Shift` より左にある部分式を一時変数に hoist

## 対象外（明示的に拒否）

- 複数の `cc.Shift`
- ネストした `cc.Reset`
- `+` 以外の演算子
- `return` 以外の文中の `cc.Shift`
- 制御構造（`if` / `for` / `switch` / `defer` / `go` / `select`）を跨ぐ `cc.Shift`

これらは現状エラーで拒否する。後続課題。

## テスト

```bash
go test ./internal/transform/...
```

7 ケース通過。

## 履歴メモ

このリポジトリは元々「shift/reset を Go でやる LT」の原案置き場として作られた。実装に振り切ったあとも、初期の調査結果（Asai 浅井先生のチュートリアル、Adam Langley 2009 年の golang-nuts 投稿、garble / Orchestrion など）は `raw/` に残してある。
