package cmd

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"time"
	"unicode"

	"bike-share-cli/internal/models"

	"github.com/spf13/cobra"
)

var (
	reportRegion   string
	reportFleet    string
	reportDays     int
	reportStart    string
	reportEnd      string
	reportOutput   string
	reportTopN     int
)

var reportCmd = &cobra.Command{
	Use:   "report",
	Short: "生成车队健康报告 (故障率/维护耗时统计)",
	Long: `report 子命令汇总指定区域或车队在一段时间内的故障记录，
输出格式化文本报告，包含故障率分布、平均维护耗时等关键指标，供站长汇报使用。`,
	RunE: runReport,
}

func init() {
	rootCmd.AddCommand(reportCmd)
	reportCmd.Flags().StringVarP(&reportRegion, "region", "r", "", "按区域筛选 (如 浦东-A)")
	reportCmd.Flags().StringVarP(&reportFleet, "fleet", "t", "", "按车队筛选 (如 F-003)")
	reportCmd.Flags().IntVarP(&reportDays, "days", "d", 7, "统计最近N天 (默认7天)")
	reportCmd.Flags().StringVar(&reportStart, "start", "", "自定义起始日期 (YYYY-MM-DD)")
	reportCmd.Flags().StringVar(&reportEnd, "end", "", "自定义结束日期 (YYYY-MM-DD)")
	reportCmd.Flags().StringVarP(&reportOutput, "output", "o", "", "输出到文件路径 (默认打印到终端)")
	reportCmd.Flags().IntVar(&reportTopN, "top", 5, "Top N 故障类型展示数量")
}

func runReport(cmd *cobra.Command, args []string) error {
	store, err := openStore()
	if err != nil {
		return err
	}
	defer store.Close()

	var start, end time.Time
	now := time.Now()
	if reportStart != "" && reportEnd != "" {
		start, err = time.ParseInLocation("2006-01-02", reportStart, time.Local)
		if err != nil {
			return fmt.Errorf("起始日期格式错误: %w", err)
		}
		end, err = time.ParseInLocation("2006-01-02", reportEnd, time.Local)
		if err != nil {
			return fmt.Errorf("结束日期格式错误: %w", err)
		}
		end = end.Add(23*time.Hour + 59*time.Minute + 59*time.Second)
	} else {
		end = now
		start = end.AddDate(0, 0, -reportDays+1)
		start = time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, time.Local)
	}

	records, err := store.QueryRecordsByRange(reportRegion, reportFleet, start, end)
	if err != nil {
		return err
	}

	report := buildReport(records, reportRegion, reportFleet, start, end)
	text := formatReport(report)

	if reportOutput != "" {
		if err := os.WriteFile(reportOutput, []byte(text), 0644); err != nil {
			return fmt.Errorf("写入报告文件失败: %w", err)
		}
		fmt.Printf("✓ 报告已生成: %s\n", reportOutput)
		return nil
	}
	fmt.Print(text)
	return nil
}

func buildReport(records []models.FaultRecord, region, fleet string, start, end time.Time) *models.HealthReport {
	report := &models.HealthReport{
		Region:         region,
		Fleet:          fleet,
		StartDate:      start,
		EndDate:        end,
		TotalRecords:   len(records),
		FaultBreakdown: make(map[models.FaultCode]int),
	}

	totalRepairTime := 0
	repairedWithTime := 0

	for _, r := range records {
		if r.Repaired {
			report.RepairedCount++
			if r.RepairTime > 0 {
				totalRepairTime += r.RepairTime
				repairedWithTime++
			}
		} else {
			report.PendingCount++
		}
		report.FaultBreakdown[r.FaultCode]++
	}

	report.TotalRepairTime = totalRepairTime
	if repairedWithTime > 0 {
		report.AvgRepairTime = float64(totalRepairTime) / float64(repairedWithTime)
	}

	var stats []models.FaultStat
	for code, count := range report.FaultBreakdown {
		ratio := 0.0
		if report.TotalRecords > 0 {
			ratio = float64(count) / float64(report.TotalRecords) * 100
		}
		stats = append(stats, models.FaultStat{
			Code:  code,
			Desc:  models.FaultDescriptions[code],
			Count: count,
			Ratio: ratio,
		})
	}
	sort.Slice(stats, func(i, j int) bool {
		return stats[i].Count > stats[j].Count
	})
	if len(stats) > reportTopN {
		stats = stats[:reportTopN]
	}
	report.TopFaults = stats

	return report
}

func formatReport(r *models.HealthReport) string {
	var out string
	out += "\n"
	out += "╔══════════════════════════════════════════════════════════════════════════════╗\n"
	out += "║                      共享单车运维 · 车队健康周报                            ║\n"
	out += "╠══════════════════════════════════════════════════════════════════════════════╣\n"

	scope := "全部区域"
	if r.Region != "" {
		scope = "区域: " + r.Region
	}
	if r.Fleet != "" {
		scope += " | 车队: " + r.Fleet
	}
	scopePadded := scope + strings.Repeat(" ", maxInt(0, 66-displayWidth(scope)))
	out += fmt.Sprintf("║ 统计范围: %s ║\n", scopePadded)
	dateRange := fmt.Sprintf("%s 至 %s", r.StartDate.Format("2006-01-02"), r.EndDate.Format("2006-01-02"))
	datePadded := dateRange + strings.Repeat(" ", maxInt(0, 56-displayWidth(dateRange)))
	out += fmt.Sprintf("║ 时间区间: %s                        ║\n", datePadded)
	days := int(r.EndDate.Sub(r.StartDate).Hours()/24) + 1
	out += fmt.Sprintf("║ 统计天数: %-3d 天                                                          ║\n", days)
	out += "╠══════════════════════════════════════════════════════════════════════════════╣\n"
	out += "║                           核心指标概览                                       ║\n"
	out += "╠════════════════════════╤═════════════════════════════════════════════════════╣\n"
	out += fmt.Sprintf("║ 故障记录总数           │ %-3d 条                                            ║\n", r.TotalRecords)
	out += fmt.Sprintf("║ 日均故障数             │ %.1f 条/天                                         ║\n", float64(r.TotalRecords)/float64(days))
	out += fmt.Sprintf("║ 已修复 / 待处理        │ %-3d / %-3d (修复率: %s)                   ║\n",
		r.RepairedCount, r.PendingCount, repairRate(r))
	out += fmt.Sprintf("║ 累计维护工时           │ %-3d 分钟 (约 %.1f 小时)                           ║\n",
		r.TotalRepairTime, float64(r.TotalRepairTime)/60)
	out += fmt.Sprintf("║ 单次平均维护耗时       │ %.1f 分钟/次                                       ║\n", r.AvgRepairTime)
	out += "╠════════════════════════╧═════════════════════════════════════════════════════╣\n"
	out += "║                        Top 故障类型分布 (按数量降序)                        ║\n"
	out += "╠══════════════════════════════════════════════════════════════════════════════╣\n"
	out += "║  排名  故障类型            数量      占比      可视化                        ║\n"
	out += "║ ────── ────────────────── ───────── ───────── ─────────────────────────────║\n"

	for i, stat := range r.TopFaults {
		barLen := int(stat.Ratio / 5)
		bar := ""
		for j := 0; j < barLen; j++ {
			bar += "█"
		}
		rankStr := fmt.Sprintf("%d", i+1)
		descDisp := truncateDisplay(stat.Desc, 18)
		descPadded := descDisp + strings.Repeat(" ", maxInt(0, 18-displayWidth(descDisp)))
		countStr := fmt.Sprintf("%d", stat.Count)
		countPadded := strings.Repeat(" ", maxInt(0, 5-len(countStr))) + countStr
		ratioStr := fmt.Sprintf("%.1f%%", stat.Ratio)
		ratioPadded := strings.Repeat(" ", maxInt(0, 7-len(ratioStr))) + ratioStr
		barPadded := bar + strings.Repeat(" ", maxInt(0, 29-displayWidth(bar)))
		out += fmt.Sprintf("║  %s  %s  %s     %s    %s║\n",
			padRight(rankStr, 4), descPadded, countPadded, ratioPadded, barPadded)
	}

	if len(r.TopFaults) == 0 {
		out += "║  (无数据)                                                                  ║\n"
	}

	out += "╠══════════════════════════════════════════════════════════════════════════════╣\n"
	out += "║                        站长建议与改进方向                                    ║\n"
	out += "╠══════════════════════════════════════════════════════════════════════════════╣\n"

	suggestions := generateSuggestions(r)
	for _, s := range suggestions {
		wrapped := wrapTextByDisplay(s, 74)
		for i, line := range wrapped {
			prefix := "║ • "
			if i > 0 {
				prefix = "║   "
			}
			linePadded := line + strings.Repeat(" ", maxInt(0, 76-displayWidth(line)))
			out += fmt.Sprintf("%s%s║\n", prefix, linePadded)
		}
	}
	if len(suggestions) == 0 {
		noDataMsg := "数据量不足，暂无法生成建议。请继续积累运维数据。"
		padded := noDataMsg + strings.Repeat(" ", maxInt(0, 75-displayWidth(noDataMsg)))
		out += fmt.Sprintf("║  %s║\n", padded)
	}

	out += "╠══════════════════════════════════════════════════════════════════════════════╣\n"
	genTime := time.Now().Format("2006-01-02 15:04:05")
	genTimePadded := genTime + strings.Repeat(" ", maxInt(0, 62-len(genTime)))
	out += fmt.Sprintf("║  报告生成时间: %s ║\n", genTimePadded)
	out += "║  工具版本: bikeops v1.0.0                                                    ║\n"
	out += "╚══════════════════════════════════════════════════════════════════════════════╝\n"
	out += "\n"
	return out
}

func repairRate(r *models.HealthReport) string {
	if r.TotalRecords == 0 {
		return "N/A"
	}
	rate := float64(r.RepairedCount) / float64(r.TotalRecords) * 100
	return fmt.Sprintf("%.1f%%", rate)
}

func generateSuggestions(r *models.HealthReport) []string {
	var s []string
	if r.TotalRecords == 0 {
		return s
	}

	if len(r.TopFaults) > 0 {
		top := r.TopFaults[0]
		switch top.Code {
		case models.FaultTireFlat:
			s = append(s, fmt.Sprintf("轮胎漏气占比最高(%.1f%%)，建议增加流动补胎点，检查轮胎老化批次并集中更换。", top.Ratio))
		case models.FaultChainDropped:
			s = append(s, fmt.Sprintf("链条脱落占比%.1f%%，建议巡检时增加张紧度检查，评估更换链条批次。", top.Ratio))
		case models.FaultBrakeFailure:
			s = append(s, fmt.Sprintf("刹车失灵占比%.1f%%，属安全隐患，建议提高刹车检查频次并专项修复。", top.Ratio))
		case models.FaultBatteryLow:
			s = append(s, fmt.Sprintf("电量不足占比%.1f%%，建议优化换电调度路线，增加换电频次。", top.Ratio))
		default:
			s = append(s, fmt.Sprintf("头号故障类型为%s(%.1f%%)，建议针对性排查原因并制定预防方案。", top.Desc, top.Ratio))
		}
	}

	if r.AvgRepairTime > 20 {
		s = append(s, fmt.Sprintf("平均维护耗时%.1f分钟偏高，建议优化维修工具配置，增加常用备件随身携带量。", r.AvgRepairTime))
	} else if r.AvgRepairTime > 0 && r.AvgRepairTime < 10 {
		s = append(s, fmt.Sprintf("平均维护耗时%.1f分钟，效率优秀，可总结优秀经验并在车队推广。", r.AvgRepairTime))
	}

	if r.PendingCount > r.RepairedCount && r.TotalRecords > 5 {
		s = append(s, fmt.Sprintf("待处理故障(%d)超过已修复(%d)，建议增派运维人手或优先处理高优先级故障。", r.PendingCount, r.RepairedCount))
	}

	repairRateVal := 0.0
	if r.TotalRecords > 0 {
		repairRateVal = float64(r.RepairedCount) / float64(r.TotalRecords) * 100
	}
	if repairRateVal > 0 && repairRateVal < 60 && r.TotalRecords > 3 {
		s = append(s, fmt.Sprintf("修复率仅%.1f%%，建议加强运维闭环管理，确保每条故障都有明确处理结果。", repairRateVal))
	} else if repairRateVal >= 90 {
		s = append(s, "修复率表现优秀(≥90%)，运维闭环管理到位，请继续保持。")
	}

	if r.TotalRecords > 20 && r.Region != "" {
		s = append(s, fmt.Sprintf("本期故障总量%d条，建议与历史同期数据对比，分析趋势变化，提前调配资源。", r.TotalRecords))
	}
	return s
}

func wrapText(s string, width int) []string {
	var lines []string
	runes := []rune(s)
	for len(runes) > width {
		split := width
		for i := width; i > width-10 && i > 0; i-- {
			if runes[i] == ' ' || runes[i] == '，' || runes[i] == '。' || runes[i] == '、' {
				split = i + 1
				break
			}
		}
		lines = append(lines, string(runes[:split]))
		runes = runes[split:]
	}
	if len(runes) > 0 {
		lines = append(lines, string(runes))
	}
	return lines
}

func wrapTextByDisplay(s string, maxDisplayWidth int) []string {
	var lines []string
	runes := []rune(s)
	for len(runes) > 0 {
		curW := 0
		splitIdx := len(runes)
		lastBreak := -1
		for i, r := range runes {
			rw := 1
			if unicode.Is(unicode.Han, r) {
				rw = 2
			}
			if curW+rw > maxDisplayWidth {
				if lastBreak >= 0 {
					splitIdx = lastBreak + 1
				} else {
					splitIdx = i
				}
				break
			}
			if r == ' ' || r == '，' || r == '。' || r == '、' || r == '；' {
				lastBreak = i
			}
			curW += rw
		}
		if splitIdx <= 0 {
			splitIdx = 1
		}
		lines = append(lines, string(runes[:splitIdx]))
		if splitIdx >= len(runes) {
			break
		}
		runes = runes[splitIdx:]
	}
	return lines
}
