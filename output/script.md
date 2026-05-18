# 話す原案 v4：shift/reset を Go の panic でやろうとして toolexec まで来た話

15 分 LT。社内エンジニア向け。発想の面白さで魅せる。スライドは tesso 本人が後で作成。
v3 から **「壁はスタック捕捉」「toolexec は panic を操作する道具」「Adam Langley 引用で締める」** に振り直し、つかみ短縮、goroutine の話を削除。

---

## 0:00–0:45  つかみ

`shift` と `reset` という命令、聞いたことあるでしょうか。

これは **限定継続（delimited continuations）** という仕組みで、これがあると例外も `yield` もバックトラック探索も **同じひとつの道具で書ける** ようになる、けっこう尖った機能です。

今日はこれを **Go で再現したくなって、panic に手を出して、最後に `-toolexec` でビルドそのものをハックしようとした話** をします。
コード少なめ、発想 7・実装 3 で。

---

## 0:45–3:45  shift/reset とは

`shift`/`reset` は Danvy と Filinski という二人の研究者が 1989 年に定式化したやつです。

`reset { … }` で **継続の区切り** を置く。
`shift k. 本体` と書くと、外側 reset までの残り計算が `k` という **普通の関数** として本体に渡される。

ポイントは **`k` が普通の関数** だということ。

- 何度でも呼べる
- 呼ばないこともできる
- 後で取っておいて呼んでもいい

具体例を一つだけ。

```scheme
(reset
  (+ 1 (shift k (k (k 10)))))
```

区切り内の継続は `λx. 1 + x`、これが `k`。
本体は `k` を **二重に** 呼ぶ。`k(10)` で 11、`k(11)` で 12。reset 全体の値は **12**。

`k` を呼ばずに別の値を返せば打ち切り（＝例外）、
一回だけ呼べば普通の return、
二回呼べば **同じ場所からふた手に分岐するバックトラック**。
浅井先生のチュートリアルでは、この一個の道具でコルーチンも `yield` も非決定計算も書いて見せています。

shift/reset の本質は **「残り計算をふつうの関数として取り出せる」** こと。
この「取り出す」のために何を保存しないといけないかというと、**いまのスタックの状態** です。
ここから今日の話の本筋に入ります。

---

## 3:45–5:45  Go の壁：スタック捕捉

shift/reset を実装したい人がぶつかる最初の壁が **スタック捕捉** です。
「残り計算」というのは結局、現在のコールスタックのフレーム列です。これを保存して、後でその状態から再開する操作が要る。

ところが Go の goroutine は、このスタックを **ヒープ上に置きつつ可動式** に持っています。
runtime が goroutine の寿命にあわせて伸縮させ、必要なら別アドレスにコピーして動かす。**「いまのフレーム列を取り出してください」** という API はそもそも提供されていない。

実はこの話、Go の言語チームから 16 年前にもう答えが出ています。
2009 年、`golang-nuts` で「Go で call/cc 使えるんですか？」という質問に対して、Adam Langley（Google）がこう返しています。

> No. It's not completely possible to imagine since the stacks are heap allocated, but I don't believe that we have plans for continuations at the moment.
>
> — Adam Langley, golang-nuts, 2009-11-12

意訳すると、

- スタックがヒープに割り当てられているので、call/cc を素朴に実装するのは難しい
- そもそも継続を入れる計画はない

つまり **「スタックを取り出す」というプリミティブを Go は意図的に提供していない**。これが shift/reset を Go に直接持ち込めない物理的な理由です。

ここで諦めるのはつまらない。今日はこの壁にどう体当たりするか、を二段階で見ていきます。

---

## 5:45–7:45  試み 1：panic でスタックに触る

Go で「スタックを操作するプリミティブ」と聞いて思いつくのは、ほぼ唯一、**panic / recover** です。

panic は **スタックを巻き戻しながら defer を順に走らせる**、けっこう手の込んだ操作をしている。
ということは、これを使えば shift/reset の **reset 部分**、つまり「ある地点まで巻き戻る」というジャンプは作れます。

```go
func reset(body func() int) (val int) {
    defer func() {
        if r := recover(); r != nil {
            val = r.(int)   // shift から渡された値で reset の値を上書き
        }
    }()
    return body()
}

func shiftPanic(v int) int {
    panic(v)
}

func main() {
    v := reset(func() int {
        x := shiftPanic(42)
        return x + 1             // ここには戻ってこない
    })
    fmt.Println(v)               // => 42
}
```

ジャンプはできた。
でもよく見ると、これは **「残り計算 `x → 1 + x` をどこかに保存して、後で呼び戻す」** という肝心のところが何もできていません。
panic はスタックを **巻き戻しながら破壊していく** だけで、途中のフレームを保存するフックがない。

**panic はスタックに触れる唯一のプリミティブだけど、スタックを保存する力はない**。Adam Langley の言う通り。

ここで素直に終わりたくないので、もう一段ズルをします。

---

## 7:45–12:30  試み 2：`-toolexec` で panic そのものを書き換える

Go には **`-toolexec`** というビルドフラグがあって、コンパイルの瞬間に **ソースを書き換える** ことができます。

```bash
go build -toolexec /path/to/wrapper ./...
```

これを渡すと、Go のビルド過程で呼ばれる `compile` `link` `asm` といったツールを、**全部こちらのプログラムで横取りできる**。

```
wrapper /usr/local/go/pkg/tool/.../compile -o ... a.go b.go
```

の形で渡ってくるので、`compile` のタイミングで `.go` ファイルを読み、AST を書き換え、別のソースを本物の `compile` に渡せる。

骨格はこうなります。

```go
// wrapper/main.go
func main() {
    args := os.Args[1:]
    toolName := filepath.Base(args[0])   // "compile" / "link" / "asm" ...

    if toolName == "compile" {
        // .go ファイルを開いて AST を読み、panic と recover を書き換え、
        // 一時ファイルに吐いて、その一時ファイルを args に差し戻す
        args = rewritePanic(args)
    }

    cmd := exec.Command(args[0], args[1:]...)
    cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
    cmd.Run()
}
```

ここからが本題で、**`-toolexec` を使えば「panic そのもの」を書き換えられる**。

たとえば、

```go
panic(v)
```

という呼び出しを、

```go
__myPanic(v, captureFrames())   // ← スタックフレームを別 table に保存してから panic
```

に置換する。
`recover` の側も、

```go
if r := recover(); r != nil { ... }
```

を

```go
if r := recover(); r != nil {
    snapshot := __frameTable[r.(myToken).id]
    // snapshot から「残り計算」を関数として再構成して k にする
    ...
}
```

に書き換える。

そうすれば、**panic で巻き戻る前にスタックを保存し、recover の側でその保存からスタックを再現する**、というハックが「ユーザの書く Go コード上は素朴な `panic` のまま」で成立する。
**panic を toolexec で操作することで、shift/reset の `k` を作る** という発想です。

ただし、ここまでやっても **究極の壁は残る**。
スタックフレームを保存しようとしても、Go の runtime は

- フレーム内のポインタを GC が追跡している
- goroutine スタックは伸縮で物理アドレスが変わる
- フレームの「型」は実行時に剥がされている

ので、ユーザコード側からフレームをコピーして別のところで「再演」する API がない。
結局、Adam Langley が 2009 年に言った **「スタックがヒープに割り当てられているので無理」** のところに戻ってきます。

**`-toolexec` でビルドの隙間まではいじれる、でも runtime が許す範囲を超えてスタックを保存することはできない**。これが LT のオチです。

---

## 12:30–13:30  ボーナス：すでに `-toolexec` を使っているライブラリ

ちなみに、shift/reset を作るのは無理でも、**`-toolexec` でソースを書き換えるという仕組み自体は実プロジェクトで使われている** のでおまけで紹介します。

- **garble**（[burrowers/garble](https://github.com/burrowers/garble)）— Go バイナリの **難読化**。`compile` を横取りして識別子・文字列を置換
- **Orchestrion**（[DataDog/orchestrion](https://github.com/DataDog/orchestrion)）— Datadog APM の **自動計装**。`compile` を横取りして span を埋め込む

どちらも `go build -toolexec ...` の枠組みで動いていて、ユーザは自分のコードに手を入れず、ビルドコマンドを変えるだけでバイナリが別物になる。
「panic を書き換えて shift/reset を作る」よりはずっと現実的な使い道です。

---

## 13:30–15:00  まとめ

15 分の整理。

1. shift/reset の本質は **残り計算をふつうの関数として取り出せる** こと
2. そのためには **スタックを保存する** プリミティブが要る
3. Go の goroutine スタックは可動式なので、その API は意図的に提供されていない（Adam Langley, 2009）
4. panic はスタックに触れる唯一のプリミティブだけど、**触るだけで保存はできない**
5. `-toolexec` を使えば **panic の呼び出しそのものを書き換える** ところまでは行ける
6. でも結局、runtime がスタックを「フレーム列として外に出さない」ので、shift/reset は完成しない
7. なお `-toolexec` の仕組み自体は **garble** や **Orchestrion** で実用されている

最後にひとつだけ持ち帰っていただきたいのは、

> 言語が「やらないと宣言した機能」には、たいてい **物理的な理由** がある

ということ。
shift/reset の場合、それが **goroutine スタックの可動式設計** でした。
言語の制約を「不便」と見るか「設計上の選択」と見るかは、その制約の **理由** まで遡るかどうかで変わります。
今日の話で、ひとつそういう理由が増えたなら嬉しいです。

ありがとうございました。

---

# v4 自己レビュー

## v3 からの変更点

- **つかみを 45 秒に圧縮**（前 1:30 → 0:45）
- 「`k` を捕まえられない」を **「スタックを保存できない」** に書き直し。core な理由を一段深いところに置いた
- **Adam Langley の 2009 年引用** を 3:45–5:45 のセクションの中核に据えた
- **「toolexec で panic を書き換える」** という具体ハックを 5 分のメインセクションに昇格
- garble / Orchestrion は 1 分のボーナス枠に縮小
- goroutine + channel の話は **完全削除**（前回ユーザーから「あんまり出さなくていい」）

## ツイートの件

ユーザーは「ツイートしていたはず」と言っていましたが、実体は **2009 年の golang-nuts ML 投稿**でした。Adam Langley（当時 Google）の発言。Russ Cox や Rob Pike ではない点に注意。

引用 URL: https://groups.google.com/g/golang-nuts/c/rMjUwg0FDWo

スライドではこの URL をリンクとして埋めるとよい。

## 残課題・当日アドリブ余地

1. **`rewritePanic` の中身を聞かれたら** — 「`go/ast` パッケージで `*ast.CallExpr` を辿って `panic` という識別子を見つけ、別の関数呼び出しに差し替える」と即答。実装は割愛
2. **「panic を書き換えるだけならコード生成でいいのでは？」** という指摘が来たら → そう、`go generate` でも同じことはできる。`-toolexec` の利点は **ユーザに気付かれない** こと、つまり「いつも通り `go build` するだけで自動的に変換される」点
3. **「runtime に手を入れれば本当はできるのでは？」** → そう、Russ Cox の 2023 年「Coroutines for Go」は runtime に `coroswitch` を追加した。これは one-shot 限定継続を runtime レベルで導入する話なので、本質的に Adam Langley 時代から状況は進んでいる。ただし shift/reset の multi-shot は依然として無理

## 時間検算（v4）

- 0:45 + 3:00 + 2:00 + 2:00 + 4:45 + 1:00 + 1:30 = **15:00 ぴったり**
- panic のコードと toolexec の wrapper のコードで、合計 30〜45 秒のコード読み下しが必要。スライドで色付き構文ハイライトを入れると読みやすい

## tesso 文章スタイル準拠チェック

- 「。」減らす：◎
- 当然のことを書かない：◎
- 大げさにしない：「けっこう尖った機能」「ズルをします」など若干強い語あり、LT のテンションとして許容
- 個人的主観評価：「ひとつそういう理由が増えたなら嬉しいです」など主観あり、まとめ部分なので残す
- 正確な用語：「限定継続」「可動式スタック」「一時ファイル」など適切
