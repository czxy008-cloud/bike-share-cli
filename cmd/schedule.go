package cmd

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"sort"
	"strings"
	"time"

	"bike-share-cli/internal/models"

	"github.com/spf13/cobra"
)

var (
	scheduleFile string
	scheduleStartLat float64
	scheduleStartLon float64
	scheduleBrief bool
)

var scheduleCmd = &cobra.Command{
	Use:   "schedule",
	Short: "解析调度任务并规划最优巡检路线",
	Long: `schedule 子命令读取云端下发的调度任务JSON文件，
使用最近邻贪心算法规划最优巡检路线，并在终端打印关键节点导航信息。`,
	RunE: runSchedule,
}

func init() {
	rootCmd.AddCommand(scheduleCmd)
	scheduleCmd.Flags().StringVarP(&scheduleFile, "file", "f", "", "调度任务JSON文件路径")
	scheduleCmd.Flags().Float64Var(&scheduleStartLat, "start-lat", 0, "出发点GPS纬度 (默认使用第一个检查点)")
	scheduleCmd.Flags().Float64Var(&scheduleStartLon, "start-lon", 0, "出发点GPS经度 (默认使用第一个检查点)")
	scheduleCmd.Flags().BoolVarP(&scheduleBrief, "brief", "b", false, "仅打印简要路线概览")
}

func runSchedule(cmd *cobra.Command, args []string) error {
	if scheduleFile == "" {
		return fmt.Errorf("请通过 --file 指定调度任务JSON文件路径")
	}
	data, err := os.ReadFile(scheduleFile)
	if err != nil {
		return fmt.Errorf("读取文件失败: %w", err)
	}
	var task models.ScheduleTask
	if err := json.Unmarshal(data, &task); err != nil {
		return fmt.Errorf("解析JSON失败: %w", err)
	}
	if len(task.Checkpoints) == 0 {
		return fmt.Errorf("调度任务中没有检查点")
	}

	waypoints := planRoute(task.Checkpoints, scheduleStartLat, scheduleStartLon)

	printScheduleHeader(task)

	if scheduleBrief {
		printRouteBrief(task, waypoints)
	} else {
		printRouteDetail(task, waypoints)
	}
	return nil
}

func haversine(lat1, lon1, lat2, lon2 float64) float64 {
	const R = 6371.0
	p1 := lat1 * math.Pi / 180
	p2 := lat2 * math.Pi / 180
	dp := (lat2 - lat1) * math.Pi / 180
	dl := (lon2 - lon1) * math.Pi / 180
	a := math.Sin(dp/2)*math.Sin(dp/2) +
		math.Cos(p1)*math.Cos(p2)*math.Sin(dl/2)*math.Sin(dl/2)
	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
	return R * c
}

func planRoute(checkpoints []models.Checkpoint, startLat, startLon float64) []models.RouteWaypoint {
	n := len(checkpoints)
	visited := make([]bool, n)
	result := make([]models.RouteWaypoint, 0, n)

	curLat, curLon := startLat, startLon
	if curLat == 0 && curLon == 0 && n > 0 {
		curLat = checkpoints[0].Latitude
		curLon = checkpoints[0].Longitude
	}

	totalBikes := 0
	for _, cp := range checkpoints {
		totalBikes += cp.BikeCount
	}
	avgSpeed := 12.0

	for i := 0; i < n; i++ {
		bestIdx := -1
		bestDist := math.MaxFloat64
		for j := 0; j < n; j++ {
			if visited[j] {
				continue
			}
			d := haversine(curLat, curLon, checkpoints[j].Latitude, checkpoints[j].Longitude)
			score := d - float64(checkpoints[j].BikeCount)*0.05
			if score < bestDist {
				bestDist = score
				bestIdx = j
			}
		}
		if bestIdx == -1 {
			break
		}
		visited[bestIdx] = true
		cp := checkpoints[bestIdx]
		actualDist := haversine(curLat, curLon, cp.Latitude, cp.Longitude)
		minutes := int(actualDist / avgSpeed * 60)
		if minutes < 1 {
			minutes = 1
		}
		minutes += cp.BikeCount * 3
		eta := time.Duration(time.Duration(minutes) * time.Minute)

		result = append(result, models.RouteWaypoint{
			Order:      i + 1,
			Checkpoint: cp,
			Distance:   actualDist,
			ETA:        formatDuration(eta),
		})
		curLat = cp.Latitude
		curLon = cp.Longitude
	}
	return result
}

func formatDuration(d time.Duration) string {
	m := int(d.Minutes())
	h := m / 60
	m = m % 60
	if h > 0 {
		return fmt.Sprintf("%dh%dm", h, m)
	}
	return fmt.Sprintf("%dm", m)
}

func printScheduleHeader(task models.ScheduleTask) {
	fmt.Println()
	fmt.Println("╔══════════════════════════════════════════════════════════════════════╗")
	fmt.Println("║                        🚲  调度任务 · 路线规划                       ║")
	fmt.Println("╠══════════════════════════════════════════════════════════════════════╣")
	priorityStr := fmt.Sprintf("P%d", task.Priority)
	fmt.Printf("║ 任务编号: %-56s ║\n", task.TaskID)
	fmt.Printf("║ 任务标题: %-56s ║\n", task.Title)
	fmt.Printf("║ 负责人员: %-20s  区域: %-16s 优先级: %-6s ║\n", task.AssignedTo, task.Region, priorityStr)
	fmt.Printf("║ 截止时间: %-56s ║\n", task.Deadline)
	fmt.Printf("║ 检查点数: %-3d 个                                                ║\n", len(task.Checkpoints))
	fmt.Println("╚══════════════════════════════════════════════════════════════════════╝")
	fmt.Println()
}

func printRouteBrief(task models.ScheduleTask, waypoints []models.RouteWaypoint) {
	totalDist := 0.0
	totalBikes := 0
	var totalMin int
	for _, w := range waypoints {
		totalDist += w.Distance
		totalBikes += w.Checkpoint.BikeCount
		d, _ := time.ParseDuration(w.ETA)
		totalMin += int(d.Minutes())
	}
	fmt.Println("┌──────────────────────────────────────────────────────────────────────┐")
	fmt.Println("│                        📍 巡检路线概览                               │")
	fmt.Println("├──────────────┬───────────────────────────────────────────────────────┤")
	fmt.Printf("│ 检查点总数   │ %-3d 个                                             │\n", len(waypoints))
	fmt.Printf("│ 涉及车辆数   │ %-3d 辆                                             │\n", totalBikes)
	fmt.Printf("│ 总路程       │ %.2f km                                             │\n", totalDist)
	fmt.Printf("│ 预计总耗时   │ %02dh%02dm                                             │\n", totalMin/60, totalMin%60)
	fmt.Println("├──────────────┴───────────────────────────────────────────────────────┤")
	fmt.Println("│ 巡检顺序:                                                           │")
	for i, w := range waypoints {
		arrow := "→"
		if i == 0 {
			arrow = " "
		}
		nameDisp := truncateDisplay(w.Checkpoint.Name, 44)
		fmt.Printf("│   %s 【%d】%s (%d辆)%s│\n",
			arrow, w.Order, nameDisp, w.Checkpoint.BikeCount,
			strings.Repeat(" ", maxInt(0, 44-displayWidth(nameDisp))))
	}
	fmt.Println("└──────────────────────────────────────────────────────────────────────┘")
}

func printRouteDetail(task models.ScheduleTask, waypoints []models.RouteWaypoint) {
	totalDist := 0.0
	for i, w := range waypoints {
		totalDist += w.Distance
		if i > 0 {
			fmt.Println("          │")
			fmt.Printf("          ├── 距离: %.2f km | 预计: %s\n", w.Distance, w.ETA)
			fmt.Println("          ▼")
		}
		fmt.Printf("╭──────────────────────────────────────────────────────────────────────╮\n")
		fmt.Printf("│ 【站点 %d】%s\n", w.Order, w.Checkpoint.Name)
		fmt.Printf("├──────────────────────────────────────────────────────────────────────┤\n")
		fmt.Printf("│  📍 地址:    %s\n", w.Checkpoint.Address)
		fmt.Printf("│  🌐 坐标:    (%.4f, %.4f)\n", w.Checkpoint.Latitude, w.Checkpoint.Longitude)
		fmt.Printf("│  🚲 待处理:  %d 辆\n", w.Checkpoint.BikeCount)
		if len(w.Checkpoint.Tasks) > 0 {
			fmt.Printf("│  📋 任务:    \n")
			for _, t := range w.Checkpoint.Tasks {
				fmt.Printf("│     ▸ %s\n", t)
			}
		}
		if w.Checkpoint.Note != "" {
			fmt.Printf("│  📝 备注:    %s\n", w.Checkpoint.Note)
		}
		fmt.Printf("╰──────────────────────────────────────────────────────────────────────╯\n")
	}

	fmt.Println()
	fmt.Println("┌──────────────────────────────────────────────────────────────────────┐")
	fmt.Println("│  📊 路线统计                                                          │")
	fmt.Println("├───────────────────────┬──────────────────────────────────────────────┤")

	sort.Slice(waypoints, func(i, j int) bool {
		return waypoints[i].Checkpoint.BikeCount > waypoints[j].Checkpoint.BikeCount
	})

	topIdx := 0
	if len(waypoints) > 0 {
		topName := truncateDisplay(waypoints[topIdx].Checkpoint.Name, 50)
		padCount := maxInt(0, 50-displayWidth(topName))
		fmt.Printf("│ 重点站点(车辆最多)    │ %s (%d辆)%s│\n",
			topName, waypoints[topIdx].Checkpoint.BikeCount, strings.Repeat(" ", padCount))
	}
	fmt.Printf("│ 巡检站点总数         │ %-3d 个                                     │\n", len(waypoints))
	fmt.Printf("│ 累计路程             │ %.2f km                                     │\n", totalDist)
	fmt.Println("└───────────────────────┴──────────────────────────────────────────────┘")
	fmt.Println()
	fmt.Println("💡 提示: 记录请使用 bikeops record 命令录入，网络恢复后同步云端。")
}
