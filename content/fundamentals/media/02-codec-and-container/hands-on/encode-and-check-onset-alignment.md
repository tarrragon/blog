---
title: "用 oggenc 與 ffmpeg 編碼音訊取樣，並比對解碼之後的起音位置、長度與 RMS 誤差"
date: 2026-12-05
description: "要把 WAV 取樣音檔轉成 FLAC、Opus 或 Ogg Vorbis，又要確認編碼沒有讓起音位置與長度改變時讀：測試訊號的產生、各格式的編碼指令、Homebrew 的 FFmpeg 沒有 libvorbis 時的做法、解碼與比對的 Python 腳本、量到的大小與誤差，以及這組實驗量不到的部分"
weight: 1
tags: ["fundamentals", "media", "audio", "codec", "hands-on"]
---

2026-12-05 在一台 Mac16,10（Apple M4）、macOS 15.3.1 上做的實驗，工具是 [Homebrew](/llm/knowledge-cards/homebrew/) 安裝的 FFmpeg 8.1.1（有 libopus、沒有 libvorbis）、vorbis-tools 1.4.3（libvorbis 1.3.7）與 Python 3 的標準函式庫。當時在替一個 Flutter 練習 App 的吉他取樣音檔選格式：候選是 WAV、FLAC、Opus 與 Ogg Vorbis，要比較檔案大小，並確認編碼之後的起音位置與長度不變。

這篇是一次可以重做的編碼與比對：產生一段 3 秒的單聲道合成音，用 FFmpeg 編成 FLAC 與 Opus、用 oggenc 編成兩種品質的 Ogg Vorbis，記下檔案大小；再用 FFmpeg 全部解碼回 16 位元 WAV，用一支 Python 腳本比對起音位置、長度，Vorbis 另外比對互相關的偏移與 RMS 誤差；最後是結果的讀法，以及這組實驗量不到的範圍。格式由編碼格式與容器格式兩層組成、encoder delay 怎麼影響起點、播放函式庫依格式選擇的解碼路徑，寫在 [音訊檔案格式的組成與解碼路徑](/fundamentals/media/02-codec-and-container/codec-container-and-decode-path/)。

## 實驗需要的工具：FFmpeg、vorbis-tools 與 Python

FFmpeg 要有 libopus。先查它連結了哪些外部函式庫：

```bash
ffmpeg -hide_banner -buildconf | grep -E 'libopus|libvorbis'
```

輸出裡有 `--enable-libopus` 才能編 Opus；這次只有這一行，沒有 `--enable-libvorbis`。FFmpeg 沒有 libvorbis 時，能編 Vorbis 的是它內建的 `vorbis` 編碼器：它被標成實驗性，要加 `-strict -2` 才會啟用，而且只接受雙聲道，拿單聲道的 WAV 去編會印出 `Current FFmpeg Vorbis encoder only supports 2 channels.` 並中止。FFmpeg 的 wiki 也建議改用 libvorbis，理由是內建編碼器的品質比不上它。所以這次另外裝 vorbis-tools，用它的 `oggenc`（libvorbis 的命令列工具）編 Vorbis：

```bash
brew install vorbis-tools
oggenc --version
```

`oggenc --version` 印出 `oggenc from vorbis-tools 1.4.3`。另一個做法是換一個連結了 libvorbis 的 FFmpeg，這次沒有試。比對用的 Python 腳本只用標準函式庫的 `wave` 與 `struct`，不必裝套件。

這篇的指令在 macOS 加 Homebrew 上跑過；FFmpeg 也用 Homebrew 裝（`brew install ffmpeg`）。Linux 上對應的套件名稱是 `ffmpeg` 與 `vorbis-tools`，這次沒有在 Linux 上跑。

下面的指令把所有檔案放在一個新的工作目錄裡，路徑存在變數 `S`：

```bash
S=$(mktemp -d)
echo $S
```

`mktemp -d` 建一個空的暫存目錄並印出它的路徑；換一個 shell 視窗之後 `S` 就不在了，要重新設定成同一個路徑。路徑裡沒有空白，所以下面的指令沒有替 `$S` 加引號。

## 產生 3 秒的單聲道測試訊號

```bash
ffmpeg -hide_banner -loglevel error -y -f lavfi -i "aevalsrc='exp(-1.5*t)*(sin(2*PI*196*t)+0.5*sin(2*PI*392*t)+0.33*sin(2*PI*588*t)+0.25*sin(2*PI*784*t))+0.02*(random(0)-0.5)':s=44100:d=3" -ac 1 -c:a pcm_s16le $S/n.wav
```

`-f lavfi -i "aevalsrc=..."` 讓 FFmpeg 依運算式產生聲音，不讀檔案。運算式是基頻 196 Hz（G3）加上第 2、3、4 泛音，振幅 1、0.5、0.33、0.25，整體乘上衰減包絡 `exp(-1.5*t)`，模仿撥弦之後漸弱的聲音；`0.02*(random(0)-0.5)` 加上一層 ±0.01 的均勻雜訊，這層雜訊從頭到尾都在，不跟著衰減。`s=44100` 是取樣率，`d=3` 是 3 秒，`-ac 1` 輸出單聲道，`-c:a pcm_s16le` 存成 16 位元的 PCM WAV。

這個訊號有兩個缺陷，結果的讀法要一起考慮。波形的峰值約 1.52（四個成分的振幅加起來約 2.08 是上限），超過 −1 到 1 的範圍，轉成 16 位元時被削波（clipping；下面的腳本數到 2170 個取樣落在滿刻度）。雜訊不衰減，依無損壓縮的機制推論，這會讓 FLAC 的壓縮率比真實的樂器取樣音檔差（沒有拿真實的取樣音檔量）。這兩點都會反映在結果上：削波的段落裡原檔已經失真，編碼誤差的 RMS 也算進了這一段；FLAC 的大小偏大。要讓結果代表自己的取樣音檔時，先把那個音檔轉成跟測試訊號相同的格式，再接下面的步驟：

```bash
ffmpeg -hide_banner -loglevel error -y -i <自己的音檔> -ac 1 -ar 44100 -c:a pcm_s16le $S/n.wav
```

`<自己的音檔>` 換成取樣音檔的路徑。下面的比對腳本只讀單聲道、16 位元、44.1 kHz 的 WAV，這一行把它轉成這個格式；不轉的話，立體聲或 24 位元的檔案會讓腳本在讀檔時中止，其他取樣率的檔案在解碼那一步被重新取樣，長度與逐取樣比對都會對不上。腳本的互相關只比對開頭約 0.1 秒（取樣 100 到 4409），起音晚於這個範圍的音檔，要把腳本裡的 `range(100, 4410)` 移到起音附近。

## 編碼成 FLAC、Opus 與兩種品質的 Ogg Vorbis

```bash
ffmpeg -hide_banner -loglevel error -y -i $S/n.wav -c:a flac $S/n.flac
ffmpeg -hide_banner -loglevel error -y -i $S/n.wav -c:a libopus -b:a 64k $S/n.opus
oggenc -Q -q 3 -o $S/n_q3.ogg $S/n.wav
oggenc -Q -q 5 -o $S/n_q5.ogg $S/n.wav
```

FLAC 用 FFmpeg 內建的編碼器，壓縮等級用預設值，沒有比較其他值。Opus 用 FFmpeg 的 libopus，`-b:a 64k` 指定位元率 64 kbps；拿掉這個選項，FFmpeg 8.1.1 對這個單聲道檔編出的大小一樣是 25078 位元組，所以 64 kbps 就是單聲道時的預設值，寫出來是為了讓條件明確，沒有比較其他位元率。立體聲的預設值不同，要比較時明確指定。

`oggenc` 的 `-q` 是品質等級，man page 寫它的範圍是 −1 到 10、預設 3，編碼器依品質等級自己決定位元率。這次比較 3（預設值）與 5，看品質等級提高時檔案大小與誤差各變多少。`-Q` 關掉進度輸出，`-o` 指定輸出檔名。`oggenc` 會印兩行 `Skipping chunk of type "LIST", length 26`：FFmpeg 寫的 WAV 帶了一個記錄中繼資料的 LIST chunk，oggenc 跳過它，不影響聲音資料。

檔案大小用 `stat -f %z <檔名>` 讀（macOS 的 `stat`；Linux 用 `stat -c %s`）：

| 檔案       | 大小（位元組） |
| ---------- | -------------- |
| `n.wav`    | 264678         |
| `n.flac`   | 177215         |
| `n.opus`   | 25078          |
| `n_q3.ogg` | 29663          |
| `n_q5.ogg` | 35408          |

## 解碼回 16 位元 WAV

```bash
ffmpeg -hide_banner -loglevel error -y -i $S/n.flac -ac 1 -ar 44100 -c:a pcm_s16le $S/d_n.flac.wav
ffmpeg -hide_banner -loglevel error -y -i $S/n.opus -ac 1 -ar 44100 -c:a pcm_s16le $S/d_n.opus.wav
ffmpeg -hide_banner -loglevel error -y -i $S/n_q3.ogg -c:a pcm_s16le $S/d_q3.wav
ffmpeg -hide_banner -loglevel error -y -i $S/n_q5.ogg -c:a pcm_s16le $S/d_q5.wav
```

全部用 FFmpeg 解碼，輸出跟原檔同樣格式的 16 位元 WAV，比對時取樣一一對應。FLAC 那一行的 `-ac 1 -ar 44100` 是跟 Opus 那一行保持同一個寫法，對 44.1 kHz 單聲道的原檔沒有作用；Ogg Vorbis 解碼出來本來就是原檔的取樣率與聲道數，所以沒有加。Opus 的解碼加了 `-ar 44100`：Opus 的時間標記與 pre-skip 以 48 kHz 計，FFmpeg 解碼 Opus 時輸出 48 kHz（`ffprobe -v error -show_entries stream=sample_rate $S/n.opus` 印出 `sample_rate=48000`），要轉回 44.1 kHz 才能跟原檔逐取樣比對；這一步重新取樣，對 Opus 的比對結果會有影響，下面的讀法會提到。

解碼器是 FFmpeg，不是之後要用的播放函式庫。所以這一步量到的是「這個編碼器寫進檔案的延遲資訊，FFmpeg 讀得對不對」，不是播放函式庫解碼之後的起點。

## 比對起音位置、長度、互相關與 RMS 的腳本

把下面的程式存成 `cmp.py`，放在 `$S` 以外的目錄（例如家目錄），在那個目錄裡執行 `python3 -I cmp.py $S`。腳本放在資料目錄以外、加 `-I`（隔離模式，不從目前目錄與腳本所在目錄載入額外的模組），是為了讓 Python 不會把資料目錄裡同名的檔案當成模組載入：

```python
import sys, wave, struct
S = sys.argv[1]

def rd(p):
    w = wave.open(p); n = w.getnframes()
    return struct.unpack('<%dh' % n, w.readframes(n))

def onset(d, th=1000):
    return next(i for i, v in enumerate(d) if abs(v) > th)

o = rd(S + '/n.wav')
print('orig frames', len(o), 'onset', onset(o),
      'peak', max(abs(v) for v in o), 'clipped', sum(1 for v in o if abs(v) >= 32767))
for name in ['d_n.flac.wav', 'd_n.opus.wav', 'd_q3.wav', 'd_q5.wav']:
    d = rd(S + '/' + name)
    line = f'{name} frames {len(d)} onset {onset(d)}'
    if 'q' in name:
        best = max(range(-50, 51), key=lambda k: sum(o[i]*d[i+k] for i in range(100, 4410) if 0 <= i+k < len(d)))
        err = (sum((o[i] - d[i+best])**2 for i in range(100, len(o)-100)) / len(o)) ** .5
        line += f' xcorr_k {best} rms {err:.1f}'
    if 'flac' in name:
        line += f' identical {list(d) == list(o)}'
    print(line)
```

腳本對每個解碼檔做四種比對，各自量不同的東西：

- **長度**：`getnframes()` 讀出取樣數，跟原檔的 132300（3 秒 × 44100）比。長度不同代表編碼器在開頭或結尾多產生的取樣沒有被裁掉：可能是編碼端沒有寫入正確的延遲資訊，也可能是解碼端沒有照它裁；換一個解碼器解同一個檔，分得出是哪一端。
- **門檻法的起點**：第一個絕對值超過 1000 的取樣（16 位元刻度，約 −30 dBFS）的索引。原檔的正弦從 0 開始，第一個超過門檻的取樣落在索引 1。這個方法對從小振幅開始的波形不穩，編碼誤差可以把穿越門檻的位置移動一兩個取樣。
- **互相關（cross-correlation）的偏移**：在 −50 到 50 個取樣的範圍裡移動解碼結果，找出讓兩段波形最相似（乘積和最大）的偏移量 `k`，比對範圍是取樣 100 到 4409（開頭約 0.1 秒）。`k` 是 0 代表整段沒有平移。只對 Vorbis 兩個檔做。
- **RMS 誤差**：在對齊之後，逐取樣相減、平方、平均、開根號，單位是 16 位元刻度。只對 Vorbis 兩個檔做。分母用的是總長度 `len(o)`，加總的卻只有扣掉頭尾各 100 個取樣的範圍，數值因此偏低約 0.08%。這個偏差遠小於兩種品質之間的差距，比較兩種品質時不影響結論；要算嚴格的 RMS 時，分母改成實際加總的取樣數 `len(o) - 200`。

腳本另外印出原檔的削波數，以及 FLAC 解碼結果跟原檔是否逐取樣相同（`identical`），分別對應〈產生 3 秒的單聲道測試訊號〉說的削波，以及 FLAC 是無損這件事。

## 量到的結果與讀法

```text
orig frames 132300 onset 1 peak 32768 clipped 2170
d_n.flac.wav frames 132300 onset 1 identical True
d_n.opus.wav frames 132300 onset 0
d_q3.wav frames 132300 onset 1 xcorr_k 0 rms 202.9
d_q5.wav frames 132300 onset 1 xcorr_k 0 rms 143.0
```

- **FLAC**：長度與起點都跟原檔相同，`identical True` 代表解碼結果跟原檔逐取樣相同，是無損。
- **Ogg Vorbis（oggenc）**：兩種品質的長度都是 132300、互相關偏移都是 0，代表 oggenc 寫進 Ogg 的時間標記讓 FFmpeg 正確裁掉了開頭與結尾多出的取樣。品質 3 的 RMS 約 203、品質 5 約 143，品質等級提高兩級，誤差少了約三成，檔案大了約兩成。
- **Opus（libopus）**：長度跟原檔相同，門檻法的起點在索引 0，比原檔早一個取樣。這一組沒有做互相關，加上解碼時從 48 kHz 重新取樣到 44.1 kHz，這一個取樣的差可能來自重新取樣與編碼誤差改變了穿越門檻的位置，也可能是實際的平移；這組資料分不出來，所以 Opus 的起點對齊沒有結論。

同一天另一次編碼用 FFmpeg 內建的 Vorbis 編碼器、加 `-ac 2` 轉成雙聲道編了同一段音（`-c:a vorbis -strict -2 -q:a 5`），大小 47459 位元組，用同一個 FFmpeg 解碼之後是 132352 個取樣，比原檔多 52 個。解碼器相同、只換了編碼器，長度就不同，所以差別出在這個編碼器寫入的延遲資訊。這個檔案沒有量起點的偏移與誤差，這篇的步驟也沒有包含它。

## 這組實驗量不到的部分

- **播放時實際使用的解碼器**：全部的解碼都由 FFmpeg 做。要確認播放時實際用的解碼器（例如 flutter_soloud 5.5.0 用來解 Ogg Vorbis 的 libvorbis、解 Ogg Opus 的 libopus）是否照時間標記裁掉開頭，用那個解碼器解碼之後再跟原檔比一次。
- **Opus 的起點對齊**：要確認時，對 Opus 也做互相關；或直接以 48 kHz 輸出解碼結果、跟一份 48 kHz 的原檔比，避開重新取樣。
- **真實的樂器取樣音檔**：測試訊號有削波、雜訊不衰減，大小比例與 RMS 只代表這一段訊號。
- **聽感**：RMS 量的是波形的數值差；是否聽得出差別，用音量對齊的盲聽確認。
