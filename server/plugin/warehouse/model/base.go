package model

import (
	"database/sql"
	"database/sql/driver"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/schema"
)

// BusinessModel carries server-owned audit and optimistic-concurrency state.
// Clients never supply these fields: audit identity must reflect the authorized actor.
type BusinessModel struct {
	global.GVA_MODEL
	CreatedBy  uint         `json:"createdBy" gorm:"column:created_by;not null;index;comment:创建人ID"`
	UpdatedBy  uint         `json:"updatedBy" gorm:"column:updated_by;not null;index;comment:最后修改人ID"`
	DeletedBy  *uint        `json:"deletedBy,omitempty" gorm:"column:deleted_by;index;comment:删除人ID"`
	IsDeleted  DeletionFlag `json:"isDeleted" gorm:"column:is_deleted;not null;default:false;comment:逻辑删除标识"`
	ReviewedBy *uint        `json:"reviewedBy,omitempty" gorm:"column:reviewed_by;index;comment:审核人ID"`
	ReviewedAt *time.Time   `json:"reviewedAt,omitempty" gorm:"column:reviewed_at;index;comment:审核时间"`
	Version    uint64       `json:"version" gorm:"column:version;not null;default:1;comment:乐观锁版本"`
}

// DeletionFlag excludes flag-only legacy deletions as well as GORM's DeletedAt.
// Unscoped remains the explicit boundary for audit/history maintenance reads.
type DeletionFlag bool

// Drivers return SQL booleans as bool, integer, bytes or strings. Decode through
// database/sql's native boolean conversion instead of scanning into a named bool.
func (flag *DeletionFlag) Scan(value interface{}) error {
	var decoded sql.NullBool
	if err := decoded.Scan(value); err != nil {
		return err
	}
	*flag = DeletionFlag(decoded.Bool)
	return nil
}

func (flag DeletionFlag) Value() (driver.Value, error) {
	return bool(flag), nil
}

func (DeletionFlag) QueryClauses(field *schema.Field) []clause.Interface {
	return []clause.Interface{activeRecordClause{field: field}}
}

type activeRecordClause struct{ field *schema.Field }

func (activeRecordClause) Name() string               { return "" }
func (activeRecordClause) Build(clause.Builder)       {}
func (activeRecordClause) MergeClause(*clause.Clause) {}
func (c activeRecordClause) ModifyStatement(stmt *gorm.Statement) {
	if stmt.Unscoped {
		return
	}
	// Match GORM's soft-delete grouping: an OR must not bypass active filtering.
	if where, ok := stmt.Clauses["WHERE"]; ok {
		if conditions, ok := where.Expression.(clause.Where); ok && len(conditions.Exprs) > 1 {
			for _, expression := range conditions.Exprs {
				if or, ok := expression.(clause.OrConditions); ok && len(or.Exprs) == 1 {
					conditions.Exprs = []clause.Expression{clause.And(conditions.Exprs...)}
					where.Expression = conditions
					stmt.Clauses["WHERE"] = where
					break
				}
			}
		}
	}
	stmt.AddClause(clause.Where{Exprs: []clause.Expression{
		clause.Eq{Column: clause.Column{Table: clause.CurrentTable, Name: c.field.DBName}, Value: false},
	}})
}
