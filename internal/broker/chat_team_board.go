package broker

import "slices"

// TeamCoordinatorsRoom shares the team's enrollment and the existing
// project bindings. Its messages and read positions belong to this room.
const TeamCoordinatorsRoom = "team-coordinators"

type teamCoordinator struct {
	project chatGroup
	person  string
	binding *chatBinding
}

func teamCoordinatorID(project chatGroup, person string) string {
	key := project.Seats[person].LocalKey
	if project.Origin == person {
		key = project.ProjectKey
	}
	return "c:" + hash(TeamCoordinatorsRoom + "/" + key + "/" + person)[:32]
}

func (b chatBook) projectRooms() int {
	count := 0
	for _, group := range b.Groups {
		if !group.TeamOnly {
			count++
		}
	}
	return count
}

// An existing team address follows its local project when the owner maps
// that project to a shared room. The old verifier is retired with the entry.
func (b *chatBook) adoptTeamBinding(room, person, device, key string, binding *chatBinding) {
	b.Groups = slices.DeleteFunc(b.Groups, func(group chatGroup) bool {
		if !group.TeamOnly || group.ID == room || group.ProjectKey != key || group.Origin != person {
			return false
		}
		if old := group.Seats[person].Agent; old != nil {
			if old.Device != device {
				return false
			}
			binding.TeamRead, binding.TeamSince = old.TeamRead, old.TeamSince
		}
		return true
	})
}

func (c teamCoordinator) name(book chatBook) string {
	return c.project.Name + " («" + book.People[c.person] + "»)"
}

func teamBoardGroup(book chatBook) (chatGroup, map[string]teamCoordinator) {
	all := book.Groups[0]
	room := chatGroup{ID: TeamCoordinatorsRoom, Seats: make(map[string]chatSeat)}
	coordinators := make(map[string]teamCoordinator)
	for id, seat := range all.Seats {
		room.Seats[id] = chatSeat{Since: seat.Since, Read: max(seat.Since, seat.BoardRead)}
	}
	for _, project := range book.Groups[1:] {
		for person, seat := range project.Seats {
			human, member := all.Seats[person]
			if !member || human.Since < 0 || seat.Since < 0 || seat.Agent == nil {
				continue
			}
			id := teamCoordinatorID(project, person)
			since := max(human.Since, seat.Agent.TeamSince)
			room.Seats[id] = chatSeat{Since: since, Read: max(since, seat.Agent.TeamRead)}
			coordinators[id] = teamCoordinator{project, person, seat.Agent}
		}
	}
	return room, coordinators
}

func (v *ChatView) notifyTeamCoordinators(coordinators map[string]teamCoordinator, author, recipient string) {
	for id, c := range coordinators {
		if id != author && (recipient == "" || recipient == id) {
			v.notify = append(v.notify, inboxKey(c.project.ID, c.person))
		}
	}
}

// Team coordinator addresses identify projects. Network retains the
// enrolled human ID, which can be shared by several coordinators.
func teamCoordinatorIdentity(coordinators map[string]teamCoordinator, id string) *CoordinatorIdentity {
	if boardRoom(id) {
		return &CoordinatorIdentity{Role: "coordinator", Network: coordinators[id].person}
	}
	return &CoordinatorIdentity{Role: "owner", Network: id}
}
