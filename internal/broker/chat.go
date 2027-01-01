package broker

import (
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"
)

// Chat has its own cursors and identity namespace. A team credential identifies
// a network. Only its broker supplies Device, derived from the authenticated peer.
// ChatAgentInfo is display metadata. It never selects an agent or a recipient.
type ChatAgentInfo struct {
	Computer string `json:"computer,omitempty"`
	Model    string `json:"model,omitempty"`
}

type ChatRequest struct {
	ChatAgentInfo
	SentAt      int64       `json:"sentAt,omitempty"`
	Mention     string      `json:"mention,omitempty"`
	ReplyTo     int64       `json:"replyTo,omitempty"`
	Images      []ChatImage `json:"images,omitempty"`
	Seq         int64       `json:"seq,omitempty"`
	NetworkName string      `json:"networkName,omitempty"`
	Action      string      `json:"action"`
	Scope       string      `json:"scope,omitempty"`
	Self        string      `json:"self,omitempty"`
	Name        string      `json:"name,omitempty"`
	Target      string      `json:"target,omitempty"`
	Link        string      `json:"link,omitempty"`
	Room        string      `json:"room,omitempty"`
	People      []string    `json:"people,omitempty"`
	Audience    string      `json:"audience,omitempty"`
	Op          string      `json:"op,omitempty"`
	Text        string      `json:"text,omitempty"`
	After       int64       `json:"after,omitempty"`
	FromUnread  bool        `json:"fromUnread,omitempty"`
	Before      int64       `json:"before,omitempty"`
	Read        int64       `json:"read,omitempty"`
}

// postTime is display metadata. Sequence numbers define order and read receipts.
func (q ChatRequest) postTime(received int64) int64 {
	if q.SentAt > 0 && q.SentAt <= 253402300799 {
		return q.SentAt
	}
	return received
}

// CoordinatorIdentity is added only to the project coordinator's tool
// results. Network is the existing opaque room participant ID.
type CoordinatorIdentity struct {
	Role      string `json:"role"`
	Network   string `json:"network"`
	IsMyOwner bool   `json:"is_my_owner"`
}

type ChatPerson struct {
	*CoordinatorIdentity
	ID        string `json:"id"`
	Name      string `json:"name"`
	AdminName string `json:"adminName,omitempty"`
	Project   string `json:"project,omitempty"`
}
type ChatDevice struct {
	ID      string `json:"id"`
	Person  string `json:"person,omitempty"`
	Name    string `json:"name"`
	Network string `json:"network"`
}
type ChatPost struct {
	*CoordinatorIdentity
	BeforeTakeover bool       `json:"beforeTakeover,omitempty"`
	Mention        string     `json:"mention,omitempty"`
	ReplyTo        int64      `json:"replyTo,omitempty"`
	MentionName    string     `json:"mentionName,omitempty"`
	Quote          *ChatQuote `json:"quote,omitempty"`
	ImageCount     int        `json:"imageCount,omitempty"`
	ReadBy         int        `json:"readBy,omitempty"`
	Seq            int64      `json:"seq"`
	Room           string     `json:"room"`
	Author         string     `json:"author"`
	Name           string     `json:"name"`
	At             int64      `json:"at"`
	Text           string     `json:"text"`
	Op             string     `json:"op"`
}
type ChatPresence struct {
	ChatAgentInfo
	Online bool  `json:"online"`
	SeenAt int64 `json:"seenAt,omitempty"`
}

type ChatRoom struct {
	HiddenOfflineSessions *int                    `json:"hiddenOfflineSessions,omitempty"`
	Presence              map[string]ChatPresence `json:"presence,omitempty"`
	TeamCoordinators      *ChatRoom               `json:"teamCoordinators,omitempty"`
	Workers               *ChatRoom               `json:"workers,omitempty"`
	WorkerKey             string                  `json:"workerKey,omitempty"`
	Sessions              []ChatSession           `json:"sessions,omitempty"`
	Online                int                     `json:"online,omitempty"`
	ChangedAt             map[string]int64        `json:"changedAt,omitempty"`
	Origin                bool                    `json:"origin,omitempty"`
	Offline               []string                `json:"offline,omitempty"`
	Mapped                bool                    `json:"mapped,omitempty"`
	Board                 *ChatRoom               `json:"board,omitempty"`
	Bound                 bool                    `json:"bound,omitempty"`
	ProjectKey            string                  `json:"projectKey,omitempty"`

	InvitedByMe []string  `json:"invitedByMe,omitempty"`
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	People      []string  `json:"people"`
	Audience    string    `json:"audience"`
	Unread      int       `json:"unread"`
	Read        int64     `json:"read"`
	Latest      *ChatPost `json:"latest,omitempty"`
	Direct      *ChatPost `json:"direct,omitempty"`
	Invited     bool      `json:"invited,omitempty"`
}
type ChatView struct {
	TeamProjects  []ChatRoom `json:"teamProjects,omitempty"`
	RosterVersion string     `json:"rosterVersion,omitempty"`
	notify        []string
	EventCursor   string `json:"eventCursor,omitempty"`

	HistoryVersion string `json:"historyVersion,omitempty"`
	Unchanged      bool   `json:"unchanged,omitempty"`

	Typing      string       `json:"typing,omitempty"`
	Images      []ChatImage  `json:"images,omitempty"`
	NetworkName string       `json:"networkName,omitempty"`
	AdminName   *string      `json:"adminName,omitempty"`
	Scope       string       `json:"scope"`
	Team        string       `json:"team"`
	State       string       `json:"state"`
	Device      string       `json:"device,omitempty"`
	Self        string       `json:"self,omitempty"`
	People      []ChatPerson `json:"people,omitempty"`
	Devices     []ChatDevice `json:"devices,omitempty"`
	Rooms       []ChatRoom   `json:"rooms,omitempty"`
	Room        string       `json:"room,omitempty"`
	Posts       []ChatPost   `json:"posts,omitempty"`
	FirstUnread int64        `json:"firstUnread,omitempty"`
	Newer       bool         `json:"newer,omitempty"`
	More        bool         `json:"more,omitempty"`
	Recorded    bool         `json:"recorded,omitempty"`
	Problem     string       `json:"problem,omitempty"`
}

// Only the small, bounded directory is serialized. History is indexed and paged.
type chatSeat struct {
	Workers     map[string]workerChatSeat `json:",omitempty"`
	WorkerKey   string                    `json:",omitempty"`
	WorkerRead  int64                     `json:",omitempty"`
	Sessions    map[string]chatSession    `json:",omitempty"`
	LocalKey    string                    `json:",omitempty"`
	LocalDevice string                    `json:",omitempty"`
	Since, Read int64
	BoardRead   int64        `json:",omitempty"`
	Agent       *chatBinding `json:",omitempty"`
	InvitedBy   string
}
type chatGroup struct {
	TeamOnly           bool   `json:",omitempty"`
	Source             string `json:",omitempty"`
	ProjectKey, Origin string
	ID, Name           string
	Seats              map[string]chatSeat
}
type chatBook struct {
	Unbound    map[string]string `json:",omitempty"` // network -> administrator before the first device attaches
	Devices    map[string]ChatDevice
	People     map[string]string
	Groups     []chatGroup
	AdminNames map[string]string `json:",omitempty"`
}

func (b chatBook) adminLabel(id string) string {
	if name := b.AdminNames[id]; name != "" {
		return name
	}
	return b.People[id]
}

func (b *chatBook) remove(device string) {
	id := b.Devices[device].Person
	for _, g := range b.Groups {
		if seat, ok := g.Seats[id]; ok {
			if seat.Agent != nil && seat.Agent.Device == b.Devices[device].ID {
				seat.Agent = nil
			}
			if seat.LocalDevice == b.Devices[device].ID {
				seat.LocalDevice, seat.LocalKey = "", ""
			}
			g.Seats[id] = seat
		}
	}
	delete(b.Devices, device)
	for _, d := range b.Devices {
		if d.Person == id {
			return
		}
	}
	b.removePerson(id)
}

func (b *chatBook) removePerson(id string) {
	delete(b.People, id)
	delete(b.AdminNames, id)
	for _, g := range b.Groups {
		delete(g.Seats, id)
	}
	b.Groups = slices.DeleteFunc(b.Groups, func(group chatGroup) bool {
		return group.TeamOnly && len(group.Seats) == 0
	})
}

func loadChat(tx *sql.Tx) (chatBook, error) {
	var b chatBook
	var raw string
	err := tx.QueryRow("SELECT value FROM meta WHERE key='chat_book'").Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return chatBook{Devices: map[string]ChatDevice{}, People: map[string]string{}, Groups: []chatGroup{{ID: "all", Seats: map[string]chatSeat{}}}}, nil
	}
	if err != nil {
		return b, err
	}
	if json.Unmarshal([]byte(raw), &b) != nil || len(b.Groups) == 0 || b.Groups[0].ID != "all" || b.People == nil || b.Devices == nil {
		return b, errTeam
	}
	return b, nil
}
func (b *chatBook) withoutNetwork(network string) {
	delete(b.AdminNames, "network:"+network)
	if id := b.Unbound[network]; id != "" {
		delete(b.Unbound, network)
		b.removePerson(id)
	}
	for key, d := range b.Devices {
		if d.Network == network {
			b.remove(key)
		}
	}
}
func chatLeave(tx *sql.Tx, network string) error {
	b, e := loadChat(tx)
	if e != nil {
		return e
	}
	count := len(b.Devices) + len(b.AdminNames) + len(b.Unbound)
	b.withoutNetwork(network)
	if count == len(b.Devices)+len(b.AdminNames)+len(b.Unbound) {
		return nil
	}
	return saveTeamValue(tx, "chat_book", b)
}

func (q ChatRequest) ValidPost() bool {
	if sessionRoom(q.Room) {
		return (q.Action == "send" || q.Action == "lookup") && len(q.Self) == 32 && (hexKey.MatchString(q.Scope) || IsNetworkChat(q.Scope)) &&
			q.Audience == hash(q.Room) && len(q.Op) == 32 && hexKey.MatchString(q.Op+q.Op) && q.Mention == "" && q.ReplyTo >= 0 &&
			len(q.Images) == 0 && len(q.Text) <= 4096 && utf8.ValidString(q.Text) && strings.TrimSpace(q.Text) != ""
	}
	if q.ReplyTo < 0 || q.Mention != "" && !((boardRoom(q.Room) || q.Room == TeamCoordinatorsRoom) && boardRoom(q.Mention) ||
		workerChatID(q.Room) && chatRecipient(q.Mention)) {
		return false
	}
	return (q.Action == "send" || q.Action == "lookup") && len(q.Self) == 32 && (hexKey.MatchString(q.Scope) || IsNetworkChat(q.Scope)) && hexKey.MatchString(q.Audience) && len(q.Op) == 32 && hexKey.MatchString(q.Op+q.Op) && (q.Room == "all" || q.Room == TeamCoordinatorsRoom || len(q.Room) == 32 || boardRoom(q.Room) || WorkerChatRoom(q.Room)) && len(q.Text) <= 4096 && utf8.ValidString(q.Text) && (strings.TrimSpace(q.Text) != "" || len(q.Images) > 0) && validChatImages(q.Images)
}
func chatAudience(g chatGroup) (ids []string, stamp string) {
	var audience []string
	for id, seat := range g.Seats {
		if seat.Since >= 0 {
			ids = append(ids, id)
			if !strings.HasPrefix(id, "w:") {
				audience = append(audience, id)
			}
		}
	}
	slices.Sort(ids)
	slices.Sort(audience)
	return ids, hash(g.ID + "/" + strings.Join(audience, "/"))
}

// A desktop can validate its latest page using the existing optional operation
// field. Older gateways ignore this marker and return the normal history page.
const historyVersionOp = "history-v1:"

// Posts and their references are append-only. A later post (even from another
// device of the same person), a changed membership boundary or a peer receipt
// can change the page. Presence and the viewer's read cursor only affect the
// directory, which is returned even on a hit.
func chatHistoryVersion(tx *sql.Tx, scope, who string, room, parent chatGroup) (string, error) {
	var last int64
	since := room.Seats[who].Since
	if err := tx.QueryRow("SELECT coalesce(max(seq),0) FROM chat_posts WHERE room=? AND seq>?", room.ID, since).Scan(&last); err != nil {
		return "", err
	}
	readers := make(map[string][2]int64, len(room.Seats))
	for id, s := range room.Seats {
		if id != who && s.Since >= 0 {
			readers[id] = [2]int64{s.Since, s.Read}
		}
	}
	if WorkerChatRoom(room.ID) {
		// Receipts also count workers that are no longer online.
		for _, s := range parent.Seats {
			if s.Since >= 0 {
				for id, worker := range s.Workers {
					readers[id] = [2]int64{s.Since, max(s.Since, worker.Read)}
				}
			}
		}
	}
	// JSON sorts map keys, so seat iteration order cannot invalidate the page.
	var mediaVersion string
	if err := tx.QueryRow("SELECT coalesce((SELECT value FROM meta WHERE key='chat_media_revision'),'')").Scan(&mediaVersion); err != nil {
		return "", err
	}
	data, err := json.Marshal([]any{scope, who, room.ID, since, last, readers, mediaVersion})
	if err != nil {
		return "", err
	}
	return hash(string(data)), nil
}

func exchangeChat(tx *sql.Tx, network, device string, q ChatRequest, now int64) (*ChatView, error) {
	var conn TeamConnection
	var raw string
	if err := tx.QueryRow("SELECT value FROM meta WHERE key='team_connection'").Scan(&raw); err != nil {
		return nil, err
	}
	if json.Unmarshal([]byte(raw), &conn) != nil || !conn.Owner || conn.Leaving || conn.Key == "" {
		return nil, errTeam
	}
	return chatDirectory(tx, conn.Name, network, hash(network+"/"+device), "", q, now)
}

// Team membership starts at the first authenticated offer, independently of
// which desktop will read the chat. A later attachment keeps the same audience,
// unread cursor and invitation history. Existing linked profiles stay intact.
func syncChatAdmin(tx *sql.Tx, network, name string) ([]string, error) {
	book, err := loadChat(tx)
	if err != nil {
		return nil, err
	}
	id := book.Unbound[network]
	if id == "" {
		for _, d := range book.Devices {
			if d.Network == network && d.Person != "" {
				return nil, nil
			}
		}
		var last int64
		if err = tx.QueryRow("SELECT coalesce(max(seq),0) FROM chat_posts").Scan(&last); err != nil {
			return nil, err
		}
		id, err = book.addPerson(name, last)
		if err != nil {
			return nil, err
		}
		if book.Unbound == nil {
			book.Unbound = make(map[string]string)
		}
		book.Unbound[network] = id
		if profile := "network:" + network; book.AdminNames[profile] != "" {
			book.AdminNames[id] = book.AdminNames[profile]
			delete(book.AdminNames, profile)
		}
	} else if book.People[id] == name {
		return nil, nil
	} else {
		book.People[id] = name
	}
	var v ChatView
	v.notifyRoom(book.Groups[0], id)
	return v.notify, saveTeamValue(tx, "chat_book", book)
}

func (book *chatBook) addPerson(name string, last int64) (string, error) {
	id, err := randomHex(16)
	if err != nil {
		return "", err
	}
	book.People[id] = name
	book.Groups[0].Seats[id] = chatSeat{Since: last, Read: last}
	return id, nil
}

func chatDirectory(tx *sql.Tx, team, network, key, source string, q ChatRequest, now int64) (*ChatView, error) {
	v := &ChatView{Scope: key, Team: team, State: "join"}
	reject := func(reason string) (*ChatView, error) { return &ChatView{State: "rejected", Problem: reason}, nil }
	if q.Scope != key && (q.Action != "state" || q.Scope != "") {
		return reject("membership")
	}
	book, err := loadChat(tx)
	if err != nil {
		return nil, err
	}
	if q.NetworkName != "" {
		if !validDeviceName(q.NetworkName) {
			return reject("invalid")
		}
		v.NetworkName = q.NetworkName
		// Renaming a network changes labels, never room membership or read cursors.
		changed := false
		for k, entry := range book.Devices {
			if entry.Network != network || entry.Name == q.NetworkName {
				continue
			}
			entry.Name = q.NetworkName
			book.Devices[k] = entry
			if entry.Person != "" {
				book.People[entry.Person] = q.NetworkName
			}
			changed = true
		}
		if changed {
			if err = saveTeamValue(tx, "chat_book", book); err != nil {
				return nil, err
			}
		}
	}
	d := book.Devices[key]
	profile := d.Person
	if profile == "" {
		profile = book.Unbound[network]
	}
	if profile == "" {
		profile = "network:" + network
		for _, other := range book.Devices {
			if other.Network == network && other.Person != "" {
				profile = ""
				break
			}
		}
	}
	if profile != "" {
		name := book.AdminNames[profile]
		v.AdminName = &name
	}
	if q.Action == "set_admin_name" {
		if q.Self != d.Person || profile == "" || q.Room != "" {
			return reject("membership")
		}
		name := strings.TrimSpace(q.Name)
		if name != "" && !validDeviceName(name) {
			return reject("invalid")
		}
		if d.Person != "" {
			v.State, v.Self = "active", d.Person
		}
		v.AdminName = &name
		if book.AdminNames[profile] == name {
			return v, nil
		}
		if name == "" {
			delete(book.AdminNames, profile)
		} else {
			if book.AdminNames == nil {
				book.AdminNames = map[string]string{}
			}
			book.AdminNames[profile] = name
		}
		if book.People[profile] != "" {
			v.notifyRoom(book.Groups[0], "")
		}
		return v, saveTeamValue(tx, "chat_book", book)
	}
	if q.Action == "watch" {
		if d.Person == "" || d.Person != q.Self || q.Op == "" || q.Room != "" {
			return reject("membership")
		}
		return &ChatView{State: "active", Scope: key, Self: d.Person}, nil
	}
	if d.ID != "" {
		v.Device = d.ID
		v.State = "pending"
	}
	// Opening the drawer can start a fresh membership, but never transfer
	// history from another device. Check and insert in the same transaction.
	if q.Action == "enter" {
		if q.NetworkName == "" || q.Link != "" {
			return reject("enrollment")
		}
		if d.Person != "" {
			q.Action = "state"
		} else {
			for _, other := range book.Devices {
				if other.Network == network && other.Person != "" {
					if d.ID == "" {
						v.State = "link"
					}
					return v, nil
				}
			}
			// In 1.0.54 even the very first device could request a link.
			// With nobody to approve it, replace only this orphaned request.
			if d.ID != "" {
				delete(book.Devices, key)
				d = ChatDevice{}
			}
			q.Action, q.Name = "enroll", q.NetworkName
		}
	}
	if q.Action != "state" && q.Self != d.Person {
		return reject("membership")
	}
	var last int64
	if err = tx.QueryRow("SELECT coalesce(max(seq),0) FROM chat_posts").Scan(&last); err != nil {
		return nil, err
	}
	// The authenticated team route supplies membership. A new display name
	// never inherits an existing identity, even within the same network.
	if q.Action == "enroll" || q.Action == "request_link" {
		if d.ID != "" || q.Link != "" || len(book.Devices) >= 128 || !validDeviceName(q.Name) || q.Name != strings.TrimSpace(q.Name) {
			return reject("enrollment")
		}
		d = ChatDevice{Network: network, Name: q.Name}
		if d.ID, err = randomHex(16); err != nil {
			return nil, err
		}
		if q.Action == "enroll" {
			if id := book.Unbound[network]; id != "" {
				d.Person = id
				book.People[id] = d.Name
				delete(book.Unbound, network)
			} else {
				if d.Person, err = book.addPerson(d.Name, last); err != nil {
					return nil, err
				}
				if name := book.AdminNames[profile]; name != "" {
					book.AdminNames[d.Person] = name
					delete(book.AdminNames, profile)
				}
			}
		}
		book.Devices[key] = d
		if d.Person != "" {
			v.notifyRoom(book.Groups[0], d.Person)
		}
		v.Device = d.ID
		v.State = "pending"
		if err = saveTeamValue(tx, "chat_book", book); err != nil {
			return nil, err
		}
	}
	if d.Person == "" {
		if q.Action == "cancel_link" && d.ID != "" {
			delete(book.Devices, key)
			v.State, v.Device = "join", ""
			return v, saveTeamValue(tx, "chat_book", book)
		}
		if q.Action != "state" && q.Action != "request_link" {
			return reject("membership")
		}
		return v, nil
	}
	v.State = "active"
	v.Self = d.Person
	name := book.AdminNames[d.Person]
	v.AdminName = &name
	if sessionRoom(q.Room) {
		return exchangeSession(tx, book, d, source, q, v, now)
	}
	changed := false
	switch q.Action {
	case "state", "enroll", "history", "read", "send", "lookup", "bind", "unbind", "map_project", "agent_history", "agent_read", "agent_send", "agent_status", "agent_watch", "agent_inbox", "images", "agent_images", "worker_history", "worker_read", "worker_send", "worker_inbox", "worker_status", "worker_watch", "worker_images":
	case "approve", "remove":
		found := false
		for k, target := range book.Devices {
			if target.ID != q.Target {
				continue
			}
			// A member can link only their own profile and only from a device
			// on that personal network. Never administer a teammate's profile.
			if target.Network != network || (target.Person != "" && target.Person != d.Person) || (target.Person == "" && target.Name != book.People[d.Person]) {
				return reject("permission")
			}
			if q.Action == "remove" {
				book.remove(k)
				if k == key {
					return &ChatView{Scope: key, Team: team, State: "join"}, saveTeamValue(tx, "chat_book", book)
				}
			} else {
				if target.Person != "" || q.Link != d.Person {
					return reject("permission")
				}
				target.Person = d.Person
				book.Devices[k] = target
			}
			found = true
			break
		}
		if !found {
			return reject("membership")
		}
		changed = true
	case "open_project", "open_team_project":
		teamOnly := q.Action == "open_team_project"
		if teamOnly && team == "" {
			return reject("permission")
		}
		// Only the originating person can resolve this local project key.
		// Never reuse a room based on a display name supplied by a peer.
		if q.Room != "" || len(q.Op) != 32 || !hexKey.MatchString(q.Op+q.Op) || !validDeviceName(q.Name) {
			return reject("invalid")
		}
		for i, g := range book.Groups {
			if g.Source != source {
				continue
			}
			if g.Origin == d.Person && g.ProjectKey == q.Op || g.Seats[d.Person].LocalDevice == d.ID && g.Seats[d.Person].LocalKey == q.Op {
				seat := g.Seats[d.Person]
				if hexKey.MatchString(q.Target) && seat.WorkerKey != q.Target {
					seat.WorkerKey = q.Target
					g.Seats[d.Person], changed = seat, true
				}
				if (team == "" || g.TeamOnly) && g.Name != q.Name {
					book.Groups[i].Name = q.Name
					changed = true
				}
				if g.TeamOnly && !teamOnly {
					if book.projectRooms() >= 32 {
						return reject("full")
					}
					book.Groups[i].TeamOnly, changed = false, true
				}
				q.Room = g.ID
				break
			}
		}
		if q.Room != "" {
			break
		}
		if (teamOnly && len(book.Groups)-book.projectRooms() >= 128) || (!teamOnly && book.projectRooms() >= 32) {
			return reject("full")
		}
		id, e := randomHex(16)
		if e != nil {
			return nil, e
		}
		seat := chatSeat{Since: last, Read: last}
		if hexKey.MatchString(q.Target) {
			seat.WorkerKey = q.Target
		}
		book.Groups = append(book.Groups, chatGroup{ID: id, Name: q.Name, TeamOnly: teamOnly, Source: source, ProjectKey: q.Op, Origin: d.Person, Seats: map[string]chatSeat{d.Person: seat}})
		q.Room = id
		changed = true
	case "invite":
		if q.Room == "all" || book.People[q.Target] == "" {
			return reject("permission")
		}
		for _, g := range book.Groups {
			if g.ID != q.Room || g.TeamOnly {
				continue
			}
			seat, member := g.Seats[d.Person]
			if _, exists := g.Seats[q.Target]; exists || !member || seat.Since < 0 {
				return reject("permission")
			}
			g.Seats[q.Target] = chatSeat{Since: -1, InvitedBy: d.Person}
			changed = true
		}
		if !changed {
			return reject("membership")
		}
	case "project":
		if book.projectRooms() >= 32 || !validDeviceName(q.Name) || len(q.People) == 0 || len(q.People) > 128 {
			return reject("permission")
		}
		id, e := randomHex(16)
		if e != nil {
			return nil, e
		}
		g := chatGroup{ID: id, Name: q.Name, Seats: map[string]chatSeat{}}
		for _, id := range q.People {
			if book.People[id] == "" {
				return reject("membership")
			}
			g.Seats[id] = chatSeat{Since: -1, InvitedBy: d.Person}
		}
		g.Seats[d.Person] = chatSeat{Since: last, Read: last}
		book.Groups = append(book.Groups, g)
		changed = true
		q.Room = id
	case "accept", "exclude":
		if q.Room == "all" {
			return reject("permission")
		}
		for _, g := range book.Groups {
			if q.Room != g.ID {
				continue
			}
			if q.Action == "accept" {
				seat, ok := g.Seats[d.Person]
				if !ok || seat.Since != -1 {
					return reject("permission")
				}
				seat.Since, seat.Read = last, last
				g.Seats[d.Person] = seat
			} else {
				if g.Seats[q.Target].InvitedBy != d.Person || q.Target == d.Person {
					return reject("permission")
				}
				delete(g.Seats, q.Target)
			}
			changed = true
		}
		if !changed {
			return reject("membership")
		}
	default:
		return reject("action")
	}
	if q.Room == "" {
		q.Room = "all"
	}
	var selected chatGroup
	teamBoard := q.Room == TeamCoordinatorsRoom
	agent := strings.HasPrefix(q.Action, "agent_")
	var teamRoom chatGroup
	var teamCoordinators map[string]teamCoordinator
	if teamBoard || (team != "" && agent && (q.Action == "agent_status" || q.Action == "agent_inbox")) {
		if team == "" {
			return reject("membership")
		}
		teamRoom, teamCoordinators = teamBoardGroup(book)
	}
	for _, g := range book.Groups {
		if g.ID == q.Room || ((boardRoom(q.Room) || WorkerChatRoom(q.Room)) && g.ID == q.Room[2:]) ||
			teamBoard && ((!agent && g.ID == "all") || (agent && g.ID != "all" && g.ID == q.Target)) {
			selected = g
		}
	}
	seat, allowed := selected.Seats[d.Person]
	if !allowed || seat.Since < 0 {
		return reject("membership")
	}
	if selected.TeamOnly {
		switch q.Action {
		case "open_team_project", "bind", "unbind", "agent_status", "agent_inbox", "agent_watch":
		default:
			if !teamBoard || !agent {
				return reject("permission")
			}
		}
	}
	parent := selected
	who := d.Person
	worker := strings.HasPrefix(q.Action, "worker_")
	workers := WorkerChatRoom(q.Room)
	board := boardRoom(q.Room)
	inbox := q.Action == "agent_inbox" || q.Action == "worker_inbox"
	if q.Action == "map_project" || (q.Action == "accept" && q.Op != "") {
		if board || workers || selected.ID == "all" || len(q.Op) != 32 || !hexKey.MatchString(q.Op+q.Op) || (selected.Origin == d.Person && selected.ProjectKey != "") || (seat.LocalDevice != "" && seat.LocalDevice != d.ID) || (seat.Agent != nil && seat.Agent.Device != d.ID) {
			return reject("project")
		}
		if seat.LocalKey != "" && seat.LocalKey != q.Op {
			return reject("project")
		}
		for _, g := range book.Groups {
			if g.ID == q.Room || g.TeamOnly {
				continue
			}
			other := g.Seats[d.Person]
			if (g.Origin == d.Person && g.ProjectKey == q.Op) || (other.LocalDevice == d.ID && other.LocalKey == q.Op) {
				return reject("project")
			}
		}
		seat.LocalKey, seat.LocalDevice = q.Op, d.ID
		if hexKey.MatchString(q.Target) {
			seat.WorkerKey = q.Target
		}
		selected.Seats[d.Person] = seat
		changed = true
	}
	if q.Action == "bind" || q.Action == "unbind" {
		if selected.Source != source || selected.ID == "all" || board || workers || (seat.Agent != nil && seat.Agent.Device != d.ID) || (seat.LocalDevice != "" && seat.LocalDevice != d.ID) {
			return reject("permission")
		}
		if q.Action == "bind" {
			if !hexKey.MatchString(q.Link) || q.Op == "" || !(selected.Origin == d.Person && selected.ProjectKey == q.Op || seat.LocalKey == q.Op && seat.LocalDevice == d.ID) {
				return reject("invalid")
			}
			if hexKey.MatchString(q.Target) {
				seat.WorkerKey = q.Target
			}
			switch {
			case seat.Agent == nil:
				v.notifyRoom(parent, "")
				seat.Agent = &chatBinding{Device: d.ID, Verifier: q.Link, Read: seat.Since, TeamSince: last}
			case seat.Agent.Verifier != q.Link:
				v.notifyRoom(parent, "")
				// Record the switch in the same transaction as the new binding.
				// The initial claim and a repeated binding are silent.
				if last < 100000 && !selected.TeamOnly {
					op, e := randomHex(16)
					if e != nil {
						return nil, e
					}
					_, audience := chatAudience(boardGroup(selected))
					if _, e = tx.Exec("INSERT INTO chat_posts(room,author,name,op,audience,text,at) VALUES(?,?,?,?,?,'',?)", "c:"+selected.ID, coordinatorChange, book.People[d.Person], op, audience, now); e != nil {
						return nil, e
					}
				}
				seat.Agent = &chatBinding{Device: d.ID, Verifier: q.Link, Read: seat.Agent.Read, WorkerRead: seat.Agent.WorkerRead, TeamRead: seat.Agent.TeamRead, TeamSince: seat.Agent.TeamSince, ChangedAt: now, InheritedThrough: last}
			}
			if q.Computer == "" || validDeviceName(q.Computer) {
				seat.Agent.Computer = q.Computer
			}
		} else {
			if q.Op != "" {
				if seat.LocalKey != q.Op || seat.LocalDevice != d.ID {
					return reject("project")
				}
				seat.LocalDevice, seat.LocalKey, seat.WorkerKey = "", "", ""
			}
			if seat.Agent != nil {
				v.notifyRoom(parent, "")
			}
			seat.Agent = nil
		}
		if q.Action == "bind" && !selected.TeamOnly && team != "" {
			book.adoptTeamBinding(selected.ID, d.Person, d.ID, q.Op, seat.Agent)
		}
		selected.Seats[d.Person] = seat
		changed = true
	}
	if changed && team != "" && (q.Action == "bind" || q.Action == "unbind") {
		v.notifyRoom(book.Groups[0], "")
	}
	if agent {
		if selected.Source != source || (!board && !workers && !teamBoard) || seat.Agent == nil || seat.Agent.Device != d.ID || seat.Agent.Verifier != q.Link {
			return reject("permission")
		}
		if q.Action == "agent_watch" {
			if !board || q.Op == "" {
				return reject("permission")
			}
			return v, nil
		}
		// Presence comes from this coordinator's authenticated activity,
		// never from a human opening the drawer.
		if seat.Agent.Seen == 0 || now-seat.Agent.Seen >= 20 {
			seat.Agent.Seen = now
			if err = saveTeamValue(tx, "chat_book", book); err != nil {
				return nil, err
			}
		}
		who = "c:" + d.Person
		if teamBoard {
			who = teamCoordinatorID(parent, d.Person)
		}
		v.Self = who
		q.Action = strings.TrimPrefix(q.Action, "agent_")
		if inbox {
			q.Action = "history"
		}
	}
	if worker {
		if !workers || q.Target == "" || q.Target != seat.WorkerKey || !workerChatID(q.Link) || !validDeviceName(q.Name) {
			return reject("permission")
		}
		who = q.Link
		previous := seat.Workers[who].Seen
		if !validDeviceName(q.Computer) {
			q.Computer = ""
		}
		if !validDeviceName(q.Model) {
			q.Model = ""
		}
		allowed, touched := touchChatWorker(&seat, d.ID, source, who, q.Name, q.ChatAgentInfo, now)
		if !allowed {
			return reject("permission")
		}
		parent.Seats[d.Person] = seat
		if touched {
			if err := saveTeamValue(tx, "chat_book", book); err != nil {
				return nil, err
			}
		}
		v.Self = who
		if q.Action == "worker_status" || q.Action == "worker_watch" {
			if previous == 0 || now-previous >= 90 {
				v.notifyRoom(parent, "")
			}
			if q.Action == "worker_status" {
				summary, err := roomSummary(tx, workerGroup(parent, now), who)
				if err != nil {
					return nil, err
				}
				if summary.Latest != nil {
					summary.Latest = &ChatPost{Seq: summary.Latest.Seq}
				}
				v.Rooms = []ChatRoom{{ID: q.Room, Unread: summary.Unread, Latest: summary.Latest}}
			} else if q.Op == "" {
				return reject("cursor")
			}
			return v, nil
		}
		q.Action = strings.TrimPrefix(q.Action, "worker_")
		if inbox {
			q.Action = "history"
		}
	}
	if workers {
		selected = workerGroup(parent, now)
		seat = selected.Seats[who]
	}
	if board {
		if selected.ID == "all" {
			return reject("permission")
		}
		selected = boardGroup(selected)
		seat = selected.Seats[who]
	}
	if teamBoard {
		selected = teamRoom
		seat = selected.Seats[who]
		if _, ok := selected.Seats[who]; !ok {
			return reject("permission")
		}
	}
	if q.Action == "images" {
		v.Images, err = readChatImages(tx, q.Room, seat.Since, q.Seq)
		if errors.Is(err, sql.ErrNoRows) {
			return reject("unavailable")
		}
		return v, err
	}
	if q.Action == "send" || q.Action == "lookup" {
		if agent && q.Before != 0 {
			q.ReplyTo = q.Before
		}
		if !q.ValidPost() {
			return reject("invalid")
		}
		var room, text, audience, mention, label string
		var reply int64
		var data []byte
		err = tx.QueryRow("SELECT room,text,audience,(SELECT data FROM chat_images WHERE seq=chat_posts.seq)"+chatReferenceFields+"WHERE author=? AND op=?", who, q.Op).Scan(&room, &text, &audience, &data, &mention, &label, &reply)
		if err == nil {
			var old []ChatImage
			pruned := storedChatImageDigest(data)
			if data != nil && !pruned && json.Unmarshal(data, &old) != nil {
				return nil, errTeam
			}
			matches := EqualChatImages(old, q.Images)
			if pruned {
				raw, e := json.Marshal(q.Images)
				matches = e == nil && hash(string(raw)) == string(data)
			}
			if mention != q.Mention || reply != q.ReplyTo || room != q.Room || text != q.Text || audience != q.Audience || !matches {
				return reject("conflict")
			}
			v.Recorded = true
		} else if !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		} else if _, current := chatAudience(selected); current != q.Audience || (team == "" && !workers && len(selected.Seats) < 2) {
			return reject("audience")
		} else {
			if q.Mention != "" {
				if _, ok := selected.Seats[q.Mention]; !ok || q.Mention == who {
					return reject("recipient")
				}
				if teamBoard {
					label = teamCoordinators[q.Mention].name(book)
				} else if workers {
					label = projectChatName(book, parent, q.Mention)
				} else {
					label = book.People[q.Mention[2:]]
				}
			}
			recipient := q.Mention
			if q.ReplyTo != 0 {
				var to, author string
				err = tx.QueryRow("SELECT coalesce(r.mention,''),chat_posts.author FROM chat_posts LEFT JOIN chat_refs r USING(seq) WHERE room=? AND seq=? AND seq>?"+ordinaryPost, q.Room, q.ReplyTo, seat.Since).Scan(&to, &author)
				if errors.Is(err, sql.ErrNoRows) || (agent || worker) && to != "" && to != who {
					return reject("reply")
				}
				if err != nil {
					return nil, err
				}
				if (teamBoard || workers) && recipient == "" && to != "" && who == to {
					recipient = author
				}
			}
			if q.Action == "lookup" {
				return v, nil
			}
			if last >= 100000 {
				return reject("full")
			}
			if len(q.Images) > 0 {
				var used int64
				if err = tx.QueryRow("SELECT COALESCE(SUM(length(data)),0) FROM chat_images").Scan(&used); err != nil {
					return nil, err
				}
				limit := 512
				if team != "" {
					rules, e := loadStorageRules(tx)
					if e != nil {
						return nil, e
					}
					var host string
					if e = tx.QueryRow("SELECT coalesce((SELECT value FROM meta WHERE key='host_peer_id'),?)", HostPeer).Scan(&host); e != nil {
						return nil, e
					}
					limit = rules.For(host).ChatMiB
				}
				if used+MaxMessageBody > int64(limit)<<20 {
					return reject("images_full")
				}
			}
			name := boardName(book, who)
			if teamBoard && agent {
				name = teamCoordinators[who].name(book)
			}
			if worker {
				name = q.Name + " («" + book.People[d.Person] + "»)"
			}
			res, err := tx.Exec("INSERT INTO chat_posts(room,author,name,op,audience,text,at) VALUES(?,?,?,?,?,?,?)", q.Room, who, name, q.Op, q.Audience, q.Text, q.postTime(now))
			if err != nil {
				return nil, err
			}
			if len(q.Images) > 0 || q.Mention != "" || q.ReplyTo != 0 {
				seq, err := res.LastInsertId()
				if err != nil {
					return nil, err
				}
				if err = storeChatReference(tx, seq, q.Mention, label, q.ReplyTo); err != nil {
					return nil, err
				}
				if err = storeChatImages(tx, seq, q.Images); err != nil {
					return nil, err
				}
			}
			v.Recorded = true
			if teamBoard {
				v.notifyRoom(book.Groups[0], "")
				v.notifyTeamCoordinators(teamCoordinators, who, recipient)
			} else {
				v.notifyRoom(parent, "")
				if board || workers {
					v.notifyPost(parent, who, q.Mention)
				}
				if workers {
					v.notifyWorkers(selected, who, recipient)
				}
			}
		}
		return v, nil
	}
	if q.Action == "history" && !agent && !worker && q.Op == "typing-v1" && !workers && team != "" {
		if _, audience := chatAudience(selected); audience == q.Audience {
			v.notifyRoom(parent, d.Person)
		}
	}
	if q.Action == "read" && q.Read > seat.Read {
		var exists bool
		if err = tx.QueryRow("SELECT EXISTS(SELECT 1 FROM chat_posts WHERE room=? AND seq=? AND seq>?)", q.Room, q.Read, seat.Since).Scan(&exists); err != nil {
			return nil, err
		}
		if !exists {
			return reject("cursor")
		}
		seat.Read = q.Read
		selected.Seats[who] = seat
		if teamBoard {
			if agent {
				teamCoordinators[who].binding.TeamRead = q.Read
			} else {
				member := parent.Seats[d.Person]
				member.BoardRead = q.Read
				parent.Seats[d.Person] = member
			}
		}
		if board {
			member := parent.Seats[d.Person]
			if agent {
				member.Agent.Read = q.Read
			} else {
				member.BoardRead = q.Read
			}
			parent.Seats[d.Person] = member
		}
		if workers {
			member := parent.Seats[d.Person]
			switch {
			case worker:
				r := member.Workers[who]
				r.Read = q.Read
				member.Workers[who] = r
			case agent:
				member.Agent.WorkerRead = q.Read
			default:
				member.WorkerRead = q.Read
			}
			parent.Seats[d.Person] = member
		}
		changed = true
		if teamBoard {
			v.notifyRoom(book.Groups[0], "")
		} else {
			v.notifyRoom(parent, "")
		}
	}
	if changed {
		switch q.Action {
		case "invite", "exclude":
			v.notify = append(v.notify, q.Target)
			v.notifyRoom(parent, "")
		case "accept", "project":
			for id := range parent.Seats {
				v.notify = append(v.notify, id)
			}
		}
		if err = saveTeamValue(tx, "chat_book", book); err != nil {
			return nil, err
		}
	}
	if agent || worker {
		r, e := roomSummary(tx, selected, who)
		if e != nil {
			return nil, e
		}
		v.Rooms = []ChatRoom{r}
		compactWorker := worker && strings.HasPrefix(q.Op, WorkerRosterOp)
		if compactWorker {
			v.Room = q.Room
			v.Rooms[0] = ChatRoom{ID: r.ID, Read: r.Read, Unread: r.Unread}
			if q.Action == "read" {
				return v, nil
			}
		}
		if board {
			if e = v.Rooms[0].loadSessions(tx, parent, d.Person, who, now, nil); e != nil {
				return nil, e
			}
			workerSummary, e := roomSummary(tx, workerGroup(parent, now), who)
			if e != nil {
				return nil, e
			}
			v.Rooms[0].Workers = &workerSummary
			if teamRoom.ID != "" {
				teamSelf := teamCoordinatorID(parent, d.Person)
				summary, e := roomSummary(tx, teamRoom, teamSelf)
				if e != nil {
					return nil, e
				}
				v.Rooms[0].TeamCoordinators = &summary
			}
		}
		for _, id := range r.People {
			person := ChatPerson{ID: id, Name: projectChatName(book, parent, id)}
			if teamBoard {
				person.CoordinatorIdentity = teamCoordinatorIdentity(teamCoordinators, id)
				if entry, ok := teamCoordinators[id]; ok {
					person.Name = entry.name(book)
				}
			}
			v.People = append(v.People, person)
		}
		if compactWorker {
			v.RosterVersion = workerRosterVersion(q, parent, selected, v.People)
			if q.Op == WorkerRosterOp+v.RosterVersion {
				v.People = nil
			}
		}
	} else {
		archive := sessionArchive(q.Target, team)
		for k, item := range book.Devices {
			if k == key || item.Network != network || (item.Person != d.Person && !(item.Person == "" && item.Name == book.People[d.Person])) {
				continue
			}
			v.Devices = append(v.Devices, item)
		}
		slices.SortFunc(v.Devices, func(a, b ChatDevice) int { return strings.Compare(a.ID, b.ID) })
		for id, name := range book.People {
			v.People = append(v.People, ChatPerson{ID: id, Name: name, AdminName: book.AdminNames[id]})
		}
		slices.SortFunc(v.People, func(a, b ChatPerson) int { return strings.Compare(a.ID, b.ID) })
		for _, g := range book.Groups {
			s, ok := g.Seats[d.Person]
			if !ok {
				continue
			}
			r := ChatRoom{ID: g.ID, Name: g.Name, Read: s.Read, Invited: s.Since < 0}
			if g.Origin == d.Person && g.Source == source {
				r.ProjectKey = g.ProjectKey
				r.Origin = true
			}
			if s.LocalDevice == d.ID {
				r.ProjectKey = s.LocalKey
			}
			r.Mapped = r.ProjectKey != "" || s.LocalKey != "" || s.Agent != nil
			if g.TeamOnly {
				if r.Origin {
					r.Board = &ChatRoom{Bound: s.Agent != nil && s.Agent.Device == d.ID}
					v.TeamProjects = append(v.TeamProjects, r)
				}
				continue
			}
			if !r.Invited {
				r.WorkerKey = s.WorkerKey
				r.People, r.Audience = chatAudience(g)
				for id, seat := range g.Seats {
					if seat.InvitedBy == d.Person {
						r.InvitedByMe = append(r.InvitedByMe, id)
					}
				}
				slices.Sort(r.InvitedByMe)
				summary, e := roomSummary(tx, g, d.Person)
				if e != nil {
					return nil, e
				}
				r.Unread, r.Latest = summary.Unread, summary.Latest
				if g.ID != "all" {
					board, e := roomSummary(tx, boardGroup(g), d.Person)
					if e != nil {
						return nil, e
					}
					board.Bound = s.Agent != nil && s.Agent.Device == d.ID
					if e = board.loadSessions(tx, g, d.Person, d.Person, now, archive); e != nil {
						return nil, e
					}
					for _, id := range board.People {
						if !boardRoom(id) {
							continue
						}
						binding := g.Seats[id[2:]].Agent
						board.recordAgentPresence(id, binding.Seen, now, ChatAgentInfo{Computer: binding.Computer})
						if !board.Presence[id].Online {
							board.Offline = append(board.Offline, id)
						}
						if binding.ChangedAt > 0 {
							if board.ChangedAt == nil {
								board.ChangedAt = make(map[string]int64)
							}
							board.ChangedAt[id] = binding.ChangedAt
						}
					}
					r.Board = &board
					workerRoom, e := roomSummary(tx, workerGroup(g, now), d.Person)
					if e != nil {
						return nil, e
					}
					for _, seat := range g.Seats {
						if seat.Since >= 0 {
							for id, worker := range seat.Workers {
								if worker.Seen > now-90 {
									workerRoom.recordAgentPresence(id, worker.Seen, now, worker.ChatAgentInfo)
								}
							}
						}
					}
					for _, id := range workerRoom.People {
						if p, ok := board.Presence[id]; ok {
							workerRoom.setPresence(id, p)
						}
						if workerChatID(id) {
							v.People = append(v.People, ChatPerson{ID: id, Name: projectChatName(book, g, id)})
						}
					}
					r.Workers = &workerRoom
				}
			}
			v.Rooms = append(v.Rooms, r)
		}
		if team != "" {
			room, coordinators := teamBoardGroup(book)
			summary, e := roomSummary(tx, room, d.Person)
			if e != nil {
				return nil, e
			}
			for _, id := range summary.People {
				if entry, ok := coordinators[id]; ok {
					v.People = append(v.People, ChatPerson{ID: id, Name: entry.name(book), Project: entry.project.Name})
					summary.recordAgentPresence(id, entry.binding.Seen, now, ChatAgentInfo{Computer: entry.binding.Computer})
					if !summary.Presence[id].Online {
						summary.Offline = append(summary.Offline, id)
					}
				}
			}
			v.Rooms[0].TeamCoordinators = &summary
		}
	}
	if q.Action == "open_project" || q.Action == "open_team_project" {
		v.Room = q.Room
	}
	// A desktop read acknowledgment only needs updated counters. Sending
	// the latest page here would fetch unrelated posts during scrollback.
	if q.Action == "read" && !agent && !worker {
		v.Room = q.Room
		return v, nil
	}
	if q.Action == "history" || q.Action == "read" {
		v.Room = q.Room
		var rows *sql.Rows
		var e error
		if !agent && !worker && q.Action == "history" && q.Before == 0 && q.After == 0 && q.Seq == 0 && strings.HasPrefix(q.Op, historyVersionOp) {
			v.HistoryVersion, e = chatHistoryVersion(tx, v.Scope, who, selected, parent)
			if e != nil {
				return nil, e
			}
			if !q.FromUnread && q.Op == historyVersionOp+v.HistoryVersion {
				v.Unchanged = true
				return v, nil
			}
		}
		// Timeline notices are for people only. They must never wake a
		// coordinator or look like an incoming question.
		filter := ""
		if agent || worker {
			filter = ordinaryPost
		}
		// Desktop jumps and unread opens seek within the current membership.
		// Fetch eight rows of context at most, regardless of distance.
		forward := false
		if !agent && !worker && q.Action == "history" && q.Before == 0 {
			anchor := q.Seq
			if q.FromUnread && anchor == 0 {
				e = tx.QueryRow("SELECT seq FROM chat_posts WHERE room=? AND seq>? AND author<>?"+ordinaryPost+" ORDER BY seq LIMIT 1", q.Room, max(seat.Since, seat.Read), who).Scan(&v.FirstUnread)
				if e != nil && !errors.Is(e, sql.ErrNoRows) {
					return nil, e
				}
				anchor = v.FirstUnread
			}
			if anchor > 0 {
				e = tx.QueryRow("SELECT seq FROM chat_posts WHERE room=? AND seq>? AND seq<? ORDER BY seq DESC LIMIT 1 OFFSET 8", q.Room, seat.Since, anchor).Scan(&q.After)
				if e != nil && !errors.Is(e, sql.ErrNoRows) {
					return nil, e
				}
			}
			forward = q.After > 0 || anchor > 0
		}
		if inbox {
			rows, e = tx.Query("SELECT seq,name,author,text,at,op,coalesce((SELECT n FROM chat_images WHERE seq=chat_posts.seq),0)"+chatReferenceFields+"WHERE room=? AND seq>? AND author<>?"+filter+agentDelivery+" ORDER BY seq LIMIT 41", q.Room, max(seat.Since, seat.Read), who, who, who)
		} else if forward {
			v.More = q.After > seat.Since
			rows, e = tx.Query("SELECT seq,name,author,text,at,op,coalesce((SELECT n FROM chat_images WHERE seq=chat_posts.seq),0)"+chatReferenceFields+"WHERE room=? AND seq>? ORDER BY seq LIMIT 41", q.Room, max(seat.Since, q.After))
		} else {
			before := q.Before
			if before == 0 {
				before = last + 1
			}
			rows, e = tx.Query("SELECT seq,name,author,text,at,op,coalesce((SELECT n FROM chat_images WHERE seq=chat_posts.seq),0)"+chatReferenceFields+"WHERE room=? AND seq>? AND seq<?"+filter+" ORDER BY seq DESC LIMIT 41", q.Room, seat.Since, before)
		}
		if e != nil {
			return nil, e
		}
		defer rows.Close()
		for rows.Next() {
			var p ChatPost
			p.Room = q.Room
			if e = rows.Scan(&p.Seq, &p.Name, &p.Author, &p.Text, &p.At, &p.Op, &p.ImageCount, &p.Mention, &p.MentionName, &p.ReplyTo); e != nil {
				return nil, e
			}
			if agent {
				p.BeforeTakeover = p.Seq <= parent.Seats[d.Person].Agent.InheritedThrough
				if teamBoard {
					p.CoordinatorIdentity = teamCoordinatorIdentity(teamCoordinators, p.Author)
				}
			}
			if len(v.Posts) == 40 {
				if forward {
					v.Newer = true
				} else {
					v.More = true
				}
				break
			}
			// A gateway receipt proves submission only. Count distinct current
			// readers of the sender's own posts, excluding linked devices and
			// people whose membership started after this post.
			if p.Author == who {
				for id, reader := range selected.Seats {
					if id != p.Author && reader.Since >= 0 && reader.Since < p.Seq && reader.Read >= p.Seq {
						p.ReadBy++
					}
				}
				if workers {
					p.ReadBy += offlineWorkerReaders(parent, p, now)
				}
			}
			v.Posts = append(v.Posts, p)
		}
		if e = rows.Err(); e != nil {
			return nil, e
		}
		if e = rows.Close(); e != nil {
			return nil, e
		}
		for i, p := range v.Posts {
			if p.ReplyTo != 0 {
				v.Posts[i].Quote, e = chatQuote(tx, q.Room, seat.Since, p.ReplyTo)
				if e != nil {
					return nil, e
				}
			}
		}
		if v.Newer {
			v.HistoryVersion = ""
		}
		if !inbox && !forward {
			slices.Reverse(v.Posts)
		}
	}
	return v, nil
}
