// Package notify tells users about things that need them. Every notification goes through Send, so
// that another channel, such as email, can be added here.
package notify

import (
	"time"

	"github.com/nyarunda/erp-platform/internal/access"
	"github.com/nyarunda/erp-platform/internal/notify/notifydb"
)

const rowsPerPage = 50

// Message is what a user reads.
type Message struct {
	Subject string // what it is about, such as approval:12
	Title   string
	Detail  string
	Link    string // a page of this system, such as /approvals/12
}

// Send tells the users.
func Send(w access.Work, users []int32, m Message) error {
	if len(users) == 0 {
		return nil
	}
	return notifydb.New(w.Tx()).AddNotifications(w.Context(), notifydb.AddNotificationsParams{UserIds: users,
		Subject: m.Subject, Title: m.Title, Detail: m.Detail, Link: m.Link})
}

// Clear marks everything about a subject as read, for everyone, because it is dealt with.
func Clear(w access.Work, subject string) error {
	return notifydb.New(w.Tx()).ClearSubject(w.Context(), subject)
}

// RemoveOld removes what was read half a year ago.
func RemoveOld(w access.Work) error { return notifydb.New(w.Tx()).DeleteOld(w.Context()) }

// Notification is a message to the signed-in user.
type Notification struct {
	ID     int64     `json:"id"`
	At     time.Time `json:"at"`
	Title  string    `json:"title"`
	Detail string    `json:"detail"`
	Link   string    `json:"link"`
	Read   bool      `json:"read"`
}

// List returns the user's notifications, newest first, starting before a given one.
func List(s *access.Session, before *int64) ([]Notification, error) {
	rows, err := notifydb.New(s.Tx()).ListNotifications(s.Context(), notifydb.ListNotificationsParams{UserID: s.User(), Before: before, MaxRows: rowsPerPage})
	if err != nil {
		return nil, err
	}
	list := []Notification{}
	for _, n := range rows {
		list = append(list, Notification{n.NotificationID, n.CreatedAt.Time, n.Title, n.Detail, n.Link, n.IsRead})
	}
	return list, nil
}

// Unread is the number at the bell.
type Unread struct {
	Unread int64 `json:"unread"`
}

// CountUnread returns how many notifications the user has not read.
func CountUnread(s *access.Session) (Unread, error) {
	count, err := notifydb.New(s.Tx()).CountUnread(s.Context(), s.User())
	return Unread{count}, err
}

// Seen says which notifications the user has read.
type Seen struct {
	ID       int64 `json:"id"`
	AndOlder bool  `json:"andOlder"`
}

// MarkRead marks one of the user's notifications, or also all older ones.
func MarkRead(s *access.Session, in Seen) error {
	return notifydb.New(s.Tx()).MarkRead(s.Context(), notifydb.MarkReadParams{UserID: s.User(), NotificationID: in.ID, AndOlder: in.AndOlder})
}
