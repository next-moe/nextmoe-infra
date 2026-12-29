package anchorliveness

// a crawl that died half way looks like mass deletion
const egFreshPercent int64 = 97

// The mirror keeps rows the origin deleted, so the fresh share only ever falls:
// 1,030 creaters went at once in 2026-07 and left that table at 97.5%. After a
// pass that read the table to the end an unseen row is gone, not missed, and
// the floor is there for a list cut short: one page is 5,000 rows, more than a
// tenth of each table judged here.
const egFinishedPercent int64 = 90

func freshFloor(finished bool) int64 {
	if finished {
		return egFinishedPercent
	}
	return egFreshPercent
}

func FreshEnough(fresh, total int64, finished bool) bool {
	if total <= 0 {
		return false
	}
	return fresh*100 >= total*freshFloor(finished)
}
