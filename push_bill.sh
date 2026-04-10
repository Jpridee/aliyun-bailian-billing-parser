#!/bin/bash
# 账单解析 + 群机器人推送脚本
#
# 使用前请修改以下配置：
#   WORK_DIR   - 你的工作目录（存放 bill-parser 可执行文件和数据文件的目录）
#   WEBHOOK_URL - 群机器人 Webhook 地址（支持云之家、钉钉、飞书、企业微信等）
#
# 用法: ./push_bill.sh
# crontab 示例: 0 10 * * * /path/to/your/workdir/push_bill.sh >> /path/to/your/workdir/cron.log 2>&1

# ========== 配置区域（请根据实际情况修改）==========
WORK_DIR="/path/to/your/workdir"
WEBHOOK_URL="https://your-webhook-url/send?token=YOUR_TOKEN"
# ==================================================

cd "$WORK_DIR" || exit 1

echo "[$(date '+%Y-%m-%d %H:%M:%S')] 开始执行账单处理..."

# 1. 运行 bill-parser 处理 CSV（默认仅当天）
./bill-parser -dir ./csv

# 2. 读取今天的汇总文件
TODAY=$(date '+%Y%m%d')
BILL_FILE="./账单汇总_${TODAY}.txt"

if [ ! -f "$BILL_FILE" ]; then
    echo "[$(date '+%Y-%m-%d %H:%M:%S')] 未找到今日汇总文件: $BILL_FILE，跳过推送"
    exit 0
fi

CONTENT=$(cat "$BILL_FILE")

if [ -z "$CONTENT" ]; then
    echo "[$(date '+%Y-%m-%d %H:%M:%S')] 汇总内容为空，跳过推送"
    exit 0
fi

# 3. 用 python3 安全转义 JSON 并推送
#    如果服务器没有 python3，可改用 curl + jq 等方式
python3 -c "
import json, urllib.request, sys

content = open('$BILL_FILE', 'r', encoding='utf-8').read().strip()
data = json.dumps({'content': content}).encode('utf-8')
req = urllib.request.Request(
    '$WEBHOOK_URL',
    data=data,
    headers={'Content-Type': 'application/json;charset=utf-8'},
    method='POST'
)
try:
    resp = urllib.request.urlopen(req, timeout=10)
    body = resp.read().decode('utf-8')
    print(f'[推送结果] HTTP {resp.status}: {body}')
except Exception as e:
    print(f'[推送失败] {e}', file=sys.stderr)
    sys.exit(1)
"

echo "[$(date '+%Y-%m-%d %H:%M:%S')] 完成"
