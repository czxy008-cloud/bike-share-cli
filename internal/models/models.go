package models

import "time"

type FaultCode string

const (
	FaultChainDropped  FaultCode = "CHAIN_DROPPED"
	FaultBrakeFailure  FaultCode = "BRAKE_FAILURE"
	FaultTireFlat      FaultCode = "TIRE_FLAT"
	FaultBatteryLow    FaultCode = "BATTERY_LOW"
	FaultLockMalfunc   FaultCode = "LOCK_MALFUNCTION"
	FaultSeatDamage    FaultCode = "SEAT_DAMAGE"
	FaultHandlebarMis  FaultCode = "HANDLEBAR_MISALIGN"
	FaultPedalDamage   FaultCode = "PEDAL_DAMAGE"
	FaultLightBroken   FaultCode = "LIGHT_BROKEN"
	FaultOther         FaultCode = "OTHER"
)

var FaultDescriptions = map[FaultCode]string{
	FaultChainDropped: "链条脱落",
	FaultBrakeFailure: "刹车失灵",
	FaultTireFlat:     "轮胎漏气",
	FaultBatteryLow:   "电量不足",
	FaultLockMalfunc:  "锁具故障",
	FaultSeatDamage:   "座椅损坏",
	FaultHandlebarMis: "车把偏移",
	FaultPedalDamage:  "踏板损坏",
	FaultLightBroken:  "车灯损坏",
	FaultOther:        "其他故障",
}

type FaultRecord struct {
	ID           int64     `json:"id"`
	BikeID       string    `json:"bike_id"`
	FaultCode    FaultCode `json:"fault_code"`
	Latitude     float64   `json:"latitude"`
	Longitude    float64   `json:"longitude"`
	Region       string    `json:"region"`
	Fleet        string    `json:"fleet"`
	RepairAction string    `json:"repair_action"`
	RepairTime   int       `json:"repair_time_min"`
	Repaired     bool      `json:"repaired"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	Synced       bool      `json:"synced"`
}

type ScheduleTask struct {
	TaskID      string       `json:"task_id"`
	Title       string       `json:"title"`
	AssignedTo  string       `json:"assigned_to"`
	Region      string       `json:"region"`
	Priority    int          `json:"priority"`
	Deadline    string       `json:"deadline"`
	Checkpoints []Checkpoint `json:"checkpoints"`
}

type Checkpoint struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Address   string  `json:"address"`
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	BikeCount int     `json:"bike_count"`
	Tasks     []string `json:"tasks"`
	Note      string  `json:"note,omitempty"`
}

type RouteWaypoint struct {
	Order    int
	Checkpoint Checkpoint
	Distance float64
	ETA      string
}

type HealthReport struct {
	Region         string
	Fleet          string
	StartDate      time.Time
	EndDate        time.Time
	TotalRecords   int
	RepairedCount  int
	PendingCount   int
	FaultBreakdown map[FaultCode]int
	AvgRepairTime  float64
	TotalRepairTime int
	TopFaults      []FaultStat
}

type FaultStat struct {
	Code  FaultCode
	Desc  string
	Count int
	Ratio float64
}
