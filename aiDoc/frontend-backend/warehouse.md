# Warehouse 前后端契约（部分已落地）

> 各能力的可用状态见“资源契约与实现状态”；实际 API 以已注册路由为准。送货单及基础资料 Excel 模板、导入、导出均已接入业务端点。

## 通用响应与分页

实际端点落地后，成功响应统一为：

```json
{"code": 0, "data": {}, "msg": "操作成功"}
```

列表的 `data` 统一包含：

```json
{"page": 1, "pageSize": 20, "total": 0, "list": []}
```

计划默认 `page=1`、`pageSize=20`，允许范围为 `1..100`。详情无记录时返回业务错误，不以空对象模拟成功。报表查询在该分页结构外还会返回列定义、全局汇总和查询说明；全局汇总来自完整筛选集，不能由当前页累加。

## 写请求与服务端拥有字段

写 DTO 只接受每个资源明确列出的可编辑字段。客户端不得提交或信任以下服务端拥有字段：

- `id` 以外的审计字段：`createdAt`、`updatedAt`、`deletedAt`、`createdBy`、`updatedBy`、`reviewedBy`、`reviewedAt`；
- 送货单号、状态、明细 `lineNo`；
- 品牌、物料、类别、单位、基本单位、创建人和审核人的快照字段；
- 服务端计算字段：`baseQuantity`、行 `amount`、`totalAmount`；
- 任何由后端生成、校验或从当前资料读取的身份、快照、审核与金额字段。

后端从认证上下文提取操作者后传入 Service；Service 不依赖 `gin.Context`。写入时使用明确更新白名单，不以客户端完整模型或全量 `Save` 覆盖记录。

## 十进制字符串

所有数量、单价、系数、基本数量、金额和汇总值在 JSON 中都是字符串，不能是 JSON number：

```json
{
  "quantity": "2.0000",
  "unitPrice": "30.0000",
  "factor": "12.000000",
  "baseQuantity": "24.0000000000",
  "amount": "60.00"
}
```

计划中的校验和输出尺度如下：

| 字段 | 写入约束 | 输出格式 |
| --- | --- | --- |
| `quantity` | 必填、`>0`、最多 4 位小数 | 固定 4 位 |
| `unitPrice` | 必填、`>=0`、最多 4 位小数 | 固定 4 位 |
| `factor` | `>0`、最多 6 位小数 | 固定 6 位 |
| `baseQuantity` | 服务端以数量 × 系数计算 | 固定 10 位 |
| `amount`、`totalAmount` | 服务端逐行 half-up 到 2 位后汇总 | 固定 2 位 |

拒绝指数表示、NaN、Infinity、超精度、超字段范围及不允许的负数。前端不得用 `Number` 计算账务结果。送货单录入接受省略整数零或末尾小数点的写法，移焦后规范化为十进制字符串；清空数量、单价或金额时依据其余字段补算或填 `0`，数量、单价和金额均允许为 `0`。

## 时间、业务日与版本

接口时间使用带时区的 RFC3339；后端持久化统一转换 UTC。送货日、编号日期和按日/月报表维度按 `Asia/Shanghai` 业务时区计算，不依赖服务器 Local 时区。日期区间使用半开区间 `[from,to)`；选择结束日期时，前端应转换为下一日的 `00:00`，不能拼接 `23:59:59`。

可更新资源的 `version` 是可选正整数：

- 省略时跳过过期版本比较，但仍执行权限、事务、状态和引用校验；
- 提供时必须等于当前版本，显式 `0` 非法；
- 标准页面读取详情后应始终回传读取到的 `version`；
- 修改、删除、审核和反审核成功后，主记录版本只递增一次。

## 基础资料字段、查重与类别

资料写入按 **UTF-8 字符数** 限制字符串，不能依赖数据库截断：单位 `name` 最多 100；品牌和类别的 `name`、`mnemonic` 最多 100、`code` 最多 64；物料 `name` 最多 200、`specification` 最多 255、`alias` 最多 200，物料 `mnemonic` 最多 100、`code` 最多 64。

活跃记录的唯一范围为：单位 `name`；品牌 `name`、`code`；类别 `code`、`(parentId,name)`；物料 `code`；物料单位 `(materialId,unitId)`；个人方案 `(ownerId,name)`；共享方案 `name`。比较会去除首尾空白并按大小写不敏感处理。仅未软删除记录参与查重，软删除资料允许复用编号或名称；历史引用必须继续使用稳定 ID 和快照，不能按复用后的编号重新关联。送货单号、编号日期和预占 token 全历史唯一，不适用软删复用。

类别 `parentId=0` 表示虚拟根，不是实际类别 ID。真实类别的 `code` 不得为保留值 `ROOT`；**planned** Excel 导入中，父级为根以 `ROOT` 表示。类别树应一次读取有效节点后在内存组装；用户选定父类别筛选时，应包含该类别及全部后代，未传父筛选时仍保持未筛选查询。

## 已落地基础资料接口

以下路径在框架 `RouterPrefix` 后挂载于 `/warehouse`，已注册业务处理函数；均使用本文的统一响应和分页约定，详情缺失返回业务错误。它们不包含 Excel 模板、导入或导出能力。

| 资源 | 已落地方法与路径 | 输入要点 |
| --- | --- | --- |
| 单位 | `GET /warehouse/master/units/list`、`GET /warehouse/master/units/detail?id=`、`POST /warehouse/master/units/create`、`PUT /warehouse/master/units/update`、`DELETE /warehouse/master/units/delete` | `name` 为唯一可编辑业务字段；更新、删除接受 `{id,version?}`。 |
| 品牌 | `GET /warehouse/master/brands/list`、`GET /warehouse/master/brands/detail?id=`、`POST /warehouse/master/brands/create`、`PUT /warehouse/master/brands/update`、`DELETE /warehouse/master/brands/delete` | 写入 `{name,mnemonic,code}`；更新、删除接受 `{id,version?}`。 |
| 类别 | `GET /warehouse/master/categories/list`、`GET /warehouse/master/categories/detail?id=`、`GET /warehouse/master/categories/tree`、`POST /warehouse/master/categories/create`、`PUT /warehouse/master/categories/update`、`DELETE /warehouse/master/categories/delete` | 写入 `{name,mnemonic,code,parentId}`，其中根为 `parentId:0`；更新、删除接受 `{id,version?}`。 |
| 助记符建议 | `POST /warehouse/master/mnemonic` | `{name}` 返回 `{mnemonic}`；只供相应资料的新建/编辑权限使用。 |
| 部门 | `GET /warehouse/master/departments/list`、`GET /warehouse/master/departments/detail?id=`、`POST /warehouse/master/departments/create`、`PUT /warehouse/master/departments/update`、`DELETE /warehouse/master/departments/delete` | 写入 `{name,mnemonic}`，名称必填且最多 100 字符，助记符可空且最多 100 字符；更新、删除接受 `{id,version?}`。列表 `keyword` 匹配名称或助记符。 |

## 资源契约与实现状态

以下路径均位于框架 `RouterPrefix` 后的 `/warehouse` 下；仅明确标为 planned 的接口尚未实现。

| 资源 | 路径与方法 | 请求/响应要点 |
| --- | --- | --- |
| 物料 | `GET /master/materials/list`、`/detail?id=`；`POST /create`、`PUT /update`、`DELETE /delete` | 已落地。创建/更新提交完整单位集合 `{unitId,factor,isBase,enabled}`；更新按 `unitId` 保留绑定 ID。允许重新指定基本单位，始终要求唯一启用基本单位且系数为 `1`；省略被引用绑定仍会拒绝，未被引用的绑定随完整集合软删。变更不改写历史送货明细的基本单位、系数和基本数量快照。 |
| 资料 Excel | `GET /master/{units,brands,categories,materials}/template`、`POST .../import`、`GET .../export` | 已落地。单位按名称，品牌/类别/物料按编号新增或更新；未知品牌、类别、单位不会自动创建。类别可在同文件前向引用父级，父级为虚拟根时填保留值 `ROOT`。物料必须同时提供 `物料单位` 完整集合，省略绑定表示删除而不是保留。空白可选列清空旧值。任一行失败整文件回滚。 |
| 物料图片 | `POST /master/materials/uploadImage` | 已落地。multipart `file`，仅 jpg/jpeg/png/bmp，最大 1MiB，不自动压缩；成功返回 `{fileId,url,size,mime}`。物料写请求只接受该入口登记过的 `fileId`。 |
| 送货单 | `POST /delivery/reserveNumber`；`GET /delivery/list`、`/detail?id=`；`POST /create`、`PUT /update`、`DELETE /delete`；`POST /review`、`/unreview` | 已落地。预占返回正式号和 token，不创建空单；创建消费 token。更新按明细 ID 保留快照，跨品牌或已审核均整单拒绝。 |
| 单据动作 | `POST /delivery/reserveNumber`、`/review`、`/unreview` | 审核与反审核接收 `{id,version?}`；预占单号仅由后端生成。 |
| 录单候选 | 当前使用 `/master/brands/list`、`/master/categories/list`、`/master/units/list`、`/master/materials/list` 与 `/master/materials/detail` | 录单角色须有这些只读权限；候选仅按当前表头品牌展示。专用 `/delivery/materialOptions`、`/brandOptions` 未实现。 |
| 送货单 Excel | `GET /delivery/template`、`POST /delivery/import`、`GET /delivery/export`、`POST /delivery/exportSelected` | 已落地。导入 multipart `file`（`.xlsx`，最大20MiB），返回 `{createdCount,updatedCount}`；空单号新建，非空单号仅更新已存在未审核单据，整文件事务回滚。筛选导出使用列表全部筛选和排序，忽略分页；多选导出提交 `{ids:[number,...]}`，每张单据一个工作表，最多100张。 |
| 对账 | `GET /reconciliation/columns`、`/options`；`POST /reconciliation/query`、`/export`、`/printData` | 已接入数据库已审核快照。查询分页，导出 xlsx，打印返回全量 `{projection,filterDescription,summaryLines,title}`。 |
| 方案 | `GET /schemes/list`、`/detail?id=`；`POST /schemes/create`、`/publish`；`PUT /schemes/update`、`DELETE /schemes/delete` | 持久化个人/共享方案，仅保存有序列集合，不保存筛选。共享增改删及范围变更额外校验 `POST /warehouse/schemes/publish` 权限。列表返回 `permissions:{create,update,delete,shared}`。 |

创建送货单 DTO（详情/保存当前返回 `{Note,Details}`）：

```json
{
  "reservationToken": "uuid-token",
  "deliveredAt": "2026-10-15T09:30:00+08:00",
  "brandId": 1,
  "details": [
    {"materialId": 1, "materialUnitId": 2, "quantity": "2.0000", "unitPrice": "30.0000"}
  ]
}
```

更新送货单 DTO 额外包含 `id`、可选 `version`，每条明细用可选 `id` 标识已有行。`lineNo` 由后端按数组顺序生成；写请求不接收单号、快照、计算值、状态或审核字段。

`GET /delivery/list` 的 `number` 为去除首尾空白后的包含匹配；只读字段 `brandName` 按 `brandId` 查询当前未删除客户名称（缺失时回退 `brandNameSnapshot`），客户排序使用 `sortBy=brandName`。名称投影不迁移或重写单据快照；对账查询、候选、导出、打印使用相同的当前客户名称规则。

送货单页面搜索字段与 `GET /delivery/list` 的契约如下，所有已填写条件同时生效：

| 页面字段 | 请求参数 | 匹配规则 |
| --- | --- | --- |
| 单号 | `number` | 去除首尾空白后的包含匹配。 |
| 送货日期 | `deliveredFrom`、`deliveredTo` | `delivered_at` 时间范围 `[from,to)`；按上海时区发送开始日零点、结束日次日零点，包含整个结束日，清空日期后不发送范围参数。 |
| 客户 | `brandId` | 客户 ID 精确匹配。 |
| 物料 | `materialIds` | 逗号分隔的正整数 ID，命中任一所选物料的有效明细即可；多条匹配明细不重复单据。 |
| 部门 | `department` | 去除首尾空白后的名称关键字包含匹配，不要求输入完整部门名称。 |
| 状态 | `status` | `draft`、`reviewed`、`reReviewed` 精确匹配。 |
| 明细备注 | `detailRemark` | 有效明细备注包含匹配，多条匹配明细不重复单据。 |
| 创建人、修改人、审核人 | `createdBy`、`updatedBy`、`reviewedBy` | 名称关键字包含匹配，名称来源见下文。 |
| 创建时间、修改时间、审核时间 | `createdFrom/createdTo`、`updatedFrom/updatedTo`、`reviewedFrom/reviewedTo` | 与送货日期相同的上海日历日范围语义，结束日完整包含。 |

送货单列表可按 `createdBy`、`updatedBy`、`reviewedBy` 对创建人、修改人、审核人做名称关键字包含匹配；查询优先使用用户当前昵称，创建人和审核人缺少当前昵称时回退单据名称快照。`createdFrom/createdTo`、`updatedFrom/updatedTo`、`reviewedFrom/reviewedTo` 分别筛选创建、修改、审核时间，时间范围下界包含、上界不包含（前端结束日期换算为次日零点）。以上字段可在单据展示设置的送货单筛选字段中调整显隐和分组。

单据展示设置继续使用当前账号的 `originSetting["warehouseDocumentDisplay.delivery"]`，新增 `reconciliation.filters:{basic:string[],more:string[]}`，支持 `schemeId`、`deliveredRange`、`reviewedRange`、`brandId`、`categoryId`、`department`、`number`、`materialKeyword`、`statuses`。不在两组中的条件隐藏并从新查询排除；隐藏状态条件时使用默认已审核、已复审。旧账号未配置该结构时保留全部对账查询字段；旧客户展示键 `brandNameSnapshot` 及其列宽在读取配置时迁移为 `brandName`。

创建物料 DTO 为 `{name,mnemonic,code,brandId,categoryId,specification?,alias?,imageFileId?,units:[{unitId,factor,isBase,enabled}]}`；更新再加 `{id,version?}`。详情返回完整单位绑定及只读 `imageUrl`。资料导出携带与列表相同的 `name/keyword/brandId/categoryId/parentId` 筛选，忽略分页。

物料、客户和部门继续使用 `mnemonic` 字符串，允许多个分隔的助记符；名称、编号及任一助记符均可按各资料检索规则命中，不要求迁移旧的单个助记符。

部门资料为独立 `wh_departments` 表；启动迁移将未删除送货单的历史部门名称一次性导入，完成标记保存在 `wh_department_imports`，避免重启后复活已改名或已删除的部门。送货单保存时在同一事务中登记自由输入的新部门。资料改名、删除不改写历史送货单快照；原 `/delivery/departments` 仍返回历史名称字符串数组，保持报表筛选语义。

### 对账投影

`POST /reconciliation/query` 接受 `{filters:{deliveredFrom?,deliveredTo?,reviewedFrom?,reviewedTo?,number?,brandId?,categoryId?,materialKeyword?},columns:[...],page,pageSize}`。时间为半开区间；品牌/类别与物料检索读取历史快照，类别精确匹配，不含当前树的后代。

列字典以 `GET /reconciliation/columns` 为准；所有 `dimension` 列决定分组，数量/基本数量只在物料与单位可比时相加，单价只显示组内一致值。D8 样例金额为 `68.50`，混合箱/件数量为 null、基本数量为 `28.0000000000`。响应包含 `{list,total,page,pageSize,columns,summary,warnings}`；行使用 `values`、`unavailable`、`baseUnits`。合计来自全部筛选行，不取当前页；隐藏指标同时隐藏其合计。不同请求实时读取数据，不保证查询与稍后导出之间冻结。

### 客户月度对账表（模板导出）

- `POST /warehouse/reconciliation/customerStatement` 接收 `{brandId:number,monthFrom:"YYYY-MM",monthTo:"YYYY-MM",amountMode?:"normal"|"floorHalf"}`。必须指定一位客户，月份区间包含起止月，结束月不得早于开始月；年份范围 `1900..9999`。金额模式省略或空值等同 `normal`，未知值返回业务校验错误。不接收页面其他筛选、动态投影列或分页。
- 页面“导出客户对账表”打开独立 Dialog，单选客户，月份区间每次打开默认上海时区的当月，金额模式单选“正常”/“向下取整”且每次打开重置为正常。请求失败保留所选条件，成功下载 `客户对账表.xlsx`。
- 与对账默认有效状态一致，仅汇总未删除送货单及有效明细的 `reviewed`、`reReviewed` 金额；按上海业务日汇总到日期×部门。客户标题按 ID 使用当前有效客户名，客户已删除或不存在时使用有效历史单据客户名称快照。历史快照不因资料删除而丢失。
- 使用 `server/resource/excel/customer_statement_template.xlsx` 的原始文件，通过共享资源包嵌入并以 `excelize.OpenReader` 打开；部署不依赖运行目录或额外模板挂载。标题、边框、填充、字体、日期格式、行高和列宽直接沿用模板，不另造样式。
- 所选月份按时间升序分别生成 `YYYY-MM` 工作表，跨年不重名；仅显示有有效数据的日期，无数据日不生成行，有数据但金额为0的日期保留。部门仅取当月实际数据，空部门显示“未填写部门”。全部单元格水平、垂直居中；日期保留Excel日期类型，按 `yyyy年m月d日` 显示。每日、部门及月末均汇总金额，保留模板两行空白及合计样式；无数据月份仅保留标题、列头、留白与零月合计，不生成日期行。
- 正常模式以原始物料金额十进制精确累加；向下取整模式对每条有效物料金额先执行 `floor(amount*2)/2`，再按日期和部门汇总，所有合计因此也为半元向下取整结果，不能先合计再取整。例如 `10.4→10`、`10.5→10.5`、`10.99→10.5`，两条 `10.4+10.99` 合计为 `20.5` 而非 `21`。仅修改导出所用的独立行副本，不写数据库，不影响普通对账、送货单金额或其他导出。写入 XLSX 数字单元格；名称以普通文本写入，不作为公式执行。清除所有模板示例月份、示例金额与多余区域。
- 成功返回 XLSX MIME 与附件头，失败使用统一 JSON 业务错误。启动登记独立 `POST /warehouse/reconciliation/customerStatement` API 权限元数据；部署后须重启后端，并为需要导出的角色单独授权，不自动扩展现有角色权限。

### 基础资料有效性与候选刷新

- 基础资料有效查询同时要求 `deleted_at IS NULL`、`is_deleted=false`，兼容仅写入任一删除标记的旧记录；不会因清空另一标记而恢复为可选资料。历史送货单与对账仍保留快照，不因资料被过滤而消失。
- 送货单缓存页面重新激活、打开物料选择器时刷新候选，避免标签缓存继续展示已被删除的资料；不清除未保存的单据和历史明细快照。


### 基础资料 Excel 示例

合法物料文件：

| 工作表 | 示例 |
| --- | --- |
| `物料` | `M001,普通文本,wb,规格,,B001,C001,,1` |
| `物料单位` | `M001,个,1,是,是`；`M001,箱,12.5,否,是` |

失败物料文件：`物料单位` 出现主表不存在的物料编号，或省略仍被送货明细引用的绑定。整份文件不提交，已解析的其他合法行也不保留。

导入顺序固定为单位→品牌→类别→物料。空白规格/别名/图片文件 ID 清空旧值；版本号空白表示不校验，`0` 非法。

### 送货单 Excel

- 列表提供“下载模板、导入Excel、导出筛选全部、导出所选”；送货单详情页提供“导出当前单据”。各入口均走登录态与独立 Casbin 权限；后端启动注册 API 元数据，部署后须为录单角色分配 `/warehouse/delivery/template`（GET）、`/import`（POST）、`/export`（GET）、`/exportSelected`（POST）。
- 模板含 `送货单`、`送货明细` 两张数据表及填写说明。`送货单` 列：`单据标识*、送货单号、客户编号*、部门、送货日期*、版本号`；`送货明细` 列：`单据标识*、物料编号*、单位名称*、数量*、单价*、金额、备注、明细ID`。
- 单据标识是文件内的分组键，必须在主表唯一，明细必须引用主表已声明的标识。新增多张单据时使用不同标识，送货单号留空；系统生成正式编号。非空单号必须已存在且未审核，未知单号不作为新单创建。
- 日期填写 `YYYY-MM-DD`，按上海日期解释。客户和物料使用编号定位，单位使用名称；未知资料不自动创建。数量、单价支持0和最多4位小数，金额最多2位；金额留空由数量×单价计算，填写金额遵循录单页金额反算规则。
- 更新导入替换该单全部明细，未列出的明细会移除；版本号非空时必须与当前版本一致。导出包含版本号，建议保留以避免覆盖他人修改。已审核、已复审单据可导出但禁止导入覆盖。
- 导出填写可选的 `明细ID`，更新时建议保留，以便相同物料多行和行重排仍准确关联原明细及快照。ID必须属于该送货单；新增行和新建单据应留空，不能跨单据复用明细ID。
- 筛选导出使用当前筛选和排序的完整单据集合，不受当前页或勾选行限制；物料或明细备注筛选只决定入选哪些单据，入选单据的全部有效明细均导出。多选导出只接收已选择的送货单 ID，按选择顺序每张生成一个工作表，单据编号作为工作表名；详情页导出当前已保存版本，有未保存修改或保存进行中时禁用导出。多选及详情导出使用根目录 `a1.xlsx` 的嵌入副本 `server/resource/excel/delivery_template.xlsx`：8列，标题第1行，单号/客户/部门/日期第2行，第3行合并留白，第4行明细头，第5行起动态明细，末行金额合计；保留模板列宽、行高及首行/中间行/末行/合计各列原始样式，不保留示例数据。
- 多选导出上限100张；请求为 `POST /warehouse/delivery/exportSelected`，JSON `{ids:[number,...]}`。不存在、已删除或重复 ID 会返回 JSON 错误，不会静默漏单。
- 任何解析、引用、状态、版本或业务校验失败整文件回滚，返回工作表、行号、列及原因，不产生部分成功单据。编号和其他审计字段仍由后端维护。


## 错误响应

业务失败保留框架的 `code != 0` 与中文 `msg`，并在 `data` 中统一补充：

```json
{
  "errorCode": "VERSION_CONFLICT",
  "field": "version",
  "lineNo": 12,
  "currentVersion": 3,
  "errors": [{"sheet": "送货单", "row": 12, "column": "单价", "reason": "最多4位小数"}]
}
```

`field`、`lineNo`、`currentVersion` 与 `errors` 按错误类型可省略。计划中的 `errorCode` 枚举为：`VALIDATION_FAILED`、`DUPLICATE_VALUE`、`VERSION_CONFLICT`、`STATE_CONFLICT`、`REFERENCE_IN_USE`、`NOT_FOUND`、`FORBIDDEN`、`IMPORT_FAILED`、`NUMBER_EXHAUSTED`。不得向前端暴露数据库原始错误或 SQL。

导出成功时才返回具有正确 MIME 和 `Content-Disposition` 的 xlsx 流；失败仍返回上述标准 JSON，下载工具必须识别 JSON 错误而非保存为 xlsx。
## ORC训练 / 数据标注

所有端点位于 `/warehouse/ocr`。浏览器批量选择 JPEG、PNG、WebP，逐张校正方向、压缩后上传。框坐标基于实际存储的干净 JPEG，原点为左上角，单位为像素。支持手填或利用原 delivery/list 和 delivery/detail 选择历史明细。绑定后按名称、数量、单价顺序自动推进，允许一图多单和同一明细文字纠正，不改账务数据。

| 方法及路径 | 请求和响应 |
| --- | --- |
| GET list | page、pageSize、keyword，返回分页、canExport，每行含 ID、name、width、height、size、count、version |
| GET detail | id，返回图片元数据和 boxes，空框时可省略 boxes |
| POST upload | multipart 的 file 为 JPEG，长边至多 2560 像素、至多 2 MiB，返回图片元数据 |
| GET image | id，preview=true 读取带框预览。成功返回 JPEG |
| PUT save | id、version、boxes。每框包含 x、y、width、height、text、field。field 可为 name、quantity、unitPrice、custom。非自定义框可同时附 noteId、detailId。空数组清空，每张最多 300 框。返回新版本 |
| GET export | 省略 ids 导出所有已标注图片，独立于列表分页及查询。可传逗号分隔的至多 100 个图片 ID。成功流式返回一个 ZIP |

导出包中 images 为干净整图，annotations 为 W3C Web Annotation 数组，bindings 为标注及送货单明细引用，crops 为无损 PNG 切图。rec_gt.txt 使用相对路径、制表符、文本，每行对应一个框。训练时以解压目录为 data_dir，按原图 ID 划分训练和验证集。预览图不参与训练。浏览器支持文件写入 API 时直接写入磁盘，同源旧浏览器使用系统登录 Cookie，跨域旧浏览器回退到项目 Blob 下载。

### 图片列表管理

GET list 另返回 canUpload、canDelete。列表行通过 createdByName、updatedByName 显示用户昵称，缺失时使用 createdBy、updatedBy 编号。时间字段沿用框架 CreatedAt、UpdatedAt。批量上传逐张压缩并调用 POST upload，成功项不重复提交。

DELETE delete 的 JSON 请求体为 `{"items":[{"id":12,"version":2}]}`。单张和批量共用端点，1 到 100 项，不允许重复 ID。前端仅选当前页。版本冲突或缺失时整批回滚。成功后已删除记录退出列表、详情、图片读取和导出，关联送货单保持原状。
