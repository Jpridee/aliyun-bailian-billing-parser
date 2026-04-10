# aliyun-bill-parser

阿里云百炼大模型 Token 账单解析工具。

基于 Go 编写的命令行工具，用于解析阿里云百炼平台导出的 CSV 消费账单，生成按人员分组、费用排序的美化汇总报告。支持持久化累积数据、按天覆盖策略防止重复计费、处理后自动清理 CSV，适合通过 crontab 每日定时运行并推送到群机器人。

## 功能特性

- **CSV 账单解析**：自动解析阿里云百炼平台导出的消费明细 CSV 文件
- **人员映射**：通过映射文件将资源实例 ID 转换为可读的「项目名（人名）」格式
- **持久化累积**：使用 JSON 文件存储历史数据，支持跨天累积统计
- **按天覆盖策略**：同一天的数据以最新 CSV 为准，避免重复计费
- **美化输出**：生成移动端友好的 emoji 格式报告，按费用从高到低排序
- **自动清理**：处理完成后自动删除已解析的 CSV 文件（可通过参数保留）
- **灵活查询**：支持查看当天、指定日期或全部累积日期的账单
- **群机器人推送**：配合脚本可定时推送到云之家、钉钉、飞书等群机器人
- **跨平台编译**：纯 Go 实现，零依赖，支持 Linux / macOS / Windows

## 快速开始

### 安装

```bash
# 克隆仓库
git clone https://github.com/Jpridee/aliyun-bailian-billing-parser.git
cd aliyun-bailian-billing-parser

# 编译（当前平台）
go build -o bill-parser .

# 交叉编译 Linux amd64（在 Windows PowerShell 下）
$env:GOOS="linux"; $env:GOARCH="amd64"; go build -o bill-parser .

# 交叉编译 Linux amd64（在 macOS/Linux 下）
GOOS=linux GOARCH=amd64 go build -o bill-parser .
```

### 准备人员映射文件

复制示例文件并填入真实数据：

```bash
cp staff.example.txt 人员.txt
```

编辑 `人员.txt`，每行一条映射：

```
资源实例ID    项目名--人名
```

### 运行

```bash
# 使用示例 CSV 测试
./bill-parser -dir ./ -names ./staff.example.txt -keep-csv -date 2026-04-08

# 扫描 ./csv 目录，处理账单，输出当天数据
./bill-parser -dir ./csv

# 输出所有累积日期的汇总
./bill-parser -dir ./csv -all

# 指定查看某天的账单
./bill-parser -date 2026-04-08

# 调试：处理后保留 CSV 不删除
./bill-parser -dir ./csv -keep-csv
```

## 命令行参数

| 参数 | 类型 | 默认值 | 说明 |
|------|------|--------|------|
| `-dir` | string | `./` | CSV 文件扫描目录，程序会处理该目录下所有 `*.csv` 文件 |
| `-names` | string | `./人员.txt` | 人员映射文件路径 |
| `-output` | string | `./` | 汇总文件输出目录，文件名自动生成为 `账单汇总_YYYYMMDD.txt` |
| `-data` | string | `./bill_data.json` | 持久化 JSON 数据文件路径 |
| `-all` | bool | `false` | 输出全部累积日期的账单（默认仅输出当天） |
| `-date` | string | `""` | 指定查看日期，格式 `YYYY-MM-DD`（默认当天） |
| `-keep-csv` | bool | `false` | 调试用，处理后保留 CSV 文件不删除 |

> **注意**：Go flag 包使用单横杠 `-`，双横杠 `--` 也兼容。

## 人员映射文件格式

文件默认路径 `./人员.txt`，每行一条映射，资源实例 ID 与名称之间用 Tab 或空格分隔：

```
1000001	项目A--张三
1000002	项目B--李四
1000003	研发中心
1000004	项目C---王五
```

格式说明：
- **第一列**：阿里云百炼平台的资源实例 ID（数字）
- **第二列**：显示名称
  - `项目名--人名` → 输出时格式化为 `项目名（人名）`
  - `项目名---人名` → 同上（支持两个或三个 `-`）
  - 无 `--` 分隔 → 原样显示（适用于公共资源）

参考 `staff.example.txt` 获取完整示例。

## CSV 文件说明

### 来源

CSV 文件来自阿里云费用中心的「消费明细」导出功能：

1. 登录 [阿里云控制台](https://home.console.aliyun.com/)
2. 进入「费用与成本 → 账单管理 → 消费明细」
3. 筛选产品为「百炼」，选择目标日期范围
4. 点击「导出」下载 CSV 文件

也可以通过阿里云 OpenAPI 配置定时推送到指定目录。

### 列结构

程序依赖以下列（从第 0 列开始计数）：

| 列索引 | 内容 | 说明 |
|--------|------|------|
| 5 | 消费时间 | 格式 `YYYY-MM-DD`，用于按天分组 |
| 11 | 资产/资源实例ID | 用 `;` 分隔，第 1 段为资源 key，第 3 段为模型名 |
| 最后一列 | 优惠后金额 | 浮点数，实际计费金额 |

资产 ID 字段示例：`1000001;ws-abcdef1234;qwen-plus;context_0-32k_input_token;;0`
- `1000001` → 资源实例 key（用于人员映射）
- `qwen-plus` → 模型名称

## 输出格式示例

### 单日账单

```
📊 百炼大模型 · 4月8号账单
━━━━━━━━━━━━━━━━━━

👤 研发中心：💰 ¥156.80
📦 glm-5

👤 项目A（张三）：💰 ¥20.80
📦 qwen-plus

👤 项目B（李四）：💰 ¥3.20
📦 qwen3.5-plus

━━━━━━━━━━━━━━━━━━
💰 当日合计：¥180.80
```

### 使用 `-all` 时追加总合计

```
━━━━━━━━━━━━━━━━━━
📊 总合计
💰 累计费用：¥196.40
📅 统计天数：2 天
```

### 无数据时

```
📊 4月10号暂无账单数据
```

## 持久化数据

程序使用 `bill_data.json` 存储历史累积数据，结构为 `日期 → 资源key → {费用, 模型列表}`：

```json
{
  "2026-04-08": {
    "1000001": {
      "cost": 20.80,
      "models": ["qwen-plus"]
    },
    "1000003": {
      "cost": 156.80,
      "models": ["glm-5"]
    }
  }
}
```

同一天的数据以最新 CSV 为准（整体覆盖），不会重复计费。写入时使用临时文件 + rename 策略，防止数据损坏。

## 定时推送配置

### 1. 部署文件

```bash
mkdir -p /opt/bill-parser/csv

# 上传可执行文件、人员映射和推送脚本
cp bill-parser /opt/bill-parser/
cp 人员.txt /opt/bill-parser/
cp push_bill.sh /opt/bill-parser/
chmod +x /opt/bill-parser/bill-parser
chmod +x /opt/bill-parser/push_bill.sh
```

### 2. 修改推送脚本

编辑 `push_bill.sh`，修改以下配置：

```bash
WORK_DIR="/opt/bill-parser"                                    # 你的工作目录
WEBHOOK_URL="https://your-webhook-url/send?token=YOUR_TOKEN"   # 你的群机器人 Webhook
```

### 3. 配置 crontab

```bash
crontab -e
```

添加定时任务（每天上午 10:00 执行）：

```cron
0 10 * * * /opt/bill-parser/push_bill.sh >> /opt/bill-parser/cron.log 2>&1
```

CSV 文件需要定时推送到 `./csv` 目录（可通过阿里云 API 或其他方式），程序自动扫描处理。

## 工作流程

```
1. 加载人员映射文件 → 资源实例ID 到显示名称的映射
        ↓
2. 加载 bill_data.json → 历史累积数据（不存在则从空开始）
        ↓
3. 扫描指定目录下所有 *.csv 文件
        ↓
4. 逐个解析 CSV，按天覆盖策略合并到累积数据
   （同一天的数据以最新 CSV 为准）
        ↓
5. 保存更新后的 bill_data.json（先写 .tmp 再 rename，防损坏）
        ↓
6. 删除已处理的 CSV 文件（--keep-csv 可跳过此步）
        ↓
7. 生成汇总报告 → 输出到终端 + 写入 账单汇总_YYYYMMDD.txt
```

## 目录结构

```
aliyun-bill-parser/
├── main.go              # 主程序源码
├── go.mod               # Go 模块定义
├── push_bill.sh         # 定时推送脚本（需配置）
├── staff.example.txt    # 人员映射示例文件
├── sample.csv           # 示例 CSV 账单文件
├── .gitignore           # Git 忽略规则
├── LICENSE              # MIT 许可证
└── README.md            # 本文档
```

运行时自动生成：
```
├── bill_data.json       # 持久化累积数据
└── 账单汇总_YYYYMMDD.txt # 汇总报告
```

## License

[MIT](LICENSE)
