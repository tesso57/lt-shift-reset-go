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

go build -toolexec="$PWD/cctool" -o ./strings ./examples/strings
./strings          # => Hello, World!

go build -toolexec="$PWD/cctool" -o ./multi ./examples/multi
./multi            # => 240 (k(10)=90, k(20)=80, k(30)=70 を足し合わせ)
```

## まとめてビルドして中間生成物を全部見る

```bash
./scripts/build-all.sh
```

cctool をビルドしてから、全 example について以下を `out/<example>/` 配下に並べる:

| ファイル | 内容 |
| --- | --- |
| `01-source.go` | 元のソース |
| `02-rewritten.go` | cctool 書き換え後（`go tool compile` に渡るもの） |
| `03-asm.txt` | `go build -gcflags='-S -l'` の出力（アセンブリ） |
| `04-bin` | 実行バイナリ |
| `05-output.txt` | バイナリ実行時の標準出力 |

```bash
ls out/basic/
# 01-source.go  02-rewritten.go  03-asm.txt  04-bin  05-output.txt
diff out/basic/01-source.go out/basic/02-rewritten.go    # 書き換え前後の差分
cat out/basic/05-output.txt                              # => 23
```

## 書き換え結果を 1 個だけ覗く

`cctool` は環境変数を 2 つ見る:

| 変数 | 効果 |
| --- | --- |
| `CCTOOL_DUMP=<dir>` | 書き換え後の .go を `<dir>/<import-path>/<basename>` に保存 |
| `CCTOOL_VERBOSE=1` | stderr に `cctool: rewrote <orig> → <temp> [dump=<dump>]` を出す |

```bash
rm -rf ./out
CCTOOL_DUMP=./out CCTOOL_VERBOSE=1 \
  go build -a -toolexec="$PWD/cctool" -o ./basic ./examples/basic
cat ./out/github.com/tesso57/lt-shift-reset-go/examples/basic/main.go
```

`-a` は **ビルドキャッシュを無効化** するために重要。キャッシュが効いていると cctool が呼ばれず、書き換えが起きない。

例: `examples/basic/main.go` → 書き換え後:

```go
func main() {
    x := cc.Reset(func() int {
        __cc_k := func(__cc_v int) int {
            return 10 + __cc_v
        }
        return func(k func(int) int) int {
            return k(1) + k(2)
        }(__cc_k)
    })
    fmt.Println(x) // 23
}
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
│   ├── sideeffect/main.go                 # 期待値 205, sideA=1回, sideB=2回
│   ├── strings/main.go                    # string 連結 (Hello, World!)
│   ├── multi/main.go                      # 100 - Shift、k を 3 回呼んで 240
│   ├── excited/main.go                    # k(k(k(...))) で "!" が 3 個増える
│   ├── generator/main.go                  # Shift 本体のループで yield + back の対話を観察
│   └── prep/main.go                       # Shift より左の計算は 1 回だけ走る (hoist)
└── raw/                                   # 旧 LT 原案などの調査素材
    ├── reading-list.md
    ├── lt-script-v4.md
    └── lt-outline-v3.md
```

## MVP の対象範囲

`docs/shift-reset-ast-transform.md` の通り、以下に限定する。

- `cc.Reset(func() T { return <expr> })` の単一 return 形のみ
- `<expr>` 内に `cc.Shift(...)` がちょうど 1 個
- `<expr>` は非短絡二項演算子 (`+`, `-`, `*`, `/`, `%`, `&`, `|`, `^`, `<<`, `>>`, `==`, `!=`, `<`, `>`, `<=`, `>=`) のツリーと `cc.Shift` のリーフのみ
- 任意の型 `A`, `T`（int / string / 構造体など generic に対応）
- 副作用は `Shift` より左にある部分式を一時変数に hoist

## 対象外（明示的に拒否）

- 複数の `cc.Shift`
- ネストした `cc.Reset`
- 短絡演算子 `&&` / `||`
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
