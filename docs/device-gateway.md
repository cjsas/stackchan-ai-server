# 单设备 HTTPS / WSS 网关 · Single-device gateway

这个 fork 的可选独立进程不需要改变 AI 服务端、HA 或设备的协议。它不代理官方固件更新。尚未验证每个量产固件版本；先在本地验证设备支持自定义 HTTPS OTA、可信根证书和 WebSocket Bearer Token。

## 部署（独立 Linux 主机、systemd、Go 1.26）

**保留原配置？** 先阅读[原厂量产机单扇区实测](stock-stackchan.md)。该路线只执行下方第 1–4 步，跳过会覆盖 NVS 的第 5 步。

1. **先限制上游**：语音服务只能监听 `127.0.0.1:12800`，管理页面只能监听回环地址。上游独立 Compose 默认会发布到所有接口，使用 Compose 时先把语音端口映射改成 `127.0.0.1:12800:12800`，重建并核实实际端口。不要直接开放上游、管理页或开启旧 HTTPS 拦截。网关使用专用域名和独占的 TCP 443。
2. 在 `stackchan-server/server` 下执行 `CGO_ENABLED=0 go build -trimpath -o /tmp/device-gateway ./cmd/device-gateway`，把匹配服务器架构的二进制安装到 `/usr/local/bin/device-gateway`，属主 root，权限 0755。网关不读 Gemini 密钥。
3. 在服务器上以 root 执行以下命令，**仅首次生成**设备专用随机密钥，勿上传、转发或保存在仓库内：

```sh
install -d -m 700 /etc/stackchan-gateway
(umask 077; set -C; openssl rand -hex 32 > /etc/stackchan-gateway/device-key)
```

4. 将域名解析到服务器，使用可信 CA 签发完整证书链。例如空闲的 80 端口可用 `certbot certonly --standalone -d voice.example.org`（HTTP-01 验证和续期需允许 80）。替换 [systemd 模板](device-gateway.service) 中的所有示例域名，确认两个证书路径，安装为 `/etc/systemd/system/device-gateway.service`。运行 `systemctl daemon-reload` 和 `systemctl enable --now device-gateway`。用 `systemctl is-active device-gateway` 检查状态。配置 Certbot 续期定时器及 deploy hook `systemctl try-restart device-gateway` 重新加载凭据；重启会断开会话并使旧令牌失效。
5. 在刷写电脑上按原项目准备 ESP-IDF。**先备份 NVS 并妥善保管**，该脚本会覆盖整个 NVS，可能丢失配网及其他配置。在仓库根目录运行 `python3 flash_nvs.py --gateway voice.example.org`，在隐藏输入框提供设备密钥，不是管理令牌或 Gemini API Key。确认提示不会显示真实密钥。只在证书、备份和恢复路径都已确认后操作。无参数保留原有 LAN 流程。

## 信任边界

- 一台设备对应一个网关。随机路径是长期持有凭据；Device-Id 只用于关联，不是硬件证明。HTTPS POST 完成后，服务下发随机 Bearer，WSS 握手同时校验令牌和 Device-Id，转发前去掉授权头。只允许一个并发连接。每次成功 OTA 替换旧令牌；令牌在内存中保存一小时，仅限制新握手，不中断已有连接。过期或服务重启后若固件没有自动重新请求 OTA，请退出并重进 AI Agent，必要时重启设备。
- TLS 握手与请求头读取超时均为 15 秒。`journalctl -u device-gateway` 可按时间查看 `stage=tls`（握手失败）、`stage=ota result=issued`（签发令牌）、`stage=wss`（认证结果、上游状态码）。`no_grant` 表示尚未签发，`expired` 表示已过期。公网握手失败未必来自设备。网关不记录原始请求或对端地址。
- 设备 NVS、备份、固件错误画面和串口日志可能包含完整 OTA 地址；请像密码一样保护，不要启用请求路径日志。泄露时替换设备密钥并重启网关、重新配置设备。网关不向外提供设置页或其他上游路由。
- 回退：停用网关，关闭公网入口，恢复原 NVS 备份。仅停用网关不会恢复设备原有 OTA 地址。

Run `go test ./cmd/device-gateway` from the Go module for local TLS discovery, authentication and WebSocket binary relay tests. No live cloud key or device is used.
