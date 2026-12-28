package store

import (
	"reflect"
	"testing"
	"time"

	"github.com/Greebbie/livingroom/internal/pack"
)

// The database itself refuses a second run for a slot, whatever the scheduler
// above it believes.
func TestSlotIsUniqueInTheDatabase(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	claim := func(state string) (ok bool) {
		if err := s.Do(func(tx *Tx) (err error) {
			ok, err = tx.ClaimSlot("s", Slot{"2026-12-26 08:00", state, time.Now()})
			return
		}); err != nil {
			t.Fatal(err)
		}
		return
	}
	if !claim(SlotPostponed) || !claim(SlotFired) || claim(SlotFired) || claim(SlotSkipped) {
		t.Fatal("a slot was decided twice")
	}
	add := func(id string) error {
		return s.Do(func(tx *Tx) error {
			return tx.AddRun(&Run{ID: id, ResidentID: "r", AutomationID: "s", Slot: "2026-12-26 08:00", CreatedAt: time.Now()})
		})
	}
	if add("a") != nil || add("b") == nil {
		t.Fatal("two runs for one slot")
	}
}

func TestOneOwnerPerHome(t *testing.T) {
	home := t.TempDir()
	a, err := Open(home)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := Open(home); err == nil {
		b.Close()
		t.Fatal("opened twice")
	}
	a.Close()
	b, err := Open(home)
	if err != nil {
		t.Fatal(err)
	}
	b.Close()
}

// Data of another version is not opened, and not touched either.
func TestOtherVersionIsLeftAlone(t *testing.T) {
	home := t.TempDir()
	s, err := Open(home)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`PRAGMA user_version=3`); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if _, err := Open(home); err == nil {
		t.Fatal(err)
	}
}

func TestResidentRoundTrip(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := time.UnixMilli(1789000000000)
	in := &Resident{ID: "r", Dir: "d", Name: "n", Appearance: pack.Look("r", 0, nil), Agent: "claude", Model: "haiku", Tools: []pack.Tool{{Name: "x", URL: "https://x"}}, RestUntil: &now, MovedInAt: now}
	if err := s.Do(func(tx *Tx) error {
		if err := tx.AddResident(in); err != nil {
			return err
		}
		in.Model, in.Resting = "opus", true
		if err := tx.SaveResident(in); err != nil {
			return err
		}
		out, err := tx.Resident("r")
		if err == nil && !reflect.DeepEqual(in, out) {
			t.Errorf("\n%+v\n%+v", in, out)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
}
