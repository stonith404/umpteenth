//go:build unit

package sandbox

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCheckMountsMatchesTheMostSpecificFolder(t *testing.T) {
	folders := []Folder{
		{Path: "/var", Mode: ModeReadOnly},
		{Path: "/var/www", Mode: ModeReadWrite},
		{Path: "backups/db", Mode: ModeReadWrite},
	}

	ok := []Mount{
		{Name: "logs", Path: "/var/log", Mode: ModeReadOnly},
		{Name: "www", Path: "/var/www", Mode: ModeReadWrite},
		{Name: "dumps", Path: "backups/db", Mode: ModeReadWrite},
		{Name: "lib", Path: "/var/lib/mysql", Mode: ModeReadOnly},
	}
	for _, m := range ok {
		require.NoError(t, CheckMounts(folders, []Mount{m}), m.Name)
	}

	// The writable folder only allows rw within itself, not in the read-only one around it
	require.ErrorContains(t, CheckMounts(folders, []Mount{{Name: "logs", Path: "/var/log", Mode: ModeReadWrite}}), "configured read-only")

	// A run could swap a subfolder of a read-write folder for a symlink, so only the whole folder is mounted, in any mode
	require.ErrorContains(t, CheckMounts(folders, []Mount{{Name: "site", Path: "/var/www/site", Mode: ModeReadOnly}}), "as a whole")
	require.ErrorContains(t, CheckMounts(folders, []Mount{{Name: "dumps", Path: "backups/db/dumps", Mode: ModeReadWrite}}), "as a whole")

	// Matching whole segments and staying inside a folder, so lookalikes and siblings are refused
	for _, path := range []string{"/various", "/var/www/../etc", "/var/www/", "/var//log", "backups", "backups/dbx", "/etc"} {
		require.Error(t, CheckMounts(folders, []Mount{{Name: "x", Path: path, Mode: ModeReadOnly}}), path)
	}
}

func TestCheckMountsRejectsDuplicateNamesAndPaths(t *testing.T) {
	folders := []Folder{{Path: "/srv", Mode: ModeReadOnly}}

	require.ErrorContains(t, CheckMounts(folders, []Mount{
		{Name: "a", Path: "/srv/one", Mode: ModeReadOnly},
		{Name: "a", Path: "/srv/two", Mode: ModeReadOnly},
	}), "named")

	require.ErrorContains(t, CheckMounts(folders, []Mount{
		{Name: "a", Path: "/srv/one", Mode: ModeReadOnly},
		{Name: "b", Path: "/srv/one", Mode: ModeReadOnly},
	}), "uses")

	// A name becomes a directory, so only what every filesystem accepts is allowed
	require.ErrorContains(t, CheckMounts(folders, []Mount{{Name: "Not A Name", Path: "/srv/one", Mode: ModeReadOnly}}), "name")
}

func TestCheckFoldersRejectsUnknownModesAndDuplicates(t *testing.T) {
	require.ErrorContains(t, CheckFolders([]Folder{{Path: "/srv", Mode: "write"}}), "must be ro or rw")
	require.ErrorContains(t, CheckFolders([]Folder{{Path: "/srv", Mode: ModeReadOnly}, {Path: "/srv", Mode: ModeReadWrite}}), "more than once")
	require.NoError(t, CheckFolders([]Folder{{Path: "/srv", Mode: ModeReadOnly}, {Path: "/srv/data", Mode: ModeReadWrite}, {Path: "backups/db", Mode: ModeReadWrite}}))
}

func TestCheckFoldersRejectsFoldersInsideReadWriteFolders(t *testing.T) {
	// A job with /var mounted rw could write /var/www anyway, so the read-only folder inside it is refused
	require.ErrorContains(t, CheckFolders([]Folder{{Path: "/var", Mode: ModeReadWrite}, {Path: "/var/www", Mode: ModeReadOnly}}), "inside the read-write folder")
	require.ErrorContains(t, CheckFolders([]Folder{{Path: "backups", Mode: ModeReadWrite}, {Path: "backups/db", Mode: ModeReadWrite}}), "inside the read-write folder")

	// Matching whole segments keeps /var from containing /various
	require.NoError(t, CheckFolders([]Folder{{Path: "/var", Mode: ModeReadWrite}, {Path: "/various", Mode: ModeReadOnly}}))
}
