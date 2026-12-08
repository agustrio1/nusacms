package pages

import (
	"errors"
	"testing"
	"time"
)

func TestCanTransition(t *testing.T) {
	ok := [][2]Status{
		{StatusDraft, StatusPublished}, {StatusDraft, StatusTrashed},
		{StatusPublished, StatusDraft}, {StatusPublished, StatusTrashed},
	}
	for _, c := range ok {
		if !CanTransition(c[0], c[1]) {
			t.Errorf("%s -> %s harus boleh", c[0], c[1])
		}
	}
	bad := [][2]Status{
		{StatusTrashed, StatusDraft}, {StatusTrashed, StatusPublished},
		{StatusDraft, StatusDraft}, {StatusPublished, StatusPublished},
	}
	for _, c := range bad {
		if CanTransition(c[0], c[1]) {
			t.Errorf("%s -> %s harus ditolak", c[0], c[1])
		}
	}
}

func TestPublishDate(t *testing.T) {
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	past := now.Add(-48 * time.Hour)
	future := now.Add(48 * time.Hour)
	if got := publishDate(nil, now); !got.Equal(now) {
		t.Errorf("nil: %v", got)
	}
	if got := publishDate(&past, now); !got.Equal(past) {
		t.Errorf("lampau harus dipertahankan: %v", got)
	}
	if got := publishDate(&future, now); !got.Equal(now) {
		t.Errorf("masa depan harus jadi sekarang: %v", got)
	}
}

func chain(n int) []Node {
	var out []Node
	parent := ""
	for i := 1; i <= n; i++ {
		id := string(rune('a' + i - 1))
		out = append(out, Node{ID: id, ParentID: parent, Status: StatusPublished})
		parent = id
	}
	return out
}

func TestCheckParent(t *testing.T) {
	nodes := chain(5) // a > b > c > d > e
	if err := checkParent("", "", nodes); err != nil {
		t.Fatalf("tingkat atas harus lolos: %v", err)
	}
	if err := checkParent("d", "", nodes); err != nil {
		t.Fatalf("tingkat 5 harus lolos: %v", err)
	}
	if err := checkParent("e", "", nodes); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("tingkat 6 harus ditolak: %v", err)
	}
	if err := checkParent("zzz", "", nodes); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("induk tidak ada harus ditolak: %v", err)
	}
	// Memindah a (subpohon tinggi 5) ke bawah induk apa pun tidak muat.
	if err := checkParent("x", "a", append(nodes, Node{ID: "x", Status: StatusPublished})); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("subpohon terlalu tinggi harus ditolak: %v", err)
	}
	// Siklus: c dijadikan anak e (turunannya sendiri).
	if err := checkParent("e", "c", nodes); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("siklus harus ditolak: %v", err)
	}
	if err := checkParent("a", "a", nodes); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("induk diri sendiri harus ditolak: %v", err)
	}
	trashed := []Node{{ID: "t", Status: StatusTrashed}}
	if err := checkParent("t", "", trashed); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("induk di sampah harus ditolak: %v", err)
	}
}

func TestFlatten(t *testing.T) {
	nodes := []Node{
		{ID: "1"}, {ID: "2", ParentID: "1"}, {ID: "3"}, {ID: "4", ParentID: "2"},
		{ID: "5", ParentID: "hilang"},
	}
	rows := Flatten(nodes)
	want := []struct {
		id    string
		depth int
	}{{"1", 0}, {"2", 1}, {"4", 2}, {"3", 0}, {"5", 0}}
	if len(rows) != len(want) {
		t.Fatalf("jumlah = %d", len(rows))
	}
	for i, w := range want {
		if rows[i].ID != w.id || rows[i].Depth != w.depth {
			t.Errorf("baris %d = %s/%d, ingin %s/%d", i, rows[i].ID, rows[i].Depth, w.id, w.depth)
		}
	}
}

func TestDescendants(t *testing.T) {
	d := descendants("b", chain(4))
	for _, id := range []string{"b", "c", "d"} {
		if _, ok := d[id]; !ok {
			t.Errorf("%s harus termasuk", id)
		}
	}
	if _, ok := d["a"]; ok {
		t.Error("a tidak boleh termasuk")
	}
	if len(descendants("", chain(3))) != 0 {
		t.Error("id kosong harus menghasilkan himpunan kosong")
	}
}

func TestBlocksEmpty(t *testing.T) {
	for _, s := range []string{"", " ", "[]", " [] "} {
		if !blocksEmpty([]byte(s)) {
			t.Errorf("%q harus dianggap kosong", s)
		}
	}
	if blocksEmpty([]byte(`[{"id":"a"}]`)) {
		t.Error("berisi harus tidak kosong")
	}
}

func TestValidTemplate(t *testing.T) {
	if !ValidTemplate("default") || ValidTemplate("../x") || ValidTemplate("") {
		t.Fatal("ValidTemplate salah")
	}
}
