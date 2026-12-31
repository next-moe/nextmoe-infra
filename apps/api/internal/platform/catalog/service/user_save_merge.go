package service

import "gorm.io/gorm"

// saveMergeStmts keeps both lines. Where the player has versions of the
// surviving work, its head stays and the merged work's becomes unsettled: only
// the player knows which one to play on from.
func saveMergeStmts(p mergePlan) []mergeStmt {
	return []mergeStmt{
		{`UPDATE catalog_user_save s SET is_head = false, unsettled = true, updated_at = now()
		    WHERE s.work_id = ? AND s.is_head
		      AND EXISTS (SELECT 1 FROM catalog_user_save d
		                   WHERE d.work_id = ? AND d.actor_uid = s.actor_uid AND d.status = 1)`, []any{p.src, p.dst}, false},
		{`UPDATE catalog_user_save s SET work_id = ?, updated_at = now() WHERE s.work_id = ?`, []any{p.dst, p.src}, false},
	}
}

// restoreSaveHeads runs once an undone merge has moved the versions back. The
// source gets the head it had. A line left without one, because the player had
// chosen a version that has just moved away, shows every tip as unsettled.
func restoreSaveHeads(tx *gorm.DB, proposalID, src, dst int64) error {
	if err := tx.Exec(`UPDATE catalog_user_save s SET is_head = true, unsettled = false, updated_at = now()
		FROM catalog_merge_movement m
		WHERE m.proposal_id = ? AND m.table_name = 'catalog_user_save' AND (m.row->>'is_head')::boolean
		  AND s.id = (m.row->>'id')::bigint AND s.work_id = ?
		  AND NOT EXISTS (SELECT 1 FROM catalog_user_save h
		                   WHERE h.actor_uid = s.actor_uid AND h.work_id = s.work_id AND h.is_head)`,
		proposalID, src).Error; err != nil {
		return err
	}
	return tx.Exec(`UPDATE catalog_user_save s SET unsettled = true, updated_at = now()
		WHERE s.work_id IN (?, ?) AND s.status = 1 AND NOT s.unsettled
		  AND s.actor_uid IN (SELECT (m.row->>'actor_uid')::bigint FROM catalog_merge_movement m
		                       WHERE m.proposal_id = ? AND m.table_name = 'catalog_user_save')
		  AND NOT EXISTS (SELECT 1 FROM catalog_user_save h
		                   WHERE h.actor_uid = s.actor_uid AND h.work_id = s.work_id AND h.is_head)
		  AND NOT EXISTS (SELECT 1 FROM catalog_user_save c
		                   WHERE c.parent_id = s.id AND c.work_id = s.work_id AND c.status = 1)`,
		src, dst, proposalID).Error
}
