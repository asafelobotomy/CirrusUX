package files

import (
	"os"
	"testing"
	"time"
)

func TestSizes(t *testing.T) {
	r, top := tree(t)
	m := top + "/media"
	if err := os.WriteFile(m+"/Films/Old/b", make([]byte, 100), 0o644); err != nil {
		t.Fatal(err)
	}
	// The same file under a second name, in another folder.
	if err := os.Link(m+"/Films/Old/b", m+"/Music/b"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(top+"/secret", m+"/Music/out"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(top+"/secret", m+"/out"); err != nil {
		t.Fatal(err)
	}
	if err := r.Delete(m+"/note.txt", testID, "me", time.Now()); err != nil {
		t.Fatal(err)
	}
	s, err := r.Sizes(m)
	if err != nil {
		t.Fatal(err)
	}
	// film (4) + b (100) + .hidden (1), not the deleted note.
	if s.Total != (Size{Size: 105, Files: 3}) {
		t.Errorf("total: %+v", s.Total)
	}
	if len(s.Folders) != 2 || s.Folders["Films"] != (Size{Size: 104, Files: 2}) || s.Folders["Music"] != (Size{Size: 100, Files: 1}) {
		t.Errorf("folders: %+v", s.Folders)
	}
	if s, err := r.Sizes(top + "/apps"); err != nil || s.Folders["jellyfin"].Size != 2 {
		t.Errorf("a place to look at: %+v %v", s, err)
	}
	for _, p := range []string{top, top + "/secret", m + "/out", m + "/" + trashDir, m + "/Films/a.mkv"} {
		if _, err := r.Sizes(p); err == nil {
			t.Errorf("Sizes(%q) was allowed", p)
		}
	}
}

func TestSizesOutOfTime(t *testing.T) {
	r, top := tree(t)
	s, err := r.sizes(top+"/media", time.Now().Add(-time.Second))
	if err != nil || !s.Total.More || s.Folders["Films"].Size != 0 {
		t.Errorf("%+v %v", s, err)
	}
}

func TestADeletedFolderSaysHowBigItIs(t *testing.T) {
	r, top := tree(t)
	if err := r.Delete(top+"/media/Films", testID, "me", time.Now()); err != nil {
		t.Fatal(err)
	}
	if d := r.Overview(nil).Deleted; len(d) != 1 || d[0].Size != 4 || !d[0].Counted || d[0].More {
		t.Errorf("%+v", d)
	}
}
