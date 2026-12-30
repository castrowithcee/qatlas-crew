package files

// Folder is the path for the kit of the folder rel, "" for that of the Tree, without a link on the way.
func (a *Access) Folder(rel string) (string, error) {
	if rel == "" {
		return a.root, nil
	}
	return a.Path(rel)
}
