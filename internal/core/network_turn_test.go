package core

import (
	"slices"
	"testing"
)

func TestDeliveryTurn(t *testing.T) {
	var batch []NetOutgoing
	for i := 0; i < 12; i++ {
		batch = append(batch, NetOutgoing{Seq: int64(i + 1), kind: packagePart, To: "updating", task: "upd-p0000000000000000"})
	}
	batch = append(batch, NetOutgoing{Seq: 13, kind: "start", task: "one", To: "ok"}, NetOutgoing{Seq: 14, kind: "cancel", task: "one", To: "ok"}, NetOutgoing{Seq: 15, kind: "event", To: "updating", task: "two"}, NetOutgoing{Seq: 16, kind: "update_cancel_request", To: "updating"}, NetOutgoing{Seq: 17, kind: "progress", To: "other"})
	var sent []int64
	for len(batch) > 0 {
		turn, more := deliveryTurn(batch, 8)
		if len(turn) == 0 || len(turn) > 8 || more != (len(turn) < len(batch)) {
			t.Fatal(turn, more)
		}
		var rest []NetOutgoing
		for _, m := range batch {
			if !slices.ContainsFunc(turn, func(x NetOutgoing) bool { return x.Seq == m.Seq }) {
				rest = append(rest, m)
			}
		}
		for _, m := range turn {
			sent = append(sent, m.Seq)
		}
		batch = rest
	}
	if !slices.Equal(sent, []int64{13, 14, 15, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 16, 17}) {
		t.Fatal(sent)
	}
}

func TestDeliveryTurnVersionProbe(t *testing.T) {
	for _, barrier := range []NetOutgoing{
		{kind: "update_cancel_request"},
		{kind: "unknown"},
		{kind: "event", task: "upd-p0000000000000000"},
	} {
		batch := []NetOutgoing{
			{Seq: 1, kind: packagePart},
			{Seq: 2, kind: packagePart},
			{Seq: 3, kind: "agent_version_request", task: "version-one"},
			{Seq: 4, kind: "cancel", task: "one"},
			{Seq: 5, kind: "agent_version", task: "version-two"},
			barrier,
			{Seq: 7, kind: "progress", task: "two"},
		}
		for limit, want := range map[int][]int64{2: {3, 1}, 8: {3, 4, 5, 1}} {
			turn, more := deliveryTurn(batch, limit)
			var got []int64
			for _, m := range turn {
				got = append(got, m.Seq)
			}
			if !more || !slices.Equal(got, want) {
				t.Fatalf("barrier %q, limit %d: got %v, more %v", barrier.kind, limit, got, more)
			}
		}
	}
}

func TestDuringPackageUpload(t *testing.T) {
	for _, barrier := range []NetOutgoing{
		{kind: packagePart},
		{kind: "update_cancel_request"},
		{kind: "unknown"},
		{kind: "event", task: "upd-p0000000000000000"},
	} {
		batch := []NetOutgoing{{kind: "agent_version_request"}, {kind: "cancel", task: "task"}, barrier, {kind: "start"}}
		if got := DuringPackageUpload(batch); len(got) != 2 || got[0].kind != "agent_version_request" || got[1].kind != "cancel" {
			t.Fatalf("barrier %s: %v", barrier.kind, got)
		}
	}
}

func TestChatStartsDuringPackageUpload(t *testing.T) {
	for _, kind := range []string{"start", "start_with_access", "start_with_attachments", sand3DStartKind, workspaceStartKind, chatCoordinatorStartKind} {
		batch := []NetOutgoing{
			{Seq: 1, kind: packagePart},
			{Seq: 2, kind: kind, task: "one"},
			{Seq: 3, kind: "cancel", task: "one"},
			{Seq: 4, kind: "update_cancel_request"},
			{Seq: 5, kind: "agent_version_request"},
		}
		turn, more := deliveryTurn(batch, 8)
		controls := DuringPackageUpload(turn)
		if !more || len(controls) != 2 || controls[0].Seq != 2 || controls[1].Seq != 3 {
			t.Fatalf("%s: start and cancellation must stay together before the barrier: %v", kind, controls)
		}
	}
}
