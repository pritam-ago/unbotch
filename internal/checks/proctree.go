package checks

// descendants gives root and every process below it. ok, if set, can refuse a child.
func descendants(root int, parent map[int]int, ok func(child, parent int) bool) map[int]bool {
	tree := map[int]bool{root: true}
	for grew := true; grew; {
		grew = false
		for c, p := range parent {
			if tree[p] && !tree[c] && (ok == nil || ok(c, p)) {
				tree[c], grew = true, true
			}
		}
	}
	return tree
}
