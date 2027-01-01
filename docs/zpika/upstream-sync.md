# Zpika 上游同步与发布台账

## 2027-01-01 ARM 上线钱包人民币成本与美元 API 额度双向换算

运行镜像 `sha-5a1b6c1` → `sha-4d49a6a`，业务提交 `4d49a6a2c`，[GitHub Actions 53144027732](https://github.com/spacex-3/new-api-zpika/actions/runs/53144027732) 通过。后续纯台账提交不构建镜像。

- 钱包实际倍率下方显示每美元 API 额度的人民币成本和每元人民币对应的估算美元用量。按当前档位、用户充值单价与所选分组倍率换算，零倍率或缺少档位、分组时隐藏。只改前端和翻译，保留既有配置、分组顺序、开票提示、定价及全部插件覆盖。
- 北京时间 21:45:44 备份至项目下 `backups/release-20270101-214544-4d49a6a`，含 PostgreSQL 归档、Compose 和环境文件，校验归档目录和 SHA256。两次确认无入站连接、未完成任务和近 30 分钟待付订单。21:46:34 切换，21:46:37 状态接口可用，21:47:06 健康。回滚可在 Compose 注释新镜像并启用相邻的 `rollback-20270101-214544-5a1b6c1-arm64`，执行 `docker compose up -d --no-build --no-deps new-api-vip`，复查健康和业务。无需恢复数据库。
- 本地 `bun run i18n:sync`、oxlint、oxfmt、`bun check -b`、`bun run build`、`bun run test src/features/wallet src/features/system-settings` 274 项测试通过。Chromium 模拟 360、390、1366 像素宽度下切换分组和档位。线上核实资源、既有身份、渠道、任务、日志、充值、开票权限、9 笔有效报价和最低金额校验。未实付、发信或主动生成媒体。
- 数据库与 Redis 容器未变，表结构、配置、渠道、模型和插件指纹一致。11 个热更新插件注册正常，含 cangyuan 1.2.5、doubao 1.4.3、seedance-jimeng 1.0.2。截至 21:48:56，26 条流式请求正常结束，1 条非流式请求有输出，均有扣费。另有 1 次请求出现 4 条上游 503 记录，提示 No available accounts。同渠道同模型在切换前已有相同错误，尚未确认该路恢复。
- 完整基线 `bd6bb53019fb7e21804b31ab7365c9b2097f4b6c`、目标 `0143253591179419b6a1a374ee8e350018dd6c66` 不变，实查上游 `ed47b314c0779298515cd3c9d75488eb5526432b` 比目标多 113 个提交。未新增回移，原映射和待集成清单不变。业务改动 9 文件 +64/−1，较完整基线累计 427 文件 +39330/−1524，较实查上游 1343 文件 +59154/−133666。本次合并难度低，关注钱包折扣组件和翻译文件，整体同步风险中高。

## 2027-01-01 ARM 已上线钱包分组试算和开票提示

生产业务提交 `5a1b6c1c7`，[GitHub Actions 53105834670](https://github.com/spacex-3/new-api-zpika/actions/runs/53105834670) 通过，镜像 `sha-3dd04b6` → `sha-5a1b6c1`。本条记录随后的纯台账提交不改变运行镜像。

- Epay 多选分组按顺序展示。钱包从可用分组取客户适用的倍率，按未舍入的每美元价格计算实际倍率。充值比率两端各保留两位小数。切换仅影响试算。只新增一个展示配置，已选三个分组。同步上线 `8e28482ca` 的可编辑开票提示。最低 10 美元、八个快捷面额、原五档、开票附加费和支付方式不变。
- 北京时间 15:46:38 备份到项目下 `backups/release-20270101-154638-5a1b6c1`，含 PostgreSQL 自定义归档、Compose、环境文件及校验和。已核对归档目录和校验和。两次确认无入站连接、未完成任务及近 30 分钟待支付订单，15:48:29 切换，15:48:33 本机状态接口可用，15:49:01 健康。回滚时在 Compose 注释新镜像并启用相邻的 `rollback-20270101-154638-3dd04b6-arm64`，执行 `docker compose up -d --no-build --no-deps new-api-vip`，复查健康和业务。旧版忽略新增设置，无需恢复数据库。
- 数据库和 Redis 容器未更换。表结构、渠道、模型、原有设置和插件指纹一致，11 个热更新插件注册正常，含 cangyuan 1.2.5、doubao 1.4.3、seedance-jimeng 1.0.2。镜像含 `fc22e3ea6` 的即梦插件，保留线上覆盖。
- 本地 `go build -buildvcs=false`、`go test -count=1 -p 2 ./common ./controller ./middleware ./router ./service ./model ./setting/operation_setting ./setting/config ./i18n` 通过。在 SQLite 3.50.4、MySQL 8.0.46、PostgreSQL 15.20 分别执行 `TEST_MANAGE_USER_DIALECT=sqlite|mysql|postgres go test -count=1 -v ./controller -run '^(TestEpayTiersAndInvoice|TestInvoiceDelivery)$'`。oxlint、oxfmt、`bun check -b`、`bun run build` 和 `bun run test src/features/wallet src/features/system-settings` 273 项通过。Chromium 模拟后台保存、刷新、试算切换和移动开票提示。
- 线上身份、渠道、任务、日志、充值记录、前端资源和发票权限检查通过，20 个有效报价及最低限额符合预期。截至 15:50:29，切换后 16 条流式消费均有正常结束标记、输出及扣费。未主动发起付费调用、付款、生图、视频或发信。
- 完整基线 `bd6bb53019fb7e21804b31ab7365c9b2097f4b6c`，目标 `0143253591179419b6a1a374ee8e350018dd6c66`，实查上游 `276da3bd240f31dd90aad57a8f4e18cbc7b13d68` 比目标多 110 个提交。无新增回移，既有映射及待集成清单不变。本次 21 文件 +495/−67，相对前一生产版排除文档 25 文件 +1261/−69，较基线累计 427 文件 +39195/−1524，较实查上游 1264 文件 +57668/−130530。本次风险低，整体同步风险中高，重点核对 controller/topup.go、controller/option.go、付款设置、钱包和翻译。

## 2027-01-01 易支付开票提示与快捷面额

业务提交 `8e28482ca`，[镜像工作流](https://github.com/spacex-3/new-api-zpika/actions/runs/53070164831) 首次记录时 `queued`。生产应用仍为 `sha-3dd04b6`，11 个已启用的插件覆盖保持不变。未换镜像、未修改表结构或迁移。

- 站点已通过原有设置接口将八个快捷面额中的 30 美元换为 300 美元。手动 30 美元报价 4.80 元，300 美元报价 36 元。最低 10 美元、五档倍率、普通发票 1% 和旧固定档位不变。开票提示已独立预存，待首次更新镜像后可见。无付款或发信。
- 新版在支付网关 Epay 下支持编辑开票提示，最多 500 字符，留空隐藏。启用开票且客户勾选后显示纯文本，不参与支付签名、订单或费率，不自动核实是否联系过客服。沿用原有设置接口和表单，复用 Textarea、Alert。旧版回滚时忽略新选项。
- 本地 Go 构建和相关包测试通过。首次 controller 全包测试中用户余额日志用例清理临时目录失败，单独两次及全包重跑通过。分别运行 `TEST_MANAGE_USER_DIALECT=sqlite|mysql|postgres go test -count=1 -v ./controller -run '^(TestEpayTiersAndInvoice|TestInvoiceDelivery)$'`，SQLite 3.50.4、MySQL 8.0.46、PostgreSQL 15.20 通过。oxlint、oxfmt、`bun check -b`、`bun run build`、`bun run test src/features/wallet src/features/system-settings` 273 项通过。Chromium 模拟后台保存、重载、清空以及手机端勾选和隐藏。
- 完整上游基线 `bd6bb5301`、目标 `014325359` 不变，比较点 `276da3bd2` 在目标之后 110 个提交。无新增回移，待合并清单不变。本次 19 文件 +96/−2，业务提交相对完整基线 425 文件 +38704/−1524，相对比较点 1262 文件 +57178/−130531。本次合并难度低，重点核对支付设置、充值信息和付款确认弹窗。整体同步风险中高。

## 2026-12-31 ARM 已部署 3dd04b6d5

北京时间 23:47:34 将项目 `newapi-vip` 的应用 `new-api-vip` 从 `sha-a319ce1` 切换至 `sha-3dd04b6`。已核实 [构建 52550300334](https://github.com/spacex-3/new-api-zpika/actions/runs/52550300334) 成功及 ARM64、摘要、镜像提交。仓库另有独立即梦插件提交 `fc22e3ea6`，线上已热更新，不依赖本次镜像。

- PostgreSQL 自定义归档 160082408 字节，连同 Compose、校验和等放在 `/root/newapi-vip/backups/release-20261231-234141-3dd04b6`。已核对归档目录、关键表及校验和，未做恢复演练。已固定原镜像并在 Compose 保留可切换注释，未清理旧镜像。回滚时切换相邻两行镜像注释，执行 `docker compose up -d --no-build --no-deps --pull never new-api-vip`，复核健康及业务。旧版无发票清理任务，回退时保留私有目录并复核过期文件。
- 首次 SSH 超时后核实旧容器和配置未改动。再次核验两次入站连接、在途任务、近 30 分钟待支付订单均为 0 后仅替换应用。23:47:38 本机状态接口可用，23:48:06 健康。23:50:15 重启 0 次，未见应用 5xx、启动或插件错误。数据库及 Redis 容器未换，表列、配置、渠道、模型和插件指纹一致。11 个启用覆盖全部注册，含 cangyuan 1.2.5、doubao 1.4.3、seedance-jimeng 1.0.2。
- 已检查既有管理员身份、渠道、分组、任务、日志、充值历史及插件状态。31 条新流式消费均有输出和扣费且状态为 ok/done。9 档只询价全部匹配，最低 10 美元，易支付启用，美元分档与开票仍关闭。匿名 PDF 和预览均返回 401。未发起付费请求、支付、发信或生成任务，未观测到非流式样本。
- 应用版本间排除台账共 58 文件 +3893/−126。完整上游基线 `bd6bb5301`、目标 `014325359` 和比较点 `06d1b71de` 不变，无新增回移，沿用待合并清单。镜像提交相对比较点 1063 文件 +47149/−117049。

## 2026-12-29 易支付充值发票邮件与站内限时下载

业务提交 `3dd04b6d5` 已推送，[多架构镜像工作流](https://github.com/spacex-3/new-api-zpika/actions/runs/52550300334) 首次查询时在排队。上一版 `2686b79f2` 的构建已成功。本次未切换 ARM，沿用上次镜像记录 `sha-a319ce1`。未调整插件、支付、定价、开票费率和数据库结构。

- 管理员在钱包订单历史的已支付易支付开票订单下上传 PDF，预览附件与邮件并确认。发送到登记邮箱，抄送不同的账户邮箱。SMTP 或 Resend 接受后才开放本人下载。状态不明须人工核对，禁止自动重发。无开票记录或缺少邮箱的旧订单不自动补录。
- 私有目录 `EPAY_INVOICE_DIR` 沿用申请文件位置，需持久化并排除 PDF 长期备份。每单单个 PDF 上限 5 MiB，首次上传起预留 15 分钟清理时间，正常运行最多 30 天。启动及每 15 分钟清理，停机期间顺延至启动。过期拒绝下载与发送。重传草稿和重发不续期。保留原申请和发送状态。客户可见范围仍限订单创建后 30 天。回滚保留目录，旧镜像无清理任务，需另行核对过期文件。
- 本地 `go test -count=1 -p 2 ./common ./controller ./middleware ./router ./service ./model ./setting/operation_setting ./setting/config ./i18n`、`go build -buildvcs=false -o /tmp/new-api .` 通过。分别运行 `TEST_MANAGE_USER_DIALECT=sqlite|mysql|postgres go test -count=1 -v ./controller -run '^(TestEpayTiersAndInvoice|TestInvoiceDelivery)$'`，SQLite 3.50.4、MySQL 8.0.46、PostgreSQL 15.20 通过。收紧清理时间后复跑发票及邮件测试。SMTP 本地接收、Resend 模拟请求均核对附件字节。未实际发信或支付。
- 前端复用订单历史、Dialog、Input、Button、Checkbox 和隔离邮件预览。oxlint、oxfmt、`bun check -b`、`bun run build`、`bun run test src/features/wallet src/features/system-settings` 273 项通过。Chromium 模拟管理员上传与确认及本人下载。参照 OWASP ASVS 5.0.0 的 5.2.1–2、5.3.2、8.2.1–3、8.3.1 及文件上传、认证、授权、会话和 CSRF 指南。实测越权、过期、重复确认、收件信息变化。仅做 PDF 基础格式检查，无恶意文件扫描。单实例按单加锁，未验证多实例或真实投递。
- 上游完整基线 `bd6bb5301`，跟踪目标 rc.53 `014325359`，比较 `06d1b71de`（目标后 86 个提交）。未引入上游提交，既有待合并清单不变。本次 29 文件 +1287/−4，业务提交相对完整基线 424 文件 +37791/−1523，相对比较点 1063 文件 +47149/−117049。同步重点检查充值历史、路由、访问令牌策略和翻译，整体风险中高。

## 2026-12-29 易支付按到账美元分档，支持独立快捷面额

业务提交 `2686b79f2` 取代 `3beb1cc7e` 的人民币选档，保留 `09201bd1c` 的开票设置。[镜像工作流](https://github.com/spacex-3/new-api-zpika/actions/runs/52431147197) 已触发，首次检查时排队中。未访问或更新 ARM，沿用上次记录 `sha-a319ce1`。未动插件覆盖、线上配置和数据库结构。

- 独立选项 `payment_setting.epay_usd_tiered` 默认关闭。启用前核对美元档位、单价、分组充值倍率及支付方式最低额度。旧人民币选项不自动迁移。关闭美元分档后使用原固定面额策略。回退到旧版时核对旧人民币开关并保留独立开票目录。
- 默认 7、72、250、9091、20000 美元起，整笔倍率依次为 0.16、0.14、0.12、0.11、0.10。跨档可能少付，已在钱包提示。折后另计可选开票附加费。默认八个快捷面额，后台可增删，缺少面额的档位补该档起点。钱包展示可折叠的美元区间并标记当前档。
- 本地 Go 构建及 controller、service、model、配置和翻译测试通过。分别运行 `TEST_MANAGE_USER_DIALECT=sqlite|mysql|postgres go test -count=1 -v ./controller -run '^TestEpayTiersAndInvoice$'`，SQLite 3.50.4、MySQL 8.0.46、PostgreSQL 15.20 验证配置写入、边界、支付、幂等及开票。Bark 测试、前端类型、lint、格式、构建、273 项测试及 Chromium 模拟支付、后台保存和移动端预览通过。未实付或发送通知。
- 完整基线 `bd6bb53019fb7e21804b31ab7365c9b2097f4b6c`，rc.53 映射和待集成清单不变。上游 `06d1b71dee9c73b632ad6082d982b5d2cea1b4ab` 比 rc.53 多 86 个提交，本次没有逐条分类或回移。本次业务 24 文件 +412/-119，较完整基线累计 417 文件 +36474/-1521，较实查上游 1056 文件 +45833/-117048。后续合并风险中高，关注 controller/topup.go、钱包与支付设置。

## 2026-12-28 易支付开票票种与附加费率可配置

业务提交 `09201bd1c` 沿用 `3beb1cc7e` 的折后人民币分档。[多架构构建](https://github.com/spacex-3/new-api-zpika/actions/runs/52311561101) 已触发，记账时正在检查。未访问或部署 ARM，上次记录镜像 `sha-a319ce1`，插件和线上配置未动。

- 全站一次启用一种票，默认关闭。管理端可选普通发票或增值税专用发票，附加费默认 1%，支持 0 至 100% 和两位小数。附加费按折后金额收取，四舍五入到分，不增加到账额度。该设置独立于法定税率，仍需人工开票，启用前核实收费规则。
- 使用现有选项存储和独立的开票文件，无表结构变更。提交时核对报价和票种，管理端与 Bark 按订单记录显示，旧文件按原普票 1% 兼容。回退前关闭开票并保留资料目录，旧版可能将新订单显示成固定 1% 普票，需按原文件核实。
- 本地 go build 和 controller、service、model、配置、翻译测试通过。沿用下节三库命令，SQLite 3.50.4、MySQL 8.0.46、PostgreSQL 15.20 覆盖计费、订单核对及回调幂等。Bun 类型、格式、lint、构建及钱包与系统设置 271 项测试通过。Chromium 模拟验证后台保存刷新、0%、1%、3.25%、手机弹窗和订单。未实付或推送 Bark。
- 完整基线 `bd6bb53019fb7e21804b31ab7365c9b2097f4b6c`，rc.53 回移映射和待集成清单不变，无新增回移。实查上游 `06d1b71dee9c73b632ad6082d982b5d2cea1b4ab` 比 rc.53 多 86 个提交，未逐条分类。本次业务 28 文件 +392/-61，较完整基线累计 415 文件 +36146/-1514，较实查上游 1054 文件 +45506/-117042。后续合并风险中高，关注 controller/topup.go、钱包和支付设置。

## 2026-12-28 更正易支付分档口径，增加发票收件邮箱

业务提交 `3beb1cc7e` 取代 `4a95c5723` 的美元面额分档。部署时按修正版提交选择镜像。[多架构构建](https://github.com/spacex-3/new-api-zpika/actions/runs/52305535051) 记账时进行中。本次未操作 ARM，沿用上次记录的 `sha-a319ce1`，未调整插件、网关和数据库结构。

- 两个开关仍默认关闭。按折后、开票前人民币金额选档，保持整美元到账。只允许实付金额和比例同时满足相应区间的订单，无解时提供邻近有效面额。按单价和分组倍率均为 1，最低可充 7 美元（1.12 元），快捷面额 72、250、9091、20000 美元。此边界策略与快捷面额为实现选择，上线前需核实。
- 开票最后加收折后金额的 1%，不参与选档和到账。公司、税号、收件邮箱三项必填。成功订单由管理员查看，兼容缺少邮箱的旧文件。沿用独立资料目录、Bark 提醒及人工开票，未实付或实发。启用收费前核实当地规定。
- 本地 Go 构建、controller/service/model/配置/翻译测试、Bun 类型检查、lint、格式、构建和钱包及系统设置 271 项测试通过。沿用下节三库命令，SQLite 3.50.4、MySQL 8.0.46、PostgreSQL 15.20 覆盖区间边界、签名回调、少付、幂等和资料隔离。Chromium 模拟接口验证五个示例、无解提示、邮箱校验、开关及管理员订单。
- 完整基线 `bd6bb53019fb7e21804b31ab7365c9b2097f4b6c` 和 rc.53 回移映射、待集成清单不变。对照上游 `211c37e8eb17dca3e315763ade37d08476476556`（较 rc.53 多 84 个提交，本次未分类）。本次业务 23 文件 +402/-105，较完整基线累计 414 文件 +35782/-1509，较实查上游 1051 文件 +45142/-116960。合并风险中高，关注 controller/topup.go 和钱包充值表单。

## 2026-12-28 易支付区间折扣与普票申请

业务提交 `4a95c5723`，前版 `7dbe2caaf`。[多架构构建](https://github.com/spacex-3/new-api-zpika/actions/runs/52302459940) 记账时进行中。ARM 只读核实镜像 `sha-a319ce1`，本次未部署，未调整线上选项、易支付网关或插件。后续上线仍须保留生产插件覆盖。

- 两个开关默认关闭。系统设置 → 计费与支付 → 支付网关 → Epay。区间模式按钱包到账整数面额整笔计价，最低 1，达到 1、10、30、1000、2000 后实付比例依次为 16%、14%、12%、11%、10%，保留原有单价和充值分组倍率。临界点可能出现面额更大、实付更低。上线前核实分档口径和通道最低收款额。
- 勾选普票后按折后金额另计 1%，四舍五入至分，附加金额不增加余额。启用前核实加收费用合规性。管理员在订单历史查已付款订单，按 INV 前缀或 Bark 中的订单号查找并人工开票。通知不含公司或税号。
- 无表结构、迁移或订单字段变更。开票资料写入持久卷工作目录下的 `epay-invoices/`，可用 `EPAY_INVOICE_DIR` 指定目录。需单独保护和备份，未支付申请也会留存。停用开关恢复原档位，回退镜像前先处理未完成订单并保留资料目录，旧版不展示开票资料。
- 本地通过 `go test` 的 controller、service、model、setting/config、setting/operation_setting 和 i18n 包及 `go build -buildvcs=false`。在隔离库分别执行 `TEST_MANAGE_USER_DIALECT=<sqlite|mysql|postgres> go test -count=1 ./controller -run '^TestEpayTiersAndInvoice$'` 和 Bark 矩阵，SQLite 3.50.4、MySQL 8.0.46、PostgreSQL 15.20 通过。覆盖少付拒绝、重复回调、到账、写入失败和资料隔离。
- Bun 1.4.4 的类型检查、格式、lint、构建及钱包与系统设置 271 项测试通过。Chromium 模拟接口核实桌面和移动端、开关保存与订单详情。未实付、未实发通知、未对接自动出票。
- 未回移上游，完整基线 `bd6bb53019fb7e21804b31ab7365c9b2097f4b6c` 与 rc.53 的既有映射、待跟进清单不变。实查上游 `51e3b48e0c4a437403e8363d837457bcc1096a51` 较 rc.53 多 83 个提交，本次未逐项评估。业务 32 文件 +869/-81，较完整基线累计 413 文件 +35390/-1481，较实查上游 1050 文件 +44709/-116787。后续合并风险中高，重点复核 controller/topup.go、钱包金额换算和支付设置。

## 2026-12-28 分层 SVG 与 Muse 媒体任务

业务提交 `e492039c5` 新增两个独立可选插件及回归测试，并补充 SVG 下载扩展名。生产主镜像与数据库结构不变。原图片插件 cangyuan 1.2.5 和原有渠道、定价保持不变。

- banana-svg 1.0.0 按任务收费，隔离实测一次交付可编辑 SVG 和 PNG 预览。2K 请求实得内嵌位图 2048×2048，预览 1024×1024。
- muse 1.0.0 图片按次、短视频按整秒、长视频按次。隔离编辑与 4 秒短视频已核对下载和结算。部分图片实际为 WebP，响应类型为 PNG。长片实测提交 32 秒，实际 59.92 秒，按次结算且已提示时长差异。
- 插件、控制器、适配器、计费与退款回归通过。测试令牌已复原，临时分组已清理。线上 Worker 基于 665cec5ca，仅增加 SVG 扩展名。仓库和线上变体分别通过本地测试，线上下载 SVG、PNG 与 MP4 已核实。
- 回滚先停用新增渠道，存量任务结算和下载完成后再停用两个新增插件。下载服务可切换前一版本。详细源码摘要见 JSON。
- 本次业务 6 文件 +518/-0。对完整基线 bd6bb53019fb7e21804b31ab7365c9b2097f4b6c 累计 397 文件 +34503/-1412，对照 bd900c868ca578dbb1316288233fa86cacea929d 共 835 文件 +39970/-94799。无上游回移，原映射与待集成清单不变。合并风险低，关注可选插件接口与下载服务版本差异。

## 2026-12-24 Gemini 图片按清晰度路由

业务提交 `36425070c` 更新可选插件与测试。仓库版为 1.1.8，生产从 1.2.2 热更新到 **cangyuan 1.2.4**，源码 SHA-256 为 `e8cf45a5bb541fb61908a0bed087213f80969326333bd9c16bd89071004adc9d`。1.2.3 完成分档，1.2.4 还原轮询返回的公开模型名。线上保留既有图片扩展，主镜像不变。

- Pro 与 Flash 保持原模型名和计费表达式，提交时分别选用 nano-banana-pro 和 nano-banana2 对应档位。省略 quality 默认 1k。
- 本地插件、控制器、适配器和结算回归通过。两款均隔离验证 1K、2K、4K 异步参考图编辑、轮询、媒体和扣费。恢复原渠道优先级，清理临时测试分组。
- 回滚先恢复备用渠道优先，再按需激活 1.2.2。该版本未适配新型号。数据库结构与主镜像均不变。
- 插件和测试 2 文件 +92/-1，完整基线 bd6bb53019fb7e21804b31ab7365c9b2097f4b6c 累计 393 文件 +33961/-1412，对照 bd900c868ca578dbb1316288233fa86cacea929d 共 831 文件 +39428/-94799。无上游回移，原映射与待集成清单不变。合并风险低，关注可选插件与对应测试。

## 2026-12-22 Seedream 图片任务插件热更新

业务提交 `b4cba0954` 只修改可选插件和测试。仓库基于 1.1.6 记录为 1.1.7。生产基于 1.2.0 的既有 Banana 扩展热更新至 **cangyuan 1.2.2**，源码 SHA-256 为 `da0152fed4d8f31e462587741902f6f25d58f8488420a7f84e15dbaf1208919a`。保留线上覆盖，不用仓库可选包替换。没有构建或切换主镜像。

- 5.5 带参考图转发到编辑接口，5.0 Pro 及 5.5 原生版使用生成接口。原生版按参考图和每张输出像素分档结算。普通版前几次经过生成接口时未保留原图，改用编辑入口后验证通过。
- 仓库与线上两套插件均通过本机 Go 插件测试。计费、退款和适配器聚焦测试通过。三款均隔离验证异步 URL 参考图、2K 下载和账单。原生拆图一次超时已全退，复测两张成功并退回预扣差额。原有模型价格与生图渠道核对无变化。
- 回滚先停止新增型号的路由，等待在途任务结算并保留历史制品访问，再按需恢复原插件版本。未改变数据库结构。
- 插件与测试 2 文件 +169/-3，完整基线 `bd6bb53019fb7e21804b31ab7365c9b2097f4b6c` 累计 393 文件 +33838/-1412，对照 `bd900c868ca578dbb1316288233fa86cacea929d` 831 文件 +39305/-94799。没有上游回移，原映射和未集成清单不变。本次合并风险低，关注可选插件和回归测试。

## 2026-12-19 ARM 已部署 a319ce127

北京时间 23:18:46 将 `new-api-vip` 从 `sha-02329bd` 切换至 `sha-a319ce1`，业务提交 `a319ce127ef20ac9cb4b56b7aa516edd0ed55453`，含 `469e43b35`。[构建 50492331891](https://github.com/spacex-3/new-api-zpika/actions/runs/50492331891) 成功，核实 ARM64 和 revision。上游基线、映射与待跟进清单沿用下节，无新回移。

切换前备份 PostgreSQL 和 Compose 到 `/root/newapi-vip/backups/release-20261219-2316-a319ce1`，归档 136057423 字节，关键表目录和校验和通过。连续两次未完成任务与活动连接均为 0。仅替换应用容器，23:19:17 健康，重启 0 次。数据库列、设置、渠道、模型和插件指纹一致，保留 cangyuan 1.2.0、doubao 1.4.3，数据库与 Redis 容器未换。已验证 /data 可写，未清理旧镜像。

登录页面、管理员身份、邮箱字段、定价、渠道、插件、两类日志第二页和渠道搜索正常。过去 24 小时 gpt-6.3-astra 客户明细与模型汇总金额和次数相符。test 同步文本 6.405 秒返回 OK，消费记录一条。23:20:36 应用日志未见错误标记。未实发付费媒体任务、退款、禁用用户、写入已读记录或重新登录浏览器。回滚时启用 Compose 相邻注释中的 `rollback-20261219-151614-02329bd-arm64` 并注释新镜像，执行 `docker compose up -d --no-build --no-deps --timeout 130 new-api-vip` 后检查健康和业务。

## 2026-12-19 日志页码跳转和模型客户分布

业务提交 `a319ce127` 已推送，[多架构镜像构建 50492331891](https://github.com/spacex-3/new-api-zpika/actions/runs/50492331891) 正在运行。上一版 `469e43b35` 的构建 50321661118 已成功。本次未部署，ARM 上次记录仍为 `sha-02329bd`，cangyuan 1.2.0、doubao 1.4.3 等插件覆盖未改。

日志跳页保留筛选。管理员可按模型查看每个时段的客户消耗和调用次数，各按所选时间段的合计取前 9 名，其余合并。复用管理员数据接口和现有统计表，不改数据库结构、定价和请求转发。

本地通过 `go test -count=1 -p 2 ./controller ./model ./router`、`go build -buildvcs=false -o /tmp/new-api .`，模型明细专项测试覆盖 SQLite 3.50.4、MySQL 8.0.46 和 PostgreSQL 15.20。前端 534 项测试、类型检查、格式、lint、构建通过，Chromium 模拟数据验证桌面及手机跳页、图例、柱子、下拉选择和权限。未上线实测。

相对 `88363d616` 改动 21 文件 +643/-29。完整基线 `bd6bb53019fb7e21804b31ab7365c9b2097f4b6c` 未推进，累计 393 文件 +33572/-1412。对照上游 `bd900c868ca578dbb1316288233fa86cacea929d` 累计 831 文件 +39039/-94799。沿用 rc.53 的 26 项回移和 80 项待跟进（含 1 项部分集成），加上新增 Gemini Helium 思考级别支持共 81 项待跟进。合并风险中低，关注共享分页、图表及统计查询。

## 2026-12-18 用户管理、渠道搜索与概览公告

业务提交 `469e43b35` 已推送。[镜像工作流 50321661118](https://github.com/spacex-3/new-api-zpika/actions/runs/50321661118) 已触发，构建结果待核验。本次未部署，ARM 上次记录为 `sha-02329bd`，cangyuan 1.2.0、doubao 1.4.3 等线上覆盖未动。

- 用户名后增加邮箱。勾选禁用和跨页筛选禁用只作用于启用中的普通用户，排除本人、管理员及已删除账号。验证前预览人数，执行时复核名单并逐人审计、撤销会话和刷新缓存。未改定价及调用流程。
- 管理员可在通用日志和任务日志按时间范围搜索渠道名称或 ID。概览仅弹出最近五条系统公告中的未读项，独立于通知铃铛。逐条确认后按账号保存至工作目录下的 `announcement-reads`，支持 `ANNOUNCEMENT_READ_DIR`，无需数据库迁移。上线前核对数据卷可写且持久化。多实例并发写入未验证。
- 本地通过 Go 五包测试、Go 构建、SQLite 3.50.4、MySQL 8.0.46、PostgreSQL 15.20 分离日志库专项测试、前端 581 项测试、类型检查、格式、lint、生产构建及 Chromium 桌面和移动模拟数据检查。未对生产账号执行禁用，未做大批量压测。
- 参考 OWASP ASVS 5.0 V8.2.1 至 V8.2.3 和 Authentication、Authorization、Session Management、CSRF Prevention Cheat Sheets。沿用管理会话、来源检查与一次性验证，覆盖空筛选、名单变化、缺失证明、重复使用和会话撤销。未进行线上端到端验证或完整合规审计。
- 本次功能相对 `080902020` 为 33 文件 +1162/-44。相对完整基线 `bd6bb53019fb7e21804b31ab7365c9b2097f4b6c` 累计 379 文件 +32882/-1383，相对 rc.53 `0143253591179419b6a1a374ee8e350018dd6c66` 为 816 文件 +38348/-94751。没有新增回移，保留 26 项映射及 80 项待跟进清单（含 1 项部分集成）。本轮合并风险中等，关注管理验证、路由、表格和日志筛选。

本文件与 `upstream-sync.json` 一起维护。Git 历史记录代码来源，台账记录完整基线、单独回移的修复和未集成清单；镜像与生产部署独立记录。不能用镜像内 VERSION 或“最近看过的上游版本”代替实际同步进度。

## ARM 发布记录（2026-12-18 19:33，北京时间）

`new-api-vip` 从 `sha-e80b17e` 升至 `sha-02329bd`，业务提交 `02329bd8d8a8582a8b14178622e984f1e3c46d4b`。[构建 50238721424](https://github.com/spacex-3/new-api-zpika/actions/runs/50238721424) 成功，ARM64 摘要 `sha256:d3c21bd7837c04f83d2ade3d43504b15cc4ea69f35dbcf1e97a119c49702154f`。完整基线和 rc.53 对照清单见下节。

19:31 重新备份 PostgreSQL 和 Compose 到 `/root/newapi-vip/backups/release-20261218-1931-02329bd`，归档目录校验通过。19:32:41 切换时未完成任务与活动连接均为 0。只对应用执行 `docker compose up -d --no-build --no-deps --timeout 130 new-api-vip`，19:33:12 健康，重启 0 次。数据库列、设置、插件及渠道指纹一致，其他项目服务容器未替换。

管理员身份、登录页面、日志、18 个启用插件、78 条渠道、37 项模型资料及 83 项价格已核对。保留 cangyuan 1.2.0、doubao 1.4.3 等热更新。测试账号同步文本返回有效内容，2.54 秒，消费记录一条。管理员可见 Subagent，普通用户默认关闭，测试令牌日志已过滤。历史图片和视频抽样下载 HTTP 206，另两条在升级前已过期，返回 410。截至 19:37 的 10 次 503 均对应受限 MVP 分组。未新提付费媒体任务、触发退款、实发 Bark 或通过浏览器重新登录。

保留 `ghcr.io/spacex-3/new-api-zpika:rollback-20261218-113118-e80b17e-arm64`，如需回滚，切换 Compose 中相邻镜像注释，执行上述命令，再检查健康和业务。未清理旧镜像。

## 2026-12-18 OpenAI 使用日志、Bark 分组与安全修复

北京时间 16:12 预拉取完成，未部署。工作流 50238721424 全部成功。ARM 本地 `sha-02329bd` 已核验 revision、index、arm64 manifest 及镜像 ID。正式 Compose 未修改，仍运行 `sha-e80b17e`，容器 ID、启动时间和配置指纹不变，健康且重启 0。未安排自动切换。

备份目录 `/root/newapi-vip/backups/release-20261218-02329bd` 内保存原 Compose、PostgreSQL 归档（134845451 字节，已校验目录）、配置指纹及状态。候选 `candidate.yml` 和回滚 `rollback.yml` 按原项目目录校验，仅应用镜像有别。回滚标签 `ghcr.io/spacex-3/new-api-zpika:rollback-20261218-081142-e80b17e-arm64`。后续需获准切换，再复核任务与请求、备份时效及配置是否变化。

功能提交 `81cd51963` 随业务版本 `02329bd8d` 发布。下午预拉取后，于当晚完成上述部署。

完整基线保持 `bd6bb53019fb7e21804b31ab7365c9b2097f4b6c`。对照 `v1.0.0-rc.53` 的 `0143253591179419b6a1a374ee8e350018dd6c66`，106 项累计回移 26 项，本轮新增 12 项。余 80 项中 1 项部分集成、79 项未集成，完整清单见 JSON 的 pending_commits。后续重点核对插件宿主、任务路由、计费和流式重试，未回移 Claude/Bedrock 重试、无输出收费开关、Doubao 内置插件和运行时重构。

| 上游 | 二开 | 内容 |
| --- | --- | --- |
| `b69778632` | `bd2ee455a` | OpenAI 首个非空输出计时 |
| `0d0d396f4` | `12b2f50cd` | 按状态索引查询未完成任务 |
| `6e40d9a63` | `896c588d6` | 自定义页脚 HTML 消毒 |
| `20649adf1` | `10ba70190` | GPT-6.3-astra 参数兼容 |
| `fc1800b39` | `7a326d35c` | 网络及数据库错误脱敏，保留本站异步图像和欠费处理，略去当前基线没有的插件刷新和节点模块 |
| `f165fba68` | `29bd20e4e` | Chat 和 Responses 自定义工具转换 |
| `8a84f11a2` | `c6f281e89` | Brotli 1.2.7 |
| `db1ea6e96` | `4406630a2` | 个人统计按登录用户 ID 隔离 |
| `2802c7a9e` | `4e776b28f` | 脱敏流式诊断和 API 响应 |
| `dcd91be65` | `2dcc5a975` | 兼容扁平自定义工具和 tool_choice，测试解码适配见 81cd51963 |
| `4efdd213f` | `edeb6af1c` | 仅 Web 的 DOMPurify 与 minimatch 修补，Go 工具链、其余模块与 Electron 待评估 |
| `00056f5db` | `ab106f5cc` | 邮箱精确匹配、实际收件人核对及单次重置令牌 |
| `1e7d0932f` | `02329bd8d` | 邮箱开关、防枚举、Turnstile 与投递时限，适配本地群发邮件 |

OpenAI 文本模型按名称识别。管理员日志默认显示，普通用户的列表、令牌和导出按 `log_setting.user_openai_details` 控制，默认关闭。缓存率为缓存读取量除以总输入量，基础用量保留。已有日志扩展区仅对新请求添加可选的客户端声明布尔标记，未记录原始请求头。Bark 按事件分组，显式分组优先。无迁移、无批量改写、无定价或插件改动。

本轮相对 `ec79b616e` 为 133 文件 +3564/-789，相对完整基线 368 文件 +31160/-1368，相对 rc.53 双向树差异 805 文件 +36626/-94736。上游整体合并难度高，重点冲突在日志、渠道、插件协议、邮件及前端设置。

本地 Go 18 包回归、relaykit 独立 build/test、主程序构建通过。SQLite 3.50.4、MySQL 8.0.46、PostgreSQL 15.20 验证邮箱精确匹配、个人统计与导出、模型可见性、任务及充值。前端 576 项测试、类型检查、格式、生产构建及模拟日志桌面/移动端检查通过，lint 无错误。邮箱参考 OWASP Authentication、Session Management、Forgot Password 和 ASVS 5.0.0 2.4.1、6.3.8、6.5.1，测试开关、重放、过期和投递失败。未验证生产邮件、通知、会话撤销或付费请求。

部署前需核对 Compose、卷、库和插件，备份数据库和 Compose，固定当前镜像并保留回滚注释。低流量时先排空请求，再检查健康、登录、文本、生图、视频、计费与日志。异常立即切回已固定镜像并执行 `docker compose up -d --no-build`。单容器切换可能中断在途连接。

## 渠道免检与日志候选（2026-12-16）

业务提交 `461783e74` 增加按渠道和实际分组设置的请求文本免检规则，HTTP 和 Responses WebSocket 换线时复核。通用日志和管理员任务日志按所选时段查询最近使用的名称，支持片段搜索，每次最多 100 项。任务用户名和令牌名按留存 ID 关联。无表结构变更。

[GitHub 检查](https://github.com/spacex-3/new-api-zpika/actions/runs/49703856007)通过。镜像 `sha-461783e` 已发布。ARM 仍为 `sha-e80b17e`，线上插件和配置不变。SQLite 3.50.4、MySQL 8.0.46、PostgreSQL 15.20 验证通过，另通过六个 Go 包、65 项前端测试、类型检查、lint、格式、生产构建及本机 SQLite 接口检查。未做生产压测。

本次 41 文件 +700/-60。相对完整基线 `bd6bb5301` 累计 280 文件 +27587/-603。只读比较上游 `65e80c796` 共 852 文件 +36648/-95551，含上游未集成变化。既有 rc.52 固定比较点、回移映射和待集成清单不变。合并风险中等，重点复核请求入口、任务筛选、权限路由和日志界面。


## ARM 发布记录：2026-12-12 11:17:43（历史部署）

`new-api-vip` 已从 `sha-53f8005` 升至 **`sha-e80b17e`**，完整业务 revision `e80b17e6952b5445788e5e2026a9fb0cdb7beaf5`；[GitHub 工作流](https://github.com/spacex-3/new-api-zpika/actions/runs/48921821427) 全部成功。index `sha256:e586c97b4bbcffc76bc47f93df8a72585f46aa48038208e7313fd410c7076b4f`，arm64 `sha256:c4538223bb7ed904b3eaa9445cc3843f6719ee16928b4fae02c5bca6bd56247c`。独立输入文件留存与详情制品预览已上线；完整上游基线、固定rc.52、14项回移/49项待集成均不变。

- 前置：核对 `/root/newapi-vip` Compose、3009端口、持久化卷、postgres-vip/new-api。备份 `/root/newapi-vip/backups/release-20261212-e80b17e`，数据库 125,549,792字节、SHA256 `e50f8e9159664fc09fdf5bef647cf9057ae5297217dff6d9410fc65a68d4cc35`，归档目录校验通过；完整数据库在ARM，本机仅保存配置/TOC/证据。旧镜像固定 `ghcr.io/spacex-3/new-api-zpika:rollback-20261212-025455-53f8005-arm64`，Compose相邻回滚注释保留。
- 切换：未完成任务/活动连接均0，仅应用执行 `docker compose pull new-api-vip` 和 `docker compose up -d --no-build --no-deps --timeout 130 new-api-vip`。没有ARM编译、插件覆盖、调价、数据库结构修改或旧镜像清理。健康 `healthy`、重启0；配置/列结构指纹及其他容器不变。
- `api-check.py before/after`：18启用插件/22记录、76渠道、37模型资料、80价格；插件源码、启用状态、价格与本地策略均保留。管理员身份/登录入口/日志/历史制品可读。首轮价格展示比较失败时未保存逐字段差异；随后两次读取仅发现原有pricing_version标记移位，实际定价/选项指纹及最终比较一致，此首轮观察保留为验证边界。`text-smoke.py`前后HTTP200，`billing-check.py`匹配每次唯一消费记录。
- 新生成实测：test Key带参考图，Seedance2.0 Mini 5秒480p，终态SUCCESS；制品HTTP206 video/mp4，MP4头有效；唯一消费记录与任务quota一致（3987377）。独立输入文件 **474字节**、0600、prompt/参考URL完全一致、期限7天；SQL properties.input仍空。未把视频档位当成实测像素/时长，未完整解码新视频。
- 图片测试Key额度已耗尽，未调额度/分组、未新增收费生图；历史图片读取及本机真实图片解码/视频播放、图片协议输入留存测试通过。新inputs接口管理员PAT403/匿名401；无可用生产管理员浏览器会话，成功详情展示依据本机权限/组件测试，未宣称线上浏览器验收。旧缺失输入不可恢复；本次未主动制造失败退款。
- 最终审计日志 674行，panic/fatal=0，插件失败=0；错误级别=0。证据 `/root/new-api-backups/release-20261212-e80b17e/`。到期文件启动/每小时自动清理，不删除R2或生成制品。
- 回滚：激活相邻旧镜像注释，注释新镜像，执行上述up命令并核验健康/插件/同步请求；常规回滚无需恢复数据库，旧镜像不运行新增文件清理。未清理旧镜像，等待用户确认。

差异按业务SHA：本次25文件 +895/-12；相对完整基线累计261文件 +26,452/-571，相对固定rc.52累计732文件 +33,840/-88,061。本次同步风险低至中（controller任务提交/启动入口/详情组件/翻译），累计完整合并仍中高。

## 新任务输入文件留存与详情制品预览（2026-12-12）

业务提交 `e80b17e6952b5445788e5e2026a9fb0cdb7beaf5` 已推送，[镜像工作流 48921821427](https://github.com/spacex-3/new-api-zpika/actions/runs/48921821427) 已成功；`sha-e80b17e` 已部署至 ARM，实际验收见上方当前发布记录。此前 `53f8005` 仅展示已有输入，不能保证新任务有记录；本次补齐提交时留存。

- 复用任务插件已经解析的客户端输入，在任务落库后另存独立 JSON 文件，不新增或修改数据库字段/JSON。默认容器 `/data/task-inputs`（现有持久化卷内），目录0700、文件0600；文件名哈希绑定任务行ID/用户ID/公开任务ID/提交时间，拒绝身份不匹配和符号链接读取。文件写入失败只记录无敏感内容的警告，不改变任务/计费/退款流程。
- 默认保留7天，启动及每小时清理；到期即停止读取，物理删除最迟等到下一轮清理。`TASK_INPUT_DIR` 可配置路径，`TASK_INPUT_RETENTION_DAYS` 为1–30，0关闭新增留存/读取但继续清理已到期文件。清理仅作用本目录合法命名的普通文件及遗留临时文件，不删除数据库、日志、R2或生成制品。多节点必须使用共享私有目录；镜像回滚无需恢复数据库，旧镜像停止新功能和清理，文件需继续按保留策略管理。
- 仅保留提示词和已存在的HTTP(S)参考图/视频URL；不存请求头、密钥、整包请求、Base64或上传文件本体。prompt最多8192字节、每URL2048字节、每种媒体16条、URL合计12KiB、单文件128KiB硬上限；超限/文件输入有提示。已有R2输入链接可直接保存，但本次未增加Base64上传R2或事后从外部代理查找映射。旧缺失输入不可补回，未创建任务的失败请求没有对应记录。
- 输入仍仅管理员控制台会话可见；任务详情复用现有 TaskArtifacts / TaskArtifactCard 加载图片/视频预览，任务所有者仍遵循原制品权限，不暴露管理员输入。图片懒加载，视频metadata预加载、不自动播放；参考素材点击后才预览。复用原Dialog、复制、错误/重试、下载，无新组件依赖。

实际验证：`go test -count=1 -p 2 ./pkg/taskinput ./controller ./middleware ./router ./relay ./service ./relay/channel/openai ./relay/channel/gemini ./relay/channel/claude ./relay/channel/task/jsplugin`通过；独立文件模块`-race`通过；补充真实Kling提交→轮询→结算后读回输入、native/image/multipart输入、落库失败退款与文件写入失败不影响结算。`TestTaskRequestModelDatabaseMatrix`和`TestImmediateTaskSettlementDatabase`分别实测SQLite3.50.4/MySQL8.0.46/PostgreSQL15.20通过，查看前后任务行一致。CGO_ENABLED=0根构建通过。Bun1.4.4类型、scoped lint/format、i18n同步和生产构建通过；日志26文件/469测试通过（新增两项UI测试先验证旧代码失败，再修改通过）。Chromium中文桌面/390px手机演示用模拟API：图片真实解码、生成的WebM实际播放，零页面异常/横向溢出；不是生产生成验收。证据 `/root/new-api-backups/task-input-files-20261212/`。

本次25文件 +895/-12；相对完整基线累计261文件 +26,452/-571，相对固定rc.52累计732文件 +33,840/-88,061（按业务SHA）。完整基线`bd6bb53019fb7e21804b31ab7365c9b2097f4b6c`、固定比较`04dfcbb7128982d78b63a2ecb15f6d20c7305f44`、14项回移/49项未集成不变。本次后续同步风险低至中，冲突点集中controller/relay.go两个调用点、启动入口、输入详情/媒体组件和翻译；累计完整合并仍中高。

## ARM 发布记录：2026-12-12 00:07（历史部署）

北京时间 **00:07:34** 已将 `/root/newapi-vip` 的 `new-api-vip` 从 `sha-e60db5c` 升至 **`ghcr.io/spacex-3/new-api-zpika:sha-53f8005`**，业务 revision `53f800582fe55c5f16324e315a8998529fd916ce`。[GitHub 工作流 48757283721](https://github.com/spacex-3/new-api-zpika/actions/runs/48757283721) 全部成功，拉取后再次核对 ARM64 和完整 revision/digest；index `sha256:b3b35f9affbb96e3eeaf30869adeca21bd6e7c6e19361303a62ca0caecfa786e`，arm64 manifest `sha256:1c3ee710fa9e6d8271c66754162a11badf8edcc8139523c1c5098e59e255303f`。本节与 JSON 顶层 deployment/release 为当前状态，下文“未部署”“构建中”等为历史记录。本次仅部署已发布业务代码并更新台账。

上线内容：管理员与客户任务日志/详情/手机显示最终扣费；管理员详情只读展示已保存的 prompt 与参考 URL；Banana-3 及通过模型 endpoints 选择既有图片/Seedance/MiniMax 调用示例。未新增输入采集，缺失历史输入仍显示“未记录”；数据库表结构和持久化格式不变，用户无需改定价或调用方式。

前置、切换和回滚：

- 核实主机 ARM、Compose 项目、3009 端口、数据/日志挂载和 `postgres-vip/new-api`。`/root/newapi-vip/backups/release-20261212-53f8005` 保存数据库 custom archive、Compose、配置指纹和状态。数据库 **125,361,006 字节**，SHA-256 `086153cac8fd0a5f72cb00f2309cc3171dea192cd16db170b3553f2c82677e96`，`pg_restore --list` 通过。完整数据库备份在 ARM；因传输慢停止未完成的异机数据库复制，本机已保存 Compose、TOC、状态和验证证据，不能将其视为完整异机数据库备份。
- 旧镜像固定为 `ghcr.io/spacex-3/new-api-zpika:rollback-20261211-160349-e60db5c-arm64`，Compose 新 image 旁保留注释。解析配置除应用 image 外完全相同；仅执行 `docker compose pull new-api-vip` 和 `docker compose up -d --no-build --no-deps --timeout 130 new-api-vip`，未在 ARM 编译，未修改其他容器。
- 首轮检测到活动连接而延后，实际切换前未完成任务/活动连接均 0；启动后 healthy、RestartCount=0。未清理旧镜像，等待用户确认正常。
- 回滚：激活相邻旧镜像注释、注释新 image，执行上述 `up -d --no-build --no-deps --timeout 130 new-api-vip`，再检查健康/插件/普通请求。常规回滚无需恢复数据库，避免覆盖上线后的新交易。

实际验证与边界：

- `arm-release.py prepare/pull`、`wait-cutover.py`、`audit.py`：备份、固定镜像、架构/revision/digest、Compose 差异、空闲窗口、健康通过；配置/渠道/模型/插件源码及启用状态/数据库列结构指纹全部一致，其他运行容器 ID、镜像、启动时间不变。
- `api-check.py before/after`：管理员身份、登录入口和管理页、日志、任务、价格可读；**18 个启用插件 / 22 个记录、76 个渠道、37 条模型资料、79 项价格**。Cangyuan1.1.6、doubao1.4.3、maitoken1.1.5、maitoken-sdj1.0.1、seedance-select1.0.0、maitoken-image1.1.0、zexi-image1.0.2 均保留；sourcesdata 保留原状态。运行时 rebuild success、无 plugin_errors。价格只有首行 `pricing_version` 标记因原有无序遍历而移位（`model/pricing.go`），实际价格/表达式/分组完全一致。
- `text-smoke.py before/after`：test 用户原 Key 两次 `gpt-5.6-luna` 同步请求 HTTP200，输入/输出 10/5 tokens。`billing-check.py` 按 test 用户/Key、完成时间 ±2秒、模型和用量唯一匹配日志，两次 quota 均 **12**。HTTP X-Request-Id 与内部日志 request_id 不同，未把空匹配误认为漏记账。
- `feature-check.py`：任务含 quota；新 inputs API 对管理员 PAT 返回403、匿名401，符合仅管理员控制台会话可见的设计。本次无可用浏览器管理员会话，未生产实测输入详情成功展示/客户页面；既有本机467项日志测试、三数据库输入只读/权限回归和 CI108项前端测试见历史记录。
- 四种插件历史制品列表读取通过；Cangyuan 图片和 maitoken-sdj 视频范围读取均 HTTP206（image/jpeg、video/mp4）；doubao/maitoken 两个旧视频为410 artifact_expired。未新增收费图片/视频、未主动测试退款或完整视频播放；审计窗口无新媒体任务，不能据此宣称新生成全流程实测。
- **00:10:50** 最终审计 healthy、RestartCount=0，切换后334行日志中 panic/fatal、插件失败和错误级别匹配均0。未做密码登录或 iOS 通知验收。受限证据 `/root/new-api-backups/release-20261212-53f8005/`。

上游跟踪：完整基线 `bd6bb53019fb7e21804b31ab7365c9b2097f4b6c`、固定 rc.52 比较 `04dfcbb7128982d78b63a2ecb15f6d20c7305f44`、14项回移/49项未集成均不变。新旧运行镜像差异 **30文件 +1,691/-97**，剔除台账为 **28文件 +1,366/-30**（含402行独立 optional 插件归档，不覆盖上传插件）；相对完整基线累计 **255文件 +25,237/-571**，相对固定rc.52 **728文件 +32,625/-88,061**。本次不新增业务代码；部署风险低，后续冲突集中任务路由/详情/翻译和媒体示例，累计完整上游合并难度仍中高。

## 管理员只读任务输入展示（2026-12-11，未部署）

用户明确拒绝新增数据库存储，并将输入详情限定为管理员。本次采用已有数据只读展示，替代上一节待确认的输入快照方案。业务提交 `53f800582fe55c5f16324e315a8998529fd916ce` 已推送；[镜像工作流 48757283721](https://github.com/spacex-3/new-api-zpika/actions/runs/48757283721) 记录时运行中，候选 `sha-53f8005` 未核实发布。ARM 未拉镜像、重启或写配置；只读核对仍运行 `sha-e60db5c`。

管理员打开详情后按需请求 `/api/task/:task_id/inputs`，后端复用管理员鉴权并限制控制台会话，普通用户及 PAT 均拒绝；只白名单投影现有 `properties.input`、`data.prompt` 和明确的参考素材字段，不返回 private_data、完整上游响应或将输出制品误认为参考素材。提示词可复制，URL 可复制/打开，点击预览后复用 TaskArtifactCard 展示图片/视频。媒体卡片仅增加可选下载 URL，旧制品签名链接行为保持。复用 Dialog、CopyButton、LoadingState、ErrorState；七种语言齐全。

生产只读抽查最近 3,000 条任务：properties.input 非空为 0，data.prompt 非空为 1；所查顶层字段与 metadata 未发现参考 URL，主要是生成结果地址。这不是全历史扫描。故多数现有任务会显示“未记录”；新任务也仍取决于上游已返回并被原流程保存的内容，本次**没有采集/保存新请求**。URL 可能过期，预览失败可重试，仍能复制原链接。数据库表/字段/JSON 写入格式、现有任务数据、定价、同步请求、插件、提交/轮询/退款及生产配置均不改。

验证：本机 `TEST_MYSQL_DSN=... TEST_POSTGRES_DSN=... GOWORK=off go test -count=1 -v ./controller -run 'TestRecordedTaskInputs|TestTaskInputsRejects|TestTaskRequestModelDatabaseMatrix'`，SQLite 3.50.4 / MySQL 8.0.46 / PostgreSQL 15.20 真实实例通过，包含查看前后整条任务相等、参数绑定、缺失/重复任务 ID、输出 URL 排除及超长输入。`go test -count=1 -p 2 ./controller ./middleware ./router`、管理员会话专项（含具 log:read 的 PAT 被拒）、CGO_ENABLED=0 根模块构建通过。Bun 1.4.4 类型检查、scoped oxlint/oxfmt、i18n:sync、生产构建及任务日志 26 文件/467 项测试通过。安全参考 ASVS 5.0.0 V8.2.1/8.2.2/8.2.3 与 OWASP Authorization/Authentication/Session Management Cheat Sheets，仅验证本次权限边界，不代表全站认证。

实际组件 Chromium 演示截图位于 `/root/new-api-backups/task-inputs-ui-20261211/`，使用模拟任务和既有测试图片，不含客户内容；验证图片真实加载、提示词和 URL 展示。视频控件/失败重试由组件测试覆盖，未完成真实视频播放验收。其他证据 `/root/new-api-backups/task-inputs-20261211/`。未发起新的收费生成。

本次业务/测试/翻译/CI 19 文件 +698/-23；相对完整基线累计 255 文件 +25,237/-571，相对固定 rc.52 累计 728 文件 +32,625/-88,061（按业务 SHA，不含本节台账）。完整基线 `bd6bb53019fb7e21804b31ab7365c9b2097f4b6c`、固定比较 `04dfcbb7128982d78b63a2ecb15f6d20c7305f44`、14 项回移/49 项未集成不变。本次同步风险低至中，冲突点为任务路由/PAT 映射、详情/媒体卡片与翻译；累计完整合并仍中高。以后部署按既定备份与固定镜像回滚流程，无本次数据迁移或数据库恢复要求。

## 任务最终扣费展示（2026-12-11，输入快照待确认，未部署）

业务提交 `7f7db91be674875086c20acec3042eeded8b0ac2` 已推送。管理员与客户任务列表、手机卡片和详情统一显示“最终扣费”；未完成显示“待结算”，终态读取任务当前保存的 quota，失败且尚有扣费的记录不会伪装成零。复用现有金额/币种格式及 Dialog，新增 TaskCharge 仅集中任务状态展示；七种语言已补齐。该金额不是新增账务对账结果，异常退款/补扣回写失败需结合使用日志核实。

`bun run test src/features/usage-logs`：25 文件 / 462 项通过；Bun 1.4.4 `bun check -b` 无类型错误；相关文件 oxlint/oxfmt、`bun run build` 通过。纯前端展示，无数据库、定价、调用协议、提交/轮询/退款或插件修改；未做线上收费生成或 ARM 切换。

[镜像工作流 48754861523](https://github.com/spacex-3/new-api-zpika/actions/runs/48754861523) 已触发，记录时 queued，候选 `sha-7f7db91` 尚未核实发布。ARM 状态仍以此前已验证记录为准，本次未重新查询或部署。

用户还要求 prompt、参考图和参考视频详情。现有任务未完整保存原始输入，历史不能补造；计划仅在现有 JSON 中扩展可选输入快照，白名单保存提示词/素材链接，详情按权限按需加载。依据本地数据库变更授权要求，已询问用户，尚未得到回复，**这部分未实现**。不以扣费列完成代表整个需求完成。

本次业务 13 文件 +145/-6；相对完整上游基线累计 252 文件 +24,509/-570，相对固定 rc.52 累计 725 文件 +31,897/-88,060（按业务 SHA，不含本节台账）。完整基线、固定比较 SHA、14 项回移/49 项待集成不变。本次冲突集中在任务列/详情/手机摘要和翻译，风险低；累计完整合并难度仍中高。

## ARM 发布记录：2026-12-10（历史部署）

北京时间 **18:27** 已将 `/root/newapi-vip` 应用服务 `new-api-vip` 从 `sha-36f77ff` 升至 **`ghcr.io/spacex-3/new-api-zpika:sha-e60db5c`**，业务 revision `e60db5cd56a9e298505edd41933d87168ee89eae`。[GitHub 工作流 48495466833](https://github.com/spacex-3/new-api-zpika/actions/runs/48495466833) 前端、后端兼容测试与镜像发布全部成功。索引 digest `sha256:091d83bb92bb9ae18aa5d59a756ac344e7ebd8b4de2fe1078b50fd5769e441be`，arm64 manifest `sha256:8ac67305e645364738f8395802420b3dee7662cb0c9bded3248b279ff4412aaf`。本节及 JSON 顶层 deployment/release 为当前状态，历史功能段落保留当时状态。

本次上线管理员任务日志“请求模型”列与完整名称筛选、手机模型完整换行，以及充值通知金额优先的默认模板；此前配置的线上 Bark 正文保留。数据库结构、价格、调用方式及任务执行代码没有改动。两镜像另含已发布的独立可选 seedance-select 源码及测试/台账，不会自行替换已上传插件。

前置与回滚：

- 核对 ARM/aarch64、Compose 项目、3009 端口、`/data`/日志挂载、`postgres-vip/new-api` 与 `redis-vip`。备份目录 `/root/newapi-vip/backups/release-20261210-e60db5c` 保存 Compose、数据库 custom archive、配置指纹与运行状态。数据库 **124,154,633 字节**、SHA-256 `eef3270297bcd19bf7c5d8b14ef9198e1c671f8f57f70db26b835542dab461b8`；`pg_restore --list` 通过。完整数据库备份在 ARM，本机保存 Compose/状态/验证证据，未宣称异机数据库副本。
- 当前旧镜像固定为 `ghcr.io/spacex-3/new-api-zpika:rollback-20261210-102350-36f77ff-arm64`，新 image 旁保留回滚注释；Compose 解析后只有应用 image 改变。只执行 `docker compose pull new-api-vip` 和 `docker compose up -d --no-build --no-deps --timeout 130 new-api-vip`，未构建、未重建数据库/Redis，未处理 orphan 容器提示。
- 首次切换检测到 1 条连接而延后；真正切换前未完成任务与活动连接均为 0。应用于 18:27:37 healthy、RestartCount=0。单实例切换不保证零停机。
- 回滚时激活 Compose 相邻旧镜像注释并注释新镜像，执行上述 `up -d --no-build --no-deps --timeout 130 new-api-vip`，再查健康/插件/普通请求。常规镜像回滚不恢复数据库，避免覆盖新交易。未清理旧镜像，等待用户确认。

验证结果与边界：

- `api-check.py before/after`：管理员身份、登录入口、日志/任务、价格和管理页面读取通过；**15 个启用插件/19 个记录、70 个渠道、36 条模型资料、79 项价格**。配置、渠道、模型资料、插件源码/版本/启用状态、数据库列结构指纹前后一致，其他运行容器 ID/镜像/启动时间不变。
- Cangyuan **1.1.5**（保留拆分及新增模型）、doubao 1.4.3、maitoken 1.1.5、maitoken-sdj 1.0.1、seedance-select 1.0.0 均保持；az/cangyuan-seedance/ter/zerofall 仍停用，运行时 rebuild success、plugin_errors 为空。
- `feature-check.py`：实际站点 Gemini Pro Image、Gemini Flash Image、gpt-image-2-4k 三个名称精确筛选通过，分页互不重复且总数一致；不存在模型返回空列表/0，Bark 配置回读保持金额→邮箱顺序。此验证不发送 Bark 通知。
- `text-smoke.py before/after`：既有 test Key 各一次 `gpt-5.6-luna` 同步请求 HTTP 200，prompt/completion tokens **10/5**；`billing-check.py` 匹配每次消费日志，quota 均 **12**。不修改 Key 配置。
- 四种插件历史制品列表读取成功；Cangyuan 历史图片 HTTP 200 image/jpeg。doubao、maitoken、maitoken-sdj 三个旧视频样本均为 **410 / artifact_expired**，不能算视频下载成功；seedance-select 未找到成功历史样本。未新增收费图片/视频或主动测试退款，不能宣称真实视频生成全流程通过。
- 18:29:44 最终容器 healthy、RestartCount=0；178 行切换后日志，panic/fatal/插件失败/错误级别匹配均 0。HTTP 410 来自上述旧媒体抽查。未做密码浏览器登录或实际 iOS 通知验收。受限证据 `/root/new-api-backups/release-20261210-e60db5c/`。

本次部署不新增业务代码，仅更新两份台账。新旧运行镜像差异 **29 文件 +1,638/-80**（含历史台账与独立可选插件）；其中本次功能补丁 **25 文件 +443/-17**。相对完整上游基线累计 **250 文件 +23,636/-564**，相对固定 rc.52 **724 文件 +31,049/-88,079**（均按业务 SHA，不含本次台账）。完整基线 `bd6bb53019fb7e21804b31ab7365c9b2097f4b6c`、固定比较 `04dfcbb7128982d78b63a2ecb15f6d20c7305f44`、14 项回移及 49 项待集成不变。本次风险低，潜在同步冲突为任务查询/列表、通知模板与翻译/CI；二开累计完整合并难度仍中高。

## 充值通知正文与管理员任务模型（2026-12-10）

业务提交 `e60db5cd56a9e298505edd41933d87168ee89eae` 已推送；[GitHub 镜像工作流 48495466833](https://github.com/spacex-3/new-api-zpika/actions/runs/48495466833) 已触发，记录时仍在运行，尚未确认镜像发布。候选标签 `ghcr.io/spacex-3/new-api-zpika:sha-e60db5c`。ARM 容器未更新，当前仍运行 `sha-36f77ff`；本次仅通过现有配置 API 更新线上 Bark 充值正文。

- Bark 充值标题保持原样。正文依次为本次充值 RMB、邮箱、本次增加余额、剩余余额、累计充值 RMB、全站今日累计充值；正文移除重复姓名和 ID。三种后端语言默认模板及前端默认预览同步修改。线上 `BarkNotifications` 原先无记录，先备份再写入充值正文；默认启用状态、空标题回退及渠道异常模板保持原值，API 与 PostgreSQL 回读一致。未主动发送通知，实际 iOS 折叠呈现待下次真实充值确认。受限备份 `/root/new-api-backups/task-model-bark-20261210/`。
- 管理员任务列表/手机卡片增加“请求模型”，读取提交时保存的 `properties.origin_model_name`，不以渠道内部映射名代替客户模型。支持完整名称精确、区分大小写筛选，列表与计数共用条件，兼容分页、日期/渠道组合；输入首尾空格忽略。历史缺失值显示 `-`。长模型名完整换行、保留复制。个人任务列表及绘图日志行为不变。
- 无数据库表/索引/迁移、定价、路由、插件、提交/轮询/结算/退款改动。查询仍不加载任务原始 data，不投影制品。JSON 条件会在选定时间范围内检查任务属性，未新增索引；大范围全历史查询仍有扫描开销。上线前需另行授权 ARM 容器升级。

验证（本机执行，不在 ARM 编译）：

- `GOWORK=off go test -count=1 -v ./controller -run 'TestTask(RequestModelDatabaseMatrix|LogDTO)'`：SQLite **3.50.4**、MySQL **8.0.46**、PostgreSQL **15.20** 真实实例通过，覆盖客户名与内部别名区分、大小写、特殊字符/参数绑定、分页/总数、组合条件、空/NULL 属性及个人列表兼容。
- `go test -count=1 ./service -run 'TestLoadAndRenderRechargeNotice|TestBarkRecharge'`：通知首行、身份字段及充值统计回归通过，使用同一三库环境。
- `go test -count=1 -p 2 ./model ./service ./controller ./setting ./relay ./relay/channel/task/jsplugin` 与 `CGO_ENABLED=0 GOWORK=off go build -buildvcs=false -o /tmp/new-api .` 通过。
- Bun **1.4.4** `bun check -b`、相关文件 oxlint/oxfmt、`bun run build` 通过。`bun run test src/features/usage-logs src/features/system-settings/notifications/__tests__/bark-settings.test.tsx` **464 项通过**；最后模型换行修改后聚焦 `task-model.test.tsx` **6 项通过**。新增筛选文案七种语言完整，经 `bun run i18n:sync` 同步。
- Chromium 中文桌面 1365px/手机 390px 验证客户模型显示、精确筛选请求、手机抽屉、完整换行，无页面异常/整页横向溢出；全为本机 API 夹具，无真实生成请求。未实测生产新模型筛选、收费生图/视频或退款。

差异按业务提交计，不含台账：本次 **25 文件 +443/-17**；相对完整基线累计 **250 文件 +23,636/-564**，相对固定上游 rc.52 累计 **724 文件 +31,049/-88,079**。本次低风险，潜在同步冲突为 `model/task.go`、`controller/task.go`、任务列表/筛选、通知翻译及 CI；累计上游合并难度仍中高。完整基线仍为 `bd6bb53019fb7e21804b31ab7365c9b2097f4b6c`，固定比较 `04dfcbb7128982d78b63a2ecb15f6d20c7305f44`（rc.52），14 项回移/49 项未集成不变，未推进完整基线。线上插件及覆盖状态沿用既有记录。

回滚：Bark 可把充值正文清空恢复当前运行镜像默认模板，其余字段保持；未来镜像回滚不需要数据库恢复。本次未切换容器，未清理 ARM 镜像。

## 升级后带参考图实测（2026-12-08）

本节补充下方 07:05 发布验收中“未新提交收费图片/视频”的验证边界。用户明确授权使用 test 的 Key；现有图片 Key #522 和视频 Key #521 各提交一次，未改分组、未指定渠道、未重发。

- Gemini 3 Pro Image：带西瓜角色参考图，1 张 1K；Cangyuan 1.1.4 / 渠道 117，后台 393 秒 SUCCESS，1024×1024 JPEG 下载 HTTP 200，目视确认角色及姿势保留、背景换成海滩。**同步 POST 在 128.58 秒收到 524，随后通过原任务 GET 查询取回成品；生成成功不代表同步公网响应通过。** 应用日志对应 POST 记录 200/约 125 秒，未据此断言是本次升级引入，未调整代理或容器配置。
- Seedance 2.0 Mini：带同一参考图，5 秒、480p；自动路由至 maitoken-sdj 1.0.1 / 渠道 157，提交 HTTP 200，244 秒 SUCCESS，成片下载 HTTP 200。本机解码全部 121 帧，视频轨 5.0167 秒、容器总时长 5.089 秒，**实际画面 864×496**，并非精确 854×480。抽帧确认角色挥手、眨眼和镜头推进，未裁切或转码。
- 每项仅一条消费记录且 task_id 精确匹配；图片净扣 525,000 quota（账户余额 $1.05），视频 3,987,377 quota（账户余额 $7.974754），合计账户余额 $9.024754。这是账户余额单位，不是本次现金支付金额。视频日志记录 output_seconds=5、resolution=480p、tokens=48037.5；参考图不等于参考视频计费档。
- options、插件、模型资料、渠道及 test Key 配置指纹均不变；容器 healthy、RestartCount=0。未主动测试失败退款，未覆盖其他模型/渠道。生图同步超时与视频实际像素差异作为未消除的验收发现保留，不能宣称全路径无异常。受限证据及成品：`/root/new-api-backups/media-smoke-20261208/`。

仅补充两份台账，无业务代码、镜像、上游基线、14 项回移或 49 项待集成清单变化。

## ARM 发布记录：2026-12-08（历史运行版本）

北京时间 07:05 已将 `/root/newapi-vip` 的应用服务 `new-api-vip` 从 `sha-3f9f5c3` 升至 **`ghcr.io/spacex-3/new-api-zpika:sha-36f77ff`**，业务 revision `36f77ff842acef7d74c47169554c02d7093a7116`。使用 [GitHub 成功构建 47735599845](https://github.com/spacex-3/new-api-zpika/actions/runs/47735599845) 的 arm64 镜像；未在 ARM 构建。索引 digest `sha256:ec076ffd401a9ade93f69b64a09e620b8f9c2bdf1d668899e50d724df226084f`，arm64 manifest `sha256:83dc90d6f4185d3b22e801c6335031205d8e01d1b87d3d46118c32abbb6718fd`。本节与 JSON 顶层 release/deployment 是当前状态；下方各功能段落的“未部署/构建中”保留为当时记录。后续纯台账提交与运行镜像业务 SHA 不同，不需重建镜像。

已上线的主要变化：第二批 9 项 GPT/Gemini/Claude 兼容、用量及私有分组可见性修复，Bark 模板与日统计、管理员错误详情、用户批量分组/邮件功能及媒体 API 示例。独立通知中心仍为独立项目，此次未部署它。没有执行群发邮件、批量改用户分组或主动触发通知来验收。

前置工作与回滚：

- 已核对目标 Compose、应用容器、3009 端口、数据/日志挂载、`postgres-vip` 的 `new-api` 数据库及 `redis-vip`。其他运行容器 ID、镜像和启动时间前后相同。Compose 解析结果只有应用 image 变化。
- ARM 受限备份目录 `/root/newapi-vip/backups/release-20261208-36f77ff` 包含原 Compose、运行配置及 PostgreSQL custom archive；数据库备份 120,668,634 字节，SHA-256 `9a10bccdec9213925aaa163f5717a78ee58c0f5c0af2f3119b16f09b60d496e9`，`pg_restore --list` 通过。异机传输因速度慢取消，只有 ARM 上完整备份，本机 partial 不算备份。
- 原运行镜像已固定为本地 `ghcr.io/spacex-3/new-api-zpika:rollback-20261207-230243-3f9f5c3-arm64`，Compose 新 image 旁保留带说明的回滚注释；时间戳为 UTC。只执行 `docker compose pull new-api-vip` 和 `docker compose up -d --no-build --no-deps --timeout 130 new-api-vip`，未重建数据库/Redis，未处理 Compose 提示的 orphan 容器。
- 切换前未完成任务 0、活动连接 0；排除的 5 条 keep-alive 连接收发队列为空且超过 120 秒无数据。单实例切换不能据此承诺零停机。回滚时在 `/root/newapi-vip/docker-compose.yml` 切换相邻固定旧镜像注释，再在该目录执行上述 `up -d --no-build --no-deps --timeout 130 new-api-vip`，随后检查健康、插件和普通请求。常规镜像回滚无需还原数据库，避免覆盖新交易。

实际验证及边界：

- 07:10 的 `docker inspect` 为 healthy、RestartCount=0；`docker logs --since <cutover_started_at> new-api-vip` 检查 299 行，panic/fatal/插件失败/错误级别匹配均为 0。证据保存在受限目录，未把原始业务日志写入仓库。
- `api-check.py before/after` 核对管理员身份、登录入口、69 个渠道、36 条模型资料、78 项价格、日志及任务接口通过；价格、用户、Bark 页面 HTTP 200。没有进行密码浏览器登录或所有新页面交互测试。
- 数据库 options、插件版本/源码哈希/启用状态、模型资料、渠道配置（排除正常消费/测试计数）及列结构指纹前后一致。14 个启用插件注册正常、无 plugin_errors；继续使用 Cangyuan 1.1.4、doubao 1.4.3、maitoken 1.1.5、maitoken-sdj 1.0.1，az/cangyuan-seedance/ter/zerofall 继续停用。22 个 GPT 图片模型保留“图片”、OpenAI、sync_official=0。
- `text-smoke.py before/after` 使用已有测试用户令牌，各发一次 `gpt-5.6-luna` 普通同步请求，均 HTTP 200；每次 prompt/completion tokens=10/5，消费日志 quota=12，升级前后相同。没有变更测试令牌配置。
- 四个常用插件的历史任务/制品列表读取成功，样本记录前后一致。`media-check.py` 检查近期 Cangyuan 图片 200 image/jpeg、SDJ 视频 200 video/mp4；两个旧 doubao/maitoken 视频样本返回 410，进一步 GET 确认为 `artifact_expired`，不计入媒体验证成功数。此次没有新提交收费生图/视频，也未主动制造失败/退款；提交/轮询/结算/退款兼容依据既有 CI 和升级前宿主回放，不能宣称已全流程生产实测。
- **预期可见性变化**：上游私有分组修复会从模型广场过滤当前查看者不可用的分组标签。本次管理员视角的 Grok 模型少显示 `grok-free`，部分 GPT 图片模型少显示 `gpt-image-2-1.5k`；这些分组及其价格、渠道和路由配置仍原样保留。按 usable_group 过滤并排除不稳定 pricing_version 后，其余价格字段比较通过。

本次没有新增业务代码，只更新两份台账；本机核验、GitHub 已发布镜像和 ARM 实际部署分别记录。部署业务差异相对旧 ARM 为 120 文件 +12,613/-240（含文档/测试/独立通知中心），相对完整基线累计 242 文件 +22,070/-556，相对固定上游 `04dfcbb71` 为 716 文件 +29,483/-88,071。完整基线仍为 `bd6bb53019fb7e21804b31ab7365c9b2097f4b6c`，固定比较 `v1.0.0-rc.52` / `04dfcbb7128982d78b63a2ecb15f6d20c7305f44`，已回移 14 项、待集成 49 项（祖先差距 63 项）；未宣称追平新的上游 HEAD。后续完整合并仍中高难度，主要冲突在任务/插件运行时、计费、公共路由和二开前端。没有清理旧镜像，等待用户确认正常后再按保留规则处理。

## ARM 与最新二开兼容性复核（2026-12-07，只读，未部署）

本节保留升级前只读检查结果，当前部署见上一节。检查当时 ARM 为 `sha-3f9f5c3`（revision `3f9f5c3090c8ca6977d2452c2c87d5061d539aa1`），healthy、RestartCount=0；最新已构建业务版本为 `36f77ff842acef7d74c47169554c02d7093a7116`，仓库 HEAD `fff2ffb47` 仅比它多台账。已确认 [47735599845](https://github.com/spacex-3/new-api-zpika/actions/runs/47735599845) 的后端回归、前端回归与镜像发布均成功；`docker buildx imagetools inspect ghcr.io/spacex-3/new-api-zpika:sha-36f77ff` 确认 amd64/arm64，索引 digest `sha256:ec076ffd401a9ade93f69b64a09e620b8f9c2bdf1d668899e50d724df226084f`。

结论：未发现必须由用户手工迁移的配置或数据库兼容阻碍，可以计划保留现有设置的升级；不能承诺单容器切换时零中断。生产仅做 GET、Docker inspect、Compose config 及只读任务聚合查询，未拉取镜像、重启、改配置、改插件或提交收费任务。

- 两镜像间主要变化：9 个上游文本/用量/私有分组修复、Bark 模板与日统计、管理员错误详情、用户批量分组/邮件任务、媒体调用示例。独立通知中心有独立镜像，不随主镜像自动部署；SDJ 源码位于 optional，线上启用状态来自已存插件。
- 核对 task host、controller/task_plugin.go、model/task_plugin.go、数据库迁移/结构、OpenAI 图片转发、任务计费/退款、模型资料与定价主体、R2 worker、go.mod/go.sum、Dockerfile 均无差异。Gemini 音频兜底用量及文本转换属于本次有意变更，不能说所有协议字节完全一致。
- 已安全下载并核验 18 个当前插件详情源码哈希。在本机用最新宿主实际重建 registry：14 个启用插件、4 个启用覆盖、4 个停用 key，所有启用版本、对外元数据与模型注册保留，无路由冲突。编译脚本先将元数据归一化为 API JSON，避免 Go 内部字段/空切片表示差异被误判。命令：`GOWORK=off go run -p 2 /root/new-api-backups/upgrade-review-20261207/validate-plugins.go /root/new-api-backups/upgrade-review-20261207`，通过。此验证不等于真实上游生成全流程。
- 继续使用 Cangyuan 1.1.4（拆分后的线上包）、doubao 1.4.3、maitoken 1.1.5、maitoken-sdj 1.0.1；az / cangyuan-seedance / ter / zerofall 保持停用。镜像内置 Cangyuan 不覆盖数据库已激活版本。当前 SDJ 渠道 157 已启用，Cangyuan Seedance 渠道 120/121 仍停用；不能按早期禁用模板记录推断当前状态。
- 22 个 GPT 图片模型仍保留“图片”、OpenAI、sync_official=0。没有写入价格、分组、渠道映射或模型资料。新群发目录自动创建于已挂载的 `/data/user-mail`，当前目录不存在，无旧邮件任务待自动续发；不操作后台群发/分组按钮就不会自动发群邮件或改用户分组。
- 检查时 SQL 聚合确认未完成任务为 0；近 24 小时记录 Cangyuan SUCCESS 334 项、SDJ SUCCESS 1 项。这不是对当前文本连接数的证明，也不保证切换时仍为零。
- 最新业务提交的 CI 日志确认三数据库矩阵、relaykit 独立构建/全包测试、17 个根模块包、AZ/R2 与相关前端测试通过。未在新镜像生产环境验证文本、生图、视频、退款或制品下载，不能承诺全业务零风险。

实际升级仍须临切换核对任务/长连接与插件哈希，先备份数据库、Compose 并固定旧镜像回滚标签；只拉取已构建固定镜像，应用服务用 `docker compose up -d --no-build --no-deps --timeout 130 new-api-vip`。当前 Compose 没有显式 stop_grace_period，而应用退出等待默认 120 秒；不得使用默认短等待强杀长请求。单实例停止到新实例就绪期间新连接可能失败，超过等待时间的长文本流/同步生图也可能中断，应先选择无长任务窗口。上线必须同时核验插件运行时就绪（不能仅看 HTTP healthy）、登录/渠道/文本/任务/计费日志/媒体；失败立即切回固定旧镜像。用户无需手工重配，备份及业务抽查由执行升级的人完成。

差异固定到 `36f77ff84`：相对 ARM 120 文件 +12,613/-240（含文档、测试、独立通知中心）；相对完整基线累计 242 文件 +22,070/-556；相对固定上游 `04dfcbb71` 为 716 文件 +29,483/-88,071。本次评估无业务代码变更，完整基线、14 项回移、49 项待集成均不变。发布升级风险评估低至中，切换窗口风险需单独控制；完整上游合并仍中高难度。受限本地证据保存在 `/root/new-api-backups/upgrade-review-20261207/`。本次只读评估及本地台账更新，不自动提交或推送，保留任务开始前已有的台账未提交改动。

## 模型广场媒体调用示例（2026-12-07，未部署）

业务提交 `36f77ff842acef7d74c47169554c02d7093a7116`，基于当时最新自有主分支 `00a7cec1e`。仅修改模型广场示例：两个 Gemini preview 生图模型提供异步/同步/参考图 JSON，四个当前 Seedance 2.x 模型与 MiniMax-H3 提供文生视频/参考图提交和独立 GET 查询，覆盖 cURL/Python/TypeScript/JavaScript。按已核对的公开模型名选择模板，不按任务计费或供应商名字推断协议；保留当前公开模型名及本站地址。其他模型沿用原模板。复用既有 CodeBlock、复制按钮和 Tabs，新增 10 个文案键并完成七语翻译；未修改模型元数据、插件、请求处理、价格、路由或数据库。

Seedance `/v1/videos` 示例采用画布已有的顶层 prompt/duration 与 metadata.resolution/ratio/content 格式；本地对线上 doubao 1.4.3、maitoken 1.1.5 源码及 SDJ 1.0.1 验证解码后构建的请求保留提示词、参考图、时长和分辨率。Gemini 参数与既有成功参考图测试一致，MiniMax 参考画布接入文档。图片通过 `/v1/images/generations/TASK_ID` 或 edits 查询，视频通过 `/v1/videos/TASK_ID` 查询；说明 completed/failed 终态及结果/错误字段，不自动重复 POST。模板仅展示，不会在浏览模型时发起生成。

本机 x86_64、Bun 1.4.4 验证：先运行新测试复现 8 个失败；修复后 `bun run test src/features/pricing/__tests__` 186 项通过，最终 Python 排版调整后聚焦 `api-examples.test.tsx` 14 项通过；`bun check -b`、三个相关 TS/TSX 的 scoped oxlint/oxfmt、`bun run build` 全通过。120 份生成代码在本机模拟 HTTP 接口执行，通过四种语言的认证、方法和请求体检查；32 组插件解码/转发检查通过。Chromium 中文桌面 1365px/手机 390px 验证模式切换、语言切换和视频示例，无页面错误或整页横向溢出；浏览器及示例执行均无真实生成请求。未新增收费任务或验证真实上游生成、退款与制品可用性。

业务差异 11 文件 +525/-25（其中两个实现文件 +292/-24，其他为测试、翻译、CI）；相对完整上游基线累计 242 文件 +22070/-556。此次合并风险低，未来冲突集中于 API 示例页面、locale 和 CI；二开累计合并难度仍为中高。完整基线、比较 SHA、回移映射与未集成清单未推进。

代码已推送；[GitHub 镜像工作流 47735599845](https://github.com/spacex-3/new-api-zpika/actions/runs/47735599845) 记录时执行中，未验证发布镜像。ARM 未部署，运行镜像与前一节插件热更新状态不变。回滚本补丁仅需恢复旧前端/镜像，无数据库或配置恢复；任何生产切换仍须另按项目部署规则授权和备份。验证记录位于本机 `/root/media-api-examples-20261207/`。

## 插件展示清理（2026-12-07，已热更新）

10:04–10:06（北京时间）基于精确线上源码，仅修改名称/版本：`cangyuan` 1.1.3 → 1.1.4，显示“渠道 1”，SHA-256 `c9338923f42344286d3d77e63bb5f4e6d1e34efc691a8ef4744f48e40e976593`；`maitoken-sdj` 1.0.0 → 1.0.1，显示“渠道 4”，SHA-256 `dc504027a0a53d8c37be04d93cf5a6ccfef1702c0edd9fe5408212e6911dad23`。本记录更新此前插件版本记录；仓库仅同步 SDJ 元数据，不用内置 Cangyuan 覆盖线上拆分包。确认无启用绑定及在途任务后，通过普通状态 API 停用 az/ter/zerofall，没有强制停用或级联修改渠道。

`node /root/plugin-display-20261207/validate.mjs`、SDJ 的 Node 语法检查、两个插件的线上 `buildQueryRequest` dry-run 通过；除名称/版本外源码及元数据完全一致。`verify.py` 核对运行时 generation 29 重建成功、无插件错误，全部配置价格和渠道指纹不变。Gemini 两个生图模型已无多服务方标签；Seedance 2.5 显示渠道 2/3/4。热更新后观察到客户生图任务 4905 使用渠道 1 / 1.1.4 完成 SUCCESS；未追加收费生成、主动失败/退款或全模型媒体验证。

管理员插件详情列不对普通用户开放，但普通用户任务 DTO 的 platform、公开定价变体的 plugin_key 仍带内部标识；此次不等于彻底匿名，未改宿主/UI。历史管理日志保留旧快照，管理端渠道名称未修改。停用插件的旧制品访问未完整验证，可能依赖恢复插件；数据未删除。

仅插件热更新，无镜像构建/重启/数据库结构变化；运行镜像保持 `sha-3f9f5c3`。回滚激活 Cangyuan 1.1.3、SDJ 1.0.0，必要时恢复三个插件启用状态，渠道停用状态保持不动。备份及证据位于本机受限目录 `/root/plugin-display-20261207/`。仓库业务差异 1 文件 +2/-2；两个线上包分别 +2/-2。此次合并风险低，潜在冲突为独立 SDJ 元数据与台账；二开累计合并难度仍为中高，完整基线、比较 SHA、回移和未集成清单不变。提交使用 `[skip ci]`，不触发主镜像构建。

## 用户批量分组与邮件通知（2026-12-05，未部署）

业务提交 `601cacd441c7c3ee11dc732697a84da30ffb5171`，基于最新自有二开 `9bc22a365`，没有合并上游。用户页面支持跨页按稳定用户 ID 多选，批量分配已有分组（每批最多 100 人），返回逐人更新/未修改/失败结果。后端在行锁内检查目标角色，只修改分组和既有认证版本，沿用会话撤销、缓存发布及审计；普通管理员不能修改同级/更高角色。分组变化会使目标用户重新登录。新增路由仅允许管理员控制台会话，拒绝 PAT；写接口使用既有来源校验与限流。

邮件入口支持单人、已选用户、全部筛选结果、全部未删除用户。标题/纯文本正文在预览时与收件人快照一起保存，15 分钟内确认；空/非法/重复邮箱跳过。测试邮件只发给当前管理员已绑定邮箱，后台逐人投递，支持取消待发送和重试明确失败。复用站点 SMTP/Resend 配置，新增独立 20 秒有界发送路径，未改原验证码或找回密码发送逻辑。发送前复核创建者仍有管理员资格、收件用户仍存在且邮箱未变；已接受表示服务商接受，不等于确认进收件箱。网络不确定或崩溃中的发送标记为 uncertain，不自动重发。临时拒绝每轮最多 3 次，含手动重试最多 9 次。取消不能撤回在途或已发邮件。

任务和进度独立保存在 `USER_MAIL_DIR`（默认工作目录的 `user-mail`，官方镜像为 `/data/user-mail`），目录/文件使用 0700/0600 权限，单实例文件锁；清单原子写入，进度追加日志并同步文件/目录。主库、日志库无新增表、索引或迁移。普通请求不执行群发读取；有任务时查询收件人/管理员状态并发送，默认单并发每 2 秒最多尝试一封，可用 `USER_MAIL_INTERVAL_SECONDS` 设置 1–60 秒。最多保留 20 项任务，每项最多 10,000 个收件用户；旧任务由创建管理员在页面删除。仅适合单主实例，不作为多实例分布式队列；共享邮件服务商额度，有非零读取及磁盘写入成本。历史仅创建者可见，每项最多展示 100 条收件异常。

本机验证（Go 1.26.11、Bun 1.4.4）：

- `TEST_MANAGE_USER_DIALECT=<sqlite|mysql|postgres> GOWORK=off go test -count=1 -v ./controller -run '^TestBatchUserGroupAndMailAudience$'`：真实 SQLite 3.50.4 / MySQL 8.0.46 / PostgreSQL 15.20 均通过，含分组字段保留、角色约束、会话撤销、重复操作及收件筛选。
- `GOWORK=off go test -count=1 -p 2 ./common ./controller ./service ./model ./middleware ./router` 全部通过；随后新增的邮件/PAT 边界测试与最终持久化修订分别执行 `go test -race -count=1 ./common ./service ./middleware -run 'TestNoticeEmail|TestUserMail|TestUserBulkRoutesRequireAdministratorSession'` 和 `go test -race -count=1 ./service -run '^TestUserMail'` 通过。
- `bun run test src/features/users/components/__tests__`：21 项通过；`bun check -b`、12 个相关 TS/TSX scoped oxlint/oxfmt、`bun run build` 通过；7 种语言新增 52 个文案键。Chromium 桌面 1365px / 手机 390px 验证分组设置、邮件预览及确认，无横向溢出；API 全部为本机夹具，没有向真实收件人发信。
- `CGO_ENABLED=0 GOWORK=off go build -buildvcs=false -p 2 -ldflags='-s -w'` 本机 linux/amd64、linux/arm64 均通过。未在 ARM 编译、部署或做业务写入。

安全依据：OWASP ASVS 5.0.0 的 8.2.1、8.2.2、8.2.3、8.3.1，以及 Authentication / Session Management / Authorization Cheat Sheets。覆盖服务端管理员会话限制、目标角色限制、只改分组、旧会话撤销、自己的邮件任务访问、地址变更跳过、HTML 转义、独立收件人、持久化失败停止及不确定投递不重试；不是全站 ASVS 认证。

差异固定到业务提交，不含本次台账：35 文件 +2,488/-17；相对固定 `origin/main` `04dfcbb71` 累计 712 文件 +28,045/-88,047；相对完整上游基线 `bd6bb5301` 累计 238 文件 +20,632/-532。业务主体为独立新增模块；共享核心只增加启动接入、四条管理路由/PAT 登记及可选表格计数参数。此次风险中等，后续潜在冲突在用户页面、路由、邮件配置边界、翻译及 CI；二开累计合并难度仍为中高。完整基线、回移映射及未集成清单不变。

已推送；[镜像工作流 47496632788](https://github.com/spacex-3/new-api-zpika/actions/runs/47496632788) 已启动，记录时仍在执行，尚未核验发布清单。ARM 未部署，运行镜像和线上插件覆盖保持此前记录。本补丁回滚不需要数据库恢复；已分配的用户分组属于正常业务数据，回滚镜像不会自动还原分组。回滚前若不希望未来重新启用时继续群发，应先取消待发送任务；独立目录保留发送记录。


## MAI Seedance 预扣策略热更新（2026-12-04，已部署）

业务提交 `3fbb861380ec28cbbef2dc65f09c72bc3cab45dd` 将 `maitoken` 从 `1.1.4` 升至 `1.1.5`。提交阶段的 `tokens` 只按请求输出时长和分辨率估算，参考视频不再按模型最大时长叠加预扣；参考视频仍将 `video_input` 设为 `video`，用于匹配有视频输入的价格档。提交事实的 `reference_seconds` 固定为 0。完成阶段保持原逻辑，仍优先采用 MAI 返回的 `billing.billing_tokens`，并接受其真实输出/参考时长和分辨率覆盖提交事实。

本机 `go test ./plugins -run 'TestMAIToken' -count=1` 与 `go test ./plugins -count=1` 均通过，覆盖普通 Ark 参考视频、`video_edit` 请求时长、自动最长时长及完成时真实用量覆盖。元数据描述没有改动，现有中英文短语、单位和价格输入语义继续符合插件 API v1。

生产通过任务插件管理 API 热更新，源码哈希为 `959dfd1d1645f340f8906a50beaa8dd1fcad7328746d9379bed422b171e4041f`；激活后运行时重建成功、无插件错误和定价问题。生产 dry-run 验证 720p、4 秒、带参考视频返回 `tokens=86400`、`output_seconds=4`、`reference_seconds=0`、`video_input=video`。未提交真实收费任务，未主动制造失败/退款；当真实费用高于预扣时会在完成阶段补扣，余额不足导致补扣失败的既有风险与 zexitongxue 策略相同。

本次没有构建镜像、访问 ARM、重启容器、修改数据库结构、渠道、价格表达式或其他插件。回滚只需在插件管理中重新激活 `maitoken` `1.1.4`，无需切换镜像或恢复数据库。业务提交 2 文件 +19/-16；相对固定 `origin/main` `04dfcbb71` 累计 690 文件 +25,503/-88,039，相对完整上游基线 `bd6bb5301` 累计 216 文件 +18,083/-517。新增差异局限于 MAI 插件与既有测试，未来冲突风险低；二开累计合并难度仍为中高。

## 管理员错误日志详情（2026-12-03，未部署）

业务提交 `accfcf5cbb17889dea48a1cf20f6d5d5cc554c22`，基于 `88f14de35`。只在管理员 `type=5` 错误详情展示上游错误、下游映射文案、HTTP 状态、错误码及类型；无不同客户文案时显示“无修改”，存在转换元数据但缺失客户文案的历史记录显示“未记录”。这些是单次尝试的日志映射，不保证实际下发；重试成功可使客户最终收到正常响应。上游内容指已保存的错误文案，不是未留存的完整 HTTP 原始响应。

复用管理员日志 API 已有的 `admin_info.upstream_error`、`admin_info.user_content` 和公开错误字段。客户视图及服务端权限投影保持原状；已识别的上游额度错误对客户继续展示服务暂不可用，非标准错误措辞不保证命中识别。无后端、数据库、迁移、计费、请求转发或依赖变更；没有新增查询。复用现有 `DetailSection`、`DetailRow` 和 `CopyButton`，独立组件只组合错误业务字段。

本机实际验证均通过（Bun 1.4.4 / Go 1.26.11）：

- `bun run test src/features/usage-logs/components/__tests__/reject-reason.test.tsx src/features/usage-logs/components/__tests__/detail-preview.test.tsx`：39 项，含管理员/客户分离、403→503 映射、无修改、历史缺失及非错误日志不变。
- `bun check -b`、4 个相关 TS/TSX 文件的 scoped `oxlint` / `oxfmt --check`、`bun run build` 通过；7 种语言新键已执行 `bun run i18n:sync`。
- `GOWORK=off go test -count=1 ./model ./service -run '^(TestUserLogContentIsRoleSeparated|TestIsUpstreamQuotaError|TestPublicUpstreamQuotaErrorPreservesInternalError|TestProcessChannelErrorIgnoresLocalQuotaError)$'` 通过。

差异固定到业务提交（不含随后本次台账）：本次 12 文件 +261/-10，其中业务 3 文件 +113/-1；相对固定 `origin/main` `04dfcbb71` 累计 690 文件 +25,432/-88,039；相对完整上游基线 `bd6bb5301` 累计 216 文件 +18,012/-517。完整基线、14 项回移映射和 49 项未集成清单不变。此次改动风险低，未来冲突集中于日志详情、字段类型、翻译及 CI；二开累计合并难度仍为中高。

代码已推送；[GitHub 镜像工作流 47078862530](https://github.com/spacex-3/new-api-zpika/actions/runs/47078862530) 已触发，台账记录时仍在执行，尚未验证新镜像。ARM 未访问、未部署；当前生产镜像和插件覆盖状态不因本次提交改变。本补丁升级/回滚无需数据库处理。历史部署记录见下文及 JSON `deployment`，不将仓库 HEAD 作为运行版本。

## 独立只读通知中心（2026-12-03，未部署）

本批基于自有仓库 `9677f1287`，不合并上游；完整基线及固定比较仍为下文记录。新增 `extensions/notification-center/` 独立 Go 模块、独立 React 构建入口及独立镜像工作流。**没有修改 new-api 的启动、路由、请求、充值、计费、模型、迁移或配置保存逻辑**；原有 Bark 通知继续独立运行，不自动关闭、不迁移、不写入 `options`。前端复用现有字段、按钮、确认弹窗、空/错误/加载状态；单独的请求客户端和登录会话用于避免调用宿主 API、刷新宿主登录或写入宿主配置。

配置页支持 14 类观察事件：充值到账、管理员余额调整、渠道滚动错误阈值、渠道自动禁用/恢复、用户新增及状态/角色/删除、兑换码使用、订阅购买/延长/到期、渠道管理审计、设置修改审计、指定用户低余额。支持收件人选择、开关、实体 ID、最多 8 个 AND 条件、冷却、错误窗口、阈值、白名单字段模板、示例预览、发送记录和失败重试。新增规则默认关闭，首次启用建立基线，不重发历史；全部规则关闭时不读取业务表。新增事件来源仍需开发；已有事件的条件和模板不再需要编译。

只读与性能边界：

- 源库使用 `database/sql` 的只读事务；PostgreSQL 同时设置连接默认只读、2 秒语句超时、100 毫秒锁等待；MySQL 设置 SELECT 执行时间提示及上下文超时；SQLite 使用 `mode=ro`、`query_only`。固定 SELECT 白名单，不提供用户 SQL、脚本、触发器、CDC 配置或写入端点。生产必须使用独立 SELECT-only 用户；SQLite 必须只读挂载整个源目录（含 WAL/SHM），不可对活跃库使用 `immutable=1`，无法只读打开时改用只读副本，不能改为可写挂载。
- 每个源连接池最多 1 个连接；主库和日志库可独立指定 SQLite/MySQL/PostgreSQL。**ClickHouse 日志库暂不支持**。默认每 30 秒读取（可设 15–300 秒）；按已启用事件读取相应来源，每来源一轮限 2 秒，日志/订单每批 200 条，轮询存在延迟，不是即时数据库订阅。
- 订单会轮转复查待支付订单，处理较早订单的支付回调；末尾 200 个 ID 重叠读取容忍部分延迟提交，不保证任意久的乱序提交或已删除日志都能捕获。状态快照最多 10,000 行，超过上限暂停该来源，不根据残缺快照推断删除；指定余额最多 100 个不同用户。短暂且无审计留存的中间状态可能漏检。低余额只通知观察到的向下穿越；首次已低于阈值时先建基线。
- 错误统计来自已落库错误日志，成功请求不清零；默认新规则为 60 秒内达到 11 次。未写错误日志的故障无法从数据库推断。订阅续期表示既有记录到期时间延长；新增订阅实例归购买。渠道自动恢复表示观察到自动禁用状态转为启用，无法可靠推断是谁执行了恢复。
- RMB 采用已保存的 Epay/管理员订单金额，保留折扣与管理员倍率；不重新计算历史充值，不把其他币种误当 RMB。余额是读取时余额，不保证付款瞬间余额；单位沿用当前代码的 `500000 quota = 1 USD`。统计今日按发送处理日的北京时间；全站日汇总在轮询间隔内复用，客户累计按用户查询。历史聚合仍可能扫描订单表，有非零读取开销，超时显示 `-` 并保留其他通知内容；不新增索引。不得宣称对数据库零性能影响。
- 规则、游标、快照、队列和历史只写独立 `/data/notification-state.json`，原子替换、0600 权限、单实例文件锁；事件积压最多 10,000 条、待发最多约 500 条、终态历史最多 500 条、状态文件上限 32 MiB。失败自动重试最多 3 次；网络响应丢失或发送后崩溃可能重复通知，非 exactly-once。编辑/禁用/删除规则会取消旧的待发送内容；已经在途的发送不能撤回。

独立运行配置（此处仅示例，未连接生产）：`extensions/notification-center/compose.example.yml` 绑定本机 8089，独立数据卷，根文件系统只读、非 root、0.5 CPU/256 MiB 限额；使用独立 HTTPS 域名反代，不复用 new-api 管理会话。必要环境变量：

| 变量 | 含义 |
| --- | --- |
| `NOTIFY_IMAGE_TAG` | 固定已发布 `sha-...` 标签 |
| `NOTIFY_ADMIN_TOKEN` | 独立随机管理员令牌（建议 `openssl rand -hex 32`，32–256 字符），不使用站点管理员令牌 |
| `NOTIFY_PUBLIC_URL` | 独立 HTTPS origin，无路径；仅 localhost 允许 HTTP |
| `NOTIFY_SOURCE_DIALECT` / `NOTIFY_SOURCE_DSN` | `postgres` / `mysql` / `sqlite`；前两者为 SELECT-only DSN，SQLite 为只读挂载的绝对路径 |
| `NOTIFY_LOG_DIALECT` / `NOTIFY_LOG_DSN` | 可选，必须同时指定；不指定时使用主库配置 |
| `NOTIFY_BARK_TARGETS` | JSON 数组，每项为 `id`、`name`、`url`、`key`；URL 必须为 HTTPS 设备地址，key 为手机同样配置的 32 字节 AES-256-GCM 密钥 |
| `NOTIFY_POLL_SECONDS` | 默认 30，范围 15–300 |
| `NOTIFY_STATE_PATH` / `NOTIFY_ASSETS` / `NOTIFY_LISTEN` | 镜像默认 `/data/notification-state.json`、`/app/ui`、`0.0.0.0:8089` |

密钥只配置在服务端受限环境文件，API 仅返回收件人 ID/名称。Bark 必须加密发送，检查 HTTP 状态和 Bark 业务返回码。管理员令牌只用于创建随机 256-bit 会话；会话使用 Secure/HttpOnly/SameSite=Strict cookie、30 分钟 API 空闲/8 小时绝对期限、最多 32 会话；每分钟最多 20 次错误登录尝试。所有写入外挂配置的 API 验证 Origin 和专用请求头；退出即服务端撤销，进程重启及更换令牌撤销所有会话；不提供源库写 API。参考 OWASP ASVS 5.0.0（6.3.1、7.2.1–7.2.4、7.3.1–7.3.2、7.4.1、7.4.4）、Authentication / Session Management Cheat Sheets；验证了会话创建、退出、期限、来源限制、限流和密钥不出现在 API。此为相关控制验证，不是完整 ASVS 等级认证。

本机验证：Go 1.26.11、Bun 1.4.4；`GOWORK=off go test -race -count=1 -v ./...` 与 `go vet ./...` 在独立模块内通过，真实 SQLite 3.50.4 / MySQL 8.0.46 / PostgreSQL 15.20 通过。覆盖 14 类事件、首次基线、老待付订单回调、重叠去重、源库写入拒绝、SQLite 源文件哈希不变、分离日志库、来源读取失败不推进快照、折扣/管理员金额、北京跨午夜、条件/阈值/冷却、队列持久化/重试/取消、会话安全及 Bark 密文解密。前端 `bun check -b`、9 个相关源文件 scoped oxlint/oxfmt、5 项配置交互测试和独立 Rsbuild 构建通过，7 种语言新文案已同步；本机 linux/amd64 和 linux/arm64 均已编译。未进行生产通知、付费请求或 ARM 操作。

发布与部署分离：业务提交/镜像构建结果在本节后续记录及 JSON `notification_center` 中维护。镜像仓库为 `ghcr.io/spacex-3/new-api-zpika-notification-center`，不替换 new-api 镜像。**未部署 ARM、未修改生产数据库或配置。** 停止独立服务即可撤销新增观察能力，new-api 无需升级/降级或恢复数据库；保留外挂数据卷可保留规则和发送进度。若未来部署，仍须单独授权并遵循目标核对、备份及回滚规则。

本批业务提交：`5a4c023a0`（完整功能）、`20dec57a1`（空闲时不复制状态快照，同时串行化同分支镜像发布）、`4eae6bd44`（慢 I/O 后按实际当前时间处理窗口）及 `ff63f6b8e`（手机字段按钮换行及稳定字段标识）。本次合计 35 文件，+4,598 / -0；核心业务文件 0 个。相对固定 `origin/main` `04dfcbb71`：688 文件，+25,131 / -88,031；相对完整上游基线 `bd6bb5301`：212 文件，+17,711 / -509。均固定到业务提交，后续纯台账提交另计。新功能的上游合并风险低，主要可能冲突于公共翻译文件；原二开累计合并难度仍为中高。

GitHub [独立通知中心构建 46923823219](https://github.com/spacex-3/new-api-zpika/actions/runs/46923823219) 全部成功；固定镜像 `ghcr.io/spacex-3/new-api-zpika-notification-center:sha-ff63f6b` 已发布并实际检查 amd64/arm64 清单。OCI index digest：`sha256:efabcfd375d3c37242a2b2f8cd5302160b1ffeddbc5ae58d95bb754fc0f34e9e`。原有 [new-api 镜像工作流 46923823099](https://github.com/spacex-3/new-api-zpika/actions/runs/46923823099) 自动触发，其任务/计费/同步请求回归及前端检查已成功，交付检查时仍在打包宿主镜像；外挂无需该宿主镜像更新。本机临时数据库容器及其卷已删除；编译产物的健康接口、独立页面和 CSP 已实际启动验证，源 SQLite 哈希保持一致。另外使用 Chromium 实测桌面 1365px / 手机 390px：登录、字段插入、保存关闭规则、退出均成功，手机无横向溢出，源 SQLite 哈希不变；Compose 示例以测试环境变量执行 `docker compose config --quiet` 通过。没有访问 ARM。

## 当前二开功能发布（2026-12-02）

- 业务提交：`b3795306cf7546cad59378aedbadc45d30f27376`；基于自有仓库 `0f6df56d6`，没有合并新的上游提交。完整上游基线、比较 SHA、14 项回移映射和 49 项未集成清单均保持下文记录。
- 充值 Bark 默认增加全站今日累计 RMB，按北京时间当天 `[00:00, 次日 00:00)`、订单完成时间统计成功余额充值；包括管理员加款，排除待支付与订阅订单。保留订单实付金额及管理员 $10 → RMB 1 的已有规则，不修正历史测试数据。
- 新入口：系统设置 → 站点设置 → Bark 通知，路径 `/system-settings/site/bark`。充值到账和渠道高频报错可分别开关、自定义标题/正文、插入白名单字段、预览、恢复默认模板。充值字段包含客户名字、ID、邮箱、本次 RMB、增加/剩余余额、该客户历史累计、全站/该客户今日累计、北京日期、订单 ID、充值来源；报错字段包含渠道名字/ID、最近一分钟错误次数、错误代码、HTTP 状态码。
- 使用既有 options 表中的单个 `BarkNotifications` 配置，保存成功后当前进程立即生效；其他实例沿用原有配置同步周期。模板仅做一次字面字段替换，不执行 SQL 或脚本。收件人、Bark AES 加密、报错计数阈值和其他通知类型保持原规则；新增事件或未开放字段仍需开发。
- 今日总额只在启用的充值通知需要此字段时异步查询，设 3 秒超时；失败保留原通知、统计值显示 `-`。不监听全库、不在普通模型请求中查充值表。当前完成时间没有独立索引，此聚合仍可能扫描历史充值表；本次不增加索引或迁移，不能承诺大规模历史数据下零开销。
- 无数据库结构、计费、依赖或插件源码变更。回滚旧镜像会忽略新模板配置并使用旧固定通知格式，核心数据无需回退。

差异固定到业务提交 `b3795306c`，不含随后更新的两份台账：本次 24 文件，+1,234 / -18；其中业务代码 10 文件，+647 / -14，测试 3 文件 +396，翻译 10 文件 +187 / -3，CI 1 文件 +4 / -1。二开累计相对完整基线 186 文件，+13,017 / -509；固定 `origin/main`（`04dfcbb71`）→ 二开 663 文件，+20,459 / -88,053，该口径同时包含未合入的上游内容。

本次新增逻辑集中在独立通知模块及设置页，共享代码仅在 `model/option.go` 接入配置验证/原子保存、`service/relay_error.go` 接入已有告警出口；前端复用现有设置页、表单操作、字段、输入组件，新增组件仅承载通知业务。此次风险低；未来上游同步可能涉及上述接入文件、站点设置注册表、翻译和 CI，原有完整合并难度仍为中高。

实际本地验证（Go 1.26.11，Bun 1.4.4；未访问生产）：

```sh
GOWORK=off go test -count=1 -v ./service -run '^TestBarkRechargeDatabaseMatrix$'
# TEST_MYSQL_DSN / TEST_POSTGRES_DSN 只指向本机临时容器；SQLite/MySQL/PostgreSQL 均通过。
GOWORK=off go test -count=1 -p 2 ./service ./model ./controller ./relay ./relay/common ./relay/helper ./relay/channel/task/jsplugin ./relay/channel/openai
# 首轮新通知测试遗漏限流测试初始化；补齐后独立复测整个 service 包通过，其余七包首轮通过。
GOWORK=off go build -buildvcs=false -p 2 ./...
# 本机 Docker 挂载目录无法读取 VCS stamping，关闭此构建元数据后通过；未改生产构建参数。
# web/ 下：
bun check -b
bun run test src/features/system-settings/notifications/__tests__/bark-settings.test.tsx
bun run build
bun x --no-install oxlint -c .oxlintrc.json src/features/system-settings/notifications src/features/system-settings/site/index.tsx src/features/system-settings/site/section-registry.tsx src/features/system-settings/types.ts
bun x --no-install oxfmt --check src/features/system-settings/notifications src/features/system-settings/site/index.tsx src/features/system-settings/site/section-registry.tsx src/features/system-settings/types.ts
bun run i18n:sync
```

以上最终检查通过；前端 5 项交互测试，七语言新文案完整；数据库覆盖北京跨午夜、全站/客户区分、折扣及管理员金额、空日、排除订阅/未支付、配置持久化、无效配置与写入失败不生效。通知测试验证自定义 Bark 密文可解密、关闭 Bark 不影响 webhook；现有滚动错误窗口、计费/任务/普通同步请求测试通过。未进行生产发送或收费调用；本机临时数据库容器和卷已删除。

发布：业务提交已推送自有 GitHub；[构建 46783750418](https://github.com/spacex-3/new-api-zpika/actions/runs/46783750418) 已触发、检查时排队中，预期镜像 `ghcr.io/spacex-3/new-api-zpika:sha-b379530` 尚未确认发布。**本次未部署 ARM**；实际部署与插件覆盖仍保持下方第一批记录。仓库 HEAD 可包含后续 `[skip ci]` 台账提交，镜像业务提交以 `b3795306c` 为准。

## 上游同步状态（2026-11-28）

| 项目 | 固定版本 |
| --- | --- |
| 完整上游基线 | `bd6bb53019fb7e21804b31ab7365c9b2097f4b6c`（2026-11-09；最近祖先标签 `v1.0.0-rc.49`） |
| 本次比较的上游 | `04dfcbb7128982d78b63a2ecb15f6d20c7305f44`，`v1.0.0-rc.52` |
| 第二批业务代码 | `ec3b6d0cc1f4220e874a52fbf4aeaf232e627e19` |
| 第二批固定镜像 | `ghcr.io/spacex-3/new-api-zpika:sha-ec3b6d0`（已发布 amd64 / arm64） |
| 第二批 GitHub 测试和镜像构建 | [46134721348](https://github.com/spacex-3/new-api-zpika/actions/runs/46134721348)，全部成功 |
| ARM 部署 | 2026-11-28 11:20（北京时间）完成；`da2a4ce` → `3f9f5c3`，arm64，healthy |

**这是旧基线加 14 项回移修复，不是完整升级到 rc.52。** 基线之后共 63 个上游提交，14 个已按下面的映射移植，49 个未集成。后者包括功能、修复、文档、重构及撤销提交，并不等于 49 个缺陷。第二批仅发布代码与镜像，ARM 仍运行第一批 `3f9f5c3`。基线仅在真正合入完整上游历史后推进。

第一批将多个修复合并为一个二开提交，第二批使用 `cherry-pick -x`，因此 Git ancestry 仍显示落后 63 个上游提交。这个数字不会自动扣除手工移植内容；以本台账映射核对，不能只看 ahead/behind，也不能用 ours 合并伪造已同步历史。

## 第一批已移植修复

| 上游提交 | 修复 | 移植方式 |
| --- | --- | --- |
| [`4407b8470`](https://github.com/QuantumNous/new-api/commit/4407b8470f4a7e286247da2b59e674639d158dec) | 任务进度 100% 后继续轮询并进入成功/失败处理 | 原补丁移植 |
| [`48f9df96e`](https://github.com/QuantumNous/new-api/commit/48f9df96ea7c68eae04a0f3687869f232f48929f) | 私有渠道同源媒体下载 | 原补丁移植 |
| [`1c63cc8c9`](https://github.com/QuantumNous/new-api/commit/1c63cc8c903630cf16611515d81b9785134daf19) | 请求错误不误禁渠道 | 移植；参数覆盖测试并入现有测试文件 |
| [`3a407cc9b`](https://github.com/QuantumNous/new-api/commit/3a407cc9b064fe79a4ffac4146b2690c465dc929) | 已删除用户的 API Key 返回 401 | 原补丁移植 |
| [`5cc159213`](https://github.com/QuantumNous/new-api/commit/5cc159213b0df1243acebfdb18cecb6f7879ddc4) | JSON 构建纯文本 multipart 请求 | 适配旧版宿主；不引入新凭据运行时 |

所有上述修复落在业务提交 `3f9f5c3090c8ca6977d2452c2c87d5061d539aa1`。保留原任务插件源码、同步/异步调用方式、定价配置与 R2 存储；未引入新供应商/请求插件体系、pluginkit 拆分、依赖升级或敏感词迁移。

## 第一批差异规模与验证

以下统计固定到业务提交 `3f9f5c3`，不包含后来新增的本台账：

- 本次修复相对 `485805b`：18 文件，+865 / -43；业务代码 9 文件，+140 / -42，其余为测试、CI 和接口说明。
- 二开相对完整基线 `bd6bb5301`：148 文件，+9,495 / -354；含后来回移的上游修复，不全是原创二开代码。
- 当前上游 `04dfcbb71` → 二开业务版本：685 文件，+18,654 / -89,615；该口径同时包含二开新增及未合入上游内容，不能解释为二开重写了九万行。
- 任务查询 `go test -count=1 -v ./model -run '^TestUnfinishedTaskQueriesDatabaseMatrix$'`：SQLite 3.50.4、MySQL 8.0.46、PostgreSQL 15.20 全部通过。
- `go test -count=1 -p 2 ./model ./service ./controller ./middleware ./relay ./relay/common ./relay/helper ./relay/channel/task/jsplugin ./relay/channel/openai ./plugins ./pkg/jsplugin ./setting/system_setting`：全部通过。
- `bun test plugins/az.test.js` 与 `bun test workers/task-artifact-r2/src/index.test.js`：各 9 项通过。
- GitHub 完成前端及 Go 镜像编译并发布 amd64 / arm64；后续镜像发布受上述回归检查阻挡。

后续完整同步仍为中高难度：任务路由/即时结果保留、模型计费、错误告警、渠道模型获取及插件运行时是主要冲突区域。前次对 `81c1fd20e` 的预演有 30 个冲突文件；**不是当前 rc.52 的重新预演结果**。最新版已进一步拆分 pluginkit，未来同步前应重新预演。

## 第二批：模型兼容、用量与分组可见性（2026-11-28）

本批将用户同意的六类修复一起处理：GPT-6.2 参数识别、Gemini 文本/思考等级、缓存与思考 token 元数据、Gemini 音频兜底计费、Claude 工具 schema 兼容、私有分组价格与性能数据可见性。共 9 个上游提交，全部原样 `cherry-pick -x`；每个提交保留上游来源。Gemini 思考等级的早期修复由紧随其后的 family-prefix 修复完善，两个来源均保留。

| 上游提交 | 二开提交 | 修复 |
| --- | --- | --- |
| `3546e9382` | `7d736e680` | fix(relay): apply GPT-6 chat parameter rules to gpt-6.2-astra and gpt-6.2-sol (#8375) |
| `e8c6a5d95` | `89760f26c` | fix(relaykit): join Gemini text parts verbatim in chat responses (#8136) |
| `669d77497` | `c5f2eb553` | fix(relaykit): map Gemini 4 thinking levels per model (#8367) |
| `a85f7e844` | `23738b494` | fix(relaykit): match Gemini 4 thinking levels by family prefix (#8412) |
| `c53dcf335` | `a11bf08e4` | fix(relaykit): report cached tokens in Gemini usageMetadata built from chat usage (#8333) |
| `5f8525d83` | `7e07ad4fe` | fix(claude): map output_tokens_details.thinking_tokens to reasoning_tokens (#8431) |
| `3333fc676` | `115a4758d` | fix(gemini): bill audio inlineData by length, not as images, when usage is missing (#8193) |
| `5ff8157dd` | `134d66dd1` | fix(relaykit): flatten top-level oneOf/anyOf/allOf in Claude input_schema (#8476) |
| `8542c9d64` | `9b7fadd14` | fix(pricing): 修复模型广场显示私有分组的问题 |

额外二开兼容改动：反馈入口 `/api/feedback-page` 补齐 session-only 路由登记，保持原有登录要求及 PAT 拒绝行为；CI 增加 relaykit 独立构建、三数据库分组过滤与前端检查，全部通过后才能发布镜像。PostgreSQL 测试 DSN 改用 URL，以符合控制器测试的本机地址校验。

任务插件源码、宿主契约、依赖版本、数据库结构与迁移均未改动。未合入新插件运行时或 pluginkit 拆分。Claude 顶层联合 schema 转换沿用上游的有损展平策略，并保留诊断标记；不含顶层联合类型的工具定义不受此逻辑影响。Gemini 音频改动只处理缺失 usage 时的估算，避免将 PCM 音频当成图片计量。

差异统计固定到业务提交 `ec3b6d0cc1f4220e874a52fbf4aeaf232e627e19`，不含随后更新的本台账：

- 本批相对 `261050077`：34 文件，+1,607 / -160；其中业务代码 22 文件，+496 / -144，其余为测试与 CI。
- 二开累计相对完整基线：181 文件，+11,667 / -509（含已有台账文件）。
- 最新上游 `04dfcbb71` → 二开：658 文件，+19,109 / -88,053（含已有台账文件；同时计入未合入的上游内容）。
- 本批 9 个补丁无 cherry-pick 冲突；后续完整合并仍为中高风险，主要在任务/插件运行时、计费、渠道、公共路由及前端二开入口；本次未重新做完整合并预演。

实际本地验证（Go 1.26.10、Bun 1.4.4；数据库均在本地临时容器，未接入生产）：

```sh
GOWORK=off go build -p 2 ./...
# 以下包分两批运行；路由登记修复后另复测 router 和 middleware。
GOWORK=off go test -count=1 -p 2 ./model ./service ./controller ./middleware ./relay ./relay/common ./relay/helper ./relay/channel/task/jsplugin ./relay/channel/openai ./relay/channel/gemini ./relay/channel/claude ./router ./pkg/perf_metrics ./plugins ./pkg/jsplugin ./setting/system_setting
# relaykit/ 下独立执行：
GOWORK=off go build ./...
GOWORK=off go test -count=1 -p 2 ./...
# 设置仅指向本机临时实例的 TEST_MYSQL_DSN / TEST_POSTGRES_DSN 后：
go test -count=1 -v ./model -run '^TestUnfinishedTaskQueriesDatabaseMatrix$'
go test -count=1 -v ./controller -run '^TestModelSquareGroupVisibility$'
bun test plugins/az.test.js workers/task-artifact-r2/src/index.test.js
# web/ 下：
bun check -b
bun run build
bun run test src/features/performance-metrics/__tests__/summary.test.tsx
bun x --no-install oxlint -c .oxlintrc.json src/features/performance-metrics/api.ts src/features/performance-metrics/__tests__/summary.test.tsx src/features/dashboard/components/models/performance-overview.tsx src/features/dashboard/components/overview/performance-health-panel.tsx
bun x --no-install oxfmt --check src/features/performance-metrics/api.ts src/features/performance-metrics/__tests__/summary.test.tsx src/features/dashboard/components/models/performance-overview.tsx src/features/dashboard/components/overview/performance-health-panel.tsx
```

以上最终检查均通过：16 个根模块包、relaykit 全包；SQLite 3.50.4 / MySQL 8.0.46 / PostgreSQL 15.20 两项矩阵测试；前端 7 项与 AZ/R2 18 项。前端回归先在旧实现验证 3 项失败，再回移实现后全部通过。全仓前端 lint 另有既存无关错误，本次仅对 4 个改动文件完成 lint/格式验证，不宣称全仓 lint 通过。

安全参考：[OWASP ASVS 5.0.0 V8](https://github.com/OWASP/ASVS/blob/v5.0.0_release/5.0/en/0x17-V8-Authorization.md) 的 8.2.1、8.2.2、8.2.3、8.3.1，以及 Authentication、Session Management、Authorization Cheat Sheets。分组过滤在服务端执行，性能接口禁用缓存；管理汇总覆盖匿名 401、普通用户 403、管理员错误 PAT scope 403、管理员 `log:read` 200。这里只验证相关授权路径，不代表完整 ASVS 认证。

发布状态：GitHub 已推送 `ec3b6d0cc1f4220e874a52fbf4aeaf232e627e19`，GitHub 回归与双架构构建全部成功，`docker buildx imagetools inspect` 已确认 amd64 / arm64 镜像存在，索引 digest 为 `sha256:5d8ff08fd8670673992285bbdfd45e59134f7d77a174df3031136bab48b71ba8`。本批未部署 ARM、未进行本批生产收费调用或失败退款试验。第一批用户已确认运行正常；未清理任何生产镜像，线上插件热更新状态仍以此前部署记录为准。

## ARM 发布记录：2026-11-28

- 只更新目标 Compose 项目的应用服务 `new-api-vip`，使用 GitHub 已构建的 `sha-3f9f5c3`；未在 ARM 编译。其余运行中容器的 ID、镜像和启动时间保持一致。
- 新镜像 revision：`3f9f5c3090c8ca6977d2452c2c87d5061d539aa1`；镜像 ID：`sha256:bb9de28edc999ef0553f203edeabcc93844fd372463089c1b871fc0134c58f61`。
- 发布镜像索引 digest：`sha256:3b3a9fbcf821f4107394294b1b3f8b25dce6d736f77795c222bf6ce9c5430cce`。
- 切换前已备份 PostgreSQL 数据库（custom archive，109,600,141 字节，`pg_restore --list` 校验通过）、Compose 和运行配置；旧镜像已打持久回滚标签，Compose 新 image 行旁保留回滚注释。完整备份在 ARM 受限目录；额外本机副本因传输缓慢取消，不算异机备份。
- 实际执行 `docker compose pull new-api-vip` 和 `docker compose up -d --no-build --no-deps --timeout 130 new-api-vip`。数据库、Redis 及其他服务未重建；没有新增数据库迁移或调整现有插件、渠道、价格设置。
- 14 个插件注册正常。下面四个数据库热更新覆盖插件的版本、哈希、启用状态与部署前一致；源码哈希见 JSON 的 deployment.plugin_overrides。

| 插件 | 继续使用的线上版本 |
| --- | --- |
| az | 1.1.0 |
| cangyuan | 1.1.1 |
| doubao | 1.4.3 |
| maitoken | 1.1.4 |

生产验证及边界：

- `docker inspect`：正确 revision、arm64 镜像、healthy、RestartCount=0；无 panic 或启动失败。后续流量日志包含旧版本已出现的 Grok 上游超时/500，不代表所有渠道均健康。
- 状态接口、管理令牌身份验证、登录页面、55 个渠道、插件运行状态、78 项模型价格、消费日志与任务列表均 HTTP 200。未使用密码进行浏览器登录。
- 数据库插件记录与站点 options 哈希不变；从备份抽取渠道数据逐字段比较，只有正常消费引起的 used_quota 变化。价格列表使用 Go map 生成，数组顺序不稳定，原始 JSON 哈希不作为价格变更判据；确认的是持久定价配置不变及价格接口可读。
- 升级前后各一次 `gpt-5.6-luna` 普通同步请求成功，均有 usage 和对应消费日志（每次 quota=6、tokens=16）。上线后另观察到普通模型真实成功流量。
- 四个常用任务插件的历史成功任务及制品列表读取成功。较新的 cangyuan 图片签名链接经应用 307 跳转后，使用浏览器请求头的 `curl --head --location --max-time 25` 返回 200。Python 默认请求头曾被 Cloudflare 1010 拦截；较旧 AZ/豆包/MaiToken 媒体样本返回 410，首个 AZ 样本升级前后相同。
- 本次未额外提交收费图片/视频任务，也未在生产主动制造失败/退款；提交、轮询、失败、退款及私有媒体处理的回归以以上 CI 为依据，不能把历史任务读取说成全流程生产实测。
- 未清理旧镜像。用户已确认运行正常；回滚时切换 Compose 中相邻的固定旧镜像注释，再执行 `up -d --no-build --no-deps --timeout 130 new-api-vip`。本次未新增 schema 变更，常规应用回滚不需要恢复数据库；数据库备份仅在数据恢复确有需要时使用，避免覆盖上线后的新增交易。

## 每次更新的维护方式

1. `git fetch origin --prune`，把评估目标固定为完整 SHA 和标签。主分支是移动目标，报告必须带日期与 SHA。
2. 完整同步用保留历史的 merge；独立修复优先 `git cherry-pick -x`，冲突适配在提交说明与台账列明。共享 main 不 rebase、不强推。
3. 回移修复只追加 backports，不推进 full_merge_base。记录上游 SHA → 二开 SHA、用途、测试、是否修改数据库/插件契约。
4. 更新 pending_commits 清单；已被后续替代或明确不采用的内容记录原因，不能无说明删除。确认 Git patch-id 相同只能辅助检查，适配后的补丁仍需人工核对。
5. 生产部署另外记录代码 SHA、固定镜像、时间、插件覆盖版本/哈希及结果。台账等纯文档提交可用 `[skip ci]`；此时仓库 HEAD 与运行镜像 SHA 不同是正常现象，必须标明业务版本。
6. 上线前备份数据库和 Compose、给当前运行镜像打持久回滚标签、在新 image 行旁保留回滚注释。只更新目标服务，检查健康/日志/业务，失败立即切回固定旧镜像。旧镜像清理必须等用户确认运行正常后另行执行。

复核命令（不自动合并或部署）：

```sh
git merge-base ec3b6d0cc1f4220e874a52fbf4aeaf232e627e19 origin/main
git rev-list --count bd6bb53019fb7e21804b31ab7365c9b2097f4b6c..origin/main
git log --reverse --oneline bd6bb53019fb7e21804b31ab7365c9b2097f4b6c..origin/main
git diff --shortstat origin/main ec3b6d0cc1f4220e874a52fbf4aeaf232e627e19
```

## 尚未集成的上游提交（固定到 rc.52）

完整 SHA、状态同时保存在相邻 JSON 文件；下表按历史从旧到新列出。

| 上游提交 | 内容 |
| --- | --- |
| `0409deccf` | fix(deepseek): map developer role to system for chat completions (#8287) |
| `579573ac7` | feat(payment): 易支付支持 RSA 签名方式 (#8291) |
| `be5e3153d` | fix(channels): 切换渠道时重置模型重定向同步状态 (#8304) |
| `a9932d1f9` | fix(web): sync risk confirmation text on composition end and blur |
| `f3d8b737b` | perf: 升级 MoeForge moejs/moego，请求体按需流式读取 (#8311) |
| `7b857f5a1` | feat(plugins): add provider plugins, request plugins and a community marketplace (#8271) |
| `f2aa91232` | chore(plugins): release vertex-ai 1.3.1 (#8313) |
| `0bda086fb` | chore(web-deps): upgrade frontend dependencies (#6999) |
| `6ef123cd5` | perf(password): improve password validation and feedback (#6928) |
| `87c8848f3` | fix(i18n): name the super admin in the compliance lock notice (#6955) |
| `b20e0566b` | fix(web): align TanStack router devtools with the router core (#8320) |
| `1122e0f78` | fix(web): keep channel plugin settings inside the drawer (#8323) |
| `c9c6da278` | fix: 升级 moego 到 v0.1.0-alpha.3，修复无 AVX 的 x86-64 CPU 上的 SIGILL 崩溃 (#8322) |
| `e00ec8819` | feat: add doubao-seedream-5-5-261028 (#8324) |
| `b388140ac` | docs(plugins): recommend a summary length that fits one marketplace line |
| `57345547b` | feat(plugins): 请求处理插件可声明作用范围，管理员确认一次即自动覆盖 (#8335) |
| `09ac035a2` | fix(plugins): match each request plugin scope on its own (#8341) |
| `288dea549` | docs(github): slim agent issue and PR templates (#8344) |
| `f36c460f0` | docs(github): let core maintainers skip agent issue and PR templates (#8352) |
| `ab85ae75d` | fix(web): collapse special group ratio rules by default |
| `ce8fc49e4` | fix(channel): read batch tag changes within the transaction |
| `bb30732b8` | fix(web): unify cache billing categories and duration labels |
| `58f786fbf` | docs(security): document expected access to Midjourney images (#8383) |
| `a1d1fb0cc` | docs(security): clarify scope for root-published site content (#8384) |
| `b2d12187a` | perf(relay): parallelize image compression with moego WebP |
| `329e899eb` | fix: 修复图片任务插件参数覆盖并补充百炼回归测试 (#8027) |
| `ac1330c5c` | feat(kling): map sizes to the 4:3 and 3:4 aspect ratios of kling-4.0 (#8348) |
| `185e1e51a` | chore(deps): 升级 moego 至 v0.1.0-alpha.5 并统一正则库 |
| `1a395c76a` | fix(payment): verify partner ID on Epay RSA callbacks (#8422) |
| `51a1ceeae` | fix(deepseek): report supported endpoint metadata (#8296) |
| `ede88eb1c` | feat(plugins): 支持批量更新已安装的市场插件 |
| `cb074d31e` | fix(pricing): 按阶梯展示价格同步中的上游表达式 |
| `6627f0e3f` | chore(deps): bump go.opentelemetry.io/otel/trace from 1.41.0 to 1.47.0 (#8326) |
| `def76a60d` | feat(plugins): 放宽插件响应和 JSON 克隆的大小限制 |
| `c27abf362` | feat(pricing): 模型广场支持推荐顺序和按用量排序 |
| `81c1fd20e` | fix(models): 打开排序弹窗时再读取系统选项 (#8454) |
| `fde819b05` | fix(groups): 匿名请求公开分组接口时跳过用户分组查询 (#8461) (#8463) |
| `00056f5db` | Merge commit from fork |
| `caa32a301` | fix(relay): remove trailing newline from ClaudeChunkData data frame (#8474) |
| `0c1be7b1a` | refactor(plugins): 把插件 API v1 拆成独立模块 pluginkit (#8475) |
| `dc2750cd5` | fix(pluginkit): 单独构建时使用仓库内的 relaykit (#8477) |
| `d6ab606bd` | feat(hailuo): support MiniMax-H3-Max with its own durations, resolutions and usage profile (#8453) |
| `bea361647` | feat(relay): 路由转换器支持 OpenAI Responses 转 Anthropic Messages (#8465) |
| `92866e5ea` | feat(plugin): 提供商插件的路由可按渠道配置开关（enabled_by） (#8478) |
| `5456425f9` | Revert "feat(plugin): 提供商插件的路由可按渠道配置开关（enabled_by） (#8478)" (#8479) |
| `50a976702` | fix(relay): return 404 for models missing from all eligible groups (#8480) |
| `d35242c55` | chore(plugins): release Kling 1.2.1 |
| `944464420` | feat(plugin): 插件渠道可按渠道开关提供商插件的路由 (#8482) |
| `04dfcbb71` | docs(agents): fix stale facts and trim repeated rules in agent instructions |

## MAI SDJ 独立插件与禁用渠道模板（2026-12-06）

基于业务提交 `cfd707832`，上传 `maitoken-sdj` `1.0.0`，SHA-256 `34eec3ba3927e2b6c54a9c6a5716a46a5d19b23125eb5b826924e9d8fca132ed`。以 #124 为模板通过新增 API 创建 #157；从插入时即为手动禁用（status=2），未使用会继承启用状态的复制接口。为通过绑定验证曾临时注册新插件，绑定后立即关闭；全过程没有任何启用渠道绑定它，最终插件与新渠道均停用。

保留原四个 Seedance 模型名，新渠道显式映射为 SDJ 名称。Key 复制自模板，后续须替换为 SDJ 分组专用 Key；正式启用前须把当时 MAI 价格表达式原样关联到新插件，不能回退到模型基础旧价。本次没有修改任何销售价格。原 #123/#124 配置指纹（含 Key，不含正常运行计数）完全一致；原插件身份、版本与开关一致；全量模型定价快照一致。

线上宿主 dryrun 验证 720p、5 秒、带参考视频返回 tokens=108000、reference_seconds=0；新渠道 enabled abilities=0、任务数=0；运行时重建成功，无插件错误。没有真实付费生成测试。ARM 只执行轻量目标核对与只读查询，实际容器 `new-api-vip` 属于 `/root/newapi-vip` Compose 项目，镜像仍为 `sha-3f9f5c3`；未构建、拉取、重启或替换容器，无数据库结构变更。

配置快照、操作与核验记录保存在本机受限目录 `/root/maitoken-sdj-20261206/upload/`。当前停用状态本身即阻止新渠道参与路由；若撤销，可在授权后删除 #157 和新插件版本，无需恢复原渠道或价格。此次仅更新两份台账，完整上游基线、固定比较 SHA、回移映射与未集成清单不变，未推进上游基线。

### 2026-12-06 11:31 更正：插件开启，渠道保持禁用

用户填写 SDJ Key 时遇到 `task plugin "maitoken-sdj" is not registered`。根因是此前同时关闭插件与渠道，宿主保存渠道时要求绑定插件已注册。已开启 `maitoken-sdj`，保持 #157 手动禁用；插件可选列表已包含该 key，运行时重建成功，无插件错误。没有重新上传源码、修改渠道或启用业务流量。

按用户既有“沿用当前价格”要求，为四个 Seedance 模型原样复制当前 `maitoken` 表达式到 `maitoken-sdj` 覆盖；四次预览通过，按 expected_version 一次提交，回读全部兼容且表达式完全一致。原模型基础价格、原提供商价格与其他模型配置未变。#123/#124/#157 配置指纹未变，用户新 Key 在之前保存失败时尚未落库，需要重新保存。没有真实生成测试、构建或重启。新价格版本与只读核验见本机 `/root/maitoken-sdj-20261206/registration-fix/`；完整上游基线与比较 SHA 不变。

## Seedance select 独立插件与兜底配置（2026-12-08）

上传并启用 `seedance-select` 1.0.0（显示“渠道 5”），源码 `plugins/optional/seedance-select/plugin.js`；SHA-256 `afc5c42f897e588e634f33e27269dadb5860d0c0e16679dfa38eca522a06a951`。#160 更新为独立插件绑定，四个现有客户模型分别映射至 `seedance-select-2.0`、`seedance-select-fast`、`seedance-select-mini`、`seedance-select-2.5`，优先级降为 0。**渠道仍手动禁用，待用户确认部分档位的经营策略后再启用；当前不参与兜底流量。**

通过 `/v1/videos` 提交/查询，实际成片秒数按现有 MAI-SDJ 速率折算等效计费用量；不叠加参考视频时长。四模型当前统一销售表达式原样关联至新插件，未调整原售价、分组倍率或客户模型名。范围不含 Flash、2.5 4K、样片升级或回调。只有提交阶段符合重试规则的失败可走低优先级渠道，已接受的异步任务失败不会自动重复生成。

本机 `go test -count=1 -p 2 ./plugins` 全部通过，聚焦 service 结算/退款/日志测试通过；线上 dry-run 验证映射、参考视频档、请求5秒完成4秒结算和失败原因。上游 Key 的模型列表读取成功，未发起收费生成或实际失败退款。回读确认原插件源码/版本/开关、其他渠道及所有 Key 不变，新价格变体兼容；插件运行时无错误。记录与回滚快照在本机受限目录 `/root/seedance-select-20261208/`。

仅热上传独立 JS 插件与配置；镜像仍为 `sha-36f77ff`，没有构建、拉取、重启、schema 变更或基线推进。主镜像 CI 跳过。回滚先禁用 #160，保留插件供历史任务查询；可按快照恢复渠道配置，无需切换镜像。新增独立插件与复用现有回归用例，后续合并风险低，潜在冲突仅测试文件与发布台账。

## Banana 按实际出图计费与示例模板（2026-12-10）

19:13 已热激活 cangyuan 1.1.6，SHA-256 `cc594ec654d837fb7d11c349051e960fe870ab80d8494a4033262f20814f74ec`。以线上 1.1.5 为基准，只为三款 Banana 图片模型增加有效图片载荷计数，完成时报告 n/img_n/image_count；原单张 1K/2K/4K 价格不变，三个普通 fixed 表达式乘 image_count。提交预扣、完成补扣/退差额、失败退款；旧任务沿用冻结旧价格，不追补历史账单。渠道、模型名、请求/轮询/媒体返回及其他价格保持，Seedance 仍分离。上传包源码独立存入 `plugins/optional/cangyuan/plugin.js`，不替换旧内置包。

Banana 3 模型资料已添加“图片”标签与 API 文字说明。前端新增 Banana 3 的异步/同步/参考图及查询示例，并复用既有模型 endpoints 配置选择模板：`{"image-task":{"path":"/v1/images/generations","method":"POST"}}`；同请求契约新模型不必再改前端白名单。另支持 seedance-video-task / minimax-video-task（path 均 /v1/videos）。不根据图片标签/厂商名猜协议，不改变实际路由；全新协议仍需新模板。前端补丁需部署一次后才能使用热配置，当前未向旧前端写入模板端点。

验证：240 组既有图片请求/查询/返回/制品差分；宿主108组模型/分辨率/分组/预扣数量/完成数量结算和旧快照保护；Go Cangyuan/退款/正负差额测试均通过。前端先复现4项失败，修复后19项通过，Bun1.4.4类型检查1446文件、定向lint/format、本机生产构建通过。test专用Key真实生成成功，返回1张、扣1050000 quota、日志image_count=1；本次没有新触发上游四图或生产失败退款，四图以既有真实回包重放验证。原用户渠道配置未变。

当前ARM仍为sha-e60db5c，没有拉取、构建、重启或schema变化。计费/标签/文字说明已热生效；示例代码是待镜像发布的源码改动。回滚先按最新expected_version恢复三个价格条目，等新表达式在途任务完成再激活保留的1.1.5；无需数据库或镜像回滚。私有备份、验证和操作手册在 `/root/banana-actual-count-20261210/`，不公开凭据或业务数据。

业务/测试改动5文件+539/-17，包含新增上传包完整源码402行；只对线上包做数量计费小补丁，未改公共计费/路由。单次合并风险低，潜在冲突为插件测试和媒体示例；累计合并难度仍中高。完整上游基线、固定比较SHA、14项回移及49项未集成均不变。

发布跟踪：业务提交 `1a6e3755563770a417382da938266581947893cd` 已推送，[GitHub 工作流 48534488004](https://github.com/spacex-3/new-api-zpika/actions/runs/48534488004) 构建中，尚未部署前端新镜像。该业务提交相对完整基线累计251文件+24,356/-564，相对固定比较725文件+31,769/-88,079（含文档/测试）；插件热更新与图片标签已生效。真实图片媒体HEAD为200 image/jpeg。

## Seedance 即梦独立任务插件（2026-12-31）

- 通过 JS 热更新启用 `seedance-jimeng` 1.0.2，源文件 `plugins/optional/seedance-jimeng/plugin.js`，SHA-256 `13a6944ecd4fe191f9e9f93191446bc454be57a0a264367f75a2b98a34e647c8`。保留四个客户模型名及既有售价，在请求解析阶段筛选支持的参考视频组合。上游参考用量留作对账，客户按原有成片时长折算，变更报价或分组倍率时需复核准入条件。
- 隔离实测 2.5 文生、图生各 480p 5 秒和带视频参考 720p 12 秒，确认轮询、下载、结算及上游账单。四款模型完成映射模拟验证。本地插件全量测试和路由、退款聚焦测试通过。未进行付费失败退款试验。
- ARM 镜像仍为 `sha-a319ce1`，未构建或切换镜像，无数据库结构变更。回退时停用新渠道，保留插件与凭据供历史查询，核实上游支持后再恢复旧路由。独立插件的合并风险低，关注现有测试与本台账。
- 仍沿用完整基线 `bd6bb5301`、跟踪目标 `014325359` 和比较点 `06d1b71de`，本次没有回移上游提交或调整待合并清单。
