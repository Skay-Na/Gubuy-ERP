package models

import "time"

// MonthlyReport is an immutable workbook once ready. The row is also the job lease.
type MonthlyReport struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Month     string    `gorm:"size:7;not null;uniqueIndex:month_version" json:"month"`
	Version   int       `gorm:"not null;uniqueIndex:month_version" json:"version"`
	State     string    `gorm:"size:16;not null;index" json:"state"`
	Scheduled bool      `gorm:"not null;default:false" json:"-"`
	Confirmed bool      `json:"confirmed"`
	Actor     string    `gorm:"size:100" json:"actor"`
	Reason    string    `gorm:"size:200" json:"reason"`
	Attempt   int       `json:"-"`
	Digest    string    `gorm:"size:64" json:"-"`
	Workbook  []byte    `gorm:"type:longblob" json:"-"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type MonthlyReportView struct {
	ReportID  uint   `gorm:"primaryKey;autoIncrement:false"`
	Username  string `gorm:"primaryKey;size:100"`
	CreatedAt time.Time
}
