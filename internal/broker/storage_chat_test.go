package broker

import (
	"context"
	"testing"
)

func TestStorageChatRetention(t *testing.T) {
	s := newService(t, t.TempDir())
	if err := s.Enable(ScopeLocal, freePort(t)); err != nil {
		t.Fatal(err)
	}
	tx, err := s.broker.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	book, err := loadChat(tx)
	if err != nil {
		t.Fatal(err)
	}
	book.Groups[0].Seats = map[string]chatSeat{"a": {Read: 4}, "b": {Read: 2}}
	if err := saveTeamValue(tx, "chat_book", book); err != nil {
		t.Fatal(err)
	}
	images := []ChatImage{chatPNG(t, 3)}
	for seq := 1; seq <= 4; seq++ {
		if _, err := tx.Exec("INSERT INTO chat_posts(seq,room,author,name,op,audience,text,at) VALUES (?,'all','a','A',?,'all','message',1)", seq, seq); err != nil {
			t.Fatal(err)
		}
		if err := storeChatImages(tx, int64(seq), images); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	used, eligible, revision, err := s.StorageChat(ctx, 2, "")
	if err != nil || used == 0 || eligible*2 != used {
		t.Fatal(used, eligible, err)
	}
	if _, _, _, err := s.StorageChat(ctx, 2, "stale"); err == nil {
		t.Fatal("accepted a stale preview")
	}
	if _, _, _, err := s.StorageChat(ctx, 2, revision); err != nil {
		t.Fatal(err)
	}
	used, eligible, _, err = s.StorageChat(ctx, 1, "")
	if err != nil || used == 0 || eligible != 0 {
		t.Fatal("unread images became eligible", used, eligible, err)
	}
	tx, err = s.broker.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	page, err := readChatPage(tx, "", 0)
	if err != nil || len(page.Posts) != 4 {
		t.Fatal(page, err)
	}
	for i, post := range page.Posts {
		if post.Text != "message" || (i < 2 && (!storedChatImageDigest([]byte(post.Pruned)) || len(post.Images) != 0)) || (i >= 2 && !EqualChatImages(post.Images, images)) {
			t.Fatal("lost message or attachment state", i)
		}
	}
}
