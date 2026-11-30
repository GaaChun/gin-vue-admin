package service

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/warehouse/model"
	req "github.com/flipped-aurora/gin-vue-admin/server/plugin/warehouse/model/request"
	resp "github.com/flipped-aurora/gin-vue-admin/server/plugin/warehouse/model/response"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// DeliveryService persists numbering and delivery commands in one transaction.
type DeliveryService struct {
	db  *gorm.DB
	now func() time.Time
}

func NewDeliveryService(db *gorm.DB) *DeliveryService {
	return &DeliveryService{db: db, now: time.Now}
}

func DefaultDeliveryService() *DeliveryService { return NewDeliveryService(global.GVA_DB) }

// CanReviewDelivery prevents save-and-review from bypassing the review endpoint's permission.
func CanReviewDelivery(role uint) bool {
	return schemeAllowed(role, "/warehouse/delivery/review", "POST")
}

type DeliveryDetail struct {
	Note    model.DeliveryNote
	Details []model.DeliveryDetail
}

func (s *DeliveryService) ReserveNumber(ctx context.Context, actor uint) (*model.NumberReservation, error) {
	var result model.NumberReservation
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		item, err := reserveNumber(tx, actor, s.now())
		result = item
		return err
	})
	return &result, err
}

func (s *DeliveryService) Create(ctx context.Context, actor uint, actorName string, in req.CreateDeliveryInput) (*DeliveryDetail, error) {
	var result DeliveryDetail
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var reservation model.NumberReservation
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("token = ? AND owner_id = ?", in.ReservationToken, actor).First(&reservation).Error; err != nil {
			if err == gorm.ErrRecordNotFound {
				return NewDomainError(StateConflict, "预占编号不可用").WithField("reservationToken")
			}
			return err
		}
		if reservation.ConsumedNoteID != nil {
			return NewDomainError(StateConflict, "预占编号已使用").WithField("reservationToken")
		}
		note, details, err := composePersisted(tx, 0, in.BrandID, in.DeliveredAt, in.Details, nil)
		if err != nil {
			return err
		}
		note.Department = in.Department
		note.Remark = in.Remark
		if err := registerDeliveryDepartment(tx, actor, note.Department, s.now()); err != nil {
			return err
		}
		note.Number = reservation.Number
		note.Status = string(DeliveryDraft)
		note.CreatedByNameSnapshot = actorName
		ApplyCreateAudit(&note.BusinessModel, actor, s.now())
		if in.Review {
			applySavedReview(&note, actor, actorName, s.now())
		}
		if err := tx.Create(&note).Error; err != nil {
			return err
		}
		for index := range details {
			details[index].NoteID = note.ID
			ApplyCreateAudit(&details[index].BusinessModel, actor, s.now())
		}
		if err := tx.Create(&details).Error; err != nil {
			return err
		}
		if err := tx.Model(&reservation).Update("consumed_note_id", note.ID).Error; err != nil {
			return err
		}
		result = DeliveryDetail{Note: note, Details: details}
		return nil
	})
	return &result, err
}

func (s *DeliveryService) Update(ctx context.Context, actor uint, actorName string, in req.UpdateDeliveryInput) (*DeliveryDetail, error) {
	var result DeliveryDetail
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var current model.DeliveryNote
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&current, in.ID).Error; err != nil {
			if err == gorm.ErrRecordNotFound {
				return notFound()
			}
			return err
		}
		next, err := PrepareDeliveryCommand(commandOf(current), in.Version, actor, s.now(), DeliveryEdit)
		if err != nil {
			return err
		}
		var existing []model.DeliveryDetail
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("note_id = ?", current.ID).Order("line_no").Find(&existing).Error; err != nil {
			return err
		}
		byID := map[uint]model.DeliveryDetail{}
		for _, detail := range existing {
			byID[detail.ID] = detail
		}
		note, details, err := composePersisted(tx, current.ID, in.BrandID, in.DeliveredAt, in.Details, byID)
		if err != nil {
			return err
		}
		note.Department = in.Department
		note.Remark = in.Remark
		if err := registerDeliveryDepartment(tx, actor, note.Department, s.now()); err != nil {
			return err
		}
		note.BusinessModel = next.Audit
		note.Number, note.Status, note.CreatedByNameSnapshot = current.Number, current.Status, current.CreatedByNameSnapshot
		if in.Review {
			applySavedReview(&note, actor, actorName, s.now())
		}
		if err := tx.Save(&note).Error; err != nil {
			return err
		}
		kept := map[uint]struct{}{}
		for index := range details {
			detail := &details[index]
			if detail.ID == 0 {
				detail.NoteID = note.ID
				ApplyCreateAudit(&detail.BusinessModel, actor, s.now())
				if err := tx.Create(detail).Error; err != nil {
					return err
				}
				continue
			}
			ApplyUpdateAudit(&detail.BusinessModel, actor)
			if err := tx.Save(detail).Error; err != nil {
				return err
			}
			kept[detail.ID] = struct{}{}
		}
		for _, detail := range existing {
			if _, ok := kept[detail.ID]; ok {
				continue
			}
			ApplyDeleteAudit(&detail.BusinessModel, actor)
			if err := tx.Save(&detail).Error; err != nil {
				return err
			}
			if err := tx.Delete(&detail).Error; err != nil {
				return err
			}
		}
		result = DeliveryDetail{Note: note, Details: details}
		return nil
	})
	return &result, err
}

func (s *DeliveryService) Delete(ctx context.Context, actor uint, in req.DeleteInput) error {
	return s.transition(ctx, actor, in.VersionedID, DeliveryDelete, "")
}

func (s *DeliveryService) Review(ctx context.Context, actor uint, reviewer string, in req.ReviewDeliveryInput) (*model.DeliveryNote, error) {
	return s.transitionNote(ctx, actor, in.VersionedID, DeliveryReview, reviewer, nil)
}

func (s *DeliveryService) Unreview(ctx context.Context, actor uint, in req.UnreviewDeliveryInput) (*model.DeliveryNote, error) {
	return s.transitionNote(ctx, actor, in.VersionedID, DeliveryUnreview, "", nil)
}

func (s *DeliveryService) ReReview(ctx context.Context, actor uint, in req.ReReviewDeliveryInput) (*model.DeliveryNote, error) {
	return s.transitionNote(ctx, actor, in.VersionedID, DeliveryReReview, "", in.Opinion)
}

func (s *DeliveryService) CancelReReview(ctx context.Context, actor uint, in req.CancelReReviewDeliveryInput) (*model.DeliveryNote, error) {
	return s.transitionNote(ctx, actor, in.VersionedID, DeliveryCancelReReview, "", nil)
}

func (s *DeliveryService) transition(ctx context.Context, actor uint, id req.VersionedID, action DeliveryAction, reviewer string) error {
	_, err := s.transitionNote(ctx, actor, id, action, reviewer, nil)
	return err
}

func (s *DeliveryService) transitionNote(ctx context.Context, actor uint, id req.VersionedID, action DeliveryAction, reviewer string, opinion *string) (*model.DeliveryNote, error) {
	var result model.DeliveryNote
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&result, id.ID).Error; err != nil {
			if err == gorm.ErrRecordNotFound {
				return notFound()
			}
			return err
		}
		next, err := PrepareDeliveryCommand(commandOf(result), id.Version, actor, s.now(), action)
		if err != nil {
			return err
		}
		result.BusinessModel = next.Audit
		if action == DeliveryDelete {
			deletedBy := actor
			result.DeletedBy = &deletedBy
			result.IsDeleted = true
		}
		result.Status = string(next.Status)
		if action == DeliveryReview {
			result.ReviewedByNameSnapshot = stringPointer(reviewer)
		}
		if action == DeliveryUnreview {
			result.ReviewedByNameSnapshot = nil
		}
		if action == DeliveryReReview {
			result.ReReviewOpinion = opinion
		}
		if action == DeliveryCancelReReview {
			result.ReReviewOpinion = nil
		}
		if err := tx.Save(&result).Error; err != nil {
			return err
		}
		if action == DeliveryDelete {
			var details []model.DeliveryDetail
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("note_id = ?", result.ID).Order("id").Find(&details).Error; err != nil {
				return err
			}
			for i := range details {
				ApplyDeleteAudit(&details[i].BusinessModel, actor)
				if err := tx.Save(&details[i]).Error; err != nil {
					return err
				}
				if err := tx.Delete(&details[i]).Error; err != nil {
					return err
				}
			}
			return tx.Delete(&result).Error
		}
		return nil
	})
	return &result, err
}

func (s *DeliveryService) Detail(ctx context.Context, id uint) (*DeliveryDetail, error) {
	var result DeliveryDetail
	if err := s.db.WithContext(ctx).First(&result.Note, id).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, notFound()
		}
		return nil, err
	}
	return &result, s.db.WithContext(ctx).Where("note_id = ?", id).Order("line_no").Find(&result.Details).Error
}

func (s *DeliveryService) List(ctx context.Context, query req.DeliveryListQuery) (resp.Page[model.DeliveryNote], error) {
	query.PageQuery = query.PageQuery.WithDefaults()
	result := resp.Page[model.DeliveryNote]{Page: query.Page, PageSize: query.PageSize}
	db, err := deliveryListDB(s.db.WithContext(ctx), query)
	if err != nil {
		return result, err
	}
	if err := db.Count(&result.Total).Error; err != nil {
		return result, err
	}
	err = db.Offset((query.Page - 1) * query.PageSize).Limit(query.PageSize).Find(&result.List).Error
	return result, err
}

// deliveryListDB is the unpaginated list projection shared by list and Excel export.
func deliveryListDB(db *gorm.DB, query req.DeliveryListQuery) (*gorm.DB, error) {
	db = db.Model(&model.DeliveryNote{})
	if query.BrandID != nil {
		db = db.Where("brand_id = ?", *query.BrandID)
	}
	if keyword := strings.TrimSpace(query.Department); keyword != "" {
		db = db.Where("department LIKE ?", "%"+keyword+"%")
	}
	if query.Status != "" {
		db = db.Where("status = ?", query.Status)
	}
	if query.MaterialIDs != "" {
		var ids []uint
		for _, raw := range strings.Split(query.MaterialIDs, ",") {
			id, err := strconv.ParseUint(raw, 10, strconv.IntSize)
			if err != nil || id == 0 {
				return nil, domainError(ValidationFailed, "物料ID必须为正整数", "materialIds")
			}
			ids = append(ids, uint(id))
		}
		if len(ids) > 0 {
			db = db.Where("id IN (SELECT note_id FROM wh_delivery_details WHERE deleted_at IS NULL AND is_deleted = FALSE AND material_id IN ?)", ids)
		}
	}
	if query.DetailRemark != "" {
		db = db.Where("id IN (SELECT note_id FROM wh_delivery_details WHERE deleted_at IS NULL AND is_deleted = FALSE AND remark LIKE ?)", "%"+query.DetailRemark+"%")
	}
	if number := strings.TrimSpace(query.Number); number != "" {
		db = db.Where("number LIKE ?", "%"+number+"%")
	}
	if query.DeliveredFrom != nil {
		db = db.Where("delivered_at >= ?", *query.DeliveredFrom)
	}
	if query.DeliveredTo != nil {
		db = db.Where("delivered_at < ?", *query.DeliveredTo)
	}
	if query.CreatedFrom != nil {
		db = db.Where("created_at >= ?", *query.CreatedFrom)
	}
	if query.CreatedTo != nil {
		db = db.Where("created_at < ?", *query.CreatedTo)
	}
	if query.UpdatedFrom != nil {
		db = db.Where("updated_at >= ?", *query.UpdatedFrom)
	}
	if query.UpdatedTo != nil {
		db = db.Where("updated_at < ?", *query.UpdatedTo)
	}
	if query.ReviewedFrom != nil {
		db = db.Where("reviewed_at >= ?", *query.ReviewedFrom)
	}
	if query.ReviewedTo != nil {
		db = db.Where("reviewed_at < ?", *query.ReviewedTo)
	}
	if keyword := strings.TrimSpace(query.CreatedBy); keyword != "" {
		db = db.Where("COALESCE((SELECT nick_name FROM sys_users WHERE sys_users.id = wh_delivery_notes.created_by), created_by_name_snapshot) LIKE ?", "%"+keyword+"%")
	}
	if keyword := strings.TrimSpace(query.UpdatedBy); keyword != "" {
		db = db.Where("COALESCE((SELECT nick_name FROM sys_users WHERE sys_users.id = wh_delivery_notes.updated_by), '') LIKE ?", "%"+keyword+"%")
	}
	if keyword := strings.TrimSpace(query.ReviewedBy); keyword != "" {
		db = db.Where("COALESCE((SELECT nick_name FROM sys_users WHERE sys_users.id = wh_delivery_notes.reviewed_by), reviewed_by_name_snapshot, '') LIKE ?", "%"+keyword+"%")
	}
	order := "delivered_at DESC, id DESC"
	if query.SortBy != "" || query.SortOrder != "" {
		var err error
		columns := deliverySortColumns()
		columns["updatedByName"] = "updated_by_name"
		columns["updatedAt"] = "updated_at"
		order, err = resolveMasterOrder(query.SortQuery, columns)
		if err != nil {
			return nil, err
		}
	}
	return db.Select("wh_delivery_notes.*, COALESCE((SELECT name FROM wh_brands WHERE wh_brands.id = wh_delivery_notes.brand_id AND wh_brands.deleted_at IS NULL AND wh_brands.is_deleted = FALSE), wh_delivery_notes.brand_name_snapshot) AS brand_name, COALESCE((SELECT nick_name FROM sys_users WHERE sys_users.id = wh_delivery_notes.updated_by), '') AS updated_by_name").Order(order), nil
}

// Departments returns distinct, nonblank department values from delivery notes.
func (s *DeliveryService) Departments(ctx context.Context) ([]string, error) {
	var departments []string
	err := s.db.WithContext(ctx).Model(&model.DeliveryNote{}).
		Distinct("department").Where("department <> ''").Order("department").Pluck("department", &departments).Error
	if err != nil {
		return nil, err
	}
	nonblank := departments[:0]
	for _, department := range departments {
		if strings.TrimSpace(department) != "" {
			nonblank = append(nonblank, department)
		}
	}
	return nonblank, nil
}

func reserveNumber(tx *gorm.DB, actor uint, now time.Time) (model.NumberReservation, error) {
	date := businessDate(now)
	counter := model.NumberCounter{BusinessDate: date}
	if err := tx.Where("business_date = ?", date).Attrs(counter).FirstOrCreate(&counter).Error; err != nil {
		return model.NumberReservation{}, err
	}
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&counter, counter.ID).Error; err != nil {
		return model.NumberReservation{}, err
	}
	if counter.LastValue == 999999 {
		return model.NumberReservation{}, NewDomainError(NumberExhausted, "当日送货单号已用尽")
	}
	counter.LastValue++
	ApplyUpdateAudit(&counter.BusinessModel, actor)
	if err := tx.Save(&counter).Error; err != nil {
		return model.NumberReservation{}, err
	}
	item := model.NumberReservation{Number: formatDeliveryNumber(date, counter.LastValue), Token: randomToken(), OwnerID: actor}
	ApplyCreateAudit(&item.BusinessModel, actor, now)
	return item, tx.Create(&item).Error
}

func composePersisted(tx *gorm.DB, noteID, brandID uint, delivered time.Time, inputs []req.DeliveryDetailInput, existing map[uint]model.DeliveryDetail) (model.DeliveryNote, []model.DeliveryDetail, error) {
	state := NewDeliveryState(time.Now())
	if noteID != 0 {
		var current model.DeliveryNote
		if err := tx.First(&current, noteID).Error; err != nil {
			return model.DeliveryNote{}, nil, err
		}
		state.notes[noteID] = current
	}
	var brand model.Brand
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&brand, brandID).Error; err != nil {
		return model.DeliveryNote{}, nil, domainError(ValidationFailed, "客户不存在", "brandId")
	}
	state.brands[brand.ID] = brand
	for _, input := range inputs {
		var material model.Material
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&material, input.MaterialID).Error; err == nil {
			state.materials[material.ID] = material
		}
		var binding model.MaterialUnit
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&binding, input.MaterialUnitID).Error; err == nil {
			state.bindings[binding.ID] = binding
		}
	}
	for _, material := range state.materials {
		var category model.Category
		if err := tx.First(&category, material.CategoryID).Error; err == nil {
			state.categories[category.ID] = category
		}
		var bindings []model.MaterialUnit
		if err := tx.Where("material_id = ?", material.ID).Find(&bindings).Error; err == nil {
			for _, binding := range bindings {
				state.bindings[binding.ID] = binding
			}
		}
	}
	for _, binding := range state.bindings {
		var unit model.Unit
		if err := tx.First(&unit, binding.UnitID).Error; err == nil {
			state.units[unit.ID] = unit
		}
	}
	return state.compose(noteID, brandID, delivered, inputs, existing)
}

func formatDeliveryNumber(date time.Time, value uint) string {
	return fmt.Sprintf("SK%s%06d", date.Format("060102"), value)
}
