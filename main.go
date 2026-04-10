package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// KeyData 持久化存储的单个 key 数据
type KeyData struct {
	Cost   float64  `json:"cost"`
	Models []string `json:"models"`
}

// BillData 持久化存储结构: date -> key -> KeyData
type BillData map[string]map[string]*KeyData

func main() {
	dir := flag.String("dir", "./", "工作目录，扫描其中所有 .csv 文件")
	namesPath := flag.String("names", "./人员.txt", "人员映射文件路径")
	outputDir := flag.String("output", "./", "汇总输出目录")
	dataPath := flag.String("data", "./bill_data.json", "持久化JSON文件路径")
	allDates := flag.Bool("all", false, "输出全部日期（默认仅当天）")
	dateStr := flag.String("date", "", "指定日期，格式 YYYY-MM-DD（默认当天）")
	keepCSV := flag.Bool("keep-csv", false, "调试用，处理后不删除CSV")
	flag.Parse()

	// 加载人员映射
	keyNameMap := loadKeyNameMap(*namesPath)

	// 加载已有持久化数据
	billData := loadBillData(*dataPath)

	// 扫描目录下所有 CSV 文件
	csvFiles := scanCSVFiles(*dir)

	// 逐个解析 CSV，合并到持久化数据（按天覆盖策略）
	for _, csvFile := range csvFiles {
		fmt.Printf("正在处理: %s\n", csvFile)
		newDayData := parseCSV(csvFile)
		// 按天覆盖：新CSV中包含某天的数据 → 该天数据整体替换
		for date, keys := range newDayData {
			billData[date] = keys
		}
	}

	// 保存持久化数据（先写临时文件再 rename）
	if len(csvFiles) > 0 {
		if err := saveBillData(*dataPath, billData); err != nil {
			fmt.Fprintf(os.Stderr, "保存持久化数据失败: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("持久化数据已保存到: %s\n", *dataPath)

		// 删除已处理的 CSV 文件（除非 --keep-csv）
		if !*keepCSV {
			for _, csvFile := range csvFiles {
				if err := os.Remove(csvFile); err != nil {
					fmt.Fprintf(os.Stderr, "删除CSV文件失败: %s: %v\n", csvFile, err)
				} else {
					fmt.Printf("已删除: %s\n", csvFile)
				}
			}
		}
	}

	// 从全量持久化数据构建 dateGroups 用于输出
	type entryInfo struct {
		key    string
		cost   float64
		models []string
	}
	dateGroups := make(map[string][]entryInfo)
	for date, keys := range billData {
		for key, kd := range keys {
			models := make([]string, len(kd.Models))
			copy(models, kd.Models)
			sort.Strings(models)
			dateGroups[date] = append(dateGroups[date], entryInfo{
				key:    key,
				cost:   kd.Cost,
				models: models,
			})
		}
	}

	// 确定要输出的日期
	today := time.Now()
	todayStr := today.Format("2006-01-02")
	// 确定目标日期
	targetDate := todayStr
	if *dateStr != "" {
		// 校验日期格式
		if _, err := time.Parse("2006-01-02", *dateStr); err != nil {
			fmt.Fprintf(os.Stderr, "日期格式错误: %s，请使用 YYYY-MM-DD 格式\n", *dateStr)
			os.Exit(1)
		}
		targetDate = *dateStr
	}
	var sortedDates []string
	if *allDates {
		for d := range dateGroups {
			sortedDates = append(sortedDates, d)
		}
		sort.Strings(sortedDates)
	} else {
		if _, ok := dateGroups[targetDate]; ok {
			sortedDates = []string{targetDate}
		}
	}

	// 生成汇总输出（移动端友好格式）
	sep := "━━━━━━━━━━━━━━━━━━"

	var lines []string
	grandTotal := 0.0

	if len(sortedDates) == 0 && !*allDates {
		tp := strings.Split(targetDate, "-")
		tm, _ := strconv.Atoi(tp[1])
		td, _ := strconv.Atoi(tp[2])
		lines = append(lines, fmt.Sprintf("📊 %d月%d号暂无账单数据", tm, td))
	} else {
		for i, date := range sortedDates {
			dateParts := strings.Split(date, "-")
			month, _ := strconv.Atoi(dateParts[1])
			day, _ := strconv.Atoi(dateParts[2])

			entries := dateGroups[date]
			// 构造显示条目
			type displayEntry struct {
				name   string
				cost   float64
				models []string
			}
			var displayEntries []displayEntry
			for _, e := range entries {
				displayName := e.key
				if name, ok := keyNameMap[e.key]; ok {
					displayName = name
				}
				displayEntries = append(displayEntries, displayEntry{
					name:   displayName,
					cost:   e.cost,
					models: e.models,
				})
			}
			// 按费用从高到低，同费用按名称排序
			sort.Slice(displayEntries, func(a, b int) bool {
				if displayEntries[a].cost != displayEntries[b].cost {
					return displayEntries[a].cost > displayEntries[b].cost
				}
				return displayEntries[a].name < displayEntries[b].name
			})

			dayTotal := 0.0
			for _, e := range displayEntries {
				dayTotal += e.cost
			}
			grandTotal += dayTotal

			if i > 0 {
				lines = append(lines, "", "")
			}
			lines = append(lines, fmt.Sprintf("📊 百炼大模型 · %d月%d号账单", month, day))
			lines = append(lines, sep)
			lines = append(lines, "")

			for j, e := range displayEntries {
				formattedName := formatName(e.name)
				lines = append(lines, fmt.Sprintf("👤 %s：💰 ¥%.2f", formattedName, e.cost))
				lines = append(lines, fmt.Sprintf("📦 %s", strings.Join(e.models, ", ")))
				if j < len(displayEntries)-1 {
					lines = append(lines, "")
				}
			}

			lines = append(lines, "")
			lines = append(lines, sep)
			lines = append(lines, fmt.Sprintf("💰 当日合计：¥%.2f", dayTotal))
		}

		if *allDates && len(sortedDates) > 1 {
			lines = append(lines, "", "")
			lines = append(lines, sep)
			lines = append(lines, "📊 总合计")
			lines = append(lines, fmt.Sprintf("💰 累计费用：¥%.2f", grandTotal))
			lines = append(lines, fmt.Sprintf("📅 统计天数：%d 天", len(sortedDates)))
		}
	}

	result := strings.Join(lines, "\n")
	fmt.Println(result)

	// 输出文件名带当天日期
	outFileName := fmt.Sprintf("账单汇总_%s.txt", today.Format("20060102"))
	outFilePath := filepath.Join(*outputDir, outFileName)
	if err := os.WriteFile(outFilePath, []byte(result), 0644); err != nil {
		fmt.Fprintf(os.Stderr, "写入文件失败: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("\n已保存到: %s\n", outFilePath)
}

// formatName 将 "项目名--人名" 或 "项目名---人名" 格式化为 "项目名（人名）"
func formatName(name string) string {
	idx := strings.Index(name, "--")
	if idx < 0 {
		return name
	}
	project := name[:idx]
	// 跳过所有连续的 '-'
	rest := strings.TrimLeft(name[idx:], "-")
	if project == "" || rest == "" {
		return name
	}
	return project + "（" + rest + "）"
}

// loadBillData 从JSON文件加载持久化数据
func loadBillData(path string) BillData {
	data := make(BillData)
	raw, err := os.ReadFile(path)
	if err != nil {
		// 文件不存在，返回空map
		return data
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		fmt.Fprintf(os.Stderr, "解析持久化数据失败: %v，将使用空数据\n", err)
		return make(BillData)
	}
	return data
}

// saveBillData 安全写入持久化数据（先写临时文件再rename）
func saveBillData(path string, data BillData) error {
	raw, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化JSON失败: %w", err)
	}
	tmpPath := path + ".tmp"
	if err := os.WriteFile(tmpPath, raw, 0644); err != nil {
		return fmt.Errorf("写入临时文件失败: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("重命名临时文件失败: %w", err)
	}
	return nil
}

// scanCSVFiles 扫描目录下所有 .csv 文件
func scanCSVFiles(dir string) []string {
	pattern := filepath.Join(dir, "*.csv")
	matches, err := filepath.Glob(pattern)
	if err != nil {
		fmt.Fprintf(os.Stderr, "扫描CSV文件失败: %v\n", err)
		return nil
	}
	sort.Strings(matches)
	return matches
}

// parseCSV 解析单个CSV文件，返回按天分组的数据
func parseCSV(csvPath string) map[string]map[string]*KeyData {
	rows := readCSV(csvPath)
	if len(rows) < 2 {
		return nil
	}
	data := rows[1:] // 跳过表头

	// 按 (date, key) 聚合
	type groupKey struct {
		date string
		key  string
	}
	type groupVal struct {
		cost   float64
		models map[string]bool
	}
	group := make(map[groupKey]*groupVal)

	for _, row := range data {
		if len(row) < 12 {
			continue
		}
		date := row[5]
		assetID := row[11]
		costStr := row[len(row)-1]
		cost, err := strconv.ParseFloat(costStr, 64)
		if err != nil {
			continue
		}
		parts := strings.Split(assetID, ";")
		key := parts[0]
		model := ""
		if len(parts) > 2 {
			model = parts[2]
		}
		gk := groupKey{date: date, key: key}
		if _, ok := group[gk]; !ok {
			group[gk] = &groupVal{models: make(map[string]bool)}
		}
		group[gk].cost += cost
		if model != "" {
			group[gk].models[model] = true
		}
	}

	// 转换为持久化结构
	result := make(map[string]map[string]*KeyData)
	for gk, gv := range group {
		if result[gk.date] == nil {
			result[gk.date] = make(map[string]*KeyData)
		}
		var models []string
		for m := range gv.models {
			models = append(models, m)
		}
		sort.Strings(models)
		result[gk.date][gk.key] = &KeyData{
			Cost:   gv.cost,
			Models: models,
		}
	}
	return result
}

// centerText 将文本居中到指定宽度（按rune数计算，与Python str.center()行为一致）
func centerText(s string, width int) string {
	runeCount := len([]rune(s))
	if runeCount >= width {
		return s
	}
	totalPad := width - runeCount
	leftPad := totalPad / 2
	rightPad := totalPad - leftPad
	return strings.Repeat(" ", leftPad) + s + strings.Repeat(" ", rightPad)
}

// loadKeyNameMap 从人员文件加载 key->name 映射
func loadKeyNameMap(path string) map[string]string {
	mapping := make(map[string]string)
	data, err := os.ReadFile(path)
	if err != nil {
		return mapping
	}
	// 去除BOM
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	content := string(data)
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) >= 2 {
			mapping[fields[0]] = strings.Join(fields[1:], " ")
		}
	}
	return mapping
}

// readCSV 读取CSV文件，自动去除BOM
func readCSV(csvPath string) [][]string {
	data, err := os.ReadFile(csvPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "读取CSV文件失败: %v\n", err)
		return nil
	}
	// 去除BOM
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	reader := csv.NewReader(bytes.NewReader(data))
	reader.LazyQuotes = true
	var rows [][]string
	for {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "解析CSV行失败: %v\n", err)
			continue
		}
		rows = append(rows, record)
	}
	return rows
}

