# LT: shift/reset を Go でやろうとした話

社内エンジニア向け 15 分 LT。発想の面白さで魅せる方向。

## 軸となるストーリー

「shift/reset（限定継続）を Go で実現したい。panic/recover でジャンプはできるが再開できず、goroutine+channel まで持ち込むと Go 1.23 の `iter.Pull` に似た形に着地する。答え型を変える芸当は型システムが許さない。最後の手段で `-toolexec` を使えば AST 書き換えで CPS 変換まで原理的には可能。garble / orchestrion はその系譜。」

## 想定聴衆

- ナレッジワーク社内エンジニア
- Go は書ける。関数型・継続は人による

## 仕上がりの方針

- 発想の面白さで魅せる（実装の細部より「制御を第一級にする」というメタ視点）
- ストーリー重視、コードは最小限
- スライド作成は tesso 本人。本リポジトリは話す原案まで

## ディレクトリ構成

```
lt-shift-reset-go/
├── README.md            # このファイル
├── memory.md            # 制作中の判断・気づき
├── output/
│   ├── reading-list.md  # 予習リスト (shift/reset 3本, toolexec 3本)
│   ├── outline.md       # 時間配分つき骨子
│   └── script.md        # 話す原案（本体）
└── raw/                 # 参考にした記事抜粋・コードスニペット
```

## 進め方

1. `reading-list.md` の 6 本を読む（特に Asai 浅井先生のチュートリアル）
2. `outline.md` で構成を頭に入れる
3. `script.md` を読んで自分の言葉に直す
4. スライドはこの原案を 1 セクション = 1〜2 枚で起こす
