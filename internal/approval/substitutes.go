package approval

import (
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/nyarunda/erp-platform/internal/access"
	"github.com/nyarunda/erp-platform/internal/approval/approvaldb"
	"github.com/nyarunda/erp-platform/internal/notify"
)

// Absence is a time in which a substitute may answer for a user.
type Absence struct {
	ID           int32     `json:"id"`
	UserID       int32     `json:"userId"` // when adding, 0 stands for the signed-in user
	User         string    `json:"user"`   // ignored when saving
	SubstituteID int32     `json:"substituteId"`
	Substitute   string    `json:"substitute"` // ignored when saving
	StartsAt     time.Time `json:"startsAt"`
	EndsAt       time.Time `json:"endsAt"`
}

const longestAbsence = 366 * 24 * time.Hour

// managesOthers reports whether the user may set the substitutes of others.
func managesOthers(s *access.Session) bool { return s.Can(access.ManageApprovals, access.Place{}) }

// Absences lists the present and coming absences of the user, and those in which the user is the
// substitute. Someone who manages approvals sees all.
func Absences(s *access.Session) ([]Absence, error) {
	rows, err := queries(s).ListAbsences(s.Context(), onlyOwn(s))
	if err != nil {
		return nil, err
	}
	list := []Absence{}
	for _, a := range rows {
		list = append(list, Absence{a.AbsenceID, a.UserID, a.UserName, a.SubstituteID, a.SubstituteName, a.StartsAt.Time, a.EndsAt.Time})
	}
	return list, nil
}

func onlyOwn(s *access.Session) *int32 {
	if managesOthers(s) {
		return nil
	}
	me := s.User()
	return &me
}

// AddAbsence names a substitute for a time.
func AddAbsence(s *access.Session, in Absence) error {
	if in.UserID == 0 {
		in.UserID = s.User()
	}
	if in.UserID != s.User() && !managesOthers(s) {
		return access.Refuse(access.Forbidden, "You can only choose a substitute for yourself.")
	}
	p, err := loadPeople(s)
	if err != nil {
		return err
	}
	user, known := p.users[in.UserID]
	substitute := p.users[in.SubstituteID]
	if !known {
		return access.Refuse(access.NotFound, "This user does not exist.")
	}
	if !substitute.active || in.SubstituteID == in.UserID {
		return access.Refuse(access.Invalid, "Choose a colleague who can sign in.")
	}
	if !in.EndsAt.After(in.StartsAt) || in.EndsAt.Before(time.Now()) {
		return access.Refuse(access.Invalid, "The last day must be today or later, and not before the first day.")
	}
	if in.EndsAt.Sub(in.StartsAt) > longestAbsence {
		return access.Refuse(access.Invalid, "Choose at most one year.")
	}
	err = queries(s).AddAbsence(s.Context(), approvaldb.AddAbsenceParams{UserID: in.UserID, SubstituteID: in.SubstituteID,
		StartsAt: pgtype.Timestamptz{Time: in.StartsAt, Valid: true}, EndsAt: pgtype.Timestamptz{Time: in.EndsAt, Valid: true}})
	if err != nil {
		return err
	}
	tell := []int32{in.SubstituteID}
	if in.UserID != s.User() {
		tell = append(tell, in.UserID)
	}
	err = notify.Send(s, tell, notify.Message{Subject: "substitute", Title: substitute.name + " is the substitute for " + user.name,
		Detail: "See Substitutes for the dates. During that time, " + substitute.name + " can answer approvals for " + user.name + ".", Link: "/substitutes"})
	if err != nil {
		return err
	}
	return s.Record("substitute.added", "%s for %s, %s to %s", substitute.name, user.name,
		in.StartsAt.UTC().Format(time.RFC3339), in.EndsAt.UTC().Format(time.RFC3339))
}

// RemoveAbsence ends the right of a substitute at once.
func RemoveAbsence(s *access.Session, id int32) error {
	row, err := queries(s).DeleteAbsence(s.Context(), approvaldb.DeleteAbsenceParams{AbsenceID: id, UserID: onlyOwn(s)})
	if errors.Is(err, pgx.ErrNoRows) {
		return access.Refuse(access.NotFound, "This substitute does not exist.")
	}
	if err != nil {
		return err
	}
	p, err := loadPeople(s)
	if err != nil {
		return err
	}
	return s.Record("substitute.removed", "%s for %s", p.users[row.SubstituteID].name, p.users[row.UserID].name)
}

// Colleagues lists the names of all users who can sign in, to choose a substitute from.
func Colleagues(s *access.Session) ([]Named, error) {
	rows, err := queries(s).ListPeople(s.Context())
	if err != nil {
		return nil, err
	}
	list := []Named{}
	for _, u := range rows {
		if u.IsActive {
			list = append(list, Named{u.UserID, u.Name})
		}
	}
	return list, nil
}
