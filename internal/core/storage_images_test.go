package core

import (
	"context"
	"testing"
)

func TestStorageProtectsReportsAndPendingDelivery(t *testing.T) {
	f := newTaskFixture(t)
	ctx := context.Background()
	pic := testPNG(t, 8, 8)
	for i, key := range []string{"a", "b", "c", "d", "e"} {
		id := f.start(t, "storage-"+key, "claude", "report")
		_, err := f.st.db.Exec("UPDATE tasks SET state='done',finished_at=? WHERE id=?", "2026-12-0"+string(rune('1'+i)), id)
		if err != nil {
			t.Fatal(err)
		}
		_, err = f.st.db.Exec("INSERT INTO task_images(id,task_id,seq,name,type,data,created_at) VALUES(?,?,1,'picture.png','image/png',?,'now')", key, id, pic)
		if err != nil {
			t.Fatal(err)
		}
		if key == "b" {
			_, err = f.st.db.Exec("UPDATE tasks SET state='running' WHERE id=?", id)
		}
		if key == "c" {
			_, err = f.st.db.Exec("INSERT INTO net_outbox(broker,recipient,op_id,kind,task_id,body,created_at) VALUES('net','other','send','report',?,'{}','now')", id)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	total, eligible, count, revision, err := f.st.StoragePictures(ctx, 2, "")
	if err != nil || count != 1 || eligible != int64(len(pic)) || total != 5*eligible {
		t.Fatal(total, eligible, count, err)
	}
	if _, _, _, _, err = f.st.StoragePictures(ctx, 2, "stale"); err == nil {
		t.Fatal("stale preview accepted")
	}
	if _, _, _, _, err = f.st.StoragePictures(ctx, 2, revision); err != nil {
		t.Fatal(err)
	}
	total, _, count, _, err = f.st.StoragePictures(ctx, 2, "")
	if err != nil || count != 0 || total != 4*eligible {
		t.Fatal(total, count, err)
	}
}
