# Changelog

XTerm is a secondary development based on the open source project
[FinallyShell](https://github.com/TooonyChen/finallyshell). Its own versions
start at 0.0.1; the upstream project's history stays in
[its repository](https://github.com/TooonyChen/finallyshell/releases).

Each version's notes, newest first, in English and Simplified Chinese. A
release's notes on GitHub and in the app's update window are its section
here; see [发布](docs/zh-CN/development.md#发布).

## 0.7.9

# XTerm 0.7.9：连接页交互修复、统一连接错误提示

### 修复

- 在“连接”页和连接管理器里，直接双击还没选中的连接也会马上连接，不用先点一下选中。
- 选中的连接行在树失去焦点后（比如刚连上、焦点移到终端）仍然清晰可读：保持强调色，不再变成浅底白字。
- 从行右键菜单选“删除”会立即弹出确认框，不再需要再点一下其他地方才出现（系统菜单会接管打开它的那次按下的松开）。
- 连接被拒绝时提示端口没有开放服务或服务未启动，适用于所有协议，不再写成没有开放 SSH 服务。

---

# XTerm 0.7.9: Connection page fixes and uniform failure hints

### Fixed

- Double-clicking a connection connects at once even when its row is not chosen yet, on the Connections page and in the connection manager.
- A chosen connection row stays readable when the tree loses the focus, as it does after connecting: it keeps the accent instead of showing white text on a near-white background.
- Choosing Delete from a row's context menu opens the confirmation dialog at once, instead of waiting for another click when the system menu takes the release of the press that opened it.
- A refused connection says the port has no service or the service is not running, for every protocol instead of naming SSH.

## 0.7.8

# XTerm 0.7.8：MyGo 1.0 渲染迁移、减少整窗重绘

### 优化

- 界面迁移到 MyGo 1.0 的保留式渲染，只重绘发生变化的部分：服务器状态、进程/网络页、文件列表等实时数据通过各自的数据视图刷新，不再重建整个窗口，终端不会每隔几秒闪一下。
- 执行命令、在命令输入框里输入或刚连接时不再重建终端视图：命令输入框的普通输入不触发整窗刷新，shell 的目录跟随只在真正变化时上报，命令栏菜单、文件面板和会话列表刷新时终端保持稳定。
- 文本输入框在光标闪烁时使用不透明背景，系统菜单或窗口内菜单打开时数据刷新不会把菜单关掉。

### 修复

- 界面迁移后的交互恢复可用：拖动分屏把手、连接管理器的多选和拖动、命令栏的分屏菜单和键盘焦点、快捷键页以及文件面板操作都和原来一样。

---

# XTerm 0.7.8: MyGo 1.0 retained UI and fewer full remakes

### Improved

- The interface runs on MyGo 1.0's retained UI and redraws only what changed: server stats, process/network panels, file lists and other live data refresh through their own data views instead of rebuilding the whole window, so the terminal no longer flashes every couple of seconds.
- Running commands, typing in the command input box, or connecting no longer remakes the terminal view: the command input handles plain typing quietly, the shell's folder follower reports only actual changes, and the command bar's menu, file panel and session list update without blanking the terminal.
- Text fields use an opaque surface while their caret blinks, and open system or drawn menus keep open while live data refreshes.

### Fixed

- Interaction fixes from the UI migration are included: dragging panes by their grip, multi-selection and dragging in the connection manager, the command bar's Split menu and keyboard focus, the shortcuts page, and file-panel interactions all work as before.

## 0.7.7

# XTerm 0.7.7：仅 SFTP 连接、SQLite 查询加速与连接参数

### 新增

- 主机可以只当 SFTP 用：同一个 SSH 登录、代理和跳板机，标签页里只有文件面板，没有终端、监控、分屏和隧道；下载、上传、编辑器和跨会话复制都把它当作普通连接的文件。

### 优化

- SQLite 控制台打开和查询大文件快得多：内置 SQLite 升级到新版本，连接使用 64 MB 页缓存，临时表和排序放在内存里；展开表时才读这张表的字段，不再重读整个库的表结构。

### 修复

- SQLite 连接的“参数”现在真正生效：`mode=ro`、`_pragma=...` 这类 URI 参数会传给文件，“数据库”可以直接填 `file:` URI，路径里带 `%`、`?`、`#` 也能打开到正确的文件。

---

# XTerm 0.7.7: SFTP-only hosts, faster SQLite console and connection parameters

### New

- A host can be opened as SFTP alone: it connects over SSH with the same login, proxy and jump hosts, and its tab is the file panel, with no terminal, monitor, split or tunnels; downloads, uploads, the editor and cross-session copies treat it as any connection's files.

### Improved

- The SQLite console opens and queries large files much faster: the embedded SQLite is a newer release, a connection gets a 64 MB page cache and keeps temporary tables and sorts in memory, and a table's columns are read when it expands instead of re-reading the whole schema.

### Fixed

- SQLite connections take their optional parameters: URI parameters such as `mode=ro` and `_pragma=...` reach the file, a `file:` URI works as the database name, and a path holding `%`, `?` or `#` opens the file it names.

## 0.7.6

# XTerm 0.7.6：存储新增 WebDAV、FTP、SMB、NFS 协议

### 新增

- 存储新增四种文件协议：WebDAV（HTTP/HTTPS，Basic 认证）、FTP、SMB 2/3（填共享名，用户名可带域）和 NFSv3（填导出路径，用本机 AUTH_SYS）。它们都能列目录、下载、上传、新建和删除文件夹、探测服务器，并在关闭会话时释放连接。
- WebDAV 的 HTTPS 证书不受本机信任时（比如 NAS 自带的），可以为这台主机放行。

### 优化

- NFS 的挂载服务由 portmapper 自己找，服务器地址带不带端口都能挂上。

---

# XTerm 0.7.6: WebDAV, FTP, SMB and NFS storage protocols

### New

- Object storages gain four file protocols beside the clouds: WebDAV over HTTP/HTTPS with basic auth, plain FTP, SMB 2/3 with a share and an optional domain in the user name, and NFSv3 by export with this computer's AUTH_SYS. They list a level, download, upload, make and remove folders, probe the server and close their connection with the session.
- A WebDAV server whose HTTPS certificate this computer does not trust, as a NAS's own, can be accepted for that host.

### Improved

- The NFS mount service is found through the portmapper itself, so a server address typed with or without a port mounts.

## 0.7.5

# XTerm 0.7.5：断点续传、SSH Agent 转发与跨会话复制

### 新增

- 主机可以转发本机的 SSH Agent（`ssh -A`）：服务器上的 `git`、`ssh` 等程序用 agent 里的密钥签名。连接编辑器的“高级”里有开关；服务器拒绝或本机没有 agent 时提示原因，会话照常继续。
- 文件面板的右键菜单可以把文件或文件夹复制到另一个已连接的会话：数据从源服务器经本机到目标服务器，有进度、取消和重试，目标有同名项目时先询问，两边都不留临时文件。

### 优化

- 取消、断线或出错的传输会保留已传的部分：“重试”从断点继续，传完的文件跳过；只有源文件变了、或者目标位置剩下的部分对不上时，这个文件才从头传。

---

# XTerm 0.7.5: Resumable transfers, SSH agent forwarding and cross-session copies

### New

- A host can forward this computer's SSH agent to the server (ssh -A), so the programs there, git and ssh among them, sign with the keys in the agent. The editor's Advanced group has the switch; a server that refuses it, or a computer without an agent, is reported and the session goes on.
- The file panel's menu copies files and folders to another connected session's folder: the data goes from one server to the other through this computer, with the transfer queue's progress, cancel and retry, a question before replacing what is there, and no local copy at either end.

### Improved

- A canceled, broken or failed transfer keeps the part it copied: Retry goes on from the breakpoint and skips the files that finished, and only a file whose source changed, or whose part at the destination no longer matches, is copied again from the start.

## 0.7.4

# XTerm 0.7.4：对象存储大对象上传与资产统计修正

### 优化

- 对象存储支持大对象：超过 64 MiB 的文件分片上传（S3 协议分片、Azure 分块，每片 8 MiB，对象更大时自动变大），中途失败会中止上传，不留下半截对象。
- 对象存储的上传和下载不再被 20 秒截断：一次传输最长 6 小时，传输行上的停止按钮会真正取消请求；列表、探测和删除仍然保持 20 秒超时。

### 修复

- 资产窗口的数字按真实数据统计：协议分布列出主机的每种接入方式（SSH、Telnet、串口、ADB、RDP、VNC、Redis、数据库、存储、WSL），录像按所选区间统计录制文件，正在连接的会话单独一档，健康状态按最近一次尝试的结果（成功、失败、从未尝试）判断。
- 资产窗口的卡片不再超出边框：协议图例过长时分成两列，窗口装不下时改为滚动，活跃度网格不会再压出卡片。

---

# XTerm 0.7.4: Large object uploads and corrected asset stats

### Improved

- Object storages take large objects: above 64 MiB a file goes up in parts of 8 MiB (S3 multipart upload, Azure block upload), with larger parts for larger objects, and a failure aborts the upload instead of leaving a half-written object behind.
- Uploading and downloading in an object storage are no longer cut off after 20 seconds: a transfer may take up to six hours, its stop button cancels the request, and only listing, probing and deleting keep the 20-second limit.

### Fixed

- The assets window counts what it shows: the protocol ring lists every way a host is reached (SSH, Telnet, serial, ADB, RDP, VNC, Redis, databases, storages, WSL), the recordings are the transcripts of the chosen range, connecting sessions have a slice of their own, and a host's health is the result of its last attempt — it worked, it failed, or it was never tried.
- The assets window keeps its cards inside the window: a long protocol legend is split in two columns, and the window scrolls rather than squeezing a card until the activity grid spills over its border.

## 0.7.3

# XTerm 0.7.3：笔记页支持任意类型文档

### 新增

- 笔记页接受任意类型的文档：树里列出 notes/ 下的所有文件，右键“上传文档…”把磁盘上的文件复制进当前文件夹，从资源管理器拖进来的文件放进拖到的文件夹，拖到空白处则放进笔记根目录。

### 优化

- 不是 Markdown 或纯文本的文件打开时提示“暂不支持预览和编辑”，不再进入编辑器；仍可以重命名、导出或删除。

---

# XTerm 0.7.3: Notes page accepts any document type

### New

- The Notes page takes documents of any kind: the tree lists every file in notes/, "Upload document" in the menu copies a file from disk into the folder, and files dragged from another application land in the folder they are dropped on, or in the notes folder when dropped on empty space.

### Improved

- A document that is not Markdown or text says preview and editing are not supported instead of opening an editor; it can still be renamed, exported or deleted.

## 0.7.2

# XTerm 0.7.2：升级 Apache Thrift 修复依赖安全警报

### 修复

- 升级 Apache Thrift 到 0.24.0，修复 Hive 驱动依赖的两个 Dependabot 安全警报：无限循环和整数溢出。

---

# XTerm 0.7.2: Apache Thrift update fixing dependency alerts

### Fixed

- Apache Thrift is updated to 0.24.0, fixing the two Dependabot alerts in the Hive driver's dependency: an infinite loop and an integer overflow.

## 0.7.1

# XTerm 0.7.1：笔记页、已保存的存储同步、连接多选与 Oracle 监控

### 新增

- 在“系统 / 会话 / 连接”后面新增“笔记”页：用 notes/ 保存 Markdown 和纯文本文档，支持文件夹、新建/重命名/删除/导出，编辑器和可拖动的 Markdown 预览，以及自动保存。
- 笔记可以粘贴图片，图片按时间命名保存到 notes/images 并显示在预览里；笔记的 AI 面板可以整理文档，并替换或追加正文。
- 同步新增“已保存的存储”，使用软件里已有的对象存储连接；每篇笔记和图片单独加密成文件放在 XTerm/notes，同步文件默认 XTerm/finallyshell-sync.json。
- 连接支持 Ctrl 点按、Shift 点按和 Ctrl 拖动多选，并整组移动到文件夹。
- 导出的连接可以再作为 XTerm JSON 导入；没有地址的主机不再互相判重。
- Oracle 有独立图标和系统监控；数据库表悬停显示字段注释并按 SQL 着色，结果表格的单元格和整行可以分别选择和复制。
- AI 选项在“测试连接”旁显示成功或失败，API Key 可以显示/隐藏；笔记助手会等待密钥读取完成，不再直接报错。

### 优化

- 第一次启动时把软件文件从 finallyshell 目录迁到 XTerm，主机、设置、历史、笔记等都带过去。

---

# XTerm 0.7.1: Notes page, saved-storage sync, multi-select connections and Oracle monitor

### New

- A new Notes page beside System, Sessions and Connections keeps Markdown and text documents in notes/, with folders, new/rename/delete/export, an editor with a draggable Markdown preview, and automatic saving.
- Notes accept pasted pictures: they are saved to notes/images with a timestamp name and shown in the preview; the notes' AI panel can organize a document and replace or append its text.
- Sync gains a saved-storage provider that uses an object storage connection already in the app, keeps each note and picture as its own encrypted file under XTerm/notes, and defaults the sync file to XTerm/finallyshell-sync.json.
- Connections can be chosen several at a time with Ctrl-click, Shift-click or Ctrl-drag, and moved to a folder together.
- Exported connections can be imported again as XTerm JSON; hosts without an address no longer count as duplicates of each other.
- Oracle gets its own icon and system monitor; database table hovers show column comments with SQL highlighting, and result cells and rows can be selected and copied separately.
- AI options show the connection test's result beside its button, API keys can be shown or hidden, and the notes assistant waits for the key instead of failing.

### Improved

- The app's files move from the finallyshell folder to XTerm on first launch; hosts, settings, history, notes and other files are carried over.

## 0.7.0

# XTerm 0.7.0：多个数据库引擎、数据库控制台重做与系统监控

### 新增

- 数据库连接新增 TiDB、OceanBase、SQL Server、Oracle、SQLite、Presto、Hive 和 MongoDB，各自有图标，连接页可以选填驱动参数；Presto 按 catalog、schema、表展开，MongoDB 使用文档控制台。
- 数据库控制台重做：可折叠可搜索的数据源树、按主机保存的查询标签、SQL 高亮与补全、行数限制、CSV 导出、执行计划和 AI 面板。
- 所有数据库引擎都有系统监控，每 5 秒刷新：连接、缓存、查询、事务、存储和复制的圆环与曲线；Oracle、MongoDB、Presto 和 Hive 读取各自的系统视图。

### 优化

- 在 SQL 编辑器里悬停表名，会显示带字段注释和索引语句的建表定义，并按 SQL 语法着色。
- 结果表格点击单元格只选中该格，点击行号选中整行，右键可以复制单元格或整行。

### 修复

- 连接编辑器保存后会把主窗口带回前台，不再让程序落到其他窗口后面。
- 升级 pgx、klauspost/compress 和 cloudflare/circl，修复 Dependabot 安全警报。

---

# XTerm 0.7.0: More database engines, rebuilt console and system monitors

### New

- Database connections now cover TiDB, OceanBase, SQL Server, Oracle, SQLite, Presto, Hive and MongoDB alongside MySQL and PostgreSQL, each with its own icon and optional driver parameters; Presto opens a catalog, its schemas and their tables, and MongoDB gets a document console.
- The database console is rebuilt around a collapsible, searchable schema tree, query tabs saved per host, SQL highlighting and completion, row limits, CSV export, execution plans and an AI panel.
- Every database engine has a system monitor, refreshed every five seconds: gauges and sparklines for sessions, cache, queries, transactions, storage and replication, with Oracle, MongoDB, Presto and Hive reading their own system views.

### Improved

- Hovering a table in the SQL editor shows its definition with column comments and index statements, colored like the SQL editor.
- A result grid click selects one cell, its row number selects the row, and the context menu copies either.

### Fixed

- The connection editor returns to the main window after saving, instead of leaving the app behind other programs.
- pgx, klauspost/compress and cloudflare/circl are updated for the Dependabot advisories.

## 0.6.1

### English

- Windows arm64 and portable Windows archives for amd64/arm64 are now built alongside Windows amd64, Linux amd64/arm64 and separate macOS arm64/amd64 packages.
- Releases now require signed update manifests for every platform; publishing stops instead of leaving update checks at 404.
- The updater signing key was rotated. Copies installed from 0.6.0 must download 0.6.1 manually once; later versions update normally.

### 简体中文

- 新增 Windows arm64，以及 Windows amd64/arm64 的免安装压缩包；macOS 改为 arm64/amd64 分开构建，Linux 保留 amd64/arm64。
- 发布前必须为每个平台生成签名更新清单，缺少清单或签名密钥时停止发布，避免更新检查 404。
- 更新签名密钥已更换；从 0.6.0 安装的副本需要手动下载一次 0.6.1，之后的版本可以正常自动更新。

## 0.6.0

### English

- SSH hosts now show the distribution's own icon, and the tab row gains a light/dark switch that the terminal follows.
- Options › About is rebuilt with product, version, build, platform, project links and updates; this project and FinallyShell are linked separately.
- The connection editor uses a segmented protocol picker, with a monochrome Redis mark.
- Serial and WSL refresh buttons show a spinner, and the ADB device hint is no longer clipped.
- Terminals can use CRT scanlines/vignette and text glow presets, with an intensity control; the old text-highlight rules are off and say why.
- Serial/Telnet consoles can send hexadecimal bytes, choose CR/LF/CRLF/no line ending, and save the log.
- Ctrl+F opens terminal find for SSH, serial, Telnet, ADB and WSL; the find bar adds a regex mode.
- A command palette (Cmd/Ctrl+Shift+P) searches common actions and every options page.
- Redis's System page browses keys with SCAN, inspects values by type, edits strings and deletes keys.
- CI and release workflows build Windows amd64/arm64, Linux amd64/arm64 and macOS arm64/amd64 artifacts when the version in the changelog changes.
- Windows also gets portable archives for amd64 and arm64 that run without installation.
- Releases publish through GitHub's release command, which creates the tag at the built commit; shared files are deduplicated before upload.

### 简体中文

- SSH 主机显示发行版自己的图标；标签条增加浅色/深色切换，终端跟随外观。
- 重做“选项 › 关于”：产品、版本、构建、平台、项目链接和更新分区；本项目与 FinallyShell 分开链接。
- 新建连接改成单行分段协议选择器，Redis 图标改为单色无文字版本。
- 串口和 WSL 刷新按钮增加扫描动画，ADB 设备输入框提示不再被裁切。
- 终端增加 CRT 扫描线/暗角和文字柔光预设，可调强度；原有文本高亮规则全部关闭并说明原因。
- 串口/Telnet 控制台支持十六进制发送、CR/LF/CRLF/无行尾，以及保存日志。
- SSH、串口、Telnet、ADB、WSL 终端支持 Ctrl+F 查找，查找栏增加正则模式。
- 命令面板（Cmd/Ctrl+Shift+P）可以搜索常用动作和所有设置页。
- Redis 系统页增加键浏览：SCAN、按类型查看、编辑 string、删除键。
- 版本号变化时，CI 和发布 workflow 自动构建 Windows amd64/arm64、Linux amd64/arm64 和 macOS arm64/amd64 产物。
- Windows 额外提供 amd64 和 arm64 的免安装压缩包，解压后直接运行。
- 发布改为由 GitHub release 命令在构建提交上创建 tag，不再单独推送 tag；同名共享文件会先去重。

## 0.5.0

### English

- RDP and VNC now run on the ported motty client stack: RDP gains GFX, RemoteFX and ClearCodec, NLA and TLS, extended keys and held-key repeat; VNC gains ZRLE, Hextile, RRE and Raw, plus RSA-AES and Apple Remote Desktop authentication.
- Desktop tabs enter the system's full screen with floating controls, split a wide desktop into screens automatically, and offer fit, 1:1, refresh, Ctrl+Alt+Del and disconnect.
- RDP asks for 1920×1080 by default, with 1280×720, 1600×900, 2560×1440 and 3840×2160 in a menu instead of two free-form fields.
- Clipboard text is shared with RDP and VNC; files copied on this computer can be pasted directly into a remote Windows Explorer, with a Paste action and a Send file picker.
- Password and passphrase fields have an eye that shows or hides what they hold.
- A new WSL host type lists installed distributions and takes a Linux user, starting folder and startup command; its shell reuses the SSH system monitor for CPU, memory, disks, traffic and processes.
- The RDP and VNC System page shows connection state, encryption, connected time, resolution, frame rate, frame count, encoding, clipboard support and traffic charts; RDP adds round-trip latency.
- Fixes: RDP no longer reports failure when the remote locks, VNC colours are right, and desktop frames and input are stable.

### 简体中文

- RDP 和 VNC 改用移植的 motty 客户端栈：RDP 支持 GFX、RemoteFX、ClearCodec、NLA/TLS、扩展键和长按重复；VNC 支持 ZRLE、Hextile、RRE、Raw，以及 RSA-AES 和 Apple Remote Desktop 认证。
- 桌面标签页可以进入系统整屏，带悬浮控制条，宽桌面会自动拆成多块屏幕，并提供适应窗口、1:1、刷新、Ctrl+Alt+Del 和断开连接。
- RDP 默认请求 1920×1080，桌面大小改成下拉菜单：1280×720、1600×900、1920×1080、2560×1440、3840×2160，不再手填两个输入框。
- 文本剪贴板在 RDP、VNC 与电脑之间同步；本机复制的文件可以直接粘贴到远端 Windows 资源管理器，也可以点“粘贴”或“发送文件”。
- 密码和私钥密码输入框加了小眼睛，可以显示或隐藏内容。
- 新增 WSL 主机类型：列出已安装发行版，可选 Linux 用户、起始目录和启动命令；它的系统页复用 SSH 监控，显示 CPU、内存、磁盘、流量和进程。
- RDP 和 VNC 的“系统”页显示连接状态、加密、连接时长、分辨率、帧率、画面帧数、编码、剪贴板能力和流量曲线；RDP 另有往返延迟。
- 修复：远端锁屏时 RDP 不再显示失败，VNC 颜色正确，桌面画面和输入稳定。

## 0.4.0

### English

- Connect to Android devices as hosts: over a cable through the ADB server of this computer, or over the network with wireless debugging, whose pairing (TLS 1.3 with SPAKE2) is built in; where a cable needs platform-tools, the page fetches them.
- An ADB tab is the device's shell, with the window's size going to its pty; a split opens a shell of its own.
- Its System page shows the link, the traffic, the ADB packets and the channels left open, a logcat stream, and the device's model, Android version, uptime, CPU, memory, data storage, processes, battery and temperatures.
- Its Files tab is the file panel's over the device: a folder tree, a sortable table of name, size, kind, time and permissions, uploading files or folders by drop, download, new folder, rename and delete.
- Its Apps tab installs the APKs dropped on it or chosen.
- The assistant can run commands on a device, as on an SSH host.
- Options › About names this project's source code, and keeps a Download from GitHub button for an update that fails.
- The rename, new and delete dialogs no longer dim the window behind them.

### 简体中文

- 可以把 Android 设备当作主机来连接：通过本机的 ADB 服务走 USB，或者在局域网里用“无线调试”，配对（TLS 1.3 + SPAKE2）由应用自己完成；USB 需要 platform-tools 时，页面上可以直接下载。
- ADB 标签页就是设备的 shell，窗口大小会同步给设备的 pty；分屏时每一格有自己的 shell。
- 它的系统页显示链路、流量、ADB 协议包和没关掉的通道、logcat 日志流，以及设备的型号、Android 版本、运行时间、CPU、内存、data 分区、进程数、电量和温度。
- 它的文件页就是文件面板：目录树、可按列排序的表格（名称、大小、类型、时间、权限），拖入文件或文件夹上传，下载、新建、重命名、删除。
- 它的应用页安装拖入或选中的 APK。
- AI 助手可以像在 SSH 主机上一样在设备上执行命令。
- “选项 › 关于”显示本项目的开源地址，并为更新失败准备“从 GitHub 下载”按钮。
- 重命名、新建和删除的弹窗不再把后面的窗口压暗。

## 0.3.3

### English

- Connect to an object storage as a host: Aliyun OSS, Tencent Cloud COS, Huawei Cloud OBS, Qiniu Kodo, AWS S3, Google Cloud Storage, Azure Blob, MinIO, RustFS, and a directory of this machine.
- An object storage's tab is its files, with the file panel's table: open a folder, download with a double click, upload files or drop them in, make a folder, delete; there is no terminal and no bottom panel.
- The storage's System page probes the bucket every ten seconds — online, no access, offline or timed out, and how long it took — and draws the success rate, the traffic, the calls a second of Put, Get, List and Delete, their P50/P90/P99, and the answers by status code.
- Uploads and downloads list their files under the panel: a bar, the bytes, the speed and the time left for each, with a cancel button and a way to clear the finished ones; the traffic counts bytes as they flow, not when a transfer ends.
- A cloud's region is a list: choosing one fills in that region's endpoint, the regions of AWS China included; a region the list does not have is typed.
- Redis servers get a System page of their own: the role, both versions, the clients connected and the uptime, the memory, clients and hit rate as bars and rings, the commands a second and the traffic as curves, and a bar for each database's keys.
- INFO's sections are a button that opens a dialog: the sections at its top, and the fields of the chosen one as a table of the field, its value and what it means — the fields of Redis 6 to 8 are documented, and a field of a newer server says that it is not documented yet.
- The connection tree, the recent connections, the import preview and the object panel show each connection's own logo — Linux, Redis, the cloud of the bucket — instead of the same server icon.

### 简体中文

- 可以把对象存储当作一台主机来连接：阿里云 OSS、腾讯云 COS、华为云 OBS、七牛云 Kodo、AWS S3、Google Cloud Storage、Azure Blob、MinIO、RustFS，以及本机的一个目录。
- 对象存储的标签页就是它的文件，和文件面板同样的表格：进入文件夹、双击下载、上传或把文件拖进来、新建文件夹、删除；没有终端，也没有底部面板。
- 对象存储的系统页每十秒探测一次桶，显示在线、无权限、离线或超时和这次探测的耗时，并画出成功率、流量、Put / Get / List / Delete 每秒的请求量与 P50/P90/P99，以及按状态码统计的应答。
- 上传和下载在面板下方列出每个文件：进度条、字节数、速度和剩余时间，可以取消，全部结束后可以清除；流量按传输中的字节实时增长，不是传完才记。
- 云厂商的区域改成下拉：选中就把服务地址填成该区域的端点，包括 AWS 中国区；列表里没有的区域选“自定义…”后输入。
- Redis 服务器有自己的系统页：角色、两个版本、已连接客户端数和运行天数，内存、客户端数和命中率画成用量条与环，命令量和流量画成曲线，每个数据库的键数一根条。
- INFO 的分区变成一个按钮，点开是对话框：上面是各分区，下面是所选分区的字段、数值和含义三列表格——Redis 6 到 8 的字段都有说明，比 8 更新的服务器上的字段显示“暂无说明”。
- 连接树、最近连接、导入预览和对象存储面板显示各自的标志——Linux、Redis、桶所在的云——不再是同一个服务器图标。

## 0.2.2

### English

- The AI tab shows each answer as the page it is written as: headings, lists, quotes and tables, code blocks with their language and a copy button, and bold, italic, inline code and links within a paragraph.
- An answer still streaming shows what it has: an open code block runs to its end, and markers that have not closed keep their text.
- A long answer scrolls above the question box: the box, the send button and the new chat button stay inside the panel instead of being pushed out of it.

### 简体中文

- AI 标签页把每个回答按它写的页面显示：标题、列表、引用和表格，代码块带语言和复制按钮，段落里的粗体、斜体、行内代码和链接。
- 回答还在生成时也照样显示：没闭合的代码块一直显示到末尾，没闭合的标记保留原文。
- 回答再长也在输入框上方滚动：输入框、发送按钮和新建对话按钮留在面板里，不再被顶到面板外面。

## 0.2.1

### English

- An AI assistant answers questions about the server. Options › AI chooses an OpenAI-compatible service (DeepSeek, OpenAI, Kimi, GLM, SiliconFlow and Ollama are set up), the model and its API key, and what the assistant may do.
- Each session has its own AI tab in the bottom panel, after Commands: every tab and host keeps its own conversation, so different servers never mix.
- Answers stream in with the model's reasoning, and can be copied, regenerated, or inserted into the terminal to run.
- With commands allowed, the assistant runs read-only commands on the session's host, and reads the monitor's snapshot and the file panel's folder; by default each command waits for your confirmation, and it runs on a channel of its own without touching the terminal.
- The question box sends with Enter, breaks the line with Ctrl+Enter, and keeps its send button at the end of the box.
- A session's menu records its transcript, or Options › Recording records every session as it connects; the recordings are listed there to open or delete.
- A session's menu also diagnoses the connection: the round trip, the ports this computer can reach, and what the server's own DNS and route say.
- The connection editor gives jump hosts a page of their own, showing the chain a connection goes through.
- The manager's menu exports the saved connections as JSON, folders and hosts, without passwords.
- A process's details show the chain that started it, from init down to the process, with each step's command.
- A terminal that lost its connection keeps its screen and history instead of going blank, ready to reconnect.
- The files' columns sort by a click on their headers.

### 简体中文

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

## 0.1.1

### English

- The server monitor's network and latency are now two cards: smooth curves with a faded fill, the download and upload speeds, the link's speed, the traffic of the day, and each graph's peak and span.
- The CPU, memory, disk and swap bars and rings use the new palette: blue, purple, green and grey.
- The top five processes are gone from the monitor: the Processes tab has them all.
- macOS is supported by the monitor: the system panel, the process list and the process details read ps, vm_stat, netstat and df.
- A server whose ps cannot list every process, as OpenWrt's BusyBox ps may not, lists them from /proc: the Processes tab is no longer empty there.
- Double-clicking a process, or its menu's Details, opens its details in a dialog: the process, its command line, its paths and the buttons to copy, lower its priority or signal it.
- Each signal in the menu now says what it does: gracefully quit, force kill, reload the configuration, interrupt, pause or resume.
- Terminal text highlighting: rules that color log levels, IP addresses, times, permissions, sizes, links, keywords and numbers, with the presets' switches and your own rules in Options.

### 简体中文

- 服务器监控的网络和延迟改成两张卡片：平滑曲线和淡淡的填充、上下行速率、网卡速率、今日流量，以及每个图的峰值和时长。
- CPU、内存、磁盘和交换的进度条与圆环换成新配色：蓝、紫、绿、灰。
- 监控里的进程 TOP 5 去掉了：进程页里有全部进程。
- 监控支持 macOS：系统面板、进程列表和进程详情分别读取 ps、vm_stat、netstat 和 df。
- 服务器上的 ps 列不出所有进程时（OpenWrt 的 BusyBox ps 就可能这样），改用 /proc 列出，进程页不再是空的。
- 双击进程或右键“打开详情”，在弹窗里显示进程详情：进程、命令行、路径，以及复制、降低优先级、发送信号等按钮。
- 菜单里的每个信号都注明了作用：优雅退出、强制结束、重载配置、中断、暂停、恢复。
- 终端文本高亮：按规则给日志级别、IP 地址、时间、权限、大小、链接、关键词和数字着色，预设可开关，也可以自己加规则。

## 0.0.1

### English

- The first release of XTerm, a secondary development of FinallyShell: the
  server monitor, the sessions and the saved connections in the left panel,
  the terminal with split panes, remote files over SFTP, quick commands, the
  command bar, tunnels, sync and the connection importers.
- Options › About shows the version and checks this repository's Releases
  for updates.
- The app is named XTerm, with its own icon; settings and passwords saved by
  the earlier name are carried over.

### 简体中文

- XTerm 的第一个版本，基于 FinallyShell 二次开发：服务器监控、左侧面板里的会话和
  保存的连接、支持分屏的终端、SFTP 远程文件、快捷命令、命令输入框、隧道、同步和
  连接导入。
- “选项 › 关于”里显示版本，并检查本仓库的 Releases 进行更新。
- 应用名改为 XTerm，使用新的图标；旧名称下保存的设置和密码会自动沿用。
