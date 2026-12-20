# 量产 StackChan 保留原厂固件接入 Gemini Live（macOS）

我在一台 M5Stack 官方量产机上验证了这条路径：**不刷应用固件，不重建整个 NVS**，只给现有 `wifi` 命名空间追加 `ota_url`。重启后进入 AI Agent，设备能听到提问并播放 Gemini 的中文回答。原厂固件版本没有记录，不能据此保证其他批次、官方账号绑定或后续升级行为。

> 这是一次实测记录，不是通用烧录器。`flash_nvs.py`（包括 `--gateway`）会覆盖整个 NVS，**不要与本文混用**。下面的写入会先擦除一个 4 KiB 扇区；断电、地址错误或过期备份都可能损坏配置。任何检查不符都停下，不要强制写入。已经接入成功的设备不需要重做。

## 1. 先确认服务器

我用 Debian 13、原生 Go 服务和 systemd，基线为本 fork 的 `1e77ffd`。后台选择 Gemini Live，模型 `gemini-live-1`、声音 `Aoede`，关闭历史和工具。Gemini API 密钥只放服务端。按[网关指南](device-gateway.md)第 1–4 步部署，**跳过第 5 步**。

- 语音服务和管理页仅监听回环，公网只给设备使用 HTTPS/WSS 443；HTTP-01 验证和续期需要 80。用可信证书；首次接入前检查匿名请求返回 401，模拟续期和重载成功。
- 设备通过带专属随机路径的 HTTPS OTA 请求获取短期令牌，再用 WSS 连接语音服务。这里的 OTA 是连接配置，不是官方固件升级代理。家里不需要固定公网 IP。
- Mac 需能用 SSH 登录同一域名，事先独立核对并保存主机指纹。准备脚本通过 SSH 读取 `/etc/stackchan-gateway/device-key`，需要已授权的 `sudo -n` 读取权限。不要为此开放任意免密 sudo。不要把完整 URL、串口日志、密钥或任何备份上传到仓库。

## 2. 先读整机，再读 NVS

在仓库根目录执行。用 USB 数据线连接底座，关闭占用串口的程序。对比插拔前后的 `ls /dev/cu.*`，替换示例端口。没有串口时按[官方说明](https://docs.m5stack.com/zh_CN/StackChan)进入下载模式。**先确认以下输出文件、目录不存在**，防止覆盖历史备份，使用非同步的私人目录。

```sh
umask 077
python3 -m venv ~/stackchan-env
source ~/stackchan-env/bin/activate
python3 -m pip install esptool==5.7.0
PORT=/dev/cu.usbmodemXXX
esptool --port "$PORT" flash-id
esptool --port "$PORT" get-security-info
```

实测为 ESP32-S3、16 MiB Flash，Secure Boot 与 Flash Encryption 均为 Disabled。若不同，请停止；不要修改 eFuse。逐条执行：

```sh
esptool --port "$PORT" read-flash 0 ALL ~/stackchan-factory.bin
xxd -s 0x8000 -l 256 ~/stackchan-factory.bin
```

核对[分区表](https://github.com/m5stack/StackChan/blob/1f49cfe8a7e77130f996eaeeeef251fe644f9d7e/firmware/partitions.csv)：首项 `nvs`，类型 `01 02`，小端偏移 `0x9000`，长度 `0x4000`（16 KiB），下一项 `otadata` 从 `0xD000` 开始。不能仅凭型号假设地址。

```sh
python3 tools/stackchan-check.py
esptool --port "$PORT" read-flash 0x9000 0x4000 ~/stackchan-nvs-original.bin
python3 -c 'from pathlib import Path; h=Path.home(); b=(h/"stackchan-nvs-original.bin").read_bytes(); print("OK" if len(b)==16384 and b==(h/"stackchan-factory.bin").read_bytes()[0x9000:0xd000] else "STOP")'
```

只在输出 `OK` 且[只读检查](../tools/stackchan-check.py)与下列实测布局一致时继续：

```text
0 state 0xfffffffc seq 0 unused tail 0
1 blank
2 state 0xfffffffc seq 2 unused tail 0
3 state 0xfffffffe seq 3 unused tail 75
wifi namespaces: 1 ota_url entries: 0
```

## 3. 离线构造候选页，尚不写设备

公开版[准备脚本](../tools/stackchan-prepare.py)把实测脚本中的服务器域名、SSH 用户改成参数，并增加分区检查。替换下方两个示例参数。脚本联网获取设备密钥，但不访问串口。密钥不作为命令行参数传递。

```sh
python3 tools/stackchan-prepare.py voice.example.org deploy
```

页号从 0 开始。这里活动页是第 3 号，故 `0x9000 + 3 × 0x1000 = 0xC000`。原始 URL 含末尾 NUL 共 99 字节，占 1 个条目头和 4 个数据条目。公开脚本只接受同样占 5 个条目的 URL（97–128 字节）。它沿用原命名空间编号，计算数据与条目 CRC，只更新尾部空位和对应位图。其他布局不得照搬偏移。

成功时 `~/stackchan-candidate/` 内有 `original-c000.bin` 和 `candidate-c000.bin`，各 4096 字节。**它们都不是完整 NVS**。原始整机备份、16 KiB NVS 和这两个文件都要私密保存。

## 4. 校验、写入、再校验

逐条执行，保持供电。先验证当前完整 NVS 没有变化，留在下载模式：

```sh
esptool --port "$PORT" --after no-reset verify-flash 0x9000 ~/stackchan-nvs-original.bin
```

只有出现 `Verification successful` 和 `Staying in bootloader`，并确认要修改配置时才执行下一条。这是正常流程中唯一写 Flash 的命令：

```sh
esptool --port "$PORT" --before no-reset --after no-reset write-flash 0xC000 ~/stackchan-candidate/candidate-c000.bin
```

实测擦写范围 `0xC000–0xCFFF`，输出 `Hash of data verified`。再独立校验：

```sh
esptool --port "$PORT" --before no-reset --after no-reset verify-flash 0xC000 ~/stackchan-candidate/candidate-c000.bin
```

只有校验成功后才启动原厂应用：

```sh
esptool --port "$PORT" --before no-reset run
```

## 5. 真机验收与回退边界

确认 Wi-Fi、账号绑定和其他设置，进入 AI Agent 说「你好」。我在服务端观察到 `hello OK`、`setup model=gemini-live-1`、`setup complete`、音频帧和多次 `TTS start`，真机听到了语音回复。仅握手成功不代表音频双向可用。基线为半双工，不是 Duplex；本次偶有轻微爆音，AI 回复未显示字幕。

**回退预案（未在真机演练）**：如果写入后尚未重启、设备仍在下载模式，且确认原始页来自本次同一份已校验的备份，可用上面的写入命令将文件换成 `original-c000.bin`，然后对 `0x9000` 的完整 16 KiB 原始 NVS 再做 `verify-flash`，确认成功后再 `run`。如果已经启动过，NVS 可能发生页轮换；先重新备份并比较全部分区变化，不要直接覆盖旧页。关闭网关不会恢复官方 OTA 地址。
