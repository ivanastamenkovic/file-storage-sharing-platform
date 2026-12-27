package service

import (
	"bytes"
	"context"
	"log"
	"strings"
	"testing"
)

func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var out bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&out)
	t.Cleanup(func() { log.SetOutput(previous) })
	return &out
}

func TestDeniedAccessIsLogged(t *testing.T) {
	ctx := context.Background()
	fx := newFileFixture()
	folder := mustCreate(t, fx.folders, "user-1", "", "Slike")
	file := mustUpload(t, fx, "beleska.txt", []byte("tajna"))

	attempts := []struct {
		action, item, itemID string
		run                  func(userID, itemID string) error
	}{
		{"upload", "folder", folder.ID, func(u, id string) error {
			_, err := fx.upload(u, id, "a.png", pngData)
			return err
		}},
		{"download", "file", file.ID, func(u, id string) error {
			_, _, err := fx.svc.Download(ctx, u, id)
			return err
		}},
		{"rename", "file", file.ID, func(u, id string) error {
			_, err := fx.svc.Rename(ctx, u, id, "novo.txt")
			return err
		}},
		{"replace", "file", file.ID, func(u, id string) error {
			_, err := fx.replace(u, id, []byte("novo"))
			return err
		}},
		{"delete", "file", file.ID, func(u, id string) error {
			return fx.svc.Delete(ctx, u, id)
		}},
		{"create_subfolder", "folder", folder.ID, func(u, id string) error {
			_, err := fx.folders.CreateFolder(ctx, u, id, "Test")
			return err
		}},
		{"open", "folder", folder.ID, func(u, id string) error {
			_, err := fx.folders.ListContent(ctx, u, id)
			return err
		}},
		{"rename", "folder", folder.ID, func(u, id string) error {
			_, err := fx.folders.RenameFolder(ctx, u, id, "Test")
			return err
		}},
		{"delete", "folder", folder.ID, func(u, id string) error {
			return fx.folders.DeleteFolder(ctx, u, id)
		}},
	}

	for _, a := range attempts {
		t.Run(a.action+" "+a.item, func(t *testing.T) {
			out := captureLog(t)

			if err := a.run("user-2", a.itemID); err == nil {
				t.Fatal("expected an error")
			}
			want := `user_id="user-2" action=` + a.action + ` item=` + a.item + ` item_id="` + a.itemID + `"`
			if got := out.String(); strings.Count(got, "event=access_denied") != 1 || !strings.Contains(got, want) {
				t.Errorf("got %q, want one entry with %q", got, want)
			}

			out.Reset()
			if err := a.run("user-2", "missing-id"); err == nil {
				t.Fatal("expected an error")
			}
			if out.Len() != 0 {
				t.Errorf("a missing item must not be logged as denied access: %q", out.String())
			}
		})
	}
}

func TestAccessLogEntryCannotBeForged(t *testing.T) {
	out := captureLog(t)

	logAccessDenied("user-2", "open", "folder", "x\nevent=access_denied user_id=\"user-1\"")

	if got := strings.Count(out.String(), "\n"); got != 1 {
		t.Errorf("expected one line, got %d: %q", got, out.String())
	}
}
