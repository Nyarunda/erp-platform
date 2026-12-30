package approval

import (
	"slices"

	"github.com/nyarunda/erp-platform/internal/access"
)

// people is everyone in the tenant, as far as approvals need to know.
type people struct {
	users   map[int32]person
	order   []int32 // the users by name
	roles   map[int32]string
	holders map[int32][]holding // of each role
	parents map[int32]*int32    // of each dimension value
	away    map[int32][]int32   // the substitutes of each user who is away now
}

type person struct {
	name    string
	active  bool
	manager *int32
}

// holding is a role that a user has, for one company or all, and for one dimension value or all.
type holding struct {
	userID             int32
	companyID, valueID *int32
}

func loadPeople(w access.Work) (*people, error) {
	q, ctx := queries(w), w.Context()
	p := &people{users: map[int32]person{}, roles: map[int32]string{}, holders: map[int32][]holding{}, parents: map[int32]*int32{}, away: map[int32][]int32{}}
	users, err := q.ListPeople(ctx)
	if err != nil {
		return nil, err
	}
	for _, u := range users {
		p.users[u.UserID] = person{u.Name, u.IsActive, u.ManagerID}
		p.order = append(p.order, u.UserID)
	}
	roles, err := q.ListRoleNames(ctx)
	if err != nil {
		return nil, err
	}
	for _, r := range roles {
		p.roles[r.RoleID] = r.Name
	}
	holdings, err := q.ListHoldings(ctx)
	if err != nil {
		return nil, err
	}
	for _, h := range holdings {
		p.holders[h.RoleID] = append(p.holders[h.RoleID], holding{h.UserID, h.CompanyID, h.ValueID})
	}
	values, err := q.ListParents(ctx)
	if err != nil {
		return nil, err
	}
	for _, v := range values {
		p.parents[v.ValueID] = v.ParentID
	}
	away, err := q.ListAwayNow(ctx)
	if err != nil {
		return nil, err
	}
	for _, a := range away {
		p.away[a.UserID] = append(p.away[a.UserID], a.SubstituteID)
	}
	return p, nil
}

// inside reports whether the line has the value or one below it.
func (p *people) inside(line []int32, top int32) bool {
	return slices.ContainsFunc(line, func(v int32) bool {
		for at := &v; at != nil; at = p.parents[*at] {
			if *at == top {
				return true
			}
		}
		return false
	})
}

// covers reports whether the role is held for the company and for every line. A role that is
// limited to a branch does not cover a document that names no branch.
func (p *people) covers(h holding, companyID int32, places [][]int32) bool {
	if h.companyID != nil && *h.companyID != companyID {
		return false
	}
	return h.valueID == nil || (len(places) > 0 &&
		!slices.ContainsFunc(places, func(line []int32) bool { return !p.inside(line, *h.valueID) }))
}

// approver is one user or role of a step.
type approver struct{ userID, roleID *int32 }

// inOwnRight returns the active users whom the approvers name, without the blocked ones.
func (p *people) inOwnRight(approvers []approver, companyID int32, places [][]int32, blocked []int32) []int32 {
	named := map[int32]bool{}
	for _, a := range approvers {
		if a.userID != nil {
			named[*a.userID] = true
		}
		if a.roleID != nil {
			for _, h := range p.holders[*a.roleID] {
				if p.covers(h, companyID, places) {
					named[h.userID] = true
				}
			}
		}
	}
	return slices.DeleteFunc(slices.Clone(p.order), func(u int32) bool {
		return !named[u] || !p.users[u].active || slices.Contains(blocked, u)
	})
}

// mayAnswer returns everyone who can answer the request now, each with the user they answer for:
// themselves, someone who is away, or someone who passed the request to them.
func (p *people) mayAnswer(r request) map[int32]int32 {
	may := map[int32]int32{}
	if r.row.Status != waiting {
		return may
	}
	var approvers []approver
	for _, a := range r.approvers {
		if a.HasJoined {
			approvers = append(approvers, approver{a.UserID, a.RoleID})
		}
	}
	block := blocked(r.row.AllowOwn, r.row.SenderID, r.row.PreparedBy)
	var spent []int32              // whose approval this step has already
	answered := map[int32]bool{}   // in this step
	before := map[int32]bool{}     // in an earlier step
	forAnother := map[int32]bool{} // in an earlier step, as a substitute
	for _, a := range r.answers {
		if a.StepNo != r.row.StepNo {
			before[a.UserID] = true
			forAnother[a.UserID] = forAnother[a.UserID] || a.ForUserID != nil
			continue
		}
		answered[a.UserID] = true
		if a.ForUserID != nil {
			spent = append(spent, *a.ForUserID)
		} else {
			spent = append(spent, a.UserID)
		}
	}
	own := slices.DeleteFunc(p.inOwnRight(approvers, r.row.CompanyID, r.places, block), func(u int32) bool { return slices.Contains(spent, u) })
	for _, u := range own {
		if !answered[u] && !forAnother[u] {
			may[u] = u
		}
	}
	helpers := func(user int32) []int32 {
		list := slices.Clone(p.away[user])
		for _, x := range r.passes {
			if x.StepNo == r.row.StepNo && x.UserID == user {
				list = append(list, x.ToUserID)
			}
		}
		return list
	}
	for _, absent := range own {
		// When the substitute is away too, theirs is asked as well.
		seen := map[int32]bool{absent: true}
		for ask := []int32{absent}; len(ask) > 0; ask = ask[1:] {
			for _, u := range helpers(ask[0]) {
				if seen[u] {
					continue
				}
				seen[u] = true
				ask = append(ask, u)
				if _, already := may[u]; already || !p.users[u].active || slices.Contains(block, u) || answered[u] || before[u] {
					continue
				}
				may[u] = absent
			}
		}
	}
	return may
}
