package dbutil

import (
	"os"
	"reflect"
	"testing"
)

func TestHelpers(t *testing.T) {
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(old)
	if ExecuteQuery("SELECT 1") == nil {
		t.Fatal("settings should be required")
	}
	if err := os.WriteFile("settings.json", []byte(`{"osu_path":"."}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := ExecuteQuery("CREATE TABLE maps (id INTEGER, name TEXT)"); err != nil {
		t.Fatal(err)
	}
	if err := ExecuteQuery("INSERT INTO maps VALUES (?,?), (?,?)", 1, "테스트", 2, nil); err != nil {
		t.Fatal(err)
	}
	if row, err := FetchQuery("SELECT name FROM maps WHERE id=?", 1); err != nil || !reflect.DeepEqual(row, []any{"테스트"}) {
		t.Fatal(row, err)
	}
	if row, err := FetchQuery("SELECT name FROM maps WHERE id=?", 0); err != nil || row != nil {
		t.Fatal(row, err)
	}
	if rows, err := FetchAllQuery("SELECT name FROM maps ORDER BY id"); err != nil || !reflect.DeepEqual(rows, [][]any{{"테스트"}, {nil}}) {
		t.Fatal(rows, err)
	}
}
