<h1 align="center">
  <img src="resources/icon.svg" width="84" height="84" alt="" align="center">&nbsp;XTerm
</h1>

<p align="center">
  <b>连接、终端、文件、数据库和笔记，一个窗口里完成。</b><br>
  SSH / SFTP、Telnet、串口、ADB、RDP、VNC、Redis、对象存储，以及 MySQL/MariaDB、TiDB、OceanBase、PostgreSQL、SQL Server、Oracle、SQLite、Presto、Hive、MongoDB 数据库。<br>
  用 Go 和 MyGo 写的原生客户端：macOS、Windows、Linux 直接运行，不用装 Java，终端引擎来自 Ghostty，另有 Markdown 笔记与多机同步。
</p>

<p align="center">
  <a href="#安装"><img src="https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux-2ea44f?style=flat-square" alt="支持的系统"></a>
  <a href="#从源码构建"><img src="https://img.shields.io/badge/Go-1.27%2B-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go 版本"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-PolyForm%20Noncommercial-8a63d2?style=flat-square" alt="许可证"></a>
</p>

<p align="center">
  <img src="docs/screenshots/main-zh-CN.png" alt="XTerm 主窗口：服务器监控、会话列表、终端和文件面板">
</p>

左上是服务器状态，下面是会话，右边是终端，终端下面是服务器上的文件——打开就会用。会话标签收进左下角的竖向列表，可以滚动、可以拖动排序。密码存在系统钥匙串里，从不写进配置文件。

> XTerm 基于开源项目 [FinallyShell](https://github.com/TooonyChen/finallyshell) 二次开发，布局、代码与文档都源自那里，本仓库在其之上修改和新增。问题请提到本仓库，不要提到上游。

## 亮点

| 模块 | 它替你做的事 |
|---|---|
| **连接** | 主窗口里就有连接树，双击开会话；支持 SOCKS5 / HTTP 代理与跳板机（`ssh -J`，可多级，能检测环路），跳板机也可以单独一页来选。也能新建只有文件面板、没有终端的 SFTP 连接。对象存储也能当主机连：阿里云 OSS、腾讯云 COS、华为云 OBS、七牛云 Kodo、AWS S3、Google Cloud、Azure Blob、MinIO、RustFS、WebDAV、FTP、SMB、NFS 和本地目录，连上就是它的文件管理器。串口（`COM3`、`/dev/ttyUSB0`）、Telnet 服务器、ADB 设备（USB 或局域网）、MySQL/MariaDB、TiDB、OceanBase、PostgreSQL、SQL Server、Oracle、SQLite、Presto、Hive、MongoDB、RDP 桌面和 VNC 桌面也是主机，连上就是终端或桌面。从 FinalShell、Xshell、SecureCRT、MobaXterm、`~/.ssh/config`、CSV/Excel 导入连接，也能把连接导出成 JSON 再从这个 JSON 导入回来。 |
| **终端** | Ghostty 的 libghostty-vt：分屏、查找、选中即复制、几百套配色、背景图片、连字、GBK/GB18030/Big5/Shift_JIS 等编码转换、可改的退格键与快捷键。 |
| **文件** | SFTP 面板跟着终端的 `cd` 走；拖进来就上传，三个传输并行、可续、可打包 tar.gz；内置编辑器有语法高亮、查找替换、多光标、折叠，编码和换行符原样保存。 |
| **笔记** | 左侧“笔记”页管理 `notes/` 里的 Markdown 和纯文本文档，支持文件夹、右键新建/重命名/删除/导出/上传任意文档、从资源管理器拖入文档；Markdown 边写边预览并自动保存，可以粘贴截图到 `notes/images/`，AI 也能整理文档。 |
| **监控** | 负载、CPU、内存、磁盘、网速与延迟两张曲线卡片，每 2 秒刷新；进程页可排序筛选，进程详情里一路显示**因果链**——从 init 到目标的每一层父进程与风险提示；网络页看谁在监听、谁连着、各自身份与归属地。 |
| **命令** | 命令输入框带路径与命令补全、历史检索；快捷命令按分组存放、可拖动排序；命令编辑器随手发几行，`Cmd/Ctrl+Enter` 发送选中或全部。 |
| **更多** | 本地终端标签、SSH Agent 认证、会话录制（带时间戳的 transcript）、连接诊断（往返延迟、能连通的端口、服务器自身的 DNS 与路由）、多机同步（gist / WebDAV / S3 / 已保存的对象存储，含笔记和可选密码）、托盘、自动更新、中英双语、浅色深色。 |

每个功能的细节见 [功能说明](docs/zh-CN/features.md)，程序保存的文件见 [配置文件](docs/zh-CN/configuration.md)。

## 安装

在 [Releases](https://github.com/HWYWL/XTerm/releases/latest) 下载，装好就会自己更新：

| 系统 | 文件 |
|---|---|
| macOS（Apple 芯片 / Intel） | `xterm-<版本>-arm64.dmg` / `xterm-<版本>-amd64.dmg` |
| Windows（x64 / ARM64） | `xterm-setup-<版本>-amd64.exe` / `xterm-setup-<版本>-arm64.exe`；免安装版是 `xterm-<版本>-windows-<架构>-portable.zip`，解压后直接运行 `XTerm.exe` |
| Debian、Ubuntu（x64 / ARM64） | `xterm_<版本>_amd64.deb` / `xterm_<版本>_arm64.deb` |
| 其他 Linux（x64 / ARM64） | `xterm-<版本>-linux-<架构>.tar.gz`，解压后 `sh install.sh` 装到 `~/.local` |

- **macOS 首次打开被拦下**：还没有公证，拖进“应用程序”后运行 `xattr -dr com.apple.quarantine /Applications/XTerm.app`，或在“系统设置 › 隐私与安全性”里点“仍要打开”。
- **Windows SmartScreen**：安装程序没有签名，点“更多信息”，再点“仍要运行”。
- **Linux**：托盘需要 `libayatana-appindicator3`，记住密码需要 Secret Service 密钥环（GNOME Keyring、KWallet、KeePassXC 等）；没有也能用，密码只留在内存里。
- 想试 main 上的新东西：每次合并会发布一个标为 Pre-release 的预览版，已安装的应用不会自动更新到它。

## 快捷键

默认和 FinalShell 一致，分屏键与 Ghostty / Windows Terminal 一致，全部可以在“选项 › 终端 › 快捷键”里改。

| 操作 | macOS | Windows / Linux |
|---|---|---|
| 在终端里查找 | <kbd>Cmd</kbd>+<kbd>F</kbd> | <kbd>Ctrl</kbd>+<kbd>F</kbd> / <kbd>Ctrl</kbd>+<kbd>Shift</kbd>+<kbd>F</kbd> |
| 连接管理器 | <kbd>Cmd</kbd>+<kbd>O</kbd> | <kbd>Ctrl</kbd>+<kbd>Shift</kbd>+<kbd>O</kbd> |
| 新标签页 | <kbd>Cmd</kbd>+<kbd>T</kbd> | <kbd>Ctrl</kbd>+<kbd>Shift</kbd>+<kbd>T</kbd> |
| 命令输入框，再按回到终端 | <kbd>Cmd</kbd>+<kbd>Shift</kbd>+<kbd>L</kbd> | <kbd>Ctrl</kbd>+<kbd>Shift</kbd>+<kbd>L</kbd> |
| 显示或隐藏底部面板 | <kbd>Cmd</kbd>+<kbd>J</kbd> | <kbd>Ctrl</kbd>+<kbd>Shift</kbd>+<kbd>J</kbd> |
| 会话 / 连接两页切换 | <kbd>Cmd</kbd>+<kbd>Shift</kbd>+<kbd>E</kbd> | <kbd>Ctrl</kbd>+<kbd>Shift</kbd>+<kbd>E</kbd> |
| 向右 / 向下分屏 | <kbd>Cmd</kbd>+<kbd>D</kbd> / <kbd>Cmd</kbd>+<kbd>Shift</kbd>+<kbd>D</kbd> | <kbd>Alt</kbd>+<kbd>Shift</kbd>+<kbd>=</kbd> / <kbd>-</kbd> |
| 放大分屏 | <kbd>Cmd</kbd>+<kbd>Shift</kbd>+<kbd>Enter</kbd> | <kbd>Ctrl</kbd>+<kbd>Shift</kbd>+<kbd>X</kbd> |
| 关闭分屏 / 标签 | <kbd>Cmd</kbd>+<kbd>W</kbd> | <kbd>Ctrl</kbd>+<kbd>Shift</kbd>+<kbd>W</kbd> |
| 切换标签 | <kbd>Cmd</kbd>+<kbd>1</kbd>…<kbd>9</kbd>，<kbd>Cmd</kbd>+<kbd>[</kbd> / <kbd>]</kbd> | <kbd>Alt</kbd>+<kbd>1</kbd>…<kbd>9</kbd>，<kbd>Ctrl</kbd>+<kbd>Tab</kbd> |

## 更新日志

XTerm 有自己的版本号，从 0.0.1 开始；上游 FinallyShell 的版本独立演进。下面只展开最新一版，旧版收在折叠块里。

### v0.7.9 <sub>最新</sub>

- “连接”页和连接管理器里直接双击没选中的连接就能连接；选中的连接行失去焦点后仍保持强调色，文字清晰可读。
- 右键菜单选删除立即弹出确认框，不用再点一下其他地方；连不上的提示对 SSH、Redis、数据库、ADB、存储等所有协议都用同样的说法，不再写成没有开放 SSH 服务。

<details>
<summary><b>v0.7.8</b></summary>

- 界面迁移到 MyGo 1.0 的保留式渲染，只重绘发生变化的部分：服务器状态、进程/网络页、文件列表等实时数据通过各自的数据视图刷新，不再重建整个窗口，终端不会每隔几秒闪一下。
- 执行命令、在命令输入框里输入或刚连接时不再重建终端视图：命令输入框的普通输入不触发整窗刷新，shell 的目录跟随只在真正变化时上报，命令栏菜单、文件面板和会话列表刷新时终端保持稳定。
- 文本输入框在光标闪烁时使用不透明背景，系统菜单或窗口内菜单打开时数据刷新不会把菜单关掉；分屏拖动、连接管理器多选拖动、命令栏分屏菜单、快捷键页和文件面板等交互保持正常。

</details>

<details>
<summary><b>v0.7.7</b></summary>

- 主机可以只当 SFTP 用：同一个 SSH 登录、代理和跳板机，标签页里只有文件面板，没有终端、监控、分屏和隧道；下载、上传、编辑器和跨会话复制都照常。
- SQLite 控制台打开和查询大文件快得多：内置 SQLite 升级到新版本，连接使用 64 MB 页缓存和内存临时表，展开表时才读这张表的字段；SQLite 的“参数”也真正生效，支持 `file:` URI 和 `mode=ro`、`_pragma=...` 等参数，路径里带 `%`、`?`、`#` 也能打开。

</details>

<details>
<summary><b>v0.7.6</b></summary>

- 存储新增 WebDAV、FTP、SMB、NFS 四种文件协议：列目录、下载、上传、新建和删除文件夹，和对象存储一样用文件表格；WebDAV 可放行自签名 HTTPS 证书，NFS 地址带不带端口都能挂载。

</details>

<details>
<summary><b>v0.7.5</b></summary>

- 取消、断线或出错的传输保留已传的部分：“重试”从断点继续，传完的文件跳过；源文件变了或目标处剩下的部分对不上时，这个文件才从头传。
- 主机可以转发本机 SSH Agent（`ssh -A`），服务器上的 `git`、`ssh` 等程序用 agent 里的密钥签名；连接编辑器“高级”里有开关，服务器拒绝或本机没有 agent 时提示原因，会话照常继续。
- 文件面板右键“复制到其他会话…”，把文件或文件夹直接复制到另一个已连接的会话：数据经本机从源服务器到目标服务器，有进度、取消和重试，目标有同名项目时先询问。

</details>

<details>
<summary><b>v0.7.4</b></summary>

- 对象存储支持大对象：超过 64 MiB 的文件分片上传（S3 协议分片、Azure 分块，每片 8 MiB，对象更大时自动变大），中途失败会中止，不留下半截对象。
- 对象存储的上传和下载不再被 20 秒截断：一次传输最长 6 小时，传输行上的停止按钮会真正取消请求；列表、探测和删除仍然是 20 秒。
- 资产窗口按真实数据统计：协议分布列出每种接入方式，录像按所选区间统计录制文件，正在连接的会话单独一档，健康状态按最近一次尝试的结果判断；协议图例过长时分成两列，窗口装不下时滚动，卡片不再超出边框。

</details>

<details>
<summary><b>v0.7.3</b></summary>

- 笔记页接受任意类型的文档：树里列出 `notes/` 下的所有文件，右键“上传文档…”把磁盘上的文件复制进当前文件夹，从资源管理器拖进来的文件放进拖到的文件夹，拖到空白处放进笔记根目录；不是 Markdown 或纯文本的文件打开时提示“暂不支持预览和编辑”。

</details>

<details>
<summary><b>v0.7.2</b></summary>

- 升级 Apache Thrift 到 0.24.0，修复 Hive 驱动依赖的两个 Dependabot 安全警报（无限循环、整数溢出）。

</details>

<details>
<summary><b>v0.7.1</b></summary>

- 左侧新增“笔记”页：Markdown/纯文本文档、文件夹、右键新建/重命名/删除/导出，左右可拖动的编辑与预览，自动保存。
- 笔记可以粘贴截图，图片按时间命名存到 `notes/images/` 并显示在预览里；AI 面板可以整理文档并替换或追加正文。
- 同步新增“已保存的存储”，复用已有对象存储连接；笔记和图片按 `XTerm/notes/` 下的独立加密文件同步，同步文件默认 `XTerm/finallyshell-sync.json`。
- 软件数据目录从 `finallyshell` 迁到 `XTerm`；导出的 JSON 可以重新导入；连接支持 Ctrl/Shift 多选和整组拖动。
- Oracle 图标与监控、表字段注释和 SQL 着色、结果单元格/整行选择与复制、AI 测试连接结果和 API Key 显示/隐藏。

</details>

<details>
<summary><b>v0.7.0</b></summary>

- 数据库连接新增 TiDB、OceanBase、SQL Server、Oracle、SQLite、Presto、Hive 和 MongoDB，可选填驱动参数；Presto 按 catalog、schema、表展开，MongoDB 使用文档控制台。
- 数据库控制台重做：可搜索的数据源树、按主机保存的查询标签、SQL 高亮与补全、行数限制、CSV 导出、执行计划和 AI 面板。
- 所有数据库引擎都有系统监控：连接、缓存、查询、事务、存储和复制的圆环与曲线，Oracle、MongoDB、Presto、Hive 均已接入。
- 表名悬停显示带字段注释和索引的建表语句，并按 SQL 语法着色。
- 结果表格点击选中单元格、点击行号选中整行，右键复制；连接编辑器保存后回到主窗口。
- 升级 pgx、klauspost/compress、cloudflare/circl，修复安全警报。

</details>

<details>
<summary><b>v0.6.1</b></summary>

- 新增 Windows arm64 和 Windows amd64/arm64 免安装包；macOS 分开构建 arm64/amd64。
- 发布前强制检查六个平台的签名更新清单，避免更新检查 404。
- 更新签名密钥已更换；0.6.0 安装的副本需要手动安装一次 0.6.1。

</details>

<details>
<summary><b>v0.6.0</b></summary>

- SSH 主机显示发行版图标；标签条增加浅色/深色切换，终端跟随外观。
- About 页重做：版本、构建、运行平台、项目和更新分区，本项目与 FinallyShell 分开链接。
- 新建连接改用分段式协议选择器；Redis 图标改为单色无文字版。
- 串口和 WSL 刷新按钮带扫描动画；ADB 设备提示不再被裁切。
- 终端增加 CRT/柔光预设和强度；串口/Telnet 控制台支持 HEX、行尾选择和保存日志。
- 终端支持 Ctrl+F 查找和正则模式；新增命令面板（Cmd/Ctrl+Shift+P）。
- Redis 系统页可以浏览、查看、编辑和删除键。
- CI 与发布 workflow 会在版本变更时自动构建 Windows、Linux 和 macOS 产物。

</details>

<details>
<summary><b>v0.5.0</b></summary>

- RDP 和 VNC 改用移植的 motty 客户端栈：RDP 支持 GFX/RemoteFX/ClearCodec、NLA/TLS、扩展键和长按；VNC 支持 ZRLE/Hextile/RRE/Raw、RSA-AES 和 Apple 认证。
- 桌面全屏是系统整屏，带悬浮控制条和宽桌面自动分屏；RDP 桌面大小改成 1280×720 到 3840×2160 的下拉，默认 1920×1080。
- 文本剪贴板双向同步，RDP 文件可以直接复制粘贴到远端资源管理器。
- 新增 WSL 连接类型，并复用 SSH 的 CPU、内存、磁盘、流量和进程监控。
- 密码框有小眼睛；RDP/VNC 的系统页增加帧率、流量、延迟等仪表与曲线。

</details>

<details>
<summary><b>v0.4.0</b></summary>

- 可以把 Android 设备当作主机来连接：通过本机的 ADB 服务走 USB，或者在局域网里用“无线调试”，配对（TLS 1.3 + SPAKE2）由应用自己完成；USB 需要 platform-tools 时，页面上可以直接下载。
- ADB 标签页就是设备的 shell，窗口大小会同步给设备的 pty；分屏时每一格有自己的 shell。
- 它的系统页显示链路、流量、ADB 协议包和没关掉的通道、logcat 日志流，以及设备的型号、Android 版本、运行时间、CPU、内存、data 分区、进程数、电量和温度。
- 它的文件页就是文件面板：目录树、可按列排序的表格（名称、大小、类型、时间、权限），拖入文件或文件夹上传，下载、新建、重命名、删除。
- 它的应用页安装拖入或选中的 APK。
- AI 助手可以像在 SSH 主机上一样在设备上执行命令。
- “选项 › 关于”显示本项目的开源地址，并为更新失败准备“从 GitHub 下载”按钮。
- 重命名、新建和删除的弹窗不再把后面的窗口压暗。

</details>

<details>
<summary><b>v0.3.3</b></summary>

- 可以把对象存储当作一台主机来连接：阿里云 OSS、腾讯云 COS、华为云 OBS、七牛云 Kodo、AWS S3、Google Cloud Storage、Azure Blob、MinIO、RustFS，以及本机的一个目录。
- 对象存储的标签页就是它的文件，和文件面板同样的表格：进入文件夹、双击下载、上传或把文件拖进来、新建文件夹、删除；没有终端，也没有底部面板。
- 对象存储的系统页每十秒探测一次桶，显示在线、无权限、离线或超时和这次探测的耗时，并画出成功率、流量、Put / Get / List / Delete 每秒的请求量与 P50/P90/P99，以及按状态码统计的应答。
- 上传和下载在面板下方列出每个文件：进度条、字节数、速度和剩余时间，可以取消，全部结束后可以清除；流量按传输中的字节实时增长，不是传完才记。
- 云厂商的区域改成下拉：选中就把服务地址填成该区域的端点，包括 AWS 中国区；列表里没有的区域选“自定义…”后输入。
- Redis 服务器有自己的系统页：角色、两个版本、已连接客户端数和运行天数，内存、客户端数和命中率画成用量条与环，命令量和流量画成曲线，每个数据库的键数一根条。
- INFO 的分区变成一个按钮，点开是对话框：上面是各分区，下面是所选分区的字段、数值和含义三列表格——Redis 6 到 8 的字段都有说明，比 8 更新的服务器上的字段显示“暂无说明”。
- 连接树、最近连接、导入预览和对象存储面板显示各自的标志——Linux、Redis、桶所在的云——不再是同一个服务器图标。

</details>

<details>
<summary><b>v0.2.2</b></summary>

- AI 标签页把每个回答按它写的页面显示：标题、列表、引用和表格，代码块带语言和复制按钮，段落里的粗体、斜体、行内代码和链接。
- 回答还在生成时也照样显示：没闭合的代码块一直显示到末尾，没闭合的标记保留原文。
- 回答再长也在输入框上方滚动：输入框、发送按钮和新建对话按钮留在面板里，不再被顶到面板外面。

</details>

<details>
<summary><b>v0.2.1</b></summary>

- 新增 AI 助手，回答服务器相关的问题。“选项 › AI”里选择 OpenAI 兼容的服务（已内置 DeepSeek、OpenAI、Kimi、GLM、SiliconFlow 和 Ollama）、模型和 API Key，以及助手能做什么。
- 每个会话在底部面板“命令”之后都有自己的 AI 标签页：每个标签、每台服务器各有一份对话，互不混杂。
- 回答边生成边显示，连同模型的思考过程；可以复制、重新生成，或插入终端执行。
- 允许执行命令时，助手会在会话的主机上运行只读命令，读取监控快照和文件面板当前目录；默认每条命令都要确认，并且在独立通道执行，不打扰终端。
- 输入框按 Enter 发送，按 Ctrl+Enter 换行，发送按钮就在输入框末尾。
- 会话右键菜单可以录制终端记录，“选项 › 录制”可以让每个会话连接时自动开始；录制文件在选项里打开或删除。
- 会话右键菜单还能诊断连接：往返延迟、本机可达的端口，以及服务器自己的 DNS 和路由结果。
- 连接编辑器里跳板机有了独立页面，显示连接经过的跳转链。
- 连接管理器的菜单可以把保存的连接导出为 JSON，包含文件夹和主机，不含密码。
- 进程详情显示它的来源链：从 init 一路到该进程，每一步的命令。
- 断线的终端会保留最后的画面和历史，而不是变成空白，随时可以重连。
- 文件列表的列可以点表头排序。

</details>

<details>
<summary><b>v0.1.1</b></summary>

- 监控里的网络和延迟改成两张卡片：平滑曲线与淡填充、上下行速率、网卡速率、今日流量，以及每张图的峰值和时长。
- CPU、内存、磁盘和交换的进度条与圆环换新配色：蓝、紫、绿、灰。
- 去掉了监控里的进程 TOP 5，进程页里有全部进程。
- 监控支持 macOS：系统面板、进程列表和进程详情分别读 `ps`、`vm_stat`、`netstat` 和 `df`。
- `ps` 列不出所有进程时（如 OpenWrt 的 BusyBox），改用 `/proc` 列出，进程页不再是空的。
- 双击进程或右键“打开详情”，在对话框里看进程、命令行、路径，并复制、降低优先级或发送信号。
- 菜单里的每个信号都注明作用：优雅退出、强制结束、重载配置、中断、暂停、恢复。
- 终端文本高亮：按规则给日志级别、IP、时间、权限、大小、链接、关键词和数字着色，预设可开关，也能自己加规则。

</details>

<details>
<summary><b>v0.0.1</b> · 第一个版本</summary>

- XTerm 的第一个版本，基于 FinallyShell 二次开发：服务器监控、左侧面板里的会话和保存的连接、支持分屏的终端、SFTP 远程文件、快捷命令、命令输入框、隧道、同步和连接导入。
- “选项 › 关于”里显示版本，并检查本仓库的 Releases 进行更新。
- 应用名改为 XTerm，使用新的图标；旧名称下保存的设置和密码会自动沿用。

</details>

完整的中英文对照在 [CHANGELOG.md](CHANGELOG.md)，全部版本见 [Releases](https://github.com/HWYWL/XTerm/releases)。main 上已经合入、尚未发布的改动，会随下一个版本出现在这里。

## 常见问题

**监控面板一直是空的？** 监控读 `/proc`，只支持 Linux 和 macOS。有些跳板机不允许额外通道，可以在主机的设置里关掉“启用 exec 通道（服务器监控）”。

**主机和密码存在哪里？** 主机与设置是用户配置目录里的 JSON（macOS 在 `~/Library/Application Support/XTerm`，Windows 在 `%AppData%\XTerm`，Linux 在 `~/.config/XTerm`），密码在系统钥匙串里，服务名是 `xterm`。

**支持 Telnet、RDP、VNC、串口或 ADB 吗？** 都支持：Telnet、串口和 ADB 连上就是终端；串口用本机的 `COM3`、`/dev/ttyUSB0`，可以设波特率、数据位、校验位和停止位；Telnet 是明文协议，登录在连上后的终端里做，左栏“系统”页显示链路状态、ECHO / SGA / LINEMODE 协商、NOP 心跳、收发流量和 IAC 协议计数；ADB 可以连 USB 设备或局域网里的设备（默认端口 5555），连上就是设备上的 shell。RDP（默认 3389）和 VNC（默认 5900）连上就是桌面，可以切换“适应窗口 / 1:1”、进入全屏、发送 `Ctrl+Alt+Del`，键盘和鼠标/滚轮都直接操作远端；VNC 在编辑器里填服务器的显示器数量后，工具栏可以在“全部桌面”和各块屏幕之间切换；RDP 跟随 QuickTerm 的做法只请求一块稳定的虚拟屏幕。

## 从源码构建

需要 Go 1.27.3 或更新的版本：

```bash
git clone https://github.com/HWYWL/XTerm.git
cd XTerm && go tool mygo dev     # 改了代码自动重启
go tool mygo build               # 打包到 build/<平台>/
```

第一次运行会把 libghostty-vt 下载到用户缓存目录。测试、发布与代码结构见 [开发说明](docs/zh-CN/development.md)。

## 参与贡献

欢迎 issue 和 pull request。每个改动先开一个 issue 说清楚打算怎么做，细节与贡献条款见 [CONTRIBUTING.md](CONTRIBUTING.md)。

## 致谢

感谢 [FinallyShell](https://github.com/TooonyChen/finallyshell)：XTerm 只是站在它肩上的一版重写。

## 许可证

XTerm 公开源码，但不是 OSI 定义的开源软件。下面两个许可证任选其一（全文见 [LICENSE](LICENSE)）：

- [PolyForm Noncommercial 1.0.0](https://polyformproject.org/licenses/noncommercial/1.0.0)：任何非商业用途，包括 fork、修改和分享。
- [PolyForm Internal Use 1.0.0](https://polyformproject.org/licenses/internal-use/1.0.0)：你自己或你的公司内部使用，可以修改，但不能对外分发。

出售本软件、放进收费产品、以商业目的分发修改版等，需要另外取得商业授权，请开 issue 联系；授权协议见 [协议授权](docs/协议授权.pdf)（扫描件）。
