# Security policy

MossyWare maintains the current Stabbur preview. Security fixes are shipped in the newest preview. Older preview packages, including v1.0.2, do not receive backports.

## Report a vulnerability

Send a private report through [GitHub Security Advisories](https://github.com/MarsOriginal/Stabbur/security/advisories/new) or use the email listed under [Contact at MossyWare](https://mossyware.com/#contact). Include the version or commit, operating system, expected behaviour and what you observed. Use synthetic files and remove pairing links, session credentials and private keys from attachments.

MossyWare aims to acknowledge reports within two working days, confirm the affected versions and coordinate a fix with the reporter. Please use the private channel for technical details until affected users have an update.

## Deployment boundary

Stabbur shares a dedicated folder with paired browsers on a trusted LAN. Each pairing grants access to every shared top-level file and permission to add files. The host computer, its local users and web services on its hostname must be trusted. Use a filesystem on which other local accounts cannot modify Stabbur's private settings. Paired browsers use host-scoped cookies, which browsers share across ports on the same hostname.

The default HTTP connection sends files and device session credentials in clear text. Use a trusted TLS certificate for encrypted transport and keep its key outside shared folders. Public Wi-Fi, port forwarding and reverse proxies are outside the supported deployment.

## 简体中文

MossyWare 在最新预览版提供安全修复。旧版预览包（包括 v1.0.2）不再单独维护。发现安全问题时，请通过 [GitHub 私密报告](https://github.com/MarsOriginal/Stabbur/security/advisories/new) 或[工作室联系邮箱](https://mossyware.com/#contact) 提交版本、系统、预期行为及实际现象。请使用虚构测试文件，并移除附件里的配对链接、会话凭据和私钥。工作室以两个工作日内确认收件为目标，随后与报告人核实影响并协调修复和公告。

文件谷仓适用于可信局域网，同一主机名上的其他 Web 服务也应可信。配对设备能读取共享目录的顶层文件并存入新文件。默认 HTTP 会明文传输文件和设备会话凭据。需要加密时，请使用设备信任的 TLS 证书，把私钥放在共享目录以外。公网端口转发、反向代理及公共 Wi-Fi 超出支持范围。
