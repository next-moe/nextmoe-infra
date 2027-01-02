package importer

// attachDeclaredMints moves a planned mint onto the work whose Bangumi entry
// names its DLsite number, when the titles agree too. This lane runs ahead of
// import-dlsite-games, which was the only reader of those numbers: on 2027-01-01
// it minted 52 quarantined twins of public works, and each twin held the product
// the public work was waiting for. The number alone is not enough, because an
// add-on's entry names the base game it needs.
func (im *Importer) attachDeclaredMints(mint []egdlItem, st *EGDLsiteStats) (attach, rest []egdlItem, err error) {
	declared, err := im.loadDLDeclaredWorks()
	if err != nil {
		return nil, nil, err
	}
	var ids []int64
	for _, it := range mint {
		if works := declared[it.dw.workno]; len(works) == 1 {
			ids = append(ids, works[0])
		}
	}
	folds, err := loadTitleFolds(im.catalog, ids)
	if err != nil {
		return nil, nil, err
	}
	for _, it := range mint {
		works := declared[it.dw.workno]
		if len(works) != 1 || !sharesGateKey(folds[works[0]], it.nameFold, it.egNameFold) {
			rest = append(rest, it)
			continue
		}
		it.attach, it.workID = true, works[0]
		attach = append(attach, it)
		st.DeclaredAttached++
	}
	return attach, rest, nil
}

func sharesGateKey(titles map[string]bool, names ...string) bool {
	keys := map[string]bool{}
	for title := range titles {
		for _, k := range gateKeys(title) {
			keys[k] = true
		}
	}
	for _, n := range names {
		for _, k := range gateKeys(n) {
			if keys[k] {
				return true
			}
		}
	}
	return false
}
