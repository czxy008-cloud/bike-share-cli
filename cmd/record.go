package cmd

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"

	"bike-share-cli/internal/db"
	"bike-share-cli/internal/models"

	"github.com/spf13/cobra"
)

var (
	recordBikeID     string
	recordFaultCode  string
	recordLat        float64
	recordLon        float64
	recordRegion     string
	recordFleet      string
	recordRepairAct  string
	recordRepairTime int
	recordRepaired   bool
	recordList       bool
	recordListLimit  int
	recordUnsynced   bool
	recordSyncMark   string
	recordInteractive bool
)

var faultCodeList = []models.FaultCode{
	models.FaultChainDropped,
	models.FaultBrakeFailure,
	models.FaultTireFlat,
	models.FaultBatteryLow,
	models.FaultLockMalfunc,
	models.FaultSeatDamage,
	models.FaultHandlebarMis,
	models.FaultPedalDamage,
	models.FaultLightBroken,
	models.FaultOther,
}

var recordCmd = &cobra.Command{
	Use:   "record",
	Short: "离线录入与查询单车故障记录",
	Long: `record 子命令用于在无网环境下录入单车故障，数据暂存于本地SQLite队列。
支持交互式录入、命令行参数快速录入、列表查询与同步状态标记。`,
	RunE: runRecord,
}

func init() {
	rootCmd.AddCommand(recordCmd)

	recordCmd.Flags().StringVarP(&recordBikeID, "bike", "b", "", "单车编号 (如 BK-2024-08817)")
	recordCmd.Flags().StringVarP(&recordFaultCode, "fault", "f", "", "故障码 (输入 list 查看所有可用故障码)")
	recordCmd.Flags().Float64Var(&recordLat, "lat", 0, "GPS 纬度")
	recordCmd.Flags().Float64Var(&recordLon, "lon", 0, "GPS 经度")
	recordCmd.Flags().StringVarP(&recordRegion, "region", "r", "", "所属区域")
	recordCmd.Flags().StringVarP(&recordFleet, "fleet", "t", "", "所属车队编号")
	recordCmd.Flags().StringVarP(&recordRepairAct, "action", "a", "", "修复措施描述")
	recordCmd.Flags().IntVar(&recordRepairTime, "time", 0, "修复耗时 (分钟)")
	recordCmd.Flags().BoolVar(&recordRepaired, "repaired", false, "是否已修复")
	recordCmd.Flags().BoolVarP(&recordList, "list", "l", false, "列出故障记录")
	recordCmd.Flags().IntVar(&recordListLimit, "limit", 50, "列表查询最大条数")
	recordCmd.Flags().BoolVar(&recordUnsynced, "unsynced", false, "仅列出未同步记录")
	recordCmd.Flags().StringVar(&recordSyncMark, "mark-synced", "", "批量标记已同步 (ID列表，逗号分隔，如 1,2,3)")
	recordCmd.Flags().BoolVarP(&recordInteractive, "interactive", "i", false, "交互式录入模式")
}

func runRecord(cmd *cobra.Command, args []string) error {
	store, err := openStore()
	if err != nil {
		return err
	}
	defer store.Close()

	if recordFaultCode == "list" {
		printFaultCodeList()
		return nil
	}

	if recordList {
		return listRecords(store)
	}

	if recordUnsynced {
		return listUnsynced(store)
	}

	if recordSyncMark != "" {
		return markSynced(store, recordSyncMark)
	}

	if recordInteractive {
		return interactiveRecord(store)
	}

	if recordBikeID != "" && recordFaultCode != "" {
		return createRecord(store)
	}

	fmt.Println("使用 --interactive 进入交互式录入，或使用 --help 查看完整参数说明")
	fmt.Println("快速录入示例: bikeops record -b BK-001 -f CHAIN_DROPPED --lat 31.23 --lon 121.47 -r 浦东-A")
	return nil
}

func openStore() (*db.Store, error) {
	if dbPath != "" {
		return db.NewStoreWithPath(dbPath)
	}
	return db.NewStore()
}

func printFaultCodeList() {
	fmt.Println("╔════════════════════════╦══════════════════════╗")
	fmt.Println("║ 故障码                 ║ 中文描述             ║")
	fmt.Println("╠════════════════════════╬══════════════════════╣")
	for _, code := range faultCodeList {
		fmt.Printf("║ %-22s ║ %-20s ║\n", code, models.FaultDescriptions[code])
	}
	fmt.Println("╚════════════════════════╩══════════════════════╝")
}

func createRecord(store *db.Store) error {
	validCode := models.FaultCode(recordFaultCode)
	if _, ok := models.FaultDescriptions[validCode]; !ok {
		return fmt.Errorf("无效故障码: %s (使用 --fault list 查看可用选项)", recordFaultCode)
	}
	r := &models.FaultRecord{
		BikeID:       recordBikeID,
		FaultCode:    validCode,
		Latitude:     recordLat,
		Longitude:    recordLon,
		Region:       recordRegion,
		Fleet:        recordFleet,
		RepairAction: recordRepairAct,
		RepairTime:   recordRepairTime,
		Repaired:     recordRepaired,
	}
	if err := store.InsertFaultRecord(r); err != nil {
		return err
	}
	fmt.Printf("✓ 记录已保存 (ID: %d, 状态: 未同步, 本地缓存队列)\n", r.ID)
	fmt.Printf("  单车: %s | 故障: %s (%s)\n", r.BikeID, r.FaultCode, models.FaultDescriptions[r.FaultCode])
	if r.Region != "" {
		fmt.Printf("  区域: %s | 车队: %s\n", r.Region, r.Fleet)
	}
	return nil
}

func listRecords(store *db.Store) error {
	records, err := store.ListFaultRecords(recordListLimit, 0)
	if err != nil {
		return err
	}
	printRecordTable(records)
	return nil
}

func listUnsynced(store *db.Store) error {
	records, err := store.GetUnsyncedRecords()
	if err != nil {
		return err
	}
	fmt.Printf("未同步记录共 %d 条:\n", len(records))
	printRecordTable(records)
	return nil
}

func printRecordTable(records []models.FaultRecord) {
	if len(records) == 0 {
		fmt.Println("(无记录)")
		return
	}
	fmt.Println("╔══════╦════════════╦════════════════════╦════════╦════════╦══════════════╦══════════╗")
	fmt.Println("║ ID   ║ 单车编号   ║ 故障               ║ 区域   ║ 车队   ║ 创建时间     ║ 同步     ║")
	fmt.Println("╠══════╬════════════╬════════════════════╬════════╬════════╬══════════════╬══════════╣")
	for _, r := range records {
		syncStr := "未同步"
		if r.Synced {
			syncStr = "已同步"
		}
		desc := models.FaultDescriptions[r.FaultCode]
		idStr := fmt.Sprintf("%d", r.ID)
		bike := truncateDisplay(r.BikeID, 10)
		descDisp := truncateDisplay(desc, 18)
		regionDisp := truncateDisplay(r.Region, 6)
		fleetDisp := truncateDisplay(r.Fleet, 6)
		timeStr := r.CreatedAt.Format("01-02 15:04")
		fmt.Printf("║ %s ║ %s ║ %s ║ %s ║ %s ║ %s ║ %s ║\n",
			padRight(idStr, 4),
			padRight(bike, 10),
			padRight(descDisp, 18),
			padRight(regionDisp, 6),
			padRight(fleetDisp, 6),
			padRight(timeStr, 12),
			padRight(syncStr, 8))
	}
	fmt.Println("╚══════╩════════════╩════════════════════╩════════╩════════╩══════════════╩══════════╝")
}

func markSynced(store *db.Store, idsStr string) error {
	parts := strings.Split(idsStr, ",")
	var ids []int64
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		id, err := strconv.ParseInt(p, 10, 64)
		if err != nil {
			return fmt.Errorf("无效ID: %s", p)
		}
		ids = append(ids, id)
	}
	if err := store.MarkSynced(ids); err != nil {
		return err
	}
	fmt.Printf("✓ 已标记 %d 条记录为同步状态\n", len(ids))
	return nil
}

func interactiveRecord(store *db.Store) error {
	reader := bufio.NewReader(os.Stdin)
	fmt.Println("══════════════════════════════════════════")
	fmt.Println("  共享单车运维 · 离线故障录入 (无网模式)")
	fmt.Println("══════════════════════════════════════════")
	fmt.Println("提示: 输入 'q' 随时退出")

	r := &models.FaultRecord{}

	r.BikeID = prompt(reader, "▸ 单车编号", true)
	if r.BikeID == "" {
		return nil
	}

	printFaultCodeList()
	codeStr := prompt(reader, "▸ 故障码 (或序号1-10)", true)
	if codeStr == "" {
		return nil
	}
	if idx, err := strconv.Atoi(codeStr); err == nil && idx >= 1 && idx <= len(faultCodeList) {
		r.FaultCode = faultCodeList[idx-1]
	} else {
		r.FaultCode = models.FaultCode(codeStr)
		if _, ok := models.FaultDescriptions[r.FaultCode]; !ok {
			fmt.Println("! 使用默认故障码 OTHER")
			r.FaultCode = models.FaultOther
		}
	}

	latStr := prompt(reader, "▸ GPS 纬度 (回车跳过)", false)
	if latStr != "" {
		if v, err := strconv.ParseFloat(latStr, 64); err == nil {
			r.Latitude = v
		}
	}
	lonStr := prompt(reader, "▸ GPS 经度 (回车跳过)", false)
	if lonStr != "" {
		if v, err := strconv.ParseFloat(lonStr, 64); err == nil {
			r.Longitude = v
		}
	}

	r.Region = prompt(reader, "▸ 所属区域 (如 浦东-A)", false)
	r.Fleet = prompt(reader, "▸ 所属车队编号", false)

	repairedStr := prompt(reader, "▸ 是否已修复? (y/n, 默认n)", false)
	r.Repaired = strings.ToLower(repairedStr) == "y" || strings.ToLower(repairedStr) == "yes"

	if r.Repaired {
		r.RepairAction = prompt(reader, "▸ 修复措施描述", false)
		timeStr := prompt(reader, "▸ 修复耗时(分钟)", false)
		if timeStr != "" {
			if v, err := strconv.Atoi(timeStr); err == nil {
				r.RepairTime = v
			}
		}
	}

	if err := store.InsertFaultRecord(r); err != nil {
		return err
	}
	fmt.Printf("\n✓ 录入成功！ID=%d | %s - %s\n", r.ID, r.BikeID, models.FaultDescriptions[r.FaultCode])
	fmt.Println("  数据已存入本地队列，网络恢复后可同步至云端")
	return nil
}

func prompt(reader *bufio.Reader, label string, required bool) string {
	for {
		fmt.Printf("%s: ", label)
		line, err := reader.ReadString('\n')
		if err != nil {
			return ""
		}
		line = strings.TrimSpace(line)
		if strings.ToLower(line) == "q" {
			return ""
		}
		if line == "" && required {
			fmt.Println("! 该项必填")
			continue
		}
		return line
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
