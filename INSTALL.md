# 网站文件管理 v1.1.10 · 安装指南

适配 **Nginx UI 3.4.0** 和 **Windows x64、Linux x86_64（含 WSL2 Ubuntu 24.04）**。面板和网站文件应在同一系统内。安装包包含两个平台的程序，由宿主自动选择。仅在 Ubuntu 24.04 WSL2 验证了 Linux 版，建议使用 Linux 原生文件系统。不提供 ARM64 版本。

### v1.1.10 更新

超级管理员可在「授权管理 → 目录白名单」批准、拒绝或移除目录，也可以同时添加站点和分配管理员。需先由服务器管理员指定审批范围。原有安装默认沿用固定白名单，插件权限不变。

### v1.1.9 更新

修复部分静态站点存在局部 rewrite 时未显示的问题。现在可识别不匹配首页的常见路径重写与旧链接跳转。整站跳转、首页重定向和无法安全判断的规则仍会被过滤。权限、白名单与配置格式不变。

### v1.1.8 更新

从 Nginx UI 选择已启用的静态站点，自动识别域名与网站根目录。升级需批准 `sites.read` 和 `nginx.config.read`，用于列出站点和读取已启用站点的配置。配置读取权限覆盖面板允许读取的 Nginx 配置文件，代码仅请求站点列表返回的 sites-available 文件。不会将原始配置发给浏览器。保留 `core_api` 仅查询用户列表。

### v1.1.7 更新

新增面板账号选择器。安装或升级时需批准 `core_api`。该权限覆盖面板 API，本版本仅通过它调用 `GET /api/users`，供超级管理员选择、刷新和保存前核对新绑定账号。只保留启用的管理员 ID 和用户名用于选择，不修改面板用户。

### v1.1.6 更新

新增可视化管理员和站点授权，支持实时生效、变更日志与配置恢复。按下方「授权管理」说明启用。

### v1.1.5 更新

同一站点可授权给多位管理员，每个账号只看到被授权的站点。插件在服务端检查文件操作、目录下载、备份、发布和恢复权限。分片传输绑定发起账号，其他管理员无法接管或覆盖正在传输的分片。

### 大文件传输

超过 4 MiB 的文件和整站 ZIP 会按 4 MiB 分片传输，避免触发 Nginx UI 3.4.0 的 10 MiB 单次请求上限。插件核对完整长度和 SHA-256 后才写入网站或执行备份和发布。单文件上限仍为 128 MiB。

升级后按 Ctrl+F5 强制刷新面板，通过 localhost、127.0.0.1 或 HTTPS 访问，以便浏览器进行校验。每个站点同时只保留一个分片传输，限时 4 分钟。传输中断后请重新选择文件，同一账号的新传输会替换此前未完成的分片。

### 旧版升级注意事项

- 修复 Windows 上从私有暂存区移入文件后 Nginx 可能无法读取的问题。新文件继承目标父目录规则，替换文件保留原 DACL。升级无需扩大备份目录权限，已由旧版写入的文件请单独核对。

- 目录下载直接输出 ZIP 数据流，所有 GET 请求只读。
- 上传、编辑、解压、发布和恢复的暂存内容全部移到站点同级的 `.website-files`。升级前请确认该目录可写、与站点在同一文件系统且不在任何 Nginx 公开路径内。
- Nginx UI 对插件 HTTP 接口不要求二次验证（MFA）。请保护登录会话。插件拒绝身份请求头缺失或为空的请求，包含服务令牌请求。
- Windows x64 和 Linux x86_64 共用签名包，沿用原发布公钥、插件 ID 和站点配置。

**权限说明**　原生进程以 Nginx UI 服务账号运行。启用后可写入管理员指定的静态网站目录和同级 `.website-files` 备份、暂存目录，这些位置在插件私有数据目录之外。仅为可信账号授权。请在测试站点确认范围，再用于线上环境。市场权限政策见[维护者讨论](https://github.com/nginxui/plugin-sdk-go/issues/4#issuecomment-8061687568)。

### 1. 下载并核对

- [签名插件包 io.github.256051.website-files-1.1.10.tar.gz](https://github.com/256051/nginx-ui-website-files/releases/download/v1.1.10/io.github.256051.website-files-1.1.10.tar.gz) · 直接上传该文件，保持压缩格式。GitHub 自动生成的 Source code 仅供阅读和自行编译。
- [发布公钥](https://github.com/256051/nginx-ui-website-files/releases/download/v1.1.10/website-files-primary.pub) · 首次安装时用来验证发布者，主密钥 ID 为 `CF61875F610B444C`。
- [安装包独立校验文件](https://github.com/256051/nginx-ui-website-files/releases/download/v1.1.10/io.github.256051.website-files-1.1.10.tar.gz.sha256) · 在 Linux 将它和安装包放在同一目录，运行 `sha256sum -c io.github.256051.website-files-1.1.10.tar.gz.sha256`。
- [SHA-256 校验清单](https://github.com/256051/nginx-ui-website-files/releases/download/v1.1.10/SHA256SUMS.txt) · 下载后用 PowerShell 的 `Get-FileHash .\io.github.256051.website-files-1.1.10.tar.gz -Algorithm SHA256` 或 Ubuntu 的 `sha256sum io.github.256051.website-files-1.1.10.tar.gz` 比对。摘要不一致时请停止安装。

### 2. 信任发布者

这是社区插件，使用 Nginx UI 的包签名机制。原生程序以面板服务账号运行。请先审阅[对应版本源码](https://github.com/256051/nginx-ui-website-files/tree/v1.1.10)，确认信任该发布者再添加公钥。信任范围包括此密钥签发的其他插件。

备份面板实际使用的 `app.ini`。在已有的 `[plugin]` 节合并以下设置，保留已有的其他可信公钥。已添加相同公钥的用户无需重复添加。

```ini
[plugin]
Enabled = true
AllowCommunityPlugins = true
AllowUploads = true
DeveloperMode = false
TrustedPublicKeys = RWRMRAthX4dhz5YjxebdCMNdfWahp3OsUPy5CrsNFClJ+LV5pzUmfrvX WebsiteFiles
```

保存后只需重启 **Nginx UI 管理服务**。进入 **系统 → 插件 → 从文件安装**，选中下载的 `.tar.gz`。核对插件 ID `io.github.256051.website-files`、版本 v1.1.10 和签名，确认后安装。签名无法验证时请检查公钥和实际生效的配置文件，不要打开开发模式跳过检查。

### 3. 配置管理员和静态网站

下载配置示例（[Windows](https://github.com/256051/nginx-ui-website-files/releases/download/v1.1.10/sites.example.json) / [Ubuntu](https://github.com/256051/nginx-ui-website-files/releases/download/v1.1.10/sites.linux.example.json)），按实际环境修改后另存为 UTF-8 编码的 **sites.json**。放入插件数据目录。默认位置如下，若设置了插件 Dir，则用该目录替换前面的 plugins 路径。

```text
<app.ini 所在目录>/plugins/.data/io.github.256051.website-files/sites.json
```

```json
{
  "users": [
    {"user_id": "42", "username": "web-editor", "sites": ["www.example.com", "docs.example.com"]},
    {"user_id": "57", "username": "docs-editor", "sites": ["docs.example.com"]}
  ],
  "sites": [
    {"domain": "www.example.com", "root": "D:/Sites/www/public"},
    {"domain": "docs.example.com", "root": "D:/Sites/docs/public"}
  ]
}
```

以上为 Windows 示例。Ubuntu 配置请把 root 换成现有 Linux 绝对路径，例如 `/srv/sites/www/public` 和 `/srv/sites/docs/public`。不要混用不同系统的路径。

- 示例中，web-editor 可管理两个站点，docs-editor 只可管理 docs.example.com。要让两人管理同样的站点，给两人填写相同的域名列表。每项授权包含该站点的读写、备份、删除、发布和恢复权限。
- 在 Nginx UI 中核对账号的 ID 和用户名。ID 用字符串，用户名精确匹配。新建面板管理员不会自动获得文件管理权限。文件接口根据面板传入的身份核对授权。撤权时从配置移除对应账号或域名，并停用再启用插件。
- 每个账号至少指定一个已配置的域名。禁止通配符、未知域名、重复 ID、重复用户名或同一账号重复授权同一站点。配置无效时所有账号均无法访问。
- 旧版顶层 user_id 和 username 仍授予原账号全部已配置站点。迁移时先备份 sites.json，将原账号也写入 users，删除顶层的两个旧字段，保留顶层 sites 和原目录。两种格式不能混用。回退到旧版前恢复旧配置。

填写实际小写域名和现有静态站点目录。各站点使用独立父目录，不要嵌套，不使用链接。配置缺失、路径无效时拒绝访问。

- 服务账号需要读取配置、遍历父目录、在指定的公开目录中创建和修改文件。请预先创建与每个公开目录同级的 `.website-files` 目录并授予服务账号修改权限。
- 确保 Nginx 不会暴露备份目录，避免为整个磁盘授权。网站管理权限等同于修改线上内容，只适合可信管理员。不要将程序、密钥、面板配置或可执行脚本目录设为站点。
- 配置文件在插件启动时载入。若插件已运行，停用后重新启用。升级前另存 sites.json 和备份，避免卸载造成数据目录丢失。

### 授权管理（可选）

服务器管理员首次启用时，在插件数据目录中将下面的内容保存为 `management.json`，与 `sites.json` 同级。替换为实际超级管理员的 ID、用户名和已批准的静态网站根目录。Linux 使用对应的绝对路径。

~~~json
{
  "user_id": "42",
  "username": "web-editor",
  "allowed_roots": ["D:/Sites/www/public", "D:/Sites/docs/public"]
}
~~~

- 超级管理员必须已在 sites.json 中拥有全部站点权限。允许列表必须包含全部已配置根目录，路径按原字符串精确匹配。可提前批准更多独立的静态网站目录。不要加入磁盘根目录、备份、系统或面板目录。
- 该文件只能在服务器端设置。缺少文件时保持原来的文件管理功能，不会自动提权。配置不匹配时拒绝加载。手动改动任一配置文件后，停用再启用插件。请限制数据目录的系统权限，并保护面板会话。
- 超级管理员打开「网站管理 → 文件管理 → 授权管理」。点击「添加管理员」，搜索并选择现有面板管理员，勾选站点并点「确定」，再点击「保存更改」。已授权、停用和只读账号不出现在新增列表中。若列表为空，请先在面板中创建或启用管理员，然后刷新列表。普通站点管理员不能读取授权配置、改动授权或恢复配置。
- 「站点管理 → 添加站点」可搜索站点、域名或目录。选择明确的域名和目录组合，再勾选管理员，点击「确定 → 保存更改」。默认仅授权超级管理员。编辑时请核对保留的授权。移除映射不会删除网站或备份。每个账号至少保留一个站点，否则请移除该账号。
- 识别独立 server 块内的字面域名、绝对 root 和 location / 的覆盖目录。跳转、纯代理、通配符、动态路径和依赖 include 的复杂配置可能没有候选项。同一域名或目录不能重复添加。仅列出服务器白名单内的目录，启用在线审批后可在「目录白名单」批准新目录。保存新增或变更的映射时重新核对。未变更的映射和历史恢复沿用原白名单与文件系统校验。选择站点不会更改 Nginx 配置、DNS 或白名单。
- 界面保存立即生效，其他已打开的页面刷新后更新列表。保存前会检查配置版本并备份，正在分片上传时需稍后再试。「变更与恢复」展示最近 30 次变更、账号、时间和差异。恢复将覆盖当前授权配置，并为当前版本创建新备份。配置记录保存在私有数据目录 access-history，独立于每个站点的内容备份。

### 目录白名单（v1.1.10 起，可选）

1. 首次启用时，在插件私有数据目录的 `management.json` 旁创建 `directory-policy.json`，只包含 `{"base":"D:/Web/sites"}` 或 `{"base":"/srv/sites"}`。使用真实、独立、已经存在的静态网站父目录，不加末尾斜杠。停用再启用插件以加载。未配置时只能查看原固定白名单。
2. 目录结构为 `<base>/<站点目录>/<公开目录>`，如 `D:/Web/sites/shop/public`。所有初始白名单目录也须满足此规则。每个站点使用独立的父目录，备份保存在公开目录同级的 `.website-files`。不得将面板、系统文件、私钥、备份或其他非公开数据放入审批范围。系统 ACL 仍由服务器管理，插件不会为目录提权。
3. 超级管理员进入「网站管理 → 文件管理 → 授权管理 → 目录白名单」。仅从已启用的 Nginx UI 静态站点识别候选项，不能手填路径。使用「批准并添加」选择域名并勾选管理员，或「仅批准」后再添加。拒绝后可撤销拒绝。点击「保存更改」后生效。
4. 使用中的目录需先到「站点管理」移除映射并保存，才能移除目录。移除白名单不删除文件和备份。新批准和恢复的目录将重新核对站点来源、范围及路径，不跟随符号链接或 Windows 重解析点。已停用或不再符合要求的目录可能无法恢复。
5. 超级管理员身份、初始白名单和审批范围由服务器指定，界面不能修改这两份策略文件。在线决策与站点授权共同保存在 `sites.json`，按同一版本备份与恢复。「变更与恢复」中的旧版快照使用当时的站点授权及服务器初始白名单。降级到旧插件前，请还原升级前的配套数据备份，旧版本无法识别新增的 directories 字段。
- 首次界面保存会将旧单账号格式转换为 users 列表。升级前另存原配置及备份。如需回退请恢复与原版本匹配的配置。

### 4. 验收

刷新面板，打开 **网站管理 → 文件管理**。先用测试目录确认只显示允许的域名，创建并重新打开一个临时文件，检查编辑、重命名和删除，再从 **备份与发布** 创建并下载 ZIP 核对。

在线修改即时生效。整站发布和恢复会清理目标版本中不存在的文件，操作前会自动备份。请保留独立的异地备份。若提示 403，请核对登录用户及 ID。若提示 503，请核对数据目录、JSON 格式和每个站点的路径与权限。

[版本源码与许可证](https://github.com/256051/nginx-ui-website-files/tree/v1.1.10) · [反馈问题](https://github.com/256051/nginx-ui-website-files/issues)
