package db

import "github.com/Saif-Sakib/upsolve_tracker/desktop/internal/model"

// ChangeVersion identifies the database contents seen by the store's single connection.
type ChangeVersion struct {
	localChanges int64
	external     int64
}

func (s *Store) ChangeVersion() (ChangeVersion, error) {
	return readChangeVersion(s.db)
}

func readChangeVersion(db rowQuerier) (ChangeVersion, error) {
	var version ChangeVersion
	err := db.QueryRow("SELECT total_changes(), data_version FROM pragma_data_version").
		Scan(&version.localChanges, &version.external)
	return version, err
}

type CloudMerge struct {
	EntitiesChanged bool
	Problems        []model.Problem
	Topics          []model.StudyTopic
	Sessions        []model.StudySession
	Tombstones      []model.Tombstone
	Settings        *model.Settings
	SettingsTime    string
	ShuffleSeed     *string
	TimerChanged    bool
	Timer           *model.TimerState
}

// ApplyCloudMerge commits the merge only if local data still matches the base
// it was computed from. Callers can rebuild and retry after a concurrent edit.
func (s *Store) ApplyCloudMerge(expected ChangeVersion, merge CloudMerge) (ChangeVersion, bool, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return ChangeVersion{}, false, err
	}
	defer tx.Rollback()
	current, err := readChangeVersion(tx)
	if err != nil || current != expected {
		return current, false, err
	}
	if merge.EntitiesChanged {
		if err := applyMergedEntities(tx, merge.Problems, merge.Topics, merge.Sessions, merge.Tombstones); err != nil {
			return current, false, err
		}
	}
	if merge.Settings != nil {
		if _, err := saveSettingsRaw(tx, *merge.Settings); err != nil {
			return current, false, err
		}
		if merge.SettingsTime != "" {
			if err := setMeta(tx, "settings_updated_at", merge.SettingsTime); err != nil {
				return current, false, err
			}
		}
	}
	if merge.ShuffleSeed != nil {
		if err := setMeta(tx, "shuffle_seed", *merge.ShuffleSeed); err != nil {
			return current, false, err
		}
	}
	if merge.TimerChanged {
		if err := saveTimerState(tx, merge.Timer); err != nil {
			return current, false, err
		}
	}
	current, err = readChangeVersion(tx)
	if err != nil {
		return current, false, err
	}
	err = tx.Commit()
	return current, err == nil, err
}

func (s *Store) SaveCloudSyncSummary(expected ChangeVersion, lastAt, summary string) (version ChangeVersion, unchanged bool, err error) {
	tx, err := s.db.Begin()
	if err != nil {
		return version, false, err
	}
	defer tx.Rollback()
	current, err := readChangeVersion(tx)
	if err != nil {
		return version, false, err
	}
	if err := setMeta(tx, "last_cloud_sync_at", lastAt); err != nil {
		return version, false, err
	}
	if err := setMeta(tx, "last_cloud_sync_summary", summary); err != nil {
		return version, false, err
	}
	version, err = readChangeVersion(tx)
	if err != nil {
		return version, false, err
	}
	return version, current == expected, tx.Commit()
}
