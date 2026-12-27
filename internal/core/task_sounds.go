package core

import "database/sql"

type TaskSoundEvent struct {
	Seq  int64  `json:"seq"`
	Kind string `json:"kind"`
}

type ProjectTaskSounds struct {
	Through int64            `json:"through"`
	Events  []TaskSoundEvent `json:"events,omitempty"`
}

// TaskSounds reads new owner-facing outcomes, independently of the UI's task
// filters and archive pages. A missing project cursor takes a silent baseline.
func (s *Store) TaskSounds(after map[string]int64) (map[string]ProjectTaskSounds, error) {
	projects, err := s.Projects()
	if err != nil {
		return nil, err
	}
	out := make(map[string]ProjectTaskSounds, len(projects))
	for _, p := range projects {
		scoped, err := s.projectStore(p.Name)
		if err != nil {
			return nil, err
		}
		cursor, seen := after[p.Name]
		var feed ProjectTaskSounds
		err = scoped.readTx(func(tx *sql.Tx) error {
			if err := tx.QueryRow("SELECT COALESCE(MAX(seq),0) FROM task_events WHERE project=?", p.Name).Scan(&feed.Through); err != nil {
				return err
			}
			if !seen || cursor >= feed.Through {
				return nil
			}
			const limit = 16
			rows, err := tx.Query(`SELECT e.seq,e.kind FROM task_events e
 JOIN tasks t ON t.id=e.task_id AND t.project=e.project
 WHERE e.project=? AND e.seq>? AND t.origin_peer IS NULL
 AND ((e.kind IN ('report','failed') AND COALESCE(t.sender_agent,'')<>?) OR (e.kind='question' AND (e.audience=? OR t.sender_agent=?) AND EXISTS (
 SELECT 1 FROM task_questions q WHERE q.id=e.question_id AND q.task_id=e.task_id AND q.state='open')))
 ORDER BY e.seq LIMIT ?`, p.Name, cursor, AudienceOwner, AudienceOwner, AudienceOwner, limit)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var event TaskSoundEvent
				if err := rows.Scan(&event.Seq, &event.Kind); err != nil {
					return err
				}
				feed.Events = append(feed.Events, event)
			}
			if len(feed.Events) == limit {
				feed.Through = feed.Events[limit-1].Seq
			}
			return rows.Err()
		})
		if err != nil {
			return nil, err
		}
		out[p.Name] = feed
	}
	return out, nil
}
