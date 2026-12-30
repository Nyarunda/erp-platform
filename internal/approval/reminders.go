package approval

import (
	"github.com/nyarunda/erp-platform/internal/access"
	"github.com/nyarunda/erp-platform/internal/notify"
)

// Remind sends the reminders that are due, and asks the approvers who join a slow step now. Several
// servers can do this at the same time.
func Remind(w access.Work) error {
	due, err := queries(w).LockDue(w.Context())
	if err != nil {
		return err
	}
	if len(due) > 0 {
		everyone, err := loadPeople(w)
		if err != nil {
			return err
		}
		for _, d := range due {
			r, err := readRequest(w, d.RequestID)
			if err != nil {
				return err
			}
			if d.IsLate {
				if err := tellApprovers(w, everyone, r, reminding); err != nil {
					return err
				}
				if err := queries(w).SetReminded(w.Context(), r.id); err != nil {
					return err
				}
				continue
			}
			// Only those who could not answer before.
			earlier := r
			earlier.approvers = nil
			for _, a := range r.approvers {
				if a.IsNotified {
					earlier.approvers = append(earlier.approvers, a)
				}
			}
			could, now := everyone.mayAnswer(earlier), everyone.mayAnswer(r)
			only := []int32{-1} // nobody
			for user := range now {
				if _, already := could[user]; !already {
					only = append(only, user)
				}
			}
			if err := tellApprovers(w, everyone, r, joining, only...); err != nil {
				return err
			}
		}
	}
	return notify.RemoveOld(w)
}
