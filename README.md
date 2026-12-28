# Nginx UI 网站文件管理

在 **网站管理 → 文件管理** 里维护 Windows 或 Linux 上的静态网站。可以切换站点、在线编辑文本、预览图片、下载目录、整站备份，以及从 ZIP 发布和恢复。复用 Nginx UI 的登录和菜单，无需另开网站或 TCP 端口。

A community plugin for static sites on **Nginx UI 3.4.0 · Windows x64 and Linux x86_64**. [Download a signed package](https://github.com/256051/nginx-ui-website-files/releases/latest) or build it locally. Only explicitly configured site roots are accessible through the plugin. The UI is in Simplified Chinese.

## 直接安装 · 无需编译

**[下载 v1.1.10 双平台签名安装包](https://github.com/256051/nginx-ui-website-files/releases/download/v1.1.10/io.github.256051.website-files-1.1.10.tar.gz)** · [安装指南](INSTALL.md) · [全部版本与校验值](https://github.com/256051/nginx-ui-website-files/releases)

1. 下载 `.tar.gz`，核对 SHA-256。不要上传 GitHub 自动生成的 Source code 压缩包。
2. 按 [安装说明](INSTALL.md#2-信任发布者) 核对发布者公钥，合并面板配置并重启 Nginx UI 管理服务。
3. 在 **系统 → 插件 → 从文件安装** 上传原始签名包。Windows 和 Linux 使用同一个文件。
4. 参考 [Windows 示例](sites.example.json) 或 [Ubuntu 示例](sites.linux.example.json) 设置 `sites.json`，配置目录权限，再启用插件。刷新后从 **网站管理 → 文件管理** 进入。

从 v1.0.0 至 v1.1.9 升级时，沿用本项目的发布公钥和站点配置。先备份配置和网站，确认同级暂存目录可写且与公开目录位于同一文件系统。若使用自行签名的包，请核对发布者变化。

**目录白名单（v1.1.10）**　超级管理员可在「授权管理 → 目录白名单」批准、拒绝或移除目录，也可以同时添加站点和分配管理员。需先由服务器管理员指定审批范围。原有安装默认沿用固定白名单，插件权限不变。

**局部重写兼容（v1.1.9）**　修复部分静态站点存在局部 rewrite 时未显示的问题。现在可识别不匹配首页的常见路径重写与旧链接跳转。整站跳转、首页重定向和无法安全判断的规则仍会被过滤。权限、白名单与配置格式不变。

**选择已有站点（v1.1.8）**　从 Nginx UI 选择已启用的静态站点，自动识别域名与网站根目录。升级需批准 `sites.read` 和 `nginx.config.read`，用于列出站点和读取已启用站点的配置。配置读取权限覆盖面板允许读取的 Nginx 配置文件，代码仅请求站点列表返回的 sites-available 文件。不会将原始配置发给浏览器。保留 `core_api` 仅查询用户列表。

**选择已有用户（v1.1.7）**　新增面板账号选择器。安装或升级时需批准 `core_api`。该权限覆盖面板 API，本版本仅通过它调用 `GET /api/users`，供超级管理员选择、刷新和保存前核对新绑定账号。只保留启用的管理员 ID 和用户名用于选择，不修改面板用户。

**授权管理（v1.1.6）**　配置管理策略后，超级管理员可在界面中分配站点权限、查看日志和恢复历史配置。旧配置默认不启用授权入口。

**多管理员与站点授权（v1.1.5）**　同一站点可授权给多位管理员，每个账号只看到被授权的站点。插件在服务端检查文件操作、目录下载、备份、发布和恢复权限。分片传输绑定发起账号，其他管理员无法接管或覆盖正在传输的分片。

**大文件上传与 ZIP 发布（v1.1.4）**　超过 4 MiB 的文件和整站 ZIP 会按 4 MiB 分片传输，避免触发 Nginx UI 3.4.0 的 10 MiB 单次请求上限。插件核对完整长度和 SHA-256 后才写入网站或执行备份和发布。单文件上限仍为 128 MiB。

升级后按 Ctrl+F5 强制刷新面板，通过 localhost、127.0.0.1 或 HTTPS 访问，以便浏览器进行校验。每个站点同时只保留一个分片传输，限时 4 分钟。传输中断后请重新选择文件，同一账号的新传输会替换此前未完成的分片。

**Windows NTFS（v1.1.3）**　新文件和解压目录按目标父目录的规则继承访问权限。编辑、发布、还原时，替换同名文件会保留其现有 DACL。插件只在移入前设置暂存对象的访问权限，设置失败会中止该次写入。无需给 Nginx 开放备份目录。ZIP 不保存 NTFS 安全描述符，恢复已删除的文件会按新文件处理。升级不会追溯修复 v1.1.2 写入文件的权限，请单独核对受影响的文件。

On Windows, v1.1.3 prepares NTFS permissions before publishing staged files. New entries inherit from the destination parent. Replacements retain the destination file's existing DACL. Keep backups private. Check any files previously written by v1.1.2 separately.

## 界面预览

以下截图使用示例数据和实际的 Vue 文件管理组件。网站地址及文件内容均为演示用途。

![网站文件列表](docs/files.png)

| 在线编辑 | 备份与发布 |
| --- | --- |
| ![在线编辑网页](docs/editor.png) | ![站点备份与发布](docs/backups.png) |

## Supported platforms

| 项目 | 适配范围 |
| --- | --- |
| Nginx UI | 以 [v3.4.0](https://github.com/0xJacky/nginx-ui/releases/tag/v3.4.0) 为基线，插件 API v1。清单最低版本 3.4.0，更高版本需重新验证 |
| Windows | 原生 x64（windows-amd64），命名管道通信，校验 Windows 重解析点和硬链接计数 |
| Linux | x86_64（linux-amd64），已在 WSL2 Ubuntu 24.04.4 测试。使用 Unix 域套接字，保留大小写区别，检查符号链接和硬链接 |
| 文件系统 | Windows 本地 NTFS 或 Linux 原生文件系统（测试为 ext4），每个站点使用独立父目录。要求支持硬链接和同卷重命名 |
| 不支持 | macOS、ARM64、UNC 共享、映射网络盘、跨机器文件管理。Docker 和 WSL 的 Windows 挂载盘未验证 |
| 运行环境 | Nginx UI 与网站文件在同一操作系统环境内。面板需启用插件并允许可信社区插件，宿主提供 Vue 3.5 |
| 构建环境 | Windows x64、PowerShell 7、Go 1.27.5、Node.js 24、npm、Nginx UI 3.4.0 CLI |
| 开发依赖 | [Go SDK](https://github.com/nginxui/plugin-sdk-go) v0.1.2、`@nginxui/plugin-sdk` 0.2.0、Vue 3、Vite 7 |

公开版插件 ID 为 `io.github.256051.website-files`。界面使用 `#/website-files`，请避免同时启用注册相同路由的插件。只管理静态文件，不会修改 Nginx 配置、重载服务或管理证书。不会自动发现站点，也不会自动跟踪 Nginx 的 root 变更。

## 1. 可选操作 · 自行构建并签名

在开发机运行以下 PowerShell 命令。修改 CLI 路径，将密钥目录放在仓库、网站目录和云同步目录之外。请妥善保存两份口令和密钥，主私钥建议离线保存。

```powershell
git clone https://github.com/256051/nginx-ui-website-files.git
Set-Location nginx-ui-website-files
npm.cmd ci

$cli = 'C:\Tools\nginx-ui.exe'
$keys = Join-Path $HOME '.nginx-ui-signing\website-files'

# 首次构建时生成。已有密钥时跳过此段。
$env:NGINX_UI_PLUGIN_PRIMARY_PASSWORD = Read-Host '主密钥口令' -MaskInput
$env:NGINX_UI_PLUGIN_SIGN_PASSWORD = Read-Host '签名密钥口令' -MaskInput
try {
    if (!$env:NGINX_UI_PLUGIN_PRIMARY_PASSWORD -or !$env:NGINX_UI_PLUGIN_SIGN_PASSWORD) { throw '口令不能为空' }
    & $cli plugin key init --id io.github.256051.website-files --out $keys
    if ($LASTEXITCODE) { throw '生成密钥失败' }
} finally {
    Remove-Item Env:NGINX_UI_PLUGIN_PRIMARY_PASSWORD,Env:NGINX_UI_PLUGIN_SIGN_PASSWORD -ErrorAction SilentlyContinue
}

# 日常构建
$env:NGINX_UI_PLUGIN_SIGN_PASSWORD = Read-Host '签名密钥口令' -MaskInput
try {
    ./build.ps1 -NginxUI $cli -Keys $keys
} finally {
    Remove-Item Env:NGINX_UI_PLUGIN_SIGN_PASSWORD -ErrorAction SilentlyContinue
}
```

脚本依次执行 Go 测试、go vet、前后端构建、插件清单检查、签名及隔离验签。最后输出安装包的绝对路径和 SHA-256。安装包位于 `build/<本次构建目录>/io.github.256051.website-files-1.1.10.tar.gz`。同目录会生成同名 .sha256 校验文件。构建脚本会规范 tar 条目的权限位并使用发布公钥验签。后续构建需要 `primary.pub`、`signing.key`、`plugin.signer`、`plugin.signer.minisig`。

## 2. 安装自行签名的包

下载 Releases 安装包的用户请使用 [发布公钥与安装说明](INSTALL.md)。以下步骤仅用于自己的构建。

1. 向面板服务器传输生成的 `.tar.gz` 和 **仅公钥** `primary.pub`，核对文件哈希。不要传输任何 `.key` 或口令。
2. 备份面板配置。在现有 `app.ini` 的 `[plugin]` 节中保留原配置及可信公钥。确认 `Enabled`、`AllowCommunityPlugins`、`AllowUploads` 为 `true`，保持 `DeveloperMode = false`。增加一行 `TrustedPublicKeys = <primary.pub 中以 RW 开头的完整公钥行> WebsiteFiles`，将占位部分替换成自己的公钥。只信任自己控制的发布密钥。
3. 如果修改了配置，重启 Nginx UI 管理服务使配置生效。登录面板，打开 **系统 → 插件 → 从文件安装**，选择签名包，核对插件 ID、版本和签名。签名无法验证时先排查密钥。
4. 配好以下站点目录、权限和 `sites.json` 后启用插件。若插件已运行，停用再启用以重新读取配置，随后刷新浏览器。

## 3. 配置站点

将 [Windows 示例](sites.example.json) 或 [Linux 示例](sites.linux.example.json) 复制成 `sites.json`，存入 Nginx UI 为该插件分配的私有数据目录。默认路径为

```text
<app.ini 所在目录>\plugins\.data\io.github.256051.website-files\sites.json
```

自定义 `[plugin] Dir` 时将上述 `<app.ini 所在目录>\plugins` 换成实际插件目录。以宿主传入的 `NGINX_UI_PLUGIN_DATA_DIR` 为准。可提前创建该数据目录。配置文件不放在网站目录或插件安装包中。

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

Ubuntu / WSL2 下 root 填写 Linux 绝对路径，如 `/srv/sites/www/public`。面板进程和站点文件均应位于同一个 Linux 环境内，使用本地文件系统。请事先创建 `/srv/sites/www/.website-files`，仅给运行面板的账号读写权限，建议目录模式 0700。Linux 区分大小写，入口文件应准确命名为 `index.html`。

- 示例中，web-editor 可管理两个站点，docs-editor 只可管理 docs.example.com。要让两人管理同样的站点，给两人填写相同的域名列表。每项授权包含该站点的读写、备份、删除、发布和恢复权限。
- 在 Nginx UI 中核对账号的 ID 和用户名。ID 用字符串，用户名精确匹配。新建面板管理员不会自动获得文件管理权限。文件接口根据面板传入的身份核对授权。撤权时从配置移除对应账号或域名，并停用再启用插件。
- 每个账号至少指定一个已配置的域名。禁止通配符、未知域名、重复 ID、重复用户名或同一账号重复授权同一站点。配置无效时所有账号均无法访问。
- 旧版顶层 user_id 和 username 仍授予原账号全部已配置站点。迁移时先备份 sites.json，将原账号也写入 users，删除顶层的两个旧字段，保留顶层 sites 和原目录。两种格式不能混用。回退到旧版前恢复旧配置。
- 域名填写小写 ASCII 域名，不带协议、端口或路径。中文域名使用 Punycode。访问官网按钮使用 HTTPS。
- `root` 填写已存在的网站公开目录的本地绝对路径。使用正斜线，不加结尾斜线。各站点父目录不能相同或互相嵌套。不要使用链接、目录联接、隐藏路径、8.3 短文件名或带波浪号的路径。
- 配置必须是 UTF-8 JSON，最长 64 KiB。缺失、配置无效或任一根目录不可用时，插件初始化会拒绝文件操作。每次插件进程启动时读取一次。

示例布局如下。务必核对 Nginx 的公开 root 只指向 `public`，其他站点的 root 或 alias 也不能暴露备份目录。

```text
D:\Sites\
├─ www\
│  ├─ public\index.html
│  └─ .website-files\
└─ docs\
   ├─ public\index.html
   └─ .website-files\
```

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

## Permissions

**Authentication** — Nginx UI does not require a second factor for plugin HTTP endpoints. Each entry in users grants one exact ID and username access to its listed sites. The legacy single account retains access to all configured sites. Requests with either identity header missing or empty, including service token requests, are rejected. GET requests are read-only. Directory downloads stream ZIP data directly to the response.

**二次验证提示**　Nginx UI 调用插件 HTTP 接口时不会再次要求二次验证（MFA）。请保护好已登录的面板会话。插件核对配置的用户 ID 和用户名，任一身份请求头为空或缺失都会拒绝访问，包括使用服务令牌的请求。所有 GET 请求只读，目录下载直接输出 ZIP 数据流。

**Filesystem access** — This native plugin runs with the panel service account. It writes outside its private data directory to the static roots selected in sites.json and to each root's sibling .website-files directory for backups and staging. Access is limited by the configured identity and allowlist, plus operating system permissions. Use only with trusted administrators and static content. [SDK policy discussion](https://github.com/nginxui/plugin-sdk-go/issues/4#issuecomment-8061687568).

| 用途 | 读写范围 |
| --- | --- |
| 配置 | 在宿主分配的数据目录读取 sites.json，未配置时拒绝操作。 |
| 网站内容 | 仅在配置的站点目录内读取、创建、重命名、替换和删除正式内容。 |
| 备份与暂存 | 上传、编辑、解压、发布、恢复和回滚的临时文件以及 ZIP 备份均位于站点根目录同级的 `.website-files`。备份操作仅接受形如 `20261124-153012.845.zip` 的时间戳文件名。 |

All backups and staging must remain outside every Nginx document root and alias. Keep the sibling directory on the same filesystem as the site. The plugin fails the operation if it cannot commit from private storage.

管理员须检查所有站点的 `root`、`alias` 和挂载路径，确保 Nginx 无法对外提供 `.website-files`。插件无法检查其他站点的配置。站点和暂存目录须在同一文件系统，支持硬链接和重命名。跨卷或权限不足时操作会失败。Windows 使用 NTFS 时，请在测试站点验证移入文件的 ACL 允许 Nginx 读取正式内容。

插件仅声明 `http` 能力，按需启动，空闲超时 300 秒。通过宿主的认证代理与 Windows 命名管道或 Linux Unix 域套接字通信。后端按站点白名单解析相对路径，使用 Go 的 `os.Root`，校验重解析点及文件硬链接。前端只接收授权域名列表。

**原生插件进程继承 Nginx UI 服务账号的系统权限。** 应用内的路径检查不能替代操作系统权限隔离。仅在受信任的管理网络或 SSH 隧道内使用。不要通过此插件管理可执行脚本目录、应用配置、凭据或私钥。

| 位置 | 建议的 Nginx UI 服务账号权限 |
| --- | --- |
| 各级父目录 | 仅读取和遍历，不向所有站点递归授予修改权限 |
| 指定的 public | 读取、创建文件和文件夹，子文件及子目录允许修改和删除 |
| 预先创建的同级 .website-files | 允许该账号修改，限制其他账号访问，禁止 Web 服务对外提供此目录 |
| 插件数据目录 | 允许宿主正常运行，限制 sites.json 的修改者，禁止网站用户写入 |

## 4. 验收、备份与恢复

先在测试站点新建文本文件，编辑、重新打开、重命名并删除。切换站点确认目录隔离。然后在 **备份与发布** 中创建、下载并核对 ZIP。在线编辑直接生效，修改正式文件前建议先手动备份。

| 操作 | 约束 |
| --- | --- |
| 上传与编辑 | 单文件上限 128 MiB，同名上传会拒绝。文本编辑只支持 UTF-8，最大 2 MiB。图片预览最大 16 MiB |
| 大文件传输（v1.1.4） | 通过本机地址或 HTTPS 打开面板。普通上传和整站发布超过 4 MiB 时自动分片，按站点、操作、文件路径和偏移量检查，每次只暂存一个传输。整包 SHA-256 校验通过后才执行原有的上传或备份发布流程。中断后重新选择文件，传输会话限时 4 分钟。 |
| 删除 | 只能删除单个文件或空文件夹。站点根目录的 index.html 禁止直接删除或重命名 |
| 打包与解压 | 可打包下载目录。解压到新的子目录。ZIP 使用 UTF-8 相对路径，禁止链接、隐藏路径、设备名及上级目录 |
| 整站发布 | ZIP 根目录必须有非空 index.html，现有站点也需有该文件。输入域名确认。展开总量上限 512 MiB，最多 10000 项 |
| 备份与还原 | 每站最多 30 份，达到上限时先下载再删除旧备份。备份与网站同盘，请另做异地备份 |

**发布和恢复会删除目标版本中没有的旧文件。** 插件先备份当前站点，再逐个更新资源，最后写入首页并清理旧文件。操作期间可能出现新旧资源混用。失败时尝试自动还原，断电、磁盘满或文件占用可能导致恢复不完整。请确保磁盘空间充足，并避免同时从其他工具写入站点。

## 排查问题

- **没有菜单** — 核对面板版本、管理员权限、插件启用状态及前端资源，刷新面板。
- **配置错误或 503** — 检查数据目录和 JSON，确认每个目录存在且服务账号可访问，重新启用插件。
- **403** — 核对登录状态、面板用户 ID、用户名与授权域名。默认没有后备管理员。
- **备份或发布失败** — 核对 NTFS 权限、磁盘、文件锁、隐藏文件、上传大小和代理超时。检查 ZIP 是否额外包了一层文件夹。
- **卸载** — 停用插件，另存 sites.json 和站点备份，再从面板卸载。按需撤销专门增加的目录权限和发布公钥。网站及同级备份目录需自行维护。

## 开发与验证

运行 `go test -count=1 ./...`、`go vet ./...` 和 `npm run build`。测试使用临时目录，覆盖站点白名单、用户校验、文件操作、路径限制、ZIP、发布及失败回滚。安装包可通过 Nginx UI CLI 在独立配置目录验签和试装。这些检查不包含对所有 Windows 版本、浏览器或生产环境的端到端验证。

## 许可证

[GNU Affero General Public License v3.0](LICENSE) · AGPL-3.0-only。社区项目，独立维护。
