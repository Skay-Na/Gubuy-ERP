package models

import "time"

// Followup is a customer file. Source orders and contacts remain separate audit events.
type Followup struct {
	ID           uint            `gorm:"primaryKey" json:"id"`
	CustomerKey  string          `gorm:"type:varchar(64);uniqueIndex;not null" json:"-"`
	CustomerName string          `json:"customer_name"`
	Phone        string          `json:"phone"`
	OwnerID      uint            `gorm:"index" json:"owner_id"`
	Stage        string          `gorm:"type:varchar(32)" json:"stage"`
	Due          string          `gorm:"type:char(10);index" json:"due"`
	SecondDue    string          `gorm:"type:char(10)" json:"second_due"`
	Revision     uint            `json:"revision"`
	CreatedAt    time.Time       `json:"created_at"`
	UpdatedAt    time.Time       `json:"updated_at"`
	Events       []FollowupEvent `gorm:"foreignKey:FollowupID" json:"events"`
}

type FollowupEvent struct {
	ID            uint      `gorm:"primaryKey" json:"id"`
	FollowupID    uint      `gorm:"index;not null" json:"followup_id"`
	Kind          string    `gorm:"type:varchar(20)" json:"kind"`
	Actor         string    `json:"actor"`
	OwnerID       uint      `json:"owner_id"`
	SourceOrderID *uint     `gorm:"uniqueIndex" json:"source_order_id,omitempty"`
	OrderNo       string    `json:"order_no"`
	LinkedOrderID *uint     `gorm:"index" json:"linked_order_id,omitempty"`
	Method        string    `json:"method"`
	Progress      string    `json:"progress"`
	Need          string    `json:"need"`
	Note          string    `gorm:"type:text" json:"note"`
	Stage         string    `json:"stage"`
	Plan          string    `gorm:"type:text" json:"plan"`
	Due           string    `json:"due"`
	CreatedAt     time.Time `json:"created_at"`
}

type FollowupRule struct {
	ID         uint      `gorm:"primaryKey" json:"id"`
	FirstDays  int       `json:"first_days"`
	SecondDays int       `json:"second_days"`
	UpdatedBy  string    `json:"updated_by"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// Reconciliation records only the accountant's comparison, in integer cents.
type Reconciliation struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	LogID       uint      `gorm:"uniqueIndex;not null" json:"log_id"`
	Month       string    `gorm:"type:char(7);index" json:"month"`
	ERPAmount   int64     `json:"erp_amount"`
	Handwritten int64     `json:"handwritten"`
	Reason      string    `json:"reason"`
	Progress    string    `json:"progress"`
	Checked     bool      `json:"checked"`
	Actor       string    `json:"actor"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type ReconciliationMonth struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	Month       string    `gorm:"type:char(7);uniqueIndex" json:"month"`
	Digest      string    `json:"-"`
	Actor       string    `json:"actor"`
	CompletedAt time.Time `json:"completed_at"`
}
